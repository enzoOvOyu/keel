package planning

import (
	"strings"
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestDeviceDemandUsesSelectedNetworkPurposeAndScope(t *testing.T) {
	in, models := fixture(4, 2)
	in.DeviceGroups[0].NetworkGroup = ptr("gpu")
	cpu := in.DeviceGroups[0]
	cpu.GroupKey, cpu.Purpose, cpu.NetworkGroup = "CPU", "cpu_compute", ptr("service")
	aggregation := cpu
	aggregation.GroupKey, aggregation.AssetType, aggregation.Purpose = "AGG", "switch", "oob"
	aggregation.Role = ptr("oob_aggregation")
	in.DeviceGroups = append(in.DeviceGroups, cpu, aggregation)
	in.IncludeOob = ptr(true)
	in.SiteConstraints = &c.KickoffSitePlanningConstraints{
		StorageGroups: ptr([]c.KickoffSiteStorageGroup{{NetworkGroup: "service", Mode: "converged", Source: ptr(c.KickoffSiteStorageGroupSource("project"))}}),
	}
	areas := map[string]string{}
	for _, section := range DeviceDemand(in, models, "en") {
		areas[string(section.Area)] = strings.Join(section.Checks, "\n")
	}
	if !strings.Contains(areas["compute"], "gpu · Add a compute") ||
		strings.Contains(areas["compute"], "service · Add a compute") {
		t.Fatalf("CPU scope must not be counted as GPU demand: %v", areas)
	}
	if !strings.Contains(areas["access"], "service · In-band or converged storage") ||
		!strings.Contains(areas["access"], "service · Project storage selected") ||
		strings.Contains(areas["access"], "Dedicated storage selected") {
		t.Fatalf("converged access must use its own scope and switch role: %v", areas)
	}
	if !strings.Contains(areas["oob"], "service · Add an OOB access switch") {
		t.Fatalf("aggregation must not replace OOB access: %v", areas)
	}
}
