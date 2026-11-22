package kickoff

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
)

func (s *Service) applyConnectionReview(r *http.Request, tx pgx.Tx, id, project uuid.UUID, dep *uuid.UUID, command uuid.UUID, in c.KickoffReconcileRequest) (c.KickoffReconcileResult, error) {
	ctx := r.Context()
	out := c.KickoffReconcileResult{CommandId: command}
	var affected []uuid.UUID
	var err error
	if decision := in.EndpointOwner; decision != nil {
		affected, err = bindEndpointOwner(r, tx, id, *decision)
	} else {
		affected, err = keepSourcePortPeer(r, tx, id, *in.KeepConnection)
	}
	if err != nil {
		return out, err
	}
	if len(affected) == 0 {
		return out, iam.Conflict
	}
	affected, err = sourceConnectionNeighborhood(ctx, tx, id, affected, nil)
	if err != nil {
		return out, err
	}
	records, err := s.refreshSourceConnectionNeighborhood(r, tx, id, affected)
	if err != nil {
		return out, err
	}
	if out.Ready, err = s.revalidateSourceConnections(r, tx, project, dep, records); err != nil {
		return out, err
	}
	out.Processed, out.NeedsInput = len(records), len(records)-out.Ready
	err = tx.QueryRow(ctx, `UPDATE kickoff.import_job SET review_revision=review_revision+1,revision=revision+1,updated_at=now()
 WHERE import_id=$1 RETURNING review_revision`, id).Scan(&out.ReviewRevision)
	return out, err
}

func (s *Service) refreshSourceConnectionNeighborhood(r *http.Request, tx pgx.Tx, id uuid.UUID, affected []uuid.UUID) ([]reviewCandidate, error) {
	if len(affected) == 0 {
		return nil, nil
	}
	ctx := r.Context()
	// Read the neighbors of the affected set as comparison context. Records
	// outside the affected set remain untouched, including frozen candidates.
	read, err := sourceConnectionNeighborhood(ctx, tx, id, affected, nil)
	if err != nil {
		return nil, err
	}
	if _, err = updateSourceConnectionEvidence(ctx, tx, id, read, affected); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+reviewColumns+` FROM kickoff.candidate
 WHERE import_id=$1 AND candidate_id=ANY($2) AND review_state IN ('suggested','needs_input')
 AND committed_at IS NULL AND issue_type<>'deferred' ORDER BY candidate_id FOR UPDATE`, id, affected)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (reviewCandidate, error) { return scanReview(row) })
}

func (s *Service) revalidateSourceConnections(r *http.Request, tx pgx.Tx, project uuid.UUID, dep *uuid.UUID, records []reviewCandidate) (int, error) {
	ctx := r.Context()
	var ready int
	ids := make([]uuid.UUID, 0, len(records))
	for batch := range slices.Chunk(records, importResolutionBatchSize) {
		if err := s.resolveCandidatesWithInventory(ctx, tx, *iam.Current(r), project, dep, batch); err != nil {
			return 0, err
		}
		for _, v := range batch {
			if err := saveResolution(ctx, tx, v); err != nil {
				return 0, err
			}
			ids = append(ids, v.ID)
			if v.State == "suggested" {
				ready++
			}
		}
	}
	if len(ids) > 0 {
		_, err := tx.Exec(ctx, `UPDATE kickoff.candidate SET revision=revision+1,semantic_suggestion=NULL WHERE candidate_id=ANY($1)`, ids)
		return ready, err
	}
	return ready, nil
}

func (s *Service) refreshSourceOwnerConnections(r *http.Request, tx pgx.Tx, project uuid.UUID, dep *uuid.UUID, v reviewCandidate) error {
	ids, err := sourceConnectionNeighborhood(r.Context(), tx, v.ImportID, nil, []uuid.UUID{v.ID})
	if err != nil {
		return err
	}
	records, err := s.refreshSourceConnectionNeighborhood(r, tx, v.ImportID, ids)
	if err != nil {
		return err
	}
	_, err = s.revalidateSourceConnections(r, tx, project, dep, records)
	return err
}

func bindEndpointOwner(r *http.Request, tx pgx.Tx, id uuid.UUID, in c.KickoffEndpointOwnerDecision) ([]uuid.UUID, error) {
	ctx := r.Context()
	var eligible bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.candidate c WHERE c.import_id=$1 AND c.candidate_id=$2 AND `+endpointOwnerEligibleSQL+`)`,
		id, in.DeviceCandidateId).Scan(&eligible)
	if err != nil {
		return nil, err
	}
	if !eligible {
		return nil, iam.Missing
	}
	rows, err := tx.Query(ctx, reviewImportCTE+`, selected AS MATERIALIZED (
 SELECT m.candidate_id,jsonb_object_agg(m.side||'.device_candidate_id',$3::text) owners,
   coalesce(jsonb_agg(f.value||jsonb_build_object('field_path','engineering.'||m.side||'.device_candidate_id',
     'normalized_value',$3::text,'resolution_rule_ref','human-endpoint-owner-v1')) FILTER (WHERE f.value IS NOT NULL),'[]') proof
 FROM source_owner_members m JOIN kickoff.candidate c USING(candidate_id)
 LEFT JOIN LATERAL jsonb_array_elements(c.content->'field_evidence') f(value) ON f.value->>'field_path' IN (m.side||'_device',m.side)
 WHERE m.group_id=$2 GROUP BY m.candidate_id
), audited AS (
 INSERT INTO kickoff.review_decision(decision_id,import_id,candidate_id,candidate_revision,actor_id,action,reason,evidence_refs,snapshot)
 SELECT gen_random_uuid(),c.import_id,c.candidate_id,c.revision,$4,'correct','Confirmed endpoint device',
    ARRAY(SELECT DISTINCT (f->>'project_evidence_ref')::uuid FROM jsonb_array_elements(m.proof) f WHERE f->>'project_evidence_ref' IS NOT NULL),
    jsonb_build_object('content',c.content,'endpoint_owner_group',$2,'device_candidate_id',$3::text)
 FROM selected m JOIN kickoff.candidate c USING(candidate_id)
)
 UPDATE kickoff.candidate c SET content=jsonb_set(
   jsonb_set(c.content,'{attributes,engineering}',coalesce(c.content#>'{attributes,engineering}','{}')||m.owners,true),
   '{field_evidence}',coalesce(c.content->'field_evidence','[]')||m.proof,true)
 FROM selected m WHERE c.candidate_id=m.candidate_id RETURNING c.candidate_id`, id, in.GroupId, in.DeviceCandidateId.String(), iam.Current(r).UserID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func keepSourcePortPeer(r *http.Request, tx pgx.Tx, id uuid.UUID, in c.KickoffPortPeerDecision) ([]uuid.UUID, error) {
	rows, err := tx.Query(r.Context(), reviewImportCTE+`, selected AS MATERIALIZED (
 SELECT c.candidate_id,c.import_id,c.revision,c.content FROM review_decision_members m JOIN kickoff.candidate c USING(candidate_id)
 WHERE m.group_id=$2 AND c.issue_type='SOURCE_PORT_MULTIPLE_PEERS'
), decisions AS (
 INSERT INTO kickoff.review_decision(decision_id,import_id,candidate_id,candidate_revision,actor_id,action,reason,evidence_refs,snapshot)
 SELECT gen_random_uuid(),import_id,candidate_id,revision,$4,CASE WHEN candidate_id=$3 THEN 'correct' ELSE 'reject' END,'Confirmed physical port peer',
    ARRAY(SELECT DISTINCT (f->>'project_evidence_ref')::uuid FROM jsonb_array_elements(content->'field_evidence') f WHERE f->>'project_evidence_ref' IS NOT NULL),
    jsonb_build_object('content',content,'port_peer_group',$2,'retained_candidate_id',$3)
 FROM selected WHERE EXISTS(SELECT 1 FROM selected kept WHERE kept.candidate_id=$3 AND
   (selected.candidate_id=$3 OR selected.content#>>'{attributes,engineering,connection.pair_key}' IS NULL OR
    selected.content#>>'{attributes,engineering,connection.pair_key}' IS DISTINCT FROM kept.content#>>'{attributes,engineering,connection.pair_key}'))
 RETURNING candidate_id,decision_id,action
), rejected AS (
 UPDATE kickoff.candidate c SET review_state='rejected',decision_id=d.decision_id,revision=revision+1
 FROM decisions d WHERE c.candidate_id=d.candidate_id AND d.action='reject' RETURNING c.candidate_id
)
 SELECT candidate_id FROM decisions`, id, in.GroupId, in.ConnectionCandidateId, iam.Current(r).UserID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func sourceConnectionNeighborhood(ctx context.Context, tx pgx.Tx, id uuid.UUID, seeds, owners []uuid.UUID) ([]uuid.UUID, error) {
	linked, err := relatedSourceConnections(ctx, tx, id, seeds)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `WITH links AS MATERIALIZED (
 SELECT c.candidate_id,e.a,e.a->'engineering' d FROM kickoff.candidate c
 CROSS JOIN LATERAL (SELECT c.content->'attributes' a) e
 WHERE c.import_id=$1 AND c.planning_generation_id IS NULL AND c.content->>'entity_type'='physical_connection'
 AND (c.review_state NOT IN('rejected','superseded') OR c.candidate_id=ANY($2::uuid[]))
 ), endpoints AS MATERIALIZED (
 SELECT candidate_id,lower(btrim(a->>(side||'_device'))) name,d->>(side||'.device_candidate_id') owner,
   btrim(a->>(side||'_port')) port,btrim(coalesce(d->>(side||'.slot'),'')) slot,
   btrim(coalesce(d->>(side||'.breakout_channel'),'')) channel
 FROM links CROSS JOIN unnest(ARRAY['endpoint_a','endpoint_b']) side
 ), requested_owners AS (
 SELECT c.candidate_id::text owner, unnest(ARRAY[lower(btrim(a->>'display_name')),
   lower(btrim(a#>>'{engineering,device.alias}')),lower(btrim(a#>>'{engineering,location.original_label}'))]) name
 FROM kickoff.candidate c CROSS JOIN LATERAL (SELECT c.content->'attributes' a) e
 WHERE c.import_id=$1 AND c.candidate_id=ANY($3::uuid[])
 ), keys AS (SELECT name,owner,port,slot,channel FROM endpoints WHERE candidate_id=ANY($2::uuid[]) AND port<>'')
 SELECT candidate_id FROM links WHERE candidate_id=ANY($2::uuid[])
 UNION SELECT e.candidate_id FROM endpoints e JOIN keys k USING(port,slot,channel)
   WHERE e.owner=k.owner OR e.name<>'' AND e.name=k.name
 UNION SELECT e.candidate_id FROM endpoints e JOIN requested_owners o ON e.owner=o.owner OR e.name<>'' AND e.name=o.name`, id, append(seeds, linked...), owners)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func relatedSourceConnections(ctx context.Context, tx pgx.Tx, id uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT p.value::uuid
 FROM kickoff.candidate c CROSS JOIN LATERAL (SELECT c.content#>'{attributes,engineering}' data) e
 CROSS JOIN LATERAL jsonb_array_elements_text(coalesce(e.data->'connection.conflict_members','[]')||
   coalesce(e.data->'connection.repeated_sources','[]')||
   CASE WHEN e.data ? 'connection.duplicate_of' THEN jsonb_build_array(e.data->'connection.duplicate_of') ELSE '[]' END) p(value)
 WHERE c.import_id=$1 AND c.candidate_id=ANY($2)`, id, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}
