package admin

import (
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
	"strings"
)

const modelJSON = `jsonb_build_object('model_id',m.model_id,'provider_id',m.provider_id,'provider_model_name',m.provider_model_name,'display_name',NULL,'last_test_at',p.last_test_at,'context_limit',m.context_limit,'output_limit',m.output_limit,'enabled',m.enabled,'test_status',m.test_status,'revision',m.revision)`

func (a *Admin) registerModels(mux *http.ServeMux) {
	s := a.IAM
	s.Route(mux, "GET /api/v1/admin/ai/models", "platform.ai.models.read", func(w http.ResponseWriter, r *http.Request) error {
		var provider *uuid.UUID
		if raw := r.URL.Query().Get("provider_id"); raw != "" {
			id, e := uuid.Parse(raw)
			if e != nil {
				return iam.Invalid
			}
			provider = &id
		}
		return s.List(w, r, `SELECT m.model_id::text,`+modelJSON+` FROM platform.ai_model m JOIN platform.ai_provider p USING(provider_id) WHERE m.model_id::text>$1 AND ($3='' OR m.provider_model_name ILIKE '%'||$3||'%') AND ($4::uuid IS NULL OR m.provider_id=$4) ORDER BY m.model_id::text LIMIT $2`, provider)
	})
	s.Route(mux, "GET /api/v1/admin/ai/models/{model_id}", "platform.ai.models.read", func(w http.ResponseWriter, r *http.Request) error {
		id, e := iam.ID(r, "model_id")
		if e != nil {
			return e
		}
		return s.One(w, r, `SELECT `+modelJSON+` FROM platform.ai_model m JOIN platform.ai_provider p USING(provider_id) WHERE model_id=$1`, id)
	})
	s.Route(mux, "POST /api/v1/admin/ai/models", "platform.ai.models.manage", a.saveModel)
	s.Route(mux, "PATCH /api/v1/admin/ai/models/{model_id}", "platform.ai.models.manage", a.saveModel)
	s.Route(mux, "GET /api/v1/admin/ai/task-profiles", "platform.ai.routing.read", func(w http.ResponseWriter, r *http.Request) error {
		return s.List(w, r, `SELECT task_profile,to_jsonb(t) FROM platform.ai_task_profile t WHERE task_profile>$1 AND ($3='' OR task_profile ILIKE '%'||$3||'%') ORDER BY task_profile LIMIT $2`)
	})
	s.Route(mux, "PUT /api/v1/admin/ai/task-profiles/{task_profile}", "platform.ai.routing.manage", a.saveTaskProfile)
}
func validModel(name string, context, output int) bool {
	return strings.TrimSpace(name) != "" && context >= 256 && context <= 1000000 && output >= 16 && output <= 32768 && output <= context
}
func (a *Admin) saveModel(w http.ResponseWriter, r *http.Request) error {
	var in api.ModelWrite
	if iam.Decode(r, &in) != nil || in.ProviderId == uuid.Nil || in.ContextLimit == nil || in.OutputLimit == nil || !validModel(in.ProviderModelName, *in.ContextLimit, *in.OutputLimit) {
		return iam.Invalid
	}
	if in.DisplayName != nil && strings.TrimSpace(*in.DisplayName) != "" {
		return &iam.Failure{Status: 400, Code: "MODEL_NAME_REQUIRED", Message: "Use the provider model identifier; separate display names are not supported"}
	}
	id := uuid.New()
	var revision int64
	var e error
	if r.Method == "PATCH" {
		id, e = iam.ID(r, "model_id")
		if e != nil {
			return e
		}
		revision, e = iam.Revision(r)
		if e != nil {
			return e
		}
	}
	iam.Audit(r, nil, map[string]any{"provider_model_name": in.ProviderModelName, "provider_id": in.ProviderId, "enabled": in.Enabled})
	e = a.IAM.Transaction(r, "ai.model.save", id.String(), func(tx pgx.Tx) error {
		if r.Method == "POST" {
			if in.Enabled {
				return &iam.Failure{Status: 409, Code: "TEST_REQUIRED", Message: "Test the model before enabling it"}
			}
			_, e := tx.Exec(r.Context(), `INSERT INTO platform.ai_model(model_id,provider_id,provider_model_name,context_limit,output_limit) VALUES($1,$2,$3,$4,$5)`, id, in.ProviderId, strings.TrimSpace(in.ProviderModelName), *in.ContextLimit, *in.OutputLimit)
			return e
		}
		var provider uuid.UUID
		var name, status string
		var context, output int
		var rev int64
		var tested *int64
		var currentProvider int64
		if e := tx.QueryRow(r.Context(), `SELECT m.provider_id,m.provider_model_name,m.context_limit,m.output_limit,m.revision,m.test_status,m.tested_provider_revision,p.revision FROM platform.ai_model m JOIN platform.ai_provider p USING(provider_id) WHERE model_id=$1 FOR UPDATE OF m,p`, id).Scan(&provider, &name, &context, &output, &rev, &status, &tested, &currentProvider); e != nil {
			return e
		}
		if rev != revision {
			return iam.Conflict
		}
		if provider != in.ProviderId {
			return iam.Invalid
		}
		changed := name != strings.TrimSpace(in.ProviderModelName) || context != *in.ContextLimit || output != *in.OutputLimit
		if in.Enabled && (changed || status != "passed" || tested == nil || *tested != currentProvider) {
			return &iam.Failure{Status: 409, Code: "TEST_REQUIRED", Message: "Test this configuration before enabling it"}
		}
		_, e := tx.Exec(r.Context(), `UPDATE platform.ai_model SET provider_model_name=$2,context_limit=$3,output_limit=$4,enabled=$5,test_status=CASE WHEN $6 THEN 'untested' ELSE test_status END,tested_provider_revision=CASE WHEN $6 THEN NULL ELSE tested_provider_revision END,revision=revision+1 WHERE model_id=$1`, id, strings.TrimSpace(in.ProviderModelName), *in.ContextLimit, *in.OutputLimit, in.Enabled, changed)
		return e
	})
	if e != nil {
		return e
	}
	return a.IAM.One(w, r, `SELECT `+modelJSON+` FROM platform.ai_model m JOIN platform.ai_provider p USING(provider_id) WHERE model_id=$1`, id)
}
func (a *Admin) saveTaskProfile(w http.ResponseWriter, r *http.Request) error {
	var in api.TaskProfileWrite
	if iam.Decode(r, &in) != nil || in.MaxTokens < 16 || in.MaxTokens > 32768 || in.TimeoutSeconds < 1 || in.TimeoutSeconds > 120 || in.PerImportBudget < in.MaxTokens || in.PerImportBudget > 1000000 {
		return iam.Invalid
	}
	if in.PrimaryModelId != nil && in.FallbackModelId != nil && *in.PrimaryModelId == *in.FallbackModelId {
		return iam.Invalid
	}
	for _, c := range in.AllowedDataClasses {
		if c != "project_evidence" && c != "canonical_rules" && c != "approved_knowledge" {
			return iam.Invalid
		}
	}
	rev, e := iam.Revision(r)
	if e != nil {
		return e
	}
	name := r.PathValue("task_profile")
	iam.Audit(r, nil, map[string]any{"task_profile": name, "primary_model_id": in.PrimaryModelId, "fallback_model_id": in.FallbackModelId})
	e = a.IAM.Transaction(r, "ai.routing.save", name, func(tx pgx.Tx) error {
		ids := []uuid.UUID{}
		if in.PrimaryModelId != nil {
			ids = append(ids, *in.PrimaryModelId)
		}
		if in.FallbackModelId != nil {
			ids = append(ids, *in.FallbackModelId)
		}
		if len(ids) > 0 {
			var count int
			if e := tx.QueryRow(r.Context(), `SELECT count(*) FROM platform.ai_model m JOIN platform.ai_provider p USING(provider_id) WHERE m.model_id=ANY($1::uuid[]) AND m.enabled AND m.test_status='passed' AND m.tested_provider_revision=p.revision`, ids).Scan(&count); e != nil {
				return e
			}
			if count != len(ids) {
				return &iam.Failure{Status: 409, Code: "TEST_REQUIRED", Message: "选择通过当前配置测试且已启用的模型"}
			}
			// Selecting a tested model is the operator's explicit activation action.
			// No separate, hidden provider enrollment is required by Kickoff.
			if _, e := tx.Exec(r.Context(), `UPDATE platform.ai_provider p SET enabled=true WHERE p.provider_id IN(SELECT provider_id FROM platform.ai_model WHERE model_id=ANY($1::uuid[]))`, ids); e != nil {
				return e
			}
		}
		tag, e := tx.Exec(r.Context(), `UPDATE platform.ai_task_profile SET primary_model_id=$2,fallback_model_id=$3,max_tokens=$4,timeout_seconds=$5,per_import_budget=$6,allowed_data_classes=$7,revision=revision+1 WHERE task_profile=$1 AND revision=$8`, name, in.PrimaryModelId, in.FallbackModelId, in.MaxTokens, in.TimeoutSeconds, in.PerImportBudget, in.AllowedDataClasses, rev)
		return iam.Changed(tag.RowsAffected(), e)
	})
	if e != nil {
		return e
	}
	return a.IAM.One(w, r, `SELECT to_jsonb(t) FROM platform.ai_task_profile t WHERE task_profile=$1`, name)
}
