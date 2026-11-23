package ingestion

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"gopkg.in/yaml.v3"
)

type Cell struct {
	Raw     string
	Locator map[string]any
	Formula string
	Hidden  bool
	// MergeAnchor is source evidence, not an implicit value for this cell.
	MergeAnchor   *Cell          `json:",omitempty"`
	FormulaResult *FormulaResult `json:",omitempty"`
}
type Row struct {
	Section  string
	Number   int
	Headers  []string
	Cells    []Cell
	Metadata map[string]any
}
type Emit func(Row) error

var ErrUnsupported = errors.New("UNSUPPORTED_FORMAT")

func ParserRevision(filename string) string {
	// Older stream producers could report a completed prefix after a yield.
	// A reprocess rereads those sources once before reusing their slices.
	const streamRevision = "+keel-stream.2"
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".xlsx":
		return "excelize/2.10.1+keel-sheet.5"
	case ".csv", ".json":
		return "go/" + runtime.Version() + streamRevision
	case ".yaml", ".yml":
		return "yaml.v3/3.0.1" + streamRevision
	case ".pdf":
		return "poppler/25.04.0" + streamRevision
	default:
		return ""
	}
}

// Stream Rows 到持久化分块；只缓存一行。PDF 仅提供页级证据，不猜表格边界。
func Parse(ctx context.Context, path, filename string, emit Emit) error {
	return ParseFrom(ctx, path, filename, 0, emit)
}

// ParseFrom resumes at an emitted row checkpoint across sections, retaining
// the original header and merge provenance at the resume boundary.
func ParseFrom(ctx context.Context, path, filename string, processed int, emit Emit) (err error) {
	// 第三方解析器对畸形文档的 panic 仅隔离当前文件，不让 worker 退出。
	defer func() {
		if recover() != nil {
			err = errors.New("MALFORMED_DOCUMENT")
		}
	}()
	version := ParserRevision(filename)
	ext := strings.ToLower(filepath.Ext(filename))
	originalEmit := emit
	emit = func(row Row) error {
		if ext != ".xlsx" && processed > 0 {
			processed--
			return nil
		}
		if row.Metadata == nil {
			row.Metadata = map[string]any{}
		}
		row.Metadata["parser_revision"] = version
		return originalEmit(row)
	}
	switch ext {
	case ".csv":
		return parseCSV(ctx, path, emit)
	case ".xlsx":
		return readXLSX(ctx, path, true, processed, emit)
	case ".json", ".yaml", ".yml":
		return parseStructured(ctx, path, strings.ToLower(filepath.Ext(filename)), emit)
	case ".pdf":
		return parsePDF(ctx, path, emit)
	default:
		return ErrUnsupported
	}
}
func parseCSV(ctx context.Context, path string, emit Emit) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	br := bufio.NewReader(f)
	prefix, _ := br.Peek(3)
	if string(prefix) == "\xef\xbb\xbf" {
		br.Discard(3)
	}
	first, _ := br.Peek(4096)
	delim := csvDelimiter(string(first))
	r := csv.NewReader(br)
	r.Comma = delim
	r.FieldsPerRecord = -1
	headers, e := r.Read()
	if e != nil {
		return fmt.Errorf("CSV_HEADER: %w", e)
	}
	for i := range headers {
		headers[i] = strings.TrimSpace(headers[i])
		if !utf8.ValidString(headers[i]) || strings.ContainsRune(headers[i], 0) {
			return errors.New("CSV_ENCODING_UTF8_REQUIRED")
		}
	}
	if len(headers) > 200 {
		return errors.New("COLUMN_LIMIT")
	}
	for n := 2; ; n++ {
		if e = ctx.Err(); e != nil {
			return e
		}
		values, e := r.Read()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return fmt.Errorf("CSV_ROW_%d: %w", n, e)
		}
		if n > 100001 {
			return errors.New("ROW_LIMIT")
		}
		row := Row{Section: "CSV", Number: n, Headers: headers, Metadata: map[string]any{"delimiter": string(delim), "header_values": headers, "header_row": 1}}
		for i, v := range values {
			if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
				return errors.New("CSV_ENCODING_UTF8_REQUIRED")
			}
			row.Cells = append(row.Cells, Cell{Raw: v, Locator: map[string]any{"kind": "csv", "row": csvLine(r, i), "column": fmt.Sprint(i + 1)}})
		}
		if e = emit(row); e != nil {
			return e
		}
	}
}

type xlsxMergeSpan struct {
	firstColumn, lastColumn int
	firstRow, lastRow       int
	anchor                  *Cell
}

func (span *xlsxMergeSpan) child(column, row int) bool {
	return span != nil && (column != span.firstColumn || row != span.firstRow)
}

func readXLSX(ctx context.Context, path string, withHeaders bool, processed int, emit Emit) error {
	f, e := excelize.OpenFile(path, excelize.Options{RawCellValue: true, UnzipSizeLimit: 256 << 20, UnzipXMLSizeLimit: 16 << 20})
	if e != nil {
		return e
	}
	defer f.Close()
	formulas := newFormulaResolver(ctx, f)
	for _, sheet := range f.GetSheetList() {
		pictureCells, pictureErr := f.GetPictureCells(sheet)
		rows, e := f.Rows(sheet)
		if e != nil {
			return e
		}
		headers := []string{}
		n := 0
		headerRow := 0
		merged, e := f.GetMergeCells(sheet, true)
		if e != nil {
			rows.Close()
			return e
		}
		ranges := []string{}
		starts := make(map[int][]xlsxMergeSpan)
		var active []xlsxMergeSpan
		mergeAt := func(column int) *xlsxMergeSpan {
			// Excelize normalizes overlapping ranges. The active spans on a row
			// are disjoint and ordered by column.
			i := sort.Search(len(active), func(i int) bool { return active[i].lastColumn >= column })
			if i == len(active) || active[i].firstColumn > column {
				return nil
			}
			return &active[i]
		}
		for _, m := range merged {
			first, last := m.GetStartAxis(), m.GetEndAxis()
			ranges = append(ranges, first+":"+last)
			x1, y1, _ := excelize.CellNameToCoordinates(first)
			x2, y2, _ := excelize.CellNameToCoordinates(last)
			if x1 > 0 && y1 > 0 && x2 >= x1 && y2 >= y1 {
				starts[y1] = append(starts[y1], xlsxMergeSpan{firstColumn: x1, lastColumn: x2, firstRow: y1, lastRow: y2})
			}
		}
		visible, _ := f.GetSheetVisible(sheet)
		visibleColumns := map[int]bool{}
		for rows.Next() {
			n++
			if e = ctx.Err(); e != nil {
				rows.Close()
				return e
			}
			if n > 100001 {
				rows.Close()
				return errors.New("ROW_LIMIT")
			}
			vals, e := rows.Columns(excelize.Options{RawCellValue: true})
			if e != nil {
				rows.Close()
				return e
			}
			active = slices.DeleteFunc(active, func(span xlsxMergeSpan) bool { return n > span.lastRow })
			starting := starts[n]
			if len(starting) > 0 {
				active = append(active, starting...)
				slices.SortFunc(active, func(a, b xlsxMergeSpan) int { return a.firstColumn - b.firstColumn })
				delete(starts, n)
			}
			// A formatted blank tail must not make a narrow table exceed the
			// limit. Preserve formula-only cells and every physical column index.
			for len(vals) > 200 && strings.TrimSpace(vals[len(vals)-1]) == "" {
				column := len(vals)
				if !mergeAt(column).child(column, n) {
					axis, _ := excelize.CoordinatesToCellName(column, n)
					formula, err := f.GetCellFormula(sheet, axis)
					if err != nil {
						rows.Close()
						return err
					}
					if formula != "" {
						break
					}
				}
				vals = vals[:column-1]
			}
			if len(vals) == 0 && withHeaders {
				continue
			}
			// Row iteration omits trailing blank cells. A merged owner can
			// occupy one of these columns while another column supplies the port.
			if len(vals) > 0 {
				width := len(vals)
				for _, span := range active {
					if span.anchor != nil && span.firstColumn <= 200 {
						width = max(width, span.firstColumn)
					}
				}
				vals = append(vals, make([]string, width-len(vals))...)
			}
			if len(vals) > 200 {
				rows.Close()
				return errors.New("COLUMN_LIMIT")
			}
			isHeader := withHeaders && len(headers) == 0
			if isHeader {
				for _, v := range vals {
					headers = append(headers, strings.TrimSpace(v))
				}
				headerRow = n
			}
			skip := !isHeader && processed > 0
			if skip {
				processed--
				if len(starting) == 0 {
					continue
				}
			}
			row := Row{Section: sheet, Number: n, Headers: headers, Metadata: map[string]any{"merged_ranges": ranges, "sheet_hidden": !visible, "header_row": headerRow, "header_values": headers, "embedded_picture_cells": pictureCells, "embedded_picture_inspection_failed": pictureErr != nil}}
			rv, _ := f.GetRowVisible(sheet, n)
			for i, v := range vals {
				column := i + 1
				span := mergeAt(column)
				mergedChild := span.child(column, n)
				// 只有单列纵向合并能提供分组字段的来源。保留标题及画布合并块的范围。
				anchorCell := !isHeader && span != nil && !mergedChild && span.firstColumn == span.lastColumn && span.lastRow > n
				if skip && !anchorCell {
					continue
				}
				axis, _ := excelize.CoordinatesToCellName(column, n)
				var formula string
				// Excelize redirects a merged child to its top-left formula.
				// Read the formula once at that cell, with its original position.
				if !mergedChild {
					formula, e = f.GetCellFormula(sheet, axis)
					if e != nil {
						rows.Close()
						return e
					}
				}
				cv, known := visibleColumns[i+1]
				if !known {
					col, _ := excelize.ColumnNumberToName(i + 1)
					cv, _ = f.GetColVisible(sheet, col)
					visibleColumns[i+1] = cv
				}
				cell := Cell{Raw: v, Formula: formula, Hidden: !visible || !rv || !cv, Locator: map[string]any{"kind": "spreadsheet", "sheet": sheet, "cell_range": axis}}
				formulas.fill(sheet, axis, &cell)
				if anchorCell {
					anchor := cell
					span.anchor = &anchor
				} else if mergedChild && strings.TrimSpace(v) == "" {
					cell.MergeAnchor = span.anchor
				}
				row.Cells = append(row.Cells, cell)
			}
			if skip {
				continue
			}
			if isHeader {
				continue
			}
			if e = emit(row); e != nil {
				rows.Close()
				return e
			}
		}
		e = rows.Error()
		rows.Close()
		if e != nil {
			return e
		}
	}
	return nil
}
func parseStructured(ctx context.Context, path, ext string, emit Emit) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	output := func(v any, n int, loc string) error {
		m, ok := v.(map[string]any)
		if !ok {
			return errors.New("STRUCTURED_OBJECT_ROWS_REQUIRED")
		}
		headers := make([]string, 0, len(m))
		for k := range m {
			headers = append(headers, k)
		}
		sort.Strings(headers)
		row := Row{Section: "records", Number: n, Headers: headers, Metadata: map[string]any{}}
		kind := "json"
		if ext != ".json" {
			kind = "yaml"
		}
		for _, k := range headers {
			value := m[k]
			s, ok := value.(string)
			if !ok {
				b, _ := json.Marshal(value)
				s = string(b)
			}
			row.Cells = append(row.Cells, Cell{Raw: s, Locator: map[string]any{"kind": kind, "path": loc + "[" + fmt.Sprintf("%q", k) + "]"}})
		}
		return emit(row)
	}
	if ext == ".json" {
		d := json.NewDecoder(f)
		d.UseNumber()
		t, e := d.Token()
		if e != nil {
			return e
		}
		if t != json.Delim('[') {
			return errors.New("JSON_ARRAY_REQUIRED")
		}
		n := 0
		for d.More() {
			if e = ctx.Err(); e != nil {
				return e
			}
			n++
			if n > 100000 {
				return errors.New("ROW_LIMIT")
			}
			var v any
			if e = d.Decode(&v); e != nil {
				return e
			}
			if e = output(v, n, fmt.Sprintf("$[%d]", n-1)); e != nil {
				return e
			}
		}
		if _, e = d.Token(); e != nil {
			return e
		}
		var extra any
		if e = d.Decode(&extra); e != io.EOF {
			return errors.New("JSON_TRAILING_CONTENT")
		}
		return nil
	}
	var rows []map[string]any
	d := yaml.NewDecoder(f)
	if e = d.Decode(&rows); e != nil {
		return e
	}
	if len(rows) > 100000 {
		return errors.New("ROW_LIMIT")
	}
	for i, v := range rows {
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = output(v, i+1, fmt.Sprintf("$[%d]", i)); e != nil {
			return e
		}
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return errors.New("YAML_MULTIPLE_DOCUMENTS_UNSUPPORTED")
	}
	return nil
}
func parsePDF(ctx context.Context, path string, emit Emit) error {
	cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", path, "-")
	out, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return errors.New("PDF_PARSER_UNAVAILABLE")
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	limited := &io.LimitedReader{R: out, N: 32<<20 + 1}
	reader := bufio.NewReader(limited)
	found := false
	for page := 1; ; page++ {
		body, e := reader.ReadString('\f')
		if limited.N == 0 {
			return errors.New("PDF_TEXT_LIMIT")
		}
		if strings.TrimSpace(body) != "" {
			found = true
			if err := emit(Row{Section: fmt.Sprintf("Page %d", page), Number: page, Headers: []string{"document_text"}, Cells: []Cell{{Raw: body, Locator: map[string]any{"kind": "pdf", "page": page}}}, Metadata: map[string]any{"requires_mapping": true}}); err != nil {
				return err
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if page > 10000 {
			return errors.New("PAGE_LIMIT")
		}
	}
	if e = cmd.Wait(); e != nil {
		return errors.New("PDF_EXTRACTION_FAILED")
	}
	if !found {
		return ErrUnsupported
	}
	return nil
}

// Explain parser locations without exposing internal SQL, temporary paths or a stack trace.
func ErrorSummary(err error) string {
	var csvError *csv.ParseError
	if errors.As(err, &csvError) {
		return fmt.Sprintf("CSV row %d, byte %d: %s", csvError.Line, csvError.Column, csvError.Err.Error())
	}
	var jsonError *json.SyntaxError
	if errors.As(err, &jsonError) {
		return fmt.Sprintf("JSON byte %d: %s", jsonError.Offset, jsonError.Error())
	}
	if strings.HasPrefix(err.Error(), "yaml:") {
		return err.Error()
	}
	switch err.Error() {
	case "ROW_LIMIT", "COLUMN_LIMIT", "CSV_ENCODING_UTF8_REQUIRED", "JSON_ARRAY_REQUIRED", "STRUCTURED_OBJECT_ROWS_REQUIRED", "JSON_TRAILING_CONTENT", "PDF_TEXT_LIMIT", "PDF_PARSER_UNAVAILABLE", "PDF_EXTRACTION_FAILED", "MALFORMED_DOCUMENT":
		return err.Error()
	}
	return "Source could not be parsed. Check the file format and structure."
}

// Evaluate CSV syntax, not separator counts inside quoted descriptions.
func csvDelimiter(sample string) rune {
	best, score := ',', 0
	for _, delimiter := range []rune{',', '\t', ';'} {
		reader := csv.NewReader(strings.NewReader(sample))
		reader.Comma = delimiter
		reader.FieldsPerRecord = -1
		first, err := reader.Read()
		if err != nil || len(first) <= 1 {
			continue
		}
		consistent := 1
		for i := 0; i < 4; i++ {
			row, err := reader.Read()
			if err != nil {
				break
			}
			if len(row) != len(first) {
				consistent = 0
				break
			}
			consistent++
		}
		if consistent*len(first) > score {
			score = consistent * len(first)
			best = delimiter
		}
	}
	return best
}
func csvLine(reader *csv.Reader, column int) int { line, _ := reader.FieldPos(column); return line }
