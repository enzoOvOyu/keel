package project

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"keel/services/api/internal/iam"
)

type PurgeResources struct {
	Objects    []string          `json:"objects"`
	Workspaces []uuid.UUID       `json:"workspaces"`
	Batches    []uuid.UUID       `json:"batches"`
	BootFiles  []ProjectBootFile `json:"boot_files"`
}

type ProjectBootFile struct {
	Batch  uuid.UUID `json:"batch_id"`
	Asset  uuid.UUID `json:"asset_id"`
	Nonce  uuid.UUID `json:"nonce"`
	SHA256 string    `json:"sha256"`
}

type PurgeResourceHandler func(ctx context.Context, tenant, project uuid.UUID, resources PurgeResources) error

func (s *Service) purge(w http.ResponseWriter, r *http.Request) error {
	p, err := s.access(r, "project.archive")
	if err != nil {
		return err
	}
	actor := iam.Current(r)
	if actor.DeploymentID != nil {
		return iam.Denied
	}
	revision, err := iam.Revision(r)
	if err != nil {
		return err
	}
	if p.Revision != revision {
		return iam.Conflict
	}
	ctx := r.Context()
	err = s.IAM.Transaction(r, "project.delete.requested", p.ID.String(), func(tx pgx.Tx) error {
		// A repeated click during the same attempt returns the existing job.
		var status string
		if e := tx.QueryRow(ctx, `SELECT status FROM project.deletion WHERE project_id=$1`, p.ID).Scan(&status); e == nil && status == "pending" {
			return nil
		} else if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		result, e := tx.Exec(ctx, `INSERT INTO project.deletion(project_id,tenant_id,requested_by,expected_revision,request_id)
			SELECT project_id,tenant_id,$3,revision,$4 FROM project.project WHERE project_id=$1 AND revision=$2
			ON CONFLICT(project_id) DO UPDATE SET requested_by=excluded.requested_by, expected_revision=excluded.expected_revision,
				request_id=excluded.request_id, requested_at=now(), finished_at=NULL, status='pending'
			WHERE project.deletion.status='failed'`, p.ID, revision, actor.UserID, r.Header.Get("X-Request-ID"))
		if e != nil || result.RowsAffected() != 0 {
			return e
		}
		if e = tx.QueryRow(ctx, `SELECT status FROM project.deletion WHERE project_id=$1`, p.ID).Scan(&status); e == nil && status != "failed" {
			return nil
		}
		return iam.Conflict
	})
	if err != nil {
		return err
	}
	w.Header().Set("Location", "/api/v1/projects/"+p.ID.String()+"/deletion")
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (s *Service) deletionStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := iam.ID(r, "project_id")
	if err != nil {
		return err
	}
	actor := iam.Current(r)
	if actor.DeploymentID != nil || (actor.ProjectID != nil && *actor.ProjectID != id) {
		return iam.Denied
	}
	var status string
	var tenant, requester uuid.UUID
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT tenant_id,requested_by,status FROM project.deletion WHERE project_id=$1`, id).Scan(&tenant, &requester, &status)
	if err != nil {
		return err
	}
	if actor.TenantID == nil || tenant != *actor.TenantID {
		return iam.Missing
	}
	if requester != actor.UserID {
		if _, err := s.access(r, "project.archive"); err != nil {
			return err
		}
	}
	iam.JSON(w, http.StatusOK, map[string]string{"status": status})
	return nil
}

func (s *Service) RunDeletions(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if _, err := s.RunPendingDeletion(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "project_deletion_worker", "error", purgeErrorCode(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunPendingDeletion holds the queue row until completion. On a server restart
// the database rolls back the attempt and leaves the row pending for the next worker.
func (s *Service) RunPendingDeletion(ctx context.Context) (bool, error) {
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var locked bool
	if err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(7475002)`).Scan(&locked); err != nil || !locked {
		return false, err
	}
	var id, tenant, actor uuid.UUID
	var revision int64
	var request string
	err = tx.QueryRow(ctx, `SELECT project_id,tenant_id,requested_by,expected_revision,request_id
		FROM project.deletion WHERE status='pending' ORDER BY requested_at,project_id LIMIT 1 FOR UPDATE SKIP LOCKED`).
		Scan(&id, &tenant, &actor, &revision, &request)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	attempt, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer attempt.Rollback(context.WithoutCancel(ctx))
	status := "succeeded"
	if err = s.deleteProject(ctx, attempt, tenant, id, actor, revision, request); err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		if rollbackErr := attempt.Rollback(ctx); rollbackErr != nil {
			return true, rollbackErr
		}
		status = "failed"
		slog.ErrorContext(ctx, "project_deletion_failed", "project_id", id, "error", purgeErrorCode(err))
	} else if err = attempt.Commit(ctx); err != nil {
		return true, err
	}
	if _, err = tx.Exec(ctx, `UPDATE project.deletion SET status=$2,finished_at=now() WHERE project_id=$1`, id, status); err != nil {
		return true, err
	}
	return true, tx.Commit(ctx)
}

func (s *Service) deleteProject(ctx context.Context, tx pgx.Tx, tenant, id, actor uuid.UUID, revision int64, request string) error {
	var current int64
	if err := tx.QueryRow(ctx, `SELECT revision FROM project.project WHERE project_id=$1 AND tenant_id=$2 FOR UPDATE`, id, tenant).Scan(&current); err != nil {
		return err
	}
	if current != revision {
		return iam.Conflict
	}
	if !s.IAM.AllowedWithDB(ctx, tx, actor, "project.archive", &tenant, &id, nil) {
		return iam.Denied
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT project.purge_project($1)`, id).Scan(&raw); err != nil {
		return err
	}
	var resources PurgeResources
	if err := json.Unmarshal(raw, &resources); err != nil {
		return err
	}
	if s.PurgeResources != nil {
		if err := s.PurgeResources(ctx, tenant, id, resources); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.audit_event(event_id,tenant_id,actor_user_id,action,target_type,target_id,scope,
		request_id,outcome,before_summary,after_summary,project_id)
		VALUES($1,$2,$3,'project.delete','project',$4,'project',$5,'success','{}','{"permanent":true}',$6)`, uuid.New(), tenant, actor, id.String(), request, id)
	return err
}

func purgeErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code + " " + pgErr.TableName + " " + pgErr.ConstraintName
	}
	var failure *iam.Failure
	if errors.As(err, &failure) {
		return failure.Code
	}
	return "PROJECT_DELETE_FAILED"
}
