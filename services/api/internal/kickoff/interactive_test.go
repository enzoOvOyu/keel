package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/project"
)

type planningTestStore struct{ objects map[string][]byte }

func (s *planningTestStore) Put(_ context.Context, k string, r io.Reader, _ int64, _, _ string) error {
	b, e := io.ReadAll(r)
	s.objects[k] = b
	return e
}
func (s *planningTestStore) Get(_ context.Context, k string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.objects[k])), nil
}
func (s *planningTestStore) Head(context.Context, string) (*s3.HeadObjectOutput, error) {
	return &s3.HeadObjectOutput{}, nil
}
func (s *planningTestStore) Delete(_ context.Context, k string) error {
	delete(s.objects, k)
	return nil
}

func TestInteractiveSharedCommitAndRelease(t *testing.T) {
	testInteractiveCommitRelease(t, true)
}

func TestTopologySnapshotReleaseLookup(t *testing.T) {
	testInteractiveCommitRelease(t, false)
}

func testInteractiveCommitRelease(t *testing.T, workbench bool) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, user, projectID, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'interactive',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'interactive reviewer','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	for n, id := range []uuid.UUID{projectID, other} {
		exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,$3,'interactive fixture',$4)`, id, tenant, "interactive-"+string(rune('a'+n)), user)
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), id, user)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, id)
	}
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant)
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	facts := &cmdb.Service{IAM: identity, Projects: projects}
	store := &planningTestStore{map[string][]byte{}}
	svc := &Service{IAM: identity, Projects: projects, CMDB: facts, Store: func(context.Context) (storage.ObjectStore, error) { return store, nil }}
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 30 * time.Second, Handlers: map[string]jobs.Handler{"import": svc.HandleImport}}
	svc.Worker = worker
	facts.TopologyRelease = svc.VerifyTopologyRelease
	identity.RegisterExtra = func(m *http.ServeMux) { svc.Register(m); facts.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	requestProject := projectID
	call := func(method, path string, body any, key string, status int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(marsh(body)))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("X-Project-ID", requestProject.String())
		if key == "" {
			key = uuid.NewString()
		}
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		out := map[string]any{}
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	call("PUT", "/kickoff/mode", map[string]any{"mode": "interactive_engineering"}, "", 200)
	input := map[string]any{"display_name": "planning rack", "equipment_profiles": []string{"b300"}, "device_groups": []any{map[string]any{"group_key": "compute", "asset_type": "server", "platform": "b300", "model_description": "B300", "quantity": 64, "purpose": "training"}}, "resources": []any{}, "constraints": []string{}, "network_technology": "roce", "objectives": []string{}}
	plan := call("POST", "/kickoff/interactive/plans", input, "snapshot", 201)
	replay := call("POST", "/kickoff/interactive/plans", input, "snapshot", 201)
	if plan["plan_id"] != replay["plan_id"] || len(store.objects) != 1 {
		t.Fatal("snapshot replay duplicated", plan, replay, len(store.objects))
	}
	id := plan["plan_id"].(string)
	base := "/kickoff/interactive/plans/" + id
	requestProject = other
	call("GET", base, nil, "", 409)
	requestProject = projectID
	call("GET", "/kickoff/interactive/patterns", nil, "", 200)
	proposal := map[string]any{"expected_revision": 0, "mode": "manual", "reference_id": "hgx-b300", "pattern_ids": []string{"roce-rail-leaf-spine", "oob-fanout"}}
	selected := call("POST", base+"/proposal", proposal, "proposal", 200)
	if selected["proposal_revision"] != float64(1) {
		t.Fatal(selected)
	}
	call("POST", base+"/proposal", proposal, "proposal", 200)
	item := map[string]any{"item_key": "rack-a", "entity_type": "device", "attributes": map[string]any{"display_name": "rack-a", "asset_type": "rack"}}
	staged := call("POST", base+"/candidates", map[string]any{"expected_proposal_revision": 1, "items": []any{item}}, "stage", 201)
	cid := staged["candidate_ids"].([]any)[0].(string)
	candidate := call("GET", "/kickoff/candidates/"+cid, nil, "", 200)
	if candidate["change_kind"] != "create" {
		t.Fatal(candidate)
	}
	call("POST", "/kickoff/reviews/bulk-confirm", map[string]any{"import_id": id, "items": []any{map[string]any{"candidate_id": cid, "expected_revision": candidate["revision"]}}, "reason": "Selected planning fixture"}, "confirm", 200)
	imp := call("GET", "/kickoff/imports/"+id, nil, "", 200)
	call("POST", "/kickoff/imports/"+id+"/start", nil, "", 409)
	go worker.Run(ctx)
	call("POST", "/kickoff/imports/"+id+"/commit", map[string]any{"chunk_ids": []any{staged["chunk_id"]}, "expected_revision": imp["revision"], "review_revision": imp["review_revision"], "base_cmdb_revision_id": nil}, "commit", 202)
	deadline := time.Now().Add(15 * time.Second)
	for {
		imp = call("GET", "/kickoff/imports/"+id, nil, "", 200)
		if imp["state"] == "completed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("commit did not finish", imp)
		}
		time.Sleep(100 * time.Millisecond)
	}
	candidate = call("GET", "/kickoff/candidates/"+cid, nil, "", 200)
	asset := candidate["result_ci_id"]
	if asset == nil {
		t.Fatal("missing formal CI", candidate)
	}
	// Completion itself stores a real CMDB revision before any scenario runs.
	revision, ok := imp["versions"].(map[string]any)["committed_cmdb_revision_id"].(string)
	if !ok || revision == "" {
		t.Fatal("completed import lacks its snapshot", imp)
	}
	pinned := call("GET", "/cmdb/revisions/"+revision, nil, "", 200)["data"].(map[string]any)
	sourceIDs := pinned["source_revision_ids"].([]any)
	if len(sourceIDs) != 1 || sourceIDs[0] != id {
		t.Fatal("snapshot is not bound to its import", sourceIDs)
	}
	path := "/kickoff/scenarios/topology?project_id=" + projectID.String()
	draft := call("GET", path, nil, "", 200)
	call("PATCH", path, map[string]any{"expected_revision": draft["revision"], "preparation": map[string]any{"scenario_key": "topology", "asset_ids": []any{asset}, "view_scope": []string{"global"}}}, "scenario", 200)
	draft = call("GET", path, nil, "", 200)
	ready := call("POST", "/kickoff/scenarios/topology/validate?project_id="+projectID.String(), map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": revision}, "check", 200)
	draft = call("GET", path, nil, "", 200)
	pub := map[string]any{"expected_revision": draft["revision"], "readiness_id": ready["readiness_id"], "scenario_revision_id": ready["scenario_revision_id"], "cmdb_revision_id": revision, "ip_plan_revision_id": nil, "acknowledged_warning_ids": []any{}, "reason": "Planning fixture publication"}
	release := call("POST", "/kickoff/scenarios/topology/releases?project_id="+projectID.String(), pub, "publish", 201)
	call("POST", "/kickoff/scenarios/topology/releases?project_id="+projectID.String(), pub, "publish", 201)
	listed := call("GET", "/kickoff/scenarios/topology/releases?project_id="+projectID.String()+"&cmdb_revision_id="+revision+"&limit=1", nil, "", 200)
	if len(listed["items"].([]any)) != 1 || listed["items"].([]any)[0].(map[string]any)["cmdb_revision_id"] != revision {
		t.Fatal("published snapshot lookup did not return exact release", listed)
	}
	unpublished := call("GET", "/kickoff/scenarios/topology/releases?project_id="+projectID.String()+"&cmdb_revision_id="+uuid.NewString(), nil, "", 200)
	if len(unpublished["items"].([]any)) != 0 {
		t.Fatal("unpublished snapshot borrowed another release", unpublished)
	}
	call("GET", "/kickoff/scenarios/topology/releases?project_id="+projectID.String()+"&cmdb_revision_id=invalid", nil, "", 400)
	relID := release["release_id"].(string)
	call("GET", "/kickoff/releases/"+relID, nil, "", 200)
	requestProject = other
	call("GET", "/kickoff/releases/"+relID, nil, "", 403)
	requestProject = projectID
	call("GET", "/topology/context?scope_type=project&project_id="+projectID.String()+"&cmdb_revision_id="+revision+"&release_id="+relID+"&stage=planning&include_networks=false", nil, "", 200)
	principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &projectID}
	rid := uuid.MustParse(revision)
	releaseUUID := uuid.MustParse(relID)
	if _, e := svc.ReadPublished(ctx, principal, ports.ReleaseBinding{Scope: c.KickoffScope{ProjectId: projectID}, ReleaseID: releaseUUID, Consumer: "topology", CMDBRevisionID: uuid.New()}); e == nil {
		t.Fatal("wrong revision accepted")
	}
	receipt := c.ConsumerReceipt{ReleaseId: releaseUUID, ConsumerModule: "topology", ConsumedRevision: rid, ConsumptionStatus: "accepted", ConsumedAt: time.Now().UTC(), RejectionReasons: []string{}}
	if e := svc.Record(ctx, principal, "consumption", receipt); e != nil {
		t.Fatal(e)
	}
	if e := svc.Record(ctx, principal, "consumption", receipt); e != nil {
		t.Fatal(e)
	}
	result := call("GET", "/kickoff/releases/"+relID+"/consumers", nil, "", 200)
	if len(result["items"].([]any)) != 1 {
		t.Fatal(result)
	}
	call("GET", "/kickoff/releases/"+relID+"/status", nil, "", 200)
	{
		taskPath := "/kickoff/scenarios/topology/preparation-tasks?project_id=" + projectID.String()
		// Explicit import selection includes reviewed items staged directly on a plan.
		created := call("POST", taskPath, map[string]any{"view_scope": []string{"global"}, "import_id": id}, "fixed-preparation", 202)
		if created["cmdb_revision_id"] != revision {
			t.Fatal("manual plan import lost its committed revision", created)
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			items := call("GET", taskPath, nil, "", 200)["items"].([]any)
			current := items[0].(map[string]any)
			if current["task_id"] != created["task_id"] || current["state"] == "failed" || time.Now().After(deadline) {
				t.Fatal("fixed preparation did not complete", current)
			}
			if current["state"] == "succeeded" {
				if current["cmdb_revision_id"] != revision || current["total"] != float64(1) || current["processed"] != current["total"] {
					t.Fatal("fixed preparation used a different scope", current)
				}
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		current := call("GET", path, nil, "", 200)
		if current["revision"] != draft["revision"].(float64)+2 {
			t.Fatal("expected one draft update and one readiness update", current)
		}
		calculated := call("GET", "/kickoff/scenarios/topology/readiness?project_id="+projectID.String()+"&scenario_revision_id="+current["scenario_revision_id"].(string), nil, "", 200)
		if !bytes.Equal(marsh(calculated["gap_summary"]), marsh(ready["gap_summary"])) {
			t.Fatal("readiness changed for the same fixed facts", calculated, ready)
		}
		{
			in := map[string]any{"view_scope": []string{"global"}, "refresh_readiness_id": calculated["readiness_id"]}
			created := call("POST", taskPath, in, "refresh-readiness", 202)
			deadline := time.Now().Add(15 * time.Second)
			for {
				items := call("GET", taskPath, nil, "", 200)["items"].([]any)
				refreshed := items[0].(map[string]any)
				if refreshed["task_id"] != created["task_id"] || refreshed["state"] == "failed" || time.Now().After(deadline) {
					t.Fatal("refreshed preparation did not complete", refreshed)
				}
				if refreshed["state"] == "succeeded" {
					if refreshed["cmdb_revision_id"] == revision || refreshed["total"] != float64(1) {
						t.Fatal("refresh must capture a new revision of the same member set", refreshed)
					}
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			replayed := call("POST", taskPath, in, "refresh-readiness", 202)
			if replayed["task_id"] != created["task_id"] {
				t.Fatal("refresh retry created another task", replayed)
			}
			call("POST", taskPath, in, "stale-refresh-readiness", 409)
		}
	}
	if !workbench {
		return
	}
	// New workbench generation runs through the same persisted worker without source import.
	maker, product, variant, computeModel := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES($1,$2,$2)`, maker, maker.String())
	exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'B300 fixture','global','server')`, product, maker)
	exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'fixture','server_system','global')`, variant, product)
	exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope) VALUES($1,$2,$3,'fixture','global')`, computeModel, product, variant)
	exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, computeModel, user)
	cableModel, cableVariant, cableRevision := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'Breakout cable fixture','global','cable')`, cableModel, maker)
	exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'5 m','cable','global')`, cableVariant, cableModel)
	exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope) VALUES($1,$2,$3,'fixture','global')`, cableRevision, cableModel, cableVariant)
	exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, cableRevision, user)
	input["display_name"] = "workbench"
	input["resources"] = []any{map[string]any{"resource_key": "R01", "available_power_w": 15000, "available_u": []any{map[string]any{"start": 1, "height": 52}}}}
	input["device_groups"] = []any{map[string]any{"group_key": "compute", "asset_type": "server", "platform": "b300", "model_revision_id": computeModel, "model_description": "B300 fixture", "quantity": 2, "purpose": "training"}}
	wb := call("POST", "/kickoff/interactive/plans", input, "workbench-input", 201)
	wbID := wb["plan_id"].(string)
	wbBase := "/kickoff/interactive/plans/" + wbID
	call("GET", "/kickoff/interactive/plans", nil, "", 200)
	generation := call("POST", wbBase+"/generations", map[string]any{"expected_input_version": 1, "expected_proposal_revision": 0, "mode": "manual", "reference_id": "hgx-b300", "pattern_ids": []string{"roce-rail-leaf-spine"}}, "workbench-generate", 202)
	gid := generation["generation_id"].(string)
	deadline = time.Now().Add(15 * time.Second)
	for {
		generation = call("GET", wbBase+"/generations/"+gid, nil, "", 200)
		if generation["state"] == "succeeded" {
			break
		}
		if generation["state"] == "failed" || time.Now().After(deadline) {
			t.Fatal("generation", generation)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(generation["solutions"].([]any)) < 1 {
		t.Fatal("no partial solution")
	}
	call("GET", wbBase+"/generations/"+gid+"/records?solution=balanced&limit=1", nil, "", 200)
	readDeviceNames := func(id string) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, row := range call("GET", wbBase+"/generations/"+id+"/records?solution=balanced&kind=device&limit=10", nil, "", 200)["items"].([]any) {
			record := row.(map[string]any)
			name := record["label"].(string)
			item := record["item"].(map[string]any)
			if !strings.Contains(name, "-srv-gpu-") || item["attributes"].(map[string]any)["display_name"] != name {
				t.Fatal("invalid planned device name", record)
			}
			out[item["item_key"].(string)] = name
		}
		if len(out) != 2 {
			t.Fatal("missing generated devices", out)
		}
		return out
	}
	deviceNames := readDeviceNames(gid)
	var recalculatedGeneration string
	t.Run("cable recalculation keeps prior catalog snapshot", func(t *testing.T) {
		principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &projectID}
		prior, err := svc.readPlanningModels(ctx, principal, uuid.MustParse(wbID), uuid.MustParse(gid))
		if err != nil {
			t.Fatal(err)
		}
		// An unrelated, newly published type must not silently enter the pinned catalog.
		manufacturer, model, variant, rev := uuid.New(), uuid.New(), uuid.New(), uuid.New()
		exec(`INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES($1,$2,$2)`, manufacturer, manufacturer.String())
		exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'new catalog cable','global','cable')`, model, manufacturer)
		exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'new cable','cable','global')`, variant, model)
		exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,created_by) VALUES($1,$2,$3,'new','global',$4)`, rev, model, variant, user)
		exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, rev, user)
		next := call("POST", wbBase+"/generations", map[string]any{"expected_input_version": 1, "expected_proposal_revision": generation["proposal_revision"], "mode": "existing", "recalculate": "cables"}, "workbench-cable-recalculate", 202)
		nextID := next["generation_id"].(string)
		recalculatedGeneration = nextID
		until := time.Now().Add(15 * time.Second)
		for {
			next = call("GET", wbBase+"/generations/"+nextID, nil, "", 200)
			if next["state"] == "succeeded" {
				break
			}
			if next["state"] == "failed" || time.Now().After(until) {
				t.Fatal(next)
			}
			time.Sleep(100 * time.Millisecond)
		}
		pinned, err := svc.readPlanningModels(ctx, principal, uuid.MustParse(wbID), uuid.MustParse(nextID))
		if err != nil {
			t.Fatal(err)
		}
		if len(prior.Cables) != len(pinned.Cables) {
			t.Fatal("catalog changed during cable recalculation")
		}
		for _, m := range pinned.Cables {
			if m.ModelRevisionId == rev {
				t.Fatal("latest catalog leaked into pinned generation")
			}
		}
		if got := readDeviceNames(nextID); !maps.Equal(got, deviceNames) {
			t.Fatal("cable recalculation changed device names", got, deviceNames)
		}
	})

	stagedRun := call("POST", wbBase+"/generations/"+gid+"/select", map[string]any{"solution_key": "balanced", "expected_input_version": 1}, "workbench-stage", 202)
	deadline = time.Now().Add(15 * time.Second)
	for {
		stagedRun = call("GET", wbBase+"/generations/"+gid, nil, "", 200)
		if stagedRun["staging_state"] == "succeeded" {
			break
		}
		if stagedRun["staging_state"] == "failed" || time.Now().After(deadline) {
			t.Fatal("stage run", stagedRun)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if stagedRun["staged_count"].(float64) < 3 || stagedRun["staging_import_id"] == wbID {
		t.Fatal("versioned adoption batch", stagedRun)
	}
	stageBatch := stagedRun["staging_import_id"].(string)
	prepared := call("POST", "/kickoff/imports/"+stageBatch+"/review-tasks", map[string]any{"filters": map[string]any{}}, "interactive-background-review", 202)
	_ = prepared
	deadline = time.Now().Add(15 * time.Second)
	for {
		tasks := call("GET", "/kickoff/imports/"+stageBatch+"/review-tasks", nil, "", 200)["items"].([]any)
		task := tasks[0].(map[string]any)
		if task["state"] == "ready" {
			if task["ready"].(float64) < 1 {
				t.Fatal("interactive review has no ready assets", task)
			}
			break
		}
		if task["state"] == "failed" || time.Now().After(deadline) {
			t.Fatal("background interactive review", task)
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Run("selected breakout branches are present in the committed snapshot", func(t *testing.T) {
		nicDevice := deviceNames["device:compute-00001"]
		for _, device := range []string{"branch-leaf", nicDevice} {
			insertPlanningItem := func(key, kind, state, entity string, attrs map[string]any) {
				t.Helper()
				item := map[string]any{"item_key": key, "entity_type": entity, "attributes": attrs}
				record := map[string]any{"record_key": key, "kind": kind, "status": state, "label": key, "item": item}
				exec(`INSERT INTO kickoff.planning_record(generation_id,solution_key,record_key,kind,record) VALUES($1,'balanced',$2,$3,$4)`,
					recalculatedGeneration, key, kind, marsh(record))
			}
			if device != nicDevice {
				insertPlanningItem("10-fixture:"+device, "device", "planned", "device", map[string]any{"asset_type": "switch", "display_name": device})
			}
			for _, name := range []string{"swp1s0", "swp1s1"} {
				insertPlanningItem("30-fixture:"+device+":"+name, "port", "planned", "port", map[string]any{"display_name": device, "port_name": name, "port_kind": "ethernet", "supported_speed_bps": []int64{400_000_000_000}})
				if device == nicDevice {
					insertPlanningItem("40-fixture:"+name, "connection", "assembly_sku", "physical_connection", map[string]any{
						"endpoint_a_device": "branch-leaf", "endpoint_a_port": name, "endpoint_b_device": device, "endpoint_b_port": name,
						"engineering": map[string]string{"network.technology": "ethernet", "network.purpose": "compute", "network.planning_source": "interactive", "network.planning_plane": "A",
							"expected.cable_assembly.key": "branch-leaf/swp1", "expected.cable_assembly.model_revision_id": cableRevision.String(), "expected.cable_assembly.length_mm": "5000"},
					})
				}
			}
		}
		selected := call("POST", wbBase+"/generations/"+recalculatedGeneration+"/select",
			map[string]any{"solution_key": "balanced", "expected_input_version": 1, "confirm_commit": true}, "confirm-breakout", 202)
		importID := selected["staging_import_id"].(string)
		deadline := time.Now().Add(15 * time.Second)
		for {
			receipt := call("GET", "/kickoff/imports/"+importID, nil, "", 200)
			if receipt["state"] == "completed" {
				revision := receipt["versions"].(map[string]any)["committed_cmdb_revision_id"].(string)
				for key, name := range deviceNames {
					var fixedName, stableKey string
					if err := pool.QueryRow(ctx, `SELECT a.display_name,a.planned_asset_key
 FROM cmdb.revision_member m JOIN cmdb.asset_version a ON a.tenant_id=m.tenant_id AND a.ci_id=m.assets_ref AND a.revision=m.version_number
 WHERE m.revision_id=$1 AND m.section='assets' AND a.display_name=$2`, revision, name).Scan(&fixedName, &stableKey); err != nil ||
						fixedName != name || stableKey != planningDeviceIdentity(projectID, "server", generatedPlanningDeviceKey(key)) {
						t.Fatal("fixed CMDB revision lost the planned name or identity", key, fixedName, stableKey, err)
					}
				}
				var previousRackIncluded, previousRackAssigned bool
				if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.revision_member WHERE revision_id=$1 AND section='assets' AND object_id=$2),
 EXISTS(SELECT 1 FROM cmdb.project_ci_assignment WHERE project_id=$3 AND ci_id=$2 AND valid_to IS NULL AND recorded_to IS NULL)`, revision, asset, projectID).Scan(&previousRackIncluded, &previousRackAssigned); err != nil || previousRackIncluded || !previousRackAssigned {
					t.Fatalf("previous rack in selected revision=%v, project assignment=%v, error=%v", previousRackIncluded, previousRackAssigned, err)
				}
				engineering := call("GET", "/cmdb/revisions/"+revision+"/engineering?section=connections", nil, "", 200)
				members := engineering["items"].([]any)
				if len(members) != 2 {
					t.Fatalf("expected both branches in the fixed CMDB snapshot, got %+v", members)
				}
				for _, value := range members {
					member := value.(map[string]any)
					if member["cable_ci_id"] != nil || member["planning_plane"] != "A" || member["physical_port_a_id"] == nil || member["physical_port_b_id"] == nil {
						t.Fatalf("branch lost its exact endpoints or allocated a duplicate cable: %+v", member)
					}
				}
				topology := call("GET", "/topology/connections?scope_type=project&project_id="+projectID.String()+"&stage=planning&fact_state=planned&cmdb_revision_id="+revision, nil, "", 200)
				if topology["coverage"].(map[string]any)["total"] != float64(2) {
					t.Fatalf("Topology did not consume both branches: %+v", topology)
				}
				first := members[0].(map[string]any)
				target := uuid.MustParse(first["owner_asset_b_id"].(string))
				peer := uuid.MustParse(first["owner_asset_a_id"].(string))
				fixed := uuid.MustParse(revision)
				principal := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &projectID}
				paths, err := facts.ProvisionBootPaths(ctx, principal, fixed, fixed, []uuid.UUID{target}, []uuid.UUID{peer})
				if err != nil || len(paths) != 2 {
					t.Fatalf("exact switch and endpoints not found: %+v %v", paths, err)
				}
				delivered, err := facts.ProvisionDeliveredBootPorts(ctx, principal, []uuid.UUID{fixed}, []uuid.UUID{peer}, []uuid.UUID{paths[0].SwitchPortID})
				if err != nil || len(delivered) != 0 {
					t.Fatalf("planning snapshot was mistaken for a completed switch port: %+v %v", delivered, err)
				}
				return
			}
			current := call("GET", wbBase+"/generations/"+recalculatedGeneration, nil, "", 200)
			if receipt["state"] == "partially_committed" || receipt["state"] == "failed" || current["staging_state"] == "failed" || time.Now().After(deadline) {
				chunks := call("GET", "/kickoff/imports/"+importID+"/chunks", nil, "", 200)
				t.Fatalf("breakout was not committed: %s %+v", receipt["state"], chunks)
			}
			time.Sleep(100 * time.Millisecond)
		}
	})

	updated := call("PUT", wbBase, map[string]any{"expected_input_version": 1, "input": input}, "workbench-save", 200)
	if updated["input_version"] != float64(2) {
		t.Fatal("input version", updated)
	}
	call("PUT", wbBase, map[string]any{"expected_input_version": 1, "input": input}, "stale-save", 409)
	call("POST", wbBase+"/generations/"+gid+"/select", map[string]any{"solution_key": "balanced", "expected_input_version": 2}, "stale-selection", 409)
	requestProject = other
	call("GET", wbBase+"/generations/"+gid, nil, "", 409)
	requestProject = projectID

}
