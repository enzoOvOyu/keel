package provision

import (
	"testing"

	"github.com/google/uuid"
)

func TestFrozenProductionBootPaths(t *testing.T) {
	asset, model := uuid.New(), uuid.New()
	profile := Profile{Revision: uuid.New(), ProductionBoot: true}
	config := Freeze(asset, model, nil, "", "", profile)
	unbound := config.Revision
	mac := "02:00:00:00:00:01"
	path := InstallBootPath{NetworkReleaseID: uuid.New(), DeliveryRevision: uuid.New(), TargetPortID: uuid.New(),
		SwitchID: uuid.New(), SwitchPortID: uuid.New(), MACs: []string{mac}}
	config.BindBootPaths([]InstallBootPath{path})
	if config.BootMAC != mac || !config.allowsBootMAC(mac) || config.allowsBootMAC("02:00:00:00:00:02") || config.Revision == unbound {
		t.Fatalf("frozen production port did not control the boot MAC: %+v", config)
	}
	before := config.Revision
	config.BindBootPaths([]InstallBootPath{path})
	if before != config.Revision {
		t.Fatal("identical path changed configuration revision")
	}

	unknown := path
	unknown.TargetPortID = uuid.New()
	unknown.MACs = nil
	withUnknown := Freeze(asset, model, nil, "", "", profile)
	withUnknown.BindBootPaths([]InstallBootPath{path, unknown})
	if withUnknown.BootMAC != "" || !withUnknown.allowsBootMAC("02:00:00:00:00:02") {
		t.Fatal("an incomplete MAC inventory must retain manual input")
	}

	serial := "signed-server-01"
	prior := priorBootMAC{mac: "02:00:00:00:00:02", serial: serial}
	config.BootMAC = ""
	if got := resolvedBootMAC(config, &serial, prior); got != "" {
		t.Fatalf("historical MAC leaked into a different validated production port: %s", got)
	}
	if got := resolvedBootMAC(Freeze(asset, model, nil, "", "", Profile{}), &serial, prior); got != prior.mac {
		t.Fatal("isolated PXE lost its known MAC")
	}
}
