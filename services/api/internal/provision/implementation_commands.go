package provision

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	h "keel/services/api/internal/platform/httpapi"
)

// 展示编译工件的真实命令和参数；依赖启动后硬件发现的值保留为运行时绑定。
func stageCommand(step h.ProvisionImplementationStep) string {
	args := step.Arguments
	switch step.Kind {
	case "apt_packages":
		var pkgs []pinnedPackage
		_ = json.Unmarshal([]byte(args[0]), &pkgs)
		lines := []string{}
		var files, names []string
		for _, p := range pkgs {
			spec := p.Name + "=" + p.Version
			name := p.Name + ".deb"
			names = append(names, p.Name)
			files = append(files, "./"+name)
			lines = append(lines, "# "+spec+" · SHA256 "+p.Digest, "apt-get download "+spec)
		}
		return strings.Join(append(lines, "# sha256sum 校验下载工件后按包名暂存", "apt-get -y --no-remove install "+strings.Join(files, " "), "dpkg-query -W "+strings.Join(names, " ")), "\n")
	case "kernel":
		return "uname -r\n# /boot/grub/grub.cfg → " + args[0] + "\nupdate-grub\ngrub-reboot \"$verified_menu_entry\""
	case "startup_script":
		switch args[0] {
		case "disabled":
			return "# 移除 Keel 管理的开机脚本和服务挂载"
		case "rc_local":
			return "# /etc/rc.local 执行后运行以下脚本\n" + args[1] + "\n# systemctl add-wants multi-user.target rc-local.service"
		default:
			return "# /usr/local/lib/keel/site-startup.sh\n" + args[1] + "\n# systemctl enable keel-site-startup.service"
		}
	case "driver_module", "gpu_inventory":
		return strings.Join(step.Readback, " ")
	case "module":
		return "/etc/modules-load.d/80-keel-" + args[0] + ".conf\n" + args[0] + "\nmodprobe " + args[0]
	case "host_network_batch":
		var settings []h.ProvisionAlignmentSetting
		_ = json.Unmarshal([]byte(args[0]), &settings)
		rows := []string{}
		for _, s := range settings {
			rows = append(rows, "/etc/netplan/99-keel-"+s.Name+".yaml", s.Value)
		}
		rows = append(rows, "netplan generate", "netplan apply", "ip -j address", "ip -j rule")
		if len(args) > 2 {
			rows = append(rows, "# Control-path changes require a fresh SSH identity check at "+args[2])
		}
		return strings.Join(rows, "\n")
	case "host_roce_version":
		return "# " + args[1] + "\ncma_roce_mode -d \"$bound_hca\" -p \"$bound_port\" -m 2\nsystemctl enable keel-host-roce-version-" + args[0] + ".service"
	case "host_roce":
		return rocePolicyCommands(args[0], args[1])
	case "rdma_binding":
		return "rdma link show\nnvidia-smi topo -m\nlldpctl -f json\n# " + args[0]
	case "volume":
		var v h.ProvisionImplementationVolume
		_ = json.Unmarshal([]byte(args[0]), &v)
		lines := []string{"# " + v.Source + " → " + v.MountPoint + " (" + string(v.Filesystem) + ")"}
		if layout := v.Layout; layout != nil {
			name := "keel-" + layout.Name
			devices := strings.Join(values(layout.Members), " ")
			if layout.Kind == "raid1" {
				lines = append(lines, "mdadm --create /dev/md/"+name+" --level=1 --raid-devices=2 "+devices)
			} else {
				lines = append(lines, "vgcreate "+name+" "+devices, "lvcreate -l 100%FREE -n data "+name)
			}
		}

		if v.Mode == "create" {
			lines = append(lines, "lsblk --json \"$device\"", "wipefs --no-act --json \"$device\"", "# 空白盘才初始化", "mkfs."+string(v.Filesystem)+" \"$device\"")
		}
		return strings.Join(append(lines, "systemctl daemon-reload", "systemctl enable --now \"$(systemd-escape --path --suffix=mount "+v.MountPoint+")\"", "findmnt --mountpoint "+v.MountPoint), "\n")
	case "timezone":
		return "timedatectl set-timezone " + args[1]
	case "service":
		command := "systemctl " + args[2] + " " + args[0] + "\nsystemctl " + args[1] + " " + args[0]
		if len(args) > 3 {
			command += map[string]string{"dcgm": "\ndcgmi discovery -l", "containerd": "\nctr version"}[args[3]]
		}
		return command
	case "service_state":
		action := "stop"
		if args[1] == "active" {
			action = "start"
		}
		return "systemctl " + action + " " + args[0]
	case "ntp":
		return "/etc/systemd/timesyncd.conf.d/80-keel.conf\n[Time]\nNTP=" + strings.Join(args, " ") + "\nsystemctl restart systemd-timesyncd"
	case "dns":
		return "/etc/systemd/resolved.conf.d/80-keel.conf\n[Resolve]\nDNS=" + strings.Join(args, " ") + "\nsystemctl restart systemd-resolved"
	case "sysctl":
		return "sysctl -w " + args[0] + "=" + args[1]
	case "runtime_version":
		return "# " + args[0] + " · " + args[1] + "\n" + versionProbe(args[0])
	}
	return strings.Join(step.Readback, " ")
}

func rocePolicyCommands(port, policy string) string {
	var p struct {
		Priority    *int  `json:"priority"`
		Priorities  []int `json:"priorities"`
		ECN         *bool `json:"ecn"`
		ECNPriority *int  `json:"ecn_priority"`
		Mark        *struct {
			Field           string
			Value, Priority int
		} `json:"traffic_mark"`
	}
	lines := []string{"# " + policy}
	if json.Unmarshal([]byte(policy), &p) != nil {
		return strings.Join(lines, "\n")
	}
	if m := p.Mark; m != nil {
		entries := fmt.Sprintf("%d:%d", m.Value, m.Priority)
		if m.Field == "pcp" {
			entries = fmt.Sprintf("%dnd:%d %dde:%d", m.Value, m.Priority, m.Value, m.Priority)
		}
		lines = append(lines, "dcb app replace dev \"$bound_netdev\" "+m.Field+"-prio "+entries)
	}
	if p.Priorities == nil && p.Priority != nil {
		p.Priorities = []int{*p.Priority}
		if p.ECNPriority == nil {
			p.ECNPriority = p.Priority
		}
	}
	var entries []string
	for _, priority := range p.Priorities {
		entries = append(entries, strconv.Itoa(priority)+":on")
	}
	if len(entries) != 0 {
		lines = append(lines, "dcb pfc set dev \"$bound_netdev\" prio-pfc "+strings.Join(entries, " "))
	}
	if p.ECN != nil && p.ECNPriority != nil {
		bit := "0"
		if *p.ECN {
			bit = "1"
		}
		for _, end := range []string{"roce_np", "roce_rp"} {
			lines = append(lines, "printf '"+bit+"' > /sys/class/net/\"$bound_netdev\"/ecn/"+end+"/enable/"+strconv.Itoa(*p.ECNPriority))
		}
	}
	return strings.Join(append(lines, "systemctl enable keel-host-roce-"+port+".service"), "\n")
}

func versionProbe(component string) string {
	switch component {
	case "os":
		return "cat /etc/os-release"
	case "kernel":
		return "uname -r"
	case "nvidia_driver", "gpu_driver":
		return "nvidia-smi --query-gpu=driver_version --format=csv,noheader"
	case "cuda":
		return "nvcc --version"
	case "ofed", "rdma_driver":
		return "ofed_info -s"
	default:
		return "dpkg-query -W"
	}
}
