package planning

import (
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"sort"
)

// 先恢复可行性，再优化长度：把挤占连续U空间的可移动小设备迁往有余量的柜，
// 只有待落位设备真正放下才接受整批移动；不放宽固定位置、空间或功率约束。
func repairPlacement(ds []device, in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, p c.KickoffPlanningPolicy) {
	for pending := range ds {
		if ds[pending].kind == "rack_scale_system" || ds[pending].parent != "" || ds[pending].rack != "" || value(ds[pending].groupInput.SameRack) || value(ds[pending].groupInput.SeparateRacks) {
			continue
		}
		for _, target := range in.Resources {
			candidate := append([]device{}, ds...)
			rs, ok := rebuildRacks(candidate, in, models, p)
			if !ok {
				return
			}
			var dest *rack
			for _, r := range rs {
				if r.input.ResourceKey == target.ResourceKey {
					dest = r
					break
				}
			}
			pos, _ := feasible(dest, candidate[pending], p)
			if pos == 0 {
				movable := []int{}
				for i, d := range candidate {
					if d.parent == "" && d.kind != "rack_scale_system" && d.rack == target.ResourceKey && d.height < candidate[pending].height && value(d.groupInput.FixedRack) == "" && d.groupInput.FixedUStart == nil && !value(d.groupInput.SameRack) && !value(d.groupInput.SeparateRacks) {
						movable = append(movable, i)
					}
				}
				sort.SliceStable(movable, func(i, j int) bool { return candidate[movable[i]].start < candidate[movable[j]].start })
				for _, i := range movable {
					d := &candidate[i]
					moved := false
					for _, r := range rs {
						if r == dest {
							continue
						}
						if start, _ := feasible(r, *d, p); start > 0 {
							d.rack, d.start = r.input.ResourceKey, start
							moved = true
							break
						}
					}
					if !moved {
						continue
					}
					rs, _ = rebuildRacks(candidate, in, models, p)
					for _, r := range rs {
						if r.input.ResourceKey == target.ResourceKey {
							dest = r
							break
						}
					}
					pos, _ = feasible(dest, candidate[pending], p)
					if pos > 0 {
						break
					}
				}
			}
			if pos > 0 {
				candidate[pending].rack, candidate[pending].start = target.ResourceKey, pos
				copy(ds, candidate)
				break
			}
		}
	}
}
