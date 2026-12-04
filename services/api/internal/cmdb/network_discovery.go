package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

// These are in-process owner commands composed from canonical endpoint records,
// not a parallel HTTP DTO or an asset registry owned by Fabric.
type NetworkDiscovery struct {
	Source                        *c.CmdbProvenanceRef
	Configuration                 *c.CmdbNetworkConfiguration
	ConfigurationPlanningRevision uuid.UUID `json:"configuration_planning_revision,omitzero"`

	AssetID, ExecutionID                               uuid.UUID
	ObservedAt                                         time.Time
	CollectorVersion, Manufacturer, Serial, NOSVersion string
	CumulusPanelPorts                                  bool `json:"cumulus_panel_ports,omitempty"`
	Endpoints                                          []NetworkDiscoveredEndpoint
	Neighbors                                          []NetworkDiscoveredNeighbor
}
type NetworkDiscoveredEndpoint struct {
	Interface    c.CmdbInterfaceRecord
	PhysicalPort *c.CmdbPortRecord
	OperState    string
	OperSpeedBPS *int64
}
type NetworkDiscoveredNeighbor struct{ LocalName, RemoteChassis, RemotePort, Protocol string }
type NetworkDiscoveryResult struct {
	FactCount  int
	Warnings   []string
	Historical bool
}
type networkDiscoveryKey struct{}
type hostIPPlanKey struct{}
type networkDiscoverySource struct {
	Provenance       c.CmdbProvenanceRef
	planningRevision uuid.UUID
	collector        string
}

func networkWritePermission(r *http.Request) string {
	if r.Context().Value(networkDiscoveryKey{}) != nil {
		return "fabric.configure"
	}
	return "cmdb.assets.update"
}
func networkReadPermission(r *http.Request) string {
	if r.Context().Value(networkDiscoveryKey{}) != nil || r.Context().Value(hostIPPlanKey{}) != nil {
		return "cmdb.assets.read"
	}
	return "cmdb.assets.update"
}

func (s *Service) CheckNetworkDiscovery(ctx context.Context, p iam.Principal, asset uuid.UUID, manufacturer, serial string) error {
	if p.ProjectID == nil {
		return iam.Denied
	}
	r := importContext(ctx, &p)
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "fabric.configure", false); e != nil {
		return e
	}
	if _, e := s.authorize(r, s.IAM.Pool, asset, "cmdb.assets.read"); e != nil {
		return e
	}
	return s.checkNetworkIdentity(r, s.IAM.Pool, asset, manufacturer, serial)
}
func (s *Service) checkNetworkIdentity(r *http.Request, db database.DBTX, asset uuid.UUID, manufacturer, serial string) error {
	p := iam.Current(r)
	var member bool
	if e := db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND project_id=$2 AND ci_id=$3 AND ($4::uuid IS NULL OR deployment_id=$4) AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now())`, p.TenantID, p.ProjectID, asset, p.DeploymentID).Scan(&member); e != nil {
		return e
	}
	if !member {
		return iam.Missing
	}
	// The operator-selected target provides the original CI; never resolve assets by hostname.
	// A contradictory existing SN is a real identity conflict, not a request to recreate the device.
	serial = strings.TrimSpace(serial)
	if serial == "" {
		return nil
	}
	var mismatch bool
	e := db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type='serial_number' AND normalized_value<>$3 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()) OR EXISTS(SELECT 1 FROM cmdb.external_ref x JOIN cmdb.manufacturer m USING(manufacturer_id) WHERE x.tenant_id=$1 AND x.ci_id<>$2 AND x.entity_family=(SELECT asset_type FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2) AND x.identifier_type='serial_number' AND x.normalized_value=$3 AND lower(m.name)=lower($4) AND x.recorded_to IS NULL AND tstzrange(x.valid_from,x.valid_to,'[)') @> now())`, p.TenantID, asset, serial, manufacturer).Scan(&mismatch)
	if e != nil {
		return e
	}
	if mismatch {
		return failure(409, "DISCOVERY_IDENTITY_CONFLICT", "Collected serial conflicts with the original CI or another registered device")
	}
	return nil
}
func (s *Service) ApplyNetworkDiscovery(ctx context.Context, p iam.Principal, key string, in NetworkDiscovery) (out NetworkDiscoveryResult, err error) {
	if p.ProjectID == nil || in.AssetID == uuid.Nil || (in.ExecutionID == uuid.Nil && in.Source == nil) || in.ObservedAt.IsZero() || in.CollectorVersion == "" {
		return out, iam.Invalid
	}
	// PostgreSQL timestamps have microsecond precision. Use the same value for
	// binary parameters and JSON history clones to avoid a rounding overlap.
	in.ObservedAt = in.ObservedAt.UTC().Truncate(time.Microsecond)
	r := importContext(ctx, &p)
	r.Header.Set("Idempotency-Key", key)
	evidence := "keel://flows/executions/" + in.ExecutionID.String() + "/devices/" + in.AssetID.String()
	prov := c.CmdbProvenanceRef{SourceSystem: "fabric", SourceRevisionId: in.ExecutionID.String(), CollectorId: networkPtr("fabric.switch_collect.v1"), CollectorVersion: &in.CollectorVersion, EvidenceRef: evidence, ObservedAt: in.ObservedAt, ReceivedAt: time.Now().UTC(), AuthorityPolicyRevision: authorityRevision}
	if in.Source != nil {
		prov = *in.Source
		if prov.SourceSystem != "fabric" || prov.CollectorId == nil || prov.CollectorVersion == nil || prov.SourceRevisionId == "" || prov.EvidenceRef == "" {
			return out, iam.Invalid
		}
		prov.ObservedAt = in.ObservedAt
		prov.ReceivedAt = time.Now().UTC()
		prov.AuthorityPolicyRevision = authorityRevision
		evidence = prov.EvidenceRef
	}
	if in.Configuration != nil {
		prov.AuthorityPolicyRevision = networkConfigurationAuthorityRevision
	}
	r = r.WithContext(context.WithValue(r.Context(), networkDiscoveryKey{}, networkDiscoverySource{Provenance: prov, planningRevision: in.ConfigurationPlanningRevision, collector: in.CollectorVersion}))
	authorize := func(tx pgx.Tx, _ uuid.UUID) error {
		return s.Projects.CheckEngineeringScope(ctx, tx, &p, *p.ProjectID, p.DeploymentID, "fabric.configure", true)
	}
	receipt, err := s.command(r, "cmdb.network.discovery.reconcile", in, authorize, func(tx pgx.Tx) (commandResult, error) {
		if e := authorize(tx, in.AssetID); e != nil {
			return commandResult{}, e
		}
		var known time.Time
		var rootRevision int64
		if e := tx.QueryRow(ctx, `SELECT transaction_timestamp(),revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, p.TenantID, in.AssetID).Scan(&known, &rootRevision); e != nil {
			return commandResult{}, e
		}
		if in.Configuration != nil {
			var kind string
			if e := tx.QueryRow(ctx, `SELECT asset_type FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, in.AssetID).Scan(&kind); e != nil {
				return commandResult{}, e
			}
			if kind != "switch" && kind != "router" {
				return commandResult{}, failure(422, "NETWORK_CONFIGURATION_ASSET_TYPE", "Network configuration belongs to a switch/router CI")
			}
		}
		if e := s.checkNetworkIdentity(r, tx, in.AssetID, in.Manufacturer, in.Serial); e != nil {
			return commandResult{}, e
		}
		if in.ObservedAt.After(known) {
			return commandResult{}, failure(422, "DISCOVERY_CLOCK_AHEAD", "Collector timestamp is ahead of the receiving service")
		}
		result := NetworkDiscoveryResult{Warnings: []string{}}
		var newer bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) JOIN cmdb.observation_producer producer USING(producer_id) WHERE o.tenant_id=$1 AND o.ci_id=$2 AND producer.source_system='fabric' AND o.status='accepted' AND o.observed_at>$3 AND ($4::boolean=false OR o.field_path='network.device_configuration'))`, p.TenantID, in.AssetID, in.ObservedAt, in.Configuration != nil).Scan(&newer); e != nil {
			return commandResult{}, e
		}
		if newer {
			result.Historical = true
			body, _ := json.Marshal(result)
			return commandResult{ID: in.AssetID, Status: 200, Body: body}, nil
		}
		var producer uuid.UUID
		fields := []string{"identity.external_ref", "network.switch_software", "network.interface_state", "network.adjacency"}
		if in.Configuration != nil {
			fields = append(fields, "network.device_configuration")
		}
		e := tx.QueryRow(ctx, `INSERT INTO cmdb.observation_producer(producer_id,tenant_id,actor_id,project_id,deployment_id,source_system,collector_id,field_paths) VALUES($1,$2,$3,$4,$5,'fabric',$6,$7) ON CONFLICT(tenant_id,actor_id,project_id,deployment_id,source_system,collector_id) DO NOTHING RETURNING producer_id`, uuid.New(), p.TenantID, p.UserID, p.ProjectID, p.DeploymentID, *prov.CollectorId, fields).Scan(&producer)
		if e != nil && e != pgx.ErrNoRows {
			return commandResult{}, e
		}
		assertions := []c.CmdbObservationItem{}
		add := func(ci uuid.UUID, field c.CmdbObservationField, value any) {
			raw, _ := json.Marshal(value)
			var canonical any
			_ = json.Unmarshal(raw, &canonical)
			assertions = append(assertions, c.CmdbObservationItem{ItemId: uuid.NewSHA1(uuid.NewSHA1(uuid.NameSpaceURL, []byte(prov.SourceRevisionId)), []byte(ci.String()+string(field)+string(raw))).String(), CiId: ci, FieldPath: field, Value: canonical, ValueState: "VALUE", FactState: "observed", ObservedAt: in.ObservedAt, EvidenceRef: evidence})
		}
		if strings.TrimSpace(in.Serial) != "" {
			var manufacturer *uuid.UUID
			e = tx.QueryRow(ctx, `SELECT manufacturer_id FROM cmdb.manufacturer WHERE lower(name)=lower($1)`, in.Manufacturer).Scan(&manufacturer)
			if e != nil && e != pgx.ErrNoRows {
				return commandResult{}, e
			}
			if manufacturer != nil {
				var family string
				if e = tx.QueryRow(ctx, `SELECT asset_type FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, in.AssetID).Scan(&family); e != nil {
					return commandResult{}, e
				}
				identity := c.CmdbIdentityKey{Provider: "fabric", EntityFamily: family, IdentifierType: "serial_number", IdentifierValue: strings.TrimSpace(in.Serial), ManufacturerId: manufacturer}
				add(in.AssetID, "identity.external_ref", identity)
			} else {
				result.Warnings = append(result.Warnings, "Manufacturer is not registered; the collected serial remains in execution evidence and does not replace a canonical identity")
			}
		}
		if in.NOSVersion != "" {
			add(in.AssetID, "network.switch_software", map[string]any{"software_family": "nos", "version": in.NOSVersion, "component_ci_id": nil})
		}
		if in.Configuration != nil {
			add(in.AssetID, "network.device_configuration", c.CmdbNetworkConfigurationObservation{Configuration: *in.Configuration})
		}
		ports := map[string]uuid.UUID{}
		var plannedChannels map[string]uuid.UUID
		if in.CumulusPanelPorts {
			plannedChannels, e = plannedCumulusBreakouts(ctx, tx, *p.TenantID, in.AssetID, in.Endpoints)
			if e != nil {
				return commandResult{}, e
			}
		}
		for _, endpoint := range in.Endpoints {
			if endpoint.Interface.Name == "" {
				continue
			}
			var physical *uuid.UUID
			if endpoint.PhysicalPort != nil {
				record := *endpoint.PhysicalPort
				record.FactState = "observed"
				record.ValidFrom = in.ObservedAt
				record.EvidenceRef = evidence
				id, e := s.networkEndpointIdentity(r, tx, in.AssetID, "port", record.Name)
				if e != nil {
					return commandResult{}, e
				}
				if id == uuid.Nil {
					id = plannedChannels[record.Name]
				}
				if id != uuid.Nil && len(record.SupportedSpeedBps) == 0 {
					var speeds []int
					e := tx.QueryRow(ctx, `SELECT supported_speed_bps FROM cmdb.network_port_period WHERE tenant_id=$1 AND ci_id=$2 AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL`, p.TenantID, id).Scan(&speeds)
					if e != nil && e != pgx.ErrNoRows {
						return commandResult{}, e
					}
					if e == nil {
						record.SupportedSpeedBps = speeds
					}
				}
				value, e := s.applyEndpoint(r, tx, *p.TenantID, in.AssetID, known, id, "port", record.Name, nil, "observed", in.ObservedAt, evidence, record.IbPortGuid, nil, record)
				if e != nil {
					return commandResult{}, e
				}
				physical = endpointResultID(value)
				ports[record.Name] = *physical
			}
			record := endpoint.Interface
			record.FactState = "observed"
			record.ValidFrom = in.ObservedAt
			record.EvidenceRef = evidence
			record.PortId = physical
			id, e := s.networkEndpointIdentity(r, tx, in.AssetID, "interface", record.Name)
			if e != nil {
				return commandResult{}, e
			}
			if id != uuid.Nil {
				var port *uuid.UUID
				var purpose string
				var mac *string
				e := tx.QueryRow(ctx, `SELECT port_id,network_purpose,mac_address::text FROM cmdb.network_interface_period WHERE tenant_id=$1 AND ci_id=$2 AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL`, p.TenantID, id).Scan(&port, &purpose, &mac)
				if e != nil && e != pgx.ErrNoRows {
					return commandResult{}, e
				}
				if e == nil {
					if record.PortId == nil {
						record.PortId = port
					}
					if record.MacAddress == nil {
						record.MacAddress = mac
					}
					if record.NetworkPurpose == "unknown" {
						record.NetworkPurpose = purpose
					}
				}
			}
			value, e := s.applyEndpoint(r, tx, *p.TenantID, in.AssetID, known, id, "interface", record.Name, nil, "observed", in.ObservedAt, evidence, nil, record.MacAddress, record)
			if e != nil {
				return commandResult{}, e
			}
			iface := endpointResultID(value)
			add(in.AssetID, "network.interface_state", map[string]any{"interface_id": iface, "mac_address": record.MacAddress, "oper_state": endpoint.OperState, "oper_speed_bps": endpoint.OperSpeedBPS})
		}
		if len(in.Neighbors) > 0 {
			rows, e := tx.Query(ctx, `SELECT name,ci_id FROM cmdb.network_port_period WHERE tenant_id=$1 AND owner_asset_id=$2 AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL`, p.TenantID, in.AssetID)
			if e != nil {
				return commandResult{}, e
			}
			for rows.Next() {
				var name string
				var id uuid.UUID
				if e = rows.Scan(&name, &id); e != nil {
					rows.Close()
					return commandResult{}, e
				}
				ports[name] = id
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return commandResult{}, e
			}
		}
		for _, neighbor := range in.Neighbors {
			local, ok := ports[neighbor.LocalName]
			if !ok {
				result.Warnings = append(result.Warnings, "Neighbor local physical port is unresolved: "+neighbor.LocalName)
				continue
			}
			// Chassis identity + exact port name must resolve inside this project. LLDP is not a Cable.
			var remote uuid.UUID
			var count int
			e = tx.QueryRow(ctx, `WITH owners AS (
 SELECT coalesce(tp.asset_id,ip.owner_asset_id,x.ci_id) AS asset_id FROM cmdb.external_ref x
 LEFT JOIN cmdb.termination_point tp ON tp.tenant_id=x.tenant_id AND tp.ci_id=x.ci_id
 LEFT JOIN cmdb.network_interface_period ip ON ip.tenant_id=x.tenant_id AND ip.ci_id=x.ci_id AND ip.fact_state='observed' AND ip.recorded_to IS NULL AND ip.valid_to IS NULL
 WHERE x.tenant_id=$1 AND x.normalized_value=$3 AND x.identifier_type IN('serial_number','mac_address') AND x.recorded_to IS NULL AND tstzrange(x.valid_from,x.valid_to,'[)') @> now()
 UNION SELECT owner_asset_id FROM cmdb.network_interface_period WHERE tenant_id=$1 AND fact_state='observed' AND lower(mac_address::text)=lower($3) AND recorded_to IS NULL AND valid_to IS NULL
 ) SELECT count(DISTINCT ep.ci_id),coalesce(min(ep.ci_id::text),'00000000-0000-0000-0000-000000000000')::uuid FROM owners x
 JOIN cmdb.project_ci_assignment a ON a.tenant_id=$1 AND a.ci_id=x.asset_id AND a.project_id=$2 AND ($5::uuid IS NULL OR a.deployment_id=$5) AND a.recorded_to IS NULL AND tstzrange(a.valid_from,a.valid_to,'[)') @> now()
 JOIN cmdb.network_port_period ep ON ep.tenant_id=$1 AND ep.owner_asset_id=x.asset_id AND ep.name=$4 AND ep.fact_state='observed' AND ep.recorded_to IS NULL AND tstzrange(ep.valid_from,ep.valid_to,'[)') @> now()`, p.TenantID, p.ProjectID, neighbor.RemoteChassis, neighbor.RemotePort, p.DeploymentID).Scan(&count, &remote)
			if e != nil {
				return commandResult{}, e
			}
			if count != 1 {
				result.Warnings = append(result.Warnings, "Neighbor identity/physical port needs resolution: "+neighbor.RemoteChassis+" / "+neighbor.RemotePort)
				continue
			}
			add(in.AssetID, "network.adjacency", map[string]any{"local_port_id": local, "remote_port_id": remote, "protocol": neighbor.Protocol, "valid_from": in.ObservedAt, "valid_to": nil})
		}
		if len(assertions) > 0 {
			// The existing canonical intake contract retains its 200-item batch boundary.
			for start := 0; start < len(assertions); start += 200 {
				end := min(start+200, len(assertions))
				batch := c.CmdbObservationBulkCreate{ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, SourceSystem: "fabric", CollectorId: *prov.CollectorId, CollectorVersion: *prov.CollectorVersion, SourceRevisionId: prov.SourceRevisionId, SourceObjectId: networkPtr(in.AssetID.String() + ":" + assertions[start].ItemId), ObservedAt: in.ObservedAt, PayloadHash: revisionHash(assertions[start:end]), EvidenceRef: evidence, SchemaVersion: "cmdb.observation.v1", AuthorityPolicyRevision: prov.AuthorityPolicyRevision, Items: assertions[start:end]}
				raw, _ := json.Marshal(batch)
				schema, e := observationSchema()
				if e != nil {
					return commandResult{}, e
				}
				var valid any
				_ = json.Unmarshal(raw, &valid)
				if e = schema.Validate(valid); e != nil {
					return commandResult{}, failure(422, "OBSERVATION_SCHEMA_INVALID", e.Error())
				}
				accepted, e := s.applyObservationBatch(r, tx, batch)
				if e != nil {
					return commandResult{}, e
				}
				var response c.CmdbObservationBulkResponse
				_ = json.Unmarshal(accepted.Body, &response)
				for _, item := range response.Items {
					if item.Status == "accepted" {
						result.FactCount++
					} else {
						result.Warnings = append(result.Warnings, item.Message)
					}
				}
			}
		}
		if _, e = tx.Exec(ctx, `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, in.AssetID, known); e != nil {
			return commandResult{}, e
		}
		if e = s.change(r, tx, in.AssetID, rootRevision+1, "FabricNetworkObserved", []string{"network_observations"}); e != nil {
			return commandResult{}, e
		}
		body, _ := json.Marshal(result)
		return commandResult{ID: in.AssetID, Status: 200, Body: body}, nil
	})
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(receipt.Body, &out)
	return out, err
}
func networkPtr[T any](v T) *T { return &v }
func endpointResultID(value any) *uuid.UUID {
	raw, _ := json.Marshal(value)
	var v struct {
		Data struct {
			CI uuid.UUID `json:"ci_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &v)
	return &v.Data.CI
}
func (s *Service) networkEndpointIdentity(r *http.Request, tx pgx.Tx, asset uuid.UUID, kind, name string) (uuid.UUID, error) {
	table := "network_interface_period"
	if kind == "port" {
		table = "network_port_period"
	}
	var id uuid.UUID
	var count int
	e := tx.QueryRow(r.Context(), `SELECT count(DISTINCT ci_id),coalesce(min(ci_id::text),'00000000-0000-0000-0000-000000000000')::uuid FROM cmdb.`+table+` WHERE tenant_id=$1 AND owner_asset_id=$2 AND name=$3 AND recorded_to IS NULL AND valid_to IS NULL`, iam.Current(r).TenantID, asset, name).Scan(&count, &id)
	if e != nil {
		return id, e
	}
	if count > 1 {
		return uuid.Nil, failure(409, "ENDPOINT_IDENTITY_AMBIGUOUS", "More than one registered endpoint has this exact device/name identity: "+name)
	}
	return id, nil
}
