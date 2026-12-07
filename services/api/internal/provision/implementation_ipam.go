package provision

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	k "keel/services/api/internal/kickoffclient"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

type addressSlot struct{ target, attachment, domain, prefix uuid.UUID }
type addressAttachment struct {
	target  implementationTarget
	network h.ProvisionImplementationNetworkInput
	link    h.ProvisionHostLink
	vlan    int
	fixed   []h.ProvisionImplementationAddress
}
type addressRequest struct {
	group int
}

func attachmentScope(a addressAttachment, rule h.ProvisionImplementationAddressRule) bool {
	n := a.network
	return n.Purpose == rule.Purpose && n.Group == rule.NetworkGroup && (rule.Plane == nil || value(n.Plane) == *rule.Plane) && (rule.Rail == nil || value(n.Rail) == *rule.Rail)
}

func hostAddressNumber(name string) uint32 {
	split := strings.LastIndexByte(name, '-')
	if split < 0 {
		return 0
	}
	n, err := strconv.ParseUint(name[split+1:], 10, 32)
	if err != nil {
		return 0
	}
	return uint32(n)
}

func (a addressAttachment) intent(rule h.ProvisionImplementationAddressRule) cmdb.HostAddressIntent {
	i := cmdb.HostAddressIntent{Target: a.target.id, Asset: a.target.asset, Attachment: a.network.ConnectionId, Domain: rule.AddressDomainId, Prefix: rule.PrefixId, Purpose: implementationNetworkPurpose(a.link), Start: rule.StartAddress, Gateway: rule.Gateway, SourceCIDR: rule.SourceCidr, RouteTable: rule.RouteTable, RulePriority: rule.RulePriority, VLAN: a.vlan, Bond: a.link.BondId != nil && *a.link.BondId == a.network.ConnectionId}
	i.NodeName, i.NodeNumber = a.target.label, hostAddressNumber(a.target.label)
	if i.Purpose == "gpu_compute" && a.link.RoceVersion != nil && *a.link.RoceVersion == 2 {
		i.ComputeUnit, i.Plane, i.Rail = value(a.link.Unit), value(a.network.Plane), value(a.network.Rail)
	}
	if rule.AddressFamily != nil {
		i.Family = string(*rule.AddressFamily)
	}
	if rule.SubnetBy != nil {
		var boundary []string
		switch *rule.SubnetBy {
		case "vlan":
			if a.vlan > 0 {
				boundary = []string{fmt.Sprint(a.vlan)}
			}
		case "plane":
			if v := value(a.network.Plane); v != "" {
				boundary = []string{v}
			}
		case "rail":
			if v := value(a.network.Rail); v != "" {
				boundary = []string{v}
			}
		case "plane_rail":
			if plane, rail := value(a.network.Plane), value(a.network.Rail); plane != "" && rail != "" {
				boundary = []string{plane, rail}
			}
		}
		if len(boundary) == 0 {
			i.SegmentIssue = "本接口缺少按所选边界划分子网所需的信息：" + string(*rule.SubnetBy)
		} else {
			identity, _ := json.Marshal([]any{a.link.FabricId, a.network.Purpose, a.network.Group, *rule.SubnetBy, boundary})
			i.Segment = string(identity)
		}
	}
	if a.link.LocalPortId != nil {
		i.Port = *a.link.LocalPortId
	}
	if len(a.fixed) > 0 {
		i.FixedRouting = make(map[netip.Addr]cmdb.HostAddressRouting, len(a.fixed))
	}
	for _, v := range a.fixed {
		i.Fixed = append(i.Fixed, v.Cidr)
		if ip, err := netip.ParsePrefix(v.Cidr); err == nil {
			i.FixedRouting[ip.Addr()] = cmdb.HostAddressRouting{Gateway: v.Gateway, SourceCIDR: v.SourceCidr, RouteTable: v.RouteTable, RulePriority: v.RulePriority}
		}
	}
	return i
}
func groupAttachments(g h.ProvisionImplementationGroup, targets map[uuid.UUID]implementationTarget, networks map[uuid.UUID][]h.ProvisionImplementationNetworkInput) ([]addressAttachment, error) {
	var out []addressAttachment
	fixed := map[hostAttachmentKey][]h.ProvisionImplementationAddress{}
	for _, v := range g.Addresses {
		k := hostAttachmentKey{v.TargetId, v.ConnectionId}
		fixed[k] = append(fixed[k], v)
	}
	for _, id := range g.TargetIds {
		t, ok := targets[id]
		if !ok {
			return nil, iam.Missing
		}
		links := map[uuid.UUID]h.ProvisionHostLink{}
		for _, link := range t.links {
			k := link.ConnectionId
			if link.BondId != nil && link.BondOwnerId != nil && *link.BondOwnerId == t.asset {
				k = *link.BondId
			}
			if _, exists := links[k]; !exists {
				links[k] = link
			}
		}
		released := map[string][]h.ProvisionImplementationAddress{}
		for _, v := range t.settings {
			if v.Kind != "host_network" {
				continue
			}
			var item struct {
				Policy struct {
					Addresses []h.ProvisionImplementationAddress `json:"addresses"`
				} `json:"policy"`
			}
			if err := json.Unmarshal([]byte(v.Value), &item); err != nil {
				return nil, err
			}
			released[v.Name] = item.Policy.Addresses
		}
		for _, n := range networks[id] {
			if !n.AllowAddress {
				continue
			}
			link, ok := links[n.ConnectionId]
			if !ok {
				return nil, iam.Missing
			}
			a := addressAttachment{target: t, network: n, link: link}
			if n.VlanId != nil {
				a.vlan = *n.VlanId
			}
			a.fixed = append(slices.Clone(released[n.ConnectionId.String()]), fixed[hostAttachmentKey{id, n.ConnectionId}]...)
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *Service) implementationAddresses(r *http.Request, targets map[uuid.UUID]implementationTarget, groups []h.ProvisionImplementationGroup, key uuid.UUID, blockedDomains map[uuid.UUID]bool, opts workbenchAddressOptions, networks map[uuid.UUID][]h.ProvisionImplementationNetworkInput) ([]h.ProvisionImplementationGroup, []h.ProvisionImplementationAddressAllocation, []uuid.UUID, error) {
	commit := blockedDomains != nil
	out := slices.Clone(groups)
	attachments := make([][]addressAttachment, len(groups))
	var rawCIDRs []string
	for n, g := range groups {
		out[n].Addresses = slices.Clone(g.Addresses)
		var err error
		attachments[n], err = groupAttachments(g, targets, networks)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, a := range attachments[n] {
			for _, v := range a.fixed {
				rawCIDRs = append(rawCIDRs, v.Cidr)
			}
		}
	}
	refsByCIDR := map[string][]cmdb.HostPrefixRef{}
	p := iam.Current(r)
	if len(rawCIDRs) > 0 {
		if s.HostAddressPrefixes == nil {
			return nil, nil, nil, iam.Unavailable
		}
		slices.Sort(rawCIDRs)
		var err error
		refsByCIDR, err = s.HostAddressPrefixes(r.Context(), *p, slices.Compact(rawCIDRs))
		if err != nil {
			return nil, nil, nil, err
		}
	}
	var intents []cmdb.HostAddressIntent
	var base uuid.UUID

	requests := map[addressSlot]addressRequest{}
	rows := []h.ProvisionImplementationAddressAllocation{}
	add := func(index int, a addressAttachment, rule h.ProvisionImplementationAddressRule) error {
		i := a.intent(rule)
		if base != uuid.Nil && base != a.target.revision {
			return businessFailure(409, "MIXED_PLANNING_REVISION", "本批次的设备使用了不同的规划修订")
		}
		base = a.target.revision
		slot := addressSlot{i.Target, i.Attachment, i.Domain, i.Prefix}
		if cidr := opts.pinned[slot]; cidr != "" && !slices.Contains(i.Fixed, cidr) {
			i.Fixed = append(i.Fixed, cidr)
		}
		if _, ok := requests[slot]; ok {
			return businessFailure(422, "OVERLAPPING_ADDRESS_RULE", "同一设备附件匹配了重复的地址规则")
		}
		intents = append(intents, i)
		requests[slot] = addressRequest{index}
		return nil
	}
	for gi, g := range groups {
		rules := values(g.AddressRules)
		netRules := map[[2]string][]int{}
		found := make([]bool, len(rules))
		for j, rule := range rules {
			if rule.AddressDomainId == uuid.Nil || rule.PrefixId == uuid.Nil || rule.Purpose == "" || rule.AddressFamily != nil && !rule.AddressFamily.Valid() || rule.SubnetBy != nil && (!rule.SubnetBy.Valid() || rule.AddressFamily == nil) {
				return nil, nil, nil, iam.Invalid
			}
			index := [2]string{rule.Purpose, rule.NetworkGroup}
			netRules[index] = append(netRules[index], j)
		}
		for _, a := range attachments[gi] {
			candidates := netRules[[2]string{a.network.Purpose, a.network.Group}]
			best := map[string]int{}
			for _, j := range candidates {
				rule := rules[j]
				if !attachmentScope(a, rule) {
					continue
				}
				found[j] = true
				if rule.AddressFamily != nil {
					f := string(*rule.AddressFamily)
					best[f] = max(best[f], addressRuleSpecificity(rule))
				}
			}
			for _, j := range candidates {
				rule := rules[j]
				if !attachmentScope(a, rule) || rule.AddressFamily != nil && addressRuleSpecificity(rule) < best[string(*rule.AddressFamily)] {
					continue
				}
				if err := add(gi, a, rule); err != nil {
					return nil, nil, nil, err
				}
			}
		}
		if slices.Contains(found, false) {
			return nil, nil, nil, businessFailure(422, "ADDRESS_SCOPE_EMPTY", "本组没有符合所选网络、平面和 Rail 的主机接口")
		}
		reviews := slices.Clone(values(g.AddressReviews))
		if opts.scope != nil && opts.scope.GroupName == g.Name {
			reviews = append(reviews, *opts.scope)
		}
		for _, review := range reviews {
			if err := inheritAddressSubnet(g, attachments[gi], review, refsByCIDR, func(a addressAttachment, rule h.ProvisionImplementationAddressRule) error {
				slot := addressSlot{a.target.id, a.network.ConnectionId, rule.AddressDomainId, rule.PrefixId}
				if _, exists := requests[slot]; exists {
					return nil
				}
				return add(gi, a, rule)
			}); err != nil {
				return nil, nil, nil, err
			}
		}
		for _, a := range attachments[gi] {
			for _, v := range a.fixed {
				candidates := refsByCIDR[v.Cidr]
				match := slices.ContainsFunc(candidates, func(ref cmdb.HostPrefixRef) bool {
					_, ok := requests[addressSlot{a.target.id, a.network.ConnectionId, ref.Domain, ref.Prefix}]
					return ok
				})
				if !match {
					match = slices.ContainsFunc(values(g.AddressRules), func(rule h.ProvisionImplementationAddressRule) bool {
						return rule.AddressFamily != nil && string(*rule.AddressFamily) == addressFamily(v.Cidr) && attachmentScope(a, rule)
					})
				}
				if match {
					continue
				}
				if len(candidates) != 1 {
					reason := "请为 " + v.Cidr + " 登记匹配的 CMDB 前缀"
					if len(candidates) > 1 {
						reason = v.Cidr + " 属于多个地址域，请选择本组使用的地址域和前缀"
					}
					rows = append(rows, h.ProvisionImplementationAddressAllocation{TargetId: a.target.id, ConnectionId: a.network.ConnectionId, Cidr: &v.Cidr, Status: "conflict", Reason: &reason})
					continue
				}
				ref := candidates[0]
				rule := h.ProvisionImplementationAddressRule{AddressDomainId: ref.Domain, PrefixId: ref.Prefix, Purpose: a.network.Purpose, NetworkGroup: a.network.Group, Gateway: v.Gateway, RouteTable: v.RouteTable, RulePriority: v.RulePriority, SourceCidr: v.SourceCidr}
				family := h.ProvisionImplementationAddressRuleAddressFamily(addressFamily(v.Cidr))
				rule.AddressFamily = &family
				if err := add(gi, a, rule); err != nil {
					return nil, nil, nil, err
				}
			}
		}
	}
	if err := deriveHostRouting(intents); err != nil {
		return nil, nil, nil, err
	}
	if scope := opts.scope; scope != nil {
		ports, err := addressScopePorts(*scope, groups, networks)
		if err != nil {
			return nil, nil, nil, err
		}
		domains := map[uuid.UUID]bool{}
		for _, i := range intents {
			if ports[hostAttachmentKey{i.Target, i.Attachment}] && (i.Family == "" || i.Family == string(scope.AddressFamily)) {
				domains[i.Domain] = true
			}
		}
		// 同池的其他组只参与可用空间计算，独立地址域不进入本次预览。
		intents = slices.DeleteFunc(intents, func(i cmdb.HostAddressIntent) bool { return !domains[i.Domain] })
	}
	if len(intents) == 0 {
		return out, rows, nil, nil
	}
	if s.HostAddressPlan == nil || commit && s.PublishAddressPlan == nil {
		return nil, nil, nil, iam.Unavailable
	}
	var allocated []h.ProvisionImplementationAddressAllocation
	var refs []uuid.UUID
	releases := map[uuid.UUID]map[uuid.UUID]bool{}
	releaseRefs := map[uuid.UUID][]uuid.UUID{}
	if !commit {
		var err error
		allocated, _, err = s.HostAddressPlan(r.Context(), *p, base, key, intents, false)
		if err != nil {
			return nil, nil, nil, err
		}
		blockConflictingAddressDomains(allocated)
	} else {
		domains := map[uuid.UUID][]cmdb.HostAddressIntent{}
		for _, i := range intents {
			if !blockedDomains[i.Domain] {
				domains[i.Domain] = append(domains[i.Domain], i)
			}
		}
		for _, domain := range slices.SortedFunc(maps.Keys(domains), func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }) {
			result, rev, err := s.HostAddressPlan(r.Context(), *p, base, key, domains[domain], true)
			if err != nil {
				var problem *iam.Failure
				if !errors.As(err, &problem) || problem.Code != "IPAM_ALLOCATION_CONFLICT" {
					return nil, rows, refs, err
				}
				if opts.reviewedDomains[domain] {
					return nil, rows, refs, businessFailure(409, "ADDRESS_PREVIEW_CHANGED", "网段占用已变化，请重新预览本组地址")
				}
				// 旧方案没有确认过逐口预览时，继续沿用地址域独立提交的语义。
				for i := range result {
					if result[i].Status != "conflict" {
						result[i].Status = "conflict"
						result[i].Reason = &problem.Message
					}
				}
				allocated = append(allocated, result...)
				continue
			}
			allocated = append(allocated, result...)
			refs = append(refs, rev...)
			for _, v := range result {
				rel := targets[v.TargetId].release
				if releases[rel] == nil {
					releases[rel] = map[uuid.UUID]bool{}
				}
				releases[rel][v.TargetId] = true
				for _, id := range rev {
					if !slices.Contains(releaseRefs[rel], id) {
						releaseRefs[rel] = append(releaseRefs[rel], id)
					}
				}
			}
		}
	}
	rows = append(rows, allocated...)
	type assignedAddress struct {
		target, connection uuid.UUID
		cidr               netip.Prefix
	}
	positions := make(map[assignedAddress]int)
	for _, g := range out {
		for j, old := range g.Addresses {
			ip, _ := netip.ParsePrefix(old.Cidr)
			positions[assignedAddress{old.TargetId, old.ConnectionId, ip}] = j
		}
	}

	for _, v := range allocated {
		if v.Status == "conflict" || v.Cidr == nil {
			continue
		}
		req := requests[addressSlot{v.TargetId, v.ConnectionId, *v.AddressDomainId, *v.PrefixId}]
		a := h.ProvisionImplementationAddress{TargetId: v.TargetId, ConnectionId: v.ConnectionId, Cidr: *v.Cidr, Gateway: v.Gateway, RouteTable: v.RouteTable, SourceCidr: v.SourceCidr, RulePriority: v.RulePriority}
		ip, _ := netip.ParsePrefix(a.Cidr)
		key := assignedAddress{a.TargetId, a.ConnectionId, ip}
		if idx, exists := positions[key]; exists {
			out[req.group].Addresses[idx] = a
		} else if t, inherited := addInheritedRoute(targets[a.TargetId], a); inherited {
			// 只有 CMDB 确认的分配结果可以补足已发布 CIDR 的路由参数。
			if commit {
				targets[a.TargetId] = t
			}
		} else {
			positions[key] = len(out[req.group].Addresses)
			out[req.group].Addresses = append(out[req.group].Addresses, a)
		}
	}
	if commit {
		for rel, selected := range releases {
			adopted, e := s.PublishAddressPlan(r.Context(), *p, rel, releaseRefs[rel])
			if e != nil {
				return nil, rows, refs, e
			}
			for id := range selected {
				t := targets[id]
				if t.release == rel {
					t.release = adopted
					targets[id] = t
				}
			}
		}
	}
	return out, rows, refs, nil
}

// A domain is a single IPAM transaction. When a target's interface matches multiple
// domains for the same family, neither domain may publish that ambiguous binding.
func blockConflictingAddressDomains(rows []h.ProvisionImplementationAddressAllocation) map[uuid.UUID]bool {
	blocked := map[uuid.UUID]bool{}
	type slot struct {
		target, attachment uuid.UUID
		family             int
	}
	first := map[slot]uuid.UUID{}
	for _, v := range rows {
		if v.AddressDomainId == nil {
			continue
		}
		d := *v.AddressDomainId
		if v.Status == "conflict" {
			blocked[d] = true
		}
		if v.Cidr != nil {
			ip, err := netip.ParsePrefix(*v.Cidr)
			if err != nil {
				continue
			}
			key := slot{v.TargetId, v.ConnectionId, ip.Addr().BitLen()}
			if previous, ok := first[key]; ok && previous != d {
				blocked[d] = true
				blocked[previous] = true
			}
			first[key] = d
		}
	}
	for i := range rows {
		v := &rows[i]
		if v.AddressDomainId != nil && blocked[*v.AddressDomainId] && v.Status != "conflict" {
			msg := "同一地址域有分配冲突，本次未提交此地址"
			v.Status = "conflict"
			v.Reason = &msg
		}
	}
	return blocked
}

// The batch keeps its PXE release and installation history. Adopt only the selected
// targets' new alignment configuration and acknowledge the release in the plan transaction.
func (s *Service) adoptImplementationIPReleases(r *http.Request, tx pgx.Tx, p *iam.Principal, batch uuid.UUID, targets map[uuid.UUID]implementationTarget, sources map[uuid.UUID]implementationSource) error {
	byRelease := map[uuid.UUID][]uuid.UUID{}
	for id, src := range sources {
		if src.AdoptedRelease != nil {
			byRelease[*src.AdoptedRelease] = append(byRelease[*src.AdoptedRelease], id)
		}
	}
	if len(byRelease) == 0 {
		return nil
	}
	if s.InstallInput == nil || s.Receipts == nil {
		return iam.Unavailable
	}
	for rel, ids := range byRelease {
		slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		src := sources[ids[0]]
		release, configs, e := s.input(r, p, rel, src.CMDB)
		if e != nil {
			return e
		}
		byAsset := map[uuid.UUID]*InstallConfig{}
		for i := range configs {
			byAsset[configs[i].Asset] = &configs[i]
		}
		type update struct {
			Target   uuid.UUID     `json:"target"`
			Asset    uuid.UUID     `json:"asset"`
			Original uuid.UUID     `json:"original"`
			Plan     alignmentPlan `json:"plan"`
		}
		writes := make([]update, 0, len(ids))
		for _, id := range ids {
			target := targets[id]
			cfg := byAsset[target.asset]
			if cfg == nil || sources[id].CMDB != release.CmdbRevisionId {
				return businessFailure(409, "IMPLEMENTATION_SOURCE_CHANGED", "所选主机或规划已不属于该装机发布")
			}
			writes = append(writes, update{id, target.asset, sources[id].Release, alignmentPlan{cfg.RuntimeRequirements, rel, cfg.ParameterRevision, cfg.Profile.Baseline, cfg.ApprovedSettings, cfg.HostLinks}})
		}
		raw, e := json.Marshal(writes)
		if e != nil {
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE provision.install_target t SET config=jsonb_set(t.config,'{alignment_plan}',u.plan)
 FROM jsonb_to_recordset($1::jsonb) u(target uuid,asset uuid,original uuid,plan jsonb),provision.install_batch b JOIN provision.install_manifest m USING(manifest_id)
 WHERE b.batch_id=$2 AND t.batch_id=b.batch_id AND t.target_id=u.target AND t.asset_id=u.asset AND m.cmdb_revision_id=$3
 AND coalesce((t.config#>>'{alignment_plan,release_id}')::uuid,m.release_id)=u.original`, raw, batch, src.CMDB)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != int64(len(ids)) {
			return businessFailure(409, "IMPLEMENTATION_SOURCE_CHANGED", "装机批次已采用其他实施发布，请读回当前配置")
		}
		var at time.Time
		if e = tx.QueryRow(r.Context(), "SELECT transaction_timestamp()").Scan(&at); e != nil {
			return e
		}
		receipt := k.ConsumerReceipt{ConsumerModule: "provision", ReleaseId: rel, ConsumedRevision: release.CmdbRevisionId, ConsumedAt: at.UTC(), ConsumptionStatus: "accepted", RejectionReasons: []string{}}
		receiptKey := "provision:implementation:" + batch.String() + ":" + fingerprintJSON(writes)
		if e = s.Receipts.RecordProvisionReceiptTx(r.Context(), tx, *p, receiptKey, receipt); e != nil {
			return e
		}
	}
	return nil
}
