package provision

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

// Keep only the selected management attachment in the installer. Compute and storage stay in Network.
type ubuntuBootstrap struct {
	Project       uuid.UUID                          `json:"project"`
	Access        h.ProvisionPXEAccess               `json:"access"`
	PublicKey     string                             `json:"public_key"`
	SiteInstaller bool                               `json:"site_installer,omitempty"`
	HostKey       string                             `json:"host_key,omitempty"`
	MACs          []string                           `json:"macs,omitempty"`
	Bond          string                             `json:"bond,omitempty"`
	BondMode      string                             `json:"bond_mode,omitempty"`
	VLAN          int                                `json:"vlan,omitempty"`
	MTU           int                                `json:"mtu,omitempty"`
	Addresses     []h.ProvisionImplementationAddress `json:"addresses,omitempty"`
}

func (b *ubuntuBootstrap) managedInstaller() bool { return b != nil && !b.SiteInstaller }

var bootLoginName = regexp.MustCompile("^[a-z_][a-z0-9_-]{0,30}$")

func bootstrapManagement(cfg InstallConfig, bootMAC string, pool *h.ProvisionPXEAddressPool, b *ubuntuBootstrap) (*cmdb.HostAddressIntent, error) {
	type candidate struct {
		link  h.ProvisionHostLink
		shape implementationNetwork
		score int
	}
	var choices []candidate
	keys := map[uuid.UUID]bool{}
	for _, link := range cfg.HostLinks {
		if implementationNetworkPurpose(link) != "inband" || link.Technology != "ethernet" {
			continue
		}
		key := link.ConnectionId
		bond := link.BondId != nil && link.BondOwnerId != nil && *link.BondOwnerId == cfg.Asset
		if bond {
			key = *link.BondId
		}
		if keys[key] {
			continue
		}
		keys[key] = true
		shape := implementationNetwork{Members: []implementationMember{{MAC: link.PermanentMac, Port: link.LocalPortId}}, Expected: 1, Bond: bond}
		for _, v := range cfg.ApprovedSettings {
			if v.Kind == "host_network" && v.Name == key.String() {
				if err := json.Unmarshal([]byte(v.Value), &shape); err != nil {
					return nil, err
				}
				break
			}
		}
		var fixed []h.ProvisionImplementationAddress
		_ = json.Unmarshal(shape.Policy["addresses"], &fixed)
		score := 0
		for _, m := range shape.Members {
			if m.MAC != nil && strings.EqualFold(*m.MAC, bootMAC) {
				score = 1
			}
		}
		if len(fixed) > 0 {
			score += 2
		}
		if slices.ContainsFunc(fixed, func(a h.ProvisionImplementationAddress) bool { return a.Gateway != nil && a.RouteTable == nil }) {
			score += 4
		}
		choices = append(choices, candidate{link, shape, score})
	}
	slices.SortStableFunc(choices, func(a, c candidate) int { return c.score - a.score })
	if len(choices) == 0 || len(choices) > 1 && choices[0].score == choices[1].score {
		if pool != nil || len(choices) > 1 {
			return nil, businessFailure(422, "PXE_MANAGEMENT_ATTACHMENT", "在装机交接中指定唯一的带内管理接口、Bond 或主网关："+cfg.Hostname)
		}
		// A dedicated deployment LAN can use its reserved DHCP address through the actual boot port.
		return nil, nil
	}
	c := choices[0]
	shape := c.shape
	_ = json.Unmarshal(shape.Policy["addresses"], &b.Addresses)
	_ = json.Unmarshal(shape.Policy["bond_name"], &b.Bond)
	_ = json.Unmarshal(shape.Policy["bond_mode"], &b.BondMode)
	_ = json.Unmarshal(shape.Policy["vlan_id"], &b.VLAN)
	_ = json.Unmarshal(shape.Policy["mtu"], &b.MTU)
	if shape.Bond && (b.Bond == "" || b.BondMode == "" || len(shape.Members) != shape.Expected || shape.Expected < 2) {
		return nil, businessFailure(422, "PXE_MANAGEMENT_BOND", "带内管理 Bond 需要完整成员和模式："+cfg.Hostname)
	}
	for _, m := range shape.Members {
		mac := value(m.MAC)
		if mac == "" && m.Port != nil && len(cfg.BootPaths) == 1 && cfg.BootPaths[0].TargetPortID == *m.Port {
			mac = bootMAC
		}
		normal, err := NormalizeBootMAC(mac)
		if err != nil {
			if pool == nil && len(b.Addresses) == 0 && !shape.Bond && b.VLAN == 0 {
				b.MACs = nil
				return nil, nil
			}
			return nil, businessFailure(422, "PXE_MANAGEMENT_MAC", "带内管理端口缺少已确认的网卡 MAC："+cfg.Hostname)
		}
		b.MACs = append(b.MACs, normal)
	}
	if pool == nil || len(b.Addresses) > 0 {
		return nil, nil
	}
	i := cmdb.HostAddressIntent{Target: cfg.Asset, Asset: cfg.Asset, Attachment: c.link.ConnectionId, Purpose: "inband", Domain: pool.AddressDomainId, Prefix: pool.PrefixId, Gateway: pool.Gateway, Start: pool.StartAddress, VLAN: b.VLAN, Bond: shape.Bond}
	if shape.Bond {
		i.Attachment = *c.link.BondId
	}
	if c.link.LocalPortId != nil {
		i.Port = *c.link.LocalPortId
	}
	return &i, nil
}

func (s *Service) prepareUbuntuBatch(r *http.Request, p *iam.Principal, in h.ProvisionBatchCreate, configs map[uuid.UUID]InstallConfig, macs map[uuid.UUID]string, release, revision, key uuid.UUID) error {
	if in.InstallerMode != nil && !in.InstallerMode.Valid() {
		return iam.Invalid
	}
	site := in.InstallerMode != nil && *in.InstallerMode == "site_script"
	if in.SshAccess == nil {
		if in.ManagementPool != nil || in.InstallerMode != nil && !site {
			return iam.Invalid
		}
		return nil
	}
	access := *in.SshAccess
	if !bootLoginName.MatchString(access.Username) || !site && access.Username == "root" || access.CredentialRef == "" {
		return businessFailure(422, "PXE_SSH_ACCOUNT", "请选择项目 SSH 密钥和有效的登录账户；Ubuntu 自动安装使用普通实施账户")
	}
	if s.ProvisionLoginPublicKey == nil {
		return iam.Unavailable
	}
	publicKey, err := s.ProvisionLoginPublicKey(r.Context(), *p, access.CredentialRef)
	if err != nil {
		return err
	}
	var intents []cmdb.HostAddressIntent
	for _, id := range in.AssetIds {
		cfg := configs[id]
		b := &ubuntuBootstrap{Project: *p.ProjectID, Access: access, PublicKey: publicKey, SiteInstaller: site}
		i, err := bootstrapManagement(cfg, macs[id], in.ManagementPool, b)
		if err != nil {
			return err
		}
		if i != nil {
			intents = append(intents, *i)
		}
		cfg.Bootstrap = b
		configs[id] = cfg
	}
	if len(intents) == 0 {
		return nil
	}
	if s.HostAddressPlan == nil || s.PublishAddressPlan == nil {
		return iam.Unavailable
	}
	rows, refs, err := s.HostAddressPlan(r.Context(), *p, revision, key, intents, true)
	if err != nil {
		return err
	}
	for _, row := range rows {
		cfg := configs[row.TargetId]
		if cfg.Bootstrap == nil || row.Cidr == nil || row.Status == "conflict" {
			return businessFailure(409, "PXE_MANAGEMENT_ADDRESS", "管理地址无法分配："+value(row.Reason))
		}
		cfg.Bootstrap.Addresses = append(cfg.Bootstrap.Addresses, h.ProvisionImplementationAddress{Cidr: *row.Cidr, ConnectionId: row.ConnectionId, Gateway: row.Gateway})
	}
	rel, err := s.PublishAddressPlan(r.Context(), *p, release, refs)
	if err != nil {
		return err
	}
	_, published, err := s.input(r, p, rel, revision)
	if err != nil {
		return err
	}
	for _, cfg := range published {
		if old, ok := configs[cfg.Asset]; ok && old.Bootstrap != nil {
			old.AlignmentPlan = &alignmentPlan{cfg.RuntimeRequirements, rel, cfg.ParameterRevision, cfg.Profile.Baseline, cfg.ApprovedSettings, cfg.HostLinks}
			configs[cfg.Asset] = old
		}
	}
	return nil
}

func (b ubuntuBootstrap) accepts(ip string) bool {
	if len(b.Addresses) == 0 {
		return true
	}
	addr, e := netip.ParseAddr(ip)
	if e != nil {
		return false
	}
	return slices.ContainsFunc(b.Addresses, func(a h.ProvisionImplementationAddress) bool {
		p, e := netip.ParsePrefix(a.Cidr)
		return e == nil && p.Addr() == addr
	})
}
