package flows

import (
	"encoding/json"
	"keel/services/api/internal/iam"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var offlineCatalog struct {
	sync.Once
	items []map[string]any
	err   error
}

func resourceRoot() string {
	if value := os.Getenv("KEEL_FLOWS_RESOURCES"); value != "" {
		return value
	}
	return "../../apps/web/public/flows-workbench/offline"
}
func (s *Service) offlineBlueprints(w http.ResponseWriter, r *http.Request, path, ns string) error {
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
	v := strings.Split(strings.TrimPrefix(path, "/api/v1/main/blueprints/offline/v1/blueprints/kinds/"), "/")
	if len(v) < 3 {
		return iam.Invalid
	}
	kind := v[0]
	if v[1] == "versions" {
		if strings.HasSuffix(path, "/tags") {
			tags := map[string]bool{}
			for _, item := range offlineCatalog.items {
				if item["kind"] == kind {
					for _, key := range []string{"tags", "subTags"} {
						if values, ok := item[key].([]any); ok {
							for _, v := range values {
								if tag, ok := v.(string); ok {
									tags[tag] = true
								}
							}
						}
					}
				}
			}
			names := []string{}
			for name := range tags {
				names = append(names, name)
			}
			sort.Strings(names)
			result := []map[string]string{}
			for _, name := range names {
				result = append(result, map[string]string{"id": name, "name": name})
			}
			iam.JSON(w, 200, result)
			return nil
		}
		q := strings.ToLower(r.URL.Query().Get("q"))
		matches := []map[string]any{}
		for _, item := range offlineCatalog.items {
			if item["kind"] == kind && (q == "" || strings.Contains(strings.ToLower(item["title"].(string)+" "+item["id"].(string)), q)) {
				matches = append(matches, item)
			}
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("size"))
		if page < 1 {
			page = 1
		}
		if size < 1 || size > 200 {
			size = 24
		}
		start := (page - 1) * size
		if start > len(matches) {
			start = len(matches)
		}
		end := start + size
		if end > len(matches) {
			end = len(matches)
		}
		iam.JSON(w, 200, map[string]any{"results": matches[start:end], "total": len(matches)})
		return nil
	}
	id := v[1]
	var found map[string]any
	for _, item := range offlineCatalog.items {
		if item["id"] == id && item["kind"] == kind {
			found = item
			break
		}
	}
	if found == nil {
		return iam.Missing
	}
	source, err := os.ReadFile(filepath.Join(resourceRoot(), kind, id+".yaml"))
	if err != nil {
		return iam.Missing
	}
	lines := strings.Split(string(source), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "namespace:") {
			lines[i] = "namespace: " + ns
		}
	}
	source = []byte(strings.Join(lines, "\n"))
	if strings.HasSuffix(path, "/source") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err = w.Write(source)
		return err
	}
	if strings.HasSuffix(path, "/graph") {
		b, status, e := s.Adapter.Do(r.Context(), "POST", "/api/v1/main/flows/graph", "application/x-yaml", source)
		if e != nil {
			return dependency(e)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, e = w.Write(b)
		return e
	}
	out := map[string]any{}
	for k, v := range found {
		out[k] = v
	}
	out["source"] = string(source)
	iam.JSON(w, 200, out)
	return nil
}
