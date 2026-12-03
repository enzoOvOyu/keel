package planning

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

const bitsPerGb = 1_000_000_000

func computeScaleShortfall(reference c.KickoffEngineeringReference, n int, kind, group, subject string) *c.KickoffPlanningIssue {
	size := reference.ScalableUnitSize
	if size <= 1 || n == 0 || n%size == 0 {
		return nil
	}
	minimum := value(reference.MinimumReferenceSize)
	if minimum == 0 {
		minimum = size
	}
	target := minimum + max(0, (n-minimum+size-1)/size)*size
	if target <= n {
		return nil
	}
	short := target - n
	unit, unitEN := "台 GPU 服务器", "GPU servers"
	if kind == "rack_scale_system" {
		unit, unitEN = "个 NVL72 整柜", "NVL72 racks"
	}
	i := issue("network", "COMPUTE_SU_DEVICE_SHORTFALL", subject,
		fmt.Sprintf("首个参考规模为 %d %s；当前 %d，补齐到 %d 还差 %d / First reference deployment uses %d %s; %d planned, add %d to reach %d", minimum, unit, n, target, short, minimum, unitEN, n, short, target), short)
	i.Severity = "info"
	i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Required: &target, Available: &n}
	return &i
}

func architectureScaleFindings(units map[string]computeUnit, ds []device) []c.KickoffPlanningIssue {
	type key struct{ group, reference string }
	counts, gpus := map[key]int{}, map[key]int{}
	references := map[key]c.KickoffEngineeringReference{}
	memberKind := map[key]string{}
	explicitEthernetAccess := map[key]bool{}
	coreCount := map[string]int{}
	for _, d := range ds {
		if networkRole(d.role) == "super_spine" {
			coreCount[value(d.groupInput.NetworkGroup)]++
		}
		u, ok := units[d.key]
		if !ok || d.kind == "compute_tray" {
			continue
		}
		k := key{u.group, u.reference.ReferenceId}
		counts[k]++
		gpus[k] += plannedGPUCount(d.model)
		references[k] = u.reference
		memberKind[k] = d.kind
		explicitEthernetAccess[k] = u.accessGroup != "" && u.pattern != "ib-rail-leaf-spine"
	}
	var issues []c.KickoffPlanningIssue
	for k, n := range counts {
		if !explicitEthernetAccess[k] {
			if finding := computeScaleShortfall(references[k], n, memberKind[k], k.group, k.reference); finding != nil {
				issues = append(issues, *finding)
			}
		}
		scale, ok := skill.ArchitectureScale(k.reference)
		if !ok {
			continue
		}
		appendFinding := func(code, message string, limit int) {
			i := issue("network", code, k.reference, message, 1)
			i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &k.group, Required: &n, Available: &limit}
			issues = append(issues, i)
		}
		if n > scale.DetailedNodes {
			code := "REFERENCE_DETAILED_WIRING_EXCEEDED"
			if n > scale.PublishedNodes {
				code = "REFERENCE_PUBLISHED_SCALE_EXCEEDED"
			}
			appendFinding(code, fmt.Sprintf("当前组 %d 节点，公开详细拓扑覆盖 %d，公开规模表覆盖 %d。请复核各 SU 互连及上联层；范围为项目适配 / %d nodes selected; detailed wiring covers %d, published counts cover %d. Review inter-SU paths and uplink tiers as a project adaptation.", n, scale.DetailedNodes, scale.PublishedNodes, n, scale.DetailedNodes, scale.PublishedNodes), scale.DetailedNodes)
		}
		if k.reference == "dgx-b200-superpod-ib" && n > 256 {
			for _, tier := range []struct{ nodes, cores int }{{512, 64}, {1024, 128}, {2048, 256}} {
				if n <= tier.nodes {
					if coreCount[k.group] < tier.cores {
						i := issue("network", "REFERENCE_CORE_TIER_CAPACITY", k.reference,
							fmt.Sprintf("下一档公布的 %d 节点方案包含 %d 台 Core，当前选择 %d 台；复核 Core 与 Spine 的端口预算及分组 / The next published %d-node tier includes %d Core switches; %d selected. Review Spine/Core port budgets and grouping.",
								tier.nodes, tier.cores, coreCount[k.group], tier.nodes, tier.cores, coreCount[k.group]), 1)
						i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &k.group, Required: &tier.cores, Available: ptr(coreCount[k.group])}
						issues = append(issues, i)
					}
					break
				}
			}
		}
		size := references[k].ScalableUnitSize
		if scale.ReviewFromSU > 0 && (n+size-1)/size >= scale.ReviewFromSU {
			i := issue("network", "REFERENCE_VENDOR_REVIEW", k.reference,
				fmt.Sprintf("本参考从 %d 个 SU 起建议厂商复核 / NVIDIA advises architecture review from %d SUs", scale.ReviewFromSU, scale.ReviewFromSU), 1)
			i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &k.group}
			issues = append(issues, i)
		}
		if gpus[k] >= 2000 {
			i := issue("network", "COMPUTE_HOST_PATH_UNVERIFIED", k.reference,
				"计划线速已计算；现场需验证 GPU–NIC 的 PCIe 协商与 CPU/NUMA 亲和，以及应用吞吐和储存服务容量 / Validate GPU–NIC PCIe negotiation, CPU/NUMA affinity, application throughput and storage service capacity on site.", 1)
			i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &k.group}
			issues = append(issues, i)
		}
	}
	sortComputeFindings(issues)
	return issues
}

type nodeCapacity struct {
	expected, assigned map[string]int64
}

func computeNodeBandwidthFindings(p c.KickoffEngineeringProposal, ds []device, pairs []pair, checkPlacement bool, site ...*c.KickoffSitePlanningConstraints) []c.KickoffPlanningIssue {
	recipes := deviceComputeRecipes(p, ds, site...)
	var requirements map[networkRequirementKey]c.KickoffSiteNetworkRequirement
	if len(site) > 0 {
		requirements = networkRequirements(site[0])
	}
	type groupKey struct {
		group, deviceGroup, plane string
		model                     uuid.UUID
	}
	type groupRates struct {
		nodes, short             int
		unplaced                 int
		minAssigned, minExpected int64
	}
	type node struct {
		device
		capacity nodeCapacity
		dual     bool
		unplaced bool
	}
	hosts := map[string]node{}
	placed := make(map[string]bool, len(ds))
	for _, d := range ds {
		placed[d.key] = d.rack != ""
		if d.kind == "rack_scale_system" || !usesGPUFabric(d.kind, d.role) ||
			(d.parent != "" && !hasAssemblyPurpose(d.externalPurposes, "compute")) {
			continue
		}
		recipe := recipes[value(d.groupInput.NetworkGroup)]
		if recipe.pattern == "" || recipe.conflict {
			continue
		}
		dual := recipe.pattern == "ethernet-dual-plane"
		modelID := d.model.ModelId
		if d.kind == "compute_tray" {
			modelID = d.referenceModelID
		}
		rule := skill.ReferenceWiringForModel(scopeComputeProposal(p, recipe), string(value(d.groupInput.Platform)), modelID)
		rates := nodeCapacity{map[string]int64{}, map[string]int64{}}
		for n, port := range deviceEndpointSlots(d, "compute") {
			lane, _, ok := computeCohort(rule, port, n, 1, 0, dual)
			if !ok || speed(port) <= 0 {
				continue
			}
			plane := "compute"
			if dual {
				plane = planeLabel(lane.plane)
			}
			rates.expected[plane] += int64(speed(port))
		}
		hosts[d.key] = node{device: d, capacity: rates, dual: dual, unplaced: checkPlacement && d.rack == ""}
	}
	seen := map[[2]string]bool{}
	for _, e := range pairs {
		h, ok := hosts[e.a]
		key := [2]string{e.a, e.pa}
		if !ok || e.plane != "compute" || seen[key] {
			continue
		}
		seen[key] = true
		plane := e.planningPlane
		if plane == "" {
			plane = "compute"
		}
		h.capacity.assigned[plane] += int64(pairRate(e))
		if checkPlacement && !placed[e.b] {
			h.unplaced = true
			hosts[e.a] = h
		}
	}
	groups := map[groupKey]groupRates{}
	for _, h := range hosts {
		planes := []string{"compute"}
		if h.dual {
			planes = []string{"A", "B", "total"}
		}
		var totalExpected, totalAssigned int64
		for _, plane := range planes {
			expected, assigned := h.capacity.expected[plane], h.capacity.assigned[plane]
			if plane == "total" {
				expected, assigned = totalExpected, totalAssigned
			} else {
				totalExpected += expected
				totalAssigned += assigned
			}
			k := groupKey{value(h.groupInput.NetworkGroup), h.group, plane, h.model.ModelRevisionId}
			g := groups[k]
			if g.nodes == 0 {
				g.minExpected, g.minAssigned = expected, assigned
			}
			g.nodes++
			g.minExpected, g.minAssigned = min(expected, g.minExpected), min(assigned, g.minAssigned)
			if assigned < expected || assigned == 0 {
				g.short++
			}
			if h.unplaced {
				g.unplaced++
			}
			groups[k] = g
		}
	}
	var out []c.KickoffPlanningIssue
	for k, v := range groups {
		// Required/Available use Gbps. Preserve fractional values in the human-readable line.
		required, available := int(math.Ceil(float64(v.minExpected)/bitsPerGb)), int(v.minAssigned/bitsPerGb)
		code, n := "COMPUTE_NODE_LINK_BUDGET", v.nodes
		if v.short > 0 {
			code, n = "COMPUTE_NODE_LINK_DEFICIT", v.short
		}
		label := k.plane
		if label == "total" {
			label = "A+B"
		}
		i := issue("network", code, strings.TrimPrefix(k.deviceGroup+"/"+label, "/"),
			fmt.Sprintf("每节点单向：目录端口 %.2f Gbps，端口配对上界最低 %.2f Gbps；%d/%d 节点接入不足 / Per node, one way: catalog %.2f Gbps, minimum paired upper bound %.2f Gbps; %d/%d nodes short.",
				float64(v.minExpected)/bitsPerGb, float64(v.minAssigned)/bitsPerGb, v.short, v.nodes,
				float64(v.minExpected)/bitsPerGb, float64(v.minAssigned)/bitsPerGb, v.short, v.nodes), n)
		if v.short == 0 {
			i.Severity = "info"
		}
		i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &k.group, GroupKeys: ptr([]string{k.deviceGroup}), Plane: &k.plane, Required: &required, Available: &available}
		if k.model != uuid.Nil {
			i.Detail.ModelRevisionId = &k.model
		}
		out = append(out, i)
		if k.plane == "total" || k.plane == "compute" {
			req := requirements[networkRequirementKey{k.group, "compute"}]
			if minimum := req.MinimumNodeAccessGbps; minimum != nil {
				msg := fmt.Sprintf("每节点或托盘单向计算接入要求 ≥ %d Gbps，最弱端点已配 %d Gbps / One-way compute access per server or tray requires ≥ %d Gbps; minimum paired access is %d Gbps", *minimum, available, *minimum, available)
				if v.unplaced > 0 {
					msg = fmt.Sprintf("有 %d 台节点或托盘涉及未落位设备，完成落位后再核查接入线速 / %d nodes or trays depend on unplaced equipment; complete placement before checking access rate", v.unplaced, v.unplaced)
				}
				check := requirementIssue("SITE_REQUIREMENT_COMPUTE_ACCESS", k.deviceGroup, msg, req, *minimum, available, available >= *minimum && v.unplaced == 0)
				if v.unplaced > 0 {
					check.Detail.Available = nil
					check.Count = v.unplaced
				}
				check.Detail.GroupKeys = ptr([]string{k.deviceGroup})
				out = append(out, check)
			}
		}
	}
	sortComputeFindings(out)
	return out
}

func sortComputeFindings(issues []c.KickoffPlanningIssue) {
	slices.SortFunc(issues, func(a, b c.KickoffPlanningIssue) int {
		return cmp.Or(cmp.Compare(value(a.Detail.NetworkGroup), value(b.Detail.NetworkGroup)),
			cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.Code, b.Code),
			cmp.Compare(value(a.Detail.ModelRevisionId).String(), value(b.Detail.ModelRevisionId).String()))
	})
}
