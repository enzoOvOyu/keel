package cmdb

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
	"time"
)

const relationObservationJSON = `jsonb_build_object('observation_id',o.observation_id,'status',o.status,'resolution',coalesce(d.decision,'pending'),'assertion',o.assertion,'relation',CASE WHEN o.value_state='VALUE' THEN o.assertion->'value' END,'provenance',` + observationProvenance + `,'review_reason',d.reason)`
const relationObservationJoins = ` FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) JOIN cmdb.observation_producer p USING(producer_id) LEFT JOIN cmdb.relation_review d ON d.tenant_id=o.tenant_id AND d.observation_id=o.observation_id `
const hardwareRelationJSON = `jsonb_build_object('relationship_id',p.relationship_id,'from_ci_id',p.from_ci_id,'to_ci_id',p.to_ci_id,'from_display_name',(SELECT display_name FROM cmdb.ci c WHERE c.tenant_id=p.tenant_id AND c.ci_id=p.from_ci_id),'to_display_name',(SELECT display_name FROM cmdb.ci c WHERE c.tenant_id=p.tenant_id AND c.ci_id=p.to_ci_id),'relationship_type',p.relation_type,'direction',p.direction,'attributes',jsonb_build_object('technology',p.technology,'bandwidth_bps',p.bandwidth_bps),'fact_state',p.fact_state,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance)`

func (s *Service) relationObservations(w http.ResponseWriter, r *http.Request) error {
	ci, e := nonzeroID(r, "ciId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, ci, "cmdb.assets.read")
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "relation-observations:"+ci.String())
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+relationObservationJSON+relationObservationJoins+` WHERE o.tenant_id=$1 AND o.ci_id=$2 AND o.field_path='topology.relationship' AND o.observation_id>$3 ORDER BY o.observation_id LIMIT $4`, scope.Tenant, ci, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbRelationObservationPage{Items: []contract.CmdbRelationCandidate{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbRelationCandidate
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, "", out.Items[len(out.Items)-1].ObservationId)
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) reviewRelation(w http.ResponseWriter, r *http.Request) error {
	ci, e := nonzeroID(r, "ciId")
	if e != nil {
		return e
	}
	observation, e := nonzeroID(r, "observationId")
	if e != nil {
		return e
	}
	revision, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var in contract.CmdbRelationReviewCreate
	if iam.Decode(r, &in) != nil || (in.Decision != "accept" && in.Decision != "reject") || strings.TrimSpace(in.Reason) == "" || strings.TrimSpace(in.EvidenceRef) == "" {
		return iam.Invalid
	}
	if _, e = s.authorize(r, s.IAM.Pool, ci, "cmdb.assets.update"); e != nil {
		return e
	}
	payload := struct {
		CI, Observation uuid.UUID
		Revision        int64
		Input           contract.CmdbRelationReviewCreate
	}{ci, observation, revision, in}
	result, e := s.command(r, "cmdb.relation.review", payload, func(tx pgx.Tx, _ uuid.UUID) error {
		if _, e := s.authorize(r, tx, ci, "cmdb.assets.update"); e != nil {
			return e
		}
		var peer uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT (assertion->'value'->>'to_ci_id')::uuid FROM cmdb.fact_observation WHERE tenant_id=$1 AND observation_id=$2 AND ci_id=$3 AND field_path='topology.relationship'`, iam.Current(r).TenantID, observation, ci).Scan(&peer); e != nil {
			return e
		}
		_, e := s.authorize(r, tx, peer, "cmdb.assets.update")
		return e
	}, func(tx pgx.Tx) (commandResult, error) {
		tenant := *iam.Current(r).TenantID
		// Serialize graph edits before taking root/component locks; both endpoints are rechecked below.
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1::text||':hardware-relations',0))`, tenant.String()); e != nil {
			return commandResult{}, e
		}
		var roots []uuid.UUID
		e := tx.QueryRow(r.Context(), `SELECT array_agg(DISTINCT p.root_asset_id ORDER BY p.root_asset_id) FROM cmdb.fact_observation o JOIN cmdb.hardware_component_period p ON p.tenant_id=o.tenant_id AND p.ci_id IN((o.assertion->'value'->>'from_ci_id')::uuid,(o.assertion->'value'->>'to_ci_id')::uuid) WHERE o.tenant_id=$1 AND o.observation_id=$2 AND o.field_path='topology.relationship' AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()`, tenant, observation).Scan(&roots)
		if e != nil {
			return commandResult{}, e
		}
		for _, root := range roots {
			if _, e = tx.Exec(r.Context(), `SELECT ci_id FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, tenant, root); e != nil {
				return commandResult{}, e
			}
			if e = s.writeScope(r, tx, root); e != nil {
				return commandResult{}, e
			}
		}
		var current int64
		if e = tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, tenant, ci).Scan(&current); e != nil {
			return commandResult{}, e
		}
		if _, e = s.authorize(r, tx, ci, "cmdb.assets.update"); e != nil {
			return commandResult{}, e
		}
		if revision != current {
			return commandResult{}, failure(412, "REVISION_MISMATCH", "CI changed; refresh before reviewing")
		}
		var raw []byte
		var project uuid.UUID
		var deployment *uuid.UUID
		var enabled bool
		e = tx.QueryRow(r.Context(), `SELECT `+relationObservationJSON+`,p.project_id,p.deployment_id,p.enabled`+relationObservationJoins+` WHERE o.tenant_id=$1 AND o.ci_id=$2 AND o.observation_id=$3 AND o.field_path='topology.relationship' FOR SHARE OF p`, tenant, ci, observation).Scan(&raw, &project, &deployment, &enabled)
		if e != nil {
			return commandResult{}, e
		}
		if !enabled {
			return commandResult{}, failure(403, "OBSERVATION_PRODUCER_DISABLED", "Producer is disabled")
		}
		if e = s.observationCIInScope(r, tx, contract.CmdbObservationBulkCreate{ProjectId: project, DeploymentId: deployment}, ci); e != nil {
			return commandResult{}, e
		}
		var candidate contract.CmdbRelationCandidate
		if e = json.Unmarshal(raw, &candidate); e != nil {
			return commandResult{}, e
		}
		if candidate.Resolution != "pending" {
			return commandResult{}, failure(409, "RELATION_ALREADY_REVIEWED", "Observation has already been reviewed")
		}
		if candidate.Status != "candidate" || candidate.Relation == nil || candidate.Assertion.ValueState != "VALUE" {
			return commandResult{}, failure(409, "OBSERVATION_NOT_ACTIONABLE", "Only eligible relation candidates may be reviewed")
		}
		if in.EvidenceRef != candidate.Provenance.EvidenceRef {
			return commandResult{}, failure(422, "REVIEW_EVIDENCE_REQUIRED", "Reference the captured source evidence")
		}
		var known time.Time
		if e = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&known); e != nil {
			return commandResult{}, e
		}
		status := "rejected"
		next := revision
		if in.Decision == "accept" {
			if candidate.Provenance.AuthorityPolicyRevision != authorityRevision {
				return commandResult{}, failure(409, "POLICY_REVISION_MISMATCH", "Reconcile against the active field authority policy")
			}
			if candidate.Assertion.ObservedAt.After(known) {
				return commandResult{}, failure(422, "FUTURE_OBSERVATION", "Future snapshots cannot become current")
			}
			if candidate.Relation.FromCiId != ci {
				return commandResult{}, iam.Invalid
			}
			for _, endpoint := range []uuid.UUID{candidate.Relation.FromCiId, candidate.Relation.ToCiId} {
				if e = s.observationCIInScope(r, tx, contract.CmdbObservationBulkCreate{ProjectId: project, DeploymentId: deployment}, endpoint); e != nil {
					return commandResult{}, e
				}
			}
			if e = s.applyHardwareRelation(r, tx, tenant, observation, *candidate.Relation, candidate.Provenance, candidate.Assertion.ObservedAt, known); e != nil {
				return commandResult{}, e
			}

			var peerRevision int64
			if e = tx.QueryRow(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2 RETURNING revision`, tenant, candidate.Relation.ToCiId, known).Scan(&peerRevision); e != nil {
				return commandResult{}, e
			}
			if e = s.componentChange(r, tx, candidate.Relation.ToCiId, peerRevision, "HardwareRelationReconciled", []string{"relationships"}); e != nil {
				return commandResult{}, e
			}
			status = "accepted"
			next++
			if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, ci, known); e != nil {
				return commandResult{}, e
			}
			if e = s.componentChange(r, tx, ci, next, "HardwareRelationReconciled", []string{"relationships"}); e != nil {
				return commandResult{}, e
			}
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.relation_review(observation_id,tenant_id,ci_id,decision,reason,evidence_ref,actor_id,observed_at,recorded_at,ci_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, observation, tenant, ci, status, in.Reason, in.EvidenceRef, iam.Current(r).UserID, candidate.Assertion.ObservedAt, known, next)
		if e != nil {
			return commandResult{}, e
		}
		body, e := json.Marshal(contract.CmdbRelationReviewResponse{ObservationId: observation, Resolution: contract.CmdbRelationReviewResponseResolution(status), CiRevision: int(next)})
		return commandResult{ID: ci, Status: 200, Body: body}, e
	})
	if e != nil {
		return e
	}
	var out contract.CmdbRelationReviewResponse
	if e = json.Unmarshal(result.Body, &out); e != nil {
		return e
	}
	etag(w, int64(out.CiRevision))
	iam.JSON(w, 200, result.Body)
	return nil
}

func (s *Service) applyHardwareRelation(r *http.Request, tx pgx.Tx, tenant, observation uuid.UUID, in contract.CmdbRelationObservation, provenance contract.CmdbProvenanceRef, at, known time.Time) error {
	// PostgreSQL timestamptz stores microseconds; compare in the same precision.
	at = at.Truncate(time.Microsecond)
	in.ValidFrom = in.ValidFrom.Truncate(time.Microsecond)
	if in.ValidTo != nil {
		v := in.ValidTo.Truncate(time.Microsecond)
		in.ValidTo = &v
	}

	if in.FromCiId == in.ToCiId || in.FromCiId == uuid.Nil || in.ToCiId == uuid.Nil {
		return failure(422, "RELATION_ENDPOINT_INVALID", "Distinct physical endpoints are required")
	}
	if in.RelationType != "pcie_parent" && in.RelationType != "nvlink_connected_to" {
		return failure(422, "RELATION_TYPE_UNAVAILABLE", "This relation requires its dedicated domain implementation")
	}
	if in.ValidFrom.After(at) || in.ValidTo != nil && (!in.ValidTo.After(in.ValidFrom) || in.ValidTo.After(at)) {
		return failure(422, "RELATION_TIME_INVALID", "Observed validity must precede capture time; an explicit end must follow its start")
	}
	if in.RelationType == "nvlink_connected_to" && strings.Compare(in.FromCiId.String(), in.ToCiId.String()) > 0 {
		in.FromCiId, in.ToCiId = in.ToCiId, in.FromCiId
	}
	var id uuid.UUID
	e := tx.QueryRow(r.Context(), `SELECT relationship_id FROM cmdb.hardware_relation WHERE tenant_id=$1 AND from_ci_id=$2 AND to_ci_id=$3 AND relation_type=$4`, tenant, in.FromCiId, in.ToCiId, in.RelationType).Scan(&id)
	if e == pgx.ErrNoRows {
		id = uuid.New()
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.hardware_relation(tenant_id,relationship_id,from_ci_id,to_ci_id,relation_type) VALUES($1,$2,$3,$4,$5)`, tenant, id, in.FromCiId, in.ToCiId, in.RelationType)
	}
	if e != nil {
		return e
	}
	var oldID uuid.UUID
	var oldStart, oldObserved time.Time
	var oldEnd *time.Time
	var oldBandwidth *int
	e = tx.QueryRow(r.Context(), `SELECT period_id,valid_from,valid_to,observed_at,bandwidth_bps FROM cmdb.hardware_relation_period WHERE tenant_id=$1 AND relationship_id=$2 AND recorded_to IS NULL ORDER BY valid_from DESC LIMIT 1`, tenant, id).Scan(&oldID, &oldStart, &oldEnd, &oldObserved, &oldBandwidth)
	if e != nil && e != pgx.ErrNoRows {
		return e
	}
	if oldID != uuid.Nil {
		if !at.After(oldObserved) || in.ValidFrom.Before(oldStart) || oldEnd != nil && in.ValidFrom.Before(*oldEnd) {
			return failure(409, "RELATION_STALE_OBSERVATION", "Older or overlapping evidence cannot roll back canonical relations")
		}
		// 相同起点只允许显式关闭；属性改变从新的 valid_from 开始并保留旧事实。
		if in.ValidFrom.Equal(oldStart) && ((oldBandwidth == nil) != (in.BandwidthBps == nil) || oldBandwidth != nil && in.BandwidthBps != nil && *oldBandwidth != *in.BandwidthBps) {
			return failure(409, "RELATION_VALIDITY_CONFLICT", "Ending a relationship must preserve its existing attributes; changed attributes require a new validity start")
		}
		if in.ValidFrom.Equal(oldStart) && (in.ValidTo == nil || oldEnd != nil) {
			return failure(409, "RELATION_VALIDITY_CONFLICT", "Use a new validity start for changed facts, or an explicit end for closure")
		}
		if oldEnd == nil {
			if _, e = tx.Exec(r.Context(), `UPDATE cmdb.hardware_relation_period SET recorded_to=$3 WHERE tenant_id=$1 AND period_id=$2`, tenant, oldID, known); e != nil {
				return e
			}
			if in.ValidFrom.After(oldStart) {
				closureProvenance, _ := json.Marshal([]contract.CmdbProvenanceRef{provenance})
				_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.hardware_relation_period SELECT $3,tenant_id,relationship_id,from_ci_id,to_ci_id,relation_type,direction,technology,bandwidth_bps,fact_state,valid_from,$4,$5,NULL,$6,$7,provenance||$8::jsonb FROM cmdb.hardware_relation_period WHERE tenant_id=$1 AND period_id=$2`, tenant, oldID, uuid.New(), in.ValidFrom, known, at, observation, closureProvenance)
				if e != nil {
					return relationConstraintError(e)
				}
			}
		}
	}
	prov, _ := json.Marshal([]contract.CmdbProvenanceRef{provenance})
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.hardware_relation_period(period_id,tenant_id,relationship_id,from_ci_id,to_ci_id,relation_type,direction,technology,bandwidth_bps,fact_state,valid_from,valid_to,recorded_from,observed_at,observation_id,provenance) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'observed',$10,$11,$12,$13,$14,$15)`, uuid.New(), tenant, id, in.FromCiId, in.ToCiId, in.RelationType, in.Direction, in.Technology, in.BandwidthBps, in.ValidFrom, in.ValidTo, known, at, observation, prov)
	return relationConstraintError(e)
}
func relationConstraintError(e error) error {
	var db *pgconn.PgError
	if errors.As(e, &db) {
		if db.Code == "23514" {
			return failure(422, "RELATION_INVARIANT_VIOLATION", db.Message)
		}
		if db.Code == "23P01" {
			return failure(409, "RELATION_TEMPORAL_CONFLICT", "A PCIe parent or relationship already occupies this validity interval")
		}
	}
	return e
}
