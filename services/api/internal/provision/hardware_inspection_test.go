package provision

import (
	"context"
	"testing"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

func TestHardwareInspectionValidatesExplicitAssetSelection(t *testing.T) {
	ids := make([]uuid.UUID, 21)
	for i := range ids {
		ids[i] = uuid.New()
	}
	for _, test := range []struct {
		name string
		in   h.ProvisionHardwareInspectionRequest
		want bool
	}{
		{"one target", h.ProvisionHardwareInspectionRequest{Kind: "verify", AssetIds: ids[:1]}, true},
		{"maximum", h.ProvisionHardwareInspectionRequest{Kind: "inventory", AssetIds: ids[:20]}, true},
		{"empty", h.ProvisionHardwareInspectionRequest{Kind: "bios"}, false},
		{"over limit", h.ProvisionHardwareInspectionRequest{Kind: "bios", AssetIds: ids}, false},
		{"duplicate", h.ProvisionHardwareInspectionRequest{Kind: "verify", AssetIds: []uuid.UUID{ids[0], ids[0]}}, false},
		{"empty identity", h.ProvisionHardwareInspectionRequest{Kind: "verify", AssetIds: []uuid.UUID{uuid.Nil}}, false},
		{"mutation kind", h.ProvisionHardwareInspectionRequest{Kind: "power", AssetIds: ids[:1]}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := validHardwareInspection(test.in); got != test.want {
				t.Fatalf("validation = %v, want %v", got, test.want)
			}
		})
	}
}

func TestHardwareInspectionRetainsIndependentDeviceFailures(t *testing.T) {
	ok := h.ProvisionHardwareInspectionItem{AssetId: uuid.New(), Status: "succeeded"}
	timeout := hardwareInspectionReadError(uuid.New(), context.DeadlineExceeded)
	unsupported := hardwareInspectionReadError(uuid.New(), &redfish.Error{Code: "REDFISH_UNSUPPORTED"})
	auth := hardwareInspectionReadError(uuid.New(), &redfish.Error{Code: "REDFISH_AUTH"})
	identity := hardwareInspectionReadError(uuid.New(), businessFailure(409, "PROVISION_BMC_IDENTITY_MISMATCH", "identity differs"))

	if timeout.Status != "unavailable" || unsupported.Status != "unsupported" || auth.Status != "failed" || identity.Status != "unknown" {
		t.Fatalf("unexpected failure classification: %s, %s, %s, %s", timeout.Status, unsupported.Status, auth.Status, identity.Status)
	}
	if hardwareInspectionRollup([]h.ProvisionHardwareInspectionItem{ok}) != "succeeded" ||
		hardwareInspectionRollup([]h.ProvisionHardwareInspectionItem{ok, timeout}) != "partial" ||
		hardwareInspectionRollup([]h.ProvisionHardwareInspectionItem{auth, unsupported, identity}) != "failed" {
		t.Fatal("incorrect roll-up for independent device results")
	}
}

func TestHardwareInspectionRedactsBIOSPasswordsWithoutRegistry(t *testing.T) {
	id := uuid.New()
	inventory := redfish.Inventory{Systems: []redfish.System{{URI: "/redfish/v1/Systems/1", UUID: id.String(), Serial: "serial",
		BIOS: &redfish.BIOS{
			Current: map[string]any{"AdminPassword": "private", "NumLock": true},
			Pending: map[string]any{"BootPassword": "private"},
		}}}}
	binding := hardwareBinding{Asset: uuid.New(), SystemUUID: id, Serial: "serial", Access: "reachable"}
	snapshot, err := hardwareSnapshotForBinding(inventory, binding)
	if err != nil {
		t.Fatal(err)
	}
	binding.Snapshot = &snapshot
	result := hardwareBIOSResponse(binding)
	if result.Current["NumLock"] != true || len(result.Current) != 1 || len(result.Pending) != 0 {
		t.Fatal("public BIOS inspection included a password attribute")
	}
}
