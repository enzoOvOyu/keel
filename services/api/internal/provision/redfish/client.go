// Package redfish adapts advertised Redfish management capabilities to Provision.
package redfish

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

const rootURI = "/redfish/v1/"
const Version = "redfish.v1"
const MaxImageSize = 1 << 30

type Config struct {
	Endpoint, Username, Password string
	CAPEM                        []byte
	AllowHost                    func(host string) bool
}

type Policy struct {
	CAPEM []byte
	Hosts []string
}

func (p Policy) Connect(endpoint, username, password string) (*Client, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, problem(0, "REDFISH_ENDPOINT_INVALID")
	}
	for _, authority := range p.Hosts {
		candidate, err := url.Parse("https://" + strings.TrimSpace(authority))
		if err == nil && candidate.User == nil && candidate.Path == "" && candidate.RawQuery == "" && candidate.Fragment == "" && sameOrigin(parsed, candidate) {
			return NewClient(Config{Endpoint: endpoint, Username: username, Password: password, CAPEM: p.CAPEM, AllowHost: func(host string) bool {
				return strings.EqualFold(host, candidate.Hostname())
			}})
		}
	}
	return nil, problem(0, "REDFISH_ENDPOINT_DENIED")
}

type Client struct {
	endpoint           *url.URL
	username, password string
	http               *http.Client
}

type Error struct {
	Status        int
	Code, Message string
	Uncertain     bool
}

func (e *Error) Error() string { return e.Message }
func problem(status int, code string) *Error {
	message := map[string]string{
		"REDFISH_ENDPOINT_INVALID":         "The Redfish endpoint must be a valid HTTPS origin",
		"REDFISH_ENDPOINT_DENIED":          "The Redfish endpoint is outside the configured management scope",
		"REDFISH_CA_INVALID":               "The management CA could not be loaded",
		"REDFISH_TLS":                      "The Redfish TLS connection could not be verified",
		"REDFISH_UNREACHABLE":              "The Redfish service could not be reached",
		"REDFISH_LINK_INVALID":             "The Redfish service returned an invalid resource link",
		"REDFISH_AUTH":                     "The Redfish service rejected the credentials or session",
		"REDFISH_FORBIDDEN":                "The Redfish account does not have permission",
		"REDFISH_TARGET_CHANGED":           "The Redfish system identity differs from the approved target",
		"REDFISH_NOT_FOUND":                "The Redfish resource is unavailable",
		"REDFISH_UNSUPPORTED":              "The Redfish service has not advertised this operation for the target",
		"REDFISH_BIOS_DEPENDENCY_CONFLICT": "The proposed settings conflict with a BIOS attribute dependency",
		"REDFISH_BIOS_DEPENDENCY_UNKNOWN":  "The BIOS attribute dependency could not be verified",
		"REDFISH_INPUT":                    "The Redfish operation parameters are invalid or unsupported",
		"REDFISH_PRECONDITION":             "The Redfish settings changed after review",
		"REDFISH_RATE_LIMITED":             "The Redfish service is rate limiting requests",
		"REDFISH_REJECTED":                 "The Redfish service rejected the request",
		"REDFISH_UPSTREAM":                 "The Redfish service returned a failure",
		"REDFISH_RESPONSE":                 "The Redfish response could not be read",
		"REDFISH_DISPATCH_UNKNOWN":         "The Redfish service may have received the request; reconcile the device state before retrying",
		"REDFISH_TASK_UNKNOWN":             "The Redfish task could not be confirmed",
	}[code]
	return &Error{Status: status, Code: code, Message: message}
}

func NewClient(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/" && u.Path != "/redfish/v1" && u.Path != rootURI) {
		return nil, problem(0, "REDFISH_ENDPOINT_INVALID")
	}
	if cfg.AllowHost == nil || !cfg.AllowHost(u.Hostname()) {
		return nil, problem(0, "REDFISH_ENDPOINT_DENIED")
	}
	if cfg.Username == "" || cfg.Password == "" {
		return nil, problem(0, "REDFISH_INPUT")
	}
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}
	if len(cfg.CAPEM) > 0 && !roots.AppendCertsFromPEM(cfg.CAPEM) {
		return nil, problem(0, "REDFISH_CA_INVALID")
	}
	transport := &http.Transport{
		DialContext:            (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		IdleConnTimeout:        time.Minute,
		MaxResponseHeaderBytes: 64 << 10,
	}
	u.Path = ""
	u.RawPath = ""
	return &Client{endpoint: u, username: cfg.Username, password: cfg.Password, http: &http.Client{
		Transport: transport, Timeout: 2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func sameOrigin(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if u.Port() == "" {
			return "443"
		}
		return u.Port()
	}
	return a.Scheme == "https" && b.Scheme == "https" && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}

// normalize resolves only service-local Redfish resource locations. A response
// can supply an absolute URL, but cannot redirect credentials to another origin.
func (c *Client) normalize(ref string) (string, error) {
	u, err := url.Parse(ref)
	if err != nil || ref == "" || u.Opaque != "" || u.User != nil || u.Fragment != "" ||
		(!u.IsAbs() && u.Host != "") || (u.IsAbs() && !sameOrigin(c.endpoint, u)) {
		return "", problem(0, "REDFISH_LINK_INVALID")
	}
	clean := path.Clean(u.Path)
	if (clean != "/redfish/v1" && !strings.HasPrefix(clean, rootURI)) ||
		strings.Contains(u.Path, "\\") || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") ||
		u.Path != clean && u.Path != clean+"/" {
		return "", problem(0, "REDFISH_LINK_INVALID")
	}
	return u.RequestURI(), nil
}

type session struct{ token, location string }

type response struct {
	status   int
	location string
	token    string
	etag     string
	body     []byte
}

var messageIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{1,100}$`)

func (c *Client) request(ctx context.Context, s session, method, ref, contentType string, body io.Reader, size int64, ifMatch string) (response, error) {
	rel, err := c.normalize(ref)
	if err != nil {
		return response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint.String()+rel, body)
	if err != nil {
		return response{}, problem(0, "REDFISH_INPUT")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	if size >= 0 {
		req.ContentLength = size
	}
	req.Header.Set("Accept", "application/json")
	if s.token != "" {
		req.Header.Set("X-Auth-Token", s.token)
	} else {
		req.SetBasicAuth(c.username, c.password)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var certificate *tls.CertificateVerificationError
		if errors.As(err, &certificate) {
			return response{}, problem(0, "REDFISH_TLS")
		}
		return response{}, problem(0, "REDFISH_UNREACHABLE")
	}
	defer resp.Body.Close()
	const maxJSON = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if err != nil || len(raw) > maxJSON {
		return response{status: resp.StatusCode}, problem(resp.StatusCode, "REDFISH_RESPONSE")
	}
	result := response{status: resp.StatusCode, location: resp.Header.Get("Location"), token: resp.Header.Get("X-Auth-Token"), etag: resp.Header.Get("ETag"), body: raw}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code := "REDFISH_REJECTED"
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			code = "REDFISH_AUTH"
		case resp.StatusCode == http.StatusForbidden:
			code = "REDFISH_FORBIDDEN"
		case resp.StatusCode == http.StatusPreconditionFailed:
			code = "REDFISH_PRECONDITION"
		case resp.StatusCode == http.StatusTooManyRequests:
			code = "REDFISH_RATE_LIMITED"
		case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
			code = "REDFISH_NOT_FOUND"
		case resp.StatusCode >= 500:
			code = "REDFISH_UPSTREAM"
		}
		p := problem(resp.StatusCode, code)
		var e struct {
			Error struct {
				Code     string
				Extended []struct{ MessageID string } `json:"@Message.ExtendedInfo"`
			}
		}
		if json.Unmarshal(raw, &e) == nil {
			id := e.Error.Code
			if len(e.Error.Extended) > 0 {
				id = e.Error.Extended[0].MessageID
			}
			if messageIDPattern.MatchString(id) {
				p.Message += " (" + id + ")"
			}
		}
		return result, p
	}
	return result, nil
}

func (c *Client) requestJSON(ctx context.Context, s session, method, ref string, value any) (response, error) {
	return c.conditionalJSON(ctx, s, method, ref, value, "")
}

func (c *Client) conditionalJSON(ctx context.Context, s session, method, ref string, value any, ifMatch string) (response, error) {
	var body io.Reader
	var size int64
	var contentType string
	if value != nil {
		raw, err := json.Marshal(value)
		if err != nil {
			return response{}, problem(0, "REDFISH_INPUT")
		}
		body, size, contentType = bytes.NewReader(raw), int64(len(raw)), "application/json"
	}
	return c.request(ctx, s, method, ref, contentType, body, size, ifMatch)
}

func (c *Client) get(ctx context.Context, s session, ref string, to any) error {
	res, err := c.requestJSON(ctx, s, http.MethodGet, ref, nil)
	if err != nil {
		return err
	}
	if json.Unmarshal(res.body, to) != nil {
		return problem(res.status, "REDFISH_RESPONSE")
	}
	return nil
}

type serviceRoot struct {
	RedfishVersion, UUID                                                                               string
	Systems, Managers, Chassis, AccountService, SessionService, UpdateService, TaskService, Registries link
}

func (c *Client) open(ctx context.Context) (serviceRoot, session, error) {
	var root serviceRoot
	if err := c.get(ctx, session{}, rootURI, &root); err != nil {
		return root, session{}, err
	}
	if root.SessionService.URI == "" {
		return root, session{}, nil
	}
	var ss struct {
		ServiceEnabled *bool
		Sessions       link
	}
	if err := c.get(ctx, session{}, root.SessionService.URI, &ss); err != nil {
		return root, session{}, err
	}
	if (ss.ServiceEnabled != nil && !*ss.ServiceEnabled) || ss.Sessions.URI == "" {
		return root, session{}, nil
	}
	res, err := c.requestJSON(ctx, session{}, http.MethodPost, ss.Sessions.URI, map[string]string{"UserName": c.username, "Password": c.password})
	if err != nil {
		return root, session{}, err
	}
	location, err := c.normalize(res.location)
	if err != nil {
		return root, session{}, err
	}
	if res.token == "" {
		return root, session{}, problem(res.status, "REDFISH_RESPONSE")
	}
	return root, session{token: res.token, location: location}, nil
}

func (c *Client) close(s session) {
	defer c.http.CloseIdleConnections()
	if s.location == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = c.requestJSON(ctx, s, http.MethodDelete, s.location, nil)
}
