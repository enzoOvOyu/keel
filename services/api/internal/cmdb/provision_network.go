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
	h "keel/services/api/internal/platform/httpapi"
)

type ProvisionInterfaceFact struct {
	PCIBDF                     string                     `json:"pci_bdf,omitempty"`
	PhysicalPort               string                     `json:"physical_port,omitempty"`
	RDMADevice                 string                     `json:"rdma_device,omitempty"`
	Neighbors                  []h.ProvisionNICNeighbor   `json:"neighbors,omitempty"`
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
	permanent := make(map[string]int, len(in.Interfaces))
	for _, iface := range in.Interfaces {
		names[iface.Name]++
		if mac := provisionObservedMAC(iface.MAC); mac != nil {
			macs[*mac]++
		}
		if mac := provisionObservedMAC(iface.PermanentMAC); mac != nil && (iface.Kind == "ethernet" || iface.Kind == "infiniband") {
			permanent[*mac]++
		}
	}
	ports, err := provisionBoundPorts(r, tx, in)
	if err != nil {
		return nil, err
	}
	out := make([]c.CmdbInterfaceStateObservation, 0, len(in.Interfaces))
	for _, iface := range in.Interfaces {
		if names[iface.Name] != 1 || !provisionLocalInterface.MatchString(iface.Name) ||
			(iface.Kind != "ethernet" && iface.Kind != "infiniband" && iface.Kind != "bond" && iface.Kind != "vlan") {
			continue
		}
		mac := provisionObservedMAC(iface.MAC)
		identity := mac
		var matchMAC *string
		if iface.Kind == "ethernet" || iface.Kind == "infiniband" {
			if burned := provisionObservedMAC(iface.PermanentMAC); burned != nil {
				identity = burned
				if permanent[*burned] == 1 {
					matchMAC = burned
				}
			} else if mac != nil && macs[*mac] == 1 {
				matchMAC = mac
			} else {
				identity = nil
			}
		}
		var planned *uuid.UUID
		if iface.Attachment != nil {
			if err := tx.QueryRow(ctx, `SELECT (SELECT interface_id FROM cmdb.ip_attachment_interface
				WHERE tenant_id=$1 AND asset_id=$2 AND attachment_id=$3 AND vlan_id=$4)`, p.TenantID, in.AssetID, iface.Attachment, iface.VLAN).Scan(&planned); err != nil {
				return nil, err
			}
		}
		// 实体采用物理口的永久地址。Bond 改写的运行地址独立留在下方的状态观测里。
		row := c.CmdbInterfaceRecord{Name: iface.Name, InterfaceKind: iface.Kind, MacAddress: identity, NetworkPurpose: "unknown",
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
		port, matched := ports[in.PortBindings[iface.Name]]
		matched = matched && identity != nil && matchMAC != nil && port.Kind == iface.Kind
		id := uuid.Nil
		write := true
		if len(current) == 1 {
			existing := current[0]
			// 同资产内的精确接口名或唯一 MAC 可复用 CI。存在矛盾时保留原始回采供核对。
			if (existing.Kind != iface.Kind && existing.Kind != "unknown") ||
				(existing.MAC != nil && identity != nil && *existing.MAC != *identity) ||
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
		if matched && (row.PortId == nil || *row.PortId == port.ID) {
			if port.Name == nil || (*port.Name != iface.Name && port.ValidFrom != nil && in.ObservedAt.After(*port.ValidFrom)) {
				record := c.CmdbPortRecord{Name: iface.Name, PortKind: port.Kind, ComponentId: port.Component,
					SupportedSpeedBps: port.Speeds, FactState: "observed", ValidFrom: in.ObservedAt, EvidenceRef: evidence}
				if _, err := s.applyEndpoint(r, tx, *p.TenantID, in.AssetID, known, port.ID, "port", iface.Name, port.Component,
					"observed", in.ObservedAt, evidence, nil, nil, record); err != nil {
					return nil, err
				}
			}
			if row.PortId == nil && (len(current) == 0 || current[0].Layer != "observed" || in.ObservedAt.After(current[0].From)) {
				row.PortId, write = &port.ID, true
			}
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

type provisionBoundPort struct {
	ID        uuid.UUID
	Component *uuid.UUID
	Kind      string
	Name      *string
	ValidFrom *time.Time
	Speeds    []int
}

// 固定规划只提供同一资产下的 Port 身份。本次采集提供实际名称和接口绑定。
func provisionBoundPorts(r *http.Request, tx pgx.Tx, in ReviewedProvisionDiscovery) (map[uuid.UUID]provisionBoundPort, error) {
	out := map[uuid.UUID]provisionBoundPort{}
	if len(in.PortBindings) == 0 || in.PlanningRevision == uuid.Nil {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(in.PortBindings))
	for _, id := range in.PortBindings {
		ids = append(ids, id)
	}
	p := iam.Current(r)
	rows, err := tx.Query(r.Context(), `SELECT DISTINCT ON(plan.ci_id) plan.ci_id,plan.component_id,plan.port_kind,
		actual.name,actual.valid_from,coalesce(actual.supported_speed_bps,'{}')
	FROM cmdb.revision rev
	JOIN cmdb.revision_member m USING(tenant_id,revision_id)
	JOIN cmdb.network_port_period plan ON plan.tenant_id=m.tenant_id AND plan.period_id=m.ports_ref
	LEFT JOIN cmdb.network_port_period actual ON actual.tenant_id=plan.tenant_id AND actual.ci_id=plan.ci_id
	 AND actual.fact_state='observed' AND actual.recorded_to IS NULL AND actual.valid_to IS NULL
	WHERE rev.tenant_id=$1 AND rev.revision_id=$2 AND rev.project_id=$3 AND m.section='ports'
	 AND plan.owner_asset_id=$4 AND plan.ci_id=ANY($5) AND plan.fact_state IN ('planned','observed','verified')
	ORDER BY plan.ci_id,(plan.fact_state='observed') DESC,plan.valid_from DESC`, p.TenantID, in.PlanningRevision, p.ProjectID, in.AssetID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var port provisionBoundPort
		if err := rows.Scan(&port.ID, &port.Component, &port.Kind, &port.Name, &port.ValidFrom, &port.Speeds); err != nil {
			return nil, err
		}
		out[port.ID] = port
	}
	return out, rows.Err()
}

func provisionObservedMAC(value string) *string {
	mac, err := net.ParseMAC(value)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return nil
	}
	normalized := mac.String()
	return &normalized
}
