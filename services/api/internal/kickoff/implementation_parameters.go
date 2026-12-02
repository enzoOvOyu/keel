package kickoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision"
)

var alignmentBondName = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]{0,9}$")

type parameterReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// 备件处理可产生派生的 Fabric Revision。只认原导入记录上明确绑定的两个版本。
func implementationParameters(ctx context.Context, db parameterReader, actor iam.Principal, project uuid.UUID, dep *uuid.UUID, revision uuid.UUID) (k.KickoffImplementationParameters, error) {
	out := k.KickoffImplementationParameters{CmdbRevisionId: revision, HostSettings: []k.KickoffHostSetting{}, Networks: []k.KickoffRoceSetting{}}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT versions->'implementation_parameters' FROM kickoff.import_job WHERE tenant_id=$1 AND project_id=$2
 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND (versions->>'committed_cmdb_revision_id'=$4 OR versions->>'fabric_input_cmdb_revision_id'=$4)
 ORDER BY (versions->>'committed_cmdb_revision_id'=$4) DESC NULLS LAST LIMIT 1`, actor.TenantID, project, dep, revision.String()).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err == nil && len(raw) > 0 {
		err = json.Unmarshal(raw, &out)
		for i := range out.Networks {
			if out.Networks[i].RoceVersion == nil {
				version := 2
				out.Networks[i].RoceVersion = &version
			}
		}
	}
	return out, err
}

func (s *Service) projectImplementationParameters(w http.ResponseWriter, r *http.Request) error {
	project, dep, err := queryScope(r)
	if err != nil {
		return err
	}
	perm := "kickoff.scenario.read"
	if r.Method == "PUT" {
		perm = "kickoff.release.publish"
	}
	if err = s.scope(r, s.IAM.Pool, project, dep, perm); err != nil {
		return err
	}
	selection := scenarioInputSelection{}
	for key, ptr := range map[string]**uuid.UUID{"import_id": &selection.ImportID, "generation_id": &selection.GenerationID} {
		if val := r.URL.Query().Get(key); val != "" {
			id, e := uuid.Parse(val)
			if e != nil {
				return iam.Invalid
			}
			*ptr = &id
		}
	}
	if val := r.URL.Query().Get("cmdb_revision_id"); val != "" {
		id, e := uuid.Parse(val)
		if e != nil || selection.ImportID != nil || selection.GenerationID != nil {
			return iam.Invalid
		}
		var source uuid.UUID
		e = s.IAM.Pool.QueryRow(r.Context(), `SELECT import_id FROM kickoff.import_job WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND (versions->>'committed_cmdb_revision_id'=$4 OR versions->>'fabric_input_cmdb_revision_id'=$4) ORDER BY (versions->>'committed_cmdb_revision_id'=$4) DESC NULLS LAST LIMIT 1`, iam.Current(r).TenantID, project, dep, id.String()).Scan(&source)
		if errors.Is(e, pgx.ErrNoRows) {
			return &iam.Failure{Status: 404, Code: "PLAN_NOT_FOUND", Message: "本项目没有对应的已入库规划"}
		}
		if e != nil {
			return e
		}
		selection.ImportID = &source
	}
	revision, err := s.completedScenarioInput(r, project, dep, selection)
	if err != nil {
		return err
	}
	actor := *iam.Current(r)
	reader, ok := s.CMDB.(releaseRevisionReader)
	if !ok {
		return iam.Unavailable
	}
	manifest, err := reader.ReadRevision(r.Context(), actor, revision)
	if err != nil {
		return err
	}
	var confirmed k.NetworkInput
	if err = s.loadCommittedNetworks(r, s.IAM.Pool, project, dep, manifest, revision, &confirmed); err != nil {
		return err
	}
	scopes, ok := s.CMDB.(interface {
		ProvisionImplementationScopes(context.Context, iam.Principal, uuid.UUID) ([]string, []k.KickoffHostNetwork, error)
	})
	if !ok {
		return iam.Unavailable
	}
	roles, groups, err := scopes.ProvisionImplementationScopes(r.Context(), actor, revision)
	if err != nil {
		return err
	}
	readProfiles := func() ([]k.KickoffRoceSetting, error) {
		if s.NetworkProfiles == nil {
			return nil, nil
		}
		var fabricRev uuid.UUID
		err := s.IAM.Pool.QueryRow(r.Context(), `SELECT coalesce((versions->>'fabric_input_cmdb_revision_id')::uuid,$4::uuid) FROM kickoff.import_job WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND versions->>'committed_cmdb_revision_id'=$4::uuid::text LIMIT 1`, actor.TenantID, project, dep, revision).Scan(&fabricRev)
		if err != nil {
			return nil, err
		}
		return s.NetworkProfiles(r.Context(), actor, project, dep, fabricRev)
	}
	if r.Method == "GET" {
		doc, err := implementationParameters(r.Context(), s.IAM.Pool, actor, project, dep, revision)
		if err != nil {
			return err
		}
		type group = struct {
			NetworkGroup string  `json:"network_group"`
			PlannedMode  *string `json:"planned_mode,omitempty"`
			Purpose      string  `json:"purpose"`
		}
		options := []group{}
		for _, g := range deref(confirmed.Payload.ComputeNetworks) {
			if g.Technology == "roce" {
				entry := group{NetworkGroup: g.NetworkGroup, Purpose: "gpu_compute"}
				if g.RoceMode != nil {
					v := string(*g.RoceMode)
					entry.PlannedMode = &v
				}
				options = append(options, entry)
			}
		}
		for _, g := range deref(confirmed.Payload.StorageNetworks) {
			if g.Intent != nil && g.Intent.Transport == "roce" {
				options = append(options, group{NetworkGroup: g.NetworkGroup, Purpose: "storage"})
			}
		}
		opts, e := readProfiles()
		if e != nil {
			return e
		}
		if len(opts) > 0 {
			doc.ApprovedNetworkProfiles = &opts
		}
		doc.AvailableHostNetworks = &groups
		doc.AvailableRoles = &roles
		doc.AvailableNetworks = &options
		iam.JSON(w, 200, doc)
		return nil
	}
	var input k.KickoffImplementationParameters
	if err = iam.Decode(r, &input); err != nil {
		return err
	}
	if input.CmdbRevisionId != revision || input.HostSettings == nil || input.Networks == nil || len(input.HostSettings) > 200 || len(input.Networks) > 200 {
		return iam.Invalid
	}
	for i := range input.Networks {
		n := &input.Networks[i]
		if n.RoceVersion != nil && *n.RoceVersion != 2 || !validPfcPriorities(*n) {
			return iam.Invalid
		}
		v := 2
		n.RoceVersion = &v
	}
	input.ApprovedNetworkProfiles = nil
	input.AvailableHostNetworks = nil
	input.AvailableRoles = nil
	input.AvailableNetworks = nil
	if slices.ContainsFunc(input.Networks, func(n k.KickoffRoceSetting) bool { return n.SourceProfile != nil }) {
		opts, e := readProfiles()
		if e != nil {
			return e
		}
		for _, n := range input.Networks {
			if n.SourceProfile != nil && !slices.ContainsFunc(opts, func(opt k.KickoffRoceSetting) bool { return sameRoceProfile(n, opt) }) {
				return &iam.Failure{Status: 409, Code: "FABRIC_PROFILE_CHANGED", Message: "所选 Fabric 配置与已确认的方案修订不一致"}
			}
		}
	}
	if err = checkReleasedNetworks(input, confirmed); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, row := range input.HostSettings {
		if row.DeviceRole != nil && !slices.Contains(roles, *row.DeviceRole) {
			return &iam.Failure{Status: 422, Code: "UNPLANNED_DEVICE_ROLE", Message: "设备角色未在本次装机范围登记"}
		}
		key := uuidText(row.AssetId) + "/" + deref(row.DeviceRole) + "/" + string(row.Kind) + "/" + row.Name
		if row.AssetId != nil && row.DeviceRole != nil || seen[key] {
			return iam.Invalid
		}
		seen[key] = true
		if row.Kind == "runtime_version" {
			if !slices.Contains([]string{"os", "kernel", "gpu_driver", "nccl", "cuda", "ofed", "doca", "bios", "container_runtime", "container_toolkit", "dcgm", "ucx", "mpi", "cuda_toolkit", "nvme_cli", "multipath_tools", "nfs_client", "chrony", "lldpd", "iproute2"}, row.Name) || !provision.ValidRuntimeGoal(row.Value) || len(row.Value) > 120 {
				return iam.Invalid
			}
			continue
		}
		if err := provision.ValidateAlignment([]h.ProvisionAlignmentSetting{{Kind: h.ProvisionAlignmentSettingKind(row.Kind), Name: row.Name, Value: row.Value}}); err != nil {
			return &iam.Failure{Status: 422, Code: "INVALID_ALIGNMENT_SETTING", Message: err.Error()}
		}
	}
	var specific []uuid.UUID
	for _, v := range input.HostSettings {
		if v.AssetId != nil && !slices.Contains(specific, *v.AssetId) {
			specific = append(specific, *v.AssetId)
		}
	}
	if len(specific) > 0 {
		reader, ok := s.CMDB.(interface {
			ProvisionTargets(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) ([]cm.CmdbAsset, error)
		})
		if !ok {
			return iam.Unavailable
		}
		members, e := reader.ProvisionTargets(r.Context(), actor, revision, specific)
		if e != nil {
			return e
		}
		if len(members) != len(specific) {
			return iam.Invalid
		}
	}
	if err := s.validateHostAddresses(r.Context(), actor, revision, deref(input.HostNetworks)); err != nil {
		return err
	}
	for _, n := range deref(input.HostNetworks) {
		if !slices.ContainsFunc(groups, func(g k.KickoffHostNetwork) bool { return g.Purpose == n.Purpose && g.NetworkGroup == n.NetworkGroup }) {
			return &iam.Failure{Status: 422, Code: "UNPLANNED_NETWORK_GROUP", Message: "网络组未在本次规划端接登记"}
		}
		key := "hostnet/" + string(n.Purpose) + "/" + n.NetworkGroup
		if seen[key] || (n.Purpose != "inband" && n.Purpose != "storage" && n.Purpose != "gpu_compute") || n.Mtu == nil && n.BondName == nil && n.VlanId == nil && len(deref(n.Addresses)) == 0 || n.Mtu != nil && (*n.Mtu < 576 || *n.Mtu > 9216) || (n.BondName == nil) != (n.BondMode == nil) || n.BondName != nil && !alignmentBondName.MatchString(*n.BondName) || n.BondMode != nil && *n.BondMode != "active-backup" && *n.BondMode != "802.3ad" || n.VlanId != nil && (*n.VlanId < 1 || *n.VlanId > 4094) {
			return iam.Invalid
		}
		seen[key] = true
	}
	for _, n := range input.Networks {
		if m := n.TrafficMark; m != nil && ((m.Field != "dscp" && m.Field != "pcp") || m.Value < 0 || m.Value > 63 || m.Field == "pcp" && m.Value > 7 || m.Priority < 0 || m.Priority > 7) {
			return iam.Invalid
		}
		key := string(n.Purpose) + "/" + n.NetworkGroup
		if seen[key] || n.Mode != "lossless" && n.Mode != "lossy" || n.Purpose != "gpu_compute" && n.Purpose != "storage" {
			return iam.Invalid
		}
		seen[key] = true
	}
	_, raw, err := s.writeResponse(r, "publish_implementation_parameters", []any{project, dep, input}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		source, fabricRev, err := lockFabricPreparation(r.Context(), tx, actor, project, dep, revision)
		if err != nil {
			return source, nil, err
		}
		old, err := implementationParameters(r.Context(), tx, actor, project, dep, revision)
		if err != nil {
			return source, nil, err
		}
		if !sameUUID(old.RevisionId, input.RevisionId) {
			return source, nil, iam.Conflict
		}
		if string(marsh(old)) == string(marsh(input)) {
			return source, marsh(old), nil
		}
		id := uuid.New()
		input.RevisionId = &id
		_, err = tx.Exec(r.Context(), `UPDATE kickoff.import_job SET versions=jsonb_set(versions,'{implementation_parameters}',$2::jsonb) WHERE import_id=$1`, source, marsh(input))
		if err != nil {
			return id, nil, err
		}
		net, err := s.loadNetwork(r, project, dep, tx)
		if err != nil {
			return id, nil, err
		}
		if net.CMDB != nil && (*net.CMDB == revision || *net.CMDB == fabricRev) {
			net.Version = uuid.New()
			net.Revision++
			net.Readiness = nil
			net.State = "preparing"
			net.Updated = time.Now().UTC()
			if err = s.saveNetwork(r, tx, project, dep, net); err != nil {
				return id, nil, err
			}
		}
		prov, err := s.loadProvision(r, project, dep, tx)
		if err != nil {
			return id, nil, err
		}
		if prov.Scenario.CmdbRevisionId != nil && *prov.Scenario.CmdbRevisionId == revision {
			if err = s.saveProvisionDraft(r, tx, &prov); err != nil {
				return id, nil, err
			}
		}
		return id, marsh(input), nil
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, raw)
	return nil
}

func validPfcPriorities(n k.KickoffRoceSetting) bool {
	if n.PfcPriority == nil && n.PfcPriorities == nil {
		return true
	}
	priorities := pfcPriorities(n)
	if n.Mode == "lossy" || len(priorities) == 0 || len(priorities) > 8 ||
		n.PfcPriority != nil && (len(priorities) != 1 || priorities[0] != *n.PfcPriority) {
		return false
	}
	var seen [8]bool
	for _, p := range priorities {
		if p < 0 || p > 7 || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}

func pfcPriorities(n k.KickoffRoceSetting) []int {
	if n.PfcPriorities != nil {
		return *n.PfcPriorities
	}
	if n.PfcPriority != nil {
		return []int{*n.PfcPriority}
	}
	return nil
}

// 历史单值与新的单元素集合表示同一档案；其余参数和来源修订必须逐项吻合。
func sameRoceProfile(a, b k.KickoffRoceSetting) bool {
	left, right := slices.Clone(pfcPriorities(a)), slices.Clone(pfcPriorities(b))
	slices.Sort(left)
	slices.Sort(right)
	a.PfcPriority, b.PfcPriority, a.PfcPriorities, b.PfcPriorities = nil, nil, nil, nil
	return slices.Equal(left, right) && reflect.DeepEqual(a, b)
}

func checkReleasedNetworks(policy k.KickoffImplementationParameters, network k.NetworkInput) error {
	for _, n := range policy.Networks {
		valid := false
		if n.Purpose == "gpu_compute" {
			for _, g := range deref(network.Payload.ComputeNetworks) {
				if g.NetworkGroup == n.NetworkGroup && g.Technology == "roce" && (g.RoceMode == nil || string(*g.RoceMode) == string(n.Mode)) {
					valid = true
				}
			}
		} else {
			for _, g := range deref(network.Payload.StorageNetworks) {
				if g.NetworkGroup == n.NetworkGroup && g.Intent != nil && g.Intent.Transport == "roce" {
					valid = true
				}
			}
		}
		if !valid {
			return &iam.Failure{Status: 422, Code: "NETWORK_POLICY_SCOPE", Message: "RoCE 参数与已确认的网络组、技术或模式不一致：" + n.NetworkGroup}
		}
	}
	return nil
}

func (s *Service) bindHostImplementation(r *http.Request, rev uuid.UUID, v provisionDraft, assets []cm.CmdbAsset, out *provisionResolution) error {
	actor := *iam.Current(r)
	policy, err := implementationParameters(r.Context(), s.IAM.Pool, actor, v.Scenario.Scope.ProjectId, v.Scenario.Scope.DeploymentId, rev)
	if err != nil {
		return err
	}
	if policy.RevisionId != nil {
		out.Parameters = &policy
	}
	readerFacts, okFacts := s.CMDB.(releaseRevisionReader)
	if !okFacts {
		return iam.Unavailable
	}
	manifest, err := readerFacts.ReadRevision(r.Context(), actor, rev)
	if err != nil {
		return err
	}
	var committed k.NetworkInput
	if err = s.loadCommittedNetworks(r, s.IAM.Pool, v.Scenario.Scope.ProjectId, v.Scenario.Scope.DeploymentId, manifest, rev, &committed); err != nil {
		return err
	}
	// 启动网络依赖可能来自其他时期；运行网络目标只读取本次已入库规划。

	roles := map[uuid.UUID]string{}
	for _, a := range assets {
		roles[a.AssetId] = deref(a.DeviceRole)
	}
	var ids []uuid.UUID
	for _, cfg := range out.Configs {
		ids = append(ids, cfg.Asset)
	}
	links := map[uuid.UUID][]h.ProvisionHostLink{}
	reader, ok := s.CMDB.(interface {
		ProvisionHostLinks(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) (map[uuid.UUID][]h.ProvisionHostLink, error)
	})
	if !ok && len(ids) > 0 {
		return iam.Unavailable
	}
	if ok {
		links, err = reader.ProvisionHostLinks(r.Context(), actor, rev, ids)
		if err != nil {
			return err
		}
	}
	policies := deref(policy.HostNetworks)
	bindings := map[hostAttachment][]k.KickoffHostAddress{}
	for _, n := range policies {
		for _, a := range deref(n.Addresses) {
			key := hostAttachment{a.AssetId, a.AttachmentId, string(n.Purpose), n.NetworkGroup}
			bindings[key] = append(bindings[key], a)
		}
	}
	for i := range out.Configs {
		cfg := &out.Configs[i]
		cfg.Profile.Baseline = maps.Clone(cfg.Profile.Baseline)
		var settings []h.ProvisionAlignmentSetting
		byKey := map[string]int{}
		for priority := 0; priority < 3; priority++ {
			for _, row := range policy.HostSettings {
				rank := 0
				if row.AssetId != nil {
					rank = 2
					if *row.AssetId != cfg.Asset {
						continue
					}
				} else if row.DeviceRole != nil {
					rank = 1
					if *row.DeviceRole != roles[cfg.Asset] {
						continue
					}
				}
				if rank != priority {
					continue
				}
				if row.Kind == "runtime_version" {
					if cfg.Profile.Baseline == nil {
						cfg.Profile.Baseline = map[string]string{}
					}
					if cfg.RuntimeRequirements == nil {
						cfg.RuntimeRequirements = map[string]string{}
					}
					cfg.RuntimeRequirements[row.Name] = row.Value
					cfg.Profile.Baseline[row.Name] = row.Value
					continue
				}
				item := h.ProvisionAlignmentSetting{Kind: h.ProvisionAlignmentSettingKind(row.Kind), Name: row.Name, Value: row.Value}
				key := string(row.Kind) + "/" + row.Name
				if index, ok := byKey[key]; ok {
					settings[index] = item
				} else {
					byKey[key] = len(settings)
					settings = append(settings, item)
				}
			}
		}
		for j := range links[cfg.Asset] {
			link := &links[cfg.Asset][j]
			settings = append(settings, hostRoceSettings(link, committed, policy.Networks)...)
		}
		settings = append(settings, hostNetworkSettings(cfg.Asset, links[cfg.Asset], policies, bindings)...)
		cfg.BindImplementation(policy.RevisionId, settings, links[cfg.Asset])
	}
	return nil
}

func alignmentPurpose(l h.ProvisionHostLink) string {
	return ports.ProvisionNetworkPurpose(deref(l.FabricType), deref(l.Plane), deref(l.Purpose))
}

func hostRoceSettings(l *h.ProvisionHostLink, committed k.NetworkInput, policies []k.KickoffRoceSetting) []h.ProvisionAlignmentSetting {
	purpose := alignmentPurpose(*l)
	if l.Technology != "ethernet" || (purpose != "gpu_compute" && purpose != "storage") {
		return nil
	}

	// 旧规划只沿同用途、同组的确认技术补足协议。未发布主机策略时仍可核对规划的 v2 端口。
	group := deref(l.NetworkGroup)
	planned := deref(l.Purpose) == "roce" || deref(l.Purpose) == "rocev2"
	if purpose == "gpu_compute" {
		for _, network := range deref(committed.Payload.ComputeNetworks) {
			if network.NetworkGroup == group && network.Technology == "roce" {
				planned = true
				if network.RoceMode != nil {
					mode := string(*network.RoceMode)
					l.RoceMode = &mode
				}
			}
		}
	} else {
		for _, network := range deref(committed.Payload.StorageNetworks) {
			planned = planned || network.NetworkGroup == group && network.Intent != nil && network.Intent.Transport == "roce"
		}
	}
	if planned && l.RoceVersion == nil {
		version := 2
		l.RoceVersion = &version
	}
	if deref(l.RoceVersion) != 2 {
		return nil
	}

	var settings []h.ProvisionAlignmentSetting
	if l.LocalPortId != nil {
		settings = append(settings, h.ProvisionAlignmentSetting{Kind: "host_roce_version", Name: l.LocalPortId.String(), Value: string(marsh(map[string]any{"version": 2, "mac": l.PermanentMac}))})
	}
	for _, n := range policies {
		if string(n.Purpose) != purpose || n.NetworkGroup != group {
			continue
		}
		mode := string(n.Mode)
		l.RoceMode, l.EcnEnabled = &mode, n.EcnEnabled
		priorities := pfcPriorities(n)
		policy := map[string]any{"group": group, "purpose": purpose, "mac": l.PermanentMac}
		if len(priorities) > 0 {
			l.PfcPriorities = &priorities
			policy["priorities"] = priorities
			if len(priorities) == 1 {
				l.PfcPriority = &priorities[0]
				policy["priority"] = priorities[0]
			}
		}
		if l.LocalPortId == nil || len(priorities) == 0 && n.EcnEnabled == nil && n.TrafficMark == nil {
			continue
		}
		if n.TrafficMark != nil {
			policy["traffic_mark"] = n.TrafficMark
		}
		if n.EcnEnabled != nil {
			policy["ecn"] = *n.EcnEnabled
			if n.TrafficMark != nil {
				policy["ecn_priority"] = n.TrafficMark.Priority
			} else if len(priorities) == 1 {
				policy["ecn_priority"] = priorities[0]
			}
		}
		settings = append(settings, h.ProvisionAlignmentSetting{Kind: "host_roce", Name: l.LocalPortId.String(), Value: string(marsh(policy))})
	}
	return settings
}

type hostAttachment struct {
	asset, id      uuid.UUID
	purpose, group string
}

func implementationAttachment(asset uuid.UUID, l h.ProvisionHostLink) (hostAttachment, bool) {
	attachment := hostAttachment{asset, l.ConnectionId, alignmentPurpose(l), deref(l.NetworkGroup)}
	bond := l.BondId != nil && l.BondOwnerId != nil && *l.BondOwnerId == asset
	if bond {
		attachment.id = *l.BondId
	}
	return attachment, bond
}

// 一份网络参数按稳定的 Bond 成员或单个物理端口展开，保留缺端与未绑定项供复核。
func hostNetworkSettings(id uuid.UUID, links []h.ProvisionHostLink, policies []k.KickoffHostNetwork, bindings map[hostAttachment][]k.KickoffHostAddress) []h.ProvisionAlignmentSetting {
	var out []h.ProvisionAlignmentSetting
	for _, policy := range policies {
		type member struct {
			Port *uuid.UUID `json:"port_id"`
			MAC  *string    `json:"mac"`
		}
		type spec struct {
			Policy   k.KickoffHostNetwork `json:"policy"`
			Members  []member             `json:"members"`
			Expected int                  `json:"expected_members"`
			Bond     bool                 `json:"planned_bond"`
		}
		policy.Addresses = nil
		bundles := map[string]*spec{}
		for _, l := range links {
			attachment, bond := implementationAttachment(id, l)
			if l.Technology != "ethernet" || attachment.group != policy.NetworkGroup || attachment.purpose != string(policy.Purpose) {
				continue
			}
			key := attachment.id.String()
			b := bundles[key]
			if b == nil {
				local := policy
				if !bond {
					local.BondName, local.BondMode = nil, nil
				}
				if addresses := bindings[attachment]; len(addresses) > 0 {
					local.Addresses = &addresses
				} else if local.Mtu == nil && local.BondName == nil && local.VlanId == nil {
					continue
				}
				b = &spec{Policy: local, Expected: 1, Bond: bond}
				if bond && l.BondMemberCount != nil {
					b.Expected = *l.BondMemberCount
				}
				bundles[key] = b
			}
			b.Members = append(b.Members, member{l.LocalPortId, l.PermanentMac})
		}
		for _, key := range slices.Sorted(maps.Keys(bundles)) {
			out = append(out, h.ProvisionAlignmentSetting{Kind: "host_network", Name: key, Value: string(marsh(bundles[key]))})
		}
	}
	return out
}

func (s *Service) validateHostAddresses(ctx context.Context, actor iam.Principal, revision uuid.UUID, networks []k.KickoffHostNetwork) error {
	ids := map[uuid.UUID]bool{}
	for _, n := range networks {
		for _, a := range deref(n.Addresses) {
			ids[a.AssetId] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	reader, ok := s.CMDB.(interface {
		ProvisionHostLinks(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) (map[uuid.UUID][]h.ProvisionHostLink, error)
	})
	if !ok {
		return iam.Unavailable
	}
	links, err := reader.ProvisionHostLinks(ctx, actor, revision, slices.Collect(maps.Keys(ids)))
	if err != nil {
		return err
	}
	planned := map[hostAttachment]bool{}
	for asset, items := range links {
		for _, l := range items {
			if l.Technology == "ethernet" {
				attachment, _ := implementationAttachment(asset, l)
				planned[attachment] = true
			}
		}
	}
	invalid := func(message string) error {
		return &iam.Failure{Status: 422, Code: "INVALID_HOST_ADDRESS", Message: message}
	}
	seen := map[string]bool{}
	for _, n := range networks {
		for _, a := range deref(n.Addresses) {
			if !planned[hostAttachment{a.AssetId, a.AttachmentId, string(n.Purpose), n.NetworkGroup}] {
				return invalid("地址必须绑定本次规划中该服务器和网络组的端口或 Bond")
			}
			prefix, e := netip.ParsePrefix(a.Cidr)
			if e != nil || prefix.Addr().IsUnspecified() || prefix.Addr().IsMulticast() {
				return invalid("请输入有效的主机 IP/CIDR")
			}
			key := string(n.Purpose) + "/" + n.NetworkGroup + "/" + prefix.Addr().String()
			if seen[key] {
				return invalid("同一网络内重复分配了 IP 地址")
			}
			seen[key] = true
			if a.Gateway != nil {
				gateway, e := netip.ParseAddr(*a.Gateway)
				if e != nil || !prefix.Contains(gateway) || gateway == prefix.Addr() {
					return invalid("网关必须是同子网内另一个地址")
				}
			}
			if (a.RouteTable == nil) != (a.RulePriority == nil) || a.RouteTable != nil && (a.Gateway == nil || *a.RouteTable < 1 || (*a.RouteTable >= 253 && *a.RouteTable <= 255) || int64(*a.RouteTable) > 4294967295 || *a.RulePriority < 1 || int64(*a.RulePriority) > 4294967295) {
				return invalid("源地址路由需要网关、路由表和规则优先级")
			}
			if a.SourceCidr != nil {
				src, e := netip.ParsePrefix(*a.SourceCidr)
				if e != nil || a.RouteTable == nil || !src.Contains(prefix.Addr()) || src != src.Masked() {
					return invalid("源地址匹配范围须为包含主机 IP 的网络前缀，并指定路由表")
				}
			}
			if a.Gateway != nil {
				defaultKey := a.AssetId.String() + "/" + fmt.Sprint(prefix.Addr().BitLen(), "/", deref(a.RouteTable))
				if seen[defaultKey] {
					return invalid("同一服务器、地址族和路由表只能指定一个默认网关")
				}
				seen[defaultKey] = true
			}
		}
	}
	return nil
}
