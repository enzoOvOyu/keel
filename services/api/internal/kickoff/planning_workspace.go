package kickoff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

const pendingWiringSQL = `COALESCE((solution->>'reference_connection_count')::int, 0) > 0
   OR EXISTS (
     SELECT 1 FROM jsonb_array_elements(solution->'compute_reference_choices') AS reference
     WHERE NOT EXISTS (
       SELECT 1 FROM jsonb_array_elements(reference->'choices') AS option
       WHERE option->>'feasible'='true'
       AND (
         NOT EXISTS (
           SELECT 1 FROM jsonb_array_elements(solution->'effective_network_requirements') AS req
           WHERE req->>'plane'='compute' AND req->>'network_group'=reference->>'network_group'
           AND req ? 'compute_architecture_id'
         )
         OR EXISTS (
           SELECT 1 FROM jsonb_array_elements(solution->'effective_network_requirements') AS req
           WHERE req->>'plane'='compute' AND req->>'network_group'=reference->>'network_group'
           AND req->>'compute_architecture_id'=option->>'architecture_id'
         )
       )
     )
   )`

const planningRunJSON = `jsonb_build_object('generation_id',g.generation_id,'plan_id',g.plan_id,'input_version',g.input_version,'proposal_revision',g.proposal_revision,'state',CASE WHEN w.status IN ('failed','cancelled') THEN w.status ELSE g.state END,'stage',g.stage,'error',g.error,'solutions',COALESCE((SELECT jsonb_agg(solution || jsonb_build_object('physical_wiring_pending',(` + pendingWiringSQL + `)) ORDER BY ord) FROM jsonb_array_elements(g.solutions) WITH ORDINALITY AS entry(solution,ord)), '[]'::jsonb),'metrics',g.metrics,'created_at',g.created_at,'staged_solution',g.staged_solution,'staged_count',g.staged_count,'record_count',g.record_count,'staging_state',CASE WHEN sw.status IN ('failed','cancelled') AND g.staging_state IS DISTINCT FROM 'succeeded' THEN 'failed' ELSE g.staging_state END,'stage_error',coalesce(g.stage_error,CASE WHEN sw.status IN ('failed','cancelled') AND g.staging_state IS DISTINCT FROM 'succeeded' THEN coalesce(sw.error_code,'PLANNING_STAGE_INTERRUPTED') END),'matched_groups',coalesce(g.matched_input->'device_groups','[]'::jsonb),'proposal',g.proposal,'staging_import_id',g.staging_import_id)`
const planningRunFrom = ` FROM kickoff.planning_run g JOIN kickoff.job w ON w.job_id=g.worker_job_id LEFT JOIN kickoff.job sw ON sw.job_id=g.stage_job_id `

func planningFailureMessage(err error) string {
	var failure *iam.Failure
	if errors.As(err, &failure) && failure.Message != "" && failure.Message != failure.Code {
		return failure.Code + ": " + failure.Message
	}
	return err.Error()
}

func planningError(code, message string) error {
	return &iam.Failure{Status: 422, Code: code, Message: message}
}

// The draft can include the per-circuit engineering schedule for a complete SU.
func decodeInteractiveDraft(r *http.Request, out any) error {
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 32<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			return &iam.Failure{Status: 413, Code: "PLANNING_INPUT_TOO_LARGE",
				Message: "工程输入不能超过 32 MiB / Planning input exceeds 32 MiB"}
		}
		return iam.Invalid
	}
	return nil
}
func (s *Service) listInteractivePlans(w http.ResponseWriter, r *http.Request) error {
	project, e := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.read")
	if e != nil {
		return e
	}
	return s.page(w, r, `SELECT `+interactiveJSON+`,p.created_at::text||'|'||p.plan_id::text FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE j.project_id=$1 AND j.tenant_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND($4='' OR (p.created_at,p.plan_id)<(split_part($4,'|',1)::timestamptz,split_part($4,'|',2)::uuid)) ORDER BY p.created_at DESC,p.plan_id DESC LIMIT $5`, project, iam.Current(r).TenantID, iam.Current(r).DeploymentID)
}
func (s *Service) updateInteractivePlan(w http.ResponseWriter, r *http.Request) error {
	id, project, e := s.interactivePlanAccess(r, "kickoff.import.create")
	if e != nil {
		return e
	}
	var in c.KickoffInteractivePlanUpdate
	if e = decodeInteractiveDraft(r, &in); e != nil {
		return e
	}
	normalizeComputeGroups(&in.Input)
	if e = validatePlanningInput(in.Input); e != nil {
		return e
	}
	_, raw, e := s.writeResponse(r, "interactive_update", map[string]any{"plan": id, "project": project, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if e := s.reviewIdle(r, tx, id); e != nil {
			return id, nil, e
		}
		var version int
		var busy bool
		e := tx.QueryRow(r.Context(), `SELECT input_version,EXISTS(SELECT 1 FROM kickoff.planning_run WHERE plan_id=$1 AND (state IN('queued','running') OR staging_state IN('queued','running'))) FROM kickoff.interactive_plan WHERE plan_id=$1 FOR UPDATE`, id).Scan(&version, &busy)
		if e != nil {
			return id, nil, e
		}
		if busy {
			return id, nil, failure("PLANNING_RUNNING")
		}
		if version != in.ExpectedInputVersion {
			return id, nil, iam.Conflict
		}
		source, e := s.planningSnapshot(r, tx, project, id, in.Input)
		if e != nil {
			return id, nil, e
		}
		hash := sha256.Sum256(marsh(in.Input))
		digest := hex.EncodeToString(hash[:])
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.planning_input_version(plan_id,version,source_document_id,input,input_hash) VALUES($1,$2,$3,$4,$5)`, id, version+1, source, marsh(in.Input), digest)
		if e != nil {
			return id, nil, e
		}
		var prior c.KickoffInteractiveInput
		var priorRaw []byte
		if e = tx.QueryRow(r.Context(), `SELECT input FROM kickoff.interactive_plan WHERE plan_id=$1`, id).Scan(&priorRaw); e != nil {
			return id, nil, e
		}
		_ = json.Unmarshal(priorRaw, &prior)
		preserveProposal := sameArchitecture(prior, in.Input)
		_, e = tx.Exec(r.Context(), `UPDATE kickoff.interactive_plan SET input=$2,input_hash=$3,source_document_id=$4,input_version=input_version+1,proposal=CASE WHEN $5 THEN proposal ELSE NULL END WHERE plan_id=$1`, id, marsh(in.Input), digest, source, preserveProposal)
		if e != nil {
			return id, nil, e
		}
		// Retain previous snapshots and generation history; stale results cannot be staged.
		var out json.RawMessage
		e = tx.QueryRow(r.Context(), `SELECT `+interactiveJSON+` FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE plan_id=$1`, id).Scan(&out)
		return id, out, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, raw)
	return nil
}
func validatePlanningInput(in c.KickoffInteractiveInput) error {
	if in.SiteConstraints != nil && len(deref(in.SiteConstraints.OpticalShuffleRoutes)) > maxOpticalScheduleCircuits {
		return planningError("OPTICAL_SCHEDULE_TOO_LARGE", "本期最多录入 50,000 条光路 / At most 50,000 optical circuits per plan")
	}
	if in.ComputePattern != nil && !in.ComputePattern.Valid() || in.CablingMethod != nil && !in.CablingMethod.Valid() {
		return iam.Invalid
	}
	if strings.TrimSpace(in.DisplayName) == "" || len(in.DeviceGroups) < 1 || len(in.DeviceGroups) > 200 || len(in.Resources) > 2000 {
		return iam.Invalid
	}
	demandSKUs := map[uuid.UUID]bool{}
	if len(deref(in.MaterialDemands)) > 200 {
		return iam.Invalid
	}
	for _, demand := range deref(in.MaterialDemands) {
		if demand.ModelRevisionId == uuid.Nil || !demand.MaterialType.Valid() || demand.Quantity < 1 || demand.Quantity > 100000 || demandSKUs[demand.ModelRevisionId] {
			return iam.Invalid
		}
		demandSKUs[demand.ModelRevisionId] = true
	}
	for _, r := range in.Resources {
		if r.AvailablePowerW == nil || *r.AvailablePowerW <= 0 {
			return planningError("RACK_POWER_REQUIRED", r.ResourceKey+": 请填写单柜可用功率上限 / Enter the available rack power limit")
		}
		if r.InputVoltageV != nil && *r.InputVoltageV <= 0 {
			return planningError("INVALID_INPUT_VOLTAGE", "输入电压必须大于零 / Voltage must be positive")
		}
		if r.PowerSupplyType != nil && !r.PowerSupplyType.Valid() {
			return planningError("INVALID_POWER_SUPPLY", "供电方式无效 / Invalid supply type")
		}
	}
	keys := map[string]bool{}
	for _, g := range in.DeviceGroups {
		if strings.TrimSpace(g.GroupKey) == "" || keys[g.GroupKey] || g.Quantity < 1 || g.Quantity > 100000 {
			return iam.Invalid
		}
		if g.MaxDevicesPerRack != nil && (*g.MaxDevicesPerRack < 1 || *g.MaxDevicesPerRack > 100000 || g.AssetType == "rack_scale_system") {
			return planningError("INVALID_RACK_DENSITY", g.GroupKey+": 核对同组设备每柜上限 / Check the maximum devices in this group per rack")
		}
		if paths := deref(g.StorageBondPorts); g.AssetType != "switch" && len(paths) == 1 {
			return planningError("STORAGE_BOND_REQUIRES_MEMBERS", g.GroupKey+": Bond 至少选择两个成员，独立链路可留空 / A Bond requires at least two members; leave empty for independent links")
		}
		keys[g.GroupKey] = true
		if (g.FixedUStart != nil || g.FixedUPositions != nil) && deref(g.FixedRack) == "" {
			return planningError("FIXED_RACK_REQUIRED", "固定U位必须同时指定机柜 / Fixed U requires a rack")
		}
		if !planning.ValidUPositions(g) {
			return planningError("INVALID_FIXED_U_POSITIONS", g.GroupKey+": 固定 U 位必须与设备数量一致且不能重复 / Fixed U positions must match quantity and be unique")
		}
	}
	if err := validateSitePlanningInput(in); err != nil {
		return err
	}
	for _, i := range planning.ValidateResources(in, nil) {
		if i.Severity == "error" {
			return planningError(i.Code, i.Subject+": "+i.Message)
		}
	}
	if in.Policy != nil {
		p := in.Policy
		if p.PowerReserveRatio != nil && (*p.PowerReserveRatio < 0.25 || *p.PowerReserveRatio >= 1) {
			return planningError("INVALID_POWER_RESERVE", "电力预留比例不能低于25%且必须小于100% / Power reserve must be at least 25% and less than 100%")
		}
		if p.InternalLengthMinM != nil && p.InternalLengthMaxM != nil && *p.InternalLengthMinM > *p.InternalLengthMaxM {
			return iam.Invalid
		}
	}
	return nil
}
func validateSitePlanningInput(in c.KickoffInteractiveInput) error {
	for _, path := range deref(in.PathSegments) {
		if deref(path.AvailableCables) < 0 || deref(path.IdentifiedPassiveLossDb) < 0 {
			return planningError("INVALID_PATH_CAPACITY", path.SegmentKey+": 核对容量和损耗 / Check segment capacity and loss")
		}
	}
	if in.SiteConstraints == nil {
		return nil
	}
	site := in.SiteConstraints
	unique := map[string]bool{}
	claim := func(kind, key string) bool {
		key = kind + "/" + strings.TrimSpace(key)
		if unique[key] {
			return false
		}
		unique[key] = true
		return true
	}
	for _, r := range deref(site.NetworkRequirements) {
		if !r.Plane.Valid() || !claim("network", string(r.Plane)+"/"+r.NetworkGroup) ||
			r.ComputeTechnology != nil && (r.Plane != c.KickoffRequirementCompute || !r.ComputeTechnology.Valid()) ||
			r.ComputePattern != nil && (r.Plane != c.KickoffRequirementCompute || !r.ComputePattern.Valid()) ||
			r.ComputeReference != nil && (r.Plane != c.KickoffRequirementCompute || strings.TrimSpace(*r.ComputeReference) == "") ||
			r.ComputeArchitectureId != nil && (r.Plane != c.KickoffRequirementCompute || r.ComputeReference == nil || r.ComputeTechnology == nil || r.ComputePattern == nil || r.AccessWiring != nil && !r.AccessWiring.Valid()) ||
			r.AccessGroupNodes != nil && (r.Plane != c.KickoffRequirementCompute || !r.AccessGroupNodes.Valid()) ||
			r.MinimumSurvivingGbps != nil && (r.Plane != c.KickoffRequirementCompute || *r.MinimumSurvivingGbps <= 0) ||
			r.MinimumNodeAccessGbps != nil && (r.Plane != c.KickoffRequirementCompute || *r.MinimumNodeAccessGbps <= 0) ||
			(deref(r.IndependentFailureDomains) || r.CompactReferenceSu != nil) && r.Plane != c.KickoffRequirementCompute ||
			r.ComputeCluster != nil && (r.Plane != c.KickoffRequirementCompute || strings.TrimSpace(*r.ComputeCluster) == "" || len([]rune(*r.ComputeCluster)) > 100) ||
			r.ComputePod != nil && (r.Plane != c.KickoffRequirementCompute || strings.TrimSpace(*r.ComputePod) == "" || len([]rune(*r.ComputePod)) > 100) ||
			r.MaxInterSuOversubscription != nil && (r.Plane != c.KickoffRequirementCompute || *r.MaxInterSuOversubscription < 1 || *r.MaxInterSuOversubscription > 64) ||
			r.MinimumUplinkPeers != nil && (r.Plane != c.KickoffRequirementOOB || *r.MinimumUplinkPeers <= 0) {
			return planningError("INVALID_SITE_NETWORK_REQUIREMENT", r.NetworkGroup+": 核对网络组及本平面的约束 / Check the network group and plane requirements")
		}
	}
	for _, medium := range deref(site.AllowedCableMedia) {
		if !medium.Valid() || !claim("medium", string(medium)) {
			return planningError("INVALID_SITE_CABLE_MEDIA", "核对允许的线缆介质 / Check allowed cable media")
		}
	}
	if site.PreferredCabling != nil && !site.PreferredCabling.Valid() {
		return planningError("INVALID_SITE_CABLE_PREFERENCE", "核对线缆方案偏好 / Check the cabling preference")
	}
	for _, x := range deref(site.ExternalLinks) {
		if !x.Network.Valid() || strings.TrimSpace(x.Label) == "" || strings.TrimSpace(x.Local.Device) == "" || strings.TrimSpace(x.Local.Port) == "" ||
			!claim("handoff", x.Label) || x.MinimumGbps != nil && *x.MinimumGbps <= 0 ||
			x.Remote != nil && (strings.TrimSpace(x.Remote.Device) == "" || strings.TrimSpace(x.Remote.Port) == "") {
			return planningError("INVALID_SITE_HANDOFF", x.Label+": 核对两端标识与速率 / Check handoff endpoints and rate")
		}
	}
	for _, x := range deref(site.StorageGroups) {
		if !x.Mode.Valid() || x.Source != nil && !x.Source.Valid() || !claim("storage", x.NetworkGroup) || x.MinimumHostGbps != nil && *x.MinimumHostGbps <= 0 ||
			x.MinimumMemberCount != nil && *x.MinimumMemberCount < 1 ||
			x.AggregateReadGbps != nil && *x.AggregateReadGbps <= 0 ||
			x.AggregateWriteGbps != nil && *x.AggregateWriteGbps <= 0 ||
			x.Intent != nil && (x.Mode != "dedicated" || !x.Intent.Solution.Valid() || !x.Intent.Transport.Valid() || x.Intent.LinkGbps < 1 || x.Intent.LinkGbps > 1600 || x.Intent.HostLinkGbps != nil && (*x.Intent.HostLinkGbps < 1 || *x.Intent.HostLinkGbps > 1600) || x.Intent.BackendLinkGbps != nil && (*x.Intent.BackendLinkGbps < 1 || *x.Intent.BackendLinkGbps > 1600)) {
			return planningError("INVALID_SITE_STORAGE_GROUP", x.NetworkGroup+": 核对存储接入方式与容量 / Check storage mode and capacity")
		}
	}
	for _, x := range deref(site.FacilityGroups) {
		if !x.Kind.Valid() || strings.TrimSpace(x.Label) == "" || !claim("facility", x.Label) || len(x.RackKeys) == 0 ||
			deref(x.AvailableW) < 0 || deref(x.AvailableAfterFailureW) < 0 {
			return planningError("INVALID_SITE_FACILITY_GROUP", x.Label+": 核对资源分区与容量 / Check facility zone and capacity")
		}
		for _, key := range x.RackKeys {
			if !claim("facility-members/"+x.Label, key) {
				return planningError("INVALID_SITE_FACILITY_GROUP", x.Label+": 柜位重复 / Duplicate rack")
			}
		}
	}
	return nil
}

func (s *Service) generationAccess(r *http.Request, permission string) (uuid.UUID, uuid.UUID, uuid.UUID, error) {
	plan, project, e := s.interactivePlanAccess(r, permission)
	if e != nil {
		return uuid.Nil, plan, project, e
	}
	id, e := iam.ID(r, "generationId")
	if e != nil {
		return id, plan, project, e
	}
	var found bool
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.planning_run WHERE generation_id=$1 AND plan_id=$2)`, id, plan).Scan(&found)
	if e == nil && !found {
		e = iam.Missing
	}
	return id, plan, project, e
}
func (s *Service) showGeneration(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	var out json.RawMessage
	if e := s.IAM.Pool.QueryRow(r.Context(), `SELECT `+planningRunJSON+planningRunFrom+` WHERE g.generation_id=$1`, id).Scan(&out); e != nil {
		return e
	}
	status := 200
	if r.Method == "POST" {
		status = 202
	}
	iam.JSON(w, status, out)
	return nil
}
func (s *Service) getGeneration(w http.ResponseWriter, r *http.Request) error {
	id, _, _, e := s.generationAccess(r, "kickoff.import.read")
	if e != nil {
		return e
	}
	return s.showGeneration(w, r, id)
}
func (s *Service) listGenerations(w http.ResponseWriter, r *http.Request) error {
	id, _, e := s.interactivePlanAccess(r, "kickoff.import.read")
	if e != nil {
		return e
	}
	return s.page(w, r, `SELECT `+planningRunJSON+`,g.generation_id::text`+planningRunFrom+` WHERE g.plan_id=$1 AND($2='' OR g.generation_id<nullif($2,'')::uuid) ORDER BY g.generation_id DESC LIMIT $3`, id)
}
func (s *Service) generationRecords(w http.ResponseWriter, r *http.Request) error {
	id, _, _, e := s.generationAccess(r, "kickoff.import.read")
	if e != nil {
		return e
	}
	if r.URL.Query().Get("kind") == "spare_sku" {
		return s.page(w, r, planningSpareSKUs+` SELECT jsonb_strip_nulls(jsonb_build_object('kind','spare_sku','record_key',sku,'status','planned','label',label,'asset_type',asset_type,'model_revision_id',sku,'length_m',length_m::numeric,'quantity',used,'planned_spare_quantity',planned,'additional_spare_quantity',extra,'requested_material_quantity',requested)),sku FROM skus WHERE sku>$3 ORDER BY sku LIMIT $4`, id, r.URL.Query().Get("solution"))
	}
	if r.URL.Query().Get("kind") == "connection_group" || (r.URL.Query().Get("kind") == "connection" && r.URL.Query().Get("group") != "") {
		return s.planningConnectionRecords(w, r, id)
	}
	return s.page(w, r, `SELECT record,record_key FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 AND($3='' OR kind=$3) AND($4='' OR group_key=$4) AND($5='' OR record->>'rack_key'=$5 OR (kind='resource' AND record->>'label'=$5)) AND($6='' OR record->>'plane'=$6) AND($7='' OR concat_ws(' ',record->>'label',record->>'model_label',record->>'endpoint_a',record->>'endpoint_b') ILIKE '%'||$7||'%') AND ($8='' OR COALESCE(record#>>'{reference_circuit,logical_plane}',record#>>'{item,attributes,engineering,network.planning_plane}')=$8) AND ($9='' OR COALESCE(record#>>'{reference_circuit,rail}',record#>>'{item,attributes,engineering,network.planning_rail}')=$9) AND ($10='' OR COALESCE(record#>>'{reference_circuit,architecture_id}',record#>>'{item,attributes,engineering,network.planning_architecture_id}')=$10) AND record_key>$11 ORDER BY record_key LIMIT $12`, id, r.URL.Query().Get("solution"), r.URL.Query().Get("kind"), r.URL.Query().Get("group"), r.URL.Query().Get("rack"), r.URL.Query().Get("plane"), r.URL.Query().Get("q"), r.URL.Query().Get("logical_plane"), r.URL.Query().Get("rail"), r.URL.Query().Get("architecture_id"))
}
func (s *Service) generatePlanning(w http.ResponseWriter, r *http.Request) error {
	id, project, e := s.interactivePlanAccess(r, "kickoff.import.create")
	if e != nil {
		return e
	}
	var in c.KickoffPlanningGenerate
	if e = iam.Decode(r, &in); e != nil {
		return e
	}
	if in.Mode != "ai" && in.Mode != "manual" && in.Mode != "existing" {
		return iam.Invalid
	}
	generation, _, e := s.writeResponse(r, "planning_generate", map[string]any{"plan": id, "request": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		generation := uuid.Must(uuid.NewV7())
		var version, proposal int
		var busy bool
		e := tx.QueryRow(r.Context(), `SELECT input_version,proposal_revision,EXISTS(SELECT 1 FROM kickoff.planning_run WHERE plan_id=$1 AND (state IN('queued','running') OR staging_state IN('queued','running'))) FROM kickoff.interactive_plan WHERE plan_id=$1 FOR UPDATE`, id).Scan(&version, &proposal, &busy)
		if e != nil {
			return generation, nil, e
		}
		if version != in.ExpectedInputVersion || proposal != in.ExpectedProposalRevision {
			return generation, nil, iam.Conflict
		}
		if busy {
			return generation, nil, failure("PLANNING_RUNNING")
		}
		job := uuid.New()
		payload := marsh(map[string]any{"import_id": id, "generation_id": generation, "actor_id": iam.Current(r).UserID, "operation": "planning_generate"})
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,max_attempts) VALUES($1,$2,$3,'import',$4,$5,1)`, job, iam.Current(r).TenantID, project, "planning:"+generation.String(), payload)
		if e != nil {
			return generation, nil, e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.planning_run(generation_id,plan_id,input_version,proposal_revision,worker_job_id,request) VALUES($1,$2,$3,$4,$5,$6)`, generation, id, version, proposal, job, marsh(in))
		return generation, marsh(map[string]any{"generation_id": generation}), e
	})
	if e != nil {
		return e
	}
	return s.showGeneration(w, r, generation)
}

// capture calls the existing authenticated command implementation in-process. It does
// not issue a second HTTP request, bypass domain validation or impersonate a session.
type planningCapture struct {
	bytes.Buffer
	header http.Header
	status int
}

func (w *planningCapture) Header() http.Header {
	if w.header == nil {
		w.header = http.Header{}
	}
	return w.header
}
func (w *planningCapture) WriteHeader(n int) { w.status = n }
func (s *Service) handlePlanning(ctx context.Context, j jobs.Job, checkpoint func(json.RawMessage) error) (runErr error) {
	started := time.Now()
	var payload struct{ ImportID, GenerationID, ActorID uuid.UUID }
	if e := json.Unmarshal(j.Payload, &payload); e != nil {
		return e
	}
	// Payload uses snake_case; decode into generated keys explicitly.
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(j.Payload, &raw)
	_ = json.Unmarshal(raw["import_id"], &payload.ImportID)
	_ = json.Unmarshal(raw["generation_id"], &payload.GenerationID)
	_ = json.Unmarshal(raw["actor_id"], &payload.ActorID)
	principal := &iam.Principal{UserID: payload.ActorID, TenantID: &j.TenantID, ProjectID: &j.ProjectID}
	var dep, pack *uuid.UUID
	if e := s.IAM.Pool.QueryRow(ctx, `SELECT deployment_id,(versions->>'knowledge_pack_revision')::uuid FROM kickoff.import_job WHERE import_id=$1`, payload.ImportID).Scan(&dep, &pack); e != nil {
		return e
	}
	principal.DeploymentID = dep
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, principal), "POST", "http://keel.internal/planning", nil)
	r.SetPathValue("planId", payload.ImportID.String())
	setImportOrigin(r, "interactive_engineering")
	if _, e := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create"); e != nil {
		return e
	}
	defer func() {
		if runErr != nil {
			_, _ = s.IAM.Pool.Exec(context.WithoutCancel(ctx), `UPDATE kickoff.planning_run SET state='failed',error=$2 WHERE generation_id=$1 AND state<>'succeeded'`, payload.GenerationID, planningFailureMessage(runErr))
		}
	}()
	stage := func(name string) error {
		if e := checkpoint(marsh(map[string]any{"stage": name})); e != nil {
			return e
		}
		_, e := s.IAM.Pool.Exec(ctx, `UPDATE kickoff.planning_run SET state='running',stage=$2 WHERE generation_id=$1`, payload.GenerationID, name)
		return e
	}
	if e := stage("matching"); e != nil {
		return e
	}
	var input c.KickoffInteractiveInput
	var inputRaw, requestRaw []byte
	var req c.KickoffPlanningGenerate
	e := s.IAM.Pool.QueryRow(ctx, `SELECT v.input,g.request FROM kickoff.planning_run g JOIN kickoff.planning_input_version v ON v.plan_id=g.plan_id AND v.version=g.input_version WHERE generation_id=$1`, payload.GenerationID).Scan(&inputRaw, &requestRaw)
	if e != nil {
		return e
	}
	_ = json.Unmarshal(inputRaw, &input)
	_ = json.Unmarshal(requestRaw, &req)
	var pinnedCatalog *planningModelsSnapshot
	if deref(req.Recalculate) == "cables" {
		var previous uuid.UUID
		var originalRaw []byte
		err := s.IAM.Pool.QueryRow(ctx, `SELECT g.generation_id,v.input FROM kickoff.planning_run g JOIN kickoff.planning_input_version v ON v.plan_id=g.plan_id AND v.version=g.input_version WHERE g.plan_id=$1 AND g.state='succeeded' AND g.generation_id<>$2 ORDER BY g.created_at DESC,g.generation_id DESC LIMIT 1`, payload.ImportID, payload.GenerationID).Scan(&previous, &originalRaw)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		var original c.KickoffInteractiveInput
		if err == nil {
			if err = json.Unmarshal(originalRaw, &original); err != nil {
				return err
			}
			if planning.SamePlacementInputs(original, input) {
				saved, err := s.readPlanningModels(ctx, *principal, payload.ImportID, previous)
				if err != nil {
					return err
				}
				pinnedCatalog = &saved
				// Preserve automatic model decisions from this exact generation.
				for i := range input.DeviceGroups {
					if input.DeviceGroups[i].ModelRevisionId != nil {
						continue
					}
					for _, group := range saved.Input.DeviceGroups {
						if group.GroupKey == input.DeviceGroups[i].GroupKey {
							input.DeviceGroups[i].ModelRevisionId = group.ModelRevisionId
							break
						}
					}
				}
			}
		}
	}
	input = planning.WithoutDraftAccessGrouping(input)
	// 交互式输入已经选择精确配置；资料导入仍沿原LookupImports流程，本入口不再模糊猜型号。
	ids := []uuid.UUID{}
	for _, g := range input.DeviceGroups {
		if g.ModelRevisionId == nil {
			return planningError("MODEL_REVISION_REQUIRED", g.GroupKey+": 请从型号库选择已发布配置 / Select a published catalog revision")
		}
		ids = append(ids, *g.ModelRevisionId)
	}
	for _, rack := range input.Resources {
		if rack.ModelRevisionId != nil {
			ids = append(ids, *rack.ModelRevisionId)
		}
		for _, pdu := range deref(rack.Pdus) {
			if pdu.ModelRevisionId != nil {
				ids = append(ids, *pdu.ModelRevisionId)
			}
		}
	}
	for _, choice := range deref(input.CableChoices) {
		ids = append(ids, choice.ModelRevisionId)
	}
	for _, id := range deref(input.OpticChoices) {
		ids = append(ids, id)
	}
	for _, demand := range deref(input.MaterialDemands) {
		ids = append(ids, demand.ModelRevisionId)
	}
	shuffleCables := map[uuid.UUID]bool{}
	shuffleOptics := map[uuid.UUID]bool{}
	if input.SiteConstraints != nil {
		for _, route := range deref(input.SiteConstraints.OpticalShuffleRoutes) {
			for _, id := range route.CableModelRevisionIds {
				shuffleCables[id] = true
			}
			for _, optic := range []*c.KickoffOpticalShuffleOptic{route.SourceOptic, route.DestinationOptic} {
				if optic != nil {
					shuffleOptics[optic.ModelRevisionId] = true
				}
			}
		}
	}
	for id := range shuffleCables {
		ids = append(ids, id)
	}
	for id := range shuffleOptics {
		ids = append(ids, id)
	}

	reader, ok := s.CMDB.(importModelTemplates)
	if !ok {
		return iam.Unavailable
	}
	models, e := reader.ImportModelTemplates(ctx, *principal, ids)
	if e != nil {
		return e
	}
	if err := applyPlanningModelProfiles(&input, models); err != nil {
		return err
	}
	if err := loadAssemblyMembers(ctx, *principal, reader, models); err != nil {
		return err
	}
	if pinnedCatalog != nil {
		// Only matching, explicitly requested revisions may extend a pinned snapshot.
		for id, m := range pinnedCatalog.Models {
			models[id] = m
		}
	}
	if err := s.loadDocumentPrograms(ctx, pack, models); err != nil {
		return err
	}
	input = planning.ResolveAccessArchitecture(input, models)
	// Model matches feed the exact same Skill input, without changing the immutable user snapshot.
	if _, e = s.IAM.Pool.Exec(ctx, `UPDATE kickoff.planning_run SET matched_input=$2 WHERE generation_id=$1`, payload.GenerationID, marsh(input)); e != nil {
		return e
	}

	var planningCatalog []cm.CmdbModelRevision
	if catalog, ok := s.CMDB.(interface {
		PlanningCatalog(context.Context, iam.Principal) ([]cm.CmdbModelRevision, error)
	}); ok {
		if pinnedCatalog != nil {
			planningCatalog = append(planningCatalog, pinnedCatalog.Cables...)
			for _, m := range pinnedCatalog.Models {
				planningCatalog = append(planningCatalog, m)
			}
		} else {
			planningCatalog, e = catalog.PlanningCatalog(ctx, *principal)
			if e != nil {
				return e
			}
		}
	}
	catalogIDs := make([]uuid.UUID, 0, len(models)+len(planningCatalog))
	for id := range models {
		catalogIDs = append(catalogIDs, id)
	}
	for _, m := range planningCatalog {
		catalogIDs = append(catalogIDs, m.ModelRevisionId)
	}
	modelTypes, e := s.planningModelTypes(ctx, *principal, catalogIDs)
	if e != nil {
		return e
	}
	materials := make(map[uuid.UUID]cm.CmdbModelRevision, len(deref(input.MaterialDemands)))
	for _, demand := range deref(input.MaterialDemands) {
		model, exists := models[demand.ModelRevisionId]
		if !exists || string(modelTypes[demand.ModelRevisionId]) != string(demand.MaterialType) {
			return planningError("MATERIAL_MODEL_REQUIRED", "请选择类型一致的已发布线缆或光模块配置 / Select a published cable or optic revision")
		}
		materials[demand.ModelRevisionId] = model
		planningCatalog = append(planningCatalog, model)
	}
	for _, choice := range deref(input.CableChoices) {
		if model, exists := models[choice.ModelRevisionId]; exists && modelTypes[model.ModelRevisionId] == "cable" {
			planningCatalog = append(planningCatalog, model)
		}
	}
	for _, id := range deref(input.OpticChoices) {
		if model, exists := models[id]; exists && modelTypes[id] == "optic" {
			planningCatalog = append(planningCatalog, model)
		}
	}
	for id := range shuffleCables {
		model, exists := models[id]
		if !exists || modelTypes[id] != "cable" {
			return planningError("OPTICAL_SHUFFLE_CABLE_REQUIRED", id.String()+": use an accessible published cable configuration")
		}
		planningCatalog = append(planningCatalog, model)
	}

	for id := range shuffleOptics {
		model, exists := models[id]
		if !exists || modelTypes[id] != "optic" {
			return planningError("OPTICAL_SHUFFLE_MODULE_REQUIRED", id.String()+": use an accessible published transceiver configuration")
		}
		planningCatalog = append(planningCatalog, model)
	}

	planningCatalog = uniquePlanningModels(planningCatalog)
	var cables []cm.CmdbModelRevision
	for _, m := range planningCatalog {
		if modelTypes[m.ModelRevisionId] == "cable" || modelTypes[m.ModelRevisionId] == "optic" {
			cables = append(cables, m)
			if !planning.IsRubinReferenceOptic(m) {
				continue
			}
		}
		// The BOM revision may already carry the program from this plan's fixed knowledge pack.
		if _, bound := models[m.ModelRevisionId]; !bound {
			models[m.ModelRevisionId] = m
		}
	}
	input, referenceChoices := planning.ResolveRubinReferenceChoices(input, models)
	if err := planning.ValidateArchitectureSelections(input, models, referenceChoices...); err != nil {
		return planningError("COMPUTE_ARCHITECTURE_CHANGED", err.Error())
	}
	nodePlans := map[string]c.KickoffHgxNcpSizing{}
	pinned := map[string]bool{}
	fabrics := map[string]*planning.ConfirmedFabric{}
	for _, req := range deref(deref(input.SiteConstraints).NetworkRequirements) {
		accepted := req.ConfirmedDesign
		if accepted == nil {
			continue
		}
		choice, ok := planning.ConfirmedNetworkChoice(input, req.NetworkGroup, models, referenceChoices)
		if !ok || req.Plane != "compute" || pack == nil || accepted.KnowledgePackRevisionId != *pack || accepted.ArchitectureId != deref(req.ComputeArchitectureId) || accepted.DesignDigest != planning.NetworkDesignDigest(choice, accepted.ProjectFabric) {
			return planningError("COMPUTE_ARCHITECTURE_CHANGED", req.NetworkGroup+"：设备或参考方案与已确认版本不一致，请在网络连接要求中重新确认。")
		}
		var published int
		var primarySource bool
		if err := s.IAM.Pool.QueryRow(ctx, `SELECT count(*),coalesce(bool_or(s.canonical_url=ANY($3::text[])),false) FROM platform.knowledge_pack p JOIN platform.knowledge_source s ON s.source_revision_id=ANY(p.source_revision_ids) WHERE p.revision_id=$1 AND p.state='passed' AND s.state IN ('approved','superseded') AND s.source_revision_id=ANY($2::uuid[])`, *pack, accepted.SourceRevisionIds, choice.Reference.SourceUrls).Scan(&published, &primarySource); err != nil {
			return err
		}
		if !primarySource || published == 0 || published != len(accepted.SourceRevisionIds) {
			return planningError("COMPUTE_ARCHITECTURE_CHANGED", req.NetworkGroup+"：已确认文档与固定知识包的来源修订不一致。")
		}
		if f := accepted.ProjectFabric; f != nil {
			if !slices.Contains(accepted.SourceRevisionIds, f.SourceRevisionId) {
				return planningError("COMPUTE_ARCHITECTURE_CHANGED", "融合网来源不属于已确认文档。")
			}
			var url string
			if err := s.IAM.Pool.QueryRow(ctx, "SELECT canonical_url FROM platform.knowledge_source WHERE source_revision_id=$1", f.SourceRevisionId).Scan(&url); err != nil {
				return err
			}
			compiled, err := planning.CompileConfirmedFabric(input, req.NetworkGroup, url, f, models)
			if err != nil {
				return planningError("COMPUTE_ARCHITECTURE_CHANGED", err.Error())
			}
			fabrics[req.NetworkGroup] = compiled
		}
		if choice.HgxNcpSizing != nil {
			nodePlans[req.NetworkGroup] = *choice.HgxNcpSizing
			referenceChoices = append(referenceChoices, c.KickoffPlanningReferenceChoices{NetworkGroup: req.NetworkGroup, Choices: []c.KickoffComputeArchitectureChoice{choice}})
		}
		pinned[req.NetworkGroup] = true
		for i := range referenceChoices {
			if referenceChoices[i].NetworkGroup == req.NetworkGroup {
				choice.Confirmation = accepted
				choice.Evidence = accepted.Evidence
				referenceChoices[i].Choices = []c.KickoffComputeArchitectureChoice{choice}
			}
		}
	}
	matchingTime := time.Since(started)
	proposalStarted := time.Now()
	if e = stage("proposal"); e != nil {
		return e
	}
	if req.Mode != "existing" {
		proposalReq := c.KickoffInteractiveProposalRequest{ExpectedRevision: req.ExpectedProposalRevision, Mode: c.KickoffInteractiveProposalRequestMode(req.Mode), ReferenceId: req.ReferenceId, ReferenceIds: req.ReferenceIds, PatternIds: req.PatternIds}
		r.Body = http.NoBody
		r.Body = ioBody(marsh(proposalReq))
		r.Header.Set("Idempotency-Key", "planning-proposal:"+payload.GenerationID.String())
		// Pass matched templates through an internal request-scoped value for this generation only.
		r = r.WithContext(context.WithValue(context.WithValue(context.WithValue(r.Context(), planningCatalogKey{}, planningCatalog), planningModelsKey{}, input), planningTemplatesKey{}, models))
		if confirmed, ok := planning.ConfirmedProposal(input, pinned); ok {
			r = r.WithContext(context.WithValue(r.Context(), planningConfirmedProposalKey{}, confirmed))
		}
		if e = s.proposeInteractive(&planningCapture{}, r); e != nil {
			return e
		}
	}
	var proposal c.KickoffEngineeringProposal
	var pRaw []byte
	proposalRev := req.ExpectedProposalRevision
	if req.Mode != "existing" {
		proposalRev++
	}
	// Use the version selected or created by this generation. A later
	// recommendation on the same draft cannot replace the queued recipe.
	if e = s.IAM.Pool.QueryRow(ctx, `SELECT proposal FROM kickoff.interactive_proposal_version WHERE plan_id=$1 AND revision=$2`, payload.ImportID, proposalRev).Scan(&pRaw); e != nil {
		if e == pgx.ErrNoRows {
			return planningError("PROPOSAL_REQUIRED", "请选择参考方案 / Select a reference pattern")
		}
		return e
	}
	if e = json.Unmarshal(pRaw, &proposal); e != nil {
		return planningError("PROPOSAL_REQUIRED", "请选择参考方案 / Select a reference pattern")
	}
	if req.Mode == "existing" {
		if confirmed, ok := planning.ConfirmedProposal(input, pinned); ok {
			proposal.ReferenceId, proposal.ReferenceIds, proposal.PatternIds, proposal.KnowledgeEvidenceRefs = confirmed.ReferenceId, confirmed.ReferenceIds, confirmed.PatternIds, confirmed.KnowledgeEvidenceRefs
			proposal = planning.ApplyNetworkIntent(input, proposal)
		}
	}
	proposalTime := time.Since(proposalStarted)
	if e = stage("network"); e != nil {
		return e
	}
	input, constraintIssues := planning.ApplyPlacementConstraints(input, proposal)
	confirmedNetworks := selectedComputeNetworks(input)
	networks := slices.DeleteFunc(slices.Clone(confirmedNetworks), func(n c.KickoffEffectiveComputeNetwork) bool { return pinned[n.NetworkGroup] })
	for _, group := range referenceChoices {
		if pinned[group.NetworkGroup] {
			continue
		}
		for _, choice := range group.Choices {
			if !slices.ContainsFunc(networks, func(n c.KickoffEffectiveComputeNetwork) bool {
				return n.NetworkGroup == group.NetworkGroup && n.ReferenceId == choice.Reference.ReferenceId
			}) {
				networks = append(networks, c.KickoffEffectiveComputeNetwork{NetworkGroup: group.NetworkGroup,
					ReferenceId: choice.Reference.ReferenceId, Technology: c.KickoffEffectiveComputeNetworkTechnology(choice.Technology), PatternId: choice.PatternId})
			}
		}
	}
	if len(networks) > 0 && s.Skill != nil {
		profiles := make([]string, 0, len(input.EquipmentProfiles))
		for _, profile := range input.EquipmentProfiles {
			profiles = append(profiles, string(profile))
		}
		knowledgeContext := skill.PlanningContext(input, nil, networks...)
		knowledgeContext["network_architecture_skill"] = true
		evidence, missing, _, _ := s.Skill.DemandReferenceEvidence(ctx, skill.Input{
			PackRevision: pack, Context: knowledgeContext, EquipmentProfiles: profiles,
		}, networks)
		for _, network := range confirmedNetworks {
			if !pinned[network.NetworkGroup] && slices.Contains(missing, network.ReferenceId) {
				return planningError("COMPUTE_ARCHITECTURE_CHANGED", fmt.Sprintf(
					"%s：固定知识包缺少所选参考 %s 的组网或定容证据，请返回网络连接要求重新核对 / Review the selected reference in Network Requirements", network.NetworkGroup, network.ReferenceId))
			}
		}
		for i := range referenceChoices {
			group := &referenceChoices[i]
			if pinned[group.NetworkGroup] {
				continue
			}
			group.Choices = slices.DeleteFunc(group.Choices, func(choice c.KickoffComputeArchitectureChoice) bool {
				return slices.Contains(missing, choice.Reference.ReferenceId)
			})
			for j := range group.Choices {
				applyComputeEvidence(&group.Choices[j], evidence)
			}
		}
		referenceChoices = slices.DeleteFunc(referenceChoices, func(group c.KickoffPlanningReferenceChoices) bool { return len(group.Choices) == 0 })
	}
	demand := input
	designs := planning.RubinDesigns(planning.ReferencePlans(input, proposal, models), referenceChoices)
	type preparedDesign struct {
		input    c.KickoffInteractiveInput
		proposal c.KickoffEngineeringProposal
		networks []c.KickoffEffectiveComputeNetwork
		issues   []c.KickoffPlanningIssue
		spares   []c.KickoffPlanningRecord
	}
	prepared := make(map[string]preparedDesign, len(designs))
	for _, d := range designs {
		design, networks := planning.ApplyReferenceRequirements(d.Input, d.Proposal, models)
		design, modes := planning.ApplyProposalModes(design, d.Proposal, models)
		design = planning.ApplyWiringLayout(design, d.Proposal, models)
		sized, issues := planning.SizeSwitches(design, d.Proposal, models)
		sized, stockIssues := planning.SizeConfirmedFabrics(sized, fabrics)
		issues = append(issues, stockIssues...)
		for _, group := range referenceChoices {
			for _, choice := range group.Choices {
				if choice.HgxNcpSizing != nil && choice.Confirmation != nil {
					issues = append(issues, planning.NodeFabricSpares(design, group.NetworkGroup, choice)...)
					sized = planning.ApplyNodeFabricGroups(sized, group.NetworkGroup, choice)
				}
			}
		}
		sized = planning.ApplyRubinDesignModes(sized, models, d)
		for _, group := range referenceChoices {
			var chosen *c.KickoffComputeArchitectureChoice
			for _, req := range deref(deref(design.SiteConstraints).NetworkRequirements) {
				if req.NetworkGroup != group.NetworkGroup || req.Plane != "compute" {
					continue
				}
				for j := range group.Choices {
					if deref(req.ComputeArchitectureId) == deref(group.Choices[j].ArchitectureId) {
						chosen = &group.Choices[j]
						break
					}
				}
			}
			if chosen == nil {
				continue
			}
			issues = append(issues, deref(chosen.Findings)...)
			if _, exists := d.Rubin[group.NetworkGroup]; exists {
				version, requiresSpine := 2, true
				networks = append(networks, c.KickoffEffectiveComputeNetwork{NetworkGroup: group.NetworkGroup,
					ReferenceId: chosen.Reference.ReferenceId, PatternId: "roce-rail-leaf-spine",
					Technology: "roce", RoceVersion: &version, SpineRequired: &requiresSpine})
			}
		}
		issues = append(issues, d.Spares...)
		prepared[d.Key] = preparedDesign{sized, d.Proposal, networks, append(append(modes, issues...), constraintIssues...), planning.PlannedSpareRecords(demand, issues)}
	}
	input = prepared[designs[0].Key].input
	if _, e = s.IAM.Pool.Exec(ctx, `UPDATE kickoff.planning_run SET matched_input=$2 WHERE generation_id=$1`, payload.GenerationID, marsh(input)); e != nil {
		return e
	}

	var result planning.Result
	var priorID *uuid.UUID
	var priorInputRaw, priorSolutionsRaw []byte
	var priorAlgorithm string
	var priorProposalRev int
	e = s.IAM.Pool.QueryRow(ctx, `SELECT generation_id,matched_input,solutions,coalesce(solutions->0->>'algorithm_version',''),proposal_revision FROM kickoff.planning_run WHERE plan_id=$1 AND state='succeeded' AND generation_id<>$2 ORDER BY created_at DESC LIMIT 1`, payload.ImportID, payload.GenerationID).Scan(&priorID, &priorInputRaw, &priorSolutionsRaw, &priorAlgorithm, &priorProposalRev)
	if e != nil && e != pgx.ErrNoRows {
		return e
	}
	var priorInput c.KickoffInteractiveInput
	_ = json.Unmarshal(priorInputRaw, &priorInput)
	var priorSolutions []c.KickoffPlanningSolution
	if priorID != nil {
		if e = json.Unmarshal(priorSolutionsRaw, &priorSolutions); e != nil {
			return e
		}
	}
	sameDesigns := len(priorSolutions) == len(designs) && len(designs) > 0
	for _, solution := range priorSolutions {
		d, ok := prepared[solution.SolutionKey]
		previous := priorInput
		if solution.EffectiveDeviceGroups != nil {
			previous.DeviceGroups = *solution.EffectiveDeviceGroups
		}
		current := d.input
		previous.SiteConstraints, current.SiteConstraints = nil, nil // Site inputs are checked on the primary design below.
		sameDesigns = sameDesigns && ok && planning.SamePlacementInputs(previous, current)
	}
	if len(fabrics) == 0 && len(nodePlans) == 0 && (deref(req.Recalculate) == "cables" || !planning.CableRoutingChanged(priorInput, input)) && len(referenceChoices) == 0 && len(shuffleCables) == 0 && sameDesigns && priorID != nil && priorAlgorithm == planning.Version && priorProposalRev == proposalRev && planning.SamePlacementInputs(priorInput, input) && deref(req.Recalculate) != "all" {
		// Recalculating cables reuses the prior generation's exact catalog;
		// only an explicit user SKU choice may extend it. Full regeneration refreshes it.
		var pinned planningModelsSnapshot
		if pinnedCatalog != nil {
			pinned = *pinnedCatalog
		} else {
			pinned, e = s.readPlanningModels(ctx, *principal, payload.ImportID, *priorID)
			if e != nil {
				return e
			}
		}
		for _, choice := range deref(input.CableChoices) {
			if m, ok := models[choice.ModelRevisionId]; ok {
				pinned.Cables = append(pinned.Cables, m)
			}
		}
		for _, id := range deref(input.OpticChoices) {
			if model, ok := models[id]; ok && modelTypes[id] == "optic" {
				pinned.Cables = append(pinned.Cables, model)
			}
		}
		for _, m := range materials {
			pinned.Cables = append(pinned.Cables, m)
		}
		pinned.Cables = uniquePlanningModels(pinned.Cables)
		pinnedIDs := make([]uuid.UUID, 0, len(pinned.Models)+len(pinned.Cables))
		for id := range pinned.Models {
			pinnedIDs = append(pinnedIDs, id)
		}
		for _, m := range pinned.Cables {
			pinnedIDs = append(pinnedIDs, m.ModelRevisionId)
		}
		modelTypes, e = s.planningModelTypes(ctx, *principal, pinnedIDs)
		if e != nil {
			return e
		}
		models, cables = pinned.Models, uniquePlanningModels(pinned.Cables)
		if e = stage("cables"); e != nil {
			return e
		}
		result = planning.Result{Records: map[string][]c.KickoffPlanningRecord{}, SpineRequired: map[string]map[string]bool{}, Metrics: map[string]float32{"reused_placement": 1}}
		for _, solution := range priorSolutions {
			key := solution.SolutionKey
			rows, err := s.IAM.Pool.Query(ctx, `SELECT record FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 ORDER BY record_key`, priorID, key)
			if err != nil {
				return err
			}
			records, err := pgx.CollectRows(rows, pgx.RowTo[c.KickoffPlanningRecord])
			if err != nil {
				return err
			}
			restorePlanningDeviceKeys(records)
			variant := prepared[key].input
			var rewire []c.KickoffEngineeringProposal
			if planning.CableRoutingChanged(priorInput, input) {
				rewire = append(rewire, prepared[key].proposal)
			}
			if solution.EffectiveNetworkRequirements != nil {
				site := deref(input.SiteConstraints)
				site.NetworkRequirements = solution.EffectiveNetworkRequirements
				variant.SiteConstraints = &site
			}
			recalculated := planning.RecalculateCables(variant, models, cables, solution, records, modelTypes, rewire...)
			result.Solutions = append(result.Solutions, recalculated.Solutions...)
			result.Records[key] = recalculated.Records[key]
			result.SpineRequired[key] = recalculated.SpineRequired[key]
			for _, metric := range []string{"connections", "cable_ms", "total_ms"} {
				result.Metrics[metric] += recalculated.Metrics[metric]
			}
		}
	} else {
		result = planning.Result{Records: map[string][]c.KickoffPlanningRecord{}, SpineRequired: map[string]map[string]bool{}, Metrics: map[string]float32{}}
		for _, d := range designs {
			design := prepared[d.Key]
			computed, err := planning.ComputeConfirmed(design.input, design.proposal, models, cables, modelTypes, stage, d.Rubin, fabrics, nodePlans)
			if err != nil {
				return err
			}
			solution := computed.Solutions[0]
			records, spine := computed.Records[solution.SolutionKey], computed.SpineRequired[solution.SolutionKey]
			solution.SolutionKey = d.Key
			result.Solutions = append(result.Solutions, solution)
			result.Records[d.Key], result.SpineRequired[d.Key] = records, spine
			for name, n := range computed.Metrics {
				if name == "devices" || name == "process_heap_bytes" {
					result.Metrics[name] = max(result.Metrics[name], n)
				} else {
					result.Metrics[name] += n
				}
			}
		}
	}

	for i := range result.Solutions {
		key := result.Solutions[i].SolutionKey
		design := prepared[key]
		if len(referenceChoices) > 0 {
			result.Solutions[i].ComputeReferenceChoices = &referenceChoices
		}
		if len(designs) > 1 {
			result.Solutions[i].EffectiveDeviceGroups = &design.input.DeviceGroups
		}
		computeNetworks, modeIssues, spareRecords := design.networks, design.issues, design.spares
		if len(computeNetworks) > 0 {
			networks := slices.Clone(computeNetworks)
			for n := range networks {
				group := networks[n].NetworkGroup
				for _, req := range deref(result.Solutions[i].EffectiveNetworkRequirements) {
					if req.NetworkGroup == group && req.Plane == c.KickoffRequirementCompute && req.AccessGroupNodes != nil && req.CompactReferenceSu == nil && networks[n].DefaultedFields != nil {
						fields := slices.DeleteFunc(slices.Clone(*networks[n].DefaultedFields), func(name string) bool { return name == "compact_reference_su" })
						networks[n].DefaultedFields = &fields
					}
				}
				if required, ok := result.SpineRequired[key][group]; ok {
					networks[n].SpineRequired = &required
				} else {
					for _, prior := range deref(result.Solutions[i].ComputeNetworks) {
						if prior.NetworkGroup == group {
							networks[n].SpineRequired = prior.SpineRequired
						}
					}
				}
			}
			result.Solutions[i].ComputeNetworks = &networks
		}
		result.Solutions[i].Issues = append(result.Solutions[i].Issues, modeIssues...)
		result.Records[key] = slices.DeleteFunc(result.Records[key], func(record c.KickoffPlanningRecord) bool { return record.Status == "planned_spare" })
		result.Records[key] = append(result.Records[key], spareRecords...)
		balance, shortages := materialSpares(deref(input.MaterialDemands), materials, result.Records[key])
		result.Records[key] = append(result.Records[key], balance...)
		result.Solutions[i].Issues = append(result.Solutions[i].Issues, shortages...)
		modeIssues = append(slices.Clone(modeIssues), shortages...)
		for n, issue := range modeIssues {
			message, count := issue.Code+": "+issue.Message, issue.Count
			result.Records[key] = append(result.Records[key], c.KickoffPlanningRecord{RecordKey: fmt.Sprintf("90-mode:%05d", n), Kind: "issue", Label: issue.Subject, Status: string(issue.Severity), Message: &message, Quantity: &count})
		}
	}
	result.KeepDistinctWiring()
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	if e = assignPlanningDeviceNames(ctx, tx, j.TenantID, j.ProjectID, principal.DeploymentID, result, func(key string) []c.KickoffInteractiveDeviceGroup {
		return prepared[key].input.DeviceGroups
	}); e != nil {
		return e
	}
	ms := func(t time.Duration) float32 { return float32(t.Microseconds()) / 1000 }
	result.Metrics["matching_ms"] = ms(matchingTime)
	result.Metrics["proposal_ms"] = ms(proposalTime)
	persistStarted := time.Now()
	// The indexed planning_record rows are persisted atomically with this manifest.
	// Duplicating engineering records in the manifest can exceed the upload limit.
	snapshot := map[string]any{"generation_id": payload.GenerationID, "input_version": req.ExpectedInputVersion, "proposal_revision": proposalRev, "input": input, "proposal": proposal, "algorithm_version": planning.Version, "engineering_catalog": skill.EngineeringCatalog(), "models": models, "cable_model_revisions": cables, "model_types": modelTypes, "solutions": result.Solutions, "metrics": result.Metrics}
	source, e := s.planningSnapshot(r, tx, j.ProjectID, payload.ImportID, snapshot)
	if e != nil {
		return e
	}
	cohorts := make(map[string]planningConnectionGroups, len(result.Solutions))
	for _, solution := range result.Solutions {
		key := solution.SolutionKey
		groups, err := preparePlanningCohorts(ctx, tx, result.Records[key])
		if err != nil {
			return err
		}
		cohorts[key] = groups
	}
	solutionIndex, recordIndex := 0, 0
	count, e := tx.CopyFrom(ctx, pgx.Identifier{"kickoff", "planning_record"}, []string{"generation_id", "solution_key", "record_key", "kind", "group_key", "record"}, pgx.CopyFromFunc(func() ([]any, error) {
		for solutionIndex < len(result.Solutions) {
			key := result.Solutions[solutionIndex].SolutionKey
			records := result.Records[key]
			if recordIndex == len(records) {
				solutionIndex++
				recordIndex = 0
				continue
			}
			record := records[recordIndex]
			recordIndex++
			return []any{payload.GenerationID, key, record.RecordKey, string(record.Kind), deref(record.GroupKey), marsh(record)}, nil
		}
		return nil, nil
	}))
	if e != nil {
		return e
	}
	solutionIndex, recordIndex = 0, 0
	_, e = tx.CopyFrom(ctx, pgx.Identifier{"kickoff", "planning_connection_cohort"},
		[]string{"generation_id", "solution_key", "group_key", "record_key"}, pgx.CopyFromFunc(func() ([]any, error) {
			for solutionIndex < len(result.Solutions) {
				key := result.Solutions[solutionIndex].SolutionKey
				records := result.Records[key]
				if recordIndex == len(records) {
					solutionIndex++
					recordIndex = 0
					continue
				}
				record := records[recordIndex]
				recordIndex++
				if record.Kind == "connection" {
					groups := cohorts[key]
					return []any{payload.GenerationID, key, groups.keys[groups.connection(record)], record.RecordKey}, nil
				}
			}
			return nil, nil
		}))
	if e != nil {
		return e
	}
	result.Metrics["persistence_ms"] = ms(time.Since(persistStarted))
	result.Metrics["elapsed_ms"] = ms(time.Since(started))
	_, e = tx.Exec(ctx, `UPDATE kickoff.planning_run SET state='succeeded',stage='review',solutions=$2,metrics=$3,proposal=$4,proposal_revision=$5,source_document_id=$6,record_count=$7 WHERE generation_id=$1`, payload.GenerationID, marsh(result.Solutions), marsh(result.Metrics), marsh(proposal), proposalRev, source, count)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}

type planningConfirmedProposalKey struct{}
type planningModelsKey struct{}
type planningTemplatesKey struct{}
type planningCatalogKey struct{}

func ioBody(b []byte) *planningReader { return &planningReader{bytes.NewReader(b)} }

type planningReader struct{ *bytes.Reader }

func (*planningReader) Close() error { return nil }
func deref[T any](p *T) (v T) {
	if p != nil {
		return *p
	}
	return
}

func (s *Service) selectPlanning(w http.ResponseWriter, r *http.Request) error {
	generation, plan, project, e := s.generationAccess(r, "kickoff.review.approve")
	if e != nil {
		return e
	}
	var in c.KickoffPlanningSelect
	if e = iam.Decode(r, &in); e != nil {
		return e
	}
	if deref(in.ConfirmCommit) {
		var dep *uuid.UUID
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT deployment_id FROM kickoff.import_job WHERE import_id=$1`, plan).Scan(&dep); e != nil {
			return e
		}
		if e = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, iam.Current(r), project, dep, "cmdb.assets.update", true); e != nil {
			return e
		}
	}
	_, _, e = s.writeResponse(r, "planning_select", map[string]any{"generation": generation, "selection": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if e := s.reviewIdle(r, tx, plan); e != nil {
			return generation, nil, e
		}
		var version, runVersion, count int
		var state string
		var staged *string
		var stagingState *string
		var stageJob *uuid.UUID
		var busy bool
		e := tx.QueryRow(r.Context(), `SELECT p.input_version,g.input_version,g.state,g.staged_solution,CASE WHEN sw.status IN ('failed','cancelled') AND g.staging_state IS DISTINCT FROM 'succeeded' THEN 'failed' ELSE g.staging_state END,g.stage_job_id,(SELECT count(*) FROM kickoff.planning_record WHERE generation_id=g.generation_id AND solution_key=$3 AND record ? 'item'),EXISTS(SELECT 1 FROM kickoff.planning_run WHERE plan_id=$2 AND staging_state IN('queued','running')) FROM kickoff.planning_run g JOIN kickoff.interactive_plan p USING(plan_id) LEFT JOIN kickoff.job sw ON sw.job_id=g.stage_job_id WHERE g.generation_id=$1 FOR UPDATE OF p,g`, generation, plan, in.SolutionKey).Scan(&version, &runVersion, &state, &staged, &stagingState, &stageJob, &count, &busy)
		if e != nil {
			return generation, nil, e
		}
		if version != in.ExpectedInputVersion || version != runVersion {
			return generation, nil, iam.Conflict
		}
		if state != "succeeded" || count == 0 {
			return generation, nil, iam.Invalid
		}
		var missingReferenceWiring bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS (
 SELECT 1 FROM kickoff.planning_run g
 CROSS JOIN LATERAL jsonb_array_elements(g.solutions) AS solution
 WHERE g.generation_id=$1 AND solution->>'solution_key'=$2
 AND (
   `+pendingWiringSQL+`
 )
)`, generation, in.SolutionKey).Scan(&missingReferenceWiring); e != nil {
			return generation, nil, e
		}
		if missingReferenceWiring {
			return generation, nil, planningError("RUBIN_NCP_PHYSICAL_WIRING_REQUIRED",
				"请先核对施工端接、光路与物料后重新生成 / Resolve the project circuit and material findings before publishing")
		}

		if staged != nil && *staged == in.SolutionKey && deref(stagingState) == "failed" && stageJob != nil {
			_, e = tx.Exec(r.Context(), `UPDATE kickoff.job SET status='queued',attempts=0,error_code=NULL,cancel_requested=false,available_at=now(),payload=payload||jsonb_build_object('actor_id',$2::text,'confirm_commit',$3::boolean) WHERE job_id=$1`, stageJob, iam.Current(r).UserID.String(), deref(in.ConfirmCommit))
			if e != nil {
				return generation, nil, e
			}
			_, e = tx.Exec(r.Context(), `UPDATE kickoff.planning_run SET staging_state='queued',stage_error=NULL WHERE generation_id=$1`, generation)
			return generation, marsh(map[string]any{"generation_id": generation}), e
		}
		if staged != nil && *staged == in.SolutionKey && deref(stagingState) == "succeeded" && deref(in.ConfirmCommit) {
			return generation, marsh(map[string]any{"generation_id": generation}), nil
		}
		if staged != nil || busy {
			return generation, nil, failure("PLANNING_ALREADY_STAGED")
		}

		extra, e := stageAdditionalSpares(r.Context(), tx, generation, in.SolutionKey, deref(in.AdditionalSpares))
		if e != nil {
			return generation, nil, e
		}
		stagingImport := uuid.New()
		var source uuid.UUID
		var name string
		var dep *uuid.UUID
		var versions []byte
		e = tx.QueryRow(r.Context(), `SELECT g.source_document_id,j.display_name,j.deployment_id,j.versions FROM kickoff.planning_run g JOIN kickoff.import_job j ON j.import_id=g.plan_id WHERE g.generation_id=$1`, generation).Scan(&source, &name, &dep, &versions)
		if e != nil {
			return generation, nil, e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,deployment_id,created_by,display_name,mode,state,versions,origin_mode) VALUES($1,$2,$3,$4,$5,$6,'incremental','awaiting_review',$7,'interactive_engineering')`, stagingImport, iam.Current(r).TenantID, project, dep, iam.Current(r).UserID, name+" / "+in.SolutionKey, versions)
		if e != nil {
			return generation, nil, e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.import_file(import_id,source_document_id,tenant_id,project_id,state) VALUES($1,$2,$3,$4,'succeeded')`, stagingImport, source, iam.Current(r).TenantID, project)
		if e != nil {
			return generation, nil, e
		}

		job := uuid.New()
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload,max_attempts) VALUES($1,$2,$3,'import',$4,$5,1)`, job, iam.Current(r).TenantID, project, "planning-stage:"+generation.String(), marsh(map[string]any{"import_id": plan, "generation_id": generation, "actor_id": iam.Current(r).UserID, "operation": "planning_stage", "confirm_commit": deref(in.ConfirmCommit)}))
		if e != nil {
			return generation, nil, e
		}
		_, e = tx.Exec(r.Context(), `UPDATE kickoff.planning_run SET staged_solution=$2,staging_state='queued',stage_job_id=$3,staged_count=0,staging_import_id=$4,record_count=record_count+$5 WHERE generation_id=$1`, generation, in.SolutionKey, job, stagingImport, extra)
		return generation, marsh(map[string]any{"generation_id": generation}), e
	})
	if e != nil {
		return e
	}
	if deref(in.ConfirmCommit) {
		var staged string
		var importID uuid.UUID
		if err := s.IAM.Pool.QueryRow(r.Context(), `SELECT coalesce(staging_state,''),staging_import_id FROM kickoff.planning_run WHERE generation_id=$1`, generation).Scan(&staged, &importID); err != nil {
			return err
		}
		if staged == "succeeded" {
			if err := s.confirmPlanningImport(r, importID); err != nil {
				return err
			}
		}
	}
	return s.showGeneration(w, r, generation)
}
func (s *Service) handlePlanningStage(ctx context.Context, j jobs.Job) (err error) {
	var p struct {
		ImportID      uuid.UUID `json:"import_id"`
		GenerationID  uuid.UUID `json:"generation_id"`
		ActorID       uuid.UUID `json:"actor_id"`
		ConfirmCommit bool      `json:"confirm_commit"`
	}
	if err = json.Unmarshal(j.Payload, &p); err != nil {
		return err
	}
	defer func() {
		if err != nil && !errors.Is(err, jobs.ErrYield) {
			_, _ = s.IAM.Pool.Exec(context.WithoutCancel(ctx), `UPDATE kickoff.planning_run SET staging_state='failed',stage_error=$2 WHERE generation_id=$1`, p.GenerationID, err.Error())
		}
	}()
	var solution string
	var revision int
	var stagingImport uuid.UUID
	var dep *uuid.UUID
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT staged_solution,g.proposal_revision,j.deployment_id,g.staging_import_id FROM kickoff.planning_run g JOIN kickoff.import_job j ON j.import_id=g.plan_id WHERE generation_id=$1 AND g.stage_job_id=$2`, p.GenerationID, j.ID).Scan(&solution, &revision, &dep, &stagingImport); err != nil {
		return err
	}
	principal := &iam.Principal{UserID: p.ActorID, TenantID: &j.TenantID, ProjectID: &j.ProjectID, DeploymentID: dep}
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, principal), "POST", "http://keel.internal/planning-stage", nil)
	r.SetPathValue("planId", p.ImportID.String())
	setImportOrigin(r, "interactive_engineering")
	// Resume by stable record key and idempotent stage command; completed batches are not re-created.
	var after string
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT coalesce(checkpoint->>'after','') FROM kickoff.job WHERE job_id=$1`, j.ID).Scan(&after); err != nil {
		return err
	}
	until := time.Now().Add(15 * time.Second)
	for time.Now().Before(until) {
		rows, e := s.IAM.Pool.Query(ctx, `SELECT record_key,record->'item' FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 AND record ? 'item' AND record_key>$3 ORDER BY record_key LIMIT 200`, p.GenerationID, solution, after)
		if e != nil {
			return e
		}
		items := []c.KickoffInteractiveItem{}
		last := after
		for rows.Next() {
			var b []byte
			var v c.KickoffInteractiveItem
			if e = rows.Scan(&last, &b); e != nil {
				rows.Close()
				return e
			}
			if e = json.Unmarshal(b, &v); e != nil {
				rows.Close()
				return e
			}
			items = append(items, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(items) == 0 {
			if err = s.prepareCommitGroups(ctx, j, stagingImport); err != nil {
				return err
			}
			if p.ConfirmCommit {
				if err = s.confirmPlanningImport(r, stagingImport); err != nil {
					return err
				}
			}
			_, err = s.IAM.Pool.Exec(ctx, `UPDATE kickoff.planning_run SET staging_state='succeeded' WHERE generation_id=$1`, p.GenerationID)
			return err
		}
		r = r.WithContext(context.WithValue(context.WithValue(r.Context(), planningStageGenerationKey{}, p.GenerationID.String()), planningStagingImportKey{}, stagingImport))
		r.Header.Set("Idempotency-Key", "planning-stage:"+p.GenerationID.String()+":"+last)
		r.Body = ioBody(marsh(c.KickoffInteractiveStage{ExpectedProposalRevision: revision, Items: items}))
		if e = s.stageInteractive(&planningCapture{}, r); e != nil {
			return e
		}
		tx, e := s.IAM.Pool.Begin(ctx)
		if e != nil {
			return e
		}
		if e = fence(ctx, tx, j); e != nil {
			tx.Rollback(ctx)
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.planning_run SET staging_state='running',staged_count=staged_count+$2 WHERE generation_id=$1`, p.GenerationID, len(items)); e != nil {
			tx.Rollback(ctx)
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.job SET checkpoint=$2 WHERE job_id=$1`, j.ID, marsh(map[string]any{"after": last})); e != nil {
			tx.Rollback(ctx)
			return e
		}
		if e = tx.Commit(ctx); e != nil {
			return e
		}
		after = last
	}
	return jobs.ErrYield
}
func sameArchitecture(a, b c.KickoffInteractiveInput) bool {
	return bytes.Equal(marsh(a.SiteConstraints), marsh(b.SiteConstraints)) &&
		bytes.Equal(marsh(a.DeviceGroups), marsh(b.DeviceGroups)) &&
		bytes.Equal(marsh(a.MaterialDemands), marsh(b.MaterialDemands)) &&
		bytes.Equal(marsh(a.OpticChoices), marsh(b.OpticChoices)) &&
		bytes.Equal(marsh(a.CableChoices), marsh(b.CableChoices)) &&
		bytes.Equal(marsh(a.Resources), marsh(b.Resources)) &&
		bytes.Equal(marsh(a.EquipmentProfiles), marsh(b.EquipmentProfiles)) &&
		deref(a.CablingMethod) == deref(b.CablingMethod) &&
		a.NetworkTechnology == b.NetworkTechnology && deref(a.ComputePattern) == deref(b.ComputePattern) &&
		slices.Equal(a.Constraints, b.Constraints) && slices.Equal(a.Objectives, b.Objectives) &&
		slices.Equal(deref(a.CustomerNotes), deref(b.CustomerNotes)) &&
		deref(a.IncludeOob) == deref(b.IncludeOob) && deref(a.IncludeStorage) == deref(b.IncludeStorage)
}

func excelOptional[T any](v *T) any {
	if v == nil {
		return ""
	}
	return *v
}
func excelUUID(v *uuid.UUID) string {
	if v == nil {
		return ""
	}
	return v.String()
}

func selectedComputeNetworks(input c.KickoffInteractiveInput) []c.KickoffEffectiveComputeNetwork {
	var confirmedNetworks []c.KickoffEffectiveComputeNetwork
	for _, req := range deref(deref(input.SiteConstraints).NetworkRequirements) {
		if req.ComputeArchitectureId != nil {
			confirmedNetworks = append(confirmedNetworks, c.KickoffEffectiveComputeNetwork{
				NetworkGroup: req.NetworkGroup, ReferenceId: deref(req.ComputeReference),
				Technology: c.KickoffEffectiveComputeNetworkTechnology(deref(req.ComputeTechnology)), PatternId: string(deref(req.ComputePattern)),
			})
		}
	}
	return confirmedNetworks
}
