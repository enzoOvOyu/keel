package cmdb

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"time"
)

var networkConfigurationAuthorityRevision = uuid.MustParse("38dc690a-e8b5-4bd8-81e4-8ea92454d510")

const networkPortConfigurationJSON = `jsonb_strip_nulls(jsonb_build_object(
		'port_id',p.port_id,'admin_state',p.admin_state,'speed',p.speed,'fec',p.fec,'mtu',p.mtu,
		'breakout',p.breakout,'description',p.description,'bond_name',p.bond_name,
		'switchport',CASE WHEN p.switchport_mode IS NOT NULL THEN jsonb_build_object(
			'mode',p.switchport_mode,'bridge_name',p.switchport_bridge,'access_vlan',p.switchport_access_vlan,
			'native_vlan',p.switchport_native_vlan,'allowed_vlans',p.switchport_allowed_vlans) END))`

// Configuration state is an owning CMDB read, composed from typed actual periods
// and canonical endpoint identities; no Fabric artifact becomes the fact store.
type NetworkConfigurationState struct {
	Configuration c.CmdbNetworkConfiguration
	NOSVersion    string
	SerialNumber  string
	ManagementMAC string
	PortNames     map[uuid.UUID]string
}

func (s *Service) ReadNetworkConfiguration(ctx context.Context, p iam.Principal, asset uuid.UUID, ports []uuid.UUID, vrf string) (out NetworkConfigurationState, err error) {
	r := importContext(ctx, &p)
	if _, err = s.authorize(r, s.IAM.Pool, asset, "cmdb.assets.read"); err != nil {
		return
	}
	if p.ProjectID == nil {
		return out, iam.Denied
	}
	var raw []byte
	err = s.IAM.Pool.QueryRow(ctx, `SELECT jsonb_strip_nulls(jsonb_build_object(
 'addressing',(SELECT jsonb_agg(`+networkAddressJSON+` ORDER BY p.interface_name) FROM cmdb.network_address_configuration_period p WHERE p.tenant_id=$1 AND p.asset_id=$2 AND p.recorded_to IS NULL AND p.valid_to IS NULL),
 'baseline',(SELECT to_jsonb(b) FROM cmdb.network_baseline_period b WHERE tenant_id=$1 AND asset_id=$2 AND recorded_to IS NULL AND valid_to IS NULL),
 'ports',(SELECT jsonb_agg(`+networkPortConfigurationJSON+` ORDER BY p.port_id) FROM cmdb.network_port_configuration_period p WHERE tenant_id=$1 AND asset_id=$2 AND port_id=ANY($3::uuid[]) AND recorded_to IS NULL AND valid_to IS NULL),
 'routing',(SELECT to_jsonb(b)||jsonb_build_object('peers',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY peer)FROM cmdb.network_bgp_peer_configuration p WHERE routing_period_id=b.period_id),'[]'::jsonb),'bfd_profiles',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY name)FROM cmdb.network_bfd_profile_configuration p WHERE routing_period_id=b.period_id),'[]'::jsonb)) FROM cmdb.network_routing_configuration_period b WHERE tenant_id=$1 AND asset_id=$2 AND vrf=$4 AND recorded_to IS NULL AND valid_to IS NULL),
 'roce',(SELECT to_jsonb(b)||jsonb_build_object('traffic_mapping',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY priority) FROM cmdb.network_roce_traffic_mapping p WHERE roce_period_id=b.period_id),'[]'::jsonb),'buffer_pools',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY name)FROM cmdb.network_roce_buffer_pool p WHERE roce_period_id=b.period_id),'[]'::jsonb)) FROM cmdb.network_roce_configuration_period b WHERE tenant_id=$1 AND asset_id=$2 AND recorded_to IS NULL AND valid_to IS NULL)))`, p.TenantID, asset, ports, vrf).Scan(&raw)
	if err != nil {
		return
	}
	if err = json.Unmarshal(raw, &out.Configuration); err != nil {
		return
	}
	err = s.IAM.Pool.QueryRow(ctx, `SELECT coalesce((SELECT version FROM cmdb.network_software_period WHERE tenant_id=$1 AND asset_id=$2 AND software_family='nos' AND recorded_to IS NULL AND valid_to IS NULL),'')`, p.TenantID, asset).Scan(&out.NOSVersion)
	if err != nil {
		return
	}
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT coalesce((SELECT normalized_value FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type='serial_number' AND recorded_to IS NULL AND valid_to IS NULL ORDER BY last_seen_at DESC LIMIT 1),''),coalesce((SELECT mac_address::text FROM cmdb.network_interface_period WHERE tenant_id=$1 AND owner_asset_id=$2 AND name='eth0' AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL LIMIT 1),'')`, p.TenantID, asset).Scan(&out.SerialNumber, &out.ManagementMAC); err != nil {
		return
	}
	out.PortNames = map[uuid.UUID]string{}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON(ci_id)ci_id,name FROM cmdb.network_port_period WHERE tenant_id=$1 AND owner_asset_id=$2 AND ci_id=ANY($3::uuid[]) AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL ORDER BY ci_id,(fact_state='observed')DESC`, p.TenantID, asset, ports)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var name string
		if e = rows.Scan(&id, &name); e != nil {
			return out, e
		}
		out.PortNames[id] = name
	}
	return out, rows.Err()
}

func (s *Service) materializeNetworkConfiguration(r *http.Request, tx pgx.Tx, asset uuid.UUID, value c.CmdbNetworkConfiguration, at, known time.Time, evidence string, provenance []byte) error {
	tenant := *iam.Current(r).TenantID
	if value.Addressing != nil {
		if err := s.materializeNetworkAddresses(r, tx, asset, *value.Addressing, at, known, evidence, provenance); err != nil {
			return err
		}
	}
	close := func(table, key string, id uuid.UUID, extra string, param any) error {
		return closeNetworkPeriod(r, tx, table, key, id, at, known, extra, param)
	}
	if v := value.Baseline; v != nil {
		// An omitted optional value means not collected. Keep previously confirmed values.
		var old []byte
		if e := tx.QueryRow(r.Context(), `SELECT coalesce((SELECT to_jsonb(b) FROM cmdb.network_baseline_period b WHERE tenant_id=$1 AND asset_id=$2 AND recorded_to IS NULL AND valid_to IS NULL),'{}'::jsonb)`, tenant, asset).Scan(&old); e != nil {
			return e
		}
		merged := mergeConfigurationJSON(old, v)
		var baseline c.CmdbNetworkBaselineConfig
		if e := json.Unmarshal(merged, &baseline); e != nil {
			return e
		}
		if e := close("network_baseline_period", "asset_id", asset, "", nil); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_baseline_period(period_id,tenant_id,asset_id,hostname,dns_servers,ntp_servers,timezone,valid_from,recorded_from,provenance)VALUES($1,$2,$3,$4,$5::inet[],$6,$7,$8,$9,$10)`, uuid.New(), tenant, asset, baseline.Hostname, baseline.DnsServers, baseline.NtpServers, baseline.Timezone, at, known, provenance); e != nil {
			return e
		}
	}
	if value.Ports != nil {
		var aliases map[uuid.UUID]string
		loadedAliases := false
		for _, v := range *value.Ports {
			var exists bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.network_port_period WHERE tenant_id=$1
 AND ci_id=$2 AND owner_asset_id=$3 AND fact_state='observed' AND recorded_to IS NULL
 AND tstzrange(valid_from,valid_to,'[)') @> $4::timestamptz)`, tenant, v.PortId, asset, at).Scan(&exists); e != nil {
				return e
			}
			if !exists {
				if !loadedAliases {
					loadedAliases = true
					source, ok := r.Context().Value(networkDiscoveryKey{}).(networkDiscoverySource)
					if ok && source.planningRevision != uuid.Nil {
						ports := make([]uuid.UUID, 0, len(*value.Ports))
						for _, port := range *value.Ports {
							ports = append(ports, port.PortId)
						}
						bindings, err := fabricPortNames(r.Context(), tx, tenant, source.planningRevision, []NetworkConfigurationRequest{
							{AssetID: asset, Ports: ports, Naming: source.collector},
						})
						if err != nil {
							return err
						}
						aliases = bindings[asset]
					}
				}
				if aliases[v.PortId] == "" {
					return failure(422, "NETWORK_OBSERVED_PORT_REQUIRED", "Configuration readback port has no observed identity on this device")
				}
			}
			var old []byte
			if e := tx.QueryRow(r.Context(), `SELECT coalesce((SELECT `+networkPortConfigurationJSON+` FROM cmdb.network_port_configuration_period p WHERE tenant_id=$1 AND port_id=$2 AND recorded_to IS NULL AND valid_to IS NULL),'{}'::jsonb)`, tenant, v.PortId).Scan(&old); e != nil {
				return e
			}
			var merged c.CmdbNetworkPortConfig
			if e := json.Unmarshal(mergeConfigurationJSON(old, v), &merged); e != nil {
				return e
			}
			v = merged
			if e := close("network_port_configuration_period", "port_id", v.PortId, "", nil); e != nil {
				return e
			}
			var mode, bridge *string
			var access, native *int
			var allowed *[]int
			if observed := v.Switchport; observed != nil {
				name := string(observed.Mode)
				mode, bridge, access, native, allowed = &name, &observed.BridgeName, observed.AccessVlan, observed.NativeVlan, observed.AllowedVlans
			}
			if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_port_configuration_period
				(period_id,tenant_id,asset_id,port_id,admin_state,speed,fec,mtu,breakout,description,bond_name,valid_from,recorded_from,provenance,
				 switchport_mode,switchport_bridge,switchport_access_vlan,switchport_native_vlan,switchport_allowed_vlans)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
				uuid.New(), tenant, asset, v.PortId, v.AdminState, v.Speed, v.Fec, v.Mtu, v.Breakout, v.Description, v.BondName, at, known, provenance,
				mode, bridge, access, native, allowed); e != nil {
				return e
			}
		}
	}
	if v := value.Routing; v != nil {
		// 老版产生的回采可能没有地址族；缺测值不能抹掉已采集的配置。
		var previous c.CmdbNetworkRoutingConfig
		var raw []byte
		if e := tx.QueryRow(r.Context(), `SELECT coalesce((SELECT to_jsonb(p)
			FROM cmdb.network_routing_configuration_period p WHERE tenant_id=$1 AND asset_id=$2 AND vrf=$3
			AND valid_to IS NULL AND recorded_to IS NULL),'{}'::jsonb)`, tenant, asset, v.Vrf).Scan(&raw); e != nil {
			return e
		}
		if e := json.Unmarshal(raw, &previous); e != nil {
			return e
		}
		routing := *v
		if routing.EbgpMultipathRelax == nil {
			routing.EbgpMultipathRelax = previous.EbgpMultipathRelax
		}
		if routing.Ipv4UnicastEnabled == nil {
			routing.Ipv4UnicastEnabled = previous.Ipv4UnicastEnabled
		}
		if routing.Ipv6UnicastEnabled == nil {
			routing.Ipv6UnicastEnabled = previous.Ipv6UnicastEnabled
		}
		if routing.AdvertisedIpv4Prefixes == nil {
			routing.AdvertisedIpv4Prefixes = previous.AdvertisedIpv4Prefixes
		}
		if routing.AdvertisedIpv6Prefixes == nil {
			routing.AdvertisedIpv6Prefixes = previous.AdvertisedIpv6Prefixes
		}
		v = &routing
		if e := close("network_routing_configuration_period", "asset_id", asset, " AND vrf=$5", v.Vrf); e != nil {
			return e
		}
		// Carry child rows into the newly closed valid interval, preserving both time axes.
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_bgp_peer_configuration SELECT dst.period_id,p.peer,p.remote_asn,p.bfd,p.bfd_profile,p.route_policy_in,p.route_policy_out FROM cmdb.network_routing_configuration_period src JOIN cmdb.network_bgp_peer_configuration p ON p.routing_period_id=src.period_id JOIN cmdb.network_routing_configuration_period dst ON dst.tenant_id=src.tenant_id AND dst.asset_id=src.asset_id AND dst.vrf=src.vrf AND dst.recorded_from=$4 AND dst.valid_to=$3 AND dst.recorded_to IS NULL WHERE src.tenant_id=$1 AND src.asset_id=$2 AND src.vrf=$5 AND src.recorded_to=$4 ON CONFLICT DO NOTHING`, tenant, asset, at, known, v.Vrf); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_bfd_profile_configuration SELECT dst.period_id,p.name,p.detect_multiplier,p.min_tx_interval_ms,p.min_rx_interval_ms FROM cmdb.network_routing_configuration_period src JOIN cmdb.network_bfd_profile_configuration p ON p.routing_period_id=src.period_id JOIN cmdb.network_routing_configuration_period dst ON dst.tenant_id=src.tenant_id AND dst.asset_id=src.asset_id AND dst.vrf=src.vrf AND dst.recorded_from=$4 AND dst.valid_to=$3 AND dst.recorded_to IS NULL WHERE src.tenant_id=$1 AND src.asset_id=$2 AND src.vrf=$5 AND src.recorded_to=$4 ON CONFLICT DO NOTHING`, tenant, asset, at, known, v.Vrf); e != nil {
			return e
		}

		id := uuid.New()
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_routing_configuration_period(
			period_id,tenant_id,asset_id,vrf,local_asn,router_id,ecmp_paths,valid_from,recorded_from,provenance,
			ipv4_unicast_enabled,ipv6_unicast_enabled,advertised_ipv4_prefixes,advertised_ipv6_prefixes,ebgp_multipath_relax)
			VALUES($1,$2,$3,$4,$5,$6::inet,$7,$8,$9,$10,$11,$12,$13::cidr[],$14::cidr[],$15)`, id, tenant, asset, v.Vrf, v.LocalAsn, v.RouterId, v.EcmpPaths, at, known, provenance,
			v.Ipv4UnicastEnabled, v.Ipv6UnicastEnabled, v.AdvertisedIpv4Prefixes, v.AdvertisedIpv6Prefixes, v.EbgpMultipathRelax); e != nil {
			return e
		}
		peers := [][]any{}
		for _, p := range v.Peers {
			peers = append(peers, []any{id, p.Peer, p.RemoteAsn, p.Bfd, p.BfdProfile, p.RoutePolicyIn, p.RoutePolicyOut})
		}
		if _, e := tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "network_bgp_peer_configuration"}, []string{"routing_period_id", "peer", "remote_asn", "bfd", "bfd_profile", "route_policy_in", "route_policy_out"}, pgx.CopyFromRows(peers)); e != nil {
			return e
		}
		if v.BfdProfiles != nil {
			rows := [][]any{}
			for _, p := range *v.BfdProfiles {
				rows = append(rows, []any{id, p.Name, p.DetectMultiplier, p.MinTxIntervalMs, p.MinRxIntervalMs})
			}
			if _, e := tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "network_bfd_profile_configuration"}, []string{"routing_period_id", "name", "detect_multiplier", "min_tx_interval_ms", "min_rx_interval_ms"}, pgx.CopyFromRows(rows)); e != nil {
				return e
			}
		}

	}
	if v := value.Roce; v != nil {
		var old []byte
		if e := tx.QueryRow(r.Context(), `SELECT coalesce((SELECT to_jsonb(b)||jsonb_build_object('traffic_mapping',coalesce((SELECT jsonb_agg(to_jsonb(m) ORDER BY priority) FROM cmdb.network_roce_traffic_mapping m WHERE m.roce_period_id=b.period_id),'[]'::jsonb),'buffer_pools',coalesce((SELECT jsonb_agg(to_jsonb(m) ORDER BY name) FROM cmdb.network_roce_buffer_pool m WHERE m.roce_period_id=b.period_id),'[]'::jsonb)) FROM cmdb.network_roce_configuration_period b WHERE tenant_id=$1 AND asset_id=$2 AND recorded_to IS NULL AND valid_to IS NULL),'{}'::jsonb)`, tenant, asset).Scan(&old); e != nil {
			return e
		}
		var merged c.CmdbNetworkRoCEConfig
		if e := json.Unmarshal(mergeConfigurationJSON(old, v), &merged); e != nil {
			return e
		}
		v = &merged
		if e := close("network_roce_configuration_period", "asset_id", asset, "", nil); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_roce_traffic_mapping SELECT dst.period_id,p.priority,p.traffic_class FROM cmdb.network_roce_configuration_period src JOIN cmdb.network_roce_traffic_mapping p ON p.roce_period_id=src.period_id JOIN cmdb.network_roce_configuration_period dst ON dst.tenant_id=src.tenant_id AND dst.asset_id=src.asset_id AND dst.recorded_from=$4 AND dst.valid_to=$3 AND dst.recorded_to IS NULL WHERE src.tenant_id=$1 AND src.asset_id=$2 AND src.recorded_to=$4 ON CONFLICT DO NOTHING`, tenant, asset, at, known); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_roce_buffer_pool SELECT dst.period_id,p.name,p.allocation_unit,p.allocation_value,p.switch_priorities,p.traffic_classes FROM cmdb.network_roce_configuration_period src JOIN cmdb.network_roce_buffer_pool p ON p.roce_period_id=src.period_id JOIN cmdb.network_roce_configuration_period dst ON dst.tenant_id=src.tenant_id AND dst.asset_id=src.asset_id AND dst.recorded_from=$4 AND dst.valid_to=$3 AND dst.recorded_to IS NULL WHERE src.tenant_id=$1 AND src.asset_id=$2 AND src.recorded_to=$4 ON CONFLICT DO NOTHING`, tenant, asset, at, known); e != nil {
			return e
		}

		id := uuid.New()
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.network_roce_configuration_period(period_id,tenant_id,asset_id,mode,pfc_priorities,ecn_enabled,ecn_min_bytes,ecn_max_bytes,roce_queue,cnp_queue,buffer_pool,buffer_bytes,valid_from,recorded_from,provenance,pfc_rx_enabled,pfc_tx_enabled)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, id, tenant, asset, v.Mode, v.PfcPriorities, v.EcnEnabled, v.EcnMinBytes, v.EcnMaxBytes, v.RoceQueue, v.CnpQueue, v.BufferPool, v.BufferBytes, at, known, provenance, v.PfcRxEnabled, v.PfcTxEnabled); e != nil {
			return e
		}
		mapping := [][]any{}
		if v.TrafficMapping != nil {
			for _, m := range *v.TrafficMapping {
				mapping = append(mapping, []any{id, m.Priority, m.TrafficClass})
			}
		}
		if _, e := tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "network_roce_traffic_mapping"}, []string{"roce_period_id", "priority", "traffic_class"}, pgx.CopyFromRows(mapping)); e != nil {
			return e
		}
		if v.BufferPools != nil {
			rows := [][]any{}
			for _, pool := range *v.BufferPools {
				rows = append(rows, []any{id, pool.Name, pool.AllocationUnit, pool.AllocationValue, pool.SwitchPriorities, pool.TrafficClasses})
			}
			if _, e := tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "network_roce_buffer_pool"}, []string{"roce_period_id", "name", "allocation_unit", "allocation_value", "switch_priorities", "traffic_classes"}, pgx.CopyFromRows(rows)); e != nil {
				return e
			}
		}

	}
	return nil
}
func mergeConfigurationJSON(old []byte, value any) []byte {
	merged := map[string]any{}
	_ = json.Unmarshal(old, &merged)
	raw, _ := json.Marshal(value)
	next := map[string]any{}
	_ = json.Unmarshal(raw, &next)
	for k, v := range next {
		if v != nil {
			merged[k] = v
		}
	}
	result, _ := json.Marshal(merged)
	return result
}

// NetworkConfigurationRequest is an internal owning-domain query, not a parallel HTTP DTO.
type NetworkConfigurationRequest struct {
	AssetID uuid.UUID   `json:"asset_id"`
	Ports   []uuid.UUID `json:"ports"`
	VRF     string      `json:"vrf"`
	Naming  string      `json:"naming,omitempty"`
}

func (s *Service) ReadNetworkConfigurations(ctx context.Context, p iam.Principal, requests []NetworkConfigurationRequest) (map[uuid.UUID]NetworkConfigurationState, error) {
	out := map[uuid.UUID]NetworkConfigurationState{}
	if p.ProjectID == nil {
		return nil, iam.Denied
	}
	ids := []uuid.UUID{}
	for _, r := range requests {
		ids = append(ids, r.AssetID)
	}
	if e := s.ValidateExecutionTargets(ctx, p, *p.ProjectID, p.DeploymentID, ids, []string{}); e != nil {
		return nil, e
	}
	payload, e := json.Marshal(requests)
	if e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT wanted.asset_id,(SELECT jsonb_strip_nulls(jsonb_build_object(
 'addressing',(SELECT jsonb_agg(`+networkAddressJSON+` ORDER BY p.interface_name) FROM cmdb.network_address_configuration_period p WHERE p.tenant_id=$1 AND p.asset_id=wanted.asset_id AND p.recorded_to IS NULL AND p.valid_to IS NULL),
 'baseline',(SELECT to_jsonb(b) FROM cmdb.network_baseline_period b WHERE tenant_id=$1 AND asset_id=wanted.asset_id AND recorded_to IS NULL AND valid_to IS NULL),
 'ports',(SELECT jsonb_agg(`+networkPortConfigurationJSON+` ORDER BY p.port_id) FROM cmdb.network_port_configuration_period p WHERE tenant_id=$1 AND asset_id=wanted.asset_id AND port_id=ANY(wanted.ports::uuid[]) AND recorded_to IS NULL AND valid_to IS NULL),
 'routing',(SELECT to_jsonb(b)||jsonb_build_object('peers',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY peer)FROM cmdb.network_bgp_peer_configuration p WHERE routing_period_id=b.period_id),'[]'::jsonb),'bfd_profiles',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY name)FROM cmdb.network_bfd_profile_configuration p WHERE routing_period_id=b.period_id),'[]'::jsonb)) FROM cmdb.network_routing_configuration_period b WHERE tenant_id=$1 AND asset_id=wanted.asset_id AND vrf=wanted.vrf AND recorded_to IS NULL AND valid_to IS NULL),
 'roce',(SELECT to_jsonb(b)||jsonb_build_object('traffic_mapping',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY priority) FROM cmdb.network_roce_traffic_mapping p WHERE roce_period_id=b.period_id),'[]'::jsonb),'buffer_pools',coalesce((SELECT jsonb_agg(to_jsonb(p) ORDER BY name)FROM cmdb.network_roce_buffer_pool p WHERE roce_period_id=b.period_id),'[]'::jsonb)) FROM cmdb.network_roce_configuration_period b WHERE tenant_id=$1 AND asset_id=wanted.asset_id AND recorded_to IS NULL AND valid_to IS NULL)))),
 coalesce((SELECT version FROM cmdb.network_software_period WHERE tenant_id=$1 AND asset_id=wanted.asset_id AND software_family='nos'AND recorded_to IS NULL AND valid_to IS NULL),''),
 coalesce((SELECT normalized_value FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=wanted.asset_id AND identifier_type='serial_number'AND recorded_to IS NULL AND valid_to IS NULL ORDER BY last_seen_at DESC LIMIT 1),''),
 coalesce((SELECT mac_address::text FROM cmdb.network_interface_period WHERE tenant_id=$1 AND owner_asset_id=wanted.asset_id AND name='eth0'AND fact_state='observed'AND recorded_to IS NULL AND valid_to IS NULL LIMIT 1),''),
 coalesce((SELECT jsonb_object_agg(ci_id,name)FROM(SELECT DISTINCT ON(ci_id)ci_id,name FROM cmdb.network_port_period WHERE tenant_id=$1 AND owner_asset_id=wanted.asset_id AND ci_id=ANY(wanted.ports)AND fact_state='observed'AND recorded_to IS NULL AND valid_to IS NULL ORDER BY ci_id)names),'{}'::jsonb)
 FROM jsonb_to_recordset($2::jsonb)AS wanted(asset_id uuid,ports uuid[],vrf text)`, p.TenantID, payload)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var v NetworkConfigurationState
		var raw, names []byte
		if e = rows.Scan(&id, &raw, &v.NOSVersion, &v.SerialNumber, &v.ManagementMAC, &names); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &v.Configuration); e != nil {
			return nil, e
		}
		v.PortNames = map[uuid.UUID]string{}
		if e = json.Unmarshal(names, &v.PortNames); e != nil {
			return nil, e
		}
		out[id] = v
	}
	return out, rows.Err()
}
