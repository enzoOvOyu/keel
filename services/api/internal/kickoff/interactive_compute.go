package kickoff

import c "keel/services/api/internal/kickoffclient"

// 计算平台来自设备组，不保留构造表单时遗留的默认B300标签。
func normalizeComputeGroups(in *c.KickoffInteractiveInput) {
	profiles := []c.KickoffInteractiveInputEquipmentProfiles{}
	seen := map[string]bool{}
	for i := range in.DeviceGroups {
		g := &in.DeviceGroups[i]
		if g.Platform == nil {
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
	if len(profiles) > 0 {
		in.EquipmentProfiles = profiles
	}
}
