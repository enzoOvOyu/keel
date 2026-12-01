package project_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestProjectLifecycleIsolationAndContext(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires disposable integration database")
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
	tenant, other := uuid.New(), uuid.New()
	owner, reader, outsider := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Project test A',$3),($2,'Project test B',$4)`, tenant, other, "a-"+tenant.String(), "b-"+other.String())
	tokens := map[uuid.UUID]string{}
	for _, u := range []uuid.UUID{owner, reader, outsider} {
		exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Project tester','')`, u, "p2-"+u.String())
		exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, u)
		token := iam.Random()
		tokens[u] = token
		exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), u, iam.Digest(token), tenant)
	}
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, other, owner)
	for _, u := range []uuid.UUID{owner, outsider} {
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id) SELECT $1,$2,role_id,$3 FROM iam.role WHERE protected AND name='Tenant Admin'`, uuid.New(), u, tenant)
	}
	s := &iam.Service{Pool: pool}
	p := &project.Service{IAM: s}
	s.RegisterExtra = p.Register
	mux := http.NewServeMux()
	s.Register(mux)
	workspace := ""
	call := func(user uuid.UUID, method, path string, body any, status int, revision int64) map[string]any {
		t.Helper()
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(data))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: tokens[user]})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("X-Project-ID", workspace)
		r.Header.Set("If-Match", strconv.FormatInt(revision, 10))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		if w.Code == http.StatusNoContent {
			return nil
		}
		if method == http.MethodDelete && w.Code == http.StatusAccepted {
			if w.Header().Get("Location") != "/api/v1"+path+"/deletion" {
				t.Fatal("deletion status Location missing")
			}
			return nil
		}
		var result map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil {
			t.Fatal(e)
		}
		return result
	}
	body := map[string]any{"code": "cluster-a", "name": "GPU rollout", "description": "A real project"}
	created := call(owner, "POST", "/projects", body, 200, 0)
	id := created["project_id"].(string)
	path := "/projects/" + id
	exec(`UPDATE iam.session SET tenant_id=NULL WHERE user_id=$1`, owner)
	automatic := call(owner, "GET", "/auth/session", nil, 200, 0)
	if automatic["tenant_id"] != tenant.String() {
		t.Fatal("account workspace was not resolved automatically", automatic)
	}
	accountProjects := call(owner, "GET", "/projects", nil, 200, 0)
	if len(accountProjects["items"].([]any)) != 1 {
		t.Fatal("project list requires tenant selection", accountProjects)
	}
	exec(`UPDATE iam.session SET tenant_id=$2 WHERE user_id=$1`, owner, tenant)
	if created["owner_user_id"] != owner.String() || created["member_count"] != float64(1) {
		t.Fatalf("owner not established: %v", created)
	}
	call(owner, "POST", "/projects", body, 409, 0)
	call(outsider, "DELETE", "/tenants/"+tenant.String()+"/members/"+owner.String(), nil, 409, 0)
	call(outsider, "GET", path, nil, 404, 0)
	forged := map[string]any{"code": "forged", "name": "Forged", "tenant_id": other.String()}
	call(owner, "POST", "/projects", forged, 400, 0)
	list := call(outsider, "GET", "/projects", nil, 200, 0)
	if len(list["items"].([]any)) != 0 {
		t.Fatal("tenant admin implicitly gained project access")
	}
	var observer uuid.UUID
	if e := pool.QueryRow(ctx, `SELECT role_id FROM iam.role WHERE protected AND name='Observer'`).Scan(&observer); e != nil {
		t.Fatal(e)
	}
	member := call(owner, "POST", path+"/members", map[string]any{"user_id": reader, "role_id": observer}, 200, 0)
	call(reader, "GET", path, nil, 200, 0)
	call(reader, "POST", path+"/deployments", map[string]string{"code": "blocked", "name": "Blocked"}, 404, 0)
	deployment := call(owner, "POST", path+"/deployments", map[string]string{"code": "wave-a", "name": "Cluster A", "target_architecture": "HGX B200"}, 200, 0)
	dep := deployment["deployment_id"].(string)
	call(owner, "POST", "/auth/engineering-context", map[string]any{"project_id": id, "deployment_id": dep}, 200, 0)
	call(owner, "POST", "/auth/engineering-context", map[string]any{"project_id": id, "deployment_id": uuid.New()}, 404, 0)
	call(owner, "POST", "/auth/tenant/switch", map[string]any{"tenant_id": other}, 200, 0)
	active := call(owner, "GET", "/auth/engineering-context", nil, 200, 0)
	if active["project_id"] != nil || active["deployment_id"] != nil {
		t.Fatal("tenant switch retained old project context")
	}
	workspace = id
	scoped := call(owner, "GET", "/auth/engineering-context", nil, 200, 0)
	if scoped["project_id"] != id || scoped["tenant_id"] != tenant.String() || scoped["deployment_id"] != nil {
		t.Fatal("URL project did not override session context", scoped)
	}
	projectID := uuid.MustParse(id)
	for _, member := range []uuid.UUID{owner, reader, outsider} {
		if s.Allowed(ctx, member, "fabric.deploy", &tenant, &projectID, nil) {
			t.Fatal("unexpected deployment permission before granting platform role")
		}
		binding := uuid.New()
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE protected AND scope='platform' AND name='Platform Admin'`, binding, member)
		want := member == owner
		perms, err := s.ProjectPermissions(ctx, &iam.Principal{UserID: member, TenantID: &tenant}, &projectID, nil)
		if err != nil || slices.Contains(perms, "fabric.deploy") != want || s.Allowed(ctx, member, "fabric.deploy", &tenant, &projectID, nil) != want {
			t.Fatalf("project grants disagree for %v: want deployment %t, err %v", member, want, err)
		}
		exec(`DELETE FROM iam.role_binding WHERE binding_id=$1`, binding)
	}
	call(outsider, "GET", "/auth/engineering-context", nil, 403, 0)
	workspace = ""
	original := call(owner, "GET", "/auth/engineering-context", nil, 200, 0)
	if original["project_id"] != nil || original["tenant_id"] != other.String() {
		t.Fatal("project request changed shared session", original)
	}
	call(owner, "GET", path, nil, 404, 0)
	call(owner, "POST", "/auth/tenant/switch", map[string]any{"tenant_id": tenant}, 200, 0)
	before := 0
	pool.QueryRow(ctx, `SELECT count(*) FROM platform.audit_event WHERE project_id=$1`, id).Scan(&before)
	overview := call(owner, "GET", path+"/delivery-overview?deployment_id="+dep, nil, 200, 0)
	for _, raw := range overview["modules"].([]any) {
		item := raw.(map[string]any)
		if item["status"] != "UNKNOWN" || item["source_revision"] != nil {
			t.Fatal("fabricated module readiness")
		}
	}
	after := 0
	pool.QueryRow(ctx, `SELECT count(*) FROM platform.audit_event WHERE project_id=$1`, id).Scan(&after)
	if before != after {
		t.Fatal("overview mutated state")
	}
	members := call(owner, "GET", path+"/members", nil, 200, 0)
	for _, raw := range members["items"].([]any) {
		m := raw.(map[string]any)
		if m["owner"] == true {
			call(owner, "DELETE", path+"/members/"+m["member_id"].(string), nil, 409, 0)
		}
	}
	current := call(owner, "GET", path, nil, 200, 0)
	update := map[string]any{"name": "Updated", "owner_user_id": owner, "status": "active"}
	rev := int64(current["revision"].(float64))
	call(owner, "PATCH", path, update, 200, rev)
	call(owner, "PATCH", path, update, 409, rev)
	current = call(owner, "GET", path, nil, 200, 0)
	update["owner_user_id"] = outsider
	call(owner, "PATCH", path, update, 200, int64(current["revision"].(float64)))
	call(outsider, "GET", path, nil, 200, 0)
	transferred := call(outsider, "GET", path+"/members", nil, 200, 0)
	for _, raw := range transferred["items"].([]any) {
		m := raw.(map[string]any)
		if m["owner"] == true {
			if m["user_id"] != outsider.String() || m["role_name"] != "DL" {
				t.Fatal("ownership transfer did not establish DL membership")
			}
			call(owner, "DELETE", path+"/members/"+m["member_id"].(string), nil, 409, 0)
		}
	}
	call(owner, "DELETE", path+"/members/"+member["member_id"].(string), nil, 200, 0)
	call(reader, "GET", path, nil, 404, 0)
	call(owner, "POST", path+"/archive", nil, 200, 0)
	call(owner, "GET", path, nil, 200, 0)
	call(owner, "POST", path+"/deployments", map[string]string{"code": "after-archive", "name": "Must fail"}, 409, 0)
	current = call(owner, "GET", path, nil, 200, 0)
	update["owner_user_id"] = outsider
	rev = int64(current["revision"].(float64))
	restored := call(owner, "PATCH", path, update, 200, rev)
	if restored["status"] != "active" {
		t.Fatal("archive restoration failed", restored)
	}
	call(owner, "PATCH", path, update, 409, rev)
	call(owner, "POST", path+"/deployments", map[string]string{"code": "after-restore", "name": "Restored project deployment"}, 200, 0)

	call(owner, "DELETE", path, nil, 403, 0)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE protected AND name='Platform Admin'`, uuid.New(), owner)
	invited := call(owner, "POST", "/admin/users/invitations", map[string]string{
		"username": "project-new-user", "display_name": "New engineer", "email": "engineer@example.test",
	}, 200, 0)
	var newUser uuid.UUID
	if e := pool.QueryRow(ctx, `SELECT user_id FROM iam.invitation WHERE invitation_id=$1`, invited["invitation_id"]).Scan(&newUser); e != nil {
		t.Fatal(e)
	}
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,'another-workspace-user','Another workspace','')`, other)
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$1)`, other)
	call(owner, "POST", path+"/members", map[string]any{"user_id": other, "role_id": observer}, 400, 0)
	newMember := call(owner, "POST", path+"/members", map[string]any{"user_id": newUser, "role_id": observer}, 200, 0)
	_, token, _ := strings.Cut(invited["invitation_url"].(string), "#")
	call(uuid.Nil, "POST", "/auth/invitations/accept", map[string]string{"token": token, "password": "Local-integration-password"}, 200, 0)
	if !s.Allowed(ctx, newUser, "project.read", &tenant, &projectID, nil) {
		t.Fatal("activated account cannot access its authorized project")
	}
	call(owner, "DELETE", path+"/members/"+newMember["member_id"].(string), nil, 200, 0)
	otherProject := call(owner, "POST", "/projects", map[string]string{"code": "keep-project", "name": "Keep project"}, 200, 0)
	privateCI, sharedCI := uuid.New(), uuid.New()
	exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$3,'asset','Exclusive switch'),($2,$3,'asset','Shared switch')`, privateCI, sharedCI, tenant)
	exec(`INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,fact_state,planned_asset_key,provenance) VALUES($1::uuid,$3,'switch','planned',$1::text,'[{"source_system":"test","evidence_ref":"purge fixture"}]'),($2::uuid,$3,'switch','planned',$2::text,'[{"source_system":"test","evidence_ref":"purge fixture"}]')`, privateCI, sharedCI, tenant)
	exec(`INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,assignment_role,reason,valid_from,valid_to) VALUES($1,$4,$5,$7,'engineering','Fixture',now(),NULL),($2,$4,$6,$7,'engineering','Fixture',now()-interval '2 days',now()-interval '1 day'),($3,$4,$6,$8,'engineering','Fixture',now(),NULL)`, uuid.New(), uuid.New(), uuid.New(), tenant, privateCI, sharedCI, id, otherProject["project_id"])
	exec(`INSERT INTO cmdb.network_address_configuration_period
		(period_id,tenant_id,asset_id,interface_id,interface_name,purpose,addresses,valid_from,provenance)
		VALUES ($1,$3,$4,$4,'eth0','management',ARRAY['192.0.2.10/24'::inet],now(),'[]'),
		       ($2,$3,$5,$5,'eth0','management',ARRAY['192.0.2.11/24'::inet],now(),'[]')`,
		uuid.New(), uuid.New(), tenant, privateCI, sharedCI)
	exec(`INSERT INTO platform.secret_record(secret_ref,purpose,scope,owner,ciphertext,nonce,key_version)
		VALUES ($1,'fabric_ztp_ssh','project',$3,''::bytea,decode(repeat('00',12),'hex'),'test'),
		       ($2,'fabric_ztp_ssh','project',$4,''::bytea,decode(repeat('00',12),'hex'),'test')`,
		uuid.New(), uuid.New(), id, otherProject["project_id"])
	snap := call(owner, "GET", path, nil, 200, 0)
	call(owner, "DELETE", path, nil, 409, int64(snap["revision"].(float64))-1)
	call(owner, "DELETE", path, nil, 202, int64(snap["revision"].(float64)))
	if status := call(owner, "GET", path+"/deletion", nil, 200, 0); status["status"] != "pending" {
		t.Fatal("project deletion must remain pending until cleanup", status)
	}
	worker := &project.Service{IAM: s, PurgeResources: func(context.Context, uuid.UUID, uuid.UUID, project.PurgeResources) error {
		return iam.Unavailable
	}}
	if started, err := worker.RunPendingDeletion(ctx); err != nil || !started {
		t.Fatalf("project deletion worker did not process failed attempt: started=%v err=%v", started, err)
	}
	if status := call(owner, "GET", path+"/deletion", nil, 200, 0); status["status"] != "failed" {
		t.Fatal("external cleanup failure must be visible", status)
	}
	call(owner, "GET", path, nil, 200, 0)
	call(owner, "DELETE", path, nil, 202, int64(snap["revision"].(float64)))
	if started, err := (&project.Service{IAM: s}).RunPendingDeletion(ctx); err != nil || !started {
		t.Fatalf("project deletion worker did not process job: started=%v err=%v", started, err)
	}
	if status := call(owner, "GET", path+"/deletion", nil, 200, 0); status["status"] != "succeeded" {
		t.Fatal("project deletion must report completion", status)
	}
	call(owner, "GET", path, nil, 404, 0)
	call(owner, "GET", "/projects/"+otherProject["project_id"].(string), nil, 200, 0)
	var total int
	if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.ci WHERE ci_id=$1 OR ci_id=$2`, privateCI, sharedCI).Scan(&total); e != nil || total != 1 {
		t.Fatalf("exclusive CI purged, shared CI retained: count=%d err=%v", total, e)
	}
	if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.network_address_configuration_period WHERE asset_id=$1`, sharedCI).Scan(&total); e != nil || total != 1 {
		t.Fatalf("shared address history must survive deletion: count=%d err=%v", total, e)
	}
	var removed, retained int
	if e := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE owner=$1), count(*) FILTER (WHERE owner=$2)
		FROM platform.secret_record WHERE purpose='fabric_ztp_ssh' AND scope='project'`, id, otherProject["project_id"]).Scan(&removed, &retained); e != nil || removed != 0 || retained != 1 {
		t.Fatalf("only the deleted project's secret should be removed: deleted=%d retained=%d err=%v", removed, retained, e)
	}

}
