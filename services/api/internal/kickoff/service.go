// Package kickoff 只编排项目资料、候选和证据；正式 CMDB 提交由后续审核步骤接入。
package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/knowledge"
	"keel/services/api/internal/kickoff/ports"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/project"
	"keel/services/api/internal/provision"
)

type Service struct {
	NetworkProfiles         func(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID) ([]c.KickoffRoceSetting, error)
	ProvisionCatalog        *provision.Catalog
	ProvisionBootDeliveries func(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	CMDB                    ports.CMDBImports
	Skill                   *skill.Runner
	SkillEnabled            bool
	Knowledge               *knowledge.Service
	IAM                     *iam.Service
	Projects                *project.Service
	Store                   func(context.Context) (storage.ObjectStore, error)
	Scanner                 ingestion.FileScanner
	Worker                  *jobs.Worker
}

func failure(code string) error { return &iam.Failure{Status: 409, Code: code, Message: code} }
func marsh(v any) []byte        { b, _ := json.Marshal(v); return b }
func (s *Service) scope(r *http.Request, db database.DBTX, p uuid.UUID, d *uuid.UUID, permission string) error {
	if p == uuid.Nil || iam.Current(r).TenantID == nil {
		return iam.Denied
	}
	iam.EngineeringAudit(r, &p, d)
	if err := s.Projects.CheckEngineeringScope(r.Context(), db, iam.Current(r), p, d, permission, r.Method != "GET"); err != nil {
		return err
	}
	if r.Method != "GET" && (permission == "kickoff.import.create" || permission == "kickoff.review.approve") {
		mode := c.KickoffProjectModeValue("source_import")
		if origin, _ := r.Context().Value(importOriginKey{}).(string); origin == "interactive_engineering" {
			mode = "interactive_engineering"
		}
		_, err := claimProjectMode(r.Context(), db, p, iam.Current(r).UserID, mode)
		return err
	}
	return nil
}
func (s *Service) resource(r *http.Request, table, col, path, permission string) (uuid.UUID, uuid.UUID, *uuid.UUID, error) {
	id, e := iam.ID(r, path)
	if e != nil {
		return id, uuid.Nil, nil, e
	}
	var p uuid.UUID
	var d *uuid.UUID
	e = s.IAM.Pool.QueryRow(r.Context(), "SELECT project_id,deployment_id FROM kickoff."+table+" WHERE "+col+"=$1 AND tenant_id=$2", id, iam.Current(r).TenantID).Scan(&p, &d)
	if e != nil {
		return id, p, d, iam.Missing
	}
	// Only shared review/read commands inherit the origin of the persisted import.
	if table == "import_job" && (r.Method == "GET" || permission == "kickoff.review.approve" || permission == "kickoff.review.read") {
		var origin string
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT origin_mode FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&origin); e != nil {
			return id, p, d, e
		}
		setImportOrigin(r, origin)
	}
	e = s.scope(r, s.IAM.Pool, p, d, permission)
	return id, p, d, e
}

const fileJSON = `jsonb_build_object('source_kind',f.source_kind,'source_document_id',f.source_document_id,'scope',jsonb_build_object('project_id',f.project_id,'deployment_id',f.deployment_id),'filename',f.filename,'mime_type',f.mime_type,'size_bytes',f.size_bytes,'checksum',f.checksum,'scan_state',f.scan_state,'parse_state',f.parse_state,'revision',f.revision,'failure',f.failure,'created_at',f.created_at)`
const failedRecognitionWorker = `(j.state IN ('scanning','extracting','normalizing') AND EXISTS(
 SELECT 1 FROM kickoff.job w WHERE w.job_id=j.worker_job_id AND w.status='failed' AND NOT (w.payload ? 'operation')))`

const jobJSONStart = `jsonb_build_object('equipment_profiles',to_jsonb(j.equipment_profiles),'import_id',j.import_id,'scope',jsonb_build_object('project_id',j.project_id,'deployment_id',j.deployment_id),'display_name',j.display_name,'mode',j.mode,
 'state',CASE WHEN ` + failedRecognitionWorker + ` THEN 'failed' ELSE j.state END,
 'revision',j.revision,'review_revision',j.review_revision,'versions',j.versions,'stage_runs',coalesce((SELECT jsonb_agg(jsonb_build_object('stage_run_id',stage_run_id,'source_document_id',source_document_id,'stage',stage,'state',state,'attempt',attempt,'output_rows',output_rows,'source_bytes',source_bytes,'started_at',started_at,'finished_at',finished_at,'failure',failure) ORDER BY started_at) FROM kickoff.stage_run WHERE import_id=j.import_id),'[]'::jsonb),
 'active_stage',j.active_stage,'failure',CASE WHEN ` + failedRecognitionWorker + ` THEN jsonb_build_object(
 'code','RECOGNITION_WORKER_EXHAUSTED','message','Recognition stopped before completion. Retry to resume from saved source rows.',
 'retryable',true,'stage',coalesce(j.active_stage,'ingestion'),'chunk_id',NULL,'evidence_refs','[]'::jsonb,'request_id',j.worker_job_id) ELSE j.failure END,
 'review_summary',`
const jobJSONEnd = `,'engineering_summary',(SELECT result FROM kickoff.engineering_checkpoint e WHERE e.import_id=j.import_id AND e.normalization_generation=j.normalization_generation AND e.step='summary' ORDER BY e.updated_at DESC LIMIT 1),'ai_state',CASE WHEN EXISTS(SELECT 1 FROM kickoff.skill_invocation a WHERE a.import_id=j.import_id AND a.normalization_generation=j.normalization_generation AND a.state='unavailable' AND NOT EXISTS(SELECT 1 FROM kickoff.skill_invocation newer WHERE newer.import_id=a.import_id AND newer.section_id=a.section_id AND newer.created_at>a.created_at)) THEN 'unavailable' WHEN EXISTS(SELECT 1 FROM kickoff.skill_invocation a WHERE a.import_id=j.import_id AND a.normalization_generation=j.normalization_generation AND a.state='awaiting_review') THEN 'partial' ELSE 'disabled' END,'created_at',j.created_at,'updated_at',j.updated_at,'counts',(` + importCountsSelect + `))`

const importCountsSelect = `SELECT jsonb_build_object(
  'total', CASE WHEN j.state IN ('uploaded','scanning','extracting','normalizing') THEN NULL ELSE count(*) FILTER (WHERE c.review_state<>'superseded') END,
  'processed', count(*) FILTER (WHERE c.review_state<>'superseded'),
  'created', count(*) FILTER (WHERE c.committed_at IS NOT NULL AND c.change_kind='create'),
  'enriched', count(*) FILTER (WHERE c.committed_at IS NOT NULL AND c.change_kind='enrich'),
  'updated', count(*) FILTER (WHERE c.committed_at IS NOT NULL AND c.change_kind='update'),
  'conflicting', count(*) FILTER (WHERE c.change_kind='conflict' AND c.review_state NOT IN ('rejected','superseded')),
  'unresolved', count(*) FILTER (WHERE c.review_state='needs_input' AND (` + baseReviewLaneSQL + `)<>'reference'),
  'failed', (SELECT count(*) FROM kickoff.import_file f WHERE f.import_id=j.import_id AND f.state='failed')
    + count(*) FILTER (WHERE c.review_state='accepted' AND EXISTS (
        SELECT 1 FROM kickoff.chunk_run k WHERE k.chunk_id=c.chunk_id AND k.commit_state='failed')),
  'skipped', count(*) FILTER (WHERE c.review_state='rejected'),
  'committed', count(*) FILTER (WHERE c.committed_at IS NOT NULL)
) FROM kickoff.candidate c WHERE c.import_id=j.import_id`

const jobJSON = jobJSONStart + reviewSummarySQL + jobJSONEnd

func (s *Service) one(w http.ResponseWriter, r *http.Request, sql string, args ...any) error {
	var out json.RawMessage
	if e := s.IAM.Pool.QueryRow(r.Context(), sql, args...).Scan(&out); e != nil {
		return e
	}
	status := 200
	if r.Method == "POST" {
		status = 201
		if strings.HasSuffix(r.URL.Path, "/start") || strings.HasSuffix(r.URL.Path, "/retry") || strings.HasSuffix(r.URL.Path, "/cancel") || strings.HasSuffix(r.URL.Path, "/mapping") {
			status = 202
		}
	}
	iam.JSON(w, status, out)
	return nil
}
func (s *Service) showJob(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	return s.one(w, r, `SELECT `+jobJSON+` FROM kickoff.import_job j WHERE import_id=$1`, id)
}
func (s *Service) Register(m *http.ServeMux) {
	routes := map[string]iam.Handler{
		"GET /kickoff/interactive/plans":                                             s.listInteractivePlans,
		"PUT /kickoff/interactive/plans/{planId}":                                    s.updateInteractivePlan,
		"POST /kickoff/interactive/resources":                                        s.uploadPlanningResources,
		"POST /kickoff/interactive/resources/reuse":                                  s.reuseProjectRacks,
		"POST /kickoff/interactive/device-demand/check":                              s.checkDeviceDemand,
		"POST /kickoff/interactive/network-preview":                                  s.previewNetworkLinks,
		"POST /kickoff/interactive/resources/layout":                                 s.previewRoomLayout,
		"POST /kickoff/interactive/resources/drawings":                               s.uploadRoomDrawing,
		"GET /kickoff/interactive/resources/drawings":                                s.listRoomDrawings,
		"GET /kickoff/interactive/resources/drawings/{drawingId}":                    s.getRoomDrawing,
		"GET /kickoff/interactive/resources/drawings/{drawingId}/pages/{page}":       s.getRoomDrawingPage,
		"POST /kickoff/interactive/resources/drawings/{drawingId}/layout":            s.applyRoomDrawing,
		"POST /kickoff/interactive/resources/map":                                    s.mapPlanningResources,
		"POST /kickoff/interactive/resources/bom":                                    s.uploadPlanningBOM,
		"GET /kickoff/interactive/resources/bom":                                     s.listPlanningBOMs,
		"GET /kickoff/interactive/resources/bom/{bomId}":                             s.getPlanningBOM,
		"GET /kickoff/interactive/plans/{planId}/generations":                        s.listGenerations,
		"POST /kickoff/interactive/plans/{planId}/generations":                       s.generatePlanning,
		"GET /kickoff/interactive/plans/{planId}/generations/{generationId}":         s.getGeneration,
		"GET /kickoff/interactive/plans/{planId}/generations/{generationId}/records": s.generationRecords,
		"POST /kickoff/interactive/plans/{planId}/generations/{generationId}/select": s.selectPlanning,
		"GET /kickoff/interactive/plans/{planId}/generations/{generationId}/export":  s.exportPlanning,
		"GET /kickoff/interactive/patterns":                                          s.patterns,
		"POST /kickoff/interactive/plans":                                            s.createInteractivePlan,
		"GET /kickoff/interactive/plans/{planId}":                                    s.getInteractivePlan,
		"POST /kickoff/interactive/plans/{planId}/proposal":                          s.proposeInteractive,
		"POST /kickoff/interactive/plans/{planId}/candidates":                        s.stageInteractive,
		"GET /kickoff/scenarios/{scenarioKey}/releases":                              s.listReleases,
		"POST /kickoff/scenarios/{scenarioKey}/releases":                             s.publishScenario,
		"GET /kickoff/releases/{releaseId}":                                          s.getRelease,
		"GET /kickoff/releases/{releaseId}/status":                                   s.releaseStatus,
		"GET /kickoff/releases/{releaseId}/consumers":                                s.releaseConsumers,

		"GET /kickoff/mode": s.projectMode,
		"PUT /kickoff/mode": s.projectMode,
		"GET /kickoff/scenarios/{scenarioKey}/preparation-tasks":  s.preparationTasks,
		"POST /kickoff/scenarios/{scenarioKey}/preparation-tasks": s.preparationTasks,
		"GET /kickoff/scenarios/{scenarioKey}":                    s.topologyScenario,
		"PATCH /kickoff/scenarios/{scenarioKey}":                  s.topologyScenario,
		"POST /kickoff/scenarios/{scenarioKey}/validate":          s.topologyScenario,
		"GET /kickoff/scenarios/{scenarioKey}/preparation":        s.topologyScenario,
		"POST /kickoff/scenario-input":                            s.prepareScenarioInput,
		"GET /kickoff/implementation-parameters":                  s.projectImplementationParameters,
		"PUT /kickoff/implementation-parameters":                  s.projectImplementationParameters,
		"POST /kickoff/scenarios/provisioning/handoff":            s.handoffProvisionPlanning,
		"POST /kickoff/scenarios/fabric/gaps":                     s.calculateFabricGaps,
		"POST /kickoff/scenarios/fabric/spares":                   s.confirmFabricSpares,
		"GET /kickoff/scenarios/{scenarioKey}/readiness":          s.topologyScenario,
		"GET /kickoff/scenarios/{scenarioKey}/readiness/results":  s.topologyScenario,
		"POST /kickoff/reviews/bulk-resolve-model":                s.resolveModelBatch,
		"GET /kickoff/imports/{importId}/review-tasks":            s.reviewTasks,
		"POST /kickoff/imports/{importId}/review-tasks":           s.createReviewTask,
		"POST /kickoff/review-tasks/{taskId}/run":                 s.runReviewTask,
		"POST /kickoff/reviews/bulk-confirm":                      s.reviewBatch,
		"POST /kickoff/reviews/bulk-reject":                       s.reviewBatch,
		"POST /kickoff/candidates/{candidateId}/resolve":          s.resolveCandidate,
		"POST /kickoff/imports/{importId}/reconcile":              s.reconcileImport,
		"POST /kickoff/imports/{importId}/commit":                 s.commitImport,
		"POST /kickoff/files":                                     s.upload, "GET /kickoff/files/{fileId}": s.getFile,
		"GET /kickoff/imports": s.listImports, "POST /kickoff/imports": s.createImport,
		"GET /kickoff/imports/{importId}": s.getImport, "POST /kickoff/imports/{importId}/start": s.command, "POST /kickoff/imports/{importId}/retry": s.command, "POST /kickoff/imports/{importId}/cancel": s.command,
		"GET /kickoff/imports/{importId}/candidate-selection": s.importCollection,
		"GET /kickoff/imports/{importId}/files":               s.importCollection, "GET /kickoff/imports/{importId}/chunks": s.importCollection, "GET /kickoff/imports/{importId}/candidates": s.importCollection, "GET /kickoff/imports/{importId}/sections": s.importCollection,
		"GET /kickoff/candidates/{candidateId}": s.candidate, "GET /kickoff/evidence/{evidenceId}": s.evidence,
		"GET /kickoff/review-queues":    s.reviewQueues,
		"GET /kickoff/mapping-profiles": s.mappings, "POST /kickoff/mapping-profiles": s.saveMapping,
		"GET /kickoff/mapping-profiles/{profileId}":                        s.getMapping,
		"GET /kickoff/mapping-profiles/{profileId}/revisions":              s.mappingHistory,
		"GET /kickoff/mapping-profiles/{profileId}/revisions/{revisionId}": s.getMapping,
		"POST /kickoff/mapping-profiles/{profileId}/revisions":             s.saveMapping,
		"POST /kickoff/imports/{importId}/mapping":                         s.applyMapping,
	}
	for path, h := range routes {
		parts := strings.SplitN(path, " ", 2)
		s.IAM.Route(m, parts[0]+" /api/v1"+parts[1], "", h)
	}
}

// Command 回执与数据同事务。授权在重放前完成；锁的作用域包含 actor，避免键冲突泄露。
func (s *Service) write(r *http.Request, operation string, input any, fn func(pgx.Tx) (uuid.UUID, error)) (uuid.UUID, error) {
	id, _, e := s.writeResponse(r, operation, input, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) { id, e := fn(tx); return id, nil, e })
	return id, e
}
func (s *Service) writeResponse(r *http.Request, operation string, input any, fn func(pgx.Tx) (uuid.UUID, json.RawMessage, error)) (uuid.UUID, json.RawMessage, error) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 200 {
		return uuid.Nil, nil, iam.Invalid
	}
	p := iam.Current(r)
	sum := sha256.Sum256(marsh(input))
	hash := hex.EncodeToString(sum[:])
	var id uuid.UUID
	var response json.RawMessage
	e := s.IAM.Transaction(r, "kickoff."+operation, "", func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.TenantID.String()+p.UserID.String()+operation+key); e != nil {
			return e
		}
		var old string
		e := tx.QueryRow(r.Context(), `SELECT resource_id,request_hash,response FROM kickoff.command_receipt WHERE tenant_id=$1 AND actor_id=$2 AND operation=$3 AND idempotency_key=$4`, p.TenantID, p.UserID, operation, key).Scan(&id, &old, &response)
		if e == nil {
			if old != hash {
				return failure("IDEMPOTENCY_CONFLICT")
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id, response, e = fn(tx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.command_receipt(tenant_id,actor_id,operation,idempotency_key,request_hash,resource_id,response) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.TenantID, p.UserID, operation, key, hash, id, response)
		return e
	})
	return id, response, e
}
func (s *Service) upload(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 65<<20)
	if e := r.ParseMultipartForm(8 << 20); e != nil {
		return iam.Invalid
	}
	defer r.MultipartForm.RemoveAll()
	p, e := uuid.Parse(r.FormValue("project_id"))
	if e != nil {
		return iam.Invalid
	}
	var dep *uuid.UUID
	if raw := r.FormValue("deployment_id"); raw != "" {
		v, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		dep = &v
	}
	if e = s.scope(r, s.IAM.Pool, p, dep, "kickoff.import.create"); e != nil {
		return e
	}
	f, h, e := r.FormFile("file")
	if e != nil {
		return iam.Invalid
	}
	defer f.Close()
	if h.Size < 1 || h.Size > 64<<20 {
		return iam.Invalid
	}
	name := filepath.Base(h.Filename)
	ext := strings.ToLower(filepath.Ext(name))
	mime := map[string]string{".csv": "text/csv", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ".pdf": "application/pdf", ".json": "application/json", ".yaml": "application/yaml", ".yml": "application/yaml"}[ext]
	if mime == "" {
		return failure("UNSUPPORTED_FORMAT")
	}
	hash := sha256.New()
	if _, e = io.Copy(hash, f); e != nil {
		return e
	}
	sum := hash.Sum(nil)
	checksum := hex.EncodeToString(sum)
	if _, e = f.Seek(0, 0); e != nil {
		return e
	}
	store, e := s.Store(r.Context())
	if e != nil {
		return failure("STORAGE_UNAVAILABLE")
	}
	stored := ""
	id, e := s.write(r, "upload", map[string]any{"project": p, "deployment": dep, "filename": name, "checksum": checksum}, func(tx pgx.Tx) (uuid.UUID, error) {
		if e := s.scope(r, tx, p, dep, "kickoff.import.create"); e != nil {
			return uuid.Nil, e
		}
		id := uuid.New()
		stored = "kickoff/" + iam.Current(r).TenantID.String() + "/" + p.String() + "/" + id.String()
		if e := store.Put(r.Context(), stored, f, h.Size, mime, base64.StdEncoding.EncodeToString(sum)); e != nil {
			return uuid.Nil, e
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,deployment_id,created_by,filename,mime_type,size_bytes,checksum,object_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, iam.Current(r).TenantID, p, dep, iam.Current(r).UserID, name, mime, h.Size, checksum, stored)
		return id, e
	})
	if e != nil {
		if stored != "" {
			_ = store.Delete(r.Context(), stored)
		}
		return e
	}
	return s.one(w, r, `SELECT `+fileJSON+` FROM kickoff.source_document f WHERE source_document_id=$1`, id)
}
func (s *Service) getFile(w http.ResponseWriter, r *http.Request) error {
	id, _, _, e := s.resource(r, "source_document", "source_document_id", "fileId", "kickoff.import.read")
	if e != nil {
		return e
	}
	return s.one(w, r, `SELECT `+fileJSON+` FROM kickoff.source_document f WHERE source_document_id=$1`, id)
}

const importDetailSelect = reviewImportCTE + `,` + recognitionOverviewCTE + `, detail AS MATERIALIZED (
  SELECT ` + jobJSONStart + `(` + reviewSummarySelect + `)` + jobJSONEnd + ` AS dto
  FROM kickoff.import_job j WHERE j.import_id=$1
) SELECT dto, CASE WHEN jsonb_typeof(dto->'engineering_summary')='object'
  OR (dto->'review_summary'<>'{}' AND dto->>'state' NOT IN ('uploaded','scanning','extracting','normalizing'))
  THEN (` + recognitionOverviewSelect + `) END FROM detail`

// Overview counts and classification share one compact read per import. Only
// detailed candidate reads need the full original evidence array.
var importDetailSQL = `WITH candidate_summary_rows AS MATERIALIZED (
 SELECT c.candidate_id,c.import_id,c.source_document_id,c.chunk_id,c.review_state,c.issue_type,c.change_kind,
   c.committed_at,c.model_revision_id,c.planning_generation_id,c.domain_plan,c.rule_results,
   jsonb_array_length(x.field_evidence)>0 has_evidence,
   jsonb_build_object('entity_type',x.entity_type,'attributes',x.attributes) content
 FROM kickoff.candidate c CROSS JOIN LATERAL jsonb_to_record(c.content) x(entity_type text,attributes jsonb,field_evidence jsonb)
 WHERE c.import_id=$1
), ` + strings.NewReplacer(
	"FROM kickoff.candidate c ", "FROM candidate_summary_rows c ",
	reviewHasEvidenceSQL, "c.has_evidence",
).Replace(strings.TrimPrefix(importDetailSelect, "WITH "))

func (s *Service) getImport(w http.ResponseWriter, r *http.Request) error {
	id, _, _, err := s.resource(r, "import_job", "import_id", "importId", "kickoff.import.read")
	if err != nil {
		return err
	}
	var dto, overview map[string]any
	if err = s.IAM.Pool.QueryRow(r.Context(), importDetailSQL, id).Scan(&dto, &overview); err != nil {
		return err
	}
	if overview != nil {
		summary, ok := dto["engineering_summary"].(map[string]any)
		if !ok {
			summary = map[string]any{}
			dto["engineering_summary"] = summary
		}
		for key, value := range overview {
			if key == "workbook_engineering_results" && summary[key] != nil {
				continue
			}
			summary[key] = value
		}
	}
	iam.JSON(w, http.StatusOK, dto)
	return nil
}

func queryScope(r *http.Request) (uuid.UUID, *uuid.UUID, error) {
	p, e := uuid.Parse(r.URL.Query().Get("project_id"))
	if e != nil {
		return p, nil, iam.Invalid
	}
	var d *uuid.UUID
	if raw := r.URL.Query().Get("deployment_id"); raw != "" {
		v, e := uuid.Parse(raw)
		if e != nil {
			return p, nil, iam.Invalid
		}
		d = &v
	}
	return p, d, nil
}

// 游标绑定租户/项目/查询条件，数据库仍独立鉴权；不是只依赖游标隔离。
func pageCursor(r *http.Request) (string, int, string, error) {
	q := r.URL.Query()
	q.Del("cursor")
	n := 50
	maxLimit := 200
	if strings.HasSuffix(r.URL.Path, "/candidate-selection") {
		maxLimit = 1000
	}
	if raw := q.Get("limit"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil || v < 1 || v > maxLimit {
			return "", 0, "", iam.Invalid
		}
		n = v
	}
	cursorScope := ""
	if strings.Contains(r.URL.Path, "/kickoff/interactive/") {
		p := iam.Current(r)
		cursorScope = fmt.Sprint(p.UserID, p.ProjectID, p.DeploymentID)
	}
	finger := fmt.Sprintf("%x", sha256.Sum256([]byte(iam.Current(r).TenantID.String()+r.URL.Path+q.Encode()+cursorScope)))
	after := ""
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		v, e := base64.RawURLEncoding.DecodeString(raw)
		parts := strings.SplitN(string(v), ":", 2)
		if e != nil || len(parts) != 2 || parts[0] != finger {
			return "", 0, "", failure("CURSOR_SCOPE_MISMATCH")
		}
		after = parts[1]
	}
	return after, n, finger, nil
}
func (s *Service) page(w http.ResponseWriter, r *http.Request, sql string, args ...any) error {
	after, n, finger, e := pageCursor(r)
	if e != nil {
		return e
	}
	args = append(args, after, n+1)
	rows, e := s.IAM.Pool.Query(r.Context(), sql, args...)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []json.RawMessage{}
	keys := []string{}
	for rows.Next() {
		var b []byte
		var k string
		if e = rows.Scan(&b, &k); e != nil {
			return e
		}
		items = append(items, b)
		keys = append(keys, k)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	more := len(items) > n
	var next *string
	if more {
		items = items[:n]
		v := base64.RawURLEncoding.EncodeToString([]byte(finger + ":" + keys[n-1]))
		next = &v
	}
	iam.JSON(w, 200, map[string]any{"items": items, "next_cursor": next, "has_more": more})
	return nil
}
func (s *Service) listImports(w http.ResponseWriter, r *http.Request) error {
	p, d, e := queryScope(r)
	if e != nil {
		return e
	}
	if e = s.scope(r, s.IAM.Pool, p, d, "kickoff.import.read"); e != nil {
		return e
	}
	return s.page(w, r, `SELECT `+jobJSON+`,j.import_id::text FROM kickoff.import_job j WHERE origin_mode='source_import' AND project_id=$1 AND tenant_id=$2 AND ($3::uuid IS NULL OR deployment_id=$3) AND ($4='' OR import_id::text<$4) ORDER BY import_id DESC LIMIT $5`, p, iam.Current(r).TenantID, d)
}
func (s *Service) createImport(w http.ResponseWriter, r *http.Request) error {
	var in c.KickoffImportCreate
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if len(in.SourceDocumentIds) == 0 || len(in.SourceDocumentIds) > 200 || strings.TrimSpace(in.DisplayName) == "" || !in.Mode.Valid() {
		return iam.Invalid
	}
	if in.Intents != nil {
		for _, intent := range *in.Intents {
			if !intent.Valid() {
				return iam.Invalid
			}
		}
	}
	if e := s.scope(r, s.IAM.Pool, in.ProjectId, in.DeploymentId, "kickoff.import.create"); e != nil {
		return e
	}
	profiles := []string{}
	if in.EquipmentProfiles != nil {
		seenProfiles := map[string]bool{}
		for _, value := range *in.EquipmentProfiles {
			name := string(value)
			switch name {
			case "h100", "h200", "b200", "b300", "gb200", "gb300", "vera_rubin":
			default:
				return iam.Invalid
			}
			if !seenProfiles[name] {
				profiles = append(profiles, name)
				seenProfiles[name] = true
			}
		}
	}
	sort.Strings(profiles)
	id, e := s.write(r, "create_import", in, func(tx pgx.Tx) (uuid.UUID, error) {
		if e := s.scope(r, tx, in.ProjectId, in.DeploymentId, "kickoff.import.create"); e != nil {
			return uuid.Nil, e
		}
		seen := map[uuid.UUID]bool{}
		for _, f := range in.SourceDocumentIds {
			if seen[f] {
				return uuid.Nil, iam.Invalid
			}
			seen[f] = true
			var ok bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.source_document WHERE source_document_id=$1 AND tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4)`, f, iam.Current(r).TenantID, in.ProjectId, in.DeploymentId).Scan(&ok); e != nil {
				return uuid.Nil, e
			}
			if !ok {
				return uuid.Nil, iam.Missing
			}
		}
		maps := []uuid.UUID{}
		if in.MappingRevisionIds != nil {
			maps = *in.MappingRevisionIds
		}
		sums := []string{}
		for _, f := range in.SourceDocumentIds {
			var checksum string
			if e := tx.QueryRow(r.Context(), `SELECT checksum FROM kickoff.source_document WHERE source_document_id=$1`, f).Scan(&checksum); e != nil {
				return uuid.Nil, e
			}
			sums = append(sums, checksum)
		}
		sort.Strings(sums)
		fingerprint := fmt.Sprintf("%x", sha256.Sum256(marsh([]any{in.DeploymentId, in.Mode, sums})))
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, in.ProjectId.String()+fingerprint); e != nil {
			return uuid.Nil, e
		}
		var existing uuid.UUID
		e := tx.QueryRow(r.Context(), `SELECT import_id FROM kickoff.import_job WHERE tenant_id=$1 AND project_id=$2 AND source_fingerprint=$3 AND equipment_profiles=$4::text[] ORDER BY created_at DESC LIMIT 1`, iam.Current(r).TenantID, in.ProjectId, fingerprint, profiles).Scan(&existing)
		if e != nil && e != pgx.ErrNoRows {
			return uuid.Nil, e
		}
		if in.ReprocessOfImportId == nil && e == nil {
			return existing, nil
		}
		if in.ReprocessOfImportId != nil {
			var previous c.KickoffVersions
			if e := tx.QueryRow(r.Context(), `SELECT versions FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 AND project_id=$3 AND source_fingerprint=$4`, in.ReprocessOfImportId, iam.Current(r).TenantID, in.ProjectId, fingerprint).Scan(&previous); e == pgx.ErrNoRows {
				return uuid.Nil, iam.Missing
			} else if e != nil {
				return uuid.Nil, e
			}
			if in.MappingRevisionIds == nil && len(previous.MappingRevisionIds) > 0 {
				maps = previous.MappingRevisionIds
			}
		}
		if e := s.checkMappings(r, tx, in.ProjectId, maps); e != nil {
			return uuid.Nil, e
		}
		id, _ := uuid.NewV7()
		var projectRevision int64
		if e := tx.QueryRow(r.Context(), `SELECT revision FROM project.project WHERE project_id=$1`, in.ProjectId).Scan(&projectRevision); e != nil {
			return uuid.Nil, e
		}
		var knowledgeRevision *uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT revision_id FROM platform.knowledge_active WHERE singleton FOR SHARE`).Scan(&knowledgeRevision); e != nil {
			return uuid.Nil, e
		}
		versions := map[string]any{"project_revision": projectRevision, "schema_version": "1.0.0", "mapping_revision_ids": maps, "knowledge_pack_revision": knowledgeRevision, "base_cmdb_revision_id": nil, "rule_revision": "kickoff-normalize-v1"}
		_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.import_job(import_id,tenant_id,project_id,deployment_id,created_by,display_name,mode,versions,source_fingerprint,reprocess_of_import_id,requested_intents,equipment_profiles) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, iam.Current(r).TenantID, in.ProjectId, in.DeploymentId, iam.Current(r).UserID, in.DisplayName, in.Mode, marsh(versions), fingerprint, in.ReprocessOfImportId, marsh(intentsOrEmpty(in.Intents)), profiles)
		if e != nil {
			return uuid.Nil, e
		}
		for _, f := range in.SourceDocumentIds {
			if _, e = tx.Exec(r.Context(), `INSERT INTO kickoff.import_file(import_id,source_document_id,tenant_id,project_id) VALUES($1,$2,$3,$4)`, id, f, iam.Current(r).TenantID, in.ProjectId); e != nil {
				return uuid.Nil, e
			}
		}
		return id, nil
	})
	if e != nil {
		return e
	}
	return s.showJob(w, r, id)
}

func intentsOrEmpty(v *[]c.KickoffIntent) []c.KickoffIntent {
	if v == nil {
		return []c.KickoffIntent{}
	}
	return *v
}
