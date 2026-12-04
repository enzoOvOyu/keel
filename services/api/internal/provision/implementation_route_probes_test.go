package provision

import (
	"encoding/json"
	"net/netip"
	"reflect"
	"testing"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

func TestImplementationCompilesScopedComputeRouteProbes(t *testing.T) {
	planeA, planeB, rail, group, purpose, version := "A", "B", "1", "training", "gpu_compute", 2
	table, gateway := 1101, "198.18.10.254"
	fabric := uuid.New()
	plan := h.ProvisionImplementationPlan{Groups: []h.ProvisionImplementationGroup{{}}}
	targets := map[uuid.UUID]implementationTarget{}
	for _, item := range []struct {
		cidr    string
		plane   *string
		fabric  uuid.UUID
		gateway *string
	}{
		{"198.18.10.35/24", &planeA, fabric, &gateway},
		{"198.18.11.60/24", &planeB, fabric, &gateway},
		{"198.18.11.55/24", &planeA, uuid.New(), &gateway},
		{"198.18.10.36/24", &planeA, fabric, nil},
		{"198.18.12.35/24", &planeA, fabric, nil},
	} {
		id, port, attach := uuid.New(), uuid.New(), uuid.New()
		plan.Groups[0].TargetIds = append(plan.Groups[0].TargetIds, id)
		addresses := []h.ProvisionImplementationAddress{{Cidr: item.cidr, Gateway: item.gateway, RouteTable: &table, RulePriority: &table}}
		settings := h.ProvisionAlignmentSetting{Kind: "host_network", Name: attach.String(),
			Value: jsonText(implementationNetwork{Policy: map[string]json.RawMessage{"addresses": json.RawMessage(jsonText(addresses))}})}
		targets[id] = implementationTarget{id: id, asset: id, settings: []h.ProvisionAlignmentSetting{settings}, links: []h.ProvisionHostLink{{
			ConnectionId: attach, LocalPortId: &port, FabricId: &item.fabric, NetworkGroup: &group,
			Plane: item.plane, Rail: &rail, Purpose: &purpose, RoceVersion: &version,
		}}}
	}
	nodes := implementationNodes(plan, targets)
	for n, want := range [][]string{{"198.18.10.36", "198.18.12.35"}, nil, nil, {"198.18.10.35"}, nil} {
		var networkStep *h.ProvisionImplementationStep
		for i := range nodes[n].Steps {
			if nodes[n].Steps[i].Kind == "host_network_batch" {
				networkStep = &nodes[n].Steps[i]
				break
			}
		}
		if networkStep == nil {
			t.Fatalf("missing host network step for node %d", n)
		}
		var settings []h.ProvisionAlignmentSetting
		var network implementationNetwork
		if err := json.Unmarshal([]byte(networkStep.Arguments[0]), &settings); err != nil || len(settings) != 1 {
			t.Fatal("compiled host settings", err)
		}
		if err := json.Unmarshal([]byte(settings[0].Value), &network); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range network.RouteProbes {
			if p.Source == (netip.Addr{}) {
				t.Fatal("missing source")
			}
			got = append(got, p.Destination.String())
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("node %d: probes %v, want %v", n, got, want)
		}
	}
}
