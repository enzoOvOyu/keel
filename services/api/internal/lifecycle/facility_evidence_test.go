package lifecycle

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

func TestFacilityCriteriaCompareEachPowerShelfByItsObservedTime(t *testing.T) {
	rack, first, second := uuid.New(), uuid.New(), uuid.New()
	t0 := time.Unix(600, 0).UTC()
	t1 := t0.Add(time.Minute)
	t2 := t1.Add(time.Minute)
	in := deliveryInputs{
		targets: []evidence.DeliveryTarget{{ID: rack, RackID: &rack, AssetType: "rack"}},
		facilitySubjects: []evidence.DeliveryTarget{
			{ID: first, RackID: &rack, AssetType: "power_shelf"},
			{ID: second, RackID: &rack, AssetType: "power_shelf"},
		},
		facilityCriteria: []h.LifecycleFacilityCriterion{{
			System:    "power",
			Criterion: h.LifecycleProfessionalCriterion{Metric: "power_shelf_redundant", Unit: "count", Operator: "eq", Threshold: 1},
		}},
		facilityObservations: []h.LifecycleFacilityObservation{
			{RackId: rack, ObservedAt: t2, Measurements: []h.LifecycleProfessionalMeasurement{
				{AssetId: &first, Metric: "power_shelf_redundant", Unit: "count", Value: 0, Timestamp: &t0},
				{AssetId: &second, Metric: "power_shelf_redundant", Unit: "count", Value: 0, Timestamp: &t2},
			}},
			{RackId: rack, ObservedAt: t1, Measurements: []h.LifecycleProfessionalMeasurement{
				{AssetId: &first, Metric: "power_shelf_redundant", Unit: "count", Value: 1},
			}},
		},
	}
	out := facilityEvidencePairs("power", in, h.LifecycleSource{})
	if !out.inScope || len(out.right) != 2 {
		t.Fatalf("expected one result per actual shelf: %+v", out)
	}
	want := map[uuid.UUID]string{first: "matched", second: "value_changed"}
	for _, item := range out.right {
		if item.Outcome != want[item.Subject.AssetID] {
			t.Errorf("observation was attributed to the wrong device or time: %+v", item)
		}
	}
}

func TestFacilityProfessionalSamplesRequireExplicitMatchingSubjectAndUnit(t *testing.T) {
	rack, pdu, cdu, host, elsewhere := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Unix(600, 0).UTC()
	subjects := map[uuid.UUID]string{pdu: "pdu", cdu: "cooling_distribution_unit", host: "server"}
	cases := []struct {
		name, metric, unit, wantMetric string
		subject, wantAsset             *uuid.UUID
		value                          float64
	}{
		{name: "approved cabinet meter", metric: "rack_power_kw", unit: "kW", subject: &rack, value: 6, wantMetric: "measured_power_kw"},
		{name: "PDU meter", metric: "pdu_measured_power_kw", unit: "kW", subject: &pdu, value: 3, wantMetric: "pdu_measured_power_kw", wantAsset: &pdu},
		{name: "CDU meter", metric: "cdu_flow_lpm", unit: "L/min", subject: &cdu, value: 12, wantMetric: "cdu_flow_lpm", wantAsset: &cdu},
		{name: "ignore GPU wattage", metric: "gpu_power", unit: "W", subject: &rack, value: 5},
		{name: "reject foreign facility ID", metric: "pdu_online", unit: "count", subject: &elsewhere, value: 1},
		{name: "reject test-host-only dimension", metric: "rack_power_kw", unit: "kW", value: 1},
		{name: "reject ambiguous inbound coolant name", metric: "coolant_inlet_temp_c", unit: "C", subject: &rack, value: 18},
		{name: "reject mismatched unit", metric: "rack_power_kw", unit: "W", subject: &rack, value: 600},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			sample := h.LifecycleProfessionalMeasurement{
				AssetId: &host, FacilityAssetId: item.subject, Metric: item.metric, Unit: item.unit, Value: item.value, Timestamp: &now,
			}
			actual, ok := projectFacilitySample(sample, rack, subjects)
			if ok != (item.wantMetric != "") || actual.Metric != item.wantMetric {
				t.Fatalf("unexpected result: %+v %v", actual, ok)
			}
			if item.wantAsset != nil && (actual.AssetId == nil || *actual.AssetId != *item.wantAsset) {
				t.Fatalf("unexpected facility subject: %+v", actual)
			}
		})
	}
}
