package kickoff

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	c "keel/services/api/internal/kickoffclient"
)

const maxOpticalScheduleCircuits = 50_000

// CVT tables use an exact first-row schema and literal cell values. Skip the
// diagrams and other report sheets when the whole engineering workbook is returned.
func readCVTWorksheets(ctx context.Context, path string) (map[string]*resourceTable, error) {
	book, err := excelize.OpenFile(path, excelize.Options{RawCellValue: true, UnzipSizeLimit: 256 << 20, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		return nil, err
	}
	defer book.Close()
	result := map[string]*resourceTable{}
	for _, name := range book.GetSheetList() {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "nodes", "links", "patch":
			table, err := readCVTSheet(ctx, book, name)
			if err != nil {
				return nil, err
			}
			result[name] = table
		}
	}
	return result, nil
}

func readCVTSheet(ctx context.Context, book *excelize.File, name string) (*resourceTable, error) {
	rows, err := book.Rows(name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	table := &resourceTable{Section: name}
	for number := 1; rows.Next(); number++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		values, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(values, func(s string) bool { return strings.TrimSpace(s) != "" }) {
			continue
		}
		if table.Headers == nil {
			table.Headers = values
			continue
		}
		table.Rows = append(table.Rows, values)
		table.RowNumbers = append(table.RowNumbers, number)
	}
	return table, rows.Error()
}

type cvtTable struct {
	*resourceTable
	columns map[string]int
}

func indexCVTTable(table *resourceTable) *cvtTable {
	out := &cvtTable{resourceTable: table, columns: make(map[string]int, len(table.Headers))}
	for col, label := range table.Headers {
		key := strings.ToLower(strings.TrimSpace(label))
		if _, exists := out.columns[key]; exists {
			out.columns[key] = -1
		} else {
			out.columns[key] = col
		}
	}
	return out
}

type cvtRow struct {
	table *cvtTable
	index int
}

func (r cvtRow) field(name string) string {
	col, ok := r.table.columns[strings.ToLower(name)]
	if !ok || col < 0 || col >= len(r.table.Rows[r.index]) {
		return ""
	}
	return strings.TrimSpace(r.table.Rows[r.index][col])
}

func (r cvtRow) reference() string {
	line := r.index + 2
	if r.index < len(r.table.RowNumbers) {
		line = r.table.RowNumbers[r.index]
	}
	return fmt.Sprintf("%s!%d", r.table.Section, line)
}

func (r cvtRow) fail(message string) error { return fmt.Errorf("%s — %s", r.reference(), message) }

func cvtRows(table *cvtTable, fields ...string) ([]cvtRow, error) {
	if table == nil {
		return nil, nil
	}
	for _, header := range table.Headers {
		key := strings.ToLower(strings.TrimSpace(header))
		if key != "" && table.columns[key] < 0 {
			return nil, fmt.Errorf("%s — duplicate column %s", table.Section, header)
		}
	}
	for _, name := range fields {
		if col, ok := table.columns[strings.ToLower(name)]; !ok || col < 0 {
			return nil, fmt.Errorf("%s — column %s must appear once", table.Section, name)
		}
	}
	out := make([]cvtRow, 0, len(table.Rows))
	for index, row := range table.Rows {
		if slices.ContainsFunc(row, func(cell string) bool { return strings.TrimSpace(cell) != "" }) {
			out = append(out, cvtRow{table, index})
		}
	}
	return out, nil
}

type cvtMaterials struct {
	kinds map[uuid.UUID]cm.CmdbModelType
	parts map[uuid.UUID]string
	byPN  map[string][]uuid.UUID
}

func cvtMaterialKey(kind cm.CmdbModelType, pn string) string {
	return string(kind) + "\x00" + strings.ToUpper(strings.TrimSpace(pn))
}

func (m cvtMaterials) resolve(r cvtRow, kind cm.CmdbModelType, pn, revision string) (uuid.UUID, error) {
	if revision != "" {
		id, err := uuid.Parse(revision)
		if err != nil || m.kinds[id] != kind {
			return uuid.Nil, r.fail("select a published " + string(kind) + " revision")
		}
		if pn != "" && !strings.EqualFold(m.parts[id], pn) {
			return uuid.Nil, r.fail("part number and published revision differ: " + pn)
		}
		return id, nil
	}
	if ids := m.byPN[cvtMaterialKey(kind, pn)]; pn != "" && len(ids) == 1 {
		return ids[0], nil
	}
	return uuid.Nil, r.fail("missing or ambiguous " + string(kind) + " part number: " + pn + "; enter its exact catalog revision")
}

func (s *Service) cvtMaterials(r *http.Request, tables map[string]*cvtTable) (cvtMaterials, error) {
	reader, ok := s.CMDB.(interface {
		PlanningInterconnects(context.Context, iam.Principal, []uuid.UUID) ([]cm.CmdbModelRevision, map[uuid.UUID]cm.CmdbModelType, map[uuid.UUID]string, error)
	})
	if !ok {
		return cvtMaterials{}, iam.Unavailable
	}
	pinned := map[uuid.UUID]bool{}
	for _, table := range []*cvtTable{tables["links"], tables["patch"]} {
		if table == nil {
			continue
		}
		for index := range table.Rows {
			row := cvtRow{table, index}
			for _, column := range []string{"Keel-Cable-Revision", "Keel-A-Optic-Revision", "Keel-Z-Optic-Revision"} {
				if id, err := uuid.Parse(row.field(column)); err == nil {
					pinned[id] = true
				}
			}
		}
	}
	ids := make([]uuid.UUID, 0, len(pinned))
	for id := range pinned {
		ids = append(ids, id)
	}
	catalog, kinds, _, err := reader.PlanningInterconnects(r.Context(), *iam.Current(r), ids)
	if err != nil {
		return cvtMaterials{}, err
	}
	m := cvtMaterials{kinds: kinds, parts: map[uuid.UUID]string{}, byPN: map[string][]uuid.UUID{}}
	for _, rev := range catalog {
		pn, _ := planning.Ext(rev)["manufacturer_part_number"].(string)
		pn = strings.TrimSpace(pn)
		if pn != "" {
			m.parts[rev.ModelRevisionId] = pn
			key := cvtMaterialKey(kinds[rev.ModelRevisionId], pn)
			m.byPN[key] = append(m.byPN[key], rev.ModelRevisionId)
		}
	}
	return m, nil
}

type cvtTerminal struct {
	device, port string
	channel      string
}

func cvtPatchTerminal(row cvtRow, number string, nodes map[string]string) cvtTerminal {
	side := "Termination-" + number + "-"
	name := row.field(side + "Name")
	return cvtTerminal{
		device:  cvtFirst(row.field(side+"Keel-Device-Key"), nodes[name], name),
		port:    cvtFirst(row.field(side+"Keel-Port"), row.field(side+"Port")),
		channel: row.field(side + "Keel-Channel"),
	}
}

func cvtFirst(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func cvtOptic(row cvtRow, side string, m cvtMaterials) (*c.KickoffOpticalShuffleOptic, error) {
	pn, pinned := row.field(side+"-Module-PN"), row.field("Keel-"+side+"-Optic-Revision")
	if pn == "" && pinned == "" {
		return nil, nil
	}
	id, err := m.resolve(row, "optic", pn, pinned)
	if err != nil {
		return nil, err
	}
	connector, _ := strconv.Atoi(row.field("Keel-" + side + "-Optic-Connector"))
	channel, _ := strconv.Atoi(row.field("Keel-" + side + "-Optic-Channel"))
	if connector < 1 || channel < 1 || channel > 64 {
		return nil, row.fail(side + " optic requires its exact connector ordinal and optical channel")
	}
	return &c.KickoffOpticalShuffleOptic{ModelRevisionId: id, ConnectorOrdinal: connector, OpticalChannel: channel}, nil
}

func normalizeCVT(tables map[string]*cvtTable, materials cvtMaterials) ([]c.KickoffOpticalShuffleRoute, error) {
	if tables["nodes"] == nil || tables["links"] == nil {
		return nil, fmt.Errorf("CVT workbook requires Nodes and Links sheets")
	}
	nodes, err := cvtRows(tables["nodes"], "NodeName")
	if err != nil {
		return nil, err
	}
	links, err := cvtRows(tables["links"], "A-Node", "A-Port", "Z-Node", "Z-Port", "Protocol", "Plane", "Keel-Purpose", "Keel-Line-Rate-Bps")
	if err != nil {
		return nil, err
	}
	patches, err := cvtRows(tables["patch"], "Circuit-ID", "Segment-Index", "Termination-1-Name", "Termination-1-Port", "Termination-2-Name", "Termination-2-Port")
	if err != nil {
		return nil, err
	}
	deviceKeys := make(map[string]string, len(nodes))
	for _, row := range nodes {
		name := row.field("NodeName")
		if name == "" || deviceKeys[name] != "" {
			return nil, row.fail("NodeName is missing or duplicated")
		}
		deviceKeys[name] = cvtFirst(row.field("Keel-Device-Key"), name)
	}
	circuits := make(map[string]bool, len(links))
	var selected []cvtRow
	for _, row := range links {
		id := row.field("Circuit-ID")
		compute := strings.EqualFold(row.field("Keel-Purpose"), "compute")
		if id != "" {
			if _, exists := circuits[id]; exists {
				return nil, row.fail("duplicate Circuit-ID " + id)
			}
			circuits[id] = compute
		}
		if compute {
			selected = append(selected, row)
		}
	}
	if len(selected) == 0 || len(selected) > maxOpticalScheduleCircuits {
		return nil, fmt.Errorf("Links requires 1–50,000 circuits marked Keel-Purpose=compute")
	}
	segments := make(map[string]map[int]cvtRow)
	for _, row := range patches {
		id := row.field("Circuit-ID")
		compute, exists := circuits[id]
		if !exists {
			return nil, row.fail("Patch Circuit-ID has no matching Links row: " + id)
		}
		if !compute {
			continue
		}
		n, _ := strconv.Atoi(row.field("Segment-Index"))
		if n < 1 || n > 5 {
			return nil, row.fail("Segment-Index must be 1–5")
		}
		if segments[id] == nil {
			segments[id] = map[int]cvtRow{}
		}
		if _, duplicate := segments[id][n]; duplicate {
			return nil, row.fail("duplicate Segment-Index for " + id)
		}
		segments[id][n] = row
	}
	out := make([]c.KickoffOpticalShuffleRoute, 0, len(selected))
	for _, row := range selected {
		route, err := cvtRoute(row, segments[row.field("Circuit-ID")], deviceKeys, materials)
		if err != nil {
			return nil, err
		}
		out = append(out, route)
	}
	return out, nil
}

func cvtRoute(row cvtRow, segments map[int]cvtRow, nodes map[string]string, m cvtMaterials) (c.KickoffOpticalShuffleRoute, error) {
	reference := row.reference()
	route := c.KickoffOpticalShuffleRoute{SourceRef: &reference}
	route.SourceDevice, route.DestinationDevice = nodes[row.field("A-Node")], nodes[row.field("Z-Node")]
	route.SourcePort = cvtFirst(row.field("Keel-A-Port"), row.field("A-Port"))
	route.DestinationPort = cvtFirst(row.field("Keel-Z-Port"), row.field("Z-Port"))
	plane, rail := row.field("Plane"), row.field("Rail")
	rate, _ := strconv.ParseInt(row.field("Keel-Line-Rate-Bps"), 10, 64)
	if route.SourceDevice == "" || route.DestinationDevice == "" || route.SourcePort == "" || route.DestinationPort == "" ||
		!strings.EqualFold(row.field("Protocol"), "ethernet") || plane == "" || rate <= 0 {
		return route, row.fail("compute circuit needs Ethernet, declared Nodes, exact ports, Plane and Keel-Line-Rate-Bps")
	}
	route.PlannedCompute = &struct {
		LineRateBps int64   `json:"line_rate_bps"`
		Plane       string  `json:"plane"`
		Rail        *string `json:"rail,omitempty"`
	}{LineRateBps: rate, Plane: plane}
	if rail != "" {
		route.PlannedCompute.Rail = &rail
	}
	var err error
	if route.SourceOptic, err = cvtOptic(row, "A", m); err != nil {
		return route, err
	}
	if route.DestinationOptic, err = cvtOptic(row, "Z", m); err != nil {
		return route, err
	}
	route.Panels = []c.KickoffOpticalShuffleHop{}
	if len(segments) == 0 {
		if row.field("Shuffle-ID") != "" {
			return route, row.fail("Shuffle-ID requires its Patch segments")
		}
		id, err := m.resolve(row, "cable", row.field("Cable-PN"), row.field("Keel-Cable-Revision"))
		route.CableModelRevisionIds = []uuid.UUID{id}
		return route, err
	}
	if len(segments) < 2 {
		return route, row.fail("passive circuit requires at least two Patch segments")
	}
	var previous cvtTerminal
	for sequence := 1; sequence <= len(segments); sequence++ {
		segment, ok := segments[sequence]
		if !ok {
			return route, row.fail("nonconsecutive Patch segment numbers")
		}
		a, b := cvtPatchTerminal(segment, "1", nodes), cvtPatchTerminal(segment, "2", nodes)
		if a.device == "" || b.device == "" || a.port == "" || b.port == "" {
			return route, segment.fail("each termination needs a device and port")
		}
		if sequence == 1 && (a.device != route.SourceDevice || a.port != route.SourcePort) ||
			sequence == len(segments) && (b.device != route.DestinationDevice || b.port != route.DestinationPort) {
			return route, segment.fail("outer Patch endpoints disagree with Links")
		}
		if sequence > 1 {
			ingress, _ := strconv.Atoi(previous.channel)
			egress, _ := strconv.Atoi(a.channel)
			if previous.device != a.device || ingress < 1 || ingress > 64 || egress < 1 || egress > 64 {
				return route, segment.fail("adjacent Patch segments need the same panel and explicit ingress/egress channels")
			}
			route.Panels = append(route.Panels, c.KickoffOpticalShuffleHop{
				DeviceKey: a.device,
				Ingress:   c.CmdbOpticalShuffleChannel{PortTemplatePath: previous.port, Channel: ingress},
				Egress:    &c.CmdbOpticalShuffleChannel{PortTemplatePath: a.port, Channel: egress},
			})
		}
		id, err := m.resolve(segment, "cable", segment.field("Cable-PN"), segment.field("Keel-Cable-Revision"))
		if err != nil {
			return route, err
		}
		route.CableModelRevisionIds = append(route.CableModelRevisionIds, id)
		previous = b
	}
	return route, nil
}
