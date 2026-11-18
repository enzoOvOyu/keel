package project

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

func (s *Service) purge(w http.ResponseWriter, r *http.Request) error {
	p, err := s.access(r, "project.archive")
	if err != nil {
		return err
	}
	if iam.Current(r).DeploymentID != nil {
		return iam.Denied
	}
	revision, err := iam.Revision(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.IAM.Transaction(r, "project.delete", p.ID.String(), func(tx pgx.Tx) error {
		var current int64
		if e := tx.QueryRow(ctx, `SELECT revision FROM project.project WHERE project_id=$1 AND tenant_id=$2 FOR UPDATE`, p.ID, p.Tenant).Scan(&current); e != nil {
			return e
		}
		if current != revision {
			return iam.Conflict
		}
		if !s.IAM.AllowedWithDB(ctx, tx, iam.Current(r).UserID, "project.archive", &p.Tenant, &p.ID, nil) {
			return iam.Denied
		}
		var raw []byte
		if e := tx.QueryRow(ctx, `SELECT project.purge_project($1)`, p.ID).Scan(&raw); e != nil {
			return e
		}
		var resources PurgeResources
		if e := json.Unmarshal(raw, &resources); e != nil {
			return e
		}
		if s.PurgeResources != nil {
			if e := s.PurgeResources(ctx, p.ID, resources); e != nil {
				return e
			}
		}
		iam.Audit(r, nil, map[string]any{"permanent": true})
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type PurgeResourceHandler func(context.Context, uuid.UUID, PurgeResources) error
