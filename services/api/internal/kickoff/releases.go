package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	c "keel/services/api/internal/kickoffclient"
)

type releaseRevisionReader interface {
	ReadRevision(context.Context, iam.Principal, uuid.UUID) (cm.CmdbRevisionManifest, error)
}

func (s *Service) publishScenario(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("scenarioKey") == "fabric" {
		return s.publishNetwork(w, r)
	}
	if r.PathValue("scenarioKey") == "provisioning" {
		return s.publishProvision(w, r)
	}
	if r.PathValue("scenarioKey") != "topology" {
		return &iam.Failure{Status: 422, Code: "SCENARIO_PUBLICATION_UNSUPPORTED", Message: "Only the implemented Topology planning scenario can be published"}
	}
	project, dep, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, dep, "kickoff.release.publish"); err != nil {
		return err
	}
	var in c.KickoffPublish
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if in.ExpectedRevision < 1 || in.ReadinessId == uuid.Nil || in.ScenarioRevisionId == uuid.Nil || in.CmdbRevisionId == uuid.Nil || in.IpPlanRevisionId != nil || len(deref(in.IpPlanRevisionIds)) > 0 || in.Reason == "" {
		return iam.Invalid
	}
	adapter, ok := s.CMDB.(releaseRevisionReader)
	if !ok {
		return iam.Unavailable
	}
	manifest, err := adapter.ReadRevision(r.Context(), *iam.Current(r), in.CmdbRevisionId)
	if err != nil {
		return err
	}
	if manifest.ProjectId != project || !sameUUID(manifest.DeploymentId, dep) {
		return iam.Missing
	}
	_, raw, err := s.writeResponse(r, "publish_topology", map[string]any{"project": project, "deployment": dep, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if err := s.scope(r, tx, project, dep, "kickoff.release.publish"); err != nil {
			return uuid.Nil, nil, err
		}
		v, err := s.loadTopology(r, project, dep, tx)
		if err != nil {
			return v.ID, nil, err
		}
		if v.Revision != in.ExpectedRevision || v.Version != in.ScenarioRevisionId || v.Readiness == nil || *v.Readiness != in.ReadinessId || v.CMDB == nil || *v.CMDB != in.CmdbRevisionId {
			return v.ID, nil, iam.Conflict
		}
		var check struct {
			Blocking int    `json:"blocking_count"`
			State    string `json:"state"`
		}
		var checkRaw json.RawMessage
		if err = tx.QueryRow(r.Context(), `SELECT payload FROM kickoff.scenario_topology_check WHERE readiness_id=$1 AND scenario_revision_id=$2 AND cmdb_revision_id=$3`, in.ReadinessId, in.ScenarioRevisionId, in.CmdbRevisionId).Scan(&checkRaw); err != nil {
			return v.ID, nil, err
		}
		if err = json.Unmarshal(checkRaw, &check); err != nil {
			return v.ID, nil, err
		}
		if check.Blocking > 0 || check.State == "blocked" {
			return v.ID, nil, failure("SCENARIO_NOT_READY")
		}
		warnings := map[uuid.UUID]bool{}
		rows, err := tx.Query(r.Context(), `SELECT result_id FROM kickoff.scenario_topology_issue WHERE readiness_id=$1 AND payload->>'severity'='warning' AND coalesce(payload#>>'{preparation_context,input_state}','')<>'contract_unavailable'`, in.ReadinessId)
		if err != nil {
			return v.ID, nil, err
		}
		for rows.Next() {
			var id uuid.UUID
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return v.ID, nil, err
			}
			warnings[id] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return v.ID, nil, err
		}
		ack := map[uuid.UUID]bool{}
		for _, id := range in.AcknowledgedWarningIds {
			if !warnings[id] || ack[id] {
				return v.ID, nil, iam.Invalid
			}
			ack[id] = true
		}
		if len(ack) != len(warnings) {
			return v.ID, nil, failure("WARNING_ACKNOWLEDGEMENT_REQUIRED")
		}
		members := append([]uuid.UUID{}, v.Assets...)
		sort.Slice(members, func(i, j int) bool { return members[i].String() < members[j].String() })
		digest := sha256.Sum256(marsh(members))
		if hex.EncodeToString(digest[:]) != manifest.AssetSetHash {
			return v.ID, nil, failure("SCENARIO_REVISION_MEMBERSHIP_MISMATCH")
		}
		// Readiness was computed over this exact immutable member manifest. Recheck current
		// access through the owner service, without querying CMDB's private tables.
		if err = s.checkTopologyMembers(r, project, dep, v.Assets); err != nil {
			return v.ID, nil, err
		}
		var previous json.RawMessage
		var previousID uuid.UUID
		err = tx.QueryRow(r.Context(), `SELECT release_id,payload FROM kickoff.scenario_release WHERE scenario_revision_id=$1 AND readiness_id=$2 AND cmdb_revision_id=$3`, v.Version, in.ReadinessId, in.CmdbRevisionId).Scan(&previousID, &previous)
		if err == nil {
			return previousID, previous, nil
		}
		if err != pgx.ErrNoRows {
			return v.ID, nil, err
		}
		id := uuid.New()
		out := c.TopologyInput{ReleaseId: id, ReleaseType: "topology_input", SchemaVersion: "1.0.0", TenantId: *iam.Current(r).TenantID, ProjectId: project, DeploymentId: dep, SourceModule: "kickoff", SourceObjectId: v.ID, CmdbRevisionId: in.CmdbRevisionId, SnapshotHash: manifest.CmdbRevision.SnapshotHash, CreatedAt: time.Now().UTC(), CreatedBy: iam.Current(r).UserID, SourceRevisionIds: append([]string{}, manifest.SourceRevisionIds...), ProvenanceRefs: []string{"kickoff/readiness/" + in.ReadinessId.String()}}
		sources := map[string]bool{}
		for _, source := range out.SourceRevisionIds {
			sources[source] = true
		}
		sources[v.Version.String()] = true
		out.SourceRevisionIds = []string{}
		for source := range sources {
			out.SourceRevisionIds = append(out.SourceRevisionIds, source)
		}
		sort.Strings(out.SourceRevisionIds)
		out.Payload.AssetSetHash = manifest.AssetSetHash
		out.ReadinessSummary.State = "ready"
		out.ReadinessSummary.WarningRefs = []string{}
		for id := range warnings {
			out.ReadinessSummary.WarningRefs = append(out.ReadinessSummary.WarningRefs, id.String())
		}
		sort.Strings(out.ReadinessSummary.WarningRefs)
		if len(warnings) > 0 {
			out.ReadinessSummary.State = "ready_with_warnings"
		}
		raw := marsh(out)
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_release(release_id,tenant_id,project_id,deployment_id,scenario_key,scenario_revision_id,readiness_id,cmdb_revision_id,payload) VALUES($1,$2,$3,$4,'topology',$5,$6,$7,$8)`, id, out.TenantId, project, dep, v.Version, in.ReadinessId, in.CmdbRevisionId, raw)
		return id, raw, err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, raw)
	return nil
}
func (s *Service) releaseAccess(ctx context.Context, p iam.Principal, id uuid.UUID) (c.TopologyInput, error) {
	var out c.TopologyInput
	var raw json.RawMessage
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT payload FROM kickoff.scenario_release WHERE release_id=$1 AND tenant_id=$2 AND scenario_key='topology'`, id, p.TenantID).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return out, iam.Missing
		}
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, out.ProjectId, out.DeploymentId, "kickoff.scenario.read", false); err != nil {
		return out, err
	}
	return out, nil
}
func (s *Service) getRelease(w http.ResponseWriter, r *http.Request) error {
	id, err := iam.ID(r, "releaseId")
	if err != nil {
		return err
	}
	if key, e := s.releaseScenarioKey(r.Context(), *iam.Current(r), id); e != nil {
		return e
	} else if key == "fabric" {
		out, e := s.networkRelease(r.Context(), *iam.Current(r), id)
		if e != nil {
			return e
		}
		iam.EngineeringAudit(r, &out.ProjectId, out.DeploymentId)
		iam.JSON(w, 200, out)
		return nil
	} else if key == "provisioning" {
		out, e := s.provisionRelease(r.Context(), *iam.Current(r), id)
		if e != nil {
			return e
		}
		iam.EngineeringAudit(r, &out.ProjectId, out.DeploymentId)
		iam.JSON(w, 200, out)
		return nil
	}
	out, err := s.releaseAccess(r.Context(), *iam.Current(r), id)
	if err != nil {
		return err
	}
	iam.EngineeringAudit(r, &out.ProjectId, out.DeploymentId)
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) listReleases(w http.ResponseWriter, r *http.Request) error {
	project, dep, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, dep, "kickoff.scenario.read"); err != nil {
		return err
	}
	key := r.PathValue("scenarioKey")
	if key != "topology" && key != "fabric" && key != "provisioning" {
		return iam.Invalid
	}
	var revision *uuid.UUID
	if raw := r.URL.Query().Get("cmdb_revision_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return iam.Invalid
		}
		revision = &id
	}
	return s.page(w, r, `SELECT payload,release_id::text FROM kickoff.scenario_release WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND scenario_key=$4 AND ($5::uuid IS NULL OR cmdb_revision_id=$5) AND ($6='' OR release_id::text>$6) ORDER BY release_id LIMIT $7`, iam.Current(r).TenantID, project, dep, key, revision)
}
func (s *Service) releaseStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := iam.ID(r, "releaseId")
	if err != nil {
		return err
	}
	if key, e := s.releaseScenarioKey(r.Context(), *iam.Current(r), id); e != nil {
		return e
	} else if key == "fabric" {
		return s.networkReleaseStatus(w, r, id)
	} else if key == "provisioning" {
		return s.provisionReleaseStatus(w, r, id)
	}
	out, err := s.releaseAccess(r.Context(), *iam.Current(r), id)
	if err != nil {
		return err
	}
	var version uuid.UUID
	var revision *uuid.UUID
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT scenario_revision_id,cmdb_revision_id FROM kickoff.scenario_topology WHERE scenario_id=$1`, out.SourceObjectId).Scan(&version, &revision)
	if err != nil {
		return err
	}
	status := c.KickoffReleaseStatus{ReleaseId: id, Freshness: "unknown", StaleReasons: []string{}, ChangedSourceRevisionIds: []string{}, UpdatedAt: time.Now().UTC()}
	pinned := false
	for _, source := range out.SourceRevisionIds {
		if source == version.String() {
			pinned = true
		}
	}
	if !pinned || revision == nil || *revision != out.CmdbRevisionId {
		status.Freshness = "stale"
		status.StaleReasons = []string{"Scenario dependencies changed since publication"}
		status.ChangedSourceRevisionIds = []string{version.String()}
	}
	// Same authoring revision proves no scenario change, not that live CMDB facts stayed unchanged.
	iam.JSON(w, 200, status)
	return nil
}
func (s *Service) releaseConsumers(w http.ResponseWriter, r *http.Request) error {
	id, err := iam.ID(r, "releaseId")
	if err != nil {
		return err
	}
	if key, e := s.releaseScenarioKey(r.Context(), *iam.Current(r), id); e != nil {
		return e
	} else if key == "fabric" {
		if _, err = s.networkRelease(r.Context(), *iam.Current(r), id); err != nil {
			return err
		}
	} else if key == "provisioning" {
		if _, err = s.provisionRelease(r.Context(), *iam.Current(r), id); err != nil {
			return err
		}
	} else {
		if _, err = s.releaseAccess(r.Context(), *iam.Current(r), id); err != nil {
			return err
		}
	}

	return s.page(w, r, `SELECT payload,receipt_id::text FROM kickoff.consumer_receipt WHERE release_id=$1 AND ($2='' OR receipt_id::text>$2) ORDER BY receipt_id LIMIT $3`, id)
}

var _ ports.PublishedReleaseReader = (*Service)(nil)
var _ ports.ConsumerReceipts = (*Service)(nil)

func (s *Service) ReadPublished(ctx context.Context, p iam.Principal, b ports.ReleaseBinding) (c.KickoffRelease, error) {
	var out c.KickoffRelease
	if b.Consumer == "fabric" {
		release, e := s.networkRelease(ctx, p, b.ReleaseID)
		if e != nil {
			return out, e
		}
		reader, ok := s.CMDB.(releaseRevisionReader)
		if !ok {
			return out, iam.Unavailable
		}
		m, e := reader.ReadRevision(ctx, p, b.CMDBRevisionID)
		if e != nil {
			return out, e
		}
		if release.ProjectId != b.Scope.ProjectId || !sameUUID(release.DeploymentId, b.Scope.DeploymentId) {
			return out, failure("RELEASE_BINDING_MISMATCH")
		}
		if _, _, e = s.VerifyFabricRelease(ctx, p, m, b.ReleaseID, b.IPPlanRevisionID); e != nil {
			return out, e
		}
		e = out.FromNetworkInput(release)
		return out, e
	}
	if b.Consumer == "provision" {
		release, _, err := s.ReadProvisionInstallation(ctx, p, b)
		if err != nil {
			return out, err
		}
		err = out.FromProvisionInput(release)
		return out, err
	}
	release, err := s.releaseAccess(ctx, p, b.ReleaseID)
	if err != nil {
		return out, err
	}
	if b.Consumer != "topology" || b.IPPlanRevisionID != nil || release.ProjectId != b.Scope.ProjectId || !sameUUID(release.DeploymentId, b.Scope.DeploymentId) || release.CmdbRevisionId != b.CMDBRevisionID {
		return out, failure("RELEASE_BINDING_MISMATCH")
	}
	reader, ok := s.CMDB.(releaseRevisionReader)
	if !ok {
		return out, iam.Unavailable
	}
	manifest, err := reader.ReadRevision(ctx, p, b.CMDBRevisionID)
	if err != nil {
		return out, err
	}
	if manifest.ProjectId != release.ProjectId || manifest.TenantId != release.TenantId || !sameUUID(manifest.DeploymentId, release.DeploymentId) || manifest.CmdbRevision.SnapshotHash != release.SnapshotHash || manifest.AssetSetHash != release.Payload.AssetSetHash {
		return out, failure("RELEASE_MANIFEST_MISMATCH")
	}
	err = out.FromTopologyInput(release)
	return out, err
}
func (s *Service) VerifyTopologyRelease(ctx context.Context, p iam.Principal, m cm.CmdbRevisionManifest, id uuid.UUID) error {
	release, err := s.releaseAccess(ctx, p, id)
	if err != nil {
		return err
	}
	// The owner has already authorized and loaded this immutable manifest for the
	// query; reuse it rather than reading the same version a second time.
	if release.ProjectId != m.ProjectId || release.TenantId != m.TenantId || !sameUUID(release.DeploymentId, m.DeploymentId) || release.CmdbRevisionId != m.CmdbRevision.RevisionId || release.SnapshotHash != m.CmdbRevision.SnapshotHash || release.Payload.AssetSetHash != m.AssetSetHash {
		return failure("RELEASE_MANIFEST_MISMATCH")
	}
	return nil
}

// Record is an internal trusted-consumer boundary, never a browser receipt endpoint.
func (s *Service) Record(ctx context.Context, p iam.Principal, key string, receipt c.ConsumerReceipt) error {
	if receipt.ConsumerModule == "fabric" {
		return s.recordNetworkReceipt(ctx, p, key, receipt)
	}
	if key == "" || !receipt.ConsumptionStatus.Valid() {
		return iam.Invalid
	}
	var scope c.KickoffScope
	switch receipt.ConsumerModule {
	case "topology":
		release, err := s.releaseAccess(ctx, p, receipt.ReleaseId)
		if err != nil {
			return err
		}
		if receipt.ConsumedRevision != release.CmdbRevisionId {
			return failure("RELEASE_BINDING_MISMATCH")
		}
		scope = c.KickoffScope{ProjectId: release.ProjectId, DeploymentId: release.DeploymentId}
	case "provision":
		release, err := s.provisionRelease(ctx, p, receipt.ReleaseId)
		if err != nil {
			return err
		}
		scope = c.KickoffScope{ProjectId: release.ProjectId, DeploymentId: release.DeploymentId}
	default:
		return iam.Invalid
	}
	if _, err := s.ReadPublished(ctx, p, ports.ReleaseBinding{Scope: scope, ReleaseID: receipt.ReleaseId, Consumer: receipt.ConsumerModule, CMDBRevisionID: receipt.ConsumedRevision}); err != nil {
		return err
	}

	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = writeConsumerReceipt(ctx, tx, key, receipt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RecordProvisionReceiptTx records consumption inside the trusted Provision batch transaction.
func (s *Service) RecordProvisionReceiptTx(ctx context.Context, tx pgx.Tx, p iam.Principal, key string, receipt c.ConsumerReceipt) error {
	if receipt.ConsumerModule != "provision" || key == "" || !receipt.ConsumptionStatus.Valid() || p.ProjectID == nil {
		return iam.Invalid
	}
	if err := s.Projects.CheckEngineeringScope(ctx, tx, &p, *p.ProjectID, p.DeploymentID, "kickoff.scenario.read", false); err != nil {
		return err
	}
	// The trusted consumer already loaded the frozen artifacts. Confirm the exact
	// release binding and ownership on this connection before saving its receipt.
	var release uuid.UUID
	err := tx.QueryRow(ctx, `SELECT release_id FROM kickoff.scenario_release WHERE tenant_id=$1 AND project_id=$2
 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND scenario_key='provisioning' AND release_id=$4 AND cmdb_revision_id=$5`,
		p.TenantID, p.ProjectID, p.DeploymentID, receipt.ReleaseId, receipt.ConsumedRevision).Scan(&release)
	if err == pgx.ErrNoRows {
		return failure("RELEASE_BINDING_MISMATCH")
	}
	if err != nil {
		return err
	}
	return writeConsumerReceipt(ctx, tx, key, receipt)
}

func writeConsumerReceipt(ctx context.Context, tx pgx.Tx, key string, receipt c.ConsumerReceipt) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, receipt.ReleaseId.String()+":receipt:"+key); err != nil {
		return err
	}
	var old json.RawMessage
	err := tx.QueryRow(ctx, `SELECT payload FROM kickoff.consumer_receipt WHERE release_id=$1 AND consumer_module=$2 AND idempotency_key=$3`, receipt.ReleaseId, receipt.ConsumerModule, key).Scan(&old)
	if err == nil {
		var previous c.ConsumerReceipt
		if json.Unmarshal(old, &previous) != nil || string(marsh(previous)) != string(marsh(receipt)) {
			return failure("IDEMPOTENCY_CONFLICT")
		}
		return nil
	}
	if err != pgx.ErrNoRows {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO kickoff.consumer_receipt(receipt_id,release_id,consumer_module,idempotency_key,payload) VALUES($1,$2,$3,$4,$5)`, uuid.New(), receipt.ReleaseId, receipt.ConsumerModule, key, marsh(receipt))
	return err
}
func (s *Service) RetryDelivery(ctx context.Context, p iam.Principal, id uuid.UUID, key string) error {
	if _, err := s.releaseAccess(ctx, p, id); err != nil {
		return err
	}
	return &iam.Failure{Status: 503, Code: "DELIVERY_RETRY_UNAVAILABLE", Message: fmt.Sprintf("No remote delivery adapter registered for release %s", id)}
}
