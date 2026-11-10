package kickoff

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/knowledge"
	"keel/services/api/internal/kickoff/skill"
	"strconv"
)

// enrichImport handles one bounded section per worker turn. Confirmed mappings and
// deterministic rows do not incur model calls. Failure never discards parser output.
func (s *Service) enrichImport(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	if s.Skill == nil {
		return nil
	}
	var section, source, actor uuid.UUID
	var generation int64
	var dep, pack *uuid.UUID
	e := s.IAM.Pool.QueryRow(ctx, `SELECT sec.section_id,sec.source_document_id,i.created_by,i.normalization_generation,i.deployment_id,(i.versions->>'knowledge_pack_revision')::uuid
 FROM kickoff.section sec JOIN kickoff.import_job i USING(import_id)
 WHERE i.import_id=$1 AND i.tenant_id=$2 AND i.project_id=$3
 AND EXISTS(SELECT 1 FROM kickoff.candidate c JOIN kickoff.chunk_run cr USING(chunk_id) WHERE cr.section_id=sec.section_id AND c.review_state='needs_input' AND c.issue_type IN ('unmapped_fields','source_review'))
 AND NOT EXISTS(SELECT 1 FROM kickoff.skill_invocation a WHERE a.import_id=i.import_id AND a.section_id=sec.section_id AND a.normalization_generation=i.normalization_generation)
 ORDER BY sec.section_id LIMIT 1`, id, j.TenantID, j.ProjectID).Scan(&section, &source, &actor, &generation, &dep, &pack)
	if e == pgx.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	principal := &iam.Principal{UserID: actor, TenantID: &j.TenantID}
	if e = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, principal, j.ProjectID, dep, "kickoff.import.create", true); e != nil {
		return e
	}
	// External AI stays disabled in the runtime composition until provider routing
	// and tenant policy acceptance are explicitly enabled. No credentials are read.
	allowed := false
	if s.SkillEnabled {
		if e = s.IAM.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT ai_processing_enabled AND 'project_evidence'=ANY(allowed_data_classes) FROM iam.ai_policy WHERE tenant_id=$1),false)`, j.TenantID).Scan(&allowed); e != nil {
			return e
		}
	}
	input := skill.Input{TenantID: j.TenantID, ActorID: actor, ImportID: id, ProjectID: j.ProjectID, SourceID: source, PackRevision: pack, Task: "document_semantics", Authorized: true, AIAllowed: allowed, RequiresKnowledge: true, EntityTypes: []string{"device"}, Attributes: map[string]any{
		"display_name": map[string]any{"type": "string", "minLength": 1}, "serial_number": map[string]any{"type": "string", "minLength": 1}, "manufacturer": map[string]any{"type": "string", "minLength": 1}, "model_name": map[string]any{"type": "string", "minLength": 1}, "asset_type": map[string]any{"type": "string", "enum": []string{"server", "switch", "rack", "pdu", "ups"}},
	}}
	if allowed {
		rows, err := s.IAM.Pool.Query(ctx, `SELECT e.evidence_id,e.raw_value,e.locator FROM kickoff.evidence e WHERE e.import_id=$1 AND e.source_document_id=$2 AND EXISTS(SELECT 1 FROM kickoff.candidate c JOIN kickoff.chunk_run cr USING(chunk_id) WHERE cr.section_id=$3 AND c.content->'field_evidence' @> jsonb_build_array(jsonb_build_object('project_evidence_ref',e.evidence_id))) ORDER BY e.evidence_id LIMIT 24`, id, source, section)
		if err != nil {
			return err
		}
		for rows.Next() {
			var eid uuid.UUID
			var raw json.RawMessage
			var locator map[string]any
			if err = rows.Scan(&eid, &raw, &locator); err != nil {
				rows.Close()
				return err
			}
			input.Evidence = append(input.Evidence, skill.Evidence{ID: eid, ImportID: id, ProjectID: j.ProjectID, SourceID: source, Kind: "project_file", Text: string(raw), Locator: locator})
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if pack != nil && s.Knowledge != nil {
			// Retrieval is limited to the exact pinned pack; no latest-pack fallback.
			var vendor, model string
			if err := s.IAM.Pool.QueryRow(ctx, `SELECT CASE WHEN count(DISTINCT c.content->'attributes'->>'manufacturer')=1 THEN COALESCE(min(c.content->'attributes'->>'manufacturer'),'') ELSE '' END, CASE WHEN count(DISTINCT c.content->'attributes'->>'model_name')=1 THEN COALESCE(min(c.content->'attributes'->>'model_name'),'') ELSE '' END FROM kickoff.candidate c JOIN kickoff.chunk_run cr USING(chunk_id) WHERE cr.section_id=$1 AND c.review_state<>'superseded'`, section).Scan(&vendor, &model); err != nil {
				return err
			}
			// Unknown/fuzzy applicability stays manual until the deterministic resolver
			// supplies a canonical model; do not mix unrelated hardware generations.
			var chunks []knowledge.RetrievedChunk
			var err error
			if vendor != "" && model != "" {
				chunks, err = s.Knowledge.Search(ctx, *pack, model, knowledge.Filter{Publisher: vendor, Applicability: model, Domain: "hardware"}, 4)
			}
			if err != nil {
				return err
			}
			for _, c := range chunks {
				input.Evidence = append(input.Evidence, skill.Evidence{ID: c.ChunkId, Kind: "knowledge_pack", PackRevision: *pack, Approved: true, Text: c.Text, Locator: map[string]any{"source_revision_id": c.SourceRevisionId, "page": c.Page, "section": c.Section, "content_hash": c.ContentHash, "title": c.Title, "publisher": c.Publisher, "canonical_url": c.CanonicalURL, "document_version": c.DocumentVersion}})
			}
		}
	}
	result, runErr := s.Skill.Run(ctx, input)
	state, code := "awaiting_review", ""
	if runErr != nil {
		state = "unavailable"
		code = "AI_EXTRACTION_FAILED"
		if errors.Is(runErr, skill.ErrDisabled) {
			state = "disabled"
			code = "AI_DISABLED"
		}
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	if e = s.Projects.CheckEngineeringScope(ctx, tx, principal, j.ProjectID, dep, "kickoff.import.create", true); e != nil {
		return e
	}
	// Recheck pinned evidence eligibility after the model call and lock it through staging.
	if runErr == nil && pack != nil {
		rows, err := tx.Query(ctx, `SELECT s.state FROM platform.knowledge_source s JOIN platform.knowledge_pack p ON s.source_revision_id=ANY(p.source_revision_ids) WHERE p.revision_id=$1 ORDER BY s.source_revision_id FOR SHARE OF s`, pack)
		if err != nil {
			return err
		}
		valid := true
		count := 0
		for rows.Next() {
			var state string
			if err = rows.Scan(&state); err != nil {
				rows.Close()
				return err
			}
			count++
			valid = valid && (state == "approved" || state == "superseded")
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if !valid || count == 0 {
			result.Envelope = nil
			state = "unavailable"
			code = "KNOWLEDGE_WITHDRAWN"
		}
	}
	var envelope any
	if len(result.Envelope) > 0 {
		var v map[string]any
		if e = json.Unmarshal(result.Envelope, &v); e != nil {
			return e
		}
		envelope = result.Envelope
		// This is staging only. Formal Resolver/Validator and human decisions own step 4.
		chunk := uuid.New()
		if _, e = tx.Exec(ctx, `INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count,finished_at) VALUES($1,$2,$3,$4,'skill','succeeded',$5,0,$6,now())`, chunk, id, source, section, "skill:"+skill.Version+":"+strconv.FormatInt(generation, 10), len(v["candidates"].([]any))); e != nil {
			return e
		}
		for _, candidate := range v["candidates"].([]any) {
			c := candidate.(map[string]any)
			if _, e = tx.Exec(ctx, `INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,review_state,content,issue_type,risk,rule_results) VALUES($1,$2,$3,$4,'needs_input',$5,'semantic_review','medium','[{"code":"RESOLUTION_REVIEW_REQUIRED","status":"unresolved"}]')`, c["candidate_id"], id, source, chunk, marsh(c)); e != nil {
				return e
			}
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO kickoff.skill_invocation(invocation_id,import_id,section_id,normalization_generation,task_profile,skill_version,prompt_version,knowledge_pack_revision,provider_id,model_id,state,failure_code,attempts,envelope) VALUES($1,$2,$3,$4,'kickoff.document_semantics',$5,$6,$7,NULLIF($8::uuid,'00000000-0000-0000-0000-000000000000'),NULLIF($9::uuid,'00000000-0000-0000-0000-000000000000'),$10,$11,$12,$13) ON CONFLICT(import_id,section_id,normalization_generation) DO NOTHING`, uuid.New(), id, section, generation, skill.Version, skill.PromptVersion, pack, result.ProviderID, result.ModelID, state, code, result.Attempts, envelope); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return jobs.ErrYield
}
