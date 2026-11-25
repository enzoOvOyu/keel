package lifecycle

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

const qualificationScopeSQL = "tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid"

func activeQualificationPlan(ctx context.Context, db queryRower, p *iam.Principal) (*h.LifecycleQualificationPlan, error) {
	var plan h.LifecycleQualificationPlan
	err := db.QueryRow(ctx, "SELECT document FROM validation.qualification_plan WHERE "+qualificationScopeSQL+
		" ORDER BY revision DESC LIMIT 1", p.TenantID, p.ProjectID, p.DeploymentID).Scan(&plan)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &plan, err
}

func qualificationPlanByID(ctx context.Context, db queryRower, p *iam.Principal, id uuid.UUID) (*h.LifecycleQualificationPlan, error) {
	var plan h.LifecycleQualificationPlan
	err := db.QueryRow(ctx, "SELECT document FROM validation.qualification_plan WHERE "+qualificationScopeSQL+
		" AND plan_id=$4", p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&plan)
	return &plan, scopeError(err)
}

func qualificationOptions() []h.LifecycleQualificationCheckOption {
	var options []h.LifecycleQualificationCheckOption
	for _, workspace := range []h.LifecycleEngineeringWorkspace{"facilities", "network", "baseline"} {
		for _, phase := range []h.LifecycleDeliveryPhase{"planning", "network_implementation", "installed"} {
			for _, def := range engineeringDefinitions(&workspace) {
				if engineeringEligibility(phase, def, &workspace) && (phase != "network_implementation" || workspace != "baseline") {
					options = append(options, h.LifecycleQualificationCheckOption{
						Workspace: workspace, Phase: phase, CheckKey: def.key, Label: def.label,
					})
				}
			}
		}
	}
	return options
}

func (s *Service) getQualificationPlan(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	plan, err := activeQualificationPlan(r.Context(), s.IAM.Pool, p)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, h.LifecycleQualificationPlanWorkspace{Plan: plan, CheckOptions: qualificationOptions(), Presets: pointer(qualificationPresets())})
	return nil
}

func parseQualificationPlan(in h.LifecycleQualificationPlanInput, actor, planID uuid.UUID) (h.LifecycleQualificationPlan, error) {
	out := h.LifecycleQualificationPlan{
		Id: planID, Title: strings.TrimSpace(in.Title), ApprovedAt: time.Now().UTC(), ApprovedBy: actor,
		Requirements: in.Requirements, Profiles: []h.LifecycleProfessionalProfile{}, FacilityCriteria: in.FacilityCriteria, HandoverKinds: in.HandoverKinds,
	}
	options := qualificationOptions()
	if out.Title == "" || len([]rune(out.Title)) > 120 || len(in.Requirements) < 1 ||
		len(in.Requirements) > len(options) || len(in.Profiles) > 24 {
		return out, iam.Invalid
	}
	required := map[h.LifecycleQualificationRequirement]bool{}
	for _, req := range out.Requirements {
		if required[req] || !slices.ContainsFunc(options, func(opt h.LifecycleQualificationCheckOption) bool {
			return opt.Workspace == req.Workspace && opt.Phase == req.Phase && opt.CheckKey == req.CheckKey
		}) {
			return out, failure(422, "QUALIFICATION_INVALID_REQUIREMENT", "Select each applicable workspace, phase and engineering check once.")
		}
		required[req] = true
	}
	names := map[string]bool{}
	for _, input := range in.Profiles {
		profile := h.LifecycleProfessionalProfile{
			Id: uuid.NewSHA1(planID, []byte(strings.TrimSpace(input.Label))), Label: strings.TrimSpace(input.Label),
			Kind: input.Kind, Workspace: input.Workspace, Unit: input.Unit, Required: input.Required,
			Configuration: input.Configuration, Criteria: input.Criteria, TargetGroups: input.TargetGroups, SuiteKey: input.SuiteKey,
		}
		if profile.SuiteKey != nil && !qualificationSuiteKey.MatchString(*profile.SuiteKey) {
			return out, iam.Invalid
		}
		if names[profile.Label] || len([]rune(profile.Label)) > 120 || profile.Label == "" ||
			!profile.Kind.Valid() || !profile.Unit.Valid() || !profile.Workspace.Valid() || !professionalKindWorkspace(profile) {
			return out, failure(422, "QUALIFICATION_INVALID_TEST_PROFILE", "Use a distinct test name and the matching professional workspace.")
		}
		if err := validateProfessionalProfile(profile); err != nil {
			return out, err
		}
		if profile.Required && (profile.Unit == "multi_node" || profile.Unit == "multi_rack" || profile.Kind == "rdma") &&
			(profile.TargetGroups == nil || len(*profile.TargetGroups) == 0) {
			return out, failure(422, "QUALIFICATION_TEST_GROUPS_REQUIRED", "Approve the exact members of the required coordinated test groups.")
		}
		if profile.TargetGroups != nil {
			groups := map[string]bool{}
			for _, assets := range *profile.TargetGroups {
				if err := normalizeProfessionalIDs(assets); err != nil {
					return out, err
				}
				hash := jsonHash(assets)
				if groups[hash] {
					return out, iam.Invalid
				}
				groups[hash] = true
			}
		}
		names[profile.Label] = true
		out.Profiles = append(out.Profiles, profile)
	}
	if in.FacilityCriteria != nil {
		seen := map[string]bool{}
		for _, item := range *in.FacilityCriteria {
			criterion := item.Criterion
			key := jsonHash([]any{item.System, item.RackId, item.AssetId, criterion.Metric})
			if seen[key] || !item.System.Valid() || !criterion.Operator.Valid() || !facilityMetricMatches(string(item.System), criterion.Metric, criterion.Unit) ||
				math.IsNaN(criterion.Threshold) || math.IsInf(criterion.Threshold, 0) ||
				criterion.Collective != nil || criterion.SizeBytes != nil || criterion.Mode != nil ||
				(item.RackId != nil && *item.RackId == uuid.Nil) || (item.AssetId != nil && *item.AssetId == uuid.Nil) {
				return out, failure(422, "QUALIFICATION_INVALID_FACILITY_CRITERION", "Each facility criterion must identify a supported measurement and unit.")
			}
			seen[key] = true
		}
	}
	if in.HandoverKinds != nil {
		seen := map[h.LifecycleHandoverKind]bool{}
		for _, kind := range *in.HandoverKinds {
			if !kind.Valid() || seen[kind] {
				return out, iam.Invalid
			}
			seen[kind] = true
		}
	}
	return out, nil
}

func professionalKindWorkspace(profile h.LifecycleProfessionalProfile) bool {
	switch profile.Kind {
	case "nccl", "nvbandwidth":
		return profile.Workspace == "gpu_communication" && profile.Unit != "asset" ||
			profile.Kind == "nccl" && profile.Workspace == "stability" && profile.Unit != "asset"
	case "rdma", "network_failover":
		return profile.Workspace == "network" && profile.Unit == "multi_node"
	case "cpu", "memory_bandwidth", "cuda_functional", "software_packages":
		return profile.Workspace == "baseline" && (profile.Unit == "asset" || profile.Unit == "node")
	case "dcgm":
		return profile.Workspace == "baseline" && (profile.Unit == "asset" || profile.Unit == "node") ||
			profile.Workspace == "stability"
	default:
		return profile.Workspace == "stability"
	}
}

func qualificationLock(ctx context.Context, tx pgx.Tx, p *iam.Principal) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))",
		"validation/qualification/"+p.ProjectID.String()+"/"+uuidString(p.DeploymentID))
	return err
}

func uuidString(value *uuid.UUID) string {
	if value == nil {
		return ""
	}
	return value.String()
}

func (s *Service) publishQualificationPlan(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "signoff", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleQualificationPlanInput
	if err := iam.Decode(r, &input); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	plan, err := parseQualificationPlan(input, p.UserID, id)
	if err != nil {
		return err
	}
	ctx := r.Context()
	hash := jsonHash(input)
	err = s.IAM.Transaction(r, "validation.qualification.plan.publish", id.String(), func(tx pgx.Tx) error {
		if err := qualificationLock(ctx, tx, p); err != nil {
			return err
		}
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.signoff", true); err != nil {
			return err
		}
		var prior h.LifecycleQualificationPlan
		var priorHash string
		err := tx.QueryRow(ctx, "SELECT document,request_hash FROM validation.qualification_plan WHERE "+qualificationScopeSQL+
			" AND actor_id=$4 AND request_key=$5", p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&prior, &priorHash)
		if err == nil {
			if priorHash != hash {
				return iam.Conflict
			}
			plan = prior
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		active, err := activeQualificationPlan(ctx, tx, p)
		if err != nil {
			return err
		}
		plan.Revision = 1
		if active != nil {
			if input.PreviousPlanId == nil || *input.PreviousPlanId != active.Id {
				return failure(409, "QUALIFICATION_PLAN_CHANGED", "Reload the current approved qualification plan before approving a revision.")
			}
			plan.Revision = active.Revision + 1
		} else if input.PreviousPlanId != nil {
			return iam.Conflict
		}
		_, err = tx.Exec(ctx, `INSERT INTO validation.qualification_plan(plan_id,tenant_id,project_id,deployment_id,actor_id,revision,request_key,request_hash,document)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, plan.Id, p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, plan.Revision, key, hash, marsh(plan))
		if err == nil {
			iam.Audit(r, nil, map[string]any{"plan_id": plan.Id, "revision": plan.Revision})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, plan)
	return nil
}
