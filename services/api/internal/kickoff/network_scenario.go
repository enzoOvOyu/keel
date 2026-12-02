package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
)

type networkFacts interface {
	releaseRevisionReader
	NetworkDeviceIDs(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) ([]uuid.UUID, error)
}
type networkDraft struct {
	ID, Version     uuid.UUID
	Revision        int64
	Devices         []uuid.UUID
	Preparation     json.RawMessage
	CMDB, Readiness *uuid.UUID
	State           string
	Updated         time.Time
}

func (s *Service) loadNetwork(r *http.Request, p uuid.UUID, d *uuid.UUID, tx pgx.Tx) (v networkDraft, err error) {
	prep := k.KickoffFabricPreparation{ScenarioKey: "fabric", DeviceIds: []uuid.UUID{}, AddressDomainIds: []uuid.UUID{}, SourceNetworkFactRefs: []uuid.UUID{}}
	v = networkDraft{ID: uuid.NewSHA1(p, []byte("fabric:"+uuidText(d))), Version: uuid.NewSHA1(p, []byte("fabric:initial:"+uuidText(d))), Revision: 1, Devices: []uuid.UUID{}, Preparation: marsh(prep), State: "not_started", Updated: time.Now().UTC()}
	query := `SELECT scenario_id,scenario_revision_id,revision,device_ids,preparation,cmdb_revision_id,readiness_id,state,updated_at FROM kickoff.scenario_network WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid`
	if tx != nil {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.String()+":network-scenario:"+uuidText(d)); e != nil {
			return v, e
		}
		err = tx.QueryRow(r.Context(), query+` FOR UPDATE`, iam.Current(r).TenantID, p, d).Scan(&v.ID, &v.Version, &v.Revision, &v.Devices, &v.Preparation, &v.CMDB, &v.Readiness, &v.State, &v.Updated)
	} else {
		err = s.IAM.Pool.QueryRow(r.Context(), query, iam.Current(r).TenantID, p, d).Scan(&v.ID, &v.Version, &v.Revision, &v.Devices, &v.Preparation, &v.CMDB, &v.Readiness, &v.State, &v.Updated)
	}
	if err == pgx.ErrNoRows {
		err = nil
	}
	return
}
func networkDraftJSON(v networkDraft, p uuid.UUID, d *uuid.UUID) k.KickoffScenario {
	return k.KickoffScenario{Scope: k.KickoffScope{ProjectId: p, DeploymentId: d}, ScenarioKey: "fabric", ScenarioRevisionId: v.Version, Revision: v.Revision, State: k.KickoffScenarioState(v.State), CmdbRevisionId: v.CMDB, ReadinessId: v.Readiness, PublicationState: "not_started", UpdatedAt: v.Updated}
}
func (s *Service) networkScenario(w http.ResponseWriter, r *http.Request) error {
	p, d, err := queryScope(r)
	if err != nil {
		return err
	}
	permission := "kickoff.scenario.read"
	if r.Method != "GET" {
		permission = "kickoff.scenario.prepare"
	}
	if err = s.scope(r, s.IAM.Pool, p, d, permission); err != nil {
		return err
	}
	if r.Method == "POST" {
		return s.validateNetwork(w, r, p, d)
	}
	if r.Method == "PATCH" {
		var in k.KickoffScenarioPatch
		if iam.Decode(r, &in) != nil {
			return iam.Invalid
		}
		prep, err := in.Preparation.AsKickoffFabricPreparation()
		if err != nil || prep.ScenarioKey != "fabric" || len(prep.DeviceIds) > 200 {
			return iam.Invalid
		}
		if prep.NetworkProfileRevisionId != nil || prep.IpPlanDraftId != nil || len(prep.AddressDomainIds) > 0 || len(prep.SourceNetworkFactRefs) > 0 {
			return &iam.Failure{Status: 422, Code: "NETWORK_INPUT_SECTION_UNAVAILABLE", Message: "IP Plan and source network fact preparation are not implemented yet; device-only planning remains available"}
		}
		_, raw, err := s.writeResponse(r, "network_patch", map[string]any{"project_id": p, "deployment_id": d, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
			v, err := s.loadNetwork(r, p, d, tx)
			if err != nil {
				return v.ID, nil, err
			}
			if v.Revision != in.ExpectedRevision {
				return v.ID, nil, iam.Conflict
			}
			ids := map[uuid.UUID]bool{}
			for _, id := range v.Devices {
				ids[id] = true
			}
			for _, id := range prep.DeviceIds {
				if id == uuid.Nil {
					return v.ID, nil, iam.Invalid
				}
				ids[id] = true
			}
			if in.RemoveAssetIds != nil {
				for _, id := range *in.RemoveAssetIds {
					delete(ids, id)
				}
			}
			v.Devices = []uuid.UUID{}
			for id := range ids {
				v.Devices = append(v.Devices, id)
			}
			sort.Slice(v.Devices, func(i, j int) bool { return v.Devices[i].String() < v.Devices[j].String() })
			v.Version = uuid.New()
			v.Revision++
			prep.DeviceIds = v.Devices
			v.Preparation = marsh(prep)
			v.State = "preparing"
			v.CMDB = nil
			v.Readiness = nil
			v.Updated = time.Now().UTC()
			if err = s.saveNetwork(r, tx, p, d, v); err != nil {
				return v.ID, nil, err
			}
			return v.ID, marsh(networkDraftJSON(v, p, d)), nil
		})
		if err != nil {
			return err
		}
		iam.JSON(w, 200, raw)
		return nil
	}
	v, err := s.loadNetwork(r, p, d, nil)
	if err != nil {
		return err
	}
	if strings.HasSuffix(r.URL.Path, "/readiness/results") {
		id, e := uuid.Parse(r.URL.Query().Get("readiness_id"))
		if e != nil {
			return iam.Invalid
		}
		var exists bool
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.scenario_network_check WHERE readiness_id=$1 AND scenario_id=$2)`, id, v.ID).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return iam.Missing
		}
		iam.JSON(w, 200, map[string]any{"items": []any{}, "has_more": false, "next_cursor": nil})
		return nil
	}
	if strings.HasSuffix(r.URL.Path, "/readiness") {
		if v.Readiness == nil {
			return iam.Missing
		}
		version, err := uuid.Parse(r.URL.Query().Get("scenario_revision_id"))
		if err != nil {
			return iam.Invalid
		}
		return s.one(w, r, `SELECT payload FROM kickoff.scenario_network_check WHERE readiness_id=$1 AND scenario_revision_id=$2`, v.Readiness, version)
	}
	if strings.HasSuffix(r.URL.Path, "/preparation") {
		version, e := uuid.Parse(r.URL.Query().Get("scenario_revision_id"))
		if e != nil {
			return iam.Invalid
		}
		var raw json.RawMessage
		var ids []uuid.UUID
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT preparation,device_ids FROM kickoff.scenario_network_version WHERE scenario_id=$1 AND scenario_revision_id=$2`, v.ID, version).Scan(&raw, &ids); e != nil {
			return e
		}
		after, limit, finger, e := pageCursor(r)
		if e != nil {
			return e
		}
		page := []uuid.UUID{}
		for _, id := range ids {
			if id.String() > after {
				page = append(page, id)
			}
		}
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		var prep k.KickoffFabricPreparation
		if e = json.Unmarshal(raw, &prep); e != nil {
			return e
		}
		prep.DeviceIds = page
		var next *string
		if more {
			value := base64.RawURLEncoding.EncodeToString([]byte(finger + ":" + page[len(page)-1].String()))
			next = &value
		}
		iam.JSON(w, 200, map[string]any{"scenario_revision_id": version, "items": []k.KickoffFabricPreparation{prep}, "has_more": more, "next_cursor": next})
		return nil
	}
	out := networkDraftJSON(v, p, d)
	var release *uuid.UUID
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT release_id FROM kickoff.scenario_release WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND scenario_key='fabric' AND scenario_revision_id=$4 ORDER BY created_at DESC LIMIT 1`, iam.Current(r).TenantID, p, d, v.Version).Scan(&release)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if release != nil {
		out.CurrentReleaseId = release
		out.PublicationState = "published"
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) saveNetwork(r *http.Request, tx pgx.Tx, p uuid.UUID, d *uuid.UUID, v networkDraft) error {
	_, err := tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_network(scenario_id,tenant_id,project_id,deployment_id,revision,scenario_revision_id,device_ids,preparation,cmdb_revision_id,readiness_id,state,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT(scenario_id) DO UPDATE SET revision=excluded.revision,scenario_revision_id=excluded.scenario_revision_id,device_ids=excluded.device_ids,preparation=excluded.preparation,cmdb_revision_id=excluded.cmdb_revision_id,readiness_id=excluded.readiness_id,state=excluded.state,updated_at=excluded.updated_at`, v.ID, iam.Current(r).TenantID, p, d, v.Revision, v.Version, v.Devices, v.Preparation, v.CMDB, v.Readiness, v.State, v.Updated)
	if err != nil {
		return err
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_network_version(scenario_revision_id,scenario_id,device_ids,preparation) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, v.Version, v.ID, v.Devices, v.Preparation)
	return err
}
func (s *Service) validateNetwork(w http.ResponseWriter, r *http.Request, p uuid.UUID, d *uuid.UUID) error {
	var in k.KickoffValidateScenario
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}

	reader, ok := s.CMDB.(networkFacts)
	if !ok {
		return iam.Unavailable
	}
	manifest, err := reader.ReadRevision(r.Context(), *iam.Current(r), in.CmdbRevisionId)
	if err != nil {
		return err
	}
	if manifest.ProjectId != p || !sameUUID(manifest.DeploymentId, d) {
		return iam.Missing
	}
	// 固定快照的成员读取在打开写事务前完成。写入时再次核对草稿版本。
	draft, err := s.loadNetwork(r, p, d, nil)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	var devicesErr error
	if draft.Revision == in.ExpectedRevision {
		selected := draft.Devices
		mode, err := readProjectMode(r.Context(), s.IAM.Pool, p)
		if err != nil {
			return err
		}
		if mode.Mode != nil && *mode.Mode == "interactive_engineering" {
			// 交互式方案以固定快照为准。保留主机对端供端接取数，实施设备沿 Fabric 设备投影筛选。
			selected = nil
		}
		ids, devicesErr = reader.NetworkDeviceIDs(r.Context(), *iam.Current(r), in.CmdbRevisionId, selected)
	}
	_, raw, err := s.writeResponse(r, "network_validate", map[string]any{"project": p, "deployment": d, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		v, err := s.loadNetwork(r, p, d, tx)
		if err != nil {
			return v.ID, nil, err
		}
		if v.Revision != in.ExpectedRevision || v.Version != draft.Version {
			return v.ID, nil, iam.Conflict
		}
		if devicesErr != nil {
			return v.ID, nil, devicesErr
		}
		if len(ids) == 0 {
			return v.ID, nil, &iam.Failure{Status: 422, Code: "NO_REGISTERED_DEVICES", Message: "The selected CMDB snapshot has no registered devices"}
		}
		v.CMDB = &in.CmdbRevisionId
		id := uuid.New()
		v.Readiness = &id
		v.State = "ready"
		v.Updated = time.Now().UTC()
		if err = s.saveNetwork(r, tx, p, d, v); err != nil {
			return v.ID, nil, err
		}
		out := k.KickoffReadiness{ReadinessId: id, Scope: k.KickoffScope{ProjectId: p, DeploymentId: d}, ScenarioKey: "fabric", ScenarioRevisionId: v.Version, CmdbRevisionId: in.CmdbRevisionId, RuleRevision: "network-input-v1", State: "ready", CalculatedAt: v.Updated, SourceRevisionIds: manifest.SourceRevisionIds, DependencyReleaseIds: []uuid.UUID{}}
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_network_check(readiness_id,scenario_id,scenario_revision_id,cmdb_revision_id,device_ids,device_set_hash,payload) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, v.ID, v.Version, in.CmdbRevisionId, ids, networkDeviceHash(ids), marsh(out))
		return id, marsh(out), err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, raw)
	return nil
}
func networkDeviceHash(ids []uuid.UUID) string {
	sorted := append([]uuid.UUID{}, ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].String() < sorted[j].String() })
	sum := sha256.Sum256(marsh(sorted))
	return hex.EncodeToString(sum[:])
}

func (s *Service) publishNetwork(w http.ResponseWriter, r *http.Request) error {
	p, d, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, p, d, "kickoff.release.publish"); err != nil {
		return err
	}
	var in k.KickoffPublish
	if iam.Decode(r, &in) != nil || in.Reason == "" || in.IpPlanRevisionId != nil || len(deref(in.IpPlanRevisionIds)) > 0 || len(in.AcknowledgedWarningIds) > 0 {
		return iam.Invalid
	}
	reader, ok := s.CMDB.(networkFacts)
	if !ok {
		return iam.Unavailable
	}
	m, err := reader.ReadRevision(r.Context(), *iam.Current(r), in.CmdbRevisionId)
	if err != nil {
		return err
	}
	if m.ProjectId != p || !sameUUID(m.DeploymentId, d) {
		return iam.Missing
	}
	_, raw, err := s.writeResponse(r, "publish_network", map[string]any{"project": p, "deployment": d, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		v, err := s.loadNetwork(r, p, d, tx)
		if err != nil {
			return v.ID, nil, err
		}
		if v.Revision != in.ExpectedRevision || v.Version != in.ScenarioRevisionId || v.Readiness == nil || *v.Readiness != in.ReadinessId || v.CMDB == nil || *v.CMDB != in.CmdbRevisionId {
			return v.ID, nil, iam.Conflict
		}
		var hash string
		var ids []uuid.UUID
		if err = tx.QueryRow(r.Context(), `SELECT device_ids,device_set_hash FROM kickoff.scenario_network_check WHERE readiness_id=$1 AND scenario_revision_id=$2 AND cmdb_revision_id=$3`, in.ReadinessId, v.Version, in.CmdbRevisionId).Scan(&ids, &hash); err != nil {
			return v.ID, nil, err
		}
		if hash != networkDeviceHash(ids) {
			return v.ID, nil, failure("RELEASE_MANIFEST_MISMATCH")
		}
		var oldID uuid.UUID
		var old json.RawMessage
		err = tx.QueryRow(r.Context(), `SELECT release_id,payload FROM kickoff.scenario_release WHERE scenario_revision_id=$1 AND readiness_id=$2 AND cmdb_revision_id=$3`, v.Version, in.ReadinessId, in.CmdbRevisionId).Scan(&oldID, &old)
		if err == nil {
			return oldID, old, nil
		}
		if err != pgx.ErrNoRows {
			return v.ID, nil, err
		}
		id := uuid.New()
		out := k.NetworkInput{ReleaseId: id, ReleaseType: "network_input", SchemaVersion: "1.0.0", TenantId: *iam.Current(r).TenantID, ProjectId: p, DeploymentId: d, SourceModule: "kickoff", SourceObjectId: v.ID, CmdbRevisionId: in.CmdbRevisionId, SnapshotHash: m.CmdbRevision.SnapshotHash, CreatedAt: time.Now().UTC(), CreatedBy: iam.Current(r).UserID, SourceRevisionIds: append(append([]string{}, m.SourceRevisionIds...), v.Version.String()), ProvenanceRefs: []string{"kickoff/readiness/" + in.ReadinessId.String()}}
		out.Payload.DeviceSetHash = hash
		if err := s.loadCommittedNetworks(r, tx, p, d, m, in.CmdbRevisionId, &out); err != nil {
			return id, nil, err
		}
		policy, err := implementationParameters(r.Context(), tx, *iam.Current(r), p, d, in.CmdbRevisionId)
		if err != nil {
			return id, nil, err
		}
		if policy.RevisionId != nil {
			if err = checkReleasedNetworks(policy, out); err != nil {
				return id, nil, err
			}
			policy.HostSettings = []k.KickoffHostSetting{}
			out.Payload.ImplementationParameters = &policy
			out.SourceRevisionIds = append(out.SourceRevisionIds, policy.RevisionId.String())
		}
		out.ReadinessSummary.State = "ready"
		out.ReadinessSummary.WarningRefs = []string{}
		raw := marsh(out)
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_release(release_id,tenant_id,project_id,deployment_id,scenario_key,scenario_revision_id,readiness_id,cmdb_revision_id,payload) VALUES($1,$2,$3,$4,'fabric',$5,$6,$7,$8)`, id, out.TenantId, p, d, v.Version, in.ReadinessId, in.CmdbRevisionId, raw)
		return id, raw, err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, raw)
	return nil
}
func (s *Service) networkRelease(ctx context.Context, p iam.Principal, id uuid.UUID) (out k.NetworkInput, err error) {
	var raw json.RawMessage
	err = s.IAM.Pool.QueryRow(ctx, `SELECT payload FROM kickoff.scenario_release WHERE release_id=$1 AND tenant_id=$2 AND scenario_key='fabric'`, id, p.TenantID).Scan(&raw)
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

// ReadNetworkPlanning consumes the released storage intent and the exact committed
// generator solution. A spare-only derivative retains the original revision in its immutable ancestry.
func (s *Service) ReadNetworkPlanning(ctx context.Context, actor iam.Principal, binding ports.ReleaseBinding) ([]k.StorageNetworkHandoff, *k.KickoffPlanningSolution, error) {
	release, err := s.networkRelease(ctx, actor, binding.ReleaseID)
	if err != nil {
		return nil, nil, err
	}
	if release.CmdbRevisionId != binding.CMDBRevisionID || release.ProjectId != binding.Scope.ProjectId ||
		!sameUUID(release.DeploymentId, binding.Scope.DeploymentId) || !sameUUID(release.Payload.IpPlanRevisionId, binding.IPPlanRevisionID) {
		return nil, nil, failure("RELEASE_REVISION_MISMATCH")
	}
	storage := deref(release.Payload.StorageNetworks)
	var raw json.RawMessage
	err = s.IAM.Pool.QueryRow(ctx, `SELECT jsonb_build_object(
        'compute_units',solution.value->'compute_units',
        'effective_storage_requirements',solution.value->'effective_storage_requirements',
        'compute_networks',solution.value->'compute_networks',
        'effective_network_requirements',solution.value->'effective_network_requirements')
	  FROM kickoff.import_job job JOIN kickoff.planning_run run ON run.staging_import_id=job.import_id
	  CROSS JOIN LATERAL jsonb_array_elements(run.solutions) solution
	  WHERE job.tenant_id=$1 AND job.project_id=$2 AND job.deployment_id IS NOT DISTINCT FROM $3::uuid
	    AND job.import_id::text=ANY($4) AND (job.versions->>'committed_cmdb_revision_id'=$5
          OR job.versions->>'committed_cmdb_revision_id'=ANY($4))
	    AND job.state='completed' AND run.staging_state='succeeded'
	    AND solution.value->>'solution_key'=run.staged_solution
	  ORDER BY run.created_at DESC,run.generation_id DESC LIMIT 1`,
		release.TenantId, release.ProjectId, release.DeploymentId, release.SourceRevisionIds, release.CmdbRevisionId.String()).Scan(&raw)
	if err == pgx.ErrNoRows || err == nil && len(raw) == 0 {
		if release.Payload.ComputeNetworks != nil || release.Payload.ImplementationParameters != nil {
			return storage, &k.KickoffPlanningSolution{ComputeNetworks: release.Payload.ComputeNetworks, ImplementationParameters: release.Payload.ImplementationParameters}, nil
		}
		return storage, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var plan k.KickoffPlanningSolution
	if err = json.Unmarshal(raw, &plan); err != nil {
		return nil, nil, err
	}
	if release.Payload.ComputeNetworks != nil {
		plan.ComputeNetworks = release.Payload.ComputeNetworks
	}
	plan.ImplementationParameters = release.Payload.ImplementationParameters
	byGroup := make(map[string]int, len(storage))
	for i, group := range storage {
		byGroup[group.NetworkGroup] = i
	}
	for _, group := range deref(plan.EffectiveStorageRequirements) {
		i, ok := byGroup[group.NetworkGroup]
		if !ok {
			i = len(storage)
			storage = append(storage, k.StorageNetworkHandoff{NetworkGroup: group.NetworkGroup})
			byGroup[group.NetworkGroup] = i
		}
		entry := &storage[i]
		if entry.Mode == nil {
			mode := k.StorageNetworkHandoffMode(group.Mode)
			entry.Mode = &mode
		}
		if entry.Intent == nil {
			entry.Intent = group.Intent
		}
		if entry.MinimumHostGbps == nil {
			entry.MinimumHostGbps = group.MinimumHostGbps
		}
		if entry.MinimumMemberCount == nil {
			entry.MinimumMemberCount = group.MinimumMemberCount
		}
		if entry.AggregateReadGbps == nil {
			entry.AggregateReadGbps = group.AggregateReadGbps
		}
		if entry.AggregateWriteGbps == nil {
			entry.AggregateWriteGbps = group.AggregateWriteGbps
		}
	}
	return storage, &plan, nil
}

func (s *Service) VerifyFabricRelease(ctx context.Context, p iam.Principal, m cm.CmdbRevisionManifest, id uuid.UUID, ip *uuid.UUID) ([]uuid.UUID, string, error) {
	release, err := s.networkRelease(ctx, p, id)
	if err != nil {
		return nil, "", err
	}
	if release.CmdbRevisionId != m.CmdbRevision.RevisionId || release.ProjectId != m.ProjectId || !sameUUID(release.DeploymentId, m.DeploymentId) || release.SnapshotHash != m.CmdbRevision.SnapshotHash || !sameUUID(release.Payload.IpPlanRevisionId, ip) {
		return nil, "", failure("RELEASE_REVISION_MISMATCH")
	}
	var ids []uuid.UUID
	var hash string
	err = s.IAM.Pool.QueryRow(ctx, `SELECT device_ids,device_set_hash FROM kickoff.scenario_network_check c JOIN kickoff.scenario_release r USING(readiness_id) WHERE r.release_id=$1`, id).Scan(&ids, &hash)
	if err == nil && (hash != release.Payload.DeviceSetHash || networkDeviceHash(ids) != hash) {
		err = failure("RELEASE_MANIFEST_MISMATCH")
	}
	return ids, hash, err
}
func (s *Service) releaseScenarioKey(ctx context.Context, p iam.Principal, id uuid.UUID) (string, error) {
	var key string
	err := s.IAM.Pool.QueryRow(ctx, `SELECT scenario_key FROM kickoff.scenario_release WHERE release_id=$1 AND tenant_id=$2`, id, p.TenantID).Scan(&key)
	if err == pgx.ErrNoRows {
		return "", iam.Missing
	}
	return key, err
}
func (s *Service) networkReleaseStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	out, err := s.networkRelease(r.Context(), *iam.Current(r), id)
	if err != nil {
		return err
	}
	var version uuid.UUID
	var revision *uuid.UUID
	if err = s.IAM.Pool.QueryRow(r.Context(), `SELECT scenario_revision_id,cmdb_revision_id FROM kickoff.scenario_network WHERE scenario_id=$1`, out.SourceObjectId).Scan(&version, &revision); err != nil {
		return err
	}
	status := k.KickoffReleaseStatus{ReleaseId: id, Freshness: "current", StaleReasons: []string{}, ChangedSourceRevisionIds: []string{}, UpdatedAt: time.Now().UTC()}
	found := false
	for _, v := range out.SourceRevisionIds {
		if v == version.String() {
			found = true
		}
	}
	if !found || revision == nil || *revision != out.CmdbRevisionId {
		status.Freshness = "stale"
		status.StaleReasons = []string{"Network scenario input changed since publication"}
		status.ChangedSourceRevisionIds = []string{version.String()}
	}
	iam.JSON(w, 200, status)
	return nil
}
func (s *Service) recordNetworkReceipt(ctx context.Context, p iam.Principal, key string, in k.ConsumerReceipt) error {
	if key == "" || !in.ConsumptionStatus.Valid() {
		return iam.Invalid
	}
	release, err := s.networkRelease(ctx, p, in.ReleaseId)
	if err != nil {
		return err
	}
	if in.ConsumedRevision != release.CmdbRevisionId {
		return failure("RELEASE_BINDING_MISMATCH")
	}
	_, err = s.ReadPublished(ctx, p, ports.ReleaseBinding{Scope: k.KickoffScope{ProjectId: release.ProjectId, DeploymentId: release.DeploymentId}, Consumer: "fabric", ReleaseID: release.ReleaseId, CMDBRevisionID: release.CmdbRevisionId, IPPlanRevisionID: release.Payload.IpPlanRevisionId})
	if err != nil {
		return err
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, release.ReleaseId.String()+":fabric:"+key); err != nil {
		return err
	}
	var old json.RawMessage
	err = tx.QueryRow(ctx, `SELECT payload FROM kickoff.consumer_receipt WHERE release_id=$1 AND consumer_module='fabric' AND idempotency_key=$2`, in.ReleaseId, key).Scan(&old)
	if err == nil {
		if string(old) != string(marsh(in)) {
			var previous k.ConsumerReceipt
			if json.Unmarshal(old, &previous) != nil || string(marsh(previous)) != string(marsh(in)) {
				return failure("IDEMPOTENCY_CONFLICT")
			}
		}
		return tx.Commit(ctx)
	}
	if err != pgx.ErrNoRows {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO kickoff.consumer_receipt(receipt_id,release_id,consumer_module,idempotency_key,payload) VALUES($1,$2,'fabric',$3,$4)`, uuid.New(), in.ReleaseId, key, marsh(in))
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) loadCommittedNetworks(r *http.Request, db parameterReader, p uuid.UUID, d *uuid.UUID, m cm.CmdbRevisionManifest, revision uuid.UUID, out *k.NetworkInput) error {
	// Bind the storage intent to the generation actually committed to this CMDB revision.
	// A later draft edit must never change the release handed to Fabric.
	var storageRaw, computeRaw []byte
	err := db.QueryRow(r.Context(), `SELECT coalesce(solution.value->'effective_storage_requirements', run.matched_input->'site_constraints'->'storage_groups'), solution.value->'compute_networks'
          FROM kickoff.import_job job
          JOIN kickoff.planning_run run ON run.staging_import_id=job.import_id
          CROSS JOIN LATERAL jsonb_array_elements(run.solutions) solution
          WHERE solution.value->>'solution_key'=run.staged_solution AND job.tenant_id=$1 AND job.project_id=$2 AND job.deployment_id IS NOT DISTINCT FROM $3::uuid
            AND job.import_id::text=ANY($4) AND job.state='completed' AND run.staging_state='succeeded'
            AND (job.versions->>'committed_cmdb_revision_id'=$5 OR job.versions->>'committed_cmdb_revision_id'=ANY($4))
          ORDER BY (job.versions->>'committed_cmdb_revision_id'=$5) DESC NULLS LAST, run.created_at DESC
          LIMIT 1`,
		iam.Current(r).TenantID, p, d, m.SourceRevisionIds, revision.String()).Scan(&storageRaw, &computeRaw)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if len(computeRaw) > 0 {
		if err = json.Unmarshal(computeRaw, &out.Payload.ComputeNetworks); err != nil {
			return err
		}
	}
	if out.Payload.ComputeNetworks != nil {
		for i := range *out.Payload.ComputeNetworks {
			g := &(*out.Payload.ComputeNetworks)[i]
			if g.Technology == "roce" {
				v := 2
				g.RoceVersion = &v
			}
		}
	}
	if len(storageRaw) > 0 {
		var storage []k.KickoffSiteStorageGroup
		if err = json.Unmarshal(storageRaw, &storage); err != nil {
			return err
		}
		var handoff []k.StorageNetworkHandoff
		for _, group := range storage {
			if group.Intent != nil && group.Intent.Transport == "roce" {
				v := 2
				group.Intent.RoceVersion = &v
			}
			if group.Mode == "converged" || group.Mode == "dedicated" && group.Intent != nil {
				mode := k.StorageNetworkHandoffMode(group.Mode)
				handoff = append(handoff, k.StorageNetworkHandoff{
					NetworkGroup: group.NetworkGroup, Mode: &mode, Intent: group.Intent,
					MinimumHostGbps: group.MinimumHostGbps, MinimumMemberCount: group.MinimumMemberCount,
					AggregateReadGbps: group.AggregateReadGbps, AggregateWriteGbps: group.AggregateWriteGbps,
				})
			}
		}
		if len(handoff) > 0 {
			out.Payload.StorageNetworks = &handoff
		}
	}

	return nil
}
