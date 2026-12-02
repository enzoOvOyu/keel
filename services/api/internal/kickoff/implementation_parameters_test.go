package kickoff

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	h "keel/services/api/internal/platform/httpapi"
)

func policyRef[T any](v T) *T { return &v }

func TestProvisionNetworkPurposeUsesFixedAttachment(t *testing.T) {
	for _, tc := range []struct{ family, plane, usage, want string }{
		{"storage", "storage_backend", "storage", "storage_backend"},
		{"storage", "", "storage_backend", "storage_backend"},
		{"management", "management", "storage_inband", "storage"},
		{"", "A", "ethernet", "gpu_compute"},
		{"", "", "rocev2", "gpu_compute"},
		{"", "", "in-band-management", "inband"},
		{"compute", "", "bmc", "oob"},
		{"", "", "custom", "custom"},
	} {
		got := ports.ProvisionNetworkPurpose(tc.family, tc.plane, tc.usage)
		if got != tc.want {
			t.Errorf("%q/%q/%q: got %q, want %q", tc.family, tc.plane, tc.usage, got, tc.want)
		}
	}
}

func TestProvisionHostNetworkPolicyUsesOnlyOwnedBondsAndHostEthernet(t *testing.T) {
	asset, bond := uuid.New(), uuid.New()
	first := h.ProvisionHostLink{ConnectionId: uuid.New(), Technology: "ethernet", LocalPortId: policyRef(uuid.New()),
		FabricType: policyRef("management"), Purpose: policyRef("storage_inband"), BondId: &bond, BondOwnerId: &asset, BondMemberCount: policyRef(2)}
	second := first
	second.ConnectionId, second.LocalPortId = uuid.New(), policyRef(uuid.New())
	independent := h.ProvisionHostLink{ConnectionId: uuid.New(), Technology: "ethernet", LocalPortId: policyRef(uuid.New()), FabricType: policyRef("storage")}
	backend, ib, otherGroup := independent, independent, independent
	backend.ConnectionId, backend.Plane = uuid.New(), policyRef("storage_backend")
	ib.ConnectionId, ib.Technology = uuid.New(), "infiniband"
	otherGroup.ConnectionId, otherGroup.NetworkGroup = uuid.New(), policyRef("other")

	policy := k.KickoffHostNetwork{Purpose: "storage", Mtu: policyRef(9000), BondName: policyRef("bond0"), BondMode: policyRef(k.KickoffHostNetworkBondMode("active-backup"))}
	links := []h.ProvisionHostLink{first, independent, backend, ib, otherGroup, second}
	addr := k.KickoffHostAddress{AssetId: asset, AttachmentId: bond, Cidr: "192.0.2.4/24"}
	bindings := map[hostAttachment][]k.KickoffHostAddress{{asset, bond, "storage", ""}: {addr},
		{asset, independent.ConnectionId, "storage", "other"}: {addr}}
	rows := hostNetworkSettings(asset, links, []k.KickoffHostNetwork{policy}, bindings)
	if len(rows) != 2 {
		t.Fatalf("got %d policies for one owned bond and one independent interface: %v", len(rows), rows)
	}
	for _, row := range rows {
		var spec struct {
			Policy  k.KickoffHostNetwork
			Members []struct {
				Port uuid.UUID `json:"port_id"`
			}
			Expected int  `json:"expected_members"`
			Bond     bool `json:"planned_bond"`
		}
		if err := json.Unmarshal([]byte(row.Value), &spec); err != nil {
			t.Fatal(err)
		}
		if deref(spec.Policy.Mtu) != 9000 {
			t.Fatal(row)
		}
		switch row.Name {
		case bond.String():
			if !spec.Bond || spec.Expected != 2 || len(spec.Members) != 2 || spec.Members[0].Port != *first.LocalPortId ||
				spec.Members[1].Port != *second.LocalPortId || deref(spec.Policy.BondName) != "bond0" ||
				len(deref(spec.Policy.Addresses)) != 1 || (*spec.Policy.Addresses)[0].Cidr != addr.Cidr {
				t.Fatal(row)
			}
		case independent.ConnectionId.String():
			if spec.Bond || spec.Policy.BondMode != nil || spec.Policy.BondName != nil || spec.Policy.Addresses != nil ||
				len(spec.Members) != 1 || spec.Members[0].Port != *independent.LocalPortId {
				t.Fatal(row)
			}
		default:
			t.Fatalf("policy escaped its scope: %v", row)
		}
	}
}

func TestProvisionHostRocePolicyScopeAndPriorities(t *testing.T) {
	var committed k.NetworkInput
	committed.Payload.ComputeNetworks = &[]k.KickoffEffectiveComputeNetwork{{Technology: "roce"}}
	committed.Payload.StorageNetworks = &[]k.StorageNetworkHandoff{{Intent: &k.StorageNetworkIntent{Transport: "roce"}}}
	policies := []k.KickoffRoceSetting{
		{Purpose: "gpu_compute", Mode: "lossless", PfcPriorities: &[]int{2, 5}, EcnEnabled: policyRef(false), TrafficMark: &k.KickoffTrafficMark{Field: "dscp", Value: 17, Priority: 5}},
		{Purpose: "storage", Mode: "lossless", PfcPriority: policyRef(3), EcnEnabled: policyRef(true)},
	}
	for _, tc := range []struct {
		technology, family, plane, purpose, group string
		priorities                                []int
		ecn                                       bool
		ecnPriority                               int
	}{
		{"ethernet", "compute", "A", "ethernet", "", []int{2, 5}, false, 5},
		{"ethernet", "compute", "B", "ethernet", "", []int{2, 5}, false, 5},
		{"ethernet", "management", "management", "storage_inband", "", []int{3}, true, 3},
		{"ethernet", "storage", "storage_backend", "storage", "", nil, false, 0},
		{"infiniband", "compute", "A", "infiniband", "", nil, false, 0},
		{"unknown", "compute", "A", "roce", "", nil, false, 0},
		{"ethernet", "oob", "oob", "bmc", "", nil, false, 0},
		{"ethernet", "compute", "A", "ethernet", "other", nil, false, 0},
	} {
		port := uuid.New()
		link := h.ProvisionHostLink{Technology: tc.technology, FabricType: &tc.family, Plane: &tc.plane, Purpose: &tc.purpose,
			NetworkGroup: &tc.group, Rail: policyRef("1"), LocalPortId: &port}
		rows := hostRoceSettings(&link, committed, policies)
		if tc.priorities == nil {
			if len(rows) != 0 || link.RoceVersion != nil {
				t.Fatalf("%+v: outside RoCE scope: %+v", tc, rows)
			}
			continue
		}
		if len(rows) != 2 || rows[0].Kind != "host_roce_version" || rows[1].Kind != "host_roce" ||
			rows[1].Name != port.String() || deref(link.RoceVersion) != 2 || !slices.Equal(deref(link.PfcPriorities), tc.priorities) {
			t.Fatalf("%+v: missing per-port handoff: %+v", tc, rows)
		}
		var value struct {
			Priorities  []int
			Priority    *int
			ECN         *bool
			ECNPriority *int                  `json:"ecn_priority"`
			Mark        *k.KickoffTrafficMark `json:"traffic_mark"`
		}
		if err := json.Unmarshal([]byte(rows[1].Value), &value); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(value.Priorities, tc.priorities) || value.ECN == nil || *value.ECN != tc.ecn ||
			value.ECNPriority == nil || *value.ECNPriority != tc.ecnPriority || len(tc.priorities) > 1 && (value.Priority != nil || link.PfcPriority != nil || value.Mark == nil) {
			t.Fatalf("%+v: %+v", tc, value)
		}
	}
	policies[0].TrafficMark = nil
	link := h.ProvisionHostLink{Technology: "ethernet", Purpose: policyRef("roce"), LocalPortId: policyRef(uuid.New())}
	rows := hostRoceSettings(&link, committed, policies)
	var raw map[string]json.RawMessage
	if len(rows) != 2 || json.Unmarshal([]byte(rows[1].Value), &raw) != nil || raw["ecn_priority"] != nil || string(raw["ecn"]) != "false" {
		t.Fatalf("ambiguous ECN priority must remain unspecified: %v", rows)
	}
}

func TestKickoffPfcPriorityDeclarations(t *testing.T) {
	for _, tc := range []struct {
		one  *int
		many *[]int
		mode k.KickoffRoceSettingMode
		want bool
	}{
		{nil, nil, "lossy", true}, {policyRef(0), nil, "lossless", true}, {policyRef(3), &[]int{3}, "lossless", true},
		{nil, &[]int{0, 7}, "lossless", true}, {nil, &[]int{}, "lossless", false}, {nil, &[]int{3, 3}, "lossless", false},
		{nil, &[]int{8}, "lossless", false}, {nil, &[]int{-1}, "lossless", false}, {policyRef(1), &[]int{3}, "lossless", false},
		{policyRef(3), &[]int{3, 5}, "lossless", false}, {nil, &[]int{3}, "lossy", false},
	} {
		n := k.KickoffRoceSetting{PfcPriority: tc.one, PfcPriorities: tc.many, Mode: tc.mode}
		if validPfcPriorities(n) != tc.want {
			t.Errorf("%+v: want %t", n, tc.want)
		}
	}
	legacy := k.KickoffRoceSetting{Mode: "lossless", PfcPriority: policyRef(0), SourceProfile: &k.KickoffFabricProfileSource{ScopeKey: "compute/A"}}
	array := legacy
	array.PfcPriority, array.PfcPriorities = nil, &[]int{0}
	if !sameRoceProfile(array, legacy) {
		t.Fatal("equivalent singleton no longer matches its saved profile")
	}
	array.SourceProfile = &k.KickoffFabricProfileSource{ScopeKey: "compute/B"}
	if sameRoceProfile(array, legacy) {
		t.Fatal("accepted a different profile scope")
	}
}
