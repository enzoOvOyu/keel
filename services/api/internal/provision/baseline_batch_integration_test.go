package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
)

type batchCollectionFixtureFlows struct {
	executionFlows
	id, good, bad uuid.UUID
	submissions   atomic.Int32
	kernel        string
	gpuDriver     string
}

func (s *batchCollectionFixtureFlows) SubmitScriptBatch(_ context.Context, _ iam.Principal, source, _ string, in f.ScriptBatchSubmit) (f.ScriptBatchSummary, error) {
	s.submissions.Add(1)
	targets := map[uuid.UUID]string{}
	for _, node := range in.Targets {
		targets[node.AssetId] = node.Host
	}
	if source != "provision" || len(in.Targets) != 2 || targets[s.good] != "192.0.2.10" || targets[s.bad] != "192.0.2.11" {
		return f.ScriptBatchSummary{}, fmt.Errorf("unexpected fixed baseline nodes: %v", targets)
	}
	return f.ScriptBatchSummary{BatchId: s.id, DispatchState: "dispatched"}, nil
}

func (s *batchCollectionFixtureFlows) ReadScriptBatch(_ context.Context, _ iam.Principal, _ uuid.UUID, _ string, _ int) (f.ScriptBatchDetail, error) {
	at := time.Now().UTC()
	kernel := s.kernel
	if kernel == "" {
		kernel = "6.8"
	}
	software := map[string]string{"os": "linux", "kernel": kernel}
	if s.gpuDriver != "" {
		software["gpu_driver"] = s.gpuDriver
	}
	return f.ScriptBatchDetail{
		Execution: &f.WorkbenchExecutionSummary{EndedAt: &at},
		Progress: &f.WorkbenchBatchPage{Items: []f.WorkbenchBatchTarget{
			{TargetId: s.bad.String(), Completed: true, Status: "failed", Error: nonempty("fixture SSH failure")},
			{TargetId: s.good.String(), Completed: true, Status: "success", EndedAt: &at,
				ScriptOutput: &f.ScriptBatchOutput{SchemaVersion: collectorVersion, Data: map[string]any{
					"serial_number": "fixture-good", "software": software,
					"interfaces": []any{map[string]any{"name": "bond0.77", "kind": "vlan", "vlan_id": 77, "parent": "bond0", "oper_state": "up",
						"observed_cidrs": []string{"192.0.2.31/24", "2001:db8::7/128"}, "observed_routes": []any{map[string]any{"family": "ipv4", "destination": "0.0.0.0/0", "table": "120", "gateway": "192.0.2.1", "metric": 10}}}},
				}}},
		}},
	}, nil
}

type installedHostFixture struct {
	ctx                                    context.Context
	pool                                   *pgxpool.Pool
	tenant, user, project, revision, batch uuid.UUID
	session                                string
	assets, targets                        []uuid.UUID
}

func newInstalledHostFixture(t *testing.T) installedHostFixture {
	t.Helper()
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(stop)
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenant, user, projectID := uuid.New(), uuid.New(), uuid.New()
	revision, release, manifest, batch := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	session := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'collection fixture',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'collector','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,$3,'collection fixture',$4)`,
		projectID, tenant, "collect-"+projectID.String()[:10], user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), projectID, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id)
 SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, projectID)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at)
 VALUES($1,$2,$3,'fixture',$4,now()+interval '5 minutes')`, uuid.New(), user, iam.Digest(session), tenant)
	exec(`INSERT INTO cmdb.revision(revision_id,tenant_id,project_id,valid_at,known_at,schema_version,snapshot_hash,asset_set_hash,source_revision_ids,manifest,created_by,created_at)
 VALUES($1,$2,$3,now(),now(),'fixture',repeat('0',64),repeat('0',64),ARRAY['fixture'],'{}',$4,now())`, revision, tenant, projectID, user)
	scenario, scenarioRevision, readiness := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO kickoff.scenario_provision(scenario_id,tenant_id,project_id,revision,scenario_revision_id,readiness_id)
 VALUES($1,$2,$3,1,$4,$5)`, scenario, tenant, projectID, scenarioRevision, readiness)
	exec(`INSERT INTO kickoff.scenario_provision_version(scenario_revision_id,scenario_id,preparation) VALUES($1,$2,'{}')`, scenarioRevision, scenario)
	exec(`INSERT INTO kickoff.scenario_provision_check(readiness_id,scenario_revision_id,cmdb_revision_id,result,findings,resolved)
 VALUES($1,$2,$3,'{"state":"ready"}','[]','{}')`, readiness, scenarioRevision, revision)
	exec(`INSERT INTO kickoff.scenario_release(release_id,tenant_id,project_id,scenario_key,scenario_revision_id,readiness_id,cmdb_revision_id,payload)
 VALUES($1,$2,$3,'provisioning',$4,$5,$6,'{}')`, release, tenant, projectID, scenarioRevision, readiness, revision)
	exec(`INSERT INTO provision.install_manifest(manifest_id,tenant_id,project_id,release_id,cmdb_revision_id,target_count,frozen_by,confirmed_by,confirmed_at)
 VALUES($1,$2,$3,$4,$5,2,$6,$6,now())`, manifest, tenant, projectID, release, revision, user)
	exec(`INSERT INTO provision.install_batch(batch_id,manifest_id,request_key,request_hash,created_by,target_count)
 VALUES($1,$2,'fixture','fixture',$3,2)`, batch, manifest, user)
	assets := []uuid.UUID{uuid.New(), uuid.New()}
	targets := []uuid.UUID{uuid.New(), uuid.New()}
	for i, asset := range assets {
		label := []string{"fixture-good", "fixture-bad"}[i]
		exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'asset',$3)`, asset, tenant, label)
		exec(`INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,fact_state,planned_asset_key,provenance)
 VALUES($1,$2,'management_server','planned',$3,'[{}]')`, asset, tenant, asset.String())
		exec(`INSERT INTO provision.install_target(target_id,batch_id,asset_id,display_name,config,state,report_address,installed_serial,installed_at)
 VALUES($1,$2,$3,$4,'{"profile":{"baseline":{"os":"linux"}}}','installed',$5,$4,now()-interval '1 minute')`, targets[i], batch, asset, label, fmt.Sprintf("192.0.2.%d", 10+i))
	}

	return installedHostFixture{ctx, pool, tenant, user, projectID, revision, batch, session, assets, targets}
}

func TestProvisionBatchCollectionPersistsIndependentDeviceResults(t *testing.T) {
	setup := newInstalledHostFixture(t)
	ctx, pool, revision, projectID, batch, session, targets := setup.ctx, setup.pool, setup.revision, setup.project, setup.batch, setup.session, setup.targets
	flow := &batchCollectionFixtureFlows{id: uuid.New(), good: setup.assets[0], bad: setup.assets[1]}
	identity := &iam.Service{Pool: pool}
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 5 * time.Second}
	service := &Service{IAM: identity, Projects: &project.Service{IAM: identity}, Worker: worker, Flows: flow}
	service.Targets = func(_ context.Context, _ iam.Principal, rev uuid.UUID, ids []uuid.UUID) ([]c.CmdbAsset, error) {
		if rev != revision || len(ids) != 1 || ids[0] != flow.good {
			return nil, fmt.Errorf("unexpected pinned planning inputs")
		}
		return []c.CmdbAsset{{AssetId: flow.good, AssetType: "management_server"}}, nil
	}
	worker.Handlers = map[string]jobs.Handler{jobs.KindProvisionBaseline: service.HandleBaselineCollection}
	identity.RegisterExtra = service.Register
	mux := http.NewServeMux()
	identity.Register(mux)
	request := func(method, path, key string, body any, status int, out any) {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(data))
		r.Header.Set("X-Project-ID", projectID.String())
		r.Header.Set("X-CSRF-Token", "fixture")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: session})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s returned %d: %s", method, path, w.Code, w.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	path := "/provision/batches/" + batch.String() + "/baseline"
	body := h.ProvisionBaselineBatchStart{TargetIds: targets, Username: "fixture", CredentialRef: "fixture-profile"}
	var receipt, replay h.ProvisionBaselineBatchReceipt
	request("POST", path, "fixture-batch", body, 202, &receipt)
	request("POST", path, "fixture-batch", body, 202, &replay)
	request("POST", path, "overlap-batch", body, 409, nil)
	if len(receipt.Items) != 2 || len(replay.Items) != 2 || receipt.Items[0].Baseline.CollectionId == nil ||
		receipt.Items[1].Baseline.CollectionId == nil || *receipt.Items[0].Baseline.CollectionId != *receipt.Items[1].Baseline.CollectionId ||
		receipt.Items[0].Baseline.BaselineId != replay.Items[0].Baseline.BaselineId {
		t.Fatalf("invalid collection receipts: %+v %+v", receipt, replay)
	}
	workerCtx, cancel := context.WithCancel(ctx)
	finished := make(chan error, 1)
	go func() { finished <- worker.Run(workerCtx) }()
	defer func() { cancel(); <-finished }()
	for {
		var settled bool
		err := pool.QueryRow(ctx, `SELECT status='succeeded' FROM kickoff.job WHERE job_id=$1`, receipt.Items[0].Baseline.CollectionId).Scan(&settled)
		if err != nil {
			t.Fatal(err)
		}
		if settled {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	if flow.submissions.Load() != 1 {
		t.Fatalf("expected one Flows submit, got %d", flow.submissions.Load())
	}
	for _, item := range receipt.Items {
		var saved h.ProvisionBaselineRecord
		request("GET", "/provision/baselines/"+item.Baseline.BaselineId.String(), "", nil, 200, &saved)
		if saved.FlowBatchId == nil || *saved.FlowBatchId != flow.id {
			t.Fatalf("device did not retain shared Flows receipt: %+v", saved)
		}
		if item.TargetId == targets[0] && (saved.State != "passed" || saved.Actual["kernel"] != "6.8") {
			t.Fatalf("successful target did not retain its comparison: %+v", saved)
		}
		if item.TargetId == targets[1] && (saved.State != "failed" || saved.Message == nil || *saved.Message != "fixture SSH failure") {
			t.Fatalf("failed target did not retain its error: %+v", saved)
		}
	}
}
