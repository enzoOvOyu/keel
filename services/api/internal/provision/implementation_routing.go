package provision

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
)

// 路由表属于主机附件。不同主机可重用编号，同一 Bond 的多个成员共用一张表。
func deriveHostRouting(intents []cmdb.HostAddressIntent) error {
	type allocation struct{ tables, priorities map[int]uuid.UUID }
	hosts := map[uuid.UUID]allocation{}
	for _, i := range intents {
		h, exists := hosts[i.Asset]
		if !exists {
			h = allocation{map[int]uuid.UUID{}, map[int]uuid.UUID{}}
			hosts[i.Asset] = h
		}
		reserve := func(table, priority *int) bool {
			if table == nil && priority == nil {
				return true
			}
			if table == nil || priority == nil || *table < 1 || (*table >= 253 && *table <= 255) || *priority < 1 || int64(*priority) > 4294967295 || int64(*table) > 4294967295 {
				return false
			}
			if other, ok := h.tables[*table]; ok && other != i.Attachment {
				return false
			}
			if other, ok := h.priorities[*priority]; ok && other != i.Attachment {
				return false
			}
			h.tables[*table], h.priorities[*priority] = i.Attachment, i.Attachment
			return true
		}
		if !reserve(i.RouteTable, i.RulePriority) {
			return businessFailure(422, "HOST_ROUTE_COLLISION", "同一服务器的接口路由表或优先级冲突")
		}
		for _, route := range i.FixedRouting {
			if !reserve(route.RouteTable, route.RulePriority) {
				return businessFailure(422, "HOST_ROUTE_COLLISION", "已发布的源路由与其他接口冲突")
			}
		}
	}
	slices.SortStableFunc(intents, func(a, b cmdb.HostAddressIntent) int { return bytes.Compare(a.Attachment[:], b.Attachment[:]) })
	for n := range intents {
		i := &intents[n]
		if i.RouteTable != nil || i.Purpose == "inband" || i.Purpose == "management" || i.Purpose == "oob" || i.Purpose == "storage_backend" {
			continue
		}
		h := hosts[i.Asset]
		id := 10000 + int(binary.BigEndian.Uint32(i.Attachment[:4])%20000)
		free := func(candidate int) bool {
			return (h.tables[candidate] == uuid.Nil || h.tables[candidate] == i.Attachment) &&
				(h.priorities[candidate] == uuid.Nil || h.priorities[candidate] == i.Attachment)
		}
		if preferred := computeRouteTable(*i); preferred != 0 && free(preferred) {
			id = preferred
		}
		start := id
		for !free(id) {
			id = 10000 + (id-9999)%20000
			if id == start {
				return businessFailure(422, "HOST_ROUTE_CAPACITY", "本机可分配的源路由表已用完")
			}
		}
		h.tables[id], h.priorities[id] = i.Attachment, i.Attachment
		i.RouteTable, i.RulePriority = &id, &id
	}
	return nil
}

// 此编号只用于具有明确 A/B 和 Rail 的 RoCEv2 计算端口。项目显式编号优先。
func computeRouteTable(i cmdb.HostAddressIntent) int {
	rail := strings.TrimSpace(strings.ToLower(i.Rail))
	rail = strings.TrimLeft(strings.TrimPrefix(rail, "rail"), " -_")
	n, err := strconv.Atoi(rail)
	if err != nil || n < 1 || n > 99 {
		return 0
	}
	switch strings.TrimLeft(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(i.Plane)), "plane"), " -_") {
	case "a":
		return 1100 + n
	case "b":
		return 1200 + n
	}
	return 0
}
