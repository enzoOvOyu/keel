package provision

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
)

func TestFirstBootQueuesAndBindsEveryHostInBatch(t *testing.T) {
	x := newInstalledHostFixture(t)
	flows := &batchCollectionFixtureFlows{id: uuid.New(), good: x.assets[0], bad: x.assets[1]}
	identity := &iam.Service{Pool: x.pool}
	s := &Service{IAM: identity, Projects: &project.Service{IAM: identity}, Worker: &jobs.Worker{Pool: x.pool}, Flows: flows}
	s.Targets = func(_ context.Context, _ iam.Principal, rev uuid.UUID, ids []uuid.UUID) ([]c.CmdbAsset, error) {
		if rev != x.revision || len(ids) != 1 || ids[0] != flows.good {
			t.Fatal("incorrect discovery scope")
		}
		return []c.CmdbAsset{{AssetId: flows.good, AssetType: "management_server"}}, nil
	}
	identity.RegisterExtra = s.Register
	mux := http.NewServeMux()
	identity.Register(mux)
	batchPath := "/api/v1/provision/batches/" + x.batch.String()
	read := func(path string, out any) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("X-Project-ID", x.project.String())
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: x.session})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	readProgress := func() h.ProvisionBatchProgress {
		var progress h.ProvisionBatchProgress
		read(batchPath+"/progress", &progress)
		return progress
	}
	sshUnavailable := false
	verified := 0
	s.VerifyProvisionLogin = func(_ context.Context, project uuid.UUID, ref, user, addr, key, serial string) error {
		if project != x.project || user != "keel" || ref != "local" || key != "host key" || (addr != "192.0.2.10" && addr != "192.0.2.11") || serial == "" {
			t.Fatal("incorrect installed identity")
		}
		verified++
		if sshUnavailable {
			return errors.New("management SSH unavailable")
		}
		return nil
	}
	var collection uuid.UUID
	port, peer := uuid.New(), uuid.New()
	for i, id := range x.targets {
		mac := "02:00:00:00:00:01"
		if i == 1 {
			mac = "02:00:00:00:00:02"
		}
		ticket := uuid.New()
		cfg := InstallConfig{Bootstrap: &ubuntuBootstrap{Project: x.project, Access: h.ProvisionPXEAccess{Username: "keel", CredentialRef: "local"}},
			HostLinks: []h.ProvisionHostLink{{ConnectionId: uuid.New(), LocalPortId: &port, PeerAssetId: peer, PeerName: nonempty("Leaf-A"), PeerPortName: nonempty("swp12"), Technology: "ethernet"}}}
		var serial string
		if err := x.pool.QueryRow(x.ctx, `UPDATE provision.install_target SET boot_mac=$2,boot_id=$3,attempt=1,config=$4,state='installing',installed_at=NULL,report_address=NULL WHERE target_id=$1 RETURNING installed_serial`, id, mac, ticket, cfg).Scan(&serial); err != nil {
			t.Fatal(err)
		}
		ip := []string{"192.0.2.10", "192.0.2.11"}[i]
		event := h.ProvisionInstallerReport{EventId: uuid.New(), Stage: "installed", BootMac: mac, SerialNumber: &serial, ManagementIp: &ip, OsVersion: nonempty("Ubuntu 24.04 LTS"), KernelVersion: nonempty("6.8"), SshHostKey: nonempty("host key")}
		extra := []string{"02:20:00:00:00:33", "02:20:00:00:00:44"}[i]
		event.Interfaces = &[]h.ProvisionDiscoveredNIC{
			{Name: "eno1", Kind: "ethernet", PermanentMac: &mac}, {Name: "enp74s0", Kind: "ethernet", PermanentMac: &extra, PciBdf: nonempty("0000:4a:00.0"), Neighbors: &[]h.ProvisionNICNeighbor{{System: "leaf-a", Port: "swp12"}}},
		}
		encoded, _ := json.Marshal(event)
		var reportedAt *time.Time
		if i == 0 {
			sshUnavailable = true
			before := readProgress()
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(encoded)))
			req.SetPathValue("token", ticket.String())
			err := s.installerReport(httptest.NewRecorder(), req)
			var failure *iam.Failure
			if !errors.As(err, &failure) || failure.Code != "PXE_SSH_RECONNECT" {
				t.Fatalf("expected SSH retry, got %v", err)
			}
			after := readProgress()
			if after.Installed != before.Installed || !after.UpdatedAt.After(before.UpdatedAt) {
				t.Fatalf("SSH retry must surface evidence without confirming installation: %+v -> %+v", before, after)
			}
			var detail h.ProvisionBatchDetail
			read(batchPath, &detail)
			for _, target := range detail.Targets {
				if target.TargetId == id {
					if target.State != "installing" || target.FirstBootReportedAt == nil || target.DiscoveryTaskId != nil {
						t.Fatalf("incorrect SSH waiting projection: %+v", target)
					}
					reportedAt = target.FirstBootReportedAt
				}
			}
			if reportedAt == nil {
				t.Fatal("waiting device missing from batch detail")
			}
			sshUnavailable = false
		}
		for retry := 0; retry < 2; retry++ {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(encoded)))
			req.SetPathValue("token", ticket.String())
			w := httptest.NewRecorder()
			if err := s.installerReport(w, req); err != nil {
				t.Fatalf("first boot %d/%d: %v", i, retry, err)
			}
			var receipt h.ProvisionInstallTarget
			if err := json.Unmarshal(w.Body.Bytes(), &receipt); err != nil || receipt.State != "installed" || receipt.DiscoveryTaskId == nil || receipt.FirstBootNicCount == nil || *receipt.FirstBootNicCount != 2 || receipt.FirstBootReportedAt == nil {
				t.Fatalf("invalid receipt: %s", w.Body.String())
			}
			if reportedAt != nil && !receipt.FirstBootReportedAt.Equal(*reportedAt) {
				t.Fatal("SSH retry or replay changed the first report timestamp")
			}
			if collection != uuid.Nil && collection != *receipt.DiscoveryTaskId {
				t.Fatal("same batch fragmented across duplicate flows")
			}
			collection = *receipt.DiscoveryTaskId
		}
	}
	if verified != len(x.targets)+1 {
		t.Fatal("replayed SSH discovery")
	}
	pending := readProgress()
	if pending.Installed != 2 || pending.Active != 2 {
		t.Fatalf("batch must continue polling during automatic discovery: %+v", pending)
	}
	var installed h.ProvisionBatchDetail
	read(batchPath, &installed)
	if len(installed.Targets) != len(x.targets) {
		t.Fatalf("batch lost targets during handoff: %+v", installed.Targets)
	}
	for _, target := range installed.Targets {
		if target.State != "installed" || value(target.InstalledManagementAddress) == "" ||
			value(target.InstalledSerialNumber) == "" || target.DiscoveryState == nil || *target.DiscoveryState != "pending" {
			t.Fatalf("missing installed identity during discovery: %+v", target)
		}
	}
	var runCount, memberCount int
	if err := x.pool.QueryRow(x.ctx, `SELECT jsonb_array_length(j.payload->'baselines'),count(x.baseline_id) FROM kickoff.job j JOIN provision.baseline_run x ON x.result->>'collection_id'=j.job_id::text WHERE j.job_id=$1 GROUP BY j.job_id`, collection).Scan(&memberCount, &runCount); err != nil || runCount != 2 || memberCount != 2 {
		t.Fatalf("dispatch %d, runs %d: %v", memberCount, runCount, err)
	}
	job := jobs.Job{ID: collection, TenantID: x.tenant, ProjectID: x.project}
	if err := x.pool.QueryRow(x.ctx, `SELECT payload FROM kickoff.job WHERE job_id=$1`, collection).Scan(&job.Payload); err != nil {
		t.Fatal(err)
	}
	if err := s.HandleBaselineCollection(x.ctx, job, func(json.RawMessage) error { return nil }); err != nil {
		t.Fatal(err)
	}
	completed := readProgress()
	if completed.Installed != 2 || completed.Active != 0 || !completed.UpdatedAt.After(pending.UpdatedAt) {
		t.Fatalf("expected discovery completion to refresh and stop polling: %+v -> %+v", pending, completed)
	}
	if flows.submissions.Load() != 1 {
		t.Fatal("expected one Flows submission")
	}
	var saved int
	if err := x.pool.QueryRow(x.ctx, `SELECT count(*) FROM provision.baseline_run WHERE result->>'flow_batch_id'=$1 AND result->>'state'<>'pending'`, flows.id.String()).Scan(&saved); err != nil || saved != 2 {
		t.Fatalf("collection did not retain individual results: %d, %v", saved, err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	targets, err := s.implementationTargets(req, &iam.Principal{ProjectID: &x.project, TenantID: &x.tenant}, x.batch)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range implementationInputs(targets) {
		expectedMAC := "02:20:00:00:00:33"
		if input.TargetId == x.targets[1] {
			expectedMAC = "02:20:00:00:00:44"
		}
		if input.DiscoveredNics == nil || len(*input.DiscoveredNics) != 2 || input.NicBindings == nil || !slices.ContainsFunc(*input.NicBindings, func(b h.ProvisionNICBinding) bool {
			return b.PortId == port && b.State == "matched" && value(b.NicName) == "enp74s0" && value(b.PermanentMac) == expectedMAC
		}) {
			t.Fatalf("wrong handoff for %s: %+v", input.TargetId, input.NicBindings)
		}
	}
}

func TestInstalledNICsBindBondAndRoCEWithoutChangingReleasedPlan(t *testing.T) {
	p1, p2, con, bond, asset, id, peer := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	left, right := "02:00:11:00:00:01", "02:00:11:00:00:02"
	links := []h.ProvisionHostLink{{LocalPortId: &p1, ConnectionId: con, PeerAssetId: peer, PeerName: nonempty("leaf-1"), PeerPortName: nonempty("p1"), Technology: "ethernet"},
		{LocalPortId: &p2, ConnectionId: uuid.New(), Technology: "ethernet"}}
	ports := []h.ProvisionDiscoveredNIC{{Name: "ens9f1", Kind: "ethernet", PermanentMac: &right}, {Name: "ens9f0", Kind: "ethernet", PermanentMac: &left, Neighbors: &[]h.ProvisionNICNeighbor{{System: "leaf-1", Port: "p1"}}}}
	network := jsonText(map[string]any{"members": []map[string]any{{"port_id": p1}, {"port_id": p2}}, "expected_members": 2, "planned_bond": true, "policy": map[string]string{"bond_name": "bond0"}})
	target := implementationTarget{id: id, asset: asset, links: links, nics: &ports, settings: []h.ProvisionAlignmentSetting{{Kind: "host_network", Name: bond.String(), Value: network}, {Kind: "host_roce_version", Name: p1.String(), Value: `{"version":2}`}}}
	selected := []h.ProvisionNICSelection{{TargetId: id, PortId: p2, PermanentMac: right}}
	g := h.ProvisionImplementationGroup{TargetIds: []uuid.UUID{id}, PortBindings: &selected}
	if err := validateNICSelections(g, map[uuid.UUID]implementationTarget{id: target}); err != nil {
		t.Fatal(err)
	}
	bound := bindImplementationNICs(target, selected)
	if value(bound.links[0].PermanentMac) != left || value(bound.links[1].PermanentMac) != right || !strings.Contains(bound.settings[0].Value, right) || !strings.Contains(bound.settings[1].Value, left) {
		t.Fatalf("staged network lost physical bindings: %+v", bound.settings)
	}
	if target.links[0].PermanentMac != nil || target.settings[0].Value != network {
		t.Fatal("planning revision was modified")
	}
	selected[0].PermanentMac = left
	if err := validateNICSelections(g, map[uuid.UUID]implementationTarget{id: target}); err == nil {
		t.Fatal("one NIC claimed by two physical ports")
	}
}

func TestConfirmedNetworkResolvesFirstBootWithoutReplacingApprovedAddresses(t *testing.T) {
	id, asset, port, connection := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tgt := implementationTarget{id: id, asset: asset, kind: "gpuServer", role: "gpu_compute", links: []h.ProvisionHostLink{{LocalPortId: &port, ConnectionId: connection, LocalPortName: nonempty("rail0"), PeerAssetId: uuid.New(), PeerName: nonempty("leaf-a"), PeerPortName: nonempty("swp1"), Technology: "ethernet"}}}
	addr := "192.0.2.31/24"
	tgt.settings = []h.ProvisionAlignmentSetting{{Kind: "host_network", Name: connection.String(), Value: jsonText(map[string]any{"expected_members": 1, "members": []any{map[string]any{"port_id": port, "mac": nil}}, "policy": map[string]any{"addresses": []any{map[string]any{"cidr": addr}}}})}, {Kind: "host_roce_version", Name: port.String(), Value: `{"version":2,"mac":null}`}}
	g := h.ProvisionImplementationGroup{Name: "GPU", Kind: "gpuServer", TargetIds: []uuid.UUID{id}}
	n := implementationNodes(h.ProvisionImplementationPlan{Groups: []h.ProvisionImplementationGroup{g}}, map[uuid.UUID]implementationTarget{id: tgt})[0]
	if len((*n.StageIssues)["network"]) != 2 {
		t.Fatalf("expected two unbound settings: %v", n.StageIssues)
	}
	(*n.StageIssues)["network"] = append((*n.StageIssues)["network"], "IPAM conflict from another interface")
	mac := "02:00:12:34:56:78"
	tgt.nics = &[]h.ProvisionDiscoveredNIC{{Name: "enp1", Kind: "ethernet", PermanentMac: &mac, Neighbors: &[]h.ProvisionNICNeighbor{{System: "leaf-a", Port: "swp1"}}}}
	resolveFrozenPorts(&n, tgt, nil)
	if !slices.Equal((*n.StageIssues)["network"], []string{"IPAM conflict from another interface"}) {
		t.Fatalf("lost independent issue or did not resolve: %v", n.StageIssues)
	}
	for _, s := range n.Steps {
		if s.Kind == "host_network_batch" && (!strings.Contains(s.Arguments[0], addr) || !strings.Contains(s.Arguments[0], mac) || !strings.Contains(s.Arguments[1], mac)) {
			t.Fatal("network template was changed or MAC not resolved")
		}
		if s.Kind == "host_roce_version" && !strings.Contains(s.Arguments[1], mac) {
			t.Fatal("RoCE still missing its MAC")
		}
	}
	previous := jsonText(n)
	resolveFrozenPorts(&n, tgt, nil)
	if previous != jsonText(n) {
		t.Fatal("resolution is not repeatable")
	}
	replacement := "02:00:12:34:56:79"
	(*tgt.nics)[0].PermanentMac = &replacement
	resolveFrozenPorts(&n, tgt, nil)
	if !slices.Contains((*n.StageIssues)["network"], "现场网卡与已确认的规划端口不符："+port.String()) {
		t.Fatal("replaced a confirmed physical identity")
	}
}

func TestKnownMACWiredToAnotherRailIsAConflict(t *testing.T) {
	left, right, leaf := uuid.New(), uuid.New(), uuid.New()
	mac := "02:20:00:00:01:17"
	target := implementationTarget{links: []h.ProvisionHostLink{
		{LocalPortId: &left, PermanentMac: &mac, PeerAssetId: leaf, PeerName: nonempty("leaf-a"), PeerPortName: nonempty("swp1")},
		{LocalPortId: &right, PeerAssetId: leaf, PeerName: nonempty("leaf-a"), PeerPortName: nonempty("swp2")},
	}, nics: &[]h.ProvisionDiscoveredNIC{
		{Name: "eno1", Kind: "ethernet", PermanentMac: &mac, Neighbors: &[]h.ProvisionNICNeighbor{{System: "LEAF-A", Port: "swp2"}}},
	}}
	resolved := bindImplementationNICs(target, nil)
	if len(resolved.bindings) != 2 || slices.ContainsFunc(resolved.bindings, func(b h.ProvisionNICBinding) bool { return b.State != "conflict" || b.PermanentMac != nil }) {
		t.Fatal("a contradictory physical termination was assigned to an implementation target")
	}
}

func TestBaselinePhysicalPortsUseConfirmedNICBinding(t *testing.T) {
	port, peer := uuid.New(), uuid.New()
	config := InstallConfig{
		HostLinks: []h.ProvisionHostLink{{
			LocalPortId: &port, PeerAssetId: peer, PeerName: nonempty("leaf-a"),
			PeerPortName: nonempty("swp1"), Technology: "ethernet",
		}},
		AlignmentPlan: &alignmentPlan{},
	}
	nic := DiscoveryInterface{Name: "enp1", Kind: "ethernet", PermanentMAC: "02:00:00:00:00:01",
		Neighbors: []h.ProvisionNICNeighbor{{System: "leaf-a", Port: "swp1"}}}
	bond := DiscoveryInterface{Name: "bond0", Kind: "bond", PermanentMAC: nic.PermanentMAC, Neighbors: nic.Neighbors}
	if bound := baselinePhysicalPorts(config, []DiscoveryInterface{nic, bond}); len(bound) != 1 || bound[nic.Name] != port {
		t.Fatalf("expected only the proven physical member, got %v", bound)
	}
	nic.Neighbors = nil
	if bound := baselinePhysicalPorts(config, []DiscoveryInterface{nic}); len(bound) != 0 {
		t.Fatalf("interface name and MAC alone must not choose an unproven planned port: %v", bound)
	}
}
