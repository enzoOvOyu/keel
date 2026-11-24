// Package fabric owns network intent and implementation business records, never CMDB identities.
package fabric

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
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/knowledge"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/project"
)

type Facts interface {
	ReadRevision(context.Context, iam.Principal, uuid.UUID) (cm.CmdbRevisionManifest, error)
	ReadFabricInput(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, uuid.UUID, *uuid.UUID, string, string, int) (cm.CmdbFabricInputResponse, error)
	FabricDeviceIDs(context.Context, iam.Principal, uuid.UUID, uuid.UUID, *uuid.UUID) ([]uuid.UUID, error)
	FabricDevices(context.Context, iam.Principal, uuid.UUID, uuid.UUID, *uuid.UUID, []uuid.UUID) ([]cm.CmdbAsset, error)
	ValidateFabricLaunchTargets(context.Context, pgx.Tx, iam.Principal, []uuid.UUID) error
}
type Jobs interface {
	TaskBinding(context.Context, iam.Principal, string, map[string]any) (fl.AutoJobDefinition, fl.FlowBinding, error)
	LaunchAutoJob(context.Context, iam.Principal, string, fl.AutoJobLaunch) (fl.KeelExecution, error)
	ReadExecution(context.Context, iam.Principal, uuid.UUID) (fl.KeelExecution, error)
}
type ScriptFiles interface {
	ReadNamespaceFile(context.Context, iam.Principal, string) (fl.WorkbenchNamespaceFile, []byte, error)
}
type EngineeringTasks interface {
	ResolveScriptCredential(context.Context, iam.Principal, string) (string, error)
	SubmitScriptBatch(context.Context, iam.Principal, string, string, fl.ScriptBatchSubmit) (fl.ScriptBatchSummary, error)
	ReadScriptBatch(context.Context, iam.Principal, uuid.UUID, string, int) (fl.ScriptBatchDetail, error)
}
type Service struct {
	Kea     *KeaAdapter
	Worker  *jobs.Worker
	Files   ScriptFiles
	ZTPKeys ztpSSHKeys

	Jobs             Jobs
	Engineering      EngineeringTasks
	Store            func(context.Context) (storage.ObjectStore, error)
	Scanner          ingestion.FileScanner
	IAM              *iam.Service
	Projects         *project.Service
	CMDB             Facts
	Releases         ports.PublishedReleaseReader
	Receipts         ports.ConsumerReceipts
	Gateway          aigateway.Gateway
	Knowledge        *knowledge.Service
	Execution        func(context.Context, iam.Principal, uuid.UUID) (fl.KeelExecution, error)
	ExecutionOutputs func(context.Context, iam.Principal, []uuid.UUID) (map[uuid.UUID]map[string]interface{}, error)
}

func (s *Service) Register(m *http.ServeMux) {
	for path, h := range map[string]iam.Handler{"GET /fabric/devices": s.listDevices, "PUT /fabric/devices/preparation": s.updatePreparation, "GET /fabric/devices/preparation/export": s.exportPreparation, "POST /fabric/devices/preparation/import": s.importPreparation, "GET /fabric/workspace": s.getWorkspace, "PUT /fabric/workspace": s.acceptInput, "GET /fabric/plan": s.getPlan, "POST /fabric/plan/generate": s.generateNetworkPlan, "GET /fabric/configuration/profiles/{profile_id}": s.getConfigProfileRevision, "PUT /fabric/plan": s.savePlan, "POST /fabric/assistant": s.assist} {
		s.IAM.Route(m, strings.Replace(path, " /", " /api/v1/", 1), "", h)
	}
	s.IAM.Route(m, "GET /api/v1/fabric/devices/{asset_id}/history", "", s.deviceHistory)
	s.registerBackgroundTasks(m)
	s.registerImplementation(m)
	s.registerZTP(m)
	s.registerZTPWorkflow(m)
	s.registerKea(m)
	s.registerConfiguration(m)
	s.IAM.Route(m, "POST /api/v1/fabric/plan/scopes", "", s.listPlanScopes)
	s.IAM.Route(m, "POST /api/v1/fabric/plan/review", "", s.reviewPlanDraft)
	s.IAM.Route(m, "GET /api/v1/fabric/deliveries", "", s.listDeliveries)
	s.IAM.Route(m, "POST /api/v1/fabric/deliveries", "", s.createDelivery)
	s.IAM.Route(m, "POST /api/v1/fabric/configuration/changesets/{changeset_id}/reconcile", "", s.retryConfigurationResults)
}
func (s *Service) scope(r *http.Request, permission string, write bool) (uuid.UUID, error) {
	p := iam.Current(r)
	if p.ProjectID == nil {
		return uuid.Nil, &iam.Failure{Status: 400, Code: "PROJECT_REQUIRED", Message: "Select a project workspace"}
	}
	id := *p.ProjectID
	if err := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, p, id, p.DeploymentID, permission, write); err != nil {
		return id, err
	}
	iam.EngineeringAudit(r, &id, p.DeploymentID)
	return id, nil
}

const workspaceJSON = `to_jsonb(w)-ARRAY['tenant_id','created_by']`

func (s *Service) workspace(ctx context.Context, p iam.Principal) (out f.FabricWorkspace, err error) {
	if p.ProjectID == nil {
		return out, iam.Invalid
	}
	var raw []byte
	err = s.IAM.Pool.QueryRow(ctx, `SELECT `+workspaceJSON+` FROM fabric.workspace w WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid`, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return out, &iam.Failure{Status: 404, Code: "FABRIC_INPUT_NOT_ACCEPTED", Message: "Choose a published Network Input Release to begin"}
	}
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return
}
func (s *Service) getWorkspace(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.read", false); err != nil {
		return err
	}
	out, err := s.workspace(r.Context(), *iam.Current(r))
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) acceptInput(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "fabric.blueprint.write", true)
	if err != nil {
		return err
	}
	var in f.FabricWorkspaceWrite
	if iam.Decode(r, &in) != nil || in.CmdbRevisionId == uuid.Nil || in.KickoffReleaseId == uuid.Nil || in.ExpectedRevision < 0 {
		return iam.Invalid
	}
	actor := *iam.Current(r)
	release, err := s.Releases.ReadPublished(r.Context(), actor, ports.ReleaseBinding{Scope: k.KickoffScope{ProjectId: p, DeploymentId: actor.DeploymentID}, ReleaseID: in.KickoffReleaseId, Consumer: "fabric", CMDBRevisionID: in.CmdbRevisionId, IPPlanRevisionID: in.IpPlanRevisionId})
	if err != nil {
		return err
	}
	network, err := release.AsNetworkInput()
	if err != nil {
		return err
	}
	err = s.IAM.Transaction(r, "fabric.input.accept", p.String(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.String()+":fabric:"+depString(actor.DeploymentID)); err != nil {
			return err
		}
		var id uuid.UUID
		var revision int64
		var oldRelease uuid.UUID
		err := tx.QueryRow(r.Context(), `SELECT workspace_id,revision,kickoff_release_id FROM fabric.workspace WHERE project_id=$1 AND deployment_id IS NOT DISTINCT FROM $2::uuid FOR UPDATE`, p, actor.DeploymentID).Scan(&id, &revision, &oldRelease)
		if err == nil {
			if oldRelease == in.KickoffReleaseId {
				return nil
			}
			if revision != in.ExpectedRevision {
				return iam.Conflict
			}
			_, err = tx.Exec(r.Context(), `UPDATE fabric.workspace SET kickoff_release_id=$2,cmdb_revision_id=$3,ip_plan_revision_id=$4,snapshot_hash=$5,device_set_hash=$6,revision=revision+1,updated_at=now() WHERE workspace_id=$1`, id, in.KickoffReleaseId, in.CmdbRevisionId, in.IpPlanRevisionId, network.SnapshotHash, network.Payload.DeviceSetHash)
			if err != nil {
				return err
			}
			return s.captureInput(r, tx, id)
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if in.ExpectedRevision != 0 {
			return iam.Conflict
		}
		id = uuid.New()
		_, err = tx.Exec(r.Context(), `INSERT INTO fabric.workspace(workspace_id,tenant_id,project_id,deployment_id,kickoff_release_id,cmdb_revision_id,ip_plan_revision_id,snapshot_hash,device_set_hash,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, actor.TenantID, p, actor.DeploymentID, in.KickoffReleaseId, in.CmdbRevisionId, in.IpPlanRevisionId, network.SnapshotHash, network.Payload.DeviceSetHash, actor.UserID)
		iam.Audit(r, nil, map[string]any{"project_id": p, "release_id": in.KickoffReleaseId, "cmdb_revision_id": in.CmdbRevisionId})
		if err != nil {
			return err
		}
		return s.captureInput(r, tx, id)
	})
	if err != nil {
		return err
	}
	// Receipt replay has stable contents. A timeout can be retried without republishing or changing the workspace.
	out, err := s.workspace(r.Context(), actor)
	if err != nil {
		return err
	}
	receipt := k.ConsumerReceipt{ReleaseId: network.ReleaseId, ConsumerModule: "fabric", ConsumedRevision: network.CmdbRevisionId, ConsumedAt: out.UpdatedAt, ConsumptionStatus: "accepted", RejectionReasons: []string{}}
	if err = s.Receipts.Record(r.Context(), actor, "fabric.workspace:"+out.WorkspaceId.String()+":"+network.ReleaseId.String(), receipt); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func depString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}
func (s *Service) plan(ctx context.Context, workspace f.FabricWorkspace) (out f.FabricPlan, err error) {
	out = f.FabricPlan{WorkspaceRevision: workspace.Revision, Planes: []f.FabricPlane{}, Devices: []f.FabricDeviceIntent{}, CreatedAt: workspace.CreatedAt}
	var raw []byte
	err = s.IAM.Pool.QueryRow(ctx, `SELECT payload FROM fabric.plan_revision WHERE workspace_id=$1 ORDER BY revision DESC LIMIT 1`, workspace.WorkspaceId).Scan(&raw)
	if err == pgx.ErrNoRows {
		return out, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return
}
func (s *Service) getPlan(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.read", false); err != nil {
		return err
	}
	workspace, err := s.workspace(r.Context(), *iam.Current(r))
	if err != nil {
		return err
	}
	out, err := s.plan(r.Context(), workspace)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) planForInput(r *http.Request, workspace f.FabricWorkspace) (f.FabricPlan, error) {
	plan, err := s.plan(r.Context(), workspace)
	if err != nil || plan.WorkspaceRevision == workspace.Revision ||
		len(plan.Devices) == 0 && (plan.PortIntents == nil || len(*plan.PortIntents) == 0) {
		return plan, err
	}
	// 保留新输入仍包含的设备意图，原 Plan 修订按原输入独立读取。
	ids, err := s.CMDB.FabricDeviceIDs(r.Context(), *iam.Current(r), workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
	if err != nil {
		return plan, err
	}
	allowed := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	plan.Devices = slices.DeleteFunc(plan.Devices, func(device f.FabricDeviceIntent) bool { return !allowed[device.AssetId] })
	if plan.PortIntents != nil {
		*plan.PortIntents = slices.DeleteFunc(*plan.PortIntents, func(port f.FabricPortIntent) bool { return !allowed[port.AssetId] })
	}
	return plan, nil
}
func validateIntent(in f.FabricPlanWrite, ids []uuid.UUID) error {
	if in.WorkspaceRevision < 1 || in.ExpectedRevision < 0 || (strings.TrimSpace(in.ChangeNote) == "" || len([]rune(in.ChangeNote)) > 1000) || len(in.Planes) > 200 {
		return iam.Invalid
	}
	planes := map[uuid.UUID]bool{}
	for _, v := range in.Planes {
		if v.PlaneId == uuid.Nil || (strings.TrimSpace(v.Name) == "" || len([]rune(v.Name)) > 100) || !v.Purpose.Valid() || !v.Technology.Valid() || planes[v.PlaneId] {
			return iam.Invalid
		}
		planes[v.PlaneId] = true
	}
	allowed := map[uuid.UUID]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	seen := map[string]bool{}
	for _, v := range in.Devices {
		key := v.AssetId.String() + ":" + v.PlaneId.String()
		if !allowed[v.AssetId] || !planes[v.PlaneId] || (strings.TrimSpace(v.Role) == "" || len([]rune(v.Role)) > 80 || (v.Tier != nil && len([]rune(*v.Tier)) > 80)) || seen[key] {
			return &iam.Failure{Status: 422, Code: "INVALID_NETWORK_INTENT", Message: "Each intent must reference a registered device, a defined plane and a distinct device/plane pair"}
		}
		seen[key] = true
	}
	groups := map[uuid.UUID]uuid.UUID{}
	if in.Groups != nil {
		for _, g := range *in.Groups {
			if g.GroupId == uuid.Nil || !planes[g.PlaneId] || strings.TrimSpace(g.Name) == "" || groups[g.GroupId] != uuid.Nil {
				return iam.Invalid
			}
			groups[g.GroupId] = g.PlaneId
		}
	}
	for _, v := range in.Devices {
		if v.GroupId != nil && groups[*v.GroupId] != v.PlaneId {
			return taskError("INVALID_NETWORK_GROUP", "Device group must belong to the same plane")
		}
	}
	if in.PortIntents != nil {
		seenPorts := map[uuid.UUID]bool{}
		for _, v := range *in.PortIntents {
			if v.PortId == uuid.Nil || !allowed[v.AssetId] || !planes[v.PlaneId] || !v.Purpose.Valid() || seenPorts[v.PortId] {
				return taskError("INVALID_PORT_INTENT", "Port intent must reference a distinct registered port, device and plane")
			}
			seenPorts[v.PortId] = true
		}
	}
	return nil
}
func (s *Service) savePlan(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.blueprint.write", true); err != nil {
		return err
	}
	in, err := decodePlanWrite(w, r)
	if err != nil {
		return err
	}
	out, err := s.writePlan(r, in)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func decodePlanWrite(w http.ResponseWriter, r *http.Request) (f.FabricPlanWrite, error) {
	var in f.FabricPlanWrite
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&in) != nil {
		return in, iam.Invalid
	}
	return in, nil
}

func (s *Service) reviewPlanDraft(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.blueprint.write", false); err != nil {
		return err
	}
	in, err := decodePlanWrite(w, r)
	if err != nil {
		return err
	}
	if in.Implementation == nil {
		return iam.Invalid
	}
	actor := *iam.Current(r)
	workspace, err := s.workspace(r.Context(), actor)
	if err != nil {
		return err
	}
	previous, err := s.planForInput(r, workspace)
	if err != nil {
		return err
	}
	if _, _, err = s.validatePlanWrite(r, workspace, previous, &in); err != nil {
		return err
	}
	iam.JSON(w, 200, in.Implementation.ImplementationReview)
	return nil
}

func (s *Service) validatePlanWrite(r *http.Request, workspace f.FabricWorkspace, previous f.FabricPlan, in *f.FabricPlanWrite) (map[uuid.UUID]f.FabricConfigProfile, *f.FabricPlanScope, error) {
	if workspace.Revision != in.WorkspaceRevision || previous.Revision != in.ExpectedRevision {
		return nil, nil, iam.Conflict
	}
	// Omitted optional sections preserve previously authored intent for older clients.
	if in.Groups == nil {
		in.Groups = previous.Groups
	}
	if in.PortIntents == nil {
		in.PortIntents = previous.PortIntents
	}
	if in.ScopeKey != nil && (in.Implementation == nil || !sameScopePlanIntent(previous, *in)) {
		return nil, nil, taskError("PLAN_SCOPE_INTENT_MISMATCH", "请按当前项目网络结构重新编制范围方案")
	}
	actor := *iam.Current(r)
	var ids []uuid.UUID
	if len(in.Devices) > 0 || in.PortIntents != nil && len(*in.PortIntents) > 0 {
		var err error
		ids, err = s.CMDB.FabricDeviceIDs(r.Context(), actor, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
		if err != nil {
			return nil, nil, err
		}
	}
	if err := validateIntent(*in, ids); err != nil {
		return nil, nil, err
	}
	if in.PortIntents != nil && len(*in.PortIntents) > 0 {
		validator, ok := s.CMDB.(interface {
			ValidateFabricPortIntents(context.Context, iam.Principal, uuid.UUID, uuid.UUID, *uuid.UUID, map[uuid.UUID]uuid.UUID) error
		})
		if !ok {
			return nil, nil, iam.Unavailable
		}
		owners := map[uuid.UUID]uuid.UUID{}
		for _, v := range *in.PortIntents {
			owners[v.PortId] = v.AssetId
		}
		if err := validator.ValidateFabricPortIntents(r.Context(), actor, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, owners); err != nil {
			return nil, nil, err
		}
	}
	validationPlan := previous
	validationPlan.Devices, validationPlan.Planes = in.Devices, in.Planes
	validationPlan.Groups, validationPlan.PortIntents = in.Groups, in.PortIntents
	references := map[uuid.UUID]f.FabricConfigProfile{}
	if in.Implementation == nil {
		return references, nil, nil
	}
	if in.Implementation.CmdbRevisionId != workspace.CmdbRevisionId {
		return nil, nil, iam.Invalid
	}
	assets, topology, err := s.planSelection(r, workspace, validationPlan, in.Implementation.TargetAssetIds, in.ScopeKey)
	if err != nil {
		return nil, nil, err
	}
	validationPlan.Implementation = implementationInScope(previous, workspace, in.ScopeKey)
	if err := s.validateImplementationPlan(r, workspace, validationPlan, in.Implementation, references, assets, topology); err != nil {
		return nil, nil, err
	}
	return references, topology.scope, nil
}

func (s *Service) writePlan(r *http.Request, in f.FabricPlanWrite) (out f.FabricPlan, err error) {
	actor := *iam.Current(r)
	workspace, err := s.workspace(r.Context(), actor)
	if err != nil {
		return out, err
	}
	previous, err := s.planForInput(r, workspace)
	if err != nil {
		return out, err
	}
	if workspace.Revision != in.WorkspaceRevision || previous.Revision != in.ExpectedRevision {
		return out, iam.Conflict
	}
	currentBranches := previous.ScopePlans != nil && previous.WorkspaceRevision == workspace.Revision
	refreshScopedAddresses := currentBranches && in.ScopeKey == nil && in.Implementation != nil && samePlanImplementation(in.Implementation, previous.Implementation)
	keepBranches := currentBranches && in.ScopeKey == nil && (in.Implementation == nil || refreshScopedAddresses)
	if keepBranches {
		in.Implementation = nil
	} else if in.ScopeKey == nil && in.Implementation == nil && previous.ScopePlans == nil && previous.WorkspaceRevision == workspace.Revision {
		in.Implementation = previous.Implementation
	}
	if currentBranches && !keepBranches && in.ScopeKey == nil && overlapsPlanScopes(*previous.ScopePlans, in.Implementation) {
		return out, taskError("PLAN_SCOPE_REQUIRED", "已确认的网络范围需要在该范围内编辑和保存")
	}
	references, selectedScope, err := s.validatePlanWrite(r, workspace, previous, &in)
	if err != nil {
		return out, err
	}
	var branches *[]f.FabricScopedImplementation
	if keepBranches {
		branches = previous.ScopePlans
		if refreshScopedAddresses {
			updated, err := s.refreshPlanScopeAddresses(r, actor, workspace, *branches, previous.Revision+1)
			if err != nil {
				return out, err
			}
			branches = &updated
		}
	} else if selectedScope != nil || currentBranches {
		updated := nextScopedImplementations(previous, workspace, selectedScope, in.Implementation, previous.Revision+1)
		branches = &updated
	}
	if branches != nil {
		in.Implementation = aggregateScopedImplementations(*branches, workspace.CmdbRevisionId)
	}
	err = s.IAM.Transaction(r, "fabric.plan.save", workspace.WorkspaceId.String(), func(tx pgx.Tx) error {
		var revision, latest int64
		if e := tx.QueryRow(r.Context(), `SELECT revision FROM fabric.workspace WHERE workspace_id=$1 FOR UPDATE`, workspace.WorkspaceId).Scan(&revision); e != nil {
			return e
		}
		if revision != in.WorkspaceRevision {
			return iam.Conflict
		}
		if e := tx.QueryRow(r.Context(), `SELECT coalesce(max(revision),0) FROM fabric.plan_revision WHERE workspace_id=$1`, workspace.WorkspaceId).Scan(&latest); e != nil {
			return e
		}
		if latest != in.ExpectedRevision {
			return iam.Conflict
		}
		if e := storePlanningReferences(r.Context(), tx, actor, references); e != nil {
			return e
		}
		out = f.FabricPlan{Revision: latest + 1, WorkspaceRevision: revision, Planes: in.Planes, Devices: in.Devices, Groups: in.Groups, PortIntents: in.PortIntents, Implementation: in.Implementation, ScopePlans: branches, ChangeNote: in.ChangeNote, CreatedAt: time.Now().UTC()}
		_, e := tx.Exec(r.Context(), `INSERT INTO fabric.plan_revision(workspace_id,revision,workspace_revision,payload,created_by) VALUES($1,$2,$3,$4,$5)`, workspace.WorkspaceId, out.Revision, revision, jsonBytes(out), actor.UserID)
		iam.Audit(r, nil, map[string]any{"workspace_id": workspace.WorkspaceId, "plan_revision": out.Revision})
		return e
	})
	return out, err
}

func (s *Service) captureInput(r *http.Request, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(r.Context(), `INSERT INTO fabric.input_snapshot(workspace_id,revision,kickoff_release_id,cmdb_revision_id,ip_plan_revision_id,snapshot_hash,device_set_hash,accepted_by,accepted_at) SELECT workspace_id,revision,kickoff_release_id,cmdb_revision_id,ip_plan_revision_id,snapshot_hash,device_set_hash,$2,updated_at FROM fabric.workspace WHERE workspace_id=$1`, id, iam.Current(r).UserID)
	return err
}

// ValidateExecutionRelease is the Fabric-owned application boundary supplied to
// Auto Jobs. Flows and the composition root do not read Fabric's private tables.
func (s *Service) ValidateExecutionRelease(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, release uuid.UUID, consumer string) error {
	if consumer != "fabric" {
		return &iam.Failure{Status: 422, Code: "RELEASE_CONSUMER_UNAVAILABLE", Message: "This consumer has no implemented Release adapter"}
	}
	var revision uuid.UUID
	var ip *uuid.UUID
	e := s.IAM.Pool.QueryRow(ctx, `SELECT i.cmdb_revision_id,i.ip_plan_revision_id FROM fabric.input_snapshot i JOIN fabric.workspace w USING(workspace_id) WHERE w.tenant_id=$1 AND w.project_id=$2 AND w.deployment_id IS NOT DISTINCT FROM $3::uuid AND i.kickoff_release_id=$4 ORDER BY i.revision DESC LIMIT 1`, p.TenantID, project, dep, release).Scan(&revision, &ip)
	if e == pgx.ErrNoRows {
		return iam.Missing
	}
	if e != nil {
		return e
	}
	_, e = s.Releases.ReadPublished(ctx, p, ports.ReleaseBinding{Scope: k.KickoffScope{ProjectId: project, DeploymentId: dep}, ReleaseID: release, Consumer: "fabric", CMDBRevisionID: revision, IPPlanRevisionID: ip})
	return e
}
