package planning

import (
	"sort"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

type placementRouting struct {
	score   func(device, device) []float32
	domain  func(device) string
	canPair func(a, b device, ap, bp cm.CmdbPortTemplate, plane, technology string) bool
}

// 每个候选方案只建一次路径/位置索引；按已知范围、路径长度排序，不猜缺失距离。
func routingForPlacement(rs []*rack, in c.KickoffInteractiveInput, p c.KickoffPlanningPolicy, index *cableIndex) placementRouting {
	by := map[string]*rack{}
	for _, r := range rs {
		by[r.input.ResourceKey] = r
	}
	graph := mediumGraph(in, preferredMedium(in))
	cache := map[string]map[string]float32{}
	score := func(a, b device) []float32 {
		ar, br := by[a.rack], by[b.rack]
		score := []float32{1, 1, 1, 0}
		if ar != nil && br != nil {
			if a.rack == b.rack {
				score = []float32{0, 0, 0, 0}
				if _, upper, basis := cableRouteRange(a, b, ar, br, graph, cache, p); basis != "unknown" {
					score[3] = upper
				}
			} else {
				if value(ar.input.Site) == value(br.input.Site) && value(ar.input.Room) == value(br.input.Room) && value(ar.input.Row) != "" && value(ar.input.Row) == value(br.input.Row) {
					score[0] = 0
				}
				if _, hi, basis := cableRouteRange(a, b, ar, br, graph, cache, p); basis != "unknown" {
					score[1], score[2], score[3] = 0, 0, hi
				}
			}
		}
		return score
	}
	graphs := map[string]map[string][]pathEdge{}
	caches := map[string]map[string]map[string]float32{}
	return placementRouting{score: score, domain: func(d device) string {
		r := by[d.rack]
		if r == nil || value(r.input.FailureDomain) == "" {
			return ""
		}
		return strings.Trim(value(r.input.Site)+"/"+*r.input.FailureDomain, "/")
	}, canPair: func(a, b device, ap, bp cm.CmdbPortTemplate, plane, technology string) bool {
		e := pair{ap: ap, bp: bp, plane: plane, technology: technology}
		pairFits := func(model cm.CmdbModelRevision) bool {
			ext := Ext(model)
			medium := cableMedium(str(ext, "cable_construction"))
			if graphs[medium] == nil {
				graphs[medium] = mediumGraph(in, medium)
				caches[medium] = map[string]map[string]float32{}
			}
			ar, br := by[a.rack], by[b.rack]
			if ar != nil && br != nil && ar != br && value(ar.input.PathNode) != "" && value(br.input.PathNode) != "" {
				if _, reachable := rackPathDistance(ar, br, graphs[medium], caches[medium], p); !reachable {
					return false
				}
			}
			_, maxM, basis := cableRouteRange(a, b, ar, br, graphs[medium], caches[medium], p)
			return basis == "unknown" || number(ext, "length_m") >= maxM+p.ServiceSlackM
		}
		for _, model := range index.direct[connectorKey(value(ap.Connector), value(bp.Connector))] {
			if directCableFits(e, model, in) && pairFits(model) {
				return true
			}
		}
		if !isManagementPlane(plane) && (value(in.CablingMethod) == "aoc" || value(in.CablingMethod) == "dac") {
			return false
		}
		for _, option := range index.optical(e, a.model, b.model) {
			if opticalMethodFits(e, option.fiber, in) && pairFits(option.fiber) {
				return true
			}
		}
		return false
	}}
}

func preferredMedium(in c.KickoffInteractiveInput) string {
	switch value(in.CablingMethod) {
	case "dac":
		return "copper"
	case "aoc", "apc", "optical_transceiver":
		return "fiber"
	}
	if in.SiteConstraints != nil {
		if allowed := value(in.SiteConstraints.AllowedCableMedia); len(allowed) == 1 {
			return string(allowed[0])
		}
	}
	return ""
}

func orderSwitchesByDomain(leaves, spines []device, domain func(device) string) {
	counts := map[string][2]int{}
	for role, devices := range [][]device{leaves, spines} {
		for _, d := range devices {
			if key := domain(d); key != "" {
				n := counts[key]
				n[role]++
				counts[key] = n
			}
		}
	}
	if len(counts) == 0 {
		return
	}
	domains := make([]string, 0, len(counts))
	for k := range counts {
		domains = append(domains, k)
	}
	sort.Slice(domains, func(i, j int) bool {
		a, b := counts[domains[i]], counts[domains[j]]
		if a[0]+a[1] != b[0]+b[1] {
			return a[0]+a[1] > b[0]+b[1]
		}
		return domains[i] < domains[j]
	})
	preferred := map[string]int{}
	var load [2]int
	for _, key := range domains {
		plane := 0
		if load[1] < load[0] {
			plane = 1
		}
		preferred[key] = plane
		load[plane] += counts[key][0] + counts[key][1]
	}
	for _, original := range [][]device{leaves, spines} {
		var planes [2][]device
		var spare []device
		limits := [2]int{(len(original) + 1) / 2, len(original) / 2}
		for _, d := range original {
			if p, ok := preferred[domain(d)]; ok && len(planes[p]) < limits[p] {
				planes[p] = append(planes[p], d)
			} else {
				spare = append(spare, d)
			}
		}
		for p := range planes {
			for len(planes[p]) < limits[p] {
				planes[p] = append(planes[p], spare[0])
				spare = spare[1:]
			}
		}
		for i := range original {
			original[i] = planes[i%2][i/2]
		}
	}
}

func planeDomainIssues(group string, leaves, spines []device, routes []placementRouting, additional ...[]device) []c.KickoffPlanningIssue {
	domains := [2]map[string]bool{{}, {}}
	unknown := 0
	for _, devices := range append([][]device{leaves, spines}, additional...) {
		for i, d := range devices {
			key := ""
			if len(routes) > 0 && routes[0].domain != nil {
				key = routes[0].domain(d)
			}
			if key == "" {
				unknown++
			} else {
				domains[i%2][key] = true
			}
		}
	}
	var out []c.KickoffPlanningIssue
	if unknown > 0 {
		out = append(out, issue("network", "FAILURE_DOMAIN_UNEVALUATED", group, "部分交换机未登记现场故障域 / Some switches lack declared site failure domains", unknown))
	}
	shared := map[string]bool{}
	for key := range domains[0] {
		if domains[1][key] {
			shared[key] = true
		}
	}
	if len(shared) > 0 {
		out = append(out, issue("network", "FAILURE_DOMAIN_SHARED", group, "A/B 平面共享现场故障域 / A/B planes share a declared site failure domain: "+strings.Join(sortedStringKeys(shared), ", "), len(shared)))
	}
	return out
}
