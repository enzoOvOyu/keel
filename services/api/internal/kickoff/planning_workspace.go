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
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

const planningRunJSON = `jsonb_build_object('generation_id',g.generation_id,'plan_id',g.plan_id,'input_version',g.input_version,'proposal_revision',g.proposal_revision,'state',CASE WHEN w.status IN ('failed','cancelled') THEN w.status ELSE g.state END,'stage',g.stage,'error',g.error,'solutions',g.solutions,'metrics',g.metrics,'created_at',g.created_at,'staged_solution',g.staged_solution,'staged_count',g.staged_count,'record_count',g.record_count,'staging_state',CASE WHEN sw.status IN ('failed','cancelled') AND g.staging_state IS DISTINCT FROM 'succeeded' THEN 'failed' ELSE g.staging_state END,'stage_error',coalesce(g.stage_error,CASE WHEN sw.status IN ('failed','cancelled') AND g.staging_state IS DISTINCT FROM 'succeeded' THEN coalesce(sw.error_code,'PLANNING_STAGE_INTERRUPTED') END),'matched_groups',coalesce(g.matched_input->'device_groups','[]'::jsonb),'proposal',g.proposal,'staging_import_id',g.staging_import_id)`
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
	if e = iam.Decode(r, &in); e != nil {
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
	if in.ComputePattern != nil && !in.ComputePattern.Valid() || in.CablingMethod != nil && !in.CablingMethod.Valid() {
		return iam.Invalid
	}
	if strings.TrimSpace(in.DisplayName) == "" || len(in.DeviceGroups) < 1 || len(in.DeviceGroups) > 200 || len(in.Resources) > 2000 {
		return iam.Invalid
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
		if g.PlanningPowerOverrideW != nil && *g.PlanningPowerOverrideW <= 0 {
			return planningError("INVALID_PROJECT_DESIGN_POWER", g.GroupKey+": 项目设计功耗必须大于零 / Project design power must be positive")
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
	for _, x := range deref(site.BootGroups) {
		if strings.TrimSpace(x.GroupKey) == "" || strings.TrimSpace(x.Network) == "" || !claim("boot", x.GroupKey) {
			return planningError("INVALID_SITE_BOOT_GROUP", x.GroupKey+": 核对装机设备组与启动网络 / Check installation group and boot network")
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
	if r.URL.Query().Get("kind") == "connection_group" || (r.URL.Query().Get("kind") == "connection" && r.URL.Query().Get("group") != "") {
		return s.planningConnectionRecords(w, r, id)
	}
	return s.page(w, r, `SELECT record,record_key FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 AND($3='' OR kind=$3) AND($4='' OR group_key=$4) AND($5='' OR record->>'rack_key'=$5 OR (kind='resource' AND record->>'label'=$5)) AND($6='' OR record->>'plane'=$6) AND($7='' OR concat_ws(' ',record->>'label',record->>'model_label',record->>'endpoint_a',record->>'endpoint_b') ILIKE '%'||$7||'%') AND record_key>$8 ORDER BY record_key LIMIT $9`, id, r.URL.Query().Get("solution"), r.URL.Query().Get("kind"), r.URL.Query().Get("group"), r.URL.Query().Get("rack"), r.URL.Query().Get("plane"), r.URL.Query().Get("q"))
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
	var dep *uuid.UUID
	if e := s.IAM.Pool.QueryRow(ctx, `SELECT deployment_id FROM kickoff.import_job WHERE import_id=$1`, payload.ImportID).Scan(&dep); e != nil {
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
	for _, choice := range deref(input.CableChoices) {
		if model, exists := models[choice.ModelRevisionId]; exists && modelTypes[model.ModelRevisionId] == "cable" {
			planningCatalog = append(planningCatalog, model)
		}
	}
	planningCatalog = uniquePlanningModels(planningCatalog)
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
	proposalTime := time.Since(proposalStarted)
	if e = stage("network"); e != nil {
		return e
	}
	var cables []cm.CmdbModelRevision
	for _, m := range planningCatalog {
		if modelTypes[m.ModelRevisionId] == "cable" || modelTypes[m.ModelRevisionId] == "optic" {
			cables = append(cables, m)
		} else {
			models[m.ModelRevisionId] = m
		}
	}
	input, constraintIssues := planning.ApplyPlacementConstraints(input, proposal)
	input, computeNetworks := planning.ApplyReferenceRequirements(input, proposal, models)
	input, modeIssues := planning.ApplyProposalModes(input, proposal, models)
	demandInput := input
	input, sizingIssues := planning.SizeSwitches(input, proposal, models)
	spareRecords := planning.PlannedSpareRecords(demandInput, sizingIssues)
	modeIssues = append(append(modeIssues, sizingIssues...), constraintIssues...)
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
	if priorID != nil && priorAlgorithm == planning.Version && priorProposalRev == proposalRev && planning.SamePlacementInputs(priorInput, input) && deref(req.Recalculate) != "all" {
		priorSolutions := []c.KickoffPlanningSolution{}
		if e = json.Unmarshal(priorSolutionsRaw, &priorSolutions); e != nil {
			return e
		}
		priorSolution := priorSolutions[0] // 当前算法版本只持久化一套工程方案。
		var priorRecords []c.KickoffPlanningRecord
		rows, e := s.IAM.Pool.Query(ctx, `SELECT record FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 ORDER BY record_key`, priorID, priorSolution.SolutionKey)
		if e != nil {
			return e
		}
		for rows.Next() {
			var raw []byte
			var rec c.KickoffPlanningRecord
			if e = rows.Scan(&raw); e != nil {
				rows.Close()
				return e
			}
			if e = json.Unmarshal(raw, &rec); e != nil {
				rows.Close()
				return e
			}
			priorRecords = append(priorRecords, rec)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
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
		var rewire []c.KickoffEngineeringProposal
		if planning.CableRoutingChanged(priorInput, input) {
			rewire = append(rewire, proposal)
		}
		result = planning.RecalculateCables(input, models, cables, priorSolution, priorRecords, modelTypes, rewire...)
	} else {
		result, e = planning.ComputeWithProgress(input, proposal, models, cables, modelTypes, stage)
		if e != nil {
			return e
		}
	}

	for i := range result.Solutions {
		if len(computeNetworks) > 0 {
			result.Solutions[i].ComputeNetworks = &computeNetworks
		}
		if input.SiteConstraints != nil {
			result.Solutions[i].EffectiveNetworkRequirements = input.SiteConstraints.NetworkRequirements
			result.Solutions[i].EffectiveStorageRequirements = input.SiteConstraints.StorageGroups
		}
		result.Solutions[i].Issues = append(result.Solutions[i].Issues, modeIssues...)
		key := result.Solutions[i].SolutionKey
		result.Records[key] = slices.DeleteFunc(result.Records[key], func(record c.KickoffPlanningRecord) bool { return record.Status == "planned_spare" })
		result.Records[key] = append(result.Records[key], spareRecords...)
		for n, issue := range modeIssues {
			message, count := issue.Code+": "+issue.Message, issue.Count
			result.Records[key] = append(result.Records[key], c.KickoffPlanningRecord{RecordKey: fmt.Sprintf("90-mode:%05d", n), Kind: "issue", Label: issue.Subject, Status: string(issue.Severity), Message: &message, Quantity: &count})
		}
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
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
	result.Metrics["persistence_ms"] = ms(time.Since(persistStarted))
	result.Metrics["elapsed_ms"] = ms(time.Since(started))
	_, e = tx.Exec(ctx, `UPDATE kickoff.planning_run SET state='succeeded',stage='review',solutions=$2,metrics=$3,proposal=$4,proposal_revision=$5,source_document_id=$6,record_count=$7 WHERE generation_id=$1`, payload.GenerationID, marsh(result.Solutions), marsh(result.Metrics), marsh(proposal), proposalRev, source, count)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}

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
		_, e = tx.Exec(r.Context(), `UPDATE kickoff.planning_run SET staged_solution=$2,staging_state='queued',stage_job_id=$3,staged_count=0,staging_import_id=$4 WHERE generation_id=$1`, generation, in.SolutionKey, job, stagingImport)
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
func (s *Service) exportPlanning(w http.ResponseWriter, r *http.Request) error {
	id, _, _, e := s.generationAccess(r, "kickoff.import.read")
	if e != nil {
		return e
	}
	solution := r.URL.Query().Get("solution")
	var inputRaw []byte
	var inputVersion, proposalVersion int
	if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT matched_input,input_version,proposal_revision FROM kickoff.planning_run WHERE generation_id=$1 AND state='succeeded'`, id).Scan(&inputRaw, &inputVersion, &proposalVersion); e != nil {
		return e
	}
	var input c.KickoffInteractiveInput
	if e = json.Unmarshal(inputRaw, &input); e != nil {
		return e
	}
	f := excelize.NewFile()
	defer f.Close()
	names := []string{"Resources", "Devices and placements", "Planned connections", "Cable procurement"}
	_ = f.SetSheetName("Sheet1", names[0])
	for _, name := range names[1:] {
		_, _ = f.NewSheet(name)
	}
	headers := [][]any{
		{"Rack", "Rack CI", "Model Revision", "Site", "Room", "Row", "Row order", "Available U", "Occupied U", "Reserved U", "Available power W", "Feeds (capacity/existing/reserved W)", "PDUs", "Path entry", "Planning X m", "Planning Y m", "Width m", "Depth m", "Facing", "Room layout ID", "Rack display name", "Failure domain"},
		{"Planning key", "Group", "Asset type", "Role", "Model description", "Model Revision", "Rack", "U start", "U height", "Mounting face", "Status", "Parent asset", "Assembly member path", "Compute platform", "Procurement"},
		{"Planning key", "Endpoint A device/port", "Endpoint B device/port", "Network purpose", "Technology", "Length min m", "Length max m", "Length basis", "Cable Model Revision", "Procurement length m", "Status", "Planning plane", "Rail", "Scalable unit", "Planned bond owner", "Requested bond member count", "Cable assembly key", "Cable assembly Model Revision", "Cable assembly standard length mm"},
		{"Cable SKU / requirement", "Model Revision", "Quantity", "Standard length m", "Status", "Procurement kind", "Quantity basis", "Connector A", "Connector B", "Target speed bps", "Details"},
	}
	writers := []*excelize.StreamWriter{}
	counts := []int{3, 3, 3, 3}
	for i, name := range names {
		st, e := f.NewStreamWriter(name)
		if e != nil {
			return e
		}
		writers = append(writers, st)
		_ = st.SetRow("A1", []any{"Generation", id.String(), "Solution", solution, "Input version", inputVersion, "Proposal version", proposalVersion})
		_ = st.SetRow("A2", []any{"Planning only; unknown cells are not zero. Length intervals are estimates, not as-built measurements."})
		_ = st.SetRow("A3", headers[i])
	}
	put := func(sheet int, values []any) error {
		counts[sheet]++
		axis, _ := excelize.CoordinatesToCellName(1, counts[sheet])
		return writers[sheet].SetRow(axis, values)
	}
	intervalText := func(values []c.KickoffPlanningInterval) string {
		parts := []string{}
		for _, v := range values {
			parts = append(parts, fmt.Sprintf("%g-%g (%s)", v.Start, v.Start+v.Height-1, deref(v.Face)))
		}
		return strings.Join(parts, "; ")
	}
	resourceRecords := []c.KickoffPlanningRecord{}
	resourceRows, err := s.IAM.Pool.Query(r.Context(), `SELECT record FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 AND kind='resource' ORDER BY record_key`, id, solution)
	if err != nil {
		return err
	}
	for resourceRows.Next() {
		var raw []byte
		var record c.KickoffPlanningRecord
		if err = resourceRows.Scan(&raw); err != nil {
			resourceRows.Close()
			return err
		}
		if err = json.Unmarshal(raw, &record); err != nil {
			resourceRows.Close()
			return err
		}
		if record.Resource != nil {
			resourceRecords = append(resourceRecords, record)
		}
	}
	err = resourceRows.Err()
	resourceRows.Close()
	if err != nil {
		return err
	}
	for _, record := range resourceRecords {
		resource := *record.Resource
		free := []string{}
		for _, v := range resource.AvailableU {
			free = append(free, fmt.Sprintf("%g-%g", v.Start, v.Start+v.Height-1))
		}
		feeds := []string{}
		for _, v := range deref(resource.Feeds) {
			feeds = append(feeds, fmt.Sprintf("%s: %g/%v/%v", v.FeedKey, v.CapacityW, excelOptional(v.ExistingLoadW), excelOptional(v.ReservedW)))
		}
		pdus := []string{}
		for _, v := range deref(resource.Pdus) {
			pdus = append(pdus, v.ResourceKey+" -> "+v.FeedKey+" (model "+excelUUID(v.ModelRevisionId)+")")
		}
		if e = put(0, []any{resource.ResourceKey, excelUUID(resource.RackCiId), excelUUID(resource.ModelRevisionId), deref(resource.Site), deref(resource.Room), deref(resource.Row), excelOptional(resource.RowOrder), strings.Join(free, "; "), intervalText(deref(resource.OccupiedU)), intervalText(deref(resource.ReservedU)), excelOptional(resource.AvailablePowerW), strings.Join(feeds, "; "), strings.Join(pdus, "; "), deref(resource.PathNode), excelOptional(deref(record.RackLayout).XM), excelOptional(deref(record.RackLayout).YM), excelOptional(deref(record.RackLayout).WidthM), excelOptional(deref(record.RackLayout).DepthM), deref(record.RackLayout).Facing, excelUUID(record.RoomLayoutId), deref(resource.DisplayName), deref(resource.FailureDomain)}); e != nil {
			return e
		}
	}
	if len(deref(input.PathSegments)) > 0 {
		_ = put(0, []any{})
		_ = put(0, []any{"Cable path segments", "From node", "To node", "Length m", "Kind", "Permitted media"})
		for _, p := range *input.PathSegments {
			if e = put(0, []any{p.SegmentKey, p.FromNode, p.ToNode, p.LengthM, deref(p.Kind), strings.Join(deref(p.Media), ", ")}); e != nil {
				return e
			}
		}
	}
	if layouts := deref(input.RoomLayouts); len(layouts) > 0 {
		_ = put(0, []any{})
		_ = put(0, []any{"Room planning layouts", "Site", "Row counts", "Rack gap m", "Cold aisle m", "Hot aisle m", "Service aisle m", "Routing", "Routing height/depth m", "Cross-row position", "Room width m", "Room depth m"})
		for _, l := range layouts {
			if e = put(0, []any{l.Room, deref(l.Site), fmt.Sprint(l.RowCounts), excelOptional(l.RackGapM), excelOptional(l.ColdAisleM), excelOptional(l.HotAisleM), excelOptional(l.ServiceAisleM), deref(l.RoutingKind), excelOptional(l.RoutingOffsetM), deref(l.CrossRowAt), excelOptional(l.RoomWidthM), excelOptional(l.RoomDepthM)}); e != nil {
				return e
			}
		}
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT record FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 ORDER BY record_key`, id, solution)
	if e != nil {
		return e
	}
	defer rows.Close()
	devices := map[string]c.KickoffPlanningRecord{}
	placements := map[string]c.KickoffPlanningRecord{}
	keys := []string{}
	found := false
	for rows.Next() {
		found = true
		var raw []byte
		var v c.KickoffPlanningRecord
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		switch v.Kind {
		case "device":
			devices[v.Label] = v
			keys = append(keys, v.Label)
		case "placement":
			placements[v.Label] = v
		case "connection":
			var engineering map[string]string
			if v.Item != nil {
				engineering = deref(v.Item.Attributes.Engineering)
			}
			if e = put(2, []any{v.RecordKey, deref(v.EndpointA), deref(v.EndpointB), deref(v.Plane), deref(v.Technology), excelOptional(v.LengthMinM), excelOptional(v.LengthMaxM), deref(v.LengthBasis), excelUUID(v.ModelRevisionId), excelOptional(v.LengthM), v.Status, engineering["network.planning_plane"], engineering["network.planning_rail"], engineering["network.planning_unit"], engineering["network.planning_bond_owner"], engineering["network.planning_bond_count"], engineering["expected.cable_assembly.key"], engineering["expected.cable_assembly.model_revision_id"], engineering["expected.cable_assembly.length_mm"]}); e != nil {
				return e
			}
		case "bom":
			if e = put(3, []any{v.Label, excelUUID(v.ModelRevisionId), excelOptional(v.Quantity), excelOptional(v.LengthM), v.Status, deref(v.ProcurementKind), deref(v.QuantityBasis), deref(v.ConnectorA), deref(v.ConnectorB), excelOptional(v.TargetSpeedBps), deref(v.Message)}); e != nil {
				return e
			}
		}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if !found {
		return iam.Missing
	}
	sort.Strings(keys)
	for _, key := range keys {
		d, p := devices[key], placements[key]
		kind, role, description := "", "", ""
		if d.Item != nil {
			kind = deref(d.Item.Attributes.AssetType)
			role = deref(d.Item.Attributes.DeviceRole)
			description = deref(d.Item.Attributes.ModelName)
		}
		if e = put(1, []any{key, deref(d.GroupKey), kind, role, description, excelUUID(d.ModelRevisionId), func() string {
			if p.RackKey != nil {
				return *p.RackKey
			}
			return deref(d.RackKey)
		}(), excelOptional(p.UStart), excelOptional(p.UHeight), deref(p.MountingFace), d.Status, deref(d.ParentLabel), deref(d.AssemblyTemplatePath), deref(d.ComputePlatform), deref(d.Procurement)}); e != nil {
			return e
		}
	}
	for _, st := range writers {
		if e = st.Flush(); e != nil {
			return e
		}
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="planning-%s-%s.xlsx"`, id, solution))
	return f.Write(w)
}

func sameArchitecture(a, b c.KickoffInteractiveInput) bool {
	return bytes.Equal(marsh(a.SiteConstraints), marsh(b.SiteConstraints)) && bytes.Equal(marsh(a.DeviceGroups), marsh(b.DeviceGroups)) && bytes.Equal(marsh(a.EquipmentProfiles), marsh(b.EquipmentProfiles)) && a.NetworkTechnology == b.NetworkTechnology && deref(a.ComputePattern) == deref(b.ComputePattern) && slices.Equal(a.Constraints, b.Constraints) && slices.Equal(a.Objectives, b.Objectives) && slices.Equal(deref(a.CustomerNotes), deref(b.CustomerNotes)) && deref(a.IncludeOob) == deref(b.IncludeOob) && deref(a.IncludeStorage) == deref(b.IncludeStorage)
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
