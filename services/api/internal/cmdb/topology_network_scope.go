package cmdb

import (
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
