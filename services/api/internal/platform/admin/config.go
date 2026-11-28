package admin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/egress"
	api "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/platform/storage"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Admin struct {
	IAM            *iam.Service
	Secrets        secretstore.SecretStore
	Policy         egress.Policy
	LokiURL        string
	InitialStorage storage.Config
}

const storageJSON = `jsonb_build_object('endpoint',endpoint,'region',region,'bucket',bucket,'path_style',path_style,'max_bytes',max_bytes,'credential_configured',true,'revision',revision)`
const providerJSON = `(to_jsonb(p)-'secret_ref'-'secret_owner')||jsonb_build_object('secret_configured',true)`

func (a *Admin) Register(m *http.ServeMux) {
	s := a.IAM
	a.registerModels(m)
	s.Route(m, "GET /api/v1/admin/settings", "platform.settings.read", func(w http.ResponseWriter, r *http.Request) error {
		return s.One(w, r, `SELECT to_jsonb(s)-'singleton' FROM platform.settings s WHERE singleton`)
	})
	s.Route(m, "PATCH /api/v1/admin/settings", "platform.settings.manage", a.saveSettings)
	s.Route(m, "GET /api/v1/admin/storage", "platform.storage.read", a.getStorage)
	s.Route(m, "PUT /api/v1/admin/storage/config", "platform.storage.manage", a.saveStorage)
	for _, action := range []string{"test", "health"} {
		method, permission := "POST", "platform.storage.manage"
		if action == "health" {
			method, permission = "GET", "platform.storage.read"
		}
		s.Route(m, method+" /api/v1/admin/storage/"+action, permission, func(w http.ResponseWriter, r *http.Request) error {
			var e error
			if action == "test" {
				e = a.storageProbe(r.Context(), true)
			} else {
				e = a.StorageHealth(r.Context())
			}
			if e != nil {
				return iam.Unavailable
			}
			iam.OK(w)
			return nil
		})
	}
	s.Route(m, "GET /api/v1/admin/platform-logs", "platform.logs.read", a.logs)
	s.Route(m, "GET /api/v1/admin/ai/providers", "platform.ai.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		return s.List(w, r, `SELECT provider_id::text,`+providerJSON+` FROM platform.ai_provider p WHERE provider_id::text>$1 AND ($3='' OR display_name ILIKE '%'||$3||'%') ORDER BY provider_id::text LIMIT $2`)
	})
	s.Route(m, "GET /api/v1/admin/ai/providers/{provider_id}", "platform.ai.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := iam.ID(r, "provider_id")
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+providerJSON+` FROM platform.ai_provider p WHERE provider_id=$1`, id)
	})
	s.Route(m, "POST /api/v1/admin/ai/providers/test", "platform.ai.providers.manage", a.testProviderConnection)
	s.Route(m, "POST /api/v1/admin/ai/providers", "platform.ai.providers.manage", a.saveProvider)
	s.Route(m, "PATCH /api/v1/admin/ai/providers/{provider_id}", "platform.ai.providers.manage", a.saveProvider)
	s.Route(m, "POST /api/v1/admin/ai/providers/{provider_id}/models/test", "platform.ai.providers.manage", func(w http.ResponseWriter, r *http.Request) error {
		var in api.ModelTest
		provider, err := iam.ID(r, "provider_id")
		if err != nil || iam.Decode(r, &in) != nil || in.ModelId == uuid.Nil {
			return iam.Invalid
		}
		var belongs bool
		if err = s.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform.ai_model WHERE model_id=$1 AND provider_id=$2)`, in.ModelId, provider).Scan(&belongs); err != nil {
			return err
		}
		if !belongs {
			return iam.Missing
		}
		gateway := aigateway.Service{IAM: a.IAM, Secrets: a.Secrets, Policy: a.Policy, Enabled: true}
		if err = gateway.TestModel(r.Context(), iam.Current(r).UserID, in.ModelId); err != nil {
			var failure *iam.Failure
			if errors.As(err, &failure) {
				return failure
			}
			return iam.Unavailable
		}
		iam.OK(w)
		return nil
	})
	// 用户将模型调用、能力测试和路由细化推迟到 Kickoff；保留契约路径，明确报告尚未开放。
	for _, action := range []string{"test", "enable"} {
		s.Route(m, "POST /api/v1/admin/ai/providers/{provider_id}/"+action, "platform.ai.providers.manage", func(w http.ResponseWriter, r *http.Request) error {
			return &iam.Failure{Status: 409, Code: "AI_INTEGRATION_DEFERRED", Message: "Provider credentials can be configured; model integration is deferred to Kickoff Skill"}
		})
	}
	s.Route(m, "POST /api/v1/admin/ai/providers/{provider_id}/disable", "platform.ai.providers.manage", func(w http.ResponseWriter, r *http.Request) error {
		id, e := iam.ID(r, "provider_id")
		if e != nil {
			return e
		}
		e = s.Transaction(r, "ai.provider.disable", id.String(), func(tx pgx.Tx) error {
			tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_provider SET enabled=false,revision=revision+1 WHERE provider_id=$1`, id)
			return iam.Changed(tag.RowsAffected(), e)
		})
		if e == nil {
			iam.OK(w)
		}
		return e
	})
}
func (a *Admin) saveSettings(w http.ResponseWriter, r *http.Request) error {
	var in api.Settings
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.PlatformName) == "" || in.SessionHours < 1 || in.SessionHours > 24 || in.UploadMaxBytes < 1024 || in.UploadMaxBytes > 1073741824 || (in.DefaultLocale != "zh-CN" && in.DefaultLocale != "en-US") || in.Timezone != "UTC" {
		return iam.Invalid
	}
	rev, e := iam.Revision(r)
	if e != nil {
		return e
	}
	iam.Audit(r, nil, map[string]any{"platform_name": in.PlatformName, "default_locale": in.DefaultLocale, "session_hours": in.SessionHours, "upload_max_bytes": in.UploadMaxBytes})
	e = a.IAM.Transaction(r, "settings.save", "platform", func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `UPDATE platform.settings SET platform_name=$1,default_locale=$2,timezone=$3,session_hours=$4,upload_max_bytes=$5,audit_retention_reference=$6,log_retention_reference=$7,maintenance_message=$8,revision=revision+1 WHERE singleton AND revision=$9`, in.PlatformName, in.DefaultLocale, in.Timezone, in.SessionHours, in.UploadMaxBytes, in.AuditRetentionReference, in.LogRetentionReference, in.MaintenanceMessage, rev)
		return iam.Changed(tag.RowsAffected(), e)
	})
	if e != nil {
		return e
	}
	return a.IAM.One(w, r, `SELECT to_jsonb(s)-'singleton' FROM platform.settings s WHERE singleton`)
}
func (a *Admin) getStorage(w http.ResponseWriter, r *http.Request) error {
	return a.IAM.One(w, r, `SELECT `+storageJSON+` FROM platform.storage_config WHERE singleton`)
}
func (a *Admin) saveStorage(w http.ResponseWriter, r *http.Request) error {
	var in api.StorageWrite
	if iam.Decode(r, &in) != nil || a.Policy.Validate(in.Endpoint) != nil || strings.TrimSpace(in.Bucket) == "" || in.Region == "" || in.MaxBytes < 1024 || in.MaxBytes > 1073741824 {
		return iam.Invalid
	}
	rev, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var access, secret uuid.UUID
	var owner string
	if e = a.IAM.Pool.QueryRow(r.Context(), `SELECT access_secret_ref,secret_secret_ref,secret_owner FROM platform.storage_config WHERE singleton`).Scan(&access, &secret, &owner); e != nil {
		return e
	}
	if (in.AccessKey == "") != (in.SecretKey == "") {
		return iam.Invalid
	}
	if in.AccessKey != "" {
		owner = "storage/" + iam.Random()
		access, e = a.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "s3_access_key", Scope: "platform", Owner: owner}, []byte(in.AccessKey))
		if e != nil {
			return iam.Unavailable
		}
		secret, e = a.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "s3_secret_key", Scope: "platform", Owner: owner}, []byte(in.SecretKey))
		if e != nil {
			return iam.Unavailable
		}
	}
	iam.Audit(r, nil, map[string]any{"endpoint": in.Endpoint, "bucket": in.Bucket, "region": in.Region, "credentials_replaced": in.AccessKey != ""})
	e = a.IAM.Transaction(r, "storage.save", "platform", func(tx pgx.Tx) error {
		tag, e := tx.Exec(r.Context(), `UPDATE platform.storage_config SET endpoint=$1,region=$2,bucket=$3,path_style=$4,max_bytes=$5,access_secret_ref=$6,secret_secret_ref=$7,secret_owner=$8,revision=revision+1 WHERE singleton AND revision=$9`, in.Endpoint, in.Region, in.Bucket, in.PathStyle, in.MaxBytes, access, secret, owner, rev)
		return iam.Changed(tag.RowsAffected(), e)
	})
	if e != nil {
		return e
	}
	return a.getStorage(w, r)
}
func (a *Admin) BootstrapStorage(ctx context.Context) error {
	var exists bool
	if e := a.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform.storage_config)`).Scan(&exists); e != nil || exists {
		return e
	}
	c := a.InitialStorage
	if c.Endpoint == "" || c.AccessKey == "" {
		return nil
	}
	owner := "storage/config/" + iam.Random()
	access, e := a.Secrets.Put(ctx, secretstore.Identity{Purpose: "s3_access_key", Scope: "platform", Owner: owner}, []byte(c.AccessKey))
	if e != nil {
		return e
	}
	secret, e := a.Secrets.Put(ctx, secretstore.Identity{Purpose: "s3_secret_key", Scope: "platform", Owner: owner}, []byte(c.SecretKey))
	if e != nil {
		return e
	}
	_, e = a.IAM.Pool.Exec(ctx, `INSERT INTO platform.storage_config(singleton,endpoint,region,bucket,path_style,max_bytes,access_secret_ref,secret_secret_ref,secret_owner) VALUES(true,$1,$2,$3,$4,67108864,$5,$6,$7) ON CONFLICT DO NOTHING`, c.Endpoint, c.Region, c.Bucket, c.PathStyle, access, secret, owner)
	return e
}
func (a *Admin) StorageHealth(ctx context.Context) error { return a.storageProbe(ctx, false) }

// ObjectStorage resolves the currently configured S3 provider; modules never fall back to local files.
func (a *Admin) ObjectStorage(ctx context.Context) (storage.ObjectStore, error) {
	store, err := a.objectStorage(ctx)
	if err != nil {
		return nil, err
	}
	return store, nil
}

func (a *Admin) objectStorage(ctx context.Context) (*storage.Store, error) {
	var c storage.Config
	var access, secret uuid.UUID
	var owner string
	if e := a.IAM.Pool.QueryRow(ctx, `SELECT endpoint,region,bucket,path_style,max_bytes,access_secret_ref,secret_secret_ref,secret_owner FROM platform.storage_config WHERE singleton`).Scan(&c.Endpoint, &c.Region, &c.Bucket, &c.PathStyle, &c.MaxBytes, &access, &secret, &owner); e != nil {
		return nil, e
	}
	if a.Policy.Validate(c.Endpoint) != nil {
		return nil, iam.Invalid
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
	c.AccessKey, c.SecretKey = string(key), string(value)
	c.HTTPClient = a.Policy.Client(15 * time.Second)
	store, e := storage.New(ctx, c)
	if e != nil {
		return nil, e
	}
	return store, nil
}

func (a *Admin) PurgeProjectObjects(ctx context.Context, tenant, project uuid.UUID, keys []string) error {
	store, err := a.objectStorage(ctx)
	if err != nil {
		return err
	}
	prefixes := []string{
		"kickoff/" + tenant.String() + "/" + project.String() + "/",
		"fabric/" + project.String() + "/imports/",
		"tenant/" + tenant.String() + "/project/" + project.String() + "/provision/",
	}
	for _, prefix := range prefixes {
		if err := store.DeletePrefix(ctx, prefix); err != nil {
			return err
		}
	}
	for _, key := range keys {
		if slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(key, prefix) }) {
			continue
		}
		if err := store.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
}
func (a *Admin) storageProbe(ctx context.Context, write bool) error {
	store, e := a.ObjectStorage(ctx)
	if e != nil {
		return e
	}

	if !write {
		return store.(*storage.Store).Ping(ctx)
	}
	name := ".keel/connection-tests/" + uuid.NewString()
	if e = store.Put(ctx, name, strings.NewReader("keel"), 4, "text/plain", ""); e != nil {
		return e
	}
	defer store.Delete(ctx, name)
	if _, e = store.Head(ctx, name); e != nil {
		return e
	}
	return store.Delete(ctx, name)
}
func (a *Admin) saveProvider(w http.ResponseWriter, r *http.Request) error {
	var in api.ProviderWrite
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.DisplayName) == "" || (string(in.Protocol) != "openai_chat_completions" && string(in.Protocol) != "openai_responses") || a.Policy.Validate(in.BaseUrl) != nil {
		return iam.Invalid
	}
	if in.InitialModel != nil {
		if r.Method != "POST" || !validModel(in.InitialModel.ProviderModelName, in.InitialModel.ContextLimit, in.InitialModel.OutputLimit) {
			return iam.Invalid
		}
		if !a.IAM.Allowed(r.Context(), iam.Current(r).UserID, "platform.ai.models.manage", nil, nil, nil) {
			return iam.Denied
		}
	}
	id := uuid.New()
	rev := int64(0)
	var ref uuid.UUID
	owner := ""
	var e error
	if r.Method == "PATCH" {
		id, e = iam.ID(r, "provider_id")
		if e != nil {
			return e
		}
		rev, e = iam.Revision(r)
		if e != nil {
			return e
		}
		if e = a.IAM.Pool.QueryRow(r.Context(), `SELECT secret_ref,secret_owner FROM platform.ai_provider WHERE provider_id=$1`, id).Scan(&ref, &owner); e != nil {
			return e
		}
	}
	if in.ApiKey != "" {
		owner = "ai/" + id.String() + "/" + iam.Random()
		ref, e = a.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: owner}, []byte(in.ApiKey))
		if e != nil {
			return iam.Unavailable
		}
	}
	if ref == uuid.Nil {
		return iam.Invalid
	}
	iam.Audit(r, nil, map[string]any{"display_name": in.DisplayName, "base_url": in.BaseUrl, "protocol": in.Protocol, "secret_replaced": in.ApiKey != ""})
	e = a.IAM.Transaction(r, "ai.provider.save", id.String(), func(tx pgx.Tx) error {
		if r.Method == "POST" {
			_, e := tx.Exec(r.Context(), `INSERT INTO platform.ai_provider(provider_id,display_name,base_url,secret_ref,secret_owner,protocol,region,policy_evidence,retention_terms,training_terms,timeout_seconds,concurrency_limit) VALUES($1,$2,$3,$4,$5,$6,'','','','',30,2)`, id, in.DisplayName, aigateway.BaseURL(in.BaseUrl), ref, owner, in.Protocol)
			if e != nil {
				return e
			}
			if in.InitialModel != nil {
				if !a.IAM.AllowedWithDB(r.Context(), tx, iam.Current(r).UserID, "platform.ai.models.manage", nil, nil, nil) {
					return iam.Denied
				}
				_, e = tx.Exec(r.Context(), `INSERT INTO platform.ai_model(model_id,provider_id,provider_model_name,context_limit,output_limit) VALUES($1,$2,$3,$4,$5)`, uuid.New(), id, strings.TrimSpace(in.InitialModel.ProviderModelName), in.InitialModel.ContextLimit, in.InitialModel.OutputLimit)
			}
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_provider SET display_name=$1,base_url=$2,secret_ref=$3,secret_owner=$4,enabled=false,test_status='untested',last_test_at=NULL,protocol=$7,revision=revision+1 WHERE provider_id=$5 AND revision=$6`, in.DisplayName, aigateway.BaseURL(in.BaseUrl), ref, owner, id, rev, in.Protocol)
		return iam.Changed(tag.RowsAffected(), e)
	})
	if e != nil {
		return e
	}
	return a.IAM.One(w, r, `SELECT `+providerJSON+` FROM platform.ai_provider p WHERE provider_id=$1`, id)
}
func (a *Admin) logs(w http.ResponseWriter, r *http.Request) error {
	query := `{service_name="keel-api"}`
	q := r.URL.Query().Get("q")
	if q != "" {
		query += " |= " + strconv.Quote(q)
	}
	end := time.Now().UnixNano()
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		raw, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil {
			return iam.Invalid
		}
		end, e = strconv.ParseInt(string(raw), 10, 64)
		if e != nil {
			return iam.Invalid
		}
	}
	params := url.Values{"query": {query}, "limit": {"51"}, "direction": {"backward"}, "start": {strconv.FormatInt(end-int64(24*time.Hour), 10)}, "end": {strconv.FormatInt(end, 10)}}
	req, e := http.NewRequestWithContext(r.Context(), "GET", strings.TrimRight(a.LokiURL, "/")+"/loki/api/v1/query_range?"+params.Encode(), nil)
	if e != nil {
		return iam.Unavailable
	}
	res, e := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if e != nil {
		return iam.Unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return iam.Unavailable
	}
	var envelope struct {
		Data struct {
			Result []struct {
				Stream map[string]string   `json:"stream"`
				Values [][]json.RawMessage `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&envelope) != nil {
		return iam.Unavailable
	}
	items := []api.LogEntry{}
	var last int64
	for _, stream := range envelope.Data.Result {
		for _, v := range stream.Values {
			if len(v) < 2 {
				continue
			}
			var timestamp, line string
			if json.Unmarshal(v[0], &timestamp) != nil || json.Unmarshal(v[1], &line) != nil {
				continue
			}
			n, e := strconv.ParseInt(timestamp, 10, 64)
			if e != nil {
				continue
			}
			entry := map[string]any{}
			for key, value := range stream.Stream {
				entry[key] = value
			}
			if len(v) > 2 {
				_ = json.Unmarshal(v[2], &entry)
			}
			parsed := map[string]any{}
			if json.Unmarshal([]byte(line), &parsed) == nil {
				for key, value := range parsed {
					entry[key] = value
				}
			}

			field := func(key string) string { value, _ := entry[key].(string); return value }
			message := field("body")
			if message == "" {
				message = field("msg")
			}
			if message == "" {
				message = field("event")
			}
			if message == "" {
				message = line
			}
			items = append(items, api.LogEntry{Timestamp: time.Unix(0, n).UTC().Format(time.RFC3339Nano), Severity: field("severity_text"), Service: "keel-api", Message: message, RequestId: field("request_id"), TraceId: field("trace_id")})
			if last == 0 || n < last {
				last = n
			}
		}
	}
	sort.Slice(items, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339Nano, items[i].Timestamp)
		b, _ := time.Parse(time.RFC3339Nano, items[j].Timestamp)
		return a.After(b)
	})
	more := len(items) > 50
	var next any
	if more {
		items = items[:50]
		boundary, _ := time.Parse(time.RFC3339Nano, items[len(items)-1].Timestamp)
		last = boundary.UnixNano()
		next = base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(last-1, 10)))
	}
	iam.JSON(w, 200, map[string]any{"items": items, "has_more": more, "next_cursor": next})
	return nil
}
