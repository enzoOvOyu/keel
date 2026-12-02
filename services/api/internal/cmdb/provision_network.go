package cmdb

import (
	"net"
	"net/http"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

type ProvisionInterfaceFact struct {
	Attachment                 *uuid.UUID                 `json:"attachment_id,omitempty"`
	VLAN                       int                        `json:"vlan_id,omitempty"`
	Parent                     string                     `json:"parent,omitempty"`
	Members                    []string                   `json:"members,omitempty"`
	PermanentMAC               string                     `json:"permanent_mac,omitempty"`
	ObservedCidrs              *[]string                  `json:"observed_cidrs,omitempty"`
	ObservedRoutes             *[]c.CmdbObservedHostRoute `json:"observed_routes,omitempty"`
	Name, Kind, MAC, OperState string
	OperSpeedBPS               *int
}

var provisionLocalInterface = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,15}$`)

func networkObservationSource(r *http.Request) (networkDiscoverySource, bool) {
	if source, ok := r.Context().Value(networkDiscoveryKey{}).(networkDiscoverySource); ok {
		return source, true
	}
	source, ok := r.Context().Value(provisionSoftwareReview{}).(networkDiscoverySource)
	return source, ok
}

func (s *Service) provisionHostInterfaces(r *http.Request, tx pgx.Tx, in ReviewedProvisionDiscovery, evidence string) ([]c.CmdbInterfaceStateObservation, error) {
	if len(in.Interfaces) == 0 {
		return nil, nil
	}
	ctx, p := r.Context(), iam.Current(r)
	var known time.Time
	if err := tx.QueryRow(ctx, `SELECT transaction_timestamp() FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, p.TenantID, in.AssetID).Scan(&known); err != nil {
		return nil, err
	}
	names := make(map[string]int, len(in.Interfaces))
	macs := make(map[string]int, len(in.Interfaces))
	for _, iface := range in.Interfaces {
		names[iface.Name]++
		if mac := provisionObservedMAC(iface.MAC); mac != nil {
			macs[*mac]++
		}
	}
	out := make([]c.CmdbInterfaceStateObservation, 0, len(in.Interfaces))
	for _, iface := range in.Interfaces {
		if names[iface.Name] != 1 || !provisionLocalInterface.MatchString(iface.Name) ||
			(iface.Kind != "ethernet" && iface.Kind != "infiniband" && iface.Kind != "bond" && iface.Kind != "vlan") {
			continue
		}
		mac := provisionObservedMAC(iface.MAC)
		var matchMAC *string
		if mac != nil && macs[*mac] == 1 && iface.Kind != "bond" && iface.Kind != "vlan" {
			matchMAC = mac
		}
		var planned *uuid.UUID
		if iface.Attachment != nil {
			if err := tx.QueryRow(ctx, `SELECT (SELECT interface_id FROM cmdb.ip_attachment_interface
				WHERE tenant_id=$1 AND asset_id=$2 AND attachment_id=$3 AND vlan_id=$4)`, p.TenantID, in.AssetID, iface.Attachment, iface.VLAN).Scan(&planned); err != nil {
				return nil, err
			}
		}
		row := c.CmdbInterfaceRecord{Name: iface.Name, InterfaceKind: iface.Kind, MacAddress: mac, NetworkPurpose: "unknown",
			FactState: "observed", ValidFrom: in.ObservedAt, EvidenceRef: evidence}
		matches, err := tx.Query(ctx, `SELECT DISTINCT ON(ci_id) ci_id,component_id,port_id,name,interface_kind,
			network_purpose,mac_address::text,valid_from,fact_state
		  FROM cmdb.network_interface_period WHERE tenant_id=$1 AND owner_asset_id=$2 AND ((($5::uuid IS NOT NULL) AND ci_id=$5) OR name=$3 OR mac_address=$4::macaddr)
		   AND valid_to IS NULL AND recorded_to IS NULL
		  ORDER BY ci_id,(fact_state='observed') DESC,valid_from DESC LIMIT 2`, p.TenantID, in.AssetID, iface.Name, matchMAC, planned)
		if err != nil {
			return nil, err
		}
		type candidate struct {
			ID                  uuid.UUID
			Component, Port     *uuid.UUID
			Name, Kind, Purpose string
			MAC                 *string
			From                time.Time
			Layer               string
		}
		current, err := pgx.CollectRows(matches, pgx.RowToStructByPos[candidate])
		if err != nil {
			return nil, err
		}
		if len(current) > 1 {
			continue
		}
		id := uuid.Nil
		write := true
		if len(current) == 1 {
			existing := current[0]
			// 同资产内的精确接口名或唯一 MAC 可复用 CI。存在矛盾时保留原始回采供核对。
			if (existing.Kind != iface.Kind && existing.Kind != "unknown") ||
				(existing.MAC != nil && mac != nil && *existing.MAC != *mac) ||
				(existing.Name != iface.Name && names[existing.Name] > 0) {
				continue
			}
			id = existing.ID
			if existing.Layer == "observed" {
				row.ComponentId, row.PortId, row.NetworkPurpose = existing.Component, existing.Port, existing.Purpose
				if row.MacAddress == nil {
					row.MacAddress = existing.MAC
				}
				write = in.ObservedAt.After(existing.From) &&
					(existing.MAC == nil && row.MacAddress != nil || existing.Kind != iface.Kind || existing.Name != iface.Name)
			}
			// 规划接口只提供稳定 CI。部件、面板端口和用途沿各自的事实层保留。
		}
		if write {
			value, err := s.applyEndpoint(r, tx, *p.TenantID, in.AssetID, known, id, "interface", iface.Name,
				row.ComponentId, "observed", in.ObservedAt, evidence, nil, row.MacAddress, row)
			if err != nil {
				return nil, err
			}
			id = *endpointResultID(value)
		}
		state := iface.OperState
		if state != "up" && state != "down" {
			state = "unknown"
		}
		speed := iface.OperSpeedBPS
		if speed != nil && (*speed <= 0 || state != "up") {
			speed = nil
		}
		out = append(out, c.CmdbInterfaceStateObservation{InterfaceId: id, MacAddress: mac, OperState: c.CmdbInterfaceStateObservationOperState(state), OperSpeedBps: speed, ObservedCidrs: iface.ObservedCidrs, ObservedRoutes: iface.ObservedRoutes})
	}
	return out, nil
}

func provisionObservedMAC(value string) *string {
	mac, err := net.ParseMAC(value)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return nil
	}
	normalized := mac.String()
	return &normalized
}
