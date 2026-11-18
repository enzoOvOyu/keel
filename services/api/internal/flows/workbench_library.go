package flows

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/fabric/deviceprogram"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

func sortWBItems(items []any, key string) {
	sort.Slice(items, func(i, j int) bool { return wbString(wbMap(items[i])[key]) < wbString(wbMap(items[j])[key]) })
}
func wbFilePath(value string) (string, error) {
	if strings.Contains(value, "\\") || strings.Contains(value, "\x00") {
		return "", iam.Invalid
	}
	for _, s := range strings.Split(value, "/") {
		if s == ".." {
			return "", iam.Invalid
		}
	}
	return path.Clean("/" + value), nil
}
func (s *Service) wbNamespaceFiles(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	directory, e := wbFilePath(r.URL.Query().Get("path"))
	if e != nil {
		return e
	}
	b, e := s.wbDo(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files/directory?path="+url.QueryEscape(directory), "", nil)
	if e != nil {
		return e
	}
	var rows []wbObject
	if json.Unmarshal(b, &rows) != nil {
		return iam.Unavailable
	}
	items := []any{}
	for _, v := range rows {
		file := wbString(v["fileName"])
		if !strings.HasPrefix(file, "/") {
			file = path.Join(directory, file)
		}
		items = append(items, wbObject{"path": file, "directory": strings.EqualFold(wbString(v["type"]), "directory"), "size_bytes": v["size"], "updated_at": wbNativeTime(v["lastModifiedTime"]), "etag": nil, "file_ref": nil, "revision": nil, "sha256": nil, "source": nil})
	}
	sortWBItems(items, "path")
	return wbTyped[f.WorkbenchNamespaceFilePage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbFileRevisions(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	file, e := wbFilePath(r.URL.Query().Get("path"))
	if e != nil {
		return e
	}
	b, e := s.wbDo(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files/revisions?path="+url.QueryEscape(file), "", nil)
	if e != nil {
		return e
	}
	var items []any
	if json.Unmarshal(b, &items) != nil {
		return iam.Unavailable
	}
	sort.Slice(items, func(i, j int) bool { return wbInt(wbMap(items[i])["revision"]) > wbInt(wbMap(items[j])["revision"]) })
	return wbTyped[f.WorkbenchNamespaceFileRevisionPage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbReadFile(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	file, e := wbFilePath(r.URL.Query().Get("path"))
	if e != nil {
		return e
	}
	revision := r.URL.Query().Get("revision")
	if revision == "" {
		return &iam.Failure{Status: 422, Code: "FILE_REVISION_REQUIRED", Message: "Select a file revision before reading"}
	}
	number, e := strconv.Atoi(revision)
	if e != nil || number < 1 {
		return iam.Invalid
	}
	b, e := s.wbDo(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files?path="+url.QueryEscape(file)+"&revision="+revision, "", nil)
	if e != nil {
		return e
	}
	etag := hash(string(b))
	w.Header().Set("ETag", `"`+etag+`"`)
	w.Header().Set("X-File-Ref", wbRef(p, "namespace", file, revision))
	w.Header().Set("X-File-SHA256", fmt.Sprintf("%x", sha256Bytes(b)))
	var origin string
	if s.IAM.Pool.QueryRow(r.Context(), `SELECT source FROM flows.file_provenance WHERE project_id=$1 AND path=$2 AND revision=$3`, p, file, number).Scan(&origin) == nil {
		w.Header().Set("X-File-Origin", origin)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if r.Header.Get("If-None-Match") == `"`+etag+`"` {
		w.WriteHeader(304)
		return nil
	}
	_, e = w.Write(b)
	return e
}
func (s *Service) wbWriteFile(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.manage", true)
	if e != nil {
		return e
	}
	var in f.WorkbenchFileWrite
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&in) != nil {
		return &iam.Failure{Status: 400, Code: "FILE_INPUT_INVALID", Message: "Check file content and path; uploads support up to 48 MiB"}
	}
	file, e := wbFilePath(in.Path)
	if e != nil || file == "/" {
		return iam.Invalid
	}
	var content []byte
	if !in.Directory {
		if in.ContentBase64 == nil {
			return iam.Invalid
		}
		content, e = base64.StdEncoding.DecodeString(*in.ContentBase64)
		if e != nil {
			return iam.Invalid
		}
	}
	var response wbObject
	e = s.IAM.Transaction(r, "flows.file.save", file, func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, namespace(p)+"/files/"+file); e != nil {
			return e
		}
		current, status, readErr := s.Adapter.Do(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files?path="+url.QueryEscape(file), "", nil)
		if readErr != nil && status != 404 {
			return dependency(readErr)
		}
		if status == 200 && (in.ExpectedEtag == nil || strings.Trim(*in.ExpectedEtag, `"`) != hash(string(current))) {
			return iam.Conflict
		}
		if status == 404 && in.ExpectedEtag != nil {
			return iam.Conflict
		}
		endpoint := "/api/v1/main/namespaces/" + namespace(p) + "/files"
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		if in.Directory {
			endpoint += "/directory"
		} else {
			part, e := form.CreateFormFile("fileContent", path.Base(file))
			if e != nil {
				return e
			}
			_, _ = part.Write(content)
		}
		_ = form.Close()
		if _, e = s.wbDo(r.Context(), "POST", endpoint+"?path="+url.QueryEscape(file), form.FormDataContentType(), b.Bytes()); e != nil {
			return e
		}
		revision := 0
		if !in.Directory {
			data, e := s.wbDo(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files/revisions?path="+url.QueryEscape(file), "", nil)
			if e != nil {
				return e
			}
			var revisions []wbObject
			_ = json.Unmarshal(data, &revisions)
			for _, v := range revisions {
				revision = max(revision, wbInt(v["revision"]))
			}
		}
		var ref any
		var rev any
		if revision > 0 {
			rev = revision
			ref = wbRef(p, "namespace", file, strconv.Itoa(revision))
		}
		if revision > 0 {
			if _, e := tx.Exec(r.Context(), `INSERT INTO flows.file_provenance(project_id,path,revision,sha256,size_bytes,created_by) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, p, file, revision, fmt.Sprintf("%x", sha256Bytes(content)), len(content), iam.Current(r).UserID); e != nil {
				return e
			}
		}
		response = wbObject{"path": file, "directory": in.Directory, "size_bytes": len(content), "etag": hash(string(content)), "file_ref": ref, "revision": rev, "sha256": fmt.Sprintf("%x", sha256Bytes(content)), "source": "keel_upload"}
		iam.Audit(r, nil, wbObject{"path": file, "revision": rev, "sha256": response["sha256"]})
		return nil
	})
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchNamespaceFile](w, 200, response)
}
func sha256Bytes(b []byte) [32]byte { return sha256.Sum256(b) }
func (s *Service) wbDeleteFile(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.manage", true)
	if e != nil {
		return e
	}
	file, e := wbFilePath(r.URL.Query().Get("path"))
	if e != nil || file == "/" {
		return iam.Invalid
	}
	current, e := s.wbDo(r.Context(), "GET", "/api/v1/main/namespaces/"+namespace(p)+"/files?path="+url.QueryEscape(file), "", nil)
	if e != nil {
		return e
	}
	if strings.Trim(r.Header.Get("If-Match"), `"`) != hash(string(current)) {
		return iam.Conflict
	}
	_, e = s.wbDo(r.Context(), "DELETE", "/api/v1/main/namespaces/"+namespace(p)+"/files?path="+url.QueryEscape(file), "", nil)
	if e == nil {
		w.WriteHeader(204)
	}
	return e
}
func (s *Service) wbBlueprints(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	offlineCatalog.Do(func() {
		b, e := os.ReadFile(filepath.Join(resourceRoot(), "index.json"))
		if e != nil {
			offlineCatalog.err = e
			return
		}
		offlineCatalog.err = json.Unmarshal(b, &offlineCatalog.items)
	})
	if offlineCatalog.err != nil {
		return iam.Unavailable
	}
	items := []any{}
	if q := strings.ToLower(r.URL.Query().Get("q")); q == "" || strings.Contains("fabric network discovery cumulus", q) {
		items = append(items, wbObject{"blueprint_id": "keel_fabric_switch_collect_v1", "title": "Fabric · Cumulus Linux discovery", "description": "Read-only original-CI collection via native SSH", "tags": []string{"fabric", "network", "ssh"}, "catalog_revision": "fabric.collection.v1"})
		items = append(items, wbObject{"blueprint_id": "keel_fabric_switch_configure_v1", "title": "Fabric · Cumulus NVUE configuration", "description": "Approved artifact, device-specific commands and actual readback via native SSH", "tags": []string{"fabric", "network", "ssh", "configuration"}, "catalog_revision": "fabric.configuration.v1"})
		items = append(items, wbObject{"blueprint_id": "keel_fabric_switch_commands_v1", "title": "Fabric · Reviewed NVUE commands", "description": "Execute only user-reviewed command vectors; no implicit apply", "tags": []string{"fabric", "network", "commands"}, "catalog_revision": "fabric.commands.v1"})
	}
	q := strings.ToLower(r.URL.Query().Get("q"))
	for _, v := range offlineCatalog.items {
		if v["kind"] != "flow" || !strings.Contains(strings.ToLower(wbString(v["title"])+wbString(v["description"])), q) {
			continue
		}
		items = append(items, wbObject{"blueprint_id": v["id"], "title": v["title"], "description": wbString(v["description"]), "tags": wbArray(v["tags"]), "catalog_revision": "8dc29343076f5f672ad3ab827c1b6d5643691d94"})
	}
	return wbTyped[f.WorkbenchBlueprintPage](w, 200, wbPage(wbSlice(items, offset, limit), len(items), offset, limit, key))
}
func (s *Service) wbBlueprint(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	id := r.PathValue("blueprint_id")
	if id == "" || strings.ContainsAny(id, "/\\.") {
		return iam.Invalid
	}
	b, e := os.ReadFile(filepath.Join(resourceRoot(), "flow", id+".yaml"))
	if id == "keel_fabric_switch_collect_v1" {
		b, e = fabricResources.ReadFile("fabric-switch-collect.yaml")
	}
	if id == "keel_fabric_switch_commands_v1" {
		b, e = []byte(deviceprogram.ReviewedCommandsBlueprint), nil
	}
	if id == "keel_fabric_switch_configure_v1" {
		b, e = fabricResources.ReadFile("fabric-switch-configure.yaml")
	}
	if e != nil {
		return iam.Missing
	}
	lines := strings.Split(string(b), "\n")
	for i, v := range lines {
		if strings.HasPrefix(v, "namespace:") {
			lines[i] = "namespace: " + namespace(p)
		}
	}
	return wbTyped[f.WorkbenchBlueprintDetail](w, 200, wbObject{"summary": wbObject{"blueprint_id": id, "title": id, "description": "", "tags": []any{}, "catalog_revision": "8dc29343076f5f672ad3ab827c1b6d5643691d94"}, "source": strings.Join(lines, "\n"), "attribution": func() string {
		if id == "keel_fabric_switch_collect_v1" || id == "keel_fabric_switch_configure_v1" || id == "keel_fabric_switch_commands_v1" {
			return "Keel · Fabric native device adapter"
		}
		return "Kestra community blueprints · Apache-2.0"
	}()})
}
func wbNativeTime(value any) any {
	if milliseconds, ok := value.(float64); ok {
		return time.UnixMilli(int64(milliseconds)).UTC()
	}
	if text, ok := value.(string); ok {
		if parsed, e := time.Parse(time.RFC3339Nano, text); e == nil {
			return parsed
		}
	}
	return nil
}
