package provision

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/provision/redfish"
)

func TestInstallBMCCannotReplaceSerialOnKnownEndpoint(t *testing.T) {
	const endpoint = "https://bmc.example.test"
	asset, system := uuid.New(), uuid.New()
	existing := hardwareBinding{Asset: asset, Endpoint: endpoint, SystemUUID: system, Serial: "Original"}
	inventory := redfish.Inventory{Systems: []redfish.System{{UUID: system.String(), Serial: "Changed"}}}
	_, err := identifyInstallBMC(inventory, asset, endpoint, "Changed", existing, false)
	var failure *iam.Failure
	if !errors.As(err, &failure) || failure.Code != "PROVISION_BMC_IDENTITY_MISMATCH" {
		t.Fatalf("changed serial must conflict on a known endpoint: %v", err)
	}

	inventory.Systems[0].Serial = "original"
	binding, err := identifyInstallBMC(inventory, asset, endpoint, "Original", existing, false)
	if err != nil || binding.SystemUUID != system {
		t.Fatalf("same serial with different letter case must remain linked: %v, %v", binding, err)
	}
}
