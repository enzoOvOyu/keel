package kickoff

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/provision"
)

func (s *Service) publishProvision(w http.ResponseWriter, r *http.Request) error {
	project, deployment, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, deployment, "kickoff.release.publish"); err != nil {
		return err
	}
	var in k.KickoffPublish
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if in.ExpectedRevision < 1 || in.CmdbRevisionId == uuid.Nil || in.ScenarioRevisionId == uuid.Nil || in.ReadinessId == uuid.Nil ||
		len(in.AcknowledgedWarningIds) > 0 || strings.TrimSpace(in.Reason) == "" {
		return iam.Invalid
	}
	facts, ok := s.CMDB.(releaseRevisionReader)
	if !ok {
		return iam.Unavailable
	}
	actor := *iam.Current(r)
	manifest, err := facts.ReadRevision(r.Context(), actor, in.CmdbRevisionId)
	if err != nil {
		return err
	}
	if manifest.ProjectId != project || !sameUUID(manifest.DeploymentId, deployment) {
		return iam.Missing
	}
	refs := provisionIPRefs(in.IpPlanRevisionId, in.IpPlanRevisionIds)
	if err = s.verifyProvisionIPRefs(r.Context(), actor, project, deployment, in.CmdbRevisionId, refs); err != nil {
		return err
	}
	_, raw, err := s.writeResponse(r, "provision_publish", []any{project, deployment, in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if err := s.scope(r, tx, project, deployment, "kickoff.release.publish"); err != nil {
			return uuid.Nil, nil, err
		}
		v, err := s.loadProvision(r, project, deployment, tx)
		if err != nil {
			return v.ID, nil, err
		}
		state := v.Scenario
		if state.Revision != in.ExpectedRevision || state.ScenarioRevisionId != in.ScenarioRevisionId ||
			state.ReadinessId == nil || *state.ReadinessId != in.ReadinessId || state.CmdbRevisionId == nil || *state.CmdbRevisionId != in.CmdbRevisionId {
			return v.ID, nil, failure("RELEASE_REVISION_MISMATCH")
		}
		if state.State != "ready" {
			return v.ID, nil, failure("SCENARIO_NOT_READY")
		}
		if state.CurrentReleaseId != nil {
			var saved json.RawMessage
			err = tx.QueryRow(r.Context(), `SELECT payload FROM kickoff.scenario_release WHERE release_id=$1`, *state.CurrentReleaseId).Scan(&saved)
			if err != nil {
				return uuid.Nil, nil, err
			}
			var previous k.ProvisionInput
			if err = json.Unmarshal(saved, &previous); err != nil {
				return uuid.Nil, nil, err
			}
			if len(refs) == 0 || slices.Equal(refs, deref(previous.Payload.IpPlanRevisionIds)) {
				return previous.ReleaseId, saved, nil
			}
			return s.deriveProvisionIPRelease(r.Context(), tx, actor, previous, refs)
		}
		var saved json.RawMessage
		err = tx.QueryRow(r.Context(), `SELECT resolved FROM kickoff.scenario_provision_check WHERE readiness_id=$1`, in.ReadinessId).Scan(&saved)
		if err != nil {
			return v.ID, nil, err
		}
		var resolved provisionResolution
		if err = json.Unmarshal(saved, &resolved); err != nil {
			return v.ID, nil, err
		}
		if len(resolved.Configs) == 0 || len(resolved.Configs) != len(v.Preparation.DeviceIds) {
			return v.ID, nil, failure("SCENARIO_NOT_READY")
		}
		for _, config := range resolved.Configs {
			if config.Profile.ProductionBoot && resolved.BootDeliveryRevisions[config.Asset] == uuid.Nil {
				return v.ID, nil, &iam.Failure{Status: 409, Code: "PROVISION_BOOT_CHECK_REQUIRED", Message: "请重新核查生产启动网络 / Recheck the production boot network"}
			}
		}
		out := newProvisionRelease(manifest, actor, v, resolved, in)
		if len(refs) > 0 {
			if err = s.applyProvisionIPRefs(r.Context(), actor, out, resolved.Configs); err != nil {
				return v.ID, nil, err
			}
			for i, cfg := range resolved.Configs {
				out.Payload.Targets[i].ResolvedConfigRevision = cfg.Revision
			}
		}
		raw := marsh(out)
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_release(release_id,tenant_id,project_id,deployment_id,scenario_key,scenario_revision_id,readiness_id,cmdb_revision_id,payload)
		 VALUES($1,$2,$3,$4,'provisioning',$5,$6,$7,$8)`, out.ReleaseId, out.TenantId, project, deployment, in.ScenarioRevisionId, in.ReadinessId, in.CmdbRevisionId, raw)
		return out.ReleaseId, raw, err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, raw)
	return nil
}

func newProvisionRelease(manifest cm.CmdbRevisionManifest, actor iam.Principal, v provisionDraft, resolved provisionResolution, in k.KickoffPublish) k.ProvisionInput {
	out := k.ProvisionInput{ReleaseId: uuid.New(), ReleaseType: "provision_input", SchemaVersion: "1.0.0", SourceModule: "kickoff", SourceObjectId: v.ID,
		TenantId: *actor.TenantID, ProjectId: v.Scenario.Scope.ProjectId, DeploymentId: v.Scenario.Scope.DeploymentId,
		CmdbRevisionId: in.CmdbRevisionId, SnapshotHash: manifest.CmdbRevision.SnapshotHash, CreatedAt: time.Now().UTC(), CreatedBy: actor.UserID,
		SourceRevisionIds: append([]string{in.ScenarioRevisionId.String(), resolved.Catalog.String()}, manifest.SourceRevisionIds...),
		ProvenanceRefs:    []string{"kickoff/readiness/" + in.ReadinessId.String()},
	}
	out.ReadinessSummary.State = "ready"
	out.ReadinessSummary.WarningRefs = []string{}
	if refs := provisionIPRefs(in.IpPlanRevisionId, in.IpPlanRevisionIds); len(refs) > 0 {
		out.Payload.IpPlanRevisionIds = &refs
		for _, id := range refs {
			out.SourceRevisionIds = append(out.SourceRevisionIds, id.String())
		}
	}
	out.Payload.DeviceSetHash = networkDeviceHash(v.Preparation.DeviceIds)
	out.Payload.ImplementationParameters = resolved.Parameters
	if resolved.Parameters != nil && resolved.Parameters.RevisionId != nil {
		out.SourceRevisionIds = append(out.SourceRevisionIds, resolved.Parameters.RevisionId.String())
	}
	out.Payload.ProfileCatalogRevision = resolved.Catalog
	out.Payload.CompatibilityMatrixRevision = resolved.Compatibility
	out.Payload.NetworkDependencyReleaseIds = append([]uuid.UUID{}, v.Preparation.NetworkDependencyReleaseIds...)
	var bootRevisions []string
	for _, revision := range resolved.BootDeliveryRevisions {
		bootRevisions = append(bootRevisions, revision.String())
	}
	for _, config := range resolved.Configs {
		for _, path := range config.BootPaths {
			bootRevisions = append(bootRevisions, path.DeliveryRevision.String())
		}
	}
	slices.Sort(bootRevisions)
	for _, revision := range slices.Compact(bootRevisions) {
		if !slices.Contains(out.SourceRevisionIds, revision) {
			out.SourceRevisionIds = append(out.SourceRevisionIds, revision)
		}
	}
	overrides := map[uuid.UUID][]uuid.UUID{}
	for _, override := range v.Preparation.DeviceOverrides {
		overrides[override.AssetId] = append(overrides[override.AssetId], uuid.NewSHA1(in.ScenarioRevisionId, marsh(override)))
	}
	for _, config := range resolved.Configs {
		target := struct {
			AssetId                uuid.UUID   `json:"asset_id"`
			GroupId                *uuid.UUID  `json:"group_id"`
			ImageDigest            string      `json:"image_digest"`
			ImageRef               uuid.UUID   `json:"image_ref"`
			OverrideRefs           []uuid.UUID `json:"override_refs"`
			ResolvedConfigRef      uuid.UUID   `json:"resolved_config_ref"`
			ResolvedConfigRevision uuid.UUID   `json:"resolved_config_revision"`
		}{config.Asset, config.Group, config.Profile.ImageDigest, config.Profile.ImageID, append([]uuid.UUID{}, overrides[config.Asset]...), config.Ref, config.Revision}
		out.Payload.Targets = append(out.Payload.Targets, target)
	}
	return out
}

func (s *Service) provisionRelease(ctx context.Context, p iam.Principal, id uuid.UUID) (out k.ProvisionInput, err error) {
	var raw json.RawMessage
	err = s.IAM.Pool.QueryRow(ctx, `SELECT payload FROM kickoff.scenario_release WHERE tenant_id=$1 AND release_id=$2 AND scenario_key='provisioning'`, p.TenantID, id).Scan(&raw)
	if err == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	if p.ProjectID != nil && *p.ProjectID != out.ProjectId {
		return out, iam.Denied
	}
	err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, out.ProjectId, out.DeploymentId, "kickoff.scenario.read", false)
	return
}

// ReadProvisionInstallation resolves the exact saved configuration for a trusted
// application consumer. Neither the mutable draft nor the current catalog participates.
func (s *Service) ReadProvisionInstallation(ctx context.Context, actor iam.Principal, binding ports.ReleaseBinding) (k.ProvisionInput, []provision.InstallConfig, error) {
	release, err := s.provisionRelease(ctx, actor, binding.ReleaseID)
	if err != nil {
		return release, nil, err
	}
	if binding.Consumer != "provision" || binding.IPPlanRevisionID != nil && !slices.Contains(deref(release.Payload.IpPlanRevisionIds), *binding.IPPlanRevisionID) ||
		release.ProjectId != binding.Scope.ProjectId || !sameUUID(release.DeploymentId, binding.Scope.DeploymentId) ||
		release.CmdbRevisionId != binding.CMDBRevisionID {
		return release, nil, failure("RELEASE_BINDING_MISMATCH")
	}
	facts, ok := s.CMDB.(releaseRevisionReader)
	if !ok {
		return release, nil, iam.Unavailable
	}
	manifest, err := facts.ReadRevision(ctx, actor, binding.CMDBRevisionID)
	if err != nil {
		return release, nil, err
	}
	if _, _, err = provisionReleaseTargets(release, manifest); err != nil {
		return release, nil, err
	}

	var raw json.RawMessage
	err = s.IAM.Pool.QueryRow(ctx, `SELECT c.resolved FROM kickoff.scenario_provision_check c
	 JOIN kickoff.scenario_release r USING(readiness_id) WHERE r.tenant_id=$1 AND r.release_id=$2`, actor.TenantID, binding.ReleaseID).Scan(&raw)
	if err != nil {
		return release, nil, err
	}
	var frozen provisionResolution
	if err = json.Unmarshal(raw, &frozen); err != nil {
		return release, nil, err
	}
	if len(frozen.Configs) != len(release.Payload.Targets) || frozen.Catalog != release.Payload.ProfileCatalogRevision {
		return release, nil, failure("RELEASE_MANIFEST_MISMATCH")
	}
	if err = s.applyProvisionIPRefs(ctx, actor, release, frozen.Configs); err != nil {
		return release, nil, err
	}
	for i, target := range release.Payload.Targets {
		config := frozen.Configs[i]
		if config.Asset != target.AssetId || config.Ref != target.ResolvedConfigRef ||
			config.Revision != target.ResolvedConfigRevision || config.Profile.ImageID != target.ImageRef ||
			config.Profile.ImageDigest != target.ImageDigest {
			return release, nil, failure("RELEASE_MANIFEST_MISMATCH")
		}
	}
	return release, frozen.Configs, nil
}

func (s *Service) VerifyProvisionRelease(ctx context.Context, p iam.Principal, m cm.CmdbRevisionManifest, id uuid.UUID) ([]uuid.UUID, string, error) {
	release, err := s.provisionRelease(ctx, p, id)
	if err == iam.Missing {
		return nil, "", failure("RELEASE_NOT_PUBLISHED")
	}
	if err != nil {
		return nil, "", err
	}
	return provisionReleaseTargets(release, m)
}

func provisionReleaseTargets(release k.ProvisionInput, m cm.CmdbRevisionManifest) ([]uuid.UUID, string, error) {
	if release.TenantId != m.TenantId || release.ProjectId != m.ProjectId || !sameUUID(release.DeploymentId, m.DeploymentId) ||
		release.CmdbRevisionId != m.CmdbRevision.RevisionId || release.SnapshotHash != m.CmdbRevision.SnapshotHash {
		return nil, "", failure("RELEASE_REVISION_MISMATCH")
	}
	ids := make([]uuid.UUID, 0, len(release.Payload.Targets))
	for _, target := range release.Payload.Targets {
		ids = append(ids, target.AssetId)
	}
	hash := networkDeviceHash(ids)
	if len(ids) == 0 || release.Payload.DeviceSetHash != hash {
		return nil, "", failure("RELEASE_MANIFEST_MISMATCH")
	}
	return ids, hash, nil
}

func (s *Service) provisionReleaseStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	release, err := s.provisionRelease(r.Context(), *iam.Current(r), id)
	if err != nil {
		return err
	}
	var releaseReadiness uuid.UUID
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT readiness_id FROM kickoff.scenario_release WHERE release_id=$1`, id).Scan(&releaseReadiness)
	if err != nil {
		return err
	}
	v, err := s.loadProvision(r, release.ProjectId, release.DeploymentId, nil)
	if err != nil {
		return err
	}
	status := k.KickoffReleaseStatus{ReleaseId: id, Freshness: "current", StaleReasons: []string{}, ChangedSourceRevisionIds: []string{}, UpdatedAt: time.Now().UTC()}
	if v.Scenario.ReadinessId == nil || *v.Scenario.ReadinessId != releaseReadiness {
		status.Freshness = "stale"
		status.StaleReasons = []string{"The installation scenario changed or was revalidated after publication"}
		status.ChangedSourceRevisionIds = []string{v.Scenario.ScenarioRevisionId.String()}
	}
	iam.JSON(w, 200, status)
	return nil
}
