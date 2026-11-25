package cmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/lifecycle/evidence"
	"keel/services/api/internal/platform/database"
)

func lifecycleAssetIndex(assets []lifecycleAsset) ([]uuid.UUID, map[uuid.UUID]lifecycleAsset) {
	ids := make([]uuid.UUID, 0, len(assets))
	index := make(map[uuid.UUID]lifecycleAsset, len(assets))
	for _, asset := range assets {
		ids = append(ids, asset.ID)
		index[asset.ID] = asset
	}
	return ids, index
}

const lifecyclePresenceSelect = `
SELECT DISTINCT ON (o.ci_id,o.status) o.ci_id,o.status,o.observation_id,p.source_system,
 coalesce(nullif(o.assertion->>'evidence_ref',''),b.evidence_ref),b.source_revision_id,b.payload_hash,
 p.collector_id,b.collector_version,o.observed_at,o.received_at
FROM cmdb.fact_observation o
JOIN cmdb.observation_batch b ON b.tenant_id=o.tenant_id AND b.batch_id=o.batch_id
JOIN cmdb.observation_producer p ON p.tenant_id=b.tenant_id AND p.producer_id=b.producer_id`

const lifecyclePresenceFilter = `
WHERE o.tenant_id=$1 AND o.ci_id=ANY($3) AND p.project_id=$4
 AND ($5::uuid IS NULL OR p.deployment_id=$5)
 AND ((o.status='accepted' AND o.value_state='VALUE'
  AND o.field_path IN('identity.external_ref','hardware.inventory','software.installed','network.switch_software','network.interface_state','network.adjacency','network.device_configuration'))
 OR (o.status='conflict' AND o.field_path IN('identity.external_ref','hardware.inventory')))`

func readLifecyclePresence(ctx context.Context, db database.DBTX, snapshot uuid.UUID, tenant, project uuid.UUID, deployment *uuid.UUID, assets []lifecycleAsset, valid, known time.Time) error {
	ids, _ := lifecycleAssetIndex(assets)
	query := lifecyclePresenceSelect + `
 JOIN cmdb.revision_member rm ON rm.tenant_id=o.tenant_id AND rm.revision_id=$2 AND rm.section='observations' AND rm.observations_ref=o.observation_id` +
		lifecyclePresenceFilter
	args := []any{tenant, snapshot, ids, project, deployment}
	if snapshot == uuid.Nil {
		query = lifecyclePresenceSelect + lifecyclePresenceFilter + ` AND $2::uuid IS NOT NULL AND o.observed_at<=$6 AND o.received_at<=$7`
		args = append(args, valid, known)
	}
	query += ` ORDER BY o.ci_id,o.status,o.observed_at DESC,o.received_at DESC,o.observation_id DESC`
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[uuid.UUID]*lifecycleAsset, len(assets))
	for i := range assets {
		byID[assets[i].ID] = &assets[i]
	}
	for rows.Next() {
		var ci uuid.UUID
		var status, collector, version string
		var observed, received time.Time
		ref := evidence.Reference{Kind: "observation"}
		if err := rows.Scan(&ci, &status, &ref.ID, &ref.System, &ref.EvidenceRef, &ref.SourceRevision, &ref.Hash, &collector, &version, &observed, &received); err != nil {
			return err
		}
		ref.Provider, ref.ObservedAt, ref.ReceivedAt = collector+"@"+version, &observed, &received
		if status == "accepted" {
			byID[ci].ActualEvidence = &ref
		} else {
			byID[ci].Conflict = &ref
		}
	}
	return rows.Err()
}

func readLifecycleRevisionParts(ctx context.Context, db database.DBTX, out *evidence.Snapshot, m c.CmdbRevisionManifest, req evidence.Request, assets []lifecycleAsset) error {
	ids, byID := lifecycleAssetIndex(assets)
	args := []any{m.TenantId, m.CmdbRevision.RevisionId, ids}
	if lifecycleWant(req, "hardware") || lifecycleWant(req, "gpu") {
		expected := req.ComparisonType == "expected_observed" && req.Side == "left" || req.Baseline.Layer == "expected"
		expectedForScope := expected && len(req.Scope.ComponentIDs) == 0
		if lifecycleWant(req, "hardware") {
			coverage := evidence.Coverage{State: "present", Reason: "Captured physical components are positive evidence; the snapshot does not attest complete discovery."}
			if expected {
				coverage = evidence.Coverage{State: "present", Reason: "Only published component expectations captured with the binding are compared."}
			}
			if expected && !expectedForScope {
				coverage = evidence.Coverage{State: "source_unavailable", Reason: "Physical component IDs do not select model expectations without a recorded realization."}
			}
			out.Coverage["hardware"] = coverage
		}
		if expectedForScope {
			rows, err := queryLifecycleComponents(ctx, db, lifecycleExpectedSQL, args...)
			if err != nil {
				return err
			}
			appendLifecycleComponents(out, byID, rows, true)
		} else if !expected && req.Baseline.Layer != "planned" {
			rows, err := queryLifecycleComponents(ctx, db, lifecyclePhysicalSQL, append(args, req.Scope.ComponentIDs, req.Baseline.Layer)...)
			if err != nil {
				return err
			}
			appendLifecycleComponents(out, byID, rows, false)
			if lifecycleWant(req, "gpu") {
				if err := readLifecycleGPU(ctx, db, out, byID, rows, m.TenantId, m.CmdbRevision.RevisionId); err != nil {
					return err
				}
			}
		}
		if lifecycleWant(req, "hardware") && req.Baseline.Layer == "planned" {
			out.Coverage["hardware"] = evidence.Coverage{State: "source_unavailable", Reason: "Select an expected hardware comparison for model templates. Planning does not establish physical components."}
		}
		if lifecycleWant(req, "gpu") && (expected || req.Baseline.Layer == "planned") {
			out.Coverage["gpu"] = evidence.Coverage{State: "source_unavailable", Reason: "A model template does not assert physical GPU identities or observed topology."}
		}
	}
	if lifecycleWant(req, "placement") {
		out.Coverage["placement"] = evidence.Coverage{State: "present", Reason: "Only typed placement records are comparable. Missing observed placement is not proof of removal."}
		if err := queryLifecyclePlacement(ctx, db, out, req, byID, lifecyclePlacementSQL, args...); err != nil {
			return err
		}
	}
	if lifecycleWant(req, "connectivity") {
		out.Coverage["connectivity"] = evidence.Coverage{State: "present", Reason: "Only complete typed connections and scoped LLDP observations are compared. Absence requires independent collection coverage."}
		if err := queryLifecycleConnections(ctx, db, out, req, byID, lifecycleConnectionSQL, args...); err != nil {
			return err
		}
		switch req.Baseline.Layer {
		case "observed", "recorded", "":
			if err := readLifecycleLLDP(ctx, db, out, byID, lifecycleLLDPSQL, args...); err != nil {
				return err
			}
		}
	}
	if lifecycleWant(req, "ipam") {
		if err := readLifecycleAddressing(ctx, db, out, req, byID, args); err != nil {
			return err
		}
	}
	if lifecycleWant(req, "evidence") {
		out.Coverage["evidence"] = evidence.Coverage{State: "present", Reason: "Comparable records retain their originating CMDB or producer references."}
	}
	return nil
}

type lifecycleComponent struct {
	asset, id, ref uuid.UUID
	kind           string
	model          *uuid.UUID
	slot           *string
	quantity       int
	provenance     []c.CmdbProvenanceRef
}

const lifecycleExpectedSQL = `
SELECT p.asset_id,p.expectation_id,p.expectation_id,t.component_type,t.component_model_revision_id,st.slot_name,p.quantity,'[]'::jsonb
FROM cmdb.revision_member rm
JOIN cmdb.expected_component p ON p.tenant_id=rm.tenant_id AND p.expectation_id=rm.expected_components_ref
JOIN cmdb.component_template t ON t.model_revision_id=p.model_revision_id AND t.template_path=p.template_path
LEFT JOIN cmdb.slot_template st ON st.model_revision_id=t.model_revision_id AND st.template_path=t.slot_template_ref
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='expected_components' AND p.asset_id=ANY($3)
ORDER BY p.asset_id,t.component_type,p.expectation_id`

const lifecyclePhysicalSQL = `
SELECT p.root_asset_id,p.ci_id,p.period_id,h.component_type,p.model_revision_id,hs.slot_name,1,p.provenance
FROM cmdb.revision_member rm
JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref
JOIN cmdb.hardware_component h ON h.tenant_id=p.tenant_id AND h.ci_id=p.ci_id
LEFT JOIN cmdb.revision_member rs ON rs.tenant_id=rm.tenant_id AND rs.revision_id=rm.revision_id AND rs.section='slots' AND rs.object_id=p.slot_id
LEFT JOIN cmdb.hardware_slot hs ON hs.tenant_id=rs.tenant_id AND hs.ci_id=rs.slots_ref AND hs.parent_ci_id=p.root_asset_id
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='components' AND p.root_asset_id=ANY($3)
 AND (coalesce(cardinality($4::uuid[]),0)=0 OR p.ci_id=ANY($4))
 AND ($5::text<>'verified' OR p.fact_state='verified')
ORDER BY p.root_asset_id,h.component_type,p.ci_id`

func queryLifecycleComponents(ctx context.Context, db database.DBTX, query string, args ...any) ([]lifecycleComponent, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (lifecycleComponent, error) {
		var part lifecycleComponent
		var raw []byte
		if err := row.Scan(&part.asset, &part.id, &part.ref, &part.kind, &part.model, &part.slot, &part.quantity, &raw); err != nil {
			return part, err
		}
		return part, json.Unmarshal(raw, &part.provenance)
	})
}

func appendLifecycleComponents(out *evidence.Snapshot, assets map[uuid.UUID]lifecycleAsset, components []lifecycleComponent, expected bool) {
	type componentGroup struct {
		asset      uuid.UUID
		kind       string
		count      float64
		complete   bool
		modelSlots []string
		refs       []evidence.Reference
	}
	groups := map[string]*componentGroup{}
	kind := "physical_component"
	if expected {
		kind = "expected_component"
	}
	for _, p := range components {
		key := p.asset.String() + ":" + p.kind
		g := groups[key]
		if g == nil {
			g = &componentGroup{asset: p.asset, kind: p.kind, complete: true}
			groups[key] = g
		}
		g.count += float64(p.quantity)
		g.refs = append(g.refs, lifecycleRefs(out.Source, kind, p.ref, p.provenance)...)
		if p.slot == nil || p.model == nil || p.quantity != 1 {
			g.complete = false
			continue
		}
		g.modelSlots = append(g.modelSlots, strings.ToLower(strings.TrimSpace(*p.slot))+"="+p.model.String())
	}
	for key, g := range groups {
		subject := assets[g.asset].subject()
		out.Records = append(out.Records, lifecycleRecord("hardware.count", key, subject, evidence.Value{Number: &g.count, Unit: "count", Text: &g.kind}, g.refs))
		if g.complete {
			slices.Sort(g.modelSlots)
			record := lifecycleRecord("hardware.composition", key, subject, evidence.Value{Items: g.modelSlots, Text: &g.kind}, g.refs)
			for i := 1; i < len(g.modelSlots); i++ {
				prev, _, _ := strings.Cut(g.modelSlots[i-1], "=")
				slot, _, _ := strings.Cut(g.modelSlots[i], "=")
				if slot == prev {
					record.State = "conflict"
					record.Explanation = "Slot names do not identify one unique component in this asset."
					break
				}
			}
			out.Records = append(out.Records, record)
		}
	}
}

const lifecyclePlacementSQL = `
SELECT p.asset_id,p.rack_id,p.placement_id,p.fact_state,p.u_start::double precision,p.u_height::double precision,p.mounting_face,p.provenance
FROM cmdb.revision_member rm
JOIN cmdb.rack_placement_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.placements_ref
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='placements' AND p.asset_id=ANY($3)
ORDER BY p.asset_id,p.fact_state,p.placement_id`

func queryLifecyclePlacement(ctx context.Context, db database.DBTX, out *evidence.Snapshot, req evidence.Request, assets map[uuid.UUID]lifecycleAsset, query string, args ...any) error {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var assetID, rack, placement uuid.UUID
		var state, face string
		var start, height float64
		var raw []byte
		if err := rows.Scan(&assetID, &rack, &placement, &state, &start, &height, &face, &raw); err != nil {
			return err
		}
		if !eligibleLayer(req.Baseline.Layer, state) {
			continue
		}
		key := assetID.String()
		if req.Baseline.Layer == "" || req.Baseline.Layer == "recorded" {
			key += ":" + state
		}
		var provenance []c.CmdbProvenanceRef
		if err := json.Unmarshal(raw, &provenance); err != nil {
			return err
		}
		value := evidence.Value{IDs: []uuid.UUID{rack}, Items: []string{
			"face=" + face, fmt.Sprintf("u_start=%g", start), fmt.Sprintf("u_height=%g", height),
		}}
		out.Records = append(out.Records, lifecycleRecord("placement.location", key, assets[assetID].subject(), value, lifecycleRefs(out.Source, "placement", placement, provenance)))
	}
	return rows.Err()
}

const lifecycleConnectionSQL = `
SELECT p.owner_asset_a_id,p.owner_asset_b_id,c.ci_id,c.endpoint_a_id,c.endpoint_b_id,c.cable_id,c.technology,p.fact_state,p.provenance,c.physical_port_a_id,c.physical_port_b_id
FROM cmdb.revision_member rm
JOIN cmdb.connection_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.connections_ref
JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='connections'
 AND (p.owner_asset_a_id=ANY($3) OR p.owner_asset_b_id=ANY($3))
ORDER BY c.ci_id`

func queryLifecycleConnections(ctx context.Context, db database.DBTX, out *evidence.Snapshot, req evidence.Request, assets map[uuid.UUID]lifecycleAsset, query string, args ...any) error {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	expected := lifecycleNeighbors{}
	for rows.Next() {
		var a, b, id, endpointA, endpointB, portA, portB uuid.UUID
		var cable *uuid.UUID
		var state, technology string
		var raw []byte
		if err := rows.Scan(&a, &b, &id, &endpointA, &endpointB, &cable, &technology, &state, &raw, &portA, &portB); err != nil {
			return err
		}
		if !eligibleLayer(req.Baseline.Layer, state) {
			continue
		}
		var provenance []c.CmdbProvenanceRef
		if err := json.Unmarshal(raw, &provenance); err != nil {
			return err
		}
		asset, selected := assets[a]
		if !selected {
			asset = assets[b]
		}
		subject := asset.subject()
		subject.RelationshipID = &id
		ids := []uuid.UUID{endpointA, endpointB}
		slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		if cable != nil {
			ids = append(ids, *cable)
		}
		key := id.String()
		if cable != nil {
			key = cable.String()
		}
		if req.Baseline.Layer == "" || req.Baseline.Layer == "recorded" {
			key += ":" + state
		}
		record := lifecycleRecord("connectivity.endpoints", key, subject, evidence.Value{IDs: ids, Text: &technology}, lifecycleRefs(out.Source, "connection", id, provenance))
		record.AssetMembers = []uuid.UUID{a, b}
		record.PortMembers = []uuid.UUID{portA, portB}
		out.Records = append(out.Records, record)
		// CMDB’s canonical connection stores the physical Port IDs even when the
		// entered endpoint was an Interface. LLDP applies to Ethernet ports.
		if req.Baseline.Layer == "planned" && state == "planned" && technology == "ethernet" {
			refs := lifecycleRefs(out.Source, "planned_connection", id, provenance)
			if local, inScope := assets[a]; inScope {
				end := local.subject()
				end.RelationshipID = &id
				expected.add(end, portA, portB, refs)
			}
			if local, inScope := assets[b]; inScope {
				end := local.subject()
				end.RelationshipID = &id
				expected.add(end, portB, portA, refs)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	expected.appendTo(out)
	return nil
}

const lifecycleLLDPSQL = `
SELECT rm.object_id,p.period_id,p.local_port_id,p.remote_port_id,p.provenance
FROM cmdb.revision_network_member rm
JOIN cmdb.network_adjacency_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.adjacency_ref
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='network_adjacencies' AND p.protocol='lldp' AND rm.object_id=ANY($3)
 AND EXISTS(SELECT 1 FROM cmdb.revision_member port WHERE port.tenant_id=rm.tenant_id AND port.revision_id=rm.revision_id
  AND port.section='ports' AND port.object_id=p.remote_port_id)
ORDER BY p.local_port_id,p.remote_port_id,p.period_id`

func readLifecycleLLDP(ctx context.Context, db database.DBTX, out *evidence.Snapshot, assets map[uuid.UUID]lifecycleAsset, query string, args ...any) error {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	observed := lifecycleNeighbors{}
	for rows.Next() {
		var assetID, ref, local, remote uuid.UUID
		var raw []byte
		if err := rows.Scan(&assetID, &ref, &local, &remote, &raw); err != nil {
			return err
		}
		var provenance []c.CmdbProvenanceRef
		if err := json.Unmarshal(raw, &provenance); err != nil {
			return err
		}
		observed.add(assets[assetID].subject(), local, remote, lifecycleRefs(out.Source, "network_adjacency", ref, provenance))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	observed.appendTo(out)
	return nil
}

// Each direction compares one stable local Port with its recorded neighbor.
// Repeated captures of the same neighbor retain their references on one record.
type lifecycleNeighbors map[uuid.UUID]evidence.Record

func (neighbors lifecycleNeighbors) add(subject evidence.Subject, local, remote uuid.UUID, refs []evidence.Reference) {
	record, ok := neighbors[local]
	if !ok {
		subject.InterfaceID = &local
		record = lifecycleRecord("connectivity.lldp", local.String(), subject, evidence.Value{IDs: []uuid.UUID{remote}}, refs)
	} else {
		record.Evidence = append(record.Evidence, refs...)
		if !slices.Contains(record.Value.IDs, remote) {
			record.Value.IDs = append(record.Value.IDs, remote)
			record.State = "conflict"
			record.Explanation = "Multiple neighbors are recorded for this port in the selected source."
		}
	}
	neighbors[local] = record
}

func (neighbors lifecycleNeighbors) appendTo(out *evidence.Snapshot) {
	for _, record := range neighbors {
		slices.SortFunc(record.Value.IDs, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		out.Records = append(out.Records, record)
	}
}
