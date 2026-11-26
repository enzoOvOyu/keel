package cmdb

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

const connectionPlanningJSON = `jsonb_strip_nulls(jsonb_build_object(
 'planning_network_group',p.planning_network_group,'planning_plane',p.planning_plane,'planning_rail',p.planning_rail,
 'planning_unit',p.planning_unit,'planning_compute_pod',p.planning_compute_pod,
 'planning_line_rate_bps',p.planning_line_rate_bps,'planning_endpoint_a_affinity',p.planning_endpoint_a_affinity,
 'planning_bond_id',p.planning_bond_id,'planning_bond_owner_id',p.planning_bond_owner_id,'planning_bond_member_count',p.planning_bond_member_count))`

// Planning annotations belong to a physical connection period. Replanning
// corrects its knowledge interval while old snapshots keep their original facts.
func (s *Service) applyImportedConnectionPlanning(r *http.Request, tx pgx.Tx, project uuid.UUID, out ports.ImportResult, fields map[string]string, source uuid.UUID) (ports.ImportResult, error) {
	group, plane, rail := fields["network.group"], fields["network.planning_plane"], fields["network.planning_rail"]
	bondHost := fields["network.planning_bond_owner"]
	unit, pod := fields["network.planning_unit"], fields["network.compute_pod"]
	var lineRate *int64
	if raw := fields["network.planning_line_rate_bps"]; raw != "" {
		rate, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || rate <= 0 {
			return out, iam.Invalid
		}
		lineRate = &rate
	}
	var affinity json.RawMessage
	if raw := fields["network.planning_endpoint_a_affinity"]; raw != "" {
		var mapping c.CmdbPlanningGPUAffinity
		if err := json.Unmarshal([]byte(raw), &mapping); err != nil || mapping.ModelRevisionId == uuid.Nil ||
			mapping.GpuSlot < 0 || mapping.NicLabel == "" || mapping.SourceUrl == "" {
			return out, iam.Invalid
		}
		affinity, _ = json.Marshal(mapping)
	}
	var a, b, period uuid.UUID
	var nameA, nameB string
	tenant := *iam.Current(r).TenantID
	if err := tx.QueryRow(r.Context(), `SELECT p.period_id,p.owner_asset_a_id,p.owner_asset_b_id,a.display_name,b.display_name
	  FROM cmdb.connection_period p
	  JOIN cmdb.ci a ON a.tenant_id=p.tenant_id AND a.ci_id=p.owner_asset_a_id
	  JOIN cmdb.ci b ON b.tenant_id=p.tenant_id AND b.ci_id=p.owner_asset_b_id
	  WHERE p.tenant_id=$1 AND p.connection_id=$2 AND p.fact_state='planned'
	    AND p.recorded_to IS NULL AND p.valid_to IS NULL FOR UPDATE OF p`, tenant, out.CIID).
		Scan(&period, &a, &b, &nameA, &nameB); err != nil {
		return out, err
	}
	var bond, owner *uuid.UUID
	var count *int
	if bondHost != "" {
		var id uuid.UUID
		switch {
		case bondHost == nameA && bondHost != nameB:
			id = a
		case bondHost == nameB && bondHost != nameA:
			id = b
		default:
			return out, failure(422, "PLANNED_BOND_OWNER_UNRESOLVED", "Planned bond owner does not resolve to one connection endpoint")
		}
		n, err := strconv.Atoi(fields["network.planning_bond_count"])
		if err != nil || n < 2 {
			return out, iam.Invalid
		}
		key := uuid.NewSHA1(project, []byte("storage-bond:"+id.String()+":"+group))
		owner, bond, count = &id, &key, &n
	}
	var same bool
	var known time.Time
	if err := tx.QueryRow(r.Context(), `SELECT clock_timestamp(),
	  planning_network_group IS NOT DISTINCT FROM nullif($2::text,'') AND planning_plane IS NOT DISTINCT FROM nullif($3::text,'')
	  AND planning_rail IS NOT DISTINCT FROM nullif($4::text,'') AND planning_bond_id IS NOT DISTINCT FROM $5::uuid
	  AND planning_bond_owner_id IS NOT DISTINCT FROM $6::uuid AND planning_bond_member_count IS NOT DISTINCT FROM $7::integer
      AND planning_unit IS NOT DISTINCT FROM nullif($8::text,'') AND planning_compute_pod IS NOT DISTINCT FROM nullif($9::text,'')
      AND planning_line_rate_bps IS NOT DISTINCT FROM $10::bigint AND planning_endpoint_a_affinity IS NOT DISTINCT FROM $11::jsonb
	  FROM cmdb.connection_period WHERE period_id=$1`, period, group, plane, rail, bond, owner, count, unit, pod, lineRate, affinity).Scan(&known, &same); err != nil || same {
		return out, err
	}
	if _, err := tx.Exec(r.Context(), `UPDATE cmdb.connection_period SET recorded_to=$2 WHERE period_id=$1`, period, known); err != nil {
		return out, err
	}
	provenance := domainProvenance(r, known, source.String())
	var revision int64
	if err := tx.QueryRow(r.Context(), `INSERT INTO cmdb.connection_period
	  (period_id,tenant_id,connection_id,cable_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision,valid_from,valid_to,recorded_from,provenance,
	   planning_network_group,planning_plane,planning_rail,planning_bond_id,planning_bond_owner_id,planning_bond_member_count,
       planning_unit,planning_compute_pod,planning_line_rate_bps,planning_endpoint_a_affinity)
	  SELECT $2,tenant_id,connection_id,cable_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision+1,valid_from,valid_to,$3,provenance||$4::jsonb,
	    nullif($5::text,''),nullif($6::text,''),nullif($7::text,''),$8,$9,$10,nullif($11::text,''),nullif($12::text,''),$13,$14
	  FROM cmdb.connection_period WHERE period_id=$1 RETURNING revision`, period, uuid.New(), known, provenance, group, plane, rail, bond, owner, count, unit, pod, lineRate, affinity).Scan(&revision); err != nil {
		return out, connectionError(err)
	}
	if _, err := tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=$2,updated_at=$3 WHERE ci_id=$1`, out.CIID, revision, known); err != nil {
		return out, err
	}
	if err := s.componentChange(r, tx, out.CIID, revision, "ConnectionPlanningRecorded", []string{"connection_planning"}); err != nil {
		return out, err
	}
	out.Revision = revision
	out.Revisions[out.CIID.String()] = revision
	return out, nil
}
