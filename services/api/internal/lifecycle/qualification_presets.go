package lifecycle

import (
	"regexp"

	"keel/services/api/internal/lifecycle/evidence"

	h "keel/services/api/internal/platform/httpapi"
)

var qualificationSuiteKey = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

func qualificationPresets() []h.LifecycleQualificationPreset {
	modelPreset := func(key, label, model string, nvl, mixedPrecision bool) h.LifecycleQualificationPreset {
		node := h.LifecycleProfessionalUnit("node")
		gpus := 8
		if nvl {
			gpus, node = 4, "rack"
		}
		profile := func(kind h.LifecycleProfessionalKind, workspace h.LifecycleProfessionalWorkspaceType, unit h.LifecycleProfessionalUnit, config map[string]any, zeroMetric string) h.LifecycleProfessionalProfileInput {
			criteria := []h.LifecycleProfessionalCriterion{}
			if zeroMetric != "" {
				criteria = append(criteria, h.LifecycleProfessionalCriterion{Metric: zeroMetric, Unit: "count", Operator: "eq", Threshold: 0})
			}
			return h.LifecycleProfessionalProfileInput{Label: string(kind), Kind: kind, Workspace: workspace,
				SuiteKey: &key, Unit: unit, Configuration: config, Criteria: criteria, Required: kind != "fio"}
		}
		transport := "nvlink"
		profiles := []h.LifecycleProfessionalProfileInput{
			profile("cpu", "baseline", "node", map[string]any{"duration_seconds": 30, "threads": 1}, ""),
			profile("memory_bandwidth", "baseline", "node", map[string]any{}, ""),
			profile("software_packages", "baseline", "node", map[string]any{}, "package_mismatches"),
			profile("cuda_functional", "baseline", "node", map[string]any{"gpus_per_node": gpus}, "cuda_failures"),
			profile("dcgm", "baseline", "node", map[string]any{"diagnostic_level": 2}, "diagnostic_failures"),
			profile("nccl", "gpu_communication", node, map[string]any{"collective": "all_reduce", "message_sizes": []int{8, 1024, 1048576, 16777216, 67108864, 268435456}, "gpus_per_node": gpus, "iterations": 20, "warmup_iterations": 5, "transport": transport}, ""),
			profile("nvbandwidth", "gpu_communication", node, map[string]any{"test_case": "device_to_device_memcpy_read_ce", "gpus_per_node": gpus, "transport": transport}, ""),
			profile("hpl", "stability", node, map[string]any{"duration_seconds": 3600, "sample_interval_seconds": 10, "gpus_per_node": gpus}, "correctness_errors"),
			profile("fio", "stability", "node", map[string]any{"duration_seconds": 60}, "io_errors"),
		}
		if nvl {
			profiles[6].Configuration["test_case"] = "multinode_device_to_device_memcpy_read_ce"
		}
		if mixedPrecision {
			profiles[7].Kind, profiles[7].Label = "hpl_mxp", "hpl_mxp"
		}
		scaleOut := profile("nccl", "gpu_communication", "multi_node", map[string]any{
			"collective": "all_reduce", "message_sizes": []int{8, 1024, 1048576, 16777216, 67108864, 268435456},
			"gpus_per_node": gpus, "iterations": 20, "warmup_iterations": 5, "transport": "rdma",
		}, "")
		scaleOut.Required = false
		profiles = append(profiles, scaleOut)
		rackCheck := "placement"
		if nvl {
			rackCheck = "rack_assembly"
		}
		return h.LifecycleQualificationPreset{Key: key, Label: label, ModelFamily: model, Input: h.LifecycleQualificationPlanInput{
			Title: label,
			Requirements: []h.LifecycleQualificationRequirement{
				{Workspace: "facilities", Phase: "planning", CheckKey: "placement"},
				{Workspace: "facilities", Phase: "installed", CheckKey: rackCheck},
				{Workspace: "network", Phase: "network_implementation", CheckKey: "physical_links"},
				{Workspace: "network", Phase: "network_implementation", CheckKey: "network_delivery"},
				{Workspace: "baseline", Phase: "installed", CheckKey: "hardware_inventory"},
				{Workspace: "baseline", Phase: "installed", CheckKey: "software_baseline"},
				{Workspace: "baseline", Phase: "installed", CheckKey: "gpu_identity"},
			},
			Profiles: profiles,
		}}
	}
	networkKey := "fabric_rdma"
	return []h.LifecycleQualificationPreset{
		modelPreset("b300_node", "B300 8-GPU qualification", "B300", false, true),
		modelPreset("gb200_nvl72", "GB200 NVL72 qualification", "GB200 NVL72", true, false),
		modelPreset("gb300_nvl72", "GB300 NVL72 qualification", "GB300 NVL72", true, true),
		{Key: networkKey, Label: "Fabric RDMA qualification", ModelFamily: "Fabric", Input: h.LifecycleQualificationPlanInput{
			Title: "Fabric RDMA qualification",
			Requirements: []h.LifecycleQualificationRequirement{
				{Workspace: "network", Phase: "network_implementation", CheckKey: "physical_links"},
				{Workspace: "network", Phase: "network_implementation", CheckKey: "network_delivery"},
				{Workspace: "network", Phase: "network_implementation", CheckKey: "network_assurance"},
			},
			Profiles: []h.LifecycleProfessionalProfileInput{{
				Label: "RDMA", Kind: "rdma", Workspace: "network", SuiteKey: &networkKey, Unit: "multi_node", Required: true,
				Configuration: map[string]any{"message_size": 65536, "duration_seconds": 30},
				Criteria:      []h.LifecycleProfessionalCriterion{},
			}, {
				Label: "Network failover", Kind: "network_failover", Workspace: "network", SuiteKey: &networkKey, Unit: "multi_node",
				Configuration: map[string]any{"duration_seconds": 30, "failover_mode": "bond"},
				Criteria:      []h.LifecycleProfessionalCriterion{{Metric: "network_failover_recovery_failures", Unit: "count", Operator: "eq", Threshold: 0}},
			}},
		}},
	}
}

func catalogSuiteTarget(profile h.LifecycleProfessionalProfile, target evidence.DeliveryTarget) bool {
	if profile.SuiteKey == nil {
		return true
	}
	switch *profile.SuiteKey {
	case "b300_node":
		return target.AssetType == "server" && target.ExpectedGPUCount != nil && *target.ExpectedGPUCount == 8 && catalogModelKeyword(target, "B300")
	case "gb200_nvl72":
		return target.AssetType == "compute_tray" && catalogModelKeyword(target, "GB200")
	case "gb300_nvl72":
		return target.AssetType == "compute_tray" && catalogModelKeyword(target, "GB300")
	}
	return true
}
