package kickoff

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

const filteredAuxiliaryIssue = "AUXILIARY_SOURCE_FILTERED"

func filteredSourceCandidate(row ingestion.Row, id uuid.UUID, reason string) normalized {
	// The source file retains the full rectangle. Persist its populated cells
	// with original locators rather than all the empty cells of a layout sheet.
	source := row
	source.Cells, source.Headers = nil, nil
	for i, cell := range row.Cells {
		if cell.Raw == "" && cell.Formula == "" {
			continue
		}
		source.Cells = append(source.Cells, cell)
		source.Headers = append(source.Headers, "column_"+strconv.Itoa(i+1))
	}
	result := sourceContextCandidate(source, id, "")
	attrs := result.Content["attributes"].(map[string]any)
	attrs["source_filter_reason"] = reason
	result.Content["unresolved_fields"] = []string{}
	result.Issue = filteredAuxiliaryIssue
	return result
}

var gridRange = regexp.MustCompile(`\$?[A-Z]{1,3}\$?[0-9]+:\$?[A-Z]{1,3}\$?[0-9]+`)

func layoutLookupRange(formula string) string {
	f := strings.ToUpper(formula)
	if strings.Contains(f, "!") || !strings.Contains(f, "ROW(") || !strings.Contains(f, "COLUMN(") || !strings.Contains(f, "IF(") {
		return ""
	}
	return strings.ReplaceAll(gridRange.FindString(f), "$", "")
}

// A repeated layout formula that searches a grid for two labels supplies
// intermediate geometry. Published route/length tables keep their own facts.
func layoutCalculationRow(row ingestion.Row) bool {
	labels, numbers, gridLookup := 0, 0, false
	for i, cell := range row.Cells {
		if cell.Formula != "" {
			gridLookup = gridLookup || layoutLookupRange(cell.Formula) != ""
		}
		raw := sourceValue(row, i+1)
		if raw == "" {
			continue
		}
		if _, err := strconv.ParseFloat(raw, 64); err == nil {
			numbers++
		} else if workbookRackLabel.MatchString(raw) {
			labels++
		} else {
			return false
		}
	}
	return gridLookup && labels == 2 && numbers > 0
}

func auxiliarySourceReason(row ingestion.Row, plan skill.EngineeringPlan) string {
	if !meaningfulSourceRow(row) {
		for _, cell := range row.Cells {
			if cell.Formula != "" {
				return "" // A formula with an unavailable result retains its source meaning.
			}
		}
		return "placeholder"
	}
	for _, region := range plan.Regions {
		if row.Number < region.Start || row.Number > region.End {
			continue
		}
		if region.Kind != "engineering_evidence" || region.Name == "route_estimate" || region.Name == "power_wiring" ||
			region.Name == "rack_grid" || region.Name == "rack_elevation" {
			return ""
		}
	}
	if layoutCalculationRow(row) {
		return "layout_calculation"
	}
	return ""
}

// A model can identify source-only annotations using source.auxiliary on the
// cells it has interpreted. Go only filters when it owns the entire source row.
func modelAuxiliaryRow(row ingestion.Row, plan skill.EngineeringPlan) bool {
	columns := map[int]bool{}
	for _, region := range plan.Regions {
		if row.Number < region.Start || row.Number > region.End {
			continue
		}
		for _, binding := range region.Bindings {
			if sourceBindingValue(sourceEndpointCell(row, binding), binding.Path) == "" {
				continue
			}
			if region.Kind != "engineering_evidence" || binding.Path != "source.auxiliary" || len(region.ProjectRefs) == 0 {
				return false
			}
			columns[binding.Column] = true
		}
	}
	if len(columns) == 0 {
		return false
	}
	for i, cell := range row.Cells {
		if (sourceCellValue(cell) != "" || cell.Formula != "") && !columns[i+1] {
			return false
		}
	}
	return true
}

type sourceLayoutGrid struct {
	startRow, endRow, startCol, endCol int
}

func sourceLayoutGrids(ranges []string) []sourceLayoutGrid {
	var grids []sourceLayoutGrid
	for _, span := range ranges {
		first, last, ok := strings.Cut(span, ":")
		c1, r1, err := excelize.CellNameToCoordinates(first)
		c2, r2, endErr := excelize.CellNameToCoordinates(last)
		if ok && err == nil && endErr == nil && r2 > r1 && c2 > c1 {
			grids = append(grids, sourceLayoutGrid{r1, r2, c1, c2})
		}
	}
	return grids
}

func appendLayoutRegions(plan skill.EngineeringPlan, row ingestion.Row, grids []sourceLayoutGrid) skill.EngineeringPlan {
	if len(grids) == 0 {
		return plan
	}
	for _, grid := range grids {
		if row.Number < grid.startRow || row.Number > grid.endRow {
			continue
		}
		region := skill.EngineeringRegion{Name: "rack_layout", Kind: "engineering_evidence", Start: row.Number, End: row.Number}
		for col := grid.startCol; col <= min(grid.endCol, len(row.Cells)); col++ {
			if workbookRackLabel.MatchString(sourceValue(row, col)) {
				region.Bindings = append(region.Bindings, skill.EngineeringBinding{Column: col, Path: "location.layout_grid_label"})
			}
		}
		if len(region.Bindings) > 0 {
			plan.Regions = append(plan.Regions, region)
		}
	}
	return plan
}
