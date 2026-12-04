package fabric

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
)

const (
	cumulusAdapter = "cumulus-nvue-5.16.v1"
	nxosAdapter    = "cisco-nxos-10.4.v1"
	mlnxAdapter    = "nvidia-mlnxos-3.12.v1"
)

func nativeCLI(adapter string) bool { return adapter == nxosAdapter || adapter == mlnxAdapter }

var nxosInterface = regexp.MustCompile(`(?i)^Ethernet[0-9]+/[0-9]+(?:/[0-9]+)?$`)
var mlnxInterface = regexp.MustCompile(`(?i)^(?:ib ?)?[0-9]+/[0-9]+(?:/[0-9]+)?$`)

func cliVersionMatches(adapter, prefix, observed string) bool {
	if adapter == nxosAdapter {
		// Cisco reports train releases such as 10.4(3) and 10.4(3)F.
		return observed == prefix || strings.HasPrefix(observed, prefix+"(") || strings.HasPrefix(observed, prefix+".")
	}
	return observed == prefix || strings.HasPrefix(observed, prefix+".")
}

func nativeManagementAddressing(adapter string, configuration f.FabricNetworkConfiguration) f.FabricNetworkConfiguration {
	if nativeCLI(adapter) && configuration.Addressing != nil {
		addresses := slices.Clone(*configuration.Addressing)
		for i := range addresses {
			if addresses[i].Purpose != "management" {
				continue
			}
			// 旧表默认值来自 Cumulus。原生 CLI 使用 mgmt0，并保留设备现有的管理 VRF。
			if addresses[i].InterfaceName == "eth0" {
				addresses[i].InterfaceName = "mgmt0"
			}
			if addresses[i].Vrf != nil && *addresses[i].Vrf == "mgmt" {
				addresses[i].Vrf = nil
			}
		}
		configuration.Addressing = &addresses
	}
	return configuration
}

func configurationCompiler(adapter string) func(f.FabricNetworkConfiguration, map[uuid.UUID]string) ([][]string, error) {
	if !nativeCLI(adapter) {
		return configurationCommands
	}
	return func(c f.FabricNetworkConfiguration, names map[uuid.UUID]string) ([][]string, error) {
		return nativeConfigurationCommands(adapter, c, names)
	}
}

func nativeConfigurationCommands(adapter string, c f.FabricNetworkConfiguration, names map[uuid.UUID]string) ([][]string, error) {
	commands := [][]string{}
	add := func(args ...string) { commands = append(commands, args) }
	if c.Roce != nil || c.Routing != nil {
		return nil, fmt.Errorf("此适配器仅支持设备基线和端口配置")
	}
	if b := c.Baseline; b != nil {
		if b.Hostname != nil {
			if !validConfigurationHostname(*b.Hostname) {
				return nil, fmt.Errorf("无效的主机名")
			}
			add("hostname", *b.Hostname)
		}
		if b.Timezone != nil || b.NtpServers != nil || b.DnsServers != nil {
			return nil, fmt.Errorf("当前适配器的基线仅支持主机名")
		}
	}
	if c.Addressing != nil {
		for _, a := range *c.Addressing {
			if a.Purpose != "management" || a.InterfaceName != "mgmt0" || len(a.Addresses) != 1 || a.Gateway != nil ||
				a.Vrf != nil && *a.Vrf != "management" {
				return nil, fmt.Errorf("当前适配器的地址配置支持单个管理 IPv4 地址，网关单独实施")
			}
			prefix, err := netip.ParsePrefix(a.Addresses[0])
			if err != nil || !prefix.Addr().Is4() {
				return nil, fmt.Errorf("无效的管理 IPv4 地址")
			}
			if adapter == mlnxAdapter {
				add("no", "interface", "mgmt0", "dhcp")
				add("interface", "mgmt0", "ip", "address", prefix.Addr().String(), "/"+strconv.Itoa(prefix.Bits()))
			} else {
				add("interface", "mgmt0")
				add("ip", "address", prefix.String())
				add("exit")
			}
		}
	}
	if c.Ports == nil {
		return commands, nil
	}
	for _, port := range *c.Ports {
		name := names[port.PortId]
		if port.Speed != nil || port.Fec != nil || port.Mtu != nil || port.Breakout != nil || port.BondName != nil || port.Switchport != nil || port.Description != nil {
			return nil, fmt.Errorf("此适配器支持观测端口的管理启停")
		}
		if port.AdminState == nil {
			continue
		}
		state := []string{"shutdown"}
		if *port.AdminState == "up" {
			state = []string{"no", "shutdown"}
		}
		if adapter == mlnxAdapter {
			if !mlnxInterface.MatchString(name) {
				return nil, fmt.Errorf("InfiniBand 端口缺少确认的接口名称")
			}
			path := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(name), "ib"))
			add(append([]string{"interface", "ib", path}, state...)...)
		} else {
			if !nxosInterface.MatchString(name) && !(name == "mgmt0" && *port.AdminState == "up") {
				return nil, fmt.Errorf("NX-OS 端口缺少确认的接口名称")
			}
			add("interface", name)
			add(state...)
			add("exit")
		}
	}
	return commands, nil
}

func nativeReviewedLine(adapter string, argv []string) bool {
	if len(argv) == 2 && argv[0] == "hostname" {
		return validConfigurationHostname(argv[1])
	}
	if len(argv) == 3 && argv[0] == "ip" && argv[1] == "address" && adapter == nxosAdapter {
		p, e := netip.ParsePrefix(argv[2])
		return e == nil && p.Addr().Is4()
	}
	if adapter == nxosAdapter {
		return (len(argv) == 2 && argv[0] == "interface" && (argv[1] == "mgmt0" || nxosInterface.MatchString(argv[1]))) ||
			slices.Equal(argv, []string{"shutdown"}) || slices.Equal(argv, []string{"no", "shutdown"}) || slices.Equal(argv, []string{"exit"})
	}
	if slices.Equal(argv, []string{"no", "interface", "mgmt0", "dhcp"}) {
		return true
	}
	if len(argv) == 6 && slices.Equal(argv[:4], []string{"interface", "mgmt0", "ip", "address"}) {
		p, e := netip.ParsePrefix(argv[4] + argv[5])
		return e == nil && p.Addr().Is4() && strings.HasPrefix(argv[5], "/")
	}
	return len(argv) >= 4 && argv[0] == "interface" && argv[1] == "ib" && mlnxInterface.MatchString(argv[2]) &&
		(slices.Equal(argv[3:], []string{"shutdown"}) || slices.Equal(argv[3:], []string{"no", "shutdown"}))
}
