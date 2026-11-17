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

func TestGeneratedScriptTrialClientLiveContract(t *testing.T) {
	base := os.Getenv("KEEL_FLOWS_BASE_URL")
	if base == "" {
		t.Skip("requires an authorized non-production project session")
	}
	project := uuid.MustParse(os.Getenv("KEEL_FLOWS_PROJECT_ID"))
	client, err := f.NewClientWithResponses(base+"/api/v1", f.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: os.Getenv("KEEL_FLOWS_SESSION_TOKEN")})
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	catalog, err := client.ListWorkbenchExecutionEnvironmentsWithResponse(ctx, &f.ListWorkbenchExecutionEnvironmentsParams{XProjectID: project})
	if err != nil || catalog.JSON200 == nil || len(catalog.JSON200.Items) < 2 {
		t.Fatal("generated catalog response mismatch", err)
	}
	invalid, err := client.CreateWorkbenchScriptTrialWithResponse(ctx, &f.CreateWorkbenchScriptTrialParams{XProjectID: project, XCSRFToken: os.Getenv("KEEL_FLOWS_CSRF_TOKEN"), IdempotencyKey: uuid.NewString()}, f.WorkbenchScriptTrialRequest{Source: "{}", TaskId: "script", EnvironmentId: "missing", Inputs: map[string]any{}, EnvironmentVariables: map[string]string{}, Files: map[string]string{}})
	if err != nil || invalid.JSON422 == nil || invalid.JSON422.Code != "TRIAL_ENVIRONMENT_UNAVAILABLE" {
		t.Fatal("generated trial rejection mismatch", err)
	}
}
