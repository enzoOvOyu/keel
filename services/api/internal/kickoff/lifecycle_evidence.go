package kickoff

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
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
		Kind: "kickoff_release", ID: v.ReleaseId, Label: "拓扑规划发布", ReleaseID: &v.ReleaseId,
		RevisionID: &v.CmdbRevisionId, CapturedAt: v.CreatedAt, Hash: v.SnapshotHash,
	}
}

// ReadLifecyclePlanningSource resolves the committed plan, optionally by an exact
// input release consumed by a delivery. Provision may have consumed an as-built
// network snapshot. In that case its declared network dependencies trace the plan.
func (s *Service) ReadLifecyclePlanningSource(ctx context.Context, p iam.Principal, consumedReleaseID *uuid.UUID) (evidence.Source, error) {
	if p.ProjectID == nil || p.TenantID == nil {
		return evidence.Source{}, iam.Invalid
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "kickoff.scenario.read", false); err != nil {
		return evidence.Source{}, err
	}
	reader, ok := s.CMDB.(releaseRevisionReader)
	if !ok {
		return evidence.Source{}, iam.Unavailable
	}
	if consumedReleaseID == nil {
		return s.latestLifecyclePlanningSource(ctx, p, reader)
	}

	var kind string
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT scenario_key FROM kickoff.scenario_release
WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND release_id=$4`,
		p.TenantID, p.ProjectID, p.DeploymentID, *consumedReleaseID).Scan(&kind); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return evidence.Source{}, iam.Missing
		}
		return evidence.Source{}, err
	}

	var revisions []uuid.UUID
	switch kind {
	case "topology":
		source, err := s.ReadLifecycleRelease(ctx, p, *consumedReleaseID)
		if err != nil {
			return evidence.Source{}, err
		}
		return s.lifecycleCommittedRevision(ctx, p, reader, []uuid.UUID{*source.RevisionID}, source)
	case "fabric":
		ancestors, err := s.lifecycleNetworkInputRevisions(ctx, p, reader, *consumedReleaseID)
		if err != nil {
			return evidence.Source{}, err
		}
		revisions = ancestors
	case "provisioning":
		release, err := s.provisionRelease(ctx, p, *consumedReleaseID)
		if err != nil {
			return evidence.Source{}, err
		}
		manifest, err := reader.ReadRevision(ctx, p, release.CmdbRevisionId)
		if err != nil {
			return evidence.Source{}, err
		}
		if _, _, err = provisionReleaseTargets(release, manifest); err != nil {
			return evidence.Source{}, err
		}
		revisions = []uuid.UUID{release.CmdbRevisionId}
		for _, dependency := range release.Payload.NetworkDependencyReleaseIds {
			ancestors, err := s.lifecycleNetworkInputRevisions(ctx, p, reader, dependency)
			if err != nil {
				return evidence.Source{}, err
			}
			revisions = append(revisions, ancestors...)
		}
	default:
		return evidence.Source{}, iam.Missing
	}
	return s.lifecycleCommittedRevision(ctx, p, reader, revisions, evidence.Source{})
}

func (s *Service) lifecycleNetworkInputRevisions(ctx context.Context, p iam.Principal, reader releaseRevisionReader, id uuid.UUID) ([]uuid.UUID, error) {
	release, err := s.networkRelease(ctx, p, id)
	if err != nil {
		return nil, err
	}
	if !sameUUID(release.DeploymentId, p.DeploymentID) {
		return nil, iam.Missing
	}
	manifest, err := reader.ReadRevision(ctx, p, release.CmdbRevisionId)
	if err != nil {
		return nil, err
	}
	if _, _, err := s.VerifyFabricRelease(ctx, p, manifest, id, release.Payload.IpPlanRevisionId); err != nil {
		return nil, err
	}
	revisions := []uuid.UUID{release.CmdbRevisionId}
	var amended bool
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.command_receipt
WHERE tenant_id=$1 AND operation='fabric_confirm_spares' AND resource_id=$2
 AND response->>'cmdb_revision_id'=$2::uuid::text)`, p.TenantID, release.CmdbRevisionId).Scan(&amended); err != nil {
		return nil, err
	}
	// 备件确认回执证明该快照由受控操作派生，历史祖先写入固定 CMDB 清单。
	if amended {
		for _, ref := range manifest.SourceRevisionIds {
			if revision, err := uuid.Parse(ref); err == nil {
				revisions = append(revisions, revision)
			}
		}
	}
	return revisions, nil
}

func (s *Service) latestLifecyclePlanningSource(ctx context.Context, p iam.Principal, reader releaseRevisionReader) (evidence.Source, error) {
	source, err := s.lifecycleCommittedRevision(ctx, p, reader, nil, evidence.Source{})
	if !errors.Is(err, iam.Missing) {
		return source, err
	}
	var id uuid.UUID
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT release_id FROM kickoff.scenario_release
WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND scenario_key='topology'
ORDER BY created_at DESC,release_id DESC LIMIT 1`, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return evidence.Source{}, iam.Missing
		}
		return evidence.Source{}, err
	}
	source, err = s.ReadLifecycleRelease(ctx, p, id)
	if err != nil {
		return evidence.Source{}, err
	}
	// 规划工作台能读取正式规划发布的固定 Revision，无需依赖当前场景草稿。
	source.ID, source.Kind = *source.RevisionID, "cmdb_revision"
	return source, nil
}

func (s *Service) lifecycleCommittedRevision(ctx context.Context, p iam.Principal, reader releaseRevisionReader, revisions []uuid.UUID, fallback evidence.Source) (evidence.Source, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT j.display_name,(j.versions->>'committed_cmdb_revision_id')::uuid,(j.versions->>'fabric_input_cmdb_revision_id')::uuid
FROM kickoff.import_job j JOIN kickoff.project_mode m ON m.project_id=j.project_id AND m.mode=j.origin_mode
WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND j.state='completed'
 AND (coalesce(cardinality($4::uuid[]),0)=0 OR (j.versions->>'committed_cmdb_revision_id')::uuid=ANY($4)
  OR (j.versions->>'fabric_input_cmdb_revision_id')::uuid=ANY($4))
ORDER BY (SELECT max(c.committed_at) FROM kickoff.candidate c WHERE c.import_id=j.import_id) DESC NULLS LAST,j.updated_at DESC,j.import_id DESC
LIMIT $5`, p.TenantID, p.ProjectID, p.DeploymentID, revisions, 1+min(len(revisions), 1))
	if err != nil {
		return evidence.Source{}, err
	}
	type binding struct {
		label      string
		id         *uuid.UUID
		networkRef *uuid.UUID
	}
	bindings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (result binding, err error) {
		err = row.Scan(&result.label, &result.id, &result.networkRef)
		return
	})
	if err != nil {
		return evidence.Source{}, err
	}
	if len(bindings) > 1 && !sameUUID(bindings[0].id, bindings[1].id) {
		return evidence.Source{}, &iam.Failure{Status: 409, Code: "DELIVERY_PLANNING_LINEAGE_AMBIGUOUS", Message: "实施输入指向多个不同的规划入库版本。"}
	}
	if len(bindings) == 0 || bindings[0].id == nil {
		if fallback.RevisionID != nil {
			fallback.ID, fallback.Kind = *fallback.RevisionID, "cmdb_revision"
			return fallback, nil
		}
		return evidence.Source{}, iam.Missing
	}
	bound := bindings[0]
	manifest, err := reader.ReadRevision(ctx, p, *bound.id)
	if err != nil {
		return evidence.Source{}, err
	}
	if manifest.ProjectId != *p.ProjectID || !sameUUID(manifest.DeploymentId, p.DeploymentID) || manifest.TenantId != *p.TenantID {
		return evidence.Source{}, iam.Missing
	}
	source := planningRevisionSource(manifest, bound.label, fallback.ReleaseID)
	if bound.networkRef != nil && *bound.networkRef != *bound.id {
		network, err := reader.ReadRevision(ctx, p, *bound.networkRef)
		if err != nil {
			return evidence.Source{}, err
		}
		if network.ProjectId != manifest.ProjectId || network.TenantId != manifest.TenantId || !sameUUID(network.DeploymentId, manifest.DeploymentId) {
			return evidence.Source{}, failure("RELEASE_MANIFEST_MISMATCH")
		}
		source.InputRevisionID = bound.networkRef
	}
	return source, nil
}

func planningRevisionSource(manifest cm.CmdbRevisionManifest, label string, releaseID *uuid.UUID) evidence.Source {
	return evidence.Source{
		Kind: "cmdb_revision", ID: manifest.CmdbRevision.RevisionId, Label: label, ReleaseID: releaseID,
		RevisionID: &manifest.CmdbRevision.RevisionId, CapturedAt: manifest.CmdbRevision.CreatedAt,
		ValidAt: &manifest.ValidAt, KnownAt: &manifest.KnownAt, Hash: manifest.CmdbRevision.SnapshotHash,
	}
}
