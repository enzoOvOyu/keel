package kickoff

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

var sourceHeaderPaths = map[string]string{
	"本端设备名称": "endpoint_a.device", "本端端口名称": "endpoint_a.port",
	"对端设备名称": "endpoint_b.device", "对端端口名称": "endpoint_b.port",
	"endpoint_a_device": "endpoint_a.device", "endpoint_a_port": "endpoint_a.port",
	"endpoint_b_device": "endpoint_b.device", "endpoint_b_port": "endpoint_b.port",
	"本端模块型号": "endpoint_a.module.model", "对端模块型号": "endpoint_b.module.model",
	"线缆型号": "cable.model", "线缆长度": "cable.length",
	"cable model": "cable.model", "cable length": "cable.length",
	"cable module": "cable.model", "vendor cable length": "cable.length",
	"vendor cable length_": "cable.length", "vendor cable lenth": "cable.length",
	"estimated length": "route.estimated_length", "预估长度": "route.estimated_length",
	"network type": "network.plane_label", "网络类型": "network.plane_label",
	"线缆类型":          "cable.reported_type",
	"a side device": "endpoint_a.device", "a side port": "endpoint_a.port",
	"z side device": "endpoint_b.device", "z side port": "endpoint_b.port",
	"network label name": "device.name", "server label name": "device.name",
	"设备名称": "device.name", "设备名": "device.name", "device name": "device.name", "hostname": "device.name", "主机名": "device.name",
	"device model": "device.model", "sn": "device.serial_number", "设备sn": "device.serial_number", "serial number": "device.serial_number", "安装面": "location.mounting_face", "mounting face": "location.mounting_face", "model": "device.model", "device type": "device.category",
	"设备型号": "device.model", "型号": "device.model", "设备类型": "device.category", "设备u数": "location.u_height", "u数": "location.u_height", "上架u位": "location.u_start",
	"机架位全称": "location.original_label", "落位": "location.original_label",
	"机房编号": "location.room_code", "room code": "location.room_code",
	"机柜u数":  "location.u_label",
	"服务器名称": "device.name", "server name": "device.name", "交换机名称": "device.name", "switch name": "device.name",
	"序列号": "device.serial_number", "厂商编号": "device.manufacturer_reference", "上架正反": "location.mounting_face",
	"vendor": "device.manufacturer", "厂商": "device.manufacturer", "asset id": "device.customer_asset_id", "asset code": "device.customer_asset_id",
	"asset number": "device.customer_asset_id", "资产编码": "device.customer_asset_id",
	"guid": "device.guid", "device guid": "device.guid", "system guid": "device.guid",
	"品牌": "device.manufacturer", "资产编号": "device.customer_asset_id",
	"device no": "device.source_number", "device number": "device.source_number", "设备编号": "device.source_number",
	"rack no": "location.rack", "机柜": "location.rack", "u位": "location.u_start",
	"机柜编号": "location.rack", "机柜u位": "location.u_start",
	"rack unit": "location.u_start", "rack unitu": "location.u_start", "u posiotion": "location.u_start", "u position": "location.u_start",
	"dc name": "location.site", "cage no": "location.cage",
	"device role": "device.role", "device role code": "device.role_code", "角色": "device.role", "设备角色": "device.role",
	"configuration combo": "device.configuration", "cust combo name": "device.customer_configuration",
	"落位名": "location.original_label", "落位原名": "location.original_label",
	"customer rack name": "location.rack_alias", "rack number": "location.source_rack_identifier",
	"fiber core count": "cable.fiber_core_count", "cable id": "cable.identifier", "cable tag": "cable.identifier", "线缆编号": "cable.identifier", "线缆标签": "cable.identifier", "vendor name": "cable.manufacturer",
	"cabling vendor": "installation.contractor", "cabling time": "installation.time",
	"connection status": "source.connection_usage", "connection usage": "source.connection_usage",
	"端接状态": "source.connection_usage", "线路用途状态": "source.connection_usage",
	"design alternative": "source.design_alternative", "备选方案编号": "source.design_alternative",
	"deployment phase": "source.deployment_phase", "实施阶段": "source.deployment_phase",
	"a side lable name": "endpoint_a.label", "z side lable name": "endpoint_b.label",
	"a端模块key(去重)": "endpoint_a.module.dedup_key", "z端模块key(去重)": "endpoint_b.module.dedup_key",
	"a端首现标记": "endpoint_a.module.first_occurrence", "z端首现标记": "endpoint_b.module.first_occurrence",
}

type sourceLayout struct {
	bindings  []skill.EngineeringBinding
	endpoints map[string][]skill.EngineeringBinding
	kind      string
	typedName bool
	sequence  int
	speed     int
}

func sourceLayoutFor(headers []string) sourceLayout {
	layout := sourceLayout{}
	core := map[string]bool{}
	rackSlotColumn := 0
	for i, raw := range headers {
		header := strings.ToLower(strings.TrimSpace(raw))
		if (header == "" && i == 0) || header == "序号" || header == "no" || header == "no." || header == "group" {
			if layout.sequence == 0 {
				layout.sequence = i + 1
			}
		}
		if header == "cable type" {
			layout.speed = i + 1
		}
		path, unit := sourceHeaderPaths[header], ""
		if sourceHeaderDeviceCategory(header) != "" {
			layout.typedName = true
		}
		if header == "槽位" {
			rackSlotColumn = i + 1
		}
		if side, _, field := classifyEndpointHeader(raw); side != 0 {
			switch field {
			case "asset_number", "serial_number", "guid", "slot", "breakout_channel", "device_category":
				path = [...]string{"endpoint_a.", "endpoint_b."}[side-1] + field
			}
		}
		if length := sourceLengthHeader.FindStringSubmatch(normalizedWorkbookHeader(header)); length != nil {
			path, unit = "cable.length", length[1]
		}
		if path != "" {
			layout.bindings = append(layout.bindings, skill.EngineeringBinding{Column: i + 1, Path: path, Unit: unit})
			core[path] = true
		}
	}
	if rackSlotColumn > 0 && core["location.rack"] && core["location.u_height"] && !core["location.u_start"] {
		layout.bindings = append(layout.bindings, skill.EngineeringBinding{Column: rackSlotColumn, Path: "location.u_start", Unit: "U"})
		core["location.u_start"] = true
	}
	if core["endpoint_a.device"] && core["endpoint_a.port"] && core["endpoint_b.device"] && core["endpoint_b.port"] {
		layout.kind = "physical_connection"
	} else if layout.endpoints = endpointColumnBindings(headers); layout.endpoints != nil {
		layout.kind = "physical_connection"
		assigned := make(map[int]bool)
		for _, choices := range layout.endpoints {
			for _, choice := range choices {
				assigned[choice.Column] = true
			}
		}
		layout.bindings = slices.DeleteFunc(layout.bindings, func(binding skill.EngineeringBinding) bool {
			return assigned[binding.Column] || binding.Path == "device.source_number"
		})
	} else if core["device.name"] && (core["location.rack"] && (core["device.model"] || core["device.category"] && core["location.u_start"]) ||
		layout.typedName && (core["device.model"] || core["device.serial_number"])) {
		layout.kind = "device"
	} else if core["location.rack"] && core["location.u_start"] && (core["device.serial_number"] || core["device.name"]) {
		layout.kind = "rack_placement"
	}
	return layout
}

func sourceHeaderDeviceCategory(header string) string {
	switch strings.ToLower(strings.TrimSpace(header)) {
	case "server label name", "server name", "服务器名称":
		return "server"
	case "switch name", "交换机名称":
		return "switch"
	}
	return ""
}

var sourceLineRate = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)\s*(g|gbps|mbps)\s*[-_]?$`)
var sourceLengthHeader = regexp.MustCompile(`^(?:线缆长度|cablelength)\((mm|cm|m)\)$`)

func sourceValue(row ingestion.Row, column int) string {
	if column < 1 || column > len(row.Cells) {
		return ""
	}
	return sourceCellValue(row.Cells[column-1])
}

func sourceCellValue(cell ingestion.Cell) string {
	value := strings.TrimSpace(cell.Raw)
	switch strings.ToUpper(value) {
	case "", "N/A", "NULL", "#N/A", "#REF!", "#VALUE!", "#DIV/0!", "#NAME?", "#NUM!", "#NULL!", "#SPILL!", "#CALC!", "#GETTING_DATA":
		return ""
	}
	if strings.ContainsRune(value, unicode.ReplacementChar) ||
		strings.Trim(value, " \t\u3000-–—－_/\\.·…?？") == "" {
		return ""
	}
	return value
}

func meaningfulSourceRow(row ingestion.Row) bool {
	return slices.ContainsFunc(row.Cells, func(cell ingestion.Cell) bool { return sourceCellValue(cell) != "" })
}

func sourceBindingValue(cell ingestion.Cell, path string) string {
	value := sourceCellValue(cell)
	if (path == "endpoint_a.port" || path == "endpoint_b.port" || path == "endpoint_a_port" || path == "endpoint_b_port") &&
		skill.IsPortDescriptor(value) {
		return ""
	}
	return value
}

func sourceEndpointCell(row ingestion.Row, binding skill.EngineeringBinding) ingestion.Cell {
	if binding.Column < 1 || binding.Column > len(row.Cells) {
		return ingestion.Cell{}
	}
	return mergedSourceCell(row.Cells[binding.Column-1], binding.Path)
}

func mergedSourceCell(cell ingestion.Cell, path string) ingestion.Cell {
	if cell.MergeAnchor == nil || sourceCellValue(*cell.MergeAnchor) == "" {
		return cell
	}
	switch path {
	case "display_name", "serial_number", "rack_name", "model_name", "manufacturer", "asset_type",
		"device.name", "device.serial_number", "device.model", "device.manufacturer", "device.customer_asset_id", "device.category", "device.role",
		"device.source_number", "location.rack", "location.site", "location.cage", "network.plane_label",
		"endpoint_a_device", "endpoint_b_device":
		return *cell.MergeAnchor
	}
	if strings.HasPrefix(path, "endpoint_") {
		for _, suffix := range []string{".device", ".device_reference", ".device_label", ".device_category", ".asset_number", ".serial_number", ".guid", ".rack", ".u_start"} {
			if strings.HasSuffix(path, suffix) {
				return *cell.MergeAnchor
			}
		}
	}
	return cell
}

func (layout sourceLayout) rowBindings(row ingestion.Row, headers []string) []skill.EngineeringBinding {
	if len(layout.endpoints) == 0 {
		return layout.bindings
	}
	bindings := slices.Clone(layout.bindings)
	for _, choices := range layout.endpoints {
		selected := choices[0]
		for _, binding := range choices {
			if sourceBindingValue(sourceEndpointCell(row, binding), binding.Path) != "" {
				selected = binding
				break
			}
		}
		if strings.HasSuffix(selected.Path, ".port") && portNumber.MatchString(sourceCellValue(sourceEndpointCell(row, selected))) {
			for _, alternative := range choices {
				if portName.MatchString(sourceBindingValue(sourceEndpointCell(row, alternative), alternative.Path)) {
					selected = alternative
					break
				}
			}
		}
		if selected.Column <= len(headers) && strings.HasSuffix(selected.Path, ".device") {
			_, rank, _ := classifyEndpointHeader(headers[selected.Column-1])
			if rank == 1 {
				selected.Path += "_reference"
			}
		}
		bindings = append(bindings, selected)
	}
	slices.SortFunc(bindings, func(a, b skill.EngineeringBinding) int { return a.Column - b.Column })
	return bindings
}

var portNumber = regexp.MustCompile(`^\d+$`)
var portName = regexp.MustCompile(`(?i)^(?:[a-z]+[0-9][a-z0-9/.:-]*|[0-9]+(?:/[0-9]+)+)$`)

// The exact header layout is a deterministic extraction plan. Model regions can
// supplement it, while omitted AI rows still retain their explicit engineering data.
func sourceRowPlan(row ingestion.Row, plan skill.EngineeringPlan, state map[string]string) (skill.EngineeringPlan, string, bool) {
	if previous, err := strconv.Atoi(state["source_previous_row"]); err == nil && row.Number != previous+1 {
		for key := range state {
			if strings.HasSuffix(key, ".scope") {
				base := strings.TrimSuffix(key, ".scope")
				delete(state, base)
				delete(state, base+".proof")
				delete(state, key)
			}
		}
	}
	state["source_previous_row"] = strconv.Itoa(row.Number)
	raw := make([]string, len(row.Cells))
	for i, cell := range row.Cells {
		raw[i] = cell.Raw
	}
	structural, headerRow, hasWorkbookLayout := parsedWorkbookRegions(row, raw, state)
	if headerRow {
		return structural, "", true
	}
	if hasWorkbookLayout && len(plan.Regions) > 0 {
		headers := row.Headers
		if saved := state["workbook_headers"]; saved != "" {
			headers = strings.Split(saved, "\x1f")
		}
		owned := nativeSourceColumns(headers)
		for _, region := range plan.Regions {
			if row.Number < region.Start || row.Number > region.End ||
				slices.ContainsFunc(region.Bindings, func(b skill.EngineeringBinding) bool { return owned[b.Column] }) {
				continue
			}
			structural.Regions = append(structural.Regions, region)
		}
	}
	if hasWorkbookLayout {
		plan = structural
	}
	if repeated := sourceLayoutFor(raw); repeated.kind != "" {
		state["source_headers"] = strings.Join(raw, "\x1f")
		delete(state, "source_connection_group")
		delete(state, "source_connection_group.proof")
		return plan, "", true
	}
	headers := row.Headers
	if saved := state["source_headers"]; saved != "" {
		headers = strings.Split(saved, "\x1f")
	}
	layout := sourceLayoutFor(headers)
	if layout.kind == "" {
		return plan, "", hasWorkbookLayout && len(plan.Regions) == 0
	}
	layout.bindings = layout.rowBindings(row, headers)
	for i := range layout.bindings {
		binding := &layout.bindings[i]
		if binding.Path == "network.plane_label" {
			if rate := sourceLineRate.FindStringSubmatch(sourceValue(row, binding.Column)); rate != nil {
				binding.Path, binding.Unit = "cable.speed", strings.ToLower(rate[2])
			}
		}
	}
	var hasEndpoint, hasName, hasModel, hasRack, hasSerial, hasDeviceCategory bool
	for _, binding := range layout.bindings {
		value := sourceBindingValue(sourceEndpointCell(row, binding), binding.Path)
		if value == "" {
			continue
		}
		switch binding.Path {
		case "endpoint_a.device", "endpoint_b.device", "endpoint_a.port", "endpoint_b.port", "endpoint_a.device_reference", "endpoint_b.device_reference",
			"endpoint_a.asset_number", "endpoint_b.asset_number", "endpoint_a.serial_number", "endpoint_b.serial_number", "endpoint_a.guid", "endpoint_b.guid":
			hasEndpoint = true
		case "device.name":
			hasName = true
		case "device.model":
			hasModel = true
		case "device.category":
			hasDeviceCategory = sourceConnectionCategory(value) != ""
		case "device.serial_number":
			hasSerial = true
		case "location.rack", "location.rack_alias", "location.source_rack_identifier":
			hasRack = true
		}
	}
	if layout.kind == "physical_connection" && !hasEndpoint {
		if planHasSourceBinding(row, plan) {
			return plan, "", false
		}
		group := sourceValue(row, layout.sequence)
		if _, err := strconv.ParseFloat(group, 64); group != "" && err != nil {
			if strings.Contains(group, "合计") || strings.HasPrefix(strings.ToLower(group), "total") {
				delete(state, "source_connection_group")
				delete(state, "source_connection_group.proof")
			} else {
				delete(state, "source_connection_group.proof")
				state["source_connection_group"] = group
			}
		}
		return plan, group, true
	}
	placed := hasRack && sourcePlannedLocation(row, layout.bindings)
	if layout.kind == "device" && !(hasModel && hasRack && (hasName || placed) || hasDeviceCategory && placed ||
		layout.typedName && hasName && (hasModel || hasSerial || placed)) {
		return plan, "", false
	}
	if layout.kind == "rack_placement" && !(hasRack && (hasName || hasSerial) && sourcePlannedLocation(row, layout.bindings)) {
		return plan, "", true
	}
	if rate := sourceLineRate.FindStringSubmatch(sourceValue(row, layout.speed)); rate != nil {
		layout.bindings = append(layout.bindings, skill.EngineeringBinding{Column: layout.speed, Path: "cable.speed", Unit: strings.ToLower(rate[2])})
	}
	if layout.sequence > 0 {
		layout.bindings = append(layout.bindings, skill.EngineeringBinding{Column: layout.sequence, Path: "source.sequence"})
	}
	region := skill.EngineeringRegion{Name: "source_headers", Kind: layout.kind, Start: row.Number, End: row.Number, Bindings: layout.bindings}
	regions := append([]skill.EngineeringRegion(nil), plan.Regions...)
	for i, previous := range regions {
		if previous.Kind != layout.kind || row.Number < previous.Start || row.Number > previous.End {
			continue
		}
		columns := make(map[int]int, len(layout.bindings))
		paths := make(map[string]bool, len(layout.bindings))
		for k, explicit := range layout.bindings {
			columns[explicit.Column] = k
			paths[explicit.Path] = true
		}
		if layout.endpoints != nil && !slices.ContainsFunc(previous.Bindings, func(b skill.EngineeringBinding) bool {
			_, overlaps := columns[b.Column]
			return overlaps && strings.HasPrefix(b.Path, "endpoint_")
		}) {
			continue
		}
		region.Name, region.NamingRules, region.Class = previous.Name, previous.NamingRules, previous.Class
		region.Knowledge = previous.Knowledge
		for _, binding := range previous.Bindings {
			if layout.endpoints != nil && (binding.Path == "endpoint_a.device" || binding.Path == "endpoint_a.port" || binding.Path == "endpoint_b.device" || binding.Path == "endpoint_b.port") {
				// A qualified header owns this field even when its row is blank
				// or has only a local device reference.
				continue
			}
			if k, ok := columns[binding.Column]; ok {
				if explicit := &region.Bindings[k]; explicit.Path == binding.Path && explicit.Unit == "" {
					explicit.Unit = binding.Unit
				}
				continue
			}
			if !paths[binding.Path] {
				region.Bindings = append(region.Bindings, binding)
			}
		}
		regions[i] = region
		return skill.EngineeringPlan{Regions: regions}, "", false
	}
	return skill.EngineeringPlan{Regions: append(regions, region)}, "", false
}

func sourcePlannedLocation(row ingestion.Row, bindings []skill.EngineeringBinding) bool {
	for _, binding := range bindings {
		if binding.Path == "location.u_start" {
			return workbookDeviceSlot("rack", sourceValue(row, binding.Column)) != ""
		}
	}
	return false
}

// A secondary table can sit below a recognized primary header. Allow a validated
// region to interpret that row when the native schema has no matching endpoints.
func planHasSourceBinding(row ingestion.Row, plan skill.EngineeringPlan) bool {
	for _, region := range plan.Regions {
		if row.Number < region.Start || row.Number > region.End {
			continue
		}
		present := map[string]bool{}
		for _, binding := range region.Bindings {
			if !strings.HasPrefix(binding.Path, "source.") &&
				sourceBindingValue(sourceEndpointCell(row, binding), binding.Path) != "" {
				present[binding.Path] = true
			}
		}
		if len(present) >= 2 {
			return true
		}
	}
	return false
}
