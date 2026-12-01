package planning

import (
	"sort"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// 先恢复可行性，再优化长度：把挤占连续U空间的可移动小设备迁往有余量的柜，
// 只有待落位设备真正放下才接受整批移动；不放宽固定位置、空间或功率约束。
func repairPlacement(ds []device, rs []*rack, in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, p c.KickoffPlanningPolicy) []*rack {
	by := map[string]*rack{}
	empty := map[string]*rack{}
	members := map[string][]int{}
	for i := range ds {
		d := &ds[i]
		if d.kind == "rack_scale_system" || d.parent != "" || d.rack != "" || d.height <= 0 || value(d.groupInput.SameRack) || value(d.groupInput.SeparateRacks) {
			continue
		}
		if len(by) == 0 {
			base, _ := makeRacks(in, models, p)
			for n, r := range rs {
				by[r.input.ResourceKey] = r
				base[n].sharedPower = nil
				empty[r.input.ResourceKey] = base[n]
			}
			for n, m := range ds {
				if m.rack != "" && m.parent == "" && m.kind != "rack_scale_system" {
					members[m.rack] = append(members[m.rack], n)
				}
			}
		}
		for _, target := range in.Resources {
			key := target.ResourceKey
			r := by[key]
			if r.assemblyReserved || value(d.groupInput.FixedRack) != "" && value(d.groupInput.FixedRack) != key || value(d.groupInput.FixedRow) != "" && value(d.groupInput.FixedRow) != value(r.input.Row) {
				continue
			}
			if start, _ := feasible(r, *d, p); start > 0 {
				d.rack, d.start = key, start
				occupy(r, *d)
				members[key] = append(members[key], i)
				break
			}
			// Even evacuating the entire rack cannot satisfy this fixed constraint.
			if start, _ := feasible(empty[key], *d, p); start == 0 {
				continue
			}
			movable := []int{}
			for _, n := range members[key] {
				v := ds[n]
				if v.height < d.height && value(v.groupInput.FixedRack) == "" && v.groupInput.FixedUStart == nil && !value(v.groupInput.SameRack) && !value(v.groupInput.SeparateRacks) {
					movable = append(movable, n)
				}
			}
			sort.SliceStable(movable, func(a, b int) bool { return ds[movable[a]].start < ds[movable[b]].start })
			receivers := map[string]*rack{}
			moves := map[int]device{}
			for _, n := range movable {
				v := ds[n]
				for _, other := range rs {
					otherKey := other.input.ResourceKey
					if otherKey == key {
						continue
					}
					dest := receivers[otherKey]
					if dest == nil {
						local := *other
						local.sharedPower = nil
						dest = &local
					}
					start, _ := feasible(dest, v, p)
					if start == 0 {
						continue
					}
					if receivers[otherKey] == nil {
						dest = dest.copyOccupancy()
						receivers[otherKey] = dest
					}
					v.rack, v.start = otherKey, start
					occupy(dest, v)
					moves[n] = v
					break
				}
				if _, ok := moves[n]; !ok {
					continue
				}
				trial := empty[key].copyOccupancy()
				for _, idx := range members[key] {
					if _, moved := moves[idx]; !moved {
						occupy(trial, ds[idx])
					}
				}
				start, _ := feasible(trial, *d, p)
				if start == 0 {
					continue
				}
				candidate := append([]device(nil), ds...)
				for idx, moved := range moves {
					candidate[idx] = moved
				}
				candidate[i].rack, candidate[i].start = key, start
				rebuilt, ok := rebuildRacks(candidate, in, models, p)
				if !ok {
					continue
				}
				left := members[key][:0]
				for _, idx := range members[key] {
					if moved, ok := moves[idx]; ok {
						members[moved.rack] = append(members[moved.rack], idx)
					} else {
						left = append(left, idx)
					}
				}
				copy(ds, candidate)
				rs = rebuilt
				members[key] = append(left, i)
				for _, updated := range rs {
					by[updated.input.ResourceKey] = updated
				}
				break
			}
			if d.rack != "" {
				break
			}
		}
	}
	return rs
}
