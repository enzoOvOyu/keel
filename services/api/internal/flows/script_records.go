package flows

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

func nativeBatchInputs(execution wbObject) wbObject {
	inputs := wbMap(execution["inputs"])
	batch := wbJSONInput(inputs["batch"])
	if len(batch) == 0 {
		return nil
	}
	content, err := base64.StdEncoding.DecodeString(wbString(batch["script_base64"]))
	if err != nil {
		return nil
	}
	return wbObject{"script": string(content), "parameters": wbMap(batch["parameters"]), "arguments": wbArray(batch["arguments"])}
}

func wbJSONInput(value any) wbObject {
	if raw, ok := value.(string); ok {
		var decoded wbObject
		_ = json.Unmarshal([]byte(raw), &decoded)
		return decoded
	}
	return wbMap(value)
}

func nativeBatchTargets(execution wbObject) []any {
	value := wbMap(execution["inputs"])["targets"]
	if raw, ok := value.(string); ok {
		var decoded []any
		_ = json.Unmarshal([]byte(raw), &decoded)
		return decoded
	}
	return wbArray(value)
}

func (s *Service) scriptRecordScope(r *http.Request) (uuid.UUID, f.ScriptBatchSummary, error) {
	var summary f.ScriptBatchSummary
	p, err := s.scope(r, "autojobs.execution.read", false)
	if err != nil {
		return p, summary, err
	}
	id, err := iam.ID(r, "batch_id")
	if err != nil {
		return p, summary, err
	}
	summary, err = s.readScriptSummary(r.Context(), p, iam.Current(r).DeploymentID, id)
	return p, summary, err
}

func (s *Service) getScriptRecord(w http.ResponseWriter, r *http.Request) error {
	p, summary, err := s.scriptRecordScope(r)
	if err != nil {
		return err
	}
	unitID := r.URL.Query().Get("unit_id")
	var raw []byte
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT jsonb_build_object(
		'shared',CASE WHEN $3='' THEN metadata->'shared' END,
		'presentation',CASE WHEN $3='' THEN metadata->'presentation' END,
		'input',(SELECT entry FROM jsonb_array_elements(metadata->'targets') entry WHERE entry->>'asset_id'=$3 LIMIT 1))
		FROM flows.script_batch WHERE project_id=$1 AND batch_id=$2`, p, summary.BatchId, unitID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return iam.Missing
	}
	if err != nil {
		return err
	}
	var result wbObject
	if err = json.Unmarshal(raw, &result); err != nil {
		return err
	}
	for _, key := range []string{"shared", "presentation", "input"} {
		if result[key] == nil {
			delete(result, key)
		}
	}
	if unitID == "" && result["shared"] != nil {
		return wbTyped[f.ScriptBatchRecord](w, 200, result)
	}
	if summary.ExecutionId == nil {
		if unitID != "" && result["input"] == nil {
			return iam.Missing
		}
		return wbTyped[f.ScriptBatchRecord](w, 200, result)
	}
	execution, err := s.wbExecutionSnapshot(r, p, *summary.ExecutionId)
	if err != nil {
		return err
	}
	if unitID == "" {
		if shared := nativeBatchInputs(execution); shared != nil {
			result["shared"] = shared
		}
		return wbTyped[f.ScriptBatchRecord](w, 200, result)
	}
	for _, raw := range nativeBatchTargets(execution) {
		if wbString(wbMap(raw)["asset_id"]) == unitID {
			result["input"] = raw // The frozen native input also recovers pre-2.10 submissions.
			break
		}
	}
	if result["input"] == nil {
		return iam.Missing
	}
	child, err := s.scriptUnitExecution(r, p, *summary.ExecutionId, unitID)
	if err != nil {
		return err
	}
	children := []any{}
	if child != nil {
		full, err := s.batchChild(r, p, wbString(child["id"]), true)
		if err != nil {
			return err
		}
		children = append(children, full)
	}
	rows, _ := batchRows(execution, children, []any{result["input"]}, nil)
	if len(children) > 0 {
		for _, raw := range wbArray(wbMap(children[0])["taskRunList"]) {
			task := wbMap(raw)
			if task["taskId"] == "run_script" {
				wbMap(rows[0])["task_run_id"] = task["id"]
				break
			}
		}
	}
	result["unit"] = rows[0]
	return wbTyped[f.ScriptBatchRecord](w, 200, result)
}

func (s *Service) scriptUnitExecution(r *http.Request, p uuid.UUID, parent, unitID string) (wbObject, error) {
	children, err := s.wbLoopChildren(r, p, parent)
	if err != nil {
		return nil, err
	}
	return latestScriptUnits(children)[unitID], nil
}

func latestScriptUnits(children []any) map[string]wbObject {
	latest := make(map[string]wbObject, len(children))
	for _, raw := range children {
		child := wbMap(raw)
		id, _ := batchTarget(wbMap(child["loopRun"])["value"])
		selected := latest[id]
		if id != "" && (selected == nil || wbString(wbMap(child["state"])["startDate"]) >= wbString(wbMap(selected["state"])["startDate"])) {
			latest[id] = child
		}
	}
	return latest
}

func (s *Service) scriptDirectory(r *http.Request, p uuid.UUID, execution wbObject) (wbObject, error) {
	offset, limit, key, err := wbWindow(r, p)
	if err != nil {
		return nil, err
	}
	children, err := s.wbLoopChildren(r, p, wbString(execution["id"]))
	if err != nil {
		return nil, err
	}
	targets := nativeBatchTargets(execution)
	latest := latestScriptUnits(children)
	visible := make([]any, 0, len(latest))
	for _, target := range targets {
		id, _ := batchTarget(target)
		if child := latest[id]; child != nil {
			visible = append(visible, child)
		}
	}
	rows, unit := batchRows(execution, visible, targets, nil)
	for _, raw := range rows {
		row := wbMap(raw)
		if native := wbString(row["native_state"]); native != "" {
			row["status"], row["completed"] = batchStatus(native)
			row["started_at"], row["ended_at"] = nil, nil // Loop dates can be inherited; exact times are read on selection.
		}
	}
	counts := batchCounts(rows)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	status := r.URL.Query().Get("unit_status")
	if status != "" && counts[status] == nil || status == "total" || status == "completed" {
		return nil, iam.Invalid
	}
	filtered := make([]any, 0, len(rows))
	for _, raw := range rows {
		row := wbMap(raw)
		if (status == "" || row["status"] == status) &&
			(search == "" || strings.Contains(strings.ToLower(wbString(row["label"])), search) || strings.Contains(strings.ToLower(wbString(row["target_id"])), search)) {
			filtered = append(filtered, row)
		}
	}
	data := wbPage(wbSlice(filtered, offset, limit), len(filtered), offset, limit, key)
	data["counts"], data["unit"], data["execution_id"], data["observed_at"] = counts, unit, execution["id"], time.Now().UTC()
	return data, nil
}
