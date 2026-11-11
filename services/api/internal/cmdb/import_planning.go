package cmdb

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

var _ ports.CMDBPlanning = (*Service)(nil)

func planningInput(in contract.CmdbPlanningBatch) error {
	if in.ProjectId == uuid.Nil || len(in.Items) == 0 || len(in.Items) > 200 {
		return iam.Invalid
	}
	seen := map[string]bool{}
	for _, v := range in.Items {
		if strings.TrimSpace(v.ItemId) == "" || len(v.ItemId) > 200 || seen[v.ItemId] {
			return iam.Invalid
		}
		seen[v.ItemId] = true
	}
	return nil
}

// ValidatePlanning shares the exact batch rules with the interactive CMDB API.
func (s *Service) ValidatePlanning(ctx context.Context, p iam.Principal, in contract.CmdbPlanningBatch) (contract.CmdbPlanningValidation, error) {
	out := contract.CmdbPlanningValidation{}
	if e := planningInput(in); e != nil {
		return out, e
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = s.Projects.CheckEngineeringScope(ctx, tx, &p, in.ProjectId, in.DeploymentId, "cmdb.assets.create", true); e != nil {
		return out, e
	}
	out, _, e = s.evaluatePlanning(ctx, tx, &p, &in, false, "manual")
	return out, e
}

// CommitPlanning is an internal trusted adapter, not an HTTP producer override.
// The caller owns the transaction and must commit the review receipt with the facts.
// Incoming provenance is replaced with the reviewed, project-scoped import evidence.
func (s *Service) CommitPlanning(ctx context.Context, tx pgx.Tx, p iam.Principal, evidence ports.ImportEvidence, in contract.CmdbPlanningBatch) (contract.CmdbPlanningBatchResult, error) {
	out := contract.CmdbPlanningBatchResult{}
	if e := planningInput(in); e != nil {
		return out, e
	}
	if evidence.ImportID == uuid.Nil || evidence.ChunkID == uuid.Nil || evidence.DecisionID == uuid.Nil || evidence.SourceRevisionID == uuid.Nil || len(evidence.EvidenceIDs) == 0 || evidence.IdempotencyKey == "" {
		return out, iam.Invalid
	}
	if e := s.Projects.CheckEngineeringScope(ctx, tx, &p, in.ProjectId, in.DeploymentId, "cmdb.assets.create", true); e != nil {
		return out, e
	}
	var now time.Time
	if e := tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&now); e != nil {
		return out, e
	}
	source := evidence.ImportID.String() + "/" + evidence.ChunkID.String() + "/" + evidence.DecisionID.String()
	provenance := make([]contract.CmdbProvenanceRef, 0, len(evidence.EvidenceIDs))
	for _, id := range evidence.EvidenceIDs {
		if id == uuid.Nil {
			return out, iam.Invalid
		}
		provenance = append(provenance, contract.CmdbProvenanceRef{SourceSystem: "kickoff", SourceObjectId: &source, SourceRevisionId: evidence.SourceRevisionID.String(), EvidenceRef: id.String(), ObservedAt: now, ReceivedAt: now, AuthorityPolicyRevision: authorityRevision})
	}
	// Clone the item slice so the caller's preview is never mutated during commit.
	in.Items = append(in.Items[:0:0], in.Items...)
	for i := range in.Items {
		in.Items[i].Asset.Provenance = provenance
	}
	validation, ok, e := s.evaluatePlanning(ctx, tx, &p, &in, true, "kickoff")
	if e != nil {
		return out, e
	}
	if validation.InvalidCount > 0 {
		return out, failure(422, "PLANNING_VALIDATION_FAILED", "Planning inputs changed or violate the CMDB rules")
	}
	return s.applyPlanning(ctx, tx, &p, in, validation, ok)
}
