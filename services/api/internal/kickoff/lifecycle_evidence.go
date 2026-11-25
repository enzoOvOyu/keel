package kickoff

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/lifecycle/evidence"
)

// ReadLifecycleRelease resolves an immutable, owner-authorized planning release.
func (s *Service) ReadLifecycleRelease(ctx context.Context, p iam.Principal, id uuid.UUID) (evidence.Source, error) {
	source := evidence.Source{}
	if p.ProjectID == nil || p.TenantID == nil || id == uuid.Nil {
		return source, iam.Invalid
	}
	v, err := s.releaseAccess(ctx, p, id)
	if err != nil {
		return source, err
	}
	if v.ProjectId != *p.ProjectID || !sameUUID(v.DeploymentId, p.DeploymentID) {
		return source, iam.Missing
	}
	reader, ok := s.CMDB.(releaseRevisionReader)
	if !ok {
		return source, failure("CMDB_RELEASE_ADAPTER_UNAVAILABLE")
	}
	m, err := reader.ReadRevision(ctx, p, v.CmdbRevisionId)
	if err != nil {
		return source, err
	}
	if v.ProjectId != m.ProjectId || v.TenantId != m.TenantId || !sameUUID(v.DeploymentId, m.DeploymentId) ||
		v.CmdbRevisionId != m.CmdbRevision.RevisionId || v.SnapshotHash != m.CmdbRevision.SnapshotHash || v.Payload.AssetSetHash != m.AssetSetHash {
		return source, failure("RELEASE_MANIFEST_MISMATCH")
	}
	source = kickoffLifecycleSource(v)
	source.ValidAt, source.KnownAt = &m.ValidAt, &m.KnownAt
	return source, nil
}

func (s *Service) ListLifecycleSources(ctx context.Context, p iam.Principal) ([]evidence.Source, error) {
	if p.ProjectID == nil || p.TenantID == nil {
		return nil, iam.Invalid
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "kickoff.scenario.read", false); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `
SELECT payload FROM kickoff.scenario_release
WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND scenario_key='topology'
ORDER BY created_at DESC,release_id DESC LIMIT 100`, p.TenantID, p.ProjectID, p.DeploymentID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (evidence.Source, error) {
		var raw []byte
		var v c.TopologyInput
		if err := row.Scan(&raw); err != nil {
			return evidence.Source{}, err
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return evidence.Source{}, err
		}
		return kickoffLifecycleSource(v), nil
	})
}

func kickoffLifecycleSource(v c.TopologyInput) evidence.Source {
	return evidence.Source{
		Kind: "kickoff_release", ID: v.ReleaseId, Label: v.SourceObjectId.String(), ReleaseID: &v.ReleaseId,
		RevisionID: &v.CmdbRevisionId, CapturedAt: v.CreatedAt, Hash: v.SnapshotHash,
	}
}
