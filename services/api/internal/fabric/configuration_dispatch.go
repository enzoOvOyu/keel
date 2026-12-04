package fabric

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/fabric/deviceprogram"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

const configurationOutputVersion = "fabric.configuration.output.v1"

// 配置工件固定设备的适配器；历史目标沿用原 ChangeSet 的固定 Profile。
const configurationTargetProfileJoin = ` JOIN fabric.config_profile_revision p
 ON p.profile_id=coalesce(t.profile_id,c.profile_id) AND p.revision=coalesce(t.profile_revision,c.profile_revision)
 AND p.tenant_id=c.tenant_id AND p.project_id=c.project_id `

type configurationBinding struct {
	planningRevision uuid.UUID
	profileID        uuid.UUID
	revision         int
	adapter, train   string
}

func (s *Service) configurationBindings(ctx context.Context, actor iam.Principal, change uuid.UUID, assets []uuid.UUID) (map[uuid.UUID]configurationBinding, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT t.asset_id,p.profile_id,p.revision,p.adapter,p.nos_version_prefix,i.cmdb_revision_id
 FROM fabric.configuration_target t JOIN fabric.configuration_changeset c ON c.changeset_id=t.changeset_id
 JOIN fabric.input_snapshot i ON i.workspace_id=c.workspace_id AND i.revision=c.workspace_revision`+configurationTargetProfileJoin+`
 WHERE c.changeset_id=$1 AND c.tenant_id=$2 AND c.project_id=$3 AND c.deployment_id IS NOT DISTINCT FROM $4::uuid
 AND ($5::uuid[] IS NULL OR t.asset_id=ANY($5))`, change, actor.TenantID, actor.ProjectID, actor.DeploymentID, assets)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]configurationBinding{}
	for rows.Next() {
		var id uuid.UUID
		var binding configurationBinding
		if err = rows.Scan(&id, &binding.profileID, &binding.revision, &binding.adapter, &binding.train, &binding.planningRevision); err != nil {
			return nil, err
		}
		out[id] = binding
	}
	return out, rows.Err()
}

func (s *Service) configurationEngineeringRequests(ctx context.Context, p iam.Principal, change f.FabricChangeSet, commandRevision int, selected []uuid.UUID, credentialRef *string, readOnly bool) ([]fl.ScriptBatchSubmit, error) {
	if s.Engineering == nil {
		return nil, iam.Unavailable
	}
	if credentialRef == nil {
		credentialRef = change.CredentialReference
	}
	credential, err := s.Engineering.ResolveScriptCredential(ctx, p, configurationString(credentialRef))
	if err != nil {
		return nil, err
	}
	bindings, err := s.configurationBindings(ctx, p, change.ChangesetId, selected)
	if err != nil {
		return nil, err
	}
	var ibAssets []uuid.UUID
	for asset, binding := range bindings {
		if binding.adapter == mlnxAdapter {
			ibAssets = append(ibAssets, asset)
		}
	}
	var ibPorts map[uuid.UUID]map[uuid.UUID]ibPortExpectation
	if len(ibAssets) > 0 {
		ibPorts, err = s.plannedIBPorts(ctx, p, change.ChangesetId, ibAssets)
		if err != nil {
			return nil, err
		}
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT t.asset_id,left(t.display_name,256),t.host,t.port,t.username,CASE WHEN $4 THEN '[]'::jsonb ELSE m.commands END,t.configuration,t.port_names,t.expected_serial,t.expected_management_mac
		FROM fabric.configuration_target t
		LEFT JOIN fabric.configuration_command_target m ON m.changeset_id=t.changeset_id AND m.asset_id=t.asset_id AND m.revision=$2
		WHERE t.changeset_id=$1 AND ($3::uuid[] IS NULL OR t.asset_id=ANY($3)) AND t.host<>'' AND t.username<>''
		AND CASE WHEN $4 THEN t.status<>'unsupported' AND t.configuration<>'{}'::jsonb
			ELSE t.eligible AND jsonb_array_length(m.commands)>0 END ORDER BY t.asset_id`, change.ChangesetId, commandRevision, selected, readOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	version := configurationOutputVersion
	ref := "fabric:configuration:" + change.ChangesetId.String()
	name := "Fabric · 配置命令下发"
	if readOnly {
		ref = "fabric:readback:" + change.ChangesetId.String()
		name = "Fabric · 只读配置回采"
	}
	nodes := [2][]fl.ScriptBatchNode{}
	count := 0
	for rows.Next() {
		var node fl.ScriptBatchNode
		var port int
		var commands, configuration, portNames json.RawMessage
		var serial, mac *string
		if err = rows.Scan(&node.AssetId, &node.DisplayName, &node.Host, &port, &node.Username, &commands, &configuration, &portNames, &serial, &mac); err != nil {
			return nil, err
		}
		binding, ok := bindings[node.AssetId]
		if !ok {
			return nil, iam.Denied
		}
		node.Port = &port
		payload := map[string]any{
			"asset_id": node.AssetId, "commands": commands, "expected_configuration": configuration,
			"port_names": portNames, "adapter": binding.adapter, "nos_version_prefix": binding.train,
		}
		if ports := ibPorts[node.AssetId]; len(ports) > 0 {
			payload["ib_port_expectations"] = ports
		}
		if serial != nil {
			payload["expected_serial"] = *serial
		}
		if mac != nil {
			payload["expected_management_mac"] = *mac
		}
		payload, err = packConfigurationInput(payload)
		if err != nil {
			return nil, err
		}
		node.Input = &payload
		group := 0
		if nativeCLI(binding.adapter) {
			group = 1
		}
		nodes[group] = append(nodes[group], node)
		count++
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if selected != nil && count != len(selected) {
		return nil, taskError("COMMAND_TARGET_NOT_READY", "所选目标仍有设备身份、适配或连接缺项，请先核查对应设备")
	}
	var batches []fl.ScriptBatchSubmit
	for group, targets := range nodes {
		if len(targets) == 0 {
			continue
		}
		businessRef := ref
		var program string
		if group == 1 {
			businessRef = "fabric:cli:" + businessRef
			program = deviceprogram.NativeCommands(readOnly)
		} else {
			program, err = deviceprogram.ReviewedCommands(readOnly)
			if err != nil {
				return nil, err
			}
		}
		sealed, err := sealEngineeringDispatches(fl.ScriptBatchSubmit{
			Name: name, BusinessRef: &businessRef, CredentialRef: credential,
			Script: fl.ScriptBatchScript{Language: "python", Content: &program}, ResultSchemaVersion: &version, Targets: targets,
		})
		if err != nil {
			return nil, err
		}
		batches = append(batches, sealed...)
	}
	return batches, nil
}

type ibPortExpectation struct {
	Rail string `json:"rail,omitempty"`
	Rate int64  `json:"line_rate_bps"`
}

func (s *Service) plannedIBPorts(ctx context.Context, p iam.Principal, change uuid.UUID, selected []uuid.UUID) (map[uuid.UUID]map[uuid.UUID]ibPortExpectation, error) {
	var revision, release uuid.UUID
	var ip *uuid.UUID
	var targets []uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT i.cmdb_revision_id,i.kickoff_release_id,i.ip_plan_revision_id,
        ARRAY(SELECT t.asset_id FROM fabric.configuration_target t WHERE t.changeset_id=c.changeset_id AND ($4::uuid[] IS NULL OR t.asset_id=ANY($4)))
        FROM fabric.configuration_changeset c JOIN fabric.input_snapshot i ON i.workspace_id=c.workspace_id AND i.revision=c.workspace_revision
        WHERE c.changeset_id=$1 AND c.tenant_id=$2 AND c.project_id=$3`, change, p.TenantID, p.ProjectID, selected).Scan(&revision, &release, &ip, &targets)
	if err != nil || len(targets) == 0 {
		return nil, err
	}
	reader, ok := s.CMDB.(fabricPlanningReader)
	if !ok {
		return nil, taskError("FABRIC_INPUT_UNAVAILABLE", "无法读取固定版本的 IB 端接")
	}
	facts, err := reader.ReadFabricPlanningFacts(ctx, p, *p.ProjectID, p.DeploymentID, revision, release, ip, targets, false)
	if err != nil {
		return nil, err
	}
	result := map[uuid.UUID]map[uuid.UUID]ibPortExpectation{}
	for _, id := range targets {
		result[id] = map[uuid.UUID]ibPortExpectation{}
	}
	for _, wire := range facts.Links {
		if wire.Technology != "infiniband" || wire.PlanningLineRateBPS <= 0 {
			continue
		}
		for _, end := range []cmdb.FabricPlanningEndpoint{wire.A, wire.B} {
			if ports := result[end.AssetID]; ports != nil {
				ports[end.PortID] = ibPortExpectation{Rail: wire.PlanningRail, Rate: wire.PlanningLineRateBPS}
			}
		}
	}
	return result, nil
}

// 相同设备的端口配置同时包含命令和逐端口预期。压缩固定载荷可完整派发高密度交换机，
// 并复用 Flows 的通用单目标与批次大小约束。
func packConfigurationInput(payload map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) <= 32768 {
		return payload, err
	}
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err = writer.Write(raw); err != nil {
		return nil, err
	}
	if err = writer.Close(); err != nil {
		return nil, err
	}
	return map[string]any{"fabric_input_gzip": base64.StdEncoding.EncodeToString(buffer.Bytes())}, nil
}

func (s *Service) configurationDispatches(ctx context.Context, change uuid.UUID) ([]engineeringDispatch, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT dispatch_id,actor_id,flows_batch_id,payload FROM fabric.engineering_dispatch d
		WHERE changeset_id=$1 AND NOT EXISTS(SELECT 1 FROM fabric.configuration_dry_run r WHERE r.engineering_dispatch_id=d.dispatch_id)
		ORDER BY dispatch_id`, change)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []engineeringDispatch
	for rows.Next() {
		var d engineeringDispatch
		if err = rows.Scan(&d.id, &d.actor, &d.flow, &d.request); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func configurationDispatchResults(dispatch engineeringDispatch, nodes []fl.WorkbenchBatchTarget, message string) (map[uuid.UUID]f.FabricConfiguredTarget, map[uuid.UUID]string) {
	assets := make([]uuid.UUID, 0, len(dispatch.request.Targets))
	for _, target := range dispatch.request.Targets {
		assets = append(assets, target.AssetId)
	}
	data := []map[string]any{}
	byAsset := map[uuid.UUID]fl.WorkbenchBatchTarget{}
	for _, node := range nodes {
		id, err := uuid.Parse(node.TargetId)
		if err != nil {
			continue
		}
		byAsset[id] = node
		if node.ScriptOutput == nil || node.ScriptOutput.SchemaVersion != configurationOutputVersion || node.ScriptOutput.Data["asset_id"] != node.TargetId {
			continue
		}
		result := node.ScriptOutput.Data
		if node.Status == "success" || result["status"] == "failed" || result["status"] == "unsupported" {
			data = append(data, result)
		}
	}
	output := map[string]any{"schema_version": configurationOutputVersion, "targets": data}
	results, issues := decodeDeviceResults[f.FabricConfiguredTarget](&output, configurationOutputVersion, "result", assets)
	for id := range issues {
		if node := byAsset[id]; node.ScriptOutput == nil || node.Status != "success" {
			issues[id] = nodeResultMessage(node, message)
		}
	}
	return results, issues
}
