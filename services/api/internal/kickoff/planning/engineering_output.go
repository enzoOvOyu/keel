package planning

import (
	"encoding/json"
	"fmt"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// 这里只输出已声明/确定的工程结果。预留策略、求解参数、模板路径和映射仍在Kickoff快照。
func rackEngineering(r *rack) map[string]string {
	out := map[string]string{}
	put := func(key string, v any) {
		raw, _ := json.Marshal(v)
		if string(raw) != "null" {
			switch n := v.(type) {
			case *string:
				out[key] = *n
			default:
				out[key] = strings.Trim(string(raw), "\"")
			}
		}
	}
	put("location.site", r.input.Site)
	put("location.room", r.input.Room)
	put("location.row", r.input.Row)
	put("location.row_order", r.input.RowOrder)
	put("facility.available_u", r.input.AvailableU)
	put("facility.occupied_u", r.input.OccupiedU)
	put("facility.reserved_u", r.input.ReservedU)
	put("power.available_power_w", r.input.AvailablePowerW)
	put("power.existing_load_w", r.input.ExistingLoadW)
	put("power.reserved_power_w", r.input.ReservedPowerW)
	put("power.supply_type", r.input.PowerSupplyType)
	put("power.input_voltage_v", r.input.InputVoltageV)
	put("power.dual_feed_declared", r.input.DualFeed)
	put("power.failure_domain", r.input.FailureDomain)
	put("power.declared_feeds", r.input.Feeds)
	if r.room != nil {
		l := r.room.layout
		put("location.room_width_m", l.RoomWidthM)
		put("location.room_depth_m", l.RoomDepthM)
		put("location.cold_aisle_m", l.ColdAisleM)
		put("location.hot_aisle_m", l.HotAisleM)
		put("location.rack_gap_m", l.RackGapM)
		put("location.service_aisle_m", l.ServiceAisleM)
	}
	return out
}
func outputDeviceRole(role string) string {
	if role == "oob_switch" {
		return "oob-switch"
	}
	return role
}

// 网络用途保持冻结消费者的平面词汇，设备组另存，不拼接到用途中冒充新Fabric。
func interfacePurpose(plane, technology, intent string) string {
	if plane != "compute" {
		return plane
	}
	if technology == "infiniband" {
		return "infiniband"
	}
	if intent == "roce" {
		return "roce"
	}
	return technology
}

// 最终模块选型是Expected配置，不是已安装Physical Component，也不复制算法/模板映射。
func retainOpticSelections(devices, connections []c.KickoffPlanningRecord) {
	by := map[string]*c.KickoffInteractiveItem{}
	for _, d := range devices {
		if d.Kind == "device" && d.Item != nil {
			by[d.Label] = d.Item
			if d.Item.Attributes.Engineering != nil {
				for key := range *d.Item.Attributes.Engineering {
					if strings.HasPrefix(key, "expected.optic.") {
						delete(*d.Item.Attributes.Engineering, key)
					}
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, r := range connections {
		if r.Kind != "connection" || r.Item == nil {
			continue
		}
		attrs := r.Item.Attributes
		eng := value(attrs.Engineering)
		for _, side := range []struct{ key, owner, port string }{{"a", value(attrs.EndpointADevice), value(attrs.EndpointAPort)}, {"b", value(attrs.EndpointBDevice), value(attrs.EndpointBPort)}} {
			revision := eng["optics."+side.key+".model_revision_id"]
			if revision == "" || by[side.owner] == nil {
				continue
			}
			parent := eng["optics."+side.key+".port_name"]
			if parent == "" {
				parent = side.port
			}
			key := side.owner + "/" + parent
			if seen[key] {
				continue
			}
			seen[key] = true
			item := by[side.owner]
			if item.Attributes.Engineering == nil {
				item.Attributes.Engineering = &map[string]string{}
			}
			(*item.Attributes.Engineering)[fmt.Sprintf("expected.optic.%s.model_revision_id", parent)] = revision
		}
	}
}

// SKU合并/替换后整组选型属性一起更新，不能保留旧规格的长度、接口或速率。
func selectedCableFacts(eng map[string]string, selected cm.CmdbModelRevision, label string) {
	ext := Ext(selected)
	eng["cable.type"] = str(ext, "cable_construction")
	eng["cable.model_revision_id"] = selected.ModelRevisionId.String()
	eng["cable.model"] = label
	eng["cable.length"] = fmt.Sprint(number(ext, "length_m")) + "m"
	eng["cable.media_type"] = cableMedium(str(ext, "cable_construction"))
	delete(eng, "cable.speed")
	if rate := int64Number(ext, "aggregate_speed_bps"); rate > 0 {
		eng["cable.speed"] = fmt.Sprint(rate) + "bps"
	}
	eng["cable.connector_a_type"] = str(ext, "connector_a")
	eng["cable.connector_b_type"] = str(ext, "connector_b")
}
