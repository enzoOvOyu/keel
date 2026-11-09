package admin

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/secretstore"
	"net/http"
	"strings"
	"time"
)

const providerJSON = `jsonb_build_object('provider_id',provider_id,'display_name',display_name,'protocol',protocol,'base_url',base_url,'enabled',enabled,'secret_configured',true,'allowed_tenants',allowed_tenants,'policy_reviewed',policy_reviewed,'region',region,'policy_evidence',policy_evidence,'retention_terms',retention_terms,'training_terms',training_terms,'test_status',test_status,'timeout_seconds',timeout_seconds,'concurrency_limit',concurrency_limit,'revision',revision)`

func (a *Admin) registerAI(m *http.ServeMux) {
	h := a.HTTP
	h.Route(m, "GET /api/v1/admin/ai/providers", "platform.ai.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT provider_id,`+providerJSON+` FROM platform.ai_provider WHERE ($3='' OR display_name ILIKE '%'||$3||'%')`)
	})
	h.Route(m, "GET /api/v1/admin/ai/providers/{provider_id}", "platform.ai.providers.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := iam.PathID(r, "provider_id")
		if e != nil {
			return e
		}
		return a.one(w, r, `SELECT `+providerJSON+` FROM platform.ai_provider WHERE provider_id=$1`, id)
	})
	h.Route(m, "POST /api/v1/admin/ai/providers", "platform.ai.providers.manage", a.saveProvider)
	h.Route(m, "PATCH /api/v1/admin/ai/providers/{provider_id}", "platform.ai.providers.manage", a.saveProvider)
	for _, action := range []string{"test", "enable", "disable"} {
		h.Route(m, "POST /api/v1/admin/ai/providers/{provider_id}/"+action, "platform.ai.providers.manage", func(w http.ResponseWriter, r *http.Request) error { return a.providerAction(w, r, action) })
	}
	h.Route(m, "GET /api/v1/admin/ai/models", "platform.ai.models.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT model_id,to_jsonb(m)-'tested_provider_revision' FROM platform.ai_model m WHERE ($3='' OR provider_model_name ILIKE '%'||$3||'%')`)
	})
	h.Route(m, "GET /api/v1/admin/ai/models/{model_id}", "platform.ai.models.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := iam.PathID(r, "model_id")
		if e != nil {
			return e
		}
		return a.one(w, r, `SELECT to_jsonb(m)-'tested_provider_revision' FROM platform.ai_model m WHERE model_id=$1`, id)
	})
	h.Route(m, "POST /api/v1/admin/ai/models", "platform.ai.models.manage", a.saveModel)
	h.Route(m, "PATCH /api/v1/admin/ai/models/{model_id}", "platform.ai.models.manage", a.saveModel)
	h.Route(m, "POST /api/v1/admin/ai/providers/{provider_id}/models/test", "platform.ai.models.manage", func(w http.ResponseWriter, r *http.Request) error {
		id, e := iam.PathID(r, "provider_id")
		if e != nil {
			return e
		}
		var in struct {
			Model uuid.UUID `json:"model_id"`
		}
		if e = iam.Decode(r, &in); e != nil {
			return e
		}
		audit := iam.AuditFor(w, r, "ai.model.test.requested", "provider")
		if e = iam.AppendAudit(r.Context(), h.Service.Pool, audit); e != nil {
			return e
		}
		e = a.Gateway.TestModel(r.Context(), id, in.Model)
		if e != nil {
			return iam.ErrUnavailable
		}
		iam.OK(w)
		return nil
	})
	h.Route(m, "GET /api/v1/admin/ai/task-profiles", "platform.ai.routing.read", func(w http.ResponseWriter, r *http.Request) error {
		return h.List(w, r, `SELECT md5(task_profile)::uuid,to_jsonb(p) FROM platform.ai_task_profile p WHERE ($3='' OR task_profile ILIKE '%'||$3||'%')`)
	})
	h.Route(m, "PUT /api/v1/admin/ai/task-profiles/{task_profile}", "platform.ai.routing.manage", a.saveProfile)
	h.Route(m, "GET /api/v1/admin/ai/usage", "platform.ai.usage.read", func(w http.ResponseWriter, r *http.Request) error {
		if e := iam.AppendAudit(r.Context(), h.Service.Pool, iam.AuditFor(w, r, "ai.usage.query", "usage")); e != nil {
			return e
		}
		return h.List(w, r, `SELECT usage_id,jsonb_build_object('usage_id',usage_id,'tenant_id',tenant_id,'import_id',import_id,'provider_id',provider_id,'model_id',model_id,'task_profile',task_profile,'status',status,'tokens',tokens,'duration_ms',duration_ms,'request_id',request_id,'created_at',created_at) FROM platform.ai_usage WHERE ($3='' OR request_id=$3 OR task_profile=$3)`)
	})
	h.Route(m, "GET /api/v1/tenants/{tenant_id}/ai-policy", "tenant.ai.policy.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := iam.PathID(r, "tenant_id")
		if e != nil {
			return e
		}
		return a.one(w, r, `SELECT jsonb_build_object('tenant_id',t.tenant_id,'ai_processing_enabled',coalesce(p.ai_processing_enabled,false),'allowed_data_classes',coalesce(p.allowed_data_classes,'{}'),'per_import_budget',coalesce(p.per_import_budget,8192),'revision',coalesce(p.revision,1)) FROM iam.tenant t LEFT JOIN iam.ai_policy p USING(tenant_id) WHERE t.tenant_id=$1`, id)
	})
	h.Route(m, "PUT /api/v1/tenants/{tenant_id}/ai-policy", "tenant.ai.policy.manage", a.savePolicy)
}
func (a *Admin) saveProvider(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name        string      `json:"display_name"`
		URL         string      `json:"base_url"`
		Key         string      `json:"api_key"`
		Tenants     []uuid.UUID `json:"allowed_tenants"`
		Reviewed    bool        `json:"policy_reviewed"`
		Region      string      `json:"region"`
		Evidence    string      `json:"policy_evidence"`
		Retention   string      `json:"retention_terms"`
		Training    string      `json:"training_terms"`
		Timeout     int         `json:"timeout_seconds"`
		Concurrency int         `json:"concurrency_limit"`
	}
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if in.Name == "" || len(in.Name) > 120 || a.Policy.Validate(in.URL) != nil || in.Timeout < 1 || in.Timeout > 120 || in.Concurrency < 1 || in.Concurrency > 8 || len(in.Tenants) > 200 {
		return iam.ErrInput
	}
	if in.Reviewed && (in.Region == "" || in.Evidence == "" || in.Retention == "" || in.Training == "") {
		return iam.ErrInput
	}
	id := uuid.New()
	rev := int64(0)
	var secret uuid.UUID
	owner := ""
	if r.Method == "PATCH" {
		var e error
		id, e = iam.PathID(r, "provider_id")
		if e != nil {
			return e
		}
		rev, e = iam.Revision(r)
		if e != nil {
			return e
		}
		if e = a.HTTP.Service.Pool.QueryRow(r.Context(), `SELECT secret_ref,secret_owner FROM platform.ai_provider WHERE provider_id=$1`, id).Scan(&secret, &owner); e != nil {
			return e
		}
	}
	if in.Key != "" {
		owner = "ai/" + id.String() + "/" + uuid.NewString()
		ref, e := a.Secrets.Put(r.Context(), secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: owner}, []byte(in.Key))
		if e != nil {
			return iam.ErrUnavailable
		}
		secret = ref
	}
	if secret == uuid.Nil {
		return iam.ErrInput
	}
	audit := iam.AuditFor(w, r, "ai.provider.save", "provider")
	audit.TargetID = id.String()
	audit.After = map[string]any{"policy_reviewed": in.Reviewed, "allowed_tenants": in.Tenants}
	e := a.HTTP.Service.Mutate(r.Context(), audit, func(tx pgx.Tx) error {
		for _, tenant := range in.Tenants {
			var exists bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM iam.tenant WHERE tenant_id=$1)`, tenant).Scan(&exists); e != nil || !exists {
				return iam.ErrInput
			}
		}
		if rev == 0 {
			_, e := tx.Exec(r.Context(), `INSERT INTO platform.ai_provider(provider_id,display_name,base_url,secret_ref,secret_owner,allowed_tenants,policy_reviewed,region,policy_evidence,retention_terms,training_terms,timeout_seconds,concurrency_limit) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, id, in.Name, strings.TrimRight(in.URL, "/"), secret, owner, in.Tenants, in.Reviewed, in.Region, in.Evidence, in.Retention, in.Training, in.Timeout, in.Concurrency)
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_provider SET display_name=$2,base_url=$3,secret_ref=$4,secret_owner=$5,allowed_tenants=$6,policy_reviewed=$7,region=$8,policy_evidence=$9,retention_terms=$10,training_terms=$11,timeout_seconds=$12,concurrency_limit=$13,enabled=false,test_status='untested',revision=revision+1 WHERE provider_id=$1 AND revision=$14`, id, in.Name, strings.TrimRight(in.URL, "/"), secret, owner, in.Tenants, in.Reviewed, in.Region, in.Evidence, in.Retention, in.Training, in.Timeout, in.Concurrency, rev)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return iam.ErrConflict
		}
		_, e = tx.Exec(r.Context(), `UPDATE platform.ai_model SET test_status='untested',tested_provider_revision=NULL WHERE provider_id=$1`, id)
		return e
	})
	if e != nil {
		return e
	}
	return a.one(w, r, `SELECT `+providerJSON+` FROM platform.ai_provider WHERE provider_id=$1`, id)
}
func (a *Admin) providerAction(w http.ResponseWriter, r *http.Request, action string) error {
	id, e := iam.PathID(r, "provider_id")
	if e != nil {
		return e
	}
	var endpoint, owner, status string
	var secret uuid.UUID
	var rev int64
	var reviewed bool
	e = a.HTTP.Service.Pool.QueryRow(r.Context(), `SELECT base_url,secret_owner,secret_ref,revision,test_status,policy_reviewed FROM platform.ai_provider WHERE provider_id=$1`, id).Scan(&endpoint, &owner, &secret, &rev, &status, &reviewed)
	if e != nil {
		return e
	}
	passed := false
	if action == "test" {
		if a.Policy.Validate(endpoint) != nil {
			return iam.ErrInput
		}
		key, e := a.Secrets.Get(r.Context(), secret, secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: owner})
		if e != nil {
			return iam.ErrUnavailable
		}
		defer clear(key)
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		req, e := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(endpoint, "/")+"/models", nil)
		if e != nil {
			return iam.ErrInput
		}
		req.Header.Set("Authorization", "Bearer "+string(key))
		client := a.Client
		if client == nil {
			client = a.Policy.Client(10 * time.Second)
		}
		resp, e := client.Do(req)
		if e == nil {
			resp.Body.Close()
			passed = resp.StatusCode == 200
		}
	}
	audit := iam.AuditFor(w, r, "ai.provider."+action, "provider")
	if action == "test" && !passed {
		audit.Outcome = "failed"
	}
	e = a.HTTP.Service.Mutate(r.Context(), audit, func(tx pgx.Tx) error {
		if action == "test" {
			result := "failed"
			if passed {
				result = "passed"
			}
			tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_provider SET test_status=$2 WHERE provider_id=$1 AND revision=$3`, id, result, rev)
			if e == nil && tag.RowsAffected() != 1 {
				return iam.ErrConflict
			}
			return e
		}
		if action == "enable" && (!reviewed || status != "passed") {
			return iam.ErrConflict
		}
		if action == "enable" {
			var model bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform.ai_model WHERE provider_id=$1 AND test_status='passed' AND tested_provider_revision=$2)`, id, rev).Scan(&model); e != nil || !model {
				return iam.ErrConflict
			}
		}
		tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_provider SET enabled=$2,revision=revision+1 WHERE provider_id=$1 AND revision=$3`, id, action == "enable", rev)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return iam.ErrConflict
		}
		_, e = tx.Exec(r.Context(), `UPDATE platform.ai_model SET tested_provider_revision=$2 WHERE provider_id=$1 AND tested_provider_revision=$3`, id, rev+1, rev)
		return e
	})
	if e != nil {
		return e
	}
	if action == "test" && !passed {
		return iam.ErrUnavailable
	}
	iam.OK(w)
	return nil
}
func (a *Admin) saveModel(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Provider uuid.UUID `json:"provider_id"`
		Name     string    `json:"provider_model_name"`
		Context  int       `json:"context_limit"`
		Output   int       `json:"output_limit"`
		Enabled  bool      `json:"enabled"`
	}
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if in.Name == "" || len(in.Name) > 200 || in.Context < 256 || in.Context > 1000000 || in.Output < 16 || in.Output > 32768 || in.Output > in.Context {
		return iam.ErrInput
	}
	id := uuid.New()
	rev := int64(0)
	if r.Method == "PATCH" {
		var e error
		id, e = iam.PathID(r, "model_id")
		if e != nil {
			return e
		}
		rev, e = iam.Revision(r)
		if e != nil {
			return e
		}
	}
	audit := iam.AuditFor(w, r, "ai.model.save", "model")
	audit.TargetID = id.String()
	e := a.HTTP.Service.Mutate(r.Context(), audit, func(tx pgx.Tx) error {
		if rev == 0 {
			_, e := tx.Exec(r.Context(), `INSERT INTO platform.ai_model(model_id,provider_id,provider_model_name,context_limit,output_limit,enabled) VALUES($1,$2,$3,$4,$5,$6)`, id, in.Provider, in.Name, in.Context, in.Output, in.Enabled)
			return e
		}
		tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_model SET provider_model_name=$2,context_limit=$3,output_limit=$4,enabled=$5,test_status='untested',tested_provider_revision=NULL,revision=revision+1 WHERE model_id=$1 AND provider_id=$6 AND revision=$7`, id, in.Name, in.Context, in.Output, in.Enabled, in.Provider, rev)
		if e == nil && tag.RowsAffected() != 1 {
			return iam.ErrConflict
		}
		return e
	})
	if e != nil {
		return e
	}
	return a.one(w, r, `SELECT to_jsonb(m)-'tested_provider_revision' FROM platform.ai_model m WHERE model_id=$1`, id)
}
func validClasses(classes []string) bool {
	if len(classes) > 3 {
		return false
	}
	seen := map[string]bool{}
	for _, c := range classes {
		if (c != "project_evidence" && c != "canonical_rules" && c != "approved_knowledge") || seen[c] {
			return false
		}
		seen[c] = true
	}
	return true
}
func (a *Admin) saveProfile(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Primary  *uuid.UUID `json:"primary_model_id"`
		Fallback *uuid.UUID `json:"fallback_model_id"`
		Tokens   int        `json:"max_tokens"`
		Timeout  int        `json:"timeout_seconds"`
		Budget   int        `json:"per_import_budget"`
		Classes  []string   `json:"allowed_data_classes"`
	}
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	rev, e := iam.Revision(r)
	if e != nil {
		return e
	}
	if in.Tokens < 16 || in.Tokens > 32768 || in.Timeout < 1 || in.Timeout > 120 || in.Budget < in.Tokens || in.Budget > 1000000 || !validClasses(in.Classes) {
		return iam.ErrInput
	}
	task := r.PathValue("task_profile")
	e = a.HTTP.Service.Mutate(r.Context(), iam.AuditFor(w, r, "ai.routing.save", "profile"), func(tx pgx.Tx) error {
		for _, model := range []*uuid.UUID{in.Primary, in.Fallback} {
			if model == nil {
				continue
			}
			var ok bool
			if e := tx.QueryRow(r.Context(), `SELECT m.test_status='passed' AND m.tested_provider_revision=p.revision AND m.output_limit>=$2 FROM platform.ai_model m JOIN platform.ai_provider p USING(provider_id) WHERE model_id=$1`, model, in.Tokens).Scan(&ok); e != nil || !ok {
				return iam.ErrConflict
			}
		}
		tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_task_profile SET primary_model_id=$2,fallback_model_id=$3,max_tokens=$4,timeout_seconds=$5,per_import_budget=$6,allowed_data_classes=$7,revision=revision+1 WHERE task_profile=$1 AND revision=$8`, task, in.Primary, in.Fallback, in.Tokens, in.Timeout, in.Budget, in.Classes, rev)
		if e == nil && tag.RowsAffected() != 1 {
			return iam.ErrConflict
		}
		return e
	})
	if e != nil {
		return e
	}
	return a.one(w, r, `SELECT to_jsonb(p) FROM platform.ai_task_profile p WHERE task_profile=$1`, task)
}
func (a *Admin) savePolicy(w http.ResponseWriter, r *http.Request) error {
	tenant, e := iam.PathID(r, "tenant_id")
	if e != nil {
		return e
	}
	rev, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var in struct {
		Enabled bool     `json:"ai_processing_enabled"`
		Classes []string `json:"allowed_data_classes"`
		Budget  int      `json:"per_import_budget"`
	}
	if e = iam.Decode(r, &in); e != nil {
		return e
	}
	if !validClasses(in.Classes) || in.Budget < 16 || in.Budget > 1000000 {
		return iam.ErrInput
	}
	p := iam.Current(r)
	if in.Enabled && (p.TenantID == nil || *p.TenantID != tenant || !p.Has("tenant.ai.policy.manage")) {
		return iam.ErrDenied
	}
	audit := iam.AuditFor(w, r, "tenant.ai_policy.save", "tenant")
	audit.Tenant = &tenant
	audit.After = map[string]any{"ai_processing_enabled": in.Enabled, "allowed_data_classes": in.Classes}
	e = a.HTTP.Service.Mutate(r.Context(), audit, func(tx pgx.Tx) error {
		if in.Enabled {
			var allowed bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform.ai_provider WHERE policy_reviewed AND $1=ANY(allowed_tenants))`, tenant).Scan(&allowed); e != nil || !allowed {
				return iam.ErrDenied
			}
		}
		tag, e := tx.Exec(r.Context(), `INSERT INTO iam.ai_policy(tenant_id,ai_processing_enabled,allowed_data_classes,per_import_budget) VALUES($1,$2,$3,$4) ON CONFLICT(tenant_id) DO UPDATE SET ai_processing_enabled=$2,allowed_data_classes=$3,per_import_budget=$4,revision=iam.ai_policy.revision+1 WHERE iam.ai_policy.revision=$5`, tenant, in.Enabled, in.Classes, in.Budget, rev)
		if e == nil && tag.RowsAffected() != 1 {
			return iam.ErrConflict
		}
		return e
	})
	if e != nil {
		return e
	}
	return a.one(w, r, `SELECT to_jsonb(p) FROM iam.ai_policy p WHERE tenant_id=$1`, tenant)
}

var _ = json.Valid
