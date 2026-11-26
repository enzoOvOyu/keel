package planning

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
)

var dgxModuleAffinityModels = map[uuid.UUID]string{
	uuid.MustParse("eb439d87-7169-4498-ae58-5515862b98db"): "https://docs.nvidia.com/dgx/dgxh100-user-guide/introduction-to-dgxh100.html#network-modules",
	uuid.MustParse("2aa16539-7bf5-57ab-b5bc-947fb2c1fb08"): "https://docs.nvidia.com/dgx/dgxh100-user-guide/introduction-to-dgxh100.html#network-modules",
	uuid.MustParse("05c56846-351f-44bc-a5c5-0ebfcdc01265"): "https://docs.nvidia.com/dgx/dgxb200-user-guide/introduction-to-dgxb200.html#network-modules",
	uuid.MustParse("7b904901-3919-5db1-bf5d-418190ac78cb"): "https://docs.nvidia.com/dgx/dgxb200-user-guide/introduction-to-dgxb200.html#network-modules",
}

type dgxModuleEndpoint struct{ gpu, module, cx int }

var dgxModuleGPUAssignments = map[string]dgxModuleEndpoint{
	"cluster/OSFP1/1": {7, 1, 0}, "cluster/OSFP1/2": {4, 1, 1},
	"cluster/OSFP2/1": {6, 1, 2}, "cluster/OSFP2/2": {5, 1, 3},
	"cluster/OSFP3/1": {2, 0, 2}, "cluster/OSFP3/2": {1, 0, 3},
	"cluster/OSFP4/1": {3, 0, 0}, "cluster/OSFP4/2": {0, 0, 1},
}

var dgxB300Model = uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")

// The published B300 port table identifies the CX8 functions by OSFP cage.
// Join those functions to the eight GPU indices of NVIDIA's reference PCIe map.
var dgxB300CageGPUIndex = map[string]int{
	"cluster/OSFP1": 7, "cluster/OSFP2": 4, "cluster/OSFP3": 6, "cluster/OSFP4": 5,
	"cluster/OSFP5": 0, "cluster/OSFP6": 3, "cluster/OSFP7": 1, "cluster/OSFP8": 2,
}

// NVIDIA documents the module and CX labels independently of the GPU index.
// CX0 alone is ambiguous across the two modules. Never use an OS mlx index as
// an expected hardware identity or apply an OEM-equivalent table to another SKU.
func computeEndpointAffinity(d device, port cm.CmdbPortTemplate) *cm.CmdbPlanningGPUAffinity {
	if d.model.ModelRevisionId == uuid.Nil {
		return nil
	}
	parent, channel, split := strings.Cut(port.TemplatePath, planningModePath)
	if d.model.ModelId == dgxB300Model {
		if gpu, ok := dgxB300CageGPUIndex[parent]; ok {
			basis := cm.CmdbPlanningGPUAffinityGpuLabelBasis("reference_index")
			portSource := "https://docs.nvidia.com/dgx/dgxb300-user-guide/introduction-to-dgxb300.html#dgx-b300-port-description"
			return &cm.CmdbPlanningGPUAffinity{
				GpuSlot: gpu, GpuLabelBasis: &basis, NicLabel: "ConnectX-8/" + strings.TrimPrefix(parent, "cluster/"),
				ModelRevisionId: d.model.ModelRevisionId, PortSourceUrl: &portSource,
				SourceUrl: "https://docs.nvidia.com/ai-enterprise/planning-resource/optimizing-vm-configuration-ai-inference-blackwell-ultra-hgx/appendix/#b300-nvl8-physical-topology",
			}
		}
		return nil
	}
	source := dgxModuleAffinityModels[d.model.ModelId]
	if source == "" || !split {
		return nil
	}
	_, lane, _ := strings.Cut(channel, "/")
	if m, ok := dgxModuleGPUAssignments[parent+"/"+lane]; ok {
		return &cm.CmdbPlanningGPUAffinity{GpuSlot: m.gpu, NicLabel: fmt.Sprintf("module-%d/CX%d", m.module, m.cx),
			ModelRevisionId: d.model.ModelRevisionId, SourceUrl: source}
	}
	return nil
}

func affinityJSON(d device, port cm.CmdbPortTemplate) string {
	affinity := computeEndpointAffinity(d, port)
	if affinity == nil {
		return ""
	}
	raw, _ := json.Marshal(affinity)
	return string(raw)
}
