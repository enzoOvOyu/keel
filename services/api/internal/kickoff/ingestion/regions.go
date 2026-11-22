package ingestion

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/xuri/excelize/v2"
	c "keel/services/api/internal/kickoffclient"
)

// Confirmed source-local regions are interpreted by Go, never executed as model
// instructions. Horizontal tables and multiple header rows use the same reader.
func ParseRegions(ctx context.Context, path, filename string, regions []c.KickoffSourceRegion, emit Emit) error {
	if len(regions) == 0 {
		return Parse(ctx, path, filename, emit)
	}
	for i, a := range regions {
		for _, b := range regions[:i] {
			if a.Sheet == b.Sheet && a.DataStart <= b.DataEnd && b.DataStart <= a.DataEnd && a.ColumnStart <= b.ColumnEnd && b.ColumnStart <= a.ColumnEnd {
				return fmt.Errorf("SOURCE_REGIONS_OVERLAP")
			}
		}
	}
	if !strings.HasSuffix(strings.ToLower(filename), ".xlsx") && !strings.HasSuffix(strings.ToLower(filename), ".csv") {
		return ErrUnsupported
	}
	// Emit each region contiguously so a 200-row COPY chunk never degenerates
	// into one database transaction per alternating horizontal table row.
	for _, region := range regions {
		headerRows := []Row{}
		maxRow, maxColumn := 0, 0
		err := parseGrid(ctx, path, filename, func(row Row) error {
			if row.Section != region.Sheet {
				return nil
			}
			maxRow = row.Number
			if len(row.Cells) > maxColumn {
				maxColumn = len(row.Cells)
			}
			if row.Number >= region.HeaderStart && row.Number <= region.HeaderEnd {
				headerRows = append(headerRows, row)
			}
			if row.Number < region.DataStart || row.Number > region.DataEnd {
				return nil
			}
			selected := Row{Section: fmt.Sprintf("%s!R%dC%d:R%dC%d", row.Section, region.DataStart, region.ColumnStart, region.DataEnd, region.ColumnEnd), Number: row.Number, Metadata: map[string]any{"parser_revision": "source-region-v1", "source_region": region, "header_rows": headerRows}}
			for column := region.ColumnStart; column <= region.ColumnEnd; column++ {
				selected.Headers = append(selected.Headers, fmt.Sprintf("column_%d", column))
				cell := Cell{Locator: map[string]any{}}
				if column <= len(row.Cells) {
					cell = row.Cells[column-1]
					if cell.MergeAnchor != nil {
						axis, _ := cell.MergeAnchor.Locator["cell_range"].(string)
						_, anchorRow, _ := excelize.CellNameToCoordinates(axis)
						if anchorRow < region.DataStart {
							cell.MergeAnchor = nil
						}
					}
				}
				selected.Cells = append(selected.Cells, cell)
			}
			return emit(selected)
		})
		if err != nil {
			return err
		}
		if region.DataEnd > maxRow || region.ColumnEnd > maxColumn {
			return fmt.Errorf("SOURCE_REGION_OUT_OF_BOUNDS")
		}
	}
	return Parse(ctx, path, filename, func(row Row) error {
		for _, region := range regions {
			if region.Sheet == row.Section && row.Number >= region.HeaderStart && row.Number <= region.DataEnd {
				return nil
			}
		}
		return emit(row)
	})
}

func parseGrid(ctx context.Context, path, filename string, emit Emit) error {
	if strings.HasSuffix(strings.ToLower(filename), ".csv") {
		return parseCSVGrid(ctx, path, emit)
	}
	return readXLSX(ctx, path, false, 0, emit)
}

func parseCSVGrid(ctx context.Context, path string, emit Emit) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	prefix, _ := br.Peek(3)
	if string(prefix) == "\xef\xbb\xbf" {
		br.Discard(3)
	}
	sample, _ := br.Peek(4096)
	reader := csv.NewReader(br)
	reader.Comma = csvDelimiter(string(sample))
	reader.FieldsPerRecord = -1
	for n := 1; ; n++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		values, err := reader.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if n > 100001 || len(values) > 200 {
			return fmt.Errorf("SOURCE_GRID_LIMIT")
		}
		row := Row{Section: "CSV", Number: n}
		for i, value := range values {
			row.Cells = append(row.Cells, Cell{Raw: value, Locator: map[string]any{"kind": "csv", "row": csvLine(reader, i), "column": fmt.Sprint(i + 1)}})
		}
		if err = emit(row); err != nil {
			return err
		}
	}
}
