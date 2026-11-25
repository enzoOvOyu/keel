package cmdb

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"keel/services/api/internal/iam"
)

func TestProvisionInventoryRequiresStrongIdentityAndKeepsCanonicalParent(t *testing.T) {
	asset, boot := uuid.New(), uuid.New()
	gpu := "GPU-11111111-2222-3333-4444-555555555555"
	result := ReviewedProvisionDiscovery{AssetID: asset, BootID: boot.String(),
		GPU: []ProvisionGPUFact{{UUID: gpu, PCIBDF: "0000:03:00.0", Slot: "PCIe4"}},
		Hardware: []ProvisionComponentFact{
			{ComponentType: "cpu", Serial: "To Be Filled By O.E.M.", Slot: "Socket 1"},
			{ComponentType: "drive", Serial: "disk-device-c91b"},
			{ComponentType: "nic", PCIBDF: "0000:04:00.0", Slot: "PCIe5"},
			{ComponentType: "hca", IBGUID: "02:22:33:44:55:66:77:88"},
			{ComponentType: "memory", Serial: "DEADBEEF", Slot: "DIMM B1"},
			{ComponentType: "memory", Serial: "DEADBEEF", Slot: "DIMM A2"},
			{ComponentType: "storage_controller", Serial: "00000000", PCIBDF: "0000:05:00.0"},
		}}
	got, err := (&Service{}).provisionInventoryObservations(context.Background(), iam.Principal{}, result)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("expected GPU, physical drive and HCA; found %#v", got)
	}
	for _, item := range got {
		if item.Observation.ParentCiId != asset || item.Observation.SlotId != nil {
			t.Fatalf("actual root CI and raw slot evidence must stay separate: %#v", item)
		}
	}
	if got[0].CI != uuid.NewSHA1(asset, []byte("provision-gpu-candidate:"+gpu)) ||
		got[0].Slot != "PCIe4" || got[0].Observation.ExternalRefs[1].Generation == nil {
		t.Fatalf("legacy GPU candidate identity and scoped BDF changed: %#v", got[0])
	}
	if !slices.ContainsFunc(got, func(item provisionInventoryItem) bool {
		return item.Observation.ComponentType == "drive" && item.Observation.ExternalRefs[0].ScopeCiId != nil &&
			*item.Observation.ExternalRefs[0].ScopeCiId == asset
	}) {
		t.Fatal("drive serial lost the physical host scope")
	}
	if !slices.ContainsFunc(got, func(item provisionInventoryItem) bool {
		return item.Observation.ComponentType == "hca" && item.Observation.ExternalRefs[0].IdentifierValue == "0222334455667788"
	}) {
		t.Fatal("strong HCA identity was not normalized")
	}
}
