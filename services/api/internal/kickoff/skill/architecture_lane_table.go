package skill

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

// AI identifies the meaning of approved source columns; the actual coordinates
// come from the cells on the cited pages, never from a model's sequence completion.
type SourceLaneTable struct {
	Pages   []int             `json:"pages"`
	Columns map[string]string `json:"columns"`
}

func readSourceLaneTable(table SourceLaneTable, source map[int]string, planes, rails int) ([]c.KickoffReferenceTrayLane, error) {
	fields := []string{"plane", "rail", "cage", "mpo", "lane", "cx9", "gpu"}
	cells := func(line, separator string) []string {
		line = strings.Trim(strings.TrimSpace(line), "|")
		row := strings.Split(line, separator)
		for i, cell := range row {
			row[i] = strings.TrimSpace(cell)
		}
		return row
	}
	rows := make(map[[2]int]c.KickoffReferenceTrayLane)
	ports := make(map[[2]int][2]int)
	for _, page := range table.Pages {
		var columns []int
		var separator string
		for _, line := range strings.Split(source[page], "\n") {
			sep := ""
			for _, delimiter := range []string{"|", "\t", ","} {
				if strings.Count(line, delimiter) >= len(fields)-1 {
					sep = delimiter
					break
				}
			}
			if sep == "" {
				columns = nil
				continue
			}
			values := cells(line, sep)
			var header []int
			for _, field := range fields {
				name := table.Columns[field]
				i := slices.Index(values, name)
				if name == "" || i < 0 || slices.Contains(header, i) {
					break
				}
				header = append(header, i)
			}
			if len(header) == len(fields) {
				columns, separator = header, sep
				continue
			}
			if columns == nil || sep != separator || strings.Trim(line, " \t|:-") == "" {
				continue
			}
			var x [7]int
			for i, col := range columns {
				if col >= len(values) {
					return nil, fmt.Errorf("lane table on page %d: missing column %s", page, fields[i])
				}
				n, err := strconv.Atoi(values[col])
				if err != nil || n < 1 {
					return nil, fmt.Errorf("lane table on page %d: expected a positive coordinate in %s", page, fields[i])
				}
				x[i] = n
			}
			key, port := [2]int{x[0], x[1]}, [2]int{x[2], x[4]}
			if _, ok := rows[key]; ok || x[0] > planes || x[1] > rails {
				return nil, fmt.Errorf("duplicate or out-of-range plane/rail %v on page %d", key, page)
			}
			if _, ok := ports[port]; ok {
				return nil, fmt.Errorf("repeated cage/lane %v on page %d", port, page)
			}
			rows[key] = c.KickoffReferenceTrayLane{Plane: x[0], Rail: x[1], Cage: x[2], Mpo: x[3], Lane: x[4], Cx9: x[5], Gpu: x[6]}
			ports[port] = key
		}
	}
	if len(rows) != planes*rails || len(rows) == 0 {
		return nil, fmt.Errorf("approved lane table covers %d of %d plane/rail pairs on pages %v", len(rows), planes*rails, table.Pages)
	}
	lanes := make([]c.KickoffReferenceTrayLane, 0, len(rows))
	for plane := 1; plane <= planes; plane++ {
		for rail := 1; rail <= rails; rail++ {
			lanes = append(lanes, rows[[2]int{plane, rail}])
		}
	}
	return lanes, nil
}
