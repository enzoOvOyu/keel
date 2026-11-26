package planning

import (
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestSiteSharedPowerUsesOneCapacityForAllRacks(t *testing.T) {
	site := &c.KickoffSitePlanningConstraints{FacilityGroups: ptr([]c.KickoffSiteFacilityGroup{
		{Kind: "power", Label: "electrical zone", RackKeys: []string{"a", "b"}, AvailableW: ptr(float32(20000)), AvailableAfterFailureW: ptr(float32(16000))},
	})}
	a := &rack{input: c.KickoffInteractiveRackResource{ResourceKey: "a"}}
	b := &rack{input: c.KickoffInteractiveRackResource{ResourceKey: "b"}}
	bindSitePower(site, []*rack{a, b}, true)
	a.addDevicePower(device{power: ptr(float32(10000))})
	if !b.powerFits(device{power: ptr(float32(6000))}, c.KickoffPlanningPolicy{}) ||
		b.powerFits(device{power: ptr(float32(6001))}, c.KickoffPlanningPolicy{}) {
		t.Fatal("rack B did not consume the same surviving supply allowance as rack A")
	}
}

func TestSitePathCapacityUsesTheSelectedMedium(t *testing.T) {
	id := uuid.New()
	in := c.KickoffInteractiveInput{
		Resources: []c.KickoffInteractiveRackResource{{ResourceKey: "a", PathNode: ptr("a")}, {ResourceKey: "b", PathNode: ptr("b")}},
		PathSegments: ptr([]c.KickoffPlanningPath{
			{SegmentKey: "short fiber route", FromNode: "a", ToNode: "b", LengthM: 1, Media: ptr([]string{"fiber"})},
			{SegmentKey: "copper route", FromNode: "a", ToNode: "b", LengthM: 4, Media: ptr([]string{"copper"}), AvailableCables: ptr(1)},
		}),
	}
	ds := []device{{key: "a1", rack: "a"}, {key: "b1", rack: "b"}}
	a := pair{a: "a1", b: "b1", pa: "p1", pb: "p1"}
	b := pair{a: "a1", b: "b1", pa: "p2", pb: "p2"}
	records := []c.KickoffPlanningRecord{
		{Kind: "connection", RecordKey: plannedConnectionKey(a), ModelRevisionId: &id},
		{Kind: "connection", RecordKey: plannedConnectionKey(b), ModelRevisionId: &id},
	}
	model := cm.CmdbModelRevision{ModelRevisionId: id}
	model.Specification.Extensions = ptr(map[string]any{"cable_construction": "dac"})
	issues := sitePathIssues(in, ds, []pair{a, b}, records, []cm.CmdbModelRevision{model})
	if len(issues) != 1 || issues[0].Code != "SITE_PATH_CAPACITY" || issues[0].Subject != "copper route" || issues[0].Count != 1 {
		t.Fatalf("unexpected capacity diagnostics: %+v", issues)
	}
}

func TestSiteUnknownExternalPeerReservesOnlyTheExactLocalPort(t *testing.T) {
	model := cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{{Name: "swp1", TemplatePath: "fabric/swp1", PortKind: "ethernet", SupportedSpeedBps: []int{100_000_000_000}, Connector: ptr("QSFP28")}})}
	site := &c.KickoffSitePlanningConstraints{ExternalLinks: ptr([]c.KickoffSiteExternalLink{{
		Label: "customer edge", Network: "management",
		Local: c.KickoffSiteEndpoint{Device: "leaf-00001", Port: "fabric/swp1"},
	}})}
	used := map[string]bool{}
	pairs, issues := siteExternalPairs([]device{{key: "leaf-00001", kind: "switch", model: model}}, site, used)
	if len(pairs) != 0 || !used["leaf-00001/swp1"] || len(issues) != 1 || issues[0].Code != "SITE_HANDOFF_REMOTE" {
		t.Fatalf("expected only the exact port reservation while the peer is unknown: %+v %+v %+v", pairs, issues, used)
	}
}
