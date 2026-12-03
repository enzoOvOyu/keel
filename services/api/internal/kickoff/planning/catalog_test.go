package planning

import (
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"testing"
)

func TestTypedCatalogIgnoresLegacyProductKind(t *testing.T) {
	id := uuid.New()
	ext := map[string]interface{}{"product_kind": "cable", "electrical_connector": "OSFP", "aggregate_speed_bps": float64(800000000000), "optical_port_count": float64(1), "protocols": []interface{}{"Ethernet"}}
	m := cm.CmdbModelRevision{ModelRevisionId: id, Specification: cm.CmdbModelSpecification{Extensions: &ext}}
	kinds := ModelKinds{id: "optic"}
	port := cm.CmdbPortTemplate{Connector: ptr("OSFP"), SupportedSpeedBps: []int{800000000000}}
	pairs := []pair{{a: "a", b: "b", pa: "1", pb: "1", ap: port, bp: port, technology: "ethernet", plane: "compute"}}
	records := []c.KickoffPlanningRecord{{Kind: "connection", EndpointA: ptr("a/1"), EndpointB: ptr("b/1")}}
	for _, legacy := range []bool{true, false} {
		if !legacy {
			delete(ext, "product_kind")
		}
		requirements := opticRequirements(pairs, records, makeCableIndex([]cm.CmdbModelRevision{m}, kinds), nil, c.KickoffInteractiveInput{})
		if len(requirements) != 1 || len(value(requirements[0].CableCandidates)) != 1 || value(requirements[0].Quantity) != 2 {
			t.Fatalf("authoritative optic omitted: %+v", requirements)
		}
		if modelKind(m, ModelKinds{}) != "" {
			t.Fatal("unclassified model guessed from extensions")
		}
	}
	if _, exists := ext["product_kind"]; exists {
		t.Fatal("adapter mutated persisted specifications")
	}
}

func catalogTypes(models []cm.CmdbModelRevision, kind cm.CmdbModelType) ModelKinds {
	out := ModelKinds{}
	for _, m := range models {
		out[m.ModelRevisionId] = kind
	}
	return out
}
