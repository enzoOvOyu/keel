package flows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/singleflight"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

func wbExecutionSummary(v wbObject) wbObject {
	state := wbMap(v["state"])
	duration := any(nil)
	if start, e := time.Parse(time.RFC3339Nano, wbString(state["startDate"])); e == nil {
		if end, e := time.Parse(time.RFC3339Nano, wbString(state["endDate"])); e == nil {
			duration = end.Sub(start).Milliseconds()
		}
	}
	labels := wbArray(v["labels"])
	var business any
	origin := "manual"
	if v["trigger"] != nil {
		origin = "trigger"
	}
	for _, l := range labels {
		label := wbMap(l)
		if label["key"] == "keel_execution_id" {
			if id, e := uuid.Parse(wbString(label["value"])); e == nil {
				business = id
				origin = "auto_job"
			}
		}
	}
	current := wbString(state["current"])
	active := current == "CREATED" || current == "RESTARTED" || current == "QUEUED" || current == "RUNNING" || current == "RETRYING" || current == "PAUSED" || current == "KILLING"
	caps := []any{wbCapability("kill", active), wbCapability("pause", current == "RUNNING"), wbCapability("resume", current == "PAUSED"), wbCapability("restart", current == "FAILED" || current == "KILLED"), wbCapability("replay", !active)}
	return wbObject{"execution_id": v["id"], "namespace": v["namespace"], "flow_id": v["flowId"], "flow_revision": v["flowRevision"], "native_state": current, "started_at": state["startDate"], "ended_at": state["endDate"], "duration_ms": duration, "labels": labels, "capabilities": caps, "keel_execution_id": business, "origin": origin, "parent_execution_id": v["parentId"], "parent_task_run_id": wbMap(v["loopRun"])["taskRunId"], "iteration_value": wbMap(v["loopRun"])["value"], "iteration_index": wbMap(v["loopRun"])["index"], "etag": hash(v), "observed_at": time.Now().UTC()}
}
func stateMap(v string) string { return state(v) }
func (s *Service) wbScopedExecution(r *http.Request) (uuid.UUID, wbObject, error) {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return p, nil, e
	}
	v, e := s.wbExecutionSnapshot(r, p, r.PathValue("execution_id"))
	if e != nil {
		return p, nil, e
	}
	if v["namespace"] != namespace(p) {
		return p, nil, iam.Missing
	}
	return p, v, nil
}
func (s *Service) wbExecutions(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	if e = validateExecutionTimes(r); e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	q := url.Values{"page": {strconv.Itoa(offset/limit + 1)}, "size": {strconv.Itoa(limit)}, "sort": {"state.startDate:desc"}, "filters[namespace][EQUALS]": {namespace(p)}}
	if parent := r.URL.Query().Get("parent_execution_id"); parent != "" {
		authorized, err := s.wbExecutionSnapshot(r, p, parent)
		if err != nil {
			return err
		}
		if authorized["namespace"] != namespace(p) {
			return iam.Missing
		}
		q.Set("filters[parentId][EQUALS]", parent)
		// 当前 Kestra 默认只查 NORMAL；循环迭代是原生 LOOP 执行，必须显式纳入。
		q.Set("filters[kind][IN]", "NORMAL,LOOP")
	}
	for in, out := range map[string]string{"flow_id": "flowId", "native_state": "state", "q": "q"} {
		if v := r.URL.Query().Get(in); v != "" {
			q.Set("filters["+out+"][EQUALS]", v)
		}
	}
	// Kestra 2.0.7 rewrites both START_DATE operands to the same lower
	// bound. Use its native startDate/endDate interval with START_DATE as
	// the explicit search column, so the upper bound still means started_before.
	q.Set("dateFilter", "START_DATE")
	if value := r.URL.Query().Get("started_after"); value != "" {
		q.Set("filters[startDate][GREATER_THAN_OR_EQUAL_TO]", value)
	}
	if value := r.URL.Query().Get("started_before"); value != "" {
		q.Set("filters[endDate][LESS_THAN_OR_EQUAL_TO]", value)
	}
	v, e := s.wbGet(r.Context(), "/api/v1/main/executions/search?"+q.Encode())
	if e != nil {
		return e
	}
	items := []any{}
	for _, value := range wbArray(v["results"]) {
		item := wbMap(value)
		if item["namespace"] == namespace(p) {
			items = append(items, wbExecutionSummary(item))
		}
	}
	if e = s.wbDispatchMetadata(r, p, items); e != nil {
		return e
	}
	return wbTyped[f.WorkbenchExecutionPage](w, 200, wbPage(items, wbInt(v["total"]), offset, limit, key))
}
func (s *Service) wbExecution(w http.ResponseWriter, r *http.Request) error {
	p, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	inputs := wbObject{}
	for key, value := range wbMap(v["inputs"]) {
		inputs[key] = value
	}
	definition, err := s.wbGet(r.Context(), "/api/v1/main/executions/"+wbPath(wbString(v["id"]))+"/flow")
	if err != nil {
		return err
	}
	for _, raw := range wbArray(definition["inputs"]) {
		input := wbMap(raw)
		if input["type"] == "SECRET" {
			if _, ok := inputs[wbString(input["id"])]; ok {
				inputs[wbString(input["id"])] = "[REDACTED]"
			}
		}
	}
	summary := wbExecutionSummary(v)
	if e = s.wbDispatchMetadata(r, p, []any{summary}); e != nil {
		return e
	}
	histories := []any{}
	for _, raw := range wbArray(wbMap(v["state"])["histories"]) {
		h := wbMap(raw)
		histories = append(histories, wbObject{"state": h["state"], "at": h["date"]})
	}
	return wbTyped[f.WorkbenchExecutionDetail](w, 200, wbObject{"histories": histories, "summary": summary, "inputs": inputs, "parent_execution_id": v["parentId"], "original_execution_id": v["originalId"], "task_run_count": len(wbArray(v["taskRunList"]))})
}
func (s *Service) wbExecutionSource(w http.ResponseWriter, r *http.Request) error {
	p, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	// Kestra 的 execution/flow 只返回结构；原文必须按执行记录的固定 Revision 读取。
	source, e := s.wbFlowRaw(r, p, wbString(v["flowId"]), strconv.Itoa(wbInt(v["flowRevision"])))
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchSourceDocument](w, 200, wbVersion(source))
}
func (s *Service) wbTaskRuns(w http.ResponseWriter, r *http.Request) error {
	p, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	items := []any{}
	for _, raw := range wbArray(v["taskRunList"]) {
		item := wbMap(raw)
		current := wbMap(item["state"])
		if q := r.URL.Query().Get("task_id"); q != "" && q != wbString(item["taskId"]) {
			continue
		}
		if q := r.URL.Query().Get("native_state"); q != "" && q != wbString(current["current"]) {
			continue
		}
		if q := r.URL.Query().Get("parent_task_run_id"); q != "" && q != wbString(item["parentTaskRunId"]) {
			continue
		}
		histories := []any{}
		for _, history := range wbArray(current["histories"]) {
			h := wbMap(history)
			histories = append(histories, wbObject{"state": h["state"], "at": h["date"]})
		}
		attempts := []any{}
		for i, attempt := range wbArray(item["attempts"]) {
			a := wbMap(wbMap(attempt)["state"])
			attempts = append(attempts, wbObject{"attempt": i, "native_state": a["current"], "started_at": a["startDate"], "ended_at": a["endDate"]})
		}
		items = append(items, wbObject{"task_run_id": item["id"], "task_id": item["taskId"], "parent_task_run_id": item["parentTaskRunId"], "value": item["value"], "iteration": item["iteration"], "native_state": current["current"], "attempts": attempts, "histories": histories})
	}
	return wbTyped[f.WorkbenchTaskRunPage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbExecutionGraph(w http.ResponseWriter, r *http.Request) error {
	_, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	graph, e := s.wbGet(r.Context(), "/api/v1/main/executions/"+wbPath(wbString(v["id"]))+"/graph")
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchGraph](w, 200, wbGraphProjection(graph, "", v["flowRevision"]))
}
func (s *Service) wbLogs(w http.ResponseWriter, r *http.Request) error {
	p, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	q, e := wbLogFilters(r, v)
	if e != nil {
		return e
	}
	q.Set("page", strconv.Itoa(offset/limit+1))
	q.Set("size", strconv.Itoa(limit))
	q.Set("sort", "timestamp:asc")
	logs, e := s.wbGet(r.Context(), "/api/v1/main/logs/search?"+q.Encode())
	if e != nil {
		return e
	}
	items := []any{}
	for _, raw := range wbArray(logs["results"]) {
		v := wbMap(raw)
		items = append(items, wbLogEntry(v))
	}
	return wbTyped[f.WorkbenchLogPage](w, 200, wbPage(items, wbInt(logs["total"]), offset, limit, key))
}
func (s *Service) wbLogDownload(w http.ResponseWriter, r *http.Request) error {
	_, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	q, e := wbLogFilters(r, v)
	if e != nil {
		return e
	}
	b, e := s.wbDo(r.Context(), "GET", "/api/v1/main/logs/"+wbPath(wbString(v["id"]))+"/download?"+q.Encode(), "", nil)
	if e != nil {
		return e
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="execution.log"`)
	_, e = w.Write(b)
	return e
}
func (s *Service) wbOutputs(w http.ResponseWriter, r *http.Request) error {
	p, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	id := wbString(v["id"])
	endpoint := "/api/v1/main/outputs/executions/" + wbPath(id)
	task := r.URL.Query().Get("task_run_id")
	if task != "" {
		exists := false
		for _, run := range wbArray(v["taskRunList"]) {
			if wbMap(run)["id"] == task {
				exists = true
			}
		}
		if !exists {
			return iam.Missing
		}
		endpoint = "/api/v1/main/outputs/tasks/" + wbPath(id) + "/" + wbPath(task)
	}
	values, e := s.wbGet(r.Context(), endpoint)
	if e != nil {
		return e
	}
	if prefix := r.URL.Query().Get("path"); prefix != "" {
		for _, part := range strings.Split(prefix, ".") {
			values = wbMap(values[part])
		}
	}
	items := []any{}
	for name, value := range values {
		typ := "null"
		switch value.(type) {
		case string:
			typ = "string"
		case bool:
			typ = "boolean"
		case float64:
			typ = "number"
		case []any:
			typ = "array"
		case map[string]any:
			typ = "object"
		}
		ref := any(nil)
		if uri, ok := value.(string); ok && strings.HasPrefix(uri, "kestra:///") {
			ref = wbRef(p, "execution", id, uri)
		}
		items = append(items, wbObject{"path": name, "value": value, "value_type": typ, "truncated": false, "task_run_id": task, "file_ref": ref})
	}
	sortWBItems(items, "path")
	return wbTyped[f.WorkbenchOutputPage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbFiles(w http.ResponseWriter, r *http.Request) error {
	p, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	items := []any{}
	seen := map[string]bool{}
	var visit func(any, string)
	visit = func(value any, logicalName string) {
		switch x := value.(type) {
		case string:
			if strings.HasPrefix(x, "kestra:///") && !seen[x] {
				seen[x] = true
				name := logicalName
				if name == "" {
					name = path.Base(x)
				}
				items = append(items, wbObject{"file_ref": wbRef(p, "execution", wbString(v["id"]), x), "name": name, "size_bytes": nil, "media_type": nil})
			}
		case map[string]any:
			for key, value := range x {
				visit(value, key)
			}
		case []any:
			for _, v := range x {
				visit(v, "")
			}
		}
	}
	values := wbMap(v["outputs"])
	if task := r.URL.Query().Get("task_run_id"); task != "" {
		found := false
		for _, run := range wbArray(v["taskRunList"]) {
			if wbMap(run)["id"] == task {
				found = true
			}
		}
		if !found {
			return iam.Missing
		}
		values, e = s.wbGet(r.Context(), "/api/v1/main/outputs/tasks/"+wbPath(wbString(v["id"]))+"/"+wbPath(task))
		if e != nil {
			return e
		}
	} else {
		values, e = s.wbGet(r.Context(), "/api/v1/main/outputs/executions/"+wbPath(wbString(v["id"])))
		if e != nil {
			return e
		}
	}
	visit(values, "")
	sortWBItems(items, "name")
	return wbTyped[f.WorkbenchFilePage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbFile(w http.ResponseWriter, r *http.Request) error {
	p, v, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	parts, e := wbParseRef(p, "execution", r.URL.Query().Get("file_ref"))
	if e != nil {
		return e
	}
	if len(parts) != 2 || parts[0] != wbString(v["id"]) {
		return iam.Denied
	}
	resp, e := s.Adapter.open(r.Context(), http.MethodGet, "/api/v1/main/executions/"+wbPath(parts[0])+"/file?path="+url.QueryEscape(parts[1]), "", nil)
	if e != nil {
		return dependency(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		runtimeErr := &RuntimeError{StatusCode: resp.StatusCode, Message: safeProblem(body)}
		if resp.StatusCode < 500 {
			return &iam.Failure{Status: resp.StatusCode, Code: "KESTRA_REQUEST_FAILED", Message: runtimeErr.Error()}
		}
		return dependency(runtimeErr)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="output-file"`)
	_, e = io.Copy(w, resp.Body)
	return e
}
func (s *Service) wbReserve(r *http.Request, p uuid.UUID, key, fingerprint, flow string, revision int) (uuid.UUID, bool, error) {
	return s.wbReserveWith(r, p, key, fingerprint, flow, revision, nil)
}
func (s *Service) wbReserveWith(r *http.Request, p uuid.UUID, key, fingerprint, flow string, revision int, record func(pgx.Tx, uuid.UUID) error) (uuid.UUID, bool, error) {
	var id uuid.UUID
	created := false
	if key == "" || len(key) > 128 {
		return id, false, iam.Invalid
	}
	e := s.IAM.Transaction(r, "flows.dispatch", flow, func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.String()+"/wb/"+key); e != nil {
			return e
		}
		var old string
		e := tx.QueryRow(r.Context(), `SELECT request_id,request_hash FROM flows.workbench_command WHERE project_id=$1 AND idempotency_key=$2`, p, key).Scan(&id, &old)
		if e == nil {
			if old != fingerprint {
				return iam.Conflict
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id = uuid.New()
		_, e = tx.Exec(r.Context(), `INSERT INTO flows.workbench_command(request_id,project_id,initiated_by,idempotency_key,request_hash,flow_id,flow_revision,dispatch_state) VALUES($1,$2,$3,$4,$5,$6,$7,'accepted')`, id, p, iam.Current(r).UserID, key, fingerprint, flow, revision)
		created = e == nil
		if e == nil && record != nil {
			e = record(tx, id)
		}
		iam.Audit(r, nil, wbObject{"request_id": id, "flow_id": flow, "flow_revision": revision})
		return e
	})
	return id, created, e
}
func (s *Service) wbReadReceipt(ctx context.Context, p, id uuid.UUID) (wbObject, error) {
	var receipt wbObject
	var b []byte
	e := s.IAM.Pool.QueryRow(ctx, `SELECT jsonb_build_object('request_id',request_id,'dispatch_state',dispatch_state,'execution_id',kestra_execution_id,'message',error) FROM flows.workbench_command WHERE project_id=$1 AND request_id=$2`, p, id).Scan(&b)
	if e == pgx.ErrNoRows {
		return nil, iam.Missing
	}
	if e != nil {
		return nil, e
	}
	e = json.Unmarshal(b, &receipt)
	return receipt, e
}
func (s *Service) wbLaunch(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "autojobs.execution.launch", true)
	if e != nil {
		return e
	}
	var in f.WorkbenchExecutionLaunch
	if iam.Decode(r, &in) != nil || in.FlowId == "" || in.FlowRevision < 1 {
		return iam.Invalid
	}
	if previous, found, e := s.wbPreviousReceipt(r.Context(), p, r.Header.Get("Idempotency-Key"), hash(in)); e != nil {
		return e
	} else if found {
		return wbTyped[f.WorkbenchLaunchReceipt](w, 202, previous)
	}
	if in.ScheduleAt != nil {
		return &iam.Failure{Status: 422, Code: "USE_FLOW_TRIGGER", Message: "Use a Flow schedule trigger; immediate execution only"}
	}
	flow, e := s.wbFlowRaw(r, p, in.FlowId, strconv.Itoa(in.FlowRevision))
	if e != nil {
		return e
	}
	inputs := map[string]string{}
	for key, value := range in.Inputs {
		if text, ok := value.(string); ok {
			inputs[key] = text
		} else {
			b, _ := json.Marshal(value)
			inputs[key] = string(b)
		}
	}
	files := map[string][]byte{}
	if in.InputFiles != nil {
		for _, file := range *in.InputFiles {
			parts, e := wbParseRef(p, "namespace", file.FileRef)
			if e != nil {
				return e
			}
			if len(parts) != 2 {
				return iam.Invalid
			}
			b, e := s.wbDo(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files?path="+url.QueryEscape(parts[0])+"&revision="+parts[1], "", nil)
			if e != nil {
				return e
			}
			files[file.InputId] = b
		}
	}
	for _, raw := range wbArray(flow["labels"]) {
		label := wbMap(raw)
		key := wbString(label["key"])
		if !strings.HasPrefix(key, "keel.script.") {
			continue
		}
		input := strings.TrimPrefix(key, "keel.script.")
		if files[input] != nil {
			continue
		}
		parts, err := wbParseRef(p, "namespace", wbString(label["value"]))
		if err != nil || len(parts) != 2 {
			return iam.Invalid
		}
		data, err := s.wbDo(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files?path="+url.QueryEscape(parts[0])+"&revision="+parts[1], "", nil)
		if err != nil {
			return err
		}
		files[input] = data
	}
	id, created, e := s.wbReserve(r, p, r.Header.Get("Idempotency-Key"), hash(in), in.FlowId, in.FlowRevision)
	if e != nil {
		return e
	}
	if created {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
		defer cancel()
		labels := []string{"keel_request_id:" + id.String()}
		if in.Labels != nil {
			for _, l := range *in.Labels {
				if strings.HasPrefix(l.Key, "keel_") || strings.HasPrefix(l.Key, "system.") {
					return iam.Invalid
				}
				labels = append(labels, l.Key+":"+l.Value)
			}
		}
		_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET dispatch_state='unknown' WHERE request_id=$1`, id)
		if e != nil {
			return e
		}
		ex, launchErr := s.Adapter.LaunchFlow(ctx, namespace(p), in.FlowId, in.FlowRevision, labels, inputs, files)
		if launchErr != nil {
			status := "unknown"
			var native *RuntimeError
			if errors.As(launchErr, &native) && native.StatusCode >= 400 && native.StatusCode < 500 {
				status = "failed"
			}
			_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET error=$2,dispatch_state=$3 WHERE request_id=$1`, id, launchErr.Error(), status)
		} else {
			_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET dispatch_state='dispatched',kestra_execution_id=$2 WHERE request_id=$1`, id, ex.ID)
		}
		if e != nil {
			return e
		}
	}
	receipt, e := s.wbReadReceipt(r.Context(), p, id)
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchLaunchReceipt](w, 202, receipt)
}
func (s *Service) wbReceipt(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	id, e := uuid.Parse(r.PathValue("request_id"))
	if e != nil {
		return iam.Invalid
	}
	v, e := s.wbReadReceipt(r.Context(), p, id)
	if e != nil {
		return e
	}
	if v["dispatch_state"] == "unknown" {
		var flow string
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT flow_id FROM flows.workbench_command WHERE project_id=$1 AND request_id=$2`, p, id).Scan(&flow); e != nil {
			return e
		}
		q := url.Values{"size": {"2"}, "filters[namespace][EQUALS]": {namespace(p)}, "filters[flowId][EQUALS]": {flow}, "filters[labels][EQUALS][keel_request_id]": {id.String()}}
		found, e := s.wbGet(r.Context(), "/api/v1/main/executions/search?"+q.Encode())
		if e != nil {
			return e
		}
		if a := wbArray(found["results"]); len(a) == 1 {
			ex := wbMap(a[0])
			if ex["namespace"] == namespace(p) && ex["flowId"] == flow {
				_, e = s.IAM.Pool.Exec(r.Context(), `UPDATE flows.workbench_command SET dispatch_state='dispatched',kestra_execution_id=$2,error=NULL WHERE request_id=$1 AND project_id=$3`, id, wbString(ex["id"]), p)
				if e != nil {
					return e
				}
				v["dispatch_state"] = "dispatched"
				v["execution_id"] = ex["id"]
				v["message"] = nil
			}
		}
	}
	return wbTyped[f.WorkbenchLaunchReceipt](w, 200, v)
}
func (s *Service) wbAction(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "autojobs.execution.manage", true)
	if e != nil {
		return e
	}
	_, ex, e := s.wbScopedExecution(r)
	if e != nil {
		return e
	}
	var in f.WorkbenchExecutionAction
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if previous, found, e := s.wbPreviousReceipt(r.Context(), p, r.Header.Get("Idempotency-Key"), hash([]any{ex["id"], in})); e != nil {
		return e
	} else if found {
		return wbTyped[f.WorkbenchActionReceipt](w, 202, wbObject{"action": in.Action, "request_id": previous["request_id"], "execution_id": ex["id"], "result_execution_id": previous["execution_id"], "dispatch_state": previous["dispatch_state"], "message": previous["message"]})
	}
	action := string(in.Action)
	available := false
	for _, c := range wbArray(wbExecutionSummary(ex)["capabilities"]) {
		v := wbMap(c)
		if v["name"] == action && v["available"] == true {
			available = true
		}
	}
	if !available {
		return &iam.Failure{Status: 422, Code: "EXECUTION_ACTION_UNAVAILABLE", Message: "Action is not available in this execution state"}
	}
	revision := wbInt(ex["flowRevision"])
	q := url.Values{}
	if action == "restart" || action == "replay" {
		if in.FlowRevision == nil || *in.FlowRevision < 1 {
			return iam.Invalid
		}
		revision = *in.FlowRevision
		q.Set("revision", strconv.Itoa(revision))
		if action == "restart" && revision == wbInt(ex["flowRevision"]) {
			// 原版本原地重启：Kestra 在显式 revision 时创建新执行，
			// 2.0.7 的阻塞回执却返回旧 ID；省略该参数仍使用原执行固定版本。
			q.Del("revision")
		}
	}
	if in.TaskRunId != nil {
		q.Set("taskRunId", *in.TaskRunId)
	}
	id, created, e := s.wbReserve(r, p, r.Header.Get("Idempotency-Key"), hash([]any{ex["id"], in}), wbString(ex["flowId"]), revision)
	if e != nil {
		return e
	}
	if created {
		method := "POST"
		if action == "kill" {
			method = "DELETE"
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
		defer cancel()
		_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET dispatch_state='unknown' WHERE request_id=$1`, id)
		if e != nil {
			return e
		}
		contentType := "application/json"
		var body []byte
		if action == "resume" {
			// Kestra 的继续接口只接受 multipart，即使本次没有恢复参数。
			var form bytes.Buffer
			writer := multipart.NewWriter(&form)
			_ = writer.Close()
			body, contentType = form.Bytes(), writer.FormDataContentType()
		}
		b, callErr := s.wbDo(ctx, method, "/api/v1/main/executions/"+wbPath(wbString(ex["id"]))+"/actions/"+action+"?"+q.Encode(), contentType, body)
		if callErr != nil {
			status := "unknown"
			var native *RuntimeError
			var failure *iam.Failure
			if (errors.As(callErr, &native) && native.StatusCode >= 400 && native.StatusCode < 500) || (errors.As(callErr, &failure) && failure.Status >= 400 && failure.Status < 500) {
				status = "failed"
			}
			_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET error=$2,dispatch_state=$3 WHERE request_id=$1`, id, callErr.Error(), status)
		} else {
			result := wbString(ex["id"])
			var v wbObject
			_ = json.Unmarshal(b, &v)
			if v["id"] != nil {
				result = wbString(v["id"])
			}
			_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET dispatch_state='dispatched',kestra_execution_id=$2 WHERE request_id=$1`, id, result)
		}
		if e != nil {
			return e
		}
	}
	v, e := s.wbReadReceipt(r.Context(), p, id)
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchActionReceipt](w, 202, wbObject{"action": action, "request_id": id, "execution_id": ex["id"], "result_execution_id": v["execution_id"], "dispatch_state": v["dispatch_state"], "message": v["message"]})
}

// Only selected execution snapshots are reused across concurrent detail panes. Never cache authorization.
var wbSnapshots = struct {
	sync.Mutex
	entries map[string]wbCacheEntry
}{entries: map[string]wbCacheEntry{}}

var wbSnapshotReads singleflight.Group

func (s *Service) wbExecutionSnapshot(r *http.Request, p uuid.UUID, id string) (wbObject, error) {
	key := s.Adapter.BaseURL + "/" + p.String() + "/" + id
	get := func() (wbObject, bool) {
		wbSnapshots.Lock()
		defer wbSnapshots.Unlock()
		entry, ok := wbSnapshots.entries[key]
		return entry.value, ok && time.Now().Before(entry.expires)
	}
	if value, ok := get(); ok {
		return value, nil
	}
	pending := wbSnapshotReads.DoChan(key, func() (any, error) {
		if value, ok := get(); ok {
			return value, nil
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
		defer cancel()
		value, e := s.wbGet(ctx, "/api/v1/main/executions/"+wbPath(id))
		if e != nil {
			return nil, e
		}
		if value["namespace"] != namespace(p) {
			return nil, iam.Missing
		}
		wbSnapshots.Lock()
		defer wbSnapshots.Unlock()
		if len(wbSnapshots.entries) >= 128 {
			oldest := ""
			var deadline time.Time
			for key, v := range wbSnapshots.entries {
				if oldest == "" || v.expires.Before(deadline) {
					oldest = key
					deadline = v.expires
				}
			}
			delete(wbSnapshots.entries, oldest)
		}
		wbSnapshots.entries[key] = wbCacheEntry{value, time.Now().Add(3 * time.Second)}
		return value, nil
	})
	select {
	case <-r.Context().Done():
		return nil, r.Context().Err()
	case result := <-pending:
		if result.Err != nil {
			return nil, result.Err
		}
		return result.Val.(wbObject), nil
	}
}

func (s *Service) wbPreviousReceipt(ctx context.Context, p uuid.UUID, key, fingerprint string) (wbObject, bool, error) {
	if key == "" || len(key) > 128 {
		return nil, false, iam.Invalid
	}
	var id uuid.UUID
	var old string
	e := s.IAM.Pool.QueryRow(ctx, `SELECT request_id,request_hash FROM flows.workbench_command WHERE project_id=$1 AND idempotency_key=$2`, p, key).Scan(&id, &old)
	if e == pgx.ErrNoRows {
		return nil, false, nil
	}
	if e != nil {
		return nil, false, e
	}
	if old != fingerprint {
		return nil, false, iam.Conflict
	}
	receipt, e := s.wbReadReceipt(ctx, p, id)
	return receipt, true, e
}
