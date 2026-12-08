package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
)

func TestImplementationLostRebootReceiptUsesReadback(t *testing.T) {
	m := executionMember{Target: uuid.New(), Stage: 0, Round: 1, Phase: "apply"}
	rt := executionRuntime{Through: 3}
	n := frozenExecutionNode{}
	now := time.Now()
	advanceReceipt(&m, &rt, n, executionRound{Phase: "apply", Stage: "os"}, roundReceipt{State: "verified", Boot: "before", Changed: true}, now)
	if m.Phase != "reboot" || m.Boot != "before" {
		t.Fatal(m)
	}
	advanceReceipt(&m, &rt, n, executionRound{Phase: "reboot"}, roundReceipt{State: "unavailable"}, now)
	advanceReceipt(&m, &rt, n, executionRound{Phase: "verify"}, roundReceipt{State: "waiting", Boot: "before"}, now)
	if m.Phase != "verify" || m.State != "waiting_reconnect" {
		t.Fatal(m)
	}
	advanceReceipt(&m, &rt, n, executionRound{Phase: "verify"}, roundReceipt{State: "verified", Boot: "before"}, now)
	if m.State != "failed" {
		t.Fatal("old boot was accepted")
	}
	m.State = "queued"
	advanceReceipt(&m, &rt, n, executionRound{Phase: "verify"}, roundReceipt{State: "verified", Boot: "after"}, now)
	if m.Stage != 1 || m.Phase != "apply" {
		t.Fatal(m)
	}
}

const fixtureOSKernel = "6.8.0-100-generic"

func compiledGPUOS(target, asset uuid.UUID) h.ProvisionImplementationNode {
	kernel := fixtureOSKernel
	os := h.ProvisionImplementationOS{KernelRelease: &kernel, Modules: &[]string{"mlx5_ib"}}
	group := h.ProvisionImplementationGroup{TargetIds: []uuid.UUID{target}, Os: &os}
	return implementationNodes(h.ProvisionImplementationPlan{Groups: []h.ProvisionImplementationGroup{group}},
		map[uuid.UUID]implementationTarget{target: {
			asset: asset, kind: "gpuServer",
			official: map[string]pinnedPackage{
				"linux-image-" + kernel:   {Name: "linux-image-" + kernel},
				"linux-headers-" + kernel: {Name: "linux-headers-" + kernel},
				"nvidia-driver-580":       {Name: "nvidia-driver-580", Version: "580.99.01-0ubuntu1"},
				"libnccl2":                {Name: "libnccl2"},
			},
		}})[0]
}

func TestImplementationSecondOSRoundBeforeNetwork(t *testing.T) {
	compiled := compiledGPUOS(uuid.New(), uuid.New())
	order := []string{}
	for _, step := range compiled.Steps {
		order = append(order, fmt.Sprint(stepStage(step), "/", stepRound(step), "/", step.Kind))
	}
	expected := []string{"os/1/apt_packages", "os/1/kernel", "os/2/apt_packages", "os/3/module", "os/3/driver_module", "os/3/gpu_inventory", "os/3/runtime_version"}
	if !slices.Equal(order, expected) {
		t.Fatalf("steps = %v, want %v", order, expected)
	}
	var kernelPackages, driverPackages []pinnedPackage
	if err := json.Unmarshal([]byte(compiled.Steps[0].Arguments[0]), &kernelPackages); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(compiled.Steps[2].Arguments[0]), &driverPackages); err != nil {
		t.Fatal(err)
	}
	if len(kernelPackages) != 2 || !strings.HasPrefix(kernelPackages[0].Name, "linux-headers-") ||
		len(driverPackages) != 2 || driverPackages[1].Name != "nvidia-driver-580" {
		t.Fatalf("wrong package split: base=%v software=%v", kernelPackages, driverPackages)
	}
	n := frozenExecutionNode{}
	n.Input.Steps = compiled.Steps
	rt := executionRuntime{Through: 3}
	m := executionMember{Stage: 0, Round: 1}
	for round := 2; round <= 3; round++ {
		advanceReceipt(&m, &rt, n, executionRound{Stage: "os", Phase: "verify"}, roundReceipt{State: "verified", Boot: "verified"}, time.Now())
		if m.Stage != 0 || m.Round != round {
			t.Fatalf("expected OS round %d after reboot: %+v", round, m)
		}
	}
	reboot := false
	advanceReceipt(&m, &rt, n, executionRound{Stage: "os", Phase: "apply"}, roundReceipt{State: "verified", Boot: "verified", Changed: true, RebootRequired: &reboot}, time.Now())
	if m.Stage != 1 || m.Round != 1 || m.Phase != "apply" {
		t.Fatalf("loaded module should advance to network without a third reboot: %+v", m)
	}
	osScript := flowsStageScript(implementationScript, "os")
	if !strings.Contains(osScript, "def policy_file(") || !strings.Contains(osScript, `if kind == "module":`) {
		t.Fatal("OS script is missing its module action")
	}
}

func TestImplementationWavesKeepOtherRolesRunnable(t *testing.T) {
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	groups := []h.ProvisionImplementationGroup{{TargetIds: []uuid.UUID{a, b}}, {TargetIds: []uuid.UUID{c, d}}}
	waves := implementationWaves([]uuid.UUID{a, b, c, d}, groups, map[uuid.UUID]bool{a: true, c: true}, 1)
	members := []executionMember{
		{Group: waves[a].group, Wave: waves[a].wave, State: "failed"},
		{Group: waves[b].group, Wave: waves[b].wave, State: "queued"},
		{Group: waves[c].group, Wave: waves[c].wave, State: "completed"},
		{Group: waves[d].group, Wave: waves[d].wave, State: "queued"},
	}
	first := firstImplementationWaves(members)
	if first[waves[a].group] != waves[a].wave || first[waves[d].group] != waves[d].wave {
		t.Fatalf("a failed trial blocked another group or leaked into its own next wave: %+v", first)
	}
}

func TestImplementationManagementTrialVerifiesAndRestoresSSH(t *testing.T) {
	stage := "network"
	var node frozenExecutionNode
	node.Host = "192.0.2.4"
	node.Input.Steps = []h.ProvisionImplementationStep{{Stage: &stage, Kind: "host_network_batch", Arguments: []string{"[]", "[]", "192.0.2.5"}}}
	now := time.Now()
	for _, success := range []bool{false, true} {
		m := executionMember{Stage: 1, Round: 1, Phase: "apply"}
		runtime := executionRuntime{Through: 3}
		round := executionRound{Stage: stage, Round: 1, Phase: "apply"}
		advanceReceipt(&m, &runtime, node, round, roundReceipt{State: "cutover_pending", Boot: "old-boot", Candidate: "192.0.2.5"}, now)
		if m.Phase != "cutover" || implementationRoundHost(node, &m).Host != "192.0.2.5" {
			t.Fatalf("new SSH path not selected: %+v", m)
		}
		round.Phase = "cutover"
		if success {
			advanceReceipt(&m, &runtime, node, round, roundReceipt{State: "verified", Boot: "old-boot", Changed: true}, now)
			if m.Phase != "reboot" || implementationRoundHost(node, &m).Host != "192.0.2.5" {
				t.Fatalf("confirmed path not retained: %+v", m)
			}
			continue
		}
		advanceReceipt(&m, &runtime, node, round, roundReceipt{State: "unavailable"}, now.Add(6*time.Minute))
		if m.Phase != "cutover_rollback" || implementationRoundHost(node, &m).Host != "192.0.2.4" {
			t.Fatalf("old SSH path not selected after timeout: %+v", m)
		}
		round.Phase = "cutover_rollback"
		advanceReceipt(&m, &runtime, node, round, roundReceipt{State: "failed", Message: "old SSH path verified"}, now.Add(6*time.Minute))
		if m.State != "failed" || m.Phase != "apply" || m.Candidate != "" {
			t.Fatalf("rollback did not leave a retryable change: %+v", m)
		}
	}
}

type implementationFlowsFixture struct {
	executionFlows
	submissions map[string]uuid.UUID
	requests    map[uuid.UUID]f.ScriptBatchSubmit
	lastBoot    map[uuid.UUID]string
	stageOrder  map[uuid.UUID][]string
}

func (s *implementationFlowsFixture) SubmitScriptBatch(_ context.Context, _ iam.Principal, which, key string, in f.ScriptBatchSubmit) (f.ScriptBatchSummary, error) {
	if which != "provision" || len(in.Targets) == 0 || in.Script.Content == nil || in.ResultSchemaVersion == nil || *in.ResultSchemaVersion != implementationSchema {
		return f.ScriptBatchSummary{}, fmt.Errorf("invalid dispatch")
	}
	id, ok := s.submissions[key]
	if !ok {
		id = uuid.New()
		s.submissions[key] = id
		s.requests[id] = in
		for _, node := range in.Targets {
			params := *node.Input
			s.stageOrder[node.AssetId] = append(s.stageOrder[node.AssetId], fmt.Sprint(params["stage"], "/", params["phase"]))
		}
	}
	return f.ScriptBatchSummary{BatchId: id, DispatchState: "dispatched"}, nil
}
func (s *implementationFlowsFixture) ReadScriptBatch(_ context.Context, _ iam.Principal, id uuid.UUID, _ string, _ int) (f.ScriptBatchDetail, error) {
	at := time.Now().UTC()
	in := s.requests[id]
	var items []f.WorkbenchBatchTarget
	for _, node := range in.Targets {
		p := *node.Input
		phase := fmt.Sprint(p["phase"])
		if s.lastBoot[node.AssetId] == "" {
			s.lastBoot[node.AssetId] = uuid.NewString()
		}
		if phase == "reboot" {
			s.lastBoot[node.AssetId] = uuid.NewString()
		}
		steps, _ := json.Marshal(p["steps"])
		var submitted []json.RawMessage
		_ = json.Unmarshal(steps, &submitted)
		d := map[string]any{"target_id": p["target_id"], "run_id": p["run_id"], "dispatch_id": p["dispatch_id"], "boot_id": s.lastBoot[node.AssetId], "changed": phase == "apply", "state": "verified", "command_set": p["command_set"], "verified_count": len(submitted)}
		if p["stage"] == "os" && phase == "apply" {
			d["reboot_required"] = p["round"] != 3
		}
		items = append(items, f.WorkbenchBatchTarget{TargetId: node.AssetId.String(), Status: "success", Completed: true, EndedAt: &at, ScriptOutput: &f.ScriptBatchOutput{SchemaVersion: implementationSchema, Data: d}})
	}
	return f.ScriptBatchDetail{Execution: &f.WorkbenchExecutionSummary{EndedAt: &at}, Progress: &f.WorkbenchBatchPage{Items: items}}, nil
}

func TestImplementationRunResumesFromSQLAcrossRounds(t *testing.T) {
	x := newInstalledHostFixture(t)
	ctx, pool := x.ctx, x.pool
	var plan = uuid.New()
	flow := &implementationFlowsFixture{submissions: map[string]uuid.UUID{}, requests: map[uuid.UUID]f.ScriptBatchSubmit{}, lastBoot: map[uuid.UUID]string{}, stageOrder: map[uuid.UUID][]string{}}
	var nodes []h.ProvisionImplementationNode
	for i, id := range x.targets {
		n := compiledGPUOS(id, x.assets[i])
		n.Label = fmt.Sprintf("node-%d", i)
		for _, stage := range implementationStages[1:] {
			step := h.ProvisionImplementationStep{Kind: "fixture", Stage: &stage, Arguments: []string{}, Readback: []string{}}
			if stage == "post" {
				step.Kind = "timezone"
				step.Arguments = []string{"timezone", []string{"Etc/UTC", "Asia/Shanghai"}[i]}
			}
			n.Steps = append(n.Steps, step)
		}
		nodes = append(nodes, n)
	}
	_, err := pool.Exec(ctx, `INSERT INTO provision.implementation_plan(plan_id,batch_id,groups,effective_nodes,runner_script) VALUES($1,$2,'[]',$3,$4)`, plan, x.batch, nodes, implementationScript)
	if err != nil {
		t.Fatal(err)
	}
	identity := &iam.Service{Pool: pool}
	worker := &jobs.Worker{Pool: pool}
	service := &Service{IAM: identity, Projects: &project.Service{IAM: identity}, Worker: worker, Flows: flow}
	store := &cmdb.Service{IAM: identity, Projects: service.Projects}
	for i, id := range x.assets {
		_, err = pool.Exec(ctx, `INSERT INTO cmdb.asset_version(tenant_id,ci_id,revision,ci_type,display_name,lifecycle_state,asset_type,fact_state,planned_asset_key,provenance,attributes,created_at,updated_at)
		 SELECT c.tenant_id,c.ci_id,c.revision,c.ci_type,c.display_name,c.lifecycle_state,a.asset_type,a.fact_state,a.planned_asset_key,a.provenance,a.attributes,c.created_at,c.updated_at
		 FROM cmdb.asset a JOIN cmdb.ci c USING(tenant_id,ci_id) WHERE c.ci_id=$1 ON CONFLICT DO NOTHING`, id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,project_id,ci_id,valid_from) VALUES(gen_random_uuid(),$1,$2,$3,now()-interval '1 day')`, x.tenant, x.project, id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at,verification_state,manufacturer_id)
		 SELECT gen_random_uuid(),$1,$2,'test','management_server','serial_number',upper($3),$3,now()-interval '1 day',now(),now(),'verified',manufacturer_id FROM cmdb.manufacturer ORDER BY manufacturer_id LIMIT 1`, x.tenant, id, []string{"fixture-good", "fixture-bad"}[i])
		if err != nil {
			t.Fatal(err)
		}
	}
	service.Targets = func(_ context.Context, _ iam.Principal, rev uuid.UUID, ids []uuid.UUID) ([]c.CmdbAsset, error) {
		if rev != x.revision {
			return nil, fmt.Errorf("wrong planning revision")
		}
		var out []c.CmdbAsset
		for _, id := range ids {
			out = append(out, c.CmdbAsset{AssetId: id, AssetType: "management_server"})
		}
		return out, nil
	}
	service.CommitBaselineFacts = func(ctx context.Context, actor iam.Principal, in BaselineFacts) (c.CmdbObservationBulkResponse, error) {
		var ifaces []cmdb.ProvisionInterfaceFact
		for _, val := range in.Discovery.Interfaces {
			ifaces = append(ifaces, cmdb.ProvisionInterfaceFact(val))
		}
		return store.ApplyReviewedProvisionDiscovery(ctx, actor, cmdb.ReviewedProvisionDiscovery{Interfaces: ifaces, AssetID: in.AssetID, FlowID: in.FlowID, ReviewID: in.BaselineID, Serial: in.Discovery.Serial, Software: in.Discovery.Software, ObservedAt: in.ObservedAt})
	}
	service.CheckDeliveryEvidence = func(ctx context.Context, p iam.Principal, rows []DeliveryEvidence) error {
		return store.CheckProvisionDeliveryEvidence(ctx, p, []cmdb.ProvisionDeliveryEvidence{cmdb.ProvisionDeliveryEvidence(rows[0])})
	}
	service.CaptureRevision = store.CaptureEngineeringRevision
	service.VerifyDeliverySnapshot = func(ctx context.Context, p iam.Principal, id uuid.UUID, rows []DeliveryEvidence) error {
		return store.VerifyProvisionDeliverySnapshot(ctx, p, id, []cmdb.ProvisionDeliveryEvidence{cmdb.ProvisionDeliveryEvidence(rows[0])})
	}
	identity.RegisterExtra = func(mux *http.ServeMux) { service.Register(mux); store.Register(mux) }
	mux := http.NewServeMux()
	identity.Register(mux)
	call := func(method, path, key string, body any, expected int) h.ProvisionImplementationRun {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1/provision/"+path, bytes.NewReader(data))
		r.Header.Set("X-Project-ID", x.project.String())
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-CSRF-Token", "fixture")
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: x.session})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != expected {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		var out h.ProvisionImplementationRun
		if w.Code < 300 {
			if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
				t.Fatal(e)
			}
		}
		return out
	}
	through := "post"
	previews := map[uuid.UUID]h.ProvisionImplementationPreview{}
	for _, id := range x.targets {
		request := httptest.NewRequest("GET", "/api/v1/provision/implementation-plans/"+plan.String()+"/preview?stage=post&target_id="+id.String(), nil)
		request.Header.Set("X-Project-ID", x.project.String())
		request.AddCookie(&http.Cookie{Name: "keel_session", Value: x.session})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		var preview h.ProvisionImplementationPreview
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &preview) != nil || preview.Artifact == nil || len(preview.Artifact.Sections) != 1 {
			t.Fatalf("missing preview for %s: %d", id, response.Code)
		}
		previews[id] = preview
	}
	req := h.ProvisionImplementationStart{TargetIds: x.targets, CredentialRef: "test-ssh-profile", Username: "operator", ScriptSha256: previews[x.targets[0]].ScriptSha256, ThroughStage: &through}
	path := "implementation-plans/" + plan.String() + "/run"
	result := call("POST", path, "run-1", req, 202)
	again := call("POST", path, "run-1", req, 202)
	if again.RunId != result.RunId || len(flow.requests) != 0 {
		t.Fatal("start must persist one run before dispatch")
	}
	call("POST", path, "run-2", req, 409)
	resultPath := "implementation-runs/" + result.RunId.String()
	call("GET", "implementation-runs/"+uuid.NewString(), "", nil, 404)
	call("POST", resultPath+"/pause", "pause", nil, 200)
	call("POST", resultPath+"/resume", "resume", h.ProvisionImplementationResume{TargetIds: req.TargetIds}, 200)
	j := jobs.Job{TenantID: x.tenant, ProjectID: x.project, MaxAttempts: 4}
	j.Payload, _ = json.Marshal(implementationJob{Actor: x.user, Run: result.RunId})
	for i := 0; i < 45; i++ {
		e := service.HandleImplementationRun(ctx, j, func(json.RawMessage) error { return nil })
		if e != nil && !errors.Is(e, jobs.ErrYield) {
			t.Fatal(e)
		}
		result = call("GET", resultPath, "", nil, 200)
		if result.State != nil && *result.State == "completed" {
			break
		}
	}
	if result.State == nil || *result.State != "completed" || result.Targets == nil || len(*result.Targets) != 2 || len(flow.submissions) != 14 {
		t.Fatalf("rounds didn't converge: %+v, dispatches %d", result, len(flow.submissions))
	}
	compared := map[uuid.UUID]bool{}
	for _, batch := range flow.requests {
		for _, target := range batch.Targets {
			in := *target.Input
			if in["stage"] != "post" || in["phase"] != "apply" {
				continue
			}
			p := previews[in["target_id"].(uuid.UUID)]
			if batch.Script.Content == nil || *batch.Script.Content != p.Script {
				t.Fatal("Flows received different Python than the preview")
			}
			fields := map[string]any{}
			for key, val := range in {
				switch key {
				case "phase", "boot_id", "dispatch_id", "run_id", "provision_host_key":
				default:
					fields[key] = val
				}
			}
			data, _ := json.MarshalIndent(fields, "", "  ")
			if string(data) != p.Artifact.InputJson {
				t.Fatalf("Flows input differs from reviewed input for %s", target.AssetId)
			}
			compared[target.AssetId] = true
		}
	}
	if len(compared) != len(x.targets) {
		t.Fatalf("compared %d of %d hosts", len(compared), len(x.targets))
	}
	for _, node := range *result.Targets {
		if len(node.Rounds) != 14 || node.Stage != "post" {
			t.Fatal(node)
		}
	}
	// One failed collector must not prevent registering the other target or allow
	// delivery by substituting another run's baseline.
	collect := &batchCollectionFixtureFlows{id: uuid.New(), good: x.assets[0], bad: x.assets[1], kernel: fixtureOSKernel, gpuDriver: "580.99.01"}
	service.Flows = collect
	if e := service.HandleImplementationRun(ctx, j, func(json.RawMessage) error { return nil }); !errors.Is(e, jobs.ErrYield) {
		t.Fatalf("baseline enqueue: %v", e)
	}
	var capture jobs.Job
	if e := pool.QueryRow(ctx, `SELECT job_id,tenant_id,project_id,payload FROM kickoff.job WHERE project_id=$1 AND kind=$2`, x.project, jobs.KindProvisionBaseline).Scan(&capture.ID, &capture.TenantID, &capture.ProjectID, &capture.Payload); e != nil {
		t.Fatal(e)
	}
	if e := service.HandleBaselineCollection(ctx, capture, func(json.RawMessage) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if e := service.HandleImplementationRun(ctx, j, func(json.RawMessage) error { return nil }); e != nil {
		t.Fatal(e)
	}
	final := call("GET", resultPath, "", nil, 200)
	for _, node := range *final.Targets {
		wanted := "recorded"
		if node.AssetId == collect.bad {
			wanted = "failed"
		}
		if node.RegistrationState == nil || *node.RegistrationState != wanted || node.BaselineId == nil {
			t.Fatalf("unexpected registration %+v", node)
		}
	}
	good := []uuid.UUID{x.targets[0]}
	call("POST", "deliveries", "missing-run", h.ProvisionDeliveryCreate{BatchId: x.batch, TargetIds: good}, 409)
	call("POST", "deliveries", "wrong-run", h.ProvisionDeliveryCreate{BatchId: x.batch, ImplementationRunId: &plan, TargetIds: good}, 409)
	call("POST", "deliveries", "failed-host", h.ProvisionDeliveryCreate{BatchId: x.batch, ImplementationRunId: &result.RunId, TargetIds: []uuid.UUID{x.targets[1]}}, 409)
	call("POST", "deliveries", "qualified-host", h.ProvisionDeliveryCreate{BatchId: x.batch, ImplementationRunId: &result.RunId, TargetIds: good}, 201)
	var receipts int
	if e := pool.QueryRow(ctx, `SELECT count(*) FROM provision.delivery d JOIN cmdb.revision_member rm ON rm.revision_id=d.cmdb_revision_id AND rm.section='observations'
		WHERE d.batch_id=$1 AND d.evidence->0->>'implementation_run_id'=$2`, x.batch, result.RunId.String()).Scan(&receipts); e != nil || receipts != 4 {
		t.Fatalf("expected three software and one interface observation: %d %v", receipts, e)
	}
	var actual uuid.UUID
	if e := pool.QueryRow(ctx, `SELECT cmdb_revision_id FROM provision.delivery WHERE batch_id=$1`, x.batch).Scan(&actual); e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("GET", "http://keel.test/api/v1/cmdb/revisions/"+actual.String()+"/engineering?section=network_interface_states", nil)
	r.Header.Set("X-Project-ID", x.project.String())
	r.AddCookie(&http.Cookie{Name: "keel_session", Value: x.session})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	var page struct {
		Items []c.CmdbPinnedNetworkRecord `json:"items"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &page); w.Code != 200 || e != nil || len(page.Items) != 1 {
		t.Fatalf("pinned network query: %d %.600s", w.Code, w.Body.String())
	}
	iface := page.Items[0]
	if iface.ObservedCidrs == nil || !slices.Contains(*iface.ObservedCidrs, "2001:db8::7/128") || iface.ObservedRoutes == nil || len(*iface.ObservedRoutes) != 1 || (*iface.ObservedRoutes)[0].Table != "120" || value((*iface.ObservedRoutes)[0].Gateway) != "192.0.2.1" {
		t.Fatalf("lost host addressing or policy route %+v", iface)
	}

}

func TestImplementationContinuationStartsAtNextStage(t *testing.T) {
	x := newInstalledHostFixture(t)
	plan, prior := uuid.New(), uuid.New()
	target := x.targets[0]
	stage := "network"
	nodes := []h.ProvisionImplementationNode{
		{TargetId: target, AssetId: x.assets[0], Label: "fixture-good",
			Steps: []h.ProvisionImplementationStep{{Stage: &stage, Kind: "host_network_batch", Arguments: []string{"[]", "[]"}}}},
	}
	_, err := x.pool.Exec(x.ctx, `INSERT INTO provision.implementation_plan(plan_id,batch_id,groups,effective_nodes,runner_script)
		VALUES($1,$2,'[]',$3,$4)`, plan, x.batch, nodes, implementationScript)
	if err != nil {
		t.Fatal(err)
	}
	var priorNode frozenExecutionNode
	priorNode.Asset, priorNode.Input.Target, priorNode.Input.Serial = x.assets[0], target, "fixture-good"
	members := []executionMember{{Target: target, Asset: x.assets[0], State: "completed"}}
	_, err = x.pool.Exec(x.ctx, `INSERT INTO provision.implementation_run(run_id,plan_id,request_hash,script,nodes,runtime)
	    VALUES($1,$2,'previous',$3,$4,$5)`, prior, plan, implementationScript, []frozenExecutionNode{priorNode}, executionRuntime{Through: 0, Members: members})
	if err != nil {
		t.Fatal(err)
	}
	identity := &iam.Service{Pool: x.pool}
	service := &Service{IAM: identity, Projects: &project.Service{IAM: identity}, Worker: &jobs.Worker{Pool: x.pool}, Flows: &implementationFlowsFixture{}}
	identity.RegisterExtra = service.Register
	mux := http.NewServeMux()
	identity.Register(mux)
	request := func(method, suffix, key string, body any) *httptest.ResponseRecorder {
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/v1/provision/implementation-plans/"+plan.String()+suffix, bytes.NewReader(data))
		r.Header.Set("X-Project-ID", x.project.String())
		r.Header.Set("X-CSRF-Token", "fixture")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: x.session})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	w := request("GET", "/preview?readiness_only=true", "", nil)
	var preview h.ProvisionImplementationPreview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preview) != nil || len(preview.Nodes) != 1 ||
		len(preview.Nodes[0].Steps) != 0 || !slices.Equal(values(preview.Nodes[0].ActionStages), []string{"network"}) {
		t.Fatalf("incorrect readiness: %d %s", w.Code, w.Body.String())
	}
	in := h.ProvisionImplementationStart{TargetIds: []uuid.UUID{target}, CredentialRef: "test-ssh", Username: "operator",
		ContinueRunId: &prior, ThroughStage: &stage, ScriptSha256: preview.ScriptSha256}
	w = request("POST", "/run", "next-stage", in)
	var run h.ProvisionImplementationRun
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &run) != nil || value(run.FromStage) != "network" || value(run.ThroughStage) != "network" {
		t.Fatalf("continuation did not begin at network: %d %s", w.Code, w.Body.String())
	}
}
