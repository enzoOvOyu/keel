package provision

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/kdomanski/iso9660"
	"gopkg.in/yaml.v3"
)

//go:embed ubuntu_install.py
var ubuntuInstallHook string

func ubuntuKernelFile(iso *os.File, name string) (io.ReadSeeker, error) {
	img, err := iso9660.OpenImage(iso)
	if err != nil {
		return nil, err
	}
	dir, err := img.RootDir()
	if err != nil {
		return nil, err
	}
	for _, part := range []string{"casper", name} {
		children, e := dir.GetAllChildren()
		if e != nil {
			return nil, e
		}
		var next *iso9660.File
		for _, child := range children {
			if strings.EqualFold(child.Name(), part) {
				next = child
				break
			}
		}
		if next == nil {
			return nil, fmt.Errorf("ISO 缺少 casper/%s", name)
		}
		dir = next
	}
	reader, ok := dir.Reader().(io.ReadSeeker)
	if !ok {
		return nil, fmt.Errorf("ISO 中 %s 不是可读文件", name)
	}
	return reader, nil
}
func (b ubuntuBootstrap) netplan(bootMAC string) map[string]any {
	macs := b.MACs
	if len(macs) == 0 {
		macs = []string{bootMAC}
	}
	netplan := map[string]any{"version": 2}
	physical := map[string]any{}
	netplan["ethernets"] = physical
	var iface map[string]any
	var parent string
	var members []string
	for _, mac := range macs {
		parent = "kp-" + strings.ReplaceAll(mac, ":", "")
		members = append(members, parent)
		iface = map[string]any{"match": map[string]string{"macaddress": mac}}
		if b.MTU != 0 {
			iface["mtu"] = b.MTU
		}
		physical[parent] = iface
	}
	if b.Bond != "" {
		parent = b.Bond
		iface = map[string]any{"interfaces": members, "parameters": map[string]string{"mode": b.BondMode}}
		netplan["bonds"] = map[string]any{parent: iface}
	}
	if b.VLAN > 0 {
		// A physical interface name is site-specific. Use a stable VLAN id for bootstrap, shared with the workbench.
		vlan := bootstrapVLANName(b.Bond, b.VLAN)
		iface = map[string]any{"id": b.VLAN, "link": parent}
		netplan["vlans"] = map[string]any{vlan: iface}
	}
	if len(b.Addresses) == 0 {
		iface["dhcp4"] = true
		iface["dhcp6"] = true
		return netplan
	}
	var ips []string
	var routes, rules []map[string]any
	for _, a := range b.Addresses {
		p, err := netip.ParsePrefix(a.Cidr)
		if err != nil {
			continue
		}
		ips = append(ips, p.String())
		if a.RouteTable != nil && a.RulePriority != nil {
			source := value(a.SourceCidr)
			if source == "" {
				source = netip.PrefixFrom(p.Addr(), p.Addr().BitLen()).String()
			}
			rules = append(rules, map[string]any{"from": source, "table": *a.RouteTable, "priority": *a.RulePriority})
			route := map[string]any{"to": p.Masked().String(), "table": *a.RouteTable}
			if p.Addr().Is4() {
				route["scope"] = "link"
			}
			routes = append(routes, route)
		}
		if a.Gateway != nil {
			dst := "::/0"
			if p.Addr().Is4() {
				dst = "0.0.0.0/0"
			}
			route := map[string]any{"to": dst, "via": *a.Gateway}
			if a.RouteTable != nil {
				route["table"] = *a.RouteTable
			}
			routes = append(routes, route)
		}
	}
	iface["addresses"] = ips
	if len(routes) > 0 {
		iface["routes"] = routes
	}
	if len(rules) > 0 {
		iface["routing-policy"] = rules
	}
	return netplan
}
func bootstrapVLANName(bond string, vlan int) string {
	if bond != "" {
		return fmt.Sprintf("%s.%d", bond, vlan)
	}
	return fmt.Sprintf("kmv%d", vlan)
}

func writeBootstrapNetwork(w http.ResponseWriter, row targetRecord) error {
	w.Header().Set("Content-Type", "text/yaml")
	return yaml.NewEncoder(w).Encode(map[string]any{"network": row.Config.Bootstrap.netplan(*row.Target.BootMac)})
}

func ubuntuSeed(row targetRecord, base string) ([]byte, error) {
	b := row.Config.Bootstrap
	var ips []string
	for _, a := range b.Addresses {
		ips = append(ips, a.Cidr)
	}
	if ips == nil {
		ips = []string{}
	}
	managementMACs := b.MACs
	if len(managementMACs) == 0 {
		managementMACs = []string{*row.Target.BootMac}
	}
	data, err := json.Marshal(map[string]any{"management_macs": managementMACs, "ticket": row.BootID, "boot_mac": *row.Target.BootMac, "disk": row.Config.Profile.TargetDisk, "report": base + "/report", "network": b.netplan(*row.Target.BootMac), "user": b.Access.Username, "addresses": ips})
	if err != nil {
		return nil, err
	}
	installFile := func(path string, body []byte) []string {
		return []string{"sh", "-c", "umask 077; printf %s \"$1\" | base64 -d > \"$2\"", "keel", base64.StdEncoding.EncodeToString(body), path}
	}
	hook := "/run/keel-install.py"
	name := row.Config.Hostname
	if name == "" {
		name = "keel-" + row.Target.AssetId.String()[:8]
	}
	recipe := map[string]any{"version": 1, "identity": map[string]string{"hostname": name, "username": b.Access.Username, "password": "!"},
		"ssh":            map[string]any{"install-server": true, "allow-pw": false, "authorized-keys": []string{b.PublicKey}},
		"storage":        map[string]any{"layout": map[string]any{"name": "direct", "match": map[string]string{"path": "/dev/keel-unresolved-install-disk"}}},
		"early-commands": [][]string{installFile(hook, []byte(physicalNICProbe+"\n"+ubuntuInstallHook)), installFile("/run/keel-install.json", data), {"python3", hook, "prepare"}},
		"late-commands":  [][]string{{"python3", hook, "stage"}}, "error-commands": [][]string{{"python3", hook, "failed"}}}
	body, err := yaml.Marshal(map[string]any{"autoinstall": recipe})
	return append([]byte("#cloud-config\n"), body...), err
}
func (s *Service) managedUbuntuArtifact(w http.ResponseWriter, r *http.Request, row targetRecord, base, kind string) error {
	switch kind {
	case "boot.ipxe":
		w.Header().Set("Content-Type", "text/plain")
		_, err := fmt.Fprintf(w, "#!ipxe\nkernel %s/vmlinuz initrd=initrd ip=dhcp BOOTIF=01-%s boot=casper iso-url=%s/image autoinstall ds=nocloud-net;s=%s/ ---\ninitrd --name initrd %s/initrd\nboot\n", base, strings.ReplaceAll(*row.Target.BootMac, ":", "-"), base, base, base)
		return err
	case "user-data":
		body, err := ubuntuSeed(row, base)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/yaml")
		_, err = w.Write(body)
		return err
	case "meta-data":
		w.Header().Set("Content-Type", "text/yaml")
		_, err := fmt.Fprintf(w, "instance-id: %s\n", row.BootID)
		return err
	case "vendor-data":
		w.WriteHeader(http.StatusOK)
		return nil
	default:
		file, err := os.Open(filepath.Join(s.Boot.Cache, row.Config.Profile.ImageDigest))
		if err != nil {
			return err
		}
		defer file.Close()
		reader, err := ubuntuKernelFile(file, kind)
		if err != nil {
			return businessFailure(422, "UBUNTU_INSTALL_MEDIA", "请选择包含 casper/vmlinuz 和 initrd 的 Ubuntu Live Server ISO")
		}
		info, err := file.Stat()
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, kind, info.ModTime(), reader)
		return nil
	}
}
