package ingestion

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type FormulaReference struct {
	Sheet string `json:"sheet"`
	Cell  string `json:"cell"`
}

type FormulaResult struct {
	Cached     string             `json:"cached_value"`
	Resolved   string             `json:"resolved_value,omitempty"`
	Status     string             `json:"status"`
	References []FormulaReference `json:"references,omitempty"`
}

type formulaResolver struct {
	ctx     context.Context
	file    *excelize.File
	cache   map[FormulaReference]FormulaResult
	lookups map[lookupRange]map[string]lookupRow
}

var scalarReference = regexp.MustCompile(`^(?:(?:'((?:[^']|'')+)'|([^'!()]+))!)?(\$?[A-Za-z]{1,3}\$?[1-9][0-9]{0,6})$`)

func newFormulaResolver(ctx context.Context, f *excelize.File) *formulaResolver {
	return &formulaResolver{ctx: ctx, file: f, cache: map[FormulaReference]FormulaResult{}, lookups: map[lookupRange]map[string]lookupRow{}}
}

// A cached value represents the workbook as it was saved. A missing cache may
// be recovered from an actual local cell reference and its original location.
func (r *formulaResolver) fill(sheet, axis string, cell *Cell) {
	if cell.Formula == "" || usableFormulaValue(cell.Raw) {
		return
	}
	result := r.resolve(FormulaReference{Sheet: sheet, Cell: axis}, cell.Raw, cell.Formula, map[FormulaReference]bool{})
	cell.FormulaResult = &result
	if result.Resolved != "" {
		cell.Raw = result.Resolved
	}
}

func usableFormulaValue(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "", "#N/A", "#REF!", "#VALUE!", "#DIV/0!", "#NAME?", "#NUM!", "#NULL!", "#SPILL!", "#CALC!", "#GETTING_DATA":
		return false
	}
	return true
}

func (r *formulaResolver) resolve(cell FormulaReference, cached, formula string, visiting map[FormulaReference]bool) FormulaResult {
	if result, found := r.cache[cell]; found {
		return result
	}
	if usableFormulaValue(cached) {
		return FormulaResult{Cached: cached, Resolved: cached, Status: "cached"}
	}
	result := FormulaResult{Cached: cached, Status: "missing_result"}
	if visiting[cell] || len(visiting) >= 32 {
		return result
	}
	visiting[cell] = true
	defer delete(visiting, cell)
	defer func() { r.cache[cell] = result }()

	expression := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(formula), "="))
	if strings.ContainsAny(expression, "[]") {
		return result
	}
	if target, ok := parseScalarReference(cell.Sheet, expression); ok {
		source := r.readReference(target, visiting)
		result.References = append([]FormulaReference{target}, source.References...)
		if source.Resolved != "" {
			result.Resolved, result.Status = source.Resolved, "local_reference"
		}
	} else if value, refs := r.resolveExactLookup(cell.Sheet, expression, visiting); value != "" {
		result.Resolved, result.Status, result.References = value, "local_exact_lookup", refs
	}
	return result
}

func formulaSheet(fallback, quoted, unquoted string) string {
	if quoted != "" {
		return strings.ReplaceAll(quoted, "''", "'")
	}
	if unquoted != "" {
		return strings.TrimSpace(unquoted)
	}
	return fallback
}

func parseScalarReference(sheet, expression string) (FormulaReference, bool) {
	match := scalarReference.FindStringSubmatch(strings.TrimSpace(expression))
	if len(match) == 0 {
		return FormulaReference{}, false
	}
	return FormulaReference{Sheet: formulaSheet(sheet, match[1], match[2]), Cell: strings.ToUpper(strings.ReplaceAll(match[3], "$", ""))}, true
}

func (r *formulaResolver) readReference(target FormulaReference, visiting map[FormulaReference]bool) FormulaResult {
	if value, ok := r.cache[target]; ok {
		return value
	}
	value, err := r.file.GetCellValue(target.Sheet, target.Cell, excelize.Options{RawCellValue: true})
	if err != nil {
		return FormulaResult{}
	}
	if usableFormulaValue(value) {
		result := FormulaResult{Cached: value, Resolved: value, Status: "cached"}
		r.cache[target] = result
		return result
	}
	refFormula, err := r.file.GetCellFormula(target.Sheet, target.Cell)
	if err != nil {
		return FormulaResult{}
	}
	return r.resolve(target, value, refFormula, visiting)
}

// Excelize owns the XLSX reader. This resolves the default, exact-match XLOOKUP
// from its input/range cells. Whole-column references reuse populated rows.
var exactXLookup = regexp.MustCompile(`(?i)^(?:_xlfn\.)?XLOOKUP\(\s*([^,()]+),\s*([^,()]+),\s*([^,()]+)\)$`)
var columnReference = regexp.MustCompile(`(?i)^(?:(?:'((?:[^']|'')+)'|([^'!()]+))!)?\$?([A-Z]{1,3})\$?([1-9][0-9]{0,6})?:\$?([A-Z]{1,3})\$?([1-9][0-9]{0,6})?$`)

type lookupRange struct {
	sheet                               string
	keyColumn, valueColumn, first, last int
}
type lookupRow struct {
	row         int
	value       string
	conflicting bool
}

func lookupColumn(sheet, expression string) (string, int, int, int, bool) {
	m := columnReference.FindStringSubmatch(strings.TrimSpace(expression))
	if len(m) == 0 || !strings.EqualFold(m[3], m[5]) || (m[4] == "") != (m[6] == "") {
		return "", 0, 0, 0, false
	}
	column, err := excelize.ColumnNameToNumber(m[3])
	start, _ := strconv.Atoi(m[4])
	end, _ := strconv.Atoi(m[6])
	return formulaSheet(sheet, m[1], m[2]), column, max(start, 1), end, err == nil && (end == 0 || end >= start)
}

func (r *formulaResolver) resolveExactLookup(sheet, expression string, visiting map[FormulaReference]bool) (string, []FormulaReference) {
	m := exactXLookup.FindStringSubmatch(expression)
	if len(m) == 0 {
		return "", nil
	}
	key, ok := parseScalarReference(sheet, m[1])
	keySheet, keyColumn, first, last, keyOK := lookupColumn(sheet, m[2])
	valueSheet, valueColumn, valueFirst, valueLast, valueOK := lookupColumn(sheet, m[3])
	if !ok || !keyOK || !valueOK || keySheet != valueSheet || first != valueFirst || last != valueLast {
		return "", nil
	}
	input := r.readReference(key, visiting)
	if input.Resolved == "" {
		return "", nil
	}
	index := r.lookupIndex(lookupRange{keySheet, keyColumn, valueColumn, first, last})
	inputCell := key
	if len(input.References) > 0 {
		inputCell = input.References[len(input.References)-1]
	}
	entry, ok := index[r.lookupKey(inputCell, input.Resolved)]
	if !ok || entry.conflicting || !usableFormulaValue(entry.value) {
		return "", nil
	}
	keyAxis, _ := excelize.CoordinatesToCellName(keyColumn, entry.row)
	valueAxis, _ := excelize.CoordinatesToCellName(valueColumn, entry.row)
	refs := append([]FormulaReference{key}, input.References...)
	return entry.value, append(refs, FormulaReference{keySheet, keyAxis}, FormulaReference{valueSheet, valueAxis})
}

func (r *formulaResolver) lookupKey(ref FormulaReference, value string) string {
	kind, err := r.file.GetCellType(ref.Sheet, ref.Cell)
	if err != nil {
		return ""
	}
	switch kind {
	case excelize.CellTypeInlineString, excelize.CellTypeSharedString, excelize.CellTypeFormula:
		return "text:" + strings.ToLower(value)
	case excelize.CellTypeNumber, excelize.CellTypeUnset:
		if n, err := strconv.ParseFloat(value, 64); err == nil {
			return "number:" + strconv.FormatFloat(n, 'g', -1, 64)
		}
	case excelize.CellTypeBool:
		return "bool:" + value
	}
	return ""
}

func (r *formulaResolver) lookupIndex(span lookupRange) map[string]lookupRow {
	if index, ok := r.lookups[span]; ok {
		return index
	}
	index := map[string]lookupRow{}
	rows, err := r.file.Rows(span.sheet)
	if err != nil {
		return index
	}
	defer rows.Close()
	for n := 1; rows.Next() && (span.last == 0 || n <= span.last); n++ {
		if r.ctx.Err() != nil {
			return nil
		}
		if n < span.first {
			continue
		}
		values, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil
		}
		if len(values) < span.keyColumn || !usableFormulaValue(values[span.keyColumn-1]) {
			continue
		}
		axis, _ := excelize.CoordinatesToCellName(span.keyColumn, n)
		key := r.lookupKey(FormulaReference{span.sheet, axis}, values[span.keyColumn-1])
		if key == "" {
			continue
		}
		value := ""
		if len(values) >= span.valueColumn {
			value = values[span.valueColumn-1]
		}
		if at, found := index[key]; found {
			if at.value != value {
				at.conflicting = true
				index[key] = at
			}
			continue
		}
		index[key] = lookupRow{row: n, value: value}
	}
	if rows.Error() != nil {
		return nil
	}
	r.lookups[span] = index
	return index
}
