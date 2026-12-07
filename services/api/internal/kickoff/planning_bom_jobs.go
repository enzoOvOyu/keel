package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	c "keel/services/api/internal/kickoffclient"
)

type planningBOMJob struct {
	Operation string                       `json:"operation"`
	SourceID  uuid.UUID                    `json:"source_document_id"`
	ActorID   uuid.UUID                    `json:"actor_id"`
	Category  c.KickoffPlanningBOMCategory `json:"category"`
}

type planningBOMCheckpoint struct {
	Items   *[]c.KickoffPlanningBOMItem `json:"items,omitempty"`
	Failure *string                     `json:"failure,omitempty"`
}

func (s *Service) uploadPlanningBOM(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return err
	}
	if s.Scanner == nil || s.Store == nil || s.Worker == nil {
		return iam.Unavailable
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	if err = r.ParseMultipartForm(4 << 20); err != nil {
		return iam.Invalid
	}
	defer r.MultipartForm.RemoveAll()
	category := c.KickoffPlanningBOMCategory(r.FormValue("category"))
	file, header, err := r.FormFile("file")
	if err != nil {
		return iam.Invalid
	}
	defer file.Close()
	name := path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	ext := strings.ToLower(path.Ext(name))
	if !category.Valid() || (ext != ".xlsx" && ext != ".csv") || header.Size == 0 {
		return iam.Invalid
	}
	if err = s.Scanner.Scan(r.Context(), file); err != nil {
		return planningError("RESOURCE_SCAN_FAILED", "清单扫描未通过 / BOM scan did not pass")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	digest := hash.Sum(nil)
	checksum := hex.EncodeToString(digest)
	actor := iam.Current(r)
	store, err := s.Store(r.Context())
	if err != nil {
		return err
	}
	_, receipt, err := s.writeResponse(r, "kickoffRecognizePlanningBOM", []any{project, actor.DeploymentID, category, name, checksum}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		source := uuid.New()
		key := "kickoff/" + actor.TenantID.String() + "/" + project.String() + "/planning-resources/" + source.String() + ext
		if err := store.Put(r.Context(), key, file, header.Size, "application/octet-stream", base64.StdEncoding.EncodeToString(digest)); err != nil {
			return uuid.Nil, nil, err
		}
		_, err := tx.Exec(r.Context(), `INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,deployment_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state) VALUES($1,$2,$3,$4,$5,$6,'application/octet-stream',$7,$8,$9,'scan_passed')`, source, actor.TenantID, project, actor.DeploymentID, actor.UserID, name, header.Size, checksum, key)
		if err != nil {
			return uuid.Nil, nil, err
		}
		payload := planningBOMJob{Operation: "planning_bom", SourceID: source, ActorID: actor.UserID, Category: category}
		id, err := s.Worker.EnqueueTx(r.Context(), tx, *actor.TenantID, project, "import", "planning-bom:"+source.String(), marsh(payload))
		if err != nil {
			return uuid.Nil, nil, err
		}
		return id, marsh(c.KickoffPlanningBOM{BomId: id, SourceDocumentId: source, Category: category, Filename: name, Status: "queued"}), nil
	})
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusAccepted, receipt)
	return nil
}

func (s *Service) handlePlanningBOM(ctx context.Context, job jobs.Job, save func(json.RawMessage) error) error {
	if len(job.Checkpoint) > 0 && string(job.Checkpoint) != "{}" {
		return nil
	}
	var in planningBOMJob
	if err := json.Unmarshal(job.Payload, &in); err != nil {
		return err
	}
	var key, filename string
	var deployment *uuid.UUID
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT object_key,filename,deployment_id FROM kickoff.source_document WHERE source_document_id=$1 AND tenant_id=$2 AND project_id=$3 AND scan_state='scan_passed'`, in.SourceID, job.TenantID, job.ProjectID).Scan(&key, &filename, &deployment); err != nil {
		return err
	}
	actor := iam.Principal{UserID: in.ActorID, TenantID: &job.TenantID, ProjectID: &job.ProjectID, DeploymentID: deployment}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &actor, job.ProjectID, deployment, "kickoff.import.create", true); err != nil {
		return err
	}
	store, err := s.Store(ctx)
	if err != nil {
		return err
	}
	body, err := store.Get(ctx, key)
	if err != nil {
		return err
	}
	defer body.Close()
	file, err := os.CreateTemp("", "keel-bom-*"+path.Ext(key))
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, copyErr := io.Copy(file, body)
	if err = errors.Join(copyErr, file.Close()); err != nil {
		return err
	}
	fail := func(code string) error {
		return save(marsh(planningBOMCheckpoint{Failure: &code}))
	}
	rows, err := readPlanningBOM(ctx, file.Name(), filename)
	if errors.Is(err, errBOMTooManyLines) {
		return fail("BOM_TOO_MANY_LINES")
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fail("RESOURCE_PARSE_FAILED")
	}
	items, err := s.recognizePlanningBOM(ctx, actor, in.SourceID, in.Category, rows)
	var failure *iam.Failure
	if errors.As(err, &failure) && failure.Status == 422 {
		return fail(failure.Code)
	}
	if err != nil {
		return err
	}
	return save(marsh(planningBOMCheckpoint{Items: &items}))
}

const planningBOMJobSource = `
 FROM kickoff.job j JOIN kickoff.source_document f ON f.source_document_id=(j.payload->>'source_document_id')::uuid
 WHERE j.project_id=$1 AND j.tenant_id=$2 AND j.kind='import' AND j.payload->>'operation'='planning_bom'
 AND f.project_id=$1 AND f.tenant_id=$2 AND f.deployment_id IS NOT DISTINCT FROM $3::uuid`

func (s *Service) getPlanningBOM(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "bomId")
	if err != nil {
		return err
	}
	actor := iam.Current(r)
	out := c.KickoffPlanningBOM{BomId: id}
	var checkpoint planningBOMCheckpoint
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT f.source_document_id,f.filename,j.payload->>'category',j.status,j.created_at,j.updated_at,j.checkpoint`+planningBOMJobSource+` AND j.job_id=$4`,
		project, actor.TenantID, actor.DeploymentID, id).Scan(&out.SourceDocumentId, &out.Filename, &out.Category, &out.Status, &out.CreatedAt, &out.UpdatedAt, &checkpoint)
	if err == pgx.ErrNoRows {
		return iam.Missing
	}
	if err != nil {
		return err
	}
	if out.Status == "succeeded" {
		out.Items, out.FailureCode = checkpoint.Items, checkpoint.Failure
		if checkpoint.Failure != nil {
			out.Status = "failed"
		}
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) listPlanningBOMs(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return err
	}
	category := c.KickoffPlanningBOMCategory(r.URL.Query().Get("category"))
	if category != "" && !category.Valid() {
		return iam.Invalid
	}
	actor := iam.Current(r)
	return s.page(w, r, `WITH tasks AS (
 SELECT j.job_id,f.source_document_id,f.filename,j.payload->>'category' category,j.status,j.checkpoint->'failure' failure,j.created_at,j.updated_at,
 to_char(j.created_at AT TIME ZONE 'UTC','YYYYMMDDHH24MISSUS') || j.job_id::text AS order_key`+planningBOMJobSource+`
 AND ($4='' OR j.payload->>'category'=$4)
 )
 SELECT jsonb_strip_nulls(jsonb_build_object('bom_id',job_id,'source_document_id',source_document_id,'filename',filename,
 'category',category,'status',CASE WHEN status='succeeded' AND failure IS NOT NULL THEN 'failed' ELSE status END,
 'failure_code',failure,'created_at',created_at,'updated_at',updated_at)),order_key
 FROM tasks WHERE ($5='' OR order_key<$5) ORDER BY order_key DESC LIMIT $6`, project, actor.TenantID, actor.DeploymentID, string(category))
}
