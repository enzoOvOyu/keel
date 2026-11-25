package lifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
)

type lifecycleOwnerFixture struct {
	project   uuid.UUID
	release   evidence.Source
	snapshots map[uuid.UUID]evidence.Snapshot
}

func (o lifecycleOwnerFixture) ListLifecycleSources(_ context.Context, p iam.Principal) ([]evidence.Source, error) {
	if p.ProjectID == nil || *p.ProjectID != o.project {
		return nil, iam.Denied
	}
	return []evidence.Source{o.release}, nil
}

func (o lifecycleOwnerFixture) ReadLifecycleRelease(_ context.Context, p iam.Principal, id uuid.UUID) (evidence.Source, error) {
	if p.ProjectID == nil || *p.ProjectID != o.project || id != o.release.ID {
		return evidence.Source{}, iam.Missing
	}
	return o.release, nil
}

func (o lifecycleOwnerFixture) ReadLifecyclePlanningSource(ctx context.Context, p iam.Principal, release *uuid.UUID) (evidence.Source, error) {
	if release != nil {
		return o.ReadLifecycleRelease(ctx, p, *release)
	}
	return o.ReadLifecycleRelease(ctx, p, o.release.ID)
}

func (o lifecycleOwnerFixture) ReadLifecycleDeliveryTargets(_ context.Context, p iam.Principal, id uuid.UUID) ([]evidence.DeliveryTarget, error) {
	if p.ProjectID == nil || *p.ProjectID != o.project {
		return nil, iam.Denied
	}
	snapshot, ok := o.snapshots[id]
	if !ok {
		return nil, iam.Missing
	}
	rack := uuid.NewSHA1(o.project, []byte("rack"))
	model := uuid.NewSHA1(o.project, []byte("model"))
	result := make([]evidence.DeliveryTarget, 0, len(snapshot.AssetIDs))
	for _, asset := range snapshot.AssetIDs {
		result = append(result, evidence.DeliveryTarget{ID: asset, Label: asset.String(), AssetType: "server", Group: "compute", RackID: &rack, RackLabel: "QA rack", ModelRevisionID: &model})
	}
	return result, nil
}

func (o lifecycleOwnerFixture) ReadLifecycleEvidence(_ context.Context, p iam.Principal, req evidence.Request) (evidence.Snapshot, error) {
	if p.ProjectID == nil || *p.ProjectID != o.project {
		return evidence.Snapshot{}, iam.Denied
	}
	if snapshot, ok := o.snapshots[req.Baseline.ID]; ok && (req.Includes("inventory") || req.Includes("scope")) {
		return snapshot, nil
	}
	return evidence.Snapshot{}, iam.Missing
}

func lifecycleDecode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode %s: %v", response.Body.String(), err)
	}
	return result
}

// Runs in the isolated PostgreSQL database prepared by scripts/test-integration.sh.
func TestLifecycleComparisonDeliveryAcceptance(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires disposable integration database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenant, actor, outsider, projectID, otherProject := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	token := iam.Random()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Lifecycle QA',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Lifecycle signer',''),($3,$4,'Unrelated signer','')`, actor, actor.String(), outsider, outsider.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2),($1,$3)`, tenant, actor, outsider)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id)
VALUES($1,$2,'lifecycle-qa','Lifecycle QA',$3),($4,$2,'lifecycle-other','Unrelated project',$5)`, projectID, tenant, actor, otherProject, outsider)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES(gen_random_uuid(),$1,$2,$2)`, projectID, actor)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id)
SELECT gen_random_uuid(),$1,role_id,$2,$3 FROM iam.role WHERE protected AND name='DL'`, actor, tenant, projectID)
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at)
VALUES(gen_random_uuid(),$1,$2,'test',$3,now()+interval '1 hour')`, actor, iam.Digest(token), tenant)

	planning, discovery, corrected, release := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	assets := make([]uuid.UUID, 8)
	for i := range assets {
		assets[i] = uuid.New()
	}
	capture := func(revision uuid.UUID, members []uuid.UUID) evidence.Snapshot {
		at := time.Now().UTC()
		snapshot := evidence.Snapshot{
			AssetIDs: members,
			Source:   evidence.Source{Kind: "cmdb_revision", ID: revision, RevisionID: &revision, Label: "QA inventory", CapturedAt: at},
			Coverage: map[string]evidence.Coverage{"inventory": {State: "present", Complete: true}},
		}
		for i, asset := range members {
			snapshot.Records = append(snapshot.Records, evidence.Record{
				Key: asset.String(), Rule: "inventory.presence", Domain: "inventory", State: "present",
				Subject: evidence.Subject{AssetID: asset, Label: fmt.Sprintf("GPU server %02d", i+1)},
				Value:   evidence.Value{Boolean: pointer(true)},
				Evidence: []evidence.Reference{{System: "cmdb", Kind: "cmdb_revision", ID: revision,
					EvidenceRef: "keel://cmdb/revisions/" + revision.String() + "/assets/" + asset.String(), ObservedAt: &at}},
			})
		}
		snapshot.Source.Hash = jsonHash(snapshot)
		return snapshot
	}
	owner := lifecycleOwnerFixture{project: projectID,
		release: evidence.Source{Kind: "kickoff_release", ID: release, RevisionID: &planning, ReleaseID: &release, Label: "QA planning", CapturedAt: time.Now().UTC()},
		snapshots: map[uuid.UUID]evidence.Snapshot{
			planning: capture(planning, assets), discovery: capture(discovery, assets[:7]), corrected: capture(corrected, assets),
		},
	}
	identity := &iam.Service{Pool: pool}
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 10 * time.Second}
	service := &Service{IAM: identity, Projects: &project.Service{IAM: identity}, Worker: worker, CMDB: owner, Kickoff: owner}
	worker.Handlers = map[string]jobs.Handler{jobs.KindLifecycleComparison: service.RunComparison}
	identity.RegisterExtra = service.Register
	mux := http.NewServeMux()
	identity.Register(mux)

	call := func(method, path string, scope uuid.UUID, body any, status int, match, key string) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, "http://keel.test"+path, bytes.NewReader(raw)).WithContext(ctx)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", scope.String())
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("If-Match", match)
		if key == "" {
			key = uuid.NewString()
		}
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, expected %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	comparisons := root + "/comparisons"
	awaitRun := func(id uuid.UUID) h.LifecycleRun {
		t.Helper()
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			run := lifecycleDecode[h.LifecycleRun](t, call("GET", comparisons+"/"+id.String(), projectID, nil, 200, "", ""))
			if run.State != "queued" && run.State != "running" {
				return run
			}
			select {
			case <-ctx.Done():
				t.Fatalf("comparison %s did not finish: %v", id, ctx.Err())
			case <-ticker.C:
			}
		}
	}

	input := h.LifecycleCreate{ComparisonType: "planned_observed", Domains: []h.LifecycleDomain{"inventory"},
		LeftBaseline:  h.LifecycleBaseline{Kind: "kickoff_release", Id: &release},
		RightBaseline: h.LifecycleBaseline{Kind: "cmdb_revision", Id: &discovery},
	}
	preflight := lifecycleDecode[h.LifecyclePreflight](t, call("POST", comparisons+"/preflight", projectID, input, 200, "", ""))
	if !preflight.CanRun || preflight.Coverage.Compared != 8 || preflight.Coverage.Blocking != 1 {
		t.Fatalf("unexpected preflight coverage: %+v", preflight)
	}
	queued := lifecycleDecode[h.LifecycleRun](t, call("POST", comparisons, projectID, input, 202, "", "initial"))
	retry := lifecycleDecode[h.LifecycleRun](t, call("POST", comparisons, projectID, input, 202, "", "initial"))
	if queued.State != "queued" || queued.Id != retry.Id {
		t.Fatalf("request retry created a separate run: %v, %v", queued.Id, retry.Id)
	}
	toCancel := lifecycleDecode[h.LifecycleRun](t, call("POST", comparisons, projectID, input, 202, "", "to-cancel"))
	cancelled := lifecycleDecode[h.LifecycleRun](t, call("POST", comparisons+"/"+toCancel.Id.String()+"/cancel", projectID, nil, 202, "", ""))
	if cancelled.Id != toCancel.Id || cancelled.State != "cancelled" {
		t.Fatalf("queued run was not cancelled: %+v", cancelled)
	}
	workerContext, stop := context.WithCancel(ctx)
	workerDone := make(chan error, 1)
	go func() { workerDone <- worker.Run(workerContext) }()
	defer func() {
		stop()
		<-workerDone
	}()
	original := awaitRun(queued.Id)
	if original.State != "complete" || original.Coverage.Passed != 7 || original.Coverage.Blocking != 1 || original.EvidenceHash == nil {
		t.Fatalf("unexpected first result: %+v", original)
	}
	if run := awaitRun(cancelled.Id); run.State != "cancelled" || run.StartedAt != nil || run.EvidenceHash != nil {
		t.Fatalf("worker processed a cancelled comparison: %+v", run)
	}
	call("GET", comparisons+"/"+original.Id.String(), otherProject, nil, 403, "", "")
	page := lifecycleDecode[h.LifecycleFindingPage](t, call("GET", comparisons+"/"+original.Id.String()+"/findings", projectID, nil, 200, "", ""))
	if len(page.Items) != 1 || page.Items[0].Outcome != "missing_on_right" || page.Items[0].Subject.AssetId == nil || *page.Items[0].Subject.AssetId != assets[7] {
		t.Fatalf("missing server finding does not resolve to the source CI: %+v", page)
	}
	finding := page.Items[0]
	call("POST", acceptanceRoot, projectID, h.LifecycleAcceptanceCreate{RunId: original.Id, Rationale: "Attempt sign-off before recovery"}, 409, "", "")
	dispositions := root + "/findings/" + finding.Id.String() + "/dispositions"
	reason := "Missing device replaced during the approved delivery window"
	risk := h.LifecycleDispositionCreate{Action: "accepted_risk", Reason: reason, ExpiresAt: pointer(time.Now().UTC().Add(-time.Hour))}
	call("POST", dispositions, projectID, risk, 422, strconv.Itoa(finding.Revision), "expired-risk")
	risk.ExpiresAt = pointer(time.Now().UTC().Add(time.Hour))
	finding = lifecycleDecode[h.LifecycleFinding](t, call("POST", dispositions, projectID, risk, 201, strconv.Itoa(finding.Revision), "accepted-risk"))
	riskReport := lifecycleDecode[h.LifecycleAcceptance](t, call("POST", acceptanceRoot, projectID,
		h.LifecycleAcceptanceCreate{RunId: original.Id, Rationale: "Accept the recorded delivery risk"}, 201, "", "signed-risk"))
	if riskReport.Conclusion != "accepted_with_risk" || riskReport.Run.Coverage.Passed != 7 || len(riskReport.Findings) != 1 {
		t.Fatalf("risk acceptance was counted as a match or omitted from the report: %+v", riskReport)
	}
	riskFinding := riskReport.Findings[0]
	if riskFinding.Outcome != "missing_on_right" || riskFinding.Disposition != "accepted_risk" || riskFinding.History == nil || len(*riskFinding.History) != 1 {
		t.Fatalf("risk acceptance lost its finding or history: %+v", riskFinding)
	}
	riskDecision := (*riskFinding.History)[0]
	if riskDecision.ActorId != actor || riskDecision.Reason != reason || riskDecision.CreatedAt.IsZero() || riskDecision.ExpiresAt == nil || !riskDecision.ExpiresAt.Equal(*risk.ExpiresAt) {
		t.Fatalf("risk acceptance lost the approver, reason or review date: %+v", riskDecision)
	}
	change := func(current h.LifecycleFinding, action h.LifecycleDispositionAction, recheck *uuid.UUID, status int) h.LifecycleFinding {
		t.Helper()
		input := h.LifecycleDispositionCreate{Action: action, Reason: "QA remediation", RecheckRunId: recheck}
		response := call("POST", root+"/findings/"+current.Id.String()+"/dispositions", projectID, input, status, strconv.Itoa(current.Revision), "")
		if status >= 400 {
			return current
		}
		return lifecycleDecode[h.LifecycleFinding](t, response)
	}
	finding = change(finding, "reopened", nil, 201)
	finding = change(finding, "confirmed_issue", nil, 201)
	finding = change(finding, "fixed_pending_recheck", nil, 201)
	change(finding, "resolved", &original.Id, 422)

	input.RightBaseline.Id = &corrected
	recheck := lifecycleDecode[h.LifecycleRun](t, call("POST", comparisons+"/"+original.Id.String()+"/recompare", projectID, input, 202, "", "recheck"))
	recheck = awaitRun(recheck.Id)
	if recheck.State != "complete" || recheck.PreviousRunId == nil || *recheck.PreviousRunId != original.Id || recheck.Coverage.Passed != 8 || recheck.Coverage.Blocking != 0 {
		t.Fatalf("unexpected recheck: %+v", recheck)
	}
	resolved := change(finding, "resolved", &recheck.Id, 201)
	if resolved.Disposition != "resolved" || resolved.Outcome != "missing_on_right" || resolved.History == nil || len(*resolved.History) != 5 {
		t.Fatalf("recheck did not preserve the frozen finding and its disposition history: %+v", resolved)
	}
	after := lifecycleDecode[h.LifecycleRun](t, call("GET", comparisons+"/"+original.Id.String(), projectID, nil, 200, "", ""))
	if !reflect.DeepEqual(original, after) {
		t.Fatal("subsequent remediation changed the original run")
	}
	riskTimeline := lifecycleDecode[h.LifecycleAcceptance](t, call("GET", acceptanceRoot+"/"+riskReport.Id.String(), projectID, nil, 200, "", ""))
	if !reflect.DeepEqual(riskReport, riskTimeline) {
		t.Fatal("subsequent remediation changed the signed risk report")
	}
	report := lifecycleDecode[h.LifecycleAcceptance](t, call("POST", acceptanceRoot, projectID,
		h.LifecycleAcceptanceCreate{RunId: recheck.Id, Rationale: "All eight assets observed"}, 201, "", "signed"))
	if report.Conclusion != "accepted" || report.EvidenceHash == "" || report.Run.Id != recheck.Id || report.SignedBy != actor {
		t.Fatalf("sign-off does not identify verified inputs and signer: %+v", report)
	}
	timeline := lifecycleDecode[h.LifecycleAcceptance](t, call("GET", acceptanceRoot+"/"+report.Id.String(), projectID, nil, 200, "", ""))
	if !reflect.DeepEqual(report, timeline) {
		t.Fatal("signed acceptance was not reproduced exactly")
	}

	workbench := "/api/v1/validation/delivery"
	rackID := uuid.NewSHA1(projectID, []byte("rack"))
	rackScope := h.LifecycleDeliveryScope{Type: "rack", Id: &rackID}
	phase := h.LifecycleDeliveryPhase("planning")
	scopeQuery := "?scope_type=rack&scope_id=" + rackID.String() + "&phase=planning"
	view := lifecycleDecode[h.LifecycleDeliveryWorkspace](t, call("GET", workbench+scopeQuery, projectID, nil, 200, "", ""))
	if !view.CanRun || view.Scope == nil || view.Scope.MemberCount == nil || *view.Scope.MemberCount != 8 {
		t.Fatalf("workbench did not resolve the fixed rack targets: %+v", view)
	}
	delivery := lifecycleDecode[h.LifecycleRun](t, call("POST", workbench+"/checks", projectID,
		h.LifecycleDeliveryRequest{Scope: &rackScope, Phase: &phase}, 202, "", "delivery-rack"))
	delivery = awaitRun(delivery.Id)
	if delivery.DeliveryScope == nil || delivery.State != "partial" || delivery.Coverage.Passed != 8 || delivery.Coverage.MissingEvidence != 8 {
		t.Fatalf("unexpected rack evaluation: %+v", delivery)
	}
	view = lifecycleDecode[h.LifecycleDeliveryWorkspace](t, call("GET", workbench+scopeQuery, projectID, nil, 200, "", ""))
	if !view.ReadyToSign || view.Rows == nil || len(*view.Rows) != 8 {
		t.Fatalf("optional placement evidence blocked the scoped planning report: %+v", view)
	}
	acceptedRack := lifecycleDecode[h.LifecycleAcceptance](t, call("POST", acceptanceRoot, projectID,
		h.LifecycleAcceptanceCreate{RunId: delivery.Id, Rationale: "Reviewed this rack's planning inputs"}, 201, "", "signed-rack"))
	if acceptedRack.Run.DeliveryScope == nil || acceptedRack.Run.DeliveryScope.Type != "rack" ||
		acceptedRack.Conclusion != "accepted" || acceptedRack.Run.DeliveryPhase == nil || *acceptedRack.Run.DeliveryPhase != "planning" {
		t.Fatalf("signed report is not bound to the planning scope: %+v", acceptedRack)
	}
	projectView := lifecycleDecode[h.LifecycleDeliveryWorkspace](t, call("GET", workbench+"?phase=planning", projectID, nil, 200, "", ""))
	if projectView.LatestAcceptance != nil || projectView.ReadyToSign {
		t.Fatal("signing one rack incorrectly signed the full project")
	}
}
