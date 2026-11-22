package ingestion

import (
	"regexp"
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
	file  *excelize.File
	cache map[FormulaReference]FormulaResult
}

var scalarReference = regexp.MustCompile(`^(?:(?:'((?:[^']|'')+)'|([^'!()]+))!)?(\$?[A-Za-z]{1,3}\$?[1-9][0-9]{0,6})$`)

func newFormulaResolver(f *excelize.File) *formulaResolver {
	return &formulaResolver{file: f, cache: map[FormulaReference]FormulaResult{}}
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
	match := scalarReference.FindStringSubmatch(expression)
	if len(match) == 0 || strings.ContainsAny(expression, "[]") {
		return result
	}
	target := FormulaReference{Sheet: cell.Sheet, Cell: strings.ToUpper(strings.ReplaceAll(match[3], "$", ""))}
	if match[1] != "" {
		target.Sheet = strings.ReplaceAll(match[1], "''", "'")
	} else if match[2] != "" {
		target.Sheet = strings.TrimSpace(match[2])
	}
	value, err := r.file.GetCellValue(target.Sheet, target.Cell, excelize.Options{RawCellValue: true})
	if err != nil {
		return result
	}
	refFormula, err := r.file.GetCellFormula(target.Sheet, target.Cell)
	if err != nil {
		return result
	}
	referenced := r.resolve(target, value, refFormula, visiting)
	result.References = append([]FormulaReference{target}, referenced.References...)
	if referenced.Resolved != "" {
		result.Resolved, result.Status = referenced.Resolved, "local_reference"
	}
	return result
}
