package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
)

type EvidenceOwner interface {
	ReadLifecycleEvidence(context.Context, iam.Principal, evidence.Request) (evidence.Snapshot, error)
	ListLifecycleSources(context.Context, iam.Principal) ([]evidence.Source, error)
}

type ReleaseOwner interface {
	ReadLifecycleRelease(context.Context, iam.Principal, uuid.UUID) (evidence.Source, error)
	ListLifecycleSources(context.Context, iam.Principal) ([]evidence.Source, error)
	ReadLifecyclePlanningSource(context.Context, iam.Principal, *uuid.UUID) (evidence.Source, error)
}

type CMDBOwner interface {
	EvidenceOwner
	ReadLifecycleDeliveryTargets(context.Context, iam.Principal, uuid.UUID) ([]evidence.DeliveryTarget, error)
}

type Service struct {
	IAM               *iam.Service
	Projects          *project.Service
	Worker            *jobs.Worker
	CMDB              CMDBOwner
	Kickoff           ReleaseOwner
	Fabric            EvidenceOwner
	Provision         EvidenceOwner
	TestFlows         fieldTestFlowReader
	ValidateReference func(context.Context, iam.Principal, string, uuid.UUID) error
}

const root = "/api/v1/validation/lifecycle"
const acceptanceRoot = "/api/v1/validation/acceptance"

func (s *Service) Register(mux *http.ServeMux) {
	s.registerFieldTests(mux)
	s.registerProfessionalWorkspaces(mux)
	s.registerQualificationExtensions(mux)
	s.IAM.Route(mux, "GET /api/v1/validation/delivery", "", s.deliveryWorkspace)
	s.IAM.Route(mux, "POST /api/v1/validation/delivery/checks", "", s.createDeliveryRun)
	s.IAM.Route(mux, "GET "+root+"/summary", "", s.summary)
	s.IAM.Route(mux, "GET "+root+"/sources", "", s.sources)
	s.IAM.Route(mux, "GET "+root+"/profiles", "", s.listProfiles)
	s.IAM.Route(mux, "POST "+root+"/comparisons/preflight", "", s.preflight)
	s.IAM.Route(mux, "POST "+root+"/comparisons", "", s.create)
	s.IAM.Route(mux, "GET "+root+"/comparisons", "", s.listRuns)
	s.IAM.Route(mux, "GET "+root+"/comparisons/{run_id}", "", s.getRun)
	s.IAM.Route(mux, "POST "+root+"/comparisons/{run_id}/recompare", "", s.create)
	s.IAM.Route(mux, "POST "+root+"/comparisons/{run_id}/cancel", "", s.cancelRun)
	s.IAM.Route(mux, "GET "+root+"/comparisons/{run_id}/findings", "", s.listFindings)
	s.IAM.Route(mux, "GET "+root+"/findings", "", s.listFindings)
	s.IAM.Route(mux, "GET "+root+"/findings/{finding_id}", "", s.getFinding)
	s.IAM.Route(mux, "POST "+root+"/findings/{finding_id}/dispositions", "", s.disposition)
	s.IAM.Route(mux, "GET "+acceptanceRoot, "", s.listAcceptances)
	s.IAM.Route(mux, "POST "+acceptanceRoot, "", s.sign)
	s.IAM.Route(mux, "GET "+acceptanceRoot+"/{acceptance_id}", "", s.getAcceptance)
}

func (s *Service) scope(r *http.Request, action string, write bool) (*iam.Principal, error) {
	p := iam.Current(r)
	if p.ProjectID == nil || p.TenantID == nil {
		return nil, failure(400, "PROJECT_REQUIRED", "Select a project workspace.")
	}
	if err := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, p, *p.ProjectID, p.DeploymentID, "validation."+action, write); err != nil {
		return nil, err
	}
	iam.EngineeringAudit(r, p.ProjectID, p.DeploymentID)
	return p, nil
}

func failure(status int, code, message string) error {
	return &iam.Failure{Status: status, Code: code, Message: message}
}

func requestKey(r *http.Request) (string, error) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		return "", iam.Invalid
	}
	return key, nil
}

func ids(input *[]uuid.UUID) []uuid.UUID {
	if input == nil {
		return nil
	}
	return *input
}

func scopeFor(in h.LifecycleScope) evidence.Scope {
	out := evidence.Scope{AssetIDs: ids(in.AssetIds), ComponentIDs: ids(in.ComponentIds), RackID: in.RackId, GroupID: in.GroupId}
	if in.AssetTypes != nil {
		out.AssetTypes = *in.AssetTypes
	}
	return out
}

func sourceOf(source evidence.Source) *h.LifecycleSource {
	return &h.LifecycleSource{Kind: h.LifecycleSourceKind(source.Kind), Id: uuidRef(source.ID), Label: source.Label,
		RevisionId: source.RevisionID, ReleaseId: source.ReleaseID, IpamRevisionId: source.IPAMRevisionID,
		InputRevisionId: source.InputRevisionID,
		CapturedAt:      timeRef(source.CapturedAt), ValidAt: source.ValidAt, KnownAt: source.KnownAt, Hash: textRef(source.Hash)}
}

func timeRef(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	at = at.UTC()
	return &at
}

func decodeInput(r *http.Request) (h.LifecycleCreate, h.LifecycleProfile, error) {
	var input h.LifecycleCreate
	if err := iam.Decode(r, &input); err != nil {
		return input, h.LifecycleProfile{}, err
	}
	for _, p := range profiles {
		if p.ComparisonType == input.ComparisonType {
			if err := validateInput(&input, p); err != nil {
				return input, p, err
			}
			return input, p, nil
		}
	}
	return input, h.LifecycleProfile{}, iam.Invalid
}

func validateInput(input *h.LifecycleCreate, p h.LifecycleProfile) error {
	if input.ProfileRevisionId != nil && *input.ProfileRevisionId != p.RevisionId {
		return failure(422, "LIFECYCLE_PROFILE_REVISION_UNAVAILABLE", "Select a published profile revision.")
	}
	if len(input.Domains) == 0 || len(input.Domains) > len(p.Domains) {
		return iam.Invalid
	}
	slices.Sort(input.Domains)
	for i, domain := range input.Domains {
		if !slices.Contains(p.Domains, domain) || (i > 0 && input.Domains[i-1] == domain) {
			return failure(422, "LIFECYCLE_DOMAIN_NOT_APPLICABLE", "Select domains published for the comparison profile.")
		}
	}
	for _, list := range [][]uuid.UUID{ids(input.Scope.AssetIds), ids(input.Scope.ComponentIds)} {
		if len(list) > 1000 || slices.Contains(list, uuid.Nil) {
			return iam.Invalid
		}
		slices.SortFunc(list, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		if len(slices.Compact(slices.Clone(list))) != len(list) {
			return iam.Invalid
		}
	}
	if input.Scope.GroupId != nil {
		return failure(422, "LIFECYCLE_GROUP_SCOPE_UNAVAILABLE", "Select stable device IDs or a rack. This release does not expose an authorized group membership for comparison.")
	}
	if input.Scope.AssetTypes != nil {
		slices.Sort(*input.Scope.AssetTypes)
	}
	l, r := input.LeftBaseline.Kind, input.RightBaseline.Kind
	for _, b := range []h.LifecycleBaseline{input.LeftBaseline, input.RightBaseline} {
		switch b.Kind {
		case "as_of":
			if b.Id != nil || b.ValidAt == nil || b.KnownAt == nil || b.ValidAt.IsZero() || b.KnownAt.IsZero() ||
				b.KnownAt.After(time.Now().UTC()) {
				return failure(422, "LIFECYCLE_HISTORICAL_TIMES_REQUIRED", "Provide a valid time and a recorded time at or before now.")
			}
		default:
			if !b.Kind.Valid() || b.Id == nil || *b.Id == uuid.Nil || b.ValidAt != nil || b.KnownAt != nil {
				return failure(422, "LIFECYCLE_PINNED_SOURCE_REQUIRED", "Select an exact published evidence source.")
			}
		}
	}
	same := l == r && input.LeftBaseline.Id != nil && *input.LeftBaseline.Id == *input.RightBaseline.Id
	actual := r == "cmdb_revision" || r == "fabric_delivery" || r == "provision_delivery"
	cmdbLeft := l == "cmdb_revision" || l == "kickoff_release"
	valid := false
	layer := func(left, right h.LifecycleBaselineLayer) {
		input.LeftBaseline.Layer, input.RightBaseline.Layer = &left, &right
	}
	switch input.ComparisonType {
	case "planned_observed":
		valid = l == "kickoff_release" && actual
		layer("planned", "observed")
	case "expected_observed":
		valid = cmdbLeft && actual
		layer("expected", "observed")
	case "desired_operational":
		valid = l == "fabric_changeset" && same
		if input.RightBaseline.Layer != nil && *input.RightBaseline.Layer == "applied" {
			layer("desired", "applied")
		} else {
			layer("desired", "operational")
		}
	case "baseline_installed":
		valid = l == "provision_baseline" && same
		layer("target", "installed")
	case "before_after":
		valid = l == "provision_operation" && same
		layer("before", "after")
	case "revision_as_of":
		valid = (l == "as_of" || l == "cmdb_revision") && (r == "as_of" || r == "cmdb_revision")
		layer("recorded", "recorded")
	case "cross_stage":
		valid = l == "kickoff_release" && actual
		layer("planned", "observed")
	}
	if !valid {
		return failure(422, "LIFECYCLE_SOURCE_PAIR_INVALID", "The two evidence sources do not support this comparison type.")
	}
	return nil
}

func (s *Service) listProfiles(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "read", false); err != nil {
		return err
	}
	iam.JSON(w, 200, h.LifecycleProfiles{Items: profiles})
	return nil
}

func requestFor(input h.LifecycleCreate, side string) evidence.Request {
	b := input.LeftBaseline
	if side == "right" {
		b = input.RightBaseline
	}
	baseline := evidence.Baseline{Kind: string(b.Kind), ValidAt: b.ValidAt, KnownAt: b.KnownAt}
	if b.Id != nil {
		baseline.ID = *b.Id
	}
	if b.Layer != nil {
		baseline.Layer = string(*b.Layer)
	}
	request := evidence.Request{ComparisonType: string(input.ComparisonType), Side: side, Baseline: baseline, Scope: scopeFor(input.Scope)}
	if input.RightBaseline.Layer != nil {
		request.ComparisonLayer = string(*input.RightBaseline.Layer)
	}
	for _, domain := range input.Domains {
		request.Domains = append(request.Domains, string(domain))
	}
	return request
}

func (s *Service) loadEvidence(ctx context.Context, p iam.Principal, request evidence.Request) (evidence.Snapshot, error) {
	var snapshot evidence.Snapshot
	var err error
	switch request.Baseline.Kind {
	case "cmdb_revision", "as_of":
		return s.CMDB.ReadLifecycleEvidence(ctx, p, request)
	case "kickoff_release":
		var source evidence.Source
		source, err = s.Kickoff.ReadLifecycleRelease(ctx, p, request.Baseline.ID)
		if err != nil {
			return snapshot, err
		}
		if source.RevisionID == nil {
			return snapshot, failure(422, "LIFECYCLE_RELEASE_WITHOUT_REVISION", "This release does not identify a fixed CMDB revision.")
		}
		request.Baseline.Kind, request.Baseline.ID = "cmdb_revision", *source.RevisionID
		snapshot, err = s.CMDB.ReadLifecycleEvidence(ctx, p, request)
		snapshot.Source = source
		return snapshot, err
	case "fabric_changeset", "fabric_delivery":
		snapshot, err = s.Fabric.ReadLifecycleEvidence(ctx, p, request)
	case "provision_baseline", "provision_operation", "provision_delivery":
		snapshot, err = s.Provision.ReadLifecycleEvidence(ctx, p, request)
	default:
		return snapshot, iam.Invalid
	}
	if err != nil || snapshot.Source.RevisionID == nil || len(snapshot.AssetIDs) == 0 ||
		(request.Baseline.Kind != "fabric_delivery" && request.Baseline.Kind != "provision_delivery") {
		return snapshot, err
	}
	scope := request.Scope.AssetIDs
	request.Scope.AssetIDs = []uuid.UUID{}
	for _, asset := range snapshot.AssetIDs {
		if len(scope) == 0 || slices.Contains(scope, asset) {
			request.Scope.AssetIDs = append(request.Scope.AssetIDs, asset)
		}
	}
	if len(request.Scope.AssetIDs) == 0 {
		return snapshot, nil
	}
	request.Baseline.Kind, request.Baseline.ID = "cmdb_revision", *snapshot.Source.RevisionID
	facts, err := s.CMDB.ReadLifecycleEvidence(ctx, p, request)
	if err != nil {
		return snapshot, err
	}
	snapshot.Records = append(snapshot.Records, facts.Records...)
	if snapshot.Coverage == nil {
		snapshot.Coverage = map[string]evidence.Coverage{}
	}
	for domain, coverage := range facts.Coverage {
		native, exists := snapshot.Coverage[domain]
		if !exists || ((native.State == "not_observed" || native.State == "not_applicable") && coverage.State == "present") {
			snapshot.Coverage[domain] = coverage
		}
	}
	return snapshot, nil
}

type frozenInputs struct {
	Left  *evidence.Snapshot
	Right *evidence.Snapshot
}

func (s *Service) loadPair(ctx context.Context, p iam.Principal, input h.LifecycleCreate, frozen frozenInputs) (evidence.Snapshot, evidence.Snapshot, error) {
	var left, right evidence.Snapshot
	group, ctx := errgroup.WithContext(ctx)
	if frozen.Left != nil {
		left = *frozen.Left
	} else {
		group.Go(func() error {
			var err error
			left, err = s.loadEvidence(ctx, p, requestFor(input, "left"))
			return err
		})
	}
	if frozen.Right != nil {
		right = *frozen.Right
	} else {
		group.Go(func() error {
			var err error
			right, err = s.loadEvidence(ctx, p, requestFor(input, "right"))
			return err
		})
	}
	err := group.Wait()
	return left, right, err
}

func scopeError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return iam.Missing
	}
	return err
}

func (s *Service) preflight(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "run", false)
	if err != nil {
		return err
	}
	input, pdef, err := decodeInput(r)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	left, right, err := s.loadPair(ctx, *p, input, frozenInputs{})
	if err != nil {
		return scopeError(err)
	}
	result := compare(uuid.Nil, time.Now().UTC(), input, left, right)
	issues := []string{}
	for _, domain := range result.Domains {
		if domain.Coverage.Compared < domain.Coverage.Eligible {
			issues = append(issues, string(domain.Domain)+": comparison evidence is incomplete.")
		}
	}
	iam.JSON(w, 200, h.LifecyclePreflight{CanRun: result.Coverage.Eligible > 0, RuleSetRevision: pdef.RuleSetRevision, Coverage: result.Coverage,
		Domains: result.Domains, Issues: issues, RuleCount: pointer(len(pdef.Rules)), LeftSource: sourceOf(left.Source), RightSource: sourceOf(right.Source)})
	return nil
}

func marsh(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}
