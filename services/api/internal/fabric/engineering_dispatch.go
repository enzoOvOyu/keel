package fabric

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	fl "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

const engineeringPageSize = 200

type engineeringDispatch struct {
	id, actor uuid.UUID
	flow      *uuid.UUID
	request   fl.ScriptBatchSubmit
	endedAt   *time.Time
}

// Choose chunks before queuing
// so recovery always uses the same targets, payload and idempotency key.
func sealEngineeringDispatches(request fl.ScriptBatchSubmit) ([]fl.ScriptBatchSubmit, error) {
	template := request
	template.Targets = nil
	base, err := json.Marshal(template)
	if err != nil {
		return nil, err
	}
	nodes := slices.Clone(request.Targets)
	slices.SortFunc(nodes, func(a, b fl.ScriptBatchNode) int { return strings.Compare(a.AssetId.String(), b.AssetId.String()) })
	var batches []fl.ScriptBatchSubmit
	size := len(base)
	for _, node := range nodes {
		raw, err := json.Marshal(node)
		if err != nil {
			return nil, err
		}
		if node.Input != nil && len(jsonBytes(node.Input)) > 32768 {
			return nil, taskError("SCRIPT_TARGET_INPUT_TOO_LARGE", "设备 "+node.AssetId.String()+" 的执行参数超过 32 KiB")
		}
		if len(template.Targets) == engineeringPageSize || size+len(raw)+1 > 1<<20 {
			if len(template.Targets) == 0 {
				return nil, iam.Invalid
			}
			batches = append(batches, template)
			template.Targets = nil
			size = len(base)
		}
		template.Targets = append(template.Targets, node)
		size += len(raw) + 1
	}
	if len(template.Targets) > 0 {
		batches = append(batches, template)
	}
	return batches, nil
}

func storeEngineeringDispatch(ctx context.Context, tx pgx.Tx, actor uuid.UUID, change uuid.UUID, request fl.ScriptBatchSubmit) (uuid.UUID, error) {
	id := uuid.New()
	_, err := tx.Exec(ctx, `INSERT INTO fabric.engineering_dispatch(dispatch_id,changeset_id,actor_id,payload)VALUES($1,$2,$3,$4)`,
		id, change, actor, jsonBytes(request))
	return id, err
}

// A transient error leaves the original request in the queue. A terminal receipt
// or rejection is projected per node without sending any command a second time.
func (s *Service) engineeringResults(ctx context.Context, p iam.Principal, d *engineeringDispatch) (nodes []fl.WorkbenchBatchTarget, ready bool, message string, err error) {
	p.UserID = d.actor
	if s.Engineering == nil {
		return nil, false, "", iam.Unavailable
	}
	if d.flow == nil {
		receipt, e := s.Engineering.SubmitScriptBatch(ctx, p, "fabric", "fabric-engineering:"+d.id.String(), d.request)
		if e != nil {
			var failure *iam.Failure
			if errors.As(e, &failure) && failure.Status >= 400 && failure.Status < 500 {
				return nil, true, failure.Message, nil
			}
			return nil, false, "", e
		}
		assets := make([]uuid.UUID, 0, len(d.request.Targets))
		for _, node := range d.request.Targets {
			assets = append(assets, node.AssetId)
		}
		if _, e = s.IAM.Pool.Exec(ctx, `WITH linked AS(UPDATE fabric.engineering_dispatch SET flows_batch_id=$2 WHERE dispatch_id=$1 AND flows_batch_id IS NULL RETURNING changeset_id,dispatch_id)
			UPDATE fabric.configuration_target t SET flows_batch_id=$2 FROM linked WHERE linked.changeset_id=t.changeset_id AND t.asset_id=ANY($3)
			AND NOT EXISTS(SELECT 1 FROM fabric.configuration_dry_run r WHERE r.engineering_dispatch_id=linked.dispatch_id)`, d.id, receipt.BatchId, assets); e != nil {
			return nil, false, "", e
		}
		d.flow = &receipt.BatchId
	}
	detail, e := s.Engineering.ReadScriptBatch(ctx, p, *d.flow, "", engineeringPageSize)
	if e != nil {
		return nil, false, "", e
	}
	if detail.Summary.DispatchState == "failed" {
		return nil, true, configurationString(detail.Summary.Message), nil
	}
	if detail.Execution == nil || detail.Progress == nil {
		return nil, false, "", nil
	}
	switch detail.Execution.NativeState {
	case "SUCCESS", "FAILED", "WARNING", "KILLED", "CANCELLED", "SKIPPED":
		if detail.Progress.HasMore {
			return nil, false, "", fmt.Errorf("engineering batch %s exceeds its sealed node range", d.id)
		}
		if detail.Progress.Counts.Completed < len(d.request.Targets) && detail.Execution.EndedAt != nil && time.Since(*detail.Execution.EndedAt) < 5*time.Second {
			return detail.Progress.Items, false, "", nil
		}
		d.endedAt = detail.Execution.EndedAt
		return detail.Progress.Items, true, "", nil
	}
	return detail.Progress.Items, false, "", nil
}

func nodeResultMessage(node fl.WorkbenchBatchTarget, batchMessage string) string {
	if node.Error != nil && *node.Error != "" {
		return *node.Error
	}
	if batchMessage != "" {
		return batchMessage
	}
	if node.Status != "" && node.Status != "success" {
		return "Flows: " + string(node.Status)
	}
	return "Flows did not return a result for this device"
}
