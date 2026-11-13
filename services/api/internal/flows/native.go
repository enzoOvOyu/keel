package flows

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"gopkg.in/yaml.v3"
	"keel/services/api/internal/iam"
)

// The native workbench is served as a same-origin microfrontend, never an iframe.
// Namespace authorization lives here because OSS Kestra has no project RBAC.
func (s *Service) registerNative(m *http.ServeMux) {
	const pattern = "/api/v1/flows/native/{project_id}/{path...}"
	inner := http.NewServeMux()
	s.IAM.Route(inner, pattern, "", s.native)
	m.Handle(pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, e := uuid.Parse(r.PathValue("project_id"))
		if e != nil {
			iam.RespondError(w, iam.Invalid)
			return
		}
		if header := r.Header.Get("X-Project-ID"); header != "" && header != id.String() {
			iam.RespondError(w, iam.Denied)
			return
		}
		r.Header.Set("X-Project-ID", id.String())
		inner.ServeHTTP(w, r)
	}))
}
func (s *Service) native(w http.ResponseWriter, r *http.Request) error {
	permission := "flows.read"
	write := r.Method != "GET" && r.Method != "HEAD"
	path := "/" + r.PathValue("path")
	metadata := nativeReadOperation(path)
	if write && !metadata {
		permission = "flows.manage"
		if strings.HasPrefix(path, "/api/v1/main/executions/") {
			permission = "autojobs.execution.manage"
			parts := strings.Split(strings.TrimPrefix(path, "/api/v1/main/executions/"), "/")
			if len(parts) == 2 && parts[0] == namespaceProject(r) {
				permission = "autojobs.execution.launch"
			}
		}
	}
	p, e := s.scope(r, permission, write && !metadata)
	if e != nil {
		return e
	}
	if s.Adapter.BaseURL == "" {
		return iam.Unavailable
	}
	ns := namespace(p)
	prefix := fmt.Sprintf("/api/v1/flows/native/%s", p)
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if e != nil {
		return iam.Invalid
	}
	if path == "/api/v1/main/dashboards/charts/preview" {
		body, e = scopeChart(body, ns)
		if e != nil {
			return e
		}
	}
	if strings.HasPrefix(path, "/api/") {
		if e = s.authorizeNative(r, p, ns, path, body); e != nil {
			return e
		}
	}
	if e = s.Adapter.authenticate(r.Context()); e != nil {
		return dependency(e)
	}
	q := r.URL.Query()
	if namespaceSearch(path) {
		for k := range q {
			if strings.Contains(strings.ToLower(k), "namespace") {
				q.Del(k)
			}
		}
		q.Set("filters[namespace][EQUALS]", ns)
	}
	if path == "/api/v1/main/namespaces/autocomplete" {
		iam.JSON(w, 200, []string{ns})
		return nil
	}
	if path == "/api/v1/main/namespaces/search" {
		iam.JSON(w, 200, map[string]any{"results": []any{map[string]any{"id": ns}}, "total": 1})
		return nil
	}
	// Namespace pickers see only the current project, including an empty initial namespace.
	if path == "/api/v1/main/flows/distinct-namespaces" || path == "/api/v1/main/executions/namespaces" {
		iam.JSON(w, 200, []string{ns})
		return nil
	}
	req, e := http.NewRequestWithContext(r.Context(), r.Method, s.Adapter.BaseURL+path+"?"+q.Encode(), bytes.NewReader(body))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	req.Header.Set("Accept", r.Header.Get("Accept"))
	req.Header.Set("X-CSRF-TOKEN", s.Adapter.csrf)
	// Only the server jar supplies Kestra credentials. Browser cookies/auth are never forwarded.
	client := &http.Client{Jar: s.Adapter.client.Jar, Transport: s.Adapter.client.Transport}
	resp, e := client.Do(req)
	if e != nil {
		return dependency(e)
	}
	defer resp.Body.Close()
	if write && !metadata && resp.StatusCode < 400 {
		if e = s.IAM.Transaction(r, "flows.native.write", ns, func(tx pgx.Tx) error {
			iam.Audit(r, nil, map[string]any{"namespace": ns, "method": r.Method, "operation_path": path, "upstream_status": resp.StatusCode})
			return nil
		}); e != nil {
			return e
		}
	}
	for _, h := range []string{"Content-Type", "ETag", "Last-Modified", "Content-Disposition"} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasPrefix(path, "/ui/assets/") {
		w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	}
	if v := resp.Header.Get("Location"); v != "" {
		if u, e := url.Parse(v); e == nil {
			w.Header().Set("Location", prefix+u.Path)
		}
	}
	content := resp.Header.Get("Content-Type")
	if strings.HasPrefix(path, "/ui/") && (strings.Contains(content, "text/html") || strings.Contains(content, "javascript") || strings.Contains(content, "text/css")) {
		b, e := io.ReadAll(resp.Body)
		if e != nil {
			return e
		}
		text := string(b)
		if strings.Contains(content, "javascript") {
			for _, quote := range []string{`"`, "'", "`"} {
				text = strings.ReplaceAll(text, quote+"/ui/", quote+prefix+"/ui/")
			}
			// A hosted workbench must not register a second PWA worker over the Keel application.
			text = strings.Replace(text, "Ji(),Vv(),R_();", "Ji(),R_();", 1)
		} else {
			text = strings.ReplaceAll(text, "/ui/", prefix+"/ui/")
		}
		if strings.Contains(content, "text/html") {
			// Vue router belongs to the project route; API and assets belong to this authenticated adapter.
			text = strings.Replace(text, `window.KESTRA_UI_PATH = "`+prefix+`/ui/";`, `window.KESTRA_UI_PATH = "/projects/`+p.String()+`/flows/workbench/";`, 1)
			start := strings.Index(text, "window.KESTRA_BASE_PATH = function")
			if start >= 0 {
				end := strings.Index(text[start:], "}();")
				if end >= 0 {
					text = text[:start] + `window.KESTRA_BASE_PATH = "` + prefix + `/";` + text[start+end+4:]
				}
			}
		}
		if strings.Contains(content, "text/css") {
			// Keep Kestra's own design inside the native surface, without restyling Keel's shell.
			text = cssRoot.ReplaceAllString(text, "${1}:scope${3}")
			text = "@scope (#kestra-workbench) {" + text + "}"
		}
		w.WriteHeader(resp.StatusCode)
		_, e = w.Write([]byte(text))
		return e
	}
	w.WriteHeader(resp.StatusCode)
	if strings.Contains(content, "text/event-stream") {
		controller := http.NewResponseController(w)
		buffer := make([]byte, 8192)
		for {
			n, e := resp.Body.Read(buffer)
			if n > 0 {
				if _, err := w.Write(buffer[:n]); err != nil {
					return nil
				}
				_ = controller.Flush()
			}
			if e != nil {
				return nil
			}
		}
	}
	_, e = io.Copy(w, resp.Body)
	return e
}

var cssRoot = regexp.MustCompile(`(^|[},])\s*(html:root|:root|html|body)([[:space:]{,.#:\[])`)

func namespaceSearch(path string) bool {
	for _, resource := range []string{"flows", "executions", "logs", "triggers"} {
		if path == "/api/v1/main/"+resource+"/search" || strings.HasPrefix(path, "/api/v1/main/"+resource+"/distinct-") || strings.Contains(path, "/"+resource+"/") && strings.HasSuffix(path, "/by-query") {
			return true
		}
	}
	return strings.HasPrefix(path, "/api/v1/main/stats/")
}
func (s *Service) authorizeNative(r *http.Request, p uuid.UUID, ns, path string, body []byte) error {
	read := r.Method == "GET" || r.Method == "HEAD"
	if strings.HasPrefix(path, "/api/v1/plugins") {
		if read || strings.HasSuffix(path, "/pluginUiManifest") || path == "/api/v1/plugins/auto-install/detect" {
			return nil
		}
		return iam.Denied
	}
	if read && (path == "/api/v1/configs" || path == "/api/v1/configs/login" || path == "/api/v1/basicAuthValidationErrors") {
		return nil
	}
	if !strings.HasPrefix(path, "/api/v1/main/") {
		return iam.Denied
	}
	v := strings.Split(strings.TrimPrefix(path, "/api/v1/main/"), "/")
	if len(v) == 0 {
		return iam.Denied
	}
	isNS := func(value string) bool { return value == ns }
	checkExecution := func(id string) error {
		var ex nativeExecution
		if e := s.Adapter.JSON(r.Context(), "GET", "/api/v1/main/executions/"+url.PathEscape(id), nil, &ex); e != nil {
			return dependency(e)
		}
		if !isNS(ex.Namespace) {
			return iam.Denied
		}
		return nil
	}
	switch v[0] {
	case "flows":
		if len(v) == 2 && v[1] == "import" {
			return validateFlowUpload(r.Header.Get("Content-Type"), body, ns)
		}
		if len(v) > 1 && strings.HasPrefix(v[1], "validate") {
			return nil
		}
		if len(v) == 1 || len(v) > 1 && (v[1] == "graph" || strings.HasPrefix(v[1], "validate") || v[1] == "expressions" || v[1] == "bulk") {
			if read {
				return iam.Denied
			}
			var values any
			if yaml.Unmarshal(body, &values) != nil {
				if len(v) > 1 && (v[1] == "graph" || v[1] == "expressions") {
					return nil
				}
				return iam.Invalid
			}
			required := len(v) == 1 || v[1] == "bulk"
			if required {
				return validateNativeSources(body, ns)
			}
			return checkNamespaces(values, ns, false)
		}
		if v[1] == "distinct-namespaces" {
			return nil
		}
		if namespaceSearch(path) {
			return nil
		}
		if v[1] == "source" {
			if r.URL.Query().Get("namespace") != ns {
				return iam.Denied
			}
			return nil
		}
		if len(v) > 2 && strings.HasSuffix(v[2], "by-ids") {
			var values any
			if json.Unmarshal(body, &values) != nil {
				return iam.Invalid
			}
			return checkNamespaces(values, ns, true)
		}
		if !isNS(v[1]) {
			return iam.Denied
		}
		if !read && len(body) > 0 {
			return validateNativeSources(body, ns)
		}
		return nil
	case "executions":
		if namespaceSearch(path) || len(v) > 1 && v[1] == "namespaces" && len(v) == 2 {
			return nil
		}
		if len(v) > 2 && (v[1] == "flows" || v[1] == "namespaces") {
			if !isNS(v[2]) {
				return iam.Denied
			}
			return nil
		}
		if len(v) > 1 && isNS(v[1]) {
			if !read && !s.IAM.Allowed(r.Context(), iam.Current(r).UserID, "autojobs.execution.launch", iam.Current(r).TenantID, &p, iam.Current(r).DeploymentID) {
				return iam.Denied
			}
			return nil
		}
		if len(v) > 1 && v[1] == "latest" {
			var values any
			if json.Unmarshal(body, &values) != nil {
				return iam.Invalid
			}
			return checkNamespaces(values, ns, true)
		}
		if len(v) > 1 && strings.HasSuffix(v[len(v)-1], "by-ids") {
			var ids []string
			if json.Unmarshal(body, &ids) != nil {
				return iam.Invalid
			}
			for _, id := range ids {
				if e := checkExecution(id); e != nil {
					return e
				}
			}
			return nil
		}
		if len(v) > 1 {
			return checkExecution(v[1])
		}
	case "logs":
		if namespaceSearch(path) {
			return nil
		}
		if len(v) > 1 {
			return checkExecution(v[1])
		}
	case "outputs", "metrics":
		if v[0] == "metrics" && len(v) > 2 && (v[1] == "aggregates" || v[1] == "names" || v[1] == "tasks") {
			if v[2] != ns {
				return iam.Denied
			}
			return nil
		}
		if len(v) > 2 && (v[1] == "executions" || v[1] == "tasks") {
			return checkExecution(v[2])
		}
		if v[0] == "metrics" && len(v) > 1 {
			return checkExecution(v[1])
		}
	case "namespaces":
		if len(v) == 2 && (v[1] == "autocomplete" || v[1] == "search") {
			return nil
		}
		if len(v) > 1 && isNS(v[1]) {
			return nil
		}
	case "triggers":
		if !read && len(body) > 0 {
			var identity any
			if json.Unmarshal(body, &identity) != nil {
				return iam.Invalid
			}
			return checkNamespaces(identity, ns, true)
		}
		if namespaceSearch(path) {
			return nil
		}
		if len(v) > 1 && isNS(v[1]) {
			return nil
		}
	case "stats":
		if read && namespaceSearch(path) {
			return nil
		}
	case "dashboards":
		if path == "/api/v1/main/dashboards/charts/preview" {
			return nil
		}
	case "blueprints":
		if read {
			return nil
		}
	}
	return iam.Denied
}

// Generic traversal checks the native request shape, not a duplicate Keel Flow schema.
func checkNamespaces(value any, ns string, required bool) error {
	if required {
		switch x := value.(type) {
		case map[string]any:
			if x["namespace"] != ns {
				return iam.Denied
			}
		case []any:
			for _, item := range x {
				if e := checkNamespaces(item, ns, true); e != nil {
					return e
				}
			}
			return nil
		default:
			return iam.Denied
		}
	}
	var visit func(any) error
	visit = func(v any) error {
		switch x := v.(type) {
		case map[string]any:
			for k, v := range x {
				if k == "namespace" && v != ns {
					return iam.Denied
				}
				if e := visit(v); e != nil {
					return e
				}
			}
		case []any:
			for _, v := range x {
				if e := visit(v); e != nil {
					return e
				}
			}
		}
		return nil
	}
	return visit(value)
}

func namespaceProject(r *http.Request) string {
	if p := iam.Current(r); p != nil && p.ProjectID != nil {
		return namespace(*p.ProjectID)
	}
	return ""
}
func nativeReadOperation(path string) bool {
	return path == "/api/v1/plugins/auto-install/detect" || path == "/api/v1/main/namespaces/autocomplete" || strings.HasPrefix(path, "/api/v1/plugins/") && strings.Contains(path, "pluginUiManifest") || path == "/api/v1/main/dashboards/charts/preview" || path == "/api/v1/main/executions/latest" || strings.HasPrefix(path, "/api/v1/main/flows/validate") || path == "/api/v1/main/flows/graph" || path == "/api/v1/main/flows/expressions"
}
func scopeChart(body []byte, ns string) ([]byte, error) {
	var request map[string]any
	if json.Unmarshal(body, &request) != nil {
		return nil, iam.Invalid
	}
	source, _ := request["chart"].(string)
	var chart map[string]any
	if yaml.Unmarshal([]byte(source), &chart) != nil {
		return nil, iam.Invalid
	}
	data, ok := chart["data"].(map[string]any)
	if !ok || data["type"] != "io.kestra.plugin.core.dashboard.data.Executions" {
		return nil, iam.Denied
	}
	where, _ := data["where"].([]any)
	data["where"] = append(where, map[string]any{"type": "EQUAL_TO", "field": "NAMESPACE", "value": ns})
	raw, e := yaml.Marshal(chart)
	if e != nil {
		return nil, e
	}
	request["chart"] = string(raw)
	return json.Marshal(request)
}

func validateNativeSources(body []byte, ns string) error {
	decoder := yaml.NewDecoder(bytes.NewReader(body))
	for {
		var value any
		e := decoder.Decode(&value)
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return iam.Invalid
		}
		if e = checkNamespaces(value, ns, true); e != nil {
			return e
		}
	}
}

func validateFlowUpload(contentType string, body []byte, ns string) error {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" {
		return iam.Invalid
	}
	form := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	found := false
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return iam.Invalid
		}
		if part.FormName() != "fileUpload" {
			continue
		}
		found = true
		data, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(data, []byte("PK")) {
			archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				return iam.Invalid
			}
			remaining := int64(64 << 20)
			for _, entry := range archive.File {
				if entry.FileInfo().IsDir() {
					continue
				}
				stream, err := entry.Open()
				if err != nil {
					return iam.Invalid
				}
				source, err := io.ReadAll(io.LimitReader(stream, remaining+1))
				_ = stream.Close()
				remaining -= int64(len(source))
				if err != nil || remaining < 0 {
					return iam.Invalid
				}
				if err = validateNativeSources(source, ns); err != nil {
					return err
				}
			}
		} else if err = validateNativeSources(data, ns); err != nil {
			return err
		}
	}
	if !found {
		return iam.Invalid
	}
	return nil
}
