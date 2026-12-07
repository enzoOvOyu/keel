package kickoff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"reflect"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	c "keel/services/api/internal/kickoffclient"
)

// fence 与每次候选/状态事务共用租约锁；过期 worker 无法绕过 checkpoint 写入。
func fence(ctx context.Context, tx pgx.Tx, j jobs.Job) error {
	var yes bool
	e := tx.QueryRow(ctx, `SELECT lease_token=$2 AND lease_until>now() AND NOT cancel_requested AND status='running' FROM kickoff.job WHERE job_id=$1 FOR UPDATE`, j.ID, j.Token).Scan(&yes)
	if e != nil {
		return e
	}
	if !yes {
		return jobs.ErrLeaseLost
	}
	return nil
}
func (s *Service) HandleImport(ctx context.Context, j jobs.Job, checkpoint func(json.RawMessage) error) error {
	var input struct {
		ImportID  uuid.UUID `json:"import_id"`
		ActorID   uuid.UUID `json:"actor_id"`
		Operation string    `json:"operation"`
	}
	if e := json.Unmarshal(j.Payload, &input); e != nil {
		return e
	}
	if input.Operation == "planning_generate" {
		return s.handlePlanning(ctx, j, checkpoint)
	}
	if input.Operation == "planning_bom" {
		return s.handlePlanningBOM(ctx, j, checkpoint)
	}
	if input.Operation == "room_drawing" {
		return s.handleRoomDrawing(ctx, j, checkpoint)
	}
	if input.Operation == "planning_stage" {
		return s.handlePlanningStage(ctx, j)
	}
	if input.Operation == "repair_commit" {
		return s.repairCommitted(ctx, j)
	}
	if input.Operation == "topology_preparation" {
		return s.handleTopologyPreparation(ctx, j)
	}
	if input.Operation == "review_task" {
		return s.handleReviewTask(ctx, j)
	}
	if input.Operation == "commit" {
		return s.handleCommit(ctx, j)
	}
	var dep, previousImport *uuid.UUID
	var versions c.KickoffVersions
	var generationNumber int64
	var requestedIntents []c.KickoffIntent
	if e := s.IAM.Pool.QueryRow(ctx, `SELECT deployment_id,versions,normalization_generation,requested_intents,reprocess_of_import_id FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 AND project_id=$3 AND worker_job_id=$4`, input.ImportID, j.TenantID, j.ProjectID, j.ID).Scan(&dep, &versions, &generationNumber, &requestedIntents, &previousImport); e != nil {
		return e
	}
	principal := &iam.Principal{UserID: input.ActorID, TenantID: &j.TenantID}
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, principal, j.ProjectID, dep, "kickoff.import.create", true); e != nil {
		return s.pipelineFailure(ctx, j, input.ImportID, uuid.Nil, "AUTHORIZATION_REVOKED", false)
	}
	var file uuid.UUID
	var key, name, checksum, scan string
	var sourceBytes int64
	e := s.IAM.Pool.QueryRow(ctx, `SELECT f.source_document_id,f.object_key,f.filename,f.checksum,f.scan_state,f.size_bytes FROM kickoff.import_file i JOIN kickoff.source_document f USING(source_document_id) WHERE i.import_id=$1 AND i.state IN ('pending','processing') ORDER BY f.source_document_id LIMIT 1`, input.ImportID).Scan(&file, &key, &name, &checksum, &scan, &sourceBytes)
	if e == pgx.ErrNoRows {
		return s.finishImport(ctx, j, input.ImportID)
	}
	if e != nil {
		return e
	}
	stage := func(name string) error {
		tx, e := s.IAM.Pool.Begin(ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(ctx)
		if e = fence(ctx, tx, j); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.stage_run SET state='succeeded',finished_at=now() WHERE worker_job_id=$1 AND source_document_id=$2 AND state='running' AND stage<>$3`, j.ID, file, name); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO kickoff.stage_run(stage_run_id,import_id,source_document_id,worker_job_id,stage,state,attempt,source_bytes) VALUES($1,$2,$3,$4,$5,'running',$6,$7) ON CONFLICT(worker_job_id,source_document_id,stage,attempt) DO UPDATE SET state='running',finished_at=NULL`, uuid.New(), input.ImportID, file, j.ID, name, j.Attempts, sourceBytes); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.import_job SET state=$2,active_stage=$2,updated_at=now() WHERE import_id=$1`, input.ImportID, name); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.import_file SET state='processing' WHERE import_id=$1 AND source_document_id=$2`, input.ImportID, file); e != nil {
			return e
		}
		return tx.Commit(ctx)
	}

	maps := []c.KickoffMappingProfile{}
	if len(requestedIntents) == 1 {
		maps = append(maps, c.KickoffMappingProfile{Intent: requestedIntents[0], Fields: []c.KickoffMappingField{}})
	}
	if len(versions.MappingRevisionIds) > 0 {
		rows, e := s.IAM.Pool.Query(ctx, `SELECT `+mappingJSON+` FROM kickoff.mapping_profile p JOIN kickoff.mapping_revision m USING(profile_id) WHERE mapping_revision_id=ANY($1::uuid[]) AND p.tenant_id=$2 AND p.project_id=$3 ORDER BY array_position($1::uuid[],mapping_revision_id)`, versions.MappingRevisionIds, j.TenantID, j.ProjectID)
		if e != nil {
			return e
		}
		for rows.Next() {
			var b []byte
			if e = rows.Scan(&b); e != nil {
				rows.Close()
				return e
			}
			var v c.KickoffMappingProfile
			if e = json.Unmarshal(b, &v); e != nil {
				rows.Close()
				return e
			}
			maps = append(maps, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	}
	generation := fmt.Sprintf("%x", sha256.Sum256(marsh([]any{versions.MappingRevisionIds, generationNumber})))
	batch := []ingestion.Row{}
	var persistenceError error
	count := 0
	chunks := 0
	var resume struct {
		FileID uuid.UUID `json:"file_id"`
		Rows   int       `json:"rows_processed"`
	}
	_ = json.Unmarshal(j.Checkpoint, &resume)
	if resume.FileID != file {
		resume.Rows = 0
	}
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		e := s.storeChunk(ctx, j, input.ImportID, file, generation, batch, maps, principal, dep)
		if e != nil {
			persistenceError = e
			return e
		}
		batch = nil
		if err := checkpoint(json.RawMessage(marsh(map[string]any{"file_id": file, "rows_processed": count}))); err != nil {
			return err
		}
		chunks++
		if chunks >= 10 {
			return jobs.ErrYield
		}
		return nil
	}
	regions := []c.KickoffSourceRegion{}
	for _, profile := range maps {
		if profile.SourceRegion != nil && profile.SourceRegion.SourceDocumentId == file {
			regions = append(regions, *profile.SourceRegion)
		}
	}
	emit := func(row ingestion.Row) error {
		if len(batch) > 0 && (batch[0].Section != row.Section || !reflect.DeepEqual(batch[0].Headers, row.Headers)) {
			if e := flush(); e != nil {
				return e
			}
		}
		count++
		if count <= resume.Rows {
			return nil
		}
		batch = append(batch, row)
		if len(batch) >= 200 {
			return flush()
		}
		return nil
	}
	var replay []parsedReplay
	if previousImport != nil && scan == "scan_passed" && len(regions) == 0 && ingestion.ParserRevision(name) != "" {
		replay, e = s.replaySource(ctx, file, *previousImport, ingestion.ParserRevision(name))
		if e != nil {
			return e
		}
	}
	var parseErr error
	if len(replay) > 0 {
		if resume.Rows == 0 {
			slog.Info("kickoff_source_replay", "import_id", input.ImportID, "source_document_id", file, "previous_import_id", previousImport, "artifacts", len(replay))
		}
		if e = stage("extracting"); e != nil {
			return e
		}
		parseErr = s.emitReplayedRows(ctx, replay, resume.Rows, &count, emit)
		if parseErr != nil && !errors.Is(parseErr, jobs.ErrYield) && persistenceError == nil {
			return parseErr
		}
	} else {
		if scan != "scan_passed" {
			if e = stage("scanning"); e != nil {
				return e
			}
		}
		store, e := s.Store(ctx)
		if e != nil {
			return s.pipelineFailure(ctx, j, input.ImportID, file, "STORAGE_UNAVAILABLE", true)
		}
		body, e := store.Get(ctx, key)
		if e != nil {
			return s.pipelineFailure(ctx, j, input.ImportID, file, "SOURCE_UNAVAILABLE", true)
		}
		temp, e := os.CreateTemp("", "keel-ingest-*")
		if e != nil {
			body.Close()
			return e
		}
		defer os.Remove(temp.Name())
		defer temp.Close()
		hash := sha256.New()
		_, e = io.Copy(io.MultiWriter(temp, hash), io.LimitReader(body, 64<<20+1))
		body.Close()
		if e != nil {
			return s.pipelineFailure(ctx, j, input.ImportID, file, "SOURCE_READ_FAILED", true)
		}
		if hex.EncodeToString(hash.Sum(nil)) != checksum {
			return s.pipelineFailure(ctx, j, input.ImportID, file, "SOURCE_CHECKSUM_MISMATCH", false)
		}
		if scan != "scan_passed" {
			temp.Seek(0, 0)
			e = s.Scanner.Scan(ctx, temp)
			if e != nil {
				code := "SCANNER_UNAVAILABLE"
				retry := true
				if errors.Is(e, ingestion.ErrInfected) {
					code = "FILE_QUARANTINED"
					retry = false
				}
				return s.pipelineFailure(ctx, j, input.ImportID, file, code, retry)
			}
			tx, e := s.IAM.Pool.Begin(ctx)
			if e != nil {
				return e
			}
			defer tx.Rollback(ctx)
			if e = fence(ctx, tx, j); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `UPDATE kickoff.source_document SET scan_state='scan_passed',revision=revision+1,failure=NULL WHERE source_document_id=$1`, file); e != nil {
				return e
			}
			if e = tx.Commit(ctx); e != nil {
				return e
			}
		}
		if e = stage("extracting"); e != nil {
			return e
		}
		if len(regions) == 0 {
			count = resume.Rows
			parseErr = ingestion.ParseFrom(ctx, temp.Name(), name, resume.Rows, emit)
		} else {
			parseErr = ingestion.ParseRegions(ctx, temp.Name(), name, regions, emit)
		}
	}

	if parseErr == nil {
		parseErr = flush()
	}
	if parseErr != nil {
		if errors.Is(parseErr, jobs.ErrYield) {
			return jobs.ErrYield
		}
		if persistenceError != nil {
			return persistenceError
		}
		if errors.Is(parseErr, jobs.ErrLeaseLost) || errors.Is(parseErr, context.Canceled) || errors.Is(parseErr, context.DeadlineExceeded) {
			return parseErr
		}
		code := "PARSE_FAILED"
		if errors.Is(parseErr, ingestion.ErrUnsupported) {
			code = "UNSUPPORTED_FORMAT"
		}
		return s.pipelineFailure(ctx, j, input.ImportID, file, code, false, ingestion.ErrorSummary(parseErr))
	}
	if count == 0 {
		return s.pipelineFailure(ctx, j, input.ImportID, file, "EMPTY_DOCUMENT", false)
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE kickoff.stage_run SET state='succeeded',output_rows=$3,finished_at=now() WHERE worker_job_id=$1 AND source_document_id=$2 AND state='running'`, j.ID, file, count); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE kickoff.import_file SET state='succeeded',failure=NULL WHERE import_id=$1 AND source_document_id=$2`, input.ImportID, file); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE kickoff.source_document SET parse_state='completed',failure=NULL,revision=revision+1 WHERE source_document_id=$1`, file); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return jobs.ErrYield
}
func (s *Service) storeChunk(ctx context.Context, j jobs.Job, importID, file uuid.UUID, generation string, rows []ingestion.Row, mappings []c.KickoffMappingProfile, principal *iam.Principal, dep *uuid.UUID) error {
	section := uuid.NewSHA1(importID, []byte(file.String()+rows[0].Section))
	chunk := uuid.NewSHA1(section, []byte(fmt.Sprint(rows[0].Number)+generation))
	// Parsed source slices live in object storage; PostgreSQL holds references and candidates.
	payload := marsh(rows)
	digest := sha256.Sum256(payload)
	objectKey := "kickoff/" + j.TenantID.String() + "/" + j.ProjectID.String() + "/" + importID.String() + "/parsed/" + chunk.String() + ".json"
	store, e := s.Store(ctx)
	if e != nil {
		return e
	}
	if e = store.Put(ctx, objectKey, bytes.NewReader(payload), int64(len(payload)), "application/json", base64.StdEncoding.EncodeToString(digest[:])); e != nil {
		return e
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
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.chunk_run WHERE chunk_id=$1 AND state='succeeded')`, chunk).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return nil
	}
	fields := []c.KickoffMappingField{}
	intent := ""
	for _, m := range mappings {
		if m.SourceRegion != nil {
			actual, ok := rows[0].Metadata["source_region"]
			if !ok || string(marsh(actual)) != string(marsh(m.SourceRegion)) {
				continue
			}
		}
		match := true
		for _, f := range m.Fields {
			found := false
			for _, header := range rows[0].Headers {
				if f.SourceColumn == header {
					found = true
				}
			}
			if !found {
				match = false
			}
		}
		if match {
			fields = append(fields, m.Fields...)
			intent = string(m.Intent)
		}
	}
	first := normalize(rows[0], uuid.NewSHA1(chunk, []byte(fmt.Sprint(rows[0].Number))), fields, intent)
	metadata := map[string]any{}
	for key, value := range rows[0].Metadata {
		metadata[key] = value
	}
	metadata["mapping_applied"] = len(fields) > 0
	metadata["engineering_structure"] = map[string]any{chunk.String(): indexEngineeringRows(rows)}
	_, e = tx.Exec(ctx, `INSERT INTO kickoff.section(section_id,import_id,source_document_id,name,intent,headers,metadata,row_count) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(section_id) DO UPDATE SET headers=EXCLUDED.headers,intent=EXCLUDED.intent,metadata=EXCLUDED.metadata || jsonb_build_object('engineering_structure', COALESCE(kickoff.section.metadata->'engineering_structure','{}'::jsonb) || (EXCLUDED.metadata->'engineering_structure')),row_count=kickoff.section.row_count+EXCLUDED.row_count`, section, importID, file, rows[0].Section, first.Intent, marsh(rows[0].Headers), marsh(metadata), len(rows))
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count,finished_at) VALUES($1,$2,$3,$4,'normalize','succeeded',$5,$6,$7,now())`, chunk, importID, file, section, generation, rows[0].Number, len(rows)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO kickoff.parsed_artifact(chunk_id,object_key,sha256,byte_size,parser_revision) VALUES($1,$2,$3,$4,$5)`, chunk, objectKey, fmt.Sprintf("%x", digest), len(payload), fmt.Sprint(rows[0].Metadata["parser_revision"])); e != nil {
		return e
	}
	candidateRows := [][]any{}
	evidenceRows := [][]any{}
	for _, row := range rows {
		id := uuid.NewSHA1(chunk, []byte(fmt.Sprint(row.Number)))
		v := normalize(row, id, fields, intent)
		candidateRows = append(candidateRows, []any{id, importID, file, chunk, v.State, marsh(v.Content), v.Issue})
		// A source row can describe both a device and its planned placement/port.
		// Preserve one evidence set; give each typed assertion a stable candidate ID.
		if entity, _ := v.Content["entity_type"].(string); entity == "rack_placement" || entity == "port" || entity == "interface" {
			attrs, _ := v.Content["attributes"].(map[string]any)
			if textField(attrs, "display_name") != "" && textField(attrs, "asset_type") != "" {
				var device map[string]any
				_ = json.Unmarshal(marsh(v.Content), &device)
				deviceID := uuid.NewSHA1(id, []byte("device"))
				device["candidate_id"] = deviceID
				device["entity_type"] = "device"
				values := map[string]any{}
				for _, key := range []string{"display_name", "asset_type", "manufacturer", "model_name", "serial_number", "asset_id"} {
					if val, ok := attrs[key]; ok {
						values[key] = val
					}
				}
				device["attributes"] = values
				candidateRows = append(candidateRows, []any{deviceID, importID, file, chunk, v.State, marsh(device), v.Issue})
			}
		}
		for _, ev := range v.Evidence {
			evidenceRows = append(evidenceRows, []any{ev.ID, importID, file, marsh(ev.Locator), marsh(ev.Raw), marsh(ev.Normalized), "kickoff-normalize-v1"})
		}
	}
	if _, e = tx.CopyFrom(ctx, pgx.Identifier{"kickoff", "evidence"}, []string{"evidence_id", "import_id", "source_document_id", "locator", "raw_value", "normalized_value", "normalization_rule_revision"}, pgx.CopyFromRows(evidenceRows)); e != nil {
		return e
	}
	if _, e = tx.CopyFrom(ctx, pgx.Identifier{"kickoff", "candidate"}, []string{"candidate_id", "import_id", "source_document_id", "chunk_id", "review_state", "content", "issue_type"}, pgx.CopyFromRows(candidateRows)); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Service) pipelineFailure(ctx context.Context, j jobs.Job, id, file uuid.UUID, code string, retry bool, messages ...string) error {
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	message := code
	if len(messages) > 0 {
		message = messages[0]
	}
	detail := marsh(map[string]any{"code": code, "message": message, "retryable": retry, "stage": "ingestion", "chunk_id": nil, "evidence_refs": []any{}, "request_id": j.ID})
	if _, e = tx.Exec(ctx, `UPDATE kickoff.stage_run SET state='failed',failure=$3,finished_at=now() WHERE worker_job_id=$1 AND source_document_id=$2 AND state='running'`, j.ID, file, detail); e != nil {
		return e
	}
	if file == uuid.Nil {
		if _, e = tx.Exec(ctx, `UPDATE kickoff.import_job SET state='failed',failure=$2,active_stage=NULL,revision=revision+1 WHERE import_id=$1`, id, detail); e != nil {
			return e
		}
	} else {
		if _, e = tx.Exec(ctx, `UPDATE kickoff.import_file SET state='failed',failure=$3 WHERE import_id=$1 AND source_document_id=$2`, id, file, detail); e != nil {
			return e
		}
		scan := "quarantined"
		parse := "failed"
		if code == "UNSUPPORTED_FORMAT" {
			parse = "unsupported"
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.source_document SET scan_state=CASE WHEN scan_state='scan_passed' THEN scan_state ELSE $2 END,parse_state=$3,failure=$4,revision=revision+1 WHERE source_document_id=$1`, file, scan, parse, detail); e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	if file == uuid.Nil {
		return nil
	}
	return jobs.ErrYield
}
func (s *Service) finishImport(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	if e := s.enrichImport(ctx, j, id); e != nil {
		return e
	}
	if e := s.applyEngineeringPlans(ctx, j, id); e != nil {
		return e
	}
	if e := s.mergeWorkbookEvidence(ctx, j, id); e != nil {
		return e
	}
	if e := s.indexSourceConnections(ctx, j, id); e != nil {
		return e
	}
	if e := s.inferEngineeringRoles(ctx, j, id); e != nil {
		return e
	}
	if e := s.applyEngineeringRoleCategories(ctx, j, id); e != nil {
		return e
	}
	if e := s.prepareCommitGroups(ctx, j, id); e != nil {
		return e
	}
	var needsResolve bool
	if e := s.IAM.Pool.QueryRow(ctx, `SELECT resolved_generation<>normalization_generation FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&needsResolve); e != nil {
		return e
	}
	if needsResolve {
		if e := s.resolveImport(ctx, j, id, false); e != nil {
			return e
		}
		tx, e := s.IAM.Pool.Begin(ctx)
		if e != nil {
			return e
		}
		if e = fence(ctx, tx, j); e == nil {
			_, e = tx.Exec(ctx, `UPDATE kickoff.import_job SET resolved_generation=normalization_generation WHERE import_id=$1`, id)
		}
		if e != nil {
			tx.Rollback(ctx)
			return e
		}
		if e = tx.Commit(ctx); e != nil {
			return e
		}
	}
	if e := s.summarizeEngineering(ctx, j, id); e != nil {
		return e
	}
	if e := s.explainAmbiguities(ctx, j, id); e != nil {
		return e
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	var failed, total int
	if e = tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE state='failed'),count(*) FROM kickoff.import_file WHERE import_id=$1`, id).Scan(&failed, &total); e != nil {
		return e
	}
	state := "awaiting_review"
	var detail any
	if failed == total {
		state = "failed"
	}
	if failed > 0 {
		detail = marsh(map[string]any{"code": "FILES_REQUIRE_ATTENTION", "message": "One or more files require attention", "retryable": true, "stage": "ingestion", "chunk_id": nil, "evidence_refs": []any{}, "request_id": j.ID})
	}
	_, e = tx.Exec(ctx, `UPDATE kickoff.import_job SET state=$2,active_stage=NULL,failure=$3,revision=revision+1,updated_at=$4 WHERE import_id=$1`, id, state, detail, time.Now().UTC())
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
