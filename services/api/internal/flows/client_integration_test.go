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
