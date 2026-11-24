package knowledge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	c "keel/services/api/internal/kickoffclient"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

func strconvI(v int) string { return strconv.Itoa(v) }
func (s *Service) listPacks(w http.ResponseWriter, r *http.Request) error {
	return s.page(w, r, `SELECT `+packJSON+`,p.revision_id::text FROM platform.knowledge_pack p WHERE ($1='' OR p.revision_id::text>$1) ORDER BY p.revision_id LIMIT $2`)
}
func (s *Service) getPack(w http.ResponseWriter, r *http.Request) error {
	id, e := iam.ID(r, "revision_id")
	if e != nil {
		return e
	}
	return s.one(w, r, 200, `SELECT `+packJSON+` FROM platform.knowledge_pack p WHERE p.revision_id=$1`, id)
}
func (s *Service) activePack(w http.ResponseWriter, r *http.Request) error {
	return s.one(w, r, 200, `SELECT `+packJSON+` FROM platform.knowledge_pack p JOIN platform.knowledge_active a USING(revision_id)`)
}
func (s *Service) createPack(w http.ResponseWriter, r *http.Request) error {
	var in c.KickoffKnowledgePackCreate
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if strings.TrimSpace(in.DisplayName) == "" || len(in.SourceRevisionIds) < 1 || len(in.SourceRevisionIds) > 200 || in.CanonicalSchemaVersion != "1.0.0" || in.RetrievalConfigRevision != "fts-trgm-v1" || in.RegressionDatasetRevision != "kickoff-reference-v1" || len(in.MappingRevisionIds) > 0 {
		return iam.Invalid
	}
	if len(in.RuleRevisionIds) != 1 || in.RuleRevisionIds[0] != "kickoff-normalize-v1" {
		return iam.Invalid
	}
	sort.Slice(in.SourceRevisionIds, func(i, j int) bool { return in.SourceRevisionIds[i].String() < in.SourceRevisionIds[j].String() })
	id, e := s.write(r, "pack_create", in, func(tx pgx.Tx) (uuid.UUID, error) {
		members := []any{}
		seen := map[uuid.UUID]bool{}
		for _, rev := range in.SourceRevisionIds {
			if seen[rev] {
				return uuid.Nil, iam.Invalid
			}
			seen[rev] = true
			var state, hash string
			if e := tx.QueryRow(r.Context(), `SELECT state,checksum FROM platform.knowledge_source WHERE source_revision_id=$1 FOR SHARE`, rev).Scan(&state, &hash); e != nil {
				return uuid.Nil, e
			}
			if state != "approved" {
				return uuid.Nil, conflict("SOURCE_NOT_APPROVED")
			}
			members = append(members, []any{rev, hash})
		}
		digest := sha256.Sum256(marshal([]any{members, in.CanonicalSchemaVersion, in.RuleRevisionIds, in.RetrievalConfigRevision, in.RegressionDatasetRevision}))
		id, _ := uuid.NewV7()
		job := uuid.New()
		if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.job(job_id,kind,idempotency_key,payload) VALUES($1,'knowledge_pack',$2,$3)`, job, id.String(), marshal(map[string]any{"revision_id": id, "actor_id": iam.Current(r).UserID})); e != nil {
			return id, e
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO platform.knowledge_pack(revision_id,display_name,source_revision_ids,canonical_schema_version,rule_revision_ids,mapping_revision_ids,retrieval_config_revision,regression_dataset_revision,content_hash,created_by,worker_job_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, id, in.DisplayName, in.SourceRevisionIds, in.CanonicalSchemaVersion, in.RuleRevisionIds, in.MappingRevisionIds, in.RetrievalConfigRevision, in.RegressionDatasetRevision, hex.EncodeToString(digest[:]), iam.Current(r).UserID, job)
		return id, e
	})
	if e != nil {
		return e
	}
	return s.one(w, r, 202, `SELECT `+packJSON+` FROM platform.knowledge_pack p WHERE revision_id=$1`, id)
}
func (s *Service) activate(w http.ResponseWriter, r *http.Request) error {
	id, e := iam.ID(r, "revision_id")
	if e != nil {
		return e
	}
	var in c.KickoffKnowledgeActivate
	if e = iam.Decode(r, &in); e != nil {
		return e
	}
	_, e = s.write(r, "activate", map[string]any{"id": id, "command": in}, func(tx pgx.Tx) (uuid.UUID, error) {
		var state string
		var sources []uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT state,source_revision_ids FROM platform.knowledge_pack WHERE revision_id=$1`, id).Scan(&state, &sources); e != nil {
			return id, e
		}
		if state != "passed" {
			return id, conflict("REGRESSION_NOT_PASSED")
		}
		for _, source := range sources {
			var state string
			if e := tx.QueryRow(r.Context(), `SELECT state FROM platform.knowledge_source WHERE source_revision_id=$1 FOR SHARE`, source).Scan(&state); e != nil {
				return id, e
			}
			if state != "approved" && state != "superseded" {
				return id, conflict("SOURCE_NOT_APPROVED")
			}
		}
		var old *uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT revision_id FROM platform.knowledge_active WHERE singleton FOR UPDATE`).Scan(&old); e != nil {
			return id, e
		}
		if (old == nil) != (in.ExpectedActiveRevisionId == nil) || (old != nil && *old != *in.ExpectedActiveRevisionId) {
			return id, iam.Conflict
		}
		_, e := tx.Exec(r.Context(), `UPDATE platform.knowledge_active SET revision_id=$1 WHERE singleton`, id)
		return id, e
	})
	if e != nil {
		return e
	}
	return s.one(w, r, 200, `SELECT `+packJSON+` FROM platform.knowledge_pack p WHERE revision_id=$1`, id)
}

type Filter struct {
	Publisher, Applicability, Domain, DocumentVersion string
	SourceRevisionID                                  *uuid.UUID
}

type RetrievedChunk struct {
	c.KickoffKnowledgeChunk
	Title, Publisher, CanonicalURL, DocumentVersion string
}

// Search only resolves exact pinned pack members that remain approved. No implicit latest or project corpus.
func (s *Service) Search(ctx context.Context, revision uuid.UUID, query string, filter Filter, limit int) ([]RetrievedChunk, error) {
	if limit < 1 || limit > 8 || len(query) > 500 || strings.TrimSpace(query) == "" {
		return nil, iam.Invalid
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT c.chunk_id,c.source_revision_id,c.text,c.page,c.section,c.content_hash,s.title,s.publisher,s.canonical_url,s.document_version FROM platform.knowledge_chunk c JOIN platform.knowledge_source s USING(source_revision_id) JOIN platform.knowledge_pack p ON c.source_revision_id=ANY(p.source_revision_ids) WHERE p.revision_id=$1 AND p.state IN ('regressing','passed') AND s.state IN ('approved','superseded') AND ($3='' OR s.publisher=$3) AND ($4='' OR s.applicability=$4) AND ($5='' OR $5=ANY(s.domain_tags)) AND ($7='' OR s.document_version=$7) AND ($8::uuid IS NULL OR s.source_revision_id=$8) AND (c.search_vector @@ websearch_to_tsquery('english',$2) OR c.text % $2 OR c.text ILIKE '%'||$2||'%') ORDER BY ts_rank_cd(c.search_vector,websearch_to_tsquery('english',$2))+similarity(c.text,$2) DESC,c.chunk_id LIMIT $6`, revision, query, filter.Publisher, filter.Applicability, filter.Domain, limit, filter.DocumentVersion, filter.SourceRevisionID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []RetrievedChunk{}
	for rows.Next() {
		var v RetrievedChunk
		if e = rows.Scan(&v.ChunkId, &v.SourceRevisionId, &v.Text, &v.Page, &v.Section, &v.ContentHash, &v.Title, &v.Publisher, &v.CanonicalURL, &v.DocumentVersion); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// These labeled retrieval probes cover reference topics, not hardware certification.
var regressionCases = []struct{ Title, Query, Expected string }{
	{"H200 Tensor", "SXM NVL", "NVL"}, {"DGX B300 User Guide", "power supply redundancy", "power"}, {"DGX B200 User Guide", "power supply redundancy", "power"}, {"DGX H100/H200 User Guide", "network ports", "port"}, {"Rack Scale", "NVLink compute tray", "tray"}, {"SN5000", "SN5610 ports", "SN5610"}, {"ConnectX-7", "GUID MAC", "MAC"}, {"QM97", "OSFP ports", "OSFP"}, {"Q32", "800 ports", "800"}, {"MIG", "MIG device UUID", "UUID"}, {"Data Center Design", "cooling airflow", "cooling"}, {"Transceivers", "OSFP QSFP112", "OSFP"},
}

func (s *Service) Build(ctx context.Context, j jobs.Job, _ func(json.RawMessage) error) error {
	var payload struct {
		Revision uuid.UUID `json:"revision_id"`
		Actor    uuid.UUID `json:"actor_id"`
	}
	if e := json.Unmarshal(j.Payload, &payload); e != nil {
		return e
	}
	started := false
	if e := s.fenced(ctx, j, func(tx pgx.Tx) error {
		tag, e := tx.Exec(ctx, `UPDATE platform.knowledge_pack SET state='regressing' WHERE revision_id=$1 AND worker_job_id=$2 AND state IN ('building','regressing')`, payload.Revision, j.ID)
		started = tag.RowsAffected() == 1
		return e
	}); e != nil {
		return e
	}
	if !started {
		return nil
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT s.source_revision_id,s.title,s.state FROM platform.knowledge_source s JOIN platform.knowledge_pack p ON s.source_revision_id=ANY(p.source_revision_ids) WHERE p.revision_id=$1`, payload.Revision)
	if e != nil {
		return e
	}
	type source struct {
		id           uuid.UUID
		title, state string
	}
	sources := []source{}
	for rows.Next() {
		var v source
		if e = rows.Scan(&v.id, &v.title, &v.state); e != nil {
			rows.Close()
			return e
		}
		sources = append(sources, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	passed := len(sources) > 0 && s.IAM.Allowed(ctx, payload.Actor, "platform.ai.knowledge.manage", nil, nil, nil)
	results := []map[string]any{}
	for _, source := range sources {
		covered := false
		for _, test := range regressionCases {
			if !strings.Contains(source.title, test.Title) {
				continue
			}
			covered = true
			chunks, e := s.Search(ctx, payload.Revision, test.Query, Filter{SourceRevisionID: &source.id}, 5)
			if e != nil {
				return e
			}
			hit := false
			for _, chunk := range chunks {
				if chunk.SourceRevisionId == source.id && strings.Contains(strings.ToLower(chunk.Text), strings.ToLower(test.Expected)) {
					hit = true
				}
			}
			passed = passed && hit && source.state == "approved"
			results = append(results, map[string]any{"source_revision_id": source.id, "query": test.Query, "passed": hit, "code": "LABELED_RETRIEVAL"})
			break
		}
		if !covered {
			// Approved official material is not restricted to a title whitelist.
			// Report content readiness separately; do not claim semantic probe coverage.
			var available bool
			if e := s.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM platform.knowledge_chunk WHERE source_revision_id=$1 AND length(btrim(text))>0 AND content_hash<>'')`, source.id).Scan(&available); e != nil {
				return e
			}
			passed = passed && available && source.state == "approved"
			results = append(results, map[string]any{"source_revision_id": source.id, "passed": available, "code": "APPROVED_CONTENT_READY", "semantic_probe_covered": false})
		}
	}
	state := "failed"
	if passed {
		state = "passed"
	}
	return s.fenced(ctx, j, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE platform.knowledge_pack SET state=$2,regression_results=$3 WHERE revision_id=$1`, payload.Revision, state, marshal(results))
		return e
	})
}

// ActiveRevision resolves a published pack once; callers pin it for the whole operation.
func (s *Service) ActiveRevision(ctx context.Context) (*uuid.UUID, error) {
	var id *uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT a.revision_id FROM platform.knowledge_active a LEFT JOIN platform.knowledge_pack p USING(revision_id) WHERE a.singleton AND (a.revision_id IS NULL OR p.state='passed')`).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return id, err
}

// SearchBatch retrieves bounded topic evidence in one round trip. The published pack
// and source approval checks are identical for every topic; project files are excluded.
func (s *Service) SearchBatch(ctx context.Context, revision uuid.UUID, queries []string) ([]RetrievedChunk, error) {
	return s.SearchVersionBatch(ctx, revision, queries, "")
}

// Consumers can pin the relevant vendor/NOS documentation without altering other tasks' retrieval.
func (s *Service) SearchVersionBatch(ctx context.Context, revision uuid.UUID, queries []string, version string, applicability ...string) ([]RetrievedChunk, error) {
	if len(queries) == 0 || len(queries) > 201 {
		return nil, iam.Invalid
	}
	rows, err := s.IAM.Pool.Query(ctx, `WITH candidates AS (
 SELECT q.ordinal,hit.* FROM unnest($2::text[]) WITH ORDINALITY q(query,ordinal) CROSS JOIN LATERAL (
 SELECT c.chunk_id,c.source_revision_id,c.text,c.page,c.section,c.content_hash,s.title,s.publisher,s.canonical_url,s.document_version,
 ts_rank_cd(c.search_vector,websearch_to_tsquery('english',q.query))+similarity(c.text,q.query) score,
 row_number() OVER(ORDER BY ts_rank_cd(c.search_vector,websearch_to_tsquery('english',q.query))+similarity(c.text,q.query) DESC,c.chunk_id) match_rank
 FROM platform.knowledge_chunk c JOIN platform.knowledge_source s USING(source_revision_id) JOIN platform.knowledge_pack p ON c.source_revision_id=ANY(p.source_revision_ids)
 WHERE p.revision_id=$1 AND p.state='passed' AND s.state IN ('approved','superseded')
 AND ($3='' OR strpos(lower(s.document_version),lower($3))>0)
 AND (coalesce(cardinality($4::text[]),0)=0 OR EXISTS(SELECT 1 FROM unnest($4::text[]) AS terms(term)
   WHERE strpos(lower(s.applicability),term)>0 OR strpos(lower(s.title),term)>0))
 AND (c.search_vector @@ websearch_to_tsquery('english',q.query) OR c.text % q.query OR c.text ILIKE '%'||q.query||'%')
 ORDER BY score DESC,c.chunk_id LIMIT 3
 ) hit
 ), dedup AS (SELECT DISTINCT ON(chunk_id) * FROM candidates ORDER BY chunk_id,match_rank,ordinal,score DESC)
 SELECT chunk_id,source_revision_id,text,page,section,content_hash,title,publisher,canonical_url,document_version
 FROM dedup ORDER BY match_rank,ordinal,score DESC,chunk_id LIMIT 12`, revision, queries, version, applicability)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RetrievedChunk{}
	for rows.Next() {
		var v RetrievedChunk
		if err = rows.Scan(&v.ChunkId, &v.SourceRevisionId, &v.Text, &v.Page, &v.Section, &v.ContentHash, &v.Title, &v.Publisher, &v.CanonicalURL, &v.DocumentVersion); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
