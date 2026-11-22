package kickoff

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

type workbookColumn struct {
	header string
	path   string
	unit   string
}

type workbookRegion struct {
	name, kind string
	required   []string
	columns    []workbookColumn
}

func field(header, path string) workbookColumn       { return workbookColumn{header, path, ""} }
func metresField(header, path string) workbookColumn { return workbookColumn{header, path, "m"} }
func kwField(header, path string) workbookColumn     { return workbookColumn{header, path, "kW"} }

// A signature describes an engineering record, independently of sheet name or
// column ordering. Required fields also keep totals and notes out of data rows.
var workbookRegions = []workbookRegion{
	{"power_wiring", "engineering_evidence", []string{"psuslot", "pdu", "port"}, []workbookColumn{
		field("资产编号", "power.device_asset_number"), field("assetnumber", "power.device_asset_number"),
		field("assetid", "power.device_asset_number"), field("hostname", "power.device_name"),
		field("设备名称", "power.device_name"), field("configurationcombo", "device.configuration"),
		field("racknumber", "location.rack"), field("机柜", "location.rack"), field("rackunit", "location.u_start"),
		field("psuslot", "power.psu_slot"), field("pdu", "power.pdu"),
		field("phase", "power.phase"), field("circuit", "power.circuit"), field("port", "power.outlet"),
		field("label-firstline", "power.label_first"), field("label-secline", "power.label_second"),
	}},
	{"spare_cable", "engineering_evidence", []string{"备线号", "设备名称", "接口类型"}, []workbookColumn{
		field("设备名称", "endpoint_a.device_label"), field("备线号", "endpoint_a.spare_line_number"),
		field("接口类型", "endpoint_a.connector_description"), field("设备名称", "endpoint_b.device_label"),
		field("备线号", "endpoint_b.spare_line_number"), field("接口类型", "endpoint_b.connector_description"),
		field("线缆长度", "cable.length"),
	}},
	{"arrival_inventory", "engineering_evidence", []string{"sn", "etadate", "stocksn"}, []workbookColumn{
		field("sn", "device.serial_number"), field("etadate", "arrival.date"), field("batch", "arrival.batch"),
		field("config", "device.configuration"), field("stocksn", "arrival.stock_serial"),
	}},
	{"cable_plan", "material_summary", []string{"a端点位", "z端点位", "标准线长", "线缆型号"}, []workbookColumn{
		field("网络", "network.plane_label"), field("链路类别", "network.link_class"),
		field("a端点位", "route.from"), field("z端点位", "route.to"), field("估算", "route.estimated_length"),
		field("标准线长", "material.length"), field("带宽", "cable.speed"), field("线缆型号", "material.model"),
		field("a端光模块", "endpoint_a.module.model"), field("z端光模块", "endpoint_b.module.model"),
		field("线缆数量", "material.quantity"), field("a端模块数", "material.a_optic_quantity"), field("z端模块数", "material.b_optic_quantity"),
	}},
	{"rack_grid", "engineering_evidence", []string{"点位", "地图行", "地图列"}, []workbookColumn{
		field("点位", "location.rack"), field("区域", "location.zone"), field("地图行", "location.grid_row"), field("地图列", "location.grid_column"),
	}},
	{"route_estimate", "engineering_evidence", []string{"路径编号", "a端", "z端", "布线路径长度(m)"}, []workbookColumn{
		field("路径编号", "route.reference"), field("a端", "route.from"), field("z端", "route.to"),
		field("路线", "route.path"), field("必经点", "route.waypoints"), metresField("布线路径长度(m)", "route.estimated_length"),
	}},
	{"grid_parameter", "engineering_evidence", []string{"参数", "数值", "地图行", "地图列"}, []workbookColumn{
		field("参数", "layout.parameter"), field("数值", "layout.value"),
	}},
	{"rack_power", "engineering_evidence", []string{"机柜", "max负载(kw)", "机柜容量(kw)", "余量(kw)"}, []workbookColumn{
		field("机柜", "location.rack"), field("角色", "power.rack_role"), field("类型", "power.cooling_class"),
		kwField("max负载(kw)", "power.planned_load"), kwField("机柜容量(kw)", "power.capacity"), kwField("余量(kw)", "power.headroom"),
	}},
	{"equipment_power", "engineering_evidence", []string{"设备", "单台max功率(kw)", "数量", "总max(kw)"}, []workbookColumn{
		field("设备", "device.model"), kwField("单台max功率(kw)", "power.planned_unit_load"), field("数量", "material.quantity"), kwField("总max(kw)", "power.planned_load"),
	}},
	{"material_bill", "material_summary", []string{"物料编码/型号", "长度(m)", "备件数", "含备件需求"}, []workbookColumn{
		field("类型", "material.category"), field("物料编码/型号", "material.model"), metresField("长度(m)", "material.length"),
		field("已下单", "material.ordered"), field("备件规则", "material.spare_rule"), field("备件数", "material.spares"),
		field("含备件需求", "material.quantity_with_spares"), field("采购", "material.to_purchase"),
	}},
	{"cable_workload", "material_summary", []string{"线缆型号", "长度(m)", "数量"}, []workbookColumn{
		field("线缆型号", "material.model"), metresField("长度(m)", "material.length"), field("数量", "material.quantity"),
	}},
	{"equipment_dimensions", "engineering_evidence", []string{"设备", "u数", "数量"}, []workbookColumn{
		field("设备", "device.model"), field("u数", "location.u_height"), field("数量", "material.quantity"),
	}},
}

var workbookHeaderSpacing = strings.NewReplacer("（", "(", "）", ")", " ", "", "\n", "")

func normalizedWorkbookHeader(v string) string {
	return strings.ToLower(strings.TrimSpace(workbookHeaderSpacing.Replace(v)))
}

type workbookTab struct {
	region   workbookRegion
	bindings []skill.EngineeringBinding
}

func workbookTabs(headers []string) []workbookTab {
	cols := make(map[string][]int, len(headers))
	for i, value := range headers {
		label := normalizedWorkbookHeader(value)
		if label == "标准线长(m)" {
			label = "标准线长"
		}
		// Equivalences describe the field, not a particular workbook layout.
		switch label {
		case "psu", "psu槽位", "电源槽位":
			label = "psuslot"
		case "配电单元", "pdu名称":
			label = "pdu"
		case "pdu端口", "pduport", "outlet", "pduoutlet", "插孔":
			label = "port"
		case "相位":
			label = "phase"
		case "回路", "回路编号":
			label = "circuit"
		case "推荐长度(m)", "最终距离(m)", "推荐距离(m)", "综合估算(m)", "最短距离(m)", "估算距离(m)", "最终估算(m)", "路径距离(m)", "估算距离", "估算(m)", "最终估算", "估算":
			label = "布线路径长度(m)"
		}
		cols[label] = append(cols[label], i+1)
	}
	var tabs []workbookTab
	for _, region := range workbookRegions {
		available := true
		for _, key := range region.required {
			available = available && len(cols[key]) > 0
		}
		if region.name == "spare_cable" {
			available = available && len(cols["备线号"]) == 2 && len(cols["设备名称"]) == 2 && len(cols["接口类型"]) == 2
		}
		if !available {
			continue
		}
		tab := workbookTab{region: region}
		for _, column := range region.columns {
			positions := cols[column.header]
			if len(positions) == 0 {
				continue
			}
			columnIndex := positions[0]
			if region.name == "spare_cable" && strings.HasPrefix(column.path, "endpoint_b.") {
				columnIndex = positions[1]
			}
			// The two side-by-side workload tables each own their quantity.
			if region.name == "route_estimate" && (column.path == "route.estimated_length" || column.path == "route.waypoints") {
				for _, pos := range positions {
					if pos > cols["z端"][0] {
						columnIndex = pos
						break
					}
				}
			}
			if region.name == "equipment_dimensions" && column.header == "数量" {
				for _, pos := range positions {
					if pos > cols["u数"][0] {
						columnIndex = pos
						break
					}
				}
			}
			unit := column.unit
			if (column.path == "material.length" || column.path == "route.estimated_length") && unit == "" &&
				strings.HasSuffix(normalizedWorkbookHeader(headers[columnIndex-1]), "(m)") {
				unit = "m"
			}
			tab.bindings = append(tab.bindings, skill.EngineeringBinding{Column: columnIndex, Path: column.path, Unit: unit})
		}
		tabs = append(tabs, tab)
	}
	return tabs
}

var workbookRackLabel = regexp.MustCompile(`(?i)^[a-z]{1,6}[ -]?0*[0-9]+$`)

func elevationHeaders(headers []string) map[int]string {
	out := map[int]string{}
	for i := 2; i+2 < len(headers); i++ {
		if !strings.EqualFold(strings.TrimSpace(headers[i-2]), "Rack Power") || !strings.EqualFold(strings.TrimSpace(headers[i+2]), "PSU") {
			continue
		}
		label, _, _ := strings.Cut(headers[i], "\n")
		if label = strings.TrimSpace(label); workbookRackLabel.MatchString(label) {
			out[i+1] = label
		}
	}
	return out
}

func elevationRegions(row ingestion.Row, headers map[int]string) []skill.EngineeringRegion {
	var regions []skill.EngineeringRegion
	for col := 3; col <= len(row.Cells); col++ {
		if headers[col] == "" || sourceValue(row, col) == "" {
			continue
		}
		left, right := sourceValue(row, col-1), sourceValue(row, col+1)
		u, err := strconv.Atoi(left)
		if err != nil || u <= 0 || left != right {
			continue
		}
		display := strings.ToLower(sourceValue(row, col))
		if strings.Contains(display, "blank panel") || strings.Contains(display, "cable manager") || strings.Contains(display, "盲板") || strings.Contains(display, "理线架") {
			continue
		}
		regions = append(regions, skill.EngineeringRegion{Name: "rack_elevation", Kind: "engineering_evidence", Start: row.Number, End: row.Number, Bindings: []skill.EngineeringBinding{
			{Column: col, Path: "location.layout_device_label"}, {Column: col - 1, Path: "location.layout_u_anchor"},
		}})
	}
	return regions
}

func parsedWorkbookRegions(row ingestion.Row, raw []string, state map[string]string) (skill.EngineeringPlan, bool, bool) {
	if headers := elevationHeaders(raw); len(headers) > 0 {
		state["workbook_elevation"] = string(marsh(headers))
		state["workbook_elevation_header_row"] = strconv.Itoa(row.Number)
		return skill.EngineeringPlan{}, true, true
	}
	if state["workbook_elevation"] == "" {
		state["workbook_elevation"] = string(marsh(elevationHeaders(row.Headers)))
	}
	grid := map[int]string{}
	_ = json.Unmarshal([]byte(state["workbook_elevation"]), &grid)
	if len(grid) > 0 {
		regions := elevationRegions(row, grid)
		header, _ := strconv.Atoi(state["workbook_elevation_header_row"])
		if header > 0 && row.Number == header+1 {
			for col := 3; col < len(row.Cells); col++ {
				if grid[col] == "" {
					continue
				}
				left, right := sourceValue(row, col-1), sourceValue(row, col+1)
				height, err := strconv.Atoi(left)
				if err == nil && height > 1 && left == right {
					regions = append(regions, skill.EngineeringRegion{Name: "rack_planning_scale", Kind: "engineering_evidence", Start: row.Number, End: row.Number, Bindings: []skill.EngineeringBinding{
						{Column: col - 1, Path: "location.planned_rack_height_u", Unit: "U"},
						{Column: col + 1, Path: "location.layout_right_u"},
					}})
				}
			}
		}
		return skill.EngineeringPlan{Regions: regions}, false, true
	}
	if tabs := workbookTabs(raw); len(tabs) > 0 {
		state["workbook_headers"] = strings.Join(raw, "\x1f")
		return skill.EngineeringPlan{}, true, true
	}
	headers := row.Headers
	if saved := state["workbook_headers"]; saved != "" {
		headers = strings.Split(saved, "\x1f")
	}
	tabs := workbookTabs(headers)
	if len(tabs) == 0 {
		return skill.EngineeringPlan{}, false, false
	}
	var regions []skill.EngineeringRegion
	for _, tab := range tabs {
		if workbookDataRow(row, tab) {
			regions = append(regions, skill.EngineeringRegion{Name: tab.region.name, Kind: tab.region.kind, Start: row.Number, End: row.Number, Bindings: tab.bindings})
		}
	}
	// Totals remain mathematical checks and never become rack or cable instances.
	powerSection := false
	for _, tab := range tabs {
		powerSection = powerSection || tab.region.name == "equipment_power" || tab.region.name == "rack_power"
	}
	if powerSection && len(regions) == 0 && len(row.Cells) > 1 && sourceValue(row, 2) != "" {
		label := sourceValue(row, 1)
		if strings.Contains(label, "合计") || strings.Contains(label, "功率") || strings.Contains(label, "容量") {
			regions = append(regions, skill.EngineeringRegion{Name: "power_summary", Kind: "engineering_evidence", Start: row.Number, End: row.Number, Bindings: []skill.EngineeringBinding{{Column: 1, Path: "power.metric"}, {Column: 2, Path: "power.value", Unit: "kW"}}})
		}
	}
	return skill.EngineeringPlan{Regions: regions}, false, true
}

func workbookDataRow(row ingestion.Row, tab workbookTab) bool {
	vals := map[string]string{}
	for _, b := range tab.bindings {
		vals[b.Path] = sourceValue(row, b.Column)
	}
	hasNumber := func(path string) bool {
		_, err := strconv.ParseFloat(strings.ReplaceAll(vals[path], ",", ""), 64)
		return err == nil
	}
	switch tab.region.name {
	case "power_wiring":
		return vals["power.psu_slot"] != "" && vals["power.pdu"] != "" && vals["power.outlet"] != ""
	case "spare_cable":
		return (vals["endpoint_a.device_label"] != "" && vals["endpoint_a.spare_line_number"] != "") ||
			(vals["endpoint_b.device_label"] != "" && vals["endpoint_b.spare_line_number"] != "")
	case "arrival_inventory":
		return vals["device.serial_number"] != "" || vals["arrival.stock_serial"] != ""
	case "rack_grid":
		return vals["location.rack"] != "" && hasNumber("location.grid_row") && hasNumber("location.grid_column")
	case "grid_parameter":
		return vals["layout.parameter"] != "" && hasNumber("layout.value")
	case "route_estimate":
		return vals["route.from"] != "" && vals["route.to"] != "" && hasNumber("route.estimated_length")
	case "rack_power":
		return vals["location.rack"] != "" && hasNumber("power.planned_load") && hasNumber("power.capacity")
	case "equipment_power":
		return vals["device.model"] != "" && hasNumber("power.planned_unit_load") && hasNumber("material.quantity")
	case "equipment_dimensions":
		return vals["device.model"] != "" && hasNumber("location.u_height")
	case "cable_plan":
		return vals["route.from"] != "" && vals["route.to"] != "" && vals["material.model"] != "" && hasNumber("material.length")
	case "cable_workload":
		return vals["material.model"] != "" && hasNumber("material.length")
	default:
		return vals["material.model"] != "" && vals["material.category"] != ""
	}
}

func workbookElevationEvidence(row ingestion.Row, column int, attrs, values map[string]any, state map[string]string) {
	if state == nil {
		return
	}
	grid := map[int]string{}
	_ = json.Unmarshal([]byte(state["workbook_elevation"]), &grid)
	values["location.rack"] = grid[column]
	anchor, _ := strconv.Atoi(sourceValue(row, column-1))
	var ranges []string
	switch stored := row.Metadata["merged_ranges"].(type) {
	case []string:
		ranges = stored
	case []any:
		for _, raw := range stored {
			if r, ok := raw.(string); ok {
				ranges = append(ranges, r)
			}
		}
	}
	for _, r := range ranges {
		first, last, ok := strings.Cut(r, ":")
		if !ok {
			continue
		}
		x, y, err := excelize.CellNameToCoordinates(first)
		if err != nil || x != column || y != row.Number {
			continue
		}
		x2, y2, err := excelize.CellNameToCoordinates(last)
		if err == nil && x == x2 && y2 >= y && anchor-(y2-y) > 0 {
			values["location.layout_u_min"] = anchor - (y2 - y)
			values["location.layout_u_span"] = y2 - y + 1
			attrs["layout_cell_range"] = r
		}
		break
	}
}

func classifyWorkbookDevice(attrs, semantic map[string]any) {
	kind := strings.ToLower(textField(attrs, "asset_type"))
	configuration := strings.FieldsFunc(strings.ToLower(textField(semantic, "device.customer_configuration")+" "+textField(semantic, "device.model")), func(r rune) bool {
		return r == ' ' || r == '_' || r == '-'
	})
	if kind == "" {
		if len(configuration) > 0 {
			switch configuration[0] {
			case "hdd", "ssd", "storage":
				kind = "storage"
			case "cpu", "ctrl", "management":
				kind = "management_server"
			}
		}
	}
	if kind == "storage server" {
		kind = "storage"
	}
	if kind != "" {
		attrs["asset_type"] = kind
	}
	if kind != "switch" || textField(attrs, "device_role") != "" {
		return
	}
	code := strings.Trim(strings.ToLower(textField(semantic, "device.role_code")), "- ")
	parts := strings.Split(code, "-")
	role := ""
	if len(parts) > 1 && parts[0] == "oob" {
		role = "oob_switch"
	}
	if role == "" {
		for _, part := range parts {
			switch part {
			case "leaf", "spine", "border":
				role = part
			}
		}
	}
	if role != "" {
		attrs["device_role"] = role
	}
}
