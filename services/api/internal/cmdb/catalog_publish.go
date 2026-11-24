package cmdb

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// 每个实际填写的规格或模板都要有精确来源；未知字段不要求编造值。
func modelEvidenceIssues(v contract.CmdbModelRevision, approving bool) []contract.CmdbModelPreviewIssue {
	issues := infrastructureIssues(v)
	covered := map[string]bool{}
	pending := map[string]bool{}
	for _, e := range v.SourceEvidence {
		if e.ReviewState == "rejected" {
			issues = append(issues, contract.CmdbModelPreviewIssue{Code: "EVIDENCE_REJECTED", FieldPath: e.FieldPath, Message: "Replace rejected evidence in a new revision", Blocking: true})
			continue
		}
		if e.ReviewState != "approved" {
			pending[e.FieldPath] = true
		}
		if approving || e.ReviewState == "approved" {
			covered[e.FieldPath] = true
		}
	}
	raw, _ := json.Marshal(v.Specification)
	var spec map[string]any
	_ = json.Unmarshal(raw, &spec)
	fields := []string{}
	for name, value := range spec {
		if name == "extension_schema_id" {
			continue
		}
		if name == "extensions" {
			if obj, ok := value.(map[string]any); ok {
				for k := range obj {
					fields = append(fields, "specification.extensions."+k)
				}
			}
			continue
		}
		if name == "extensions" {
			if obj, ok := value.(map[string]any); ok && len(obj) == 0 {
				continue
			}
		}
		if name == "infrastructure" {
			if obj, ok := value.(map[string]any); ok {
				for k := range obj {
					if k == "schema_version" {
						continue
					}
					fields = append(fields, "specification.infrastructure."+k)
				}
			}
			continue
		}
		fields = append(fields, "specification."+name)
	}
	for _, c := range sliceOrEmpty(v.AssemblyTemplates) {
		fields = append(fields, "assembly_templates."+c.TemplatePath)
	}
	for _, c := range sliceOrEmpty(v.ComponentTemplates) {
		fields = append(fields, "component_templates."+c.TemplatePath)
	}
	for _, c := range sliceOrEmpty(v.SlotTemplates) {
		fields = append(fields, "slot_templates."+c.TemplatePath)
	}
	for _, c := range sliceOrEmpty(v.InterfaceTemplates) {
		fields = append(fields, "interface_templates."+c.TemplatePath)
	}
	for _, c := range sliceOrEmpty(v.PortTemplates) {
		fields = append(fields, "port_templates."+c.TemplatePath)
	}
	sort.Strings(fields)
	for _, path := range fields {
		if !covered[path] && pending[path] && !approving {
			issues = append(issues, contract.CmdbModelPreviewIssue{Code: "EVIDENCE_REVIEW_REQUIRED", FieldPath: path, Message: "Evidence awaits explicit publication review", Blocking: false})
			continue
		}
		if !covered[path] {
			issues = append(issues, contract.CmdbModelPreviewIssue{Code: "SOURCE_EVIDENCE_REQUIRED", FieldPath: path, Message: "Confirm an applicable source for this field or template", Blocking: true})
		}
	}
	if len(v.SourceEvidence) == 0 {
		issues = append(issues, contract.CmdbModelPreviewIssue{Code: "SOURCE_EVIDENCE_REQUIRED", FieldPath: "source_evidence", Message: "Provide source evidence", Blocking: true})
	}
	return issues
}

func (s *Service) transitionRevision(w http.ResponseWriter, r *http.Request) error {
	model, err := s.catalogModel(r, true)
	if err != nil {
		return err
	}
	id, err := nonzeroID(r, "revisionId")
	if err != nil {
		return err
	}
	var in contract.CmdbModelRevisionTransition
	if iam.Decode(r, &in) != nil || !in.Confirmed || r.Header.Get("If-Match") == "" {
		return iam.Invalid
	}
	var tenant *uuid.UUID
	if model.CatalogScope == "tenant" {
		tenant = iam.Current(r).TenantID
	}
	payload := struct {
		Revision uuid.UUID
		ETag     string
		Input    contract.CmdbModelRevisionTransition
	}{id, r.Header.Get("If-Match"), in}
	result, err := s.commandInScope(r, tenant, "cmdb.catalog.revision.transition", payload, func(tx pgx.Tx, _ uuid.UUID) error {
		return s.catalogAccessWithDB(r, tx, string(model.CatalogScope), true)
	}, func(tx pgx.Tx) (commandResult, error) {
		if err := s.catalogAccessWithDB(r, tx, string(model.CatalogScope), true); err != nil {
			return commandResult{}, err
		}
		var locked uuid.UUID
		if err := tx.QueryRow(r.Context(), `SELECT model_revision_id FROM cmdb.model_revision WHERE model_revision_id=$1 AND model_id=$2 FOR UPDATE`, id, model.ModelId).Scan(&locked); err != nil {
			return commandResult{}, err
		}
		data, err := readRevision(r, tx, model.ModelId, id)
		if err != nil {
			return commandResult{}, err
		}
		if revisionETag(data) != payload.ETag {
			return commandResult{}, failure(412, "REVISION_CONFLICT", "Model revision changed; reload before confirming")
		}
		next := ""
		switch in.Action {
		case "submit_review":
			if data.State == "draft" || data.State == "candidate" {
				next = "pending_review"
			}
		case "return_to_draft":
			if data.State == "pending_review" {
				next = "draft"
			}
		case "publish":
			if data.State == "draft" || data.State == "candidate" || data.State == "pending_review" {
				next = "published"
			}
		case "deprecate":
			if data.State == "published" {
				next = "deprecated"
			}
		default:
			return commandResult{}, iam.Invalid
		}
		if next == "" {
			return commandResult{}, failure(409, "MODEL_STATE_CONFLICT", "This revision does not allow the requested transition")
		}
		if next == "pending_review" {
			for _, issue := range modelEvidenceIssues(data, false) {
				if issue.Blocking {
					return commandResult{}, failure(422, issue.Code, issue.FieldPath+": "+issue.Message)
				}
			}
		}
		if next == "published" {
			var reviewRequired bool
			if err = tx.QueryRow(r.Context(), `SELECT review_required FROM cmdb.model_revision WHERE model_revision_id=$1`, id).Scan(&reviewRequired); err != nil {
				return commandResult{}, err
			}
			if reviewRequired && data.State != "pending_review" {
				return commandResult{}, failure(422, "MODEL_REVIEW_REQUIRED", "Submit candidate for human review before publication")
			}
			if in.ApproveEvidence == nil || !*in.ApproveEvidence {
				return commandResult{}, failure(422, "EVIDENCE_CONFIRMATION_REQUIRED", "Confirm the displayed source evidence")
			}
			if issues := modelEvidenceIssues(data, true); len(issues) > 0 {
				return commandResult{}, failure(422, issues[0].Code, issues[0].FieldPath+": "+issues[0].Message)
			}
			// 发布与被引用型号的停用串行，发布时必须仍为可用版本。
			rows, err := tx.Query(r.Context(), `SELECT m.state FROM cmdb.model_revision m WHERE m.model_revision_id IN(SELECT component_model_revision_id FROM cmdb.component_template WHERE model_revision_id=$1) ORDER BY m.model_revision_id FOR SHARE`, id)
			if err != nil {
				return commandResult{}, err
			}
			valid := true
			for rows.Next() {
				var state string
				if err = rows.Scan(&state); err != nil {
					rows.Close()
					return commandResult{}, err
				}
				valid = valid && state == "published"
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return commandResult{}, err
			}
			if !valid {
				return commandResult{}, failure(422, "MODEL_REVISION_UNAVAILABLE", "A referenced component model is no longer published")
			}
			_, err = tx.Exec(r.Context(), `UPDATE cmdb.model_source_evidence SET review_state='approved',reviewed_by=$2,reviewed_at=now() WHERE model_revision_id=$1`, id, iam.Current(r).UserID)
			if err != nil {
				return commandResult{}, err
			}
			// 同一配置的发布提交顺序决定目录版本号，晚发布的旧草稿排在最后。
			if _, err = tx.Exec(r.Context(), `SELECT 1 FROM cmdb.model_variant WHERE variant_id=$1 FOR NO KEY UPDATE`, data.VariantId); err != nil {
				return commandResult{}, err
			}
			_, err = tx.Exec(r.Context(), `UPDATE cmdb.model_revision SET state='published',published_at=clock_timestamp(),published_by=$2 WHERE model_revision_id=$1`, id, iam.Current(r).UserID)
			if err != nil {
				return commandResult{}, err
			}
		} else {
			if _, err = tx.Exec(r.Context(), `UPDATE cmdb.model_revision SET state=$2 WHERE model_revision_id=$1`, id, next); err != nil {
				return commandResult{}, err
			}
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO cmdb.model_revision_transition(transition_id,model_revision_id,from_state,to_state,actor_id,reason,content_etag) VALUES($1,$2,$3,$4,$5,$6,$7)`, uuid.New(), id, data.State, next, iam.Current(r).UserID, reason, payload.ETag)
		if err != nil {
			return commandResult{}, err
		}
		updated, err := readRevision(r, tx, model.ModelId, id)
		if err != nil {
			return commandResult{}, err
		}
		raw, err := json.Marshal(contract.CmdbModelRevisionResponse{Data: updated})
		return commandResult{ID: id, Status: 200, Body: raw}, err
	})
	if err != nil {
		return err
	}
	var response contract.CmdbModelRevisionResponse
	if err = json.Unmarshal(result.Body, &response); err != nil {
		return err
	}
	w.Header().Set("ETag", revisionETag(response.Data))
	iam.JSON(w, result.Status, result.Body)
	return nil
}
