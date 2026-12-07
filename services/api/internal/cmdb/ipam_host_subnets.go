package cmdb

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"maps"
	"math/bits"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
)

type hostSegment struct {
	id        uuid.UUID
	plane     string
	rail      string
	parent    c.CmdbPrefix
	members   int
	maxNode   uint32
	prefix    netip.Prefix
	gateway   *string
	problem   string
	exhausted bool
}

// 共享 IPv4 子网使用节点末段编号作为主机偏移。点到点前缀由工程方案显式提供两端。
func numberedHostAddress(prefix netip.Prefix, number uint32, start *string) (netip.Addr, string) {
	base := prefix.Masked().Addr().As4()
	address := uint64(binary.BigEndian.Uint32(base[:])) + uint64(number)
	if address > uint64(^uint32(0)) || uint64(number) >= (uint64(1)<<(32-prefix.Bits()))-1 {
		return netip.Addr{}, "节点编号 " + strconv.FormatUint(uint64(number), 10) + " 超出前缀可用主机位"
	}
	binary.BigEndian.PutUint32(base[:], uint32(address))
	candidate := netip.AddrFrom4(base)
	if start != nil {
		first, err := netip.ParseAddr(*start)
		if err != nil || !prefix.Contains(first) || candidate.Less(first) {
			return netip.Addr{}, "节点编号对应地址不在所选起始地址范围内"
		}
	}
	return candidate, ""
}

func compareAddressLabel(a, b string) int {
	split := func(value string) (string, int) {
		end := len(value)
		for end > 0 && value[end-1] >= '0' && value[end-1] <= '9' {
			end--
		}
		number, err := strconv.Atoi(value[end:])
		if err != nil {
			return value, 0
		}
		return value[:end], number
	}
	baseA, numberA := split(a)
	baseB, numberB := split(b)
	return cmp.Or(strings.Compare(baseA, baseB), cmp.Compare(numberA, numberB), strings.Compare(a, b))
}

func compareHostAddressIntents(a, b HostAddressIntent) int {
	if (a.NodeNumber != 0) != (b.NodeNumber != 0) {
		if a.NodeNumber != 0 {
			return -1
		}
		return 1
	}
	return cmp.Or(compareAddressLabel(a.ComputeUnit, b.ComputeUnit),
		compareAddressLabel(a.NodeName, b.NodeName),
		bytes.Compare(a.Target[:], b.Target[:]), bytes.Compare(a.Attachment[:], b.Attachment[:]),
		bytes.Compare(a.Prefix[:], b.Prefix[:]))
}

func lastPrefixAddress(p netip.Prefix) netip.Addr {
	bytes := p.Masked().Addr().AsSlice()
	for i := p.Bits(); i < len(bytes)*8; i++ {
		bytes[i/8] |= 1 << (7 - i%8)
	}
	addr, _ := netip.AddrFromSlice(bytes)
	return addr
}

// 找对齐的空子网，遇到已登记区间直接跨过整个区间，IPv6 也不逐地址扫描。
func firstFreeSubnet(pool netip.Prefix, size int, occupied []netip.Prefix) netip.Prefix {
	if size < pool.Bits() {
		return netip.Prefix{}
	}
	at := pool.Masked().Addr()
	for _, block := range occupied {
		if !at.IsValid() || !pool.Contains(at) {
			return netip.Prefix{}
		}
		if !pool.Overlaps(block) || lastPrefixAddress(block).Less(at) {
			continue
		}
		candidate := netip.PrefixFrom(at, size)
		if lastPrefixAddress(candidate).Less(block.Addr()) {
			return candidate
		}
		end := lastPrefixAddress(block)
		at = lastPrefixAddress(netip.PrefixFrom(end, size)).Next()
	}
	if at.IsValid() && pool.Contains(at) {
		return netip.PrefixFrom(at, size)
	}
	return netip.Prefix{}
}

func segmentID(project uuid.UUID, i HostAddressIntent) uuid.UUID {
	return uuid.NewSHA1(i.Prefix, []byte(project.String()+"/"+i.Segment))
}

func hostSegments(project uuid.UUID, space ipAddressSpace, intents []HostAddressIntent, bindings map[string]hostIPBinding) map[uuid.UUID]*hostSegment {
	segments := map[uuid.UUID]*hostSegment{}
	pools := map[uuid.UUID]bool{}
	for _, i := range intents {
		if i.Segment == "" {
			continue
		}
		parent, ok := space.prefixes[i.Prefix]
		if !ok {
			continue
		}
		id := segmentID(project, i)
		seg := segments[id]
		if seg == nil {
			seg = &hostSegment{id: id, parent: parent, plane: i.Plane, rail: i.Rail}
			if p, ok := space.prefixes[id]; ok {
				seg.prefix, _ = netip.ParsePrefix(p.Prefix)
			}
			segments[id] = seg
		}
		pools[i.Prefix] = true
		seg.members++
		seg.maxNode = max(seg.maxNode, i.NodeNumber)
		parentNet, _ := netip.ParsePrefix(parent.Prefix)
		inherit := func(p netip.Prefix) {
			if p.Addr().BitLen() != parentNet.Addr().BitLen() {
				return
			}
			p = p.Masked()
			if !parentNet.Contains(p.Addr()) || p.Bits() <= parentNet.Bits() || seg.prefix.IsValid() && seg.prefix != p {
				seg.problem = "已确认的接口子网与所选地址池或分段方式不一致"
			} else {
				seg.prefix = p
			}
		}
		for _, raw := range i.Fixed {
			if p, err := netip.ParsePrefix(raw); err == nil {
				inherit(p)
			}
		}
		if owner := bindings[i.bindingKey()].id; owner != nil {
			for _, old := range space.byInterface[*owner] {
				inherit(netip.PrefixFrom(netip.MustParseAddr(old.IpAddress), old.PrefixLength))
			}
		}
	}
	for parent := range pools {
		p := space.prefixes[parent]
		pool := netip.MustParsePrefix(p.Prefix)
		var occupied []netip.Prefix
		for _, child := range space.prefixes {
			net := netip.MustParsePrefix(child.Prefix)
			if net.Bits() > pool.Bits() && pool.Contains(net.Addr()) {
				occupied = append(occupied, net)
			}
		}
		for ip := range space.byAddress {
			if pool.Contains(ip) {
				occupied = append(occupied, netip.PrefixFrom(ip, ip.BitLen()))
			}
		}
		reserveHost := func(raw *string) {
			if raw == nil {
				return
			}
			ip, err := netip.ParseAddr(*raw)
			if err == nil && pool.Contains(ip) {
				occupied = append(occupied, netip.PrefixFrom(ip, ip.BitLen()))
			}
		}
		reserveHost(p.GatewayIp)
		for _, i := range intents {
			for _, f := range i.Fixed {
				if a, e := netip.ParsePrefix(f); e == nil {
					v := a.Addr().String()
					reserveHost(&v)
				}
			}
			reserveHost(i.Gateway)
		}
		var pending []*hostSegment
		claimed := map[netip.Prefix]*hostSegment{}
		for _, seg := range segments {
			if seg.parent.PrefixId != parent {
				continue
			}
			if seg.prefix.IsValid() {
				if old := claimed[seg.prefix]; old != nil && old != seg {
					old.problem = "不同子网边界包含同一个已确认子网"
					seg.problem = old.problem
				}
				claimed[seg.prefix] = seg
				occupied = append(occupied, seg.prefix)
			} else {
				pending = append(pending, seg)
			}
		}
		slices.SortFunc(pending, func(a, b *hostSegment) int {
			if a.members != b.members {
				return b.members - a.members
			}
			return cmp.Or(compareAddressLabel(a.plane, b.plane),
				compareAddressLabel(a.rail, b.rail), bytes.Compare(a.id[:], b.id[:]))
		})
		for _, seg := range pending {
			needed := uint64(seg.members + 1)
			if pool.Addr().Is4() && seg.maxNode > 0 {
				needed = max(needed, uint64(seg.maxNode)+1)
			}
			size := pool.Addr().BitLen() - bits.Len64(needed)
			if pool.Addr().Is6() && pool.Bits() < 64 && pool.Bits()+bits.Len(uint(max(1, len(pending))-1)) <= 64 {
				size = 64
			}
			// 普通多点静态子网至少保留网络地址；/31 和 /127 点对点由已登记前缀明确指定。
			size = min(size, pool.Addr().BitLen()-2)
			slices.SortFunc(occupied, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
			if size <= pool.Bits() || size < 0 {
				seg.problem = "地址池不足以划分所需的独立子网"
				seg.exhausted = true
				continue
			}
			seg.prefix = firstFreeSubnet(pool, size, occupied)
			if !seg.prefix.IsValid() {
				seg.problem = "地址池没有足够的连续空间划分子网"
				seg.exhausted = true
				continue
			}
			occupied = append(occupied, seg.prefix)
		}
	}
	gateways := map[netip.Prefix]*string{}
	for _, child := range space.prefixes {
		if child.GatewayIp != nil {
			gateways[netip.MustParsePrefix(child.Prefix)] = child.GatewayIp
		}
	}
	for _, seg := range segments {
		seg.gateway = gateways[seg.prefix]
	}
	return segments
}

// 暂存子网只在所属地址域的正式提交事务中登记，和地址修订一同提交或回滚。
func newSegmentPrefixes(space ipAddressSpace, segments map[uuid.UUID]*hostSegment) []c.CmdbPrefix {
	existing := map[string]bool{}
	for _, p := range space.prefixes {
		existing[p.Prefix] = true
	}
	var out []c.CmdbPrefix
	for _, id := range slices.SortedFunc(maps.Keys(segments), func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }) {
		seg := segments[id]
		if seg.problem != "" || !seg.prefix.IsValid() || existing[seg.prefix.String()] {
			continue
		}
		out = append(out, c.CmdbPrefix{PrefixId: id, AddressDomainId: seg.parent.AddressDomainId, Prefix: seg.prefix.String(), AddressFamily: seg.parent.AddressFamily})
		existing[seg.prefix.String()] = true
	}
	return out
}

func childPrefixFor(segments map[uuid.UUID]*hostSegment, project uuid.UUID, i HostAddressIntent, space ipAddressSpace) (c.CmdbPrefix, string) {
	p := space.prefixes[i.Prefix]
	if i.Segment == "" {
		return p, ""
	}
	seg := segments[segmentID(project, i)]
	if seg == nil {
		return p, "前缀与所选地址域不符"
	}
	if seg.problem != "" {
		return p, seg.problem
	}
	p.Prefix = seg.prefix.String()
	p.GatewayIp = seg.gateway
	return p, ""
}
