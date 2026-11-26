package kickoff

import (
	"testing"

	"keel/services/api/internal/kickoff/ports"
	"keel/services/api/internal/provision"
)

func TestProvisionProductionBootUsesHostNetworkOnly(t *testing.T) {
	management := provision.InstallConfig{Profile: provision.Profile{BootNetwork: "in-band-management"}}
	bmc := ports.ProvisionBootPath{Plane: "management", Purposes: []string{"bmc", "management"}}
	if bootPathMatches(management, bmc) {
		t.Fatal("a BMC interface cannot be a host PXE path even with a management plane label")
	}
	if !bootPathMatches(management, ports.ProvisionBootPath{Purposes: []string{"management"}}) {
		t.Fatal("a confirmed host management purpose must work for imports without an explicit plane")
	}
	if bootPathMatches(management, ports.ProvisionBootPath{Plane: "storage", Purposes: []string{"storage"}}) {
		t.Fatal("storage network cannot masquerade as host management")
	}
}
