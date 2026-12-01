package planning

import (
	c "keel/services/api/internal/kickoffclient"
	"maps"
	"slices"
)

func (r *rack) copyOccupancy() *rack {
	next := *r
	next.front = slices.Clone(r.front)
	next.rear = slices.Clone(r.rear)
	next.frontDepth = slices.Clone(r.frontDepth)
	next.rearDepth = slices.Clone(r.rearDepth)
	next.outletsUsed = maps.Clone(r.outletsUsed)
	next.devicesByGroup = maps.Clone(r.devicesByGroup)
	next.feedLoads = maps.Clone(r.feedLoads)
	next.failoverLoads = maps.Clone(r.failoverLoads)
	return &next
}

// 需求预分配只为交换机选位提供邻近性锚点，不是最终事实。副本使用同一空间/功率规则。
func projectEndpoints(ds []device, rs []*rack, order []int, p c.KickoffPlanningPolicy) map[string]device {
	simulated := make([]*rack, 0, len(rs))
	budgets := map[*sitePowerBudget]*sitePowerBudget{}
	for _, r := range rs {
		next := r.copyOccupancy()
		next.sharedPower = nil
		for _, budget := range r.sharedPower {
			if budgets[budget] == nil {
				copy := *budget
				budgets[budget] = &copy
			}
			next.sharedPower = append(next.sharedPower, budgets[budget])
		}
		simulated = append(simulated, next)
	}
	out := map[string]device{}
	for _, index := range order {
		d := ds[index]
		if d.kind == "switch" || d.kind == "rack_scale_system" || d.parent != "" {
			continue
		}
		for _, r := range simulated {
			if r.assemblyReserved {
				continue
			}
			if start, _ := feasible(r, d, p); start > 0 {
				d.rack, d.start = r.input.ResourceKey, start
				occupy(r, d)
				out[d.key] = d
				break
			}
		}
	}
	return out
}
