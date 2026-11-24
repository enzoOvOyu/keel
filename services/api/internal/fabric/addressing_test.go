package fabric

import (
	"encoding/json"
	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"strings"
	"testing"
	"time"
)

func TestAddressTargetsKeepHostBitsAndCompileExplicitNames(t *testing.T) {
	values := []f.FabricInterfaceAddressTarget{{Purpose: "management", InterfaceName: "eth0", Addresses: []string{"192.0.2.17/24"}, Gateway: textPointer("192.0.2.1")}, {Purpose: "loopback", InterfaceName: "lo", Addresses: []string{"2001:db8::1/128"}}}
	lines, e := addressCommands(values)
	if e != nil {
		t.Fatal(e)
	}
	s := string(jsonBytes(lines))
	if !strings.Contains(s, "192.0.2.17/24") || strings.Contains(s, "192.0.2.0/24") || !strings.Contains(s, "ipv4") || !strings.Contains(s, "ipv6") {
		t.Fatal(s)
	}
	invalid := []f.FabricInterfaceAddressTarget{{Purpose: "management", InterfaceName: "eth0", Addresses: []string{"192.0.2.17"}}}
	if normalizeAddressing(invalid) == nil {
		t.Fatal("accepted missing prefix")
	}
	invalid[0].InterfaceName = "eth0; reboot"
	invalid[0].Addresses = []string{"192.0.2.1/24"}
	if normalizeAddressing(invalid) == nil {
		t.Fatal("accepted command fragment")
	}
}
func TestAddressConflictsAreScopedByVRFAndReplaceOwnValues(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	v := f.FabricInterfaceAddressTarget{Purpose: "interface", InterfaceName: "swp1", Addresses: []string{"192.0.2.7/24"}, Vrf: textPointer("one")}
	current := map[uuid.UUID][]f.FabricInterfaceAddressTarget{a: {v}, b: {v}}
	if validateAddressConflicts(current) == nil {
		t.Fatal("accepted duplicate unicast target")
	}
	v.Vrf = textPointer("two")
	current[b] = []f.FabricInterfaceAddressTarget{v}
	if e := validateAddressConflicts(current); e != nil {
		t.Fatal(e)
	}
}
func TestAddressCaptureAndCompilationNeverReadsLivePreparation(t *testing.T) {
	id := uuid.New()
	list := []f.FabricInterfaceAddressTarget{{Purpose: "management", InterfaceName: "eth0", Addresses: []string{"192.0.2.8/24"}}}
	impl := f.FabricImplementationPlan{}
	captureAddressTargets(&impl, []f.FabricDevicePreparation{{AssetId: id, Revision: 3, Addressing: &list}})
	var fixed f.FabricImplementationPlan
	_ = json.Unmarshal(jsonBytes(impl), &fixed)
	list[0].Addresses[0] = "192.0.2.99/24"
	target := f.FabricConfigTarget{}
	values := (*fixed.AddressTargets)[0].Addressing
	_, commands := compileDeviceModules(f.FabricNetworkConfiguration{Addressing: &values}, nil, &target)
	if !strings.Contains(string(jsonBytes(commands)), "192.0.2.8/24") {
		t.Fatal(commands)
	}
}

func TestAddressReadbackComparesActualInterfaceAndHostPrefix(t *testing.T) {
	target := f.FabricNetworkConfiguration{Addressing: &[]f.FabricInterfaceAddressTarget{{
		InterfaceName: "eth0", Purpose: "management", Addresses: []string{"192.0.2.17/24"},
		Vrf: textPointer("mgmt"), Gateway: textPointer("192.0.2.1"),
	}}}
	actual := f.FabricNetworkConfiguration{Addressing: &[]f.FabricInterfaceAddressTarget{
		{InterfaceName: "lo", Purpose: "loopback", Addresses: []string{"198.51.100.1/32"}},
		{InterfaceName: "eth0", Purpose: "management", Addresses: []string{"2001:db8::1/64", "192.0.2.17/24"},
			Vrf: textPointer("mgmt"), Gateway: textPointer("192.0.2.1")},
	}}
	if !configurationMatches(actual, target) {
		t.Fatalf("existing extra addresses are valid for an additive goal: %+v", configurationDiff(actual, target))
	}
	(*actual.Addressing)[1].Addresses[1] = "192.0.2.17/32"
	if configurationMatches(actual, target) {
		t.Fatal("incorrect host prefix was accepted")
	}
	(*actual.Addressing)[1].Addresses[1] = "192.0.2.17/24"
	(*actual.Addressing)[1].Gateway = nil
	if configurationMatches(actual, target) {
		t.Fatal("missing gateway observation was accepted")
	}
}

func TestPartialConfigurationRetainsEarlierInterfaceFacts(t *testing.T) {
	id := uuid.New()
	first := f.FabricCollectedDevice{AssetId: id, Status: "success", ObservedAt: time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC), NosVersion: textPointer("5.16.0"), Interfaces: []f.FabricCollectedInterface{{Name: "eth0", MacAddress: textPointer("02:00:00:00:00:01")}}}
	newer := f.FabricCollectedDevice{AssetId: id, Status: "success", ObservedAt: first.ObservedAt.Add(time.Hour), NosVersion: textPointer("5.16.1")}
	got := mergeObservedDevice(mergeObservedDevice(f.FabricCollectedDevice{}, first), newer)
	if len(got.Interfaces) != 1 || *got.NosVersion != "5.16.1" || !(*got.FieldObservedAt)["interfaces"].Equal(first.ObservedAt) {
		t.Fatal(got)
	}
	got = mergeObservedDevice(got, first)
	if *got.NosVersion != "5.16.1" {
		t.Fatal("older retained payload overwrote newer NOS")
	}
}

func TestAIAndSharedProfilesCannotSupplySiteAddresses(t *testing.T) {
	goals := []f.FabricInterfaceAddressTarget{{Purpose: "management", InterfaceName: "eth0", Addresses: []string{"192.0.2.4/24"}}}
	hostname := "reviewed-host"
	v := f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: &hostname}, Addressing: &goals}
	if planningConfigurationProposal(v).Addressing != nil {
		t.Fatal("AI supplied site addressing")
	}
	if validateConfigurationDomain("baseline", v) == nil {
		t.Fatal("shared template retained site addresses")
	}
	if planningConfigurationProposal(v).Baseline == nil {
		t.Fatal("discarded unrelated valid candidate fields")
	}
}

func TestRetainedNeighborEvidenceDistinguishesEmptyFailureAndPartialReadback(t *testing.T) {
	at := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	id := uuid.New()
	first := f.FabricCollectedDevice{
		AssetId: id, Status: "success", ObservedAt: at,
		Neighbors: []f.FabricCollectedNeighbor{{LocalInterface: "swp1", RemoteChassisId: "peer", RemotePortName: "swp7", Protocol: "lldp"}},
	}
	markDiscoveryNeighbors(&first)
	got := mergeObservedDevice(f.FabricCollectedDevice{}, first)

	failed := f.FabricCollectedDevice{
		AssetId: id, Status: "success", ObservedAt: at.Add(time.Minute),
		Neighbors: []f.FabricCollectedNeighbor{}, Warnings: []string{"lldpctl: unavailable"},
	}
	markDiscoveryNeighbors(&failed)
	got = mergeObservedDevice(got, failed)
	if len(got.Neighbors) != 1 || *got.NeighborCollection != "failed" ||
		!got.NeighborAttemptAt.Equal(failed.ObservedAt) || !(*got.FieldObservedAt)["neighbors"].Equal(at) {
		t.Fatalf("failed attempt replaced prior observation: %+v", got)
	}
	partial := f.FabricCollectedDevice{
		AssetId: id, Status: "success", ObservedAt: at.Add(2 * time.Minute), NosVersion: textPointer("5.16.1"),
		Neighbors: []f.FabricCollectedNeighbor{},
	}
	got = mergeObservedDevice(got, partial)
	if len(got.Neighbors) != 1 || *got.NeighborCollection != "failed" {
		t.Fatal("partial collection changed neighbor coverage")
	}
	empty := f.FabricCollectedDevice{
		AssetId: id, Status: "success", ObservedAt: at.Add(3 * time.Minute), Neighbors: []f.FabricCollectedNeighbor{},
	}
	markDiscoveryNeighbors(&empty)
	got = mergeObservedDevice(got, empty)
	if len(got.Neighbors) != 0 || *got.NeighborCollection != "collected" ||
		!(*got.FieldObservedAt)["neighbors"].Equal(empty.ObservedAt) {
		t.Fatalf("successful empty observation was not retained: %+v", got)
	}
}
