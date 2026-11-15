package planning

import (
	c "keel/services/api/internal/kickoffclient"
)

type placementRouting func(device, device) []float32

// 每个候选方案只建一次路径/位置索引；按已知范围、路径长度排序，不猜缺失距离。
func routingForPlacement(rs []*rack, in c.KickoffInteractiveInput, p c.KickoffPlanningPolicy) placementRouting {
	by := map[string]*rack{}
	for _, r := range rs {
		by[r.input.ResourceKey] = r
	}
	graph := map[string][]pathEdge{}
	for _, e := range value(in.PathSegments) {
		graph[e.FromNode] = append(graph[e.FromNode], pathEdge{e.ToNode, e.LengthM, value(e.Media)})
		graph[e.ToNode] = append(graph[e.ToNode], pathEdge{e.FromNode, e.LengthM, value(e.Media)})
	}
	cache := map[string]map[string]float32{}
	costs := map[[2]string][]float32{}
	return func(a, b device) []float32 {
		key := [2]string{a.rack, b.rack}
		if score, ok := costs[key]; ok {
			return score
		}
		ar, br := by[a.rack], by[b.rack]
		score := []float32{1, 1, 1, 0}
		if ar != nil && br != nil {
			if a.rack == b.rack {
				score = []float32{0, 0, 0, 0}
			} else {
				if value(ar.input.Site) == value(br.input.Site) && value(ar.input.Room) == value(br.input.Room) && value(ar.input.Row) != "" && value(ar.input.Row) == value(br.input.Row) {
					score[0] = 0
				}
				if _, hi, basis := cableRouteRange(a, b, ar, br, graph, cache, p); basis != "unknown" {
					score[1], score[2], score[3] = 0, 0, hi
				}
			}
		}
		costs[key] = score
		return score
	}
}
