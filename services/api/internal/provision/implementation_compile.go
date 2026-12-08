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
var volumeLayoutName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)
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
	if v.Layout != nil {
		if len(matches) != *v.Layout.MemberCount {
			return v, fmt.Sprintf("%s：匹配 %d 块盘，卷布局需要 %d 块。", v.MountPoint, len(matches), *v.Layout.MemberCount)
		}
		layout := *v.Layout
		paths := make([]string, 0, len(matches))
		for _, d := range matches {
			if !diskName.MatchString(d.Source) {
				return v, v.MountPoint + "：布局成员缺少稳定块设备身份。"
			}
			paths = append(paths, d.Source)
		}
		slices.Sort(paths)
		layout.Members = &paths
		layout.MemberCount = nil
		v.Layout = &layout
		v.Selector = nil
		return v, ""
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
	if layout := v.Layout; layout != nil {
		if v.Mode != "create" || v.Source != "" || v.Filesystem == "nfs4" || v.InitializerTargetId != nil ||
			!volumeLayoutName.MatchString(layout.Name) || (layout.Kind != "raid1" && layout.Kind != "lvm") {
			return bad()
		}
		count := len(values(layout.Members))
		if v.Selector != nil {
			if count != 0 || layout.MemberCount == nil {
				return bad()
			}
			count = *layout.MemberCount
		} else if layout.MemberCount != nil || !sortedVolumeMembers(values(layout.Members)) {
			return bad()
		}
		if count < 2 || count > 8 || layout.Kind == "raid1" && count != 2 {
			return bad()
		}
	}
	if v.MultipathMinPaths != nil && (!strings.HasPrefix(v.Source, "/dev/disk/by-id/dm-uuid-mpath-") ||
		v.Mode == "create" || *v.MultipathMinPaths < 1 || *v.MultipathMinPaths > 32) {
		return bad()
	}

	switch v.Filesystem {
	case "nfs4":
		if !nfsExport.MatchString(v.Source) || v.Mode == "create" {
			return bad()
		}
	case "xfs", "ext4":
		if v.Layout == nil && v.Selector == nil && !diskName.MatchString(v.Source) && (!fsUUID.MatchString(v.Source) || v.Mode == "create") {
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
func sortedVolumeMembers(members []string) bool {
	seen := map[string]bool{}
	for _, member := range members {
		if !diskName.MatchString(member) || seen[member] {
			return false
		}
		seen[member] = true
	}
	return true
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
				for _, m := range values(p.Modules) {
					if !hardwareModule.MatchString(m) {
						return invalid("无效的开机模块名：" + m)
					}
				}
				if p.StartupMode != nil && !p.StartupMode.Valid() ||
					len(value(p.StartupScript)) > 16384 || strings.ContainsRune(value(p.StartupScript), 0) ||
					(p.StartupScript != nil || p.StartupMode != nil) && (p.StartupMode == nil || *p.StartupMode != "disabled") && strings.TrimSpace(value(p.StartupScript)) == "" {
					return invalid("启动脚本需要有效的模式和 shell 内容")
				}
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
			layouts := map[string]bool{}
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
				if v.Layout != nil {
					name := string(v.Layout.Kind) + "/" + v.Layout.Name
					if layouts[name] {
						return invalid("同一主机重复指定卷布局：" + v.Layout.Name)
					}
					layouts[name] = true
					for _, member := range values(v.Layout.Members) {
						if devices[member] {
							return invalid("磁盘重复用于多个卷：" + member)
						}
						devices[member] = true
						uses[member] = append(uses[member], mountUse{id, v})
					}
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
			if u.v.Layout != nil {
				return invalid("组装卷成员不能跨主机共享：" + src)
			}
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
			t := bindImplementationNICs(targets[id], values(g.PortBindings))
			issues := map[string][]string{}
			n := h.ProvisionImplementationNode{TargetId: id, AssetId: t.asset, Label: t.label, Blocked: []string{}, Steps: []h.ProvisionImplementationStep{}, StageIssues: &issues}
			add := func(stage, kind string, round int, args, read []string) {
				step := h.ProvisionImplementationStep{Stage: &stage, Kind: kind, Round: &round, Arguments: args, Readback: read}
				identifyStep(t.asset, &step)
				n.Steps = append(n.Steps, step)
			}
			kernel := g.Os != nil && g.Os.KernelRelease != nil
			var bootPackages, software []pinnedPackage
			gpuDriver := t.requirements["gpu_driver"] != ""
			var approvedDriverVersion string
			for _, name := range slices.Sorted(maps.Keys(t.official)) {
				pkg := t.official[name]
				if strings.HasPrefix(name, "nvidia-driver-") {
					gpuDriver = true
					_, upstream, hasEpoch := strings.Cut(pkg.Version, ":")
					if !hasEpoch {
						upstream = pkg.Version
					}
					approvedDriverVersion, _, _ = strings.Cut(upstream, "-")
					if goal := t.versions["gpu_driver"]; goal != "" && !matchesRuntimeGoal(approvedDriverVersion, goal) {
						issues["os"] = append(issues["os"], "驱动包 "+name+"="+pkg.Version+" 与该服务器的驱动目标 "+goal+" 不符")
					}
				}
				// 带明确启动内核的方案先装内核和 headers。驱动（含预编译 NVIDIA 模块）
				// 在目标内核已启动后安装，其余软件共用该次 APT 事务。
				if kernel && (strings.HasPrefix(name, "linux-image-") || strings.HasPrefix(name, "linux-headers-") ||
					(strings.HasPrefix(name, "linux-modules-") && !strings.HasPrefix(name, "linux-modules-nvidia-"))) {
					bootPackages = append(bootPackages, pkg)
				} else {
					software = append(software, pkg)
				}
			}
			osRound := 1
			if kernel {
				if len(bootPackages) > 0 {
					add("os", "apt_packages", osRound, []string{jsonText(bootPackages)}, []string{"dpkg-query", "-W"})
				}
				add("os", "kernel", osRound, []string{*g.Os.KernelRelease}, []string{"uname", "-r"})
				osRound++
			}
			if len(software) > 0 {
				add("os", "apt_packages", osRound, []string{jsonText(software)}, []string{"dpkg-query", "-W"})
				osRound++
			}
			var osModules []string
			if g.Os != nil {
				osModules = slices.Clone(values(g.Os.Modules))
				slices.Sort(osModules)
				osModules = slices.Compact(osModules)
				for _, module := range osModules {
					add("os", "module", osRound, []string{module}, []string{"test", "-d", "/sys/module/" + strings.ReplaceAll(module, "-", "_")})
				}
			}
			if (t.kind == "gpuServer" || t.kind == "computeTray") && gpuDriver {
				if kernel {
					add("os", "driver_module", osRound, []string{*g.Os.KernelRelease}, []string{"modinfo", "-k", *g.Os.KernelRelease, "nvidia"})
				}
				add("os", "gpu_inventory", osRound, []string{"nvidia"}, []string{"nvidia-smi", "--query-gpu=uuid,driver_version", "--format=csv,noheader"})
				if t.versions["gpu_driver"] == "" && approvedDriverVersion != "" {
					add("os", "runtime_version", osRound, []string{"gpu_driver", approvedDriverVersion}, []string{"nvidia-smi", "--query-gpu=driver_version", "--format=csv,noheader"})
				}
			}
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
					continue // 已从签名索引编译成各轮的 apt_packages。
				case "runtime_version":
					if x.Arguments[0] == "kernel" && kernel {
						if required := t.requirements["kernel"]; required != "" && !matchesRuntimeGoal(*g.Os.KernelRelease, required) {
							issues["os"] = append(issues["os"], "所选内核不符合项目要求："+required)
						}
						continue
					}
					add("os", x.Kind, osRound, x.Arguments, x.Readback)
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
			managementIPs := map[string]bool{}
			for i, setting := range networks {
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
					purpose := implementationNetworkPurpose(l)
					if (purpose == "management" || purpose == "inband") && t.hostKey != "" && t.host != nil {
						oldIP, _ := netip.ParseAddr(*t.host)
						for _, cidr := range cidrs {
							if prefix, err := netip.ParsePrefix(cidr); err == nil && prefix.Addr().BitLen() == oldIP.BitLen() {
								managementIPs[prefix.Addr().String()] = true
							}
						}
					}
					if l.RoceVersion != nil && *l.RoceVersion == 2 && len(cidrs) > 0 {
						bindings = append(bindings, map[string]any{"link": l, "cidrs": cidrs, "vlan": vlan, "bond": bond})
						spec.Compute = spec.Compute || implementationNetworkPurpose(l) == "gpu_compute"
					}
				}
				if spec.Compute {
					networks[i].Value = jsonText(spec)
				}
			}
			if len(networks) > 0 {
				args := []string{jsonText(networks), jsonText(networkLinks)}
				if len(managementIPs) == 1 {
					for address := range managementIPs {
						args = append(args, address)
					}
				}
				add("network", "host_network_batch", 1, args, []string{"netplan", "get", ";", "ip", "-j", "address"})
			}
			for _, binding := range bindings {
				add("network", "rdma_binding", 1, []string{jsonText(binding)}, []string{"rdma", "link", "show"})
			}
			if g.Post != nil {
				modules := slices.Clone(values(g.Post.Modules))
				slices.Sort(modules)
				for _, module := range slices.Compact(modules) {
					if !slices.Contains(osModules, module) {
						add("post", "module", 1, []string{module}, []string{"test", "-d", "/sys/module/" + strings.ReplaceAll(module, "-", "_")})
					}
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
				if p.StartupMode != nil || p.StartupScript != nil {
					mode := "systemd"
					if p.StartupMode != nil {
						mode = string(*p.StartupMode)
					}
					add("post", "startup_script", 1, []string{mode, value(p.StartupScript)}, []string{"systemctl", "cat"})
				}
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
				args := []string{v.Name, state, boot}
				if v.Active && v.HealthCheck != nil {
					args = append(args, string(*v.HealthCheck))
				}
				add("post", "service", 1, args, []string{"systemctl", "show", v.Name, "-p", "ActiveState", "-p", "UnitFileState"})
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
				if (a.Kind == "runtime_version" || a.Kind == "gpu_inventory") && (b.Kind != "runtime_version" && b.Kind != "gpu_inventory") {
					return 1
				}
				if (b.Kind == "runtime_version" || b.Kind == "gpu_inventory") && (a.Kind != "runtime_version" && a.Kind != "gpu_inventory") {
					return -1
				}
				return 0
			})
			nodes = append(nodes, n)
		}
	}
	addComputeRouteProbes(nodes)
	return nodes
}
