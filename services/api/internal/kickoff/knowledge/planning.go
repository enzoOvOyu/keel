package knowledge

import (
	"context"

	"github.com/google/uuid"
)

// PlanningSource is approved source metadata, not another engineering catalog.
type PlanningSource struct {
	Revision                  uuid.UUID
	URL, Title, Applicability string
}

// A reviewed index can cite an approved local original by canonical URL and
// SHA-256. The original stays outside model context. The first two published
// indexes predate that pairing and remain valid for their pinned drafts.
const reviewedEngineeringIndex = `(s.publisher='Keel engineering' AND (
 EXISTS (SELECT 1 FROM platform.knowledge_source original
    JOIN platform.knowledge_chunk intro ON intro.source_revision_id=s.source_revision_id AND intro.ordinal=1
    WHERE original.canonical_url=s.canonical_url AND original.mime_type='application/pdf'
      AND original.publisher='NVIDIA' AND original.state IN ('approved','superseded')
      AND strpos(intro.text,original.checksum)>0)
 OR (s.canonical_url='https://partners.nvidia.com/DocumentDetails?DocID=1151654'
     AND s.checksum IN ('b7c606d03df537c2890388065c22a532d9c4b3734f936cd1374da60628126119','db2a4690a74db81273064bdbf8ceaaa2cf2a8ce6f7fe7ab18725891101ea3c3f'))))`

const vastEngineeringSource = `(s.publisher='VAST Data' AND s.canonical_url IN (
 'https://www.vastdata.com/whitepaper',
 'https://www.vastdata.com/resources/forms/white-papers/architecting-the-ai-data-center-with-vast-ai-os-for-nvidia-dgx-b300-superpod',
 'https://www.vastdata.com/resources/forms/white-papers/ncp-high-performance-storage-reference-design-for-nvidia-gb200-and-gb300'))`

func (s *Service) PlanningSources(ctx context.Context, pack uuid.UUID) ([]PlanningSource, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT s.source_revision_id,s.canonical_url,s.title,s.applicability
 FROM platform.knowledge_source s JOIN platform.knowledge_pack p ON s.source_revision_id=ANY(p.source_revision_ids)
 WHERE p.revision_id=$1 AND p.state='passed' AND s.state IN ('approved','superseded') AND (s.publisher IN ('NVIDIA','DDN') OR (s.publisher='Cisco'
 AND s.canonical_url='https://www.cisco.com/c/en/us/products/collateral/data-center-networking/vr-nvl72-cra.html')
 OR `+vastEngineeringSource+` OR `+reviewedEngineeringIndex+`) ORDER BY s.canonical_url,s.source_revision_id`, pack)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanningSource{}
	for rows.Next() {
		var v PlanningSource
		if err = rows.Scan(&v.Revision, &v.URL, &v.Title, &v.Applicability); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type PlanningQuery struct {
	Source      uuid.UUID `json:"source"`
	Query       string    `json:"query"`
	Topic       string    `json:"topic"`
	Synopsis    string    `json:"synopsis,omitempty"`
	OriginalSHA string    `json:"original_sha,omitempty"`
	Page        int       `json:"page,omitempty"`
	Section     string    `json:"section,omitempty"`
	Anchor      string    `json:"anchor,omitempty"`
}
type PlanningChunk struct {
	RetrievedChunk
	Topic            string
	OriginalChunkID  *uuid.UUID
	OriginalRevision *uuid.UUID
}

// Query all exact sources/topics in one round trip, using the existing indexes.
// A shared GPU word in an unrelated manual cannot expand the source allowlist.
func (s *Service) PlanningSearch(ctx context.Context, pack uuid.UUID, queries []PlanningQuery) ([]PlanningChunk, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT COALESCE(c.chunk_id,original.chunk_id),s.source_revision_id,COALESCE(c.text,q.section || chr(10) || q.synopsis),COALESCE(q.page,c.page),COALESCE(c.section,q.section),COALESCE(c.content_hash,s.checksum),s.title,s.publisher,s.canonical_url,s.document_version,q.topic,original.chunk_id,original.source_revision_id
 FROM jsonb_to_recordset($2::jsonb) AS q(source uuid,query text,topic text,original_sha text,page integer,section text,anchor text,synopsis text)
 JOIN platform.knowledge_source s ON s.source_revision_id=q.source
 JOIN platform.knowledge_pack p ON p.revision_id=$1 AND s.source_revision_id=ANY(p.source_revision_ids)
 LEFT JOIN LATERAL (SELECT c.* FROM platform.knowledge_chunk c
 WHERE c.source_revision_id=q.source AND ((q.page IS NULL AND c.search_vector @@ websearch_to_tsquery('english',q.query)) OR (q.page IS NOT NULL AND c.section=q.section))
 ORDER BY ts_rank_cd(c.search_vector,websearch_to_tsquery('english',q.query)) DESC,c.ordinal LIMIT 2) c ON true
 LEFT JOIN LATERAL (
   SELECT oc.chunk_id,oc.source_revision_id FROM platform.knowledge_source os
   JOIN platform.knowledge_chunk oc ON oc.source_revision_id=os.source_revision_id
   WHERE q.page IS NOT NULL AND os.checksum=q.original_sha AND os.canonical_url=s.canonical_url
    AND os.mime_type='application/pdf' AND os.state IN ('approved','superseded') AND oc.page=q.page
    AND strpos(lower(oc.text),lower(q.anchor))>0
   ORDER BY os.source_revision_id,oc.ordinal LIMIT 1
 ) original ON true
 WHERE (c.chunk_id IS NOT NULL OR (q.synopsis IS NOT NULL AND original.chunk_id IS NOT NULL)) AND (q.page IS NULL OR original.chunk_id IS NOT NULL) AND p.state='passed' AND s.state IN ('approved','superseded')
   AND (s.publisher='NVIDIA' OR (s.publisher='DDN' AND q.topic='dedicated_storage') OR (`+vastEngineeringSource+` AND q.topic='dedicated_storage') OR
     (s.publisher='Cisco' AND s.canonical_url='https://www.cisco.com/c/en/us/products/collateral/data-center-networking/vr-nvl72-cra.html')
     OR `+reviewedEngineeringIndex+`)
 ORDER BY q.topic,s.canonical_url,c.ordinal`, pack, marshal(queries))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanningChunk{}
	for rows.Next() {
		var v PlanningChunk
		if err = rows.Scan(&v.ChunkId, &v.SourceRevisionId, &v.Text, &v.Page, &v.Section, &v.ContentHash, &v.Title, &v.Publisher, &v.CanonicalURL, &v.DocumentVersion, &v.Topic, &v.OriginalChunkID, &v.OriginalRevision); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
