package cmdb

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// Reconciliation is invoked only by the trusted domain bridge after a real Flow
// result is bound to the original CI. Browser bulk intake does not acquire this authority.
func (s *Service) materializeNetworkObservation(r *http.Request, tx pgx.Tx, item c.CmdbObservationItem) error {
	source, ok := networkObservationSource(r)
	if !ok {
		return iam.Denied
	}
	if item.ValueState != "VALUE" || item.FactState != "observed" {
		return iam.Invalid
	}
	tenant := *iam.Current(r).TenantID
	raw, _ := json.Marshal(item.Value)
	var known time.Time
	if e := tx.QueryRow(r.Context(), `SELECT transaction_timestamp()`).Scan(&known); e != nil {
		return e
	}
	prov := source.Provenance
	prov.ReceivedAt = known
	provenance, _ := json.Marshal([]c.CmdbProvenanceRef{prov})
	switch item.FieldPath {
	case "network.device_configuration":
		var value c.CmdbNetworkConfigurationObservation
		if json.Unmarshal(raw, &value) != nil {
			return iam.Invalid
		}
		return s.materializeNetworkConfiguration(r, tx, item.CiId, value.Configuration, item.ObservedAt, known, item.EvidenceRef, provenance)

	case "identity.external_ref":
		var key c.CmdbIdentityKey
		if json.Unmarshal(raw, &key) != nil {
			return iam.Invalid
		}
		key, e := NormalizeIdentity(key)
		if e != nil {
			return e
		}
		if key.IdentifierType != "serial_number" || key.ManufacturerId == nil {
			return iam.Invalid
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,manufacturer_id,valid_from,recorded_from,first_seen_at,last_seen_at,source_revision,verification_state,match_method) SELECT $1,$2,$3,'fabric',$4,'serial_number',$5,$5,$6,$7,$8,$7,$7,$9,'unverified','exact' WHERE NOT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$2 AND ci_id=$3 AND provider='fabric' AND identifier_type='serial_number' AND normalized_value=$5 AND manufacturer_id=$6 AND recorded_to IS NULL AND valid_to IS NULL)`, uuid.New(), tenant, item.CiId, key.EntityFamily, key.IdentifierValue, key.ManufacturerId, item.ObservedAt, known, prov.SourceRevisionId)
		return e
	case "network.switch_software":
		var value struct {
			Family  string `json:"software_family"`
			Version string `json:"version"`
		}
		if json.Unmarshal(raw, &value) != nil {
			return iam.Invalid
		}
		if e := closeNetworkPeriod(r, tx, "network_software_period", "asset_id", item.CiId, item.ObservedAt, known, " AND software_family=$5", value.Family); e != nil {
			return e
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_software_period(period_id,tenant_id,asset_id,software_family,version,valid_from,recorded_from,provenance) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, uuid.New(), tenant, item.CiId, value.Family, value.Version, item.ObservedAt, known, provenance)
		return e
	case "network.interface_state":
		var value c.CmdbInterfaceStateObservation
		if json.Unmarshal(raw, &value) != nil {
			return iam.Invalid
		}
		if value.ObservedCidrs != nil {
			for _, cidr := range *value.ObservedCidrs {
				if _, err := netip.ParsePrefix(cidr); err != nil {
					return iam.Invalid
				}
			}
		}
		if value.ObservedRoutes != nil {
			for _, route := range *value.ObservedRoutes {
				prefix, e := netip.ParsePrefix(route.Destination)
				if e != nil || (prefix.Addr().Is4()) != (route.Family == "ipv4") || len(route.Table) == 0 {
					return iam.Invalid
				}
				for _, raw := range []*string{route.Gateway, route.PreferredSource} {
					if raw != nil {
						if _, e := netip.ParseAddr(*raw); e != nil {
							return iam.Invalid
						}
					}
				}
			}
		}
		var owner uuid.UUID
		if e := tx.QueryRow(r.Context(), `SELECT owner_asset_id FROM cmdb.network_interface_period WHERE tenant_id=$1 AND ci_id=$2 AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL`, tenant, value.InterfaceId).Scan(&owner); e != nil {
			return e
		}
		if owner != item.CiId {
			return iam.Denied
		}
		if e := closeNetworkPeriod(r, tx, "network_interface_state_period", "interface_id", value.InterfaceId, item.ObservedAt, known, "", nil); e != nil {
			return e
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_interface_state_period(period_id,tenant_id,interface_id,mac_address,oper_state,oper_speed_bps,valid_from,recorded_from,provenance,observed_cidrs,observed_routes) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::text[]::inet[],$11)`, uuid.New(), tenant, value.InterfaceId, value.MacAddress, value.OperState, value.OperSpeedBps, item.ObservedAt, known, provenance, value.ObservedCidrs, value.ObservedRoutes)
		return e
	case "network.adjacency":
		var value struct {
			Local, Remote uuid.UUID
			Protocol      string
			ValidFrom     time.Time
			ValidTo       *time.Time
		}
		var wire struct {
			Local    uuid.UUID  `json:"local_port_id"`
			Remote   uuid.UUID  `json:"remote_port_id"`
			Protocol string     `json:"protocol"`
			From     time.Time  `json:"valid_from"`
			To       *time.Time `json:"valid_to"`
		}
		if json.Unmarshal(raw, &wire) != nil {
			return iam.Invalid
		}
		value.Local = wire.Local
		value.Remote = wire.Remote
		value.Protocol = wire.Protocol
		value.ValidFrom = wire.From
		value.ValidTo = wire.To
		// Each side is independently authorized. A neighbor never becomes a permanent Cable.
		for _, id := range []uuid.UUID{value.Local, value.Remote} {
			if e := s.observationCIInScope(r, tx, c.CmdbObservationBulkCreate{ProjectId: *iam.Current(r).ProjectID, DeploymentId: iam.Current(r).DeploymentID}, id); e != nil {
				return e
			}
		}
		var exists bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.network_adjacency_period WHERE tenant_id=$1 AND local_port_id=$2 AND remote_port_id=$3 AND protocol=$4 AND recorded_to IS NULL AND valid_to IS NULL)`, tenant, value.Local, value.Remote, value.Protocol).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return nil
		}
		_, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_adjacency_period(period_id,tenant_id,local_port_id,remote_port_id,protocol,valid_from,valid_to,recorded_from,provenance) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, uuid.New(), tenant, value.Local, value.Remote, value.Protocol, value.ValidFrom, value.ValidTo, known, provenance)
		return e
	}
	return failure(422, "NETWORK_FIELD_UNSUPPORTED", "This network field has no typed reconciliation adapter")
}

// Close both valid and knowledge periods while retaining the original content.
func closeNetworkPeriod(r *http.Request, tx pgx.Tx, table, key string, id uuid.UUID, at, known time.Time, extra string, param any) error {
	args := []any{iam.Current(r).TenantID, id, at, known}
	if extra != "" {
		args = append(args, param)
	}
	var before *time.Time
	e := tx.QueryRow(r.Context(), `SELECT min(valid_from) FROM cmdb.`+table+` WHERE tenant_id=$1 AND `+key+`=$2 AND valid_to IS NULL AND recorded_to IS NULL AND $3::timestamptz IS NOT NULL AND $4::timestamptz IS NOT NULL`+extra, args...).Scan(&before)
	if e != nil {
		return e
	}
	if before == nil {
		return nil
	}
	if !at.After(*before) {
		return failure(409, "OLDER_NETWORK_OBSERVATION", "A newer network fact already exists; preserve source order")
	}
	// History triggers permit only closing recorded_to; insert the old valid interval as a new knowledge version.
	var raw []byte
	e = tx.QueryRow(r.Context(), `UPDATE cmdb.`+table+` SET recorded_to=$4 WHERE tenant_id=$1 AND `+key+`=$2 AND valid_to IS NULL AND recorded_to IS NULL AND $3::timestamptz IS NOT NULL`+extra+` RETURNING to_jsonb(`+table+`)`, args...).Scan(&raw)
	if e != nil {
		return e
	}
	var row map[string]any
	if e = json.Unmarshal(raw, &row); e != nil {
		return e
	}
	row["period_id"] = uuid.New()
	row["valid_to"] = at
	row["recorded_from"] = known
	row["recorded_to"] = nil
	body, _ := json.Marshal(row)
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.`+table+` SELECT * FROM jsonb_populate_record(NULL::cmdb.`+table+`,$1::jsonb)`, body)
	return e
}
