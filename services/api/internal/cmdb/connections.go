package cmdb

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"net/http"
	"strings"
	"time"
)

const connectionJSON = `jsonb_build_object('connection_id',c.ci_id,'endpoint_a_id',c.endpoint_a_id,'endpoint_b_id',c.endpoint_b_id,'physical_port_a_id',c.physical_port_a_id,'physical_port_b_id',c.physical_port_b_id,'owner_asset_a_id',p.owner_asset_a_id,'owner_asset_b_id',p.owner_asset_b_id,'endpoint_a_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=c.tenant_id AND ci_id=c.endpoint_a_id),'endpoint_b_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=c.tenant_id AND ci_id=c.endpoint_b_id),'asset_a_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=c.tenant_id AND ci_id=p.owner_asset_a_id),'asset_b_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=c.tenant_id AND ci_id=p.owner_asset_b_id),'cable_id',c.cable_id,'connection_kind',c.connection_kind,'technology',c.technology,'fact_state',p.fact_state,'verification_state',` + connectionVerificationSQL + `,'revision',p.revision,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance)||` + connectionPlanningJSON

func (s *Service) listConnections(w http.ResponseWriter, r *http.Request) error {
	out, err := s.connectionPage(r, s.IAM.Pool)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) connectionPage(r *http.Request, db database.DBTX) (out contract.CmdbConnectionListResponse, err error) {
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	asset := uuid.Nil
	endpoint := uuid.Nil
	if v := r.URL.Query().Get("asset_id"); v != "" {
		asset, e = uuid.Parse(v)
		if e != nil {
			return out, iam.Invalid
		}
		if _, e = s.authorize(r, db, asset, "cmdb.assets.read"); e != nil {
			return out, e
		}
	}
	if r.PathValue("id") != "" {
		endpoint, e = nonzeroID(r, "id")
		if e != nil {
			return out, e
		}
		if _, e = s.authorize(r, db, endpoint, "cmdb.assets.read"); e != nil {
			return out, e
		}
	}
	state := r.URL.Query().Get("fact_state")
	if state != "" && state != "planned" && state != "observed" && state != "expected" && state != "verified" {
		return out, iam.Invalid
	}
	cursor, binding, limit, e := catalogCursor(r, "connections:"+asset.String()+":"+endpoint.String()+":"+state+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return out, e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return out, e
	}
	rows, e := db.Query(r.Context(), `SELECT `+connectionJSON+` FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.tenant_id=c.tenant_id AND p.connection_id=c.ci_id WHERE c.tenant_id=$1 AND c.ci_id>$6 AND ($7='00000000-0000-0000-0000-000000000000'::uuid OR $7 IN(p.owner_asset_a_id,p.owner_asset_b_id)) AND ($8='00000000-0000-0000-0000-000000000000'::uuid OR $8 IN(c.endpoint_a_id,c.endpoint_b_id,c.physical_port_a_id,c.physical_port_b_id)) AND ($9='' OR p.fact_state=$9) AND tstzrange(p.valid_from,p.valid_to,'[)') @> $10::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $11::timestamptz
 AND EXISTS(SELECT 1 FROM cmdb.ci endpoint WHERE endpoint.tenant_id=c.tenant_id AND endpoint.ci_id=c.endpoint_a_id AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=endpoint.ci_id AND `+visibleEndpointCI+`))
 AND EXISTS(SELECT 1 FROM cmdb.ci endpoint WHERE endpoint.tenant_id=c.tenant_id AND endpoint.ci_id=c.endpoint_b_id AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=endpoint.ci_id AND `+visibleEndpointCI+`))
 AND (c.cable_id IS NULL OR EXISTS(SELECT 1 FROM cmdb.ci cable WHERE cable.ci_id=c.cable_id AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=cable.ci_id AND `+directVisibleCI+`))) ORDER BY c.ci_id LIMIT $12`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, cursor.ID, asset, endpoint, state, valid, known, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	out = contract.CmdbConnectionListResponse{Items: []contract.CmdbConnection{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbConnection
		if e = json.Unmarshal(raw, &item); e != nil {
			return out, e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].ConnectionId)
	}
	return out, nil
}

type connectionEndpoint struct {
	ID, Port, Asset    uuid.UUID
	Technology         string
	LegacyPlanningPort *contract.CmdbPortRecord
}

func (s *Service) resolveConnectionEndpoint(r *http.Request, tx pgx.Tx, id uuid.UUID, state contract.CmdbFactState, valid, known time.Time) (connectionEndpoint, error) {
	out := connectionEndpoint{ID: id}
	var legacy []byte
	if _, e := s.authorize(r, tx, id, "cmdb.assets.update"); e != nil {
		return out, e
	}
	e := tx.QueryRow(r.Context(), `WITH endpoint AS MATERIALIZED (
 SELECT ci_id,endpoint_kind FROM cmdb.termination_point WHERE tenant_id=$1 AND ci_id=$2
 ), interface_history AS MATERIALIZED (
 SELECT port_id,valid_from,valid_to,recorded_from,recorded_to FROM cmdb.network_interface_period WHERE tenant_id=$1 AND ci_id=$2 AND fact_state=$5
 ), backing AS MATERIALIZED (
 SELECT ci_id AS port_id FROM endpoint WHERE endpoint_kind='port'
 UNION ALL
 SELECT i.port_id FROM endpoint e CROSS JOIN interface_history i WHERE e.endpoint_kind='interface'
 AND tstzrange(i.valid_from,i.valid_to,'[)') @> $3::timestamptz AND tstzrange(i.recorded_from,i.recorded_to,'[)') @> $4::timestamptz
 ), port_history AS MATERIALIZED (
 SELECT p.* FROM backing b JOIN cmdb.network_port_period p ON p.tenant_id=$1 AND p.ci_id=b.port_id
 )
 SELECT p.ci_id,p.owner_asset_id,p.port_kind,CASE WHEN p.port_kind='physical' AND p.fact_state='planned' THEN to_jsonb(p) END
 FROM port_history p
 WHERE p.fact_state=$5 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $3::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $4::timestamptz`, iam.Current(r).TenantID, id, valid, known, state).Scan(&out.Port, &out.Asset, &out.Technology, &legacy)
	if e == pgx.ErrNoRows {
		return out, failure(422, "CONNECTION_PORT_REQUIRED", "Physical connection needs an evidenced backing port at this time")
	}
	if e == nil && len(legacy) > 0 {
		var port contract.CmdbPortRecord
		if e = json.Unmarshal(legacy, &port); e != nil {
			return out, e
		}
		out.LegacyPlanningPort = &port
		out.Technology = "unknown"
	}

	return out, e
}
func (s *Service) connectionScope(r *http.Request, tx pgx.Tx, roots []uuid.UUID) error {
	if _, e := tx.Exec(r.Context(), `SELECT ci_id FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=ANY($2::uuid[]) ORDER BY ci_id FOR UPDATE`, iam.Current(r).TenantID, roots); e != nil {
		return e
	}
	for _, root := range roots {
		if _, e := s.authorize(r, tx, root, "cmdb.assets.update"); e != nil {
			return e
		}
		if e := s.writeScope(r, tx, root); e != nil {
			return e
		}
	}
	var count int
	e := tx.QueryRow(r.Context(), `SELECT count(DISTINCT project_id) FROM (SELECT authorization_project_id project_id FROM cmdb.pending_asset_access WHERE tenant_id=$1 AND ci_id=ANY($2::uuid[]) AND consumed_at IS NULL UNION ALL SELECT project_id FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND ci_id=ANY($2::uuid[]) AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()) scopes`, iam.Current(r).TenantID, roots).Scan(&count)
	if e != nil {
		return e
	}
	if count != 1 {
		return failure(409, "CONNECTION_SCOPE_REQUIRED", "Both endpoints require the same authorized project; cross-project sharing is not enabled")
	}
	return nil
}
func (s *Service) createConnection(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbConnectionCreate
	if iam.Decode(r, &in) != nil || in.ATerminationPointCiId == uuid.Nil || in.ZTerminationPointCiId == uuid.Nil || in.ATerminationPointCiId == in.ZTerminationPointCiId || in.ConnectionType != "physical" || (in.FactState != "planned" && in.FactState != "observed") || strings.TrimSpace(in.SourceRef) == "" || in.ValidFrom.IsZero() || in.Attributes != nil && len(*in.Attributes) > 0 {
		return iam.Invalid
	}
	auth := func(tx pgx.Tx, _ uuid.UUID) error {
		for _, id := range []uuid.UUID{in.ATerminationPointCiId, in.ZTerminationPointCiId} {
			if _, e := s.authorize(r, tx, id, "cmdb.assets.update"); e != nil {
				return e
			}
		}
		if in.CableCiId != nil {
			_, e := s.authorize(r, tx, *in.CableCiId, "cmdb.assets.update")
			return e
		}
		return nil
	}
	result, e := s.command(r, "PhysicalConnectionRecorded", in, auth, func(tx pgx.Tx) (commandResult, error) {
		return s.applyConnection(r, tx, in)
	})
	if e != nil {
		return e
	}
	etag(w, 1)
	iam.JSON(w, result.Status, result.Body)
	return nil
}
func (s *Service) closeConnection(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "connectionId")
	if e != nil {
		return e
	}
	revision, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var in contract.CmdbConnectionClose
	if iam.Decode(r, &in) != nil || in.ValidTo.IsZero() || strings.TrimSpace(in.EvidenceRef) == "" {
		return iam.Invalid
	}
	auth := func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.authorize(r, tx, id, "cmdb.assets.update"); return e }
	result, e := s.command(r, "PhysicalConnectionEnded", struct {
		ID       uuid.UUID
		Revision int64
		Input    contract.CmdbConnectionClose
	}{id, revision, in}, auth, func(tx pgx.Tx) (commandResult, error) {
		return s.applyConnectionClose(r, tx, id, revision, in)
	})
	if e != nil {
		return e
	}
	etag(w, revision+1)
	iam.JSON(w, 200, result.Body)
	return nil
}
func connectionError(e error) error {
	var db *pgconn.PgError
	if errors.As(e, &db) {
		if db.Code == "23514" {
			return failure(422, "CONNECTION_ENDPOINT_INVALID", db.Message)
		}
		if db.Code == "23P01" {
			return failure(409, "CONNECTION_PORT_OCCUPIED", "A physical port or cable is already occupied in this fact layer and time interval")
		}
	}
	return e
}

const connectionRelationJSON = `jsonb_build_object('relationship_id',link.ci_id,'from_ci_id',link.endpoint_a_id,'to_ci_id',link.endpoint_b_id,'from_display_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=link.tenant_id AND ci_id=link.endpoint_a_id),'to_display_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=link.tenant_id AND ci_id=link.endpoint_b_id),'relationship_type','connected_to','direction','bidirectional','attributes',jsonb_build_object('technology',link.technology,'cable_id',link.cable_id,'verification_state',` + connectionVerificationSQL + `),'fact_state',p.fact_state,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance)`

func (s *Service) applyConnection(r *http.Request, tx pgx.Tx, in contract.CmdbConnectionCreate) (commandResult, error) {
	return s.recordConnection(r, tx, uuid.New(), in, nil)
}

type planningConnectionInput struct {
	project    uuid.UUID
	deployment *uuid.UUID
	fields     map[string]string
}

func (s *Service) recordConnection(r *http.Request, tx pgx.Tx, id uuid.UUID, in contract.CmdbConnectionCreate, planning *planningConnectionInput) (commandResult, error) {
	tenant := *iam.Current(r).TenantID
	var known time.Time
	if e := tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&known); e != nil {
		return commandResult{}, e
	}
	valid := in.ValidFrom.Truncate(time.Microsecond)
	if valid.After(known) {
		return commandResult{}, failure(422, "CONNECTION_TIME_INVALID", "Connection effective time cannot be in the future")
	}
	a, e := s.resolveConnectionEndpoint(r, tx, in.ATerminationPointCiId, in.FactState, valid, known)
	if e != nil {
		return commandResult{}, e
	}
	b, e := s.resolveConnectionEndpoint(r, tx, in.ZTerminationPointCiId, in.FactState, valid, known)
	if e != nil {
		return commandResult{}, e
	}
	roots := []uuid.UUID{a.Asset, b.Asset}
	if in.CableCiId != nil {
		roots = append(roots, *in.CableCiId)
	}
	if e = s.connectionScope(r, tx, roots); e != nil {
		return commandResult{}, e
	}
	// Refresh knowledge after root locks: endpoint mapping corrections use the same root lock.
	if e = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&known); e != nil {
		return commandResult{}, e
	}
	if a, e = s.resolveConnectionEndpoint(r, tx, a.ID, in.FactState, valid, known); e != nil {
		return commandResult{}, e
	}
	if b, e = s.resolveConnectionEndpoint(r, tx, b.ID, in.FactState, valid, known); e != nil {
		return commandResult{}, e
	}
	// Older planning output confused generic template kind "physical" with the
	// port's technology. Correct only that planning value via the existing period
	// writer, preserving identity, capability, history and evidence. No observed
	// data or actual hardware mapping is changed.
	if in.FactState == "planned" {
		for _, ep := range []*connectionEndpoint{&a, &b} {
			if ep.LegacyPlanningPort == nil {
				continue
			}
			port := *ep.LegacyPlanningPort
			port.PortKind = "unknown"
			if _, e = s.applyEndpoint(r, tx, tenant, ep.Asset, known, ep.Port, "port", port.Name, port.ComponentId, "planned", valid, in.SourceRef, port.IbPortGuid, nil, port); e != nil {
				return commandResult{}, e
			}
			ep.Technology = "unknown"
		}
	}

	technology := a.Technology
	if in.FactState == "planned" && (a.Technology == "unknown" || b.Technology == "unknown") {
		technology = "unknown"
	}
	period := uuid.New()
	if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name,lifecycle_state) VALUES($1,$2,'connection','Physical connection','inventoried')`, id, tenant); e != nil {
		return commandResult{}, e
	}
	if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.physical_connection(tenant_id,ci_id,endpoint_a_id,endpoint_b_id,physical_port_a_id,physical_port_b_id,cable_id,connection_kind,technology) VALUES($1,$2,$3,$4,$5,$6,$7,'physical',$8)`, tenant, id, a.ID, b.ID, a.Port, b.Port, in.CableCiId, technology); e != nil {
		return commandResult{}, connectionError(e)
	}
	prov := domainProvenance(r, known, in.SourceRef)
	var evidence []contract.CmdbProvenanceRef
	_ = json.Unmarshal(prov, &evidence)
	evidence[0].ObservedAt = valid
	prov, _ = json.Marshal(evidence)
	fields := planningConnection{}
	changed := []string{"connection"}
	if planning != nil {
		var nameA, nameB string
		if planning.fields["network.planning_bond_owner"] != "" {
			if err := tx.QueryRow(r.Context(), `SELECT a.display_name,b.display_name
 FROM cmdb.ci a JOIN cmdb.ci b ON b.tenant_id=a.tenant_id AND b.ci_id=$3
 WHERE a.tenant_id=$1 AND a.ci_id=$2`, tenant, a.Asset, b.Asset).Scan(&nameA, &nameB); err != nil {
				return commandResult{}, err
			}
		}
		fields, e = parsePlanningConnection(planning.project, planning.deployment, planning.fields, a.Asset, b.Asset, nameA, nameB)
		if e != nil {
			return commandResult{}, e
		}
		changed = append(changed, "connection_planning")
	}
	if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.connection_period
 (period_id,tenant_id,connection_id,cable_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision,valid_from,recorded_from,provenance,
  planning_network_group,planning_plane,planning_rail,planning_bond_id,planning_bond_owner_id,planning_bond_member_count,
  planning_unit,planning_compute_pod,planning_line_rate_bps,planning_endpoint_a_affinity,planning_network_purpose,planning_optical_assembly,planning_fabric_id,planning_fabric_type,planning_roce_version)
 VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,$9,$10,nullif($11::text,''),nullif($12::text,''),nullif($13::text,''),$14,$15,$16,
  nullif($17::text,''),nullif($18::text,''),$19,$20,nullif($21::text,''),$22,$23,nullif($24::text,''),$25)`,
		fields.args(period, tenant, id, in.CableCiId, a.Asset, b.Asset, in.FactState, valid, known, prov)...); e != nil {
		return commandResult{}, connectionError(e)
	}
	if e = s.componentChange(r, tx, id, 1, "PhysicalConnectionRecorded", changed); e != nil {
		return commandResult{}, e
	}
	var raw []byte
	e = tx.QueryRow(r.Context(), `SELECT jsonb_build_object('data',`+connectionJSON+`) FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.tenant_id=c.tenant_id AND p.connection_id=c.ci_id WHERE p.period_id=$1`, period).Scan(&raw)
	return commandResult{ID: id, Body: raw, Status: 201}, e
}

func (s *Service) applyConnectionClose(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, in contract.CmdbConnectionClose) (commandResult, error) {
	auth := func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.authorize(r, tx, id, "cmdb.assets.update"); return e }

	if e := auth(tx, id); e != nil {
		return commandResult{}, e
	}
	tenant := *iam.Current(r).TenantID
	var rootA, rootB uuid.UUID
	var cable *uuid.UUID
	if e := tx.QueryRow(r.Context(), `SELECT owner_asset_a_id,owner_asset_b_id,cable_id FROM cmdb.connection_period WHERE tenant_id=$1 AND connection_id=$2 AND recorded_to IS NULL ORDER BY revision DESC LIMIT 1`, tenant, id).Scan(&rootA, &rootB, &cable); e != nil {
		return commandResult{}, e
	}
	roots := []uuid.UUID{rootA, rootB}
	if cable != nil {
		roots = append(roots, *cable)
	}
	if e := s.connectionScope(r, tx, roots); e != nil {
		return commandResult{}, e
	}
	var period uuid.UUID
	var start, known time.Time
	var end *time.Time
	var current int64
	if e := tx.QueryRow(r.Context(), `SELECT period_id,valid_from,valid_to,revision,clock_timestamp() FROM cmdb.connection_period WHERE tenant_id=$1 AND connection_id=$2 AND recorded_to IS NULL ORDER BY revision DESC LIMIT 1 FOR UPDATE`, tenant, id).Scan(&period, &start, &end, &current, &known); e != nil {
		return commandResult{}, e
	}
	if current != revision {
		return commandResult{}, failure(412, "REVISION_MISMATCH", "Refresh the connection before ending it")
	}
	if end != nil {
		return commandResult{}, failure(409, "CONNECTION_ALREADY_ENDED", "Connection has already ended")
	}
	to := in.ValidTo.Truncate(time.Microsecond)
	if !to.After(start) || to.After(known) {
		return commandResult{}, failure(422, "CONNECTION_TIME_INVALID", "End must follow start and cannot be in the future")
	}
	if _, e := tx.Exec(r.Context(), `UPDATE cmdb.connection_period SET recorded_to=$3 WHERE tenant_id=$1 AND period_id=$2`, tenant, period, known); e != nil {
		return commandResult{}, e
	}
	next := uuid.New()
	prov := domainProvenance(r, known, in.EvidenceRef)
	if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.connection_period
 (period_id,tenant_id,connection_id,cable_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision,valid_from,valid_to,recorded_from,recorded_to,provenance,
 planning_network_group,planning_plane,planning_rail,planning_bond_id,planning_bond_owner_id,planning_bond_member_count,planning_unit,planning_compute_pod,
 planning_line_rate_bps,planning_endpoint_a_affinity,planning_network_purpose,planning_fabric_id,planning_fabric_type,planning_optical_assembly,planning_roce_version)
 SELECT $3,tenant_id,connection_id,cable_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision+1,valid_from,$4,$5,NULL,provenance||$6::jsonb,planning_network_group,planning_plane,planning_rail,planning_bond_id,planning_bond_owner_id,planning_bond_member_count,planning_unit,planning_compute_pod,planning_line_rate_bps,planning_endpoint_a_affinity,planning_network_purpose,planning_fabric_id,planning_fabric_type,planning_optical_assembly,planning_roce_version FROM cmdb.connection_period WHERE tenant_id=$1 AND period_id=$2`, tenant, period, next, to, known, prov); e != nil {
		return commandResult{}, connectionError(e)
	}
	if _, e := tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, id, known); e != nil {
		return commandResult{}, e
	}
	if e := s.componentChange(r, tx, id, revision+1, "PhysicalConnectionEnded", []string{"connection"}); e != nil {
		return commandResult{}, e
	}
	var raw []byte
	e := tx.QueryRow(r.Context(), `SELECT jsonb_build_object('data',`+connectionJSON+`) FROM cmdb.physical_connection c JOIN cmdb.connection_period p ON p.tenant_id=c.tenant_id AND p.connection_id=c.ci_id WHERE p.period_id=$1`, next).Scan(&raw)
	return commandResult{ID: id, Body: raw, Status: 200}, e
}
