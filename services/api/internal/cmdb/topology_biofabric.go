package cmdb

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
)

const bioFabricExceptionPageSize = 25

func bioFabricExceptionID(record api.TopologyBioFabricException) uuid.UUID {
	if record.CableId != nil {
		return *record.CableId
	}
	return *record.ConnectionId
}

type bioFabricCache struct {
	mu      sync.Mutex
	entries map[string]*bioFabricLayout
	order   []string
}

func (c *bioFabricCache) get(key string) *bioFabricLayout {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.entries[key]
}

func (c *bioFabricCache) put(key string, layout *bioFabricLayout) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]*bioFabricLayout)
	}
	if c.entries[key] != nil {
		return
	}
	if len(c.order) == 8 {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
	c.entries[key] = layout
	c.order = append(c.order, key)
}

type bioFabricGroup struct {
	Cable      *uuid.UUID `json:"cable"`
	Connection *uuid.UUID `json:"connection"`
	A          *uuid.UUID `json:"a"`
	B          *uuid.UUID `json:"b"`
	ALabel     string     `json:"a_label"`
	BLabel     string     `json:"b_label"`
	Plane      *string    `json:"plane"`
	Count      int        `json:"n"`
	Complete   int        `json:"complete"`
	Pairs      int        `json:"pairs"`
	KnownPorts int        `json:"known_ports"`
}

type bioFabricLayout struct {
	rows           []api.TopologyBioFabricRow
	columns        []api.TopologyBioFabricColumn
	exceptions     []api.TopologyBioFabricException
	overview       []api.TopologyBioFabricExtent
	rowByDevice    map[uuid.UUID]int
	columnByCable  map[uuid.UUID]int
	recordsByCable map[uuid.UUID]int
	exceptionByID  map[uuid.UUID]int
	incidents      map[uuid.UUID][]int
	records        int
	included       int
}

func buildBioFabric(groups []bioFabricGroup) *bioFabricLayout {
	layout := &bioFabricLayout{
		rowByDevice:    make(map[uuid.UUID]int),
		columnByCable:  make(map[uuid.UUID]int),
		recordsByCable: make(map[uuid.UUID]int),
		exceptionByID:  make(map[uuid.UUID]int),
		incidents:      make(map[uuid.UUID][]int),
		rows:           []api.TopologyBioFabricRow{},
		columns:        []api.TopologyBioFabricColumn{},
		exceptions:     []api.TopologyBioFabricException{},
		overview:       []api.TopologyBioFabricExtent{},
	}
	names := map[uuid.UUID]string{}
	neighbors := map[uuid.UUID]map[uuid.UUID]struct{}{}
	edges := make([]bioFabricGroup, 0, len(groups))
	for _, group := range groups {
		layout.records += group.Count
		complete := group.Complete == group.Count && group.Pairs == 1 && group.A != nil && group.B != nil
		stub := group.Complete == 0 && group.KnownPorts == 1 && group.A != nil
		reason := ""
		switch {
		case group.Cable == nil:
			reason = "missing_cable"
		case complete:
		case group.Pairs > 1 || group.Complete > 0 || group.KnownPorts > 1:
			reason = "ambiguous_endpoints"
		default:
			reason = "missing_endpoint"
		}
		if reason != "" {
			record := api.TopologyBioFabricException{
				CableId: group.Cable, ConnectionId: group.Connection,
				ConnectionCount: group.Count, Reason: api.TopologyBioFabricExceptionReason(reason),
			}
			layout.exceptionByID[bioFabricExceptionID(record)] = len(layout.exceptions)
			layout.exceptions = append(layout.exceptions, record)
		}
		if group.Cable == nil || (!complete && !stub) {
			continue
		}
		names[*group.A] = group.ALabel
		if complete {
			names[*group.B] = group.BLabel
			if *group.A != *group.B {
				for _, ends := range [][2]uuid.UUID{{*group.A, *group.B}, {*group.B, *group.A}} {
					if neighbors[ends[0]] == nil {
						neighbors[ends[0]] = make(map[uuid.UUID]struct{})
					}
					neighbors[ends[0]][ends[1]] = struct{}{}
				}
			}
		}
		edges = append(edges, group)
		layout.recordsByCable[*group.Cable] = group.Count
		layout.included += group.Count
	}

	// BioFabric 默认顺序按不同邻居的度数做 BFS。并行线缆各占一列，不能抬高节点度数。
	devices := make([]uuid.UUID, 0, len(names))
	for id := range names {
		devices = append(devices, id)
	}
	compareDevice := func(a, b uuid.UUID) int {
		return cmp.Or(cmp.Compare(len(neighbors[b]), len(neighbors[a])), strings.Compare(names[a], names[b]), strings.Compare(a.String(), b.String()))
	}
	slices.SortFunc(devices, compareDevice)
	discover := func(id uuid.UUID) {
		layout.rowByDevice[id] = len(layout.rows)
		layout.rows = append(layout.rows, api.TopologyBioFabricRow{DeviceId: id, Label: names[id], Row: len(layout.rows)})
	}
	for _, seed := range devices {
		if _, visited := layout.rowByDevice[seed]; visited {
			continue
		}
		start := len(layout.rows)
		discover(seed)
		for row := start; row < len(layout.rows); row++ {
			adjacent := make([]uuid.UUID, 0, len(neighbors[layout.rows[row].DeviceId]))
			for neighbor := range neighbors[layout.rows[row].DeviceId] {
				if _, visited := layout.rowByDevice[neighbor]; !visited {
					adjacent = append(adjacent, neighbor)
				}
			}
			slices.SortFunc(adjacent, compareDevice)
			for _, id := range adjacent {
				discover(id)
			}
		}
	}

	for _, edge := range edges {
		firstID, lastID := *edge.A, edge.B
		first, last := layout.rowByDevice[firstID], layout.rowByDevice[firstID]
		status := api.TopologyBioFabricColumnStatus("incomplete")
		if edge.Complete > 0 && lastID != nil {
			status = "complete"
			last = layout.rowByDevice[*lastID]
			if first > last {
				first, last = last, first
				upperID := *lastID
				lowerID := firstID
				lastID = &lowerID
				firstID = upperID
			}
		}
		layout.columns = append(layout.columns, api.TopologyBioFabricColumn{
			CableId: *edge.Cable, FirstRow: first, LastRow: last,
			FirstDeviceId: firstID, LastDeviceId: lastID, Status: status, Plane: edge.Plane,
		})
	}
	slices.SortFunc(layout.columns, func(a, b api.TopologyBioFabricColumn) int {
		return cmp.Or(cmp.Compare(a.FirstRow, b.FirstRow), cmp.Compare(a.LastRow, b.LastRow), strings.Compare(a.CableId.String(), b.CableId.String()))
	})
	binWidth := max(1, (len(layout.columns)+95)/96)
	for i := range layout.columns {
		column := &layout.columns[i]
		column.Column = i
		layout.columnByCable[column.CableId] = i
		layout.incidents[column.FirstDeviceId] = append(layout.incidents[column.FirstDeviceId], i)
		if column.LastDeviceId != nil && *column.LastDeviceId != column.FirstDeviceId {
			layout.incidents[*column.LastDeviceId] = append(layout.incidents[*column.LastDeviceId], i)
		}
		if i%binWidth == 0 {
			layout.overview = append(layout.overview, api.TopologyBioFabricExtent{FirstColumn: i, FirstRow: column.FirstRow, LastRow: column.LastRow})
		}
		bin := &layout.overview[len(layout.overview)-1]
		bin.LastColumn = i
		bin.FirstRow = min(bin.FirstRow, column.FirstRow)
		bin.LastRow = max(bin.LastRow, column.LastRow)
		bin.Count++
	}
	for i := range layout.rows {
		row := &layout.rows[i]
		incident := layout.incidents[row.DeviceId]
		row.IncidentCount = len(incident)
		row.FirstColumn, row.LastColumn = incident[0], incident[len(incident)-1]
	}
	return layout
}

func bioFabricPosition(r *http.Request, name string, fallback, minValue, maxValue int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, nil
	}
	i, err := strconv.Atoi(raw)
	if err != nil || i < minValue || i > maxValue {
		return 0, iam.Invalid
	}
	return i, nil
}

func (s *Service) topologyBioFabric(w http.ResponseWriter, r *http.Request, t topologyRead, port, asset, candidate uuid.UUID) error {
	row, err := bioFabricPosition(r, "bio_row", 0, 0, 1<<30)
	if err != nil {
		return err
	}
	column, err := bioFabricPosition(r, "bio_column", 0, 0, 1<<30)
	if err != nil {
		return err
	}
	rows, err := bioFabricPosition(r, "bio_rows", 40, 1, 160)
	if err != nil {
		return err
	}
	columns, err := bioFabricPosition(r, "bio_columns", 64, 1, 160)
	if err != nil {
		return err
	}
	device, err := queryUUID(r, "bio_device_id")
	if err != nil {
		return err
	}
	cable, err := queryUUID(r, "bio_focus_id")
	if err != nil {
		return err
	}

	q := r.URL.Query()
	key := revisionHash([]any{topologyMemberBinding(r, t), q.Get("member_query_ref"), q.Get("status"), q.Get("cable_id"), port, asset, candidate, "biofabric-device-v1"})
	exceptionCursor, err := topologyScopedCursor(q.Get("bio_exception_cursor"), key)
	if err != nil {
		return err
	}
	layout := s.bioFabricLayouts.get(key)
	if layout == nil {
		selection, args, err := topologyMemberSelection(r, t, port, asset, candidate)
		if err != nil {
			return err
		}
		// Only identity and endpoint cardinality feed the layout. Inline the shared
		// eligibility expression so unused evidence and purpose joins can be pruned.
		selection = strings.Replace(selection, ", eligible AS MATERIALIZED", ", eligible AS NOT MATERIALIZED", 1)
		query := selection + `, compact AS (
	SELECT e.*,
		CASE WHEN a_port_period_id IS NOT NULL THEN physical_port_a_id END AS pa,
		CASE WHEN b_port_period_id IS NOT NULL THEN physical_port_b_id END AS pb
	FROM eligible e WHERE $6::uuid IS NOT NULL AND $7::integer>0
	), groups AS (
	SELECT cable_id cable, CASE WHEN cable_id IS NULL THEN connection_id END connection,
		min(CASE WHEN pb IS NULL OR pa<=pb THEN CASE WHEN pa IS NOT NULL THEN owner_asset_a_id END ELSE owner_asset_b_id END::text) a,
		min(CASE WHEN pa IS NOT NULL AND pb IS NOT NULL THEN CASE WHEN pa<=pb THEN owner_asset_b_id ELSE owner_asset_a_id END END::text) b,
		min(CASE WHEN pb IS NULL OR pa<=pb THEN CASE WHEN pa IS NOT NULL THEN a_name END ELSE b_name END) a_label,
		min(CASE WHEN pa IS NOT NULL AND pb IS NOT NULL THEN CASE WHEN pa<=pb THEN b_name ELSE a_name END END) b_label,
		CASE WHEN count(DISTINCT coalesce(planning_plane,''))=1 THEN min(planning_plane) END plane,
		count(*) n,count(*) FILTER(WHERE integrity='complete') complete,
		count(DISTINCT (least(pa,pb),greatest(pa,pb))) FILTER(WHERE pa IS NOT NULL AND pb IS NOT NULL) pairs,
		count(DISTINCT least(pa,pb)) FILTER(WHERE (pa IS NULL)<>(pb IS NULL)) known_ports
	FROM compact GROUP BY cable_id, CASE WHEN cable_id IS NULL THEN connection_id END
	) SELECT coalesce(jsonb_agg(to_jsonb(groups) ORDER BY cable,connection),'[]') FROM groups`
		var raw []byte
		if err = s.readTopologyProjection(r.Context(), query, args, &raw); err != nil {
			return err
		}
		var groups []bioFabricGroup
		if err = json.Unmarshal(raw, &groups); err != nil {
			return err
		}
		layout = buildBioFabric(groups)
		s.bioFabricLayouts.put(key, layout)
	}
	window := api.TopologyBioFabricWindow{
		LayoutId: key, RowCount: len(layout.rows), ColumnCount: len(layout.columns),
		ExceptionCount: len(layout.exceptions), Overview: layout.overview,
		Columns: []api.TopologyBioFabricColumn{},
	}
	rowEnd := min(row+rows, len(layout.rows))
	window.Rows = layout.rows[min(row, rowEnd):rowEnd]
	columnEnd := min(column+columns, len(layout.columns))
	visible := 0
	for _, edge := range layout.columns[min(column, columnEnd):columnEnd] {
		if edge.FirstRow < rowEnd && edge.LastRow >= row {
			window.Columns = append(window.Columns, edge)
			visible += layout.recordsByCable[edge.CableId]
		}
	}
	if q.Get("bio_exceptions") == "true" || exceptionCursor.ID != uuid.Nil {
		start := 0
		if exceptionCursor.ID != uuid.Nil {
			index, ok := layout.exceptionByID[exceptionCursor.ID]
			if !ok {
				return iam.Invalid
			}
			start = index + 1
		}
		last := min(len(layout.exceptions), start+bioFabricExceptionPageSize)
		page := layout.exceptions[start:last]
		window.Exceptions = &page
		if last < len(layout.exceptions) {
			window.ExceptionNextCursor = nextCatalogCursor(key, "", bioFabricExceptionID(page[len(page)-1]))
		}
	}
	if index, found := layout.columnByCable[cable]; found {
		window.FocusColumn = &index
		row := layout.columns[index].FirstRow
		if device == layout.columns[index].FirstDeviceId || (layout.columns[index].LastDeviceId != nil && device == *layout.columns[index].LastDeviceId) {
			row = layout.rowByDevice[device]
		}
		window.FocusRow = &row
		incidents := layout.incidents[layout.rows[row].DeviceId]
		i, _ := slices.BinarySearch(incidents, index)
		if i > 0 {
			window.PreviousCableId = &layout.columns[incidents[i-1]].CableId
		}
		if i+1 < len(incidents) {
			window.NextCableId = &layout.columns[incidents[i+1]].CableId
		}
	} else if index, found := layout.rowByDevice[device]; found {
		window.FocusRow = &index
		first := layout.rows[index].FirstColumn
		window.FocusColumn = &first
	}
	iam.JSON(w, 200, api.TopologyConnections{
		Context: t.Context, Items: []api.TopologyConnectionMember{}, Biofabric: &window,
		Coverage: topologyCoverage(layout.records, layout.included, visible, "connection", false),
	})
	return nil
}
