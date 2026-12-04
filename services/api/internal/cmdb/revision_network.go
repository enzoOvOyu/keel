package cmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"time"
)

var networkRevisionSections = []struct{ name, table, ref, owner, endpointSection, endpointTable, endpointRef string }{
	{"network_software", "network_software_period", "software_ref", "p.asset_id", "", "", ""},
	{"network_interface_states", "network_interface_state_period", "interface_state_ref", "p.interface_id", "interfaces", "network_interface_period", "interfaces_ref"},
	{"network_adjacencies", "network_adjacency_period", "adjacency_ref", "p.local_port_id", "ports", "network_port_period", "ports_ref"},
	{"network_baselines", "network_baseline_period", "baseline_ref", "p.asset_id", "", "", ""},
	{"network_port_configurations", "network_port_configuration_period", "port_config_ref", "p.asset_id", "", "", ""},
	{"network_routing", "network_routing_configuration_period", "routing_ref", "p.asset_id", "", "", ""},
	{"network_roce", "network_roce_configuration_period", "roce_ref", "p.asset_id", "", "", ""},
	{"network_addressing", "network_address_configuration_period", "address_config_ref", "p.asset_id", "", "", ""},
}

func captureNetworkMembers(r *http.Request, tx pgx.Tx, tenant, id uuid.UUID, valid, known time.Time) (map[string][]revisionTuple, error) {
	out := map[string][]revisionTuple{}
	for _, section := range networkRevisionSections {
		body := "to_jsonb(p)-'recorded_to'"
		if section.name == "network_routing" {
			body += `-ARRAY['ipv4_unicast_enabled','ipv6_unicast_enabled','advertised_ipv4_prefixes','advertised_ipv6_prefixes','ebgp_multipath_relax']
				||jsonb_strip_nulls(jsonb_build_object('ipv4_unicast_enabled',p.ipv4_unicast_enabled,'ipv6_unicast_enabled',p.ipv6_unicast_enabled,
				'advertised_ipv4_prefixes',p.advertised_ipv4_prefixes,'advertised_ipv6_prefixes',p.advertised_ipv6_prefixes,'ebgp_multipath_relax',p.ebgp_multipath_relax))`
			body += "||jsonb_build_object('peers',coalesce((SELECT jsonb_agg(to_jsonb(x)ORDER BY peer)FROM cmdb.network_bgp_peer_configuration x WHERE routing_period_id=p.period_id),'[]'::jsonb),'bfd_profiles',coalesce((SELECT jsonb_agg(to_jsonb(x)ORDER BY name)FROM cmdb.network_bfd_profile_configuration x WHERE routing_period_id=p.period_id),'[]'::jsonb))"
		}
		if section.name == "network_addressing" {
			body += `-'ipv4_forwarding'||jsonb_strip_nulls(jsonb_build_object('ipv4_forwarding',p.ipv4_forwarding))`
		}
		if section.name == "network_roce" {
			body += "||jsonb_build_object('traffic_mapping',coalesce((SELECT jsonb_agg(to_jsonb(x)ORDER BY priority)FROM cmdb.network_roce_traffic_mapping x WHERE roce_period_id=p.period_id),'[]'::jsonb),'buffer_pools',coalesce((SELECT jsonb_agg(to_jsonb(x)ORDER BY name)FROM cmdb.network_roce_buffer_pool x WHERE roce_period_id=p.period_id),'[]'::jsonb))"
		}
		owner, withOwners, ownerJoin := section.owner, "", ""
		member := owner + ` IN(` + revisionAssetSet + `)`
		if section.endpointSection != "" {
			// 在快照中一次解析端点的稳定设备归属，避免逐条观测重复定位。
			withOwners = `WITH endpoint_owners AS MATERIALIZED (
				SELECT DISTINCT ON (m.object_id) m.object_id,e.owner_asset_id
				FROM cmdb.revision_member m JOIN cmdb.` + section.endpointTable + ` e
				  ON e.tenant_id=m.tenant_id AND e.period_id=m.` + section.endpointRef + `
				WHERE m.tenant_id=$1 AND m.revision_id=$2 AND m.section='` + section.endpointSection + `'
				ORDER BY m.object_id,m.version_ref
			) `
			ownerJoin = ` JOIN endpoint_owners o ON o.object_id=` + section.owner
			owner = "o.owner_asset_id"
			member = `coalesce(o.owner_asset_id IN(` + revisionAssetSet + `),false)`
		}
		rows, e := tx.Query(r.Context(), withOwners+`SELECT `+owner+`,p.period_id,`+body+` FROM cmdb.`+section.table+` p`+ownerJoin+` WHERE p.tenant_id=$1 AND `+member+revisionTime+` ORDER BY p.period_id`, tenant, id, valid, known)
		if e != nil {
			return nil, e
		}
		tuples := []revisionTuple{}
		data := [][]any{}
		for rows.Next() {
			var asset, version uuid.UUID
			var raw json.RawMessage
			if e = rows.Scan(&asset, &version, &raw); e != nil {
				rows.Close()
				return nil, e
			}
			var v any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if e = decoder.Decode(&v); e != nil {
				rows.Close()
				return nil, e
			}
			hash := revisionHash(v)
			tuples = append(tuples, revisionTuple{Object: asset, Version: version, Hash: hash})
			data = append(data, []any{tenant, id, section.name, asset, version, hash, version})
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, e
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "revision_network_member"}, []string{"tenant_id", "revision_id", "section", "object_id", "version_ref", "content_hash", section.ref}, pgx.CopyFromRows(data)); e != nil {
			return nil, e
		}
		out[section.name] = tuples
	}
	return out, nil
}

// 交付快照是 Fabric 的业务动作，NE 可捕获其项目内可见的事实，无需获得资产编辑权限。
func (s *Service) CaptureFabricDeliveryRevision(ctx context.Context, p iam.Principal, delivery, release uuid.UUID, valid time.Time) (c.CmdbRevisionManifest, error) {
	if p.ProjectID == nil || delivery == uuid.Nil || release == uuid.Nil {
		return c.CmdbRevisionManifest{}, iam.Invalid
	}
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "fabric.configure", true); e != nil {
		return c.CmdbRevisionManifest{}, e
	}
	key := "fabric-delivery:" + delivery.String()
	in := c.CmdbRevisionCreate{ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, ValidAt: valid,
		SourceRevisionIds: []string{key, "kickoff:" + release.String()}}
	return s.captureEngineeringRevision(ctx, p, key, in, "fabric.configure", "cmdb.assets.read", false)
}

// CaptureEngineeringRevision includes the rack context needed to read the same
// Provision delivery in Topology. The delivered device set belongs to Provision.
func (s *Service) CaptureEngineeringRevision(ctx context.Context, p iam.Principal, key string, in c.CmdbRevisionCreate) (c.CmdbRevisionManifest, error) {
	return s.captureEngineeringRevision(ctx, p, key, in, "cmdb.assets.update", "cmdb.assets.update", true)
}

func (s *Service) captureEngineeringRevision(ctx context.Context, p iam.Principal, key string, in c.CmdbRevisionCreate, permission, visibility string, placementContext bool) (c.CmdbRevisionManifest, error) {
	r := importContext(ctx, &p)
	// This internal delivery command captures now on its first call. Reusing the
	// durable business key returns that exact first snapshot after a Fabric retry;
	// the public revision HTTP command retains its strict request-hash semantics.
	if in.AssetIds == nil {
		var raw []byte
		e := s.IAM.Pool.QueryRow(ctx, `SELECT response FROM cmdb.command_receipt WHERE tenant_id=$1 AND actor_id=$2 AND operation='cmdb.revision.capture' AND idempotency_key=$3`, p.TenantID, p.UserID, key).Scan(&raw)
		if e == nil {
			var saved c.CmdbRevisionResponse
			if e = json.Unmarshal(raw, &saved); e != nil {
				return c.CmdbRevisionManifest{}, e
			}
			m := saved.Data
			if m.ProjectId != in.ProjectId || !reflect.DeepEqual(m.DeploymentId, in.DeploymentId) || !reflect.DeepEqual(m.SourceRevisionIds, in.SourceRevisionIds) {
				return m, iam.Conflict
			}
			return s.ReadRevision(ctx, p, m.CmdbRevision.RevisionId)
		}
		if e != pgx.ErrNoRows {
			return c.CmdbRevisionManifest{}, e
		}
	}
	r.Header.Set("Idempotency-Key", key)
	result, e := s.commandTransaction(r, p.TenantID, "cmdb.revision.capture", in, func(tx pgx.Tx, id uuid.UUID) error {
		_, err := s.revisionAccess(r, tx, id, visibility == "cmdb.assets.update")
		return err
	}, func(tx pgx.Tx) (commandResult, error) {
		return s.captureRevision(r, tx, in, permission, visibility, placementContext, true)
	}, true)
	var response c.CmdbRevisionResponse
	if e == nil {
		e = json.Unmarshal(result.Body, &response)
	}
	return response.Data, e
}
