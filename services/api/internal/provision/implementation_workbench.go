package provision

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	h "keel/services/api/internal/platform/httpapi"
)

//go:embed implementation_runner.py
var implementationEntry string

// 两个工作台共享已实现的 Linux 网口、Bond/VLAN 和 RDMA 适配。新工作台保留独立执行入口。
var implementationScript = strings.SplitN(baselineCollector, "\nif __name__ == ", 2)[0] + "\n" + implementationEntry

const implementationPlanScope = " FROM provision.implementation_plan p JOIN provision.install_batch b USING(batch_id) JOIN provision.install_manifest m USING(manifest_id) WHERE " + scopedManifest
const implementationSchema = "provision.implementation.v1"

var unitName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@:-]{0,126}\.service$`)
var implementationUser = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,127}$`)

type implementationTarget struct {
	id, asset          uuid.UUID
	label, state, kind string
	host, serial       *string
	links              []h.ProvisionHostLink
	settings           []h.ProvisionAlignmentSetting
	versions           map[string]string
	release, revision  uuid.UUID
	parameters         *uuid.UUID
}

func (s *Service) implementationTargets(r *http.Request, p *iam.Principal, batch uuid.UUID) (map[uuid.UUID]implementationTarget, error) {
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT t.target_id,t.asset_id,t.display_name,t.state,host(t.report_address),t.installed_serial,
 coalesce((t.config#>>'{alignment_plan,release_id}')::uuid,m.release_id), m.cmdb_revision_id,
 (coalesce(t.config#>>'{alignment_plan,parameter_revision_id}',t.config->>'parameter_revision_id'))::uuid,
 coalesce(nullif(coalesce(t.config#>'{alignment_plan,host_links}',t.config->'host_links'),'null'::jsonb),'[]'::jsonb),
 coalesce(nullif(coalesce(t.config#>'{alignment_plan,approved_settings}',t.config->'approved_settings'),'null'::jsonb),'[]'::jsonb),
 coalesce(nullif(coalesce(t.config#>'{alignment_plan,baseline}',t.config#>'{profile,baseline}'),'null'::jsonb),'{}'::jsonb),
 coalesce(v.asset_type,''),coalesce(v.attributes->>'device_role',v.attributes#>>'{reviewed_import,device_role}',v.attributes#>>'{reviewed_import,engineering,device.role}','')
 `+targetJoins+` LEFT JOIN cmdb.revision_member rm ON rm.tenant_id=m.tenant_id AND rm.revision_id=m.cmdb_revision_id AND rm.section='assets' AND rm.object_id=t.asset_id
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
		if err := rows.Scan(&t.id, &t.asset, &t.label, &t.state, &t.host, &t.serial, &t.release, &t.revision, &t.parameters, &t.links, &t.settings, &t.versions, &assetType, &role); err != nil {
			return nil, err
		}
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
		if err = validateImplementation(draft.Groups, targets); err != nil {
			return err
		}
		out := h.ProvisionImplementationPlan{PlanId: uuid.New(), Groups: draft.Groups}
		sources := map[uuid.UUID]implementationSource{}
		for _, group := range out.Groups {
			for _, id := range group.TargetIds {
				target := targets[id]
				sources[id] = implementationSource{target.release, target.revision, target.parameters}
			}
		}
		effective := implementationNodes(out, targets)
		err = s.IAM.Transaction(r, "provision.implementation.plan", batch.String(), func(tx pgx.Tx) error {
			return tx.QueryRow(r.Context(), `INSERT INTO provision.implementation_plan(plan_id,batch_id,groups,effective_nodes,source_revisions) VALUES($1,$2,$3,$4,$5) RETURNING created_at`, out.PlanId, batch, out.Groups, effective, sources).Scan(&out.CreatedAt)
		})
		if err != nil {
			return err
		}
		iam.JSON(w, 201, out)
		return nil
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT p.plan_id,p.created_at,p.groups`+implementationPlanScope+` AND b.batch_id=$4 ORDER BY p.created_at DESC,p.plan_id DESC LIMIT 25`, p.TenantID, p.ProjectID, p.DeploymentID, batch)
	if err != nil {
		return err
	}
	plans, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (h.ProvisionImplementationPlan, error) {
		var v h.ProvisionImplementationPlan
		e := row.Scan(&v.PlanId, &v.CreatedAt, &v.Groups)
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
	addresses := map[string]bool{}
	gateways := map[string]bool{}
	attachmentAddresses := map[string]bool{}
	for _, g := range groups {
		name := strings.TrimSpace(g.Name)
		if name == "" || len(name) > 120 || names[name] || len(g.TargetIds) == 0 {
			return invalid("每组需要唯一名称及至少一台设备")
		}
		names[name] = true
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
			if (link.FabricType != nil && *link.FabricType == "oob") || link.Technology == "infiniband" || link.BondId != nil && (a.ConnectionId != *link.BondId || !implementationBondReady(target, a.ConnectionId)) {
				return invalid("地址需要独立 Ethernet 接口或已发布接口配置的 Bond")
			}
			domain := ""
			if link.FabricId != nil {
				domain = link.FabricId.String()
			}
			key := domain + "/" + ip.Addr().String()
			if addresses[key] {
				return invalid(name + " 含重复地址 " + ip.Addr().String())
			}
			addresses[key] = true
			if (a.RouteTable == nil) != (a.RulePriority == nil) {
				return invalid("源策略路由需要同时填写路由表和优先级")
			}
			table := 0
			if a.RouteTable != nil {
				table = *a.RouteTable
				if a.Gateway == nil || table < 1 || (table >= 253 && table <= 255) || int64(table) > 4294967295 || *a.RulePriority < 1 || int64(*a.RulePriority) > 4294967295 {
					return invalid("源策略路由需要有效网关、路由表和优先级")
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
				if e != nil || !ip.Contains(gateway) || gateway == ip.Addr() || gateways[key] {
					return invalid("每台设备的同地址族同路由表只能配置一个在子网内的默认网关")
				}
				gateways[key] = true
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
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT p.plan_id,p.created_at,p.groups,b.batch_id`+implementationPlanScope+` AND p.plan_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&plan.PlanId, &plan.CreatedAt, &plan.Groups, &batch)
	return plan, batch, visibleRowError(err)
}

func implementationNodes(plan h.ProvisionImplementationPlan, targets map[uuid.UUID]implementationTarget) []h.ProvisionImplementationNode {
	nodes := []h.ProvisionImplementationNode{}
	for _, g := range plan.Groups {
		for _, id := range g.TargetIds {
			t := targets[id]
			g := g
			g.Packages = slices.DeleteFunc(slices.Clone(g.Packages), func(pkg h.ProvisionImplementationPackage) bool { return componentAlreadyReleased(t, pkg) })
			node := h.ProvisionImplementationNode{TargetId: id, AssetId: t.asset, Label: t.label, Steps: []h.ProvisionImplementationStep{}, Blocked: []string{}}
			if len(g.Packages) > 0 {
				args := []string{"apt-get", "-y", "--no-remove", "install"}
				readback := []string{"dpkg-query", "-W", "-f=${db:Status-Abbrev} ${Package}=${Version}\\n"}
				for _, pkg := range g.Packages {
					args = append(args, pkg.Name+"="+pkg.Version)
					readback = append(readback, pkg.Name)
				}
				node.Steps = append(node.Steps, h.ProvisionImplementationStep{Kind: "packages", Arguments: args, Readback: readback})
			}
			inherited, issues := inheritedImplementationSteps(t, g)
			for len(inherited) > 0 && (inherited[0].Kind == "driver_package" || inherited[0].Kind == "software_package") {
				node.Steps = append(node.Steps, inherited[0])
				inherited = inherited[1:]
			}
			for _, unit := range g.Services {
				action, boot := "stop", "disable"
				if unit.Active {
					action = "start"
				}
				if unit.Enabled {
					boot = "enable"
				}
				node.Steps = append(node.Steps, h.ProvisionImplementationStep{Kind: "service", Arguments: []string{unit.Name, action, boot}, Readback: []string{"systemctl", "show", unit.Name, "-p", "ActiveState", "-p", "UnitFileState"}})
			}
			node.Steps = append(node.Steps, inherited...)
			node.Blocked = append(node.Blocked, issues...)
			nodes = append(nodes, node)
		}
	}
	return nodes
}

func scriptDigest() string {
	digest := sha256.Sum256([]byte(implementationScript))
	return hex.EncodeToString(digest[:])
}

func (s *Service) implementationPreview(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	plan, batch, err := s.implementationPlan(r, p)
	if err != nil {
		return err
	}
	targets, err := s.implementationTargets(r, p, batch)
	if err != nil {
		return err
	}
	nodes, err := s.effectiveImplementationNodes(r, plan, targets)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(nodes)
	iam.JSON(w, 200, h.ProvisionImplementationPreview{PlanId: plan.PlanId, Nodes: nodes, Script: implementationScript, ScriptSha256: fingerprintJSON([]string{scriptDigest(), string(raw)})})
	return nil
}

func (s *Service) implementationAssist(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	plan, _, err := s.implementationPlan(r, p)
	if err != nil {
		return err
	}
	if s.Gateway == nil {
		return iam.Unavailable
	}
	raw, _ := json.Marshal(plan.Groups)
	reply, err := s.Gateway.GenerateStructured(r.Context(), aigateway.Request{
		TenantID: *p.TenantID, ProjectID: *p.ProjectID, ActorID: p.UserID, OperationID: uuid.New(), Task: "provision.command_assistance", SchemaVersion: "v1", SkillVersion: "v1", PromptVersion: "v1", Context: raw,
		Prompt: "Review the supplied server groups for package dependencies, service ordering, version and network omissions. Answer with brief Chinese engineering suggestions. Use only the supplied approval context. Do not output executable commands or invent versions.",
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

func (s *Service) implementationRun(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	plan, batch, err := s.implementationPlan(r, p)
	if err != nil {
		return err
	}
	var in h.ProvisionImplementationStart
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if !sortedIDs(in.TargetIds) || len(in.TargetIds) > 100 || !implementationUser.MatchString(in.Username) || in.CredentialRef == "" {
		return iam.Invalid
	}
	if s.Flows == nil {
		return iam.Unavailable
	}
	out := h.ProvisionImplementationRun{RunId: uuid.NewSHA1(plan.PlanId, []byte(p.UserID.String()+"/"+key)), PlanId: plan.PlanId, TargetIds: in.TargetIds}
	hash := fingerprintJSON(in)
	var savedHash, script string
	var nodes []f.ScriptBatchNode
	read := func() error {
		return s.IAM.Pool.QueryRow(r.Context(), `SELECT request_hash,created_at,flow_id,script,nodes FROM provision.implementation_run WHERE run_id=$1`, out.RunId).Scan(&savedHash, &out.CreatedAt, &out.FlowId, &script, &nodes)
	}
	err = read()
	if err == pgx.ErrNoRows {
		targets, e := s.implementationTargets(r, p, batch)
		if e != nil {
			return e
		}
		compiled, e := s.effectiveImplementationNodes(r, plan, targets)
		if e != nil {
			return e
		}
		raw, _ := json.Marshal(compiled)
		if in.ScriptSha256 != fingerprintJSON([]string{scriptDigest(), string(raw)}) {
			return businessFailure(409, "IMPLEMENTATION_PREVIEW_CHANGED", "命令预览已变化，请重新读取")
		}
		remaining := map[uuid.UUID]bool{}
		for _, id := range in.TargetIds {
			remaining[id] = true
		}
		for _, item := range compiled {
			if !remaining[item.TargetId] {
				continue
			}
			if len(item.Blocked) > 0 || len(item.Steps) == 0 {
				return businessFailure(422, "IMPLEMENTATION_TARGET_UNAVAILABLE", item.Label+" 尚无可执行命令")
			}
			t := targets[item.TargetId]
			data := map[string]any{"target_id": t.id, "serial": *t.serial, "steps": item.Steps}
			nodes = append(nodes, f.ScriptBatchNode{AssetId: t.asset, DisplayName: &t.label, Host: *t.host, Username: in.Username, Input: &data})
			delete(remaining, item.TargetId)
		}
		if len(remaining) > 0 {
			return iam.Invalid
		}
		err = s.IAM.Transaction(r, "provision.implementation.run", out.RunId.String(), func(tx pgx.Tx) error {
			var current uuid.UUID
			if e := tx.QueryRow(r.Context(), `SELECT plan_id FROM provision.implementation_plan WHERE batch_id=$1 ORDER BY created_at DESC,plan_id DESC LIMIT 1`, batch).Scan(&current); e != nil {
				return e
			}
			if current != plan.PlanId {
				return businessFailure(409, "IMPLEMENTATION_PLAN_SUPERSEDED", "请使用当前方案重新预览")
			}
			_, e := tx.Exec(r.Context(), `INSERT INTO provision.implementation_run(run_id,plan_id,request_hash,script,nodes) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, out.RunId, plan.PlanId, hash, implementationScript, nodes)
			return e
		})
		if err != nil {
			return err
		}
		err = read()
	}
	if err != nil {
		return err
	}
	if savedHash != hash {
		return iam.Conflict
	}
	if out.FlowId == nil {
		schema, ref := implementationSchema, out.RunId.String()
		result, e := s.Flows.SubmitScriptBatch(r.Context(), *p, "provision", "provision-implementation:"+ref, f.ScriptBatchSubmit{Name: "Provision implementation", BusinessRef: &ref, CredentialRef: in.CredentialRef, Targets: nodes, Script: f.ScriptBatchScript{Language: "python", Content: &script}, ResultSchemaVersion: &schema})
		if e != nil {
			return e
		}
		if _, e = s.IAM.Pool.Exec(r.Context(), `UPDATE provision.implementation_run SET flow_id=$2 WHERE run_id=$1`, out.RunId, result.BatchId); e != nil {
			return e
		}
		out.FlowId = &result.BatchId
	}
	iam.JSON(w, 202, out)
	return nil
}
