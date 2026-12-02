package ports

import (
	"strings"

	"github.com/google/uuid"
)

type ProvisionBootPath struct {
	TargetID, TargetPortID, SwitchID, SwitchPortID uuid.UUID
	Group, Plane                                   string
	Purposes                                       []string
	ObservedMACs                                   []string
}

// ProvisionNetworkPurpose 将固定端接映射到主机用途。共享带内的存储口和产品私有后端各有独立含义。
func ProvisionNetworkPurpose(fabricType, plane, purpose string) string {
	normalize := func(s string) string {
		return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
	}
	family, layer, usage := normalize(fabricType), normalize(plane), normalize(purpose)
	for _, v := range []string{family, layer, usage} {
		if v == "oob" || strings.HasPrefix(v, "oob_") || v == "bmc" || v == "out_of_band" || v == "out_of_band_management" {
			return "oob"
		}
	}
	if layer == "storage_backend" || usage == "storage_backend" || family == "storage_backend" {
		return "storage_backend"
	}
	if usage == "storage_inband" {
		return "storage"
	}
	for _, v := range []string{family, layer, usage} {
		switch v {
		case "compute", "gpu_compute", "infiniband", "roce", "rocev2":
			return "gpu_compute"
		case "storage", "storage_frontend":
			return "storage"
		case "management", "host_management", "inband", "in_band", "inband_management", "in_band_management":
			return "inband"
		}
	}
	if layer == "a" || layer == "b" {
		return "gpu_compute"
	}
	if purpose != "" {
		return purpose
	}
	return fabricType
}
