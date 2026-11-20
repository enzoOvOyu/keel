package cmdb

import "testing"

func TestTopologyNetworkDescriptor(t *testing.T) {
	for _, c := range []struct{ key, kind, basis string }{{"reviewed:nvl72:compute_pa", "other", "reviewed_role"}, {"reviewed:nvl72:compute_pb", "other", "reviewed_role"}, {"reviewed:nvl72:power_management", "out_of_band_management", "reviewed_role"}, {"role:oob", "out_of_band_management", "reviewed_role"}, {"purpose:roce", "ethernet", "interface_purpose"}, {"purpose:storage", "storage", "interface_purpose"}, {"technology:infiniband", "infiniband", "connection_technology"}, {"hardware:nvlink", "nvlink", "hardware_relationship"}, {"purpose:customer-plane", "other", "interface_purpose"}, {"unclassified", "unknown", "unclassified"}} {
		d := topologyNetworkDescriptor(c.key, []string{"revision-evidence"})
		if string(d.PlaneType) != c.kind || string(d.ClassificationBasis) != c.basis || d.FabricId != nil || len(d.SourceRefs) != 1 {
			t.Fatalf("scope must preserve evidence without inventing a Fabric: %+v", d)
		}
	}
	if d := topologyNetworkDescriptor("reviewed:nvl72:compute_pa", nil); d.Protocol != nil || d.Technology != nil || d.Support != "partial" {
		t.Fatal("reviewed NVL72 scope must not invent protocol, technology or verified membership")
	}
	if topologyNetworkDescriptor("purpose:storage", nil).Protocol != nil {
		t.Fatal("storage purpose must not invent a protocol")
	}
}
