package fabric

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

func configurationPlanScope(plan f.FabricPlan, revision uuid.UUID, key *string) ([]uuid.UUID, []f.FabricImplementationPlan, error) {
	if plan.Implementation.CmdbRevisionId != revision {
		return nil, nil, iam.Conflict
	}
	targets := plan.Implementation.TargetAssetIds
	if plan.ScopePlans == nil || len(*plan.ScopePlans) == 0 {
		if key != nil {
			return nil, nil, iam.Missing
		}
		return targets, []f.FabricImplementationPlan{*plan.Implementation}, nil
	}
	branches := make([]f.FabricImplementationPlan, 0, len(*plan.ScopePlans))
	found := key == nil
	for _, branch := range *plan.ScopePlans {
		if branch.Implementation.CmdbRevisionId != revision {
			continue
		}
		branches = append(branches, branch.Implementation)
		if key != nil && *key == branch.ScopeKey {
			targets = branch.Implementation.TargetAssetIds
			found = true
		}
	}
	if !found {
		return nil, nil, iam.Missing
	}
	return targets, branches, nil
}

type scopedDeviceConfiguration struct {
	target         f.FabricNetworkConfiguration
	ports          map[uuid.UUID]f.FabricPortConfig
	blockedPorts   map[uuid.UUID]bool
	blockedDomains map[string]bool
}

// 共享设备的目标按稳定端口合并。只撤下发生冲突的端口或配置段，其余确认目标仍可生成。
func (d *scopedDeviceConfiguration) add(domain string, incoming f.FabricNetworkConfiguration) []string {
	if d.blockedDomains[domain] {
		return nil
	}
	if domain == "port" && incoming.Ports != nil {
		if d.ports == nil {
			d.ports = make(map[uuid.UUID]f.FabricPortConfig, len(*incoming.Ports))
			d.blockedPorts = map[uuid.UUID]bool{}
		}
		var issues []string
		for _, port := range *incoming.Ports {
			if d.blockedPorts[port.PortId] {
				continue
			}
			if old, exists := d.ports[port.PortId]; exists {
				merged, ok := mergeSharedPort(old, port)
				if !ok {
					delete(d.ports, port.PortId)
					d.blockedPorts[port.PortId] = true
					issues = append(issues, fmt.Sprintf("端口 %s 的网络目标冲突，请核对同端口的速率、聚合或 VLAN 设置", port.PortId))
					continue
				}
				port = merged
			}
			d.ports[port.PortId] = port
		}
		return issues
	}
	ok := true
	switch domain {
	case "baseline":
		d.target.Baseline, ok = mergeSharedTarget(d.target.Baseline, incoming.Baseline)
	case "roce":
		d.target.Roce, ok = mergeSharedTarget(d.target.Roce, incoming.Roce)
	case "routing":
		d.target.Routing, ok = mergeSharedRouting(d.target.Routing, incoming.Routing)
	}
	if ok {
		return nil
	}
	if d.blockedDomains == nil {
		d.blockedDomains = map[string]bool{}
	}
	d.blockedDomains[domain] = true
	return []string{"同一交换机在多个网络范围中的配置目标冲突，请核对对应设备的实施参数"}
}

func (d *scopedDeviceConfiguration) configuration() f.FabricNetworkConfiguration {
	if d == nil {
		return f.FabricNetworkConfiguration{}
	}
	out := d.target
	if len(d.ports) > 0 {
		ports := make([]f.FabricPortConfig, 0, len(d.ports))
		for _, port := range d.ports {
			ports = append(ports, port)
		}
		slices.SortFunc(ports, func(a, b f.FabricPortConfig) int {
			return slices.Compare(a.PortId[:], b.PortId[:])
		})
		out.Ports = &ports
	}
	return out
}

func mergeSharedPort(left, right f.FabricPortConfig) (f.FabricPortConfig, bool) {
	switchport := left.Switchport
	if right.Switchport != nil {
		switchport = right.Switchport
	}
	if left.Switchport != nil && right.Switchport != nil {
		l, leftErr := normalizedSwitchport(*left.Switchport)
		r, rightErr := normalizedSwitchport(*right.Switchport)
		if leftErr != nil || rightErr != nil || l.Mode != r.Mode || *l.BridgeName != *r.BridgeName ||
			!reflect.DeepEqual(l.NativeVlan, r.NativeVlan) || !reflect.DeepEqual(l.AccessVlan, r.AccessVlan) {
			return f.FabricPortConfig{}, false
		}
		if l.Mode == "trunk" {
			vlans := append(slices.Clone(*l.AllowedVlans), (*r.AllowedVlans)...)
			slices.Sort(vlans)
			vlans = slices.Compact(vlans)
			l.AllowedVlans = &vlans
		}
		switchport = &l
	}
	left.Switchport, right.Switchport = nil, nil
	out, ok := mergeSharedTarget(&left, &right)
	if !ok {
		return f.FabricPortConfig{}, false
	}
	out.Switchport = switchport
	return *out, true
}

func mergeSharedRouting(left, right *f.FabricRoutingConfig) (*f.FabricRoutingConfig, bool) {
	if left == nil || right == nil {
		return mergeSharedTarget(left, right)
	}
	base, extra := *left, *right
	base.Peers, extra.Peers = nil, nil
	base.AdvertisedIpv4Prefixes, extra.AdvertisedIpv4Prefixes = nil, nil
	base.AdvertisedIpv6Prefixes, extra.AdvertisedIpv6Prefixes = nil, nil
	out, ok := mergeSharedTarget(&base, &extra)
	if !ok {
		return nil, false
	}
	union := func(a, b *[]string) *[]string {
		if a == nil {
			return b
		}
		if b == nil {
			return a
		}
		prefixes := append(slices.Clone(*a), (*b)...)
		slices.Sort(prefixes)
		prefixes = slices.Compact(prefixes)
		return &prefixes
	}
	out.AdvertisedIpv4Prefixes = union(left.AdvertisedIpv4Prefixes, right.AdvertisedIpv4Prefixes)
	out.AdvertisedIpv6Prefixes = union(left.AdvertisedIpv6Prefixes, right.AdvertisedIpv6Prefixes)
	out.Peers = slices.Clone(left.Peers)
	byPeer := make(map[string]int, len(left.Peers))
	for i, peer := range out.Peers {
		byPeer[peer.Peer] = i
	}
	for _, peer := range right.Peers {
		if i, exists := byPeer[peer.Peer]; exists {
			merged, match := mergeSharedTarget(&out.Peers[i], &peer)
			if !match {
				return nil, false
			}
			out.Peers[i] = *merged
		} else {
			byPeer[peer.Peer] = len(out.Peers)
			out.Peers = append(out.Peers, peer)
		}
	}
	return out, true
}

func mergeSharedTarget[T any](left, right *T) (*T, bool) {
	if right == nil || reflect.DeepEqual(left, right) {
		return left, true
	}
	if left == nil {
		return right, true
	}
	var values, extra map[string]json.RawMessage
	if json.Unmarshal(jsonBytes(left), &values) != nil || json.Unmarshal(jsonBytes(right), &extra) != nil {
		return nil, false
	}
	for key, value := range extra {
		if old, filled := values[key]; filled && !slices.Equal(old, value) {
			return nil, false
		}
		values[key] = value
	}
	var out T
	if json.Unmarshal(jsonBytes(values), &out) != nil {
		return nil, false
	}
	return &out, true
}
