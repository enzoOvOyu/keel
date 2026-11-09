package cmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
)

func TestCMDBPendingAssignmentAndIdentityConstraints(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires isolated test database")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, other, owner, peer, foreign, pr, pr2 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'CMDB tenant',$3),($2,'Other tenant',$4)`, tenant, other, tenant.String(), other.String())
	tokens := map[uuid.UUID]string{}
	for _, user := range []uuid.UUID{owner, peer, foreign} {
		exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'CMDB tester','')`, user, user.String())
		ten := tenant
		if user == foreign {
			ten = other
		}
		exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, ten, user)
		tokens[user] = iam.Random()
		exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(tokens[user]), ten)
	}
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$3,'cmdb-test','CMDB project',$4),($2,$3,'cmdb-other','Other project',$4)`, pr, pr2, tenant, owner)
	for _, user := range []uuid.UUID{owner, peer} {
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$4)`, uuid.New(), pr, user, owner)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, pr)
		exec(`UPDATE iam.session SET project_id=$2 WHERE user_id=$1`, user, pr)
	}
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	svc := &Service{IAM: identity, Projects: projects}
	identity.RegisterExtra = svc.Register
	mux := http.NewServeMux()
	identity.Register(mux)
	call := func(user uuid.UUID, method, path string, body any, key string, revision int, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: tokens[user]})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("If-Match", strconv.Itoa(revision))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		var out map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	now := time.Now().UTC()
	body := map[string]any{"display_name": "Planned server", "asset_type": "server", "fact_state": "planned", "provenance": []any{map[string]any{"source_system": "manual", "source_revision_id": "initial-plan", "evidence_ref": "engineering-plan:test", "observed_at": now, "received_at": now, "authority_policy_revision": authorityRevision}}}
	call(owner, "GET", "/cmdb/authority-policy", nil, "", 0, 200)
	created := call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 201)
	data := created["data"].(map[string]any)
	id := data["ci_id"].(string)
	if data["asset_id"] != id {
		t.Fatal("dual asset identity")
	}
	replay := call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 201)
	if replay["data"].(map[string]any)["ci_id"] != id {
		t.Fatal("duplicate identity on replay")
	}
	body["display_name"] = "changed"
	call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 409)
	body["display_name"] = "Planned server"
	call(peer, "GET", "/cmdb/assets/"+id, nil, "", 0, 404)
	call(foreign, "GET", "/cmdb/assets/"+id, nil, "", 0, 404)
	list := call(peer, "GET", "/cmdb/assets", nil, "", 0, 200)
	if len(list["items"].([]any)) != 0 {
		t.Fatal("pending asset leaked")
	}
	own := call(owner, "GET", "/cmdb/assets?project_id="+pr.String(), nil, "", 0, 200)
	if len(own["items"].([]any)) != 1 {
		t.Fatal("creator cannot find pending asset")
	}
	exec(`UPDATE project.member SET status='inactive' WHERE user_id=$1 AND project_id=$2`, owner, pr)
	call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 404)
	exec(`UPDATE project.member SET status='active' WHERE user_id=$1 AND project_id=$2`, owner, pr)
	call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": pr2, "valid_from": now}, "assign-other", 0, 403)
	assignBody := map[string]any{"project_id": pr, "valid_from": now}
	a := call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", assignBody, "assign-1", 0, 201)["data"].(map[string]any)
	call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", assignBody, "assign-1", 0, 201)
	call(peer, "GET", "/cmdb/assets/"+id, nil, "", 0, 200)
	call(owner, "PATCH", "/cmdb/assets/"+id, map[string]any{"display_name": "Renamed server"}, "", 1, 412)
	updated := call(owner, "PATCH", "/cmdb/assets/"+id, map[string]any{"display_name": "Renamed server"}, "", 2, 200)["data"].(map[string]any)
	if updated["ci_id"] != id {
		t.Fatal("rename changed identity")
	}
	call(owner, "GET", "/cmdb/ci/"+id+"/external-refs", nil, "", 0, 200)
	// 相同名称不作为身份，分页游标绑定筛选和授权，过滤变化不得混页。
	call(owner, "POST", "/cmdb/assets", body, "create-2", 0, 201)
	first := call(owner, "GET", "/cmdb/assets?limit=1", nil, "", 0, 200)
	if !first["has_more"].(bool) {
		t.Fatal("cursor paging missing")
	}
	cursor := first["next_cursor"].(string)
	call(owner, "GET", "/cmdb/assets?limit=1&cursor="+cursor, nil, "", 0, 200)
	call(owner, "GET", "/cmdb/assets?limit=1&asset_type=switch&cursor="+cursor, nil, "", 0, 409)
	closeBody := map[string]any{"effective_at": time.Now().UTC(), "reason": "Engineering assignment finished"}
	closePath := "/cmdb/ci/" + id + "/project-assignments/" + a["assignment_id"].(string) + "/close"
	call(owner, "POST", closePath, closeBody, "close-1", 1, 200)
	call(owner, "POST", closePath, closeBody, "close-1", 1, 200)
	call(owner, "GET", "/cmdb/assets/"+id, nil, "", 0, 404)
	var history int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.asset_version WHERE ci_id=$1`, id).Scan(&history)
	if history != 4 {
		t.Fatalf("lost immutable versions: %d", history)
	}

	// 数据库直接保证 GPU 跨来源唯一所有权，同时允许同一物理 CI 的多个来源别名。
	gpu1, gpu2, host1, host2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, ci := range []uuid.UUID{gpu1, gpu2, host1, host2} {
		exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'gpu','test')`, ci, tenant)
	}
	add := func(ci uuid.UUID, provider, kind, value, family string, scope *uuid.UUID, epoch *string) error {
		_, e := pool.Exec(ctx, `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,provider_instance,valid_from,first_seen_at,last_seen_at) VALUES($1,$2,$3,$4,$5,$6,$7,$7,$8,$9,'engine',now(),now(),now())`, uuid.New(), tenant, ci, provider, family, kind, value, scope, epoch)
		return e
	}
	requireOK := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	requireOK(add(gpu1, "nvml", "gpu_uuid", "GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "gpu", nil, nil))
	requireOK(add(gpu1, "dcgm", "gpu_uuid", "GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "gpu", nil, nil))
	if add(gpu2, "redfish", "gpu_uuid", "GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "gpu", nil, nil) == nil {
		t.Fatal("GPU UUID ownership collision accepted")
	}
	requireOK(add(gpu1, "dcgm", "dcgm_entity_id", "0", "gpu", &host1, ptr("epoch-a")))
	requireOK(add(gpu2, "dcgm", "dcgm_entity_id", "0", "gpu", &host2, ptr("epoch-a")))
	requireOK(add(gpu1, "dcgm", "dcgm_entity_id", "0", "gpu", &host1, ptr("epoch-b")))
	if add(gpu2, "dcgm", "dcgm_entity_id", "1", "gpu", nil, nil) == nil {
		t.Fatal("missing runtime scope accepted")
	}
	requireOK(add(gpu1, "os", "pci_bdf", "0000:65:00.0", "gpu", &host1, ptr("boot")))
	requireOK(add(gpu2, "os", "pci_bdf", "0000:65:00.0", "gpu", &host2, ptr("boot")))
	if add(gpu1, "dcgm", "mig_ci_id", "0", "compute_instance", &gpu1, ptr("mig-a")) == nil {
		t.Fatal("MIG compute identity accepted without parent GI")
	}
	if _, e := pool.Exec(ctx, `UPDATE cmdb.ci SET tenant_id=$2 WHERE ci_id=$1`, gpu1, other); e == nil {
		t.Fatal("tenant transfer bypassed immutable CI")
	}
	if _, e := pool.Exec(ctx, `UPDATE cmdb.asset_version SET display_name='mutated' WHERE ci_id=$1`, id); e == nil {
		t.Fatal("history mutation accepted")
	}
}
