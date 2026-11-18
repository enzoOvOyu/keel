package flows

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"gopkg.in/yaml.v3"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

type wbObject = map[string]any
type wbCacheEntry struct {
	value   wbObject
	expires time.Time
}

var wbMetadata sync.Map // Installed plugin metadata only; contains no project or execution data.

func (s *Service) registerWorkbench(m *http.ServeMux) {
	routes := map[string]iam.Handler{
		"GET /flows/workbench/executions/{execution_id}/batch": s.wbBatch,
		"GET /flows/workbench/execution-environments":          s.wbEnvironments,
		"POST /flows/workbench/script-trials":                  s.wbScriptTrial,
		"GET /flows/workbench/context":                         s.wbContext,
		"GET /flows/workbench/flows":                           s.wbFlows, "POST /flows/workbench/flows": s.wbSave,
		"GET /flows/workbench/flows/{flow_id}": s.wbFlow, "PUT /flows/workbench/flows/{flow_id}": s.wbSave, "DELETE /flows/workbench/flows/{flow_id}": s.wbDelete,
		"GET /flows/workbench/flows/{flow_id}/source": s.wbSource, "GET /flows/workbench/flows/{flow_id}/revisions": s.wbRevisions,
		"GET /flows/workbench/flows/{flow_id}/dependencies": s.wbDependencies, "GET /flows/workbench/flows/{flow_id}/export": s.wbExport,
		"POST /flows/workbench/validate": s.wbValidate, "POST /flows/workbench/graph": s.wbGraph,
		"GET /flows/workbench/plugins": s.wbPlugins, "GET /flows/workbench/plugins/{plugin_type}": s.wbPlugin,
		"GET /flows/workbench/blueprints": s.wbBlueprints, "GET /flows/workbench/blueprints/{blueprint_id}": s.wbBlueprint,
		"GET /flows/workbench/executions": s.wbExecutions, "POST /flows/workbench/executions": s.wbLaunch,
		"GET /flows/workbench/launches/{request_id}":                   s.wbReceipt,
		"GET /flows/workbench/executions/{execution_id}":               s.wbExecution,
		"GET /flows/workbench/executions/{execution_id}/source":        s.wbExecutionSource,
		"GET /flows/workbench/executions/{execution_id}/task-runs":     s.wbTaskRuns,
		"GET /flows/workbench/executions/{execution_id}/graph":         s.wbExecutionGraph,
		"GET /flows/workbench/executions/{execution_id}/logs":          s.wbLogs,
		"GET /flows/workbench/executions/{execution_id}/logs/follow":   s.wbLogFollow,
		"GET /flows/workbench/executions/{execution_id}/logs/download": s.wbLogDownload,
		"GET /flows/workbench/executions/{execution_id}/outputs":       s.wbOutputs,
		"GET /flows/workbench/executions/{execution_id}/files":         s.wbFiles,
		"GET /flows/workbench/executions/{execution_id}/file":          s.wbFile,
		"POST /flows/workbench/executions/{execution_id}/actions":      s.wbAction,
		"GET /flows/workbench/namespace-files":                         s.wbNamespaceFiles, "PUT /flows/workbench/namespace-files": s.wbWriteFile,
		"GET /flows/workbench/namespace-files/content": s.wbReadFile, "DELETE /flows/workbench/namespace-files/content": s.wbDeleteFile,
		"GET /flows/workbench/namespace-files/revisions": s.wbFileRevisions,
	}
	for pattern, h := range routes {
		s.IAM.Route(m, strings.Replace(pattern, " /", " /api/v1/", 1), "", h)
	}
}
func wbTyped[T any](w http.ResponseWriter, status int, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	var out T
	if e = json.Unmarshal(b, &out); e != nil {
		return e
	}
	iam.JSON(w, status, out)
	return nil
}
func wbString(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func wbInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case json.Number:
		n, _ := strconv.Atoi(string(x))
		return n
	}
	return 0
}
func wbMap(v any) wbObject {
	x, _ := v.(map[string]any)
	if x == nil {
		return wbObject{}
	}
	return x
}
func wbArray(v any) []any {
	a, _ := v.([]any)
	if a == nil {
		return []any{}
	}
	return a
}
func wbPath(v string) string { return url.PathEscape(v) }
func (s *Service) wbDo(ctx context.Context, method, path, typ string, body []byte) ([]byte, error) {
	b, status, e := s.Adapter.Do(ctx, method, path, typ, body)
	if e != nil {
		if status >= 400 && status < 500 {
			return nil, &iam.Failure{Status: status, Code: "KESTRA_REQUEST_FAILED", Message: e.Error()}
		}
		return nil, dependency(e)
	}
	return b, nil
}
func (s *Service) wbGet(ctx context.Context, path string) (wbObject, error) {
	b, e := s.wbDo(ctx, "GET", path, "", nil)
	if e != nil {
		return nil, e
	}
	var v wbObject
	e = json.Unmarshal(b, &v)
	return v, e
}
func (s *Service) wbMeta(ctx context.Context, path string) (wbObject, error) {
	if item, ok := wbMetadata.Load(s.Adapter.BaseURL + path); ok {
		v := item.(wbCacheEntry)
		if time.Now().Before(v.expires) {
			return v.value, nil
		}
	}
	v, e := s.wbGet(ctx, path)
	if e == nil {
		wbMetadata.Store(s.Adapter.BaseURL+path, wbCacheEntry{v, time.Now().Add(5 * time.Minute)})
	}
	return v, e
}
func wbVersion(source wbObject) wbObject {
	text := wbString(source["source"])
	return wbObject{"flow_id": source["id"], "namespace": source["namespace"], "revision": source["revision"], "source": text, "source_hash": wbSourceHash(text), "etag": hash([]any{source["namespace"], source["id"], source["revision"]})}
}
func (s *Service) wbFlowRaw(r *http.Request, p uuid.UUID, id string, revision string) (wbObject, error) {
	q := url.Values{"source": {"true"}}
	if revision != "" {
		n, e := strconv.Atoi(revision)
		if e != nil || n < 1 {
			return nil, iam.Invalid
		}
		q.Set("revision", revision)
	}
	return s.wbGet(r.Context(), "/api/v1/main/flows/"+namespace(p)+"/"+wbPath(id)+"?"+q.Encode())
}
func wbCapability(name string, available bool) wbObject {
	return wbObject{"name": name, "available": available}
}
func wbFlowSummary(v wbObject) wbObject {
	labels := v["labels"]
	if labels == nil {
		labels = []any{}
	}
	return wbObject{"flow_id": v["id"], "namespace": v["namespace"], "revision": v["revision"], "description": v["description"], "disabled": v["disabled"] == true, "labels": labels, "updated_at": nil, "etag": hash([]any{v["namespace"], v["id"], v["revision"]}), "capabilities": []any{wbCapability("edit", true)}}
}

// Cursor binds project, collection, filters and page size. The engine's offset window is not a snapshot.
func wbWindow(r *http.Request, p uuid.UUID) (int, int, string, error) {
	q := r.URL.Query()
	q.Del("cursor")
	limit := 50
	if q.Get("limit") != "" {
		n, e := strconv.Atoi(q.Get("limit"))
		if e != nil || n < 1 || n > 200 {
			return 0, 0, "", iam.Invalid
		}
		limit = n
	}
	fingerprint := hash([]string{p.String(), r.URL.Path, q.Encode()})
	offset := 0
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		var a []string
		if e != nil || json.Unmarshal(b, &a) != nil || len(a) != 2 || a[0] != fingerprint {
			return 0, 0, "", iam.Invalid
		}
		offset, e = strconv.Atoi(a[1])
		if e != nil || offset < 0 {
			return 0, 0, "", iam.Invalid
		}
	}
	return offset, limit, fingerprint, nil
}
func wbPage(items []any, total, offset, limit int, key string) wbObject {
	more := offset+len(items) < total
	var next any
	if more {
		b, _ := json.Marshal([]string{key, strconv.Itoa(offset + limit)})
		next = base64.RawURLEncoding.EncodeToString(b)
	}
	return wbObject{"items": items, "next_cursor": next, "has_more": more}
}
func wbSlice(items []any, offset, limit int) []any {
	if offset >= len(items) {
		return []any{}
	}
	return items[offset:min(offset+limit, len(items))]
}
func (s *Service) wbContext(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	config, e := s.wbMeta(r.Context(), "/api/v1/configs")
	if e != nil {
		return e
	}
	perms := []string{}
	for _, v := range []string{"flows.read", "flows.manage", "autojobs.execution.launch", "autojobs.execution.manage", "autojobs.execution.read"} {
		actor := iam.Current(r)
		if s.IAM.Allowed(r.Context(), actor.UserID, v, actor.TenantID, &p, actor.DeploymentID) {
			perms = append(perms, v)
		}
	}
	var configured bool
	_ = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform.ai_task_profile WHERE task_profile='flows.authoring' AND primary_model_id IS NOT NULL)`).Scan(&configured)
	return wbTyped[f.WorkbenchWorkbenchContext](w, 200, wbObject{"project_id": p, "namespace": namespace(p), "runtime_version": config["version"], "api_version": "2.10.1", "permissions": perms, "capabilities": []any{wbCapability("docker_runner", true)}, "catalog_revision": fmt.Sprint(config["pluginsHash"]), "ai_configured": configured})
}
func (s *Service) wbFlows(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	q := url.Values{"size": {strconv.Itoa(limit)}, "page": {strconv.Itoa(offset/limit + 1)}, "filters[namespace][EQUALS]": {namespace(p)}, "sort": {"id:asc"}}
	q.Set("filters[labels][NOT_EQUALS][keel_script_trial]", "true")
	q.Set("filters[labels][NOT_EQUALS][keel_script_batch_template]", "true")
	if search := r.URL.Query().Get("q"); search != "" {
		q.Set("filters[q][EQUALS]", search)
	}
	v, e := s.wbGet(r.Context(), "/api/v1/main/flows/search?"+q.Encode())
	if e != nil {
		return e
	}
	items := []any{}
	for _, v := range wbArray(v["results"]) {
		items = append(items, wbFlowSummary(wbMap(v)))
	}
	return wbTyped[f.WorkbenchFlowPage](w, 200, wbPage(items, wbInt(v["total"]), offset, limit, key))
}
func (s *Service) wbFlow(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	v, e := s.wbFlowRaw(r, p, r.PathValue("flow_id"), "")
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchFlowSummary](w, 200, wbFlowSummary(v))
}
func (s *Service) wbSource(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	v, e := s.wbFlowRaw(r, p, r.PathValue("flow_id"), r.URL.Query().Get("revision"))
	if e != nil {
		return e
	}
	version := wbVersion(v)
	etag := `"` + wbString(version["etag"]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(304)
		return nil
	}
	return wbTyped[f.WorkbenchSourceDocument](w, 200, version)
}
func (s *Service) wbValidateRaw(ctx context.Context, source string) (wbObject, error) {
	b, e := s.wbDo(ctx, "POST", "/api/v1/main/flows/validate", "application/x-yaml", []byte(source))
	if e != nil {
		return nil, e
	}
	var native any
	if json.Unmarshal(b, &native) != nil {
		return nil, iam.Unavailable
	}
	diagnostics := []any{}
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, i := range x {
				visit(i)
			}
		case map[string]any:
			for _, key := range []string{"constraints", "errors", "error"} {
				if v := x[key]; v != nil && v != "" {
					if a, ok := v.([]any); ok && len(a) == 0 {
						continue
					}
					diagnostics = append(diagnostics, wbObject{"severity": "error", "message": fmt.Sprint(v)})
				}
			}
		}
	}
	visit(native)
	return wbObject{"valid": validFlowValidation(native), "source_hash": wbSourceHash(source), "diagnostics": diagnostics}, nil
}
func (s *Service) wbValidate(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	var in f.WorkbenchSourceWrite
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e = validateNativeSources([]byte(in.Source), namespace(p)); e != nil {
		return e
	}
	v, e := s.wbValidateRaw(r.Context(), in.Source)
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchValidation](w, 200, v)
}
func (s *Service) wbSave(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.manage", true)
	if e != nil {
		return e
	}
	var in f.WorkbenchSourceWrite
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e = validateNativeSources([]byte(in.Source), namespace(p)); e != nil {
		return e
	}
	var source struct {
		ID string `yaml:"id"`
	}
	if yaml.Unmarshal([]byte(in.Source), &source) != nil || source.ID == "" {
		return iam.Invalid
	}
	if strings.HasPrefix(source.ID, "keel_script_batch_") {
		return &iam.Failure{Status: 409, Code: "MANAGED_SCRIPT_TEMPLATE", Message: "Managed script templates are not edited in Flow Studio"}
	}
	id := r.PathValue("flow_id")
	if id != "" && id != source.ID {
		return iam.Invalid
	}
	v, e := s.wbValidateRaw(r.Context(), in.Source)
	if e != nil {
		return e
	}
	if v["valid"] != true {
		return &iam.Failure{Status: 422, Code: "FLOW_VALIDATION_FAILED", Message: fmt.Sprint(v["diagnostics"])}
	}
	var result wbObject
	status := 200
	if id == "" {
		status = 201
	}
	e = s.IAM.Transaction(r, "flows.source.save", source.ID, func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, namespace(p)+"/"+source.ID); e != nil {
			return e
		}
		path := "/api/v1/main/flows"
		method := "POST"
		if id == "" {
			existing, err := s.wbFlowRaw(r, p, source.ID, "")
			if err == nil {
				if wbSourceHash(wbString(existing["source"])) != wbSourceHash(in.Source) {
					return iam.Conflict
				}
				result = existing
				return nil
			}
			var problem *iam.Failure
			if !errors.As(err, &problem) || problem.Status != 404 {
				return err
			}
		}
		if id != "" {
			old, e := s.wbFlowRaw(r, p, id, "")
			if e != nil {
				return e
			}
			if strings.Trim(r.Header.Get("If-Match"), `"`) != wbVersion(old)["etag"] {
				return iam.Conflict
			}
			path += "/" + namespace(p) + "/" + wbPath(id)
			method = "PUT"
		}
		b, e := s.wbDo(r.Context(), method, path, "application/x-yaml", []byte(in.Source))
		if e != nil {
			return e
		}
		if e = json.Unmarshal(b, &result); e != nil {
			return e
		}
		iam.Audit(r, nil, wbObject{"flow_id": source.ID, "flow_revision": result["revision"], "source_hash": hash(in.Source)})
		return nil
	})
	if e != nil {
		return e
	}
	w.Header().Set("ETag", `"`+wbString(wbVersion(result)["etag"])+`"`)
	return wbTyped[f.WorkbenchSourceDocument](w, status, wbVersion(result))
}
func (s *Service) wbDelete(w http.ResponseWriter, r *http.Request) error {
	if strings.HasPrefix(r.PathValue("flow_id"), "keel_script_batch_") {
		return &iam.Failure{Status: 409, Code: "MANAGED_SCRIPT_TEMPLATE", Message: "Managed script templates are not deleted from Flow Studio"}
	}
	p, e := s.scope(r, "flows.manage", true)
	if e != nil {
		return e
	}
	v, e := s.wbFlowRaw(r, p, r.PathValue("flow_id"), "")
	if e != nil {
		return e
	}
	if strings.Trim(r.Header.Get("If-Match"), `"`) != wbVersion(v)["etag"] {
		return iam.Conflict
	}
	_, e = s.wbDo(r.Context(), "DELETE", "/api/v1/main/flows/"+namespace(p)+"/"+wbPath(r.PathValue("flow_id")), "", nil)
	if e == nil {
		w.WriteHeader(204)
	}
	return e
}
func (s *Service) wbRevisions(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	b, e := s.wbDo(r.Context(), "GET", "/api/v1/main/flows/"+namespace(p)+"/"+wbPath(r.PathValue("flow_id"))+"/revisions", "", nil)
	if e != nil {
		return e
	}
	var raw []wbObject
	if json.Unmarshal(b, &raw) != nil {
		return iam.Unavailable
	}
	sort.Slice(raw, func(i, j int) bool { return wbInt(raw[i]["revision"]) > wbInt(raw[j]["revision"]) })
	items := []any{}
	for _, v := range raw {
		items = append(items, wbObject{"revision": v["revision"], "source_hash": hash(v["source"]), "created_at": nil})
	}
	return wbTyped[f.WorkbenchRevisionPage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbExport(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	v, e := s.wbFlowRaw(r, p, r.PathValue("flow_id"), r.URL.Query().Get("revision"))
	if e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition", `attachment; filename="flow.yaml"`)
	_, e = w.Write([]byte(wbString(v["source"])))
	return e
}
func (s *Service) wbDependencies(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	v, e := s.wbGet(r.Context(), "/api/v1/main/flows/"+namespace(p)+"/"+wbPath(r.PathValue("flow_id"))+"/dependencies?expandAll=false")
	if e != nil {
		return e
	}
	nodes := []any{}
	edges := []any{}
	allowed := map[string]bool{}
	partial := false
	for _, item := range wbArray(v["nodes"]) {
		n := wbMap(item)
		if n["namespace"] != namespace(p) {
			partial = true
			continue
		}
		allowed[wbString(n["uid"])] = true
		nodes = append(nodes, wbObject{"node_id": n["uid"], "flow_id": n["id"], "namespace": n["namespace"]})
	}
	for _, item := range wbArray(v["edges"]) {
		n := wbMap(item)
		if allowed[wbString(n["source"])] && allowed[wbString(n["target"])] {
			edges = append(edges, wbObject{"source_id": n["source"], "target_id": n["target"], "relation": n["relation"]})
		}
	}
	return wbTyped[f.WorkbenchFlowDependencies](w, 200, wbObject{"nodes": nodes, "edges": edges, "partial": partial, "revision_bound": false})
}
func wbGraphProjection(v wbObject, source string, revision any) wbObject {
	nodes := []any{}
	edges := []any{}
	clusters := []any{}
	for _, item := range wbArray(v["nodes"]) {
		n := wbMap(item)
		task := wbMap(n["task"])
		label := wbString(task["id"])
		if label == "" {
			label = strings.TrimPrefix(wbString(n["type"]), "io.kestra.core.models.hierarchies.GraphCluster")
		}
		runs := []any{}
		if id := wbMap(n["taskRun"])["id"]; id != nil {
			runs = append(runs, id)
		}
		nodes = append(nodes, wbObject{"node_id": n["uid"], "task_id": task["id"], "type": n["type"], "label": label, "branch": n["branchType"], "task_run_ids": runs, "native_attributes": n})
	}
	for i, item := range wbArray(v["edges"]) {
		n := wbMap(item)
		rel := wbMap(n["relation"])
		edges = append(edges, wbObject{"edge_id": fmt.Sprint(i), "source_id": n["source"], "target_id": n["target"], "relation": rel["relationType"], "label": rel["value"], "native_relation": rel})
	}
	for _, item := range wbArray(v["clusters"]) {
		n := wbMap(item)
		ids := []any{}
		for _, child := range wbArray(n["nodes"]) {
			if v, ok := child.(string); ok {
				ids = append(ids, v)
			} else {
				ids = append(ids, wbMap(child)["uid"])
			}
		}
		clusters = append(clusters, wbObject{"cluster_id": wbMap(n["cluster"])["uid"], "parent_ids": wbArray(n["parents"]), "node_ids": ids, "start_id": n["start"], "end_id": n["end"], "label": wbMap(wbMap(wbMap(n["cluster"])["taskNode"])["task"])["id"], "type": wbMap(n["cluster"])["relationType"]})
	}
	return wbObject{"source_hash": wbSourceHash(source), "flow_revision": revision, "nodes": nodes, "edges": edges, "clusters": clusters, "complete": true, "diagnostics": []any{}}
}
func (s *Service) wbGraph(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	var in f.WorkbenchSourceWrite
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e = validateNativeSources([]byte(in.Source), namespace(p)); e != nil {
		return e
	}
	b, e := s.wbDo(r.Context(), "POST", "/api/v1/main/flows/graph", "application/x-yaml", []byte(in.Source))
	if e != nil {
		return e
	}
	var v wbObject
	if json.Unmarshal(b, &v) != nil {
		return iam.Unavailable
	}
	return wbTyped[f.WorkbenchGraph](w, 200, wbGraphProjection(v, in.Source, nil))
}
func (s *Service) wbPluginCatalog(ctx context.Context) ([]any, error) {
	v, e := s.wbMeta(ctx, "/api/v1/plugins")
	if e != nil {
		return nil, e
	}
	items := []any{}
	for _, raw := range wbArray(v["results"]) {
		p := wbMap(raw)
		manifest := wbMap(p["manifest"])
		for _, kind := range []struct{ key, name string }{{"tasks", "task"}, {"triggers", "trigger"}, {"taskRunners", "task_runner"}, {"inputs", "input"}} {
			for _, value := range wbArray(p[kind.key]) {
				v := wbMap(value)
				items = append(items, wbObject{"type": v["cls"], "version": manifest["X-Kestra-Version"], "kind": kind.name, "title": v["title"], "description": v["description"], "installed": true})
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return wbString(wbMap(items[i])["type"]) < wbString(wbMap(items[j])["type"]) })
	return items, nil
}
func (s *Service) wbPlugins(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	all, e := s.wbPluginCatalog(r.Context())
	if e != nil {
		return e
	}
	items := []any{}
	q := strings.ToLower(r.URL.Query().Get("q"))
	for _, v := range all {
		item := wbMap(v)
		if (r.URL.Query().Get("kind") == "" || item["kind"] == r.URL.Query().Get("kind")) && strings.Contains(strings.ToLower(wbString(item["type"])+wbString(item["title"])), q) {
			items = append(items, item)
		}
	}
	return wbTyped[f.WorkbenchPluginPage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbPlugin(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "flows.read", false); e != nil {
		return e
	}
	all, e := s.wbPluginCatalog(r.Context())
	if e != nil {
		return e
	}
	var item wbObject
	for _, raw := range all {
		v := wbMap(raw)
		if v["type"] == r.PathValue("plugin_type") {
			item = v
			break
		}
	}
	if item == nil {
		return iam.Missing
	}
	if version := r.URL.Query().Get("version"); version != "" && version != wbString(item["version"]) {
		return iam.Missing
	}
	v, e := s.wbMeta(r.Context(), "/api/v1/plugins/"+wbPath(r.PathValue("plugin_type")))
	if e != nil {
		return e
	}
	schemas := wbMap(v["schema"])
	input := wbMap(schemas["properties"])
	output := wbMap(schemas["outputs"])
	inputCopy := wbObject{}
	for k, v := range input {
		inputCopy[k] = v
	}
	inputCopy["$defs"] = schemas["definitions"]
	outCopy := wbObject{}
	for k, v := range output {
		outCopy[k] = v
	}
	outCopy["$defs"] = schemas["definitions"]
	return wbTyped[f.WorkbenchPluginDetail](w, 200, wbObject{"plugin": item, "schema": inputCopy, "output_schema": outCopy, "documentation_markdown": v["markdown"]})
}
func wbRef(p uuid.UUID, kind string, parts ...string) string {
	values := append([]string{p.String(), kind}, parts...)
	b, _ := json.Marshal(values)
	mac := hmac.New(sha256.New, []byte(os.Getenv("KEEL_SECRET_MASTER_KEY")))
	mac.Write(b)
	return base64.RawURLEncoding.EncodeToString(b) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func wbParseRef(p uuid.UUID, kind, token string) ([]string, error) {
	a := strings.Split(token, ".")
	if len(a) != 2 {
		return nil, iam.Invalid
	}
	b, e := base64.RawURLEncoding.DecodeString(a[0])
	if e != nil {
		return nil, iam.Invalid
	}
	sig, e := base64.RawURLEncoding.DecodeString(a[1])
	if e != nil {
		return nil, iam.Invalid
	}
	mac := hmac.New(sha256.New, []byte(os.Getenv("KEEL_SECRET_MASTER_KEY")))
	mac.Write(b)
	var values []string
	if !hmac.Equal(sig, mac.Sum(nil)) || json.Unmarshal(b, &values) != nil || len(values) < 3 || values[0] != p.String() || values[1] != kind {
		return nil, iam.Denied
	}
	return values[2:], nil
}

func wbSourceHash(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}
