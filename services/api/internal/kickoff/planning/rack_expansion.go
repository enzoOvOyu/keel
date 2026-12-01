package planning

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// Estimate additions against the remaining devices and the actual occupied plan.
// The trial cabinet inherits the declared usable space and supply of its reference.
func rackExpansionFinding(ds []device, racks []*rack, in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, policy c.KickoffPlanningPolicy) *c.KickoffPlanningIssue {
	var pending []device
	for _, d := range ds {
		g := d.groupInput
		if d.rack == "" && d.parent == "" && d.kind != "rack_scale_system" && d.height > 0 && d.power != nil &&
			value(g.FixedRack) == "" && g.FixedUStart == nil && !value(g.SameRack) {
			pending = append(pending, d)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	slices.SortStableFunc(pending, func(a, b device) int {
		if *a.power != *b.power {
			if *a.power > *b.power {
				return -1
			}
			return 1
		}
		if a.height > b.height {
			return -1
		}
		if a.height < b.height {
			return 1
		}
		return 0
	})
	groups := []string{}
	load := float32(0)
	for _, d := range pending {
		load += *d.power
		if !slices.Contains(groups, d.group) {
			groups = append(groups, d.group)
		}
	}
	slices.Sort(groups)

	// Use each distinct declared cabinet configuration once, including its row
	// constraints and power zones. Simulated loads never reach the saved plan.
	base, _ := makeRacks(in, models, policy)
	seen := map[string]bool{}
	budgetIDs := map[*sitePowerBudget]int{}
	var best, powerBlocked, rackBlocked *c.KickoffPlanningIssue
	var leastShortfall float32
	for idx, r := range racks {
		if r.assemblyReserved || r.input.AvailablePowerW == nil || len(r.input.AvailableU) == 0 ||
			policy.RequireNMinusOne && (len(r.failoverLimits) == 0 || r.feedBaselineUnknown) {
			continue
		}
		trial := base[idx].copyOccupancy()
		trial.depthM = r.depthM
		prototype := trial.input
		prototype.ResourceKey = ""
		trial.input.ResourceKey = ""
		prototype.RackCiId, prototype.DisplayName, prototype.PathNode, prototype.RowOrder, prototype.SourceCiRevision, prototype.SourceReadAt = nil, nil, nil, nil, nil, nil
		// A new cabinet cannot take a named cabinet's place or prove a new power feed.
		prototype.FailureDomain = nil
		profile, _ := json.Marshal(prototype)
		key := string(profile)
		for _, budget := range r.sharedPower {
			if budgetIDs[budget] == 0 {
				budgetIDs[budget] = len(budgetIDs) + 1
			}
			key += fmt.Sprint("/", budgetIDs[budget])
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		trial.sharedPower = nil

		count, oversized := 1, false
		current := trial.copyOccupancy()
		for _, d := range pending {
			if !rackAllowed(d.groupInput, trial.input) || (trial.depthM > 0 && value(d.model.Specification.DepthMm) > trial.depthM*1000) {
				count = 0
				break
			}
			start, _ := feasible(current, d, policy)
			if start == 0 || value(d.groupInput.SeparateRacks) && current.devicesByGroup[d.group] > 0 {
				start, _ = feasible(trial, d, policy)
				if start == 0 {
					// The declared U space fits, but even an empty cabinet cannot supply one device.
					slot, _ := bestSlot(trial, d)
					oversized = slot > 0
					count = 0
					break
				}
				current = trial.copyOccupancy()
				count++
			}
			d.start = start
			occupy(current, d)
			if value(d.groupInput.SeparateRacks) {
				if current.devicesByGroup == nil {
					current.devicesByGroup = map[string]int{}
				}
				if current.devicesByGroup[d.group] == 0 {
					current.devicesByGroup[d.group] = 1
				}
			}
		}
		room := value(r.input.Room)
		if room == "" {
			room = rackLabel(r.input)
		}
		detail := &c.KickoffPlanningIssueDetail{GroupKeys: &groups, RackKeys: ptr([]string{r.input.ResourceKey}), ModelRevisionId: r.input.ModelRevisionId}
		if count == 0 {
			if oversized {
				finding := issue("placement", "RACK_EXPANSION_SUPPLY_REQUIRED", room, "同规格空柜的供电、回路或插座无法承载待落位设备，请核对更高供电规格的柜位 / An empty cabinet of this type cannot supply the remaining equipment. Review cabinets with suitable power, feeds and outlets.", len(pending))
				finding.Detail = detail
				rackBlocked = &finding
			}
			continue
		}
		var shortfall float32
		for _, budget := range r.sharedPower {
			shortfall = max(shortfall, budget.load+load-budget.limit)
		}
		if shortfall > 0 {
			if powerBlocked == nil || shortfall < leastShortfall {
				power := demandKW(float64(shortfall))
				msg := fmt.Sprintf("机房共享供电至少缺 %s kW，请先补足共享容量 / Room shared supply is short by at least %s kW. Increase the available room supply first.", power, power)
				finding := issue("placement", "RACK_EXPANSION_SHARED_POWER_SHORTFALL", room, msg, len(pending))
				finding.Detail = detail
				powerBlocked, leastShortfall = &finding, shortfall
			}
			continue
		}
		if best == nil || count < best.Count {
			msg := fmt.Sprintf("建议增加 %d 个同规格机柜，可容纳 %d 台待落位设备 / Add %d cabinets of the same specification to accommodate %d unplaced devices", count, len(pending), count, len(pending))
			finding := issue("placement", "RACK_EXPANSION_RECOMMENDED", room, msg, count)
			finding.Detail = detail
			best = &finding
		}
	}
	if best != nil {
		return best
	}
	if powerBlocked != nil {
		return powerBlocked
	}
	return rackBlocked
}
