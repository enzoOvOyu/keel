package fabric

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"time"
)

var interfaceIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,64}$`)

func normalizeAddressing(values []f.FabricInterfaceAddressTarget) error {
	if len(values) > 256 {
		return taskError("ADDRESS_TARGET_LIMIT", "单台设备地址目标超出256个接口")
	}
	seen := map[string]bool{}
	for i := range values {
		v := &values[i]
		if v.Vrf == nil {
			if v.Purpose == "management" {
				v.Vrf = textPointer("mgmt")
			} else {
				v.Vrf = textPointer("default")
			}
		}
		if !interfaceIdentifier.MatchString(v.InterfaceName) || v.Vrf != nil && !interfaceIdentifier.MatchString(*v.Vrf) || len(v.Addresses) == 0 || len(v.Addresses) > 64 || (v.Purpose != "management" && v.Purpose != "loopback" && v.Purpose != "interface") {
			return taskError("INVALID_ADDRESS_TARGET", "接口名称、用途或地址列表无效")
		}
		if seen[v.InterfaceName] {
			return taskError("DUPLICATE_ADDRESS_INTERFACE", "同一设备的接口重复："+v.InterfaceName)
		}
		seen[v.InterfaceName] = true
		prefixes := map[string]bool{}
		ipv4 := false
		for j, raw := range v.Addresses {
			p, e := netip.ParsePrefix(strings.TrimSpace(raw))
			if e != nil || p.Addr().IsUnspecified() || p.Addr().IsMulticast() {
				return taskError("INVALID_INTERFACE_ADDRESS", fmt.Sprintf("%s：%s 必须是有效 IP/前缀，例如 192.0.2.10/24", v.InterfaceName, raw))
			}
			v.Addresses[j] = p.String() // 保留主机位，不能用 Masked() 把设备地址改成网段地址。
			ipv4 = ipv4 || p.Addr().Is4()
			if prefixes[p.String()] {
				return taskError("DUPLICATE_INTERFACE_ADDRESS", "接口地址重复："+p.String())
			}
			prefixes[p.String()] = true
		}
		if v.Ipv4Forwarding != nil && (v.Purpose != "interface" || !ipv4) {
			return taskError("INVALID_IPV4_FORWARDING_TARGET", "IPv4 转发只适用于已配置 IPv4 地址的三层接口："+v.InterfaceName)
		}
		sort.Strings(v.Addresses)
		if v.Gateway != nil && *v.Gateway != "" {
			g, e := netip.ParseAddr(*v.Gateway)
			if e != nil || g.IsUnspecified() || g.IsMulticast() {
				return taskError("INVALID_ADDRESS_GATEWAY", "网关必须是有效IP地址")
			}
			v.Gateway = textPointer(g.String())
		}
	}
	return nil
}
func sourceAddressing(a cm.CmdbAsset) []f.FabricInterfaceAddressTarget {
	out := []f.FabricInterfaceAddressTarget{}
	if a.SourceDetails == nil || a.SourceDetails.Engineering == nil {
		return out
	}
	x := *a.SourceDetails.Engineering
	for _, spec := range []struct {
		purpose, name string
		keys          []string
	}{{"management", "eth0", []string{"management_ip", "management_address"}}, {"loopback", "lo", []string{"loopback_ip", "loopback_address"}}} {
		for _, key := range spec.keys {
			if p, e := netip.ParsePrefix(x[key]); e == nil {
				name := spec.name
				if explicit := x[spec.purpose+"_interface"]; explicit != "" {
					name = explicit
				}
				v := f.FabricInterfaceAddressTarget{Purpose: f.FabricInterfaceAddressTargetPurpose(spec.purpose), InterfaceName: name, Addresses: []string{p.String()}}
				if spec.purpose == "management" {
					if gateway, e := netip.ParseAddr(x["management_gateway"]); e == nil {
						v.Gateway = textPointer(gateway.String())
					}
				}
				normalized := []f.FabricInterfaceAddressTarget{v}
				if normalizeAddressing(normalized) == nil {
					out = append(out, normalized[0])
				}
				break
			}
		}
	}
	keys := []string{}
	for key := range x {
		if strings.HasPrefix(key, "interface_address.") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		values := []f.FabricInterfaceAddressTarget{{Purpose: "interface", InterfaceName: strings.TrimPrefix(key, "interface_address."), Addresses: []string{x[key]}}}
		if normalizeAddressing(values) == nil {
			out = append(out, values[0])
		}
	}

	return out
}
func captureAddressTargets(impl *f.FabricImplementationPlan, preps []f.FabricDevicePreparation) {
	out := []f.FabricDeviceAddressTarget{}
	for _, p := range preps {
		if p.Addressing != nil && len(*p.Addressing) > 0 {
			out = append(out, f.FabricDeviceAddressTarget{AssetId: p.AssetId, PreparationRevision: p.Revision, Addressing: *p.Addressing})
		}
	}
	impl.AddressTargets = &out
}
func addressCommands(values []f.FabricInterfaceAddressTarget) ([][]string, error) {
	if e := normalizeAddressing(values); e != nil {
		return nil, e
	}
	out := [][]string{}
	for _, v := range values {
		name := v.InterfaceName
		if v.Purpose == "loopback" {
			out = append(out, []string{"nv", "set", "interface", name, "type", "loopback"})
		}
		if v.Vrf != nil {
			if *v.Vrf == "default" {
				out = append(out, []string{"nv", "unset", "interface", name, "ip", "vrf"})
			} else {
				out = append(out, []string{"nv", "set", "vrf", *v.Vrf}, []string{"nv", "set", "interface", name, "ip", "vrf", *v.Vrf})
			}
		}
		for _, raw := range v.Addresses {
			p, _ := netip.ParsePrefix(raw)
			family := "ipv6"
			if p.Addr().Is4() {
				family = "ipv4"
			}
			if v.Purpose == "management" {
				out = append(out, []string{"nv", "unset", "interface", name, family, "dhcp-client"})
			}
			out = append(out, []string{"nv", "set", "interface", name, family, "address", raw})
		}
		if v.Ipv4Forwarding != nil {
			state := "disabled"
			if *v.Ipv4Forwarding {
				state = "enabled"
			}
			out = append(out, []string{"nv", "set", "interface", name, "ipv4", "forward", state})
		}
		if v.Gateway != nil && *v.Gateway != "" {
			g, _ := netip.ParseAddr(*v.Gateway)
			family := "ipv6"
			if g.Is4() {
				family = "ipv4"
			}
			out = append(out, []string{"nv", "set", "interface", name, family, "gateway", *v.Gateway})
		}
	}
	return out, nil
}
func addressKey(v f.FabricInterfaceAddressTarget, raw string) string {
	p, _ := netip.ParsePrefix(raw)
	vrf := "default"
	if v.Purpose == "management" {
		vrf = "mgmt"
	}
	if v.Vrf != nil {
		vrf = *v.Vrf
	}
	return vrf + ":" + p.Addr().String()
}
func validateAddressConflicts(current map[uuid.UUID][]f.FabricInterfaceAddressTarget) error {
	seen := map[string]uuid.UUID{}
	for id, values := range current {
		for _, v := range values {
			for _, raw := range v.Addresses {
				key := addressKey(v, raw)
				if other, ok := seen[key]; ok && other != id {
					return taskError("ADDRESS_CONFLICT", fmt.Sprintf("地址 %s 在相同 VRF 中被多台设备使用；请核对地址或 VRF", raw))
				}
				seen[key] = id
			}
		}
	}
	return nil
}
func decodeAddressing(raw []byte) *[]f.FabricInterfaceAddressTarget {
	if len(raw) == 0 {
		return nil
	}
	var v []f.FabricInterfaceAddressTarget
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return &v
}

func addressJSON(v *[]f.FabricInterfaceAddressTarget) any {
	if v == nil {
		return nil
	}
	return jsonBytes(v)
}

// 只读Fabric自己保留的业务结果，按当前页CI一次查询；不读取Flows私有表。
func (s *Service) observedDevicePage(ctx context.Context, p iam.Principal, w f.FabricWorkspace, ids []uuid.UUID) ([]f.FabricCollectedDevice, error) {
	out := []f.FabricCollectedDevice{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, e := s.IAM.Pool.Query(ctx, `WITH candidates AS (
 SELECT t.asset_id,'discovery'::text kind,t.observed_at at,t.engineering_result body FROM fabric.task_target t JOIN fabric.implementation_task j USING(task_id) WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=ANY($4) AND t.status='collected' AND t.engineering_result IS NOT NULL
 UNION ALL
 SELECT t.asset_id,'neighbor_sample'::text kind,t.observed_at,t.engineering_result
 FROM fabric.task_target t JOIN fabric.implementation_task j USING(task_id)
 WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid
   AND t.asset_id=ANY($4) AND t.status='collected' AND jsonb_typeof(t.engineering_result->'neighbors')='array'
   AND (t.engineering_result->>'neighbor_collection'='collected' OR
     (t.engineering_result->>'neighbor_collection' IS NULL AND NOT t.engineering_result @? '$.warnings[*] ? (@ starts with "lldpctl:")'))
 UNION ALL SELECT t.asset_id,'configuration'::text kind,coalesce((t.raw_result->>'observed_at')::timestamptz,j.created_at),t.raw_result FROM fabric.configuration_target t JOIN fabric.configuration_changeset j USING(changeset_id) WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=ANY($4) AND t.status='applied' AND t.raw_result IS NOT NULL
 UNION ALL SELECT t.asset_id,'ztp'::text kind,(t.callback_payload->>'observed_at')::timestamptz at,jsonb_build_object('asset_id',t.asset_id,'status','success','nos_version',t.callback_payload->>'nos_version','serial_number',nullif(t.callback_payload->>'serial_number',''),'observed_at',t.callback_payload->>'observed_at','neighbors','[]'::jsonb,'warnings','[]'::jsonb) body FROM fabric.ztp_target t JOIN fabric.ztp_batch j USING(batch_id) WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=ANY($4) AND t.status='reconciled')
 SELECT kind,body FROM (SELECT DISTINCT ON(asset_id,kind) asset_id,kind,at,body FROM candidates ORDER BY asset_id,kind,at DESC) latest ORDER BY at`, p.TenantID, w.ProjectId, w.DeploymentId, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	merged := map[uuid.UUID]f.FabricCollectedDevice{}
	for rows.Next() {
		var kind string
		var raw []byte
		var v f.FabricCollectedDevice
		if e = rows.Scan(&kind, &raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return nil, e
		}
		if v.Status == "success" {
			if kind == "neighbor_sample" {
				// A newer poll can fail independently of the last complete LLDP snapshot.
				sample := f.FabricCollectedDevice{
					AssetId: v.AssetId, Status: v.Status, ObservedAt: v.ObservedAt,
					Neighbors: v.Neighbors, Warnings: v.Warnings, NeighborCollection: v.NeighborCollection,
				}
				markDiscoveryNeighbors(&sample)
				merged[v.AssetId] = mergeObservedDevice(merged[v.AssetId], sample)
				continue
			}
			if kind == "discovery" {
				markDiscoveryNeighbors(&v)
			}
			var config struct {
				Configuration f.FabricNetworkConfiguration `json:"configuration"`
			}
			_ = json.Unmarshal(raw, &config)
			if v.Addressing == nil {
				v.Addressing = config.Configuration.Addressing
			}
			if v.Hostname == nil && config.Configuration.Baseline != nil {
				v.Hostname = config.Configuration.Baseline.Hostname
			}
			merged[v.AssetId] = mergeObservedDevice(merged[v.AssetId], v)
		}
	}
	for _, id := range ids {
		if v, ok := merged[id]; ok {
			out = append(out, v)
		}
	}
	return out, rows.Err()
}

// 旧记录只补充读侧结果缓存；按当前页的唯一执行批次一次取证，禁止逐设备请求Kestra。
func (s *Service) retainLegacyCollection(ctx context.Context, p iam.Principal, activities []f.FabricDeviceActivity, observed []f.FabricCollectedDevice) []f.FabricCollectedDevice {
	if s.ExecutionOutputs == nil {
		return observed
	}
	known := map[uuid.UUID]bool{}
	for _, v := range observed {
		known[v.AssetId] = v.FieldObservedAt != nil && !(*v.FieldObservedAt)["interfaces"].IsZero()
	}
	type legacyReference struct{ task, execution uuid.UUID }
	refs := map[uuid.UUID]legacyReference{}
	ids := []uuid.UUID{}
	unique := map[uuid.UUID]bool{}
	missing := []uuid.UUID{}
	for _, a := range activities {
		if !known[a.AssetId] {
			missing = append(missing, a.AssetId)
		}
	}
	if len(missing) > 0 && p.ProjectID != nil {
		rows, e := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON(t.asset_id) t.asset_id,j.task_id,b.execution_id FROM fabric.task_target t JOIN fabric.implementation_task j USING(task_id) JOIN fabric.task_batch b ON b.task_id=j.task_id AND t.asset_id=ANY(b.target_assets) WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=ANY($4) AND t.status='collected' AND t.engineering_result IS NULL AND b.execution_id IS NOT NULL ORDER BY t.asset_id,t.observed_at DESC,j.task_id DESC`, p.TenantID, *p.ProjectID, p.DeploymentID, missing)
		if e == nil {
			for rows.Next() {
				var asset, task, execution uuid.UUID
				if rows.Scan(&asset, &task, &execution) == nil {
					refs[asset] = legacyReference{task, execution}
					if !unique[execution] {
						ids = append(ids, execution)
						unique[execution] = true
					}
				}
			}
			rows.Close()
		}
	}
	if len(ids) == 0 {
		return observed
	}
	outputs, e := s.ExecutionOutputs(ctx, p, ids)
	if e != nil {
		return observed
	}
	for execution, output := range outputs {
		var v f.FabricCollectionOutput
		if json.Unmarshal(jsonBytes(output), &v) != nil || v.SchemaVersion != "fabric.collection.output.v1" {
			continue
		}
		for _, d := range v.Targets {
			ref, ok := refs[d.AssetId]
			if !ok || ref.execution != execution || known[d.AssetId] || d.Status != "success" {
				continue
			}
			_, e = s.IAM.Pool.Exec(ctx, `UPDATE fabric.task_target SET engineering_result=$3 WHERE task_id=$1 AND asset_id=$2 AND status='collected' AND engineering_result IS NULL`, ref.task, d.AssetId, jsonBytes(d))
			if e == nil {
				markDiscoveryNeighbors(&d)
				found := false
				for i, v := range observed {
					if v.AssetId == d.AssetId {
						observed[i] = mergeObservedDevice(v, d)
						found = true
						break
					}
				}
				if !found {
					observed = append(observed, mergeObservedDevice(f.FabricCollectedDevice{}, d))
				}
				known[d.AssetId] = true
			}
		}
	}
	return observed
}

// Legacy Cumulus collectors emitted [] for both an empty result and a failed
// LLDP command. Keep the command warning as coverage evidence for those rows.
func markDiscoveryNeighbors(value *f.FabricCollectedDevice) {
	if value.NeighborCollection == nil && value.Neighbors != nil {
		state := f.FabricCollectedDeviceNeighborCollection("collected")
		for _, warning := range value.Warnings {
			if strings.HasPrefix(warning, "lldpctl:") {
				state = "failed"
				break
			}
		}
		value.NeighborCollection = &state
	}
	if value.NeighborCollection != nil && value.NeighborAttemptAt == nil {
		value.NeighborAttemptAt = &value.ObservedAt
	}
}

func mergeObservedDevice(current, incoming f.FabricCollectedDevice) f.FabricCollectedDevice {
	if current.AssetId == uuid.Nil {
		current.AssetId = incoming.AssetId
		current.Status = "success"
	}
	times := map[string]time.Time{}
	if current.FieldObservedAt != nil {
		for k, v := range *current.FieldObservedAt {
			times[k] = v
		}
	}
	take := func(key string) bool {
		if incoming.ObservedAt.Before(times[key]) {
			return false
		}
		times[key] = incoming.ObservedAt
		return true
	}
	for _, field := range []struct {
		key    string
		value  *string
		target **string
	}{{"hostname", incoming.Hostname, &current.Hostname}, {"manufacturer", incoming.Manufacturer, &current.Manufacturer}, {"model", incoming.Model, &current.Model}, {"serial_number", incoming.SerialNumber, &current.SerialNumber}, {"nos_name", incoming.NosName, &current.NosName}, {"nos_version", incoming.NosVersion, &current.NosVersion}} {
		if field.value != nil && *field.value != "" && take(field.key) {
			*field.target = field.value
		}
	}
	if incoming.Interfaces != nil && take("interfaces") {
		current.Interfaces = incoming.Interfaces
	}
	if incoming.Addressing != nil && take("addressing") {
		current.Addressing = incoming.Addressing
	}
	if incoming.NeighborAttemptAt != nil && (current.NeighborAttemptAt == nil ||
		!incoming.NeighborAttemptAt.Before(*current.NeighborAttemptAt)) {
		current.NeighborAttemptAt = incoming.NeighborAttemptAt
		current.NeighborCollection = incoming.NeighborCollection
		current.Warnings = incoming.Warnings
	}
	if incoming.NeighborCollection != nil && *incoming.NeighborCollection == "collected" &&
		incoming.Neighbors != nil && take("neighbors") {
		current.Neighbors = incoming.Neighbors
	}
	if incoming.ObservedAt.After(current.ObservedAt) {
		current.ObservedAt = incoming.ObservedAt
	}
	if current.Interfaces == nil {
		current.Interfaces = []f.FabricCollectedInterface{}
	}
	if current.Neighbors == nil {
		current.Neighbors = []f.FabricCollectedNeighbor{}
	}
	if current.Warnings == nil {
		current.Warnings = []string{}
	}
	current.FieldObservedAt = &times
	return current
}

func connectionAddress(value *string) *string {
	if value != nil {
		if prefix, e := netip.ParsePrefix(*value); e == nil {
			return textPointer(prefix.Addr().String())
		}
	}
	return value
}
