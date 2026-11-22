package kickoff

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
	"net/http"
	"reflect"
	"strings"
)

func (s *Service) enqueue(r *http.Request, tx pgx.Tx, id, p uuid.UUID, revision int64, resume bool) error {
	job := uuid.New()
	payload := marsh(map[string]any{"import_id": id, "actor_id": iam.Current(r).UserID})
	if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,checkpoint)
 SELECT $1,$2,$3,'import',$4,$5,coalesce((SELECT w.checkpoint-'resolution' FROM kickoff.job w JOIN kickoff.import_job i ON i.worker_job_id=w.job_id
 WHERE i.import_id=$6 AND $7 AND NOT (w.payload ? 'operation')),'{}'::jsonb)`, job, iam.Current(r).TenantID, p, id.String()+":"+string(marsh(revision)), payload, id, resume); e != nil {
		return e
	}
	_, e := tx.Exec(r.Context(), `UPDATE kickoff.import_job SET state='scanning',active_stage='scan',failure=NULL,worker_job_id=$2,revision=revision+1,updated_at=now() WHERE import_id=$1`, id, job)
	return e
}
func (s *Service) command(w http.ResponseWriter, r *http.Request) error {
	id, p, d, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.import.create")
	if e != nil {
		return e
	}
	var in c.KickoffRetry
	if e = iam.Decode(r, &in); e != nil {
		return e
	}
	action := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	if action == "retry" && in.FailedChunkIds != nil && len(*in.FailedChunkIds) > 0 {
		var review int64
		var base *uuid.UUID
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT review_revision,(versions->>'base_cmdb_revision_id')::uuid FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&review, &base); e != nil {
			return e
		}
		var failed int
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT count(*) FROM kickoff.chunk_run WHERE import_id=$1 AND chunk_id=ANY($2::uuid[]) AND commit_state='failed'`, id, *in.FailedChunkIds).Scan(&failed); e != nil {
			return e
		}
		if failed != len(*in.FailedChunkIds) {
			return failure("RETRY_FAILED_CHUNKS_ONLY")
		}
		return s.commitWithInput(w, r, c.KickoffCommit{ExpectedRevision: in.ExpectedRevision, ReviewRevision: review, BaseCmdbRevisionId: base, ChunkIds: *in.FailedChunkIds})
	}

	_, e = s.write(r, "import_"+action, map[string]any{"id": id, "command": in}, func(tx pgx.Tx) (uuid.UUID, error) {
		if e := s.scope(r, tx, p, d, "kickoff.import.create"); e != nil {
			return id, e
		}
		// Lock order matches the worker fence (job, then import), including cancellation.
		if _, err := tx.Exec(r.Context(), `SELECT w.job_id FROM kickoff.job w JOIN kickoff.import_job i ON i.worker_job_id=w.job_id WHERE i.import_id=$1 FOR UPDATE OF w`, id); err != nil {
			return id, err
		}
		var state string
		var revision int64
		var worker *uuid.UUID
		var exhausted bool
		if e := tx.QueryRow(r.Context(), `SELECT state,revision,worker_job_id,`+failedRecognitionWorker+` FROM kickoff.import_job j WHERE import_id=$1 FOR UPDATE`, id).Scan(&state, &revision, &worker, &exhausted); e != nil {
			return id, e
		}
		if revision != in.ExpectedRevision {
			return id, iam.Conflict
		}
		if action == "cancel" {
			if state == "completed" {
				return id, failure("UNSAFE_CANCEL")
			}
			if worker != nil {
				if _, e := tx.Exec(r.Context(), `UPDATE kickoff.job SET cancel_requested=true,status=CASE WHEN status='queued' THEN 'cancelled' ELSE status END WHERE job_id=$1`, worker); e != nil {
					return id, e
				}
			}
			if state == "committing" {
				detail := marsh(map[string]any{"code": "COMMIT_CANCELLED", "message": "Commit stopped at a safe dependency boundary", "retryable": true, "stage": "commit", "chunk_id": nil, "evidence_refs": []uuid.UUID{}, "request_id": id})
				if _, e := tx.Exec(r.Context(), `UPDATE kickoff.chunk_run SET commit_state='failed',commit_failure=$2 WHERE import_id=$1 AND commit_state='queued'`, id, detail); e != nil {
					return id, e
				}
			}
			_, e := tx.Exec(r.Context(), `UPDATE kickoff.import_job SET state='cancelled',active_stage=NULL,revision=revision+1,updated_at=now() WHERE import_id=$1`, id)
			return id, e
		}
		if action == "start" && state != "uploaded" {
			return id, failure("IMPORT_ALREADY_STARTED")
		}
		if action == "retry" && !exhausted && state != "failed" && state != "cancelled" && state != "quarantined" && state != "awaiting_review" {
			return id, failure("IMPORT_NOT_RETRYABLE")
		}
		// 已成功文件与 chunk 不重复处理。此步骤的失败发生在文件解析边界。
		if action == "retry" {
			if in.FailedChunkIds != nil && len(*in.FailedChunkIds) > 0 {
				return id, failure("RETRY_FILE_BOUNDARY_REQUIRED")
			}
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.import_file SET state='pending',failure=NULL WHERE import_id=$1 AND state IN ('failed','processing')`, id); e != nil {
				return id, e
			}
		}
		return id, s.enqueue(r, tx, id, p, revision, action == "retry")
	})
	if e != nil {
		return e
	}
	return s.showJob(w, r, id)
}
func (s *Service) applyMapping(w http.ResponseWriter, r *http.Request) error {
	id, p, d, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.import.create")
	if e != nil {
		return e
	}
	var in c.KickoffApplyMapping
	if e = iam.Decode(r, &in); e != nil {
		return e
	}
	if len(in.MappingRevisionIds) == 0 || len(in.MappingRevisionIds) > 200 {
		return iam.Invalid
	}
	seen := map[uuid.UUID]bool{}
	for _, revision := range in.MappingRevisionIds {
		if seen[revision] {
			return iam.Invalid
		}
		seen[revision] = true
	}
	_, e = s.write(r, "apply_mapping", map[string]any{"id": id, "command": in}, func(tx pgx.Tx) (uuid.UUID, error) {
		return s.applyMappingTx(r, tx, id, p, d, in)
	})
	if e != nil {
		return e
	}
	return s.showJob(w, r, id)
}

func (s *Service) applyMappingTx(r *http.Request, tx pgx.Tx, id, p uuid.UUID, d *uuid.UUID, in c.KickoffApplyMapping) (uuid.UUID, error) {

	if e := s.scope(r, tx, p, d, "kickoff.import.create"); e != nil {
		return id, e
	}
	if e := s.checkMappings(r, tx, p, in.MappingRevisionIds); e != nil {
		return id, e
	}
	// Lock order matches the worker fence (job, then import), including cancellation.
	if _, err := tx.Exec(r.Context(), `SELECT w.job_id FROM kickoff.job w JOIN kickoff.import_job i ON i.worker_job_id=w.job_id WHERE i.import_id=$1 FOR UPDATE OF w`, id); err != nil {
		return id, err
	}
	var state string
	var rev int64
	var versions map[string]any
	if e := tx.QueryRow(r.Context(), `SELECT state,revision,versions FROM kickoff.import_job WHERE import_id=$1 FOR UPDATE`, id).Scan(&state, &rev, &versions); e != nil {
		return id, e
	}
	if rev != in.ExpectedRevision {
		return id, iam.Conflict
	}
	if state != "awaiting_review" && state != "failed" {
		return id, failure("MAPPING_REQUIRES_IDLE_IMPORT")
	}
	var committed bool
	if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.candidate WHERE import_id=$1 AND committed_at IS NOT NULL)`, id).Scan(&committed); e != nil {
		return id, e
	}
	if committed {
		return id, failure("MAPPING_ALREADY_COMMITTED")
	}
	var old []uuid.UUID
	_ = json.Unmarshal(marsh(versions["mapping_revision_ids"]), &old)
	if reflect.DeepEqual(old, in.MappingRevisionIds) {
		return id, failure("MAPPING_UNCHANGED")
	}
	// 已持有import执行者和import锁；只作废批次，避免与采用worker产生反向job锁。
	if _, e := tx.Exec(r.Context(), `UPDATE kickoff.review_task SET state='cancelled',updated_at=now() WHERE import_id=$1 AND state IN('preparing','ready','running','frozen','committing')`, id); e != nil {
		return id, e
	}
	versions["mapping_revision_ids"] = in.MappingRevisionIds
	if _, e := tx.Exec(r.Context(), `UPDATE kickoff.section SET row_count=0,mapping_suggestion=NULL WHERE import_id=$1`, id); e != nil {
		return id, e
	}
	if _, e := tx.Exec(r.Context(), `UPDATE kickoff.candidate SET review_state='superseded',revision=revision+1 WHERE import_id=$1`, id); e != nil {
		return id, e
	}
	if _, e := tx.Exec(r.Context(), `UPDATE kickoff.import_file SET state='pending',failure=NULL WHERE import_id=$1`, id); e != nil {
		return id, e
	}
	if _, e := tx.Exec(r.Context(), `UPDATE kickoff.import_job SET versions=$2,normalization_generation=normalization_generation+1,review_revision=review_revision+1 WHERE import_id=$1`, id, json.RawMessage(marsh(versions))); e != nil {
		return id, e
	}
	return id, s.enqueue(r, tx, id, p, rev, false)
}
