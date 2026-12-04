package cmdb

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

const networkAddressJSON = `jsonb_strip_nulls(jsonb_build_object(
 'interface_name',p.interface_name,'purpose',p.purpose,'vrf',p.vrf,'gateway',host(p.gateway),'ipv4_forwarding',p.ipv4_forwarding,
 'addresses',ARRAY(SELECT host(ip)||'/'||masklen(ip) FROM unnest(p.addresses) ip ORDER BY host(ip),masklen(ip))))`

func (s *Service) materializeNetworkAddresses(r *http.Request, tx pgx.Tx, asset uuid.UUID, values []c.CmdbNetworkAddressConfig, at, known time.Time, evidence string, provenance []byte) error {
	tenant := *iam.Current(r).TenantID
	seen := map[string]bool{}
	for _, value := range values {
		if seen[value.InterfaceName] {
			return failure(422, "DUPLICATE_NETWORK_ADDRESS_INTERFACE", "One address observation per interface is required")
		}
		seen[value.InterfaceName] = true
		prefixes := make([]string, 0, len(value.Addresses))
		for _, raw := range value.Addresses {
			prefix, err := netip.ParsePrefix(raw)
			if err != nil || prefix.Addr().IsUnspecified() || prefix.Addr().IsMulticast() {
				return failure(422, "NETWORK_ADDRESS_INVALID", "An observed address must include its actual host and prefix length")
			}
			prefixes = append(prefixes, prefix.String())
		}
		slices.Sort(prefixes)
		prefixes = slices.Compact(prefixes)
		var gateway, vrf *string
		if value.Gateway != nil {
			address, err := netip.ParseAddr(*value.Gateway)
			if err != nil || address.Zone() != "" || address.IsUnspecified() || address.IsMulticast() {
				return failure(422, "NETWORK_GATEWAY_INVALID", "The observed gateway must be an IP address")
			}
			gateway = networkPtr(address.String())
		}
		vrf = value.Vrf

		iface, err := s.networkEndpointIdentity(r, tx, asset, "interface", value.InterfaceName)
		if err != nil {
			return err
		}
		// 地址来自设备读回。只有确有观测的接口才建立实际身份，复用同名规划接口的稳定 CI。
		var observed bool
		if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.network_interface_period
			WHERE tenant_id=$1 AND ci_id=$2 AND fact_state='observed' AND recorded_to IS NULL AND valid_to IS NULL)`, tenant, iface).Scan(&observed); err != nil {
			return err
		}
		if !observed {
			kind := "unknown"
			if value.Purpose == "loopback" {
				kind = "loopback"
			}
			record := c.CmdbInterfaceRecord{Name: value.InterfaceName, InterfaceKind: kind, NetworkPurpose: string(value.Purpose),
				FactState: "observed", ValidFrom: at, EvidenceRef: evidence}
			result, err := s.applyEndpoint(r, tx, tenant, asset, known, iface, "interface", record.Name, nil, "observed", at, evidence, nil, nil, record)
			if err != nil {
				return err
			}
			iface = *endpointResultID(result)
		}
		// 未采集的可选值保留上一条已观测口径，目标值不参与实际值合并。
		var priorVRF, priorGateway *string
		var priorForwarding *bool
		var priorPrefixes []string
		var priorName, priorPurpose string
		err = tx.QueryRow(r.Context(), `SELECT interface_name,purpose,vrf,host(gateway),ipv4_forwarding,
		  ARRAY(SELECT host(ip)||'/'||masklen(ip) FROM unnest(addresses) ip)
		  FROM cmdb.network_address_configuration_period WHERE tenant_id=$1 AND interface_id=$2
		    AND recorded_to IS NULL AND valid_to IS NULL`, tenant, iface).Scan(&priorName, &priorPurpose, &priorVRF, &priorGateway, &priorForwarding, &priorPrefixes)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if vrf == nil {
			vrf = priorVRF
		}
		if gateway == nil {
			gateway = priorGateway
		}
		forwarding := value.Ipv4Forwarding
		if forwarding == nil {
			forwarding = priorForwarding
		}
		equal := func(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
		sameForwarding := forwarding == priorForwarding || forwarding != nil && priorForwarding != nil && *forwarding == *priorForwarding
		if priorName == value.InterfaceName && priorPurpose == string(value.Purpose) && slices.Equal(priorPrefixes, prefixes) &&
			equal(vrf, priorVRF) && equal(gateway, priorGateway) && sameForwarding {
			continue
		}
		if err = closeNetworkPeriod(r, tx, "network_address_configuration_period", "interface_id", iface, at, known, "", nil); err != nil {
			return err
		}
		if _, err = tx.Exec(r.Context(), `INSERT INTO cmdb.network_address_configuration_period
		  (period_id,tenant_id,asset_id,interface_id,interface_name,purpose,addresses,vrf,gateway,valid_from,recorded_from,provenance,ipv4_forwarding)
		  VALUES($1,$2,$3,$4,$5,$6,$7::text[]::inet[],$8,$9::text::inet,$10,$11,$12,$13)`,
			uuid.New(), tenant, asset, iface, value.InterfaceName, strings.TrimSpace(string(value.Purpose)), prefixes, vrf, gateway, at, known, provenance, forwarding); err != nil {
			return err
		}
	}
	return nil
}
