package knowledge

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func (s *Service) fenced(ctx context.Context, j jobs.Job, fn func(pgx.Tx) error) error {
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var valid bool
	if e = tx.QueryRow(ctx, `SELECT lease_token=$2 AND lease_until>now() AND NOT cancel_requested AND status='running' FROM kickoff.job WHERE job_id=$1 FOR UPDATE`, j.ID, j.Token).Scan(&valid); e != nil {
		return e
	}
	if !valid {
		return jobs.ErrLeaseLost
	}
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Service) Ingest(ctx context.Context, j jobs.Job, _ func(json.RawMessage) error) error {
	var payload struct {
		SourceID uuid.UUID `json:"source_id"`
		ActorID  uuid.UUID `json:"actor_id"`
	}
	if e := json.Unmarshal(j.Payload, &payload); e != nil {
		return e
	}
	fail := func(state, code string) error {
		return s.fenced(ctx, j, func(tx pgx.Tx) error {
			_, e := tx.Exec(ctx, `UPDATE platform.knowledge_source SET state=$2,failure_code=$3,revision=revision+1 WHERE source_id=$1 AND worker_job_id=$4`, payload.SourceID, state, code, j.ID)
			return e
		})
	}
	var key, name, checksum, state string
	var revision uuid.UUID
	if e := s.IAM.Pool.QueryRow(ctx, `SELECT object_key,filename,checksum,source_revision_id,state FROM platform.knowledge_source WHERE source_id=$1 AND worker_job_id=$2`, payload.SourceID, j.ID).Scan(&key, &name, &checksum, &revision, &state); e != nil {
		return e
	}
	if state != "scan_pending" && state != "extracting" {
		return nil
	}
	if !s.IAM.Allowed(ctx, payload.ActorID, "platform.ai.knowledge.manage", nil, nil, nil) {
		return fail("extraction_failed", "AUTHORIZATION_REVOKED")
	}
	store, e := s.Store(ctx)
	if e != nil {
		return fail("scan_failed", "STORAGE_UNAVAILABLE")
	}
	body, e := store.Get(ctx, key)
	if e != nil {
		return fail("scan_failed", "SOURCE_UNAVAILABLE")
	}
	defer body.Close()
	f, e := os.CreateTemp("", "keel-knowledge-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, 64<<20+1))
	if e != nil || n > 64<<20 || hex.EncodeToString(hash.Sum(nil)) != checksum {
		return fail("scan_failed", "SOURCE_CHECKSUM_MISMATCH")
	}
	f.Seek(0, 0)
	if e = s.Scanner.Scan(ctx, f); e != nil {
		if errors.Is(e, ingestion.ErrInfected) {
			return fail("quarantined", "FILE_QUARANTINED")
		}
		return fail("scan_failed", "SCANNER_UNAVAILABLE")
	}
	if e = s.fenced(ctx, j, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE platform.knowledge_source SET state='extracting',revision=revision+1 WHERE source_id=$1`, payload.SourceID)
		return e
	}); e != nil {
		return e
	}
	rows := [][]any{}
	ordinal := 0
	emit := func(text string, page *int, section *string) error {
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return errors.New("UTF8_REQUIRED")
		}
		runes := []rune(text)
		for start := 0; start < len(runes); start += 1800 {
			end := start + 2000
			if end > len(runes) {
				end = len(runes)
			}
			part := strings.TrimSpace(string(runes[start:end]))
			if part == "" {
				continue
			}
			ordinal++
			digest := sha256.Sum256([]byte(part))
			id := uuid.NewSHA1(revision, []byte(strconvI(ordinal)))
			var pageValue, sectionValue any
			if page != nil {
				pageValue = *page
			}
			if section != nil {
				sectionValue = *section
			}
			rows = append(rows, []any{id, revision, ordinal, part, pageValue, sectionValue, hex.EncodeToString(digest[:])})
			if len(rows) > 20000 {
				return errors.New("CHUNK_LIMIT")
			}
		}
		return ctx.Err()
	}
	if strings.EqualFold(filepath.Ext(name), ".pdf") {
		e = ingestion.Parse(ctx, f.Name(), name, func(row ingestion.Row) error { page := row.Number; return emit(row.Cells[0].Raw, &page, nil) })
	} else {
		f.Seek(0, 0)
		reader := bufio.NewScanner(f)
		reader.Buffer(make([]byte, 4096), 1<<20)
		section := "Document"
		var part strings.Builder
		for reader.Scan() {
			line := reader.Text()
			if strings.HasPrefix(line, "#") {
				if part.Len() > 0 {
					e = emit(part.String(), nil, &section)
					part.Reset()
					if e != nil {
						break
					}
				}
				section = strings.TrimSpace(strings.TrimLeft(line, "#"))
			}
			part.WriteString(line + "\n")
			if part.Len() > 8000 {
				e = emit(part.String(), nil, &section)
				part.Reset()
				if e != nil {
					break
				}
			}
		}
		if e == nil {
			e = reader.Err()
		}
		if e == nil && part.Len() > 0 {
			e = emit(part.String(), nil, &section)
		}
	}
	if e != nil || len(rows) == 0 {
		code := "EXTRACTION_FAILED"
		if errors.Is(e, ingestion.ErrUnsupported) {
			code = "TEXT_PDF_REQUIRED"
		}
		return fail("extraction_failed", code)
	}
	return s.fenced(ctx, j, func(tx pgx.Tx) error {
		if !s.IAM.AllowedWithDB(ctx, tx, payload.ActorID, "platform.ai.knowledge.manage", nil, nil, nil) {
			return errors.New("AUTHORIZATION_REVOKED")
		}
		if _, e := tx.Exec(ctx, `DELETE FROM platform.knowledge_chunk WHERE source_revision_id=$1`, revision); e != nil {
			return e
		}
		if _, e := tx.CopyFrom(ctx, pgx.Identifier{"platform", "knowledge_chunk"}, []string{"chunk_id", "source_revision_id", "ordinal", "text", "page", "section", "content_hash"}, pgx.CopyFromRows(rows)); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `UPDATE platform.knowledge_source SET state='pending_review',failure_code=NULL,revision=revision+1 WHERE source_id=$1`, payload.SourceID)
		return e
	})
}
