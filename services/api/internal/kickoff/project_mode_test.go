package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/project"
)

func TestProjectModeChoice(t *testing.T) {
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
	tenant, user, a, b, raceProject := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'mode test',$1::text)`, tenant)
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,$1::text,'mode test','')`, user)
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	for _, id := range []uuid.UUID{a, b, raceProject} {
		exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1::uuid,$2,'m'||$1::text,'mode test',$3)`, id, tenant, user)
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), id, user)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, id)
	}
	token := iam.Random()
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'mode-test',$4,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant)
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	svc := &Service{IAM: identity, Projects: projects}
	identity.RegisterExtra = func(m *http.ServeMux) { svc.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	call := func(method string, id uuid.UUID, body string, status int) c.KickoffProjectMode {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/kickoff/mode", bytes.NewBufferString(body))
		req.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		req.Header.Set("X-CSRF-Token", "mode-test")
		req.Header.Set("X-Project-ID", id.String())
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: %d %s", method, rec.Code, rec.Body.String())
		}
		var out c.KickoffProjectMode
		if status == 200 {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	if out := call("GET", a, "", 200); out.Mode != nil {
		t.Fatal("new project preselected")
	}
	first := call("PUT", a, `{"mode":"source_import"}`, 200)
	same := call("PUT", a, `{"mode":"source_import"}`, 200)
	if *first.Mode != "source_import" || !first.SelectedAt.Equal(*same.SelectedAt) || *first.SelectedBy != *same.SelectedBy {
		t.Fatal("same-mode replay changed selection")
	}
	call("PUT", a, `{"mode":"interactive_engineering"}`, 409)
	call("PUT", b, `{"mode":"interactive_engineering"}`, 200)
	call("PUT", b, `{"mode":"source_import"}`, 409)
	call("PUT", a, `{"mode":"invalid"}`, 400)
	// 绕过前端向资料上传API写入，也必须在任何文件/对象存储写入前失败。
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	_ = form.WriteField("project_id", b.String())
	file, _ := form.CreateFormFile("file", "input.csv")
	_, _ = file.Write([]byte("hostname\nserver01\n"))
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/v1/kickoff/files", &upload)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-CSRF-Token", "mode-test")
	req.Header.Set("X-Project-ID", b.String())
	req.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 409 {
		t.Fatalf("source API bypass: %d %s", rec.Code, rec.Body.String())
	}
	// 真实数据库唯一键下竞争两个模式，恰好一个获胜；同模式重放全部可继续。
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			mode := c.KickoffProjectModeValue("source_import")
			if i%2 == 1 {
				mode = "interactive_engineering"
			}
			_, e := claimProjectMode(ctx, pool, raceProject, user, mode)
			errs <- e
		}(i)
	}
	wg.Wait()
	close(errs)
	win, e := readProjectMode(ctx, pool, raceProject)
	if e != nil || win.Mode == nil {
		t.Fatal(e)
	}
	succeeded, conflicts := 0, 0
	for e := range errs {
		if e == nil {
			succeeded++
		} else {
			var fail *iam.Failure
			if !errors.As(e, &fail) || fail.Status != 409 {
				t.Fatal(e)
			}
			conflicts++
		}
	}
	if succeeded != 10 || conflicts != 10 {
		t.Fatalf("race: %d success %d conflicts", succeeded, conflicts)
	}
	if _, e := claimProjectMode(ctx, pool, a, user, "interactive_engineering"); e == nil {
		t.Fatal("source selection overwritten")
	}
	if _, e := claimProjectMode(ctx, pool, b, user, "source_import"); e == nil {
		t.Fatal("interactive selection overwritten")
	}
	call("GET", uuid.New(), "", 404)
	exec(`UPDATE project.project SET status='archived' WHERE project_id=$1`, b)
	call("PUT", b, `{"mode":"interactive_engineering"}`, 409)
}
