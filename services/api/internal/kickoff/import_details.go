package kickoff

import (
	"encoding/json"
	"fmt"
	"keel/services/api/internal/kickoff/ports"
	"strconv"
	"strings"
)

func reviewedImportDetails(v reviewCandidate) ports.ReviewedImportDetails {
	a := attributes(v)
	out := ports.ReviewedImportDetails{EntityType: textField(v.Content, "entity_type"), ModelName: textField(a, "model_name"), Manufacturer: textField(a, "manufacturer"), DeviceRole: textField(a, "device_role"), RackName: textField(a, "rack_name"), MountingFace: textField(a, "mounting_face"), Engineering: map[string]string{}, Units: map[string]string{}}
	out.GeneratedPlanning = v.Generation != nil
	out.UStart, _ = a["u_start"].(float64)
	out.UHeight, _ = a["u_height"].(float64)
	if out.EntityType == "device" && out.UHeight == 0 && out.UStart > 0 &&
		textField(a, "asset_type") != "rack_scale_system" && a["source_nvl72_member"] != true {
		var enrichment struct {
			Model struct {
				Specification struct {
					Height float64 `json:"u_height"`
				} `json:"specification"`
			} `json:"model_revision"`
		}
		if json.Unmarshal(v.Enrichment, &enrichment) == nil {
			out.UHeight = enrichment.Model.Specification.Height
		}
	}
	for key, dest := range map[string]map[string]string{"engineering": out.Engineering, "engineering_units": out.Units} {
		if values, ok := a[key].(map[string]any); ok {
			for k, v := range values {
				if strings.HasPrefix(k, "connection.") || strings.HasSuffix(k, ".device_candidate_id") || strings.HasSuffix(k, ".identity_conflict") {
					continue
				}
				switch v.(type) {
				case string, float64, bool:
					dest[k] = fmt.Sprint(v)
				}
			}
		}
	}
	if out.EntityType == "physical_connection" {
		if length, ok := a["length_mm"].(float64); ok && length > 0 {
			out.Engineering["cable.length"] = strconv.FormatFloat(length, 'f', -1, 64)
			out.Units["cable.length"] = "mm"
		}
	}
	for _, field := range []string{"management_ip", "management_gateway", "management_interface", "loopback_ip", "loopback_interface", "network_plane"} {
		semantic := field
		if field == "network_plane" {
			semantic = "plane"
		}
		if value := out.Engineering["network."+semantic]; value != "" && out.Engineering[field] == "" {
			out.Engineering[field] = value
		}
	}
	if out.EntityType == "interface" {
		if name, address := textField(a, "interface_name"), textField(a, "address"); name != "" && address != "" {
			switch textField(a, "network_purpose") {
			case "management", "oob", "out_of_band_management", "in_band_management":
				out.Engineering["management_ip"], out.Engineering["management_interface"] = address, name
			case "loopback":
				out.Engineering["loopback_ip"], out.Engineering["loopback_interface"] = address, name
			default:
				out.Engineering["interface_address."+name] = address
			}
		}
	}
	if out.DeviceRole == "" {
		out.DeviceRole = out.Engineering["device.role"]
	}
	if out.DeviceRole == "" {
		if proposal, ok := a["engineering_roles"].(map[string]any); ok {
			if roles, ok := proposal["roles"].([]any); ok && len(roles) == 1 {
				out.DeviceRole, _ = roles[0].(string)
			}
		}
	}
	return out
}
