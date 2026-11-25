package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

func qualificationHandover(ctx context.Context, db queryReader, p *iam.Principal, planId uuid.UUID, basis string) ([]h.LifecycleHandoverRecord, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT ON (kind) document
 FROM validation.handover_record WHERE `+qualificationScopeSQL+
		" AND plan_id=$4 AND basis=$5 ORDER BY kind,handover_id DESC", p.TenantID, p.ProjectID, p.DeploymentID, planId, basis)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[h.LifecycleHandoverRecord])
}

func (s *Service) recordHandover(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "signoff", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleHandoverInput
	if err = iam.Decode(r, &input); err != nil {
		return err
	}
	scope, err := normalizeDeliveryScope(&input.Scope)
	input.Reference = strings.TrimSpace(input.Reference)
	if err != nil || input.PlanId == uuid.Nil || !input.Phase.Valid() || input.Phase == "planning" || !input.Kind.Valid() ||
		len(input.Basis) != 64 || input.Reference == "" || len(input.Reference) > 2048 || input.Note != nil && len(*input.Note) > 3000 {
		return iam.Invalid
	}
	input.Scope = scope
	fingerprint := jsonHash(input)
	ctx := r.Context()
	var out h.LifecycleHandoverRecord
	err = s.IAM.Transaction(r, "validation.handover.record", input.PlanId.String(), func(tx pgx.Tx) error {
		if err := qualificationLock(ctx, tx, p); err != nil {
			return err
		}
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.signoff", true); err != nil {
			return err
		}
		var priorHash string
		err := tx.QueryRow(ctx, "SELECT document,request_hash FROM validation.handover_record WHERE "+qualificationScopeSQL+
			" AND actor_id=$4 AND request_key=$5", p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&out, &priorHash)
		if err == nil {
			if priorHash != fingerprint {
				return iam.Conflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		current, err := s.qualification(ctx, tx, p, scope, &input.Phase)
		if err != nil {
			return err
		}
		if current.Plan == nil || current.Plan.Id != input.PlanId || current.HandoverBasis == nil || *current.HandoverBasis != input.Basis {
			return failure(409, "QUALIFICATION_CHANGED", "Use the current engineering evidence and approved handover plan.")
		}
		if current.Plan.HandoverKinds == nil || !slices.Contains(*current.Plan.HandoverKinds, input.Kind) {
			return iam.Invalid
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		out = h.LifecycleHandoverRecord{Id: id, Scope: current.Scope, Phase: input.Phase, PlanId: input.PlanId, Basis: input.Basis,
			Kind: input.Kind, Reference: input.Reference, Note: input.Note, RecordedBy: p.UserID, RecordedAt: time.Now().UTC()}
		_, err = tx.Exec(ctx, `INSERT INTO validation.handover_record
 (handover_id,tenant_id,project_id,deployment_id,actor_id,plan_id,basis,kind,request_key,request_hash,document)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, id, p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, input.PlanId, input.Basis, input.Kind, key, fingerprint, marsh(out))
		if err == nil {
			iam.Audit(r, nil, map[string]any{"handover_id": id, "kind": input.Kind, "plan_id": input.PlanId})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}
