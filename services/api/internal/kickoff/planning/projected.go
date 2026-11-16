package planning

import c "keel/services/api/internal/kickoffclient"

// 需求预分配只为交换机选位提供邻近性锚点，不是最终事实。副本使用同一空间/功率规则。
func projectEndpoints(ds []device, rs []*rack, order []int, p c.KickoffPlanningPolicy) map[string]device {
	simulated := make([]*rack, 0, len(rs))
	for _, r := range rs {
		next := *r
		next.front = append([]bool{}, r.front...)
		next.rear = append([]bool{}, r.rear...)
		next.outletsUsed = map[string]int{}
		for k, v := range r.outletsUsed {
			next.outletsUsed[k] = v
		}
		simulated = append(simulated, &next)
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
