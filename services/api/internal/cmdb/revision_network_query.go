package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"slices"
	"strconv"
)

func (s *Service) revisionNetworkEngineering(w http.ResponseWriter, r *http.Request, id uuid.UUID, m c.CmdbRevisionManifest, section string, asset, provision uuid.UUID) error {
	var table, ref string
	for _, v := range networkRevisionSections {
		if v.name == section {
			table = v.table
			ref = v.ref
		}
	}
	if table == "" {
		return iam.Invalid
	}
	key := "network-engineering:" + id.String() + ":" + m.CmdbRevision.SnapshotHash + ":" + section
	if asset != uuid.Nil {
		key += ":asset:" + asset.String()
	}
	if provision != uuid.Nil {
		key += ":provision:" + provision.String()
	}
	var eligible []uuid.UUID
	if r.URL.Query().Get("fabric_delivery_id") != "" {
		delivery, err := s.topologyFabricDelivery(r, m, true)
		if err != nil {
			return err
		}
		if delivery == nil || delivery.CmdbRevision.RevisionId != id {
			return failure(422, "FABRIC_DELIVERY_SNAPSHOT_MISMATCH", "Delivery must match the exact actual snapshot")
		}
		if asset != uuid.Nil && !slices.Contains(delivery.AssetIds, asset) {
			return iam.Missing
		}
		eligible = delivery.AssetIds
		key += ":fabric:" + delivery.DeliveryId.String()
	}
	cursor, binding, limit, e := catalogCursor(r, key)
	if e != nil {
		return e
	}
	body := `jsonb_build_object('asset_id',rm.object_id,'display_name',av.display_name,'period_id',p.period_id,'kind',rm.section,'fact_state','observed','valid_from',p.valid_from,'provenance',p.provenance)`
	value := `jsonb_strip_nulls(to_jsonb(p)-ARRAY['tenant_id','asset_id','period_id','fact_state','valid_from','valid_to','recorded_from','recorded_to','provenance'])`
	var labels string
	switch section {
	case "network_baselines":
		body += `||jsonb_build_object('configuration',jsonb_build_object('baseline',` + value + `))`
	case "network_port_configurations":
		labels = pinnedNetworkEndpoint("port_label", "ports", "p.port_id")
		body += `||jsonb_strip_nulls(jsonb_build_object('port_id',p.port_id,'port_name',port_label.name,'configuration',jsonb_build_object('ports',jsonb_build_array(` + networkPortConfigurationJSON + `))))`
	case "network_routing":
		body += `||jsonb_build_object('configuration',jsonb_build_object('routing',` + value + `||jsonb_build_object('peers',coalesce((SELECT jsonb_agg(to_jsonb(x)-'routing_period_id'ORDER BY peer)FROM cmdb.network_bgp_peer_configuration x WHERE routing_period_id=p.period_id),'[]'::jsonb),'bfd_profiles',coalesce((SELECT jsonb_agg(to_jsonb(x)-'routing_period_id'ORDER BY name)FROM cmdb.network_bfd_profile_configuration x WHERE routing_period_id=p.period_id),'[]'::jsonb))))`
	case "network_roce":
		body += `||jsonb_build_object('configuration',jsonb_build_object('roce',` + value + `||jsonb_build_object('traffic_mapping',coalesce((SELECT jsonb_agg(to_jsonb(x)-'roce_period_id'ORDER BY priority)FROM cmdb.network_roce_traffic_mapping x WHERE roce_period_id=p.period_id),'[]'::jsonb),'buffer_pools',coalesce((SELECT jsonb_agg(to_jsonb(x)-'roce_period_id'ORDER BY name)FROM cmdb.network_roce_buffer_pool x WHERE roce_period_id=p.period_id),'[]'::jsonb))))`
	case "network_addressing":
		body += `||jsonb_build_object('interface_id',p.interface_id,'configuration',jsonb_build_object('addressing',jsonb_build_array(` + networkAddressJSON + `)))`
	case "network_interface_states":
		labels = pinnedNetworkEndpoint("iface", "interfaces", "p.interface_id") + pinnedNetworkEndpoint("iface_port", "ports", "iface.port_id")
		// PostgreSQL's JSON inet form omits /32 and /128; CIDRs on the wire always carry the host prefix.
		body += `||(` + value + ` - 'observed_cidrs')||jsonb_strip_nulls(jsonb_build_object('observed_cidrs',
			CASE WHEN p.observed_cidrs IS NOT NULL THEN ARRAY(SELECT host(x)||'/'||masklen(x) FROM unnest(p.observed_cidrs) WITH ORDINALITY addr(x,i) ORDER BY i) END,
			'interface_name',iface.name,'port_id',iface.port_id,'port_name',iface_port.name))`
	case "network_adjacencies":
		labels = pinnedNetworkEndpoint("local_endpoint", "ports", "p.local_port_id") +
			pinnedNetworkEndpoint("remote_endpoint", "ports", "p.remote_port_id") + `
			LEFT JOIN cmdb.revision_member other_member ON other_member.tenant_id=rm.tenant_id AND other_member.revision_id=rm.revision_id
				AND other_member.section='assets' AND other_member.object_id=remote_endpoint.owner_asset_id
			LEFT JOIN cmdb.asset_version other_asset ON other_asset.tenant_id=rm.tenant_id AND other_asset.ci_id=other_member.assets_ref
				AND other_asset.revision=other_member.version_number`
		body += `||` + value + `||jsonb_strip_nulls(jsonb_build_object('local_port_name',local_endpoint.name,
			'remote_port_name',CASE WHEN other_asset.ci_id IS NOT NULL THEN remote_endpoint.name END,
			'remote_asset_id',other_asset.ci_id,'remote_display_name',other_asset.display_name))`
	default:
		body += `||(` + value + `)`
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `WITH page AS MATERIALIZED (
		SELECT * FROM cmdb.revision_network_member
		WHERE tenant_id=$1 AND revision_id=$2 AND section=$3 AND version_ref>$4
		AND ($6::uuid[] IS NULL OR object_id=ANY($6))
		AND ($7='00000000-0000-0000-0000-000000000000'::uuid OR object_id=$7)
		ORDER BY version_ref LIMIT $5
	) SELECT rm.version_ref,`+body+` FROM page rm
	JOIN cmdb.`+table+` p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.`+ref+`
	JOIN cmdb.revision_member ar ON ar.tenant_id=rm.tenant_id AND ar.revision_id=rm.revision_id AND ar.section='assets' AND ar.object_id=rm.object_id
	JOIN cmdb.asset_version av ON av.tenant_id=ar.tenant_id AND av.ci_id=ar.assets_ref AND av.revision=ar.version_number
	`+labels+` ORDER BY rm.version_ref`, m.TenantId, id, section, cursor.ID, limit+1, eligible, asset)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []c.CmdbPinnedNetworkRecord{}
	more := false
	var last uuid.UUID
	for rows.Next() {
		var version uuid.UUID
		var raw []byte
		if e = rows.Scan(&version, &raw); e != nil {
			return e
		}
		if len(items) == limit {
			more = true
			break
		}
		var value c.CmdbPinnedNetworkRecord
		if e = json.Unmarshal(raw, &value); e != nil {
			return e
		}
		items = append(items, value)
		last = version
	}
	if e = rows.Err(); e != nil {
		return e
	}
	var next *string
	if more {
		next = nextCatalogCursor(binding, strconv.Itoa(limit), last)
	}
	iam.JSON(w, 200, map[string]any{"cmdb_revision": m.CmdbRevision, "section": section, "items": items, "has_more": more, "next_cursor": next})
	return nil
}

func pinnedNetworkEndpoint(alias, section, identity string) string {
	table, ref, port := "network_port_period", "ports_ref", "NULL::uuid"
	if section == "interfaces" {
		table, ref, port = "network_interface_period", "interfaces_ref", "ep.port_id"
	}
	return ` LEFT JOIN LATERAL (
		SELECT ep.name,ep.owner_asset_id,` + port + ` AS port_id
		FROM cmdb.revision_member member JOIN cmdb.` + table + ` ep
			ON ep.tenant_id=member.tenant_id AND ep.period_id=member.` + ref + `
		WHERE member.tenant_id=rm.tenant_id AND member.revision_id=rm.revision_id
			AND member.section='` + section + `' AND member.object_id=` + identity + `
		ORDER BY (ep.fact_state='observed') DESC,ep.valid_from DESC,ep.period_id LIMIT 1
	) ` + alias + ` ON true `
}
