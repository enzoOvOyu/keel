package fabric

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

type preparationCoverage interface {
	FabricPreparationCoverage(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) (map[uuid.UUID]cmdb.FabricPreparationCoverage, error)
}

func networkDevice(kind string) bool {
	return kind == "switch" || kind == "router" || kind == "network_device" || kind == "firewall" || kind == "load_balancer"
}
func nonempty(v *string) bool { return v != nil && strings.TrimSpace(*v) != "" }
func textPointer(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}

// Explicit reviewed source fields are inherited, never guessed from a hostname/model.
func inheritedPreparation(a cm.CmdbAsset) f.FabricDevicePreparation {
	v := f.FabricDevicePreparation{AssetId: a.CiId, InheritedRole: a.DeviceRole, Issues: []f.FabricPreparationIssue{}}
	if v.InheritedRole == nil && a.SourceDetails != nil {
		v.InheritedRole = a.SourceDetails.DeviceRole
	}
	if a.SourceDetails != nil && a.SourceDetails.Engineering != nil {
		fields := *a.SourceDetails.Engineering
		first := func(keys ...string) *string {
			for _, k := range keys {
				if strings.TrimSpace(fields[k]) != "" {
					return textPointer(strings.TrimSpace(fields[k]))
				}
			}
			return nil
		}
		v.ManagementHost = connectionAddress(first("management_ip", "management_address", "management_host"))
		v.SshUsername = first("ssh_username")
		v.InheritedPlane = first("network_plane", "plane")
	}
	return v
}
func preparationIssues(a cm.CmdbAsset, v f.FabricDevicePreparation, w f.FabricWorkspace) []f.FabricPreparationIssue {
	out := []f.FabricPreparationIssue{}
	add := func(field, stage, message, action string) {
		out = append(out, f.FabricPreparationIssue{Field: f.FabricPreparationIssueField(field), Stage: f.FabricPreparationIssueStage(stage), Message: message, Action: action})
	}
	if !nonempty(v.ManagementHost) {
		add("management_host", "discovery", "缺少设备连接地址", "补充管理 IP 或可解析主机名；该值是连接参数，不代替 IPAM 分配")
	}
	if !nonempty(v.SshUsername) {
		add("ssh_username", "discovery", "缺少设备登录用户名", "填写用于本次 SSH 接入的用户名；密钥沿已有 Flows Secret 引用")
	}
	if a.ModelRevisionId == nil {
		add("model_revision_id", "configuration", "尚未关联型号配置", "在 CMDB 关联正确型号后采用新输入版本；不阻断首次只读发现")
	}
	if !nonempty(v.InheritedRole) {
		add("device_role", "configuration", "前置规划未登记设备角色", "核查开局规划并补齐角色；不要凭设备名称猜测")
	}
	if v.PortCount == 0 {
		add("ports", "configuration", "当前规划版本没有登记端口", "核查前置端口数据，或在只读发现后使用实际端口；不阻断发现")
	}
	if v.ConnectionCount == 0 {
		add("connections", "configuration", "当前规划版本没有登记端接关系", "核查开局端接资料；物理端接不能由 LLDP 或型号模板替代")
	}
	return out
}
func (s *Service) devicePreparation(ctx context.Context, p iam.Principal, w f.FabricWorkspace, assets []cm.CmdbAsset) ([]f.FabricDevicePreparation, error) {
	out := []f.FabricDevicePreparation{}
	ids := []uuid.UUID{}
	for _, a := range assets {
		ids = append(ids, a.CiId)
	}
	if len(ids) == 0 {
		return out, nil
	}
	coverage := map[uuid.UUID]cmdb.FabricPreparationCoverage{}
	if facts, ok := s.CMDB.(preparationCoverage); ok {
		var e error
		coverage, e = facts.FabricPreparationCoverage(ctx, p, w.CmdbRevisionId, ids)
		if e != nil {
			return nil, e
		}
	} else {
		return nil, iam.Unavailable
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON(asset_id) asset_id,revision,management_host,ssh_username,ssh_port,workspace_revision,addressing FROM fabric.device_preparation WHERE workspace_id=$1 AND workspace_revision<=$2 AND asset_id=ANY($3) ORDER BY asset_id,workspace_revision DESC`, w.WorkspaceId, w.Revision, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	edits := map[uuid.UUID]f.FabricDevicePreparation{}
	for rows.Next() {
		var v f.FabricDevicePreparation
		var inputRevision int64
		var raw []byte
		if e = rows.Scan(&v.AssetId, &v.Revision, &v.ManagementHost, &v.SshUsername, &v.SshPort, &inputRevision, &raw); e != nil {
			return nil, e
		}
		if inputRevision != w.Revision {
			v.Revision = 0
		}
		v.Addressing = decodeAddressing(raw)
		if v.Addressing != nil {
			if e = normalizeAddressing(*v.Addressing); e != nil {
				return nil, e
			}
		}
		edits[v.AssetId] = v
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}

	// Reuse successful connection parameters from existing execution records; they are not IPAM facts.
	knownRows, e := s.IAM.Pool.Query(ctx, `WITH known AS(
 SELECT x.asset_id,x.host,x.username,x.port,j.updated_at at FROM fabric.implementation_task j CROSS JOIN LATERAL jsonb_to_recordset(j.parameters->'targets')x(asset_id uuid,host text,username text,port integer)
 WHERE j.workspace_id=$1 AND j.state<>'preview' AND x.asset_id=ANY($2) AND EXISTS(SELECT 1 FROM fabric.task_target t WHERE t.task_id=j.task_id AND t.asset_id=x.asset_id AND t.status='collected')
 UNION ALL
 SELECT t.asset_id,t.host,t.username,t.port,j.created_at FROM fabric.configuration_target t JOIN fabric.configuration_changeset j USING(changeset_id) WHERE j.workspace_id=$1 AND t.asset_id=ANY($2) AND t.status='applied'
 UNION ALL SELECT t.asset_id,host(t.actual_management_address),CASE WHEN t.managed_at IS NOT NULL THEN t.management_access->>'username' END,CASE WHEN t.managed_at IS NOT NULL THEN (t.management_access->>'port')::integer END,(t.callback_payload->>'observed_at')::timestamptz FROM fabric.ztp_target t JOIN fabric.ztp_batch j USING(batch_id) WHERE j.workspace_id=$1 AND t.asset_id=ANY($2) AND t.status='reconciled' AND t.actual_management_address IS NOT NULL)
 SELECT DISTINCT ON(asset_id)asset_id,host,username,port FROM known ORDER BY asset_id,at DESC`, w.WorkspaceId, ids)
	if e != nil {
		return nil, e
	}
	defer knownRows.Close()
	known := map[uuid.UUID]f.FabricDevicePreparation{}
	for knownRows.Next() {
		var v f.FabricDevicePreparation
		if e = knownRows.Scan(&v.AssetId, &v.ManagementHost, &v.SshUsername, &v.SshPort); e != nil {
			return nil, e
		}
		known[v.AssetId] = v
	}
	if e = knownRows.Err(); e != nil {
		return nil, e
	}
	for _, a := range assets {
		v := inheritedPreparation(a)
		source := sourceAddressing(a)
		v.InheritedAddressing = &source
		v.Addressing = &source
		if old, ok := known[a.CiId]; ok {
			if old.ManagementHost != nil {
				v.ManagementHost = old.ManagementHost
			}
			if v.SshUsername == nil {
				v.SshUsername = old.SshUsername
			}
			v.SshPort = old.SshPort
		}
		v.PortCount = coverage[a.CiId].PortCount
		v.ConnectionCount = coverage[a.CiId].ConnectionCount
		if edit, ok := edits[a.CiId]; ok {
			v.Revision = edit.Revision
			if edit.Addressing != nil && (edit.Revision > 0 || len(source) == 0) {
				v.Addressing = edit.Addressing
			}
			if edit.ManagementHost != nil && (edit.Revision > 0 || v.ManagementHost == nil) {
				v.ManagementHost = edit.ManagementHost
			}
			if edit.SshUsername != nil && (edit.Revision > 0 || v.SshUsername == nil) {
				v.SshUsername = edit.SshUsername
			}
			if edit.SshPort != nil {
				v.SshPort = edit.SshPort
			}
		}
		v.Issues = preparationIssues(a, v, w)
		out = append(out, v)
	}
	return out, nil
}
func (s *Service) preparationAssets(ctx context.Context, p iam.Principal, w f.FabricWorkspace, selection []uuid.UUID) ([]cm.CmdbAsset, error) {
	facts, ok := s.CMDB.(devicePageReader)
	if !ok {
		return nil, iam.Unavailable
	}
	out := []cm.CmdbAsset{}
	// Filter device kinds at the CMDB owner before fetching facts; do not load project servers to discard them later.
	if len(selection) == 0 {
		cursor := ""
		for {
			page, e := facts.ReadFabricDevicePage(ctx, p, w.ProjectId, w.DeploymentId, w.CmdbRevisionId, w.KickoffReleaseId, w.IpPlanRevisionId, nil, "", cursor, 200)
			if e != nil {
				return nil, e
			}
			out = append(out, page.Items...)
			if !page.HasMore || page.NextCursor == nil {
				break
			}
			cursor = *page.NextCursor
		}
		return out, nil
	}
	for start := 0; start < len(selection); start += 200 {
		end := start + 200
		if end > len(selection) {
			end = len(selection)
		}
		page, e := facts.ReadFabricDevicePage(ctx, p, w.ProjectId, w.DeploymentId, w.CmdbRevisionId, w.KickoffReleaseId, w.IpPlanRevisionId, selection[start:end], "", "", 200)
		if e != nil {
			return nil, e
		}
		out = append(out, page.Items...)
	}
	return out, nil
}
func (s *Service) updatePreparation(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.blueprint.write", true); e != nil {
		return e
	}
	var in f.FabricPreparationUpdate
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if len(in.Items) == 0 || len(in.Items) > 200 {
		return iam.Invalid
	}
	workspace, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		return e
	}
	if workspace.Revision != in.WorkspaceRevision {
		return iam.Conflict
	}
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, v := range in.Items {
		if seen[v.AssetId] || v.ExpectedRevision < 0 || v.SshPort != nil && (*v.SshPort < 1 || *v.SshPort > 65535) {
			return iam.Invalid
		}
		if v.Addressing != nil {
			if e := normalizeAddressing(*v.Addressing); e != nil {
				return e
			}
		}
		seen[v.AssetId] = true
		ids = append(ids, v.AssetId)
		if v.ManagementHost != nil && (len(*v.ManagementHost) > 253 || strings.ContainsAny(*v.ManagementHost, "\r\n\t /")) {
			return taskError("INVALID_MANAGEMENT_HOST", "连接地址只能是管理 IP 或主机名，不包含协议、路径或空格")
		}
		if v.SshUsername != nil && (len(*v.SshUsername) > 128 || strings.ContainsAny(*v.SshUsername, "\r\n\t ")) {
			return taskError("INVALID_SSH_USERNAME", "SSH 用户名不能包含空格或换行")
		}
	}
	assets, e := s.CMDB.FabricDevices(r.Context(), *iam.Current(r), workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, ids)
	if e != nil {
		return e
	}
	if len(assets) != len(ids) {
		return iam.Denied
	}
	for _, a := range assets {
		if !networkDevice(a.AssetType) {
			return iam.Invalid
		}
	}
	e = s.IAM.Transaction(r, "fabric.device.prepare", workspace.WorkspaceId.String(), func(tx pgx.Tx) error {
		var rev int64
		if e := tx.QueryRow(r.Context(), `SELECT revision FROM fabric.workspace WHERE workspace_id=$1 FOR UPDATE`, workspace.WorkspaceId).Scan(&rev); e != nil {
			return e
		}
		if rev != in.WorkspaceRevision {
			return iam.Conflict
		}
		// 单一项目/VRF内核查目标冲突；新批次覆盖自身旧值，不把不同VRF误判为重复地址。
		currentIDs, e := s.CMDB.FabricDeviceIDs(r.Context(), *iam.Current(r), workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
		if e != nil {
			return e
		}
		all := map[uuid.UUID][]f.FabricInterfaceAddressTarget{}
		rows, e := tx.Query(r.Context(), `SELECT DISTINCT ON(asset_id) asset_id,addressing FROM fabric.device_preparation WHERE workspace_id=$1 AND workspace_revision<=$2 AND addressing IS NOT NULL AND asset_id=ANY($3) ORDER BY asset_id,workspace_revision DESC`, workspace.WorkspaceId, workspace.Revision, currentIDs)
		if e != nil {
			return e
		}
		for rows.Next() {
			var id uuid.UUID
			var raw []byte
			if e = rows.Scan(&id, &raw); e != nil {
				rows.Close()
				return e
			}
			if v := decodeAddressing(raw); v != nil {
				all[id] = *v
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, v := range in.Items {
			if v.Addressing != nil {
				all[v.AssetId] = *v.Addressing
			}
		}
		if e = validateAddressConflicts(all); e != nil {
			return e
		}
		// CAS on each row protects prior edits in a previously exported workbook. No partial batch is committed.
		batch := &pgx.Batch{}
		for _, v := range in.Items {
			batch.Queue(`INSERT INTO fabric.device_preparation AS old(workspace_id,workspace_revision,asset_id,management_host,ssh_username,ssh_port,updated_by,addressing)
    SELECT $1,$2,$3,nullif($4,''),nullif($5,''),$6,$7,$9::jsonb WHERE $8::bigint=0 OR EXISTS(SELECT 1 FROM fabric.device_preparation WHERE workspace_id=$1 AND workspace_revision=$2 AND asset_id=$3)
    ON CONFLICT(workspace_id,workspace_revision,asset_id) DO UPDATE SET management_host=CASE WHEN $4::text IS NULL THEN old.management_host ELSE nullif($4,'') END,ssh_username=CASE WHEN $5::text IS NULL THEN old.ssh_username ELSE nullif($5,'') END,ssh_port=coalesce($6,old.ssh_port),addressing=coalesce($9::jsonb,old.addressing),revision=old.revision+1,updated_by=$7,updated_at=now() WHERE old.revision=$8 RETURNING revision`, workspace.WorkspaceId, workspace.Revision, v.AssetId, v.ManagementHost, v.SshUsername, v.SshPort, iam.Current(r).UserID, v.ExpectedRevision, addressJSON(v.Addressing))
		}
		results := tx.SendBatch(r.Context(), batch)
		defer results.Close()
		for range in.Items {
			var revision int64
			e := results.QueryRow().Scan(&revision)
			if e == pgx.ErrNoRows {
				return &iam.Failure{Status: 409, Code: "PREPARATION_REVISION_CHANGED", Message: "设备参数已更新，请刷新或重新导出后合并修改"}
			}
			if e != nil {
				return e
			}
		}
		if e := results.Close(); e != nil {
			return e
		}

		return nil
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, f.FabricPreparationUpdateResult{Updated: len(in.Items), WorkspaceRevision: workspace.Revision})
	return nil
}
func typedAssets(items []f.CmdbAsset) ([]cm.CmdbAsset, error) {
	var out []cm.CmdbAsset
	e := json.Unmarshal(jsonBytes(items), &out)
	return out, e
}
