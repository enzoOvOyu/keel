package provision

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	h "keel/services/api/internal/platform/httpapi"
)

//go:embed implementation_actions.py
var implementationActions string

//go:embed implementation_dispatch.py
var implementationDispatch string

//go:embed implementation_runner.py
var implementationEntry string

// 重启恢复使用本次工件自带的同一套网卡适配器，避免启动时和初次实施的 QoS 设置分叉。
var implementationScript = func() string {
	support := strings.SplitN(baselineCollector, "\nif __name__ == ", 2)[0]
	literal := "r'''" + support + "\n'''"
	if strings.Contains(support, "'''") {
		literal = strconv.Quote(support)
	}
	return stageSourceV1 + implementationDispatch + "\nKEEL_HOST_ADAPTER = " + literal +
		"\nexec(compile(KEEL_HOST_ADAPTER, '<keel-host-adapter>', 'exec'))\n" + implementationActions + "\n" + implementationEntry
}()

const implementationPlanScope = " FROM provision.implementation_plan p JOIN provision.install_batch b USING(batch_id) JOIN provision.install_manifest m USING(manifest_id) WHERE " + scopedManifest
const implementationSchema = "provision.implementation.v2"

var unitName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@:-]{0,126}\.service$`)
var implementationUser = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,127}$`)

type implementationTarget struct {
	nics                                            *[]h.ProvisionDiscoveredNIC
	bindings                                        []h.ProvisionNICBinding
	bootMAC                                         string
	bootPaths                                       []InstallBootPath
	access                                          *h.ProvisionPXEAccess
	hostKey                                         string
	requirements                                    map[string]string
	volumes                                         *[]h.ProvisionDiscoveredVolume
	id, asset                                       uuid.UUID
	label, state, kind, role, architecture, imageOS string
	official                                        map[string]pinnedPackage
	model                                           *uuid.UUID
	host, serial                                    *string
	links                                           []h.ProvisionHostLink
	settings                                        []h.ProvisionAlignmentSetting
	versions                                        map[string]string
	release, revision                               uuid.UUID
	parameters                                      *uuid.UUID
}

func (s *Service) implementationTargets(r *http.Request, p *iam.Principal, batch uuid.UUID) (map[uuid.UUID]implementationTarget, error) {
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT t.target_id,t.asset_id,t.display_name,t.state,coalesce(t.config->>'implementation_management_address',host(t.report_address)),t.installed_serial,t.config#>'{bootstrap,access}',coalesce(t.config#>>'{bootstrap,host_key}',''),
 coalesce((t.config#>>'{alignment_plan,release_id}')::uuid,m.release_id), m.cmdb_revision_id,
 (coalesce(t.config#>>'{alignment_plan,parameter_revision_id}',t.config->>'parameter_revision_id'))::uuid,
 coalesce(nullif(coalesce(t.config#>'{alignment_plan,host_links}',t.config->'host_links'),'null'::jsonb),'[]'::jsonb),
 coalesce(nullif(coalesce(t.config#>'{alignment_plan,approved_settings}',t.config->'approved_settings'),'null'::jsonb),'[]'::jsonb),
 coalesce(nullif(coalesce(t.config#>'{alignment_plan,baseline}',t.config#>'{profile,baseline}'),'null'::jsonb),'{}'::jsonb),
 coalesce(CASE WHEN t.config ? 'alignment_plan' THEN t.config#>'{alignment_plan,runtime_requirements}' ELSE t.config->'runtime_requirements' END,
 -- Older installations kept only the merged baseline. Recover explicit goals solely from the receipt of their frozen parameter revision.
 (SELECT jsonb_object_agg(setting->>'name',setting->>'value' ORDER BY (setting ? 'device_role'),(setting ? 'asset_id'))
  FROM (SELECT response FROM kickoff.command_receipt WHERE tenant_id=m.tenant_id AND operation='publish_implementation_parameters'
        AND resource_id=coalesce(t.config#>>'{alignment_plan,parameter_revision_id}',t.config->>'parameter_revision_id')::uuid LIMIT 1) receipt
  CROSS JOIN LATERAL jsonb_array_elements(receipt.response->'host_settings') setting
  WHERE setting->>'kind'='runtime_version' AND (setting->>'asset_id' IS NULL OR setting->>'asset_id'=t.asset_id::text)
    AND (setting->>'device_role' IS NULL OR setting->>'device_role'=coalesce(v.attributes->>'device_role',v.attributes#>>'{reviewed_import,device_role}',v.attributes#>>'{reviewed_import,engineering,device.role}'))),'{}'::jsonb), coalesce(t.config#>>'{profile,architecture}',''),coalesce(t.config#>>'{profile,baseline,os}',''),nullif(t.config->>'model_revision_id','')::uuid,coalesce(v.asset_type,''),coalesce(v.attributes->>'device_role',v.attributes#>>'{reviewed_import,device_role}',v.attributes#>>'{reviewed_import,engineering,device.role}','')
, baseline.discovery->'discovered_volumes',coalesce(t.boot_mac,''),t.config->'boot_paths',first_boot.payload->'interfaces',CASE WHEN baseline.discovery#>>'{probe_issues,network.truncated}' IS NULL THEN baseline.discovery->'interfaces' END
 `+targetJoins+` LEFT JOIN LATERAL (SELECT x.discovery FROM provision.baseline_run x
   WHERE x.target_id=t.target_id AND x.collected_at>=t.installed_at AND x.discovery->>'serial_number'=t.installed_serial
   AND x.result->>'state' IN ('passed','mismatch','recorded') ORDER BY x.collected_at DESC,x.baseline_id DESC LIMIT 1) baseline ON true
 LEFT JOIN LATERAL (SELECT e.payload FROM provision.install_event e WHERE e.target_id=t.target_id AND e.attempt=t.attempt AND e.payload->>'stage'='installed' LIMIT 1) first_boot ON true
 LEFT JOIN cmdb.revision_member rm ON rm.tenant_id=m.tenant_id AND rm.revision_id=m.cmdb_revision_id AND rm.section='assets' AND rm.object_id=t.asset_id
 LEFT JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 WHERE `+scopedManifest+` AND b.batch_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]implementationTarget{}
	for rows.Next() {
		var t implementationTarget
		var assetType, role string
		var collected *[]h.ProvisionDiscoveredNIC
		if err := rows.Scan(&t.id, &t.asset, &t.label, &t.state, &t.host, &t.serial, &t.access, &t.hostKey, &t.release, &t.revision, &t.parameters, &t.links, &t.settings, &t.versions, &t.requirements, &t.architecture, &t.imageOS, &t.model, &assetType, &role, &t.volumes, &t.bootMAC, &t.bootPaths, &t.nics, &collected); err != nil {
			return nil, err
		}
		if collected != nil {
			filtered := slices.DeleteFunc(*collected, func(v h.ProvisionDiscoveredNIC) bool { return v.Kind != "ethernet" && v.Kind != "infiniband" })
			if len(filtered) > 0 || t.nics == nil {
				t.nics = &filtered
			}
		}
		t.role = role
		t.kind = "server"
		switch {
		case assetType == "compute_tray":
			t.kind = "computeTray"
		case assetType == "storage_appliance":
			t.kind = "storageAppliance"
		case assetType == "storage" || slices.Contains([]string{"storage", "storage_compute", "storage_server"}, role):
			t.kind = "storageServer"
		case assetType == "management_server" || role == "management" || role == "management_server":
			t.kind = "managementServer"
		case role == "gpu_compute":
			t.kind = "gpuServer"
		case role == "cpu_compute":
			t.kind = "cpuServer"
		}
		out[t.id] = t
	}
	return out, rows.Err()
}

func (s *Service) implementationWorkspace(w http.ResponseWriter, r *http.Request) error {
	permission := "provision.read"
	if r.Method == http.MethodPost {
		permission = "provision.plan.write"
	}
	p, err := s.scope(r, permission)
	if err != nil {
		return err
	}
	batch, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	_, err = scanBatch(s.IAM.Pool.QueryRow(r.Context(), `SELECT `+batchColumns+batchJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, batch))
	if err != nil {
		return visibleRowError(err)
	}
	if r.Method == http.MethodPost {
		var draft h.ProvisionImplementationDraft
		if err = iam.Decode(r, &draft); err != nil {
			return err
		}
		targets, err := s.implementationTargets(r, p, batch)
		if err != nil {
			return err
		}
		return s.saveWorkbenchPlan(w, r, p, batch, draft, targets)
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT p.plan_id,p.created_at,p.groups,p.status,p.ip_plan_revision_ids`+implementationPlanScope+` AND b.batch_id=$4 ORDER BY p.created_at DESC,p.plan_id DESC LIMIT 25`, p.TenantID, p.ProjectID, p.DeploymentID, batch)
	if err != nil {
		return err
	}
	plans, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.ProvisionImplementationPlan, error) {
		var v h.ProvisionImplementationPlan
		v.BatchId = &batch
		e := row.Scan(&v.PlanId, &v.CreatedAt, &v.Groups, &v.Status, &v.IpPlanRevisionIds)
		return v, e
	})
	if err != nil {
		return err
	}
	rows, err = s.IAM.Pool.Query(r.Context(), `SELECT x.run_id,x.flow_id,x.plan_id,x.created_at,
 ARRAY(SELECT (n->'input'->>'target_id')::uuid FROM jsonb_array_elements(x.nodes) n)`+strings.Replace(implementationPlanScope, " WHERE ", " JOIN provision.implementation_run x ON x.plan_id=p.plan_id WHERE ", 1)+` AND b.batch_id=$4 ORDER BY x.created_at DESC,x.run_id DESC LIMIT 50`, p.TenantID, p.ProjectID, p.DeploymentID, batch)
	if err != nil {
		return err
	}
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.ProvisionImplementationRun, error) {
		var v h.ProvisionImplementationRun
		v.BatchId = &batch
		e := row.Scan(&v.RunId, &v.FlowId, &v.PlanId, &v.CreatedAt, &v.TargetIds)
		return v, e
	})
	if err != nil {
		return err
	}
	targets, err := s.implementationTargets(r, p, batch)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, h.ProvisionImplementationWorkspace{Plans: append([]h.ProvisionImplementationPlan{}, plans...), Runs: append([]h.ProvisionImplementationRun{}, runs...), Targets: implementationInputs(targets)})
	return nil
}

func validateImplementation(groups []h.ProvisionImplementationGroup, targets map[uuid.UUID]implementationTarget) error {
	invalid := func(message string) error { return businessFailure(422, "INVALID_IMPLEMENTATION_PLAN", message) }
	if len(groups) == 0 || len(groups) > 100 {
		return invalid("至少设置一个实施组")
	}
	assigned := map[uuid.UUID]bool{}
	names := map[string]bool{}
	gateways := map[string]bool{}
	attachmentAddresses := map[string]bool{}
	for _, g := range groups {
		name := strings.TrimSpace(g.Name)
		if name == "" || len(name) > 120 || names[name] || len(g.TargetIds) == 0 {
			return invalid("每组需要唯一名称及至少一台设备")
		}
		names[name] = true
		if err := validateNICSelections(g, targets); err != nil {
			return err
		}
		members := map[uuid.UUID]bool{}
		packages := map[string]bool{}
		components := map[string]bool{}
		services := map[string]bool{}
		for _, id := range g.TargetIds {
			t, found := targets[id]
			if !found || assigned[id] || t.kind != string(g.Kind) || t.kind == "storageAppliance" {
				return invalid(name + " 含重复目标、类型不符或不支持主机脚本的设备")
			}
			assigned[id] = true
			members[id] = true
		}
		for _, pkg := range g.Packages {
			if packages[pkg.Name] || !alignmentPackage.MatchString(pkg.Name) || !alignmentVersion.MatchString(pkg.Version) {
				return invalid(name + " 的软件包需要唯一包名及精确版本")
			}
			if pkg.Component != nil {
				if _, supported := implementationPackageAliases[*pkg.Component]; !supported || components[*pkg.Component] {
					return invalid(name + " 的软件组件重复或不适用")
				}
				components[*pkg.Component] = true
			}
			packages[pkg.Name] = true
		}
		for _, unit := range g.Services {
			if services[unit.Name] || !unitName.MatchString(unit.Name) {
				return invalid(name + " 的服务需要唯一的 systemd .service 名称")
			}
			services[unit.Name] = true
		}
		for _, a := range g.Addresses {
			target := targets[a.TargetId]
			i := slices.IndexFunc(target.links, func(l h.ProvisionHostLink) bool { return implementationAttachment(target, l, a.ConnectionId) })
			ip, e := netip.ParsePrefix(a.Cidr)
			if !members[a.TargetId] || i < 0 || e != nil || ip.Addr().IsUnspecified() || ip.Addr().IsMulticast() {
				return invalid(name + " 的地址需使用组内主机及其已规划连接和有效 CIDR")
			}
			link := target.links[i]
			attachment := a.TargetId.String() + "/" + a.ConnectionId.String() + "/" + strconv.Itoa(ip.Addr().BitLen())
			if attachmentAddresses[attachment] {
				return invalid("同一端口每个地址族只可设置一个静态地址")
			}
			attachmentAddresses[attachment] = true
			if !hostAddressApplicable(link, implementationNetworkPurpose(link)) || link.BondId != nil && (a.ConnectionId != *link.BondId || !implementationBondReady(target, a.ConnectionId)) {
				return invalid("地址需要独立 Ethernet 接口或已发布接口配置的 Bond")
			}
			// CMDB IPAM checks exclusivity in the selected address domain. Fabric identity
			// cannot distinguish routed VRFs sharing the same Fabric.
			if (a.RouteTable == nil) != (a.RulePriority == nil) {
				return invalid("源策略路由需要同时填写路由表和优先级")
			}
			table := 0
			if a.RouteTable != nil {
				table = *a.RouteTable
				if table < 1 || (table >= 253 && table <= 255) || int64(table) > 4294967295 || *a.RulePriority < 1 || int64(*a.RulePriority) > 4294967295 {
					return invalid("源策略路由需要有效的路由表和优先级")
				}
			}
			if a.SourceCidr != nil {
				source, e := netip.ParsePrefix(*a.SourceCidr)
				if e != nil || table == 0 || source != source.Masked() || !source.Contains(ip.Addr()) {
					return invalid("源 CIDR 需为包含主机地址的网络前缀")
				}
			}
			if a.Gateway != nil {
				gateway, e := netip.ParseAddr(*a.Gateway)
				key := a.TargetId.String() + "/" + strconv.Itoa(ip.Addr().BitLen()) + "/" + strconv.Itoa(table)
				if e != nil || !ip.Contains(gateway) || gateway == ip.Addr() || (a.RouteTable != nil || implementationNetworkPurpose(link) == "inband") && gateways[key] {
					return invalid("每台设备的同地址族同路由表只能配置一个在子网内的默认网关")
				}
				if a.RouteTable != nil || implementationNetworkPurpose(link) == "inband" {
					gateways[key] = true
				}
			}
		}
	}
	return nil
}

func (s *Service) implementationPlan(r *http.Request, p *iam.Principal) (h.ProvisionImplementationPlan, uuid.UUID, error) {
	var plan h.ProvisionImplementationPlan
	var batch uuid.UUID
	id, err := iam.ID(r, "plan_id")
	if err != nil {
		return plan, batch, err
	}
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT p.plan_id,p.created_at,p.groups,p.status,p.ip_plan_revision_ids,b.batch_id`+implementationPlanScope+` AND p.plan_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&plan.PlanId, &plan.CreatedAt, &plan.Groups, &plan.Status, &plan.IpPlanRevisionIds, &batch)
	plan.BatchId = &batch
	return plan, batch, visibleRowError(err)
}

func (s *Service) implementationAssist(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	plan, batch, err := s.implementationPlan(r, p)
	if err != nil {
		return err
	}
	if s.Gateway == nil {
		return iam.Unavailable
	}
	targets, err := s.implementationTargets(r, p, batch)
	if err != nil {
		return err
	}
	nodes, err := s.effectiveImplementationNodes(r, plan, targets)
	if err != nil {
		return err
	}
	type groupReview struct {
		Name          string                             `json:"group"`
		Kind          string                             `json:"role"`
		Targets       int                                `json:"hosts"`
		Architectures map[string]int                     `json:"image_architectures"`
		Networks      map[string]int                     `json:"network_ports"`
		Packages      []h.ProvisionImplementationPackage `json:"approved_packages"`
		Stages        map[string]int                     `json:"compiled_actions"`
		Issues        map[string]int                     `json:"stage_issues"`
	}
	reviewed := make([]groupReview, 0, len(plan.Groups))
	byTarget := map[uuid.UUID]h.ProvisionImplementationNode{}
	for _, node := range nodes {
		byTarget[node.TargetId] = node
	}
	for _, g := range plan.Groups {
		group := groupReview{Name: g.Name, Kind: string(g.Kind), Targets: len(g.TargetIds), Packages: g.Packages, Architectures: map[string]int{}, Networks: map[string]int{}, Stages: map[string]int{}, Issues: map[string]int{}}
		for _, id := range g.TargetIds {
			t := targets[id]
			group.Architectures[t.architecture]++
			for _, l := range t.links {
				group.Networks[implementationNetworkPurpose(l)+"/"+value(l.Plane)+"/"+l.Technology]++
			}
			n := byTarget[id]
			for _, step := range n.Steps {
				group.Stages[value(step.Stage)+"/"+step.Kind]++
			}
			if n.StageIssues != nil {
				for stage, messages := range *n.StageIssues {
					for _, m := range messages {
						group.Issues[stage+": "+m]++
					}
				}
			}
		}
		reviewed = append(reviewed, group)
	}
	raw, _ := json.Marshal(reviewed)
	reply, err := s.Gateway.GenerateStructured(r.Context(), aigateway.Request{
		TenantID: *p.TenantID, ProjectID: *p.ProjectID, ActorID: p.UserID, OperationID: uuid.New(), Task: "provision.command_assistance", SchemaVersion: "v1", SkillVersion: "v2", PromptVersion: "v2", Context: raw,
		Prompt: "逐组审阅已批准的软件、装机镜像、Kickoff 网络和 OS/Network/Disk/Post 已编译动作。最多给四条有明确对象、影响和修改位置的建议，已满足且无缺项返回空数组。缺少现场证据不要推断。不得捏造软件版本或要求改变已发布的网络，不产生可执行命令。",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["suggestions"],"properties":{"suggestions":{"type":"array","items":{"type":"string"}}}}`)})
	if err != nil {
		return businessFailure(503, "PROVISION_AI_UNAVAILABLE", "AI 实施建议不可用")
	}
	var out h.ProvisionImplementationAdvice
	if err = json.Unmarshal(reply.JSON, &out); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
