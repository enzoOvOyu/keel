package kickoff

import c "keel/services/api/internal/kickoffclient"

// 计算平台来自设备组，不保留构造表单时遗留的默认B300标签。
func normalizeComputeGroups(in *c.KickoffInteractiveInput) {
	profiles := []c.KickoffInteractiveInputEquipmentProfiles{}
	seen := map[string]bool{}
	legacyCompute := false
	for i := range in.DeviceGroups {
		g := &in.DeviceGroups[i]
		switch deref(g.Role) {
		case "cpu_compute", "cpu_server", "management_server", "storage_server":
			g.Platform = nil
			continue
		}
		if (g.AssetType != "server" && g.AssetType != "rack_scale_system" && g.AssetType != "compute_tray") ||
			(g.Purpose != "" && g.Purpose != "compute" && g.Purpose != "training" && g.Purpose != "inference" && deref(g.Role) != "gpu_compute") {
			g.Platform = nil
			continue
		}
		if g.Platform == nil {
			legacyCompute = legacyCompute || g.ModelRevisionId != nil
			continue
		}
		platform := string(*g.Platform)
		if platform == "gb200" || platform == "gb300" {
			g.AssetType = "rack_scale_system"
			g.Purpose = "compute"
			g.Role = nil
			g.FixedUStart = nil
			g.FixedUPositions = nil
			g.SameRack = nil
			g.SeparateRacks = nil
		}
		if !seen[platform] {
			seen[platform] = true
			profiles = append(profiles, c.KickoffInteractiveInputEquipmentProfiles(platform))
		}
	}
	if len(profiles) > 0 || !legacyCompute {
		in.EquipmentProfiles = profiles
	}
}
