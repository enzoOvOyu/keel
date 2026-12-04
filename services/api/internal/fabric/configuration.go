package fabric

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/http"
	"slices"
	"sort"
)

const configurationTask = "fabric.switch_configure.v1"

type configurationFacts interface {
	ReadNetworkConfiguration(context.Context, iam.Principal, uuid.UUID, []uuid.UUID, string) (cmdb.NetworkConfigurationState, error)
}

const changesetJSON = `(to_jsonb(c)-ARRAY['tenant_id','deployment_id','workspace_id','ssh_private_key_secret','next_poll_at','launched_by','dry_run_actor_id','dry_run_next_poll_at'])||jsonb_build_object('credential_reference',c.ssh_private_key_secret,'profile_name',CASE WHEN cardinality(c.configuration_domains)>0 THEN '设备完整配置' ELSE (SELECT name FROM fabric.config_profile_revision p WHERE p.profile_id=c.profile_id AND p.revision=c.profile_revision) END,'flows_batch_ids',ARRAY(SELECT d.flows_batch_id FROM fabric.engineering_dispatch d WHERE d.changeset_id=c.changeset_id AND d.flows_batch_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM fabric.configuration_dry_run r WHERE r.engineering_dispatch_id=d.dispatch_id) ORDER BY d.dispatch_id))`

const dryRunBatchesJSON = `coalesce((SELECT jsonb_agg((to_jsonb(b)-ARRAY['changeset_id','engineering_dispatch_id']) ||
	jsonb_strip_nulls(jsonb_build_object('flows_batch_id',d.flows_batch_id)) ORDER BY b.round,b.batch_index)
	FROM fabric.configuration_dry_run b LEFT JOIN fabric.engineering_dispatch d ON d.dispatch_id=b.engineering_dispatch_id
	WHERE b.changeset_id=c.changeset_id),'[]'::jsonb)`
const configurationTargetJSON = `(to_jsonb(t)-ARRAY['changeset_id','host','port','username','raw_result','expected_serial','expected_management_mac','eligible','profile_id','profile_revision'])
	||jsonb_build_object('connection',jsonb_build_object('asset_id',t.asset_id,'host',t.host,'port',t.port,'username',t.username))
	||jsonb_strip_nulls(jsonb_build_object('operational_checks',t.raw_result->'operational_checks','command_execution',t.raw_result->'command_execution_receipt',
	'observed_configuration',CASE WHEN t.raw_result->>'status'='success' THEN t.raw_result->'configuration' END,
	'observed_at',CASE WHEN t.raw_result->>'status'='success' THEN t.raw_result->'observed_at' END,
	'operational_observed_at',coalesce(t.raw_result->'operational_observed_at',t.raw_result->'observed_at'),
	'readback_evidence_ref',t.raw_result->'raw_evidence_ref'))`

func (s *Service) changeSet(ctx context.Context, p iam.Principal, id uuid.UUID) (f.FabricChangeSet, error) {
	return s.readChangeSet(ctx, p, id, true)
}
func (s *Service) changeSetSummary(ctx context.Context, p iam.Principal, id uuid.UUID) (f.FabricChangeSet, error) {
	return s.readChangeSet(ctx, p, id, false)
}
func (s *Service) readChangeSet(ctx context.Context, p iam.Principal, id uuid.UUID, include bool) (out f.FabricChangeSet, e error) {
	var raw []byte
	e = s.IAM.Pool.QueryRow(ctx, `SELECT (`+changesetJSON+`)||jsonb_build_object('dry_run_batches',`+dryRunBatchesJSON+`,'targets',CASE WHEN $5 THEN coalesce((SELECT jsonb_agg(`+configurationTargetJSON+` ORDER BY asset_id) FROM fabric.configuration_target t WHERE t.changeset_id=c.changeset_id),'[]'::jsonb) ELSE '[]'::jsonb END,'target_count',(SELECT count(*)FROM fabric.configuration_target WHERE changeset_id=c.changeset_id),'target_counts',(SELECT coalesce(jsonb_object_agg(status,n),'{}'::jsonb)FROM(SELECT status,count(*)n FROM fabric.configuration_target WHERE changeset_id=c.changeset_id GROUP BY status)counts),'command_execution',`+commandExecutionSummarySQL+`) FROM fabric.configuration_changeset c WHERE c.tenant_id=$1 AND c.project_id=$2 AND c.deployment_id IS NOT DISTINCT FROM $3::uuid AND c.changeset_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id, include).Scan(&raw)
	if e == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if e == nil {
		e = json.Unmarshal(raw, &out)
		if e == nil && slices.ContainsFunc(out.Targets, func(t f.FabricConfigTarget) bool { return t.Status == "unchanged" && len(t.Commands) == 0 }) {
			bindings, err := s.configurationBindings(ctx, p, id, nil)
			if err != nil {
				return out, err
			}
			for i := range out.Targets {
				restoreUnchangedTargetCommands(bindings[out.Targets[i].AssetId].adapter, &out.Targets[i])
			}
		}
	}
	return
}
func (s *Service) getChangeSet(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	out, e := s.readChangeSet(r.Context(), *iam.Current(r), id, r.URL.Query().Get("include_targets") != "false")
	if e != nil {
		return e
	}
	s.configurationNotices(r.Context(), *iam.Current(r), &out)
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) previewChangeSet(w http.ResponseWriter, r *http.Request) error {
	var in f.FabricConfigPreview
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	result, e := s.buildConfigurationPreview(r, in, uuid.New())
	if e != nil {
		return e
	}
	iam.JSON(w, 200, result)
	return nil
}
func (s *Service) buildConfigurationPreview(r *http.Request, in f.FabricConfigPreview, id uuid.UUID) (f.FabricChangeSet, error) {
	return s.buildConfigurationPreviewTargets(r, in, id, false)
}
func (s *Service) buildConfigurationPreviewTargets(r *http.Request, in f.FabricConfigPreview, id uuid.UUID, resolved bool, hostnameFromName ...bool) (result f.FabricChangeSet, err error) {
	useNames := len(hostnameFromName) > 0 && hostnameFromName[0]
	return s.buildConfigurationPreviewOptions(r, in, id, resolved, useNames, nil)
}
func (s *Service) buildConfigurationPreviewOptions(r *http.Request, in f.FabricConfigPreview, id uuid.UUID, resolved, useNames bool, compilation *configurationCompilation) (result f.FabricChangeSet, err error) {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return result, e
	}
	if compilation == nil {
		if e := validateConfiguration("preview", in); e != nil {
			return result, e
		}
	}
	if len(in.Targets) == 0 {
		return result, iam.Invalid
	}
	facts, ok := s.CMDB.(configurationFacts)
	if !ok {
		return result, iam.Unavailable
	}
	p := *iam.Current(r)
	workspace, e := s.workspace(r.Context(), p)
	if e != nil {
		return result, e
	}
	if workspace.Revision != int64(in.WorkspaceRevision) {
		return result, iam.Conflict
	}
	plan, e := s.plan(r.Context(), workspace)
	if e != nil {
		return result, e
	}
	if in.PlanRevision != 0 && int64(in.PlanRevision) != plan.Revision {
		return result, iam.Conflict
	}
	profile, e := s.configProfile(r.Context(), p, in.ProfileId, in.ProfileRevision)
	if e != nil {
		return result, e
	}
	if profile.Status != "published" {
		return result, taskError("PROFILE_NOT_PUBLISHED", "Publish this exact profile revision before preparing a configuration task")
	}
	parameters := profile
	if resolved {
		parameters.Target = f.FabricNetworkConfiguration{}
		parameters.PortDefaults = nil
	}
	allowed, e := s.CMDB.FabricDeviceIDs(r.Context(), p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
	if e != nil {
		return result, e
	}
	members := map[uuid.UUID]bool{}
	for _, id := range allowed {
		members[id] = true
	}
	selected := map[uuid.UUID]f.FabricConfigTargetInput{}
	ids := []uuid.UUID{}
	for _, target := range in.Targets {
		if !members[target.AssetId] {
			return result, iam.Denied
		}
		if _, ok := selected[target.AssetId]; ok {
			return result, taskError("DUPLICATE_CONFIGURATION_TARGET", "Each original CI can occur once per ChangeSet")
		}
		selected[target.AssetId] = target
		ids = append(ids, target.AssetId)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	devices := map[uuid.UUID]cm.CmdbAsset{}
	for start := 0; start < len(ids); start += 200 {
		rows, e := s.CMDB.FabricDevices(r.Context(), p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, ids[start:min(start+200, len(ids))])
		if e != nil {
			return result, e
		}
		for _, v := range rows {
			devices[v.CiId] = v
		}
	}
	prepValues := map[uuid.UUID]f.FabricDevicePreparation{}
	assets := []cm.CmdbAsset{}
	for _, id := range ids {
		assets = append(assets, devices[id])
	}
	prep, e := s.planPreparation(r, p, workspace, assets)
	if e != nil {
		return result, e
	}
	for _, v := range prep {
		prepValues[v.AssetId] = v
	}
	if compilation != nil {
		for i := range in.Targets {
			target := &in.Targets[i]
			if target.Port == 0 {
				target.Port = 22
				if port := prepValues[target.AssetId].SshPort; port != nil {
					target.Port = *port
				}
				selected[target.AssetId] = *target
			}
		}
		if e := validateConfiguration("preview", in); e != nil {
			return result, e
		}
	}
	type requestedConfiguration struct {
		config f.FabricNetworkConfiguration
		err    error
	}
	configurations := make(map[uuid.UUID]requestedConfiguration, len(ids))
	switchportAssets := []uuid.UUID{}
	for _, id := range ids {
		config, err := expandedConfiguration(parameters, selected[id])
		configurations[id] = requestedConfiguration{config, err}
		if err == nil && hasSwitchport(config) {
			switchportAssets = append(switchportAssets, id)
		}
	}
	switchportReadbacks, e := s.latestSwitchportReadbacks(r.Context(), p, switchportAssets)
	if e != nil {
		return result, e
	}
	cages := map[uuid.UUID]map[uuid.UUID]cmdb.FabricBreakoutCage{}
	if compilation != nil && slices.Contains(compilation.domains, "port") {
		if reader, ok := s.CMDB.(interface {
			ReadFabricBreakoutCages(context.Context, iam.Principal, uuid.UUID, []cmdb.NetworkConfigurationRequest) (map[uuid.UUID]map[uuid.UUID]cmdb.FabricBreakoutCage, error)
		}); ok {
			requests := []cmdb.NetworkConfigurationRequest{}
			for _, id := range ids {
				value := configurations[id]
				if compilation.adapterFor(id, profile).Adapter == cumulusAdapter && value.err == nil && value.config.Ports != nil && (devices[id].AssetType == "switch" || devices[id].AssetType == "router") {
					requests = append(requests, cmdb.NetworkConfigurationRequest{AssetID: id, Ports: configurationPorts(value.config)})
				}
			}
			if len(requests) > 0 {
				cages, e = reader.ReadFabricBreakoutCages(r.Context(), p, workspace.CmdbRevisionId, requests)
				if e != nil {
					return result, e
				}
			}
		}
	}
	configurationReadPorts := func(asset uuid.UUID, config f.FabricNetworkConfiguration) []uuid.UUID {
		ports := configurationPorts(config)
		if len(cages[asset]) == 0 {
			return ports
		}
		seen := make(map[uuid.UUID]bool, len(ports))
		for _, id := range ports {
			seen[id] = true
		}
		for _, cage := range cages[asset] {
			if !seen[cage.ParentPortID] {
				ports = append(ports, cage.ParentPortID)
				seen[cage.ParentPortID] = true
			}
		}
		return ports
	}
	currents := map[uuid.UUID]cmdb.NetworkConfigurationState{}
	if reader, ok := s.CMDB.(interface {
		ReadNetworkConfigurations(context.Context, iam.Principal, []cmdb.NetworkConfigurationRequest) (map[uuid.UUID]cmdb.NetworkConfigurationState, error)
	}); ok {
		for start := 0; start < len(ids); start += 200 {
			requests := []cmdb.NetworkConfigurationRequest{}
			for _, id := range ids[start:min(start+200, len(ids))] {
				value := configurations[id]
				if value.err == nil {
					requests = append(requests, cmdb.NetworkConfigurationRequest{AssetID: id, Ports: configurationReadPorts(id, value.config), VRF: configurationVRF(value.config)})
				}
			}
			if len(requests) > 0 {
				states, err := reader.ReadNetworkConfigurations(r.Context(), p, requests)
				if err != nil {
					return result, err
				}
				for id, v := range states {
					currents[id] = v
				}
			}
		}
	}
	if reader, ok := s.CMDB.(interface {
		ReadFabricPortNames(context.Context, iam.Principal, uuid.UUID, []cmdb.NetworkConfigurationRequest) (map[uuid.UUID]map[uuid.UUID]string, error)
	}); ok {
		var unresolved []cmdb.NetworkConfigurationRequest
		for _, id := range ids {
			state, found := currents[id]
			naming := string(compilation.adapterFor(id, profile).Adapter)
			if !found || (naming != cumulusAdapter && naming != nxosAdapter) {
				continue
			}
			var ports []uuid.UUID
			for _, port := range configurationPorts(configurations[id].config) {
				if state.PortNames[port] == "" {
					ports = append(ports, port)
				}
			}
			if len(ports) > 0 {
				unresolved = append(unresolved, cmdb.NetworkConfigurationRequest{AssetID: id, Ports: ports, Naming: naming})
			}
		}
		if len(unresolved) > 0 {
			aliases, err := reader.ReadFabricPortNames(r.Context(), p, workspace.CmdbRevisionId, unresolved)
			if err != nil {
				return result, err
			}
			for asset, ports := range aliases {
				state := currents[asset]
				for port, name := range ports {
					state.PortNames[port] = name
				}
			}
		}
	}
	type prepared struct {
		input       f.FabricConfigTargetInput
		target      f.FabricConfigTarget
		names       map[string]string
		serial, mac string
		profile     f.FabricConfigProfile
	}
	records := []prepared{}
	for _, id := range ids {
		profile := compilation.adapterFor(id, profile)
		input := selected[id]
		inherited := prepValues[id]
		if input.Host == "" && inherited.ManagementHost != nil {
			input.Host = *inherited.ManagementHost
		}
		if input.Username == "" && inherited.SshUsername != nil {
			input.Username = *inherited.SshUsername
		}
		device := devices[id]
		target := f.FabricConfigTarget{AssetId: id, DisplayName: device.DisplayName, Status: "ready", Commands: [][]string{}, Diff: []f.FabricConfigDiff{}}
		names := map[string]string{}
		serial, mac := "", ""
		config, cause := configurations[id].config, configurations[id].err
		config = nativeManagementAddressing(string(profile.Adapter), config)
		reason := func(status, message string) {
			target.Status = f.FabricConfigTargetStatus(status)
			target.Message = &message
		}
		if cause != nil {
			reason("missing_information", cause.Error())
		} else if compilation == nil && validateConfigurationDomain(string(profile.Domain), config) != nil {
			reason("missing_information", "The device override must remain in the profile's configuration domain")
		}
		if resolved && (useNames || (compilation != nil && compilation.names[id])) && config.Baseline != nil && config.Baseline.Hostname == nil {
			name := configurationHostname(device.DisplayName, id)
			config.Baseline.Hostname = &name
		}
		if routing := config.Routing; routing != nil {
			// 宣告前缀隐含启用同一地址族，预览和回采核对使用同一目标。
			enabled := true
			if routing.Ipv4UnicastEnabled == nil && routing.AdvertisedIpv4Prefixes != nil && len(*routing.AdvertisedIpv4Prefixes) > 0 {
				routing.Ipv4UnicastEnabled = &enabled
			}
			if routing.Ipv6UnicastEnabled == nil && routing.AdvertisedIpv6Prefixes != nil && len(*routing.AdvertisedIpv6Prefixes) > 0 {
				routing.Ipv6UnicastEnabled = &enabled
			}
		}
		target.Configuration = config
		if device.AssetType != "switch" && device.AssetType != "router" {
			reason("unsupported", "The selected adapter applies to network switches/routers")
		}
		applicableProfiles := []f.FabricConfigProfile{profile}
		if compilation != nil {
			applicableProfiles = compilation.profiles[id]
			issues := compilation.issues[id]
			if issues == nil {
				issues = []f.FabricConfigurationIssue{}
			}
			target.ModuleIssues = &issues
			if compilation.conflicts[id] {
				reason("unsupported", "同一设备的配置域使用了不同的 NOS 适配器或版本")
			} else if len(applicableProfiles) == 0 {
				reason("missing_information", "该设备没有适用的已确认配置来源")
			}
		}
		for _, deviceProfile := range applicableProfiles {
			profile := deviceProfile
			if len(profile.ModelRevisionIds) > 0 && (device.ModelRevisionId == nil || !slices.Contains(profile.ModelRevisionIds, *device.ModelRevisionId)) {
				reason("unsupported", "The exact bound model revision is outside this profile's supported model scope")
			}
			if len(profile.Roles) > 0 {
				matched := device.DeviceRole != nil && slices.Contains(profile.Roles, *device.DeviceRole)
				for _, v := range plan.Devices {
					if v.AssetId == id && slices.Contains(profile.Roles, v.Role) {
						matched = true
					}
				}
				if !matched {
					reason("unsupported", "The device's registered role does not match this profile")
				}
			}
		}
		if target.Status == "ready" {
			current, exists := currents[id]
			if !exists {
				current, e = facts.ReadNetworkConfiguration(r.Context(), p, id, configurationReadPorts(id, config), configurationVRF(config))
			}
			if e != nil {
				return result, e
			}
			plannedPorts := config.Ports
			if compilation != nil {
				if profile.Adapter == cumulusAdapter {
					config = stageCumulusBreakout(config, current, cages[id], &target)
					config = applyComputeRoutingScope(config, compilation.compute[id], current.PortNames)
				}
				config, target.Commands = compileDeviceModulesFor(string(profile.Adapter), config, current.PortNames, &target)
				target.Configuration = config
				for id, name := range current.PortNames {
					names[id.String()] = name
				}
			}
			actual, err := configurationWithSwitchports(current.Configuration, config, switchportReadbacks[id])
			if err != nil {
				return result, err
			}
			target.Diff = configurationDiff(actual, config)
			serial, mac = current.SerialNumber, current.ManagementMAC
			if serial == "" && device.PrimarySerial != nil {
				serial = *device.PrimarySerial
			}
			if compilation != nil && (serial == "" && mac == "" || current.NOSVersion == "") {
				// Retain the exact planned port targets for review. Command compilation
				// still only uses actual port names and this target remains ineligible.
				target.Configuration.Ports = plannedPorts
			}
			if serial == "" && mac == "" {
				appendConfigurationIssue(&target, "baseline", "DEVICE_IDENTITY_DISCOVERY_REQUIRED", "Collect a stable serial or management MAC before configuration")
			}
			if current.NOSVersion == "" {
				appendConfigurationIssue(&target, "baseline", "DEVICE_NOS_DISCOVERY_REQUIRED", "Collect the actual NOS version before applying configuration")
			} else if !cliVersionMatches(string(profile.Adapter), profile.NosVersionPrefix, current.NOSVersion) {
				appendConfigurationIssue(&target, "baseline", "DEVICE_NOS_ADAPTER_MISMATCH", "Collected NOS "+current.NOSVersion+" does not match "+profile.NosVersionPrefix)
			}
			if input.Host == "" && compilation != nil {
				appendConfigurationIssue(&target, "baseline", "DEVICE_MANAGEMENT_ADDRESS_REQUIRED", "Record the device management address before dispatch")
			}
			if input.Username == "" && compilation != nil {
				appendConfigurationIssue(&target, "baseline", "DEVICE_SSH_USER_REQUIRED", "Record the device SSH username before dispatch")
			}
			if serial == "" && mac == "" {
				reason("missing_information", "Collect a stable serial or management MAC before configuration")
			} else if current.NOSVersion == "" {
				reason("missing_information", "Collect the actual NOS version before applying configuration")
			} else if !cliVersionMatches(string(profile.Adapter), profile.NosVersionPrefix, current.NOSVersion) {
				reason("unsupported", "Collected NOS "+current.NOSVersion+" does not match "+profile.NosVersionPrefix)
			} else if compilation != nil && input.Host == "" {
				reason("missing_information", "Record the device management address before dispatch")
			} else if compilation != nil && input.Username == "" {
				reason("missing_information", "Record the device SSH username before dispatch")
			} else {
				if compilation == nil {
					target.Commands, cause = configurationCompiler(string(profile.Adapter))(config, current.PortNames)
				}
				for id, name := range current.PortNames {
					names[id.String()] = name
				}
				if cause != nil {
					reason("missing_information", cause.Error())
				} else if len(target.Diff) == 0 {
					reason("missing_information", "The selected profile has no concrete device settings")
				} else if configurationMatches(actual, config) {
					target.Status = "unchanged"
				} else {
					if profile.Adapter == cumulusAdapter {
						target.Commands = append(switchportBridgeMoves(config, current.Configuration, current.PortNames, switchportReadbacks[id]), target.Commands...)
					}
				}
			}
		}
		if target.Status == "missing_information" && compilation == nil {
			if commands, err := configurationCompiler(string(profile.Adapter))(config, nil); err == nil {
				target.Commands = commands
			}
		}
		records = append(records, prepared{input, target, names, serial, mac, profile})
	}
	// Resolving a task binding is an execution concern, not a prerequisite
	// for reading facts, comparing configuration, or authoring commands.
	bindingRevision, flowID, flowRevision := 0, "", 0
	risk := "high"
	if compilation == nil && profile.Domain == "baseline" || compilation != nil && slices.Equal(compilation.domains, []string{"baseline"}) {
		risk = "low"
	}
	configurationDomains := []string{}
	if compilation != nil {
		configurationDomains = compilation.domains
	}
	e = s.IAM.Transaction(r, "fabric.configuration.preview", id.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `INSERT INTO fabric.configuration_changeset(changeset_id,tenant_id,project_id,deployment_id,workspace_id,workspace_revision,plan_revision,profile_id,profile_revision,created_by,state,binding_revision,flow_id,flow_revision,ssh_private_key_secret,risk,configuration_domains)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'preview',$11,$12,$13,$14,$15,$16)`, id, p.TenantID, p.ProjectID, p.DeploymentID, workspace.WorkspaceId, workspace.Revision, in.PlanRevision, profile.ProfileId, profile.Revision, p.UserID, bindingRevision, flowID, flowRevision, configurationString(in.SshPrivateKeySecret), risk, configurationDomains)
		if e != nil {
			return e
		}
		rows := [][]any{}
		for _, v := range records {
			rows = append(rows, []any{id, v.target.AssetId, v.target.DisplayName, v.target.Status, v.target.Message, v.input.Host, v.input.Port, v.input.Username, v.target.Configuration, v.target.Commands, v.target.Diff, v.names, v.serial, v.mac, v.target.Status == "ready" || v.target.Status == "unchanged", v.profile.ProfileId, v.profile.Revision, func() any {
				if v.target.ModuleIssues == nil {
					return []f.FabricConfigurationIssue{}
				}
				return *v.target.ModuleIssues
			}()})
		}
		_, e = tx.CopyFrom(r.Context(), pgx.Identifier{"fabric", "configuration_target"}, []string{"changeset_id", "asset_id", "display_name", "status", "message", "host", "port", "username", "configuration", "commands", "diff", "port_names", "expected_serial", "expected_management_mac", "eligible", "profile_id", "profile_revision", "module_issues"}, pgx.CopyFromRows(rows))
		iam.Audit(r, nil, map[string]any{"changeset_id": id, "targets": len(rows), "profile_revision": profile.Revision})
		return e
	})
	if e != nil {
		return result, e
	}
	if compilation != nil {
		return s.changeSetSummary(r.Context(), p, id)
	}
	out, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return result, e
	}

	return out, nil
}
func (s *Service) listChangeSets(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "executed" {
		return iam.Invalid
	}
	after, limit, e := ztpPage(r)
	if e != nil {
		return e
	}
	p := iam.Current(r)
	page := `AND changeset_id>$4 ORDER BY changeset_id LIMIT $5`
	order := "c.changeset_id"
	if status == "executed" {
		page = `AND launched_by IS NOT NULL AND ($4::uuid='00000000-0000-0000-0000-000000000000' OR
			(created_at,changeset_id)<(SELECT created_at,changeset_id FROM fabric.configuration_changeset
			 WHERE changeset_id=$4 AND tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid))
			ORDER BY created_at DESC,changeset_id DESC LIMIT $5`
		order = "c.created_at DESC,c.changeset_id DESC"
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `WITH page AS(SELECT * FROM fabric.configuration_changeset
		WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid `+page+`)
		SELECT (`+changesetJSON+`)||jsonb_build_object('target_count',n.total,'applied_count',n.applied,'failed_count',n.failed)
		FROM page c CROSS JOIN LATERAL(SELECT count(*)total,count(*)FILTER(WHERE status='applied')applied,
		count(*)FILTER(WHERE status IN('failed','conflict','unsupported','missing_information'))failed
		FROM fabric.configuration_target WHERE changeset_id=c.changeset_id)n ORDER BY `+order, p.TenantID, p.ProjectID, p.DeploymentID, after, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := f.FabricChangeSetPage{Items: []f.FabricChangeSetSummary{}}
	for rows.Next() {
		var raw []byte
		var v f.FabricChangeSetSummary
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		cursor := ztpPageBinding(r) + "." + out.Items[len(out.Items)-1].ChangesetId.String()
		out.NextCursor = &cursor
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) approveChangeSet(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.approve", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var in f.FabricChangeSetTransition
	if iam.Decode(r, &in) != nil || in.ExpectedState != "preview" {
		return iam.Invalid
	}
	p := *iam.Current(r)
	v, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	review, e := s.commandReview(r.Context(), p, id, nil)
	if e != nil {
		return e
	}
	if in.CommandRevision == nil || in.CommandDigest == nil || *in.CommandRevision != review.Revision || *in.CommandDigest != review.Digest || review.Revision == 0 {
		return taskError("COMMAND_REVIEW_REQUIRED", "请先保存并审阅将要执行的命令")
	}
	if v.CreatedBy == p.UserID {
		return taskError("INDEPENDENT_APPROVER_REQUIRED", "The initiator cannot approve their own network configuration ChangeSet")
	}
	e = s.IAM.Transaction(r, "fabric.configuration.approve", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET state='approved',approved_by=$2 WHERE changeset_id=$1 AND state='preview'AND command_revision=$3 AND command_digest=$4`, id, p.UserID, review.Revision, review.Digest)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		iam.Audit(r, nil, map[string]any{"changeset_id": id, "profile_revision": v.ProfileRevision})
		return nil
	})
	if e != nil {
		return e
	}
	out, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) launchChangeSet(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.deploy", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var in f.FabricChangeSetTransition
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	p := *iam.Current(r)
	v, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	lowRiskPreview := v.State == "preview" && v.Risk == "low" && in.ExpectedState == "preview"
	submitted := configurationSubmitted(v.State)
	if !lowRiskPreview && v.State != "approved" && !submitted {
		return iam.Conflict
	}
	if v.State == "approved" && in.ExpectedState != "approved" {
		return iam.Conflict
	}
	review, e := s.commandReview(r.Context(), p, id, nil)
	if e != nil {
		return e
	}
	if in.CommandRevision == nil || in.CommandDigest == nil || *in.CommandRevision != review.Revision || *in.CommandDigest != review.Digest || review.Revision == 0 {
		return taskError("COMMAND_REVIEW_REQUIRED", "请先保存并审阅将要执行的命令")
	}
	targets := review.TargetAssetIds
	if in.TargetAssetIds != nil {
		targets = *in.TargetAssetIds
	}
	if len(targets) == 0 {
		return taskError("COMMAND_TARGETS_REQUIRED", "本次尚未选择已保存命令的目标设备")
	}
	selected := map[uuid.UUID]bool{}
	for _, aid := range targets {
		if selected[aid] {
			return iam.Invalid
		}
		selected[aid] = true
	}
	if submitted {
		return configurationLaunchReceipt(w, v, review.Revision, selected)
	}
	for _, batch := range v.DryRunBatches {
		if batch.Round != nil && v.ReadbackRound != nil && *batch.Round == *v.ReadbackRound && (batch.State == "queued" || batch.State == "running") {
			return taskError("READBACK_IN_PROGRESS", "只读回采正在执行，请在完成后提交本次命令")
		}
	}
	requests, e := s.configurationEngineeringRequests(r.Context(), p, v, review.Revision, targets, in.CredentialRef, false)
	if e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "fabric.configuration.launch", id.String(), func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset c SET state='submitted',launched_by=$2,approved_by=coalesce(approved_by,$2),next_poll_at=now(),submitted_command_revision=$4,submitted_asset_ids=$5 WHERE changeset_id=$1 AND state=$3 AND (state='approved' OR (state='preview' AND risk='low')) AND command_revision=$4 AND command_digest=$6 AND ssh_private_key_secret=$7
		AND NOT EXISTS(SELECT 1 FROM fabric.configuration_dry_run d WHERE d.changeset_id=c.changeset_id AND d.round=c.readback_round AND d.state IN('queued','running'))`, id, p.UserID, in.ExpectedState, review.Revision, targets, review.Digest, configurationString(v.CredentialReference))
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return iam.Conflict
		}
		if e = s.CMDB.ValidateFabricLaunchTargets(r.Context(), tx, p, targets); e != nil {
			return e
		}
		for _, request := range requests {
			if _, e = storeEngineeringDispatch(r.Context(), tx, p.UserID, id, request); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil && e != iam.Conflict {
		return e
	}
	// 并发提交失去更新权时，同样以已经冻结的范围决定能否返回原回执。
	out, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	if !configurationSubmitted(out.State) {
		return iam.Conflict
	}
	return configurationLaunchReceipt(w, out, review.Revision, selected)
}

func configurationSubmitted(state f.FabricChangeSetState) bool {
	return state == "submitted" || state == "verified" || state == "needs_attention"
}

func configurationLaunchReceipt(w http.ResponseWriter, change f.FabricChangeSet, revision int, selected map[uuid.UUID]bool) error {
	mismatch := &iam.Failure{Status: 409, Code: "CONFIGURATION_SUBMISSION_MISMATCH", Message: "目标范围或命令版本与已提交批次不同。请重新生成配置后再提交。"}
	if change.SubmittedCommandRevision == nil || *change.SubmittedCommandRevision != revision || change.SubmittedAssetIds == nil || len(*change.SubmittedAssetIds) != len(selected) {
		return mismatch
	}
	for _, id := range *change.SubmittedAssetIds {
		if !selected[id] {
			return mismatch
		}
	}
	iam.JSON(w, 200, change)
	return nil
}
