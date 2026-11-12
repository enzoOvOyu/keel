package knowledge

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
	"keel/services/api/internal/platform/storage"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestKnowledgeLifecycle(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL/MinIO/ClamAV required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	user := uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Knowledge QA','')`, user, user.String())
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT $1,$2,role_id FROM iam.role WHERE protected AND name='Platform Admin'`, uuid.New(), user)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,'test',now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token))
	store, e := storage.New(ctx, storage.Config{Endpoint: os.Getenv("S3_ENDPOINT"), Region: "us-east-1", Bucket: os.Getenv("S3_BUCKET"), AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY"), PathStyle: true})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		rows, e := pool.Query(ctx, `SELECT object_key FROM platform.knowledge_source WHERE created_by=$1`, user)
		if e != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			rows.Scan(&k)
			store.Delete(ctx, k)
		}
	}()
	identity := &iam.Service{Pool: pool}
	svc := &Service{IAM: identity, Store: func(context.Context) (storage.ObjectStore, error) { return store, nil }, Scanner: ingestion.ClamAV{Address: "127.0.0.1:3310"}}
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 30 * time.Second, Handlers: map[string]jobs.Handler{"knowledge_ingest": svc.Ingest, "knowledge_pack": svc.Build}}
	identity.RegisterExtra = svc.Register
	mux := http.NewServeMux()
	identity.Register(mux)
	go worker.Run(ctx)
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	f, e := os.Open("../../../../../packages/contracts/kickoff.json")
	if e != nil {
		t.Fatal(e)
	}
	doc, e := jsonschema.UnmarshalJSON(f)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	compiler.AddResource("https://keel.invalid/api", doc)
	check := func(name string, v any) {
		t.Helper()
		schema, e := compiler.Compile("https://keel.invalid/api#/components/schemas/" + name)
		if e != nil {
			t.Fatal(e)
		}
		if e = schema.Validate(v); e != nil {
			t.Fatal(e)
		}
	}
	call := func(method, path string, body any, key string, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1/admin/ai"+path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s %d: %s", method, path, w.Code, w.Body.String())
		}
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		return v
	}
	upload := func(title, data string, supersedes ...string) map[string]any {
		t.Helper()
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		for k, v := range map[string]string{"title": title, "publisher": "Synthetic QA", "canonical_url": "https://example.com/fixture", "document_version": "fixture-v1", "applicability": "synthetic only", "domain_tags": "[\"hardware\"]", "license_note": "Synthetic fixture, not official engineering evidence"} {
			form.WriteField(k, v)
		}
		if len(supersedes) > 0 {
			form.WriteField("supersedes_revision_id", supersedes[0])
		}
		part, _ := form.CreateFormFile("file", "fixture.md")
		part.Write([]byte(data))
		form.Close()
		r := httptest.NewRequest("POST", "http://keel.test/api/v1/admin/ai/knowledge-sources", &b)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Idempotency-Key", uuid.NewString())
		r.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		check("KickoffKnowledgeSource", v)
		return v
	}
	wait := func(path, field string, terminal ...string) map[string]any {
		t.Helper()
		for n := 0; n < 100; n++ {
			v := call("GET", path, nil, "", 200)
			for _, state := range terminal {
				if v[field] == state {
					return v
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("worker did not finish", path)
		return nil
	}
	src := upload("B300 synthetic retrieval fixture", "# Power\nSynthetic power supply redundancy example. 机柜供电，仅测试。\n# Placement\nSynthetic placement reference.\n")
	id := src["source_id"].(string)
	path := "/knowledge-sources/" + id
	call("POST", path+"/approve", map[string]any{"expected_revision": src["revision"], "reason": "premature"}, "premature", 409)
	cmd := map[string]any{"expected_revision": src["revision"], "reason": "scan fixture"}
	call("POST", path+"/ingest", cmd, "scan", 202)
	call("POST", path+"/ingest", cmd, "scan", 202)
	src = wait(path, "state", "pending_review", "extraction_failed")
	if src["state"] != "pending_review" {
		t.Fatal(src)
	}
	check("KickoffKnowledgeSource", src)
	excerpts := call("GET", path+"/chunks?limit=1&source_revision_id="+src["source_revision_id"].(string), nil, "", 200)
	check("KickoffKnowledgeChunkPage", excerpts)
	if len(excerpts["items"].([]any)) != 1 {
		t.Fatal(excerpts)
	}
	first := excerpts["items"].([]any)[0].(map[string]any)
	if first["section"] != "Power" || excerpts["has_more"] != true {
		t.Fatal("first source section lost", excerpts)
	}
	second := call("GET", path+"/chunks?limit=1&source_revision_id="+src["source_revision_id"].(string)+"&cursor="+excerpts["next_cursor"].(string), nil, "", 200)
	if second["items"].([]any)[0].(map[string]any)["section"] != "Placement" {
		t.Fatal("source order/section lost", second)
	}
	src = call("POST", path+"/approve", map[string]any{"expected_revision": src["revision"], "reason": "approve synthetic test only"}, "approve", 200)
	packBody := map[string]any{"display_name": "Synthetic pack", "source_revision_ids": []any{src["source_revision_id"]}, "canonical_schema_version": "1.0.0", "rule_revision_ids": []string{"kickoff-normalize-v1"}, "mapping_revision_ids": []string{}, "retrieval_config_revision": "fts-trgm-v1", "regression_dataset_revision": "kickoff-reference-v1"}
	pack := call("POST", "/knowledge-packs", packBody, "pack1", 202)
	packPath := "/knowledge-packs/" + pack["revision_id"].(string)
	pack = wait(packPath, "state", "passed", "failed")
	check("KickoffKnowledgePack", pack)
	if pack["state"] != "passed" {
		t.Fatal(pack)
	}
	call("POST", packPath+"/activate", map[string]any{"expected_active_revision_id": nil}, "activate", 200)
	packID := uuid.MustParse(pack["revision_id"].(string))
	hits, e := svc.Search(ctx, packID, "机柜供电", Filter{}, 5)
	if e != nil || len(hits) == 0 {
		t.Fatal("CJK retrieval", e, hits)
	}
	hits, e = svc.Search(ctx, packID, "power", Filter{Publisher: "Other vendor"}, 5)
	if e != nil || len(hits) != 0 {
		t.Fatal("publisher filter", e, hits)
	}
	call("POST", packPath+"/activate", map[string]any{"expected_active_revision_id": nil}, "stale", 409)
	if _, e = pool.Exec(ctx, `UPDATE platform.knowledge_source SET checksum='changed' WHERE source_id=$1`, id); e == nil {
		t.Fatal("source mutation allowed")
	}
	if _, e = pool.Exec(ctx, `UPDATE platform.knowledge_pack SET source_revision_ids='{}' WHERE revision_id=$1`, packID); e == nil {
		t.Fatal("pack mutation allowed")
	}
	if dir := os.Getenv("KNOWLEDGE_UI_FIXTURE"); dir != "" {
		server := &http.Server{Addr: "127.0.0.1:18082", Handler: mux}
		go server.ListenAndServe()
		defer server.Close()
		b, _ := json.Marshal(map[string]any{"token": token, "source_id": id})
		os.WriteFile(dir+"/fixture.json", b, 0600)
		for n := 0; n < 1200; n++ {
			if _, e := os.Stat(dir + "/fixture.done"); e == nil {
				break
			}
			time.Sleep(time.Second)
		}
	}
	replacement := upload("B300 revised synthetic fixture", "# Power\nSynthetic power supply redundancy revision 2.\n", src["source_revision_id"].(string))
	replacementPath := "/knowledge-sources/" + replacement["source_id"].(string)
	call("POST", replacementPath+"/ingest", map[string]any{"expected_revision": replacement["revision"], "reason": "scan revision"}, "revision-scan", 202)
	replacement = wait(replacementPath, "state", "pending_review")
	call("POST", replacementPath+"/approve", map[string]any{"expected_revision": replacement["revision"], "reason": "synthetic revision approved"}, "revision-approve", 200)
	src = call("GET", path, nil, "", 200)
	if src["state"] != "superseded" {
		t.Fatal("previous revision not superseded", src)
	}
	hits, e = svc.Search(ctx, packID, "power", Filter{}, 5)
	if e != nil || len(hits) == 0 {
		t.Fatal("pinned historical pack lost evidence", e)
	}
	call("GET", path+"/chunks?source_revision_id="+replacement["source_revision_id"].(string), nil, "", 404)
	call("POST", path+"/withdraw", map[string]any{"expected_revision": src["revision"], "reason": "fixture withdrawn"}, "withdraw", 200)
	call("GET", "/knowledge-packs/active", nil, "", 404)
	hits, e = svc.Search(ctx, packID, "power", Filter{}, 5)
	if e != nil || len(hits) != 0 {
		t.Fatal("withdrawn evidence returned", e, hits)
	}
	call("POST", packPath+"/activate", map[string]any{"expected_active_revision_id": nil}, "reactivate", 409)
	// Unknown reference families must not receive a fabricated passing regression result.
	unknown := upload("Uncovered fixture", "# Unknown\nUnknown generation.\n")
	up := "/knowledge-sources/" + unknown["source_id"].(string)
	call("POST", up+"/ingest", map[string]any{"expected_revision": unknown["revision"], "reason": "scan"}, "unknown-scan", 202)
	unknown = wait(up, "state", "pending_review")
	unknown = call("POST", up+"/approve", map[string]any{"expected_revision": unknown["revision"], "reason": "synthetic only"}, "unknown-review", 200)
	packBody["source_revision_ids"] = []any{unknown["source_revision_id"]}
	p2 := call("POST", "/knowledge-packs", packBody, "pack2", 202)
	p2 = wait("/knowledge-packs/"+p2["revision_id"].(string), "state", "passed", "failed")
	if p2["state"] != "passed" {
		t.Fatal("approved extracted content was rejected by title whitelist", p2)
	}
	coverage := p2["regression_results"].([]any)[0].(map[string]any)
	if coverage["code"] != "APPROVED_CONTENT_READY" || coverage["semantic_probe_covered"] != false {
		t.Fatal("uncovered source claimed semantic probe coverage", coverage)
	}
	fmt.Println("knowledge upload/ClamAV/review/pack/regression/activation/withdrawal verified")
}
