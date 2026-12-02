package provision

import (
	"net/netip"
	"slices"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

type hostAttachmentKey struct{ target, connection uuid.UUID }

type workbenchAddressOptions struct {
	scope           *h.ProvisionImplementationAddressScope
	pinned          map[addressSlot]string
	reviewedDomains map[uuid.UUID]bool
}

func addressFamily(raw string) string {
	p, err := netip.ParsePrefix(raw)
	if err != nil {
		return ""
	}
	if p.Addr().Is4() {
		return "ipv4"
	}
	return "ipv6"
}

func addressScopePorts(scope h.ProvisionImplementationAddressScope, groups []h.ProvisionImplementationGroup, inputs map[uuid.UUID][]h.ProvisionImplementationNetworkInput) (map[hostAttachmentKey]bool, error) {
	pos := slices.IndexFunc(groups, func(g h.ProvisionImplementationGroup) bool { return g.Name == scope.GroupName })
	if pos < 0 || scope.Purpose == "" || !scope.AddressFamily.Valid() {
		return nil, iam.Invalid
	}
	ports := map[hostAttachmentKey]bool{}
	for _, id := range groups[pos].TargetIds {
		for _, n := range inputs[id] {
			if n.Purpose == scope.Purpose && n.Group == scope.NetworkGroup && n.AllowAddress {
				ports[hostAttachmentKey{id, n.ConnectionId}] = true
			}
		}
	}
	return ports, nil
}

func reviewedAddresses(scope h.ProvisionImplementationAddressScope, ports map[hostAttachmentKey]bool, allocated []h.ProvisionImplementationAddressAllocation) h.ProvisionImplementationAddressPreview {
	rows := make([]h.ProvisionImplementationAddressAllocation, 0, len(ports))
	found := map[hostAttachmentKey]bool{}
	missing := map[string]int{}
	for _, row := range allocated {
		key := hostAttachmentKey{row.TargetId, row.ConnectionId}
		fam := value(row.AddressFamily)
		if fam == "" {
			fam = addressFamily(value(row.Cidr))
		}
		if !ports[key] || fam != string(scope.AddressFamily) {
			continue
		}
		rows = append(rows, row)
		found[key] = true
		if value(row.IssueCode) == "prefix_exhausted" {
			missing[value(row.SubnetCidr)]++
		}
	}
	for port := range ports {
		if !found[port] {
			rows = append(rows, h.ProvisionImplementationAddressAllocation{TargetId: port.target, ConnectionId: port.connection, Status: "unmapped"})
		}
	}
	slices.SortFunc(rows, func(a, b h.ProvisionImplementationAddressAllocation) int {
		if c := strings.Compare(a.TargetId.String(), b.TargetId.String()); c != 0 {
			return c
		}
		if c := strings.Compare(a.ConnectionId.String(), b.ConnectionId.String()); c != 0 {
			return c
		}
		return strings.Compare(value(a.Cidr), value(b.Cidr))
	})
	scope.Digest = nil
	// 绑定完整范围的 IP 与路由，而非一页结果。再次读取同一 IP 的已分配状态不改变实施内容。
	complete := len(rows) > 0
	assignments := make([]h.ProvisionImplementationAddressAllocation, 0, len(rows))
	for _, r := range rows {
		if r.Status == "conflict" || r.Cidr == nil {
			complete = false
			break
		}
		r.Status = ""
		r.InterfaceId = nil
		r.Reason = nil
		assignments = append(assignments, r)
	}
	if complete {
		digest := fingerprintJSON(assignments)
		scope.Digest = &digest
	}
	out := h.ProvisionImplementationAddressPreview{Review: &scope, Allocations: rows, Total: len(rows)}
	if len(missing) > 0 {
		out.Shortages = &missing
	}
	return out
}

func addressNetworkInputs(targets map[uuid.UUID]implementationTarget) map[uuid.UUID][]h.ProvisionImplementationNetworkInput {
	networks := make(map[uuid.UUID][]h.ProvisionImplementationNetworkInput, len(targets))
	for _, t := range implementationInputs(targets) {
		networks[t.TargetId] = t.Networks
	}
	return networks
}

func addressRuleSpecificity(rule h.ProvisionImplementationAddressRule) int {
	n := 0
	if rule.Plane != nil {
		n++
	}
	if rule.Rail != nil {
		n++
	}
	return n
}

// 只在同一已发布 Fabric、用途、网络组和 VLAN 内继承唯一前缀。单机地址不是无 VLAN 时的组网证据。
func inheritAddressSubnet(g h.ProvisionImplementationGroup, members []addressAttachment, scope h.ProvisionImplementationAddressScope, refs map[string][]cmdb.HostPrefixRef, add func(addressAttachment, h.ProvisionImplementationAddressRule) error) error {
	type boundary struct {
		fabric uuid.UUID
		vlan   int
	}
	candidates := map[boundary]cmdb.HostPrefixRef{}
	ambiguous := map[boundary]bool{}
	fam := string(scope.AddressFamily)
	matches := func(a addressAttachment) bool {
		return a.network.Purpose == scope.Purpose && a.network.Group == scope.NetworkGroup && a.vlan > 0 && a.link.FabricId != nil
	}
	for _, a := range members {
		if !matches(a) {
			continue
		}
		key := boundary{*a.link.FabricId, a.vlan}
		for _, raw := range a.network.PublishedCidrs {
			if addressFamily(raw) != fam {
				continue
			}
			options := refs[raw]
			if len(options) != 1 {
				ambiguous[key] = true
				continue
			}
			if prior, ok := candidates[key]; ok && prior != options[0] {
				ambiguous[key] = true
			}
			candidates[key] = options[0]
		}
	}
	for _, a := range members {
		if !matches(a) {
			continue
		}
		key := boundary{*a.link.FabricId, a.vlan}
		ref, ok := candidates[key]
		if !ok || ambiguous[key] {
			continue
		}
		if slices.ContainsFunc(values(g.AddressRules), func(r h.ProvisionImplementationAddressRule) bool {
			return attachmentScope(a, r) && (r.AddressFamily == nil || string(*r.AddressFamily) == fam)
		}) {
			continue
		}
		family := h.ProvisionImplementationAddressRuleAddressFamily(fam)
		if err := add(a, h.ProvisionImplementationAddressRule{Purpose: scope.Purpose, NetworkGroup: scope.NetworkGroup, AddressFamily: &family, AddressDomainId: ref.Domain, PrefixId: ref.Prefix}); err != nil {
			return err
		}
	}
	return nil
}
