package kickoff

import (
	"regexp"
	"strconv"
	"strings"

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
	"a side device": "endpoint_a.device", "a side port": "endpoint_a.port",
	"z side device": "endpoint_b.device", "z side port": "endpoint_b.port",
	"network label name": "device.name", "server label name": "device.name",
	"device model": "device.model", "sn": "device.serial_number", "serial number": "device.serial_number", "安装面": "location.mounting_face", "mounting face": "location.mounting_face", "model": "device.model", "device type": "device.category",
	"vendor": "device.manufacturer", "asset id": "device.customer_asset_id",
	"rack no": "location.rack", "机柜": "location.rack", "u位": "location.u_start",
	"rack unit": "location.u_start", "u posiotion": "location.u_start", "u position": "location.u_start",
	"dc name": "location.site", "cage no": "location.cage",
	"device role": "device.role", "device role code": "device.role_code",
	"configuration combo": "device.configuration", "cust combo name": "device.customer_configuration",
	"落位名": "location.original_label", "落位原名": "location.original_label",
	"customer rack name": "location.rack_alias", "rack number": "location.source_rack_identifier",
	"fiber core count": "cable.fiber_core_count", "vendor name": "cable.manufacturer",
	"cabling vendor": "installation.contractor", "cabling time": "installation.time",
	"a side lable name": "endpoint_a.label", "z side lable name": "endpoint_b.label",
	"a端模块key(去重)": "endpoint_a.module.dedup_key", "z端模块key(去重)": "endpoint_b.module.dedup_key",
	"a端首现标记": "endpoint_a.module.first_occurrence", "z端首现标记": "endpoint_b.module.first_occurrence",
}

type sourceLayout struct {
	bindings []skill.EngineeringBinding
	kind     string
	sequence int
	speed    int
}

func sourceLayoutFor(headers []string) sourceLayout {
	layout := sourceLayout{}
	core := map[string]bool{}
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
		if length := sourceLengthHeader.FindStringSubmatch(normalizedWorkbookHeader(header)); length != nil {
			path, unit = "cable.length", length[1]
		}
		if path != "" {
			layout.bindings = append(layout.bindings, skill.EngineeringBinding{Column: i + 1, Path: path, Unit: unit})
			core[path] = true
		}
	}
	if core["endpoint_a.device"] && core["endpoint_a.port"] && core["endpoint_b.device"] && core["endpoint_b.port"] {
		layout.kind = "physical_connection"
	} else if core["device.name"] && core["device.model"] && core["location.rack"] {
		layout.kind = "device"
	}
	return layout
}

var sourceLineRate = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)\s*(g|gbps|mbps)$`)
var sourceLengthHeader = regexp.MustCompile(`^(?:线缆长度|cablelength)\((mm|cm|m)\)$`)

func sourceValue(row ingestion.Row, column int) string {
	if column < 1 || column > len(row.Cells) {
		return ""
	}
	value := strings.TrimSpace(row.Cells[column-1].Raw)
	switch value {
	case "-", "/", "—":
		return ""
	}
	return value
}

// The exact header layout is a deterministic extraction plan. Model regions can
// supplement it, while omitted AI rows still retain their explicit engineering data.
func sourceRowPlan(row ingestion.Row, plan skill.EngineeringPlan, state map[string]string) (skill.EngineeringPlan, string, bool) {
	raw := make([]string, len(row.Cells))
	for i, cell := range row.Cells {
		raw[i] = cell.Raw
	}
	if structural, reference, handled := parsedWorkbookRegions(row, raw, state); handled {
		return structural, "", reference || len(structural.Regions) == 0
	}
	if repeated := sourceLayoutFor(raw); repeated.kind != "" {
		state["source_headers"] = strings.Join(raw, "\x1f")
		delete(state, "source_connection_group")
		return plan, "", true
	}
	headers := row.Headers
	if saved := state["source_headers"]; saved != "" {
		headers = strings.Split(saved, "\x1f")
	}
	layout := sourceLayoutFor(headers)
	if layout.kind == "" {
		return plan, "", false
	}
	var hasEndpoint, hasName, hasModel, hasRack bool
	for _, binding := range layout.bindings {
		if sourceValue(row, binding.Column) == "" {
			continue
		}
		switch binding.Path {
		case "endpoint_a.device", "endpoint_b.device", "endpoint_a.port", "endpoint_b.port":
			hasEndpoint = true
		case "device.name":
			hasName = true
		case "device.model":
			hasModel = true
		case "location.rack":
			hasRack = true
		}
	}
	if layout.kind == "physical_connection" && !hasEndpoint {
		group := sourceValue(row, layout.sequence)
		if _, err := strconv.ParseFloat(group, 64); group != "" && err != nil {
			if strings.Contains(group, "合计") || strings.HasPrefix(strings.ToLower(group), "total") {
				delete(state, "source_connection_group")
			} else {
				state["source_connection_group"] = group
			}
		}
		return plan, group, true
	}
	if layout.kind == "device" && !(hasName && hasModel && hasRack) {
		return plan, "", false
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
		region.Name, region.NamingRules = previous.Name, previous.NamingRules
		columns := make(map[int]int, len(layout.bindings))
		paths := make(map[string]bool, len(layout.bindings))
		for k, explicit := range layout.bindings {
			columns[explicit.Column] = k
			paths[explicit.Path] = true
		}
		for _, binding := range previous.Bindings {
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
