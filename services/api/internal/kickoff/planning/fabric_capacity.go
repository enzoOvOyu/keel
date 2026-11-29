package planning

// Parallel links between the same switches contribute to one directional
// capacity. The reverse direction has its own capacity on full-duplex media.
type fabricCapacity map[string]map[string]int64

func (f fabricCapacity) arc(from, to string, capacity int64) {
	if f[from] == nil {
		f[from] = map[string]int64{}
	}
	if f[to] == nil {
		f[to] = map[string]int64{}
	}
	f[from][to] += capacity
}

func (f fabricCapacity) connect(a, b string, capacity int64) {
	f.arc(a, b, capacity)
	f.arc(b, a, capacity)
}

// Clos paths ascend through tiers and then descend. Splitting the switch into
// two phases prevents routing through a remote Leaf to reach another Spine.
func (f fabricCapacity) connectTier(lower, upper string, capacity int64) {
	f.arc(lower+"\x00up", upper+"\x00up", capacity)
	f.arc(upper+"\x00down", lower+"\x00down", capacity)
	const unlimited int64 = 1 << 62
	for _, key := range []string{lower, upper} {
		from, to := key+"\x00up", key+"\x00down"
		if f[from][to] == 0 {
			f.arc(from, to, unlimited)
		}
	}
}

func fabricPhase(capacity map[string]int64, phase string) map[string]int64 {
	result := make(map[string]int64, len(capacity))
	for node, rate := range capacity {
		result[node+"\x00"+phase] = rate
	}
	return result
}

func (f fabricCapacity) closCapacityBetween(from, to map[string]int64) int64 {
	// A shared Leaf needs no physical uplink. Isolated leaves contribute
	// locally because they are absent from the switch-to-switch graph.
	var local int64
	for node, target := range to {
		if f[node+"\x00up"] != nil || from[node] == 0 {
			continue
		}
		local += min(from[node], target)
	}
	return local + f.capacityBetween(fabricPhase(from, "up"), fabricPhase(to, "down"))
}

type residualLink struct {
	to, reverse int
	bps         int64
}

// capacityBetween runs a max flow on the actual planned switch links. Source
// and sink maps are shared access budgets, so a remote Leaf reached through
// several Spines can only deliver its access bandwidth once.
func (f fabricCapacity) capacityBetween(from, to map[string]int64) int64 {
	if len(from) == 0 || len(to) == 0 {
		return 0
	}
	const source, sink = 0, 1
	index := make(map[string]int, len(f)+len(from)+len(to))
	get := func(key string) int {
		if n, ok := index[key]; ok {
			return n
		}
		n := len(index) + 2
		index[key] = n
		return n
	}
	for key := range f {
		get(key)
	}
	for key := range from {
		get(key)
	}
	for key := range to {
		get(key)
	}
	edges := make([][]residualLink, len(index)+2)
	add := func(a, b int, capacity int64) {
		if a == b || capacity <= 0 {
			return
		}
		edges[a] = append(edges[a], residualLink{to: b, reverse: len(edges[b]), bps: capacity})
		edges[b] = append(edges[b], residualLink{to: a, reverse: len(edges[a]) - 1})
	}
	for a, adjacent := range f {
		for b, capacity := range adjacent {
			add(index[a], index[b], capacity)
		}
	}
	var offered int64
	for key, rate := range from {
		add(source, index[key], rate)
		offered += rate
	}
	for key, rate := range to {
		add(index[key], sink, rate)
	}
	level, next := make([]int, len(edges)), make([]int, len(edges))
	queue := make([]int, 0, len(edges))
	var send func(int, int64) int64
	send = func(at int, limit int64) int64 {
		if at == sink {
			return limit
		}
		for ; next[at] < len(edges[at]); next[at]++ {
			link := &edges[at][next[at]]
			if link.bps == 0 || level[link.to] != level[at]+1 {
				continue
			}
			if n := send(link.to, min(limit, link.bps)); n > 0 {
				link.bps -= n
				edges[link.to][link.reverse].bps += n
				return n
			}
		}
		return 0
	}
	var flow int64
	for flow < offered {
		for n := range level {
			level[n] = -1
		}
		level[source] = 0
		queue = append(queue[:0], source)
		for i := 0; i < len(queue); i++ {
			for _, link := range edges[queue[i]] {
				if link.bps > 0 && level[link.to] < 0 {
					level[link.to] = level[queue[i]] + 1
					queue = append(queue, link.to)
				}
			}
		}
		if level[sink] < 0 {
			break
		}
		clear(next)
		for flow < offered {
			n := send(source, offered-flow)
			if n == 0 {
				break
			}
			flow += n
		}
	}
	return flow
}

func (f fabricCapacity) reachable(from map[string]int64) map[string]bool {
	seen := map[string]bool{}
	queue := make([]string, 0, len(from))
	for key := range from {
		seen[key] = true
		queue = append(queue, key)
	}
	for i := 0; i < len(queue); i++ {
		for peer := range f[queue[i]] {
			if !seen[peer] {
				seen[peer] = true
				queue = append(queue, peer)
			}
		}
	}
	return seen
}

func addCapacity(dst, src map[string]int64) int64 {
	var total int64
	for key, rate := range src {
		dst[key] += rate
		total += rate
	}
	return total
}
