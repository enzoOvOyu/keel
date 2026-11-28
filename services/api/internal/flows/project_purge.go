package flows

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// PurgeProject removes only this project's private engine namespace data.
func (s *Service) PurgeProject(ctx context.Context, project uuid.UUID) error {
	if s.Adapter == nil || s.Adapter.BaseURL == "" {
		return nil
	}
	for _, ns := range []string{namespace(project), firmwareNamespace(project)} {
		if err := s.purgeNamespace(ctx, ns); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) purgeNamespace(ctx context.Context, ns string) error {
	remove := func(endpoint string) error {
		_, status, err := s.Adapter.Do(ctx, http.MethodDelete, endpoint, "", nil)
		if status == http.StatusNotFound {
			return nil
		}
		return err
	}
	// Remove loop iterations first. A namespace-only pass is required for
	// executions written before Kestra started populating kind.
	for _, kind := range []string{"LOOP", ""} {
		q := url.Values{"page": {"1"}, "size": {"100"}, "filters[namespace][EQUALS]": {ns}}
		if kind != "" {
			q.Set("filters[kind][IN]", kind)
		}
		for {
			var page struct {
				Results []struct {
					ID        string
					Namespace string
					State     struct{ Current string }
				}
			}
			if err := s.Adapter.JSON(ctx, http.MethodGet, "/api/v1/main/executions/search?"+q.Encode(), nil, &page); err != nil {
				return dependency(err)
			}
			if len(page.Results) == 0 {
				break
			}
			for _, execution := range page.Results {
				if execution.Namespace != ns || execution.ID == "" {
					return dependency(&RuntimeError{StatusCode: 502, Message: "Unexpected project execution search result"})
				}
				endpoint := "/api/v1/main/executions/" + url.PathEscape(execution.ID)
				switch execution.State.Current {
				case "CREATED", "RUNNING", "PAUSED", "QUEUED", "RESTARTED", "RETRYING":
					if err := remove(endpoint + "/actions/kill"); err != nil {
						return dependency(err)
					}
				}
				if err := remove(endpoint); err != nil {
					return dependency(err)
				}
			}
		}
	}
	q := url.Values{"page": {"1"}, "size": {"100"}, "filters[namespace][EQUALS]": {ns}}
	for {
		var page struct {
			Results []struct {
				ID, Namespace string
				Revision      int
			}
		}
		if err := s.Adapter.JSON(ctx, http.MethodGet, "/api/v1/main/flows/search?"+q.Encode(), nil, &page); err != nil {
			return dependency(err)
		}
		if len(page.Results) == 0 {
			break
		}
		for _, flow := range page.Results {
			if flow.Namespace != ns || flow.ID == "" || flow.Revision < 1 {
				return dependency(&RuntimeError{StatusCode: 502, Message: "Unexpected project Flow search result"})
			}
			endpoint := "/api/v1/main/flows/" + ns + "/" + url.PathEscape(flow.ID)
			// Kestra keeps the last published revision when it writes the delete
			// marker. Replace it with a disabled definition before clearing history.
			source := fmt.Sprintf("id: %q\nnamespace: %q\ndisabled: true\ntasks:\n  - id: deleted\n    type: io.kestra.plugin.core.log.Log\n    message: Project deleted\n", flow.ID, ns)
			if _, _, err := s.Adapter.Do(ctx, http.MethodPut, endpoint, "application/x-yaml", []byte(source)); err != nil {
				return dependency(err)
			}
			var revisions []struct {
				ID, Namespace string
				Revision      int
			}
			if err := s.Adapter.JSON(ctx, http.MethodGet, endpoint+"/revisions", nil, &revisions); err != nil {
				return dependency(err)
			}
			old := url.Values{}
			for _, revision := range revisions {
				if revision.ID != flow.ID || revision.Namespace != ns || revision.Revision < 1 {
					return dependency(&RuntimeError{StatusCode: 502, Message: "Unexpected project flow revision"})
				}
				if revision.Revision <= flow.Revision {
					old.Add("revisions", strconv.Itoa(revision.Revision))
				}
			}
			if len(old) > 0 {
				if err := remove(endpoint + "/revisions?" + old.Encode()); err != nil {
					return dependency(err)
				}
			}
			if err := remove(endpoint); err != nil {
				return dependency(err)
			}
		}
	}

	files := "/api/v1/main/namespaces/" + ns + "/files"
	folders := []string{"/"}
	for len(folders) > 0 {
		dir := folders[len(folders)-1]
		folders = folders[:len(folders)-1]
		var rows []struct {
			Name string `json:"fileName"`
			Type string
		}
		err := s.Adapter.JSON(ctx, http.MethodGet, files+"/directory?path="+url.QueryEscape(dir), nil, &rows)
		if native, ok := err.(*RuntimeError); ok && native.StatusCode == http.StatusNotFound {
			continue
		}
		if err != nil {
			return dependency(err)
		}
		for _, file := range rows {
			name := file.Name
			if !strings.HasPrefix(name, "/") {
				name = path.Join(dir, name)
			}
			if strings.EqualFold(file.Type, "directory") {
				folders = append(folders, name)
				continue
			}
			if err := remove(files + "?path=" + url.QueryEscape(name)); err != nil {
				return dependency(err)
			}
		}
	}
	return nil
}
