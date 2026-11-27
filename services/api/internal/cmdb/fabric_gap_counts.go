package cmdb

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

// FabricInputGapCounts reads authorized immutable members before a Release exists.
// It returns issue totals only. Interface and port observations aren't required.
func (s *Service) FabricInputGapCounts(ctx context.Context, db database.DBTX, p iam.Principal, revision uuid.UUID) (map[string]int, error) {
	if _, err := s.revisionAccess(importContext(ctx, &p), db, revision, false); err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
WITH members AS MATERIALIZED(
 SELECT * FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2
), spares AS MATERIALIZED (
 `+fabricSnapshotSpareIDs+`
), devices AS (
 SELECT v.ci_id,v.asset_type,
   coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,device_role}','') AS role,
   coalesce(v.attributes#>'{reviewed_import,engineering}','{}'::jsonb) AS engineering,
   EXISTS(SELECT 1 FROM members b
     JOIN cmdb.model_binding_period mb ON mb.tenant_id=b.tenant_id AND mb.period_id=b.bindings_ref
     JOIN members m ON m.section='models' AND m.models_ref=mb.model_revision_id
     WHERE b.section='bindings' AND b.object_id=v.ci_id) AS has_model
 FROM members a JOIN cmdb.asset_version v ON v.tenant_id=a.tenant_id AND v.ci_id=a.assets_ref AND v.revision=a.version_number
 WHERE a.section='assets' AND v.ci_id NOT IN (SELECT object_id FROM spares) AND `+fabricImplementationDevice+`
), endpoints AS MATERIALIZED(
 SELECT p.ci_id,p.owner_asset_id,true AS physical,false AS missing_purpose FROM members m
 JOIN cmdb.network_port_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.ports_ref WHERE m.section='ports'
 UNION ALL
 -- 现场发现的接口不携带规划用途，缺项只检查已登记的规划接口。
 SELECT i.ci_id,i.owner_asset_id,false,i.fact_state='planned' AND lower(i.network_purpose) IN ('','unknown','unassigned') FROM members m
 JOIN cmdb.network_interface_period i ON i.tenant_id=m.tenant_id AND i.period_id=m.interfaces_ref WHERE m.section='interfaces'
), coverage AS (
 SELECT owner_asset_id,bool_or(physical) AS has_port,bool_or(missing_purpose) AS missing_purpose
 FROM endpoints GROUP BY owner_asset_id
), links AS MATERIALIZED(
 SELECT cp.owner_asset_a_id AS owner_a,cp.owner_asset_b_id AS owner_b,
   c.technology,coalesce(nullif(cp.planning_fabric_type,''),nullif(cp.planning_network_purpose,''),'') AS family,
   ea.ci_id IS NULL OR eb.ci_id IS NULL AS missing_endpoint
 FROM members m
 JOIN cmdb.connection_period cp ON cp.tenant_id=m.tenant_id AND cp.period_id=m.connections_ref
 JOIN cmdb.physical_connection c ON c.tenant_id=cp.tenant_id AND c.ci_id=cp.connection_id
 LEFT JOIN endpoints ea ON ea.ci_id=c.endpoint_a_id AND ea.owner_asset_id=cp.owner_asset_a_id
 LEFT JOIN endpoints eb ON eb.ci_id=c.endpoint_b_id AND eb.owner_asset_id=cp.owner_asset_b_id
 WHERE m.section='connections' AND cp.owner_asset_a_id NOT IN (SELECT object_id FROM spares)
   AND cp.owner_asset_b_id NOT IN (SELECT object_id FROM spares)
), connected AS (
 SELECT x.id, bool_or(x.family IN ('compute','infiniband','roce') OR (x.family='' AND x.technology='infiniband')) AS has_compute,
   bool_or(x.family IN ('storage','storage_inband')) AS has_storage,
   bool_or(x.family IN ('management','inband','storage_inband')) AS has_management,
   bool_or(x.family IN ('oob','out_of_band','out_of_band_management')) AS has_oob,
   bool_or(x.technology='infiniband') AS has_ib,
   bool_or(x.technology='ethernet' AND x.family IN ('','compute','roce','ethernet')) AS has_ethernet,
   bool_or(x.family='') AS has_legacy
 FROM links l CROSS JOIN LATERAL (VALUES (l.owner_a,l.technology,l.family),(l.owner_b,l.technology,l.family)) x(id,technology,family)
 WHERE NOT l.missing_endpoint
 GROUP BY x.id
), broken AS (
 SELECT count(*) FROM links l WHERE l.missing_endpoint AND EXISTS(SELECT 1 FROM devices d WHERE d.ci_id IN(l.owner_a,l.owner_b))
)
SELECT d.asset_type,d.role,d.engineering,d.has_model,coalesce(c.has_port,false),
 coalesce(c.missing_purpose,false),l.id IS NOT NULL,(SELECT count FROM broken),
 coalesce(l.has_compute,false),coalesce(l.has_storage,false),coalesce(l.has_management,false),
 coalesce(l.has_oob,false),coalesce(l.has_ib,false),coalesce(l.has_ethernet,false),coalesce(l.has_legacy,false)
FROM devices d
LEFT JOIN coverage c ON c.owner_asset_id=d.ci_id
LEFT JOIN connected l ON l.id=d.ci_id`, p.TenantID, revision)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	hasDevices := false
	for rows.Next() {
		var kind, role string
		var raw []byte
		var model, port, purpose, connected, compute, storage, management, oob, ib, ethernet, legacy bool
		var broken int
		if err = rows.Scan(&kind, &role, &raw, &model, &port, &purpose, &connected, &broken, &compute, &storage, &management, &oob, &ib, &ethernet, &legacy); err != nil {
			return nil, err
		}
		hasDevices = true
		var engineering map[string]string
		if err = json.Unmarshal(raw, &engineering); err != nil {
			return nil, err
		}
		role = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(role)), "-", "_")
		isOOB := IsFabricOutOfBand(role) || IsFabricOutOfBand(engineering["network_plane"]) || IsFabricOutOfBand(engineering["plane"])
		if !legacy {
			switch {
			case isOOB:
				connected = oob
			case fabricUsesLoopback(kind, role) && kind != "router":
				connected = compute
			case role == "storage_switch", role == "storage_backend_switch":
				connected = storage
			case role == "management_switch", role == "inband_switch":
				connected = management
			}
		}
		missing := map[string]bool{
			"management_address": !hasFabricPrefix(engineering, "management_ip", "management_address"),
			"loopback_address":   fabricUsesLoopback(kind, role) && !isOOB && (ethernet || kind == "router" && !ib) && !hasFabricPrefix(engineering, "loopback_ip", "loopback_address"),
			"device_role":        role == "" || role == "unknown" || role == "unassigned" || role == "network_device",
			"model_revision":     !model,
			"ports":              !port,
			"interface_purpose":  purpose,
			"connections":        !connected,
		}
		for code, missing := range missing {
			if missing {
				counts[code]++
			}
		}
		counts["connection_endpoints"] = broken
	}
	if !hasDevices {
		counts["network_devices"] = 1
	}
	return counts, rows.Err()
}

// Match Fabric's inherited explicit-prefix rules. A host address or hostname
// without its prefix can be used for access but doesn't fill a configuration target.
func hasFabricPrefix(fields map[string]string, keys ...string) bool {
	for _, key := range keys {
		if prefix, err := netip.ParsePrefix(fields[key]); err == nil {
			return !prefix.Addr().IsUnspecified() && !prefix.Addr().IsMulticast()
		}
	}
	return false
}

func fabricUsesLoopback(kind, role string) bool {
	return kind == "router" || role == "leaf" || role == "spine" || role == "compute_leaf" || role == "compute_spine" || role == "super_spine" || role == "compute_super_spine"
}

// IsFabricOutOfBand recognizes registered roles and plane purposes, never asset names.
func IsFabricOutOfBand(value string) bool {
	value = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "-", "_")
	return value == "oob" || strings.HasPrefix(value, "oob_") || value == "out_of_band" || value == "out_of_band_management" || value == "assembly_management_switch"
}
