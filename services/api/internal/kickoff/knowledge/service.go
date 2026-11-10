// Package knowledge owns approved global reference documents, never project evidence.
package knowledge

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/storage"
)

type Service struct {
	IAM     *iam.Service
	Store   func(context.Context) (storage.ObjectStore, error)
	Scanner ingestion.FileScanner
}

func marshal(v any) []byte       { b, _ := json.Marshal(v); return b }
func conflict(code string) error { return &iam.Failure{Status: 409, Code: code, Message: code} }

const sourceJSON = `(to_jsonb(s)-ARRAY['object_key','created_by','worker_job_id'])`
const packJSON = `(to_jsonb(p)-ARRAY['created_by','worker_job_id'])||jsonb_build_object('active',EXISTS(SELECT 1 FROM platform.knowledge_active a WHERE a.revision_id=p.revision_id))`

func (s *Service) Register(m *http.ServeMux) {
	for _, r := range []struct {
		method, path, permission string
		h                        iam.Handler
	}{
		{"GET", "/knowledge-sources", "read", s.listSources}, {"POST", "/knowledge-sources", "manage", s.upload},
		{"GET", "/knowledge-sources/{source_id}", "read", s.getSource}, {"GET", "/knowledge-sources/{source_id}/chunks", "read", s.chunks},
		{"POST", "/knowledge-sources/{source_id}/ingest", "manage", s.sourceCommand}, {"POST", "/knowledge-sources/{source_id}/approve", "publish", s.sourceCommand}, {"POST", "/knowledge-sources/{source_id}/reject", "manage", s.sourceCommand}, {"POST", "/knowledge-sources/{source_id}/withdraw", "publish", s.sourceCommand},
		{"GET", "/knowledge-packs", "read", s.listPacks}, {"POST", "/knowledge-packs", "manage", s.createPack}, {"GET", "/knowledge-packs/active", "read", s.activePack}, {"GET", "/knowledge-packs/{revision_id}", "read", s.getPack}, {"POST", "/knowledge-packs/{revision_id}/activate", "publish", s.activate},
	} {
		s.IAM.Route(m, r.method+" /api/v1/admin/ai"+r.path, "platform.ai.knowledge."+r.permission, r.h)
	}
}
func (s *Service) one(w http.ResponseWriter, r *http.Request, status int, q string, args ...any) error {
	var out json.RawMessage
	if e := s.IAM.Pool.QueryRow(r.Context(), q, args...).Scan(&out); e != nil {
		return e
	}
	iam.JSON(w, status, out)
	return nil
}
func (s *Service) write(r *http.Request, op string, input any, fn func(pgx.Tx) (uuid.UUID, error)) (uuid.UUID, error) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 200 {
		return uuid.Nil, iam.Invalid
	}
	actor := iam.Current(r).UserID
	sum := sha256.Sum256(marshal(input))
	hash := hex.EncodeToString(sum[:])
	var id uuid.UUID
	e := s.IAM.Transaction(r, "knowledge."+op, "", func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, actor.String()+op+key); e != nil {
			return e
		}
		var previous string
		e := tx.QueryRow(r.Context(), `SELECT resource_id,request_hash FROM platform.knowledge_command WHERE actor_id=$1 AND operation=$2 AND idempotency_key=$3`, actor, op, key).Scan(&id, &previous)
		if e == nil {
			if previous != hash {
				return conflict("IDEMPOTENCY_CONFLICT")
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id, e = fn(tx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO platform.knowledge_command VALUES($1,$2,$3,$4,$5)`, actor, op, key, hash, id)
		return e
	})
	return id, e
}
func (s *Service) page(w http.ResponseWriter, r *http.Request, q string, args ...any) error {
	n := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil || v < 1 || v > 200 {
			return iam.Invalid
		}
		n = v
	}
	cursor := r.URL.Query().Get("cursor")
	after := ""
	if cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		parts := strings.SplitN(string(b), "|", 2)
		if e != nil || len(parts) != 2 || parts[0] != r.URL.Path {
			return iam.Invalid
		}
		if strings.HasSuffix(r.URL.Path, "/chunks") {
			if v, err := strconv.Atoi(parts[1]); err != nil || v < 1 {
				return iam.Invalid
			}
		} else if _, e = uuid.Parse(parts[1]); e != nil {
			return iam.Invalid
		}
		after = parts[1]
	}
	rows, e := s.IAM.Pool.Query(r.Context(), q, append(args, after, n+1)...)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []json.RawMessage{}
	keys := []string{}
	for rows.Next() {
		var v json.RawMessage
		var k string
		if e = rows.Scan(&v, &k); e != nil {
			return e
		}
		items = append(items, v)
		keys = append(keys, k)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	more := len(items) > n
	var next *string
	if more {
		items = items[:n]
		v := base64.RawURLEncoding.EncodeToString([]byte(r.URL.Path + "|" + keys[n-1]))
		next = &v
	}
	iam.JSON(w, 200, map[string]any{"items": items, "next_cursor": next, "has_more": more})
	return nil
}
func (s *Service) listSources(w http.ResponseWriter, r *http.Request) error {
	return s.page(w, r, `SELECT `+sourceJSON+`,source_id::text FROM platform.knowledge_source s WHERE ($1='' OR source_id::text>$1) ORDER BY source_id LIMIT $2`)
}
func (s *Service) getSource(w http.ResponseWriter, r *http.Request) error {
	id, e := iam.ID(r, "source_id")
	if e != nil {
		return e
	}
	return s.one(w, r, 200, `SELECT `+sourceJSON+` FROM platform.knowledge_source s WHERE source_id=$1`, id)
}
func (s *Service) chunks(w http.ResponseWriter, r *http.Request) error {
	id, e := iam.ID(r, "source_id")
	if e != nil {
		return e
	}
	revision, e := uuid.Parse(r.URL.Query().Get("source_revision_id"))
	if e != nil {
		return iam.Invalid
	}
	var exists bool
	if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform.knowledge_source WHERE source_id=$1 AND source_revision_id=$2)`, id, revision).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		return iam.Missing
	}
	return s.page(w, r, `SELECT to_jsonb(c)-ARRAY['search_vector','ordinal'],ordinal::text FROM platform.knowledge_chunk c WHERE source_revision_id=$1 AND ordinal>COALESCE(NULLIF($2,'')::integer,0) ORDER BY ordinal LIMIT $3`, revision)
}

func (s *Service) upload(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 65<<20)
	if e := r.ParseMultipartForm(8 << 20); e != nil {
		return iam.Invalid
	}
	defer r.MultipartForm.RemoveAll()
	f, h, e := r.FormFile("file")
	if e != nil {
		return iam.Invalid
	}
	defer f.Close()
	name := filepath.Base(h.Filename)
	mime := map[string]string{".pdf": "application/pdf", ".md": "text/markdown", ".txt": "text/plain"}[strings.ToLower(filepath.Ext(name))]
	if mime == "" || h.Size < 1 || h.Size > 64<<20 {
		return iam.Invalid
	}
	meta := c.KickoffKnowledgeUpload{Title: r.FormValue("title"), Publisher: r.FormValue("publisher"), CanonicalUrl: r.FormValue("canonical_url"), DocumentVersion: r.FormValue("document_version"), Applicability: r.FormValue("applicability"), LicenseNote: r.FormValue("license_note")}
	if e = json.Unmarshal([]byte(r.FormValue("domain_tags")), &meta.DomainTags); e != nil {
		return iam.Invalid
	}
	for _, v := range []string{meta.Title, meta.Publisher, meta.DocumentVersion, meta.Applicability, meta.LicenseNote} {
		if strings.TrimSpace(v) == "" {
			return iam.Invalid
		}
	}
	u, e := url.Parse(meta.CanonicalUrl)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || len(meta.DomainTags) > 30 {
		return iam.Invalid
	}
	for _, tag := range meta.DomainTags {
		if strings.TrimSpace(tag) == "" {
			return iam.Invalid
		}
	}
	var supersedes *uuid.UUID
	if raw := r.FormValue("supersedes_revision_id"); raw != "" {
		v, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		supersedes = &v
	}
	hash := sha256.New()
	if _, e = io.Copy(hash, f); e != nil {
		return e
	}
	checksum := hex.EncodeToString(hash.Sum(nil))
	f.Seek(0, 0)
	store, e := s.Store(r.Context())
	if e != nil {
		return &iam.Failure{Status: 503, Code: "STORAGE_UNAVAILABLE", Message: "Object storage unavailable"}
	}
	stored := ""
	id, e := s.write(r, "upload", map[string]any{"metadata": meta, "checksum": checksum, "supersedes": supersedes}, func(tx pgx.Tx) (uuid.UUID, error) {
		if supersedes != nil {
			var yes bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM platform.knowledge_source WHERE source_revision_id=$1 AND publisher=$2 AND applicability=$3)`, supersedes, meta.Publisher, meta.Applicability).Scan(&yes); e != nil {
				return uuid.Nil, e
			}
			if !yes {
				return uuid.Nil, iam.Missing
			}
		}
		id, _ := uuid.NewV7()
		rev := uuid.New()
		stored = "knowledge/" + rev.String() + "/" + name
		if e := store.Put(r.Context(), stored, f, h.Size, mime, base64.StdEncoding.EncodeToString(hash.Sum(nil))); e != nil {
			return uuid.Nil, e
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO platform.knowledge_source(source_id,source_revision_id,title,publisher,canonical_url,document_version,applicability,domain_tags,license_note,filename,mime_type,object_key,checksum,size_bytes,created_by,supersedes_revision_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, rev, meta.Title, meta.Publisher, meta.CanonicalUrl, meta.DocumentVersion, meta.Applicability, meta.DomainTags, meta.LicenseNote, name, mime, stored, checksum, h.Size, iam.Current(r).UserID, supersedes)
		return id, e
	})
	if e != nil {
		if stored != "" {
			store.Delete(r.Context(), stored)
		}
		return e
	}
	return s.one(w, r, 201, `SELECT `+sourceJSON+` FROM platform.knowledge_source s WHERE source_id=$1`, id)
}
func (s *Service) sourceCommand(w http.ResponseWriter, r *http.Request) error {
	id, e := iam.ID(r, "source_id")
	if e != nil {
		return e
	}
	action := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	var in c.KickoffKnowledgeDecision
	if action == "ingest" {
		var cmd c.KickoffKnowledgeDecision
		if e = iam.Decode(r, &cmd); e != nil {
			return e
		}
		in = cmd
		if strings.TrimSpace(in.Reason) == "" {
			return iam.Invalid
		}
	} else {
		if e = iam.Decode(r, &in); e != nil {
			return e
		}
		if strings.TrimSpace(in.Reason) == "" {
			return iam.Invalid
		}
	}
	_, e = s.write(r, action, map[string]any{"id": id, "command": in}, func(tx pgx.Tx) (uuid.UUID, error) {
		var state string
		var rev int64
		var sourceRev uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT state,revision,source_revision_id FROM platform.knowledge_source WHERE source_id=$1 FOR UPDATE`, id).Scan(&state, &rev, &sourceRev); e != nil {
			return id, e
		}
		if rev != in.ExpectedRevision {
			return id, iam.Conflict
		}
		if action == "ingest" {
			if state != "uploaded" && state != "scan_failed" && state != "extraction_failed" {
				return id, conflict("SOURCE_NOT_INGESTIBLE")
			}
			job := uuid.New()
			if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,kind,idempotency_key,payload) VALUES($1,'knowledge_ingest',$2,$3)`, job, id.String()+":"+strconv.FormatInt(rev, 10), marshal(map[string]any{"source_id": id, "actor_id": iam.Current(r).UserID})); e != nil {
				return id, e
			}
			_, e := tx.Exec(r.Context(), `UPDATE platform.knowledge_source SET state='scan_pending',failure_code=NULL,worker_job_id=$2,revision=revision+1 WHERE source_id=$1`, id, job)
			return id, e
		}
		next := ""
		switch action {
		case "approve":
			if state != "pending_review" {
				return id, conflict("SOURCE_REVIEW_REQUIRED")
			}
			next = "approved"
		case "reject":
			if state != "pending_review" {
				return id, conflict("SOURCE_REVIEW_REQUIRED")
			}
			next = "rejected"
		case "withdraw":
			if state != "approved" && state != "superseded" {
				return id, conflict("SOURCE_NOT_APPROVED")
			}
			next = "withdrawn"
		}
		_, e := tx.Exec(r.Context(), `UPDATE platform.knowledge_source SET state=$2,reviewed_by=$3,reviewed_at=now(),review_reason=$4,revision=revision+1 WHERE source_id=$1`, id, next, iam.Current(r).UserID, in.Reason)
		if e != nil {
			return id, e
		}
		if next == "approved" {
			_, e = tx.Exec(r.Context(), `UPDATE platform.knowledge_source SET state='superseded',revision=revision+1 WHERE source_revision_id=(SELECT supersedes_revision_id FROM platform.knowledge_source WHERE source_id=$1) AND state='approved'`, id)
			if e != nil {
				return id, e
			}
		}
		if next == "withdrawn" {
			_, e = tx.Exec(r.Context(), `UPDATE platform.knowledge_active SET revision_id=NULL WHERE revision_id IN (SELECT revision_id FROM platform.knowledge_pack WHERE $1=ANY(source_revision_ids))`, sourceRev)
		}
		return id, e
	})
	if e != nil {
		return e
	}
	status := 200
	if action == "ingest" {
		status = 202
	}
	return s.one(w, r, status, `SELECT `+sourceJSON+` FROM platform.knowledge_source s WHERE source_id=$1`, id)
}
