package cmdb

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

// HostAddressIntent is resolved from a frozen installation target. Attachment is a connection
// or owned Bond; the IP owner is resolved separately to an actual or planned Interface CI.
type HostAddressIntent struct {
	Target, Asset, Attachment, Port, Domain, Prefix uuid.UUID
	Bond                                            bool
	VLAN                                            int
	Purpose                                         string
	Family, Segment, SegmentIssue                   string
	ComputeUnit, Plane, Rail, NodeName              string
	NodeNumber                                      uint32
	Start, Gateway, SourceCIDR                      *string
	RouteTable, RulePriority                        *int
	Fixed                                           []string
	FixedRouting                                    map[netip.Addr]HostAddressRouting
}

// An explicit per-interface route is inherited with its address before a pool rule's defaults.
type HostAddressRouting struct {
	Gateway, SourceCIDR      *string
	RouteTable, RulePriority *int
}

func (i HostAddressIntent) routing(ip netip.Addr) HostAddressRouting {
	r := HostAddressRouting{i.Gateway, i.SourceCIDR, i.RouteTable, i.RulePriority}
	if fixed, ok := i.FixedRouting[ip]; ok {
		if fixed.Gateway != nil {
			r.Gateway = fixed.Gateway
		}
		if fixed.SourceCIDR != nil {
			r.SourceCIDR = fixed.SourceCIDR
		}
		if fixed.RouteTable != nil {
			r.RouteTable = fixed.RouteTable
		}
		if fixed.RulePriority != nil {
			r.RulePriority = fixed.RulePriority
		}
	}
	return r
}

type hostIPBinding struct {
	id, component *uuid.UUID
	name          string
	known         bool
}

func (s *Service) hostIPBindings(r *http.Request, tx pgx.Tx, base uuid.UUID, requests []HostAddressIntent) (map[string]hostIPBinding, error) {
	// 查固定 Revision 内的物理端口及接口。VLAN、Bond 的逻辑身份从显式附件绑定读取。
	ports := []uuid.UUID{}
	assets := []uuid.UUID{}
	for _, i := range requests {
		ports = append(ports, i.Port)
		assets = append(assets, i.Asset)
	}
	rows, e := tx.Query(r.Context(), `WITH physical_interfaces AS MATERIALIZED (
 SELECT i.owner_asset_id,i.port_id,array_agg(DISTINCT i.ci_id) ids FROM cmdb.revision_member im
 JOIN cmdb.network_interface_period i ON i.tenant_id=im.tenant_id AND i.period_id=im.interfaces_ref
 WHERE im.tenant_id=$1 AND im.revision_id=$2 AND im.section='interfaces' AND i.port_id=ANY($3)
 AND i.owner_asset_id=ANY($4) AND i.interface_kind NOT IN ('vlan','bond','loopback','bridge','tunnel')
 GROUP BY i.owner_asset_id,i.port_id
 )
 SELECT p.ci_id,p.owner_asset_id,p.component_id,p.name,info.ids
 FROM cmdb.revision_member rm JOIN cmdb.network_port_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.ports_ref
 LEFT JOIN physical_interfaces info ON info.port_id=p.ci_id AND info.owner_asset_id=p.owner_asset_id
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='ports' AND p.ci_id=ANY($3) AND p.owner_asset_id=ANY($4) ORDER BY (p.fact_state='planned')`, iam.Current(r).TenantID, base, ports, assets)
	if e != nil {
		return nil, e
	}
	byPort := map[string]hostIPBinding{}
	for rows.Next() {
		var id, asset uuid.UUID
		var b hostIPBinding
		var ids []uuid.UUID
		if e = rows.Scan(&id, &asset, &b.component, &b.name, &ids); e != nil {
			rows.Close()
			return nil, e
		}
		b.known = true
		if len(ids) == 1 {
			b.id = &ids[0]
		}
		if len(ids) > 1 {
			b.known = false
		}
		byPort[asset.String()+id.String()] = b
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	result := map[string]hostIPBinding{}
	ids := make([]uuid.UUID, 0, len(requests))
	for _, i := range requests {
		b := byPort[i.Asset.String()+i.Port.String()]
		if i.Bond || i.VLAN != 0 {
			b.id = nil
			b.component = nil
		}
		key := i.bindingKey()
		ids = append(ids, i.ownerAttachment())
		result[key] = b
	}
	rows, e = tx.Query(r.Context(), `SELECT asset_id,attachment_id,vlan_id,interface_id FROM cmdb.ip_attachment_interface WHERE tenant_id=$1 AND asset_id=ANY($2) AND attachment_id=ANY($3)`, iam.Current(r).TenantID, assets, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var asset, attachment, id uuid.UUID
		var vlan int
		if e = rows.Scan(&asset, &attachment, &vlan, &id); e != nil {
			return nil, e
		}
		key := hostBindingKey(asset, attachment, vlan)
		b, ok := result[key]
		if ok {
			b.id = &id
			result[key] = b
		}
	}
	return result, rows.Err()
}
func (i HostAddressIntent) ownerAttachment() uuid.UUID {
	if i.Bond {
		return i.Attachment
	}
	return i.Port
}
func hostBindingKey(asset, attachment uuid.UUID, vlan int) string {
	return fmt.Sprintf("%s/%s/%d", asset, attachment, vlan)
}
func (i HostAddressIntent) bindingKey() string {
	return hostBindingKey(i.Asset, i.ownerAttachment(), i.VLAN)
}

func (s *Service) ensureHostIPInterface(r *http.Request, tx pgx.Tx, base uuid.UUID, i HostAddressIntent, b hostIPBinding) (uuid.UUID, error) {
	if b.id != nil {
		return *b.id, nil
	}
	key := i.bindingKey()
	if _, e := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "ip-interface/"+key); e != nil {
		return uuid.Nil, e
	}
	var existing uuid.UUID
	e := tx.QueryRow(r.Context(), "SELECT interface_id FROM cmdb.ip_attachment_interface WHERE tenant_id=$1 AND asset_id=$2 AND attachment_id=$3 AND vlan_id=$4", iam.Current(r).TenantID, i.Asset, i.ownerAttachment(), i.VLAN).Scan(&existing)
	if e == nil {
		return existing, nil
	}
	if e != pgx.ErrNoRows {
		return uuid.Nil, e
	}
	name := b.name
	port := &i.Port
	kind := "ethernet"
	if i.Bond {
		kind = "bond"
		name = "bond/" + i.Attachment.String()
		port = nil
	}
	if i.VLAN != 0 {
		kind = "vlan"
		name = fmt.Sprintf("%s.%d", name, i.VLAN)
		port = nil
	}
	// 物理口规划身份可复用；实际 MAC 和 Linux 接口名由现场发现独立登记。
	var known time.Time
	if err := tx.QueryRow(r.Context(), "SELECT transaction_timestamp()").Scan(&known); err != nil {
		return uuid.Nil, err
	}
	v := c.CmdbInterfaceRecord{Name: name, InterfaceKind: kind, PortId: port, ComponentId: b.component, NetworkPurpose: i.Purpose, FactState: "planned", EvidenceRef: "provision/planning/" + base.String() + "/" + i.Attachment.String(), ValidFrom: known}
	rr := r.WithContext(context.WithValue(r.Context(), hostIPPlanKey{}, true))
	_, e = s.applyEndpoint(rr, tx, *iam.Current(r).TenantID, i.Asset, known, uuid.Nil, "interface", name, b.component, "planned", known, v.EvidenceRef, nil, nil, v)
	if e != nil {
		return uuid.Nil, e
	}
	e = tx.QueryRow(r.Context(), `INSERT INTO cmdb.ip_attachment_interface SELECT $1,$2,$3,$4,i.ci_id FROM cmdb.network_interface_period i WHERE i.tenant_id=$1 AND i.owner_asset_id=$2 AND i.name=$5 AND i.fact_state='planned' AND i.valid_to IS NULL AND i.recorded_to IS NULL AND i.component_id IS NOT DISTINCT FROM $6::uuid RETURNING interface_id`, iam.Current(r).TenantID, i.Asset, i.ownerAttachment(), i.VLAN, name, b.component).Scan(&existing)
	return existing, e
}

func (s *Service) HostAddressPlan(ctx context.Context, p iam.Principal, base, key uuid.UUID, intents []HostAddressIntent, commit bool) ([]h.ProvisionImplementationAddressAllocation, []uuid.UUID, error) {
	if len(intents) == 0 {
		return []h.ProvisionImplementationAddressAllocation{}, nil, nil
	}
	if p.ProjectID == nil || p.TenantID == nil || base == uuid.Nil || commit && key == uuid.Nil {
		return nil, nil, iam.Invalid
	}
	manifest, e := s.ReadRevision(ctx, p, base)
	if e != nil {
		return nil, nil, e
	}
	if manifest.ProjectId != *p.ProjectID || !sameID(manifest.DeploymentId, p.DeploymentID) {
		return nil, nil, iam.Missing
	}
	byDomain := map[uuid.UUID][]HostAddressIntent{}
	var domains []uuid.UUID
	for _, i := range intents {
		if _, ok := byDomain[i.Domain]; !ok {
			domains = append(domains, i.Domain)
		}
		byDomain[i.Domain] = append(byDomain[i.Domain], i)
	}
	slices.SortFunc(domains, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	r := importContext(ctx, &p)
	var results []h.ProvisionImplementationAddressAllocation
	var refs []uuid.UUID
	// 各地址域有独立的草稿和回执。重试时按 key 和域读回已提交部分。
	seen := map[string]bool{}
	for _, domain := range domains {
		var rows []h.ProvisionImplementationAddressAllocation
		var rev uuid.UUID
		opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
		if commit {
			opts = pgx.TxOptions{}
		}
		e = pgx.BeginTxFunc(ctx, s.IAM.Pool, opts, func(tx pgx.Tx) error {
			var err error
			rows, rev, err = s.hostAddressDomain(r, tx, p, base, key, domain, byDomain[domain], commit)
			if err != nil {
				return err
			}
			for n, row := range rows {
				if row.Cidr == nil {
					continue
				}
				prefix, err := netip.ParsePrefix(*row.Cidr)
				if err != nil {
					return err
				}
				id := fmt.Sprintf("%s/%s/%d", row.TargetId, row.ConnectionId, prefix.Addr().BitLen())
				if seen[id] {
					msg := "同一附件和地址族匹配多个地址域"
					rows[n].Status = "conflict"
					rows[n].Reason = &msg
					if commit {
						return failure(409, "IPAM_ALLOCATION_CONFLICT", msg)
					}
				}
				seen[id] = true
			}
			return nil
		})
		if e != nil {
			return append(results, rows...), refs, e
		}
		results = append(results, rows...)
		if rev != uuid.Nil {
			refs = append(refs, rev)
		}
	}
	return results, refs, nil
}
func (s *Service) hostAddressDomain(r *http.Request, tx pgx.Tx, p iam.Principal, base, key, domain uuid.UUID, intents []HostAddressIntent, commit bool) ([]h.ProvisionImplementationAddressAllocation, uuid.UUID, error) {
	if e := s.checkDomainForProject(r, tx, *p.ProjectID, p.DeploymentID, domain, commit); e != nil {
		return nil, uuid.Nil, e
	}
	space, e := ipSpace(r, tx, domain)
	if e != nil {
		return nil, uuid.Nil, e
	}
	bindings, e := s.hostIPBindings(r, tx, base, intents)
	if e != nil {
		return nil, uuid.Nil, e
	}
	slices.SortStableFunc(intents, compareHostAddressIntents)
	draftID := uuid.NewSHA1(key, []byte("ip-plan/"+p.TenantID.String()+"/"+p.ProjectID.String()+"/"+base.String()+"/"+domain.String()))
	prior := map[string]string{}
	var savedRevision *uuid.UUID
	if commit {
		e := tx.QueryRow(r.Context(), "SELECT committed_id FROM cmdb.ip_plan_draft WHERE tenant_id=$1 AND draft_id=$2", p.TenantID, draftID).Scan(&savedRevision)
		if e != nil && e != pgx.ErrNoRows {
			return nil, uuid.Nil, e
		}
		if savedRevision != nil {
			rr, e := tx.Query(r.Context(), "SELECT item_id,assignment->>'ip_address' FROM cmdb.ip_plan_revision_item WHERE revision_id=$1", *savedRevision)
			if e != nil {
				return nil, uuid.Nil, e
			}
			for rr.Next() {
				var k, v string
				if e = rr.Scan(&k, &v); e != nil {
					rr.Close()
					return nil, uuid.Nil, e
				}
				prior[k] = v
			}
			rr.Close()
			if e = rr.Err(); e != nil {
				return nil, uuid.Nil, e
			}
		}
	}
	rows := make([]h.ProvisionImplementationAddressAllocation, 0, len(intents))
	items := make([]c.CmdbIPPlanDraftItem, 0, len(intents))
	reserved := map[netip.Addr]bool{}
	// 已规划地址与本次显式网关先预留，避免先处理的自动分配抢占后续设备的已确认地址。
	preselected := map[netip.Addr]bool{}
	gateways := map[netip.Addr]bool{}
	for _, i := range intents {
		for _, raw := range i.Fixed {
			if p, e := netip.ParsePrefix(raw); e == nil {
				preselected[p.Addr()] = true
				if gw := i.routing(p.Addr()).Gateway; gw != nil {
					if addr, err := netip.ParseAddr(*gw); err == nil {
						gateways[addr] = true
					}
				}
			}
		}
		if i.Gateway != nil {
			if gw, e := netip.ParseAddr(*i.Gateway); e == nil {
				gateways[gw] = true
			}
		}
	}
	seen := map[string]bool{}
	next := map[string]netip.Addr{}
	segments := hostSegments(*p.ProjectID, space, intents, bindings)
	children := newSegmentPrefixes(space, segments)
	// 已登记的小网段属于其独立三层网络。大池分配也须绕过这些网段。
	nested := make(map[string][]netip.Prefix)
	poolChildren := func(prefix netip.Prefix) []netip.Prefix {
		key := prefix.String()
		if blocks, ok := nested[key]; ok {
			return blocks
		}
		var blocks []netip.Prefix
		for _, child := range space.prefixes {
			c := netip.MustParsePrefix(child.Prefix)
			if c.Bits() > prefix.Bits() && prefix.Contains(c.Addr()) {
				blocks = append(blocks, c)
			}
		}
		for _, child := range children {
			c := netip.MustParsePrefix(child.Prefix)
			if c.Bits() > prefix.Bits() && prefix.Contains(c.Addr()) {
				blocks = append(blocks, c)
			}
		}
		nested[key] = blocks
		return blocks
	}
	conflict := false
	for _, i := range intents {
		row := h.ProvisionImplementationAddressAllocation{TargetId: i.Target, ConnectionId: i.Attachment, AddressDomainId: &domain, PrefixId: &i.Prefix}
		pfx, issue := childPrefixFor(segments, *p.ProjectID, i, space)
		prefix, ep := netip.ParsePrefix(pfx.Prefix)
		b := bindings[i.bindingKey()]
		row.InterfaceId = b.id
		msg := ""
		if i.SegmentIssue != "" {
			msg = i.SegmentIssue
		} else if issue != "" {
			msg = issue
			if seg := segments[segmentID(*p.ProjectID, i)]; seg != nil && seg.exhausted {
				code := "prefix_exhausted"
				row.IssueCode = &code
			}
		} else if ep != nil {
			msg = "前缀与所选地址域不符"
		} else if prefix.Masked().Addr().IsMulticast() {
			msg = "主机单播分配不能使用多播前缀"
		} else if i.Gateway != nil {
			gw, e := netip.ParseAddr(*i.Gateway)
			if e != nil || !availableHost(gw, prefix, nil) {
				msg = "网关不在所选前缀的可用主机范围内"
			}
		}
		if msg == "" && !b.known {
			msg = "固定规划中缺少唯一的主机端口或接口"
		}
		family := "ipv4"
		if prefix.Addr().Is6() {
			family = "ipv6"
		}
		if prefix.IsValid() {
			row.SubnetCidr = &pfx.Prefix
			if i.Family != "" && i.Family != family {
				msg = "前缀与所选地址族不符"
			}
		}
		if i.Family != "" {
			family = i.Family
		}
		row.AddressFamily = &family
		itemID := i.Target.String() + "/" + i.Attachment.String() + "/" + family
		if seen[itemID] {
			msg = "同一附件和地址族匹配多条分配规则"
		}
		seen[itemID] = true
		var ip netip.Addr
		if msg == "" {
			for _, cidr := range i.Fixed {
				fixed, e := netip.ParsePrefix(cidr)
				if e != nil {
					msg = "已发布 CIDR 无效"
					break
				}
				if fixed.Addr().BitLen() == prefix.Addr().BitLen() {
					if ip.IsValid() && ip != fixed.Addr() || fixed.Bits() != prefix.Bits() {
						msg = "已固定地址与当前前缀不一致"
						break
					}
					ip = fixed.Addr()
					row.Status = "planned"
				}
			}
			if b.id != nil {
				for _, existing := range space.byInterface[*b.id] {
					if string(existing.AddressFamily) != family {
						continue
					}
					cur := netip.MustParseAddr(existing.IpAddress)
					if !prefix.Contains(cur) || existing.PrefixLength != prefix.Bits() || ip.IsValid() && cur != ip {
						msg = "接口在此地址域已有不同分配"
						break
					}
					ip = cur
					row.Status = "allocated"
				}
			}
			if ip.IsValid() {
				route := i.routing(ip)
				if route.Gateway != nil {
					gw, err := netip.ParseAddr(*route.Gateway)
					if err != nil || !availableHost(gw, prefix, nil) {
						msg = "已指定网关与本接口前缀不符"
					}
				}
			}
			if savedRevision != nil {
				v, exists := prior[itemID]
				if !exists || !ip.IsValid() || v != ip.String() {
					msg = "已有提交和本次接口地址不一致"
				}
			}
			if !ip.IsValid() && msg == "" && prefix.Addr().Is4() && prefix.Bits() < 31 && i.NodeNumber != 0 {
				candidate, err := numberedHostAddress(prefix, i.NodeNumber, i.Start)
				switch {
				case err != "":
					msg = err
				case !availableHost(candidate, prefix, pfx.GatewayIp) || reserved[candidate] || preselected[candidate] ||
					gateways[candidate] || len(space.byAddress[candidate]) > 0 ||
					slices.ContainsFunc(poolChildren(prefix), func(block netip.Prefix) bool { return block.Contains(candidate) }):
					msg = "节点编号对应地址 " + candidate.String() + " 已占用或保留"
				default:
					ip = candidate
					row.Status = "proposed"
				}
			}
			if !ip.IsValid() && msg == "" {
				start := prefix.Masked().Addr()
				if i.Start != nil {
					var err error
					start, err = netip.ParseAddr(*i.Start)
					if err != nil || !prefix.Contains(start) {
						msg = "起始地址不在所选前缀内"
					}
				}
				pool := i.Prefix.String() + "/" + start.String()
				if pos, ok := next[pool]; ok {
					start = pos
				}
				for msg == "" && start.IsValid() && prefix.Contains(start) {
					skipped := false
					for _, block := range poolChildren(prefix) {
						if block.Contains(start) {
							start = lastPrefixAddress(block).Next()
							skipped = true
							break
						}
					}
					if skipped {
						continue
					}
					if availableHost(start, prefix, pfx.GatewayIp) && !reserved[start] && !preselected[start] && !gateways[start] && len(space.byAddress[start]) == 0 {
						ip = start
						next[pool] = start.Next()
						row.Status = "proposed"
						break
					}
					start = start.Next()
				}
				if !ip.IsValid() && msg == "" {
					msg = "前缀的可用地址不足"
					code := "prefix_exhausted"
					row.IssueCode = &code
					next[pool] = start
				}
			}
			if ip.IsValid() {
				if slices.ContainsFunc(poolChildren(prefix), func(block netip.Prefix) bool { return block.Contains(ip) }) {
					msg = "该地址属于另一个已登记的子网"
				}
				if !availableHost(ip, prefix, pfx.GatewayIp) || reserved[ip] || gateways[ip] {
					msg = "地址已预留或被本次其他接口使用"
				}
				for _, other := range space.byAddress[ip] {
					if b.id == nil || other.InterfaceId != *b.id {
						msg = "地址已分配给其他接口"
					}
				}
			}
		}
		if msg != "" {
			row.Status = "conflict"
			row.Reason = &msg
			conflict = true
			rows = append(rows, row)
			continue
		}
		reserved[ip] = true
		cidr := netip.PrefixFrom(ip, prefix.Bits()).String()
		row.Cidr = &cidr
		route := i.routing(ip)
		if route.Gateway == nil && (i.Purpose == "inband" || i.Purpose == "management" || route.RouteTable != nil) && pfx.GatewayIp != nil {
			route.Gateway = pfx.GatewayIp
		}
		if route.RouteTable != nil && route.SourceCIDR == nil {
			source := netip.PrefixFrom(ip, ip.BitLen()).String()
			route.SourceCIDR = &source
		}
		row.Gateway, row.SourceCidr, row.RouteTable, row.RulePriority = route.Gateway, route.SourceCIDR, route.RouteTable, route.RulePriority
		rows = append(rows, row)
		items = append(items, c.CmdbIPPlanDraftItem{ItemId: itemID, AddressFamily: c.CmdbAddressFamily(family), IpAddress: ip.String(), PrefixLength: prefix.Bits(), AddressUsage: "unicast_exclusive", AssignmentState: "planned", FactState: "planned"})
	}
	if !commit {
		return rows, uuid.Nil, nil
	}
	if conflict {
		return rows, uuid.Nil, failure(409, "IPAM_ALLOCATION_CONFLICT", "地址分配存在冲突，请查看预览中的接口与前缀")
	}
	if savedRevision != nil {
		return rows, *savedRevision, nil
	}
	for _, child := range children {
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.ip_prefix(prefix_id,tenant_id,address_domain_id,prefix,valid_from,created_by) VALUES($1,$2,$3,$4::cidr,transaction_timestamp(),$5)`, child.PrefixId, p.TenantID, domain, child.Prefix, p.UserID); e != nil {
			return nil, uuid.Nil, e
		}
	}
	for pos, i := range intents {
		id, e := s.ensureHostIPInterface(r, tx, base, i, bindings[i.bindingKey()])
		if e != nil {
			return nil, uuid.Nil, e
		}
		items[pos].InterfaceId = id
		rows[pos].InterfaceId = &id
		rows[pos].Status = "allocated"
		ref := "provision/implementation/" + key.String()
		items[pos].ProvenanceRef = &ref
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.ip_plan_draft(draft_id,tenant_id,project_id,deployment_id,address_domain_id,base_revision_id) VALUES($1,$2,$3,$4,$5,$6)`, draftID, p.TenantID, p.ProjectID, p.DeploymentID, domain, base)
	if e != nil {
		return nil, uuid.Nil, e
	}
	if e = storeIPItems(r, tx, draftID, items, nil); e != nil {
		return nil, uuid.Nil, e
	}
	d, e := s.ipDraft(r, tx, draftID, true)
	if e != nil {
		return nil, uuid.Nil, e
	}
	rev, e := s.commitIPPlan(r, tx, d)
	if e != nil {
		return nil, uuid.Nil, e
	}
	// 将已经确认的主机附件及其路由与这次不可变的 IP 修订绑定，后续装机发布直接读取。
	writes := &pgx.Batch{}
	for n, i := range intents {
		route := rows[n]
		writes.Queue("UPDATE cmdb.ip_plan_revision_item SET asset_id=$3,attachment_id=$4,gateway=$5,source_cidr=$6,route_table=$7,rule_priority=$8 WHERE revision_id=$1 AND item_id=$2", rev, items[n].ItemId, i.Asset, i.Attachment, route.Gateway, route.SourceCidr, route.RouteTable, route.RulePriority)
	}
	return rows, rev, tx.SendBatch(r.Context(), writes).Close()
}

// HostPrefixRef identifies a registered routing domain and one of its prefixes.
type HostPrefixRef struct{ Domain, Prefix uuid.UUID }

func (s *Service) HostAddressPrefixes(ctx context.Context, p iam.Principal, cidrs []string) (map[string][]HostPrefixRef, error) {
	result := map[string][]HostPrefixRef{}
	if len(cidrs) == 0 {
		return result, nil
	}
	if p.ProjectID == nil {
		return nil, iam.Invalid
	}
	networks := map[string][]string{}
	for _, raw := range cidrs {
		v, e := netip.ParsePrefix(raw)
		if e != nil {
			return nil, iam.Invalid
		}
		net := v.Masked().String()
		networks[net] = append(networks[net], raw)
	}
	r := importContext(ctx, &p)
	tenant, grants, e := s.ipamGrants(r)
	if e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT p.prefix::text,d.address_domain_id,p.prefix_id FROM cmdb.ip_prefix p JOIN cmdb.ip_address_domain d USING(tenant_id,address_domain_id)
 WHERE d.tenant_id=$1 AND `+addressDomainVisible+` AND (d.project_id IS NULL OR d.project_id=$4) AND (d.deployment_id IS NULL OR d.deployment_id=$5) AND p.valid_from<=now() AND p.prefix=ANY($6::cidr[]) ORDER BY d.address_domain_id,p.prefix_id`, p.TenantID, tenant, grants, p.ProjectID, p.DeploymentID, slices.Collect(maps.Keys(networks)))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v HostPrefixRef
		var prefix string
		if e = rows.Scan(&prefix, &v.Domain, &v.Prefix); e != nil {
			return nil, e
		}
		for _, raw := range networks[prefix] {
			result[raw] = append(result[raw], v)
		}
	}
	return result, rows.Err()
}
