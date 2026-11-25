package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const deliveryTestTaskKey = "provision.delivery_check.v1"
const deliveryTestLaunchRoute = "/api/v1/validation/delivery/test-launch"

type fieldTestLauncher interface {
	TaskBinding(context.Context, iam.Principal, string, map[string]any) (f.AutoJobDefinition, f.FlowBinding, error)
	LaunchAutoJob(context.Context, iam.Principal, string, f.AutoJobLaunch) (f.KeelExecution, error)
}

var executableFieldTests = []string{"nccl", "dcgm", "nvlink", "rdma", "hpl", "storage", "workload"}

func (s *Service) previewFieldTest(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(r.URL.Query().Get("run_id"))
	if err != nil || id == uuid.Nil {
		return iam.Invalid
	}
	preview, _, _, err := s.fieldLaunchInputs(r.Context(), p, id, r.URL.Query().Get("kind"))
	if err != nil {
		return err
	}
	iam.JSON(w, 200, preview)
	return nil
}

func (s *Service) launchFieldTest(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.LifecycleTestLaunch
	if err = iam.Decode(r, &input); err != nil {
		return err
	}
	preview, job, launcher, err := s.fieldLaunchInputs(r.Context(), p, input.RunId, input.Kind)
	if err != nil {
		return err
	}
	if !preview.Available {
		return failure(409, "FIELD_TEST_NOT_READY", *preview.Reason)
	}
	if input.BindingRevision != *preview.BindingRevision {
		return failure(409, "FIELD_TEST_BINDING_CHANGED", "Refresh the fixed Flows test profile before launch.")
	}
	job.RequestId = uuid.NewSHA1(input.RunId, []byte(input.Kind+"\x00"+key))
	execution, err := launcher.LaunchAutoJob(r.Context(), *p, job.RequestId.String(), job)
	if err != nil {
		return err
	}
	iam.JSON(w, 202, h.LifecycleTestLaunchResult{ExecutionId: execution.KeelExecutionId})
	return nil
}

func (s *Service) fieldLaunchInputs(ctx context.Context, p *iam.Principal, id uuid.UUID, kind string) (h.LifecycleTestLaunchPreview, f.AutoJobLaunch, fieldTestLauncher, error) {
	var job f.AutoJobLaunch
	out := h.LifecycleTestLaunchPreview{TargetCount: 0}
	if id == uuid.Nil || !slices.Contains(executableFieldTests, kind) {
		return out, job, nil, iam.Invalid
	}
	run, err := readRun(ctx, s.IAM.Pool, p, id)
	if err != nil {
		return out, job, nil, err
	}
	if err = s.visibleDeliveryRun(ctx, p, run); err != nil {
		return out, job, nil, err
	}
	if run.DeliveryPhase == nil || *run.DeliveryPhase != "installed" || run.DeliveryBaselines.ProvisionHistory == nil ||
		(run.State != "complete" && run.State != "partial") {
		out.Reason = pointer("field_test_installation_required")
		return out, job, nil, nil
	}
	launcher, ok := s.TestFlows.(fieldTestLauncher)
	if !ok || !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.launch", p.TenantID, p.ProjectID, p.DeploymentID) {
		out.Reason = pointer("field_test_launch_permission")
		return out, job, nil, nil
	}
	actual := run.DeliveryBaselines.Provision
	if actual == nil || actual.RevisionId == nil {
		out.Reason = pointer("field_test_installation_required")
		return out, job, nil, nil
	}
	planned := run.DeliveryBaselines.Planning.RevisionId
	params := map[string]any{"kind": kind, "planning_revision_id": planned.String(), "actual_revision_id": actual.RevisionId.String()}
	def, binding, err := launcher.TaskBinding(ctx, *p, deliveryTestTaskKey, params)
	if err != nil {
		var problem *iam.Failure
		if errors.As(err, &problem) && problem.Code == "FLOW_BINDING_REQUIRED" {
			out.Reason = pointer("field_test_binding_required")
			return out, job, nil, nil
		}
		return out, job, nil, err
	}
	targets, _, err := s.deliveryTargets(ctx, p, *run.DeliveryBaselines, *run.DeliveryScope)
	if err != nil {
		return out, job, nil, err
	}
	for _, target := range targets {
		if target.Group == "compute" && (!slices.Contains([]string{"nccl", "dcgm", "nvlink", "rdma"}, kind) ||
			(target.ExpectedGPUCount != nil && *target.ExpectedGPUCount > 0)) {
			job.TargetAssets = append(job.TargetAssets, target.ID)
		}
	}
	if len(job.TargetAssets) == 0 {
		out.Reason = pointer("field_test_targets_required")
		return out, job, nil, nil
	}
	covered := map[uuid.UUID]bool{}
	for _, source := range *run.DeliveryBaselines.ProvisionHistory {
		receipt, err := s.Provision.ReadLifecycleEvidence(ctx, *p, evidence.Request{
			Baseline: evidence.Baseline{Kind: "provision_delivery", ID: *source.Id}, Domains: []string{"scope"},
		})
		if err != nil {
			return out, job, nil, err
		}
		for _, target := range receipt.AssetIDs {
			covered[target] = true
		}
	}
	if slices.ContainsFunc(job.TargetAssets, func(id uuid.UUID) bool { return !covered[id] }) {
		out.Reason = pointer("field_test_installation_required")
		return out, job, nil, nil
	}
	// 确认最新装机快照包含此次所有目标。跨批次时仍固定同一可重放的实物基线。
	fixed, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *actual.RevisionId, Layer: "observed"},
		Scope:    evidence.Scope{AssetIDs: job.TargetAssets}, Domains: []string{"scope"},
	})
	if err != nil {
		return out, job, nil, err
	}
	if len(fixed.AssetIDs) != len(job.TargetAssets) {
		out.Reason = pointer("field_test_scope_revision_mismatch")
		return out, job, nil, nil
	}
	out = h.LifecycleTestLaunchPreview{Available: true, TargetCount: len(job.TargetAssets), FlowId: &binding.FlowId,
		FlowRevision: &binding.FlowRevision, BindingRevision: &binding.BindingRevision, ActualRevisionId: actual.RevisionId}
	job.TaskKey, job.InputSchemaVersion = def.TaskKey, def.InputSchemaVersion
	job.Parameters, job.ExpectedBindingRevision, job.SourceReleaseId = params, &binding.BindingRevision, actual.ReleaseId
	return out, job, launcher, nil
}
