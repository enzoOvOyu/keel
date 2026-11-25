package provision

import (
	"strings"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

// 已识别的唯一 GPU 可以作为独立事实。只有完整回采才能证明实际数量。
func discoveryGPUInventory(d DiscoveryResult) ([]DiscoveryGPU, h.ProvisionBaselineRecordGpuInventoryState) {
	state := d.GPUInventoryState
	complete := state == "" || state == "empty" || state == "observed"
	seen := make(map[uuid.UUID]int, len(d.GPU))
	gpus := make([]DiscoveryGPU, 0, len(d.GPU))
	for _, gpu := range d.GPU {
		value := strings.TrimSpace(gpu.UUID)
		if len(value) != 40 || !strings.EqualFold(value[:4], "GPU-") {
			complete = false
			continue
		}
		id, err := uuid.Parse(value[4:])
		if err != nil || id == uuid.Nil {
			complete = false
			continue
		}
		if index, duplicate := seen[id]; duplicate {
			complete = false
			previous := &gpus[index]
			if !strings.EqualFold(previous.PCIBDF, gpu.PCIBDF) {
				previous.PCIBDF = ""
			}
			if previous.Slot != gpu.Slot {
				previous.Slot = ""
			}
			if !strings.EqualFold(previous.Name, gpu.Name) {
				previous.Name = ""
			}
			continue
		}
		seen[id] = len(gpus)
		gpu.UUID = "GPU-" + id.String()
		gpus = append(gpus, gpu)
	}
	switch {
	case complete && state != "empty" && len(gpus) > 0:
		return gpus, "observed"
	case complete && state == "empty" && len(gpus) == 0:
		return gpus, "empty"
	default:
		return gpus, "not_collected"
	}
}
