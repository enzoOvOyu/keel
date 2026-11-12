package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
)

// Reapply only approved, already committed source details. Decisions and frozen
// CMDB revisions are not rewritten; CMDB records new versions with provenance.
func (s *Service) repairCommitted(ctx context.Context, j jobs.Job) error {
	var input commitPayload
	if err := json.Unmarshal(j.Payload, &input); err != nil {
		return err
	}
	writer, ok := s.CMDB.(ports.CMDBImportDetails)
	if !ok {
		return iam.Unavailable
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	p := iam.Principal{UserID: input.ActorID, TenantID: &j.TenantID}
	var dep *uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT deployment_id FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 AND project_id=$3 FOR UPDATE`, input.ImportID, j.TenantID, j.ProjectID).Scan(&dep); err != nil {
		return err
	}
	if err = s.Projects.CheckEngineeringScope(ctx, tx, &p, j.ProjectID, dep, "kickoff.review.approve", true); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE import_id=$1 AND review_state='accepted' AND committed_at IS NOT NULL AND materialization_version<1 AND coalesce(content->'attributes'->>'relationship_action','')<>'remove' AND content->>'entity_type' IN('device','physical_connection') ORDER BY candidate_id LIMIT 50 FOR UPDATE`, input.ImportID)
	if err != nil {
		return err
	}
	vs := []reviewCandidate{}
	for rows.Next() {
		v, e := scanReview(rows)
		if e != nil {
			rows.Close()
			return e
		}
		vs = append(vs, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, v := range vs {
		if v.Decision == nil {
			return failure("DECISION_REQUIRED")
		}
		refs := candidateEvidence(v)
		var count int
		var revision int64
		var checksum string
		var ci uuid.UUID
		var ciRev int64
		if err = tx.QueryRow(ctx, `SELECT count(DISTINCT e.evidence_id) FROM kickoff.evidence e JOIN kickoff.source_document d USING(source_document_id) WHERE e.import_id=$1 AND e.evidence_id=ANY($2::uuid[]) AND d.tenant_id=$3 AND d.project_id=$4 AND d.scan_state='scan_passed'`, input.ImportID, refs, j.TenantID, j.ProjectID).Scan(&count); err != nil {
			return err
		}
		if count == 0 || count != len(refs) {
			return failure("EVIDENCE_SCOPE_MISMATCH")
		}
		if err = tx.QueryRow(ctx, `SELECT revision,checksum FROM kickoff.source_document WHERE source_document_id=$1`, v.SourceID).Scan(&revision, &checksum); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `SELECT c.result_ci_id,i.revision FROM kickoff.candidate c JOIN cmdb.ci i ON i.ci_id=c.result_ci_id AND i.tenant_id=$2 WHERE c.candidate_id=$1`, v.ID, j.TenantID).Scan(&ci, &ciRev); err != nil {
			return err
		}
		evidence := ports.ImportEvidence{ImportID: input.ImportID, ChunkID: v.ChunkID, DecisionID: *v.Decision, SourceRevisionID: uuid.NewSHA1(v.SourceID, []byte(fmt.Sprint(revision)+":"+checksum)), EvidenceIDs: refs, IdempotencyKey: "materialize-v1:" + v.ID.String()}
		result, e := writer.ApplyImportDetails(ctx, tx, p, evidence, j.ProjectID, dep, ports.ImportResult{CIID: ci, Revision: ciRev}, reviewedImportDetails(v))
		if e != nil {
			return fmt.Errorf("candidate %s: %w", v.ID, e)
		}
		if _, err = tx.Exec(ctx, `UPDATE kickoff.candidate SET result_ci_id=$2,materialization_version=1,revision=revision+1 WHERE candidate_id=$1`, v.ID, result.CIID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.job SET checkpoint=jsonb_build_object('materialized',(SELECT count(*) FROM kickoff.candidate WHERE import_id=$3 AND materialization_version=1)) WHERE job_id=$1 AND lease_token=$2`, j.ID, j.Token, input.ImportID); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if len(vs) > 0 {
		return jobs.ErrYield
	}
	return nil
}
