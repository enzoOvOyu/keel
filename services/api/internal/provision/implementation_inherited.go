package provision

import (
	"encoding/json"
	"github.com/google/uuid"
	"maps"
	"net/netip"
	"slices"
	"strings"

	h "keel/services/api/internal/platform/httpapi"
)

func inheritedImplementationSteps(target implementationTarget, group h.ProvisionImplementationGroup) ([]h.ProvisionImplementationStep, []string) {
	var steps []h.ProvisionImplementationStep
	var blocked []string
	target.settings, blocked = mergeImplementationAddresses(target, group)
	// 先安装已批准软件，再配置网络和 RDMA，最后核验运行版本。
	order := []string{"driver_package", "software_package", "timezone", "service_state", "host_network", "host_roce_version", "host_roce"}
	for _, kind := range order {
		seen := map[string]bool{}
		for _, setting := range target.settings {
			if string(setting.Kind) != kind || seen[setting.Name] {
				continue
			}
			seen[setting.Name] = true
			label := setting.Name
			if kind == "driver_package" || kind == "software_package" {
				if i := slices.IndexFunc(group.Packages, func(p h.ProvisionImplementationPackage) bool { return p.Name == setting.Name }); i >= 0 {
					if group.Packages[i].Version != setting.Value {
						blocked = append(blocked, "组软件包与已发布版本冲突："+label)
					}
					continue
				}
			}
			if kind == "service_state" {
				if i := slices.IndexFunc(group.Services, func(unit h.ProvisionImplementationService) bool {
					return strings.TrimSuffix(unit.Name, ".service") == strings.TrimSuffix(setting.Name, ".service")
				}); i >= 0 {
					if group.Services[i].Active != (setting.Value == "active") {
						blocked = append(blocked, "组服务状态与已发布目标冲突："+label)
					}
					continue
				}
			}
			for _, link := range target.links {
				if link.LocalPortId != nil && link.LocalPortId.String() == setting.Name {
					if link.LocalPortName != nil {
						label = *link.LocalPortName
					}
					if strings.HasPrefix(kind, "host_roce") && link.PermanentMac == nil {
						blocked = append(blocked, "已发布 RoCE 目标缺少现场 MAC 绑定："+label)
					}
					break
				}
			}
			if kind == "host_network" {
				var spec implementationNetwork
				if json.Unmarshal([]byte(setting.Value), &spec) != nil || len(spec.Members) != spec.Expected || slices.ContainsFunc(spec.Members, func(member implementationMember) bool {
					return member.MAC == nil || *member.MAC == "" || member.Port == nil
				}) {
					blocked = append(blocked, "已发布网络目标缺少完整的端口与 MAC 绑定："+label)
				}
			}
			steps = append(steps, h.ProvisionImplementationStep{Kind: kind, Arguments: []string{setting.Name, setting.Value}, Readback: []string{label}})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(target.versions)) {
		steps = append(steps, h.ProvisionImplementationStep{Kind: "runtime_version", Arguments: []string{name, target.versions[name]}, Readback: []string{name}})
	}
	return steps, blocked
}

type implementationMember struct {
	MAC  *string    `json:"mac"`
	Port *uuid.UUID `json:"port_id"`
}

type implementationNetwork struct {
	Policy      map[string]json.RawMessage `json:"policy"`
	Members     []implementationMember     `json:"members"`
	Expected    int                        `json:"expected_members"`
	Bond        bool                       `json:"planned_bond"`
	Compute     bool                       `json:"roce_compute,omitempty"`
	RouteProbes []implementationRouteProbe `json:"route_probes,omitempty"`
}

func mergeImplementationAddresses(target implementationTarget, group h.ProvisionImplementationGroup) ([]h.ProvisionAlignmentSetting, []string) {
	settings := slices.Clone(target.settings)
	var blocked []string
	for _, address := range group.Addresses {
		if address.TargetId != target.id {
			continue
		}
		i := slices.IndexFunc(target.links, func(l h.ProvisionHostLink) bool { return implementationAttachment(target, l, address.ConnectionId) })
		if i < 0 {
			blocked = append(blocked, "补录地址的规划连接已不在当前发布范围："+address.ConnectionId.String())
			continue
		}
		link := target.links[i]
		key := address.ConnectionId.String()
		index := slices.IndexFunc(settings, func(s h.ProvisionAlignmentSetting) bool { return s.Kind == "host_network" && s.Name == key })
		network := implementationNetwork{Policy: map[string]json.RawMessage{}, Members: []implementationMember{{MAC: link.PermanentMac, Port: link.LocalPortId}}, Expected: 1}
		if index >= 0 && json.Unmarshal([]byte(settings[index].Value), &network) != nil {
			blocked = append(blocked, "无法读取已发布网络参数："+key)
			continue
		}
		if network.Policy == nil {
			network.Policy = map[string]json.RawMessage{}
		}
		var addresses []h.ProvisionImplementationAddress
		if raw := network.Policy["addresses"]; len(raw) > 0 && json.Unmarshal(raw, &addresses) != nil {
			blocked = append(blocked, "无法读取已发布地址："+key)
			continue
		}
		ip, _ := netip.ParsePrefix(address.Cidr)
		existingIndex := slices.IndexFunc(addresses, func(a h.ProvisionImplementationAddress) bool {
			existing, _ := netip.ParsePrefix(a.Cidr)
			return existing.Addr().BitLen() == ip.Addr().BitLen()
		})
		if existingIndex >= 0 {
			existing := addresses[existingIndex]
			existingIP, err := netip.ParsePrefix(existing.Cidr)
			// 地址计划发布后会作为本批次的上游输入重新读取。同一配置只消费一次。
			if err == nil && existingIP == ip && value(existing.Gateway) == value(address.Gateway) &&
				sameRouteTable(existing.RouteTable, address.RouteTable) && sameRouteTable(existing.RulePriority, address.RulePriority) &&
				value(existing.SourceCidr) == value(address.SourceCidr) {
				continue
			}
			blocked = append(blocked, "此端口已有同地址族的发布地址，补录不能覆盖："+key)
			continue
		}
		if address.Gateway != nil {
			duplicate := false
			for _, setting := range settings {
				if setting.Kind != "host_network" || setting.Name == key {
					continue
				}
				var other implementationNetwork
				if json.Unmarshal([]byte(setting.Value), &other) != nil {
					continue
				}
				var bindings []h.ProvisionImplementationAddress
				if json.Unmarshal(other.Policy["addresses"], &bindings) != nil {
					continue
				}
				for _, binding := range bindings {
					prefix, _ := netip.ParsePrefix(binding.Cidr)
					if binding.Gateway != nil && prefix.Addr().BitLen() == ip.Addr().BitLen() && sameRouteTable(binding.RouteTable, address.RouteTable) {
						duplicate = true
						break
					}
				}
			}
			if duplicate {
				blocked = append(blocked, "该设备的同地址族路由表已有发布网关："+key)
				continue
			}
		}
		var originals []json.RawMessage
		_ = json.Unmarshal(network.Policy["addresses"], &originals)
		addition, _ := json.Marshal(address)
		originals = append(originals, addition)
		network.Policy["addresses"], _ = json.Marshal(originals)
		raw, _ := json.Marshal(network)
		step := h.ProvisionAlignmentSetting{Kind: "host_network", Name: key, Value: string(raw)}
		if index < 0 {
			settings = append(settings, step)
		} else {
			settings[index] = step
		}
	}
	return settings, blocked
}

func addInheritedRoute(t implementationTarget, address h.ProvisionImplementationAddress) (implementationTarget, bool) {
	for i, s := range t.settings {
		if s.Kind != "host_network" || s.Name != address.ConnectionId.String() {
			continue
		}
		var spec map[string]json.RawMessage
		var policy map[string]json.RawMessage
		var rows []map[string]json.RawMessage
		if json.Unmarshal([]byte(s.Value), &spec) != nil || json.Unmarshal(spec["policy"], &policy) != nil || json.Unmarshal(policy["addresses"], &rows) != nil {
			continue
		}
		for _, r := range rows {
			var cidr string
			if json.Unmarshal(r["cidr"], &cidr) != nil || cidr != address.Cidr {
				continue
			}
			for k, v := range map[string]any{"gateway": address.Gateway, "source_cidr": address.SourceCidr, "route_table": address.RouteTable, "rule_priority": address.RulePriority} {
				if len(r[k]) != 0 && string(r[k]) != "null" {
					continue
				}
				raw, _ := json.Marshal(v)
				if string(raw) != "null" {
					r[k] = raw
				}
			}
			policy["addresses"], _ = json.Marshal(rows)
			spec["policy"], _ = json.Marshal(policy)
			raw, _ := json.Marshal(spec)
			t.settings = slices.Clone(t.settings)
			t.settings[i].Value = string(raw)
			return t, true
		}
	}
	return t, false
}

func sameRouteTable(left, right *int) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func implementationAttachment(target implementationTarget, link h.ProvisionHostLink, id uuid.UUID) bool {
	return link.ConnectionId == id || link.BondId != nil && *link.BondId == id && link.BondOwnerId != nil && *link.BondOwnerId == target.asset
}

func implementationBondReady(target implementationTarget, id uuid.UUID) bool {
	for _, setting := range target.settings {
		if setting.Kind != "host_network" || setting.Name != id.String() {
			continue
		}
		var network implementationNetwork
		var name string
		if json.Unmarshal([]byte(setting.Value), &network) == nil && json.Unmarshal(network.Policy["bond_name"], &name) == nil && name != "" {
			return true
		}
	}
	return false
}

var implementationPackageAliases = map[string][]string{
	"gpu_driver": {"nvidia-driver"}, "cuda_toolkit": {"cuda-toolkit"}, "nccl": {"libnccl2"},
	"dcgm": {"datacenter-gpu-manager"}, "container_runtime": {"containerd", "containerd.io"},
	"container_toolkit": {"nvidia-container-toolkit"}, "doca": {"doca-runtime", "doca-ofed"},
	"ofed": {"mlnx-ofed", "mlnx-ofed-kernel-dkms"}, "ucx": {"libucx0"}, "mpi": {"openmpi-bin"},
	"nvme_cli": {"nvme-cli"}, "multipath_tools": {"multipath-tools"}, "nfs_client": {"nfs-common"},
	"chrony": {"chrony"}, "lldpd": {"lldpd"},
}

// 组内补录只对还没有发布同组件安装包的主机生效。
func componentAlreadyReleased(target implementationTarget, pkg h.ProvisionImplementationPackage) bool {
	if pkg.Component == nil {
		return false
	}
	for _, setting := range target.settings {
		if setting.Kind != "driver_package" && setting.Kind != "software_package" {
			continue
		}
		for _, name := range implementationPackageAliases[*pkg.Component] {
			if setting.Name == name || strings.HasPrefix(setting.Name, name+"-") {
				return true
			}
		}
	}
	return false
}
