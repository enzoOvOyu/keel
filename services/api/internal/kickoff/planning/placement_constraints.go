package planning

import (
	"math"
	"slices"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

func rowScope(r c.KickoffInteractiveRackResource) string {
	return value(r.Site) + "/" + value(r.Room) + "/" + value(r.Row)
}

func rackAllowed(g c.KickoffInteractiveDeviceGroup, rack c.KickoffInteractiveRackResource) bool {
	row := value(rack.Row)
	return (value(g.FixedRack) == "" || *g.FixedRack == rack.ResourceKey) &&
		(value(g.FixedRow) == "" || *g.FixedRow == row || *g.FixedRow == rowScope(rack)) &&
		!slices.Contains(value(g.ExcludedRacks), rack.ResourceKey) &&
		!slices.Contains(value(g.ExcludedRows), row) &&
		!slices.Contains(value(g.ExcludedRows), rowScope(rack))
}

func ValidUPositions(g c.KickoffInteractiveDeviceGroup) bool {
	if g.FixedUStart == nil && g.FixedUPositions == nil {
		return true
	}
	if value(g.FixedRack) == "" || g.FixedUStart != nil && g.FixedUPositions != nil {
		return false
	}
	positions := value(g.FixedUPositions)
	if g.FixedUStart != nil {
		positions = []float32{*g.FixedUStart}
	} else if len(positions) != g.Quantity {
		return false
	}
	seen := map[float32]bool{}
	for _, u := range positions {
		if u < 1 || math.Mod(float64(u)*2, 1) != 0 || seen[u] {
			return false
		}
		seen[u] = true
	}
	return true
}

// Copy only candidate values compatible with the pinned project and explicit
// input. These values constrain the draft solver, not the saved user inputs.
func ApplyPlacementConstraints(in c.KickoffInteractiveInput, p c.KickoffEngineeringProposal) (c.KickoffInteractiveInput, []c.KickoffPlanningIssue) {
	in.DeviceGroups = slices.Clone(in.DeviceGroups)
	groups := map[string]int{}
	racks := map[string]bool{}
	rows := map[string]bool{}
	for i, g := range in.DeviceGroups {
		groups[g.GroupKey] = i
	}
	for _, rack := range in.Resources {
		racks[rack.ResourceKey] = true
		rows[value(rack.Row)] = true
		rows[rowScope(rack)] = true
	}
	var issues []c.KickoffPlanningIssue
	applied := map[int]bool{}
	flag := func(code, subject, message string) {
		issues = append(issues, issue("placement", code, subject, message, 1))
	}
	for _, rule := range value(p.PlacementConstraints) {
		i, ok := groups[rule.GroupKey]
		if !ok || rule.SourceIndex < 0 || rule.SourceIndex >= len(in.Constraints) || strings.TrimSpace(in.Constraints[rule.SourceIndex]) == "" {
			flag("PLACEMENT_CONSTRAINT_UNRESOLVED", rule.GroupKey, "文字落位限制无法对应当前设备组或输入行 / Placement text could not be linked to a saved line and device group")
			continue
		}
		g := in.DeviceGroups[i]
		if contradicts(g.FixedRack, rule.FixedRack) || contradicts(g.FixedRow, rule.FixedRow) ||
			contradicts(g.SameRack, rule.SameRack) || contradicts(g.SeparateRacks, rule.SeparateRacks) ||
			contradicts(g.FixedUStart, rule.FixedUStart) ||
			(g.FixedUPositions != nil && rule.FixedUPositions != nil && !slices.Equal(*g.FixedUPositions, *rule.FixedUPositions)) {
			flag("PLACEMENT_CONSTRAINT_CONFLICT", g.GroupKey, "文字落位限制与已指定的工程条件冲突，保留明确填写的条件 / Text placement conflicts with explicit engineering input")
			continue
		}
		if rule.FixedRack != nil {
			g.FixedRack = rule.FixedRack
		}
		if rule.FixedRow != nil {
			g.FixedRow = rule.FixedRow
		}
		if rule.FixedUStart != nil {
			g.FixedUStart = rule.FixedUStart
		}
		if rule.FixedUPositions != nil {
			g.FixedUPositions = rule.FixedUPositions
		}
		if rule.SameRack != nil {
			g.SameRack = rule.SameRack
		}
		if rule.SeparateRacks != nil {
			g.SeparateRacks = rule.SeparateRacks
		}
		g.ExcludedRacks = mergeExclusions(g.ExcludedRacks, rule.ExcludedRacks)
		g.ExcludedRows = mergeExclusions(g.ExcludedRows, rule.ExcludedRows)
		if value(g.FixedRack) != "" && !racks[*g.FixedRack] || value(g.FixedRow) != "" && !rows[*g.FixedRow] ||
			slices.ContainsFunc(value(g.ExcludedRacks), func(key string) bool { return !racks[key] }) ||
			slices.ContainsFunc(value(g.ExcludedRows), func(row string) bool { return row == "" || !rows[row] }) ||
			!ValidUPositions(g) || value(g.SameRack) && value(g.SeparateRacks) ||
			g.AssetType == "rack_scale_system" && (g.FixedUStart != nil || g.FixedUPositions != nil || value(g.SameRack) || value(g.SeparateRacks)) {
			flag("PLACEMENT_CONSTRAINT_UNRESOLVED", g.GroupKey, "文字中的机柜、排、U 位或分组条件无法应用，请在落位限制中具体指定 / Specify valid rack, row, U positions or grouping in the placement editor")
			continue
		}
		if !slices.ContainsFunc(in.Resources, func(r c.KickoffInteractiveRackResource) bool { return rackAllowed(g, r) }) {
			flag("PLACEMENT_CONSTRAINT_CONFLICT", g.GroupKey, "文字限制与固定位置交集为空，保留明确填写的条件 / Text constraint leaves no position compatible with explicit input")
			continue
		}
		in.DeviceGroups[i] = g
		if !applied[rule.SourceIndex] {
			flag("PLACEMENT_TEXT_APPLIED", g.GroupKey, "落位计算已采用："+in.Constraints[rule.SourceIndex]+" / Placement calculation used: "+in.Constraints[rule.SourceIndex])
		}
		applied[rule.SourceIndex] = true
	}
	for n, line := range in.Constraints {
		if applied[n] {
			continue
		}
		lower := strings.ToLower(line)
		if !(strings.Contains(lower, "机柜") || strings.Contains(lower, "u位") || strings.Contains(lower, "u 位") ||
			strings.Contains(lower, "rack") || strings.Contains(lower, "u position")) {
			continue
		}
		if strings.Contains(lower, "固定") || strings.Contains(lower, "只能") || strings.Contains(lower, "禁止") ||
			strings.Contains(lower, "必须") || strings.Contains(lower, "must") || strings.Contains(lower, "fixed") || strings.Contains(lower, "exclude") {
			flag("PLACEMENT_CONSTRAINT_UNRESOLVED", "工程输入", "尚有落位约束未应用 / Placement input was not applied: "+line)
		}
	}
	return in, issues
}

func contradicts[T comparable](a, b *T) bool { return a != nil && b != nil && *a != *b }

func mergeExclusions(current, requested *[]string) *[]string {
	if requested == nil {
		return current
	}
	merged := slices.Clone(value(current))
	for _, key := range *requested {
		if !slices.Contains(merged, key) {
			merged = append(merged, key)
		}
	}
	return &merged
}
