package fabric

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

const defaultSwitchportBridge = "br_default"

// NVUE 接受 VLAN 与接口范围。此处的名称只代表一个桥或一个已绑定的接口。
var switchportBridgeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,14}$`)
var switchportInterfaceName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.:]{0,14}$`)

func normalizedSwitchport(value f.FabricSwitchportIntent) (f.FabricSwitchportIntent, error) {
	fail := func(message string) (f.FabricSwitchportIntent, error) {
		return value, taskError("INVALID_SWITCHPORT", message)
	}
	if value.BridgeName == nil {
		bridge := defaultSwitchportBridge
		value.BridgeName = &bridge
	}
	if !switchportBridgeName.MatchString(*value.BridgeName) {
		return fail("The bridge name must be a valid Cumulus interface name")
	}
	validVLAN := func(v int) bool { return v >= 1 && v <= 4094 }
	switch value.Mode {
	case "access":
		if value.AccessVlan == nil || !validVLAN(*value.AccessVlan) || value.AllowedVlans != nil || value.NativeVlan != nil {
			return fail("An access port needs exactly one access VLAN between 1 and 4094")
		}
	case "trunk":
		if value.AccessVlan != nil || value.AllowedVlans == nil || len(*value.AllowedVlans) == 0 {
			return fail("A trunk needs a nonempty tagged VLAN list and an optional distinct native VLAN")
		}
		vlans := slices.Clone(*value.AllowedVlans)
		slices.Sort(vlans)
		if len(vlans) != len(slices.Compact(vlans)) || slices.ContainsFunc(vlans, func(v int) bool { return !validVLAN(v) }) {
			return fail("Tagged VLANs must be unique and between 1 and 4094")
		}
		if value.NativeVlan != nil && (!validVLAN(*value.NativeVlan) || slices.Contains(vlans, *value.NativeVlan)) {
			return fail("The native VLAN must be between 1 and 4094 and distinct from the tagged VLANs")
		}
		value.AllowedVlans = &vlans
	default:
		return fail("The switchport mode must be access or trunk")
	}
	return value, nil
}

func switchportCommands(ports []f.FabricPortConfig, names map[uuid.UUID]string) ([][]string, error) {
	byInterface := map[string]f.FabricSwitchportIntent{}
	bridgeVlans := map[string]map[int]bool{}
	for _, port := range ports {
		if port.Switchport == nil {
			continue
		}
		intent, err := normalizedSwitchport(*port.Switchport)
		if err != nil {
			return nil, err
		}
		name := names[port.PortId]
		if port.BondName != nil {
			name = *port.BondName
		}
		if !switchportInterfaceName.MatchString(name) || name == *intent.BridgeName {
			return nil, taskError("INVALID_SWITCHPORT_INTERFACE", "A switchport requires a single bound port or bond interface")
		}
		if previous, exists := byInterface[name]; exists && string(jsonBytes(previous)) != string(jsonBytes(intent)) {
			return nil, taskError("SWITCHPORT_INTENT_CONFLICT", "Incompatible switchport settings for interface "+name)
		}
		byInterface[name] = intent
		bridge := *intent.BridgeName
		if bridgeVlans[bridge] == nil {
			bridgeVlans[bridge] = map[int]bool{}
		}
		switch intent.Mode {
		case "access":
			bridgeVlans[bridge][*intent.AccessVlan] = true
		case "trunk":
			for _, vlan := range *intent.AllowedVlans {
				bridgeVlans[bridge][vlan] = true
			}
			if intent.NativeVlan != nil {
				bridgeVlans[bridge][*intent.NativeVlan] = true
			}
		}
	}
	var commands [][]string
	for _, bridge := range slices.Sorted(maps.Keys(bridgeVlans)) {
		vlans := slices.Sorted(maps.Keys(bridgeVlans[bridge]))
		commands = append(commands, []string{"nv", "set", "bridge", "domain", bridge, "type", "vlan-aware"},
			[]string{"nv", "set", "bridge", "domain", bridge, "vlan", vlanRanges(vlans)})
	}
	for _, name := range slices.Sorted(maps.Keys(byInterface)) {
		intent := byInterface[name]
		scope := []string{"interface", name, "bridge", "domain", *intent.BridgeName}
		set := func(args ...string) []string { return append(append([]string{"nv", "set"}, scope...), args...) }
		unset := func(args ...string) []string { return append(append([]string{"nv", "unset"}, scope...), args...) }
		commands = append(commands, set(), unset("vlan", "1-4094"))
		if intent.Mode == "access" {
			commands = append(commands, unset("untagged"), set("access", strconv.Itoa(*intent.AccessVlan)))
			continue
		}
		native := "none"
		if intent.NativeVlan != nil {
			native = strconv.Itoa(*intent.NativeVlan)
		}
		commands = append(commands, unset("access"), set("vlan", vlanRanges(*intent.AllowedVlans)), set("untagged", native))
	}
	return commands, nil
}

// 仅解除同一已绑定接口实测到的旧桥成员关系，沿已有命令审阅冻结到工件。
func switchportBridgeMoves(config f.FabricNetworkConfiguration, current cm.CmdbNetworkConfiguration, names map[uuid.UUID]string, observed map[uuid.UUID]*f.FabricSwitchportIntent) [][]string {
	if !hasSwitchport(config) || len(observed) == 0 {
		return nil
	}
	bonds := map[uuid.UUID]string{}
	if current.Ports != nil {
		for _, port := range *current.Ports {
			bonds[port.PortId] = configurationString(port.BondName)
		}
	}
	previousBridges := map[string]string{}
	for _, port := range *config.Ports {
		prior := observed[port.PortId]
		bond := configurationString(port.BondName)
		if port.Switchport == nil || prior == nil || prior.BridgeName == nil || bonds[port.PortId] != bond {
			continue
		}
		target, err := normalizedSwitchport(*port.Switchport)
		if err != nil || *prior.BridgeName == *target.BridgeName {
			continue
		}
		name := names[port.PortId]
		if bond != "" {
			name = bond
		}
		if switchportInterfaceName.MatchString(name) && switchportBridgeName.MatchString(*prior.BridgeName) {
			previousBridges[name] = *prior.BridgeName
		}
	}
	var commands [][]string
	for _, name := range slices.Sorted(maps.Keys(previousBridges)) {
		commands = append(commands, []string{"nv", "unset", "interface", name, "bridge", "domain", previousBridges[name]})
	}
	return commands
}

// NVUE 接受以逗号分隔的范围，按连续 VLAN 缩短逐设备命令。
func vlanRanges(vlans []int) string {
	ranges := []string{}
	for start := 0; start < len(vlans); {
		end := start
		for end+1 < len(vlans) && vlans[end+1] == vlans[end]+1 {
			end++
		}
		item := strconv.Itoa(vlans[start])
		if end > start {
			item += "-" + strconv.Itoa(vlans[end])
		}
		ranges = append(ranges, item)
		start = end + 1
	}
	return strings.Join(ranges, ",")
}

func normalizeSwitchportDiff(value any) any {
	if value == nil {
		return nil
	}
	var switchport f.FabricSwitchportIntent
	if json.Unmarshal(jsonBytes(value), &switchport) == nil {
		if normalized, err := normalizedSwitchport(switchport); err == nil {
			return normalized
		}
	}
	return value
}

func hasSwitchport(config f.FabricNetworkConfiguration) bool {
	return config.Ports != nil && slices.ContainsFunc(*config.Ports, func(port f.FabricPortConfig) bool { return port.Switchport != nil })
}

func switchportsVerified(result f.FabricConfiguredTarget, expected f.FabricNetworkConfiguration) bool {
	count := 0
	if expected.Ports != nil {
		for _, port := range *expected.Ports {
			if port.Switchport != nil {
				count++
			}
		}
	}
	if count == 0 {
		return true
	}
	return result.OperationalChecks != nil && slices.ContainsFunc(*result.OperationalChecks, func(check f.FabricOperationalCheck) bool {
		return check.Code == "switchport_vlan" && check.Status == "pass" && check.Checked == count && check.Passed == count
	})
}

// 每次回采都记录所检查的端口。缺失实测值以空值保存，避免退回较早的合格结果。
type switchportReadback struct {
	ObservedAt time.Time                               `json:"observed_at"`
	Ports      map[uuid.UUID]*f.FabricSwitchportIntent `json:"ports"`
}

func cmdbObservedConfiguration(result f.FabricConfiguredTarget, observed *switchportReadback) (cm.CmdbNetworkConfiguration, error) {
	var actual cm.CmdbNetworkConfiguration
	if err := json.Unmarshal(jsonBytes(result.Configuration), &actual); err != nil {
		return actual, err
	}
	if actual.Ports != nil {
		for i := range *actual.Ports {
			port := &(*actual.Ports)[i]
			// 只有本次按端口成功回采的值能进入 CMDB，不能采用目标的默认桥名。
			if observed == nil || observed.Ports[port.PortId] == nil || port.Switchport == nil || port.Switchport.BridgeName == "" {
				port.Switchport = nil
			} else {
				port.Switchport.AllowedVlans = observed.Ports[port.PortId].AllowedVlans
			}
		}
	}
	return actual, nil
}

func observedSwitchports(result f.FabricConfiguredTarget, expected f.FabricNetworkConfiguration) *switchportReadback {
	if result.Status != "success" || !hasSwitchport(expected) {
		return nil
	}
	out := &switchportReadback{ObservedAt: result.ObservedAt, Ports: map[uuid.UUID]*f.FabricSwitchportIntent{}}
	count := 0
	for _, port := range *expected.Ports {
		if port.Switchport != nil {
			out.Ports[port.PortId] = nil
			count++
		}
	}
	if result.Configuration.Ports != nil && result.OperationalChecks != nil &&
		slices.ContainsFunc(*result.OperationalChecks, func(check f.FabricOperationalCheck) bool {
			return check.Code == "switchport_vlan" && check.Checked == count
		}) {
		for _, port := range *result.Configuration.Ports {
			if _, scoped := out.Ports[port.PortId]; scoped && port.Switchport != nil {
				if observed, err := normalizedSwitchport(*port.Switchport); err == nil {
					out.Ports[port.PortId] = &observed
				}
			}
		}
	}
	return out
}

func (s *Service) latestSwitchportReadbacks(ctx context.Context, p iam.Principal, assets []uuid.UUID) (map[uuid.UUID]map[uuid.UUID]*f.FabricSwitchportIntent, error) {
	out := map[uuid.UUID]map[uuid.UUID]*f.FabricSwitchportIntent{}
	if len(assets) == 0 {
		return out, nil
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (t.asset_id,port.key)
		t.asset_id,port.key::uuid,port.value
		FROM fabric.configuration_changeset c JOIN fabric.configuration_target t USING(changeset_id)
		CROSS JOIN LATERAL jsonb_each(t.raw_result->'switchport_readback'->'ports') port
		WHERE c.tenant_id=$1 AND c.project_id=$2 AND c.deployment_id IS NOT DISTINCT FROM $3::uuid
		AND t.asset_id=ANY($4::uuid[]) AND t.raw_result ? 'switchport_readback'
		ORDER BY t.asset_id,port.key,(t.raw_result->'switchport_readback'->>'observed_at')::timestamptz DESC,c.changeset_id DESC`,
		p.TenantID, p.ProjectID, p.DeploymentID, assets)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var asset, port uuid.UUID
		var body []byte
		if err := rows.Scan(&asset, &port, &body); err != nil {
			return nil, err
		}
		var observed *f.FabricSwitchportIntent
		if err := json.Unmarshal(body, &observed); err != nil {
			return nil, err
		}
		if out[asset] == nil {
			out[asset] = map[uuid.UUID]*f.FabricSwitchportIntent{}
		}
		out[asset][port] = observed
	}
	return out, rows.Err()
}

func configurationWithSwitchports(current cm.CmdbNetworkConfiguration, expected f.FabricNetworkConfiguration, observed map[uuid.UUID]*f.FabricSwitchportIntent) (any, error) {
	if !hasSwitchport(expected) {
		return current, nil
	}
	var actual f.FabricNetworkConfiguration
	if err := json.Unmarshal(jsonBytes(current), &actual); err != nil {
		return nil, err
	}
	ports := []f.FabricPortConfig{}
	if actual.Ports != nil {
		ports = *actual.Ports
	}
	positions := map[uuid.UUID]int{}
	for i, port := range ports {
		positions[port.PortId] = i
	}
	for _, port := range *expected.Ports {
		if port.Switchport == nil {
			continue
		}
		value := observed[port.PortId]
		if i, found := positions[port.PortId]; found {
			ports[i].Switchport = value
		} else if value != nil {
			ports = append(ports, f.FabricPortConfig{PortId: port.PortId, Switchport: value})
		}
	}
	actual.Ports = &ports
	return actual, nil
}
