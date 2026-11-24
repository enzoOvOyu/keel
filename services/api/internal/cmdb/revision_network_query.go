package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strconv"
)

func (s *Service) revisionNetworkEngineering(w http.ResponseWriter, r *http.Request, id uuid.UUID, m c.CmdbRevisionManifest, section string) error {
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
	cursor, binding, limit, e := catalogCursor(r, "network-engineering:"+id.String()+":"+m.CmdbRevision.SnapshotHash+":"+section)
	if e != nil {
		return e
	}
	body := `jsonb_build_object('asset_id',rm.object_id,'display_name',av.display_name,'period_id',p.period_id,'kind',rm.section,'fact_state','observed','valid_from',p.valid_from,'provenance',p.provenance)`
	value := `jsonb_strip_nulls(to_jsonb(p)-ARRAY['tenant_id','asset_id','period_id','fact_state','valid_from','valid_to','recorded_from','recorded_to','provenance'])`
	switch section {
	case "network_baselines":
		body += `||jsonb_build_object('configuration',jsonb_build_object('baseline',` + value + `))`
	case "network_port_configurations":
		body += `||jsonb_build_object('configuration',jsonb_build_object('ports',jsonb_build_array(` + value + `)))`
	case "network_routing":
		body += `||jsonb_build_object('configuration',jsonb_build_object('routing',` + value + `||jsonb_build_object('peers',coalesce((SELECT jsonb_agg(to_jsonb(x)-'routing_period_id'ORDER BY peer)FROM cmdb.network_bgp_peer_configuration x WHERE routing_period_id=p.period_id),'[]'::jsonb),'bfd_profiles',coalesce((SELECT jsonb_agg(to_jsonb(x)-'routing_period_id'ORDER BY name)FROM cmdb.network_bfd_profile_configuration x WHERE routing_period_id=p.period_id),'[]'::jsonb))))`
	case "network_roce":
		body += `||jsonb_build_object('configuration',jsonb_build_object('roce',` + value + `||jsonb_build_object('traffic_mapping',coalesce((SELECT jsonb_agg(to_jsonb(x)-'roce_period_id'ORDER BY priority)FROM cmdb.network_roce_traffic_mapping x WHERE roce_period_id=p.period_id),'[]'::jsonb),'buffer_pools',coalesce((SELECT jsonb_agg(to_jsonb(x)-'roce_period_id'ORDER BY name)FROM cmdb.network_roce_buffer_pool x WHERE roce_period_id=p.period_id),'[]'::jsonb))))`
	case "network_addressing":
		body += `||jsonb_build_object('interface_id',p.interface_id,'configuration',jsonb_build_object('addressing',jsonb_build_array(` + networkAddressJSON + `)))`
	default:
		body += `||(` + value + `)`
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT rm.version_ref,`+body+` FROM cmdb.revision_network_member rm JOIN cmdb.`+table+` p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.`+ref+` JOIN cmdb.revision_member ar ON ar.tenant_id=rm.tenant_id AND ar.revision_id=rm.revision_id AND ar.section='assets' AND ar.object_id=rm.object_id JOIN cmdb.asset_version av ON av.tenant_id=ar.tenant_id AND av.ci_id=ar.assets_ref AND av.revision=ar.version_number WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section=$3 AND rm.version_ref>$4 ORDER BY rm.version_ref LIMIT $5`, m.TenantId, id, section, cursor.ID, limit+1)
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
