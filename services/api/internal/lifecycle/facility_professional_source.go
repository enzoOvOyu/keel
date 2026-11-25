package lifecycle

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

// Facility import requires an unambiguous source quantity. The alias names a
// rack power meter, and deliberately excludes GPU draw and inexact temperatures.
var facilityProfessionalAliases = map[string]string{"rack_power_kw": "measured_power_kw"}

func (s *Service) facilityProfessionalReadings(ctx context.Context, p *iam.Principal, testID, revision, rack uuid.UUID, members []evidence.DeliveryTarget) ([]h.LifecycleProfessionalMeasurement, error) {
	if !s.IAM.Allowed(ctx, p.UserID, "autojobs.execution.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		return nil, iam.Denied
	}
	test, complete, err := readProfessionalTest(ctx, s.IAM.Pool, p, testID)
	if err != nil {
		return nil, err
	}
	if test.ActualRevisionId != revision || test.Profile.Workspace != "stability" {
		return nil, failure(422, "FACILITY_TEST_SCOPE_MISMATCH", "Select a stability result measured against the same actual revision.")
	}
	if !complete || test.Result == nil || test.Result.MeasurementCount == nil || test.Result.MeasurementSha256 == nil {
		return nil, failure(422, "FACILITY_TEST_MEASUREMENTS_PENDING", "The selected test has no verified measurement dataset.")
	}
	if err := s.authorizeProfessionalTargets(ctx, p, test); err != nil {
		return nil, err
	}
	reportTargets := deliveryIDSet(test.TargetIds)
	byMember := map[uuid.UUID]string{rack: "rack"}
	facilityIDs := []string{rack.String()}
	var testTargets []uuid.UUID
	for _, member := range members {
		byMember[member.ID] = member.AssetType
		facilityIDs = append(facilityIDs, member.ID.String())
		if reportTargets[member.ID] {
			testTargets = append(testTargets, member.ID)
		}
	}
	if len(testTargets) == 0 {
		return nil, failure(422, "FACILITY_TEST_SCOPE_MISMATCH", "The selected test has no registered target in this rack.")
	}
	supported := make([]string, 0, len(facilityMetrics)+len(facilityProfessionalAliases))
	for metric := range facilityMetrics {
		supported = append(supported, metric)
	}
	for alias := range facilityProfessionalAliases {
		supported = append(supported, alias)
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (metric,unit,document->>'facility_asset_id') document
 FROM validation.professional_measurement
 WHERE test_id=$1 AND asset_id=ANY($2::uuid[]) AND metric=ANY($3::text[])
 AND document->>'facility_asset_id'=ANY($4::text[])
 AND measured_at IS NOT NULL AND measured_at<=$5
 ORDER BY metric,unit,document->>'facility_asset_id',measured_at DESC,ordinal DESC`,
		test.Id, testTargets, supported, facilityIDs, test.Result.ObservedAt)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[h.LifecycleProfessionalMeasurement])
	if err != nil {
		return nil, err
	}
	projected := map[facilityMeasurementKey]h.LifecycleProfessionalMeasurement{}
	for _, sample := range all {
		item, valid := projectFacilitySample(sample, rack, byMember)
		if !valid {
			continue
		}
		k := facilityKey(item)
		if last, exists := projected[k]; !exists || item.Timestamp.After(*last.Timestamp) {
			projected[k] = item
		}
	}
	if len(projected) == 0 {
		return nil, failure(422, "FACILITY_TEST_MEASUREMENTS_MISSING", "The verified test has no scoped facility samples with a recognized metric and unit.")
	}
	out := make([]h.LifecycleProfessionalMeasurement, 0, len(projected))
	for _, item := range projected {
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b h.LifecycleProfessionalMeasurement) int {
		aKey, bKey := facilityKey(a), facilityKey(b)
		if order := slices.Compare(aKey.asset[:], bKey.asset[:]); order != 0 {
			return order
		}
		return strings.Compare(aKey.metric, bKey.metric)
	})
	return out, nil
}

func projectFacilitySample(sample h.LifecycleProfessionalMeasurement, rack uuid.UUID, assetTypes map[uuid.UUID]string) (h.LifecycleProfessionalMeasurement, bool) {
	metric := sample.Metric
	if canonical, exists := facilityProfessionalAliases[metric]; exists {
		metric = canonical
	}
	spec, known := facilityMetrics[metric]
	if !known || sample.FacilityAssetId == nil || sample.Timestamp == nil || sample.Timestamp.IsZero() || sample.Unit != spec.unit ||
		sample.GpuUuid != nil || sample.DiagnosticStatus != nil || sample.PeerId != nil ||
		math.IsNaN(sample.Value) || math.IsInf(sample.Value, 0) ||
		(sample.Unit == "count" && sample.Value != 0 && sample.Value != 1) ||
		((sample.Unit == "kW" || sample.Unit == "L/min") && sample.Value < 0) {
		return h.LifecycleProfessionalMeasurement{}, false
	}
	subject := *sample.FacilityAssetId
	var asset *uuid.UUID
	if spec.device == "" {
		if subject != rack {
			return h.LifecycleProfessionalMeasurement{}, false
		}
	} else {
		if !spec.matchesAsset(assetTypes[subject]) {
			return h.LifecycleProfessionalMeasurement{}, false
		}
		asset = &subject
	}
	return h.LifecycleProfessionalMeasurement{
		AssetId: asset, Metric: metric, Unit: sample.Unit, Value: sample.Value, Timestamp: sample.Timestamp,
	}, true
}
