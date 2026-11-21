package ragflow

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

type OfficialReference struct {
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	AccessedAt time.Time `json:"accessed_at"`
}

type OfficialFinder struct {
	key   string
	hosts []string
	http  *http.Client
}

func NewOfficialFinder(key string, hosts []string) *OfficialFinder {
	if key == "" {
		return nil
	}
	allowed := []string{"docs.nvidia.com", "networking-docs.nvidia.com"}
	for _, host := range hosts {
		host = strings.ToLower(strings.TrimSpace(host))
		if host == "" {
			continue
		}
		u, err := url.Parse("https://" + host)
		if err == nil && u.Hostname() == host && u.Path == "" && !slices.Contains(allowed, host) {
			allowed = append(allowed, host)
		}
		if len(allowed) >= 5 {
			break
		}
	}
	return &OfficialFinder{key: key, hosts: allowed, http: &http.Client{Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (f *OfficialFinder) Find(ctx context.Context, question string) ([]OfficialReference, error) {
	site := make([]string, len(f.hosts))
	for i, host := range f.hosts {
		site[i] = "site:" + host
	}
	query := url.Values{"q": {question + " (" + strings.Join(site, " OR ") + ")"}, "count": {"6"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.search.brave.com/res/v1/web/search?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", f.key)
	res, err := f.http.Do(req)
	if err != nil {
		return nil, errors.New("OFFICIAL_SEARCH_UNAVAILABLE")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("OFFICIAL_SEARCH_UNAVAILABLE")
	}
	var response struct {
		Web struct{ Results []struct{ Title, URL string } }
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&response) != nil {
		return nil, errors.New("OFFICIAL_SEARCH_INVALID_RESPONSE")
	}
	refs := []OfficialReference{}
	seen := map[string]bool{}
	for _, hit := range response.Web.Results {
		u, err := url.Parse(hit.URL)
		if err != nil || u.Scheme != "https" || u.User != nil || !slices.Contains(f.hosts, u.Hostname()) || strings.TrimSpace(hit.Title) == "" || seen[hit.URL] {
			continue
		}
		seen[hit.URL] = true
		refs = append(refs, OfficialReference{hit.Title, hit.URL, time.Now().UTC()})
		if len(refs) >= 3 {
			break
		}
	}
	return refs, nil
}
