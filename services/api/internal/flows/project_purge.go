package flows

import (
	"context"
	"net/http"
	"net/url"
	"path"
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
	// Iterations have their own execution IDs. Remove them before their parents.
	for _, kind := range []string{"LOOP", "NORMAL"} {
		q := url.Values{"page": {"1"}, "size": {"100"}, "filters[namespace][EQUALS]": {ns}, "filters[kind][IN]": {kind}}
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
			Results []struct{ ID, Namespace string }
		}
		if err := s.Adapter.JSON(ctx, http.MethodGet, "/api/v1/main/flows/search?"+q.Encode(), nil, &page); err != nil {
			return dependency(err)
		}
		if len(page.Results) == 0 {
			break
		}
		for _, flow := range page.Results {
			if flow.Namespace != ns || flow.ID == "" {
				return dependency(&RuntimeError{StatusCode: 502, Message: "Unexpected project Flow search result"})
			}
			if err := remove("/api/v1/main/flows/" + ns + "/" + url.PathEscape(flow.ID)); err != nil {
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
