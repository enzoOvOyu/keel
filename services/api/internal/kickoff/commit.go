package kickoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	c "keel/services/api/internal/kickoffclient"
)

const commitCandidatePrioritySQL = `CASE c.content->>'entity_type' WHEN 'device' THEN 0 WHEN 'port' THEN 1 WHEN 'interface' THEN CASE WHEN c.planning_generation_id IS NULL THEN 6 ELSE 2 END WHEN 'asset_assembly' THEN 3 WHEN 'rack_placement' THEN 4 ELSE 5 END`

func (s *Service) commitImport(w http.ResponseWriter, r *http.Request) error {
	var in c.KickoffCommit
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	return s.commitWithInput(w, r, in)
}
func (s *Service) commitWithInput(w http.ResponseWriter, r *http.Request, in c.KickoffCommit) error {
	id, project, dep, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.review.approve")
	if e != nil {
		return e
	}
	if in.ExpectedRevision < 1 || in.ReviewRevision < 1 || len(in.ChunkIds) == 0 || len(in.ChunkIds) > 200 {
		return iam.Invalid
	}
	seen := map[uuid.UUID]bool{}
	for _, chunk := range in.ChunkIds {
		if chunk == uuid.Nil || seen[chunk] {
			return iam.Invalid
		}
		seen[chunk] = true
	}
	if s.CMDB == nil {
		return iam.Unavailable
	}
	_, response, e := s.writeResponse(r, "commit", map[string]any{"id": id, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if _, _, e := s.lockReview(r, tx, id); e != nil {
			return id, nil, e
		}
		if e := s.reviewIdle(r, tx, id); e != nil {
			return id, nil, e
		}
		return s.queueCommit(r, tx, id, project, dep, in)
	})
	if e != nil {
		return e
	}
	// Replays report current progress, never replay an obsolete completion state.
	iam.JSON(w, 202, json.RawMessage(response))
	return nil
}
func (s *Service) queueCommit(r *http.Request, tx pgx.Tx, id, project uuid.UUID, dep *uuid.UUID, in c.KickoffCommit) (uuid.UUID, json.RawMessage, error) {

	if _, _, e := s.lockReview(r, tx, id); e != nil {
		return id, nil, e
	}
	if e := s.scope(r, tx, project, dep, "cmdb.assets.update"); e != nil {
		return id, nil, e
	}
	var rev, review int64
	var base *uuid.UUID
	if e := tx.QueryRow(r.Context(), `SELECT revision,review_revision,(versions->>'base_cmdb_revision_id')::uuid FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&rev, &review, &base); e != nil {
		return id, nil, e
	}
	if rev != in.ExpectedRevision || review != in.ReviewRevision || !sameUUID(base, in.BaseCmdbRevisionId) {
		return id, nil, iam.Conflict
	}
	rows, err := tx.Query(r.Context(), `WITH priorities AS (
 SELECT c.chunk_id,min(`+commitCandidatePrioritySQL+`) AS priority
 FROM kickoff.candidate c WHERE c.import_id=$2 AND c.chunk_id=ANY($1::uuid[])
 AND c.review_state='accepted' AND c.committed_at IS NULL GROUP BY c.chunk_id
)
SELECT k.chunk_id FROM kickoff.chunk_run k JOIN priorities p USING(chunk_id)
WHERE k.import_id=$2 AND k.commit_state IN('pending','failed')
ORDER BY p.priority,k.row_start,k.chunk_id FOR UPDATE OF k`, in.ChunkIds, id)
	if err != nil {
		return id, nil, err
	}
	orderedChunks, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return id, nil, err
	}
	requested := make(map[uuid.UUID]struct{}, len(in.ChunkIds))
	for _, chunk := range in.ChunkIds {
		requested[chunk] = struct{}{}
	}
	if len(orderedChunks) != len(requested) {
		return id, nil, failure("CHUNK_REVIEW_REQUIRED")
	}
	if base == nil {
		adapter, ok := s.CMDB.(ports.CMDBImportBaseline)
		if !ok {
			return id, nil, iam.Unavailable
		}
		captured, err := adapter.CaptureImportBaseline(r.Context(), tx, *iam.Current(r), project, dep)
		if err != nil {
			return id, nil, err
		}
		base = &captured
		if _, err = tx.Exec(r.Context(), `UPDATE kickoff.import_job SET versions=jsonb_set(versions,'{base_cmdb_revision_id}',to_jsonb($2::uuid)) WHERE import_id=$1`, id, captured); err != nil {
			return id, nil, err
		}
	}
	job := uuid.New()
	payload := marsh(map[string]any{"import_id": id, "actor_id": iam.Current(r).UserID, "operation": "commit", "review_revision": review, "base_cmdb_revision_id": base, "ordered_chunks": orderedChunks})
	if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,tenant_id,project_id,kind,idempotency_key,payload) VALUES($1,$2,$3,'import',$4,$5)`, job, iam.Current(r).TenantID, project, "commit:"+id.String()+":"+fmt.Sprint(review)+":"+r.Header.Get("Idempotency-Key"), payload); e != nil {
		return id, nil, e
	}
	if _, e := tx.Exec(r.Context(), `UPDATE kickoff.chunk_run SET commit_state='queued',commit_failure=NULL WHERE chunk_id=ANY($1::uuid[])`, in.ChunkIds); e != nil {
		return id, nil, e
	}
	if _, e := tx.Exec(r.Context(), `UPDATE kickoff.import_job SET state='committing',active_stage='commit',worker_job_id=$2,failure=NULL,revision=revision+1,updated_at=now() WHERE import_id=$1`, id, job); e != nil {
		return id, nil, e
	}
	var raw json.RawMessage
	e := tx.QueryRow(r.Context(), `SELECT `+jobJSON+` FROM kickoff.import_job j WHERE import_id=$1`, id).Scan(&raw)
	return id, raw, e
}
func sameUUID(a, b *uuid.UUID) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

type commitPayload struct {
	ImportID       uuid.UUID   `json:"import_id"`
	ActorID        uuid.UUID   `json:"actor_id"`
	ReviewRevision int64       `json:"review_revision"`
	Base           *uuid.UUID  `json:"base_cmdb_revision_id"`
	OrderedChunks  []uuid.UUID `json:"ordered_chunks"`
}

func (s *Service) handleCommit(ctx context.Context, j jobs.Job) error {
	started := time.Now()
	var input commitPayload
	if e := json.Unmarshal(j.Payload, &input); e != nil {
		return e
	}
	var chunk uuid.UUID
	var e error
	if len(input.OrderedChunks) > 0 {
		e = s.IAM.Pool.QueryRow(ctx, `SELECT k.chunk_id
 FROM unnest($2::uuid[]) WITH ORDINALITY q(chunk_id,position) JOIN kickoff.chunk_run k USING(chunk_id)
 WHERE k.import_id=$1 AND k.commit_state='queued' ORDER BY q.position LIMIT 1`, input.ImportID, input.OrderedChunks).Scan(&chunk)
	} else {
		// 已排队的旧任务继续按同一领域顺序执行。
		e = s.IAM.Pool.QueryRow(ctx, `SELECT k.chunk_id FROM kickoff.chunk_run k
 LEFT JOIN kickoff.candidate c ON c.chunk_id=k.chunk_id AND c.import_id=$1
 AND c.review_state='accepted' AND c.committed_at IS NULL
 WHERE k.import_id=$1 AND k.commit_state='queued'
 GROUP BY k.chunk_id,k.row_start
 ORDER BY min(`+commitCandidatePrioritySQL+`) FILTER (WHERE c.candidate_id IS NOT NULL),k.row_start,k.chunk_id LIMIT 1`, input.ImportID).Scan(&chunk)
	}
	if e == pgx.ErrNoRows {
		e = s.finishCommit(ctx, j, input.ImportID)
		if e == nil {
			slog.Info("kickoff_commit_finalize", "import_id", input.ImportID, "queue_ms", j.QueueWaitMS, "elapsed_ms", time.Since(started).Milliseconds())
		}
		return e
	}
	if e != nil {
		return e
	}
	e = s.commitChunk(ctx, j, input, chunk)
	if e == nil {
		slog.Info("kickoff_commit_chunk", "import_id", input.ImportID, "chunk_id", chunk, "queue_ms", j.QueueWaitMS, "elapsed_ms", time.Since(started).Milliseconds())
	}
	if e != nil {
		if errors.Is(e, jobs.ErrLeaseLost) || errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
			return e
		}
		code, message := "COMMIT_FAILED", "The dependency set was rolled back; review the failure before retrying"
		var f *iam.Failure
		if errors.As(e, &f) {
			code = f.Code
			message = f.Message
		}
		tx, err := s.IAM.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if err = fence(ctx, tx, j); err != nil {
			return err
		}
		detail := marsh(map[string]any{"code": code, "message": message, "retryable": true, "stage": "commit", "chunk_id": chunk, "evidence_refs": []uuid.UUID{}, "request_id": j.ID})
		if _, err = tx.Exec(ctx, `UPDATE kickoff.chunk_run SET commit_state='failed',commit_failure=$2 WHERE chunk_id=$1 AND change_set_id IS NULL`, chunk, detail); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
	}
	return jobs.ErrYield
}
func (s *Service) commitChunk(ctx context.Context, j jobs.Job, input commitPayload, chunk uuid.UUID) error {
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	var dep *uuid.UUID
	var review int64
	if e = tx.QueryRow(ctx, `SELECT deployment_id,review_revision FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 AND project_id=$3 AND worker_job_id=$4 AND state='committing' FOR UPDATE`, input.ImportID, j.TenantID, j.ProjectID, j.ID).Scan(&dep, &review); e != nil {
		return e
	}
	if review != input.ReviewRevision {
		return failure("REVIEW_REVISION_CHANGED")
	}
	p := iam.Principal{UserID: input.ActorID, TenantID: &j.TenantID}
	if e = s.Projects.CheckEngineeringScope(ctx, tx, &p, j.ProjectID, dep, "kickoff.review.approve", true); e != nil {
		return e
	}
	var state string
	if e = tx.QueryRow(ctx, `SELECT commit_state FROM kickoff.chunk_run WHERE chunk_id=$1 AND import_id=$2 FOR UPDATE`, chunk, input.ImportID).Scan(&state); e != nil {
		return e
	}
	if state == "succeeded" {
		return nil
	}
	if state != "queued" {
		return failure("CHUNK_NOT_QUEUED")
	}
	rows, e := tx.Query(ctx, `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE chunk_id=$1 AND review_state='accepted' AND committed_at IS NULL ORDER BY candidate_id FOR UPDATE`, chunk)
	if e != nil {
		return e
	}
	vs := []reviewCandidate{}
	for rows.Next() {
		v, e := scanReview(rows)
		if e != nil {
			rows.Close()
			return e
		}
		vs = append(vs, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(vs) == 0 {
		return failure("CHUNK_REVIEW_REQUIRED")
	}
	vs, e = boundGeneratedConnectionWrites(ctx, tx, j, input, chunk, vs)
	if e != nil {
		return e
	}
	// Resolve frozen connection intents in one batch. Missing external objects
	// form their own execution group, never roll back unrelated valid connections.
	pending := []reviewCandidate{}
	positions := []int{}
	for i, v := range vs {
		if v.Plan != nil && (v.Plan.Issue == "ASSEMBLY_IDENTITIES_REQUIRED" || v.Plan.Issue == "CONNECTION_ENDPOINTS_REQUIRED" || v.Plan.Issue == "PLACEMENT_IDENTITIES_REQUIRED" || (textField(v.Content, "entity_type") == "interface" && (v.Plan.Issue == "ENDPOINT_OWNER_REQUIRED" || v.Plan.Issue == "INTERFACE_PORT_DEPENDENCY")) || (v.Generation != nil && (v.Plan.Issue == "ENDPOINT_OWNER_REQUIRED" || v.Plan.Issue == "ENDPOINT_SPECIFICATION_CONFLICT"))) {
			pending = append(pending, v)
			positions = append(positions, i)
		}
	}
	if len(pending) > 0 {
		if e = s.resolveCandidates(ctx, p, j.ProjectID, dep, pending); e != nil {
			return e
		}
		for i, pos := range positions {
			vs[pos].Plan = pending[i].Plan
		}
	}
	if e = s.refreshCommitRelationPlans(ctx, tx, p, j.ProjectID, dep, input.ImportID, vs); e != nil {
		return e
	}
	if e = s.materializeSourceConnections(ctx, tx, p, j.ProjectID, dep, vs); e != nil {
		return e
	}
	unresolved := []uuid.UUID{}
	usable := []reviewCandidate{}
	examples := []string{}
	for _, v := range vs {
		if v.Plan != nil && v.Plan.Issue != "" {
			unresolved = append(unresolved, v.ID)
			if len(examples) < 3 {
				examples = append(examples, planningDependencyLabel(v))
			}
		} else {
			usable = append(usable, v)
		}
	}
	if len(unresolved) > 0 {
		if e = splitCommitFailures(ctx, tx, j, chunk, unresolved, len(usable), "CONNECTION_DEPENDENCY_UNRESOLVED", "以下对象的设备或端口尚未关联："+strings.Join(examples, "；")); e != nil {
			return e
		}
		if len(usable) == 0 {
			return tx.Commit(ctx)
		}
		vs = usable
	}
	result := []map[string]any{}
	committedCandidates, committedObjects := make([]uuid.UUID, 0, len(vs)), make([]uuid.UUID, 0, len(vs))
	var identityConflicts []uuid.UUID
	baseline, advanced := map[string]int64{}, map[string]int64{}
	advance := func(id string, expected int64) (int64, error) {
		if old, ok := baseline[id]; ok && old != expected {
			return 0, failure("DEPENDENCY_BASELINE_CONFLICT")
		}
		baseline[id] = expected
		if current, ok := advanced[id]; ok {
			return current, nil
		}
		return expected, nil
	}
	evidenceByCandidate, e := loadCommitEvidence(ctx, tx, j, input.ImportID, chunk, vs)
	if e != nil {
		return e
	}
	replacementCreates := map[uuid.UUID]ports.ImportRelationPlan{}
	if adapter, ok := s.CMDB.(ports.CMDBImportRelations); ok {
		for _, v := range vs {
			if v.Plan == nil {
				continue
			}
			closePlan, createPlan, replace := placementReplacementPhases(*v.Plan)
			if !replace {
				continue
			}
			closePlan.Revisions = map[string]int64{}
			for id, revision := range v.Plan.Revisions {
				current, err := advance(id, revision)
				if err != nil {
					return err
				}
				closePlan.Revisions[id] = current
			}
			applied, err := adapter.ApplyImportRelation(ctx, tx, p, evidenceByCandidate[v.ID], j.ProjectID, dep, closePlan)
			if err != nil {
				return err
			}
			for id, revision := range applied.Revisions {
				advanced[id] = revision
			}
			replacementCreates[v.ID] = createPlan
		}
	}
	for _, v := range vs {
		evidence := evidenceByCandidate[v.ID]
		details := reviewedImportDetails(v)
		change := ports.ImportChange{Identity: v.Identity, ProjectID: j.ProjectID, DeploymentID: dep, TargetID: v.Target, Assign: true, ModelRevisionID: modelBindingChange(v)}
		change.ReuseUnchangedPlanningAsset = v.Generation != nil && v.Kind == "no_change" && change.Identity == nil && change.ModelRevisionID == nil
		if v.TargetRevision != nil && v.Target != nil {
			change.ExpectedRevision, e = advance(v.Target.String(), *v.TargetRevision)
			if e != nil {
				return e
			}
		}

		var applied ports.ImportResult
		if v.Plan != nil {
			adapter, ok := s.CMDB.(ports.CMDBImportRelations)
			if !ok {
				return iam.Unavailable
			}
			plan := *v.Plan
			plan.Revisions = map[string]int64{}
			for id, revision := range v.Plan.Revisions {
				current, err := advance(id, revision)
				if err != nil {
					return err
				}
				plan.Revisions[id] = current
			}
			if createPlan, replacing := replacementCreates[v.ID]; replacing {
				createPlan.Revisions = plan.Revisions
				plan = createPlan
			}
			if details.GeneratedPlanning && plan.Connection != nil && plan.NoChangeCIID == nil &&
				details.Engineering["network.planning_source"] == "interactive" {
				plan.NewConnectionPlanning = details.Engineering
				if details.Engineering["expected.cable_assembly.key"] == "" {
					plan.NewPlanningCableName = details.Engineering["cable.model"]
					if plan.NewPlanningCableName == "" {
						plan.NewPlanningCableName = "Cable"
					}
				}
			}
			applied, e = adapter.ApplyImportRelation(ctx, tx, p, evidence, j.ProjectID, dep, plan)
		} else {
			if v.Kind == "create" {
				a := attributes(v)
				change.Asset = &cm.CmdbAssetCreate{DisplayName: textField(a, "display_name"), AssetType: textField(a, "asset_type"), FactState: "planned", PlannedAssetKey: &v.PlanningKey}
				change.PlanningSpare = details.GeneratedPlanning && details.Engineering["planning.inventory_role"] == "spare"
				if subtype := textField(a, "device_subtype"); subtype != "" {
					change.Asset.DeviceSubtype = &subtype
				}
			} else if v.Kind != "bind" && v.Kind != "enrich" && v.Kind != "update" && v.Kind != "no_change" {
				return failure("DOMAIN_RESOLUTION_REQUIRED")
			}
			if v.Kind == "update" {
				for _, diff := range v.Diff {
					if diff["field_path"] == "display_name" && diff["old_value"] != diff["proposed_value"] {
						name := textField(attributes(v), "display_name")
						change.Patch = &cm.CmdbAssetPatch{DisplayName: &name}
					}
				}
			}
			applied, e = s.applyCommitAsset(ctx, tx, p, evidence, change)
			var conflict *iam.Failure
			if change.Identity != nil && errors.As(e, &conflict) && conflict.Code == "SERIAL_IDENTITY_CONFLICT" {
				identityConflicts = append(identityConflicts, v.ID)
				continue
			}
		}

		if e != nil {
			return e
		}
		if writer, ok := s.CMDB.(ports.CMDBImportDetails); ok && (v.Plan == nil || v.Plan.Action != "remove") {
			applied, e = writer.ApplyImportDetails(ctx, tx, p, evidence, j.ProjectID, dep, applied, details)
			if e != nil {
				return e
			}
		}
		entry := map[string]any{"candidate_id": v.ID, "decision_id": v.Decision, "ci_id": applied.CIID, "revision": applied.Revision, "change_kind": v.Kind}
		dependencyRevisions := map[string]int64{}
		for id, revision := range applied.Revisions {
			before, known := advanced[id]
			if !known {
				before, known = baseline[id]
			}
			if !known || revision > before {
				dependencyRevisions[id] = revision
			}
			advanced[id] = revision
		}
		if len(dependencyRevisions) > 0 {
			entry["dependency_revisions"] = dependencyRevisions
		}
		if v.Plan != nil && v.Plan.Action != "" {
			entry["relation_action"] = v.Plan.Action
		}
		if applied.SkippedModelRevisionID != nil {
			entry["unavailable_model_revision_id"] = applied.SkippedModelRevisionID
			entry["model_binding_status"] = "unavailable_source_preserved"
		}
		result = append(result, entry)
		committedCandidates = append(committedCandidates, v.ID)
		committedObjects = append(committedObjects, applied.CIID)
	}
	// Record the cutoff after the CMDB writes and update the whole chunk together.
	if len(committedCandidates) > 0 {
		if _, e = tx.Exec(ctx, `UPDATE kickoff.candidate c
			SET committed_at=clock_timestamp(),result_ci_id=p.ci_id,materialization_version=1,revision=c.revision+1
			FROM unnest($1::uuid[],$2::uuid[]) AS p(candidate_id,ci_id)
			WHERE c.candidate_id=p.candidate_id`, committedCandidates, committedObjects); e != nil {
			return e
		}
	}
	if len(identityConflicts) > 0 {
		if e = splitCommitFailures(ctx, tx, j, chunk, identityConflicts, len(result), "SERIAL_IDENTITY_CONFLICT", "部分设备序列号与已登记身份冲突，请核对这些设备。"); e != nil {
			return e
		}
		if len(result) == 0 {
			return tx.Commit(ctx)
		}
	}
	set := uuid.New()
	if _, e = tx.Exec(ctx, `INSERT INTO kickoff.change_set(change_set_id,import_id,chunk_id,actor_id,review_revision,base_cmdb_revision_id,results) VALUES($1,$2,$3,$4,$5,$6,$7)`, set, input.ImportID, chunk, p.UserID, review, input.Base, marsh(result)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE kickoff.chunk_run SET commit_state='succeeded',change_set_id=$2,commit_failure=NULL,checkpoint_revision=checkpoint_revision+1 WHERE chunk_id=$1`, chunk, set); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE kickoff.job SET checkpoint=$3 WHERE job_id=$1 AND lease_token=$2`, j.ID, j.Token, marsh(map[string]any{"chunk_id": chunk, "change_set_id": set})); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func (s *Service) applyCommitAsset(ctx context.Context, tx pgx.Tx, p iam.Principal, evidence ports.ImportEvidence, change ports.ImportChange) (ports.ImportResult, error) {
	if change.Identity == nil {
		return s.CMDB.ApplyImport(ctx, tx, p, evidence, change)
	}
	// CMDB 在生成 CI 后核对序列号。用保存点撤销有冲突的这一台设备。
	assetTx, err := tx.Begin(ctx)
	if err != nil {
		return ports.ImportResult{}, err
	}
	result, err := s.CMDB.ApplyImport(ctx, assetTx, p, evidence, change)
	if err != nil {
		if rollbackErr := assetTx.Rollback(ctx); rollbackErr != nil {
			return ports.ImportResult{}, rollbackErr
		}
		return ports.ImportResult{}, err
	}
	return result, assetTx.Commit(ctx)
}

func splitCommitFailures(ctx context.Context, tx pgx.Tx, j jobs.Job, chunk uuid.UUID, failed []uuid.UUID, written int, code, message string) error {
	detail := map[string]any{"code": code, "message": message, "retryable": true, "stage": "commit", "chunk_id": chunk, "evidence_refs": []uuid.UUID{}, "request_id": j.ID}
	if written == 0 {
		_, err := tx.Exec(ctx, `UPDATE kickoff.chunk_run SET commit_state='failed',commit_failure=$2 WHERE chunk_id=$1`, chunk, marsh(detail))
		return err
	}
	blocked := uuid.New()
	detail["chunk_id"] = blocked
	if _, err := tx.Exec(ctx, `INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count,commit_state,commit_failure)
 SELECT $2,import_id,source_document_id,section_id,stage,'succeeded',normalization_revision||':failed:'||$2::uuid::text,row_start,$3,'failed',$4
 FROM kickoff.chunk_run WHERE chunk_id=$1`, chunk, blocked, len(failed), marsh(detail)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE kickoff.candidate SET chunk_id=$2 WHERE candidate_id=ANY($1::uuid[])`, failed, blocked); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE kickoff.chunk_run SET row_count=$2 WHERE chunk_id=$1`, chunk, written)
	return err
}

// Fetch each referenced row once per chunk while preserving the per-candidate
// source and evidence requirements at the existing transaction boundary.
func loadCommitEvidence(ctx context.Context, tx pgx.Tx, j jobs.Job, importID, chunk uuid.UUID, vs []reviewCandidate) (map[uuid.UUID]ports.ImportEvidence, error) {
	evidenceByCandidate := make(map[uuid.UUID]ports.ImportEvidence, len(vs))
	refs, sources := []uuid.UUID{}, []uuid.UUID{}
	seenRefs, seenSources := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, v := range vs {
		if v.Decision == nil {
			return nil, failure("DECISION_REQUIRED")
		}
		ids := candidateEvidence(v)
		if len(ids) == 0 {
			return nil, failure("EVIDENCE_SCOPE_MISMATCH")
		}
		for _, id := range ids {
			if !seenRefs[id] {
				refs = append(refs, id)
				seenRefs[id] = true
			}
		}
		if !seenSources[v.SourceID] {
			sources = append(sources, v.SourceID)
			seenSources[v.SourceID] = true
		}
		evidenceByCandidate[v.ID] = ports.ImportEvidence{
			ImportID: importID, ChunkID: chunk, DecisionID: *v.Decision,
			EvidenceIDs: ids, IdempotencyKey: chunk.String() + ":" + v.ID.String(),
		}
	}

	rows, err := tx.Query(ctx, `SELECT e.evidence_id FROM kickoff.evidence e
 JOIN kickoff.source_document d USING(source_document_id)
 WHERE e.import_id=$1 AND e.evidence_id=ANY($2::uuid[]) AND d.tenant_id=$3 AND d.project_id=$4
 AND ((d.source_kind='file' AND d.scan_state='scan_passed')
 OR (d.source_kind='planning_snapshot' AND d.scan_state='not_applicable' AND EXISTS(
   SELECT 1 FROM kickoff.import_job i JOIN kickoff.project_mode m USING(project_id)
   WHERE i.import_id=e.import_id AND i.origin_mode='interactive_engineering' AND m.mode='interactive_engineering')))`,
		importID, refs, j.TenantID, j.ProjectID)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	// refs are unique and the query is restricted to that set, so equal counts
	// establish that every candidate's individual evidence references are valid.
	if len(found) != len(refs) {
		return nil, failure("EVIDENCE_SCOPE_MISMATCH")
	}
	rows, err = tx.Query(ctx, `SELECT d.source_document_id,d.revision,d.checksum FROM kickoff.source_document d
 WHERE d.source_document_id=ANY($1::uuid[]) AND d.tenant_id=$2 AND d.project_id=$3
 AND ((d.source_kind='file' AND d.scan_state='scan_passed')
 OR (d.source_kind='planning_snapshot' AND d.scan_state='not_applicable' AND EXISTS(
   SELECT 1 FROM kickoff.chunk_run k JOIN kickoff.import_job i USING(import_id) JOIN kickoff.project_mode m USING(project_id)
   WHERE k.source_document_id=d.source_document_id AND i.origin_mode='interactive_engineering' AND m.mode='interactive_engineering')))`,
		sources, j.TenantID, j.ProjectID)
	if err != nil {
		return nil, err
	}
	revisions := make(map[uuid.UUID]uuid.UUID, len(sources))
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var revision int64
		var checksum string
		if err := rows.Scan(&id, &revision, &checksum); err != nil {
			return nil, err
		}
		revisions[id] = uuid.NewSHA1(id, []byte(fmt.Sprint(revision)+":"+checksum))
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(revisions) != len(sources) {
		return nil, pgx.ErrNoRows
	}
	for _, v := range vs {
		evidence := evidenceByCandidate[v.ID]
		evidence.SourceRevisionID = revisions[v.SourceID]
		evidenceByCandidate[v.ID] = evidence
	}
	return evidenceByCandidate, nil
}

// Import closure is independent of scenario calculation. A terminal review
// may close a partial import, but it cannot stand in for a successful write.
func (s *Service) settleImport(ctx context.Context, tx pgx.Tx, id uuid.UUID, finishingCommit bool) error {
	var state string
	var tenant, project uuid.UUID
	var dep, revision *uuid.UUID
	var committedAt *time.Time
	err := tx.QueryRow(ctx, `
WITH totals AS (
 SELECT max(c.committed_at) AS committed_at,
        count(*) FILTER (WHERE c.committed_at IS NULL AND c.review_state NOT IN ('rejected','superseded') AND (`+baseReviewLaneSQL+`)<>'reference') AS remaining
 FROM kickoff.candidate c WHERE c.import_id=$1
), result AS (
 SELECT committed_at, committed_at IS NOT NULL AND remaining=0
   AND NOT EXISTS (SELECT 1 FROM kickoff.chunk_run WHERE import_id=$1 AND commit_state='failed')
   AND NOT EXISTS (SELECT 1 FROM kickoff.import_file WHERE import_id=$1 AND state='failed') AS complete
 FROM totals
)
UPDATE kickoff.import_job j
 SET state=CASE WHEN result.complete THEN 'completed' ELSE 'partially_committed' END,
     active_stage=NULL, revision=revision+1, updated_at=now()
 FROM result WHERE j.import_id=$1
 AND ($2 AND j.state='committing' OR NOT $2 AND j.state='partially_committed' AND result.complete)
RETURNING j.state,j.tenant_id,j.project_id,j.deployment_id,
          (j.versions->>'committed_cmdb_revision_id')::uuid,result.committed_at`, id, finishingCommit).
		Scan(&state, &tenant, &project, &dep, &revision, &committedAt)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil || state != "completed" || revision != nil {
		return err
	}

	// A reviewer can close ignored records without CMDB write privileges.
	// Use the last successful CMDB writer for the authorized snapshot capture.
	actor := iam.Principal{TenantID: &tenant, ProjectID: &project, DeploymentID: dep}
	if err = tx.QueryRow(ctx, `SELECT actor_id FROM kickoff.change_set
WHERE import_id=$1 ORDER BY created_at DESC,change_set_id DESC LIMIT 1`, id).Scan(&actor.UserID); err != nil {
		return err
	}
	started := time.Now()
	revisionID, err := s.pinScenarioInput(ctx, tx, actor, project, dep, id, *committedAt)
	if err == nil {
		slog.Info("kickoff_commit_snapshot_capture", "import_id", id, "cmdb_revision_id", revisionID, "elapsed_ms", time.Since(started).Milliseconds())
	}
	return err
}

func (s *Service) finishCommit(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	if e := s.resolveImport(ctx, j, id, true); e != nil {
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
	if e = s.settleImport(ctx, tx, id, true); e != nil {
		return e
	}
	var task uuid.UUID
	var actor uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT task_id,actor_id FROM kickoff.review_task WHERE worker_job_id=$1 AND state='committing'`, j.ID).Scan(&task, &actor); err == nil {
		r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &iam.Principal{UserID: actor, TenantID: &j.TenantID}), http.MethodPost, "http://keel.internal/adopt", nil)
		var dep *uuid.UUID
		if e = tx.QueryRow(ctx, `SELECT deployment_id FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&dep); e != nil {
			return e
		}
		if _, e = s.queueTaskCommit(r, tx, task, id, j.ProjectID, dep); e != nil {
			return e
		}
	} else if err != pgx.ErrNoRows {
		return err
	}
	return tx.Commit(ctx)
}

// Commit groups follow typed dependencies, independently of parser chunking.
// A placement row must not prevent its source asset group from being approved.
func (s *Service) prepareCommitGroups(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	if s.CMDB == nil {
		return nil
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fence(ctx, tx, j); e != nil {
		return e
	}
	if e = reconcileRackSummaries(ctx, tx, id); e != nil {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT c.chunk_id,c.content->>'entity_type',count(*) FROM kickoff.candidate c JOIN kickoff.chunk_run k USING(chunk_id) WHERE c.import_id=$1 AND k.stage<>'commit' AND c.review_state<>'superseded' GROUP BY c.chunk_id,c.content->>'entity_type'`, id)
	if e != nil {
		return e
	}
	type group struct {
		Original uuid.UUID `json:"original"`
		Chunk    uuid.UUID `json:"chunk"`
		Kind     string    `json:"kind"`
		Count    int       `json:"count"`
	}
	groups := []group{}
	for rows.Next() {
		var g group
		if e = rows.Scan(&g.Original, &g.Kind, &g.Count); e != nil {
			rows.Close()
			return e
		}
		g.Chunk = uuid.NewSHA1(g.Original, []byte("commit:"+g.Kind))
		groups = append(groups, g)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(groups) > 0 {
		batch := marsh(groups)
		if _, e = tx.Exec(ctx, `INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count)
 SELECT g.chunk,k.import_id,k.source_document_id,k.section_id,'commit','pending','commit:'||g.original::text||':'||g.kind,k.row_start,g.count
 FROM jsonb_to_recordset($1::jsonb) g(original uuid,chunk uuid,kind text,count int) JOIN kickoff.chunk_run k ON k.chunk_id=g.original
 ON CONFLICT(chunk_id) DO NOTHING`, batch); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE kickoff.candidate c SET chunk_id=g.chunk FROM jsonb_to_recordset($1::jsonb) g(original uuid,chunk uuid,kind text)
 WHERE c.import_id=$2 AND c.chunk_id=g.original AND c.content->>'entity_type'=g.kind AND c.review_state<>'superseded'`, batch, id); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}
