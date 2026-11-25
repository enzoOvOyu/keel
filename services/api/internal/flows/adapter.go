// Package flows adapts Kestra's runtime; it owns no scheduler or workflow engine.
package flows

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Adapter struct {
	BaseURL, Username, Password string
	client                      *http.Client
	mu                          sync.Mutex
	csrf                        string
}

// Kestra 2 uses an authenticated session, not Basic Authorization on each API request.
func (a *Adapter) authenticate(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == nil {
		jar, _ := cookiejar.New(nil)
		a.client = &http.Client{Jar: jar, Timeout: 30 * time.Second}
	}
	u, err := url.Parse(a.BaseURL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("Kestra URL is not configured")
	}
	for _, c := range a.client.Jar.Cookies(u) {
		if c.Name == "BASIC_AUTH" {
			return nil
		}
	}
	b, _ := json.Marshal(map[string]string{"username": a.Username, "password": a.Password})
	req, e := http.NewRequestWithContext(ctx, "POST", a.BaseURL+"/api/v1/login", bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	resp, e := a.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("Kestra login returned HTTP %d", resp.StatusCode)
	}
	root, err := http.NewRequestWithContext(ctx, "GET", a.BaseURL+"/ui/", nil)
	if err != nil {
		return err
	}
	page, err := a.client.Do(root)
	if err != nil {
		return err
	}
	defer page.Body.Close()
	html, err := io.ReadAll(page.Body)
	if err != nil {
		return err
	}
	match := regexp.MustCompile(`<meta name="csrf-token" content="([^"]+)"`).FindSubmatch(html)
	if len(match) != 2 {
		return fmt.Errorf("Kestra CSRF token missing")
	}
	a.csrf = string(match[1])
	return nil
}
func (a *Adapter) open(ctx context.Context, method, path, contentType string, body []byte) (*http.Response, error) {
	if e := a.authenticate(ctx); e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(a.BaseURL, "/")+path, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-CSRF-TOKEN", a.csrf)
	return a.client.Do(req)
}

func (a *Adapter) Do(ctx context.Context, method, path, contentType string, body []byte) ([]byte, int, error) {
	resp, e := a.open(ctx, method, path, contentType, body)
	if e != nil {
		return nil, 503, e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return b, resp.StatusCode, &RuntimeError{StatusCode: resp.StatusCode, Message: safeProblem(b)}
	}
	return b, resp.StatusCode, e
}
func safeProblem(b []byte) string {
	var p struct {
		Detail  string `json:"detail"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(b, &p)
	if p.Detail != "" {
		return p.Detail
	}
	return p.Message
}
func (a *Adapter) JSON(ctx context.Context, method, path string, v any, out any) error {
	var b []byte
	if v != nil {
		b, _ = json.Marshal(v)
	}
	data, _, e := a.Do(ctx, method, path, "application/json", b)
	if e != nil {
		return e
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}
func (a *Adapter) Launch(ctx context.Context, ns, flow string, revision int, id string, envelope any) (nativeExecution, error) {
	b, err := json.Marshal(envelope)
	if err != nil {
		return nativeExecution{}, err
	}
	return a.LaunchFlow(ctx, ns, flow, revision, []string{"keel_execution_id:" + id}, map[string]string{"keel_request": string(b)}, nil)
}

// LaunchFlow reuses Kestra's public multipart API for ordinary Flow inputs and FILE inputs.
// Callers authorize the project, resolve file revisions and persist dispatch identity before calling.
func (a *Adapter) LaunchFlow(ctx context.Context, ns, flow string, revision int, labels []string, inputs map[string]string, files map[string][]byte) (nativeExecution, error) {
	if revision < 1 {
		return nativeExecution{}, fmt.Errorf("a saved Flow revision is required")
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	for key, value := range inputs {
		if err := form.WriteField(key, value); err != nil {
			return nativeExecution{}, err
		}
	}
	for key, value := range files {
		part, err := form.CreateFormFile(key, key)
		if err != nil {
			return nativeExecution{}, err
		}
		if _, err = part.Write(value); err != nil {
			return nativeExecution{}, err
		}
	}
	if err := form.Close(); err != nil {
		return nativeExecution{}, err
	}
	query := url.Values{"revision": {strconv.Itoa(revision)}, "labels": labels}
	path := fmt.Sprintf("/api/v1/main/executions/%s/%s?%s", url.PathEscape(ns), url.PathEscape(flow), query.Encode())
	b, _, e := a.Do(ctx, "POST", path, form.FormDataContentType(), buf.Bytes())
	var out nativeExecution
	if e == nil {
		e = json.Unmarshal(b, &out)
	}
	return out, e
}

type nativeExecution struct {
	ID           string `json:"id"`
	Namespace    string `json:"namespace"`
	FlowID       string `json:"flowId"`
	FlowRevision int    `json:"flowRevision"`
	State        struct {
		Current   string     `json:"current"`
		StartDate *time.Time `json:"startDate"`
		EndDate   *time.Time `json:"endDate"`
	} `json:"state"`
	Outputs map[string]any `json:"outputs"`
}

func state(v string) string {
	switch v {
	case "CREATED", "QUEUED", "RESTARTED":
		return "queued"
	case "RUNNING", "RETRYING", "KILLING":
		return "running"
	case "PAUSED":
		return "paused"
	case "SUCCESS":
		return "success"
	case "FAILED":
		return "failed"
	case "KILLED", "CANCELLED":
		return "cancelled"
	case "WARNING":
		return "warning"
	}
	return "unknown"
}

func terminalState(status string) bool {
	return status == "success" || status == "failed" || status == "cancelled" || status == "warning"
}

type RuntimeError struct {
	StatusCode int
	Message    string
}

func (e *RuntimeError) Error() string {
	return fmt.Sprintf("Kestra HTTP %d: %s", e.StatusCode, e.Message)
}
