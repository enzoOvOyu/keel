package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
	"sort"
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
	input := skill.Input{TenantID: j.TenantID, ActorID: actor, ImportID: id, ProjectID: j.ProjectID, SourceID: source, PackRevision: pack, Task: "document_semantics", Authorized: true, AIAllowed: allowed}
	var headers []string
	if e = s.IAM.Pool.QueryRow(ctx, `SELECT headers FROM kickoff.section WHERE section_id=$1`, section).Scan(&headers); e != nil {
		return e
	}
	var contextErr error
	if allowed {
		input.Evidence, contextErr = s.sectionEvidence(ctx, id, j.ProjectID, source, section)
	}
	originalHeaders := append([]string(nil), headers...)
	for _, ev := range input.Evidence {
		if ev.ColumnIndex > 0 {
			key := fmt.Sprintf("column_%d", ev.ColumnIndex)
			found := false
			for _, h := range headers {
				found = found || h == key
			}
			if !found {
				headers = append(headers, key)
			}
		}
	}
	var metadata map[string]any
	var rowCount int
	if e = s.IAM.Pool.QueryRow(ctx, `SELECT metadata,row_count FROM kickoff.section WHERE section_id=$1`, section).Scan(&metadata, &rowCount); e != nil {
		return e
	}
	input.Context = map[string]any{"inspection": metadata, "original_headers": originalHeaders, "parsed_row_count": rowCount, "source_columns": headers, "scope": "one source region; representative rows, not the whole document", "canonical_schema_version": "1.0.0"}
	targets := []string{"_ignore"}
	seen := map[string]bool{}
	for _, target := range aliases {
		if !seen[target] {
			targets = append(targets, target)
			seen[target] = true
		}
	}
	sort.Strings(targets)
	var result skill.Result
	var suggestion any
	runErr := contextErr
	if runErr == nil {
		var proposed *c.KickoffMappingSuggestion
		result, proposed, runErr = s.Skill.SuggestMapping(ctx, input, headers, targets)
		if proposed != nil {
			suggestion = marsh(proposed)
		}
	}
	state, code := "awaiting_review", ""
	if runErr != nil {
		state = "unavailable"
		code = "AI_EXTRACTION_FAILED"
		switch runErr.Error() {
		case "PARSED_ARTIFACT_REQUIRED", "AI_CONTEXT_LIMIT", "MAPPING_UNRESOLVED", "MIXED_REGION_REQUIRES_REVIEW", "AI_OUTPUT_INVALID", "AI_EVIDENCE_INVALID", "KNOWLEDGE_PACK_REQUIRED":
			code = runErr.Error()
		}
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
	// Mapping suggestions are not entity candidates and never reach CMDB commit.
	// Existing confirmed mapping API is the only path to a reusable rule.
	var envelope any
	if runErr == nil {
		envelope = result.Envelope
		if _, e = tx.Exec(ctx, `UPDATE kickoff.section SET mapping_suggestion=$2 WHERE section_id=$1`, section, suggestion); e != nil {
			return e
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

// Read representative complete rows from persisted parser artifacts. Evidence IDs
// are identical to deterministic extraction, not minted by the model or inferred
// from UUID ordering. First/middle/last chunks preserve large-table coverage.
func (s *Service) sectionEvidence(ctx context.Context, importID, projectID, sourceID, sectionID uuid.UUID) ([]skill.Evidence, error) {
	rows, err := s.IAM.Pool.Query(ctx, `WITH chunks AS (
 SELECT cr.chunk_id,a.object_key,a.sha256,row_number() OVER(ORDER BY cr.row_start) n,count(*) OVER() total
 FROM kickoff.chunk_run cr JOIN kickoff.parsed_artifact a USING(chunk_id)
 WHERE cr.import_id=$1 AND cr.section_id=$2 AND cr.stage='normalize'
 AND EXISTS(SELECT 1 FROM kickoff.candidate c WHERE c.chunk_id=cr.chunk_id AND c.review_state<>'superseded')
 ) SELECT chunk_id,object_key,sha256 FROM chunks WHERE n=1 OR n=(total+1)/2 OR n=total ORDER BY n`, importID, sectionID)
	if err != nil {
		return nil, err
	}
	type artifact struct {
		id        uuid.UUID
		key, hash string
	}
	artifacts := []artifact{}
	for rows.Next() {
		var a artifact
		if err = rows.Scan(&a.id, &a.key, &a.hash); err != nil {
			rows.Close()
			return nil, err
		}
		artifacts = append(artifacts, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(artifacts) == 0 {
		return nil, errors.New("PARSED_ARTIFACT_REQUIRED")
	}
	store, err := s.Store(ctx)
	if err != nil {
		return nil, err
	}
	evidence := []skill.Evidence{}
	size := 0
	for _, a := range artifacts {
		body, err := store.Get(ctx, a.key)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(body, 64<<20))
		body.Close()
		if err != nil {
			return nil, err
		}
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != a.hash {
			return nil, errors.New("PARSED_ARTIFACT_HASH_MISMATCH")
		}
		var parsed []ingestion.Row
		if err = json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		selected := map[int]bool{}
		for _, index := range []int{0, len(parsed) / 2, len(parsed) - 1} {
			if index < 0 || selected[index] {
				continue
			}
			selected[index] = true
			row := parsed[index]
			batch := []skill.Evidence{}
			rowSize := 0
			candidate := uuid.NewSHA1(a.id, []byte(fmt.Sprint(row.Number)))
			for i, cell := range row.Cells {
				column := fmt.Sprintf("column_%d", i+1)
				if i < len(row.Headers) {
					column = row.Headers[i]
				}
				eid := uuid.NewSHA1(candidate, []byte("raw:"+column+fmt.Sprint(i)))
				rawValue := any(cell.Raw)
				if cell.Formula != "" {
					rawValue = map[string]any{"cached_value": cell.Raw, "formula": cell.Formula}
				}
				value := string(marsh(map[string]any{"source_column": column, "value": cell.Raw, "formula": cell.Formula, "hidden": cell.Hidden, "row": row.Number}))
				rowSize += len(value)
				batch = append(batch, skill.Evidence{ID: eid, ImportID: importID, ProjectID: projectID, SourceID: sourceID, Kind: "project_file", Text: value, Column: column, ColumnIndex: i + 1, Raw: rawValue, Locator: cell.Locator})
			}
			if size+rowSize > 48000 || len(evidence)+len(batch) > 600 {
				continue
			}
			evidence = append(evidence, batch...)
			size += rowSize
		}
	}
	if len(evidence) == 0 {
		return nil, errors.New("AI_CONTEXT_LIMIT")
	}
	return evidence, nil
}
