package fabric

import (
	"net/netip"
	"slices"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
)

type computeRoutingScope struct {
	ports []uuid.UUID
	leaf  bool
}

func computeRoutingScopes(plan f.FabricPlan, revision uuid.UUID, selected map[uuid.UUID]bool) map[uuid.UUID]computeRoutingScope {
	out := map[uuid.UUID]computeRoutingScope{}
	if plan.ScopePlans == nil {
		return out
	}
	for _, branch := range *plan.ScopePlans {
		scope, impl := branch.Scope, branch.Implementation
		if scope == nil || scope.Purpose != "gpu_compute" || impl.CmdbRevisionId != revision || impl.ScopedPortIds == nil || impl.DomainScopes == nil {
			continue
		}
		leaves := map[uuid.UUID]bool{}
		for _, group := range scope.NetworkGroups {
			if group.Role != nil && planningComputeTier(*group.Role) == "leaf" {
				for _, asset := range group.AssetIds {
					leaves[asset] = true
				}
			}
		}
		for _, asset := range (*impl.DomainScopes)["roce"] {
			if !selected[asset] {
				continue
			}
			current := out[asset]
			current.ports = append(current.ports, (*impl.ScopedPortIds)[asset.String()]...)
			current.leaf = current.leaf || leaves[asset]
			out[asset] = current
		}
	}
	return out
}

// 地址目标通过现场端口名与固定计算范围的稳定端口相交。管理、环回及
// 配置为交换端口的目标不参与三层转发，显式工程值优先。
func applyComputeRoutingScope(config f.FabricNetworkConfiguration, scope computeRoutingScope, names map[uuid.UUID]string) f.FabricNetworkConfiguration {
	if config.Addressing != nil && len(scope.ports) > 0 {
		routed := make(map[string]bool, len(scope.ports))
		for _, id := range scope.ports {
			if name := names[id]; name != "" {
				routed[name] = true
			}
		}
		if config.Ports != nil {
			for _, p := range *config.Ports {
				if p.Switchport != nil {
					delete(routed, names[p.PortId])
				}
			}
		}
		addresses := slices.Clone(*config.Addressing)
		for i := range addresses {
			a := &addresses[i]
			if a.Ipv4Forwarding == nil && a.Purpose == "interface" && routed[a.InterfaceName] && slices.ContainsFunc(a.Addresses, ipv4Prefix) {
				enabled := true
				a.Ipv4Forwarding = &enabled
			}
		}
		config.Addressing = &addresses
	}
	if r := config.Routing; scope.leaf && r != nil && r.EbgpMultipathRelax == nil && (r.EcmpPaths == nil || *r.EcmpPaths > 1) {
		var firstASN int
		for _, peer := range r.Peers {
			if peer.RemoteAsn == r.LocalAsn {
				continue
			}
			if firstASN == 0 {
				firstASN = peer.RemoteAsn
			} else if firstASN != peer.RemoteAsn {
				next := *r
				enabled := true
				next.EbgpMultipathRelax = &enabled
				config.Routing = &next
				break
			}
		}
	}
	return config
}

func ipv4Prefix(raw string) bool {
	p, err := netip.ParsePrefix(raw)
	return err == nil && p.Addr().Is4()
}
