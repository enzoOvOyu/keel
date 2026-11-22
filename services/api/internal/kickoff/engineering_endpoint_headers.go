package kickoff

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"keel/services/api/internal/kickoff/skill"
)

var printedPort = regexp.MustCompile(`(?i)^[a-z0-9]+(?:[/.:][a-z0-9]+)*$`)

// The dedicated device label plus a literal one-token suffix in an endpoint
// label can recover an omitted port. Different or compound suffixes stay open.
func completePrintedEndpointPorts(attrs, values map[string]any, fields []map[string]any) []map[string]any {
	for _, side := range []string{"endpoint_a", "endpoint_b"} {
		device := textField(attrs, side+"_device")
		printedDevice := textField(values, side+".device_label")
		if device == "" || printedDevice == "" || textField(attrs, side+"_port") != "" {
			continue
		}
		var evidence map[string]any
		var port string
		for _, field := range fields {
			if field["field_path"] != "engineering."+side+".label" {
				continue
			}
			caption, ok := field["normalized_value"].(string)
			tail, prefix := strings.CutPrefix(strings.TrimSpace(caption), printedDevice)
			if !ok || !prefix || tail == "" ||
				(!strings.ContainsAny(printedDevice[len(printedDevice)-1:], "-_ /:") && !strings.ContainsAny(tail[:1], "-_ /:")) {
				continue
			}
			tail = strings.TrimLeft(tail, "-_ /:")
			if !printedPort.MatchString(tail) || skill.IsPortDescriptor(tail) {
				continue
			}
			if port != "" && tail != port {
				port = ""
				break
			}
			port, evidence = tail, field
		}
		if port == "" {
			continue
		}
		attrs[side+"_port"], values[side+".port"] = port, port
		attrs[side] = device + "/" + port
		for _, field := range []struct{ path, value string }{{side + "_port", port}, {side, device + "/" + port}} {
			proof := maps.Clone(evidence)
			proof["field_path"], proof["normalized_value"] = field.path, field.value
			proof["resolution_rule_ref"] = "kickoff.explicit-endpoint-label-v1"
			fields = append(fields, proof)
		}
	}
	return fields
}

type endpointColumn struct {
	column, side, priority int
	field                  string
}

func endpointIdentityField(field string) bool {
	return field == "asset_number" || field == "serial_number" || field == "guid"
}

func unscopedEndpointIdentity(c endpointColumn, previous, next, side int, columns []endpointColumn) bool {
	if !endpointIdentityField(c.field) || next <= c.column {
		return false
	}
	hasPriorPort := false
	for _, other := range columns {
		if other.field == c.field && other.side == 0 && other.column > next {
			// The same identity caption in both blocks can follow each port.
			return false
		}
		if other.field != "port" || other.column <= previous || other.column >= next ||
			(other.side != 0 && other.side != side) {
			continue
		}
		if other.column > c.column {
			return false
		}
		hasPriorPort = true
	}
	return hasPriorPort
}

var endpointHeaderSpacing = strings.NewReplacer("_", " ", "-", " ", "（", "(", "）", ")", "lable", "label")

// Classify a column by its engineering meaning. A rate, role, cage, slot, and
// connector type are deliberately distinct from a physical port name.
func classifyEndpointHeader(raw string) (side, priority int, field string) {
	h := strings.Join(strings.Fields(endpointHeaderSpacing.Replace(strings.ToLower(raw))), " ")
	for i, prefixes := range [][]string{{"a side ", "side a ", "local ", "source ", "本端", "a端"}, {"z side ", "b side ", "side z ", "side b ", "remote ", "destination ", "对端", "z端", "b端"}} {
		for _, prefix := range prefixes {
			if after, found := strings.CutPrefix(h, prefix); found {
				side, h = i+1, after
				break
			}
		}
		if side != 0 {
			break
		}
	}
	if side == 0 {
		// Compact bilingual headers commonly write A设备名/B设备端口.
		if len(h) > 1 && strings.ContainsRune("abz", rune(h[0])) {
			switch suffix := strings.TrimSpace(h[1:]); suffix {
			case "设备", "设备名", "设备名称", "端口", "端口号", "端口名称", "设备端口", "设备端口号", "设备端口名称":
				side = 2
				if h[0] == 'a' {
					side = 1
				}
				h = suffix
			}
		}
	}
	if side == 0 {
		// Some exported headers prepend a label to an otherwise qualified
		// field, such as "switch Z side port name".
		for _, qualifier := range []struct {
			text string
			side int
		}{{"a side ", 1}, {"z side ", 2}, {"b side ", 2}} {
			if prefix, tail, found := strings.Cut(h, qualifier.text); found && prefix != "" {
				side, h = qualifier.side, tail
				break
			}
		}
	}
	// A repeated display caption can have a role qualifier, e.g. 设备名称(STS).
	// Historical or alternate names are not the primary device column.
	if before, after, found := strings.Cut(h, "("); found && strings.HasSuffix(after, ")") {
		qualifier := strings.TrimSuffix(after, ")")
		if qualifier != "" && len(qualifier) <= 8 && strings.Trim(qualifier, "abcdefghijklmnopqrstuvwxyz0123456789") == "" {
			h = strings.TrimSpace(before)
		}
	}
	switch h {
	case "device", "device name", "hostname", "设备名称", "设备名", "设备":
		return side, 3, "device"
	case "server name", "switch name", "服务器名称", "交换机名称":
		if side != 0 {
			return side, 4, "device"
		}
	case "device type", "device category", "设备类型":
		return side, 3, "device_category"
	case "asset id", "asset no", "asset number", "asset code", "资产编号", "资产编码":
		return side, 3, "asset_number"
	case "sn", "serial", "serial number", "device sn", "序列号":
		return side, 3, "serial_number"
	case "guid", "device guid", "system guid":
		return side, 3, "guid"
	case "device no", "device number", "设备编号":
		return side, 1, "device"
	case "name":
		if side != 0 {
			return side, 3, "device"
		}
	case "physical port", "switch port name", "物理端口":
		return side, 5, "port"
	case "port name", "端口名称", "端口名", "设备端口名称":
		return side, 4, "port"
	case "port", "port no", "port number", "端口", "端口号", "设备端口", "设备端口号":
		return side, 3, "port"
	case "port identifier", "total port number", "端口编号", "接口编号":
		return side, 2, "port"
	case "optical module", "optical type", "模块型号", "光模块":
		return side, 3, "module.model"
	case "server label name", "server side label name":
		return 0, 3, "server_label"
	case "breakout channel", "breakout lane", "channel number", "通道编号", "分拆通道":
		return side, 3, "breakout_channel"
	case "slot", "slot no", "slot number", "槽位", "槽位号":
		return side, 3, "slot"
	case "cage", "cage no", "cage number":
		return side, 3, "cage"
	case "device rack", "rack number", "rack no", "机柜编号":
		return side, 3, "rack"
	case "rack unit", "rack u position", "机柜u位", "u位":
		return side, 3, "u_start"
	}
	return side, 0, ""
}

// Unqualified repeated headers are assigned to the segment after each device
// column. Explicit sides take precedence and allow the port before its device.
// This recognizes a layout only when all four endpoint columns are present.
func endpointColumnBindings(headers []string) map[string][]skill.EngineeringBinding {
	var columns, named []endpointColumn
	for index, header := range headers {
		side, priority, field := classifyEndpointHeader(header)
		if field == "" {
			continue
		}
		c := endpointColumn{index + 1, side, priority, field}
		columns = append(columns, c)
		if field == "device" {
			named = append(named, c)
		}
	}
	var device [2]endpointColumn
	for _, c := range named {
		if c.side != 0 && c.priority > device[c.side-1].priority {
			device[c.side-1] = c
		}
	}
	if len(named) == 2 {
		for i, c := range named {
			if c.side == 0 {
				side := i
				if named[1-i].side != 0 {
					side = 2 - named[1-i].side
				}
				if device[side].column == 0 {
					device[side] = c
				}
			}
		}
	}
	byPath := map[string][]endpointColumn{}
	for i, side := range []string{"endpoint_a.", "endpoint_b."} {
		if device[i].column != 0 {
			byPath[side+"device"] = []endpointColumn{device[i]}
			continue
		}
		identity := slices.ContainsFunc(columns, func(c endpointColumn) bool {
			return c.side == i+1 && endpointIdentityField(c.field)
		})
		if !identity {
			return nil
		}
	}
	for _, c := range columns {
		if c.field == "device" {
			continue
		}
		side := c.side
		if c.field == "server_label" {
			for i, d := range device {
				if d.priority == 1 && device[1-i].priority > 1 {
					side, c.field = i+1, "device_label"
				}
			}
		} else if side == 0 {
			best := 0
			for i, d := range device {
				if d.column != 0 && d.column < c.column && d.column > best {
					side, best = i+1, d.column
				}
			}
			if side != 0 && unscopedEndpointIdentity(c, best, device[2-side].column, side, columns) {
				// 夹在前一端端口与后一端设备名之间的孤立标识无法确定归属。
				// 保存原值和坐标，由独立的设备证据解析两端身份。
				path := "source.unscoped_" + c.field
				byPath[path] = append(byPath[path], c)
				continue
			}
		} else {
			c.priority += 10
		}
		if side != 0 {
			path := []string{"endpoint_a.", "endpoint_b."}[side-1] + c.field
			byPath[path] = append(byPath[path], c)
		}
	}
	if len(byPath["endpoint_a.port"]) == 0 || len(byPath["endpoint_b.port"]) == 0 {
		return nil
	}
	bindings := make(map[string][]skill.EngineeringBinding, len(byPath))
	for path, choices := range byPath {
		slices.SortStableFunc(choices, func(a, b endpointColumn) int { return b.priority - a.priority })
		for _, c := range choices {
			bindings[path] = append(bindings[path], skill.EngineeringBinding{Column: c.column, Path: path})
		}
	}
	return bindings
}
