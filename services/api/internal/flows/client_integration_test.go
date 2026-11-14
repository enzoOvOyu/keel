package flows

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	f "keel/services/api/internal/flowsclient"
)

func TestGeneratedClientLiveContract(t *testing.T) {
	base := os.Getenv("KEEL_FLOWS_BASE_URL")
	if base == "" {
		t.Skip("real-runtime contract acceptance requires an authorized project session")
	}
	project, err := uuid.Parse(os.Getenv("KEEL_FLOWS_PROJECT_ID"))
	if err != nil {
		t.Fatal(err)
	}
	client, err := f.NewClientWithResponses(base+"/api/v1", f.WithRequestEditorFn(func(ctx context.Context, r *http.Request) error {
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: os.Getenv("KEEL_FLOWS_SESSION_TOKEN")})
		r.Header.Set("X-Project-ID", project.String())
		r.Header.Set("X-CSRF-Token", os.Getenv("KEEL_FLOWS_CSRF_TOKEN"))
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	runtime, err := client.GetFlowsContextWithResponse(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.JSON200 == nil || runtime.JSON200.ProjectId != project || runtime.JSON200.Version != "2.0.7" {
		t.Fatal("generated runtime response did not match its contract")
	}
	jobs, err := client.ListAutoJobDefinitionsWithResponse(ctx, &f.ListAutoJobDefinitionsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if jobs.JSON200 == nil || len(jobs.JSON200.Items) < 2 {
		t.Fatal("domain definitions missing")
	}
	limit := 25
	page, err := client.ListKeelExecutionsWithResponse(ctx, &f.ListKeelExecutionsParams{Limit: &limit})
	if err != nil {
		t.Fatal(err)
	}
	if page.JSON200 == nil || len(page.JSON200.Items) == 0 {
		t.Fatal("generated execution summary response missing")
	}
	for _, item := range page.JSON200.Items {
		if item.ProjectId != project || !item.Status.Valid() {
			t.Fatal("summary scope or state drift")
		}
	}
	job := jobs.JSON200.Items[0]
	invalid, err := client.LaunchAutoJobWithResponse(ctx, &f.LaunchAutoJobParams{IdempotencyKey: uuid.NewString()}, f.AutoJobLaunch{RequestId: uuid.New(), TaskKey: job.TaskKey, InputSchemaVersion: job.InputSchemaVersion, TargetAssets: []uuid.UUID{}, Parameters: map[string]any{"invalid_field": "does not match either domain"}})
	if err != nil {
		t.Fatal(err)
	}
	if invalid.JSON422 == nil || invalid.JSON422.Code != "JOB_INPUT_INVALID" {
		t.Fatal("generated error contract mismatch")
	}
}

func TestGeneratedWorkbenchClientLiveContract(t *testing.T) {
	base := os.Getenv("KEEL_FLOWS_BASE_URL")
	if base == "" {
		t.Skip("requires real authorized workbench acceptance session")
	}
	project, err := uuid.Parse(os.Getenv("KEEL_FLOWS_PROJECT_ID"))
	if err != nil {
		t.Fatal(err)
	}
	client, err := f.NewClientWithResponses(base+"/api/v1", f.WithRequestEditorFn(func(ctx context.Context, r *http.Request) error {
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: os.Getenv("KEEL_FLOWS_SESSION_TOKEN")})
		r.Header.Set("X-CSRF-Token", os.Getenv("KEEL_FLOWS_CSRF_TOKEN"))
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	runtime, err := client.GetFlowWorkbenchContextWithResponse(ctx, &f.GetFlowWorkbenchContextParams{XProjectID: project})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.JSON200 == nil || runtime.JSON200.ProjectId != project || runtime.JSON200.ApiVersion != "2.1.0" {
		t.Fatal("workbench runtime contract mismatch")
	}
	limit := 1
	flows, err := client.ListWorkbenchFlowsWithResponse(ctx, &f.ListWorkbenchFlowsParams{XProjectID: project, Limit: &limit})
	if err != nil {
		t.Fatal(err)
	}
	if flows.JSON200 == nil || len(flows.JSON200.Items) != 1 || !flows.JSON200.HasMore {
		t.Fatal("real workbench cursor page missing")
	}
	id := os.Getenv("KEEL_FLOWS_EXECUTION_ID")
	if id == "" {
		t.Fatal("pass the real stage-three SSH execution ID")
	}
	execution, err := client.GetWorkbenchExecutionWithResponse(ctx, id, &f.GetWorkbenchExecutionParams{XProjectID: project})
	if err != nil {
		t.Fatal(err)
	}
	if execution.JSON200 == nil || execution.JSON200.Summary.ExecutionId != id || execution.JSON200.Summary.NativeState != "SUCCESS" {
		t.Fatal("real workbench execution contract mismatch")
	}
	tasks, err := client.ListWorkbenchTaskRunsWithResponse(ctx, id, &f.ListWorkbenchTaskRunsParams{XProjectID: project, Limit: &limit})
	if err != nil {
		t.Fatal(err)
	}
	if tasks.JSON200 == nil || len(tasks.JSON200.Items) != 1 || tasks.JSON200.Items[0].TaskRunId == "" {
		t.Fatal("actual TaskRun identity missing")
	}
	if parent := os.Getenv("KEEL_FLOWS_PARENT_EXECUTION_ID"); parent != "" {
		children, err := client.ListWorkbenchExecutionsWithResponse(ctx, &f.ListWorkbenchExecutionsParams{XProjectID: project, ParentExecutionId: &parent, Limit: &limit})
		if err != nil {
			t.Fatal(err)
		}
		if children.JSON200 == nil || len(children.JSON200.Items) != 1 || !children.JSON200.HasMore || children.JSON200.Items[0].ParentExecutionId == nil || *children.JSON200.Items[0].ParentExecutionId != parent {
			t.Fatal("native Loop child cursor/identity missing")
		}
	}
	t.Log("generated Go workbench client read actual runtime, paged flows, execution and TaskRun")
}
