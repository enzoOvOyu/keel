package kickoff

import (
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func applyPlanningModelProfiles(in *c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) error {
	for i := range in.DeviceGroups {
		g := &in.DeviceGroups[i]
		m, exists := models[deref(g.ModelRevisionId)]
		if !exists || m.Specification.Infrastructure == nil {
			continue
		}
		profile := m.Specification.Infrastructure
		bound := string(deref(profile.ComputePlatform))
		if bound == "" {
			bound = skill.MatrixPlatform(m.ModelId)
		}
		if bound != "" {
			platform := c.KickoffInteractiveDeviceGroupPlatform(bound)
			if g.Platform != nil && *g.Platform != platform {
				return planningError("PLATFORM_MODEL_CONFLICT", g.GroupKey+": 所选平台与型号配置不一致 / Platform differs from selected model revision")
			}
			g.Platform = &platform
		}
		if profile.Category == "server" && (g.Purpose == "compute" || g.Purpose == "training" || g.Purpose == "inference") {
			g.AssetType = "server"
		}
		if profile.Category == "rack_scale_system" {
			g.AssetType = "rack_scale_system"
			g.Purpose = "compute"
			g.FixedUStart = nil
			g.FixedUPositions = nil
			g.SameRack = nil
			g.SeparateRacks = nil
		}
	}
	normalizeComputeGroups(in)
	return nil
}

// 计算平台来自设备组，不保留构造表单时遗留的默认B300标签。
func normalizeComputeGroups(in *c.KickoffInteractiveInput) {
	profiles := []c.KickoffInteractiveInputEquipmentProfiles{}
	seen := map[string]bool{}
	legacyCompute := false
	for i := range in.DeviceGroups {
		g := &in.DeviceGroups[i]
		switch deref(g.Role) {
		case "cpu_compute", "cpu_server", "management_server", "storage_server", "fabric_manager":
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
		if platform == "gb200" || platform == "gb300" || platform == "vera_rubin" {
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
