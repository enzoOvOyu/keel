package provision

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

func values[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}
func effectiveGroup(group h.ProvisionImplementationGroup, id uuid.UUID) h.ProvisionImplementationGroup {
	for _, v := range values(group.Overrides) {
		if v.TargetId != id {
			continue
		}
		if v.Os != nil {
			group.Os = v.Os
		}
		if v.Post != nil {
			group.Post = v.Post
		}
		if v.Volumes != nil {
			group.Volumes = v.Volumes
		}
		if v.Packages != nil {
			group.Packages = *v.Packages
		}
		if v.Services != nil {
			group.Services = *v.Services
		}
	}
	return group
}

var mountPath = regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`)
var diskName = regexp.MustCompile(`^/dev/disk/by-id/[a-zA-Z0-9_.:+-]+$`)
var fsUUID = regexp.MustCompile(`^UUID=[a-fA-F0-9-]+$`)
var nfsExport = regexp.MustCompile(`^(\[[a-fA-F0-9:]+\]|[A-Za-z0-9.-]+):/[a-zA-Z0-9_./-]*$`)
var hardwareModule = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,63}$`)
var kernelABI = regexp.MustCompile(`^[0-9][a-zA-Z0-9._+-]{1,127}$`)
var zoneName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_+-]*(/[a-zA-Z][a-zA-Z0-9_+-]*)*$`)
var dnsName = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,251}[a-zA-Z0-9])?$`)
var managedSysctls = map[string][2]int{"vm.swappiness": {0, 200}, "vm.max_map_count": {1, 2147483647}, "net.core.rmem_max": {1, 2147483647}, "net.core.wmem_max": {1, 2147483647}}

// 按本台当前装机身份的完整发现结果解析组规则，使用冻结的稳定源执行。
func resolveDataVolume(v h.ProvisionImplementationVolume, discovered *[]h.ProvisionDiscoveredVolume) (h.ProvisionImplementationVolume, string) {
	if v.Selector == nil {
		return v, ""
	}
	if discovered == nil {
		return v, v.MountPoint + "：尚无本批次的完整本地盘发现，可在单机例外指定稳定设备。"
	}
	var matches []h.ProvisionDiscoveredVolume
	for _, d := range *discovered {
		if d.Media != string(v.Selector.Media) || v.Selector.MinCapacityBytes != nil && d.CapacityBytes < *v.Selector.MinCapacityBytes {
			continue
		}
		fs, mount := value(d.Filesystem), value(d.MountPoint)
		if mount != "" && mount != v.MountPoint || v.Mode == "create" && fs != "" || v.Mode != "create" && fs != string(v.Filesystem) {
			continue
		}
		matches = append(matches, d)
	}
	if len(matches) != 1 {
		return v, fmt.Sprintf("%s：%d 个本地盘符合规则，需要在单机例外指定一个稳定设备。", v.MountPoint, len(matches))
	}
	src := matches[0].Source
	if !diskName.MatchString(src) && (!fsUUID.MatchString(src) || v.Mode == "create") {
		return v, v.MountPoint + "：命中的设备尚无适用的稳定块设备身份。"
	}
	v.Source = src
	v.Selector = nil
	return v, ""
}

func checkVolume(v h.ProvisionImplementationVolume) error {
	bad := func() error {
		return businessFailure(422, "IMPLEMENTATION_VOLUME", "请指定稳定卷身份、数据挂载点及适用文件系统："+v.MountPoint)
	}
	if !mountPath.MatchString(v.MountPoint) || path.Clean(v.MountPoint) != v.MountPoint {
		return bad()
	}
	root := strings.Split(strings.TrimPrefix(v.MountPoint, "/"), "/")[0]
	if slices.Contains([]string{"", "boot", "dev", "sys", "proc", "run", "etc", "usr", "bin", "lib", "sbin", "root", "var"}, root) {
		return bad()
	}
	switch v.Mode {
	case "existing", "mount", "create":
	default:
		return bad()
	}
	if v.Selector != nil {
		if v.Source != "" || v.Filesystem == "nfs4" || !slices.Contains([]string{"nvme", "ssd", "hdd"}, string(v.Selector.Media)) || v.Selector.MinCapacityBytes != nil && *v.Selector.MinCapacityBytes < 1 {
			return bad()
		}
	}
	switch v.Filesystem {
	case "nfs4":
		if !nfsExport.MatchString(v.Source) || v.Mode == "create" {
			return bad()
		}
	case "xfs", "ext4":
		if v.Selector == nil && !diskName.MatchString(v.Source) && (!fsUUID.MatchString(v.Source) || v.Mode == "create") {
			return bad()
		}
	default:
		return bad()
	}
	for _, o := range values(v.Options) {
		if !slices.Contains([]string{"defaults", "ro", "rw", "nodev", "nosuid", "noexec", "noatime", "relatime", "_netdev", "nofail", "hard", "sync"}, o) {
			return bad()
		}
	}
	return nil
}
func validateStageGroups(groups []h.ProvisionImplementationGroup, targets map[uuid.UUID]implementationTarget) error {
	invalid := func(field string) error { return businessFailure(422, "IMPLEMENTATION_PARAMETER", field) }
	type mountUse struct {
		id uuid.UUID
		v  h.ProvisionImplementationVolume
	}
	uses := map[string][]mountUse{}
	for _, g := range groups {
		overrides := map[uuid.UUID]bool{}
		for _, v := range values(g.Overrides) {
			if overrides[v.TargetId] || !slices.Contains(g.TargetIds, v.TargetId) {
				return invalid(g.Name + " 的单机例外不属于本组或重复")
			}
			overrides[v.TargetId] = true
		}
		for _, id := range g.TargetIds {
			one := effectiveGroup(g, id)
			single := one
			single.TargetIds = []uuid.UUID{id}
			single.Addresses = nil
			if err := validateImplementation([]h.ProvisionImplementationGroup{single}, targets); err != nil {
				return err
			}
			if os := one.Os; os != nil {
				if os.KernelRelease != nil && !kernelABI.MatchString(*os.KernelRelease) {
					return invalid("目标内核需要已批准的发行版内核 release")
				}
				for _, m := range values(os.Modules) {
					if !hardwareModule.MatchString(m) {
						return invalid("内核模块名无效：" + m)
					}
				}
			}
			if p := one.Post; p != nil {
				if p.Timezone != nil && !zoneName.MatchString(*p.Timezone) {
					return invalid("时区名称无效")
				}
				for _, ip := range values(p.DnsServers) {
					if _, e := netip.ParseAddr(ip); e != nil {
						return invalid("DNS 需要有效 IP 地址：" + ip)
					}
				}
				for _, host := range values(p.NtpServers) {
					if _, e := netip.ParseAddr(host); e != nil && !dnsName.MatchString(host) {
						return invalid("NTP 地址无效：" + host)
					}
				}
				if p.Sysctls != nil {
					for k, v := range *p.Sysctls {
						lim, ok := managedSysctls[k]
						var n int
						_, err := fmt.Sscanf(v, "%d", &n)
						if !ok || err != nil || fmt.Sprint(n) != v || n < lim[0] || n > lim[1] {
							return invalid("系统参数超出支持范围：" + k)
						}
					}
				}
			}
			mounts := map[string]bool{}
			devices := map[string]bool{}
			for _, v := range values(one.Volumes) {
				if err := checkVolume(v); err != nil {
					return err
				}
				if mounts[v.MountPoint] {
					return invalid("同一主机重复指定挂载点：" + v.MountPoint)
				}
				mounts[v.MountPoint] = true
				v, msg := resolveDataVolume(v, targets[id].volumes)
				if msg != "" {
					continue
				}
				if v.Filesystem != "nfs4" {
					if devices[v.Source] {
						return invalid("同一设备在本机重复用于多个挂载点：" + v.Source)
					}
					devices[v.Source] = true
					uses[v.Source] = append(uses[v.Source], mountUse{id, v})
				}
			}
		}
	}
	for src, entries := range uses {
		if len(entries) < 2 {
			if v := entries[0]; v.v.InitializerTargetId != nil && *v.v.InitializerTargetId != v.id {
				return invalid("初始化者不在卷的实施范围内：" + src)
			}
			continue
		}
		var writer uuid.UUID
		members := map[uuid.UUID]bool{}
		creates := false
		for _, u := range entries {
			members[u.id] = true
			if u.v.Mode == "create" {
				creates = true
			}
			if u.v.InitializerTargetId != nil {
				if writer != uuid.Nil && writer != *u.v.InitializerTargetId {
					return invalid("共享卷指定了多个初始化者：" + src)
				}
				writer = *u.v.InitializerTargetId
			}
			if !slices.Contains(values(u.v.Options), "ro") {
				return invalid("普通文件系统跨主机采用时必须只读，或选择受支持的共享存储协议：" + src)
			}
		}
		if creates && !members[writer] {
			return invalid("共享卷需要指定唯一初始化主机：" + src)
		}
	}
	return nil
}

func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }

func implementationNodes(plan h.ProvisionImplementationPlan, targets map[uuid.UUID]implementationTarget) []h.ProvisionImplementationNode {
	nodes := []h.ProvisionImplementationNode{}
	for _, group := range plan.Groups {
		for _, id := range group.TargetIds {
			g := effectiveGroup(group, id)
			t := targets[id]
			issues := map[string][]string{}
			n := h.ProvisionImplementationNode{TargetId: id, AssetId: t.asset, Label: t.label, Blocked: []string{}, Steps: []h.ProvisionImplementationStep{}, StageIssues: &issues}
			add := func(stage, kind string, round int, args, read []string) {
				step := h.ProvisionImplementationStep{Stage: &stage, Kind: kind, Round: &round, Arguments: args, Readback: read}
				key := uuid.NewSHA1(t.asset, []byte(jsonText(step))).String()
				step.StepId = &key
				// 精确记录进入执行器的参数；动态设备名在同一段脚本中按实际硬件身份解析。
				cmd := stageCommand(step)
				step.Command = &cmd
				n.Steps = append(n.Steps, step)
			}
			kernel := g.Os != nil && g.Os.KernelRelease != nil
			driverRound := 1
			if kernel {
				driverRound = 2
			}
			kernpkgs, drivers := []pinnedPackage{}, []pinnedPackage{}
			for _, name := range slices.Sorted(maps.Keys(t.official)) {
				pkg := t.official[name]
				if goal := t.versions["gpu_driver"]; goal != "" && strings.HasPrefix(name, "nvidia-driver-") {
					_, upstream, hasEpoch := strings.Cut(pkg.Version, ":")
					if !hasEpoch {
						upstream = pkg.Version
					}
					upstream, _, _ = strings.Cut(upstream, "-")
					if !matchesRuntimeGoal(upstream, goal) {
						issues["os"] = append(issues["os"], "驱动包 "+name+"="+pkg.Version+" 与该服务器的驱动目标 "+goal+" 不符")
					}
				}
				if strings.HasPrefix(name, "linux-image-") || strings.HasPrefix(name, "linux-headers-") || strings.HasPrefix(name, "linux-modules-") {
					kernpkgs = append(kernpkgs, pkg)
				} else {
					drivers = append(drivers, pkg)
				}
			}
			addPkgs := func(list []pinnedPackage, round int) {
				if len(list) > 0 {
					add("os", "apt_packages", round, []string{jsonText(list)}, []string{"dpkg-query", "-W"})
				}
			}
			addPkgs(kernpkgs, 1)
			if kernel {
				add("os", "kernel", 1, []string{*g.Os.KernelRelease}, []string{"uname", "-r"})
			}
			addPkgs(drivers, driverRound)
			inherited, blocked := inheritedImplementationSteps(t, g)
			for _, msg := range blocked {
				stage := "network"
				if strings.Contains(msg, "软件包") {
					stage = "os"
				} else if strings.Contains(msg, "服务") {
					stage = "post"
				}
				issues[stage] = append(issues[stage], msg)
			}
			networks := []h.ProvisionAlignmentSetting{}
			for _, x := range inherited {
				switch x.Kind {
				case "driver_package", "software_package":
					continue // 已从签名索引编译为同一组 apt_packages。
				case "runtime_version":
					if x.Arguments[0] == "kernel" && kernel {
						if required := t.requirements["kernel"]; required != "" && !matchesRuntimeGoal(*g.Os.KernelRelease, required) {
							issues["os"] = append(issues["os"], "所选内核不符合项目要求："+required)
						}
						continue
					}
					verifyRound := driverRound
					if len(drivers) > 0 || len(kernpkgs) > 0 || kernel {
						verifyRound++
					}
					add("os", x.Kind, verifyRound, x.Arguments, x.Readback)
				case "timezone", "service_state":
					add("post", x.Kind, 1, x.Arguments, x.Readback)
				case "host_network":
					networks = append(networks, h.ProvisionAlignmentSetting{Kind: "host_network", Name: x.Arguments[0], Value: x.Arguments[1]})
				default:
					add("network", x.Kind, 1, x.Arguments, x.Readback)
				}
			}
			var bindings []map[string]any
			networkLinks := []h.ProvisionHostLink{}
			for _, setting := range networks {
				var spec implementationNetwork
				if json.Unmarshal([]byte(setting.Value), &spec) != nil {
					continue
				}
				var addresses []struct {
					CIDR string `json:"cidr"`
				}
				var bond string
				var vlan int
				_ = json.Unmarshal(spec.Policy["addresses"], &addresses)
				_ = json.Unmarshal(spec.Policy["bond_name"], &bond)
				_ = json.Unmarshal(spec.Policy["vlan_id"], &vlan)
				cidrs := []string{}
				for _, a := range addresses {
					cidrs = append(cidrs, a.CIDR)
				}
				for _, l := range t.links {
					if l.ConnectionId.String() != setting.Name && (l.BondId == nil || l.BondId.String() != setting.Name) {
						continue
					}
					networkLinks = append(networkLinks, l)
					if l.RoceVersion != nil && *l.RoceVersion == 2 && len(cidrs) > 0 {
						bindings = append(bindings, map[string]any{"link": l, "cidrs": cidrs, "vlan": vlan, "bond": bond})
					}
				}
			}
			if len(networks) > 0 {
				add("network", "host_network_batch", 1, []string{jsonText(networks), jsonText(networkLinks)}, []string{"netplan", "get", ";", "ip", "-j", "address"})
			}
			for _, binding := range bindings {
				add("network", "rdma_binding", 1, []string{jsonText(binding)}, []string{"rdma", "link", "show"})
			}
			if g.Os != nil {
				for _, m := range values(g.Os.Modules) {
					add("os", "module", driverRound, []string{m}, []string{"test", "-d", "/sys/module/" + strings.ReplaceAll(m, "-", "_")})
				}
			}
			for _, v := range values(g.Volumes) {
				v, msg := resolveDataVolume(v, t.volumes)
				if msg != "" {
					issues["disk"] = append(issues["disk"], msg)
					continue
				}
				if v.Mode == "create" && v.InitializerTargetId != nil && *v.InitializerTargetId != id {
					v.Mode = "mount"
				}
				add("disk", "volume", 1, []string{jsonText(v)}, []string{"findmnt", "--mountpoint", v.MountPoint})
			}
			if p := g.Post; p != nil {
				if p.Timezone != nil {
					existing := slices.IndexFunc(t.settings, func(s h.ProvisionAlignmentSetting) bool { return s.Kind == "timezone" })
					if existing < 0 {
						add("post", "timezone", 1, []string{"timezone", *p.Timezone}, []string{"timedatectl", "show", "-p", "Timezone"})
					} else if t.settings[existing].Value != *p.Timezone {
						issues["post"] = append(issues["post"], "时区与已交接的项目基线不同")
					}
				}
				if p.NtpServers != nil {
					add("post", "ntp", 1, *p.NtpServers, []string{"timedatectl", "show-timesync", "-p", "ServerName"})
				}
				if p.DnsServers != nil {
					add("post", "dns", 1, *p.DnsServers, []string{"resolvectl", "dns"})
				}
				if p.Sysctls != nil {
					for _, k := range slices.Sorted(maps.Keys(*p.Sysctls)) {
						add("post", "sysctl", 1, []string{k, (*p.Sysctls)[k]}, []string{"sysctl", "-n", k})
					}
				}
			}
			for _, v := range g.Services {
				state, boot := "stop", "disable"
				if v.Active {
					state = "start"
				}
				if v.Enabled {
					boot = "enable"
				}
				add("post", "service", 1, []string{v.Name, state, boot}, []string{"systemctl", "show", v.Name, "-p", "ActiveState", "-p", "UnitFileState"})
			}
			order := map[string]int{"os": 0, "network": 1, "disk": 2, "post": 3}
			slices.SortStableFunc(n.Steps, func(a, b h.ProvisionImplementationStep) int {
				if d := order[*a.Stage] - order[*b.Stage]; d != 0 {
					return d
				}
				if d := *a.Round - *b.Round; d != 0 {
					return d
				}
				if a.Kind == "host_network_batch" && b.Kind != "host_network_batch" {
					return -1
				}
				if b.Kind == "host_network_batch" && a.Kind != "host_network_batch" {
					return 1
				}
				if a.Kind == "runtime_version" && b.Kind != "runtime_version" {
					return 1
				}
				if b.Kind == "runtime_version" && a.Kind != "runtime_version" {
					return -1
				}
				return 0
			})
			nodes = append(nodes, n)
		}
	}
	return nodes
}
