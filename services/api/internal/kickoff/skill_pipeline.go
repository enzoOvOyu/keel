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
)

func (s *Service) engineeringAllowed(ctx context.Context, tenant uuid.UUID) (bool, error) {
	if s.Skill == nil || !s.SkillEnabled {
		return false, nil
	}
	var allowed bool
	err := s.IAM.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT ai_processing_enabled AND 'project_evidence'=ANY(allowed_data_classes) FROM iam.ai_policy WHERE tenant_id=$1),false)`, tenant).Scan(&allowed)
	return allowed, err
}

// Each worker turn understands one complete region family, not isolated columns.
func (s *Service) enrichImport(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	allowed, err := s.engineeringAllowed(ctx, j.TenantID)
	if err != nil || !allowed {
		return err
	}
	var section, source, actor uuid.UUID
	var generation int64
	var pack, dep *uuid.UUID
	var headers []string
	var metadata map[string]any
	var count int
	err = s.IAM.Pool.QueryRow(ctx, `SELECT sec.section_id,sec.source_document_id,i.created_by,i.normalization_generation,(i.versions->>'knowledge_pack_revision')::uuid,i.deployment_id,sec.headers,sec.metadata,sec.row_count
 FROM kickoff.section sec JOIN kickoff.import_job i USING(import_id)
 WHERE i.import_id=$1 AND i.tenant_id=$2 AND i.project_id=$3 AND NOT EXISTS(
 SELECT 1 FROM kickoff.engineering_checkpoint c WHERE c.import_id=i.import_id AND c.normalization_generation=i.normalization_generation AND c.skill_version=$4 AND c.step='understand' AND c.subject_id=sec.section_id AND (c.state='succeeded' OR c.worker_job_id=$5)) ORDER BY sec.source_document_id,sec.name LIMIT 1`, id, j.TenantID, j.ProjectID, skill.Version, j.ID).Scan(&section, &source, &actor, &generation, &pack, &dep, &headers, &metadata, &count)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	principal := &iam.Principal{UserID: actor, TenantID: &j.TenantID}
	if err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, principal, j.ProjectID, dep, "kickoff.import.create", true); err != nil {
		return err
	}
	evidence, err := s.engineeringSamples(ctx, id, j.ProjectID, source, section)
	if err != nil {
		return err
	}
	// Deduplicate header families in the workbook overview; no row-by-row LLM calls.
	rows, err := s.IAM.Pool.Query(ctx, `SELECT name,headers,row_count FROM kickoff.section WHERE import_id=$1 ORDER BY source_document_id,name`, id)
	if err != nil {
		return err
	}
	families := map[string]map[string]any{}
	for rows.Next() {
		var name string
		var h []string
		var n int
		if err = rows.Scan(&name, &h, &n); err != nil {
			rows.Close()
			return err
		}
		key := string(marsh(h))
		if families[key] == nil {
			families[key] = map[string]any{"headers": h, "sections": []any{}}
		}
		families[key]["sections"] = append(families[key]["sections"].([]any), map[string]any{"name": name, "rows": n})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	manifest := []any{}
	for _, v := range families {
		manifest = append(manifest, v)
	}
	input := skill.Input{TenantID: j.TenantID, ActorID: actor, ImportID: id, ProjectID: j.ProjectID, SourceID: source, PackRevision: pack, Authorized: true, AIAllowed: true, Evidence: evidence, Context: map[string]any{"workbook": manifest, "headers": headers, "inspection": metadata, "data_rows": count, "column_index_base": 1}}
	// Previous derived metadata is not evidence for a new interpretation.
	delete(metadata, "engineering_plan")
	delete(metadata, "engineering_generation")
	result, plan, runErr := s.Skill.Understand(ctx, input)
	state, code := "succeeded", ""
	if runErr != nil {
		state = "unavailable"
		code = runErr.Error()
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	if plan != nil {
		metadata["engineering_plan"] = plan
		metadata["engineering_generation"] = generation
		if _, err = tx.Exec(ctx, `UPDATE kickoff.section SET metadata=$2 WHERE section_id=$1`, section, marsh(metadata)); err != nil {
			return err
		}
	}
	payload := map[string]any{"plan": plan, "failure_code": code, "envelope": result.Envelope, "provider_id": result.ProviderID, "model_id": result.ModelID}
	if err = engineeringCheckpoint(ctx, tx, j, id, generation, "understand", section, state, payload); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO kickoff.skill_invocation(invocation_id,import_id,section_id,normalization_generation,task_profile,skill_version,prompt_version,knowledge_pack_revision,provider_id,model_id,state,failure_code,attempts,envelope,worker_job_id) VALUES($1,$2,$3,$4,'kickoff.document_semantics',$5,$6,$7,NULLIF($8::uuid,'00000000-0000-0000-0000-000000000000'),NULLIF($9::uuid,'00000000-0000-0000-0000-000000000000'),$10,$11,$12,$13,$14) ON CONFLICT DO NOTHING`, uuid.New(), id, section, generation, skill.Version, skill.PromptVersion, pack, result.ProviderID, result.ModelID, map[bool]string{true: "awaiting_review", false: "unavailable"}[runErr == nil], code, result.Attempts, result.Envelope, j.ID)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return jobs.ErrYield
}

func engineeringCheckpoint(ctx context.Context, tx pgx.Tx, j jobs.Job, id uuid.UUID, generation int64, step string, subject uuid.UUID, state string, result any) error {
	_, err := tx.Exec(ctx, `INSERT INTO kickoff.engineering_checkpoint(import_id,normalization_generation,skill_version,step,subject_id,worker_job_id,state,result) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(import_id,normalization_generation,skill_version,step,subject_id) DO UPDATE SET state=EXCLUDED.state,result=EXCLUDED.result,worker_job_id=EXCLUDED.worker_job_id,updated_at=now()`, id, generation, skill.Version, step, subject, j.ID, state, marsh(result))
	return err
}
func (s *Service) engineeringRevision(ctx context.Context, id uuid.UUID) (int64, string, error) {
	var mappings []uuid.UUID
	var generation int64
	err := s.IAM.Pool.QueryRow(ctx, `SELECT versions->'mapping_revision_ids',normalization_generation FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&mappings, &generation)
	return generation, fmt.Sprintf("%x", sha256.Sum256(marsh([]any{mappings, generation}))), err
}
func (s *Service) engineeringRows(ctx context.Context, key, hash string) ([]ingestion.Row, error) {
	store, err := s.Store(ctx)
	if err != nil {
		return nil, err
	}
	body, err := store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != hash {
		return nil, errors.New("PARSED_ARTIFACT_HASH_MISMATCH")
	}
	var rows []ingestion.Row
	err = json.Unmarshal(raw, &rows)
	return rows, err
}
func (s *Service) engineeringSamples(ctx context.Context, id, project, source, section uuid.UUID) ([]skill.Evidence, error) {
	_, revision, err := s.engineeringRevision(ctx, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH a AS(SELECT cr.chunk_id,p.object_key,p.sha256,row_number() OVER(ORDER BY row_start) n,count(*) OVER() total FROM kickoff.chunk_run cr JOIN kickoff.parsed_artifact p USING(chunk_id) WHERE cr.import_id=$1 AND cr.section_id=$2 AND cr.normalization_revision=$3) SELECT chunk_id,object_key,sha256,n,total FROM a WHERE n=1 OR n=(total+1)/2 OR n=total ORDER BY n`, id, section, revision)
	if err != nil {
		return nil, err
	}
	type artifact struct {
		id        uuid.UUID
		key, hash string
		n, total  int
	}
	artifacts := []artifact{}
	for rows.Next() {
		var a artifact
		if err = rows.Scan(&a.id, &a.key, &a.hash, &a.n, &a.total); err != nil {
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
	evidence := []skill.Evidence{}
	for _, a := range artifacts {
		parsed, err := s.engineeringRows(ctx, a.key, a.hash)
		if err != nil {
			return nil, err
		}
		indexes := []int{len(parsed) / 2}
		if a.n == 1 {
			indexes = []int{0, min(1, len(parsed)-1)}
		} else if a.n == a.total {
			indexes = []int{len(parsed) - 1}
		}
		for _, index := range indexes {
			if index < 0 {
				continue
			}
			row := parsed[index]
			cells := map[string]any{}
			safeCells := map[string]any{}
			formulas := map[string]string{}
			safeFormulas := map[string]string{}
			for k, cell := range row.Cells {
				cells[fmt.Sprint(k+1)] = cell.Raw
				header := ""
				if k < len(row.Headers) {
					header = row.Headers[k]
				}
				safeCells[fmt.Sprint(k+1)] = skill.RedactSourceValue(header, cell.Raw)
				if cell.Formula != "" {
					formulas[fmt.Sprint(k+1)] = cell.Formula
					safeFormulas[fmt.Sprint(k+1)] = skill.RedactSourceValue(header, cell.Formula)
				}
			}
			ref := uuid.NewSHA1(a.id, []byte(fmt.Sprintf("engineering-row:%d", row.Number)))
			locator := map[string]any{}
			if len(row.Cells) > 0 {
				for key, value := range row.Cells[0].Locator {
					locator[key] = value
				}
			}
			locator["row"] = row.Number
			if locator["kind"] == "spreadsheet" && len(row.Cells) > 0 {
				locator["cell_range"] = fmt.Sprint(row.Cells[0].Locator["cell_range"]) + ":" + fmt.Sprint(row.Cells[len(row.Cells)-1].Locator["cell_range"])
			}
			raw := map[string]any{"row": row.Number, "cells": cells, "formulas": formulas}
			if _, err = s.IAM.Pool.Exec(ctx, `INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalization_rule_revision) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, ref, id, source, marsh(locator), marsh(raw), skill.Version); err != nil {
				return nil, err
			}
			evidence = append(evidence, skill.Evidence{ID: ref, ImportID: id, ProjectID: project, SourceID: source, Kind: "project_file", Text: string(marsh(map[string]any{"row": row.Number, "cells": safeCells, "formulas": safeFormulas})), Raw: raw, Locator: locator})
		}
	}
	return evidence, nil
}
