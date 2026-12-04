package fabric

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
)

var hostnameLabel = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validConfigurationHostname(value string) bool {
	if len(value) > 64 {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if !hostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func configurationHostname(displayName string, assetID uuid.UUID) string {
	name := strings.TrimSpace(displayName)
	if validConfigurationHostname(name) {
		return name
	}
	// 整柜内部设备显示名包含路径。只转换下发主机名，保留 CI 与原显示名。
	parts := strings.FieldsFunc(name, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9')
	})
	prefix := strings.Join(parts, "-")
	if len(prefix) > 50 {
		prefix = strings.TrimRight(prefix[:50], "-")
	}
	if prefix == "" {
		prefix = "switch"
	}
	return prefix + "-" + strings.ReplaceAll(assetID.String(), "-", "")[:12]
}

// Arguments stay separate through native SSH's device-side subprocess. Values
// never become shell fragments, inferred peers, or a second command runner.
func configurationCommands(c f.FabricNetworkConfiguration, names map[uuid.UUID]string) ([][]string, error) {
	out := [][]string{}
	if c.Addressing != nil {
		lines, e := addressCommands(*c.Addressing)
		if e != nil {
			return nil, e
		}
		out = append(out, lines...)
	}
	set := func(path []string, value any) {
		text := fmt.Sprint(value)
		// OpenAPI的IPv4/IPv6联合值不是Go字符串；按其JSON标量取真实地址。
		var scalar string
		if json.Unmarshal(jsonBytes(value), &scalar) == nil {
			text = scalar
		}
		out = append(out, append(append([]string{"nv", "set"}, path...), text))
	}
	if b := c.Baseline; b != nil {
		if b.Hostname != nil {
			if !validConfigurationHostname(*b.Hostname) {
				return nil, taskError("INVALID_CONFIGURATION_HOSTNAME", "主机名须使用有效的英文字母、数字和连字符，长度最多 64 字节。")
			}
			set([]string{"system", "hostname"}, *b.Hostname)
		}
		if b.Timezone != nil {
			set([]string{"system", "date-time", "timezone"}, *b.Timezone)
		}
		if b.DnsServers != nil {
			out = append(out, []string{"nv", "unset", "system", "dns", "server"})
			for _, v := range *b.DnsServers {
				set([]string{"system", "dns", "server"}, v)
			}
		}
		if b.NtpServers != nil {
			out = append(out, []string{"nv", "unset", "system", "ntp", "server"})
			for _, v := range *b.NtpServers {
				set([]string{"system", "ntp", "server"}, v)
			}
		}
	}
	if c.Ports != nil {
		bondTypes := map[string]bool{}
		for _, p := range *c.Ports {
			name, ok := names[p.PortId]
			if !ok {
				return nil, taskError("CONFIG_PORT_IDENTITY_MISSING", "Selected port has no canonical identity on this device: "+p.PortId.String())
			}
			link := []string{"interface", name, "link"}
			if p.AdminState != nil {
				set(append(link, "state"), *p.AdminState)
			}
			if p.Speed != nil {
				set(append(link, "speed"), *p.Speed)
			}
			if p.Fec != nil {
				set(append(link, "fec"), *p.Fec)
			}
			if p.Mtu != nil {
				set(append(link, "mtu"), *p.Mtu)
			}
			if p.Breakout != nil {
				if *p.Breakout == "disabled" {
					out = append(out, []string{"nv", "unset", "interface", name, "link", "breakout"})
				} else {
					set(append(link, "breakout"), *p.Breakout)
				}
			}
			if p.Description != nil {
				set([]string{"interface", name, "description"}, *p.Description)
			}
			if p.BondName != nil {
				bond := *p.BondName
				// NVUE 仅为以 bond 开头的名称自动推导接口类型。
				if !strings.HasPrefix(bond, "bond") && !bondTypes[bond] {
					set([]string{"interface", bond, "type"}, "bond")
					bondTypes[bond] = true
				}
				set([]string{"interface", bond, "bond", "member"}, name)
			}
		}
		lines, err := switchportCommands(*c.Ports, names)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	if r := c.Routing; r != nil {
		if r.Vrf == "" || r.LocalAsn == 0 || r.RouterId == "" {
			return nil, taskError("ROUTING_PARAMETERS_MISSING", "Provide explicit VRF, ASN and router ID; physical cables do not determine routing")
		}
		path := []string{"vrf", r.Vrf, "router", "bgp"}
		set(append(path, "autonomous-system"), r.LocalAsn)
		set(append(path, "router-id"), r.RouterId)
		set(append(path, "enable"), "on")
		for _, family := range []struct {
			name     string
			ipv4     bool
			enabled  *bool
			prefixes *[]string
		}{
			{"ipv4-unicast", true, r.Ipv4UnicastEnabled, r.AdvertisedIpv4Prefixes},
			{"ipv6-unicast", false, r.Ipv6UnicastEnabled, r.AdvertisedIpv6Prefixes},
		} {
			af := append(append([]string{}, path...), "address-family", family.name)
			if family.enabled != nil {
				state := "disabled"
				if *family.enabled {
					state = "enabled"
				}
				set(append(af, "state"), state)
			}
			if family.prefixes == nil || len(*family.prefixes) == 0 {
				continue
			}
			if family.enabled != nil && !*family.enabled {
				return nil, taskError("BGP_ADDRESS_FAMILY_DISABLED", "已禁用的 BGP 地址族不能宣告前缀")
			}
			if family.enabled == nil {
				set(append(af, "state"), "enabled")
			}
			seen := make(map[netip.Prefix]bool, len(*family.prefixes))
			for _, value := range *family.prefixes {
				prefix, err := netip.ParsePrefix(value)
				if err != nil || prefix.Addr().Is4() != family.ipv4 || prefix != prefix.Masked() || seen[prefix] {
					return nil, taskError("INVALID_BGP_PREFIX", "宣告前缀必须是与地址族匹配的唯一网段："+value)
				}
				seen[prefix] = true
				out = append(out, append(append([]string{"nv", "set"}, af...), "network", prefix.String()))
			}
		}
		if r.EcmpPaths != nil {
			set(append(path, "address-family", "ipv4-unicast", "multipaths", "ebgp"), *r.EcmpPaths)
		}
		if r.EbgpMultipathRelax != nil {
			state := "disabled"
			if *r.EbgpMultipathRelax {
				state = "enabled"
			}
			set(append(path, "path-selection", "multipath", "aspath-ignore"), state)
		}
		if r.BfdProfiles != nil {
			for _, bfd := range *r.BfdProfiles {
				base := []string{"router", "bfd", "profile", bfd.Name}
				set(append(base, "detect-multiplier"), bfd.DetectMultiplier)
				set(append(base, "min-tx-interval"), bfd.MinTxIntervalMs)
				set(append(base, "min-rx-interval"), bfd.MinRxIntervalMs)
			}
		}
		for _, p := range r.Peers {
			peer := append(append([]string{}, path...), "neighbor", p.Peer)
			set(append(peer, "remote-as"), p.RemoteAsn)
			if p.Bfd != nil {
				if *p.Bfd {
					if p.BfdProfile == nil || *p.BfdProfile == "" {
						return nil, taskError("BFD_PROFILE_REQUIRED", "Cumulus5.16 BFD requires an explicit profile, not the removed bfd enable command")
					}
					set(append(peer, "bfd", "profile"), *p.BfdProfile)
				} else {
					out = append(out, append([]string{"nv", "unset"}, append(peer, "bfd")...))
				}
			}
			if p.RoutePolicyIn != nil {
				set(append(peer, "address-family", "ipv4-unicast", "policy", "inbound", "route-map"), *p.RoutePolicyIn)
			}
			if p.RoutePolicyOut != nil {
				set(append(peer, "address-family", "ipv4-unicast", "policy", "outbound", "route-map"), *p.RoutePolicyOut)
			}
		}
	}
	if q := c.Roce; q != nil {
		lines, err := cumulusRoCECommands(*q)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	return out, nil
}

func cumulusRoCECommands(q f.FabricRoCEConfig) ([][]string, error) {
	const dataPriority = 3
	const cnpPriority = 6
	const profile = "default-global"
	priority := dataPriority
	lossless := q.Mode == "lossless" || q.Mode == "lossless-single-ipool"
	var pfc []int
	if q.PfcPriorities != nil {
		pfc = sortedPFCPriorities(*q.PfcPriorities)
		if (lossless && len(pfc) != 1) || (!lossless && len(pfc) != 0) {
			return nil, taskError("ROCE_PFC_MODE_CONFLICT", "Cumulus 5.16 无损预设需要一个 PFC 数据优先级，有损预设不启用 PFC")
		}
		if len(pfc) == 1 {
			priority = pfc[0]
		}
	}
	mark := q.TrafficMark
	if mark != nil {
		if (mark.Field != "pcp" && mark.Field != "dscp") || mark.Priority < 0 || mark.Priority > 7 ||
			mark.Value < 0 || mark.Value > 63 || mark.Field == "pcp" && mark.Value > 7 {
			return nil, taskError("INVALID_TRAFFIC_MARK", "Invalid DSCP or PCP classification")
		}
		if lossless && q.PfcPriorities == nil && mark.Priority != dataPriority {
			priority = mark.Priority
			pfc = []int{priority}
		}
		if mark.Priority != priority || mark.Field == "dscp" && mark.Value == 48 || mark.Field == "pcp" && mark.Value == cnpPriority {
			return nil, taskError("ROCE_TRAFFIC_MARK_CONFLICT", "RoCE 标记必须进入配置的 RoCE 数据优先级，DSCP 48 和 PCP 6 保留给 CNP")
		}
	}
	if priority < 1 || priority > 7 || priority == cnpPriority {
		return nil, taskError("ROCE_PFC_PRIORITY_CONFLICT", "RoCE 数据优先级必须在 1–7 内，优先级 6 保留给 CNP")
	}

	// NVUE 预设生成 ASIC 对应的缓冲池与调度。自定义优先级仍映射至 RoCE TC 3。
	commands := [][]string{{"nv", "set", "qos", "roce", "mode", string(q.Mode)}}
	set := func(args ...string) { commands = append(commands, append([]string{"nv", "set", "qos"}, args...)) }
	priorityArg := strconv.Itoa(priority)
	if len(pfc) == 1 {
		set("pfc", profile, "switch-priority", priorityArg)
		set("egress-queue-mapping", profile, "switch-priority", priorityArg, "traffic-class", "3")
		if priority != dataPriority {
			set("egress-queue-mapping", profile, "switch-priority", "3", "traffic-class", "0")
		}
	}
	if mark == nil && priority != dataPriority {
		set("mapping", profile, "trust", "both")
		set("mapping", profile, "dscp", "26", "switch-priority", priorityArg)
		set("mapping", profile, "pcp", "3", "switch-priority", priorityArg)
	}
	if mark != nil {
		trust := "l3"
		if mark.Field == "pcp" {
			trust = "l2"
		}
		set("mapping", profile, "trust", trust)
		set("mapping", profile, string(mark.Field), strconv.Itoa(mark.Value), "switch-priority", priorityArg)
	}
	if q.EcnEnabled != nil {
		state := "disable"
		if *q.EcnEnabled {
			state = "enable"
		}
		set("congestion-control", profile, "traffic-class", "3", "ecn", state)
	}
	return commands, nil
}
func configurationDiff(current any, target f.FabricNetworkConfiguration) []f.FabricConfigDiff {
	var cur, want map[string]any
	_ = json.Unmarshal(jsonBytes(current), &cur)
	_ = json.Unmarshal(jsonBytes(target), &want)
	out := []f.FabricConfigDiff{}
	var visit func(string, any, any)
	visit = func(path string, a, b any) {
		if b == nil {
			return
		}
		if path == "routing.advertised_ipv4_prefixes" || path == "routing.advertised_ipv6_prefixes" {
			canonical := func(v any) string {
				p, e := netip.ParsePrefix(fmt.Sprint(v))
				if e != nil {
					return fmt.Sprint(v)
				}
				return p.String()
			}
			left, collected := a.([]any)
			wanted, _ := b.([]any)
			observed := make(map[string]bool, len(left))
			for _, v := range left {
				observed[canonical(v)] = true
			}
			for _, v := range wanted {
				prefix := canonical(v)
				if observed[prefix] {
					visit(path+"."+prefix, prefix, prefix)
				} else if collected {
					out = append(out, f.FabricConfigDiff{Path: path + "." + prefix, Target: prefix, Status: "change"})
				} else {
					visit(path+"."+prefix, nil, prefix)
				}
			}
			return
		}
		// 二层目标一次表达精确端口成员关系。未指定 native VLAN 表示丢弃未打标帧。
		if strings.HasPrefix(path, "ports.") && strings.HasSuffix(path, ".switchport") {
			a, b = normalizeSwitchportDiff(a), normalizeSwitchportDiff(b)
		} else if m, ok := b.(map[string]any); ok {
			left, _ := a.(map[string]any)
			keys := []string{}
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				visit(strings.TrimPrefix(path+"."+k, "."), left[k], m[k])
			}
			return
		}

		if list, ok := b.([]any); ok && (path == "routing.peers" || path == "roce.traffic_mapping" || path == "routing.bfd_profiles" || path == "roce.buffer_pools" || path == "addressing") {
			key := "peer"
			if path == "routing.bfd_profiles" || path == "roce.buffer_pools" {
				key = "name"
			}
			if path == "roce.traffic_mapping" {
				key = "priority"
			}
			if path == "addressing" {
				key = "interface_name"
			}
			old := map[string]map[string]any{}
			left, _ := a.([]any)
			for _, v := range left {
				if m, ok := v.(map[string]any); ok {
					old[fmt.Sprint(m[key])] = m
				}
			}
			for _, v := range list {
				if m, ok := v.(map[string]any); ok {
					id := fmt.Sprint(m[key])
					visit(path+"."+id, old[id], m)
				}
			}
			return
		}
		if list, ok := b.([]any); ok && (path == "baseline.dns_servers" || path == "baseline.ntp_servers" || strings.HasPrefix(path, "addressing.") && strings.HasSuffix(path, ".addresses")) {
			left, _ := a.([]any)
			for _, v := range list {
				var found any
				for _, candidate := range left {
					if reflect.DeepEqual(candidate, v) {
						found = candidate
						break
					}
				}
				visit(path+"."+fmt.Sprint(v), found, v)
			}
			return
		}
		if list, ok := b.([]any); ok && path == "ports" {
			old := map[string]any{}
			values, _ := a.([]any)
			for _, v := range values {
				if m, ok := v.(map[string]any); ok {
					old[fmt.Sprint(m["port_id"])] = v
				}
			}
			for _, v := range list {
				if m, ok := v.(map[string]any); ok {
					id := fmt.Sprint(m["port_id"])
					for k, value := range m {
						if k != "port_id" && k != "port_role" {
							prior, _ := old[id].(map[string]any)
							visit("ports."+id+"."+k, prior[k], value)
						}
					}
				}
			}
			return
		}
		state := "change"
		if a == nil {
			state = "not_collected"
		} else if reflect.DeepEqual(a, b) {
			state = "unchanged"
		}
		out = append(out, f.FabricConfigDiff{Path: path, Current: a, Target: b, Status: f.FabricConfigDiffStatus(state)})
	}
	visit("", cur, want)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
func configurationMatches(current any, target f.FabricNetworkConfiguration) bool {
	diffs := configurationDiff(current, target)
	if len(diffs) == 0 {
		return false
	}
	for _, d := range diffs {
		if d.Status != "unchanged" {
			return false
		}
	}
	return true
}
func configurationPorts(c f.FabricNetworkConfiguration) []uuid.UUID {
	out := []uuid.UUID{}
	if c.Ports != nil {
		for _, v := range *c.Ports {
			out = append(out, v.PortId)
		}
	}
	return out
}
func configurationVRF(c f.FabricNetworkConfiguration) string {
	if c.Routing != nil {
		return c.Routing.Vrf
	}
	return "default"
}
func expandedConfiguration(profile f.FabricConfigProfile, target f.FabricConfigTargetInput) (out f.FabricNetworkConfiguration, e error) {
	raw := map[string]any{}
	_ = json.Unmarshal(jsonBytes(profile.Target), &raw)
	if target.Configuration != nil {
		out = mergeNetworkConfiguration(profile.Target, *target.Configuration)
		_ = json.Unmarshal(jsonBytes(out), &raw)
	}
	if profile.PortDefaults != nil && (target.Configuration == nil || target.Configuration.Ports == nil) {
		ports := []any{}
		if target.PortIds != nil {
			for _, id := range *target.PortIds {
				var v map[string]any
				_ = json.Unmarshal(jsonBytes(profile.PortDefaults), &v)
				v["port_id"] = id
				ports = append(ports, v)
			}
		}
		if len(ports) == 0 {
			return out, taskError("CONFIG_PORT_SELECTION_REQUIRED", "Select the actual stable ports to apply this reusable policy")
		}
		raw["ports"] = ports
	}
	e = json.Unmarshal(jsonBytes(raw), &out)
	return
}
func joinIntValues(v []int) string {
	parts := []string{}
	for _, n := range v {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, ",")
}

// 只合并已有强类型配置；省略继承，显式数组（包括空数组）替换。
func mergeNetworkConfiguration(base, override f.FabricNetworkConfiguration) f.FabricNetworkConfiguration {
	var left, right map[string]any
	_ = json.Unmarshal(jsonBytes(base), &left)
	_ = json.Unmarshal(jsonBytes(override), &right)
	var merge func(map[string]any, map[string]any)
	merge = func(a, b map[string]any) {
		for k, v := range b {
			if m, ok := v.(map[string]any); ok {
				old, ok := a[k].(map[string]any)
				if !ok {
					old = map[string]any{}
					a[k] = old
				}
				merge(old, m)
			} else {
				a[k] = v
			}
		}
	}
	if left == nil {
		left = map[string]any{}
	}
	merge(left, right)
	var out f.FabricNetworkConfiguration
	_ = json.Unmarshal(jsonBytes(left), &out)
	return out
}

// 早期工件把“无需变更”实现成清空建议命令。只按工件固定目标恢复展示，
// 不改已保存/已提交命令、不读取latest，也不增加任何执行目标。
func restoreUnchangedTargetCommands(adapter string, target *f.FabricConfigTarget) {
	if target.Status != "unchanged" || len(target.Commands) > 0 {
		return
	}
	names := map[uuid.UUID]string{}
	if target.PortNames != nil {
		for id, name := range *target.PortNames {
			if parsed, err := uuid.Parse(id); err == nil {
				names[parsed] = name
			}
		}
	}
	if commands, err := configurationCompiler(adapter)(target.Configuration, names); err == nil {
		target.Commands = commands
	}
}
