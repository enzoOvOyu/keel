package planning

import (
	"maps"
	"slices"

	c "keel/services/api/internal/kickoffclient"
)

// A/B capacity is evaluated on the assigned circuits. With no declared PSU
// mapping, a balanced allocation remains an estimate and retains that label.
func (r *rack) deviceSupply(d device) (map[string]int, bool, bool) {
	feeds := value(d.groupInput.PsuFeeds)
	psus := int(number(Ext(d.model), "power_supply_count"))
	if len(feeds) > 0 && len(r.feedLimits) > 0 {
		count := map[string]int{}
		for _, key := range feeds {
			if _, ok := r.feedLimits[key]; !ok {
				return nil, false, false
			}
			count[key]++
		}
		return count, true, psus == 0 || psus == len(feeds)
	}
	count := map[string]int{}
	keys := slices.Sorted(maps.Keys(r.feedLimits))
	for i, key := range keys {
		if psus > 0 {
			count[key] = (psus + len(keys) - 1 - i) / len(keys)
		}
	}
	return count, false, true
}

func (r *rack) powerFits(d device, p c.KickoffPlanningPolicy) bool {
	power := value(d.power)
	for _, budget := range r.sharedPower {
		if budget.load+power > budget.limit {
			return false
		}
	}
	if limit := planningPowerLimit(r.input, p); limit != nil && r.power+power > *limit {
		return false
	}
	if len(r.feedLimits) == 0 {
		return true
	}
	sockets, assigned, applicable := r.deviceSupply(d)
	if !applicable {
		return false
	}
	for feed, limit := range r.feedLimits {
		share := power / float32(len(r.feedLimits))
		if assigned {
			share = power * float32(sockets[feed]) / float32(len(value(d.groupInput.PsuFeeds)))
		}
		if r.feedLoads[feed]+share > limit {
			return false
		}
		if maxOutlets, ok := r.outletLimits[feed]; ok && r.outletsUsed[feed]+sockets[feed] > maxOutlets {
			return false
		}
		// During failover, a single-connected device still loads its surviving
		// feed. The result reports that the device has no alternate feed.
		if cap, ok := r.failoverLimits[feed]; ok && (!assigned || sockets[feed] > 0) {
			if r.failoverLoads[feed]+power > cap {
				return false
			}
		}
	}
	return true
}

func (r *rack) addDevicePower(d device) {
	power := value(d.power)
	sockets, assigned, _ := r.deviceSupply(d)
	for feed := range r.feedLimits {
		r.outletsUsed[feed] += sockets[feed]
		share := power / float32(len(r.feedLimits))
		if assigned {
			share = power * float32(sockets[feed]) / float32(len(value(d.groupInput.PsuFeeds)))
		}
		r.feedLoads[feed] += share
		if _, ok := r.failoverLimits[feed]; ok && (!assigned || sockets[feed] > 0) {
			r.failoverLoads[feed] += power
		}
	}
	if len(r.feedLimits) > 0 && !assigned {
		r.feedEstimate = true
	}
	if len(r.failoverLimits) > 0 && assigned && len(sockets) < 2 {
		r.singleFeedDevices++
	}
	if d.power == nil {
		r.unknown++
	} else {
		r.power += power
		for _, budget := range r.sharedPower {
			budget.load += power
		}
		r.referencePower = r.referencePower || d.powerBasis == referencePowerBasis
	}
}

func rackLabel(r c.KickoffInteractiveRackResource) string {
	if value(r.DisplayName) != "" {
		return *r.DisplayName
	}
	return r.ResourceKey
}
