package provision

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

func TestImplementationCompilesReleasedRailAndSupplementedRoute(t *testing.T) {
	host := implementationTarget{id: uuid.New(), versions: map[string]string{"gpu_driver": "595.112.07"}}
	mac := "02:00:00:00:00:10"
	for i := 0; i < 16; i++ {
		port, connection := uuid.New(), uuid.New()
		name := fmt.Sprintf("Rail %d", i)
		host.links = append(host.links, h.ProvisionHostLink{LocalPortId: &port, LocalPortName: &name, ConnectionId: connection, PermanentMac: &mac})
		spec := fmt.Sprintf(`{"version":2,"mac":%q}`, mac)
		host.settings = append(host.settings, h.ProvisionAlignmentSetting{Kind: "host_roce_version", Name: port.String(), Value: spec})
	}
	table, priority, gateway, source := 102, 1002, "192.0.2.1", "192.0.2.0/24"
	group := h.ProvisionImplementationGroup{Addresses: []h.ProvisionImplementationAddress{{TargetId: host.id, ConnectionId: host.links[0].ConnectionId, Cidr: "192.0.2.11/24", Gateway: &gateway, RouteTable: &table, RulePriority: &priority, SourceCidr: &source}}}
	steps, blocked := inheritedImplementationSteps(host, group)
	if len(blocked) > 0 || len(steps) != 18 || steps[0].Kind != "host_network" || steps[len(steps)-1].Kind != "runtime_version" {
		t.Fatalf("unexpected execution plan: %#v / %v", steps, blocked)
	}
	var network implementationNetwork
	if err := json.Unmarshal([]byte(steps[0].Arguments[1]), &network); err != nil {
		t.Fatal(err)
	}
	var addresses []h.ProvisionImplementationAddress
	if err := json.Unmarshal(network.Policy["addresses"], &addresses); err != nil {
		t.Fatal(err)
	}
	if len(addresses) != 1 || addresses[0].RouteTable == nil || *addresses[0].RouteTable != 102 || addresses[0].SourceCidr == nil || *addresses[0].SourceCidr != source {
		t.Fatalf("source route dropped: %+v", addresses)
	}
	host.settings = append(host.settings, h.ProvisionAlignmentSetting{Kind: "host_network", Name: host.links[0].ConnectionId.String(), Value: steps[0].Arguments[1]})
	_, blocked = inheritedImplementationSteps(host, group)
	if len(blocked) != 0 {
		t.Fatalf("already published identical address was rejected: %v", blocked)
	}
	group.Addresses[0].Cidr = "192.0.2.12/24"
	_, blocked = inheritedImplementationSteps(host, group)
	if !slices.ContainsFunc(blocked, func(reason string) bool { return len(reason) > 0 }) {
		t.Fatal("published address was overwritten")
	}
}

func TestImplementationStorageAddressStaysOnFrontend(t *testing.T) {
	id := uuid.New()
	family, front, back := "storage", "storage_frontend", "storage_backend"
	links := []h.ProvisionHostLink{
		{ConnectionId: uuid.New(), FabricType: &family, Plane: &front, Technology: "ethernet"},
		{ConnectionId: uuid.New(), FabricType: &family, Plane: &back, Technology: "ethernet"},
	}
	targets := map[uuid.UUID]implementationTarget{id: {id: id, kind: "storageServer", links: links}}
	inputs := implementationInputs(targets)[0].Networks
	if len(inputs) != 2 || inputs[0].Purpose != "storage" || !inputs[0].AllowAddress || inputs[1].Purpose != "storage_backend" || inputs[1].AllowAddress {
		t.Fatalf("unexpected storage attachments: %+v", inputs)
	}
	group := h.ProvisionImplementationGroup{Name: "Storage", Kind: "storageServer", TargetIds: []uuid.UUID{id}, Addresses: []h.ProvisionImplementationAddress{{TargetId: id, ConnectionId: links[0].ConnectionId, Cidr: "192.0.2.11/24"}}}
	if err := validateImplementation([]h.ProvisionImplementationGroup{group}, targets); err != nil {
		t.Fatalf("front-end address was rejected: %v", err)
	}
	group.Addresses[0].ConnectionId = links[1].ConnectionId
	if err := validateImplementation([]h.ProvisionImplementationGroup{group}, targets); err == nil {
		t.Fatal("private storage back end accepted a host address")
	}
}
