// Package admin 提供平台设置、存储及日志适配；不接收业务导入或任意日志摄入。
package admin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/platform/storage"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Admin struct {
	HTTP         *iam.HTTP
	Secrets      secretstore.SecretStore
	Gateway      *aigateway.Gateway
	Policy       egress.Policy
	LokiURL      string
	Development  bool
	StorageHosts map[string]bool
	Client       *http.Client
}

func (a *Admin) one(w http.ResponseWriter, r *http.Request, q string, args ...any) error {
	var data []byte
	if e := a.HTTP.Service.Pool.QueryRow(r.Context(), q, args...).Scan(&data); e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(data))
	return nil
}
func (a *Admin) Register(m *http.ServeMux) {
	h := a.HTTP
	h.Route(m, "GET /api/v1/admin/settings", "platform.settings.read", func(w http.ResponseWriter, r *http.Request) error {
		return a.one(w, r, `SELECT to_jsonb(s)-'singleton' FROM platform.settings s`)
	})
	h.Route(m, "PATCH /api/v1/admin/settings", "platform.settings.manage", a.saveSettings)
	h.Route(m, "GET /api/v1/admin/storage", "platform.storage.read", func(w http.ResponseWriter, r *http.Request) error {
		return a.one(w, r, `SELECT jsonb_build_object('endpoint',endpoint,'region',region,'bucket',bucket,'path_style',path_style,'max_bytes',max_bytes,'credential_configured',true,'revision',revision) FROM platform.storage_config`)
	})
	h.Route(m, "PUT /api/v1/admin/storage/config", "platform.storage.manage", a.saveStorage)
	h.Route(m, "POST /api/v1/admin/storage/test", "platform.storage.manage", func(w http.ResponseWriter, r *http.Request) error {
		store, e := a.storage(r.Context())
		if e != nil {
			return iam.ErrUnavailable
		}
		key := "platform/connection-tests/" + uuid.NewString()
		defer store.Delete(context.Background(), key)
		body := "keel-storage-test"
		sum := sha256.Sum256([]byte(body))
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		e = store.Put(ctx, key, strings.NewReader(body), int64(len(body)), "text/plain", base64.StdEncoding.EncodeToString(sum[:]))
		if e == nil {
			_, e = store.Head(ctx, key)
		}
		if e == nil {
			e = store.Delete(ctx, key)
		}
		audit := iam.AuditFor(w, r, "storage.test", "storage")
		if e != nil {
			audit.Outcome = "failed"
		}
		if auditErr := iam.AppendAudit(r.Context(), h.Service.Pool, audit); auditErr != nil {
			return auditErr
		}
		if e != nil {
			return iam.ErrUnavailable
		}
		iam.OK(w)
		return nil
	})
	h.Route(m, "GET /api/v1/admin/storage/health", "platform.storage.read", func(w http.ResponseWriter, r *http.Request) error {
		store, e := a.storage(r.Context())
		if e != nil {
			return iam.ErrUnavailable
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if e = store.Ping(ctx); e != nil {
			return iam.ErrUnavailable
		}
		iam.OK(w)
		return nil
	})
	h.Route(m, "GET /api/v1/admin/platform-logs", "platform.logs.read", a.logs)
	a.registerAI(m)
}
func (a *Admin) saveSettings(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name     string `json:"platform_name"`
		Locale   string `json:"default_locale"`
		Timezone string `json:"timezone"`
		Hours    int    `json:"session_hours"`
		MaxBytes int64  `json:"upload_max_bytes"`
		Audit    string `json:"audit_retention_reference"`
		Logs     string `json:"log_retention_reference"`
		Message  string `json:"maintenance_message"`
		Revision int64  `json:"revision"`
	}
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	rev, e := iam.Revision(r)
	if e != nil {
		return e
	}
	if in.Name == "" || len(in.Name) > 120 || (in.Locale != "zh-CN" && in.Locale != "en-US") || in.Timezone != "UTC" || in.Hours < 1 || in.Hours > 24 || in.MaxBytes < 1024 || in.MaxBytes > 1<<30 || len(in.Message) > 500 {
		return iam.ErrInput
	}
	e = a.HTTP.Service.Mutate(r.Context(), iam.AuditFor(w, r, "settings.save", "settings"), func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `UPDATE platform.settings SET platform_name=$1,default_locale=$2,timezone=$3,session_hours=$4,upload_max_bytes=$5,audit_retention_reference=$6,log_retention_reference=$7,maintenance_message=$8,revision=revision+1 WHERE revision=$9`, in.Name, in.Locale, in.Timezone, in.Hours, in.MaxBytes, in.Audit, in.Logs, in.Message, rev)
		if e == nil && tag.RowsAffected() != 1 {
			return iam.ErrConflict
		}
		return e
	})
	if e != nil {
		return e
	}
	return a.one(w, r, `SELECT to_jsonb(s)-'singleton' FROM platform.settings s`)
}
func (a *Admin) validStorage(raw string) error {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return iam.ErrInput
	}
	if a.Development && u.Scheme == "http" && a.StorageHosts[u.Hostname()] {
		return nil
	}
	return a.Policy.Validate(raw)
}
func (a *Admin) saveStorage(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Endpoint  string `json:"endpoint"`
		Region    string `json:"region"`
		Bucket    string `json:"bucket"`
		PathStyle bool   `json:"path_style"`
		Max       int64  `json:"max_bytes"`
		Access    string `json:"access_key"`
		Secret    string `json:"secret_key"`
	}
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	rev, e := iam.Revision(r)
	if e != nil {
		return e
	}
	if a.validStorage(in.Endpoint) != nil || in.Region == "" || in.Bucket == "" || in.Max < 1024 || in.Max > 1<<30 {
		return iam.ErrInput
	}
	var access, secret uuid.UUID
	var owner string
	e = a.HTTP.Service.Pool.QueryRow(r.Context(), `SELECT access_secret_ref,secret_secret_ref,secret_owner FROM platform.storage_config`).Scan(&access, &secret, &owner)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if in.Access != "" || in.Secret != "" {
		if in.Access == "" || in.Secret == "" {
			return iam.ErrInput
		}
		owner = "storage/" + uuid.NewString()
		access, e = a.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "s3_access_key", Scope: "platform", Owner: owner}, []byte(in.Access))
		if e != nil {
			return iam.ErrUnavailable
		}
		secret, e = a.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "s3_secret_key", Scope: "platform", Owner: owner}, []byte(in.Secret))
		if e != nil {
			return iam.ErrUnavailable
		}
	}
	if access == uuid.Nil || secret == uuid.Nil {
		return iam.ErrInput
	}
	e = a.HTTP.Service.Mutate(r.Context(), iam.AuditFor(w, r, "storage.save", "storage"), func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `INSERT INTO platform.storage_config(singleton,endpoint,region,bucket,path_style,max_bytes,access_secret_ref,secret_secret_ref,secret_owner) VALUES(true,$1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(singleton) DO UPDATE SET endpoint=$1,region=$2,bucket=$3,path_style=$4,max_bytes=$5,access_secret_ref=$6,secret_secret_ref=$7,secret_owner=$8,revision=platform.storage_config.revision+1 WHERE platform.storage_config.revision=$9`, in.Endpoint, in.Region, in.Bucket, in.PathStyle, in.Max, access, secret, owner, rev)
		if e == nil && tag.RowsAffected() != 1 {
			return iam.ErrConflict
		}
		return e
	})
	if e != nil {
		return e
	}
	return a.one(w, r, `SELECT jsonb_build_object('endpoint',endpoint,'region',region,'bucket',bucket,'path_style',path_style,'max_bytes',max_bytes,'credential_configured',true,'revision',revision) FROM platform.storage_config`)
}
func (a *Admin) storage(ctx context.Context) (*storage.Store, error) {
	var c storage.Config
	var owner string
	var access, secret uuid.UUID
	e := a.HTTP.Service.Pool.QueryRow(ctx, `SELECT endpoint,region,bucket,path_style,max_bytes,access_secret_ref,secret_secret_ref,secret_owner FROM platform.storage_config`).Scan(&c.Endpoint, &c.Region, &c.Bucket, &c.PathStyle, &c.MaxBytes, &access, &secret, &owner)
	if e != nil {
		return nil, e
	}
	if a.validStorage(c.Endpoint) != nil {
		return nil, iam.ErrInput
	}
	key, e := a.Secrets.Get(ctx, access, secretstore.Identity{Purpose: "s3_access_key", Scope: "platform", Owner: owner})
	if e != nil {
		return nil, e
	}
	defer clear(key)
	value, e := a.Secrets.Get(ctx, secret, secretstore.Identity{Purpose: "s3_secret_key", Scope: "platform", Owner: owner})
	if e != nil {
		return nil, e
	}
	defer clear(value)
	c.AccessKey = string(key)
	c.SecretKey = string(value)
	if !a.StorageHosts[mustHost(c.Endpoint)] {
		c.HTTPClient = a.Policy.Client(10 * time.Second)
	}
	return storage.New(ctx, c)
}
func mustHost(raw string) string { u, _ := url.Parse(raw); return u.Hostname() }
func (a *Admin) StorageHealth(ctx context.Context) error {
	s, e := a.storage(ctx)
	if e != nil {
		return e
	}
	return s.Ping(ctx)
}
func (a *Admin) logs(w http.ResponseWriter, r *http.Request) error {
	if e := iam.AppendAudit(r.Context(), a.HTTP.Service.Pool, iam.AuditFor(w, r, "logs.query", "logs")); e != nil {
		return e
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 200 {
			return iam.ErrInput
		}
		limit = n
	}
	end := time.Now().UnixNano()
	skip := 0
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil {
			return iam.ErrInput
		}
		if _, e = fmt.Sscanf(string(b), "%d:%d", &end, &skip); e != nil || skip < 0 || skip > 1000 {
			return iam.ErrInput
		}
	}
	query := `{service_name="keel-api"}`
	if q := r.URL.Query().Get("q"); q != "" {
		if len(q) > 128 {
			return iam.ErrInput
		}
		query += " | request_id = " + strconv.Quote(q)
	}
	for _, key := range []string{"request_id", "trace_id", "severity_text", "module"} {
		if value := r.URL.Query().Get(key); value != "" {
			if len(value) > 128 {
				return iam.ErrInput
			}
			query += " | " + key + " = " + strconv.Quote(value)
		}
	}
	params := url.Values{"query": {query}, "limit": {strconv.Itoa(limit + skip + 1)}, "direction": {"backward"}, "start": {strconv.FormatInt(end-int64(24*time.Hour), 10)}, "end": {strconv.FormatInt(end, 10)}}
	req, e := http.NewRequestWithContext(r.Context(), "GET", strings.TrimRight(a.LokiURL, "/")+"/loki/api/v1/query_range?"+params.Encode(), nil)
	if e != nil {
		return iam.ErrUnavailable
	}
	resp, e := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if e != nil {
		return iam.ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return iam.ErrUnavailable
	}
	var payload struct {
		Data struct {
			Result []struct {
				Stream map[string]string   `json:"stream"`
				Values [][]json.RawMessage `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if e = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); e != nil {
		return iam.ErrUnavailable
	}
	type entry struct {
		Timestamp string `json:"timestamp"`
		Severity  string `json:"severity"`
		Service   string `json:"service"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		TraceID   string `json:"trace_id"`
		ns        int64
	}
	entries := []entry{}
	for _, stream := range payload.Data.Result {
		for _, values := range stream.Values {
			if len(values) < 2 {
				continue
			}
			var timestamp, message string
			if json.Unmarshal(values[0], &timestamp) != nil || json.Unmarshal(values[1], &message) != nil {
				continue
			}
			ns, e := strconv.ParseInt(timestamp, 10, 64)
			if e != nil {
				continue
			}
			meta := map[string]string{}
			for k, v := range stream.Stream {
				meta[k] = v
			}
			if len(values) > 2 {
				_ = json.Unmarshal(values[2], &meta)
			}
			// 只导出已知日志消息和安全字段，避免后端误写任意 payload 后通过查询泄露。
			if message != "http_request" && message != "server_started" && message != "storage_unavailable" {
				message = "application_event"
			}
			entries = append(entries, entry{time.Unix(0, ns).UTC().Format(time.RFC3339Nano), meta["detected_level"], "keel-api", message, meta["request_id"], meta["trace_id"], ns})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].ns == entries[j].ns {
			return entries[i].RequestID < entries[j].RequestID
		}
		return entries[i].ns > entries[j].ns
	})
	if skip > len(entries) {
		skip = len(entries)
	}
	entries = entries[skip:]
	more := len(entries) > limit
	var next *string
	if more {
		entries = entries[:limit]
		last := entries[len(entries)-1].ns
		count := 0
		for _, row := range entries {
			if row.ns == last {
				count++
			}
		}
		if last == end {
			count += skip
		}
		cursor := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d:%d", last, count)))
		next = &cursor
	}
	iam.JSON(w, 200, map[string]any{"items": entries, "next_cursor": next, "has_more": more})
	return nil
}
