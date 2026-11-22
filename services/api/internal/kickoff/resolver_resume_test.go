package kickoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	"os"
	"testing"
)

type resumeLookup struct {
	fail bool
	seen map[string]int
}

func (a *resumeLookup) LookupImports(_ context.Context, _ iam.Principal, _ uuid.UUID, _ *uuid.UUID, in []ports.ImportLookup) ([]ports.ImportMatch, error) {
	if a.fail {
		a.fail = false
		return nil, errors.New("temporary lookup failure")
	}
	for _, v := range in {
		a.seen[v.ItemID]++
	}
	return nil, nil
}
func (*resumeLookup) ApplyImport(context.Context, pgx.Tx, iam.Principal, ports.ImportEvidence, ports.ImportChange) (ports.ImportResult, error) {
	return ports.ImportResult{}, errors.New("resolution must not write CMDB")
}

func TestResolveImportResumesCommittedBatches(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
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
	tenant, user, project, id, source, chunk := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'resume test',$1::text)`, tenant)
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,$1::text,'resume test','')`, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1::uuid,$2,'resume','resume test',$3)`, project, tenant, user)
	exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key) VALUES($1::uuid,$2,$3,$4,'resume.csv','text/csv',1,'test',$1::text)`, source, tenant, project, user)
	exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,versions) VALUES($1::uuid,$2,$3,$4,'resume','initial','{}')`, id, tenant, project, user)
	exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1::uuid,$2,$3,'normalize','succeeded','1',0,401)`, chunk, id, source)
	batch := &pgx.Batch{}
	for i := 0; i < 401; i++ {
		batch.Queue(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,issue_type,content) VALUES($1::uuid,$2,$3,$4,'suggested','normalized',$5)`, uuid.New(), id, source, chunk, marsh(map[string]any{"entity_type": "device", "attributes": map[string]any{"display_name": fmt.Sprintf("node-%d", i), "asset_type": "server"}}))
	}
	result := pool.SendBatch(ctx, batch)
	if e = result.Close(); e != nil {
		t.Fatal(e)
	}
	j := jobs.Job{ID: uuid.New(), Token: uuid.New(), TenantID: tenant, ProjectID: project}
	exec(`INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,status,lease_token,lease_until,checkpoint) VALUES($1::uuid,$2,$3,'import',$1::text,'{}','running',$4,now()+interval '10 minutes',$5)`, j.ID, tenant, project, j.Token, marsh(map[string]any{"file_id": source, "rows_processed": 8180}))
	adapter := &resumeLookup{seen: map[string]int{}}
	svc := &Service{IAM: &iam.Service{Pool: pool}, CMDB: adapter}
	reload := func() string {
		t.Helper()
		if e := pool.QueryRow(ctx, `SELECT checkpoint FROM kickoff.job WHERE job_id=$1`, j.ID).Scan(&j.Checkpoint); e != nil {
			t.Fatal(e)
		}
		return string(j.Checkpoint)
	}
	resolved := func() int {
		t.Helper()
		var n int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.candidate WHERE import_id=$1 AND issue_type='EVIDENCE_REQUIRED'`, id).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	reload()
	if e = svc.resolveImport(ctx, j, id, false); !errors.Is(e, jobs.ErrYield) {
		t.Fatalf("first batch: %v", e)
	}
	if n := resolved(); n != 200 {
		t.Fatalf("resolved %d want 200", n)
	}
	before := reload()
	adapter.fail = true
	if e = svc.resolveImport(ctx, j, id, false); e == nil {
		t.Fatal("expected lookup failure")
	}
	if after := reload(); after != before || resolved() != 200 {
		t.Fatal("failed batch advanced progress")
	}
	if e = svc.resolveImport(ctx, j, id, false); !errors.Is(e, jobs.ErrYield) {
		t.Fatalf("retry: %v", e)
	}
	reload()
	if e = svc.resolveImport(ctx, j, id, false); e != nil {
		t.Fatalf("last batch: %v", e)
	}
	if resolved() != 401 || len(adapter.seen) != 401 {
		t.Fatal("candidate loss or incomplete batch")
	}
	for candidate, n := range adapter.seen {
		if n != 1 {
			t.Fatalf("reprocessed committed candidate %s: %d", candidate, n)
		}
	}
	reload()
	if e = svc.resolveImport(ctx, j, id, false); e != nil {
		t.Fatal(e)
	}
	var saved struct {
		FileID     uuid.UUID          `json:"file_id"`
		Resolution resolutionProgress `json:"resolution"`
	}
	if e = json.Unmarshal(j.Checkpoint, &saved); e != nil {
		t.Fatal(e)
	}
	if saved.FileID != source || !saved.Resolution.Complete {
		t.Fatal("file checkpoint lost or incomplete")
	}
	exec(`UPDATE kickoff.import_job SET normalization_generation=normalization_generation+1 WHERE import_id=$1`, id)
	if e = svc.resolveImport(ctx, j, id, false); !errors.Is(e, jobs.ErrYield) {
		t.Fatalf("new generation reused old completion: %v", e)
	}
}
