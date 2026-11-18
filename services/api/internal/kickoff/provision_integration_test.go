package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/project"
	"keel/services/api/internal/provision"
)

func TestProvisionFrozenRelease(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, user, projectID, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'provision',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'provision reviewer','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	for _, id := range []uuid.UUID{projectID, other} {
		exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,$3,'provision fixture',$4)`, id, tenant, "prov-"+id.String()[:12], user)
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), id, user)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, id)
	}
	token := iam.Random()
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant)
	manufacturer, model, variant, modelRev := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES($1,'provision fixture',$2)`, manufacturer, manufacturer.String())
	exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'provision model','global','server')`, model, manufacturer)
	exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'fixture','server_system','global')`, variant, model)
	exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope) VALUES($1,$2,$3,'fixture','global')`, modelRev, model, variant)
	exec(`INSERT INTO cmdb.component_template(model_revision_id,template_path,component_type,quantity,catalog_scope) VALUES($1,'gpu','gpu',8,'global')`, modelRev)
	exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, modelRev, user)

	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	facts := &cmdb.Service{IAM: identity, Projects: projects}
	profile := provision.Profile{Revision: uuid.New(), Project: projectID, ModelRevisions: []uuid.UUID{modelRev}, ImageID: uuid.New(),
		ImageDigest: strings.Repeat("a", 64), ImageSource: "fixture.iso", Architecture: "amd64", BootMethod: "pxe", BootNetwork: "lab"}
	svc := &Service{IAM: identity, Projects: projects, CMDB: facts, ProvisionCatalog: &provision.Catalog{Revision: uuid.New(), Profiles: []provision.Profile{profile}}}
	facts.ProvisionRelease = svc.VerifyProvisionRelease
	installation := &provision.Service{IAM: identity, Projects: projects, Catalog: svc.ProvisionCatalog, InstallInput: svc.ReadProvisionInstallation, Targets: facts.ProvisionTargets, Receipts: svc}
	identity.RegisterExtra = func(m *http.ServeMux) { svc.Register(m); facts.Register(m); installation.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	requestProject := projectID
	call := func(method, path string, body any, key string, status int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(marsh(body)))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", requestProject.String())
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("If-Match", "1")
		if key == "" {
			key = uuid.NewString()
		}
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	now := time.Now().UTC()
	policy := uuid.MustParse("14ec8826-7a61-5f34-8d75-d6847ed5d260")
	ids := []string{}
	for _, name := range []string{"first", "second", "outside selection"} {
		asset := call("POST", "/cmdb/assets", map[string]any{"display_name": name, "asset_type": "server", "fact_state": "planned",
			"provenance": []any{map[string]any{"source_system": "manual", "source_revision_id": "fixture", "evidence_ref": "fixture:planning", "observed_at": now, "received_at": now, "authority_policy_revision": policy}}}, "", 201)
		id := asset["data"].(map[string]any)["asset_id"].(string)
		call("POST", "/cmdb/assets/"+id+"/model-binding", map[string]any{"model_revision_id": modelRev}, "", 200)
		call("POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": projectID, "valid_from": now}, "", 201)
		ids = append(ids, id)
	}
	capture := func(source string) string {
		body := call("POST", "/cmdb/revisions", map[string]any{"project_id": projectID, "asset_ids": ids, "valid_at": time.Now().UTC(), "source_revision_ids": []string{source}}, "", 201)
		return body["data"].(map[string]any)["cmdb_revision"].(map[string]any)["revision_id"].(string)
	}
	revision := capture("fixture-first")
	base := "/kickoff/scenarios/provisioning"
	scope := "?project_id=" + projectID.String()
	save := func(expected any, profileRev any) map[string]any {
		return call("PATCH", base+scope, map[string]any{"expected_revision": expected, "preparation": map[string]any{"scenario_key": "provisioning", "device_ids": ids[:2], "project_profile_revision_id": profileRev, "group_bindings": []any{}, "device_overrides": []any{}, "network_dependency_release_ids": []any{}}}, "", 200)
	}
	validate := func(draft map[string]any) map[string]any {
		return call("POST", base+"/validate"+scope, map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": revision}, "", 200)
	}
	first := save(1, nil)
	blocked := validate(first)
	if blocked["state"] != "blocked" || blocked["blocking_count"] != float64(1) {
		t.Fatal(blocked)
	}
	results := call("GET", base+"/readiness/results"+scope+"&readiness_id="+blocked["readiness_id"].(string), nil, "", 200)
	if items := results["items"].([]any); len(items) != 1 || items[0].(map[string]any)["rule_id"] != "PROVISION_PROFILE_REQUIRED" {
		t.Fatal(results)
	}
	readyDraft := save(first["revision"], profile.Revision)
	ready := validate(readyDraft)
	if ready["state"] != "ready" {
		t.Fatal(ready)
	}
	publish := map[string]any{"expected_revision": readyDraft["revision"], "scenario_revision_id": readyDraft["scenario_revision_id"],
		"readiness_id": ready["readiness_id"], "cmdb_revision_id": revision, "ip_plan_revision_id": nil, "acknowledged_warning_ids": []any{}, "reason": "fixture"}
	release := call("POST", base+"/releases"+scope, publish, "provision-publish", 201)
	releaseID := release["release_id"].(string)
	if replay := call("POST", base+"/releases"+scope, publish, "provision-publish", 201); replay["release_id"] != releaseID {
		t.Fatal(replay)
	}
	call("GET", "/kickoff/releases/"+releaseID, nil, "", 200)
	actor := iam.Principal{TenantID: &tenant, UserID: user, ProjectID: &projectID}
	binding := ports.ReleaseBinding{Scope: k.KickoffScope{ProjectId: projectID}, ReleaseID: uuid.MustParse(releaseID), Consumer: "provision", CMDBRevisionID: uuid.MustParse(revision)}
	if _, err := svc.ReadPublished(ctx, actor, binding); err != nil {
		t.Fatal(err)
	}

	preflight := "/provision/preflight?release_id=" + releaseID + "&cmdb_revision_id=" + revision
	preview := call("GET", preflight+"&limit=1", nil, "", 200)
	if preview["target_count"] != float64(2) || preview["hardware_check"] != "not_checked" || len(preview["items"].([]any)) != 1 || preview["next_cursor"] == nil {
		t.Fatal(preview)
	}
	pageTwo := call("GET", preflight+"&limit=1&cursor="+preview["next_cursor"].(string), nil, "", 200)
	if pageTwo["next_cursor"] != nil || len(pageTwo["items"].([]any)) != 1 || pageTwo["items"].([]any)[0].(map[string]any)["asset_id"] == preview["items"].([]any)[0].(map[string]any)["asset_id"] {
		t.Fatal(pageTwo)
	}
	newManifest := map[string]any{"release_id": releaseID, "cmdb_revision_id": revision}
	frozen := call("POST", "/provision/manifests", newManifest, "freeze-manifest", 201)
	frozenID := frozen["manifest_id"].(string)
	if old := call("POST", "/provision/manifests", newManifest, "freeze-manifest", 201); old["manifest_id"] != frozenID || frozen["confirmed_at"] != nil {
		t.Fatal(old)
	}
	confirmation := call("POST", "/provision/manifests/"+frozenID+"/confirm", nil, "", 200)
	if confirmation["confirmed_at"] == nil {
		t.Fatal(confirmation)
	}
	manifests := call("GET", "/provision/workspace?release_id="+releaseID, nil, "", 200)
	if manifests["selected_manifest"].(map[string]any)["manifest_id"] != frozenID {
		t.Fatal(manifests)
	}
	requestProject = other
	call("POST", "/provision/manifests/"+frozenID+"/confirm", nil, "", 404)
	requestProject = projectID

	query := "/cmdb/projects/" + projectID.String() + "/provision-input?cmdb_revision_id=" + revision + "&kickoff_release_id=" + releaseID + "&section="
	seen := map[string]bool{}
	page := call("GET", query+"devices&limit=1", nil, "", 200)
	if !page["has_more"].(bool) {
		t.Fatal(page)
	}
	seen[page["items"].([]any)[0].(map[string]any)["asset_id"].(string)] = true
	cursor := page["next_cursor"].(string)
	page = call("GET", query+"devices&limit=1&cursor="+cursor, nil, "", 200)
	seen[page["items"].([]any)[0].(map[string]any)["asset_id"].(string)] = true
	if !seen[ids[0]] || !seen[ids[1]] || seen[ids[2]] || page["has_more"].(bool) {
		t.Fatal(seen, page)
	}
	call("GET", query+"model_revisions&limit=1&cursor="+cursor, nil, "", 409)
	for _, section := range []string{"model_revisions", "expected_components", "components", "realizations", "slots", "interfaces", "ports", "external_refs", "observed_facts", "observed_software_facts"} {
		out := call("GET", query+section, nil, "", 200)
		want := 0
		switch section {
		case "model_revisions":
			want = 1
		case "expected_components":
			want = 2
		}
		if got := len(out["items"].([]any)); got != want {
			t.Fatalf("%s: got %d want %d", section, got, want)
		}
	}
	newer := capture("fixture-next")
	call("GET", strings.Replace(query, revision, newer, 1)+"devices", nil, "", 409)
	requestProject = other
	call("GET", query+"devices", nil, "", 403)
	requestProject = projectID
	save(readyDraft["revision"], nil)
	call("GET", query+"devices", nil, "", 200)
	status := call("GET", "/kickoff/releases/"+releaseID+"/status", nil, "", 200)
	if status["freshness"] != "stale" {
		t.Fatal(status)
	}
	exec(`SELECT project.purge_project($1)`, projectID)
}
