package kickoff

import (
	"context"
	"errors"
	"github.com/xuri/excelize/v2"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

var errBOMTooManyLines = errors.New("BOM_TOO_MANY_LINES")

const bomLineLimit = 1000

var bomQuantityValue = regexp.MustCompile(`(?i)^([0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:\.0+)?\s*(?:ea\.?|pcs?\.?|units?|sets?|nodes?|kits?|shel(?:f|ves)|chassis|racks?|boxes|台|个|件|套|根|只|支|组)?$`)

type planningBOMBlock struct {
	skill.BOMBlock
	Local []planningBOMRow
}

func bomQuantity(raw string) int {
	match := bomQuantityValue.FindStringSubmatch(strings.TrimSpace(raw))
	if match == nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
	if n > 100000 {
		return 0
	}
	return n
}

func usefulBOMModel(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "-", "—", "total", "grand total", "subtotal", "合计", "总计", "小计":
		return false
	}
	return true
}

func readPlanningBOMBlocks(ctx context.Context, path, filename string, emit func(planningBOMBlock) error, category ...string) error {
	var block planningBOMBlock
	var header skill.BOMRow
	var recent []skill.BOMRow
	var cols map[string]int
	var count, chars, sourceCount int
	flush := func() error {
		if count == 0 {
			return nil
		}
		err := emit(block)
		block.Rows, block.Local = nil, nil
		count, chars = 0, 0
		return err
	}
	// An engineering workbook may also contain thousands of individual links.
	// Prefer explicitly labelled material sheets to counting those links as stock.
	selectedSheets := map[string]bool{}
	if len(category) > 0 && category[0] == "materials" && strings.EqualFold(filepath.Ext(filename), ".xlsx") {
		f, err := excelize.OpenFile(path)
		if err != nil {
			return err
		}
		for _, sheet := range f.GetSheetList() {
			name := strings.ToLower(sheet)
			if strings.Contains(name, "物料") || strings.Contains(name, "material") || strings.Contains(name, "bom") {
				selectedSheets[sheet] = true
			}
		}
		f.Close()
	}
	err := ingestion.Parse(ctx, path, filename, func(row ingestion.Row) error {
		if len(selectedSheets) > 0 && !selectedSheets[row.Section] {
			return nil
		}
		if block.Sheet != row.Section {
			if err := flush(); err != nil {
				return err
			}
			block.Sheet = row.Section
			cols = bomColumns(row.Headers)
			header = skill.BOMRow{Number: 1, Cells: map[int]string{}}
			if n, ok := row.Metadata["header_row"].(int); ok {
				header.Number = n
			}
			for i, cell := range row.Headers {
				if cell != "" {
					header.Cells[i+1] = trimBOMCell(cell)
				}
			}
			recent = nil
		}
		source := skill.BOMRow{Number: row.Number, Cells: map[int]string{}}
		values := make([]string, len(row.Cells))
		rowChars := 0
		for i, cell := range row.Cells {
			raw := strings.TrimSpace(cell.Raw)
			if raw == "" && cell.MergeAnchor != nil {
				raw = strings.TrimSpace(cell.MergeAnchor.Raw)
			}
			if raw != "" {
				values[i] = raw
				source.Cells[i+1] = trimBOMCell(raw)
				rowChars += len(source.Cells[i+1])
			}
		}
		if len(source.Cells) == 0 {
			return nil
		}
		// 解析只保存有内容的窗口。保留上一个窗口尾部和真实表头供语义定位。
		sourceCount++
		if sourceCount > 4*bomLineLimit {
			return errBOMTooManyLines
		}
		if count >= 16 || (count > 0 && chars+rowChars > 5500) {
			if err := flush(); err != nil {
				return err
			}
		}
		if count == 0 {
			block.First = row.Number
			block.Rows = append([]skill.BOMRow{header}, recent...)
			for _, prior := range block.Rows {
				for _, value := range prior.Cells {
					chars += len(value)
				}
			}
		}
		count++
		chars += rowChars
		block.Rows = append(block.Rows, source)
		recent = append(recent, source)
		if len(recent) > 4 {
			recent = recent[1:]
		}
		if next := bomColumns(values); next != nil {
			cols = next
			return nil
		}
		value := func(key string) string {
			if n, exists := cols[key]; exists && n >= 0 && n < len(values) {
				return values[n]
			}
			return ""
		}
		model, sku := value("model"), value("sku")
		if sku == "" {
			sku = value("configuration")
		}
		if model == "" {
			model = sku
		}
		if usefulBOMModel(model) {
			length, _ := strconv.ParseFloat(value("length_m"), 32)
			block.Local = append(block.Local, planningBOMRow{StandardLengthM: float32(length), Sheet: row.Section, Model: model, SKU: sku, Configuration: value("configuration"), Kind: value("type"), Role: value("role"), Row: row.Number, Quantity: bomQuantity(value("quantity"))})
		}
		return nil
	})
	if err != nil {
		return err
	}
	return flush()
}

func trimBOMCell(raw string) string {
	if len(raw) <= 480 {
		return raw
	}
	// 以完整字符截取说明列，防止长备注挤占窗口。
	for i := range raw {
		if i >= 480 {
			return raw[:i]
		}
	}
	return raw
}

func extractBOMBlock(block planningBOMBlock, lines []skill.BOMLine) []planningBOMRow {
	source := make(map[int]map[int]string, len(block.Rows))
	mappedConfiguration := make(map[int]int, len(block.Rows))
	configurationColumn := 0
	for _, row := range block.Rows {
		source[row.Number] = row.Cells
		mappedConfiguration[row.Number] = configurationColumn
		var columns []int
		for column, raw := range row.Cells {
			if bomColumn(raw) == "configuration" {
				columns = append(columns, column)
			}
		}
		if len(columns) == 1 {
			configurationColumn = columns[0]
		} else if len(columns) > 1 {
			configurationColumn = 0
		}
	}
	out := make(map[int]planningBOMRow, len(block.Local)+len(lines))
	for _, row := range block.Local {
		out[row.Row] = row
	}
	cited := func(ref skill.BOMCellRef, row int) bool {
		return ref.Row <= row && source[ref.Row][ref.Column] != ""
	}
	for _, line := range lines {
		cells := source[line.Row]
		if line.Row < block.First || cells == nil {
			continue
		}
		model, sku := cells[line.ModelColumn], cells[line.PartColumn]
		// 型号族与厂商配置分列时，两格必须共同核对同一个发布修订。
		if column := mappedConfiguration[line.Row]; column != 0 && model != "" && (sku == "" || line.PartColumn == line.ModelColumn) {
			sku = cells[column]
		}
		if model == "" {
			model = sku
		}
		if line.Designation != "" {
			if sku != "" && strings.Contains(sku, line.Designation) {
				sku = line.Designation
			}
			if strings.Contains(model, line.Designation) && (sku == "" || line.ModelColumn == line.PartColumn) {
				model = line.Designation
			}
		}
		if !usefulBOMModel(model) {
			continue
		}
		// 汇总行不能通过另外一格中的产品型号转换成工程候选。
		aggregate := false
		for _, value := range cells {
			switch strings.ToLower(value) {
			case "total", "grand total", "subtotal", "合计", "总计", "小计":
				aggregate = true
			}
		}
		if aggregate || (line.QuantityColumn != 0 && (line.QuantityColumn == line.ModelColumn || line.QuantityColumn == line.PartColumn)) {
			continue
		}
		local, known := out[line.Row]
		if !known {
			local = planningBOMRow{Sheet: block.Sheet, Row: line.Row, Model: model, SKU: sku, Configuration: cells[mappedConfiguration[line.Row]], Quantity: bomQuantity(cells[line.QuantityColumn])}
		} else if local.SKU == "" && sku != "" {
			local.SKU = sku
		} else if local.SKU == "" && line.Designation != "" && strings.Contains(local.Model, line.Designation) {
			local.Model = line.Designation
		}
		if bomKind(local.Kind) == "" && cited(line.TypeEvidence, line.Row) {
			local.Kind = line.Type
		}
		if bomKind(local.Kind) == "optic" || bomKind(local.Kind) == "cable" {
			if local.StandardLengthM == 0 && line.StandardLengthColumn > 0 && line.StandardLengthColumn != line.QuantityColumn {
				n, _ := strconv.ParseFloat(cells[line.StandardLengthColumn], 32)
				if n > 0 {
					local.StandardLengthM = float32(n)
				}
			}
			if local.Role == "" && cited(line.RoleEvidence, line.Row) {
				local.Role = source[line.RoleEvidence.Row][line.RoleEvidence.Column]
			}
		} else if _, normalized := bomDeviceRole("", bomKind(local.Kind), local.Role, ""); normalized == "" && skill.BOMConvergedService(local.Role) == "" && cited(line.RoleEvidence, line.Row) {
			local.Role = line.Role
			if label := source[line.RoleEvidence.Row][line.RoleEvidence.Column]; skill.BOMConvergedService(label) != "" {
				local.Role = label
			}
		}
		if local.Service == "" && skill.BOMConvergedService(local.Role) == "" && cited(line.ServiceEvidence, line.Row) {
			sourceLabel := source[line.ServiceEvidence.Row][line.ServiceEvidence.Column]
			if line.ServiceLabel != "" && strings.Contains(strings.ToLower(sourceLabel), strings.ToLower(line.ServiceLabel)) {
				local.Service = skill.BOMConvergedService(line.ServiceLabel)
			}
		}
		out[line.Row] = local
	}
	rows := make([]planningBOMRow, 0, len(out))
	for _, row := range out {
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b planningBOMRow) int { return a.Row - b.Row })
	return rows
}
