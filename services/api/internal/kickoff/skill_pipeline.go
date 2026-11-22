package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
)

// Project permission is checked by the worker and Gateway. There is no separate
// tenant-facing AI enrollment step in the account/project product workflow.
func (s *Service) engineeringAllowed(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.Skill != nil && s.SkillEnabled, nil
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
	// Clear tabular signatures are already executable extraction plans. Keep AI
	// for unfamiliar structure and cross-sheet interpretation.
	native := sourceLayoutFor(headers).kind != "" || len(workbookTabs(headers)) > 0 || len(elevationHeaders(headers)) > 0
	localOnly := native && hasUncoveredNativeRows(metadata)
	if native && !localOnly {
		tx, err := s.IAM.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if err = fence(ctx, tx, j); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE kickoff.section SET metadata=metadata-'engineering_plan'-'engineering_generation' WHERE section_id=$1`, section); err != nil {
			return err
		}
		if err = engineeringCheckpoint(ctx, tx, j, id, generation, "understand", section, "succeeded", map[string]any{"basis": "explicit_headers"}); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
		return jobs.ErrYield
	}
	evidence, bounds, omitted, err := s.engineeringSamples(ctx, id, j.ProjectID, source, section, localOnly)
	if err != nil {
		return err
	}
	// Keep workbook-level context without sending every other sheet's
	// full header rows for each independent semantic request.
	rows, err := s.IAM.Pool.Query(ctx, `SELECT name,row_count,jsonb_array_length(headers) FROM kickoff.section WHERE import_id=$1 ORDER BY source_document_id,name`, id)
	if err != nil {
		return err
	}
	manifest := []any{}
	for rows.Next() {
		var name string
		var n, columns int
		if err = rows.Scan(&name, &n, &columns); err != nil {
			rows.Close()
			return err
		}
		manifest = append(manifest, map[string]any{"name": name, "rows": n, "columns": columns})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	input := skill.Input{TenantID: j.TenantID, ActorID: actor, ImportID: id, ProjectID: j.ProjectID, SourceID: source, PackRevision: pack, Authorized: true, AIAllowed: true, Evidence: evidence, SourceBounds: &bounds, Context: map[string]any{"workbook": manifest, "headers": headers, "inspection": metadata, "data_rows": count, "column_index_base": 1, "source_bounds": map[string]any{"start_row": bounds.Start, "end_row": bounds.End, "columns": bounds.Columns}, "sample_rows_omitted": omitted}}
	if err := s.equipmentContext(ctx, &input); err != nil {
		return err
	}
	// Structural indexes contain no source values; do not duplicate their full spans in model context.
	inspection := map[string]any{}
	for key, value := range metadata {
		if key != "engineering_structure" && key != "engineering_plan" && key != "engineering_generation" && key != "merged_ranges" && key != "header_values" && key != "embedded_picture_cells" {
			inspection[key] = value
		}
	}
	if pictureCells, ok := metadata["embedded_picture_cells"].([]any); ok {
		inspection["embedded_picture_count"] = len(pictureCells)
	}
	input.Context["inspection"] = inspection
	if localOnly {
		input.Context["recognition_focus"] = "Analyze secondary tables and partial rows, including separate column bands beside the primary table. Preserve explicit primary endpoint mappings."
	}
	// Previous derived metadata is not evidence for a new interpretation.
	delete(metadata, "engineering_plan")
	delete(metadata, "engineering_generation")
	understood, err := s.understandSourceRange(ctx, j, id, generation, section, input)
	if err != nil {
		return err
	}
	result, plan, code := understood.Result, understood.Plan, understood.Failure
	state := "succeeded"
	if code != "" {
		state = "unavailable"
		if plan != nil {
			state = "partial"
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
	if plan != nil {
		delete(metadata, "engineering_structure")
		metadata["engineering_plan"] = plan
		metadata["engineering_generation"] = generation
		if _, err = tx.Exec(ctx, `UPDATE kickoff.section SET metadata=metadata || $2::jsonb WHERE section_id=$1`, section, marsh(metadata)); err != nil {
			return err
		}
	}
	if len(bounds.LayoutRanges) > 0 {
		if _, err = tx.Exec(ctx, `UPDATE kickoff.section SET metadata=jsonb_set(metadata,'{engineering_layout_ranges}',$2::jsonb) WHERE section_id=$1`,
			section, marsh(bounds.LayoutRanges)); err != nil {
			return err
		}
	}
	payload := map[string]any{"plan": plan, "failure_code": code, "envelope": result.Envelope, "provider_id": result.ProviderID, "model_id": result.ModelID, "knowledge": result.Knowledge}
	if err = engineeringCheckpoint(ctx, tx, j, id, generation, "understand", section, state, payload); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO kickoff.skill_invocation(invocation_id,import_id,section_id,normalization_generation,task_profile,skill_version,prompt_version,knowledge_pack_revision,provider_id,model_id,state,failure_code,attempts,envelope,worker_job_id) VALUES($1,$2,$3,$4,'kickoff.document_semantics',$5,$6,$7,NULLIF($8::uuid,'00000000-0000-0000-0000-000000000000'),NULLIF($9::uuid,'00000000-0000-0000-0000-000000000000'),$10,$11,$12,$13,$14) ON CONFLICT DO NOTHING`, uuid.New(), id, section, generation, skill.Version, skill.DocumentPromptVersion, pack, result.ProviderID, result.ModelID, map[bool]string{true: "awaiting_review", false: "unavailable"}[code == ""], code, result.Attempts, result.Envelope, j.ID)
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
func (s *Service) engineeringSamples(ctx context.Context, id, project, source, section uuid.UUID, localOnly bool) ([]skill.Evidence, skill.SourceBounds, int, error) {
	bounds := skill.SourceBounds{}
	_, revision, err := s.engineeringRevision(ctx, id)
	if err != nil {
		return nil, bounds, 0, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT cr.chunk_id,p.object_key,p.sha256,sec.metadata->'engineering_structure'->cr.chunk_id::text
      FROM kickoff.chunk_run cr JOIN kickoff.parsed_artifact p USING(chunk_id) JOIN kickoff.section sec USING(section_id)
      WHERE cr.import_id=$1 AND cr.section_id=$2 AND cr.normalization_revision=$3 ORDER BY cr.row_start,cr.chunk_id`, id, section, revision)
	if err != nil {
		return nil, bounds, 0, err
	}
	type artifact struct {
		id        uuid.UUID
		key, hash string
		structure *engineeringStructure
	}
	artifacts := []artifact{}
	for rows.Next() {
		var a artifact
		if err = rows.Scan(&a.id, &a.key, &a.hash, &a.structure); err != nil {
			rows.Close()
			return nil, bounds, 0, err
		}
		artifacts = append(artifacts, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, bounds, 0, err
	}
	newStructures := map[string]engineeringStructure{}
	for i := range artifacts {
		a := &artifacts[i]
		if a.structure == nil || a.structure.Version != engineeringStructureVersion {
			// Legacy artifacts are indexed once. No XLSX reparse or new model call.
			parsed, readErr := s.engineeringRows(ctx, a.key, a.hash)
			err = readErr
			if err != nil {
				return nil, bounds, 0, err
			}
			indexed := indexEngineeringRows(parsed)
			a.structure = &indexed
			newStructures[a.id.String()] = indexed
		}
		b := a.structure.Bounds
		if b.Start > 0 && (bounds.Start == 0 || b.Start < bounds.Start) {
			bounds.Start = b.Start
		}
		bounds.End = max(bounds.End, b.End)
		bounds.Columns = max(bounds.Columns, b.Columns)
		bounds.Spans = append(bounds.Spans, b.Spans...)
		for _, span := range b.LayoutRanges {
			if !slices.Contains(bounds.LayoutRanges, span) {
				bounds.LayoutRanges = append(bounds.LayoutRanges, span)
			}
		}
	}
	if len(newStructures) > 0 {
		_, err = s.IAM.Pool.Exec(ctx, `UPDATE kickoff.section SET metadata=jsonb_set(metadata,'{engineering_structure}',COALESCE(metadata->'engineering_structure','{}'::jsonb)||$2::jsonb) WHERE section_id=$1`, section, marsh(newStructures))
		if err != nil {
			return nil, bounds, 0, err
		}
	}
	indexes := make([]engineeringStructure, 0, len(artifacts))
	anchorCount := 0
	for _, a := range artifacts {
		index := *a.structure
		if localOnly {
			numbers := make(map[int]bool, len(index.Uncovered))
			for _, row := range index.Uncovered {
				numbers[row] = true
			}
			index.Samples = nil
			index.Anchors = nil
			index.Bounds = skill.SourceBounds{}
			for _, sample := range a.structure.Samples {
				if numbers[sample.Row] {
					index.Samples = append(index.Samples, sample)
				}
			}
			for _, row := range a.structure.Anchors {
				if numbers[row] {
					index.Anchors = append(index.Anchors, row)
				}
			}
		}
		anchorCount += len(index.Anchors)
		indexes = append(indexes, index)
	}
	if localOnly {
		// The executable native plan already owns primary columns. An AI plan
		// for a second table is not required to account for those cells again.
		native := map[int]bool{}
		for _, a := range artifacts {
			for _, row := range a.structure.Uncovered {
				native[row] = true
			}
		}
		for _, span := range bounds.Spans {
			for row := span.Start; row <= span.End; row++ {
				if native[row] {
					bounds.OptionalSpans = append(bounds.OptionalSpans, span)
					break
				}
			}
		}
		bounds.Spans = nil
	}
	chosen, omitted := chooseEngineeringSamples(indexes, max(32, min(128, anchorCount)))

	evidence := []skill.Evidence{}
	evidenceRows := []map[string]any{}
	for _, a := range artifacts {
		needed := false
		for _, sample := range a.structure.Samples {
			if chosen[sample.Row] {
				needed = true
				break
			}
		}
		if !needed {
			continue
		}
		parsed, err := s.engineeringRows(ctx, a.key, a.hash)
		if err != nil {
			return nil, bounds, omitted, err
		}
		for _, row := range parsed {
			if !chosen[row.Number] {
				continue
			}

			cells := map[string]any{}
			safeCells := map[string]any{}
			formulas := map[string]string{}
			safeFormulas := map[string]string{}
			anchors := map[string]any{}
			safeAnchors := map[string]any{}
			results := map[string]any{}
			for k, cell := range row.Cells {
				column := fmt.Sprint(k + 1)
				header := ""
				if k < len(row.Headers) {
					header = row.Headers[k]
				}
				if value := sourceCellValue(cell); value != "" {
					cells[column] = cell.Raw
					safeCells[column] = skill.RedactSourceValue(header, value)
				}
				if cell.Formula != "" {
					formulas[column] = cell.Formula
					if cell.FormulaResult != nil {
						safeFormulas[column] = cell.FormulaResult.Status
					}
				}
				if anchor := cell.MergeAnchor; anchor != nil {
					anchors[column] = map[string]any{"value": anchor.Raw, "locator": anchor.Locator}
					safeAnchors[column] = map[string]any{"value": skill.RedactSourceValue(header, anchor.Raw), "locator": anchor.Locator}
				}
				if cell.FormulaResult != nil {
					results[column] = cell.FormulaResult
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
			input := map[string]any{"row": row.Number, "cells": safeCells, "formulas": safeFormulas}
			if len(anchors) > 0 {
				raw["merge_anchors"], input["merge_anchors"] = anchors, safeAnchors
			}
			if len(results) > 0 {
				raw["formula_results"] = results
			}
			evidenceRows = append(evidenceRows, map[string]any{"evidence_id": ref, "locator": locator, "raw_value": raw})

			evidence = append(evidence, skill.Evidence{ID: ref, ImportID: id, ProjectID: project, SourceID: source, Kind: "project_file", Text: string(marsh(input)), Raw: raw, Locator: locator})
		}
	}
	if len(evidenceRows) > 0 {
		_, err = s.IAM.Pool.Exec(ctx, `INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalization_rule_revision)
          SELECT evidence_id,$1,$2,locator,raw_value,$4 FROM jsonb_to_recordset($3::jsonb) AS x(evidence_id uuid,locator jsonb,raw_value jsonb) ON CONFLICT DO NOTHING`, id, source, marsh(evidenceRows), skill.Version)
		if err != nil {
			return nil, bounds, omitted, err
		}
	}
	return evidence, bounds, omitted, nil
}

func hasUncoveredNativeRows(metadata map[string]any) bool {
	indexes, _ := metadata["engineering_structure"].(map[string]any)
	for _, value := range indexes {
		index, _ := value.(map[string]any)
		rows, _ := index["uncovered_native_rows"].([]any)
		if len(rows) > 0 {
			return true
		}
	}
	return false
}
