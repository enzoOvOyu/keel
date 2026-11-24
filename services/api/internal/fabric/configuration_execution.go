package fabric

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	fl "keel/services/api/internal/flowsclient"
)

func commandExecutionReceipt(node fl.WorkbenchBatchTarget) f.FabricCommandExecution {
	out := f.FabricCommandExecution{
		Status: f.FabricCommandExecutionStatus(node.Status), StartedAt: node.StartedAt, EndedAt: node.EndedAt,
		ExitCode: node.ExitCode, Error: node.Error,
	}
	if node.ScriptOutput == nil || node.ScriptOutput.SchemaVersion != configurationOutputVersion || node.ScriptOutput.Data["asset_id"] != node.TargetId {
		return out
	}
	data := node.ScriptOutput.Data
	var phase f.FabricCommandPhase
	if json.Unmarshal(jsonBytes(data["command_execution"]), &phase) == nil && phase.Status.Valid() {
		out.Status = f.FabricCommandExecutionStatus(phase.Status)
		out.FailedCommand, out.Error = phase.FailedCommand, phase.Error
		if phase.ExitCode != nil || (phase.Status == "success" && node.Status != "success") {
			out.ExitCode = phase.ExitCode
		}
		return out
	}
	// 旧脚本仅在全部下发命令完成后进入回采，回采失败仍保留命令阶段结论。
	if data["current_step"] == "readback" {
		out.Status, out.ExitCode, out.Error = "success", nil, nil
	}
	return out
}

func (s *Service) recordConfigurationExecution(ctx context.Context, change uuid.UUID, dispatch engineeringDispatch, nodes []fl.WorkbenchBatchTarget, ready bool, message string) error {
	byID := make(map[string]fl.WorkbenchBatchTarget, len(nodes))
	for _, node := range nodes {
		byID[node.TargetId] = node
	}
	receipts := map[uuid.UUID]f.FabricCommandExecution{}
	for _, target := range dispatch.request.Targets {
		if node, found := byID[target.AssetId.String()]; found && node.Status != "" && (!ready || node.Completed) {
			receipts[target.AssetId] = commandExecutionReceipt(node)
		} else if ready {
			receipt := f.FabricCommandExecution{Status: "unknown"}
			if message != "" {
				receipt.Status, receipt.Error = "failed", &message
			}
			receipts[target.AssetId] = receipt
		}
	}
	if len(receipts) == 0 {
		return nil
	}
	_, err := s.IAM.Pool.Exec(ctx, `WITH reported AS (
	 SELECT command.asset_id,item.value||jsonb_build_object('command_count',jsonb_array_length(command.commands)) receipt
	 FROM fabric.configuration_changeset c
	 JOIN fabric.configuration_command_target command ON command.changeset_id=c.changeset_id AND command.revision=c.submitted_command_revision
	 JOIN jsonb_each($2::jsonb) item ON command.asset_id=item.key::uuid
	 WHERE c.changeset_id=$1
	) UPDATE fabric.configuration_target t SET raw_result=coalesce(t.raw_result,'{}'::jsonb)||jsonb_strip_nulls(jsonb_build_object(
	 'command_execution_receipt',reported.receipt,'command_batch_ended_at',$3::timestamptz))
	FROM reported WHERE t.changeset_id=$1 AND t.asset_id=reported.asset_id
	 AND (t.raw_result->'command_execution_receipt' IS DISTINCT FROM reported.receipt
	      OR (t.raw_result->>'command_batch_ended_at')::timestamptz IS DISTINCT FROM $3::timestamptz)`, change, jsonBytes(receipts), dispatch.endedAt)
	return err
}

const commandExecutionEvidenceJSON = `jsonb_strip_nulls(jsonb_build_object(
	'command_execution_receipt',raw_result->'command_execution_receipt','command_batch_ended_at',raw_result->'command_batch_ended_at'))`

const commandExecutionSummarySQL = `CASE WHEN cardinality(c.submitted_asset_ids)>0 THEN (
	SELECT CASE WHEN count(receipt)=0 AND c.state<>'submitted' THEN NULL ELSE jsonb_strip_nulls(jsonb_build_object(
	 'submitted',cardinality(c.submitted_asset_ids),
	 'succeeded',count(*) FILTER(WHERE receipt->>'status'='success'),
	 'failed',count(*) FILTER(WHERE receipt->>'status' IN ('failed','cancelled')),
	 'running',count(*) FILTER(WHERE receipt->>'status'='running'),
	 'pending',count(*) FILTER(WHERE receipt->>'status'='pending' OR (receipt IS NULL AND c.state='submitted')),
	 'ended_at',CASE WHEN count(batch_end)=cardinality(c.submitted_asset_ids) THEN max(batch_end) END
	 )) END
	FROM (SELECT t.raw_result->'command_execution_receipt' receipt,(t.raw_result->>'command_batch_ended_at')::timestamptz batch_end
	      FROM fabric.configuration_target t WHERE t.changeset_id=c.changeset_id AND t.asset_id=ANY(c.submitted_asset_ids)) submitted
) END`
