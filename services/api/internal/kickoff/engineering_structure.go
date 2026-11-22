package kickoff

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

// This is an index over already parsed cells, not a second spreadsheet parser.
// It stores coordinates/features only; original cell values stay in object storage.
type engineeringSample struct {
	Row   int    `json:"row"`
	Shape string `json:"shape"`
}

const engineeringStructureVersion = 7

type engineeringStructure struct {
	Version   int                 `json:"version"`
	Bounds    skill.SourceBounds  `json:"bounds"`
	Samples   []engineeringSample `json:"samples"`
	Anchors   []int               `json:"region_anchors,omitempty"`
	Uncovered []int               `json:"uncovered_native_rows,omitempty"`
}

var sourceDigits = regexp.MustCompile(`[0-9]+`)

var sourcePartToken = regexp.MustCompile(`^[A-Z]{1,8}[0-9][A-Z0-9-]{1,24}$`)
var sourceTechnicalHeader = regexp.MustCompile(`(?i)\b(port|interface|mac|vlan|vrf|optic|serial|length|power|subnet|address|height|rail|role|part)\b|端口|接口|光模块|型号|序列号|网段|长度|功率|柜高|安装面|管理地址|平面|轨道|角色`)

func engineeringRowShape(row ingestion.Row, repeatedParts []map[string]int) string {
	parts := []string{}
	for i, cell := range row.Cells {
		v := strings.TrimSpace(cell.Raw)
		if v == "" && cell.MergeAnchor != nil {
			parts = append(parts, fmt.Sprintf("%d:merged", i+1))
			continue
		}
		if v == "" && cell.Formula == "" {
			continue
		}
		kind := "text"
		if _, err := strconv.ParseFloat(v, 64); err == nil {
			kind = "number"
		}
		if cell.Formula != "" {
			kind = "formula"
		}
		if kind == "text" && len([]rune(v)) <= 64 {
			kind += ":" + sourceDigits.ReplaceAllString(strings.ToLower(v), "#")
		}
		if repeatedParts[i][v] > 1 {
			kind += ":" + v
		}
		parts = append(parts, fmt.Sprintf("%d:%s", i+1, kind))
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, ","))))
}

// A recognized table owns its mapped columns, not the whole sheet.
func outsideNativeLayout(row ingestion.Row, native map[int]bool) bool {
	if len(native) == 0 {
		return false
	}
	first, last := len(row.Cells)+1, 0
	for col := range native {
		first, last = min(first, col), max(last, col)
	}
	count, left, right, run := 0, 0, 0, 0
	nativeValue := false
	for i, cell := range row.Cells {
		if sourceCellValue(cell) == "" && cell.Formula == "" {
			run = 0
			continue
		}
		col := i + 1
		if native[col] {
			nativeValue = true
			run = 0
			continue
		}
		count++
		if i < len(row.Headers) && sourceTechnicalHeader.MatchString(row.Headers[i]) && !strings.Contains(row.Headers[i], "去重") {
			return true
		}
		run++
		if run >= 3 {
			return true
		}
		if col < first-1 {
			left++
		}
		if col > last+1 {
			right++
		}
	}
	return !nativeValue && count >= 3 || left >= 2 || right >= 2
}

func nativeSourceColumns(headers []string) map[int]bool {
	owned := map[int]bool{}
	layout := sourceLayoutFor(headers)
	if layout.kind != "" {
		for _, binding := range layout.bindings {
			owned[binding.Column] = true
		}
		for _, choices := range layout.endpoints {
			for _, binding := range choices {
				owned[binding.Column] = true
			}
		}
		if layout.sequence > 0 {
			owned[layout.sequence] = true
		}
	}
	for _, table := range workbookTabs(headers) {
		for _, binding := range table.bindings {
			owned[binding.Column] = true
		}
	}
	for col := range elevationHeaders(headers) {
		for c := col - 2; c <= col+2; c++ {
			owned[c] = true
		}
	}
	return owned
}

func indexEngineeringRows(rows []ingestion.Row) engineeringStructure {
	out := engineeringStructure{Version: engineeringStructureVersion}
	// A repeated part-like value can mark a configuration change. Single-use
	// identifiers retain their normalized shape and original evidence value.
	var repeatedParts []map[string]int
	for _, row := range rows {
		for len(repeatedParts) < len(row.Cells) {
			repeatedParts = append(repeatedParts, map[string]int{})
		}
		for i, cell := range row.Cells {
			value := strings.TrimSpace(cell.Raw)
			if sourcePartToken.MatchString(value) {
				repeatedParts[i][value]++
			}
		}
	}
	seen := map[string]bool{}
	selected := map[int]bool{}
	add := func(i int) {
		if i < 0 || i >= len(rows) || selected[rows[i].Number] {
			return
		}
		selected[rows[i].Number] = true
		out.Samples = append(out.Samples, engineeringSample{rows[i].Number, engineeringRowShape(rows[i], repeatedParts)})
	}
	var native map[int]bool
	layoutRanges := map[string]int{}
	if len(rows) > 0 {
		native = nativeSourceColumns(rows[0].Headers)
	}
	anchor := func(i int) {
		for j := i; j < min(i+2, len(rows)); j++ {
			add(j)
			out.Anchors = append(out.Anchors, rows[j].Number)
		}
	}
	priorUncovered := false
	rowIndexes := map[int]int{}
	for i, row := range rows {
		rowIndexes[row.Number] = i
		uncovered := outsideNativeLayout(row, native)
		if uncovered {
			out.Uncovered = append(out.Uncovered, row.Number)
		}
		if uncovered && !priorUncovered {
			anchor(i)
		}
		priorUncovered = uncovered
		cols := []int{}
		for j, cell := range row.Cells {
			if cell.Formula != "" {
				if span := layoutLookupRange(cell.Formula); span != "" {
					layoutRanges[span]++
				}
			}
			if sourceCellValue(cell) != "" || cell.MergeAnchor != nil {
				cols = append(cols, j+1)
			}
		}
		if len(cols) == 0 {
			continue
		}
		if out.Bounds.Start == 0 {
			out.Bounds.Start = row.Number
		}
		out.Bounds.End = row.Number
		out.Bounds.Columns = max(out.Bounds.Columns, len(row.Cells))
		n := len(out.Bounds.Spans)
		if n == 0 || out.Bounds.Spans[n-1].End+1 < row.Number {
			anchor(i)
		}
		if n > 0 && out.Bounds.Spans[n-1].End+1 == row.Number && out.Bounds.Spans[n-1].Width == len(row.Cells) && slices.Equal(out.Bounds.Spans[n-1].Columns, cols) {
			out.Bounds.Spans[n-1].End = row.Number
		} else {
			out.Bounds.Spans = append(out.Bounds.Spans, skill.SourceSpan{Start: row.Number, End: row.Number, Columns: cols, Width: len(row.Cells)})
		}
		shape := engineeringRowShape(row, repeatedParts)
		if !seen[shape] {
			seen[shape] = true
			add(i - 1)
			add(i)
			add(i + 1)
		}
	}
	for i := 1; i < len(out.Bounds.Spans); i++ {
		previous, current := out.Bounds.Spans[i-1], out.Bounds.Spans[i]
		if current.End > current.Start && len(current.Columns) >= 3 &&
			(current.Columns[0] != previous.Columns[0] || current.Width != previous.Width) {
			// Retain the boundary row and its first representative together.
			anchor(max(0, rowIndexes[current.Start]-1))
			anchor(rowIndexes[current.Start])
		}
	}
	add(0)
	add(len(rows) / 2)
	add(len(rows) - 1)
	for span, count := range layoutRanges {
		if count > 1 {
			out.Bounds.LayoutRanges = append(out.Bounds.LayoutRanges, span)
		}
	}
	slices.Sort(out.Bounds.LayoutRanges)
	sort.Slice(out.Samples, func(i, j int) bool { return out.Samples[i].Row < out.Samples[j].Row })
	return out
}

// Spread a bounded context across the whole source when its diversity exceeds
// one call's budget; report omitted examples rather than claiming full sampling.
func chooseEngineeringSamples(indexes []engineeringStructure, budget int) (map[int]bool, int) {
	seen := map[string]bool{}
	rows := map[int]bool{}
	anchors := map[int]bool{}
	for _, index := range indexes {
		for _, row := range index.Anchors {
			anchors[row] = true
			rows[row] = true
		}
		for i, sample := range index.Samples {
			if seen[sample.Shape] {
				continue
			}
			seen[sample.Shape] = true
			for n := max(0, i-1); n <= min(len(index.Samples)-1, i+1); n++ {
				rows[index.Samples[n].Row] = true
			}
		}
		if index.Bounds.Start > 0 {
			rows[index.Bounds.Start] = true
			rows[index.Bounds.End] = true
		}
	}
	chosen := map[int]bool{}
	if budget <= 0 {
		budget = len(rows)
	}
	spread := func(ordered []int) {
		sort.Ints(ordered)
		n := min(len(ordered), budget-len(chosen))
		for i := 0; i < n; i++ {
			at := i
			if len(ordered) > n && n > 1 {
				at = i * (len(ordered) - 1) / (n - 1)
			}
			chosen[ordered[at]] = true
		}
	}
	priority, ordered := []int{}, []int{}
	for row := range rows {
		if anchors[row] {
			priority = append(priority, row)
		} else {
			ordered = append(ordered, row)
		}
	}
	spread(priority)
	spread(ordered)
	return chosen, len(rows) - len(chosen)
}
