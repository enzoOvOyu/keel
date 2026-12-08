package kickoff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/roomdrawing"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/storage"
)

type roomDrawingJob struct {
	Operation string    `json:"operation"`
	SourceID  uuid.UUID `json:"source_document_id"`
	ActorID   uuid.UUID `json:"actor_id"`
}

type roomDrawingCheckpoint struct {
	Pages     int                          `json:"pages"`
	Finished  int                          `json:"finished"`
	PendingAI int                          `json:"pending_ai,omitempty"`
	AIStatus  c.KickoffRoomDrawingAiStatus `json:"ai_status"`
	Failure   string                       `json:"failure,omitempty"`
}

func (s *Service) uploadRoomDrawing(w http.ResponseWriter, r *http.Request) error {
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
	file, header, err := r.FormFile("file")
	if err != nil {
		return iam.Invalid
	}
	defer file.Close()
	name := path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	var signature [5]byte
	if !strings.EqualFold(path.Ext(name), ".pdf") || header.Size <= 5 {
		return planningError("ROOM_DRAWING_FORMAT", "请选择施工图 PDF / Select a PDF drawing")
	}
	if _, err = io.ReadFull(file, signature[:]); err != nil || string(signature[:]) != "%PDF-" {
		return planningError("ROOM_DRAWING_FORMAT", "文件不是有效的 PDF / Invalid PDF header")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err = s.Scanner.Scan(r.Context(), file); err != nil {
		return planningError("RESOURCE_SCAN_FAILED", "图纸扫描未通过 / Drawing scan did not pass")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	digest := sha256.New()
	if _, err = io.Copy(digest, file); err != nil {
		return err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	sha := digest.Sum(nil)
	checksum := hex.EncodeToString(sha)
	actor := iam.Current(r)
	store, err := s.Store(r.Context())
	if err != nil {
		return err
	}
	_, receipt, err := s.writeResponse(r, "kickoffRecognizeRoomDrawing", []any{project, actor.DeploymentID, name, checksum}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		source := uuid.New()
		key := "kickoff/" + actor.TenantID.String() + "/" + project.String() + "/planning-resources/" + source.String() + ".pdf"
		if err := store.Put(r.Context(), key, file, header.Size, "application/pdf", base64.StdEncoding.EncodeToString(sha)); err != nil {
			return uuid.Nil, nil, err
		}
		_, err := tx.Exec(r.Context(), `INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,deployment_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state) VALUES($1,$2,$3,$4,$5,$6,'application/pdf',$7,$8,$9,'scan_passed')`, source, actor.TenantID, project, actor.DeploymentID, actor.UserID, name, header.Size, checksum, key)
		if err != nil {
			return uuid.Nil, nil, err
		}
		payload := roomDrawingJob{Operation: "room_drawing", SourceID: source, ActorID: actor.UserID}
		id, err := s.Worker.EnqueueTx(r.Context(), tx, *actor.TenantID, project, "import", "room-drawing:"+source.String(), marsh(payload))
		if err != nil {
			return uuid.Nil, nil, err
		}
		return id, marsh(c.KickoffRoomDrawing{DrawingId: id, SourceDocumentId: source, Filename: name, Status: "queued"}), nil
	})
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusAccepted, receipt)
	return nil
}

func drawingArtifact(key string, page int, suffix string) string {
	return fmt.Sprintf("%s.page-%d.%s", key, page, suffix)
}

func putPlanningArtifact(ctx context.Context, store storage.ObjectStore, key, media string, data []byte) error {
	hash := sha256.Sum256(data)
	return store.Put(ctx, key, bytes.NewReader(data), int64(len(data)), media, base64.StdEncoding.EncodeToString(hash[:]))
}

func (s *Service) handleRoomDrawing(ctx context.Context, job jobs.Job, save func(json.RawMessage) error) error {
	var in roomDrawingJob
	if err := json.Unmarshal(job.Payload, &in); err != nil {
		return err
	}
	var ck roomDrawingCheckpoint
	if len(job.Checkpoint) > 0 {
		if err := json.Unmarshal(job.Checkpoint, &ck); err != nil {
			return err
		}
	}
	if ck.Failure != "" || (ck.Pages > 0 && ck.Finished == ck.Pages) {
		return nil
	}
	fail := func(code string, cause error) error {
		ck.Failure = code
		slog.WarnContext(ctx, "room drawing recognition stopped", "job_id", job.ID, "code", code, "error", cause)
		return save(marsh(ck))
	}
	var key string
	var deployment *uuid.UUID
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT object_key,deployment_id FROM kickoff.source_document WHERE source_document_id=$1 AND tenant_id=$2 AND project_id=$3 AND scan_state='scan_passed'`, in.SourceID, job.TenantID, job.ProjectID).Scan(&key, &deployment); err != nil {
		return err
	}
	actor := &iam.Principal{UserID: in.ActorID, TenantID: &job.TenantID, ProjectID: &job.ProjectID, DeploymentID: deployment}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, actor, job.ProjectID, deployment, "kickoff.import.create", true); err != nil {
		return fail("ROOM_DRAWING_AUTHORIZATION", err)
	}
	store, err := s.Store(ctx)
	if err != nil {
		return err
	}
	if ck.PendingAI > 0 {
		result, err := readDrawingPage(ctx, store, key, ck.PendingAI)
		if err != nil {
			return err
		}
		page := roomdrawing.Page{Result: result}
		err = skill.ErrDisabled
		if s.SkillEnabled && s.Skill != nil {
			aiCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
			err = s.Skill.InterpretRoomDrawing(aiCtx, skill.Request{
				TenantID: job.TenantID, ProjectID: job.ProjectID, ActorID: in.ActorID, OperationID: job.ID,
			}, &page)
			cancel()
		}
		if err != nil {
			ck.AIStatus = "local_only"
		} else {
			if ck.AIStatus == "not_needed" {
				ck.AIStatus = "completed"
			}
			if err = putPlanningArtifact(ctx, store, drawingArtifact(key, ck.PendingAI, "json"), "application/json", marsh(page.Result)); err != nil {
				return err
			}
		}
		ck.Finished, ck.PendingAI = ck.PendingAI, 0
		return advanceRoomDrawing(ck, save)
	}
	f, err := store.Get(ctx, key)
	if err != nil {
		return err
	}
	defer f.Close()
	tmp, err := os.CreateTemp("", "keel-room-drawing-*.pdf")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, copyErr := io.Copy(tmp, f)
	closeErr := tmp.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if ck.Pages == 0 {
		ck.Pages, err = roomdrawing.PageCount(ctx, tmp.Name())
		if err != nil {
			return fail("ROOM_DRAWING_PDF_UNREADABLE", err)
		}
		ck.AIStatus = "not_needed"
		if err = save(marsh(ck)); err != nil {
			return err
		}
	}
	page := ck.Finished + 1
	result, err := roomdrawing.Extract(ctx, tmp.Name(), page)
	if err != nil {
		return fail("ROOM_DRAWING_PAGE_UNREADABLE", err)
	}
	if err = putPlanningArtifact(ctx, store, drawingArtifact(key, page, "png"), "image/png", result.Preview); err != nil {
		return err
	}
	if err = putPlanningArtifact(ctx, store, drawingArtifact(key, page, "json"), "application/json", marsh(result.Result)); err != nil {
		return err
	}
	if len(result.Result.Rooms) > 0 || len(deref(result.Result.Annotations)) > 0 {
		if s.SkillEnabled && s.Skill != nil {
			// 保存可复核的本地成果，AI 在下一次队列时间片内补充语义。
			ck.PendingAI = page
			return advanceRoomDrawing(ck, save)
		}
		ck.AIStatus = "local_only"
	}
	ck.Finished++
	return advanceRoomDrawing(ck, save)
}

func advanceRoomDrawing(ck roomDrawingCheckpoint, save func(json.RawMessage) error) error {
	if err := save(marsh(ck)); err != nil {
		return err
	}
	if ck.Finished < ck.Pages {
		return jobs.ErrYield
	}
	return nil
}

type storedRoomDrawing struct {
	response c.KickoffRoomDrawing
	key      string
	state    roomDrawingCheckpoint
}

func (s *Service) roomDrawingAccess(r *http.Request) (storedRoomDrawing, error) {
	var out storedRoomDrawing
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return out, err
	}
	id, err := iam.ID(r, "drawingId")
	if err != nil {
		return out, err
	}
	actor := iam.Current(r)
	out.response.DrawingId = id
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT f.source_document_id,f.filename,f.object_key,j.status,j.checkpoint
 FROM kickoff.job j JOIN kickoff.source_document f ON f.source_document_id=(j.payload->>'source_document_id')::uuid AND f.tenant_id=j.tenant_id AND f.project_id=j.project_id
 WHERE j.job_id=$1 AND j.tenant_id=$2 AND j.project_id=$3 AND j.payload->>'operation'='room_drawing' AND f.deployment_id IS NOT DISTINCT FROM $4::uuid`, id, actor.TenantID, project, actor.DeploymentID).
		Scan(&out.response.SourceDocumentId, &out.response.Filename, &out.key, &out.response.Status, &out.state)
	if err == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if err != nil {
		return out, err
	}
	if out.response.Status == "succeeded" && out.state.Failure != "" {
		out.response.Status, out.response.FailureCode = "failed", &out.state.Failure
	}
	return out, nil
}

func readDrawingPage(ctx context.Context, store storage.ObjectStore, key string, index int) (c.KickoffDrawingPage, error) {
	var result c.KickoffDrawingPage
	f, err := store.Get(ctx, drawingArtifact(key, index, "json"))
	if err != nil {
		return result, err
	}
	defer f.Close()
	err = json.NewDecoder(f).Decode(&result)
	return result, err
}

func (s *Service) getRoomDrawing(w http.ResponseWriter, r *http.Request) error {
	out, err := s.roomDrawingAccess(r)
	if err != nil {
		return err
	}
	if out.response.Status == "succeeded" {
		store, err := s.Store(r.Context())
		if err != nil {
			return err
		}
		pages := make([]c.KickoffDrawingPage, 0, out.state.Finished)
		for n := 1; n <= out.state.Finished; n++ {
			page, err := readDrawingPage(r.Context(), store, out.key, n)
			if err != nil {
				return err
			}
			pages = append(pages, drawingPlanningResult(page))
		}
		out.response.Pages, out.response.AiStatus = &pages, &out.state.AIStatus
	}
	iam.JSON(w, http.StatusOK, out.response)
	return nil
}

func (s *Service) listRoomDrawings(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return err
	}
	actor := iam.Current(r)
	return s.page(w, r, `WITH drawings AS (
 SELECT j.job_id,f.source_document_id,f.filename,j.status,j.checkpoint,j.created_at,j.updated_at,
  to_char(j.created_at AT TIME ZONE 'UTC','YYYYMMDDHH24MISSUS') || j.job_id::text AS order_key
 FROM kickoff.job j JOIN kickoff.source_document f ON f.source_document_id=(j.payload->>'source_document_id')::uuid
 WHERE j.project_id=$1 AND j.tenant_id=$2 AND j.kind='import' AND j.payload->>'operation'='room_drawing'
   AND f.project_id=$1 AND f.tenant_id=$2 AND f.deployment_id IS NOT DISTINCT FROM $3::uuid
 )
 SELECT jsonb_strip_nulls(jsonb_build_object('drawing_id',job_id,'source_document_id',source_document_id,
   'filename',filename,'status',CASE WHEN status='succeeded' AND checkpoint ? 'failure' THEN 'failed' ELSE status END,
   'created_at',created_at,'updated_at',updated_at,'processed_pages',checkpoint->'finished',
   'total_pages',NULLIF(checkpoint->>'pages','0')::int,'failure_code',checkpoint->'failure',
   'ai_status',CASE WHEN status='succeeded' AND NOT (checkpoint ? 'failure') THEN checkpoint->'ai_status' END)),order_key
 FROM drawings WHERE ($4='' OR order_key<$4) ORDER BY order_key DESC LIMIT $5`, project, actor.TenantID, actor.DeploymentID)
}

func (s *Service) getRoomDrawingPage(w http.ResponseWriter, r *http.Request) error {
	out, err := s.roomDrawingAccess(r)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(r.PathValue("page"))
	if n < 1 || n > out.state.Finished {
		return iam.Missing
	}
	store, err := s.Store(r.Context())
	if err != nil {
		return err
	}
	f, err := store.Get(r.Context(), drawingArtifact(out.key, n, "png"))
	if err != nil {
		return err
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, no-store")
	_, err = io.Copy(w, f)
	return err
}
