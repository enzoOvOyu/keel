package skill

import (
	c "keel/services/api/internal/kickoffclient"
	"slices"
	"strings"
)

// Match each stated use independently: a module can serve RDMA uplinks and a TCP Leaf.
func BOMMaterialApplications(raw string) *[]c.KickoffMaterialApplication {
	var out []c.KickoffMaterialApplication
	for _, use := range strings.FieldsFunc(strings.ToUpper(raw), func(r rune) bool { return r == '+' || r == ';' || r == '；' }) {
		plane := ""
		switch {
		case strings.Contains(use, "OOB") || strings.Contains(use, "IPMI") || strings.Contains(use, "带外"):
			plane = "oob"
		case strings.Contains(use, "存储") || strings.Contains(use, "STORAGE") || strings.Contains(use, "HPS"):
			plane = "storage"
		case strings.Contains(use, "RDMA") || strings.Contains(use, "计算网") || strings.Contains(use, "COMPUTE"):
			plane = "compute"
		case strings.Contains(use, "TCP") || strings.Contains(use, "带内") || strings.Contains(use, "IN-BAND") || strings.Contains(use, "MANAGEMENT"):
			plane = "management"
		default:
			continue
		}
		tier := "access"
		toSwitch := strings.Contains(use, "TOR→LF") || strings.Contains(use, "LEAF→SPINE") || strings.Contains(use, "→MGC") || strings.Contains(use, "→IAG")
		if toSwitch || strings.Contains(use, "上联") || strings.Contains(use, "UPLINK") || strings.Contains(use, "-TOR两端") || strings.Contains(use, "-LF侧") {
			tier = "uplink"
		}
		key := c.KickoffMaterialApplication(plane + "_" + tier)
		if !slices.Contains(out, key) {
			out = append(out, key)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}
