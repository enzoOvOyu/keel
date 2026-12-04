package provision

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

// Bind only when the runtime Linux interfaces and the frozen physical MAC set agree.
// In particular, a Bond or a VLAN can share its MAC with a physical member.
func bindObservedAttachments(ifaces []DiscoveryInterface, plans []h.ProvisionAlignmentSetting) {
	byName := map[string]*DiscoveryInterface{}
	byMAC := map[string][]string{}
	for i := range ifaces {
		v := &ifaces[i]
		byName[v.Name] = v
		if v.Kind == "ethernet" || v.Kind == "infiniband" {
			mac := v.PermanentMAC
			if mac == "" {
				mac = v.MAC
			}
			if mac != "" {
				key := strings.ToLower(mac)
				byMAC[key] = append(byMAC[key], v.Name)
			}
		}
	}
	claims := map[*DiscoveryInterface]uuid.UUID{}
	bind := func(iface *DiscoveryInterface, id uuid.UUID) {
		if prev, exists := claims[iface]; exists && prev != id {
			claims[iface] = uuid.Nil
			iface.Attachment = nil
			return
		}
		claims[iface] = id
		iface.Attachment = &id
	}
	for _, plan := range plans {
		var spec implementationNetwork
		if plan.Kind != "host_network" || json.Unmarshal([]byte(plan.Value), &spec) != nil || spec.Expected == 0 || len(spec.Members) != spec.Expected {
			continue
		}
		names := []string{}
		for _, member := range spec.Members {
			if member.Port == nil || member.MAC == nil {
				break
			}
			real := byMAC[strings.ToLower(*member.MAC)]
			if len(real) != 1 || slices.Contains(names, real[0]) {
				break
			}
			names = append(names, real[0])
			bind(byName[real[0]], *member.Port)
		}
		if len(names) != spec.Expected {
			continue
		}
		parent := names[0]
		owner := spec.Members[0].Port
		if spec.Bond {
			var bond string
			if json.Unmarshal(spec.Policy["bond_name"], &bond) != nil {
				continue
			}
			iface := byName[bond]
			if iface == nil || iface.Kind != "bond" {
				continue
			}
			members := slices.Clone(iface.Members)
			slices.Sort(members)
			slices.Sort(names)
			id, err := uuid.Parse(plan.Name)
			if err != nil || !slices.Equal(members, names) {
				continue
			}
			bind(iface, id)
			parent = bond
			owner = &id
		}
		var vlan int
		if json.Unmarshal(spec.Policy["vlan_id"], &vlan) == nil && vlan > 0 {
			var selected *DiscoveryInterface
			for i := range ifaces {
				v := &ifaces[i]
				if v.Kind == "vlan" && v.Parent == parent && v.VLAN == vlan {
					if selected != nil {
						selected = nil
						break
					}
					selected = v
				}
			}
			if selected != nil {
				bind(selected, *owner)
			}
		}
	}
}

// 用本次回采和装机交接的接线复用工作台的端口绑定规则；接口名本身不作为物理证据。
func baselinePhysicalPorts(config InstallConfig, interfaces []DiscoveryInterface) map[string]uuid.UUID {
	links := config.HostLinks
	if config.AlignmentPlan != nil && config.AlignmentPlan.Links != nil {
		links = config.AlignmentPlan.Links
	}
	var nics []h.ProvisionDiscoveredNIC
	for _, item := range interfaces {
		if (item.Kind == "ethernet" || item.Kind == "infiniband") && item.PermanentMAC != "" {
			mac := item.PermanentMAC
			nics = append(nics, h.ProvisionDiscoveredNIC{Name: item.Name, PermanentMac: &mac, Neighbors: &item.Neighbors})
		}
	}
	matched := bindImplementationNICs(implementationTarget{links: links, nics: &nics}, nil)
	result := map[string]uuid.UUID{}
	for _, binding := range matched.bindings {
		if binding.State == "matched" && binding.NicName != nil {
			result[*binding.NicName] = binding.PortId
		}
	}
	return result
}
