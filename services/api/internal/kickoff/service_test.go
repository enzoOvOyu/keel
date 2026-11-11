package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/project"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestIngestionLifecycle(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL, MinIO and ClamAV required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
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
	tenant, user, pr, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Kickoff QA',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Kickoff reviewer','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$3,'kickoff','GPU Engineering Lab',$4),($2,$3,'private','Private scope',$4)`, pr, other, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), pr, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, pr)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,project_id,expires_at) VALUES($1,$2,$3,'test',$4,$5,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant, pr)
	store, e := storage.New(ctx, storage.Config{Endpoint: os.Getenv("S3_ENDPOINT"), Region: "us-east-1", Bucket: os.Getenv("S3_BUCKET"), AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY"), PathStyle: true})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		rows, _ := pool.Query(ctx, `SELECT object_key FROM kickoff.source_document WHERE tenant_id=$1 UNION ALL SELECT a.object_key FROM kickoff.parsed_artifact a JOIN kickoff.chunk_run c USING(chunk_id) JOIN kickoff.import_job j USING(import_id) WHERE j.tenant_id=$1`, tenant)
		if rows != nil {
			defer rows.Close()
			for rows.Next() {
				var key string
				rows.Scan(&key)
				store.Delete(ctx, key)
			}
		}
	}()
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	// Synthetic model boundary: no customer data or network inference in this test.
	exec(`INSERT INTO iam.ai_policy(tenant_id,ai_processing_enabled,allowed_data_classes) VALUES($1,true,ARRAY['project_evidence','canonical_rules'])`, tenant)
	svc := &Service{SkillEnabled: true, Skill: &skill.Runner{Gateway: mappingTestGateway{}}, IAM: identity, Projects: projects, Store: func(context.Context) (storage.ObjectStore, error) { return store, nil }, Scanner: ingestion.ClamAV{Address: "127.0.0.1:3310"}}
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 30 * time.Second}
	worker.Handlers = map[string]jobs.Handler{"import": svc.HandleImport}
	svc.Worker = worker
	identity.RegisterExtra = func(m *http.ServeMux) { projects.Register(m); svc.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	go worker.Run(ctx)
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	f, e := os.Open("../../../../packages/contracts/kickoff.json")
	if e != nil {
		t.Fatal(e)
	}
	doc, e := jsonschema.UnmarshalJSON(f)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	if e = compiler.AddResource("https://keel.invalid/api", doc); e != nil {
		t.Fatal(e)
	}
	check := func(name string, v any) {
		t.Helper()
		schema, e := compiler.Compile("https://keel.invalid/api#/components/schemas/" + name)
		if e != nil {
			t.Fatal(e)
		}
		if e = schema.Validate(v); e != nil {
			t.Fatalf("%s %v", name, e)
		}
	}
	call := func(method, path string, body any, key string, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d %s", method, path, w.Code, status, w.Body.String())
		}
		var v map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	upload := func(name, data, key string) string {
		t.Helper()
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		form.WriteField("project_id", pr.String())
		part, _ := form.CreateFormFile("file", name)
		part.Write([]byte(data))
		form.Close()
		r := httptest.NewRequest("POST", "http://keel.test/api/v1/kickoff/files", &b)
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 201 {
			t.Fatalf("upload %d %s", w.Code, w.Body.String())
		}
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		check("KickoffSourceFile", v)
		return v["source_document_id"].(string)
	}
	csv := "Device label,机柜,SN\ncompute-01,R01,00123\ncompute-02,R01,00124\n"
	file := upload("rack-inventory.csv", csv, "file1")
	if upload("rack-inventory.csv", csv, "file1") != file {
		t.Fatal("upload replay duplicated")
	}
	body := map[string]any{"project_id": pr, "display_name": "GPU rack inventory", "mode": "initial", "source_document_ids": []string{file}}
	job := call("POST", "/kickoff/imports", body, "create1", 201)
	check("KickoffImport", job)
	id := job["import_id"].(string)
	if call("POST", "/kickoff/imports", body, "create1", 201)["import_id"] != id {
		t.Fatal("import replay duplicated")
	}
	call("GET", "/kickoff/imports?project_id="+other.String(), nil, "", 403)
	if call("POST", "/kickoff/imports", body, "same-files-new-key", 201)["import_id"] != id {
		t.Fatal("checksum dedup failed")
	}
	check("KickoffReviewGroupPage", call("GET", "/kickoff/review-queues?project_id="+pr.String(), nil, "", 200))
	start := map[string]any{"expected_revision": job["revision"]}
	job = call("POST", "/kickoff/imports/"+id+"/start", start, "start1", 202)
	call("POST", "/kickoff/imports/"+id+"/start", start, "start-stale", 409)
	wait := func() map[string]any {
		t.Helper()
		for n := 0; n < 80; n++ {
			v := call("GET", "/kickoff/imports/"+id, nil, "", 200)
			check("KickoffImport", v)
			if v["state"] == "awaiting_review" {
				return v
			}
			if v["state"] == "failed" {
				t.Fatalf("processing failed: %+v", v)
			}
			time.Sleep(250 * time.Millisecond)
		}
		var state, errcode string
		pool.QueryRow(ctx, `SELECT status,coalesce(error_code,'') FROM kickoff.job ORDER BY created_at DESC LIMIT 1`).Scan(&state, &errcode)
		t.Fatalf("worker timeout: %s %s", state, errcode)
		return nil
	}
	job = wait()
	sections := call("GET", "/kickoff/imports/"+id+"/sections", nil, "", 200)
	check("KickoffSectionPage", sections)
	section := sections["items"].([]any)[0].(map[string]any)
	if section["mapping_suggestion"] == nil {
		t.Fatal("object-backed semantic mapping missing")
	}
	check("KickoffMappingSuggestion", section["mapping_suggestion"])
	var artifacts int
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.parsed_artifact a JOIN kickoff.chunk_run c USING(chunk_id) WHERE c.import_id=$1`, id).Scan(&artifacts); e != nil || artifacts == 0 {
		t.Fatal("parsed source artifact missing", e)
	}
	result := call("GET", "/kickoff/imports/"+id+"/candidates?review_state=needs_input", nil, "", 200)
	check("KickoffCandidatePage", result)
	if len(result["items"].([]any)) != 2 {
		t.Fatal("unmapped fields not surfaced")
	}
	chunks := call("GET", "/kickoff/imports/"+id+"/chunks", nil, "", 200)
	check("KickoffChunkPage", chunks)
	c := result["items"].([]any)[0].(map[string]any)
	content := c["content"].(map[string]any)
	ref := content["field_evidence"].([]any)[0].(map[string]any)["project_evidence_ref"].(string)
	check("KickoffEvidence", call("GET", "/kickoff/evidence/"+ref, nil, "", 200))
	mapping := call("POST", "/kickoff/mapping-profiles", map[string]any{"project_id": pr, "display_name": "Rack inventory columns", "intent": "asset_inventory", "fields": []any{map[string]any{"source_column": "Device label", "target_field_path": "display_name", "normalizer": "trim"}}}, "map1", 201)
	check("KickoffMappingProfile", mapping)
	mapped := map[string]any{"expected_revision": job["revision"], "mapping_revision_ids": []any{mapping["mapping_revision_id"]}}
	call("POST", "/kickoff/imports/"+id+"/mapping", mapped, "apply1", 202)
	job = wait()
	if job["counts"].(map[string]any)["unresolved"] != float64(0) {
		t.Fatal("mapping did not normalize")
	}
	call("POST", "/kickoff/imports/"+id+"/mapping", map[string]any{"expected_revision": job["revision"], "mapping_revision_ids": []any{mapping["mapping_revision_id"]}}, "unchanged", 409)
	var current, history int
	pool.QueryRow(ctx, `SELECT count(*) FILTER(WHERE review_state<>'superseded'),count(*) FROM kickoff.candidate WHERE import_id=$1`, id).Scan(&current, &history)
	if current != 2 || history != 4 {
		t.Fatalf("candidate generations %d/%d", current, history)
	}

	// Reprocess is explicit, cancellable and resumable without duplicating the source.
	original := id
	body["reprocess_of_import_id"] = original
	job = call("POST", "/kickoff/imports", body, "explicit-reprocess", 201)
	id = job["import_id"].(string)
	if id == original {
		t.Fatal("explicit reprocess reused old run")
	}
	job = call("POST", "/kickoff/imports/"+id+"/start", map[string]any{"expected_revision": job["revision"]}, "start-reprocess", 202)
	job = call("POST", "/kickoff/imports/"+id+"/cancel", map[string]any{"expected_revision": job["revision"]}, "cancel-reprocess", 202)
	if job["state"] != "cancelled" {
		t.Fatal("cancel not persisted")
	}
	call("POST", "/kickoff/imports/"+id+"/retry", map[string]any{"expected_revision": job["revision"]}, "retry-reprocess", 202)
	job = wait()
	if job["counts"].(map[string]any)["processed"] != float64(2) {
		t.Fatal("resume lost or duplicated records")
	}
	var stages int
	pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.stage_run WHERE import_id=$1 AND state='succeeded'`, id).Scan(&stages)
	if stages < 1 {
		t.Fatal("stage history missing")
	}
	id = original
	var large strings.Builder
	large.WriteString("设备名称,SN\n")
	for n := 0; n < 2001; n++ {
		fmt.Fprintf(&large, "node-%04d,SN-%04d\n", n, n)
	}
	largeFile := upload("chunked.csv", large.String(), "large-source")
	largeJob := call("POST", "/kickoff/imports", map[string]any{"project_id": pr, "mode": "initial", "display_name": "Checkpoint resume", "source_document_ids": []string{largeFile}}, "large-import", 201)
	id = largeJob["import_id"].(string)
	call("POST", "/kickoff/imports/"+id+"/start", map[string]any{"expected_revision": largeJob["revision"]}, "large-start", 202)
	largeJob = wait()
	if largeJob["counts"].(map[string]any)["processed"] != float64(2001) {
		t.Fatal("yield/resume lost or duplicated records")
	}
	var chunkCount int
	pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.chunk_run WHERE import_id=$1`, id).Scan(&chunkCount)
	if chunkCount != 11 {
		t.Fatalf("unexpected checkpoint chunks: %d", chunkCount)
	}
	id = original

	virus := upload("quarantine.csv", `X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`, "scanner-test")
	infected := call("POST", "/kickoff/imports", map[string]any{"project_id": pr, "mode": "initial", "display_name": "Scanner verification", "source_document_ids": []string{virus}}, "infected-create", 201)
	infectedID := infected["import_id"].(string)
	call("POST", "/kickoff/imports/"+infectedID+"/start", map[string]any{"expected_revision": infected["revision"]}, "infected-start", 202)
	for n := 0; n < 80; n++ {
		infected = call("GET", "/kickoff/imports/"+infectedID, nil, "", 200)
		if infected["state"] == "failed" {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if infected["state"] != "failed" || infected["counts"].(map[string]any)["processed"] != float64(0) {
		t.Fatal("scan did not gate parsing")
	}
	fileResult := call("GET", "/kickoff/files/"+virus, nil, "", 200)
	if fileResult["scan_state"] != "quarantined" || fileResult["failure"].(map[string]any)["code"] != "FILE_QUARANTINED" {
		t.Fatalf("scanner result incorrect: %v", fileResult)
	}

	if fixture := os.Getenv("KICKOFF_UI_FIXTURE"); fixture != "" {
		listener, e := net.Listen("tcp", "127.0.0.1:18082")
		if e != nil {
			t.Fatal(e)
		}
		server := &http.Server{Handler: mux}
		go server.Serve(listener)
		defer server.Close()
		b, _ := json.Marshal(map[string]any{"token": token, "csrf": "test", "project": pr, "database": os.Getenv("KEEL_TEST_DATABASE"), "import_id": id})
		if e = os.WriteFile(fixture, b, 0600); e != nil {
			t.Fatal(e)
		}
		t.Log("Browser fixture ready")
		for n := 0; n < 1800; n++ {
			if _, e := os.Stat(fixture + ".done"); e == nil {
				return
			}
			time.Sleep(time.Second)
		}
		t.Fatal("browser fixture timeout")
	}
}

// This fake replaces only the provider, not parser/storage/worker/domain services.
type mappingTestGateway struct{}

func (mappingTestGateway) GenerateStructured(_ context.Context, req skill.Request) (skill.Response, error) {
	var input struct {
		Evidence []struct {
			Ref  uuid.UUID `json:"project_evidence_ref"`
			Text string    `json:"text"`
		} `json:"evidence"`
	}
	if e := json.Unmarshal(req.Context, &input); e != nil {
		return skill.Response{}, e
	}
	var ref uuid.UUID
	for _, ev := range input.Evidence {
		var value struct {
			Column string `json:"source_column"`
		}
		json.Unmarshal([]byte(ev.Text), &value)
		if value.Column == "Device label" {
			ref = ev.Ref
			break
		}
	}
	if ref == uuid.Nil {
		return skill.Response{}, skill.ErrInvalid
	}
	attrs := map[string]any{"source_column": "Device label", "target_field_path": "display_name", "normalizer": "trim", "intent": "asset_inventory"}
	evidence := []any{}
	for field := range attrs {
		evidence = append(evidence, map[string]any{"field_path": field, "source_kind": "project_file", "project_evidence_ref": ref})
	}
	return skill.Response{JSON: marsh(map[string]any{"candidates": []any{map[string]any{"entity_type": "field_mapping", "attributes": attrs, "field_evidence": evidence, "unresolved_fields": []string{}, "warnings": []string{}}}, "warnings": []string{}})}, nil
}
