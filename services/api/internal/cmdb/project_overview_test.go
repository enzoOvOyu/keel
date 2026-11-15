package cmdb

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestProjectOverviewScopeAndCounts(t *testing.T) {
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
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenant, user, other, pr, foreign := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'overview test',$1::text)`, tenant)
	for _, id := range []uuid.UUID{user, other} {
		exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,$1::text,'overview viewer','')`, id)
		exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1::uuid,$2)`, tenant, id)
	}
	for _, v := range []struct{ p, u uuid.UUID }{{pr, user}, {foreign, other}} {
		exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1::uuid,$2,'overview-'||left($1::text,8),'overview project',$3)`, v.p, tenant, v.u)
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1::uuid,$2,$3,$3)`, uuid.New(), v.p, v.u)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), v.u, tenant, v.p)
	}
	token := iam.Random()
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,expires_at) VALUES($1::uuid,$2,$3,'test',now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token))
	identity := &iam.Service{Pool: pool}
	svc := &Service{IAM: identity, Projects: &project.Service{IAM: identity}}
	identity.RegisterExtra = func(m *http.ServeMux) { svc.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	call := func(p uuid.UUID, query string, status int) contract.CmdbProjectOverview {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/v1/cmdb/overview"+query, nil)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", p.String())
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", query, w.Code, w.Body.String())
		}
		var result contract.CmdbProjectOverview
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	empty := call(pr, "?project_id="+pr.String(), 200)
	if empty.TotalAssets != 0 || len(empty.TypeCounts) != 0 {
		t.Fatal(empty)
	}
	create := func(project uuid.UUID, kind, state string) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1::uuid,$2,'asset',$1::text)`, id, tenant)
		exec(`INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,fact_state,planned_asset_key,provenance) VALUES($1::uuid,$2,$3,$4,$1::text,'[{"source_system":"test","evidence_ref":"isolated fixture"}]')`, id, tenant, kind, state)
		exec(`INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,valid_from) VALUES($1::uuid,$2,$3,$4,now()-interval '1 hour')`, uuid.New(), tenant, id, project)
		return id
	}
	var server uuid.UUID
	for kind, n := range map[string]int{"server": 3, "switch": 2, "rack": 1, "cable": 9} {
		for i := 0; i < n; i++ {
			state := "planned"
			if kind == "server" && i == 0 {
				state = "observed"
			}
			id := create(pr, kind, state)
			if kind == "server" {
				server = id
			}
		}
	}
	for i := 0; i < 4; i++ {
		create(foreign, "server", "verified")
	}
	result := call(pr, "?project_id="+pr.String(), 200)
	if result.TotalAssets != 15 || result.EquipmentAssets != 6 || result.CableAssets != 9 || result.PhysicalGpuCount != 0 || result.Coverage.ModelEligible != 6 || result.Coverage.LocationEligible != 5 {
		t.Fatal(result)
	}
	serverHTTP := httptest.NewServer(mux)
	defer serverHTTP.Close()
	client, err := contract.NewClientWithResponses(serverHTTP.URL+"/api/v1", contract.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", pr.String())
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.CmdbProjectOverviewWithResponse(ctx, &contract.CmdbProjectOverviewParams{ProjectId: pr})
	if err != nil || response.JSON200 == nil || response.JSON200.TotalAssets != 15 {
		t.Fatal("generated Go client response", response, err)
	}
	sum := 0
	for _, v := range result.TypeCounts {
		sum += v.Count
	}
	if sum != result.TotalAssets {
		t.Fatal("type total differs", result)
	}
	sum = 0
	for _, v := range result.FactCounts {
		sum += v.Count
	}
	if sum != result.TotalAssets {
		t.Fatal("fact total differs", result)
	}
	call(pr, "", 400)
	call(pr, "?project_id="+foreign.String(), 403)
	call(pr, "?project_id="+pr.String()+"&deployment_id="+uuid.NewString(), 403)
	// Serial registration remains independent of observation/verification status.
	manufacturer := uuid.New()
	exec(`INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES($1::uuid,$1::text,$1::text)`, manufacturer)
	for _, sn := range []string{"SN-1"} {
		exec(`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method,manufacturer_id) VALUES($1::uuid,$2,$3,'fixture','one','server','serial_number',$4,$4,now()-interval '1 hour',now(),now(),NULL,'test','candidate','manual',$5)`, uuid.New(), tenant, server, sn, manufacturer)
	}
	result = call(pr, "?project_id="+pr.String(), 200)
	if result.Coverage.SerialRecorded != 1 {
		t.Fatal(result.Coverage)
	}
}
