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

const endpointCommonJSON = `'ci_id',p.ci_id,'owner_asset_id',p.owner_asset_id,'component_id',p.component_id,'component_display_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=p.tenant_id AND ci_id=p.component_id),'name',p.name,'fact_state',p.fact_state,'provenance',p.provenance,'revision',p.revision,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to`
const portJSON = `jsonb_build_object(` + endpointCommonJSON + `,'port_id',p.ci_id,'port_kind',p.port_kind,'supported_speed_bps',p.supported_speed_bps,'configured_speed_bps',p.configured_speed_bps,'oper_speed_bps',p.oper_speed_bps,'ib_port_guid',p.ib_port_guid)||jsonb_strip_nulls(jsonb_build_object('planning_topology',p.planning_topology))`
const interfaceJSON = `jsonb_build_object(` + endpointCommonJSON + `,'interface_id',p.ci_id,'interface_kind',p.interface_kind,'network_purpose',p.network_purpose,'mac_address',p.mac_address::text,'port_id',p.port_id,'port_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=p.tenant_id AND ci_id=p.port_id))`

func (s *Service) listEndpoints(w http.ResponseWriter, r *http.Request) error {
	out, err := s.endpointPage(r, s.IAM.Pool)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) endpointPage(r *http.Request, db database.DBTX) (out map[string]any, err error) {
	asset, e := nonzeroID(r, "assetId")
	if e != nil {
		return out, e
	}
	scope, e := s.authorize(r, db, asset, "cmdb.assets.read")
	if e != nil {
		return out, e
	}
	table, projection := "network_port_period", portJSON
	if strings.HasSuffix(r.URL.Path, "/interfaces") {
		table, projection = "network_interface_period", interfaceJSON
	}
	state := r.URL.Query().Get("fact_state")
	if state != "" && state != "planned" && state != "expected" && state != "observed" && state != "verified" {
		return out, iam.Invalid
	}
	cursor, binding, limit, e := catalogCursor(r, "endpoint-layered:v2:"+table+":"+asset.String()+":"+state+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return out, e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return out, e
	}
	rows, e := db.Query(r.Context(), `SELECT `+projection+` FROM(SELECT DISTINCT ON(p.ci_id) p.* FROM cmdb.`+table+` p WHERE p.tenant_id=$1 AND p.owner_asset_id=$2 AND p.ci_id>$3 AND ($4='' OR p.fact_state=$4) AND tstzrange(p.valid_from,p.valid_to,'[)') @> $5::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $6::timestamptz ORDER BY p.ci_id,CASE p.fact_state WHEN 'observed' THEN 0 ELSE 1 END,p.revision DESC,p.period_id) p ORDER BY p.ci_id LIMIT $7`, scope.Tenant, asset, cursor.ID, state, valid, known, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	items := []json.RawMessage{}
	hasMore := false
	last := uuid.Nil
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if len(items) == limit {
			hasMore = true
			break
		}
		var id struct {
			CI uuid.UUID `json:"ci_id"`
		}
		if e = json.Unmarshal(raw, &id); e != nil {
			return out, e
		}
		last = id.CI
		items = append(items, raw)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	var next *string
	if hasMore {
		next = nextCatalogCursor(binding, hardwareTimeKey(valid, known), last)
	}
	out = map[string]any{"items": items, "next_cursor": next, "has_more": hasMore}
	return out, nil
}

func (s *Service) recordPort(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbPortRecord
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.PortKind) == "" || in.SupportedSpeedBps == nil || strings.TrimSpace(in.EvidenceRef) == "" || in.ValidFrom.IsZero() || (in.FactState != "planned" && in.FactState != "observed") {
		return iam.Invalid
	}
	for _, speed := range in.SupportedSpeedBps {
		if speed < 0 {
			return iam.Invalid
		}
	}
	return s.recordEndpoint(w, r, "port", in.Name, in.ComponentId, string(in.FactState), in.ValidFrom, in.EvidenceRef, in.IbPortGuid, nil, in)
}
func (s *Service) recordInterface(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbInterfaceRecord
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.InterfaceKind) == "" || strings.TrimSpace(in.NetworkPurpose) == "" || strings.TrimSpace(in.EvidenceRef) == "" || in.ValidFrom.IsZero() || (in.FactState != "planned" && in.FactState != "observed") {
		return iam.Invalid
	}
	if in.MacAddress != nil {
		key, e := NormalizeIdentity(contract.CmdbIdentityKey{Provider: "manual", EntityFamily: "interface", IdentifierType: "mac_address", IdentifierValue: *in.MacAddress})
		if e != nil {
			return failure(422, "INVALID_IDENTITY_VALUE", "Invalid interface MAC")
		}
		in.MacAddress = &key.IdentifierValue
	}
	return s.recordEndpoint(w, r, "interface", in.Name, in.ComponentId, string(in.FactState), in.ValidFrom, in.EvidenceRef, nil, in.MacAddress, in)
}
func (s *Service) recordEndpoint(w http.ResponseWriter, r *http.Request, kind, name string, component *uuid.UUID, state string, valid time.Time, evidence string, guid, mac *string, input any) error {
	var endpoint uuid.UUID
	var e error
	if r.Method == "PUT" {
		endpoint, e = nonzeroID(r, "endpointId")
		if e != nil {
			return e
		}
	}
	payload := struct {
		Endpoint uuid.UUID
		Input    any
	}{endpoint, input}
	return s.hardwareCommand(w, r, "NetworkEndpointRecorded", payload, func(tx pgx.Tx, tenant, asset uuid.UUID, known time.Time, _ int64) (any, error) {
		return s.applyEndpoint(r, tx, tenant, asset, known, endpoint, kind, name, component, state, valid, evidence, guid, mac, input)
	})
}
func (s *Service) endpointAlias(r *http.Request, tx pgx.Tx, tenant, id, scope uuid.UUID, family, kind string, value *string, valid, known time.Time, source string) error {
	provider := "manual"
	if observed, ok := networkObservationSource(r); ok {
		provider = string(observed.Provenance.SourceSystem)
	}
	if r.Context().Value(importEvidenceKey{}) != nil {
		provider = "kickoff"
	}
	// Preserve prior aliases when an explicit correction changes/clears the interface MAC.
	var oldID uuid.UUID
	var oldValue string
	var oldStart time.Time
	e := tx.QueryRow(r.Context(), `SELECT external_ref_id,normalized_value,valid_from FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type=$3 AND provider=$4 AND valid_to IS NULL AND recorded_to IS NULL`, tenant, id, kind, provider).Scan(&oldID, &oldValue, &oldStart)
	if e != nil && e != pgx.ErrNoRows {
		return e
	}
	if value != nil && *value == oldValue {
		return nil
	}
	if oldID != uuid.Nil {
		if !valid.After(oldStart) {
			return failure(409, "ENDPOINT_VALIDITY_CONFLICT", "Alias correction needs a newer effective time")
		}
		if _, e = tx.Exec(r.Context(), `UPDATE cmdb.external_ref SET recorded_to=$3 WHERE tenant_id=$1 AND external_ref_id=$2`, tenant, oldID, known); e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,valid_to,recorded_from,first_seen_at,last_seen_at,source_revision,verification_state,match_method) SELECT $3,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,$4,$5,first_seen_at,last_seen_at,source_revision,verification_state,match_method FROM cmdb.external_ref WHERE tenant_id=$1 AND external_ref_id=$2`, tenant, oldID, uuid.New(), valid, known)
		if e != nil {
			return e
		}
	}
	if value == nil {
		return nil
	}
	if provider == "provision" && kind == "mac_address" {
		var shared bool
		e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref
		 WHERE tenant_id=$1 AND ci_id<>$2 AND provider='provision' AND scope_ci_id=$3 AND identifier_type='mac_address'
		 AND normalized_value=$4 AND valid_to IS NULL AND recorded_to IS NULL)`, tenant, id, scope, *value).Scan(&shared)
		if e != nil || shared {
			// 可观察到多个接口使用同一 MAC，例如 Bond 成员。保留观察值但不确立独立别名。
			return e
		}
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,valid_from,recorded_from,first_seen_at,last_seen_at,source_revision,verification_state,match_method) VALUES($1,$2,$3,$11,$4,$5,$6,$6,$7,$8,$9,$8,$8,$10,'unverified','manual')`, uuid.New(), tenant, id, family, kind, *value, scope, valid, known, source, provider)
	return e
}

func endpointError(e error) error {
	var db *pgconn.PgError
	if errors.As(e, &db) && db.Code == "23514" {
		return failure(422, "ENDPOINT_SCOPE_INVALID", db.Message)
	}
	return e
}

const hcaPortJSON = `jsonb_build_object('relationship_id',ep.parent_relation_id,'from_ci_id',p.component_id,'to_ci_id',p.ci_id,'from_display_name',(SELECT display_name FROM cmdb.ci WHERE tenant_id=p.tenant_id AND ci_id=p.component_id),'to_display_name',p.name,'relationship_type','hca_port','direction','directed','attributes',jsonb_build_object('technology',p.port_kind),'fact_state',p.fact_state,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance)`

type planningPortTopologyKey struct{}

func (s *Service) applyEndpoint(r *http.Request, tx pgx.Tx, tenant, asset uuid.UUID, known time.Time, endpoint uuid.UUID, kind, name string, component *uuid.UUID, state string, valid time.Time, evidence string, guid, mac *string, input any) (any, error) {
	var e error
	table, projection := "network_port_period", portJSON
	if kind == "interface" {
		table, projection = "network_interface_period", interfaceJSON
	}

	valid = valid.Truncate(time.Microsecond)
	if valid.After(known) {
		return nil, failure(422, "ENDPOINT_TIME_INVALID", "Endpoint facts cannot start in the future")
	}
	if component != nil {
		if _, e = s.authorize(r, tx, *component, networkReadPermission(r)); e != nil {
			return nil, e
		}
	}
	scope := asset
	if component != nil {
		scope = *component
	}
	if guid != nil {
		key, err := NormalizeIdentity(contract.CmdbIdentityKey{Provider: "manual", EntityFamily: "port", IdentifierType: "ib_port_guid", IdentifierValue: *guid, ScopeCiId: &scope})
		if err != nil {
			return nil, failure(422, "INVALID_IDENTITY_VALUE", "Invalid IB Port GUID")
		}
		guid = &key.IdentifierValue
	}
	id := endpoint
	var oldPeriod uuid.UUID
	revision := int64(1)
	if id == uuid.Nil {
		id = uuid.New()
		if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name,lifecycle_state) VALUES($1,$2,$3,$4,'inventoried')`, id, tenant, kind, name); e != nil {
			return nil, e
		}
		if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.termination_point(tenant_id,ci_id,asset_id,component_id,endpoint_kind,ib_port_guid) VALUES($1,$2,CASE WHEN $4::uuid IS NULL THEN $3::uuid END,$4,$5,$6)`, tenant, id, asset, component, kind, guid); e != nil {
			return nil, e
		}
	} else {
		var owner *uuid.UUID
		var parent *uuid.UUID
		var existingKind string
		var oldGUID *string
		if e = tx.QueryRow(r.Context(), `SELECT asset_id,component_id,endpoint_kind,ib_port_guid FROM cmdb.termination_point WHERE tenant_id=$1 AND ci_id=$2`, tenant, id).Scan(&owner, &parent, &existingKind, &oldGUID); e != nil {
			return nil, e
		}
		sameParent := parent == nil && component == nil || parent != nil && component != nil && *parent == *component
		if oldGUID != nil && guid == nil {
			guid = oldGUID
		}
		sameGUID := oldGUID == nil || oldGUID != nil && guid != nil && *oldGUID == *guid
		if owner != nil && *owner != asset || existingKind != kind || !sameParent || !sameGUID {
			return nil, failure(422, "ENDPOINT_IDENTITY_IMMUTABLE", "Owner, component, kind and IB Port GUID belong to stable endpoint identity")
		}
		if oldGUID == nil && guid != nil {
			if _, e = tx.Exec(r.Context(), `UPDATE cmdb.termination_point SET ib_port_guid=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, id, guid); e != nil {
				return nil, e
			}
		}
		var oldStart time.Time
		var oldState string
		e = tx.QueryRow(r.Context(), `SELECT period_id,valid_from,fact_state,revision FROM cmdb.`+table+` WHERE tenant_id=$1 AND ci_id=$2 AND fact_state=$3 AND recorded_to IS NULL AND valid_to IS NULL FOR UPDATE`, tenant, id, state).Scan(&oldPeriod, &oldStart, &oldState, &revision)
		if e == pgx.ErrNoRows && state == "observed" {
			if e = tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2`, tenant, id).Scan(&revision); e != nil {
				return nil, e
			}
		} else if e != nil {
			return nil, e
		}
		if oldPeriod != uuid.Nil {
			if !valid.After(oldStart) || oldState != state {
				return nil, failure(409, "ENDPOINT_VALIDITY_CONFLICT", "Correction needs a newer effective time and the same fact layer")
			}
			revision++
			if _, e = tx.Exec(r.Context(), `UPDATE cmdb.`+table+` SET recorded_to=$3 WHERE tenant_id=$1 AND period_id=$2`, tenant, oldPeriod, known); e != nil {
				return nil, e
			}
			if kind == "port" {
				_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.network_port_period SELECT $3,tenant_id,ci_id,owner_asset_id,component_id,name,port_kind,ib_port_guid,supported_speed_bps,configured_speed_bps,oper_speed_bps,fact_state,revision,valid_from,$4,$5,NULL,provenance,planning_topology FROM cmdb.network_port_period WHERE tenant_id=$1 AND period_id=$2`, tenant, oldPeriod, uuid.New(), valid, known)
			} else {
				_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.network_interface_period SELECT $3,tenant_id,ci_id,owner_asset_id,component_id,name,interface_kind,network_purpose,mac_address,port_id,fact_state,revision,valid_from,$4,$5,NULL,provenance FROM cmdb.network_interface_period WHERE tenant_id=$1 AND period_id=$2`, tenant, oldPeriod, uuid.New(), valid, known)
			}
			if e != nil {
				return nil, endpointError(e)
			}
		}
		if oldPeriod == uuid.Nil {
			revision++
		}
		if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET display_name=$3,revision=$4,updated_at=$5 WHERE tenant_id=$1 AND ci_id=$2`, tenant, id, name, revision, known); e != nil {
			return nil, e
		}
	}
	prov := domainProvenance(r, known, evidence)
	var provenance []contract.CmdbProvenanceRef
	_ = json.Unmarshal(prov, &provenance)
	provenance[0].ObservedAt = valid
	prov, _ = json.Marshal(provenance)
	var raw []byte
	if kind == "port" {
		v := input.(contract.CmdbPortRecord)
		var planning json.RawMessage
		if spec, _ := r.Context().Value(planningPortTopologyKey{}).(*contract.CmdbPlannedPortTopology); spec != nil {
			planning, _ = json.Marshal(spec)
		}
		e = tx.QueryRow(r.Context(), `INSERT INTO cmdb.network_port_period AS p(period_id,tenant_id,ci_id,owner_asset_id,component_id,name,port_kind,ib_port_guid,supported_speed_bps,fact_state,revision,valid_from,recorded_from,provenance,configured_speed_bps,oper_speed_bps,planning_topology) VALUES($1,$2,$3,$4,$5,$6,$7,$14,$8,$9,$10,$11,$12,$13,(SELECT configured_speed_bps FROM cmdb.network_port_period WHERE period_id=$15),(SELECT oper_speed_bps FROM cmdb.network_port_period WHERE period_id=$15),coalesce($16::jsonb,(SELECT planning_topology FROM cmdb.network_port_period WHERE period_id=$15 AND fact_state=$9))) RETURNING `+projection, uuid.New(), tenant, id, asset, component, name, v.PortKind, v.SupportedSpeedBps, state, revision, valid, known, prov, guid, oldPeriod, planning).Scan(&raw)
	} else {
		v := input.(contract.CmdbInterfaceRecord)
		if v.PortId != nil {
			if _, e = s.authorize(r, tx, *v.PortId, networkReadPermission(r)); e != nil {
				return nil, e
			}
		}
		e = tx.QueryRow(r.Context(), `INSERT INTO cmdb.network_interface_period AS p(period_id,tenant_id,ci_id,owner_asset_id,component_id,name,interface_kind,network_purpose,mac_address,port_id,fact_state,revision,valid_from,recorded_from,provenance) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING `+projection, uuid.New(), tenant, id, asset, component, name, v.InterfaceKind, v.NetworkPurpose, mac, v.PortId, state, revision, valid, known, prov).Scan(&raw)
	}
	if e != nil {
		return nil, endpointError(e)
	}
	aliasType := "mac_address"
	aliasValue := mac
	aliasScope := asset
	if kind == "port" {
		aliasType = "ib_port_guid"
		aliasValue = guid
		aliasScope = scope
	}
	if e = s.endpointAlias(r, tx, tenant, id, aliasScope, kind, aliasType, aliasValue, valid, known, provenance[0].SourceRevisionId); e != nil {
		return nil, e
	}
	if e = s.componentChange(r, tx, id, revision, "NetworkEndpointRecorded", []string{"network_endpoint"}); e != nil {
		return nil, e
	}
	return map[string]any{"data": json.RawMessage(raw)}, nil
}
