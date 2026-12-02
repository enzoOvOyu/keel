package provision

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

// 把现场网卡与冻结的规划端口对应。资产限定在同一台服务器；机内端口顺序、Linux 名和 PCI 序号均不能证明接线。
func bindImplementationNICs(t implementationTarget, manual []h.ProvisionNICSelection) implementationTarget {
	t.links = slices.Clone(t.links)
	t.settings = slices.Clone(t.settings)
	t.bindings = nil
	type endpoint struct{ device, port string }
	peerKeys := map[endpoint][]int{}
	expected := map[endpoint]bool{}
	peerAssets := map[string]map[uuid.UUID]bool{}
	for _, l := range t.links {
		device := strings.ToLower(value(l.PeerName))
		if peerAssets[device] == nil {
			peerAssets[device] = map[uuid.UUID]bool{}
		}
		peerAssets[device][l.PeerAssetId] = true
		if device != "" && value(l.PeerPortName) != "" && l.LocalPortId != nil && implementationNetworkPurpose(l) != "oob" {
			expected[endpoint{device, value(l.PeerPortName)}] = true
		}
	}
	byMAC := map[string][]int{}
	observed := map[int]map[endpoint]bool{}
	for i, nic := range values(t.nics) {
		if mac := strings.ToLower(value(nic.PermanentMac)); mac != "" {
			byMAC[mac] = append(byMAC[mac], i)
		}
		for _, peer := range values(nic.Neighbors) {
			for _, port := range []string{peer.Port, value(peer.Description)} {
				if port != "" {
					k := endpoint{strings.ToLower(peer.System), port}
					if expected[k] && len(peerAssets[k.device]) == 1 {
						if observed[i] == nil {
							observed[i] = map[endpoint]bool{}
						}
						observed[i][k] = true
					}
					if !slices.Contains(peerKeys[k], i) {
						peerKeys[k] = append(peerKeys[k], i)
					}
				}
			}
		}
	}
	bootPorts := map[uuid.UUID]bool{}
	for _, p := range t.bootPaths {
		if len(p.MACs) == 0 || slices.ContainsFunc(p.MACs, func(v string) bool { return strings.EqualFold(v, t.bootMAC) }) {
			bootPorts[p.TargetPortID] = true
		}
	}
	selected := map[uuid.UUID]string{}
	for _, v := range manual {
		if v.TargetId == t.id {
			selected[v.PortId] = strings.ToLower(v.PermanentMac)
		}
	}
	byPort := map[uuid.UUID]h.ProvisionNICBinding{}
	claims := map[int]map[uuid.UUID]bool{}
	for _, l := range t.links {
		if l.LocalPortId == nil || implementationNetworkPurpose(l) == "oob" {
			continue
		}
		id := *l.LocalPortId
		b := h.ProvisionNICBinding{PortId: id, State: "unmatched"}
		if t.nics == nil {
			b.State = "awaiting_inventory"
			byPort[id] = b
			continue
		}
		index := -1
		claim := func(found []int, basis h.ProvisionNICBindingBasis, mandatory bool) {
			if len(found) == 0 && !mandatory {
				return
			}
			if len(found) != 1 {
				b.State = "conflict"
				return
			}
			i := found[0]
			if claims[i] == nil {
				claims[i] = map[uuid.UUID]bool{}
			}
			claims[i][id] = true
			if index >= 0 && index != i {
				b.State = "conflict"
				return
			}
			if index < 0 {
				index = i
				b.Basis = &basis
			}
		}
		if mac := strings.ToLower(value(l.PermanentMac)); mac != "" {
			claim(byMAC[mac], "permanent_mac", true)
		}
		if len(bootPorts) == 1 && bootPorts[id] && t.bootMAC != "" {
			claim(byMAC[strings.ToLower(t.bootMAC)], "boot_port", false)
		}
		device := strings.ToLower(value(l.PeerName))
		if device != "" && len(peerAssets[device]) == 1 {
			claim(peerKeys[endpoint{device, value(l.PeerPortName)}], "lldp", false)
		}
		if mac := selected[id]; mac != "" {
			claim(byMAC[mac], "operator", true)
		}
		// 即使 MAC 正确，现场口若连到了另一条规划链路的明确对端也不能下发。
		if peers := observed[index]; len(peers) > 0 && device != "" && len(peerAssets[device]) == 1 && value(l.PeerPortName) != "" &&
			(len(peers) != 1 || !peers[endpoint{device, value(l.PeerPortName)}]) {
			b.State = "conflict"
		}
		if index >= 0 && b.State != "conflict" {
			nic := (*t.nics)[index]
			if nic.PermanentMac != nil && len(byMAC[strings.ToLower(value(nic.PermanentMac))]) == 1 {
				b.State = "matched"
				b.NicName = &nic.Name
				b.PermanentMac = nic.PermanentMac
			}
		}
		if old, ok := byPort[id]; ok && (old.State == "conflict" || old.State == "matched" && (b.State != "matched" || value(old.PermanentMac) != value(b.PermanentMac))) {
			b.State = "conflict"
		}
		byPort[id] = b
	}
	for _, ports := range claims {
		if len(ports) > 1 {
			for id := range ports {
				b := byPort[id]
				b.State = "conflict"
				byPort[id] = b
			}
		}
	}
	for _, id := range slices.SortedFunc(maps.Keys(byPort), func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }) {
		b := byPort[id]
		if b.State != "matched" {
			b.NicName = nil
			b.PermanentMac = nil
			b.Basis = nil
			byPort[id] = b
		}
		t.bindings = append(t.bindings, b)
	}
	for i, l := range t.links {
		if l.LocalPortId != nil {
			if b, ok := byPort[*l.LocalPortId]; ok && b.State != "awaiting_inventory" {
				t.links[i].PermanentMac = b.PermanentMac
			}
		}
	}
	for i, s := range t.settings {
		var doc map[string]json.RawMessage
		if s.Kind != "host_network" && s.Kind != "host_roce" && s.Kind != "host_roce_version" || json.Unmarshal([]byte(s.Value), &doc) != nil {
			continue
		}
		changed := false
		bindMAC := func(m map[string]json.RawMessage, id uuid.UUID) {
			if b, ok := byPort[id]; ok && b.State != "awaiting_inventory" {
				m["mac"], _ = json.Marshal(b.PermanentMac)
				changed = true
			}
		}
		if s.Kind == "host_network" {
			var members []map[string]json.RawMessage
			if json.Unmarshal(doc["members"], &members) != nil {
				continue
			}
			for _, m := range members {
				var id uuid.UUID
				if json.Unmarshal(m["port_id"], &id) == nil {
					bindMAC(m, id)
				}
			}
			if changed {
				doc["members"], _ = json.Marshal(members)
			}
		} else if id, err := uuid.Parse(s.Name); err == nil {
			bindMAC(doc, id)
		}
		if changed {
			raw, _ := json.Marshal(doc)
			t.settings[i].Value = string(raw)
		}
	}
	return t
}

func validateNICSelections(group h.ProvisionImplementationGroup, targets map[uuid.UUID]implementationTarget) error {
	selected := values(group.PortBindings)
	seen := map[[2]uuid.UUID]bool{}
	for _, v := range selected {
		key := [2]uuid.UUID{v.TargetId, v.PortId}
		if seen[key] || !slices.Contains(group.TargetIds, v.TargetId) {
			return invalidPortSelection()
		}
		seen[key] = true
	}
	for _, id := range group.TargetIds {
		if !slices.ContainsFunc(selected, func(v h.ProvisionNICSelection) bool { return v.TargetId == id }) {
			continue
		}
		t := bindImplementationNICs(targets[id], selected)
		for _, v := range selected {
			if v.TargetId == id && !slices.ContainsFunc(t.bindings, func(b h.ProvisionNICBinding) bool {
				return b.PortId == v.PortId && b.State == "matched" && strings.EqualFold(value(b.PermanentMac), v.PermanentMac)
			}) {
				return invalidPortSelection()
			}
		}
	}
	return nil
}
func invalidPortSelection() error {
	return businessFailure(422, "HOST_NIC_BINDING_CONFLICT", "请选择本台服务器已采集且与规划端口唯一对应的物理网卡")
}
