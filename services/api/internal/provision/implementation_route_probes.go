package provision

import (
	"encoding/json"
	"net/netip"
	"slices"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

type implementationRouteProbe struct {
	Source      netip.Addr `json:"source"`
	Destination netip.Addr `json:"destination"`
}

type computeRouteLane struct {
	fabric             uuid.UUID
	group, plane, rail string
	family             int
}

type computeRouteEndpoint struct {
	host uuid.UUID
	ip   netip.Prefix
}

type computeRouteCandidates struct {
	subnets []netip.Prefix
	hosts   map[netip.Prefix][]computeRouteEndpoint
}

type computeRouteSource struct {
	config  *implementationNetwork
	address netip.Prefix
	host    uuid.UUID
	lane    computeRouteLane
	gateway bool
}

// Use addresses from the compiled plan, including inherited allocations. The
// index keeps at most two hosts per subnet and considers a bounded set of
// distinct subnets for each source. Verification does not grow as a mesh.
func addComputeRouteProbes(nodes []h.ProvisionImplementationNode) {
	type compiledNetwork struct {
		asset    uuid.UUID
		step     *h.ProvisionImplementationStep
		settings []h.ProvisionAlignmentSetting
		configs  []implementationNetwork
	}
	var batches []compiledNetwork
	var sources []computeRouteSource
	lanes := map[computeRouteLane]*computeRouteCandidates{}
	for i := range nodes {
		node := &nodes[i]
		for j := range node.Steps {
			step := &node.Steps[j]
			if step.Kind != "host_network_batch" || len(step.Arguments) < 2 {
				continue
			}
			var settings []h.ProvisionAlignmentSetting
			var links []h.ProvisionHostLink
			if json.Unmarshal([]byte(step.Arguments[0]), &settings) != nil || json.Unmarshal([]byte(step.Arguments[1]), &links) != nil {
				continue
			}
			attachment := map[string]h.ProvisionHostLink{}
			for _, link := range links {
				if link.RoceVersion == nil || *link.RoceVersion != 2 || implementationNetworkPurpose(link) != "gpu_compute" ||
					value(link.Plane) == "" || (link.FabricId == nil && value(link.NetworkGroup) == "") {
					continue
				}
				id := link.ConnectionId
				if link.BondId != nil && link.BondOwnerId != nil && *link.BondOwnerId == node.AssetId {
					id = *link.BondId
				}
				attachment[id.String()] = link
			}
			configs := make([]implementationNetwork, len(settings))
			for k, setting := range settings {
				link, ok := attachment[setting.Name]
				cfg := &configs[k]
				if !ok || json.Unmarshal([]byte(setting.Value), cfg) != nil {
					continue
				}
				var addresses []h.ProvisionImplementationAddress
				if json.Unmarshal(cfg.Policy["addresses"], &addresses) != nil {
					continue
				}
				for _, address := range addresses {
					ip, err := netip.ParsePrefix(address.Cidr)
					if err != nil {
						continue
					}
					lane := computeRouteLane{group: value(link.NetworkGroup), plane: value(link.Plane), rail: value(link.Rail), family: ip.Addr().BitLen()}
					if link.FabricId != nil {
						lane.fabric = *link.FabricId
					}
					candidates := lanes[lane]
					if candidates == nil {
						candidates = &computeRouteCandidates{hosts: map[netip.Prefix][]computeRouteEndpoint{}}
						lanes[lane] = candidates
					}
					subnet := ip.Masked()
					hosts := candidates.hosts[subnet]
					if len(hosts) == 0 {
						candidates.subnets = append(candidates.subnets, subnet)
					}
					if len(hosts) < 2 && !slices.ContainsFunc(hosts, func(peer computeRouteEndpoint) bool { return peer.host == node.AssetId }) {
						candidates.hosts[subnet] = append(hosts, computeRouteEndpoint{node.AssetId, ip})
					}
					if address.RouteTable != nil {
						sources = append(sources, computeRouteSource{cfg, ip, node.AssetId, lane, value(address.Gateway) != ""})
					}
				}
			}
			batches = append(batches, compiledNetwork{node.AssetId, step, settings, configs})
		}
	}
	for _, source := range sources {
		candidates := lanes[source.lane]
		add := func(subnet netip.Prefix) bool {
			for _, peer := range candidates.hosts[subnet] {
				if peer.host == source.host || peer.ip.Addr() == source.address.Addr() {
					continue
				}
				source.config.RouteProbes = append(source.config.RouteProbes, implementationRouteProbe{source.address.Addr(), peer.ip.Addr()})
				return true
			}
			return false
		}
		add(source.address.Masked())
		if source.gateway {
			for _, subnet := range candidates.subnets[:min(3, len(candidates.subnets))] {
				if !source.address.Contains(subnet.Addr()) && add(subnet) {
					break
				}
			}
		}
	}
	for _, batch := range batches {
		changed := false
		for i, cfg := range batch.configs {
			if len(cfg.RouteProbes) > 0 {
				batch.settings[i].Value = jsonText(cfg)
				changed = true
			}
		}
		if changed {
			batch.step.Arguments[0] = jsonText(batch.settings)
			identifyStep(batch.asset, batch.step)
		}
	}
}
