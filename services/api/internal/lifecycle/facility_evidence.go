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
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

type facilityRackOwner interface {
	ReadLifecycleDeliveryRacks(context.Context, iam.Principal, uuid.UUID) ([]evidence.DeliveryTarget, error)
}

type facilitySubjectOwner interface {
	ReadLifecycleFacilitySubjects(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) ([]evidence.DeliveryTarget, error)
}

type facilityOOBSource interface {
	ReadLifecycleFacilityOOB(context.Context, iam.Principal, []uuid.UUID) ([]evidence.FacilityMeasurement, error)
}

type facilityMetric struct {
	system string
	unit   string
	device string
}

var facilityMetrics = map[string]facilityMetric{
	"available_power_kw":    {"power", "kW", ""},
	"measured_power_kw":     {"power", "kW", ""},
	"feed_a_available":      {"power", "count", ""},
	"feed_b_available":      {"power", "count", ""},
	"inlet_temp_c":          {"cooling", "C", ""},
	"coolant_supply_temp_c": {"cooling", "C", ""},
	"coolant_return_temp_c": {"cooling", "C", ""},
	"coolant_flow_lpm":      {"cooling", "L/min", ""},
	"leak_alarm":            {"cooling", "count", ""},
	"bmc_reachable":         {"power", "count", "oob"},
	"device_power_on":       {"power", "count", "oob"},
	"power_shelf_online":    {"power", "count", "power_shelf"},
	"power_shelf_redundant": {"power", "count", "power_shelf"},
	"pdu_online":            {"power", "count", "pdu"},
	"pdu_measured_power_kw": {"power", "kW", "pdu"},
	"cdu_supply_temp_c":     {"cooling", "C", "cdu"},
	"cdu_return_temp_c":     {"cooling", "C", "cdu"},
	"cdu_flow_lpm":          {"cooling", "L/min", "cdu"},
}

func (spec facilityMetric) matchesAsset(kind string) bool {
	if spec.device == "oob" {
		return slices.Contains([]string{"server", "management_server", "storage", "storage_appliance", "compute_tray", "switch_tray"}, kind)
	}
	return spec.device == kind || spec.device == "cdu" && kind == "cooling_distribution_unit"
}

func (s *Service) facilitySubjects(ctx context.Context, p *iam.Principal, revision uuid.UUID, racks []uuid.UUID) ([]evidence.DeliveryTarget, error) {
	owner, ok := s.CMDB.(facilitySubjectOwner)
	if !ok {
		return nil, nil
	}
	return owner.ReadLifecycleFacilitySubjects(ctx, *p, revision, racks)
}

func (s *Service) facilityOOBReadings(ctx context.Context, p *iam.Principal, targets []evidence.DeliveryTarget) ([]evidence.FacilityMeasurement, error) {
	owner, ok := s.Provision.(facilityOOBSource)
	if !ok {
		return nil, iam.Unavailable
	}
	var ids []uuid.UUID
	for _, target := range targets {
		if facilityMetrics["bmc_reachable"].matchesAsset(target.AssetType) {
			ids = append(ids, target.ID)
		}
	}
	return owner.ReadLifecycleFacilityOOB(ctx, *p, ids)
}

func facilityMetricMatches(system, metric, unit string) bool {
	spec, ok := facilityMetrics[metric]
	return ok && spec.system == system && spec.unit == unit
}

func facilitySource(b h.LifecycleDeliveryBaselines, phase h.LifecycleDeliveryPhase) *h.LifecycleSource {
	if phase == "installed" && b.Provision != nil {
		return b.Provision
	}
	if phase != "planning" {
		return b.Fabric
	}
	return nil
}

func (s *Service) readFacilityRack(ctx context.Context, p *iam.Principal, revision, rackID uuid.UUID) (evidence.DeliveryTarget, error) {
	actual, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: revision, Layer: "recorded"},
		Scope:    evidence.Scope{AssetIDs: []uuid.UUID{rackID}, AssetTypes: []string{"rack"}}, Domains: []string{"scope"},
	})
	if err != nil {
		return evidence.DeliveryTarget{}, err
	}
	if len(actual.AssetIDs) != 1 || actual.AssetIDs[0] != rackID {
		return evidence.DeliveryTarget{}, iam.Missing
	}
	return evidence.DeliveryTarget{ID: rackID, AssetType: "rack", Group: "facility", RackID: &rackID}, nil
}

func (s *Service) recordFacilityObservation(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "signoff", true)
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.LifecycleFacilityObservationInput
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	in.Record = strings.TrimSpace(in.Record)
	source := "manual"
	if in.Source != nil {
		source = string(*in.Source)
	}
	fromTest := source == "professional_test"
	if in.RackId == uuid.Nil || in.ActualRevisionId == uuid.Nil ||
		(source != "manual" && source != "provision_oob" && !fromTest) ||
		in.ObservedAt.IsZero() || in.ObservedAt.After(time.Now().UTC()) || len(in.Record) > 8192 ||
		len(in.Measurements) > 512 || source == "manual" && (in.Record == "" || len(in.Measurements) == 0) ||
		source != "manual" && len(in.Measurements) > 0 ||
		fromTest && (in.TestId == nil || *in.TestId == uuid.Nil) || !fromTest && in.TestId != nil {
		return iam.Invalid
	}
	requestHash := jsonHash(in)
	if source != "manual" {
		requestHash = jsonHash([]any{in.RackId, in.ActualRevisionId, source, in.TestId})
	}
	ctx := r.Context()
	if _, err := s.readFacilityRack(ctx, p, in.ActualRevisionId, in.RackId); err != nil {
		return err
	}
	var known []evidence.DeliveryTarget
	if source != "manual" || slices.ContainsFunc(in.Measurements, func(m h.LifecycleProfessionalMeasurement) bool { return m.AssetId != nil }) {
		known, err = s.facilitySubjects(ctx, p, in.ActualRevisionId, []uuid.UUID{in.RackId})
		if err != nil {
			return err
		}
	}
	if fromTest {
		in.Measurements, err = s.facilityProfessionalReadings(ctx, p, *in.TestId, in.ActualRevisionId, in.RackId, known)
		if err != nil {
			return err
		}
		in.ObservedAt = time.Time{}
		for _, reading := range in.Measurements {
			if reading.Timestamp.After(in.ObservedAt) {
				in.ObservedAt = *reading.Timestamp
			}
		}
		in.Record = "keel://validation/professional-tests/" + in.TestId.String() + "/measurements"
	} else if source == "provision_oob" {
		samples, err := s.facilityOOBReadings(ctx, p, known)
		if err != nil {
			return err
		}
		if len(samples) == 0 {
			return failure(422, "FACILITY_OOB_OBSERVATION_MISSING", "The rack has no recorded verified Redfish observations.")
		}
		in.ObservedAt = time.Time{}
		var references []string
		for _, sample := range samples {
			in.Measurements = append(in.Measurements, h.LifecycleProfessionalMeasurement{
				AssetId: &sample.AssetID, Metric: sample.Metric, Unit: sample.Unit, Value: sample.Value, Timestamp: &sample.ObservedAt,
			})
			if sample.ObservedAt.After(in.ObservedAt) {
				in.ObservedAt = sample.ObservedAt
			}
			references = append(references, sample.Reference)
		}
		slices.Sort(references)
		in.Record = strings.Join(slices.Compact(references), "\n")
	} else {
		byID := make(map[uuid.UUID]string, len(known))
		for _, target := range known {
			byID[target.ID] = target.AssetType
		}
		seen := map[facilityMeasurementKey]bool{}
		for _, m := range in.Measurements {
			spec, found := facilityMetrics[m.Metric]
			k := facilityKey(m)
			if !found || seen[k] || spec.unit != m.Unit || math.IsInf(m.Value, 0) || math.IsNaN(m.Value) ||
				m.PeerId != nil || m.SizeBytes != nil || m.Mode != nil || m.Collective != nil ||
				m.GpuUuid != nil || m.PeerGpuUuid != nil || m.Timestamp != nil || m.FacilityAssetId != nil ||
				(spec.device == "" && m.AssetId != nil) ||
				(spec.device != "" && (m.AssetId == nil || !spec.matchesAsset(byID[k.asset]))) ||
				(m.Unit == "count" && m.Value != 0 && m.Value != 1) ||
				((m.Unit == "kW" || m.Unit == "L/min") && m.Value < 0) {
				return failure(422, "FACILITY_MEASUREMENT_INVALID", "Use a supported measurement and a device registered in this rack when required.")
			}
			seen[k] = true
		}
	}
	b, err := s.chooseDeliveryBaselines(ctx, p, h.LifecycleDeliveryScope{Type: "project"})
	if err != nil {
		return err
	}
	isActual := false
	for _, sources := range []*[]h.LifecycleSource{b.FabricHistory, b.ProvisionHistory} {
		if sources != nil && slices.ContainsFunc(*sources, func(source h.LifecycleSource) bool {
			return source.RevisionId != nil && *source.RevisionId == in.ActualRevisionId
		}) {
			isActual = true
			break
		}
	}
	if !isActual {
		return failure(422, "FACILITY_ACTUAL_REVISION_REQUIRED", "Select the formal network or installation evidence before recording measurements.")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	out := h.LifecycleFacilityObservation{
		Id: id, RackId: in.RackId, ActualRevisionId: in.ActualRevisionId, ObservedAt: in.ObservedAt,
		Measurements: in.Measurements, Record: in.Record, ReviewedBy: p.UserID, Source: pointer(h.LifecycleFacilityObservationSource(source)), TestId: in.TestId,
	}
	err = s.IAM.Transaction(r, "validation.facility.observe", id.String(), func(tx pgx.Tx) error {
		if err := qualificationLock(ctx, tx, p); err != nil {
			return err
		}
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "validation.signoff", true); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO validation.facility_observation
 (observation_id,tenant_id,project_id,deployment_id,rack_id,actual_revision_id,reviewed_by,request_key,request_hash,observed_at,document)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (tenant_id,project_id,deployment_id,reviewed_by,request_key)
 DO NOTHING RETURNING observation_id`, id, p.TenantID, p.ProjectID, p.DeploymentID, in.RackId, in.ActualRevisionId,
			p.UserID, key, requestHash, in.ObservedAt, marsh(out)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var previous string
			err = tx.QueryRow(ctx, "SELECT document,request_hash FROM validation.facility_observation WHERE "+qualificationScopeSQL+
				" AND reviewed_by=$4 AND request_key=$5", p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key).Scan(&out, &previous)
			if err == nil && previous != requestHash {
				return iam.Conflict
			}
			return err
		}
		if err == nil {
			iam.Audit(r, nil, map[string]any{"rack_id": in.RackId, "actual_revision_id": in.ActualRevisionId})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}

func (s *Service) listFacilityObservations(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "read", false)
	if err != nil {
		return err
	}
	rack, err := uuid.Parse(r.URL.Query().Get("rack_id"))
	revision, revErr := uuid.Parse(r.URL.Query().Get("actual_revision_id"))
	if err != nil || revErr != nil || rack == uuid.Nil || revision == uuid.Nil {
		return iam.Invalid
	}
	ctx := r.Context()
	if _, err := s.readFacilityRack(ctx, p, revision, rack); err != nil {
		return err
	}
	pg, err := parsePage(r, p, []uuid.UUID{rack, revision})
	if err != nil {
		return err
	}
	after, err := pg.afterID()
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(ctx, "SELECT document FROM validation.facility_observation WHERE "+qualificationScopeSQL+
		" AND rack_id=$4 AND actual_revision_id=$5 AND ($6::uuid IS NULL OR observation_id<$6) ORDER BY observation_id DESC LIMIT $7",
		p.TenantID, p.ProjectID, p.DeploymentID, rack, revision, after, pg.limit+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[h.LifecycleFacilityObservation])
	if err != nil {
		return err
	}
	out := h.LifecycleFacilityObservations{Items: items}
	if len(out.Items) > pg.limit {
		out.Items = out.Items[:pg.limit]
		out.NextCursor = pg.token(out.Items[pg.limit-1].Id.String())
	}
	iam.JSON(w, 200, out)
	return nil
}

func facilityRackIDs(targets []evidence.DeliveryTarget) []uuid.UUID {
	set := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, target := range targets {
		if target.RackID != nil && !set[*target.RackID] {
			set[*target.RackID] = true
			out = append(out, *target.RackID)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}

func facilityInputIDs(ctx context.Context, db queryReader, p *iam.Principal, b h.LifecycleDeliveryBaselines, phase h.LifecycleDeliveryPhase,
	targets []evidence.DeliveryTarget) ([]uuid.UUID, error) {
	actual := facilitySource(b, phase)
	if actual == nil || actual.RevisionId == nil || len(targets) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT DISTINCT observation_id FROM (
 SELECT DISTINCT ON (rack_id,field->>'asset_id',field->>'metric') observation_id FROM validation.facility_observation,
 jsonb_array_elements(document->'measurements') AS field
 WHERE `+qualificationScopeSQL+` AND actual_revision_id=$4 AND rack_id=ANY($5)
 ORDER BY rack_id,field->>'asset_id',field->>'metric',coalesce((field->>'timestamp')::timestamptz,observed_at) DESC,observation_id DESC) latest ORDER BY observation_id`,
		p.TenantID, p.ProjectID, p.DeploymentID, actual.RevisionId, facilityRackIDs(targets))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func (s *Service) freezeFacilityInputs(ctx context.Context, p *iam.Principal, run *h.LifecycleRun, targets []evidence.DeliveryTarget) error {
	plan, err := activeQualificationPlan(ctx, s.IAM.Pool, p)
	if err != nil {
		return err
	}
	if plan != nil {
		run.QualificationPlanId = &plan.Id
	}
	observations, err := facilityInputIDs(ctx, s.IAM.Pool, p, *run.DeliveryBaselines, *run.DeliveryPhase, targets)
	if len(observations) > 0 {
		run.FacilityObservationIds = &observations
	}
	return err
}

func (s *Service) facilityInputs(ctx context.Context, p *iam.Principal, run h.LifecycleRun) ([]h.LifecycleFacilityCriterion, []h.LifecycleFacilityObservation, error) {
	var criteria []h.LifecycleFacilityCriterion
	if run.QualificationPlanId != nil {
		plan, err := qualificationPlanByID(ctx, s.IAM.Pool, p, *run.QualificationPlanId)
		if err != nil {
			return nil, nil, err
		}
		if plan.FacilityCriteria != nil {
			criteria = *plan.FacilityCriteria
		}
	}
	if len(ids(run.FacilityObservationIds)) == 0 {
		return criteria, nil, nil
	}
	rows, err := s.IAM.Pool.Query(ctx, "SELECT document FROM validation.facility_observation WHERE "+qualificationScopeSQL+
		" AND observation_id=ANY($4) ORDER BY observed_at DESC,observation_id DESC",
		p.TenantID, p.ProjectID, p.DeploymentID, *run.FacilityObservationIds)
	if err != nil {
		return nil, nil, err
	}
	records, err := pgx.CollectRows(rows, pgx.RowTo[h.LifecycleFacilityObservation])
	return criteria, records, err
}

type facilityMeasurementKey struct {
	asset  uuid.UUID
	metric string
}

func facilityKey(point h.LifecycleProfessionalMeasurement) facilityMeasurementKey {
	key := facilityMeasurementKey{metric: point.Metric}
	if point.AssetId != nil {
		key.asset = *point.AssetId
	}
	return key
}

func facilityEvidencePairs(kind string, in deliveryInputs, plan h.LifecycleSource) deliveryPair {
	out := deliveryPair{reason: "facility_observation_missing"}
	type measurement struct {
		value h.LifecycleProfessionalMeasurement
		ref   evidence.Reference
	}
	byRack := make(map[uuid.UUID]map[facilityMeasurementKey]measurement)
	for _, obs := range in.facilityObservations {
		if byRack[obs.RackId] == nil {
			byRack[obs.RackId] = make(map[facilityMeasurementKey]measurement)
		}
		for _, point := range obs.Measurements {
			k := facilityKey(point)
			at := &obs.ObservedAt
			if point.Timestamp != nil {
				at = point.Timestamp
			}
			previous, exists := byRack[obs.RackId][k]
			if exists && !at.After(*previous.ref.ObservedAt) {
				continue
			}
			ref := evidence.Reference{System: "validation", Kind: "facility_observation", ID: obs.Id,
				EvidenceRef: obs.Record, SourceRevision: obs.ActualRevisionId.String(), ObservedAt: at}
			if obs.Source != nil {
				switch string(*obs.Source) {
				case "provision_oob":
					ref.Provider = "provision.redfish"
				case "professional_test":
					ref.Provider = "validation.specialist.site_telemetry"
				}
			}
			byRack[obs.RackId][k] = measurement{value: point, ref: ref}
		}
	}
	subjects := map[uuid.UUID][]evidence.DeliveryTarget{}
	for _, asset := range in.facilitySubjects {
		if asset.RackID != nil {
			subjects[*asset.RackID] = append(subjects[*asset.RackID], asset)
		}
	}
	standard := deliverySourceRef(plan, "cmdb")
	if in.facilityPlanID != nil {
		standard = []evidence.Reference{{System: "validation", Kind: "qualification_plan", ID: *in.facilityPlanID}}
	}
	for _, rack := range in.targets {
		if rack.AssetType != "rack" {
			continue
		}
		type applied struct {
			target   evidence.DeliveryTarget
			rule     h.LifecycleFacilityCriterion
			priority int
		}
		spec := map[facilityMeasurementKey]applied{}
		for _, item := range in.facilityCriteria {
			if string(item.System) != kind || item.RackId != nil && *item.RackId != rack.ID {
				continue
			}
			metric, ok := facilityMetrics[item.Criterion.Metric]
			if !ok {
				continue
			}
			candidates := subjects[rack.ID]
			if metric.device == "" {
				candidates = []evidence.DeliveryTarget{rack}
			}
			for _, target := range candidates {
				if metric.device != "" && !metric.matchesAsset(target.AssetType) || item.AssetId != nil && *item.AssetId != target.ID {
					continue
				}
				k := facilityMeasurementKey{metric: item.Criterion.Metric}
				priority := 0
				if item.AssetId != nil {
					priority += 2
				}
				if item.RackId != nil {
					priority++
				}
				if metric.device != "" {
					k.asset = target.ID
				}
				if previous, seen := spec[k]; !seen || priority > previous.priority {
					spec[k] = applied{target: target, rule: item, priority: priority}
				}
			}
		}
		if len(spec) == 0 {
			expected := targetRecord(rack, "delivery.facility", "placement", standard)
			expected.State = "unknown"
			actual := missingSide(expected)
			actual.Outcome = "rule_not_found"
			out.add(expected, actual)
			out.reason = "facility_criteria_missing"
			out.inScope = true
			continue
		}
		for key, field := range spec {
			rule := field.rule.Criterion
			expected := targetRecord(field.target, "delivery.facility", "placement", standard)
			expected.Key += ":" + key.metric
			expected.Value = evidence.Value{Number: &rule.Threshold, Unit: rule.Unit, Text: &rule.Metric}
			actual := missingSide(expected)
			if measured, exists := byRack[rack.ID][key]; exists {
				actual.State = "present"
				actual.Value = evidence.Value{Number: &measured.value.Value, Unit: measured.value.Unit, Text: &rule.Metric}
				actual.Evidence = []evidence.Reference{measured.ref}
				actual.Outcome = "matched"
				if !professionalMeetsCriterion(rule, measured.value.Value) {
					actual.Outcome = "value_changed"
				}
			}
			out.add(expected, actual)
			out.inScope = true
		}
	}
	return out
}
