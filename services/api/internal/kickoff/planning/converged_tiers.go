package planning

import (
	"fmt"
	"slices"

	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Size upwards: an accepted endpoint reserves real sockets for its uplinks,
// then each reserved uplink becomes exactly one request on the next tier.
// Sizing can exceed stock; the comparison to the real BOM is reported separately.
type fabricTree struct {
	reserved    map[string]map[string]bool
	peers       map[string][]c.KickoffFabricPeer
	trace       *fabricTrace
	models      []fabricChassis
	stock, used map[string]int
	placed      []*fabricChassis
	gaps        map[string]bool
}
type uplinkPort struct {
	rate   int
	copper bool
}
type fabricRequest struct {
	port   uplinkPort
	load   int64
	count  int
	origin string
}
type fabricBranch struct {
	partition, tier, owner string
	domain                 int
}
type fabricCircuit struct {
	branch fabricBranch
	port   uplinkPort
}

func (t *fabricTree) build(b skill.ConvergedBand, parts []string, needs []fabricPortNeed) {
	pending := map[fabricCircuit]int{}
	for _, part := range parts {
		owner := "management"
		if part == "hps" {
			owner = "storage"
		}
		var sides [2][]fabricRequest
		for _, n := range needs {
			if n.row.Partition == part {
				sides[n.accessSide] = append(sides[n.accessSide], fabricRequest{uplinkPort{int(n.row.SpeedBps), n.copper}, n.floor, n.row.Count, n.row.GroupKey + "/" + n.row.PortPath})
			}
		}
		// Separate chassis pools for the two documented host attachments.
		for _, req := range sides {
			t.placeTier(fabricBranch{part, "leaf", owner, 0}, b, req, pending)
		}
	}
	if b.Tiers == 3 {
		next := map[fabricCircuit]int{}
		for _, part := range parts {
			owner := "management"
			if part == "hps" {
				owner = "storage"
			}
			for domain := 1; domain <= b.Groups; domain++ {
				branch := fabricBranch{part, "spine", owner, domain}
				t.placeTier(branch, b, takeCircuits(pending, branch), next)
			}
		}
		pending = next
	}
	for domain := 1; domain <= b.Groups; domain++ {
		branch := fabricBranch{"shared", b.Shared, "management", domain}
		t.placeTier(branch, b, takeCircuits(pending, branch), nil)
	}
}
func takeCircuits(pending map[fabricCircuit]int, branch fabricBranch) []fabricRequest {
	var out []fabricRequest
	for link, n := range pending {
		if link.branch == branch {
			out = append(out, fabricRequest{link.port, int64(link.port.rate), n, branch.partition + " " + branch.tier})
		}
	}
	slices.SortFunc(out, func(a, b fabricRequest) int {
		if a.port.rate != b.port.rate {
			return b.port.rate - a.port.rate
		}
		if a.port.copper == b.port.copper {
			return 0
		}
		if a.port.copper {
			return 1
		}
		return -1
	})
	return out
}
func (t *fabricTree) placeTier(branch fabricBranch, b skill.ConvergedBand, reqs []fabricRequest, pending map[fabricCircuit]int) {
	var pool []*fabricChassis
	var peers []fabricChassis
	upper := fabricBranch{"shared", b.Shared, "management", 0}
	if branch.tier == "leaf" && b.Tiers == 3 {
		upper = fabricBranch{branch.partition, "spine", branch.owner, 0}
	}
	if pending != nil {
		for _, m := range t.models {
			if m.eligibleUpper && m.intended == upper.owner {
				peers = append(peers, m)
			}
		}
	}
	for _, req := range reqs {
		// A full chassis need only be tried once for a run of identical endpoints.
		start := 0
		if t.trace != nil {
			start = len(t.trace.links)
		}
		available := slices.Clone(pool)
		for left := req.count; left > 0; left-- {
			attach := func(s *fabricChassis) bool {
				domains := b.Groups
				if branch.tier == "spine" {
					domains = 1
				}
				ports, ok := reserveFabricEndpoint(s, req, peers, domains, pending != nil)
				if !ok {
					return false
				}
				if t.peers != nil && branch.tier == "leaf" {
					peers := t.peers[req.origin]
					if n := len(peers); n > 0 && peers[n-1].GroupKey == s.group && peers[n-1].DeviceOrdinal == s.ordinal {
						peers[n-1].Ports++
					} else {
						peers = append(peers, c.KickoffFabricPeer{GroupKey: s.group, DeviceOrdinal: s.ordinal, Ports: 1})
					}
					t.peers[req.origin] = peers
				}
				if t.trace != nil {
					end := fabricEnd{key: fmt.Sprintf("%s-%05d", s.group, s.ordinal), port: s.down}
					if branch.tier == "leaf" {
						t.trace.links = append(t.trace.links, fabricWire{host: req.origin, ordinal: req.count - left, to: end, rate: req.port.rate, partition: branch.partition})
					} else {
						key := fabricCircuit{branch, req.port}
						q := t.trace.pending[key]
						t.trace.links = append(t.trace.links, fabricWire{from: q[0].end, to: end, rate: req.port.rate, partition: q[0].partition})
						t.trace.pending[key] = q[1:]
					}
				}
				for i, p := range ports {
					parent := upper
					parent.domain = 1 + (s.uplinks-len(ports)+i)%domains
					if branch.tier == "spine" {
						parent.domain = branch.domain
					}
					key := fabricCircuit{parent, p}
					pending[key]++
					if t.trace != nil {
						t.trace.pending[key] = append(t.trace.pending[key], fabricTail{fabricEnd{key: fmt.Sprintf("%s-%05d", s.group, s.ordinal), port: s.upSlots[i]}, branch.partition})
					}
				}
				return true
			}
			served := false
			for len(available) > 0 {
				if attach(available[0]) {
					served = true
					break
				}
				available = available[1:]
			}
			if served {
				continue
			}
			// Use compatible stock first. When it is exhausted the same revision gives
			// a concrete additional quantity without pretending it exists in the BOM.
			for _, stockOnly := range []bool{true, false} {
				for _, m := range t.models {
					if branch.tier == "leaf" && m.leafPartitions != nil && !slices.Contains(m.leafPartitions, branch.partition) {
						continue
					}
					if m.intended != branch.owner || branch.tier != "leaf" && !m.eligibleUpper || stockOnly && t.used[m.group] >= t.stock[m.group] {
						continue
					}
					s := m
					s.ordinal, s.capture = t.used[m.group]+1, t.trace != nil
					s.sockets = slices.Clone(m.sockets)
					if ports := t.reserved[fmt.Sprintf("%s-%05d", s.group, s.ordinal)]; len(ports) > 0 {
						s.sockets = slices.DeleteFunc(s.sockets, func(sock fabricSocket) bool { return ports[sock.port.TemplatePath] })
					}
					s.partition, s.tier, s.domain = branch.partition, branch.tier, branch.domain
					if !attach(&s) {
						continue
					}
					t.used[s.group]++
					pool = append(pool, &s)
					available = append(available, &s)
					t.placed = append(t.placed, &s)
					served = true
					break
				}
				if served {
					break
				}
			}
			if !served {
				t.gaps[fmt.Sprintf("%s · %s 有 %d 个 %dG 接口缺少兼容的 %s／上联型号", branch.partition, req.origin, left, req.port.rate/1000000000, branch.tier)] = true
				break
			}
		}
		if t.trace != nil && branch.tier != "leaf" {
			distributeUplinks(t.trace.links[start:])
		}
	}
}

// 同一层、故障域、速率和介质内分散上联。只重排已经占用的上层物理端口。
func distributeUplinks(wires []fabricWire) {
	type sockets struct {
		ports []fabricEnd
	}
	var peers []sockets
	index := map[string]int{}
	for _, w := range wires {
		i, ok := index[w.to.key]
		if !ok {
			i = len(peers)
			index[w.to.key] = i
			peers = append(peers, sockets{})
		}
		peers[i].ports = append(peers[i].ports, w.to)
	}
	if len(peers) < 2 {
		return
	}
	used := map[string]map[int]int{}
	for i, w := range wires {
		counts := used[w.from.key]
		if counts == nil {
			counts = map[int]int{}
			used[w.from.key] = counts
		}
		best := -1
		for j, p := range peers {
			if len(p.ports) > 0 && (best < 0 || counts[j] < counts[best] || counts[j] == counts[best] && len(p.ports) > len(peers[best].ports)) {
				best = j
			}
		}
		wires[i].to = peers[best].ports[0]
		peers[best].ports = peers[best].ports[1:]
		counts[best]++
	}
}

func reserveFabricEndpoint(s *fabricChassis, r fabricRequest, peers []fabricChassis, domains int, hasParent bool) ([]uplinkPort, bool) {
	book := func(v *fabricChassis) { v.access++; v.downBps += int64(r.port.rate); v.load += r.load }
	if !hasParent || s.uplinks >= domains && s.load+r.load <= s.upBps {
		if !s.allocate(r.port.rate, r.port.copper, true) {
			return nil, false
		}
		if s.capture {
			s.down = s.last
		}
		book(s)
		return nil, true
	}
	trial := *s
	trial.sockets = slices.Clone(s.sockets)
	if !trial.allocate(r.port.rate, r.port.copper, true) {
		return nil, false
	}
	if trial.capture {
		trial.down, trial.upSlots = trial.last, nil
	}
	var reserved []uplinkPort
	for trial.uplinks < domains || trial.upBps < trial.load+r.load {
		port := commonUplink(&trial, peers)
		if port.rate == 0 || !trial.allocate(port.rate, port.copper, false) {
			return nil, false
		}
		trial.upBps += int64(port.rate)
		trial.uplinks++
		reserved = append(reserved, port)
		if trial.capture {
			trial.upSlots = append(trial.upSlots, trial.last)
		}
	}
	book(&trial)
	*s = trial
	return reserved, true
}
func commonUplink(s *fabricChassis, peers []fabricChassis) uplinkPort {
	var best uplinkPort
	for _, p := range s.sockets {
		if p.disabled || p.used != 0 {
			continue
		}
		copper := isCopperAccess(p.port)
		for _, r := range p.port.SupportedSpeedBps {
			if r <= best.rate {
				continue
			}
			for _, peer := range peers {
				if slices.ContainsFunc(peer.sockets, func(q fabricSocket) bool {
					return !q.disabled && isCopperAccess(q.port) == copper && slices.Contains(q.port.SupportedSpeedBps, r)
				}) {
					best = uplinkPort{r, copper}
					break
				}
			}
		}
	}
	return best
}
