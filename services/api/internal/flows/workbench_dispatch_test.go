package flows

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestExecutionTimeRangeUsesActualInstants(t *testing.T) {
	for _, query := range []string{"started_after=bad", "started_after=2026-11-18T00:00:00Z&started_before=2026-11-17T00:00:00Z"} {
		if validateExecutionTimes(httptest.NewRequest("GET", "/?"+query, nil)) == nil {
			t.Fatal("invalid range accepted")
		}
	}
	if err := validateExecutionTimes(httptest.NewRequest("GET", "/?started_after=2026-11-17T08:00:00%2B08:00&started_before=2026-11-17T00:00:00Z", nil)); err != nil {
		t.Fatal("same instant with different time zones rejected", err)
	}
}

func TestDispatchDoesNotInventDeviceScope(t *testing.T) {
	manual := wbObject{}
	attachDispatch(manual, wbObject{"scope_kind": "flow_inputs", "target_count": nil})
	if wbMap(manual["dispatch"])["target_count"] != nil {
		t.Fatal("unknown is not zero targets")
	}
	trial := wbObject{"labels": []any{wbObject{"key": "keel_script_trial", "value": "true"}}}
	attachDispatch(trial, wbObject{"scope_kind": "flow_inputs", "target_count": nil})
	if wbMap(trial["dispatch"])["scope_kind"] != "local_container" || wbMap(trial["dispatch"])["target_count"] != 0 {
		t.Fatal("local script trial misrepresented as device execution")
	}
}

// This exercises the new projection against existing authorized records without
// changing executions, bindings or permissions.
func TestDispatchMetadataLiveScopeAndPermission(t *testing.T) {
	dbURL := os.Getenv("KEEL_DISPATCH_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("requires an authorized local acceptance environment")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	project := uuid.MustParse(os.Getenv("KEEL_DISPATCH_TEST_PROJECT"))
	tenant := uuid.MustParse(os.Getenv("KEEL_DISPATCH_TEST_TENANT"))
	user := uuid.MustParse(os.Getenv("KEEL_DISPATCH_TEST_USER"))
	var engine, flow string
	var revision, count int
	err = pool.QueryRow(ctx, `SELECT kestra_execution_id,flow_id,flow_revision,(SELECT count(DISTINCT id) FROM jsonb_array_elements_text(request->'target_assets') id) FROM flows.execution WHERE project_id=$1 AND kestra_execution_id IS NOT NULL AND jsonb_array_length(request->'target_assets')>0 ORDER BY created_at DESC LIMIT 1`, project).Scan(&engine, &flow, &revision, &count)
	if err != nil {
		t.Fatal(err)
	}
	service := Service{IAM: &iam.Service{Pool: pool}}
	summary := func() wbObject {
		return wbObject{"execution_id": engine, "flow_id": flow, "flow_revision": revision, "labels": []any{}}
	}
	request := func(id uuid.UUID) *http.Request {
		return httptest.NewRequest("GET", "/", nil).WithContext(iam.WithPrincipal(ctx, &iam.Principal{UserID: id, TenantID: &tenant, ProjectID: &project}))
	}
	allowed := summary()
	if err = service.wbDispatchMetadata(request(user), project, []any{allowed}); err != nil {
		t.Fatal(err)
	}
	metadata := wbMap(allowed["dispatch"])
	if metadata["scope_kind"] != "assets" || wbInt(metadata["target_count"]) != count || metadata["submitted_at"] == nil {
		t.Fatal("submitted scope missing", metadata)
	}
	denied := summary()
	if err = service.wbDispatchMetadata(request(uuid.New()), project, []any{denied}); err != nil {
		t.Fatal(err)
	}
	if denied["dispatch"] != nil {
		t.Fatal("business metadata leaked without Auto Jobs read permission")
	}
	foreign := summary()
	if err = service.wbDispatchMetadata(request(user), uuid.New(), []any{foreign}); err != nil {
		t.Fatal(err)
	}
	if foreign["dispatch"] != nil {
		t.Fatal("execution matched across projects")
	}
	wrongRevision := summary()
	wrongRevision["flow_revision"] = revision + 1
	if err = service.wbDispatchMetadata(request(user), project, []any{wrongRevision}); err != nil {
		t.Fatal(err)
	}
	if wrongRevision["dispatch"] != nil {
		t.Fatal("metadata matched a different Flow revision")
	}
}
