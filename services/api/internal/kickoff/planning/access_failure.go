package planning

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

type uplinkBudget struct {
	total   int64
	largest pair
}

func (u *uplinkBudget) add(e pair) {
	rate := pairRate(e)
	u.total += int64(rate)
	// Stable port identities break ties when several physical links have the same rate.
	if u.largest.a == "" || rate > pairRate(u.largest) || (rate == pairRate(u.largest) && cmp.Or(strings.Compare(e.pa, u.largest.pa), strings.Compare(e.b, u.largest.b), strings.Compare(e.pb, u.largest.pb)) < 0) {
		u.largest = e
	}
}

// Each failure is evaluated against the intact planned edges. Already isolated
// nodes have no edge to lose. Shared uplink capacity is not host throughput.
func addFailureCases(reviews map[string]*c.KickoffComputeAccessReview, leaves map[string]string, leafHosts map[string]map[string]int64, hostRate map[string]int64, uplinks map[string]uplinkBudget) {
	type loss struct{ lost, remaining int }
	type failureSet map[string]*c.KickoffLeafFailure
	byGroup := map[string]failureSet{}
	for _, leaf := range slices.Sorted(maps.Keys(leafHosts)) {
		group := leaves[leaf]
		bands := map[loss]int{}
		f := c.KickoffLeafFailure{}
		for host, removed := range leafHosts[leaf] {
			left := hostRate[host] - removed
			if removed == 0 {
				continue
			}
			if left == 0 {
				f.DisconnectedNodes++
			} else {
				f.DegradedNodes++
			}
			bands[loss{int(removed / bitsPerGb), int(left / bitsPerGb)}]++
		}
		var signature strings.Builder
		for _, b := range slices.SortedFunc(maps.Keys(bands), func(a, b loss) int { return cmp.Or(cmp.Compare(b.lost, a.lost), cmp.Compare(a.remaining, b.remaining)) }) {
			f.Losses = append(f.Losses, c.KickoffNodeRateLoss{LostGbps: b.lost, RemainingGbps: b.remaining, Nodes: bands[b]})
			fmt.Fprintf(&signature, "%d/%d/%d;", b.lost, b.remaining, bands[b])
		}
		if len(f.Losses) == 0 {
			continue
		}
		if byGroup[group] == nil {
			byGroup[group] = failureSet{}
		}
		key := signature.String()
		if same := byGroup[group][key]; same != nil {
			same.LeafKeys = append(same.LeafKeys, leaf)
		} else {
			f.LeafKeys = []string{leaf}
			byGroup[group][key] = &f
		}
	}
	for group, entries := range byGroup {
		cases := make([]c.KickoffLeafFailure, 0, len(entries))
		for _, f := range entries {
			cases = append(cases, *f)
		}
		slices.SortFunc(cases, func(a, b c.KickoffLeafFailure) int {
			return cmp.Or(cmp.Compare(b.DisconnectedNodes, a.DisconnectedNodes), cmp.Compare(b.DegradedNodes, a.DegradedNodes), cmp.Compare(b.Losses[0].LostGbps, a.Losses[0].LostGbps), strings.Compare(a.LeafKeys[0], b.LeafKeys[0]))
		})
		reviews[group].LeafFailures = &cases
	}
	for _, leaf := range slices.Sorted(maps.Keys(uplinks)) {
		r := reviews[leaves[leaf]]
		if r == nil || len(leafHosts[leaf]) == 0 {
			continue
		}
		b := uplinks[leaf]
		lost, total := pairRate(b.largest)/bitsPerGb, int(b.total/bitsPerGb)
		if old := r.CriticalUplink; old != nil && int64(lost)*int64(old.LostGbps+old.RemainingGbps) <= int64(old.LostGbps)*int64(total) {
			continue
		}
		r.CriticalUplink = &c.KickoffUplinkFailure{LeafKey: leaf, LeafPort: b.largest.pa, SpineKey: b.largest.b, SpinePort: b.largest.pb, LostGbps: lost, RemainingGbps: total - lost}
	}
}
