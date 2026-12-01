package planning

import (
	"slices"
	"strings"
	"testing"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestDeviceDemandPower(t *testing.T) {
	t.Run("reserve reveals shortage", func(t *testing.T) {
		in, models := fixture(5, 1)
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "30.0% reserve have 63 kW; known demand is 75 kW, at least 12 kW short") {
			t.Fatal(checks)
		}
	})
	t.Run("total cannot cover a single device across multiple racks", func(t *testing.T) {
		in, models := fixture(1, 2)
		for i := range in.Resources {
			in.Resources[i].AvailablePowerW = ptr(float32(14000))
		}
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "Cabinet power is insufficient for GPU") || strings.Contains(checks, "Aggregate capacity is sufficient") {
			t.Fatal(checks)
		}
	})
	t.Run("unknown supplies do not prove a shortage", func(t *testing.T) {
		in, models := fixture(5, 2)
		in.Resources[0].AvailablePowerW = nil
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "Power check incomplete") || strings.Contains(checks, "Power shortfall") {
			t.Fatal(checks)
		}
	})
	t.Run("unknown loads do not clear the check", func(t *testing.T) {
		in, models := fixture(5, 2)
		in.DeviceGroups[0].ModelRevisionId = nil
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "5 devices lack model power") || strings.Contains(checks, "Aggregate capacity is sufficient") {
			t.Fatal(checks)
		}
	})
	t.Run("shared supply and N-1 use the same capacities as placement", func(t *testing.T) {
		in, models := fixture(4, 2)
		in.Policy.RequireNMinusOne = true
		in.SiteConstraints = &c.KickoffSitePlanningConstraints{FacilityGroups: ptr([]c.KickoffSiteFacilityGroup{{
			Kind: "power", Label: "Supply A", RackKeys: []string{"R00", "R01"},
			AvailableW: ptr(float32(80_000)), AvailableAfterFailureW: ptr(float32(45_000)),
		}})}
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "have 45 kW; known demand is 60 kW, at least 15 kW short") {
			t.Fatal(checks)
		}
	})
}

func TestPlanningKeepsPowerWarningsPerModel(t *testing.T) {
	input := []c.KickoffPlanningIssue{
		issue("power", "POWER_UNKNOWN", "SN5610", "Maximum power missing", 26),
		issue("power", "POWER_UNKNOWN", "SN5610", "Maximum power missing", 10),
		issue("power", "POWER_UNKNOWN", "SN2201", "Maximum power missing", 3),
	}
	got := groupIssues(input)
	if len(got) != 2 || got[0].Subject != "SN5610" || got[0].Count != 36 || got[1].Subject != "SN2201" || got[1].Count != 3 {
		t.Fatalf("unexpected power warnings: %+v", got)
	}
}

func TestDeviceDemandChecksCombinedRackPlacement(t *testing.T) {
	in, models := fixture(1, 2)
	group := in.DeviceGroups[0]
	model := models[*group.ModelRevisionId]
	model.Specification.UHeight = ptr(float32(30))
	models[*group.ModelRevisionId] = model
	for _, key := range []string{"CPU-A", "CPU-B"} {
		next := group
		next.GroupKey = key
		in.DeviceGroups = append(in.DeviceGroups, next)
	}
	review := DeviceDemandReview(in, models, "en")
	for _, action := range value(review.Actions) {
		if action.Focus == "room" && strings.Contains(action.Check, "accommodate 1 unplaced") {
			return
		}
	}
	t.Fatalf("combined rack collision was not reported: %+v", review.Checks)
}

func TestUnknownDevicePowerDoesNotDuplicateZoneFindings(t *testing.T) {
	in, models := fixture(2, 1)
	group := in.DeviceGroups[0]
	model := models[*group.ModelRevisionId]
	model.Specification.Infrastructure.MaximumPowerW = nil
	in.SiteConstraints = &c.KickoffSitePlanningConstraints{FacilityGroups: ptr([]c.KickoffSiteFacilityGroup{
		{Kind: "power", Label: "feed", RackKeys: []string{in.Resources[0].ResourceKey}, AvailableW: ptr(float32(80000))},
		{Kind: "liquid_cooling", Label: "cooling", RackKeys: []string{in.Resources[0].ResourceKey}, AvailableW: ptr(float32(80000))},
	})}
	solution := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil).Solutions[0]
	unknown := 0
	for _, finding := range solution.Issues {
		switch finding.Code {
		case "SITE_FACILITY_CAPACITY_UNKNOWN":
			t.Fatalf("registered capacity was reported missing: %+v", finding)
		case "POWER_UNKNOWN":
			unknown += finding.Count
			if value(finding.Detail.ModelRevisionId) != *group.ModelRevisionId || !slices.Contains(value(finding.Detail.GroupKeys), group.GroupKey) {
				t.Fatalf("expected exact model and group in power finding: %+v", finding)
			}
		}
	}
	if unknown != 2 {
		t.Fatalf("expected two devices missing power, got %d", unknown)
	}
}

func TestSwitchReferencePowerAffectsChecksAndPlacement(t *testing.T) {
	in, models := fixture(2, 1)
	group := &in.DeviceGroups[0]
	group.AssetType, group.Purpose = "switch", "compute"
	group.Role = ptr("leaf")
	m := models[*group.ModelRevisionId]
	m.Specification.Infrastructure = &cm.CmdbInfrastructureProfile{Category: "switch", TypicalPowerW: ptr(float32(900))}
	m.Specification.Extensions = ptr(map[string]interface{}{
		"power_profiles": []interface{}{
			map[string]interface{}{"basis": "typical", "power_w": float64(2080)},
			map[string]interface{}{"basis": "rated", "power_w": float64(6000)},
		},
	})
	models[*group.ModelRevisionId] = m
	in.Resources[0].AvailablePowerW = ptr(float32(4000))
	checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
	if !strings.Contains(checks, "estimated to need 5.2 kW (includes planning estimates for 2 devices)") || !strings.Contains(checks, "Estimated shortfall is 2.4 kW") {
		t.Fatal(checks)
	}
	out := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	if len(out.Solutions) == 0 {
		t.Fatal("no planning solution")
	}
	solution := out.Solutions[0]
	if rows := value(solution.PowerEstimates); len(rows) != 1 || rows[0].Factor != 1.25 || rows[0].ReferenceW != 2080 || rows[0].PlanningW != 2600 || rows[0].Quantity != 2 {
		t.Fatalf("unexpected stored estimate for switch group: %+v", rows)
	}
	if solution.UnplacedCount != 1 || len(solution.Racks) != 1 {
		t.Fatalf("expected one switch to fit: %+v", solution)
	}
	r := solution.Racks[0]
	if value(r.PlanningPowerW) != 2600 || r.PowerBasis != referencePowerBasis || r.PowerCoverage != referencePowerBasis {
		t.Fatalf("unexpected rack power: %+v", r)
	}
	for _, i := range solution.Issues {
		if i.Code == "POWER_REFERENCE_ESTIMATE" || i.Code == "POWER_UNKNOWN" {
			t.Fatalf("catalog power estimate was reported as an issue: %+v", i)
		}
	}
}

func TestPlanningPowerPrefersMaximum(t *testing.T) {
	i := &cm.CmdbInfrastructureProfile{Category: "switch", TypicalPowerW: ptr(float32(98)), MaximumPowerW: ptr(float32(170))}
	m := cm.CmdbModelRevision{Specification: cm.CmdbModelSpecification{Infrastructure: i}}
	p := c.KickoffPlanningPolicy{PowerBasis: "maximum"}
	if watts, basis := planningPower(m, p); value(watts) != 170 || basis != "maximum" {
		t.Fatalf("watts=%v basis=%s", value(watts), basis)
	}
	i.MaximumPowerW = nil
	if watts, basis := planningPower(m, p); value(watts) != 122.5 || basis != referencePowerBasis {
		t.Fatalf("watts=%v basis=%s", value(watts), basis)
	}
}

func TestPlanningPowerReserveExactBoundary(t *testing.T) {
	in, models := fixture(2, 1)
	in.DeviceGroups[0].FixedRack = &in.Resources[0].ResourceKey
	in.Resources[0].AvailablePowerW = ptr(float32(75000))
	in.Policy.PowerReserveRatio = ptr(float32(0.60))
	if got := value(planningPowerLimit(in.Resources[0], Policy(in))); got != 30000 {
		t.Fatalf("60%% reserve: got %g W, want 30000 W", got)
	}
	result := Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	if got := result.Solutions[0].UnplacedCount; got != 0 {
		t.Fatalf("both 15 kW devices should fit, got %d unplaced", got)
	}

	in.Policy.PowerReserveRatio = ptr(float32(0.6001))
	result = Compute(in, c.KickoffEngineeringProposal{}, models, nil, nil)
	solution := result.Solutions[0]
	for _, warning := range solution.Issues {
		if warning.Code == "PLACEMENT_POWER_LIMIT" && warning.Subject == in.DeviceGroups[0].GroupKey &&
			warning.Count == 1 && solution.UnplacedCount == 1 {
			return
		}
	}
	t.Fatalf("expected one real power limit with the affected group: %+v", solution.Issues)
}

func TestReferenceStoragePowerRemainsAnEstimate(t *testing.T) {
	model := cm.CmdbModelRevision{Specification: cm.CmdbModelSpecification{
		Infrastructure: &cm.CmdbInfrastructureProfile{Category: "other"},
		Extensions: ptr(map[string]interface{}{"power_profiles": []interface{}{
			map[string]interface{}{"basis": "approximate", "power_w": float64(2500)},
		}}),
	}}
	watts, basis := planningPower(model, c.KickoffPlanningPolicy{PowerBasis: "maximum"})
	if value(watts) != 2500 || basis != referencePowerBasis {
		t.Fatalf("expected a 2500 W reference estimate, got %v W (%s)", watts, basis)
	}
}

func TestPlanningPowerUsesVendorReferenceBeforeScalingTypical(t *testing.T) {
	in, models := fixture(2, 1)
	group := &in.DeviceGroups[0]
	model := models[*group.ModelRevisionId]
	profile := model.Specification.Infrastructure
	profile.Category = "server"
	profile.MaximumPowerW = nil
	profile.TypicalPowerW = ptr(float32(1000))
	in.Policy.DesignPowerFactor = ptr(float32(1.4))
	if watts, _ := planningPower(model, Policy(in)); value(watts) != 1400 {
		t.Fatalf("expected configurable typical-power estimate, got %g", value(watts))
	}
	model.Specification.Extensions = ptr(map[string]interface{}{"power_profiles": []interface{}{
		map[string]interface{}{"basis": "approximate", "power_w": float64(1200)},
	}})
	if watts, _ := planningPower(model, Policy(in)); value(watts) != 1200 {
		t.Fatalf("expected vendor reference without a second multiplier, got %g", value(watts))
	}
	model.Specification.Infrastructure = &cm.CmdbInfrastructureProfile{MaximumPowerW: ptr(float32(1600))}
	if watts, basis := planningPower(model, Policy(in)); value(watts) != 1600 || basis != "maximum" {
		t.Fatalf("expected verified maximum to take precedence, got %g (%s)", value(watts), basis)
	}
}

func TestRackExpansionUsesRemainingPlacementAndSharedSupply(t *testing.T) {
	input := c.KickoffInteractiveInput{
		Resources: []c.KickoffInteractiveRackResource{{
			ResourceKey: "R1", Room: ptr("GPU"), AvailablePowerW: ptr(float32(80000)),
		}},
	}
	input.Resources[0].AvailableU = append(input.Resources[0].AvailableU, struct {
		Height float32 `json:"height"`
		Start  float32 `json:"start"`
	}{Height: 42, Start: 1})
	policy := Policy(input)
	devices := make([]device, 18)
	for idx := range devices {
		devices[idx] = device{group: "GPU", kind: "server", face: "both", height: 8, power: ptr(float32(14500))}
	}
	racks, _ := makeRacks(input, nil, policy)
	racks[0].power = 43500

	got := rackExpansionFinding(devices, racks, input, nil, policy)
	if got == nil || got.Code != "RACK_EXPANSION_RECOMMENDED" || got.Count != 6 {
		t.Fatalf("18 devices require six cabinets at three per cabinet: %+v", got)
	}
	budget := &sitePowerBudget{limit: 300000, load: 43500}
	racks[0].sharedPower = []*sitePowerBudget{budget}
	got = rackExpansionFinding(devices, racks, input, nil, policy)
	if got == nil || got.Code != "RACK_EXPANSION_SHARED_POWER_SHORTFALL" || !strings.Contains(got.Message, "4.5 kW") {
		t.Fatalf("shared supply shortfall: %+v", got)
	}
	if budget.load != 43500 || devices[0].rack != "" || devices[0].start != 0 {
		t.Fatal("the estimate changed the saved placement")
	}

	devices = devices[:1]
	devices[0].power = ptr(float32(57000))
	got = rackExpansionFinding(devices, racks, input, nil, policy)
	if got == nil || got.Code != "RACK_EXPANSION_SUPPLY_REQUIRED" {
		t.Fatalf("same-spec rack cannot supply one device: %+v", got)
	}
}
