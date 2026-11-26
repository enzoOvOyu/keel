package cmdb

import (
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	"net/http"
	"sort"
	"time"
)

// Only explicit reviewed endpoint names create planned ports. An unknown
// specification is retained as unknown, never inferred from a cable's speed.
func (s *Service) applySourceConnection(r *http.Request, tx pgx.Tx, evidence ports.ImportEvidence, project uuid.UUID, dep *uuid.UUID, endpoints []ports.SourceEndpoint) (ports.ImportResult, error) {
	out := ports.ImportResult{}
	if len(endpoints) != 2 || endpoints[0] == endpoints[1] {
		return out, iam.Invalid
	}
	owners := []uuid.UUID{endpoints[0].AssetID, endpoints[1].AssetID}
	sort.Slice(owners, func(i, j int) bool { return owners[i].String() < owners[j].String() })
	for _, owner := range owners {
		if _, err := s.authorize(r, tx, owner, "cmdb.assets.update"); err != nil {
			return out, err
		}
		var present bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND ci_id=$2 AND project_id=$3 AND ($4::uuid IS NULL OR deployment_id=$4) AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now())`, iam.Current(r).TenantID, owner, project, dep).Scan(&present); err != nil {
			return out, err
		}
		if !present {
			return out, iam.Missing
		}
		if _, err := tx.Exec(r.Context(), `SELECT ci_id FROM cmdb.ci WHERE ci_id=$1 FOR UPDATE`, owner); err != nil {
			return out, err
		}
	}
	ids := []uuid.UUID{}
	for _, ep := range endpoints {
		if ep.PortID != nil {
			var id uuid.UUID
			err := tx.QueryRow(r.Context(), `SELECT p.ci_id FROM cmdb.network_port_period p JOIN cmdb.ci c USING(tenant_id,ci_id)
 WHERE p.tenant_id=$1 AND p.owner_asset_id=$2 AND p.ci_id=$3 AND c.lifecycle_state<>'retired'
 AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()`, iam.Current(r).TenantID, ep.AssetID, ep.PortID).Scan(&id)
			if err == pgx.ErrNoRows {
				return out, iam.Missing
			}
			if err != nil {
				return out, err
			}
			ids = append(ids, id)
			continue
		}
		found := []uuid.UUID{}
		rows, err := tx.Query(r.Context(), `SELECT p.ci_id FROM cmdb.termination_point p JOIN cmdb.ci c USING(tenant_id,ci_id)
 WHERE p.tenant_id=$1 AND p.asset_id=$2 AND c.lifecycle_state<>'retired'
 AND (c.display_name=$3 OR EXISTS (
   SELECT 1 FROM cmdb.network_port_period n
   WHERE n.tenant_id=p.tenant_id AND n.ci_id=p.ci_id AND n.fact_state='planned' AND n.name=$3
   AND n.recorded_to IS NULL AND tstzrange(n.valid_from,n.valid_to,'[)') @> now()
 ))`, iam.Current(r).TenantID, ep.AssetID, ep.Name)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var id uuid.UUID
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return out, err
			}
			found = append(found, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		if len(found) > 1 {
			return out, failure(409, "CONNECTION_ENDPOINT_AMBIGUOUS", "Multiple endpoints have this source name")
		}
		if len(found) == 0 {
			now := time.Now().UTC()
			in := c.CmdbPortRecord{Name: ep.Name, PortKind: "unknown", SupportedSpeedBps: []int{}, FactState: "planned", ValidFrom: now, EvidenceRef: evidence.EvidenceIDs[0].String()}
			// Exact root-template matches enrich capability only. Never infer a
			// breakout/slot mapping or use cable speed as port capability.
			var templateKind string
			var speeds []int
			templateErr := tx.QueryRow(r.Context(), `SELECT pt.port_kind,pt.supported_speed_bps FROM cmdb.model_binding_period b JOIN cmdb.port_template pt ON pt.model_revision_id=b.model_revision_id WHERE b.tenant_id=$1 AND b.asset_id=$2 AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> now() AND pt.component_template_ref IS NULL AND pt.name=$3`, iam.Current(r).TenantID, ep.AssetID, ep.Name).Scan(&templateKind, &speeds)
			if templateErr == nil {
				in.PortKind = templateKind
				in.SupportedSpeedBps = speeds
			} else if templateErr != pgx.ErrNoRows {
				return out, templateErr
			}
			if _, err = s.applyEndpoint(r, tx, *iam.Current(r).TenantID, ep.AssetID, now, uuid.Nil, "port", ep.Name, nil, "planned", now, in.EvidenceRef, nil, nil, in); err != nil {
				return out, err
			}
			var id uuid.UUID
			if err = tx.QueryRow(r.Context(), `SELECT p.ci_id FROM cmdb.termination_point p JOIN cmdb.ci c USING(tenant_id,ci_id) WHERE p.tenant_id=$1 AND p.asset_id=$2 AND c.display_name=$3`, iam.Current(r).TenantID, ep.AssetID, ep.Name).Scan(&id); err != nil {
				return out, err
			}
			found = append(found, id)
			var revision int64
			if err = tx.QueryRow(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=now() WHERE ci_id=$1 RETURNING revision`, ep.AssetID).Scan(&revision); err != nil {
				return out, err
			}
			if err = s.change(r, tx, ep.AssetID, revision, "NetworkEndpointRecorded", []string{"network_endpoint"}); err != nil {
				return out, err
			}
		}
		ids = append(ids, found[0])
	}
	var existing uuid.UUID
	err := tx.QueryRow(r.Context(), `SELECT c.ci_id FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.connection_id=c.ci_id AND p.tenant_id=c.tenant_id WHERE c.tenant_id=$1 AND ((c.endpoint_a_id=$2 AND c.endpoint_b_id=$3) OR (c.endpoint_a_id=$3 AND c.endpoint_b_id=$2)) AND p.recorded_to IS NULL AND p.valid_to IS NULL AND p.fact_state='planned'`, iam.Current(r).TenantID, ids[0], ids[1]).Scan(&existing)
	if err != nil && err != pgx.ErrNoRows {
		return out, err
	}
	if err == pgx.ErrNoRows {
		in := c.CmdbConnectionCreate{ATerminationPointCiId: ids[0], ZTerminationPointCiId: ids[1], ConnectionType: "physical", FactState: "planned", ValidFrom: time.Now().UTC(), SourceRef: evidence.EvidenceIDs[0].String()}
		// Reuse the canonical connection command, including occupancy and temporal rules.
		out, err = s.ApplyImportRelation(r.Context(), tx, *iam.Current(r), evidence, project, dep, ports.ImportRelationPlan{Connection: &in, Revisions: map[string]int64{}})
		if err != nil {
			return out, err
		}
	}
	if existing != uuid.Nil {
		out.CIID = existing
		err = tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.ci WHERE ci_id=$1`, existing).Scan(&out.Revision)
		if err != nil {
			return out, err
		}
	}
	if out.Revisions == nil {
		out.Revisions = map[string]int64{}
	}
	for _, owner := range owners {
		var revision int64
		if err = tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.ci WHERE ci_id=$1`, owner).Scan(&revision); err != nil {
			return out, err
		}
		out.Revisions[owner.String()] = revision
	}
	return out, err
}
