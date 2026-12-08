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
 'planning_roce_version',p.planning_roce_version,'planning_network_group',p.planning_network_group,'planning_network_purpose',p.planning_network_purpose,
 'planning_optical_assembly',p.planning_optical_assembly,'planning_fabric_id',p.planning_fabric_id,'planning_fabric_type',p.planning_fabric_type,'planning_plane',p.planning_plane,'planning_rail',p.planning_rail,
 'planning_unit',p.planning_unit,'planning_compute_pod',p.planning_compute_pod,
 'planning_line_rate_bps',p.planning_line_rate_bps,'planning_endpoint_a_affinity',p.planning_endpoint_a_affinity,
 'planning_bond_id',p.planning_bond_id,'planning_bond_owner_id',p.planning_bond_owner_id,'planning_bond_member_count',p.planning_bond_member_count))`

type planningConnection struct {
	group, plane, rail, unit, pod, purpose, fabricType string
	bond, owner, fabricID                              *uuid.UUID
	count                                              *int
	lineRate                                           *int64
	affinity, assembly                                 json.RawMessage
	roceVersion                                        *int
}

func parsePlanningConnection(project uuid.UUID, deployment *uuid.UUID, fields map[string]string, a, b uuid.UUID, nameA, nameB string) (planningConnection, error) {
	group, plane, rail := fields["network.group"], fields["network.planning_plane"], fields["network.planning_rail"]
	purpose := fields["network.planning_usage"]
	if purpose == "" {
		purpose = fields["network.purpose"]
	}
	fabricType := fields["network.planning_family"]
	var fabricID *uuid.UUID
	if fabricType != "" {
		scope, _ := json.Marshal([]any{"fabric", deployment, group, fabricType, fields["network.technology"]})
		id := uuid.NewSHA1(project, scope)
		fabricID = &id
	}
	var assembly json.RawMessage
	if key := fields["expected.cable_assembly.key"]; key != "" {
		model, modelErr := uuid.Parse(fields["expected.cable_assembly.model_revision_id"])
		length, lengthErr := strconv.Atoi(fields["expected.cable_assembly.length_mm"])
		if modelErr != nil || lengthErr != nil || length <= 0 {
			return planningConnection{}, iam.Invalid
		}
		data := c.CmdbPlanningOpticalAssembly{AssemblyKey: key, ModelRevisionId: model, StandardLengthMm: length}
		if raw := fields["expected.cable_assembly.passive_path"]; raw != "" {
			var path c.CmdbPlannedOpticalPathSegment
			if fields["network.planning_source"] != "interactive" || json.Unmarshal([]byte(raw), &path) != nil ||
				len(path.PathKey) > 100 || path.PathKey == "" || path.Ordinal < 1 ||
				path.SegmentCount < 2 || path.SegmentCount > 5 || path.Ordinal > path.SegmentCount {
				return planningConnection{}, iam.Invalid
			}
			data.PassivePath = &path
		}
		assembly, _ = json.Marshal(data)
	}
	bondHost := fields["network.planning_bond_owner"]
	unit, pod := fields["network.planning_unit"], fields["network.compute_pod"]
	var lineRate *int64
	if raw := fields["network.planning_line_rate_bps"]; raw != "" {
		rate, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || rate <= 0 {
			return planningConnection{}, iam.Invalid
		}
		lineRate = &rate
	}
	var affinity json.RawMessage
	if raw := fields["network.planning_endpoint_a_affinity"]; raw != "" {
		var mapping c.CmdbPlanningGPUAffinity
		if err := json.Unmarshal([]byte(raw), &mapping); err != nil || mapping.ModelRevisionId == uuid.Nil ||
			mapping.GpuSlot < 0 || mapping.NicLabel == "" || mapping.SourceUrl == "" {
			return planningConnection{}, iam.Invalid
		}
		affinity, _ = json.Marshal(mapping)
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
			return planningConnection{}, failure(422, "PLANNED_BOND_OWNER_UNRESOLVED", "Planned bond owner does not resolve to one connection endpoint")
		}
		n, err := strconv.Atoi(fields["network.planning_bond_count"])
		if err != nil || n < 2 {
			return planningConnection{}, iam.Invalid
		}
		key := uuid.NewSHA1(project, []byte("storage-bond:"+id.String()+":"+group))
		owner, bond, count = &id, &key, &n
	}
	var roceVersion *int
	if explicit := fields["network.planning_roce_version"]; explicit != "" {
		if explicit != "2" {
			return planningConnection{}, iam.Invalid
		}
		v := 2
		roceVersion = &v
	} else if purpose == "roce" || purpose == "rocev2" {
		v := 2
		roceVersion = &v
	}
	return planningConnection{roceVersion: roceVersion, group: group, plane: plane, rail: rail, unit: unit, pod: pod, purpose: purpose, fabricType: fabricType,
		bond: bond, owner: owner, fabricID: fabricID, count: count, lineRate: lineRate, affinity: affinity, assembly: assembly}, nil
}

func (f planningConnection) args(prefix ...any) []any {
	return append(prefix, f.group, f.plane, f.rail, f.bond, f.owner, f.count, f.unit, f.pod, f.lineRate, f.affinity, f.purpose, f.assembly, f.fabricID, f.fabricType, f.roceVersion)
}

// Planning annotations belong to a physical connection period. Replanning
// corrects its knowledge interval while old snapshots keep their original facts.
func (s *Service) applyImportedConnectionPlanning(r *http.Request, tx pgx.Tx, project uuid.UUID, deployment *uuid.UUID, out ports.ImportResult, fields map[string]string, source uuid.UUID) (ports.ImportResult, error) {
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
	planning, err := parsePlanningConnection(project, deployment, fields, a, b, nameA, nameB)
	if err != nil {
		return out, err
	}
	var same bool
	var known time.Time
	if err := tx.QueryRow(r.Context(), `SELECT clock_timestamp(),
	  planning_network_group IS NOT DISTINCT FROM nullif($2::text,'') AND planning_plane IS NOT DISTINCT FROM nullif($3::text,'')
	  AND planning_rail IS NOT DISTINCT FROM nullif($4::text,'') AND planning_bond_id IS NOT DISTINCT FROM $5::uuid
	  AND planning_bond_owner_id IS NOT DISTINCT FROM $6::uuid AND planning_bond_member_count IS NOT DISTINCT FROM $7::integer
      AND planning_unit IS NOT DISTINCT FROM nullif($8::text,'') AND planning_compute_pod IS NOT DISTINCT FROM nullif($9::text,'')
      AND planning_line_rate_bps IS NOT DISTINCT FROM $10::bigint AND planning_endpoint_a_affinity IS NOT DISTINCT FROM $11::jsonb
      AND planning_network_purpose IS NOT DISTINCT FROM nullif($12::text,'') AND planning_optical_assembly IS NOT DISTINCT FROM $13::jsonb
      AND planning_fabric_id IS NOT DISTINCT FROM $14::uuid AND planning_fabric_type IS NOT DISTINCT FROM nullif($15::text,'')
	  AND planning_roce_version IS NOT DISTINCT FROM $16::smallint FROM cmdb.connection_period WHERE period_id=$1`, planning.args(period)...).Scan(&known, &same); err != nil || same {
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
       planning_unit,planning_compute_pod,planning_line_rate_bps,planning_endpoint_a_affinity,planning_network_purpose,planning_fabric_id,planning_fabric_type,planning_optical_assembly,planning_roce_version)
	  SELECT $2,tenant_id,connection_id,cable_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision+1,valid_from,valid_to,$3,provenance||$4::jsonb,
	    nullif($5::text,''),nullif($6::text,''),nullif($7::text,''),$8,$9,$10,nullif($11::text,''),nullif($12::text,''),$13,$14,nullif($15::text,''),$17,nullif($18::text,''),$16,$19
	  FROM cmdb.connection_period WHERE period_id=$1 RETURNING revision`, planning.args(period, uuid.New(), known, provenance)...).Scan(&revision); err != nil {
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
