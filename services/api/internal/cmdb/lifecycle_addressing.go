package cmdb

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/lifecycle/evidence"
	"keel/services/api/internal/platform/database"
)

func readLifecycleAddressing(ctx context.Context, db database.DBTX, out *evidence.Snapshot, req evidence.Request, assets map[uuid.UUID]lifecycleAsset, args []any) error {
	out.Coverage["ipam"] = evidence.Coverage{State: "source_unavailable", Reason: "This CMDB revision does not bind a published IPAM assignment set."}
	if req.Baseline.Layer == "planned" || req.Baseline.Layer == "expected" || req.Baseline.Layer == "verified" {
		return nil
	}
	return queryLifecycleAddressing(ctx, db, out, assets, lifecycleAddressingSQL, args...)
}

const lifecycleAddressingSQL = `
SELECT p.asset_id,p.interface_id,p.period_id,p.addresses,p.provenance
FROM cmdb.revision_network_member rm
JOIN cmdb.network_address_configuration_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.address_config_ref
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='network_addressing' AND rm.object_id=ANY($3)
ORDER BY p.asset_id,p.interface_id`

func queryLifecycleAddressing(ctx context.Context, db database.DBTX, out *evidence.Snapshot, assets map[uuid.UUID]lifecycleAsset, query string, args ...any) error {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out.Coverage["ipam"] = evidence.Coverage{State: "not_observed", Reason: "The snapshot has no captured address readback for the selected devices."}
	for rows.Next() {
		var assetID, interfaceID, periodID uuid.UUID
		var addresses []netip.Prefix
		var raw []byte
		if err := rows.Scan(&assetID, &interfaceID, &periodID, &addresses, &raw); err != nil {
			return err
		}
		var provenance []c.CmdbProvenanceRef
		if err := json.Unmarshal(raw, &provenance); err != nil {
			return err
		}
		subject := assets[assetID].subject()
		subject.InterfaceID = &interfaceID
		refs := lifecycleRefs(out.Source, "address_readback", periodID, provenance)
		v4, v6 := make([]string, 0, len(addresses)), make([]string, 0, len(addresses))
		for _, address := range addresses {
			if address.Addr().Is4() {
				v4 = append(v4, address.String())
			} else {
				v6 = append(v6, address.String())
			}
		}
		for _, family := range []struct {
			name      string
			addresses []string
		}{{"ipv4", v4}, {"ipv6", v6}} {
			if len(family.addresses) == 0 {
				continue
			}
			slices.Sort(family.addresses)
			out.Records = append(out.Records, lifecycleRecord("ipam.assignment", interfaceID.String()+":"+family.name, subject, evidence.Value{Items: family.addresses}, refs))
		}
		out.Coverage["ipam"] = evidence.Coverage{State: "present", Reason: "Captured interface addresses are device readback. No published IPAM plan is inferred from them."}
	}
	return rows.Err()
}
