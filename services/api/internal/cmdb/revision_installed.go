package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

type ProvisionSoftwareEvidenceReader func(context.Context, iam.Principal, uuid.UUID, uuid.UUID) ([]uuid.UUID, error)

func (s *Service) revisionInstalledEngineering(w http.ResponseWriter, r *http.Request, m c.CmdbRevisionManifest, section string, asset uuid.UUID, working bool) error {
	if asset == uuid.Nil || r.URL.Query().Get("fabric_delivery_id") != "" {
		return iam.Invalid
	}
	var deliveryID uuid.UUID
	if !working {
		delivery, err := s.topologyProvisionDelivery(r, m)
		if err != nil {
			return err
		}
		if !slices.Contains(delivery.AssetIds, asset) {
			return iam.Missing
		}
		deliveryID = delivery.DeliveryId
	}
	id := m.CmdbRevision.RevisionId
	if section == "network_interface_states" || section == "network_addressing" {
		return s.revisionNetworkEngineering(w, r, id, m, section, asset, deliveryID)
	}
	projection, ok := installedProjections[section]
	if !ok {
		return iam.Invalid
	}
	key := "installed-engineering:" + deliveryID.String() + ":" + m.CmdbRevision.SnapshotHash + ":" + section + ":" + asset.String()
	cursor, binding, limit, err := catalogCursor(r, key)
	if err != nil {
		return err
	}
	args := []any{m.TenantId, id, []uuid.UUID{asset}, projection.section, cursor.ID, limit + 1}
	if section == "observed_software_facts" && working {
		projection = provisionProjections[section]
		projection.predicate += ` AND o.status='accepted' AND EXISTS(
 SELECT 1 FROM cmdb.observation_batch b JOIN cmdb.observation_producer p USING(tenant_id,producer_id)
 JOIN cmdb.revision rev ON rev.tenant_id=p.tenant_id AND rev.revision_id=rm.revision_id
 WHERE b.tenant_id=o.tenant_id AND b.batch_id=o.batch_id AND p.source_system='provision'
 AND p.project_id=rev.project_id AND p.deployment_id IS NOT DISTINCT FROM rev.deployment_id)`
	} else if section == "observed_software_facts" {
		if s.ProvisionSoftwareEvidence == nil {
			return iam.Unavailable
		}
		actor := *iam.Current(r)
		actor.ProjectID, actor.DeploymentID = &m.ProjectId, m.DeploymentId
		ids, err := s.ProvisionSoftwareEvidence(r.Context(), actor, deliveryID, asset)
		if err != nil {
			return err
		}
		args = append(args, ids)
	}
	filterJoin := projection.filterJoin
	if filterJoin == "" {
		filterJoin = projection.join
	}
	filter := ` FROM cmdb.revision_member rm ` + filterJoin + `
		WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section=$4 AND (` + projection.predicate + `)`
	page := `SELECT rm.*` + filter + ` AND rm.version_ref>$5 ORDER BY rm.version_ref LIMIT $6`
	if section == "observed_facts" {
		// 同一部件可能在多次装机回采中出现。先按冻结时点选择最新已调和的值，再分页。
		page = `SELECT * FROM (SELECT DISTINCT ON(rm.object_id) rm.*` + filter + `
			ORDER BY rm.object_id,o.observed_at DESC,o.received_at DESC,rm.version_ref DESC
		) latest WHERE version_ref>$5 ORDER BY version_ref LIMIT $6`
	} else if working && section == "observed_software_facts" {
		const field = `(o.assertion#>>'{value,software_family}'),(o.assertion#>>'{value,component_ci_id}')`
		page = `SELECT * FROM (SELECT DISTINCT ON(` + field + `) rm.*` + filter +
			` ORDER BY ` + field + `,o.observed_at DESC,o.received_at DESC,rm.version_ref DESC
		) latest WHERE version_ref>$5 ORDER BY version_ref LIMIT $6`
	}
	rows, err := s.IAM.Pool.Query(r.Context(), projection.prefix+`
	SELECT rm.version_ref,`+projection.body+` FROM (`+page+`) rm `+projection.join+` ORDER BY rm.version_ref`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]any, 0, limit)
	var last uuid.UUID
	var next *string
	for rows.Next() {
		var ref uuid.UUID
		var raw []byte
		if err = rows.Scan(&ref, &raw); err != nil {
			return err
		}
		if len(items) == limit {
			next = nextCatalogCursor(binding, strconv.Itoa(limit), last)
			break
		}
		record := projection.value()
		if err = json.Unmarshal(raw, record); err != nil {
			return err
		}
		items, last = append(items, record), ref
	}
	if err = rows.Err(); err != nil {
		return err
	}
	iam.JSON(w, 200, map[string]any{"cmdb_revision": m.CmdbRevision, "section": section, "items": items, "has_more": next != nil, "next_cursor": next})
	return nil
}

var installedProjections = func() map[string]provisionProjection {
	out := make(map[string]provisionProjection)
	fromInput := func(section, filter string) {
		p := provisionProjections[section]
		p.predicate += " AND " + filter
		out[section] = p
	}
	for _, section := range []string{"components", "interfaces", "ports"} {
		fromInput(section, "p.fact_state IN ('observed','verified')")
	}
	const actualComponent = `EXISTS(SELECT 1 FROM cmdb.revision_member member JOIN cmdb.hardware_component_period actual
		ON actual.tenant_id=member.tenant_id AND actual.period_id=member.components_ref
		WHERE member.tenant_id=rm.tenant_id AND member.revision_id=rm.revision_id AND member.section='components'
		AND member.object_id=COMPONENT_ID AND actual.root_asset_id=ANY($3) AND actual.fact_state IN('observed','verified'))`
	ownedComponent := func(id string) string { return strings.ReplaceAll(actualComponent, "COMPONENT_ID", id) }
	fromInput("realizations", ownedComponent("p.component_id"))
	fromInput("external_refs", `p.verification_state='verified' AND (rm.object_id=ANY($3) OR `+ownedComponent("rm.object_id")+`
		OR EXISTS(SELECT 1 FROM cmdb.revision_member iref JOIN cmdb.network_interface_period i
		 ON i.tenant_id=iref.tenant_id AND i.period_id=iref.interfaces_ref
		 WHERE iref.tenant_id=rm.tenant_id AND iref.revision_id=rm.revision_id AND iref.section='interfaces' AND iref.object_id=rm.object_id
		 AND i.owner_asset_id=ANY($3) AND i.fact_state='observed'))`)
	fromInput("observed_software_facts", "o.observation_id=ANY($7::uuid[])")
	inventory := provisionProjections["observed_facts"]
	// 调和决定与原观测分开保存。实际设备只显示冻结版本已关联的部件观测。
	inventory.predicate = ownedComponent("rm.object_id") + ` AND o.field_path='hardware.inventory' AND o.value_state='VALUE'
	 AND (o.status='accepted' OR (o.status='candidate' AND EXISTS (
	  SELECT 1 FROM cmdb.identity_decision d JOIN cmdb.revision frozen ON frozen.tenant_id=d.tenant_id AND frozen.revision_id=rm.revision_id
	  WHERE d.tenant_id=o.tenant_id AND d.observation_id=o.observation_id AND d.target_ci_id=rm.object_id
	    AND d.decision IN ('same_ci','separate_ci') AND d.decided_at<=frozen.known_at)))`
	inventory.body = strings.Replace(inventory.body, "'ci_id',o.ci_id", "'ci_id',rm.object_id", 1)
	out["observed_facts"] = inventory
	// PCIe and NVLink describe the installed hardware, separate from physical cabling.
	for _, section := range []string{"relationships", "placements"} {
		base := revisionEngineeringQueries[section]
		predicate := "p.asset_id=ANY($3)"
		value := provisionItem[c.CmdbPlacement]
		if section == "relationships" {
			predicate = "(" + ownedComponent("p.from_ci_id") + " OR " + ownedComponent("p.to_ci_id") + ")"
			value = provisionItem[c.CmdbRelationship]
		}
		out[section] = provisionProjection{section: base.section, join: base.join, predicate: predicate + " AND p.fact_state IN ('observed','verified')", body: base.body, value: value}
	}
	out["mig_resources"] = provisionProjection{
		section: "mig_resources",
		join: `JOIN cmdb.mig_resource_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.mig_resources_ref
		JOIN cmdb.mig_resource m ON m.tenant_id=p.tenant_id AND m.ci_id=p.ci_id`,
		predicate: ownedComponent("m.parent_gpu_ci_id"),
		body:      strings.ReplaceAll(migStateJSON, "p.recorded_to", "NULL"),
		value:     provisionItem[c.CmdbMIGResourceState],
	}
	out["installations"] = provisionProjection{
		section: "installations",
		join: `JOIN cmdb.component_installation p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.installations_ref
		JOIN cmdb.revision_member sm ON sm.tenant_id=rm.tenant_id AND sm.revision_id=rm.revision_id AND sm.section='slots' AND sm.object_id=p.slot_id
		JOIN cmdb.hardware_slot slot ON slot.tenant_id=sm.tenant_id AND slot.ci_id=sm.slots_ref
		JOIN cmdb.revision_member cm ON cm.tenant_id=rm.tenant_id AND cm.revision_id=rm.revision_id AND cm.section='components' AND cm.object_id=p.component_id`,
		predicate: "p.asset_id=ANY($3) AND " + ownedComponent("p.component_id"),
		body:      `to_jsonb(p)||jsonb_build_object('recorded_to',NULL,'slot_name',slot.slot_name,'component_display_name',cm.display_name)`,
		value:     provisionItem[c.CmdbComponentInstallation],
	}
	return out
}()
