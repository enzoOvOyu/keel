package flows

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	f "keel/services/api/internal/flowsclient"
)

// A read projection of submitted scope and native Loop executions, never a second
// execution engine. Child states and TaskRun histories supply whole-batch counts;
// command output and files remain lazy, selected-device queries.
func (s *Service) wbBatch(w http.ResponseWriter, r *http.Request) error {
	p, execution, err := s.wbScopedExecution(r)
	if err != nil {
		return err
	}
	offset, limit, key, err := wbWindow(r, p)
	if err != nil {
		return err
	}
	id := wbString(execution["id"])
	children := []any{}
	for page := 1; ; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "size": {"200"}, "sort": {"id:asc"}, "filters[namespace][EQUALS]": {namespace(p)}, "filters[parentId][EQUALS]": {id}, "filters[kind][IN]": {"LOOP"}}
		data, e := s.wbGet(r.Context(), "/api/v1/main/executions/search?"+q.Encode())
		if e != nil {
			return e
		}
		rows := wbArray(data["results"])
		for _, raw := range rows {
			child := wbMap(raw)
			if child["namespace"] == namespace(p) && child["parentId"] == id {
				children = append(children, child)
			}
		}
		if page*200 >= wbInt(data["total"]) || len(rows) == 0 {
			break
		}
	}
	// Light Loop state dates inherit the batch creation date. Read native TaskRun
	// histories with bounded concurrency, reusing the existing 3-second snapshot
	// cache, so queued devices do not acquire invented script start times.
	full := make([]any, len(children))
	group, ctx := errgroup.WithContext(r.Context())
	group.SetLimit(4)
	for i, raw := range children {
		i, child := i, wbMap(raw)
		group.Go(func() error {
			value, err := s.wbExecutionSnapshot(r.WithContext(ctx), p, wbString(child["id"]))
			if err == nil {
				full[i] = value
			}
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}
	children = full
	summary := wbExecutionSummary(execution)
	if err = s.wbDispatchMetadata(r, p, []any{summary}); err != nil {
		return err
	}
	targets := []any{}
	results := wbObject{}
	// Domain results are used only with the existing permission, exact persisted
	// project/engine/flow/revision association and registered output-schema validation.
	if business := summary["keel_execution_id"]; business != nil && wbMap(summary["dispatch"])["scope_kind"] == "assets" {
		businessID, e := uuid.Parse(wbString(business))
		if e != nil {
			return e
		}
		saved, e := s.execution(r.Context(), p, businessID)
		if e != nil {
			return e
		}
		if saved.KestraExecutionId != nil && *saved.KestraExecutionId == id && saved.FlowId == wbString(execution["flowId"]) && saved.FlowRevision == wbInt(execution["flowRevision"]) {
			for _, asset := range saved.Request.TargetAssets {
				targets = append(targets, wbObject{"asset_id": asset.String()})
			}
			parameters := saved.Request.Parameters
			for _, raw := range wbArray(parameters["targets"]) {
				v := wbMap(raw)
				for _, target := range targets {
					t := wbMap(target)
					if wbString(t["asset_id"]) == wbString(v["asset_id"]) {
						t["host"] = v["host"]
					}
				}
			}
			values, e := s.wbGet(r.Context(), "/api/v1/main/outputs/executions/"+wbPath(id))
			if e != nil {
				return e
			}
			definition, e := s.definition(r.Context(), saved.TaskKey)
			if e != nil {
				return e
			}
			if validate(definition.OutputSchema, values) == nil {
				for _, raw := range wbArray(values["targets"]) {
					v := wbMap(raw)
					if asset := wbString(v["asset_id"]); asset != "" {
						results[asset] = v
					}
				}
			}
		}
	} else {
		// Manual script batches may explicitly supply inputs.targets; no parsing of scripts.
		targets = wbArray(wbMap(execution["inputs"])["targets"])
	}
	rows, unit := batchRows(execution, children, targets, results)
	// The local trial collector exits zero; its published script code is authoritative.
	localTrial := false
	for _, raw := range wbArray(execution["labels"]) {
		label := wbMap(raw)
		if label["key"] == "keel_script_trial" && label["value"] == "true" {
			localTrial = true
		}
	}
	if localTrial && unit == "task" {
		for _, raw := range rows {
			row := wbMap(raw)
			if row["completed"] != true {
				continue
			}
			output, e := s.wbGet(r.Context(), "/api/v1/main/outputs/tasks/"+wbPath(id)+"/"+wbPath(wbString(row["task_run_id"])))
			if e != nil {
				return e
			}
			if code, ok := wbMap(output["vars"])["keel_trial_exit_code"].(float64); ok {
				row["result"] = wbObject{"exit_code": code}
				if code != 0 {
					row["status"] = "failed"
				}
			}
		}
	}
	counts := wbObject{"total": len(rows), "completed": 0, "success": 0, "failed": 0, "running": 0, "pending": 0, "cancelled": 0, "unknown": 0, "warning": 0}
	for _, raw := range rows {
		v := wbMap(raw)
		state := wbString(v["status"])
		counts[state] = wbInt(counts[state]) + 1
		if v["completed"] == true {
			counts["completed"] = wbInt(counts["completed"]) + 1
		}
	}
	data := wbPage(wbSlice(rows, offset, limit), len(rows), offset, limit, key)
	data["counts"], data["unit"], data["execution_id"], data["observed_at"] = counts, unit, id, time.Now().UTC()
	return wbTyped[f.WorkbenchBatchPage](w, 200, data)
}
func batchTarget(value any) (string, string) {
	if text, ok := value.(string); ok {
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			value = parsed
		} else {
			return text, text
		}
	}
	v := wbMap(value)
	id := wbString(v["asset_id"])
	if id == "" {
		id = wbString(v["target_id"])
	}
	if id == "" {
		id = wbString(v["host"])
	}
	label := wbString(v["host"])
	if label == "" {
		label = id
	}
	return id, label
}
func batchStatus(native string) (string, bool) {
	switch native {
	case "SUCCESS":
		return "success", true
	case "FAILED":
		return "failed", true
	case "WARNING":
		return "warning", true
	case "KILLED", "CANCELLED", "SKIPPED":
		return "cancelled", true
	case "CREATED", "QUEUED", "SUBMITTED":
		return "pending", false
	case "RUNNING", "RETRYING", "RESTARTED", "PAUSED", "KILLING":
		return "running", false
	default:
		return "unknown", false
	}
}
func batchRows(execution wbObject, children, targets []any, results wbObject) ([]any, string) {
	rows := []any{}
	byTarget := map[string]wbObject{}
	unit := "iteration"
	makeRow := func(id, label string) wbObject {
		return wbObject{"target_id": id, "label": label, "execution_id": nil, "task_run_id": nil, "native_state": nil, "status": "pending", "completed": false, "started_at": nil, "ended_at": nil, "error": nil, "result": nil}
	}
	for _, target := range targets {
		id, label := batchTarget(target)
		if id == "" {
			continue
		}
		if _, ok := byTarget[id]; ok {
			continue
		}
		v := makeRow(id, label)
		rows = append(rows, v)
		byTarget[id] = v
		unit = "device"
	}
	for _, raw := range children {
		child := wbMap(raw)
		key, label := batchTarget(wbMap(child["loopRun"])["value"])
		if key == "" {
			key, label = wbString(child["id"]), wbString(child["id"])
		}
		v := byTarget[key]
		if v == nil {
			v = makeRow(key, label)
			rows = append(rows, v)
			byTarget[key] = v
		} else if v["execution_id"] != nil {
			// Repeated iterations of the same device are distinct execution units; never
			// silently overwrite a previous attempt or count it as a different device.
			v = makeRow(key+":"+wbString(child["id"]), label)
			rows = append(rows, v)
			unit = "iteration"
		}
		state := wbMap(child["state"])
		v["execution_id"], v["native_state"], v["started_at"], v["ended_at"] = child["id"], state["current"], state["startDate"], state["endDate"]
		v["status"], v["completed"] = batchStatus(wbString(state["current"]))
		var started, ended string
		for _, rawTask := range wbArray(child["taskRunList"]) {
			taskState := wbMap(wbMap(rawTask)["state"])
			for _, rawHistory := range wbArray(taskState["histories"]) {
				history := wbMap(rawHistory)
				if history["state"] == "RUNNING" {
					at := wbString(history["date"])
					if started == "" || at < started {
						started = at
					}
				}
			}
			if at := wbString(taskState["endDate"]); at > ended {
				ended = at
			}
		}
		v["started_at"] = nil
		if started != "" {
			v["started_at"] = started
		} else if v["completed"] != true {
			v["status"] = "pending"
		}
		if v["completed"] == true && ended != "" {
			v["ended_at"] = ended
		}
	}
	for _, raw := range rows {
		v := wbMap(raw)
		result := wbMap(results[wbString(v["target_id"])])
		if len(result) > 0 {
			v["result"] = result
			v["error"] = result["error"]
			switch wbString(result["status"]) {
			case "failed", "success":
				v["status"] = result["status"]
				v["completed"] = true
			}
		}
		if v["execution_id"] == nil {
			if _, done := batchStatus(wbString(wbMap(execution["state"])["current"])); done {
				v["status"], v["completed"] = "unknown", false
			}
		}
	}
	if len(rows) == 0 {
		unit = "task"
		for _, raw := range wbArray(execution["taskRunList"]) {
			t := wbMap(raw)
			state := wbMap(t["state"])
			v := makeRow(wbString(t["id"]), wbString(t["taskId"]))
			v["execution_id"], v["task_run_id"], v["native_state"], v["started_at"], v["ended_at"] = execution["id"], t["id"], state["current"], state["startDate"], state["endDate"]
			v["status"], v["completed"] = batchStatus(wbString(state["current"]))
			v["started_at"] = nil
			for _, rawHistory := range wbArray(state["histories"]) {
				history := wbMap(rawHistory)
				if history["state"] == "RUNNING" {
					v["started_at"] = history["date"]
					break
				}
			}
			rows = append(rows, v)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return wbString(wbMap(rows[i])["target_id"]) < wbString(wbMap(rows[j])["target_id"])
	})
	return rows, unit
}
