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

// NVIDIA documents the module and CX labels independently of the GPU index.
// CX0 alone is ambiguous across the two modules. Never use an OS mlx index as
// an expected hardware identity or apply an OEM-equivalent table to another SKU.
func computeEndpointAffinity(d device, port cm.CmdbPortTemplate) *cm.CmdbPlanningGPUAffinity {
	source := dgxModuleAffinityModels[d.model.ModelId]
	if source == "" || d.model.ModelRevisionId == uuid.Nil {
		return nil
	}
	parent, channel, ok := strings.Cut(port.TemplatePath, planningModePath)
	if !ok {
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
