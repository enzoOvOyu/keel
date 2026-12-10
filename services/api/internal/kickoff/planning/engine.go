// Package planning computes reproducible drafts; CMDB remains the only fact authority.
package planning

import (
	"bytes"
	"container/heap"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

const Version = "planning-2026-12-10.8"
const engineeringSolutionKey = "balanced"
const referencePowerBasis = "reference_estimate"

func ptr[T any](v T) *T { return &v }
func value[T any](p *T) (v T) {
	if p != nil {
		return *p
	}
	return
}
func Ext(m cm.CmdbModelRevision) map[string]interface{} {
	if m.Specification.Extensions == nil {
		return map[string]interface{}{}
	}
	return *m.Specification.Extensions
}
func number(m map[string]interface{}, k string) float32 {
	switch n := m[k].(type) {
	case float64:
		return float32(n)
	case float32:
		return n
	case int:
		return float32(n)
	}
	return 0
}
func str(m map[string]interface{}, k string) string { v, _ := m[k].(string); return v }
func item(key, entity string, attrs map[string]interface{}, model *uuid.UUID) *c.KickoffInteractiveItem {
	b, _ := json.Marshal(map[string]interface{}{"item_key": key, "entity_type": entity, "attributes": attrs, "model_revision_id": model})
	var out c.KickoffInteractiveItem
	_ = json.Unmarshal(b, &out)
	return &out
}
func issue(scope, code, subject, message string, n int) c.KickoffPlanningIssue {
	return c.KickoffPlanningIssue{Scope: c.KickoffPlanningIssueScope(scope), Code: code, Subject: subject, Message: message, Count: n, Severity: "warning"}
}

type Result struct {
	SpineRequired map[string]map[string]bool
	Solutions     []c.KickoffPlanningSolution
	Records       map[string][]c.KickoffPlanningRecord
	Metrics       map[string]float32
}
type device struct {
	assemblyElevation            *skill.AssemblyElevationExample
	elevationBasis               string
	elevation                    *skill.RackElevationExample
	assemblyWiring               *skill.AssemblyWiring
	externalPurposes             []string
	key, group, role, kind, face string
	parent, assemblyPath         string
	referenceModelID             uuid.UUID
	moduleParent                 *cm.CmdbModelRevision
	modulePortPrefix             string
	model                        cm.CmdbModelRevision
	height                       float32
	power                        *float32
	powerBasis                   string
	groupInput                   c.KickoffInteractiveDeviceGroup
	rack                         string
	start                        float32
	switchPlane                  computePlaneMask
}
type rack struct {
	elevationBasis           string
	assemblyReserved         bool
	assemblyModelID          *uuid.UUID
	input                    c.KickoffInteractiveRackResource
	room                     *roomRack
	heightU, depthM, widthM  float32
	front, rear              []bool
	frontDepth, rearDepth    []float32
	power                    float32
	unknown                  int
	referencePower           bool
	devices                  int
	devicesByGroup           map[string]int
	used                     float32
	computeSwitchPlanes      computePlaneMask
	feedLimits               map[string]float32
	failoverLimits           map[string]float32
	feedLoads, failoverLoads map[string]float32
	outletLimits             map[string]int
	outletsUsed              map[string]int
	feedBaselineUnknown      bool
	feedEstimate             bool
	singleFeedDevices        int
	sharedPower              []*sitePowerBudget
}
type pair struct {
	nodeFabric                                 bool
	shuffle                                    bool
	railGroup                                  int
	a, b, pa, pb, plane, technology, group     string
	planningPlane, planningUnit, rail, purpose string
	accessGroup, service                       string
	accesses                                   []c.KickoffConvergedService
	ap, bp                                     cm.CmdbPortTemplate
	linkRateBPS                                int
	passive                                    *passiveSpan
	refSocketA, refSocketB                     string
	refDirectSpan                              bool
	referenceOnly                              bool
}

func pairRate(e pair) int {
	if e.linkRateBPS > 0 {
		return e.linkRateBPS
	}
	return commonSpeed(e.ap, e.bp)
}

func cableLinkProfile(e pair) pair {
	if e.linkRateBPS > 0 {
		e.ap.SupportedSpeedBps = []int{e.linkRateBPS}
		e.bp.SupportedSpeedBps = []int{e.linkRateBPS}
	}
	return e
}

func Policy(in c.KickoffInteractiveInput) c.KickoffPlanningPolicy {
	p := c.KickoffPlanningPolicy{PowerBasis: "maximum", ServiceSlackM: 1, MaximumExtraSlackM: 3}
	if in.Policy != nil {
		p = *in.Policy
	}
	if p.PowerReserveRatio == nil {
		p.PowerReserveRatio = ptr(float32(0.30))
	}
	return p
}

// 预留以现场声明的项目可用上限为基数；不扣减两次，也不代替Feed/N-1检查。
func planningPowerLimit(r c.KickoffInteractiveRackResource, p c.KickoffPlanningPolicy) *float32 {
	if r.AvailablePowerW == nil {
		return nil
	}
	ratio := float32(0.30)
	if p.PowerReserveRatio != nil {
		ratio = *p.PowerReserveRatio
	}
	fraction := float64(ratio)
	// 还原输入控件两位百分数的十进制值，避免 float32 预留误差拒绝恰好等于上限的设备。
	if decimal := math.Round(fraction*1e4) / 1e4; float32(decimal) == ratio {
		fraction = decimal
	}
	return ptr(float32(float64(*r.AvailablePowerW) * (1 - fraction)))
}

// 规划值始终由已选型号修订提供，估算不改写型号最大功耗。
func planningPower(m cm.CmdbModelRevision, p c.KickoffPlanningPolicy) (*float32, string) {
	if m.Specification.OpticalShuffle != nil {
		return ptr(float32(0)), string(p.PowerBasis)
	}
	profile := value(m.Specification.Infrastructure)
	if p.PowerBasis == "typical" {
		if value(profile.TypicalPowerW) > 0 {
			return profile.TypicalPowerW, "typical"
		}
		return nil, "typical"
	}
	if value(profile.MaximumPowerW) > 0 {
		return profile.MaximumPowerW, "maximum"
	}
	if estimate, ok := planningPowerEstimate(m, p); ok {
		return ptr(estimate.PlanningW), referencePowerBasis
	}
	return nil, string(p.PowerBasis)
}

func planningPowerEstimate(m cm.CmdbModelRevision, p c.KickoffPlanningPolicy) (c.KickoffPlanningPowerEstimate, bool) {
	profile := value(m.Specification.Infrastructure)
	if (p.PowerBasis != "maximum" && p.PowerBasis != "design") || value(profile.MaximumPowerW) > 0 {
		return c.KickoffPlanningPowerEstimate{}, false
	}
	row := c.KickoffPlanningPowerEstimate{ModelRevisionId: m.ModelRevisionId, Factor: 1}
	switch profile.Category {
	case "switch", "server", "rack_scale_system", "other":
	default:
		return row, false
	}
	typical, reference := value(profile.TypicalPowerW), float32(0)
	profiles, _ := Ext(m)["power_profiles"].([]interface{})
	for _, raw := range profiles {
		data, _ := raw.(map[string]interface{})
		switch str(data, "basis") {
		case "typical":
			typical = max(typical, number(data, "power_w"))
		case "approximate":
			reference = max(reference, number(data, "power_w"))
		}
	}
	if reference > 0 {
		row.Basis, row.ReferenceW, row.PlanningW = "vendor_reference", reference, reference
		return row, true
	}
	if typical <= 0 {
		return row, false
	}
	row.Basis, row.ReferenceW = "scaled_typical", typical
	row.Factor = max(float32(1), valueOr(p.DesignPowerFactor, 1.25))
	row.PlanningW = row.ReferenceW * row.Factor
	return row, true
}

func planningPowerEstimates(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, p c.KickoffPlanningPolicy) *[]c.KickoffPlanningPowerEstimate {
	var rows []c.KickoffPlanningPowerEstimate
	for _, group := range in.DeviceGroups {
		if row, ok := planningPowerEstimate(models[value(group.ModelRevisionId)], p); ok && group.Quantity > 0 && row.ModelRevisionId != uuid.Nil {
			row.GroupKey, row.Quantity = group.GroupKey, group.Quantity
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return &rows
}
func valueOr(p *float32, d float32) float32 {
	if p == nil {
		return d
	}
	return *p
}
func Slots(m cm.CmdbModelRevision, purpose string) []cm.CmdbPortTemplate {
	return endpointSlots(m, purpose, value(m.Specification.Infrastructure).Category == "switch")
}

func endpointSlots(m cm.CmdbModelRevision, purpose string, isSwitch bool) []cm.CmdbPortTemplate {
	out := []cm.CmdbPortTemplate{}
	for _, p := range value(m.PortTemplates) {
		portPurpose := skill.PlanningPortPurpose(p.TemplatePath, isSwitch)
		if (purpose == "all" || portPurpose == purpose || purpose == "oob" && portPurpose == "oob_management" ||
			purpose == "storage" && portPurpose == "storage_inband_capable") &&
			(p.PortKind == "physical" || p.PortKind == "ethernet" || p.PortKind == "infiniband") {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return naturalPortLess(out[i].TemplatePath, out[j].TemplatePath) })
	return out
}

func speed(p cm.CmdbPortTemplate) int {
	n := 0
	for _, v := range p.SupportedSpeedBps {
		if v > n {
			n = v
		}
	}
	return n
}
func compatible(a, b cm.CmdbPortTemplate) bool {
	for _, x := range a.SupportedSpeedBps {
		for _, y := range b.SupportedSpeedBps {
			if x > 0 && x == y {
				return true
			}
		}
	}
	return false
}
func switchSlots(m cm.CmdbModelRevision, plane ...string) []cm.CmdbPortTemplate {
	out := Slots(m, "all")
	if len(plane) > 0 && plane[0] == "oob" {
		kept := []cm.CmdbPortTemplate{}
		for _, port := range out {
			if strings.EqualFold(value(port.Connector), "RJ45") && !isManagementPath(strings.ToLower(port.TemplatePath)) {
				kept = append(kept, port)
			}
		}
		return kept
	}
	dataPorts := out[:0]
	for _, port := range out {
		if !isManagementPath(strings.ToLower(port.TemplatePath)) {
			dataPorts = append(dataPorts, port)
		}
	}
	out = dataPorts

	for _, port := range out {
		if isPlannedChannel(port) {
			return out
		}
	}
	max := 0
	for _, p := range out {
		if speed(p) > max {
			max = speed(p)
		}
	}
	// The policy reserves the homogeneous highest-speed cages for data-plane planning.
	// Lower-speed management cages remain available in the OOB plane, not mixed into rails.
	if max > 0 {
		kept := out[:0]
		for _, p := range out {
			if speed(p) == max {
				kept = append(kept, p)
			}
		}
		out = kept
	}
	return out
}

// ValidateResources examines structural conflicts only. Missing optional engineering facts
// are computation coverage gaps, not a new all-or-nothing admission gate.
func ValidateResources(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffPlanningIssue {
	issues := []c.KickoffPlanningIssue{}
	keys := map[string]bool{}
	nodes := map[string]bool{}
	for _, r := range in.Resources {
		if keys[r.ResourceKey] {
			v := issue("input", "DUPLICATE_RACK", r.ResourceKey, "机柜编号重复 / Duplicate rack", 1)
			v.Severity = "error"
			issues = append(issues, v)
		}
		keys[r.ResourceKey] = true
		maxU := float32(0)
		if r.ModelRevisionId != nil {
			m := models[*r.ModelRevisionId]
			if m.Specification.Infrastructure != nil {
				maxU = float32(value(m.Specification.Infrastructure.RackHeightU))
			}
		}
		intervals := slices.Clone(r.AvailableU)
		sort.SliceStable(intervals, func(i, j int) bool { return intervals[i].Start < intervals[j].Start })
		var end float32
		for _, v := range intervals {
			if v.Start < 1 || v.Height <= 0 || math.Mod(float64(v.Start*2), 1) != 0 || math.Mod(float64(v.Height*2), 1) != 0 || (maxU > 0 && v.Start+v.Height > maxU+1) {
				x := issue("input", "U_OUT_OF_RANGE", r.ResourceKey, "可用U区间越界或非半U步长 / Invalid U interval", 1)
				x.Severity = "error"
				issues = append(issues, x)
				continue
			}
			if v.Start < end {
				x := issue("input", "U_OVERLAP", r.ResourceKey, "可用U区间重叠 / Overlapping available intervals", 1)
				x.Severity = "error"
				issues = append(issues, x)
			}
			end = max(end, v.Start+v.Height)
		}
		feeds := map[string]bool{}
		for _, f := range value(r.Feeds) {
			if feeds[f.FeedKey] || f.CapacityW < value(f.ExistingLoadW)+value(f.ReservedW) {
				v := issue("power", "FEED_CONFLICT", r.ResourceKey, "Feed重复或已有负载/预留超容量 / Invalid feed", 1)
				v.Severity = "error"
				issues = append(issues, v)
			}
			feeds[f.FeedKey] = true
		}
		for _, p := range value(r.Pdus) {
			if !feeds[p.FeedKey] {
				issues = append(issues, issue("power", "PDU_FEED_MISSING", r.ResourceKey, "PDU引用的Feed不存在 / Missing feed reference", 1))
			}
		}
		if r.PathNode != nil {
			nodes[*r.PathNode] = true
		}
	}
	edges := map[string]bool{}
	for _, e := range value(in.PathSegments) {
		if e.LengthM <= 0 || e.FromNode == e.ToNode || edges[e.SegmentKey] {
			v := issue("input", "PATH_INVALID", e.SegmentKey, "路径段必须有唯一标识、不同端点及正长度 / Invalid segment", 1)
			v.Severity = "error"
			issues = append(issues, v)
		}
		edges[e.SegmentKey] = true
		delete(nodes, e.FromNode)
		delete(nodes, e.ToNode)
	}
	for n := range nodes {
		issues = append(issues, issue("cable", "PATH_NODE_DISCONNECTED", n, "机柜路径节点未接入桥架图 / Disconnected rack entry", 1))
	}
	return issues
}

func planningDevices(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, policy c.KickoffPlanningPolicy) ([]device, []c.KickoffPlanningIssue) {
	var baseIssues []c.KickoffPlanningIssue
	devices := []device{}
	reqs := networkRequirements(in.SiteConstraints)
	for _, g := range in.DeviceGroups {
		if switchRolePending(g) {
			baseIssues = append(baseIssues, issue("network", "SWITCH_ROLE_PENDING", g.GroupKey, switchRolePendingMessage(g.Quantity, "zh")+" / "+switchRolePendingMessage(g.Quantity, "en"), g.Quantity))
		}
		if value(g.FixedRack) != "" && value(g.FixedRow) != "" && slices.ContainsFunc(in.Resources, func(r c.KickoffInteractiveRackResource) bool {
			return r.ResourceKey == *g.FixedRack && value(r.Row) != *g.FixedRow && rowScope(r) != *g.FixedRow
		}) {
			baseIssues = append(baseIssues, issue("placement", "RACK_ROW_CONFLICT", g.GroupKey, fmt.Sprintf("指定柜 %s 不在 %s 排 / Rack %s is outside row %s", *g.FixedRack, *g.FixedRow, *g.FixedRack, *g.FixedRow), g.Quantity))
		}
		var m cm.CmdbModelRevision
		if g.ModelRevisionId != nil {
			m = models[*g.ModelRevisionId]
			var modeIssues []c.KickoffPlanningIssue
			m, modeIssues = planningModel(g, m)
			baseIssues = append(baseIssues, modeIssues...)
		}
		if m.ModelRevisionId == uuid.Nil {
			baseIssues = append(baseIssues, issue("model", "MODEL_REQUIRED", g.GroupKey, "请选择已发布型号配置；已知设备仍可形成资产候选 / Select an exact published configuration", g.Quantity))
		}
		role := value(g.Role)
		if g.AssetType != "switch" {
			role = hostPlanningRole(g)
		}
		height := value(m.Specification.UHeight)
		face := string(value(g.MountingFace))
		if face == "" {
			face = "both"
		}
		power, powerBasis := planningPower(m, policy)
		var assembly *skill.AssemblyElevationExample
		if r := reqs[networkRequirementKey{value(g.NetworkGroup), "compute"}]; g.AssetType == "rack_scale_system" && r.ConfirmedDesign != nil {
			assembly = skill.ReferenceAssemblyElevation(value(r.ComputeReference), m.VariantId)
			if assembly != nil && !compatibleAssemblyElevation(m, assembly) {
				assembly = nil
			}
		}
		for n := 0; n < g.Quantity; n++ {
			individual := g
			if n < len(value(g.FixedUPositions)) {
				individual.FixedUStart = ptr((*g.FixedUPositions)[n])
			} else if g.FixedUStart != nil {
				start := *g.FixedUStart + float32(n)*height
				individual.FixedUStart = &start
			}
			devices = append(devices, device{assemblyElevation: assembly, key: fmt.Sprintf("%s-%05d", g.GroupKey, n+1), group: g.GroupKey, kind: g.AssetType, role: role, face: face, model: m, height: height, power: power, powerBasis: powerBasis, groupInput: individual})
		}
	}
	var assemblyIssues []c.KickoffPlanningIssue
	devices, assemblyIssues = expandAssemblyDevices(devices, models)
	baseIssues = append(baseIssues, assemblyIssues...)
	return devices, baseIssues
}

func Compute(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision, cables []cm.CmdbModelRevision, kinds ModelKinds) Result {
	out, _ := ComputeWithProgress(in, proposal, models, cables, kinds, nil)
	return out
}

// Progress is generation-scoped; no per-device callbacks, UI polling or global state.
func ComputeWithProgress(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision, cables []cm.CmdbModelRevision, kinds ModelKinds, progress func(string) error, reference ...map[string]c.KickoffComputeReferenceSizing) (Result, error) {
	var refs map[string]c.KickoffComputeReferenceSizing
	if len(reference) > 0 {
		refs = reference[0]
	}
	return ComputeConfirmed(in, proposal, models, cables, kinds, progress, refs, nil)
}
func ComputeConfirmed(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision, cables []cm.CmdbModelRevision, kinds ModelKinds, progress func(string) error, reference map[string]c.KickoffComputeReferenceSizing, fabrics map[string]*ConfirmedFabric, nodePlans ...map[string]c.KickoffHgxNcpSizing) (Result, error) {
	start := time.Now()
	var memoryBefore runtime.MemStats
	runtime.ReadMemStats(&memoryBefore)
	out := Result{Records: map[string][]c.KickoffPlanningRecord{}, SpineRequired: map[string]map[string]bool{}, Metrics: map[string]float32{}}
	in = ResolveAccessArchitecture(in, models)
	proposal = ApplyNetworkIntent(in, proposal)
	in.SiteConstraints = officialAccessGroups(in, proposal, models)
	policy := Policy(in)
	notify := func(stage string) error {
		if progress != nil {
			return progress(stage)
		}
		return nil
	}
	validationStart := time.Now()
	baseIssues := ValidateResources(in, models)
	out.Metrics["validation_ms"] = float32(time.Since(validationStart).Microseconds()) / 1000
	ds, deviceIssues := planningDevices(in, models, policy)
	baseIssues = append(baseIssues, deviceIssues...)
	schedule, err := scheduleOpticalCompute(ds, in.SiteConstraints)
	if err != nil {
		return out, err
	}
	for _, plans := range nodePlans {
		if err := compileNodeFabrics(ds, plans, &schedule); err != nil {
			return out, err
		}
	}
	if len(reference) > 0 {
		baseIssues = append(baseIssues, compileRubinWiring(ds, reference, &schedule)...)
		reqs := networkRequirements(in.SiteConstraints)
		for i := range ds {
			d := &ds[i]
			group := value(d.groupInput.NetworkGroup)
			ref, ok := reference[group]
			req := reqs[networkRequirementKey{group, "compute"}]
			if ok && computeSwitchGroup(d.groupInput) && d.parent == "" {
				d.elevation = skill.ReferenceRackElevation(value(req.ComputeReference), ref.Implementation)
			}
		}
	}
	if err := appendConfirmedWiring(ds, fabrics, &schedule); err != nil {
		return out, err
	}
	// 初始配对用于估算组间邻近性；最终端接按同一套方案的实际落位确定。
	draftPlanes := map[string]computePlaneMask{}
	demandPairs, _ := networkWithSite(slices.Clone(ds), proposal, in.SiteConstraints, placementRouting{opticalSchedule: &schedule, recordSwitchPlane: func(key string, plane computePlaneMask) {
		draftPlanes[key] = plane
	}})
	// 已确认的编号平面绕过旧双平面配线器，直接从其端接读取交换机归属。
	reqs := networkRequirements(in.SiteConstraints)
	switchIDs := map[string]bool{}
	for _, d := range ds {
		if d.kind == "switch" {
			switchIDs[d.key] = true
		}
	}
	for _, link := range schedule.links {
		if link.plane != "compute" || !value(reqs[networkRequirementKey{link.group, "compute"}].IndependentFailureDomains) {
			continue
		}
		n, err := strconv.Atoi(link.planningPlane)
		if err != nil || n < 1 || n > 8 {
			continue
		}
		for _, key := range []string{link.a, link.b} {
			if switchIDs[key] {
				draftPlanes[key] |= 1 << (n - 1)
			}
		}
	}
	// 单台多平面机箱不能靠移动机柜消除共享故障点，留给最终的独立性核算。
	for key, mask := range draftPlanes {
		if mask.multiple() {
			delete(draftPlanes, key)
		}
	}
	cableIndex := makeCableIndex(cables, kinds)
	rs, rackIssues := makeRacks(in, models, policy)
	issues := append(baseIssues, rackIssues...)
	issues = append(issues, reserveAssemblies(ds, rs, policy)...)
	refreshAssemblyGeometry(in, rs, models)
	if err := notify("placement/" + engineeringSolutionKey); err != nil {
		return out, err
	}
	placeStart := time.Now()
	allocate(ds, rs, demandPairs, policy, in, draftPlanes)
	rs = repairPlacement(ds, rs, in, models, policy)
	out.Metrics["allocation_ms"] = float32(time.Since(placeStart).Microseconds()) / 1000
	variant := in
	routing := routingForPlacement(rs, variant, policy)
	routing.opticalSchedule = &schedule
	reservations := map[string][]sitePortReservation{}
	pairs, networkIssues, spineRequired := networkWithSiteReservations(ds, proposal, variant.SiteConstraints, reservations, routing)
	if improve(ds, variant, models, pairs, policy) {
		rs, _ = rebuildRacks(ds, variant, models, policy)
		routing = routingForPlacement(rs, variant, policy)
		routing.opticalSchedule = &schedule
		clear(reservations)
		pairs, networkIssues, spineRequired = networkWithSiteReservations(ds, proposal, variant.SiteConstraints, reservations, routing)
	}
	groupConvergedFanouts(pairs, ds, fabrics, cableIndex, variant)
	out.SpineRequired[engineeringSolutionKey] = spineRequired
	issues = append(issues, networkIssues...)
	var opticalIssues []c.KickoffPlanningIssue
	variant, ds, opticalIssues = planB300OpticalRoutes(variant, ds, rs, pairs, models, cableIndex, policy)
	issues = append(issues, opticalIssues...)
	numberedPlanes := map[string]int{}
	for group, sizing := range reference {
		numberedPlanes[group] = sizing.Planes
	}
	for _, plans := range nodePlans {
		for group, sizing := range plans {
			numberedPlanes[group] = sizing.Planes
		}
	}
	issues = append(issues, computeRequirementIssues(variant, ds, pairs, proposal.PatternIds, numberedPlanes)...)
	issues = append(issues, densityRequirementIssues(in, ds)...)
	issues = append(issues, siteFacilityIssues(in, ds)...)
	assignments := computeUnitAssignments(ds, proposal, variant.SiteConstraints)
	issues = append(issues, architectureScaleFindings(assignments, ds)...)
	issues = append(issues, computeNodeBandwidthFindings(proposal, ds, pairs, true, variant.SiteConstraints)...)
	units, unitIssues := computeUnitAssessment(variant, ds, pairs, assignments, proposal.PatternIds...)
	solution := c.KickoffPlanningSolution{SolutionKey: engineeringSolutionKey, Title: "Engineering plan", Issues: append(issues, unitIssues...), Racks: []c.KickoffPlanningMetric{}, Objective: []float32{}, AlgorithmVersion: Version}
	if variant.SiteConstraints != nil {
		solution.EffectiveNetworkRequirements = variant.SiteConstraints.NetworkRequirements
		solution.EffectiveStorageRequirements = variant.SiteConstraints.StorageGroups
	}
	solution.PowerEstimates = planningPowerEstimates(in, models, policy)
	solution.ComputeAccessReview = computeAccessReview(assignments, ds, pairs, variant.SiteConstraints)
	if len(units) > 0 {
		solution.ComputeUnits = &units
	}
	records := placementRecords(&solution, ds, rs, policy, variant.SiteConstraints)
	if finding := rackExpansionFinding(ds, rs, in, models, policy); finding != nil {
		solution.Issues = append(solution.Issues, *finding)
	}
	records = recordComputeMembership(records, assignments, variant.SiteConstraints)
	records = appendSiteReservations(records, reservations)
	if err := notify("cables/" + engineeringSolutionKey); err != nil {
		return out, err
	}
	cableStart := time.Now()
	physical, err := routeOpticalShuffle(variant, ds, pairs, cableIndex)
	if err != nil {
		return out, err
	}
	connections, bom, cross, procurement, slack, extraIssues := planCables(ds, rs, physical, cables, variant, policy, kinds, cableIndex)
	retainOpticSelections(records, connections)
	records = append(records, connections...)
	if rows := assemblyWiringLines(variant.DeviceGroups, models); len(rows) > 0 {
		solution.AssemblyWiring = &rows
		records = append(records, includedRackMaterials(rows)...)
	}
	records = append(records, bom...)
	solution.ConnectionCount = len(physical)
	for _, link := range physical {
		if link.referenceOnly {
			solution.ConnectionCount--
		}
	}
	if count := len(physical) - solution.ConnectionCount; count > 0 {
		solution.ReferenceConnectionCount = &count
	}
	setCableSummary(&solution, bom, cross, procurement, slack)
	solution.Issues = append(solution.Issues, extraIssues...)
	solution.Issues = append(solution.Issues, sitePathIssues(variant, ds, physical, connections, cables)...)
	out.Metrics["cable_ms"] += float32(time.Since(cableStart).Microseconds()) / 1000
	solution.Issues = groupIssues(solution.Issues)
	summarizeCoverage(&solution, records, rs, policy)
	for n, i := range solution.Issues {
		records = append(records, c.KickoffPlanningRecord{RecordKey: fmt.Sprintf("90-issue:%05d", n), Kind: "issue", Label: i.Subject, Status: string(i.Severity), Message: ptr(i.Code + ": " + i.Message), Quantity: ptr(i.Count)})
	}
	sort.Slice(records, func(i, j int) bool { return records[i].RecordKey < records[j].RecordKey })
	out.Records[engineeringSolutionKey] = records
	out.Solutions = append(out.Solutions, solution)
	out.Metrics["connections"] += float32(solution.ConnectionCount)
	out.Metrics["total_ms"] = float32(time.Since(start).Microseconds()) / 1000
	var memoryAfter runtime.MemStats
	runtime.ReadMemStats(&memoryAfter)
	out.Metrics["process_allocated_bytes_delta"] = float32(memoryAfter.TotalAlloc - memoryBefore.TotalAlloc)
	out.Metrics["process_heap_bytes"] = float32(memoryAfter.HeapAlloc)
	out.Metrics["devices"] = float32(len(ds))
	return out, nil
}
func makeRacks(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, p c.KickoffPlanningPolicy) ([]*rack, []c.KickoffPlanningIssue) {
	out := []*rack{}
	rooms, issues := roomGeometry(in, models)
	for _, r := range in.Resources {
		maxU := float32(0)
		if r.ModelRevisionId != nil {
			m := models[*r.ModelRevisionId]
			if m.Specification.Infrastructure != nil {
				maxU = float32(value(m.Specification.Infrastructure.RackHeightU))
			}
		}
		geometryHeight := maxU
		if maxU == 0 {
			for _, v := range r.AvailableU {
				maxU = max(maxU, v.Start+v.Height-1)
			}
		}
		m := models[value(r.ModelRevisionId)]
		slots := int((maxU + 1) * 2)
		rr := &rack{input: r, heightU: geometryHeight, depthM: value(m.Specification.DepthMm) / 1000, widthM: value(m.Specification.WidthMm) / 1000,
			front: make([]bool, slots), rear: make([]bool, slots), frontDepth: make([]float32, slots), rearDepth: make([]float32, slots),
			feedLimits: map[string]float32{}, failoverLimits: map[string]float32{}, feedLoads: map[string]float32{}, failoverLoads: map[string]float32{}, outletLimits: map[string]int{}, outletsUsed: map[string]int{}}
		if geometry, ok := rooms[r.ResourceKey]; ok {
			rr.room = &geometry
			if geometry.layout.Drawing != nil && geometry.drawing.DepthM != nil && geometry.drawing.WidthM != nil {
				rr.depthM, rr.widthM = *geometry.drawing.DepthM, *geometry.drawing.WidthM
			}
		}
		for _, v := range r.AvailableU {
			for n := int(v.Start * 2); n < int((v.Start+v.Height)*2) && n < len(rr.front); n++ {
				if n >= 2 {
					rr.front[n] = true
					rr.rear[n] = true
				}
			}
		}
		used := append(append([]c.KickoffPlanningInterval{}, value(r.OccupiedU)...), value(r.ReservedU)...)
		if p.ReserveU > 0 {
			used = append(used, c.KickoffPlanningInterval{Start: max(1, maxU-p.ReserveU+1), Height: p.ReserveU})
		}
		for _, v := range used {
			for n := int(v.Start * 2); n < int((v.Start+v.Height)*2) && n < len(rr.front); n++ {
				if n < 0 {
					continue
				}
				if value(v.Face) != "rear" {
					rr.front[n] = false
				}
				if value(v.Face) != "front" {
					rr.rear[n] = false
				}
			}
		}
		existingTotal := float32(0)
		feeds := value(r.Feeds)
		independent := len(feeds) == 2 && (value(feeds[0].FailureDomain) == "" || value(feeds[0].FailureDomain) != value(feeds[1].FailureDomain))
		for _, f := range feeds {
			existingTotal += value(f.ExistingLoadW)
			if f.ExistingLoadW == nil || f.ReservedW == nil {
				rr.feedBaselineUnknown = true
			}
		}
		for _, f := range feeds {
			remaining := f.CapacityW - value(f.ExistingLoadW) - value(f.ReservedW)
			rr.feedLimits[f.FeedKey] = max(0, remaining)
			if p.RequireNMinusOne && independent {
				rr.failoverLimits[f.FeedKey] = max(0, f.CapacityW-existingTotal-value(f.ReservedW))
			}
		}
		outletsUnknown := map[string]bool{}
		for _, pdu := range value(r.Pdus) {
			if pdu.AvailableOutlets != nil {
				rr.outletLimits[pdu.FeedKey] += *pdu.AvailableOutlets
			} else {
				outletsUnknown[pdu.FeedKey] = true
			}
		}
		for feed := range outletsUnknown {
			delete(rr.outletLimits, feed)
		}

		out = append(out, rr)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].input.ResourceKey < out[j].input.ResourceKey })
	bindSitePower(in.SiteConstraints, out, p.RequireNMinusOne)
	return out, issues
}
func (d device) suggestedSlot(r *rack, u float32) bool {
	e := d.elevation
	return e == nil || d.groupInput.FixedUStart != nil || (r != nil && r.heightU == float32(e.RackU) && d.height == float32(e.DeviceU) && u == float32(int(u)) && slices.Contains(e.Starts, int(u)))
}

func bestSlot(r *rack, d device) (float32, int) {
	height := int(d.height * 2)
	if height <= 0 {
		return 0, 0
	}
	best, waste := 0, math.MaxInt
	depth := value(d.model.Specification.DepthMm) / 1000
	free := func(n int) bool {
		if (d.face != "rear" && !r.front[n]) || (d.face != "front" && !r.rear[n]) {
			return false
		}
		if depth <= 0 || r.depthM <= 0 {
			return true
		}
		if d.face == "front" && !r.rear[n] && r.rearDepth[n] > 0 {
			return depth+r.rearDepth[n] <= r.depthM
		}
		if d.face == "rear" && !r.front[n] && r.frontDepth[n] > 0 {
			return depth+r.frontDepth[n] <= r.depthM
		}
		return true
	}
	// 示例仅在匹配柜高、机型和设备高度时参与择位。固定U和项目容量始终优先。
	if e := d.elevation; e != nil && d.groupInput.FixedUStart == nil && r.heightU == float32(e.RackU) && d.height == float32(e.DeviceU) {
		for _, u := range e.Starts {
			start := u * 2
			if start < 2 || start+height > len(r.front) {
				continue
			}
			fits := true
			for j := start; j < start+height; j++ {
				if !free(j) {
					fits = false
					break
				}
			}
			if fits {
				return float32(u), 0
			}
		}
	}
	for start := 2; start < len(r.front); {
		if !free(start) {
			start++
			continue
		}
		end := start
		for end < len(r.front) && free(end) {
			end++
		}
		candidate := start
		if d.groupInput.FixedUStart != nil {
			candidate = int(*d.groupInput.FixedUStart * 2)
		}
		if candidate >= start && candidate+height <= end && end-start-height < waste {
			best = candidate
			waste = end - start - height
		}
		start = end
	}
	return float32(best) / 2, waste
}

func rackHasGroupCapacity(r *rack, d device) bool {
	limit := value(d.groupInput.MaxDevicesPerRack)
	return limit <= 0 || r.devicesByGroup[d.group] < limit
}

func feasible(r *rack, d device, p c.KickoffPlanningPolicy) (float32, int) {
	if r.assemblyReserved {
		return 0, 0
	}
	if !rackAllowed(d.groupInput, r.input) || !rackHasGroupCapacity(r, d) {
		return 0, 0
	}
	if r.conflictsWithSwitchPlane(d) {
		return 0, 0
	}
	if r.depthM > 0 && value(d.model.Specification.DepthMm) > 1000*r.depthM {
		return 0, 0
	}
	if r.input.AllowHighPower != nil && !*r.input.AllowHighPower && d.power != nil && *d.power > 5000 {
		return 0, 0
	}
	if !r.powerFits(d, p) {
		return 0, 0
	}
	return bestSlot(r, d)
}

func (r *rack) conflictsWithSwitchPlane(d device) bool {
	return d.switchPlane != 0 && (r.computeSwitchPlanes | d.switchPlane).multiple()
}

func occupy(r *rack, d device) {
	depth := value(d.model.Specification.DepthMm) / 1000
	for n := int(d.start * 2); n < int((d.start+d.height)*2); n++ {
		if d.face != "rear" {
			r.front[n] = false
			r.frontDepth[n] = depth
		}
		if d.face != "front" {
			r.rear[n] = false
			r.rearDepth[n] = depth
		}
	}
	r.used += d.height
	r.devices++
	r.computeSwitchPlanes |= d.switchPlane
	if value(d.groupInput.MaxDevicesPerRack) > 0 {
		if r.devicesByGroup == nil {
			r.devicesByGroup = map[string]int{}
		}
		r.devicesByGroup[d.group]++
	}
	r.addDevicePower(d)
}
func allocate(ds []device, rs []*rack, pairs []pair, p c.KickoffPlanningPolicy, in c.KickoffInteractiveInput, switchPlanes map[string]computePlaneMask) {
	rank := func(d device) int {
		if value(d.groupInput.FixedRack) != "" || d.groupInput.FixedUStart != nil {
			return 0
		}
		if d.kind == "switch" {
			if networkRole(d.role) == "spine" {
				return 2
			}
			return 1
		}
		return 3
	}
	order := make([]int, len(ds))
	for n := range order {
		order[n] = n
		ds[n].switchPlane = switchPlanes[ds[n].key]
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := ds[order[i]], ds[order[j]]
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		if a.group != b.group {
			if value(a.power) != value(b.power) {
				return value(a.power) > value(b.power)
			}
			return a.group < b.group
		}
		if a.height != b.height {
			return a.height > b.height
		}
		return a.key < b.key
	})
	peers := map[string][]string{}
	for _, e := range pairs {
		peers[e.a] = append(peers[e.a], e.b)
		peers[e.b] = append(peers[e.b], e.a)
	}
	projected := projectEndpoints(ds, rs, order, p)
	rackByKey := make(map[string]*rack, len(rs))
	for _, r := range rs {
		rackByKey[r.input.ResourceKey] = r
	}
	assigned := map[string]*rack{}
	assignedDevices := map[string]device{}
	for _, d := range ds {
		if r := rackByKey[d.rack]; r != nil {
			assigned[d.key], assignedDevices[d.key] = r, d
		}
	}
	graph := mediumGraph(in, preferredMedium(in))
	domainPlanes := map[string]computePlaneMask{}
	// 同一项目的显式路径和布局用于初始落位，后续局部优化复用相同口径。
	pathCache := map[string]map[string]float32{}
	groups := map[string]*rack{}
	separate := map[string]map[string]bool{}
	for oi := 0; oi < len(order); oi++ {
		n := order[oi]
		d := &ds[n]
		if d.kind == "rack_scale_system" || d.parent != "" {
			continue
		}
		var chosen *rack
		var start float32
		var score []float32
		for _, r := range rs {
			if r.assemblyReserved {
				continue
			}
			if value(d.groupInput.SameRack) && groups[d.group] != nil && groups[d.group] != r {
				continue
			}
			if value(d.groupInput.SeparateRacks) && separate[d.group][r.input.ResourceKey] {
				continue
			}
			pos, waste := feasible(r, *d, p)
			if pos == 0 {
				continue
			}
			// A same-rack group is admitted only when the complete remaining group fits.
			if value(d.groupInput.SameRack) && groups[d.group] == nil {
				copyRack := r.copyOccupancy()
				copyRack.sharedPower = nil
				for _, budget := range r.sharedPower {
					copy := *budget
					copyRack.sharedPower = append(copyRack.sharedPower, &copy)
				}
				can := true
				for _, member := range ds {
					if member.group != d.group || member.rack != "" {
						continue
					}
					a, _ := feasible(copyRack, member, p)
					if a == 0 {
						can = false
						break
					}
					member.start = a
					occupy(copyRack, member)
				}
				if !can {
					continue
				}
			}
			var networkCost, unknownRoutes float32
			for _, peer := range peers[d.key] {
				other := assignedDevices[peer]
				otherRack := assigned[peer]
				if otherRack == nil {
					if candidate, ok := projected[peer]; ok {
						other = candidate
						otherRack = rackByKey[other.rack]
					}
				}
				if otherRack == nil || otherRack == r {
					continue
				}
				candidate := *d
				candidate.start = pos
				if _, hi, basis := cableRouteRange(candidate, other, r, otherRack, graph, pathCache, p); basis != "unknown" {
					networkCost += hi
				} else {
					unknownRoutes++
				}
			}

			load := r.power
			if d.power != nil {
				load += *d.power
			}
			balance := load
			if limit := planningPowerLimit(r.input, p); limit != nil && *limit > 0 {
				balance = load / *limit
			}
			samplePenalty := float32(0)
			if !d.suggestedSlot(r, pos) {
				samplePenalty = 1
			}
			candidate := []float32{unknownRoutes, samplePenalty, networkCost, float32(waste), r.used, balance}
			if plane := switchPlanes[d.key]; plane != 0 {
				domain := rackFailureDomain(r.input)
				conflict := float32(0)
				if domain == "" || (domainPlanes[domain] | plane).multiple() {
					conflict = 1
				}
				candidate = append([]float32{conflict}, candidate...)
			}
			if chosen == nil || lexLess(candidate, score) {
				chosen = r
				start = pos
				score = candidate
			}
		}
		if chosen != nil {
			d.rack = chosen.input.ResourceKey
			d.start = start
			if plane := switchPlanes[d.key]; plane != 0 {
				domain := rackFailureDomain(chosen.input)
				if domain != "" {
					domainPlanes[domain] |= plane
				}
			}
			occupy(chosen, *d)
			assigned[d.key] = chosen
			assignedDevices[d.key] = *d
			groups[d.group] = chosen
			if separate[d.group] == nil {
				separate[d.group] = map[string]bool{}
			}
			separate[d.group][d.rack] = true
		} // 对同组同型设备按当前柜剩余连续空间/功率批量填充；要求分柜时逐台评分。
		if chosen != nil && d.kind != "switch" && !value(d.groupInput.SeparateRacks) {
			for oi+1 < len(order) {
				next := &ds[order[oi+1]]
				if next.group != d.group || next.height != d.height || next.face != d.face || next.model.ModelRevisionId != d.model.ModelRevisionId {
					break
				}
				pos, _ := feasible(chosen, *next, p)
				if pos == 0 {
					break
				}
				next.rack, next.start = chosen.input.ResourceKey, pos
				occupy(chosen, *next)
				assigned[next.key], assignedDevices[next.key] = chosen, *next
				oi++
			}
		}

	}
}
func lexLess(a, b []float32) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

type pathEdge struct {
	to     string
	length float32
	media  []string
}
type nodeDist struct {
	node     string
	distance float32
}
type priority []nodeDist

func (p priority) Len() int { return len(p) }
func (p priority) Less(i, j int) bool {
	if p[i].distance == p[j].distance {
		return p[i].node < p[j].node
	}
	return p[i].distance < p[j].distance
}
func (p priority) Swap(i, j int)       { p[i], p[j] = p[j], p[i] }
func (p *priority) Push(x interface{}) { *p = append(*p, x.(nodeDist)) }
func (p *priority) Pop() interface{}   { v := *p; n := len(v) - 1; x := v[n]; *p = v[:n]; return x }
func distances(graph map[string][]pathEdge, source, medium string) map[string]float32 {
	dist := map[string]float32{source: 0}
	q := &priority{{source, 0}}
	heap.Init(q)
	for q.Len() > 0 {
		n := heap.Pop(q).(nodeDist)
		if n.distance != dist[n.node] {
			continue
		}
		for _, e := range graph[n.node] {
			if len(e.media) > 0 {
				allowed := false
				for _, m := range e.media {
					if m == medium {
						allowed = true
					}
				}
				if !allowed {
					continue
				}
			}
			v, ok := dist[e.to]
			if !ok || n.distance+e.length < v {
				dist[e.to] = n.distance + e.length
				heap.Push(q, nodeDist{e.to, n.distance + e.length})
			}
		}
	}
	return dist
}
func planCables(ds []device, rs []*rack, pairs []pair, catalog []cm.CmdbModelRevision, in c.KickoffInteractiveInput, p c.KickoffPlanningPolicy, kinds ModelKinds, prepared ...*cableIndex) ([]c.KickoffPlanningRecord, []c.KickoffPlanningRecord, int, *float32, *float32, []c.KickoffPlanningIssue) {
	storageModes := siteStorageModes(in.SiteConstraints)
	storageRoce := map[string]bool{}
	if in.SiteConstraints != nil {
		for _, g := range value(in.SiteConstraints.StorageGroups) {
			storageRoce[g.NetworkGroup] = g.Intent != nil && g.Intent.Transport == "roce"
		}
	}
	requirements := networkRequirements(in.SiteConstraints)
	var index *cableIndex
	if len(prepared) > 0 {
		index = prepared[0]
	} else {
		index = makeCableIndex(catalog, kinds)
	}
	materialRules := newMaterialPolicy(in, index)
	labelFor := func(id uuid.UUID) string {
		return cableRevisionLabel(index.models[id])
	}
	opticRows := map[uuid.UUID]*opticBOM{}
	opticSeen := map[string]uuid.UUID{}
	byDevice := map[string]device{}
	byRack := map[string]*rack{}
	for _, d := range ds {
		byDevice[d.key] = d
	}
	for _, r := range rs {
		byRack[r.input.ResourceKey] = r
	}
	graph := mediumGraph(in, preferredMedium(in))
	cache := map[string]map[string]float32{}
	mediumGraphs := map[string]map[string][]pathEdge{}
	mediumCaches := map[string]map[string]map[string]float32{}
	hasMediaRestrictions := false
	for _, e := range value(in.PathSegments) {
		if len(value(e.Media)) > 0 {
			hasMediaRestrictions = true
			break
		}
	}
	out, bom := []c.KickoffPlanningRecord{}, []c.KickoffPlanningRecord{}
	issues := []c.KickoffPlanningIssue{}
	pending := map[string]*c.KickoffPlanningRecord{}
	cableGaps := map[string]c.KickoffPlanningIssue{}
	selectedChoices := map[string]uuid.UUID{}
	for _, choice := range value(in.CableChoices) {
		selectedChoices[choice.CompatibilityKey] = choice.ModelRevisionId
	}
	method := string(value(in.CablingMethod))
	counts := map[uuid.UUID]int{}
	lengths := map[uuid.UUID]float32{}
	cross, missing, unknown := 0, 0, 0
	sum, waste := float32(0), float32(0)
	passiveAssemblies := map[string]bool{}
	portRecords := map[string]bool{}
	for _, e := range pairs {
		a, b := byDevice[e.a], byDevice[e.b]
		application := linkApplication(e, a, b)
		ar, br := byRack[a.rack], byRack[b.rack]
		key := plannedConnectionKey(e)
		label := e.a + "/" + e.pa + " ↔ " + e.b + "/" + e.pb
		record := c.KickoffPlanningRecord{RecordKey: "40-" + key, Kind: "connection", Label: label, EndpointA: ptr(e.a + "/" + e.pa), EndpointB: ptr(e.b + "/" + e.pb), Plane: ptr(e.plane), Technology: ptr(e.technology), Status: "planned"}
		record.MaterialUses = ptr([]c.KickoffPlannedMaterialUse{plannedMaterialUse(e, a, b)})
		if e.referenceOnly {
			record.Status = "optical_path_required"
			record.GroupKey = ptr(e.group)
			record.TargetSpeedBps = ptr(int64(pairRate(e)))
			record.ConnectorA, record.ConnectorB = e.ap.Connector, e.bp.Connector
			record.ReferenceCircuit = &c.KickoffReferenceCircuit{
				DeviceA: e.a, DeviceB: e.b, DeviceKeyA: e.a, DeviceKeyB: e.b, PortPathA: e.ap.TemplatePath, PortPathB: e.bp.TemplatePath,
				LogicalPlane: e.planningPlane, Rail: e.rail, ScalableUnit: ptr(e.planningUnit),
			}
			if e.nodeFabric {
				ref := record.ReferenceCircuit
				req := requirements[networkRequirementKey{e.group, "compute"}]
				ref.ArchitectureId = req.ComputeArchitectureId
				if req.ConfirmedDesign != nil {
					ref.DesignDigest = &req.ConfirmedDesign.DesignDigest
				}
				ref.ModelRevisionA = &a.model.ModelRevisionId
				ref.ModelRevisionB = &b.model.ModelRevisionId
				path := c.KickoffReferenceCircuitOpticalPath("direct")
				if e.shuffle {
					path = "shuffle"
				}
				ref.OpticalPath = &path
				if rail, err := strconv.Atoi(e.rail); err == nil {
					ref.GpuIndex = &rail
					ref.NicIndex = &rail
				}
				if e.railGroup > 0 {
					ref.RailSuGroup = &e.railGroup
				}
			}
			if e.refSocketA != "" && e.refSocketB != "" {
				record.ReferenceCircuit.ConnectorPathA = &e.refSocketA
				record.ReferenceCircuit.ConnectorPathB = &e.refSocketB
			}
			if e.refDirectSpan {
				record.ReferenceCircuit.OpticalSpanKey = ptr(plannedConnectionKey(pair{plane: "reference-optical-span", a: e.a, pa: e.refSocketA, b: e.b, pb: e.refSocketB}))
			}
			lo, hi, basis := cableRouteRange(a, b, ar, br, graph, cache, p)
			if basis != "unknown" {
				record.LengthMinM, record.LengthMaxM = ptr(lo+p.ServiceSlackM), ptr(hi+p.ServiceSlackM)
				record.LengthBasis = &basis
			}
			out = append(out, record)
			continue
		}
		purpose := e.purpose
		intent := string(in.NetworkTechnology)
		if override := requirements[networkRequirementKey{e.group, "compute"}].ComputeTechnology; override != nil {
			intent = string(*override)
		}
		if e.plane == "compute" && purpose == "roce" && intent == "ethernet" {
			purpose = "ethernet"
		}
		if purpose == "" || purpose == "site_handoff" {
			// Dual-Plane is Ethernet at the physical port; its default compute intent is RoCE.
			if intent != "ethernet" && e.plane == "compute" && (e.planningPlane == "A" || e.planningPlane == "B") {
				intent = "roce"
			}
			purpose = interfacePurpose(e.plane, e.technology, intent)
		}
		// Generic planning ports preserve expected capability; no installed FRU/PCI binding.
		sharedStorage := e.plane == "management" && storageModes[e.group] == "converged" &&
			(storageAccessSlot(e.ap) || storageAccessSlot(e.bp))
		interfaceUse := purpose
		if sharedStorage {
			interfaceUse = "storage_inband"
		}
		for _, ep := range []struct {
			d device
			p cm.CmdbPortTemplate
		}{{a, e.ap}, {b, e.bp}} {
			portKey := ep.d.key + "/" + ep.p.Name
			if portRecords[portKey] {
				continue
			}
			portRecords[portKey] = true
			out = append(out, c.KickoffPlanningRecord{RecordKey: "30-port:" + portKey, Kind: "port", Label: portKey, Status: "planned_port", Plane: ptr(e.plane), Item: portItem("port:"+portKey, ep.d.key, e.technology, e.plane, ep.p)})
			if e.passive == nil || ep.d.kind != "patch_panel" {
				logical := plannedInterface("interface:"+portKey, ep.d.key, e.technology, interfaceUse, ep.p)
				out = append(out, c.KickoffPlanningRecord{RecordKey: "31-interface:" + portKey, Kind: "interface", Label: ep.d.key + "/" + value(logical.Attributes.InterfaceName), Status: "planned", Plane: ptr(e.plane), Item: logical})
			}
		}
		engineering := map[string]string{"network.technology": e.technology, "network.purpose": purpose, "network.planning_usage": interfaceUse, "network.group": e.group, "network.planning_family": e.plane, "network.planning_source": "interactive"}
		if e.nodeFabric {
			req := requirements[networkRequirementKey{e.group, "compute"}]
			engineering["network.planning_architecture_id"] = value(req.ComputeArchitectureId)
			if req.ConfirmedDesign != nil {
				engineering["network.planning_design_digest"] = req.ConfirmedDesign.DesignDigest
			}
			if e.rail != "" {
				engineering["network.planning_gpu_index"] = e.rail
				engineering["network.planning_nic_index"] = e.rail
			}
			if e.railGroup > 0 {
				engineering["network.planning_rail_group"] = strconv.Itoa(e.railGroup)
			}
		}
		if purpose == "roce" || (e.plane == "storage" || sharedStorage) && storageRoce[e.group] {
			engineering["network.planning_roce_version"] = "2"
		}
		if e.plane == "storage_backend" {
			engineering["network.planning_family"] = "storage"
			engineering["network.planning_plane"] = "storage_backend"
		}
		for _, end := range []struct {
			device device
			port   cm.CmdbPortTemplate
		}{{a, e.ap}, {b, e.bp}} {
			if count := storageBondMember(end.device, end.port, storageModes[e.group], e.plane, e.technology); count > 0 {
				engineering["network.planning_bond_owner"] = end.device.key
				engineering["network.planning_bond_count"] = strconv.Itoa(count)
			}
		}
		if e.purpose == "site_handoff" {
			engineering["network.site_handoff"] = "true"
		}
		if sharedStorage {
			engineering["network.storage_on_inband"] = "true"
		}
		if e.service != "" {
			engineering["network.planning_service"] = e.service
		}
		if len(e.accesses) > 0 {
			names := make([]string, len(e.accesses))
			for i, service := range e.accesses {
				names[i] = string(service)
			}
			engineering["network.planning_accesses"] = strings.Join(names, ",")
		}
		if e.planningPlane != "" {
			engineering["network.planning_plane"] = e.planningPlane
		}
		if e.rail != "" {
			engineering["network.planning_rail"] = e.rail
		}
		if e.planningUnit != "" {
			engineering["network.planning_unit"] = e.planningUnit
		}
		if e.accessGroup != "" {
			engineering["network.compute_access_group"] = e.accessGroup
		}
		if e.plane == "compute" {
			if e.planningPlane == "" {
				engineering["network.planning_plane"] = "compute"
			}
			if affinity := affinityJSON(a, e.ap); affinity != "" {
				engineering["network.planning_endpoint_a_affinity"] = affinity
			}
			if pod := value(requirements[networkRequirementKey{e.group, "compute"}].ComputePod); pod != "" {
				engineering["network.compute_pod"] = pod
			}
		}
		if rate := pairRate(e); rate > 0 {
			engineering["network.planning_line_rate_bps"] = strconv.Itoa(rate)
		}
		record.Item = connectionItem(key, e, engineering)
		e = cableLinkProfile(e)
		pins := index.pins(in, e, a, b)
		minL, maxL, basis := cableRouteRange(a, b, ar, br, graph, cache, p)
		if ar != nil && br != nil && (value(ar.input.Site) != value(br.input.Site) || value(ar.input.Room) != value(br.input.Room) || value(ar.input.Row) != value(br.input.Row)) {
			cross++
		}
		if basis != "unknown" {
			minL += p.ServiceSlackM
			maxL += p.ServiceSlackM
			record.LengthMinM = &minL
			record.LengthMaxM = &maxL
			record.LengthBasis = &basis
		}
		if span := e.passive; span != nil {
			id, length := span.model.ModelRevisionId, number(Ext(span.model), "length_m")
			record.ConnectorA, record.ConnectorB = &span.connectors[0], &span.connectors[1]
			record.TargetSpeedBps = ptr(int64(pairRate(e)))
			if hasMediaRestrictions {
				const medium = "fiber"
				if mediumGraphs[medium] == nil {
					mediumGraphs[medium] = mediumGraph(in, medium)
					mediumCaches[medium] = map[string]map[string]float32{}
				}
				minL, maxL, basis = cableRouteRange(a, b, ar, br, mediumGraphs[medium], mediumCaches[medium], p)
				if basis != "unknown" {
					minL += p.ServiceSlackM
					maxL += p.ServiceSlackM
					record.LengthMinM, record.LengthMaxM, record.LengthBasis = &minL, &maxL, &basis
				} else {
					record.LengthMinM, record.LengthMaxM, record.LengthBasis = nil, nil, nil
				}
			}
			scope := span.application
			validMaterial := materialRules.allows("cable", scope, span.model)
			for _, end := range span.optics {
				if end.optic.ModelRevisionId != uuid.Nil && !materialRules.opticAllowed(scope, byDevice[end.device], end.optic) {
					validMaterial = false
				}
			}
			if !validMaterial || basis == "unknown" || maxL > length ||
				!opticalMethodFits(e, span.model, in) {
				missing++
				if basis == "unknown" {
					unknown++
				}
				record.Status = "specification_required"
				record.Message = ptr("核对无源段的布线路径、长度和介质 / Review the declared optical span's route, length and medium")
				if !passiveAssemblies[span.assemblyKey] {
					passiveAssemblies[span.assemblyKey] = true
					issues = append(issues, issue("cable", "OPTICAL_SHUFFLE_SPAN_UNVERIFIED", label, *record.Message, 1))
				}
				out = append(out, record)
				continue
			}
			record.Status = "assembly_sku"
			record.LengthM = &length
			record.CableCandidates = ptr([]c.KickoffPlanningCableCandidate{{ModelRevisionId: id, Label: labelFor(id), NominalLengthM: &length}})
			engineering["expected.cable_assembly.key"] = span.assemblyKey
			engineering["expected.cable_assembly.model_revision_id"] = id.String()
			engineering["expected.cable_assembly.length_mm"] = strconv.Itoa(int(math.Round(float64(length) * 1000)))
			for n, endpoint := range span.optics {
				if endpoint.optic.ModelRevisionId != uuid.Nil {
					side := []string{"a", "b"}[n]
					addOpticBOM(opticRows, opticSeen, opticPhysicalKey(endpoint.device, endpoint.port), endpoint.optic, e.plane, true, catalog)
					engineering["optics."+side+".model_revision_id"] = endpoint.optic.ModelRevisionId.String()
					engineering["optics."+side+".match_status"] = "catalog_sku"
					engineering["optics.match_basis"] = "catalog_specification"
					engineering["optics."+side+".port_name"], _ = modeParent(endpoint.port)
				}
			}
			if span.path.SegmentCount > 1 {
				path, _ := json.Marshal(span.path)
				engineering["expected.cable_assembly.passive_path"] = string(path)
			}
			engineering["expected.cable_assembly.route_source"] = "explicit"
			if !passiveAssemblies[span.assemblyKey] {
				passiveAssemblies[span.assemblyKey] = true
				counts[id]++
				lengths[id] = length
				sum += length
				waste += length - maxL
			}
			out = append(out, record)
			continue
		}
		// 两端型号/父端口分别选模块，目录规格匹配不冒充实际固件认证或现场验收。
		opticalByID := map[uuid.UUID]opticalAssembly{}
		pool := append([]cm.CmdbModelRevision{}, index.direct[connectorKey(value(e.ap.Connector), value(e.bp.Connector))]...)
		management := isManagementPlane(e.plane)
		if (management || (method != "dac" && method != "aoc")) &&
			!index.ambiguousShell(a, e.ap, e) && !index.ambiguousShell(b, e.bp, e) {
			for _, option := range index.optical(e, a, b) {
				if !materialRules.opticAllowed(application, a, option.a) || !materialRules.opticAllowed(application, b, option.b) || !opticalMethodFits(e, option.fiber, in) || !pins.allows(option.a.ModelRevisionId, option.b.ModelRevisionId) {
					continue
				}
				pa, pb := opticPhysicalKey(e.a, e.ap), opticPhysicalKey(e.b, e.bp)
				if (opticSeen[pa] != uuid.Nil && opticSeen[pa] != option.a.ModelRevisionId) || (opticSeen[pb] != uuid.Nil && opticSeen[pb] != option.b.ModelRevisionId) {
					continue
				}
				if _, ok := opticalByID[option.fiber.ModelRevisionId]; ok {
					continue
				}
				opticalByID[option.fiber.ModelRevisionId] = option
				pool = append(pool, option.fiber)
			}
		}
		candidates := []cm.CmdbModelRevision{}
		seenCandidates := map[uuid.UUID]bool{}
		type routeRange struct {
			low, high float32
			basis     string
		}
		mediumRoutes := map[string]routeRange{}
		lengthUnavailable := false
		for _, m := range pool {
			if !materialRules.allows("cable", application, m) || seenCandidates[m.ModelRevisionId] {
				continue
			}
			seenCandidates[m.ModelRevisionId] = true
			x := Ext(m)
			_, optical := opticalByID[m.ModelRevisionId]
			if !optical && (pins != (opticPins{}) || !directCableFits(e, m, in)) {
				continue
			}
			route := routeRange{minL, maxL, basis}
			if medium := cableMedium(str(x, "cable_construction")); hasMediaRestrictions && medium != "" {
				var cached bool
				route, cached = mediumRoutes[medium]
				if !cached {
					if mediumGraphs[medium] == nil {
						mediumGraphs[medium] = mediumGraph(in, medium)
						mediumCaches[medium] = map[string]map[string]float32{}
					}
					lo, hi, rbasis := cableRouteRange(a, b, ar, br, mediumGraphs[medium], mediumCaches[medium], p)
					route = routeRange{lo + p.ServiceSlackM, hi + p.ServiceSlackM, rbasis}
					mediumRoutes[medium] = route
				}
				if route.basis == "unknown" {
					continue
				}
			}
			if route.basis != "unknown" && number(x, "length_m") < route.high {
				lengthUnavailable = true
				continue
			}
			candidates = append(candidates, m)
		}

		qualified := func(m cm.CmdbModelRevision) bool {
			a, ok := opticalByID[m.ModelRevisionId]
			return !ok || a.knownA && a.knownB && a.fiberKnown
		}
		sort.Slice(candidates, func(i, j int) bool {
			if qualified(candidates[i]) != qualified(candidates[j]) {
				return qualified(candidates[i])
			}
			if !management {
				a := preferredCable(candidates[i], in)
				b := preferredCable(candidates[j], in)
				if a != b {
					return a
				}
			}
			a, b := number(Ext(candidates[i]), "length_m"), number(Ext(candidates[j]), "length_m")
			if a != b {
				return a < b
			}
			return candidates[i].ModelRevisionId.String() < candidates[j].ModelRevisionId.String()
		})
		compatibilityKey := fmt.Sprintf("%s|%s|%s|%s|%d", e.plane, e.technology, value(e.ap.Connector), value(e.bp.Connector), commonSpeed(e.ap, e.bp))
		legacyKey := compatibilityKey
		if len(candidates) > 0 {
			hash := sha256.New()
			for _, model := range candidates {
				hash.Write(model.ModelRevisionId[:])
			}
			compatibilityKey = fmt.Sprintf("%s|%x", compatibilityKey, hash.Sum(nil)[:6])
		}
		// Retain the existing candidate-set key so a saved exact SKU survives a default ranking change.
		if !management && PreferSeparateOptics(in) {
			sort.SliceStable(candidates, func(i, j int) bool {
				a, b := candidates[i], candidates[j]
				if qualified(a) != qualified(b) {
					return qualified(a)
				}
				_, aOptical := opticalByID[a.ModelRevisionId]
				_, bOptical := opticalByID[b.ModelRevisionId]
				return aOptical && !bOptical
			})
		}
		record.CompatibilityKey = ptr(compatibilityKey)
		record.ConnectorA = e.ap.Connector
		record.ConnectorB = e.bp.Connector
		record.TargetSpeedBps = ptr(int64(commonSpeed(e.ap, e.bp)))
		options := []c.KickoffPlanningCableCandidate{}
		for _, m := range candidates {
			x := Ext(m)
			option := c.KickoffPlanningCableCandidate{ModelRevisionId: m.ModelRevisionId, Label: labelFor(m.ModelRevisionId), ConnectorA: ptr(str(x, "connector_a")), ConnectorB: ptr(str(x, "connector_b")), Medium: ptr(str(x, "cable_construction"))}
			if n := number(x, "length_m"); n > 0 {
				option.NominalLengthM = ptr(n)
			}
			if n := number(x, "aggregate_speed_bps"); n > 0 {
				option.AggregateSpeedBps = ptr(int64(n))
			}
			options = append(options, option)
		}
		record.CableCandidates = &options
		chosen := -1
		id := selectedChoices[compatibilityKey]
		if id == uuid.Nil {
			id = selectedChoices[legacyKey]
		}
		if id != uuid.Nil {
			for n, m := range candidates {
				if m.ModelRevisionId == id {
					chosen = n
					break
				}
			}
		} else if commonSpeed(e.ap, e.bp) > 0 {
			for i, candidate := range candidates {
				_, hasRoute := mediumRoutes[cableMedium(str(Ext(candidate), "cable_construction"))]
				if basis != "unknown" || hasRoute {
					if chosen < 0 {
						chosen = i
					}
					stock, limited := materialRules.stock["cable"][candidate.ModelRevisionId]
					if !limited || counts[candidate.ModelRevisionId] < stock.Quantity {
						chosen = i
						break
					}
				}
			}
		}
		if chosen >= 0 {
			selected := candidates[chosen]
			if route, ok := mediumRoutes[cableMedium(str(Ext(selected), "cable_construction"))]; ok && route.basis != "unknown" {
				minL, maxL, basis = route.low, route.high, route.basis
				record.LengthMinM, record.LengthMaxM, record.LengthBasis = &minL, &maxL, &basis
			}
			if basis == "unknown" {
				unknown++
			}
			if option, ok := opticalByID[selected.ModelRevisionId]; ok {
				addOpticBOM(opticRows, opticSeen, opticPhysicalKey(e.a, e.ap), option.a, e.plane, option.knownA, catalog)
				addOpticBOM(opticRows, opticSeen, opticPhysicalKey(e.b, e.bp), option.b, e.plane, option.knownB, catalog)
				opticalModuleRefs(engineering, option)
				engineering["optics.a.port_name"], _ = modeParent(e.ap)
				engineering["optics.b.port_name"], _ = modeParent(e.bp)
				record.Status = opticCompatibleStatus(option.knownA && option.knownB && option.fiberKnown)
				record.Message = ptr("按两端设备端口与目录规格匹配；不是实际安装或现场验收 / Catalog and endpoint specification match, not installed or accepted")
			}
			length := number(Ext(selected), "length_m")
			record.ModelRevisionId = &selected.ModelRevisionId
			if _, optical := opticalByID[selected.ModelRevisionId]; !optical {
				record.Status = "catalog_sku"
			}
			record.LengthM = &length
			counts[selected.ModelRevisionId]++
			lengths[selected.ModelRevisionId] = length
			sum += length
			if basis != "unknown" {
				waste += length - maxL
			}
			selectedCableFacts(engineering, selected, labelFor(selected.ModelRevisionId))
			record.Item = connectionItem(key, e, engineering)
		} else {
			missing++
			if basis == "unknown" {
				unknown++
			}
			record.Status = "specification_required"
			if len(candidates) > 0 {
				record.Status = "choose_catalog_sku"
			}
			u := (*record.MaterialUses)[0]
			pendingKey := strings.Join([]string{compatibilityKey, record.Status, u.Application, value(u.Service), u.EndpointARole, u.EndpointBRole}, "|")
			if isPlannedChannel(e.ap) || isPlannedChannel(e.bp) {
				record.Status = "assembly_required"
				out = append(out, record)
				continue
			}
			if len(candidates) == 0 && !lengthUnavailable && basis != "unknown" {
				gapKey := "CABLE_COMPATIBILITY_UNAVAILABLE|" + compatibilityKey
				gap := cableGaps[gapKey]
				if gap.Code == "" {
					gap = issue("cable", "CABLE_COMPATIBILITY_UNAVAILABLE", e.group, "目录未找到符合两端口、速率和介质的组合 / No catalog assembly matches the endpoint modes, rate and medium", 0)
					gap.Severity = "info"
					gap.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &e.group, Plane: &e.plane}
				}
				gap.Count++
				cableGaps[gapKey] = gap
			}
			if len(candidates) == 0 && lengthUnavailable {
				gapKey := "CABLE_CATALOG_LENGTH_UNAVAILABLE|" + compatibilityKey
				gap := cableGaps[gapKey]
				if gap.Code == "" {
					gap = issue("cable", "CABLE_CATALOG_LENGTH_UNAVAILABLE", e.group, "目录中兼容型号的标准长度小于规划走线上限 / Compatible catalog lengths are below the planned route envelope", 0)
					gap.Severity = "info"
					gap.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &e.group, Plane: &e.plane}
				}
				gap.Count++
				cableGaps[gapKey] = gap
			}
			if pending[pendingKey] == nil {
				pending[pendingKey] = &c.KickoffPlanningRecord{RecordKey: "50-requirement:" + pendingKey, MaterialUses: record.MaterialUses, Kind: "bom", Label: value(e.ap.Connector) + " ↔ " + value(e.bp.Connector), Plane: ptr(e.plane), Technology: ptr(e.technology), ConnectorA: e.ap.Connector, ConnectorB: e.bp.Connector, TargetSpeedBps: record.TargetSpeedBps, CompatibilityKey: ptr(compatibilityKey), Quantity: ptr(0), QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisConnectionRequirement), Status: record.Status, CableCandidates: &options, ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("connection_requirement"))}
			}
			*pending[pendingKey].Quantity++
		}
		out = append(out, record)
	}

	for id, count := range counts {
		row := c.KickoffPlanningRecord{RecordKey: "50-bom:" + id.String(), Kind: "bom", Label: labelFor(id), ModelRevisionId: &id, Quantity: &count, LengthM: ptr(lengths[id]), Status: "catalog_sku", QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisCatalogSku), ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("cable"))}
		for _, m := range catalog {
			if m.ModelRevisionId == id {
				x := Ext(m)
				row.ConnectorA = ptr(str(x, "connector_a"))
				row.ConnectorB = ptr(str(x, "connector_b"))
				row.Medium = ptr(str(x, "cable_construction"))
				if rate := int64Number(x, "aggregate_speed_bps"); rate > 0 {
					row.TargetSpeedBps = ptr(rate)
				}
				break
			}
		}
		bom = append(bom, row)
	}
	for _, demand := range pending {
		bom = append(bom, *demand)
	}
	for _, key := range slices.Sorted(maps.Keys(cableGaps)) {
		issues = append(issues, cableGaps[key])
	}
	routeAssembly := func(e pair, medium string) (float32, float32, string) {
		if mediumGraphs[medium] == nil {
			mediumGraphs[medium] = mediumGraph(in, medium)
			mediumCaches[medium] = map[string]map[string]float32{}
		}
		a, b := byDevice[e.a], byDevice[e.b]
		lo, hi, basis := cableRouteRange(a, b, byRack[a.rack], byRack[b.rack], mediumGraphs[medium], mediumCaches[medium], p)
		return lo + p.ServiceSlackM, hi + p.ServiceSlackM, basis
	}
	// An optical lane reserves planning coordinates. Only field links participate
	// in cable selection, per-route gaps, and purchase quantities.
	bom = append(bom, referenceOpticalMaterials(pairs, byDevice, catalog)...)
	fieldPairs := make([]pair, 0, len(pairs))
	for _, link := range pairs {
		if !link.referenceOnly {
			fieldPairs = append(fieldPairs, link)
		}
	}
	applyAssemblies := func(rows []c.KickoffPlanningRecord, count int, meters, slack float32) {
		bom = append(bom, rows...)
		sum += meters
		waste += slack
		missing -= count
	}
	var directFirst func(string) bool
	preferOptics := PreferSeparateOptics(in)
	if preferOptics {
		directFirst = isManagementPlane
	}
	applyAssemblies(selectChannelAssemblies(fieldPairs, out, index, in, byDevice, routeAssembly, directFirst))
	applyAssemblies(selectOpticalSplitters(fieldPairs, out, index, in, byDevice, opticRows, opticSeen, catalog, routeAssembly))
	if preferOptics {
		// Preserve the existing management policy. A data link without a compatible optical kit can still use an integrated assembly.
		applyAssemblies(selectChannelAssemblies(fieldPairs, out, index, in, byDevice, routeAssembly, func(plane string) bool { return !isManagementPlane(plane) }))
	}
	if report := materialRequirementIssue(in, out, index); report != nil {
		issues = append(issues, *report)
	}
	channelRecords := map[string]string{}
	unknown = 0
	for _, r := range out {
		if r.Kind == "connection" && r.ReferenceCircuit == nil {
			channelRecords[r.RecordKey] = r.Status
			if r.LengthBasis == nil {
				unknown++
			}
		}
	}
	unmatched := []pair{}
	fieldLinks := make([]pair, 0, len(fieldPairs))
	for _, e := range fieldPairs {
		if channelRecords["40-"+plannedConnectionKey(e)] == "assembly_sku" {
			continue
		}
		fieldLinks = append(fieldLinks, e)
		if _, ok := opticSeen[opticPhysicalKey(e.a, e.ap)]; !ok {
			if _, other := opticSeen[opticPhysicalKey(e.b, e.bp)]; !other {
				if index.pins(in, e, byDevice[e.a], byDevice[e.b]) == (opticPins{}) {
					unmatched = append(unmatched, e)
				}
			}
		}
	}
	bom = append(bom, opticRequirements(fieldLinks, out, index, byDevice, in)...)
	bom = append(bom, channelAssemblies(unmatched, catalog, kinds, in)...)
	for id, row := range opticRows {
		bom = append(bom, c.KickoffPlanningRecord{RecordKey: "51-optic-sku:" + id.String(), Kind: "bom", Label: row.label, ModelRevisionId: ptr(id), Plane: ptr(row.plane), Quantity: ptr(row.count), QuantityBasis: ptr(c.KickoffPlanningRecordQuantityBasisPhysicalEndpointRequirement), ProcurementKind: ptr(c.KickoffPlanningRecordProcurementKind("optic_requirement")), Status: opticCompatibleStatus(row.known), Message: ptr(qualificationConditions(row.model))})
	}
	describeMaterialBOM(bom, out, index.models)
	sort.Slice(bom, func(i, j int) bool { return bom[i].RecordKey < bom[j].RecordKey })
	if missing > 0 {
		message := "部分连接待选标准线缆或光模块组合；连接数量已保留在采购需求中 / Cable specification or assembly pending"
		if method == "apc" || method == "aoc" {
			message = "部分连接缺少符合端口、布线路径或所选线缆方案的目录规格；已保留端接 / Some connections lack a catalog SKU matching the ports, route or selected cabling method; links are retained"
		}
		finding := issue("cable", "CABLE_QUALIFICATION_REQUIRED", "cables", message, missing)
		finding.Severity = "info"
		issues = append(issues, finding)
	}
	if unknown > 0 {
		issues = append(issues, issue("cable", "PATH_OR_INTERNAL_ESTIMATE_REQUIRED", "paths", "已保留规格匹配；缺少空间/路径依据的连接暂不自动选择标准长度 / Specifications retained; length selection remains open", unknown))
	}
	if missing > 0 {
		return out, bom, cross, nil, nil, issues
	}
	if unknown > 0 {
		return out, bom, cross, &sum, nil, issues
	}
	return out, bom, cross, &sum, &waste, issues
}
func anyStrings(v interface{}) []string {
	if xs, ok := v.([]string); ok {
		return xs
	}
	out := []string{}
	if xs, ok := v.([]interface{}); ok {
		for _, x := range xs {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// Bounded batch moves/exchanges reuse the exact face/half-U/power feasibility
// function used by admission. A move is accepted only on lexicographic improvement.
func rebuildRacks(ds []device, in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, p c.KickoffPlanningPolicy) ([]*rack, bool) {
	rs, _ := makeRacks(in, models, p)
	reserveAssemblies(ds, rs, p)
	refreshAssemblyGeometry(in, rs, models)
	by := map[string]*rack{}
	for _, r := range rs {
		by[r.input.ResourceKey] = r
	}
	for _, d := range ds {
		if d.rack == "" || d.kind == "rack_scale_system" || d.parent != "" {
			continue
		}
		r := by[d.rack]
		if r == nil {
			return rs, false
		}
		fixed := d
		fixed.groupInput.FixedUStart = &d.start
		pos, _ := feasible(r, fixed, p)
		if pos == 0 {
			return rs, false
		}
		occupy(r, d)
	}
	return rs, true
}
func improve(ds []device, in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, pairs []pair, p c.KickoffPlanningPolicy) bool {
	if len(ds) > 20000 {
		return false
	} // Resource-bounded batch repair; no device permutation search.
	type batch struct {
		group, rack string
		indices     []int
	}
	groups := map[string]*batch{}
	keys := []string{}
	for i, d := range ds {
		if d.kind == "rack_scale_system" || d.parent != "" {
			continue
		}
		if value(d.groupInput.FixedRack) != "" || d.groupInput.FixedUStart != nil || value(d.groupInput.SameRack) || value(d.groupInput.SeparateRacks) {
			continue
		}
		key := d.group + "/" + d.rack
		if d.kind == "switch" {
			key += "/" + d.key
		}
		if groups[key] == nil {
			groups[key] = &batch{group: d.group, rack: d.rack}
			keys = append(keys, key)
		}
		groups[key].indices = append(groups[key].indices, i)
	}
	sort.Strings(keys)
	graph := mediumGraph(in, preferredMedium(in))
	paths := map[string]map[string]float32{}
	byRack := map[string]c.KickoffInteractiveRackResource{}
	for _, r := range in.Resources {
		byRack[r.ResourceKey] = r
		if r.PathNode != nil {
			paths[*r.PathNode] = distances(graph, *r.PathNode, "")
		}
	}
	geometryRacks, _ := makeRacks(in, models, p)
	reserveAssemblies(append([]device(nil), ds...), geometryRacks, p)
	refreshAssemblyGeometry(in, geometryRacks, models)
	geometryByRack := map[string]*rack{}
	for _, r := range geometryRacks {
		geometryByRack[r.input.ResourceKey] = r
	}

	score := func(devices []device) []float32 {
		by := map[string]device{}
		loads := map[string]float32{}
		domainPlanes := map[string]computePlaneMask{}
		domainGaps := float32(0)
		unplaced, sampleMisses := float32(0), float32(0)
		for _, d := range devices {
			by[d.key] = d
			if !d.suggestedSlot(geometryByRack[d.rack], d.start) {
				sampleMisses++
			}
			if d.rack == "" {
				unplaced++
			}
			if plane := d.switchPlane; plane != 0 {
				if domain := rackFailureDomain(byRack[d.rack]); domain != "" {
					domainPlanes[domain] |= plane
				} else {
					domainGaps++
				}
			}
			if d.power != nil {
				loads[d.rack] += *d.power
			}
		}
		cross, dist, peak, unknownPath := float32(0), float32(0), float32(0), float32(0)
		for _, e := range pairs {
			a, b := by[e.a], by[e.b]
			if a.rack == "" || b.rack == "" {
				continue
			}
			ar, br := byRack[a.rack], byRack[b.rack]
			if a.rack != b.rack {
				if value(ar.Row) != "" && value(br.Row) != "" && value(ar.Row) != value(br.Row) {
					cross++
				}
			}
			if _, upper, basis := cableRouteRange(a, b, geometryByRack[a.rack], geometryByRack[b.rack], graph, paths, p); basis != "unknown" {
				dist += upper
			} else {
				unknownPath++
			}

		}
		for r, load := range loads {
			cap := planningPowerLimit(byRack[r], p)
			if cap != nil && *cap > 0 {
				peak = max(peak, load / *cap)
			}
		}
		for _, planes := range domainPlanes {
			if planes.multiple() {
				domainGaps++
			}
		}
		// No distance data => no invented cable cost. Ties remain deterministic.
		return []float32{unplaced, domainGaps, unknownPath, sampleMisses, cross, dist, float32(len(loads)), peak}
	}
	best := score(ds)
	attempts := 0
	changed := false
	apply := func(first, second []int, target, other string) bool {
		if attempts >= 64 {
			return false
		}
		attempts++
		candidate := append([]device{}, ds...)
		for _, i := range append(append([]int{}, first...), second...) {
			candidate[i].rack = ""
			candidate[i].start = 0
		}
		by := map[string]*rack{}
		for _, key := range []string{target, other} {
			if r := geometryByRack[key]; r != nil {
				by[key] = r.copyOccupancy()
				by[key].sharedPower = nil
			}
		}
		for _, d := range candidate {
			r := by[d.rack]
			if r == nil || d.kind == "rack_scale_system" || d.parent != "" {
				continue
			}
			occupy(r, d)
		}
		for _, part := range []struct {
			indices []int
			target  string
		}{{first, target}, {second, other}} {
			if len(part.indices) == 0 {
				continue
			}
			r := by[part.target]
			if r == nil {
				return false
			}
			for _, i := range part.indices {
				d := &candidate[i]
				pos, _ := feasible(r, *d, p)
				if pos == 0 {
					return false
				}
				d.start = pos
				d.rack = r.input.ResourceKey
				occupy(r, *d)
			}
		}
		v := score(candidate)
		if lexLess(v, best) {
			if _, ok := rebuildRacks(candidate, in, models, p); !ok {
				return false
			}
			copy(ds, candidate)
			changed = true
			best = v
			return true
		}
		return false
	}
	// At most 64 attempted whole-group/rack batches, including exchanges.
	for _, key := range keys {
		b := groups[key]
		for _, r := range in.Resources {
			if r.ResourceKey == b.rack {
				continue
			}
			if apply(b.indices, nil, r.ResourceKey, "") {
				b.rack = r.ResourceKey
				break
			}
			if attempts >= 48 {
				break
			}
		}
		if attempts >= 48 {
			break
		}
	}
	for i, key := range keys {
		a := groups[key]
		for _, other := range keys[i+1:] {
			b := groups[other]
			if a.rack == b.rack || a.rack == "" || b.rack == "" {
				continue
			}
			if apply(a.indices, b.indices, b.rack, a.rack) {
				a.rack, b.rack = b.rack, a.rack
			}
			if attempts >= 64 {
				return changed
			}
		}
	}
	return changed
}

// AssignSwitches consumes finite pattern policy and exact catalog cages. It may
// propose purchases from a model explicitly selected by the Skill; it never
// invents an orderable model, expands a named rack-scale system into fake hosts,
// or changes an explicit project role. Counts are deterministic draft demand.
// Network groups are independent demands; automatic recommendations never borrow
// an explicitly assigned switch from another group.
func AssignSwitches(in c.KickoffInteractiveInput, p c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) c.KickoffInteractiveInput {
	out, _ := SizeSwitches(in, p, models)
	return out
}

func SizeSwitches(in c.KickoffInteractiveInput, p c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffInteractiveInput, []c.KickoffPlanningIssue) {
	p = ApplyNetworkIntent(in, p)
	recipes := matchComputeRecipes(p, in.DeviceGroups, models, in.SiteConstraints)
	groups := map[string][]c.KickoffInteractiveDeviceGroup{}
	keys := []string{}
	for _, g := range in.DeviceGroups {
		key := value(g.NetworkGroup)
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], g)
	}
	if len(keys) > 1 {
		p.SwitchModels = nil
	}
	sort.Strings(keys)
	out := []c.KickoffInteractiveDeviceGroup{}
	var issues []c.KickoffPlanningIssue
	scheduled := scheduledComputeGroups(in)
	for _, key := range keys {
		part := in
		part.DeviceGroups = groups[key]
		assigned := part.DeviceGroups
		var suggestions []c.KickoffPlanningIssue
		if !scheduled[key] {
			assigned, suggestions = assignSwitchGroup(part, scopeComputeProposal(p, recipes[key]), models)
		}
		part.DeviceGroups = assigned
		suggestions = append(suggestions, sizeManagementInventory(part, scopeComputeProposal(p, recipes[key]), models)...)
		out = append(out, assigned...)
		issues = append(issues, suggestions...)
	}
	in.DeviceGroups = out
	return in, issues
}

func assignSwitchGroup(in c.KickoffInteractiveInput, p c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) ([]c.KickoffInteractiveDeviceGroup, []c.KickoffPlanningIssue) {
	groups := append([]c.KickoffInteractiveDeviceGroup{}, in.DeviceGroups...)
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].GroupKey < groups[j].GroupKey })
	group := value(groups[0].NetworkGroup)
	requirements := networkRequirements(in.SiteConstraints)
	var issues []c.KickoffPlanningIssue
	rails := 1
	reference, referenceConflict := referenceForGroups(p, groups, models)
	structured := reference != nil
	patterns := map[string]bool{}
	for _, id := range p.PatternIds {
		patterns[id] = true
	}
	dual := patterns["ethernet-dual-plane"]
	computeRequirement := requirements[networkRequirementKey{group, "compute"}]
	access := rackAccessLayout(reference, dual, int(value(computeRequirement.AccessGroupNodes)))
	referenceDemand := map[int]int{}
	railDemand := map[int]int64{}
	planeBandwidth := [2]int64{}
	referenceNodes, computeTrays := 0, 0
	var computeBps int64
	endpointRate := 0
	for _, g := range groups {
		if !usesGPUFabric(g.AssetType, hostPlanningRole(g)) || g.ModelRevisionId == nil {
			continue
		}
		model, _ := planningModel(g, models[*g.ModelRevisionId])
		ports := demandSlots(g, model, models, "compute")
		groupRails := max(1, demandRails(g, model, models))
		if structured && reference.Supports(string(value(g.Platform))) {
			referenceNodes += g.Quantity
			if reference.NativeRailPorts && reference.NodesPerLeafCohort > 0 && g.AssetType == "rack_scale_system" {
				for _, member := range value(model.AssemblyTemplates) {
					if member.AssetType == "compute_tray" && templateAllowsPurpose(member, "compute") {
						computeTrays += g.Quantity * member.Quantity
					}
				}
			}
		}
		for n, port := range ports {
			slot, cohort, mapped := computeCohort(reference, port, n, groupRails, 0, dual)
			if !mapped {
				continue
			}
			if structured {
				referenceDemand[cohort] += g.Quantity
			}
			railDemand[n%groupRails] += int64(g.Quantity)
			planeBandwidth[slot.plane] += int64(g.Quantity) * int64(speed(port))
			computeBps += int64(g.Quantity) * int64(speed(port))
			endpointRate = max(endpointRate, speed(port))
		}
		rails = max(rails, groupRails)
	}
	choices := map[string]uuid.UUID{}
	if p.SwitchModels != nil {
		for _, v := range *p.SwitchModels {
			if m, ok := models[v.ModelRevisionId]; ok && m.Specification.Infrastructure != nil && m.Specification.Infrastructure.Category == "switch" {
				choices[string(v.Role)] = v.ModelRevisionId
			}
		}
	}
	out := []c.KickoffInteractiveDeviceGroup{}
	unassigned := []c.KickoffInteractiveDeviceGroup{}
	existing := map[string]int{}
	for _, g := range groups {
		if g.AssetType != "switch" {
			out = append(out, g)
			continue
		}
		role := switchGroupRole(g)
		if role == "" || role == "unassigned" {
			unassigned = append(unassigned, g)
			continue
		}
		g.Role = ptr(role)
		existing[role] += g.Quantity
		out = append(out, g)
	}

	// Each bucket is a real rail cohort or network plane. Switch order is the
	// stable device-group order used by network(), including split groups.
	leafDemand := []int64{}
	spineDemand := []int64{}
	minimumSpines, minimumCore := 0, 0
	directLeafArchitecture := false
	if !referenceConflict && structured && len(referenceDemand) > 0 {
		if reference.NativeRailPorts && reference.ReferenceID == "gb200-nvl72" {
			units := (referenceNodes + gb200ReferenceRacks - 1) / gb200ReferenceRacks
			rackSlots := units * gb200ReferenceRacks
			if referenceNodes < gb200ReferenceRacks {
				rackSlots = referenceNodes
			}
			leafDemand = make([]int64, rackSlots*4)
			for i := range leafDemand {
				leafDemand[i] = 18
			}
			spineDemand = make([]int64, units*4)
			for i := range spineDemand {
				spineDemand[i] = int64(min(rackSlots, gb200ReferenceRacks)*18) * int64(reference.LaneRateBps)
			}
			minimumSpines = 4
			if referenceNodes >= gb200ReferenceRacks {
				minimumSpines = units * 24
			}
			if units > 1 {
				// NVIDIA Table 3 sizes the six core groups for the next documented tier.
				for _, tier := range []struct{ units, core int }{{2, 18}, {4, 36}, {8, 72}, {16, 144}} {
					if units <= tier.units {
						minimumCore = tier.core
						break
					}
				}

			}
		} else if value(computeRequirement.AccessWiring) == basepodNDR {
			// Each QM9700 carries four host channels and an equal ISL budget per node.
			directLeafArchitecture = true
			leafDemand = []int64{int64(referenceNodes * 8), int64(referenceNodes * 8)}
		} else if reference.SUSize > 0 {
			fabricNodes := referenceNodes
			if reference.NativeRailPorts && reference.NodesPerLeafCohort > 0 {
				// Rack SU identity counts cabinets. The wire-side budget counts compute trays.
				fabricNodes = computeTrays
			}
			units := (fabricNodes + reference.SUSize - 1) / reference.SUSize
			leafDemand = make([]int64, units*len(reference.RailGroups))
			nodesPerRail := reference.SUSize
			if fabricNodes < dgxIBReferenceNodesWithUFM && !reference.FabricManagementPorts {
				nodesPerRail = fabricNodes
			}
			// 管理端口占用接入侧预算。保留原 SU 上联规模，额外的管理需求不当成 GPU 流量。
			managerLinks := 0
			for _, g := range groups {
				if reference.FabricManagementPorts || hostPlanningRole(g) != fabricManagerRole {
					continue
				}
				model, _ := planningModel(g, models[value(g.ModelRevisionId)])
				managerLinks += g.Quantity * len(infiniBandManagementPorts(model))
			}
			start := ufmLeafStart(fabricNodes, reference.SUSize, len(reference.RailGroups))
			for i := range leafDemand {
				active := min(reference.SUSize, fabricNodes-(i/len(reference.RailGroups))*reference.SUSize)
				ordinal := (i - start + len(leafDemand)) % len(leafDemand)
				reserved := (managerLinks + len(leafDemand) - 1 - ordinal) / len(leafDemand)
				leafDemand[i] = int64(max(nodesPerRail, active+reserved))
			}
			spineDemand = []int64{int64(len(leafDemand)*nodesPerRail) * int64(reference.LaneRateBps)}
			for _, tier := range reference.SpineTiers {
				if referenceNodes <= tier.MaxNodes {
					minimumSpines = tier.Spines
					break
				}
			}
			if referenceNodes >= dgxIBReferenceNodesWithUFM && units <= len(reference.SUSpineCounts) {
				minimumSpines = reference.SUSpineCounts[units-1]
			}
		} else if access.groupNodes != 0 {
			leafDemand = make([]int64, access.leafCount(referenceNodes))
			spineDemand = make([]int64, access.planes)
			for i := range leafDemand {
				leafDemand[i] = access.downlinks(referenceNodes, i)
				spineDemand[i%access.planes] += leafDemand[i] * int64(reference.LaneRateBps)
			}
			minimumSpines = access.planes
		} else {
			layout := referenceDualLayout(reference, referenceNodes)
			if dual && layout.nodesPerCohort > 0 {
				leafDemand = make([]int64, layout.leafCount(reference, referenceNodes))
				var perPlane int64
				for i := range leafDemand {
					leafDemand[i] = layout.leafDownlinks(reference, referenceNodes, i)
					if i%2 == 0 {
						perPlane += leafDemand[i] * int64(reference.LaneRateBps)
					}
				}
				directLeafArchitecture = !layout.usesLocalSpines
				if layout.usesLocalSpines {
					spineDemand = []int64{perPlane, perPlane}
				}
				minimumSpines = layout.minimumSpines
			} else {
				leafDemand = make([]int64, referenceLeafCohortCount(reference, referenceNodes, dual))
				for key, links := range referenceDemand {
					leafDemand[key%len(leafDemand)] += int64(links)
				}
			}
		}
	} else if !referenceConflict && computeBps > 0 {
		if dual {
			leafDemand = make([]int64, 2)
			for rail, n := range railDemand {
				leafDemand[rail%2] += n
			}
		} else if patterns["roce-rail-leaf-spine"] || patterns["ib-rail-leaf-spine"] {
			leafDemand = make([]int64, rails)
			for rail, n := range railDemand {
				leafDemand[rail] += n
			}
		}
	}
	if access.groupNodes == 0 && dual && structured && reference.ReferenceID == "dgx-b300-spectrum" && referenceNodes < dgxB300ReferenceNodes {
		var leafChannels []int
		for _, candidates := range [][]c.KickoffInteractiveDeviceGroup{out, unassigned} {
			for _, g := range candidates {
				if g.AssetType != "switch" || g.Quantity <= 0 || len(leafChannels) >= 2 {
					continue
				}
				role := switchGroupRole(g)
				if role != "leaf" && role != "" && role != "unassigned" {
					continue
				}
				m, _ := planningModel(g, models[value(g.ModelRevisionId)])
				n := len(referenceSwitchPorts(reference, m, planningSwitchSlots(m, "compute")))
				if role != "leaf" && n < referenceNodes*len(reference.RailPortPaths) {
					continue
				}
				for i := 0; i < g.Quantity && len(leafChannels) < 2; i++ {
					leafChannels = append(leafChannels, n)
				}
			}
		}
		directLeafArchitecture = compactB300Direct(reference, referenceNodes, leafChannels)
	}

	storageGroup := value(groups[0].NetworkGroup)
	storageMode := siteStorageModes(in.SiteConstraints)[storageGroup]
	storagePlan := storagePlans(in.SiteConstraints)[storageGroup]
	var convergedPorts []cm.CmdbPortTemplate
	if storageMode == "converged" {
		for _, g := range groups {
			if g.AssetType == "switch" {
				continue
			}
			m, _ := planningModel(g, models[value(g.ModelRevisionId)])
			convergedPorts = append(convergedPorts,
				siteAccessSlots(nil, demandSlots(g, m, models, "storage"), storageMode)...)
		}
	}
	portCapacity := func(g c.KickoffInteractiveDeviceGroup, role string) int64 {
		m, _ := planningModel(g, models[value(g.ModelRevisionId)])
		plane := "compute"
		switch role {
		case "oob_switch":
			plane = "oob"
		case "storage_switch":
			plane = "storage"
		case ManagementSwitchRole:
			plane = "management"
		}
		ports := planningSwitchSlots(m, plane)
		if plane == "compute" {
			technology := "ethernet"
			if patterns["ib-rail-leaf-spine"] {
				technology = "infiniband"
			}
			ports = slices.DeleteFunc(slices.Clone(ports), func(port cm.CmdbPortTemplate) bool {
				return !networkPort(port, technology)
			})
		}
		if plane == "storage" && storagePlan.Intent != nil {
			clientRate := storageSideRate(storagePlan.Intent, false) * 1_000_000_000
			arrayRate := storagePlan.Intent.LinkGbps * 1_000_000_000
			ports = slices.DeleteFunc(slices.Clone(ports), func(port cm.CmdbPortTemplate) bool {
				return !networkPort(port, storageTechnology(storagePlan.Intent)) ||
					(!slices.Contains(port.SupportedSpeedBps, arrayRate) && !slices.Contains(port.SupportedSpeedBps, clientRate))
			})
		}
		if role == ManagementSwitchRole && len(convergedPorts) > 0 &&
			!slices.ContainsFunc(ports, func(port cm.CmdbPortTemplate) bool {
				return slices.ContainsFunc(convergedPorts, func(endpoint cm.CmdbPortTemplate) bool {
					return compatible(endpoint, port) && isCopperAccess(endpoint) == isCopperAccess(port)
				})
			}) {
			return 0
		}
		if plane != "compute" {
			return int64(len(ports))
		}
		rate := endpointRate
		if structured {
			ports = referenceSwitchPorts(reference, m, ports)
			rate = reference.LaneRateBps
		}
		if role == "leaf" {
			if directLeafArchitecture {
				return int64(len(ports))
			}
			return int64(downlinkCapacity(ports, rate))
		}
		var total int64
		for _, port := range ports {
			total += int64(speed(port))
		}
		return total
	}
	if minimumCore > existing["super_spine"] {
		item := issue("network", "SWITCH_QUANTITY_RECOMMENDED", group+"/super_spine",
			fmt.Sprintf("GB200 当前 SU 档位的官方参考需 %d 台 Core，已选 %d 台 / GB200 reference tier calls for %d core switches; %d selected", minimumCore, existing["super_spine"], minimumCore, existing["super_spine"]), minimumCore-existing["super_spine"])
		item.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Required: &minimumCore, Available: ptr(existing["super_spine"])}
		issues = append(issues, item)
	}
	coreRatio := max(float64(1), float64(value(computeRequirement.MaxInterSuOversubscription)))
	for _, role := range []string{"leaf", "spine", "super_spine", "oob_switch", ManagementSwitchRole, "storage_switch"} {
		demand := leafDemand
		minimum := 0
		if dual && role == "leaf" && len(demand) > 0 {
			minimum = 2
		}
		switch role {
		case "spine":
			demand = spineDemand
			minimum = minimumSpines
			if directLeafArchitecture {
				demand = []int64{0, 0}
			} else if len(demand) == 0 && len(leafDemand) > 0 && (structured || !dual || existing["leaf"] > 2) {
				demand = []int64{computeBps}
				if dual {
					demand = planeBandwidth[:]
				}
			}
			if dual && existing["super_spine"] > 0 {
				demand = slices.Clone(demand)
				for i, downstream := range demand {
					demand[i] += int64(math.Ceil(float64(downstream) / coreRatio))
				}
			}
		case "super_spine":
			if !dual || existing[role] == 0 || len(spineDemand) == 0 {
				continue
			}
			demand = slices.Clone(spineDemand)
			for i, downstream := range demand {
				demand[i] = int64(math.Ceil(float64(downstream) / coreRatio))
			}
		case "oob_switch", ManagementSwitchRole, "storage_switch":
			if role == ManagementSwitchRole && storageMode != "converged" {
				continue // Actual management matches are reported per compatible endpoint by the wiring pass.
			}
			plane := "storage"
			if role == "oob_switch" {
				plane = "oob"
			}
			if role == ManagementSwitchRole {
				plane = "management"
			}
			if plane == "storage" && (storageMode == "converged" || storageMode == "none" ||
				storageMode == "" && len(siteStorageModes(in.SiteConstraints)) > 0) {
				continue
			}
			if !patterns[plane+"-fanout"] && (plane != "management" ||
				(existing[role] == 0 && (storageMode != "converged" || choices[role] == uuid.Nil))) {
				continue
			}
			var endpoints int64
			for _, g := range out {
				if plane == "storage" && g.AssetType != "rack_scale_system" && !storagePlanningTarget(g.AssetType) {
					continue
				}
				if g.AssetType == "switch" && (plane != "oob" || !oobEndpoint(g.AssetType, networkRole(value(g.Role)))) {
					continue
				}
				m, _ := planningModel(g, models[value(g.ModelRevisionId)])
				slots := demandSlots(g, m, models, plane)
				if plane == "management" && storageMode == "converged" {
					slots = siteAccessSlots(slots, demandSlots(g, m, models, "storage"), storageMode)
				}
				count := len(slots)
				if plane == "storage" && storagePlan.Intent != nil {
					d := device{kind: g.AssetType, role: hostPlanningRole(g), groupInput: g, model: m}
					rate := storageSideRate(storagePlan.Intent, storageAppliance(d)) * 1_000_000_000
					count = storageFrontLinkDemand(g, m, models, storagePlan, rate)
				}
				endpoints += int64(g.Quantity) * int64(count)
			}
			if plane == "storage" && endpoints > 0 {
				minimum = value(storagePlan.MinimumMemberCount)
			}
			if plane == "oob" {
				for _, g := range unassigned {
					m, _ := planningModel(g, models[value(g.ModelRevisionId)])
					slots := demandSlots(g, m, models, plane)
					if plane == "management" && storageMode == "converged" {
						slots = siteAccessSlots(slots, demandSlots(g, m, models, "storage"), storageMode)
					}
					endpoints += int64(g.Quantity) * int64(len(slots))
				}
			}
			demand = []int64{endpoints}
		}
		if len(demand) == 0 {
			continue
		}
		fleet := []switchCapacityGroup{}
		var recommendation c.KickoffInteractiveDeviceGroup
		var unit int64
		for _, g := range out {
			if g.AssetType != "switch" || networkRole(value(g.Role)) != role {
				continue
			}
			capacity := portCapacity(g, role)
			fleet = append(fleet, switchCapacityGroup{g.GroupKey, g.Quantity, capacity})
			if capacity > unit {
				recommendation, unit = g, capacity
			}
		}
		// Use the actual model and port mode of each available device group.
		if role == "leaf" || role == "spine" {
			for i := range unassigned {
				g := &unassigned[i]
				capacity := portCapacity(*g, role)
				if capacity <= 0 || g.Quantity == 0 {
					continue
				}
				key := g.GroupKey + "-" + role
				n := min(g.Quantity, additionalSwitches(demand, minimum, fleet, key, capacity))
				if n == 0 {
					continue
				}
				part := *g
				part.GroupKey, part.Role, part.Quantity = key, ptr(role), n
				out = append(out, part)
				g.Quantity -= n
				if g.FixedUPositions != nil {
					positions := *g.FixedUPositions
					part.FixedUPositions = ptr(positions[:n])
					g.FixedUPositions = ptr(positions[n:])
					out[len(out)-1] = part
				}
				if g.FixedUStart != nil {
					g.FixedUStart = ptr(*g.FixedUStart + float32(n)*value(models[value(g.ModelRevisionId)].Specification.UHeight))
				}
				existing[role] += n
				fleet = append(fleet, switchCapacityGroup{key, n, capacity})
				if capacity > unit {
					recommendation, unit = part, capacity
				}
			}
		}
		r := requirements[networkRequirementKey{group, rolePlane(role)}]
		if value(r.ExistingSwitchesOnly) {
			var capacity int64
			for _, g := range fleet {
				capacity += g.capacity * int64(g.count)
			}
			var demandTotal int64
			for _, needed := range demand {
				demandTotal += needed
			}
			shortfall := unit > 0 && additionalSwitches(demand, minimum, fleet, recommendation.GroupKey, unit) > 0
			if shortfall || demandTotal > capacity {
				item := requirementIssue("SITE_REQUIREMENT_REUSE_SHORTFALL", role, "已选交换机的端口容量不足，请核对型号、端口配置或数量 / Selected switches have insufficient port capacity; review models, port modes or quantities", r, int(demandTotal), int(capacity), false)
				issues = append(issues, item)
			}
			continue
		}
		if unit == 0 && choices[role] != uuid.Nil {
			id := choices[role]
			recommendation = c.KickoffInteractiveDeviceGroup{ModelRevisionId: &id}
			modes := compatibleSwitchModes(models[id], map[int]bool{endpointRate: true})
			if role == "leaf" || role == "spine" {
				recommendation.PortModes = &modes
			}
			unit = portCapacity(recommendation, role)
		}
		if unit == 0 && (role == "leaf" || role == "spine") {
			for _, g := range unassigned {
				if capacity := portCapacity(g, role); capacity > unit {
					recommendation, unit = g, capacity
				}
			}
		}
		if role == ManagementSwitchRole && len(convergedPorts) > 0 && unit == 0 {
			group := value(groups[0].NetworkGroup)
			issues = append(issues, issue("network", "SITE_STORAGE_SWITCH_CAPABILITY", group, "带内交换机没有与存储接入口匹配的端口，请调整设备需求中的交换机型号 / Select an in-band switch model with compatible storage access ports", 1))
		}
		if unit == 0 && structured && (role == "leaf" || role == "spine") && slices.ContainsFunc(demand, func(n int64) bool { return n > 0 }) {
			finding := issue("network", "COMPUTE_SWITCH_MODEL_REQUIRED", group+"/"+role,
				fmt.Sprintf("缺少可用于 %s 的交换机型号或端口配置，请在设备需求中调整 / Select a compatible %s switch model and port configuration in Device Demand", role, role), 1)
			finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group}
			issues = append(issues, finding)
		}
		if unit > 0 {
			if structured && !referenceConflict && (role == "leaf" || role == "spine") && len(fleet) == 1 &&
				recommendation.FixedRack == nil && recommendation.FixedRow == nil &&
				recommendation.FixedUStart == nil && recommendation.FixedUPositions == nil && len(value(value(in.SiteConstraints).ExternalLinks)) == 0 {
				required := additionalSwitches(demand, minimum, nil, recommendation.GroupKey, unit)
				if spare := fleet[0].count - required; spare > 0 && (required > 0 || directLeafArchitecture && role == "spine") {
					for i := range out {
						if out[i].GroupKey == recommendation.GroupKey {
							out[i].Quantity = required
							break
						}
					}
					finding := issue("network", "COMPUTE_SWITCH_SPARES", recommendation.GroupKey,
						fmt.Sprintf("本期需 %d 台 %s，已选 %d 台；多出的 %d 台在确认入库时登记为备件 / This plan needs %d %s switches, %d selected; %d will be recorded as spares on approval", required, role, fleet[0].count, spare, required, role, fleet[0].count, spare), spare)
					finding.Severity = "info"
					finding.Detail = &c.KickoffPlanningIssueDetail{ModelRevisionId: recommendation.ModelRevisionId, NetworkGroup: &group, Required: &required, Available: &fleet[0].count}
					issues = append(issues, finding)
					continue
				}
			}
			// 定容建议沿用已选型号和端口模式。
			n := additionalSwitches(demand, minimum, fleet, recommendation.GroupKey, unit)
			if n == 0 {
				continue
			}
			id := value(recommendation.ModelRevisionId)
			subject := role
			if group := value(groups[0].NetworkGroup); group != "" {
				subject = group + "/" + role
			}
			label := modelPlanningLabel(models[id])
			message := fmt.Sprintf("建议增加 %d 台 %s（%s），如需采用请在设备需求中添加 / Consider adding %d %s switches (%s) in Device Demand", n, role, label, n, role, label)
			item := issue("network", "SWITCH_QUANTITY_RECOMMENDED", subject, message, n)
			item.Detail = &c.KickoffPlanningIssueDetail{ModelRevisionId: ptr(id), NetworkGroup: ptr(value(groups[0].NetworkGroup))}
			if recommendation.GroupKey != "" {
				item.Detail.GroupKeys = ptr([]string{recommendation.GroupKey})
			}
			issues = append(issues, item)
		}
	}
	for _, g := range unassigned {
		if g.Quantity > 0 {
			out = append(out, g)
		}
	}
	return out, issues
}

// Cable-only changes reuse exact device placements from a pinned prior generation.
// No dependency graph framework: scope is the two actual calculation consumers.
func SamePlacementInputs(a, b c.KickoffInteractiveInput) bool {
	normalize := func(v c.KickoffInteractiveInput) []byte {
		v.PathSegments = nil
		v.MaterialDemands = nil
		v.CableChoices = nil
		v.OpticChoices = nil
		v.CablingMethod = nil
		v.ResourceSourceIds = nil
		v.DisplayName = ""
		p := Policy(v)
		p.ServiceSlackM = 0
		p.MaximumExtraSlackM = 0
		p.InternalLengthMinM = nil
		p.InternalLengthMaxM = nil
		p.RoomSpacingM = nil
		v.Policy = &p
		raw, _ := json.Marshal(v)
		return raw
	}
	return string(normalize(a)) == string(normalize(b))
}

func CableRoutingChanged(a, b c.KickoffInteractiveInput) bool {
	geometry := func(paths *[]c.KickoffPlanningPath) []byte {
		segments := slices.Clone(value(paths))
		for i := range segments {
			segments[i].AvailableCables = nil
			segments[i].IdentifiedPassiveLossDb = nil
		}
		raw, _ := json.Marshal(segments)
		return raw
	}
	as, bs := geometry(a.PathSegments), geometry(b.PathSegments)
	return preferredMedium(a) != preferredMedium(b) || !bytes.Equal(as, bs)
}

func RecalculateCables(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, catalog []cm.CmdbModelRevision, solution c.KickoffPlanningSolution, records []c.KickoffPlanningRecord, kinds ModelKinds, rewire ...c.KickoffEngineeringProposal) Result {
	result := Result{Solutions: []c.KickoffPlanningSolution{}, Records: map[string][]c.KickoffPlanningRecord{}, Metrics: map[string]float32{}}
	start := time.Now()
	index := makeCableIndex(catalog, kinds)
	ports := make(planningPortIndex)
	groupModels := map[string]cm.CmdbModelRevision{}
	groupInputs := map[string]c.KickoffInteractiveDeviceGroup{}
	for _, g := range in.DeviceGroups {
		if g.ModelRevisionId != nil {
			groupModels[g.GroupKey], _ = planningModel(g, models[*g.ModelRevisionId])
			groupInputs[g.GroupKey] = g
		}
	}
	policy := Policy(in)
	roots := []device{}
	for _, r := range records {
		if r.Kind == "device" && value(r.AssetType) == "rack_scale_system" {
			g := groupInputs[value(r.GroupKey)]
			roots = append(roots, device{key: r.Label, group: value(r.GroupKey), kind: "rack_scale_system", model: groupModels[value(r.GroupKey)], groupInput: g, parent: value(r.RackKey), rack: value(r.RackKey), assemblyPath: value(r.AssemblyTemplatePath), power: r.PlanningPowerW, powerBasis: value(r.PowerBasis)})
		}
	}
	expanded, _ := expandAssemblyDevices(roots, models)
	assembly := map[string]device{}
	for _, d := range expanded {
		assembly[d.key] = d
	}
	ds := []device{}
	byKey := map[string]int{}
	kept := []c.KickoffPlanningRecord{}
	for _, r := range records {
		if r.Kind == "device" && r.Status != "planned_spare" {
			d := device{key: r.Label, kind: value(r.AssetType), role: value(r.DeviceRole), rack: value(r.RackKey), parent: value(r.ParentLabel), assemblyPath: value(r.AssemblyTemplatePath), group: value(r.GroupKey), model: models[value(r.ModelRevisionId)], height: value(models[value(r.ModelRevisionId)].Specification.UHeight), power: r.PlanningPowerW, powerBasis: value(r.PowerBasis)}
			if model, ok := groupModels[d.group]; ok {
				d.model = model
				d.groupInput = groupInputs[d.group]
			}
			if member, ok := assembly[d.key]; ok {
				member.rack = d.rack
				d = member
			}
			ds = append(ds, d)
			byKey[d.key] = len(ds) - 1
		}
		if (r.Kind == "bom" && r.Status == "included_in_assembly") || r.Kind == "resource" || r.Kind == "demand" || r.Kind == "device" || r.Kind == "placement" || r.Kind == "assembly" ||
			(len(rewire) == 0 && r.Kind == "port" && r.Status == "reserved") {
			kept = append(kept, r)
		}
	}
	for _, r := range records {
		if r.Kind == "placement" {
			if n, ok := byKey[r.Label]; ok {
				ds[n].rack = value(r.RackKey)
				ds[n].start = value(r.UStart)
				ds[n].height = value(r.UHeight)
				ds[n].face = value(r.MountingFace)
			}
		}
	}
	rs, _ := rebuildRacks(ds, in, models, policy)
	pairs := []pair{}
	var wiringIssues []c.KickoffPlanningIssue
	// A cable-only run keeps the selected architecture. Reconstruct reference
	// circuits from their stable port paths, independently of displayed names.
	var referenceLinks []pair
	for _, record := range records {
		ref := record.ReferenceCircuit
		if ref == nil {
			continue
		}
		pa := strings.TrimPrefix(value(record.EndpointA), ref.DeviceA+"/")
		pb := strings.TrimPrefix(value(record.EndpointB), ref.DeviceB+"/")
		referenceLinks = append(referenceLinks, pair{
			a: ref.DeviceA, b: ref.DeviceB, pa: pa, pb: pb,
			ap:    cm.CmdbPortTemplate{TemplatePath: ref.PortPathA, Name: pa, Connector: record.ConnectorA},
			bp:    cm.CmdbPortTemplate{TemplatePath: ref.PortPathB, Name: pb, Connector: record.ConnectorB},
			plane: value(record.Plane), group: value(record.GroupKey), technology: value(record.Technology), purpose: "roce",
			refDirectSpan: ref.OpticalSpanKey != nil, refSocketA: value(ref.ConnectorPathA), refSocketB: value(ref.ConnectorPathB), planningPlane: ref.LogicalPlane, planningUnit: value(ref.ScalableUnit),
			rail: ref.Rail, linkRateBPS: int(value(record.TargetSpeedBps)), referenceOnly: true,
		})
	}
	if len(rewire) > 0 {
		proposal := ApplyNetworkIntent(in, rewire[0])
		routing := routingForPlacement(rs, in, policy)
		if len(referenceLinks) > 0 {
			schedule, err := scheduleOpticalCompute(ds, in.SiteConstraints)
			if err == nil {
				for _, link := range referenceLinks {
					schedule.groups[link.group], schedule.upstream[link.group] = true, true
					schedule.used[link.a+"/"+link.pa], schedule.used[link.b+"/"+link.pb] = true, true
				}
				schedule.links = append(schedule.links, referenceLinks...)
				routing.opticalSchedule = &schedule
			}
		}
		reservations := map[string][]sitePortReservation{}
		var spines map[string]bool
		pairs, wiringIssues, spines = networkWithSiteReservations(ds, proposal, in.SiteConstraints, reservations, routing)
		result.SpineRequired = map[string]map[string]bool{solution.SolutionKey: spines}
		kept = appendSiteReservations(kept, reservations)
		wiringIssues = append(wiringIssues, computeRequirementIssues(in, ds, pairs, proposal.PatternIds)...)
		assignments := computeUnitAssignments(ds, proposal, in.SiteConstraints)
		solution.ComputeAccessReview = computeAccessReview(assignments, ds, pairs, in.SiteConstraints)
		wiringIssues = append(wiringIssues, architectureScaleFindings(assignments, ds)...)
		wiringIssues = append(wiringIssues, computeNodeBandwidthFindings(proposal, ds, pairs, true, in.SiteConstraints)...)
		units, issues := computeUnitAssessment(in, ds, pairs, assignments, proposal.PatternIds...)
		if len(units) > 0 {
			solution.ComputeUnits = &units
		}
		wiringIssues = append(wiringIssues, issues...)
	} else {
		pairs = append(pairs, referenceLinks...)
		for _, r := range records {
			if r.Item == nil || r.Item.EntityType != "physical_connection" {
				continue
			}
			a, b := value(r.Item.Attributes.EndpointADevice), value(r.Item.Attributes.EndpointBDevice)
			pa, pb := value(r.Item.Attributes.EndpointAPort), value(r.Item.Attributes.EndpointBPort)
			ai, aok := byKey[a]
			bi, bok := byKey[b]
			if !aok || !bok {
				continue
			}
			ap := ports.lookup(ds[ai].model, pa)
			bp := ports.lookup(ds[bi].model, pb)
			engineering := value(r.Item.Attributes.Engineering)
			rate, _ := strconv.Atoi(engineering["network.planning_line_rate_bps"])
			e := pair{a: a, b: b, pa: pa, pb: pb, plane: value(r.Plane), group: engineering["network.group"], technology: value(r.Technology), purpose: connectionIntent(engineering), ap: ap, bp: bp, planningPlane: engineering["network.planning_plane"], planningUnit: engineering["network.planning_unit"], rail: engineering["network.planning_rail"], linkRateBPS: rate}
			e.accessGroup = engineering["network.compute_access_group"]
			e.service = engineering["network.planning_service"]
			for _, service := range strings.Split(engineering["network.planning_accesses"], ",") {
				if service != "" {
					e.accesses = append(e.accesses, c.KickoffConvergedService(service))
				}
			}
			pairs = append(pairs, e)
		}
	}
	connections, bom, cross, procurement, slack, issues := planCables(ds, rs, pairs, catalog, in, policy, kinds, index)
	issues = append(issues, sitePathIssues(in, ds, pairs, connections, catalog)...)
	retainOpticSelections(kept, connections)
	kept = append(kept, connections...)
	kept = append(kept, bom...)
	type issueKey struct{ subject, message string }
	priorModeIssues := map[issueKey]bool{}
	for _, record := range records {
		if strings.HasPrefix(record.RecordKey, "90-mode:") {
			priorModeIssues[issueKey{record.Label, value(record.Message)}] = true
		}
	}
	remaining := []c.KickoffPlanningIssue{}
	for _, i := range solution.Issues {
		if i.Code == "CABLE_ASSEMBLY_DRAFT_ONLY" || (len(rewire) > 0 && i.Scope == "network") {
			continue
		}
		if i.Scope != "cable" && i.Code != "POWER_REFERENCE_ESTIMATE" && !priorModeIssues[issueKey{i.Subject, i.Code + ": " + i.Message}] {
			remaining = append(remaining, i)
		}
	}
	solution.Issues = append(append(remaining, wiringIssues...), issues...)
	setCableSummary(&solution, bom, cross, procurement, slack)
	solution.AlgorithmVersion = Version
	solution.Issues = groupIssues(solution.Issues)
	summarizeCoverage(&solution, connections, rs, policy)
	for n, i := range solution.Issues {
		kept = append(kept, c.KickoffPlanningRecord{RecordKey: fmt.Sprintf("90-issue:%05d", n), Kind: "issue", Label: i.Subject, Status: string(i.Severity), Message: ptr(i.Code + ": " + i.Message), Quantity: ptr(i.Count)})
	}

	sort.Slice(kept, func(i, j int) bool { return kept[i].RecordKey < kept[j].RecordKey })
	result.Records[solution.SolutionKey] = kept
	referenceCount := 0
	for _, link := range pairs {
		if link.referenceOnly {
			referenceCount++
		}
	}
	solution.ConnectionCount = len(pairs) - referenceCount
	solution.ReferenceConnectionCount = nil
	if referenceCount > 0 {
		solution.ReferenceConnectionCount = ptr(referenceCount)
	}
	result.Solutions = append(result.Solutions, solution)
	result.Metrics["connections"] = float32(solution.ConnectionCount)
	result.Metrics["cable_ms"] = float32(time.Since(start).Microseconds()) / 1000
	result.Metrics["total_ms"] = result.Metrics["cable_ms"]
	result.Metrics["reused_placement"] = 1
	return result
}

func cableLabel(catalog []cm.CmdbModelRevision, id uuid.UUID) string {
	for _, m := range catalog {
		if m.ModelRevisionId == id {
			return cableRevisionLabel(m)
		}
	}
	return "Catalog configuration"
}

func cableRevisionLabel(m cm.CmdbModelRevision) string {
	x := Ext(m)
	if v := str(x, "legacy_opn"); v != "" {
		return v
	}
	if v := str(x, "manufacturer_part_number"); v != "" {
		return v
	}
	return "Catalog configuration"
}

func plannedConnectionKey(e pair) string {
	key := fmt.Sprintf("link:%s:%s:%s:%s:%s", e.plane, e.a, e.pa, e.b, e.pb)
	return fmt.Sprintf("link:%x", sha256.Sum256([]byte(key)))
}

func modelPlanningLabel(m cm.CmdbModelRevision) string {
	if v := str(Ext(m), "manufacturer_part_number"); v != "" {
		return v
	}
	if len(m.SourceEvidence) > 0 {
		return strings.TrimSuffix(m.SourceEvidence[0].SourceTitle, " official exact reference facts")
	}
	return "Catalog configuration"
}

func groupIssues(input []c.KickoffPlanningIssue) []c.KickoffPlanningIssue {
	out := []c.KickoffPlanningIssue{}
	index := map[string]int{}
	for _, i := range input {
		key := i.Code + string(i.Scope)
		if i.Code == "POWER_UNKNOWN" || i.Code == "PLACEMENT_POWER_LIMIT" || i.Code == "SITE_FACILITY_CAPACITY_UNKNOWN" {
			key += ":" + i.Subject + ":" + i.Message
		}
		mergeRacks := i.Detail != nil && (i.Code == "RACK_GEOMETRY_UNKNOWN" || i.Code == "ASSEMBLY_RACK_GEOMETRY_UNKNOWN" ||
			i.Code == "ENDPOINT_SPEED_UNKNOWN" && value(i.Detail.Plane) == "oob")
		if i.Detail != nil {
			detail := *i.Detail
			if mergeRacks {
				detail.RackKeys = nil
			}
			ref, _ := json.Marshal(detail)
			key += string(ref)
		}
		if n, ok := index[key]; ok {
			out[n].Count += i.Count
			if mergeRacks {
				for _, rack := range value(i.Detail.RackKeys) {
					all := value(out[n].Detail.RackKeys)
					if !slices.Contains(all, rack) {
						out[n].Detail.RackKeys = ptr(append(slices.Clone(all), rack))
					}
				}
			}
			if !mergeRacks && !strings.Contains(out[n].Subject, i.Subject) {
				out[n].Subject += " / " + i.Subject
			}
		} else {
			index[key] = len(out)
			out = append(out, i)
		}
	}
	return out
}

// A scaled CAD position bounds the planned routing envelope independently of the
// OEM enclosure dimensions. It does not change the model revision's dimensions.
func (r *rack) routeFootprint() (float32, float32) {
	width, depth := r.widthM, r.depthM
	if room := r.room; room != nil && room.layout.Drawing != nil && room.layout.Drawing.Scale != nil {
		if width <= 0 {
			width = value(room.drawing.WidthM)
		}
		if depth <= 0 {
			depth = value(room.drawing.DepthM)
		}
	}
	return width, depth
}

// U placement is an interval, not a fabricated exact port coordinate. The envelope
// covers port positions anywhere within that device. Horizontal routing uses the
// registered cabinet envelope or an explicit project allowance; it is not a field measurement.
func cableRouteRange(a, b device, ar, br *rack, graph map[string][]pathEdge, cache map[string]map[string]float32, p c.KickoffPlanningPolicy) (float32, float32, string) {
	if ar == nil || br == nil || a.start < 1 || b.start < 1 || a.height <= 0 || b.height <= 0 {
		// A project can provide an explicit envelope before placements are available.
		if p.InternalLengthMinM != nil && p.InternalLengthMaxM != nil {
			if ar == br && ar != nil {
				return *p.InternalLengthMinM, *p.InternalLengthMaxM, "project_internal_estimate"
			}
			if d, ok := rackPathDistance(ar, br, graph, cache, p); ok {
				return d + 2**p.InternalLengthMinM, d + 2**p.InternalLengthMaxM, "documented_path_plus_internal_estimate"
			}
		}
		return 0, 0, "unknown"
	}
	const unitM float32 = 0.04445
	alo, ahi := (a.start-1)*unitM, (a.start-1+a.height)*unitM
	blo, bhi := (b.start-1)*unitM, (b.start-1+b.height)*unitM
	allowance := func(r *rack) (float32, float32, bool) {
		if p.InternalLengthMinM != nil && p.InternalLengthMaxM != nil {
			return *p.InternalLengthMinM, *p.InternalLengthMaxM, true
		}
		if width, depth := r.routeFootprint(); width > 0 && depth > 0 {
			return 0, depth + width/2, true
		}
		return 0, 0, false
	}

	if ar != br && (value(ar.input.PathNode) == "" || value(br.input.PathNode) == "") {
		if lo, hi, basis := roomCableRange(a, b, ar, br); basis != "unknown" {
			return lo, hi, basis
		}
		if ar.room != nil && br.room != nil && ar.room.layout.LayoutId == br.room.layout.LayoutId && len(ar.room.barriers) > 0 {
			return 0, 0, "unknown"
		}
	}

	amin, amax, aok := allowance(ar)
	bmin, bmax, bok := allowance(br)
	if !aok || !bok {
		return 0, 0, "unknown"
	}
	if ar == br {
		lo := max(float32(0), max(alo-bhi, blo-ahi))
		hi := max(float32(math.Abs(float64(alo-bhi))), float32(math.Abs(float64(ahi-blo))))
		horizontalMax := amax + bmax
		if p.InternalLengthMaxM == nil {
			// 同柜走线沿一条竖向通道。两端各计半柜宽，前后面转换按一段柜深预留。
			width, depth := ar.routeFootprint()
			horizontalMax = width + depth
		}
		return lo + amin + bmin, hi + horizontalMax, "u_placement_and_cabinet_routing_envelope"
	}
	exitRange := func(r *rack, lo, hi float32) (float32, float32, bool) {
		if value(r.input.CableExit) == "bottom" {
			return lo, hi, true
		}
		if r.heightU <= 0 {
			return 0, 0, false
		}
		top := r.heightU * unitM
		if value(r.input.CableExit) == "top" {
			return max(0, top-hi), max(0, top-lo), true
		}
		return min(lo, max(0, top-hi)), max(hi, max(0, top-lo)), true
	}
	aminZ, amaxZ, aok := exitRange(ar, alo, ahi)
	bminZ, bmaxZ, bok := exitRange(br, blo, bhi)
	d, ok := rackPathDistance(ar, br, graph, cache, p)
	if !aok || !bok || !ok {
		return 0, 0, "unknown"
	}
	return d + aminZ + bminZ + amin + bmin, d + amaxZ + bmaxZ + amax + bmax, "u_placement_cabinet_exit_and_project_path_envelope"
}
func rackPathDistance(ar, br *rack, graph map[string][]pathEdge, cache map[string]map[string]float32, p c.KickoffPlanningPolicy) (float32, bool) {
	if ar == nil || br == nil {
		return 0, false
	}
	if value(ar.input.PathNode) != "" && value(br.input.PathNode) != "" {
		src := *ar.input.PathNode
		if cache[src] == nil {
			cache[src] = distances(graph, src, "")
		}
		d, ok := cache[src][*br.input.PathNode]
		return d, ok
	}
	if value(ar.input.Site) == value(br.input.Site) && value(ar.input.Room) == value(br.input.Room) && value(ar.input.Row) != "" && value(ar.input.Row) == value(br.input.Row) && p.RoomSpacingM != nil && ar.input.RowOrder != nil && br.input.RowOrder != nil {
		return float32(math.Abs(float64(*ar.input.RowOrder-*br.input.RowOrder))) * *p.RoomSpacingM, true
	}
	return 0, false
}

func setCableSummary(solution *c.KickoffPlanningSolution, bom []c.KickoffPlanningRecord, cross int, procurement, slack *float32) {
	solution.CableCount = physicalCableCount(bom)
	solution.CrossRowCount = cross
	solution.ProcurementLengthM = procurement
	solution.SlackM = slack
	solution.SkuCount = skuCount(bom)
}

func skuCount(records []c.KickoffPlanningRecord) int {
	n := 0
	for _, r := range records {
		if r.ModelRevisionId != nil && value(r.QuantityBasis) == c.KickoffPlanningRecordQuantityBasisCatalogSku {
			n++
		}
	}
	return n
}

func commonSpeed(a, b cm.CmdbPortTemplate) int {
	n := 0
	for _, x := range a.SupportedSpeedBps {
		for _, y := range b.SupportedSpeedBps {
			if x == y && x > n {
				n = x
			}
		}
	}
	return n
}

func physicalCableCount(bom []c.KickoffPlanningRecord) int {
	count := 0
	for _, row := range bom {
		if value(row.ProcurementKind) == "cable" && row.ModelRevisionId != nil {
			count += value(row.Quantity)
		}
	}
	return count
}
