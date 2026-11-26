package cmdb

import (
	"encoding/json"
	api "keel/services/api/internal/platform/httpapi"
	"strings"
)

// A scope describes captured evidence; it never manufactures Fabric identity or protocol facts.
func topologyNetworkDescriptor(key string, refs []string) api.TopologyNetworkScope {
	v := api.TopologyNetworkScope{Key: key, Label: key, State: "recorded", SourceRefs: refs, PlaneType: "unknown", ClassificationBasis: "unclassified", Support: "partial", MissingFields: []string{"fabric_membership"}}
	switch {
	case key == "multi_purpose":
		v.ClassificationBasis = "interface_purpose"
		v.Label = "多用途端接 / Multi-purpose connections"
		v.State = "unclassified"
		v.MissingFields = append(v.MissingFields, "plane_membership_resolution")
	case key == "unclassified":
		v.Label = "未分类物理端接 / Unclassified physical connections"
		v.State = "unclassified"
		v.MissingFields = append(v.MissingFields, "network_plane_type")
	case strings.HasPrefix(key, "reviewed:nvl72:"):
		v.ClassificationBasis = "reviewed_role"
		labels := map[string]string{
			"compute_pa":       "NVL72 · PA 计算网 / Compute PA",
			"compute_pb":       "NVL72 · PB 计算网 / Compute PB",
			"north_south":      "NVL72 · 南北向 / North–south",
			"oob":              "NVL72 · 带外管理 / OOB",
			"power_management": "NVL72 · 电源管理 / Power management",
		}
		v.Label = labels[strings.TrimPrefix(key, "reviewed:nvl72:")]
		v.PlaneType = "other"
		if strings.HasSuffix(key, ":oob") || strings.HasSuffix(key, ":power_management") {
			v.PlaneType = "out_of_band_management"
		}
	case strings.HasPrefix(key, "planned:"), strings.HasPrefix(key, "planned-plane:"):
		kind, payload, _ := strings.Cut(key, ":")
		var parts []string
		if json.Unmarshal([]byte(payload), &parts) == nil && (kind == "planned-plane" && len(parts) == 3 || kind == "planned" && len(parts) == 4) {
			v.ClassificationBasis = "planned_wiring"
			v.Technology = &parts[0]
			v.PlaneType = api.TopologyNetworkScopePlaneType(parts[0])
			if parts[0] != "ethernet" && parts[0] != "infiniband" {
				v.PlaneType = "other"
			}
			v.Label = strings.Trim(strings.Join([]string{parts[1], "Plane " + parts[2]}, " · "), " ·")
			if kind == "planned" {
				rail := parts[3]
				if rail == "" {
					rail = "—"
				}
				v.Label += " · Rail " + rail
			}
		}
	case key == "role:oob":
		v.Label = "OOB · 登记角色端接 / Reviewed role connections"
		v.PlaneType = "out_of_band_management"
		v.ClassificationBasis = "reviewed_role"
	case key == "hardware:nvlink":
		v.Label = "NVLink / NVSwitch"
		v.PlaneType = "nvlink"
		v.ClassificationBasis = "hardware_relationship"
		x := "nvlink"
		v.Technology = &x
	case strings.HasPrefix(key, "technology:"):
		x := strings.TrimPrefix(key, "technology:")
		v.Technology = &x
		v.ClassificationBasis = "connection_technology"
		v.Label = x + " · 物理端接 / Physical connections"
		switch strings.ToLower(x) {
		case "ethernet":
			v.PlaneType = "ethernet"
		case "infiniband", "ib":
			v.PlaneType = "infiniband"
		case "nvlink":
			v.PlaneType = "nvlink"
		default:
			v.PlaneType = "other"
		}
	case strings.HasPrefix(key, "purpose:"):
		x := strings.TrimPrefix(key, "purpose:")
		v.Purpose = &x
		v.Label = x
		v.ClassificationBasis = "interface_purpose"
		switch strings.ToLower(x) {
		case "roce":
			v.PlaneType = "ethernet"
			t := "ethernet"
			p := "roce"
			v.Technology = &t
			v.Protocol = &p
		case "ethernet":
			v.PlaneType = "ethernet"
			t := "ethernet"
			v.Technology = &t
		case "ib", "infiniband":
			v.PlaneType = "infiniband"
		case "nvlink", "nvswitch":
			v.PlaneType = "nvlink"
		case "oob", "bmc", "out_of_band_management", "out-of-band-management":
			v.PlaneType = "out_of_band_management"
		case "management", "inband", "in_band_management", "in-band-management":
			v.PlaneType = "in_band_management"
		case "storage":
			v.PlaneType = "storage"
		default:
			v.PlaneType = "other"
		}
	}
	return v
}
