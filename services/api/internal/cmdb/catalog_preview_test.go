package cmdb

import (
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"testing"
)

func TestExpectedExpansionAndRevisionDiff(t *testing.T) {
	component := contract.CmdbComponentTemplate{TemplatePath: "hardware/hca", ComponentType: "hca", Quantity: 8}
	iface := contract.CmdbInterfaceTemplate{TemplatePath: "network/ib", ComponentTemplateRef: ptr("hardware/hca"), Name: "ib0", InterfaceKind: "infiniband", NetworkPurpose: "compute"}
	revision := contract.CmdbModelRevision{ModelRevisionId: uuid.New(), ComponentTemplates: ptr([]contract.CmdbComponentTemplate{component}), InterfaceTemplates: ptr([]contract.CmdbInterfaceTemplate{iface})}
	before := expectedTemplates(revision)
	if len(before) != 2 || before[1].Quantity != 8 {
		t.Fatal("interface expansion did not follow parent quantity")
	}
	revision.ModelRevisionId = uuid.New()
	for _, item := range templateDiff(before, expectedTemplates(revision)) {
		if item.Action != "retain" {
			t.Fatal("revision ID alone changed expected structure")
		}
	}
	component.Quantity = 4
	revision.ComponentTemplates = ptr([]contract.CmdbComponentTemplate{component})
	after := templateDiff(before, expectedTemplates(revision))
	for _, item := range after {
		if item.Action != "update" || item.Quantity != 4 || item.PreviousQuantity != 8 {
			t.Fatal("quantity change not reflected in binding preview")
		}
	}
	removed := templateDiff(before, nil)
	for _, item := range removed {
		if item.Action != "remove" || item.Quantity != 0 || item.PreviousQuantity != 8 {
			t.Fatal("removed expectations lost prior quantity")
		}
	}
}
