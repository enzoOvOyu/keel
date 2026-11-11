package kickoff

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/knowledge"
	"keel/services/api/internal/kickoff/skill"
)

// Model explanations rank already authorized alternatives. They never assign
// target_ci_id, accept a candidate, or change deterministic rule results.
func (s *Service) explainAmbiguities(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	if !s.SkillEnabled || s.Skill == nil {
		return nil
	}
	var allowed bool
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT ai_processing_enabled AND 'project_evidence'=ANY(allowed_data_classes) FROM iam.ai_policy WHERE tenant_id=$1),false)`, j.TenantID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return nil
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE import_id=$1 AND review_state='needs_input' AND issue_type IN('IDENTITY_REVIEW_REQUIRED','MODEL_REVISION_REQUIRED','DUPLICATE_PLANNED_IDENTITY') AND semantic_suggestion IS NULL AND issue_type=(SELECT issue_type FROM kickoff.candidate WHERE import_id=$1 AND review_state='needs_input' AND issue_type IN('IDENTITY_REVIEW_REQUIRED','MODEL_REVISION_REQUIRED','DUPLICATE_PLANNED_IDENTITY') AND semantic_suggestion IS NULL ORDER BY candidate_id LIMIT 1) ORDER BY candidate_id LIMIT 16`, id)
	if err != nil {
		return err
	}
	candidates := []reviewCandidate{}
	for rows.Next() {
		v, err := scanReview(rows)
		if err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return nil
	}
	if candidates[0].Issue == "MODEL_REVISION_REQUIRED" {
		first := attributes(candidates[0])
		group := make([]reviewCandidate, 0, len(candidates))
		for _, candidate := range candidates {
			a := attributes(candidate)
			if textField(a, "model_name") == textField(first, "model_name") && textField(a, "manufacturer") == textField(first, "manufacturer") {
				group = append(group, candidate)
			}
		}
		candidates = group
	}
	var actor uuid.UUID
	var pack, dep *uuid.UUID
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT created_by,(versions->>'knowledge_pack_revision')::uuid,deployment_id FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 AND project_id=$3`, id, j.TenantID, j.ProjectID).Scan(&actor, &pack, &dep); err != nil {
		return err
	}
	input := skill.Input{TenantID: j.TenantID, ActorID: actor, ImportID: id, ProjectID: j.ProjectID, SourceID: candidates[0].SourceID, PackRevision: pack, Task: "cross_file_resolution", Authorized: true, AIAllowed: true, EntityTypes: []string{"resolution_advice"}, MaxCandidates: len(candidates)}
	refColumns := map[uuid.UUID]string{}
	for _, v := range candidates {
		fields, _ := v.Content["field_evidence"].([]any)
		for _, raw := range fields {
			field, _ := raw.(map[string]any)
			if ref := idField(field, "project_evidence_ref"); ref != nil {
				refColumns[*ref] = textField(field, "field_path")
			}
		}
	}
	ids := []string{}
	contextRows := []any{}
	refs := []uuid.UUID{}
	for _, v := range candidates {
		ids = append(ids, v.ID.String())
		refs = append(refs, candidateEvidence(v)...)
		input.AuthorizedSources = append(input.AuthorizedSources, v.SourceID)
		contextRows = append(contextRows, map[string]any{"candidate_ref": v.ID, "attributes": attributes(v), "choices": v.Choices, "rules": v.Rules})
	}
	if candidates[0].Issue == "MODEL_REVISION_REQUIRED" {
		input.Task = "model_variant_disambiguation"
		input.RequiresKnowledge = true
		model := textField(attributes(candidates[0]), "model_name")
		vendor := textField(attributes(candidates[0]), "manufacturer")
		// Retrieval is exact and source-scoped; absence remains unresolved.
		if model != "" && vendor != "" {
			input.KnowledgeQuery = model
			input.KnowledgeFilter = knowledge.Filter{Publisher: vendor, Applicability: model, Domain: "hardware"}
		}
	}
	input.Attributes = map[string]any{"candidate_ref": map[string]any{"type": "string", "enum": ids}, "recommended_choice_id": map[string]any{"type": "string", "format": "uuid"}, "message": map[string]any{"type": "string", "minLength": 1, "maxLength": 1000}}
	input.Context = map[string]any{"candidates": contextRows, "instruction": "Explain only genuine ambiguity. Optionally recommend an existing choice ID supplied for this candidate. No new identities, no automatic merge, no compatibility certification."}
	rows, err = s.IAM.Pool.Query(ctx, `SELECT evidence_id,source_document_id,raw_value,locator FROM kickoff.evidence WHERE import_id=$1 AND evidence_id=ANY($2) ORDER BY evidence_id LIMIT 80`, id, refs)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ref, source uuid.UUID
		var raw json.RawMessage
		var locator map[string]any
		if err = rows.Scan(&ref, &source, &raw, &locator); err != nil {
			rows.Close()
			return err
		}
		input.Evidence = append(input.Evidence, skill.Evidence{ID: ref, ImportID: id, ProjectID: j.ProjectID, SourceID: source, Kind: "project_file", Text: string(raw), Column: refColumns[ref], Raw: raw, Locator: locator})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	result, runErr := s.Skill.Run(ctx, input)
	advice := map[string]map[string]any{}
	if runErr == nil {
		var envelope struct {
			Candidates []struct {
				Attributes map[string]any `json:"attributes"`
				Evidence   []struct {
					Ref uuid.UUID `json:"project_evidence_ref"`
				} `json:"field_evidence"`
			} `json:"candidates"`
		}
		if err = json.Unmarshal(result.Envelope, &envelope); err != nil {
			return err
		}
		for _, item := range envelope.Candidates {
			candidate := textField(item.Attributes, "candidate_ref")
			choice := textField(item.Attributes, "recommended_choice_id")
			valid := choice == ""
			found := false
			for _, v := range candidates {
				if v.ID.String() == candidate {
					found = true
					for _, option := range v.Choices {
						if marshaledID(option["id"]) == choice {
							valid = true
						}
					}
				}
			}
			if !found || !valid {
				continue
			}
			refs := []uuid.UUID{}
			for _, ev := range item.Evidence {
				if ev.Ref != uuid.Nil {
					refs = append(refs, ev.Ref)
				}
			}
			a := map[string]any{"state": "awaiting_review", "message": textField(item.Attributes, "message"), "evidence_refs": refs, "skill_version": skill.Version}
			if choice != "" {
				a["recommended_choice_id"] = choice
			}
			if result.ProviderID != uuid.Nil {
				a["provider_id"] = result.ProviderID
			}
			if result.ModelID != uuid.Nil {
				a["model_id"] = result.ModelID
			}
			advice[candidate] = a
		}
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	if err = s.Projects.CheckEngineeringScope(ctx, tx, &iam.Principal{UserID: actor, TenantID: &j.TenantID}, j.ProjectID, dep, "kickoff.import.create", true); err != nil {
		return err
	}
	for _, v := range candidates {
		a := advice[v.ID.String()]
		if a == nil {
			a = map[string]any{"state": "unavailable", "message": "Semantic interpretation unavailable; deterministic review remains available.", "evidence_refs": []uuid.UUID{}, "skill_version": skill.Version}
		}
		if _, err = tx.Exec(ctx, `UPDATE kickoff.candidate SET semantic_suggestion=$2 WHERE candidate_id=$1 AND revision=$3 AND review_state='needs_input'`, v.ID, marsh(a), v.Revision); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return jobs.ErrYield
}
func marshaledID(v any) string {
	switch id := v.(type) {
	case string:
		return id
	case uuid.UUID:
		return id.String()
	}
	return ""
}
