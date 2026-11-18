package flows_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/flows"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
)

// Opt-in owning-module contract acceptance against an isolated database and real Kestra.
func TestScriptBatchOwningModulesLive(t *testing.T) {
	if os.Getenv("KEEL_SCRIPT_LIVE_ACCEPTANCE") != "1" {
		t.Skip("requires isolated live acceptance environment")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	var session struct{ User, Project, Tenant string }
	b, e := os.ReadFile(os.Getenv("KEEL_SCRIPT_SESSION_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &session); e != nil {
		t.Fatal(e)
	}
	p, tenant := uuid.MustParse(session.Project), uuid.MustParse(session.Tenant)
	actor := iam.Principal{UserID: uuid.MustParse(session.User), TenantID: &tenant, ProjectID: &p}
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	cmdbService := &cmdb.Service{IAM: identity, Projects: projects}
	service := &flows.Service{IAM: identity, Projects: projects, Adapter: &flows.Adapter{BaseURL: os.Getenv("KESTRA_URL"), Username: os.Getenv("KESTRA_ADMIN_USERNAME"), Password: os.Getenv("KESTRA_ADMIN_PASSWORD")}, ValidateTargets: cmdbService.ValidateExecutionTargets}
	var request f.ScriptBatchSubmit
	if e = json.Unmarshal([]byte(os.Getenv("KEEL_SCRIPT_LIVE_BODY")), &request); e != nil {
		t.Fatal(e)
	}
	for _, module := range []string{"fabric", "provision"} {
		key := "qa-owning-" + uuid.NewString()
		receipt, e := service.SubmitScriptBatch(ctx, actor, module, key, request)
		if e != nil {
			t.Fatal(module, e)
		}
		if string(receipt.CallerModule) != module || string(receipt.DispatchState) != "dispatched" || receipt.ExecutionId == nil {
			t.Fatal(module, receipt)
		}
		repeated, e := service.SubmitScriptBatch(ctx, actor, module, key, request)
		if e != nil || repeated.BatchId != receipt.BatchId || *repeated.ExecutionId != *receipt.ExecutionId {
			t.Fatal("non-idempotent owning module", e)
		}
		t.Logf("%s batch=%s execution=%s", module, receipt.BatchId, *receipt.ExecutionId)
	}
}
