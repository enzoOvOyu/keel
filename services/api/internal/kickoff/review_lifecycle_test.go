package kickoff

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/project"
)

type lifecycleWriter struct{ calls int }

func (a *lifecycleWriter) LookupImports(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, []ports.ImportLookup) ([]ports.ImportMatch, error) {
	return nil, nil
}
func (a *lifecycleWriter) ApplyImport(context.Context, pgx.Tx, iam.Principal, ports.ImportEvidence, ports.ImportChange) (ports.ImportResult, error) {
	a.calls++
	return ports.ImportResult{CIID: uuid.New(), Revision: 1}, nil
}
func (a *lifecycleWriter) CaptureImportBaseline(context.Context, pgx.Tx, iam.Principal, uuid.UUID, *uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}
func TestReviewTaskLifecycle(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip()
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
	tenant, user, pr := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'audit',$1::text)`, tenant)
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,$1::text,'audit','')`, user)
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1::uuid,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1::uuid,$2,'audit','audit',$3)`, pr, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1::uuid,$2,$3,$3)`, uuid.New(), pr, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, pr)
	identity := &iam.Service{Pool: pool}
	writer := &lifecycleWriter{}
	svc := &Service{IAM: identity, Projects: &project.Service{IAM: identity}, CMDB: writer}
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &iam.Principal{UserID: user, TenantID: &tenant}), "POST", "http://keel.internal/audit", nil)
	token := iam.Random()
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,project_id,expires_at) VALUES($1,$2,$3,'test',$4,$5,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant, pr)
	identity.RegisterExtra = func(m *http.ServeMux) { svc.Projects.Register(m); svc.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	t.Run("isolated commit failure preserves source region", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		write := func(query string, args ...any) {
			t.Helper()
			if _, err := tx.Exec(ctx, query, args...); err != nil {
				t.Fatal(err)
			}
		}
		id, source, section, chunk, rejected := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
		write(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state)
 VALUES($1::uuid,$2,$3,$4,'audit.csv','text/csv',1,'audit',$1::text,'scan_passed')`, source, tenant, pr, user)
		write(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions)
 VALUES($1,$2,$3,$4,'audit','initial','committing','{}')`, id, tenant, pr, user)
		write(`INSERT INTO kickoff.section(section_id,import_id,source_document_id,name,headers) VALUES($1,$2,$3,'Inventory','[]')`, section, id, source)
		write(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count,commit_state)
 VALUES($1,$2,$3,$4,'commit','succeeded','commit:origin:device',12,2,'queued')`, chunk, id, source, section)
		write(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type)
 VALUES($1,$2,$3,$4,'accepted','{}','ready_to_create')`, rejected, id, source, chunk)
		if err := splitCommitFailures(ctx, tx, jobs.Job{ID: uuid.New()}, chunk, []uuid.UUID{rejected}, 1, "SERIAL_IDENTITY_CONFLICT", "conflict"); err != nil {
			t.Fatal(err)
		}
		var originalCount int
		var keptCoordinates bool
		err = tx.QueryRow(ctx, `SELECT origin.row_count,failed.section_id=origin.section_id AND failed.row_start=origin.row_start
 AND failed.commit_failure->>'code'='SERIAL_IDENTITY_CONFLICT' AND failed.normalization_revision<>origin.normalization_revision
 FROM kickoff.candidate c JOIN kickoff.chunk_run failed USING(chunk_id)
 JOIN kickoff.chunk_run origin ON origin.chunk_id=$2 WHERE c.candidate_id=$1`, rejected, chunk).Scan(&originalCount, &keptCoordinates)
		if err != nil || originalCount != 1 || !keptCoordinates {
			t.Fatalf("invalid split source grouping: count=%d coordinates=%v err=%v", originalCount, keptCoordinates, err)
		}
	})
	call := func(task uuid.UUID, action string, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest("POST", "http://keel.test/api/v1/kickoff/review-tasks/"+task.String()+"/run", bytes.NewReader(marsh(map[string]any{"action": action, "reason": "lifecycle regression"})))
		req.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		req.Header.Set("X-CSRF-Token", "test")
		req.Header.Set("X-Project-ID", pr.String())
		req.Header.Set("Idempotency-Key", uuid.NewString())
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: HTTP %d: %s", action, w.Code, w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, mode := range []string{"scope", "failure", "worker_cancelled", "cancel", "mapping"} {
		t.Run(mode, func(t *testing.T) {
			stop := mode == "failure" || mode == "worker_cancelled" || mode == "cancel"
			committedBase := 0
			id, source, chunk, task, oldjob := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
			exec(`INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state) VALUES($1::uuid,$2,$3,$4,'audit.csv','text/csv',1,'audit',$1::text,'scan_passed')`, source, tenant, pr, user)
			exec(`INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,created_by,display_name,mode,state,versions) VALUES($1::uuid,$2,$3,$4,'audit','initial','awaiting_review','{}')`, id, tenant, pr, user)
			exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1::uuid,$2,$3,'commit','succeeded','audit',0,2)`, chunk, id, source)
			ids := []uuid.UUID{uuid.New(), uuid.New()}
			if mode == "failure" {
				ids = append(ids, uuid.New())
			}
			partialChunk := uuid.New()
			for i, cid := range ids {
				candidateChunk := chunk
				if i == 2 {
					candidateChunk = partialChunk
					exec(`INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,stage,state,normalization_revision,row_start,row_count) VALUES($1,$2,$3,'commit','succeeded','audit',2,1)`, partialChunk, id, source)
				}
				evidence, decision := uuid.New(), uuid.New()
				content := map[string]any{"entity_type": "device", "attributes": map[string]any{"display_name": cid.String(), "asset_type": "server"}, "field_evidence": []any{map[string]any{"project_evidence_ref": evidence.String()}}}
				exec(`INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,normalization_rule_revision) VALUES($1::uuid,$2,$3,'{}','audit')`, evidence, id, source)
				exec(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,change_kind,content,issue_type,planning_key) VALUES($1::uuid,$2,$3,$4,'accepted','create',$5,'ready_to_create',$1::text)`, cid, id, source, candidateChunk, marsh(content))
				exec(`INSERT INTO kickoff.review_decision(decision_id,import_id,candidate_id,candidate_revision,actor_id,action,reason,evidence_refs,snapshot) VALUES($1::uuid,$2,$3,1,$4,'accept','audit',$5,'{}')`, decision, id, cid, user, []uuid.UUID{evidence})
				exec(`UPDATE kickoff.candidate SET decision_id=$2 WHERE candidate_id=$1`, cid, decision)
			}
			exec(`INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,status) VALUES($1::uuid,$2,$3,'import',$1::text,'{}','succeeded')`, oldjob, tenant, pr)
			exec(`UPDATE kickoff.import_job SET worker_job_id=$2 WHERE import_id=$1`, id, oldjob)
			exec(`INSERT INTO kickoff.review_task(task_id,import_id,actor_id,worker_job_id,state,action,total,prepared,processed,accepted,ready) VALUES($1::uuid,$2,$3,$4,'frozen','accept',1,1,1,1,1)`, task, id, user, oldjob)
			exec(`INSERT INTO kickoff.review_task_item(task_id,candidate_id,candidate_revision,state,snapshot) VALUES($1::uuid,$2,1,'done',jsonb_build_object('candidate_id',$2::uuid,'test','frozen'))`, task, ids[0])
			if mode == "failure" {
				exec(`INSERT INTO kickoff.review_task_item(task_id,candidate_id,candidate_revision,state,snapshot) VALUES($1,$2,1,'done','{}')`, task, ids[2])
				exec(`UPDATE kickoff.review_task SET total=2,prepared=2,processed=2,accepted=2,ready=2 WHERE task_id=$1`, task)
			}
			if mode == "mapping" {
				profile, mapping := uuid.New(), uuid.New()
				exec(`INSERT INTO kickoff.mapping_profile(profile_id,tenant_id,project_id,display_name,created_by) VALUES($1,$2,$3,'audit',$4)`, profile, tenant, pr, user)
				exec(`INSERT INTO kickoff.mapping_revision(mapping_revision_id,profile_id,revision,intent,fields) VALUES($1,$2,1,'asset_inventory','{}')`, mapping, profile)
				tx, e := pool.Begin(ctx)
				if e != nil {
					t.Fatal(e)
				}
				_, e = svc.applyMappingTx(r, tx, id, pr, nil, c.KickoffApplyMapping{ExpectedRevision: 1, MappingRevisionIds: []uuid.UUID{mapping}})
				if e != nil {
					tx.Rollback(ctx)
					t.Fatal(e)
				}
				if e = tx.Commit(ctx); e != nil {
					t.Fatal(e)
				}
				var state, cs string
				var rev int64
				var snapshot map[string]any
				if e = pool.QueryRow(ctx, `SELECT t.state,c.review_state,c.revision,i.snapshot FROM kickoff.review_task t JOIN kickoff.review_task_item i USING(task_id) JOIN kickoff.candidate c USING(candidate_id) WHERE t.task_id=$1`, task).Scan(&state, &cs, &rev, &snapshot); e != nil {
					t.Fatal(e)
				}
				if state != "cancelled" || cs != "superseded" || rev != 2 || snapshot["test"] != "frozen" || snapshot["candidate_id"] != ids[0].String() {
					t.Fatalf("mapping did not invalidate batch preserving snapshot: %s %s %d %v", state, cs, rev, snapshot)
				}
				// 已作废批次的执行者退出，不再解析候选或写入事实。
				j := jobs.Job{ID: oldjob, TenantID: tenant, ProjectID: pr, Token: uuid.New(), Payload: marsh(map[string]any{"import_id": id, "task_id": task, "actor_id": user})}
				exec(`UPDATE kickoff.job SET status='running',lease_token=$2,lease_until=now()+interval '5 minutes' WHERE job_id=$1`, oldjob, j.Token)
				before := writer.calls
				done, err := svc.reviewTaskBatch(ctx, j)
				if err != nil || !done || writer.calls != before {
					t.Fatalf("superseded task did not exit: %v %v", done, err)
				}
				return
			}
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			_, e = svc.queueTaskCommit(r, tx, task, id, pr, nil)
			if e != nil {
				tx.Rollback(ctx)
				t.Fatal(e)
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			var j jobs.Job
			j.TenantID = tenant
			j.ProjectID = pr
			if e = pool.QueryRow(ctx, `SELECT worker_job_id FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&j.ID); e != nil {
				t.Fatal(e)
			}
			assertCommitQueue := func(queued bool) {
				t.Helper()
				var visible map[string]any
				err := pool.QueryRow(ctx, `SELECT `+reviewTaskBaseJSON+` FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.task_id=$1`, task).Scan(&visible)
				if err != nil || visible["state"] != "committing" || visible["worker_queued"] != queued {
					t.Fatalf("queue state: want %v, got %v (%v)", queued, visible, err)
				}
			}
			if mode == "scope" {
				assertCommitQueue(true)
			}
			if stop {
				if mode == "failure" {
					j.Token = uuid.New()
					exec(`UPDATE kickoff.job SET status='running',lease_token=$2,lease_until=now()+interval '5 minutes' WHERE job_id=$1`, j.ID, j.Token)
					if e = pool.QueryRow(ctx, `SELECT payload FROM kickoff.job WHERE job_id=$1`, j.ID).Scan(&j.Payload); e != nil {
						t.Fatal(e)
					}
					var payload commitPayload
					if e = json.Unmarshal(j.Payload, &payload); e != nil {
						t.Fatal(e)
					}
					if e = svc.commitChunk(ctx, j, payload, partialChunk); e != nil {
						t.Fatal(e)
					}
					committedBase = 1
				}
				stoppedState := "failed"
				if mode == "worker_cancelled" {
					stoppedState = "cancelled"
				}
				exec(`UPDATE kickoff.job SET status=$2 WHERE job_id=$1`, j.ID, stoppedState)
				var stored string
				var visible map[string]any
				if e = pool.QueryRow(ctx, `SELECT state FROM kickoff.review_task WHERE task_id=$1`, task).Scan(&stored); e != nil {
					t.Fatal(e)
				}
				if e = pool.QueryRow(ctx, reviewTaskByIDSQL, task).Scan(&visible); e != nil {
					t.Fatal(e)
				}
				if stored != "committing" || visible["state"] != "frozen" {
					t.Fatalf("stopped task not recoverable: %s %v", stored, visible)
				}
				tx, e := pool.Begin(ctx)
				if e != nil {
					t.Fatal(e)
				}
				busy := svc.reviewIdle(r, tx, id)
				tx.Rollback(ctx)
				if busy == nil {
					t.Fatal("recoverable batch must retain exclusive ownership")
				}
				if mode == "cancel" {
					out := call(task, "cancel", 202)
					if out["state"] != "cancelled" {
						t.Fatal(out)
					}
					return
				}
				oldID := j.ID
				out := call(task, "commit", 202)
				if out["state"] != "committing" {
					t.Fatalf("retry: %v", out)
				}
				if e = pool.QueryRow(ctx, `SELECT worker_job_id FROM kickoff.review_task WHERE task_id=$1`, task).Scan(&j.ID); e != nil {
					t.Fatal(e)
				}
				if j.ID == oldID {
					t.Fatal("retry did not queue a new executor")
				}
			}
			j.Token = uuid.New()
			exec(`UPDATE kickoff.job SET status='running',lease_token=$2,lease_until=now()+interval '5 minutes' WHERE job_id=$1`, j.ID, j.Token)
			if mode == "scope" {
				assertCommitQueue(false)
			}
			if e = pool.QueryRow(ctx, `SELECT payload FROM kickoff.job WHERE job_id=$1`, j.ID).Scan(&j.Payload); e != nil {
				t.Fatal(e)
			}
			var payload commitPayload
			if e = json.Unmarshal(j.Payload, &payload); e != nil {
				t.Fatal(e)
			}
			var selected uuid.UUID
			if e = pool.QueryRow(ctx, `SELECT chunk_id FROM kickoff.chunk_run WHERE import_id=$1 AND commit_state='queued'`, id).Scan(&selected); e != nil {
				t.Fatal(e)
			}
			if selected == chunk {
				t.Fatal("mixed source chunk was not split")
			}
			before := writer.calls
			if e = svc.commitChunk(ctx, j, payload, selected); e != nil {
				t.Fatal(e)
			}
			if writer.calls-before != 1 {
				t.Fatalf("selected one but writer called %d times", writer.calls-before)
			}
			var n int
			if e = pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.candidate WHERE import_id=$1 AND committed_at IS NOT NULL`, id).Scan(&n); e != nil {
				t.Fatal(e)
			}
			if n != committedBase+1 {
				t.Fatalf("committed %d, want %d", n, committedBase+1)
			}
			var remaining bool
			if e = pool.QueryRow(ctx, `SELECT c.committed_at IS NULL AND c.chunk_id=$2 AND k.commit_state='pending' FROM kickoff.candidate c JOIN kickoff.chunk_run k USING(chunk_id) WHERE c.candidate_id=$1`, ids[1], chunk).Scan(&remaining); e != nil {
				t.Fatal(e)
			}
			if !remaining {
				t.Fatal("unselected candidate cannot be committed later")
			}
			// 本批次完成后，同一来源组中未选记录仍可在下一批次独立入库。
			exec(`UPDATE kickoff.job SET status='succeeded' WHERE job_id=$1`, j.ID)
			exec(`UPDATE kickoff.review_task SET state='succeeded' WHERE task_id=$1`, task)
			exec(`UPDATE kickoff.import_job SET state='partially_committed' WHERE import_id=$1`, id)
			second := uuid.New()
			exec(`INSERT INTO kickoff.review_task(task_id,import_id,actor_id,worker_job_id,state,action,total,prepared,processed,accepted,ready) VALUES($1,$2,$3,$4,'frozen','accept',1,1,1,1,1)`, second, id, user, j.ID)
			exec(`INSERT INTO kickoff.review_task_item(task_id,candidate_id,candidate_revision,state,snapshot) SELECT $1,candidate_id,revision,'done','{}' FROM kickoff.candidate WHERE candidate_id=$2`, second, ids[1])
			out := call(second, "commit", 202)
			if out["state"] != "committing" {
				t.Fatal(out)
			}
			if e = pool.QueryRow(ctx, `SELECT worker_job_id FROM kickoff.review_task WHERE task_id=$1`, second).Scan(&j.ID); e != nil {
				t.Fatal(e)
			}
			j.Token = uuid.New()
			exec(`UPDATE kickoff.job SET status='running',lease_token=$2,lease_until=now()+interval '5 minutes' WHERE job_id=$1`, j.ID, j.Token)
			if e = pool.QueryRow(ctx, `SELECT payload FROM kickoff.job WHERE job_id=$1`, j.ID).Scan(&j.Payload); e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(j.Payload, &payload); e != nil {
				t.Fatal(e)
			}
			if e = svc.commitChunk(ctx, j, payload, chunk); e != nil {
				t.Fatal(e)
			}
			if writer.calls-before != 2 {
				t.Fatalf("remaining commit replayed previous write: %d", writer.calls-before)
			}
			if e = pool.QueryRow(ctx, `SELECT count(*) FROM kickoff.candidate WHERE import_id=$1 AND committed_at IS NOT NULL`, id).Scan(&n); e != nil {
				t.Fatal(e)
			}
			if n != committedBase+2 {
				t.Fatalf("remaining record stranded: committed %d", n)
			}
		})
	}
}
