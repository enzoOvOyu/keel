package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

// Complete the reviewed import in its caller-owned transaction. Source values
// remain planned and evidence-backed even when a catalog configuration is absent.
func (s *Service) ApplyImportDetails(ctx context.Context, tx pgx.Tx, p iam.Principal, evidence ports.ImportEvidence, project uuid.UUID, dep *uuid.UUID, out ports.ImportResult, in ports.ReviewedImportDetails) (ports.ImportResult, error) {
	if evidence.DecisionID == uuid.Nil || len(evidence.EvidenceIDs) == 0 {
		return out, iam.Invalid
	}
	if err := s.Projects.CheckEngineeringScope(ctx, tx, &p, project, dep, "cmdb.assets.update", true); err != nil {
		return out, err
	}
	r := importContext(context.WithValue(ctx, importEvidenceKey{}, evidence), &p)
	if out.Revisions == nil {
		out.Revisions = map[string]int64{}
	}
	switch in.EntityType {
	case "device":
		if in.ModelName == "" && in.Manufacturer == "" && in.DeviceRole == "" && in.RackName == "" && in.UStart == 0 && in.UHeight == 0 && len(in.Engineering) == 0 {
			return out, nil
		}
		if _, err := s.authorize(r, tx, out.CIID, "cmdb.assets.update"); err != nil {
			return out, err
		}
		if in.RackName != "" {
			rack, err := s.resolveImportedRack(r, tx, evidence, project, dep, in)
			if err != nil {
				return out, err
			}
			in.RackID = rack
		}
		rev, err := s.recordImportDetails(r, tx, out.CIID, in, evidence)
		if err != nil {
			return out, err
		}
		out.Revision = rev
		out.Revisions[out.CIID.String()] = rev
		if in.RackID != nil && in.UStart > 0 && in.UHeight > 0 && (in.MountingFace == "front" || in.MountingFace == "rear" || in.MountingFace == "both") {
			if err := s.materializeSourcePlacement(r, tx, evidence, out.CIID, in); err != nil {
				return out, err
			}
			for _, id := range []uuid.UUID{out.CIID, *in.RackID} {
				var revision int64
				if err := tx.QueryRow(ctx, `SELECT revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, id).Scan(&revision); err != nil {
					return out, err
				}
				out.Revisions[id.String()] = revision
			}
			out.Revision = out.Revisions[out.CIID.String()]
		}
	case "interface":
		fields := map[string]string{}
		for key, value := range in.Engineering {
			if strings.HasPrefix(key, "interface_address.") || key == "management_ip" || key == "management_interface" || key == "loopback_ip" || key == "loopback_interface" {
				fields[key] = value
			}
		}
		if len(fields) == 0 {
			return out, nil
		}
		rev, err := s.recordImportDetails(r, tx, out.CIID, ports.ReviewedImportDetails{EntityType: "interface", Engineering: fields}, evidence)
		if err != nil {
			return out, err
		}
		out.Revision = rev
		out.Revisions[out.CIID.String()] = rev
	case "physical_connection":
		return s.enrichImportedConnection(r, tx, evidence, project, dep, out, in)
	}
	return out, nil
}

func (s *Service) recordImportDetails(r *http.Request, tx pgx.Tx, id uuid.UUID, in ports.ReviewedImportDetails, evidence ports.ImportEvidence) (int64, error) {
	var value any = in
	if in.EntityType == "interface" {
		value = map[string]any{"engineering": in.Engineering}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return 0, err
	}
	var revision int64
	if err = tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, iam.Current(r).TenantID, id).Scan(&revision); err != nil {
		return 0, err
	}
	// Typed source metadata retains incomplete location/specification evidence;
	// it is not an observed component or a validated rack occupancy assertion.
	patch := map[string]any{"reviewed_import": json.RawMessage(raw)}
	if in.DeviceRole != "" && in.DeviceRole != "unknown" && in.DeviceRole != "unresolved" {
		patch["device_role"] = in.DeviceRole
	}
	body, _ := json.Marshal(patch)
	tag, err := tx.Exec(r.Context(), `WITH proposed AS (
 SELECT ci_id, jsonb_set(attributes,'{reviewed_import}',coalesce(attributes->'reviewed_import','{}'::jsonb)||($3::jsonb->'reviewed_import')||jsonb_build_object(
 'engineering',coalesce(attributes->'reviewed_import'->'engineering','{}'::jsonb)||coalesce($3::jsonb->'reviewed_import'->'engineering','{}'::jsonb),
 'units',coalesce(attributes->'reviewed_import'->'units','{}'::jsonb)||coalesce($3::jsonb->'reviewed_import'->'units','{}'::jsonb)),true)
 || CASE WHEN fact_state='planned' AND coalesce(attributes->>'device_role','')='' THEN $3::jsonb-'reviewed_import' ELSE '{}'::jsonb END AS value
 FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2)
 UPDATE cmdb.asset a SET attributes=p.value,provenance=a.provenance||$4::jsonb FROM proposed p WHERE a.tenant_id=$1 AND a.ci_id=p.ci_id AND a.attributes IS DISTINCT FROM p.value`, iam.Current(r).TenantID, id, body, domainProvenance(r, time.Now().UTC(), evidence.EvidenceIDs[0].String()))
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return revision, nil
	}
	revision++
	if _, err = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=$3,updated_at=clock_timestamp() WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id, revision); err != nil {
		return 0, err
	}
	return revision, s.change(r, tx, id, revision, "ReviewedImportEnriched", []string{"reviewed_import", "device_role"})
}

func sourceMeasure(raw, unit string, scale map[string]float64) *int {
	raw = strings.TrimSpace(raw)
	unit = strings.ToLower(strings.TrimSpace(unit))
	if unit == "" {
		for suffix := range scale {
			if strings.HasSuffix(strings.ToLower(raw), suffix) && len(suffix) > len(unit) {
				unit = suffix
			}
		}
	}
	if unit != "" && strings.HasSuffix(strings.ToLower(raw), unit) {
		raw = strings.TrimSpace(raw[:len(raw)-len(unit)])
	}
	factor, ok := scale[unit]
	if !ok {
		return nil
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || n < 0 {
		return nil
	}
	v := int(n * factor)
	if float64(v) != n*factor {
		return nil
	}
	return &v
}

func (s *Service) enrichImportedConnection(r *http.Request, tx pgx.Tx, evidence ports.ImportEvidence, project uuid.UUID, dep *uuid.UUID, out ports.ImportResult, in ports.ReviewedImportDetails) (ports.ImportResult, error) {
	fields := in.Engineering
	if len(fields) == 0 {
		return out, nil
	}
	var a, b uuid.UUID
	var cable *uuid.UUID
	var state string
	err := tx.QueryRow(r.Context(), `SELECT l.endpoint_a_id,l.endpoint_b_id,l.cable_id,p.fact_state FROM cmdb.physical_connection l JOIN cmdb.connection_period p ON p.connection_id=l.ci_id AND p.tenant_id=l.tenant_id WHERE l.tenant_id=$1 AND l.ci_id=$2 AND p.recorded_to IS NULL AND p.valid_to IS NULL`, iam.Current(r).TenantID, out.CIID).Scan(&a, &b, &cable, &state)
	if err != nil {
		return out, err
	}
	if state != "planned" {
		return out, nil
	}
	// Each selected breakout branch has two distinct planned ports. The
	// source evidence retains the shared procurement assembly and its SKU.
	// Do not allocate a manufactured point-to-point Cable CI to each branch.
	if fields["network.planning_source"] == "interactive" && fields["expected.cable_assembly.key"] != "" {
		return s.applyImportedConnectionPlanning(r, tx, project, out, fields, evidence.EvidenceIDs[0])
	}
	if cable == nil {
		key := "kickoff:cable:" + project.String() + ":" + out.CIID.String()
		name := fields["cable.model"]
		if name == "" {
			name = "Cable"
		}
		cableEvidence := evidence
		cableEvidence.IdempotencyKey += ":cable"
		created, e := s.ApplyImport(r.Context(), tx, *iam.Current(r), cableEvidence, ports.ImportChange{ProjectID: project, DeploymentID: dep, Assign: true, Asset: &c.CmdbAssetCreate{DisplayName: name, AssetType: "cable", FactState: "planned", PlannedAssetKey: &key}})
		if e != nil {
			return out, e
		}
		cable = &created.CIID
		for id, rev := range created.Revisions {
			out.Revisions[id] = rev
		}
		now := time.Now().UTC()
		if _, e = s.applyConnectionClose(r, tx, out.CIID, out.Revision, c.CmdbConnectionClose{ValidTo: now, EvidenceRef: evidence.EvidenceIDs[0].String()}); e != nil {
			return out, e
		}
		out.Revisions[out.CIID.String()] = out.Revision + 1
		next, e := s.ApplyImportRelation(r.Context(), tx, *iam.Current(r), evidence, project, dep, ports.ImportRelationPlan{Connection: &c.CmdbConnectionCreate{ATerminationPointCiId: a, ZTerminationPointCiId: b, CableCiId: cable, ConnectionType: "physical", FactState: "planned", ValidFrom: now, SourceRef: evidence.EvidenceIDs[0].String()}, Revisions: map[string]int64{}})
		if e != nil {
			return out, e
		}
		out.CIID = next.CIID
		out.Revision = next.Revision
		for id, rev := range next.Revisions {
			out.Revisions[id] = rev
		}
	}
	if _, err = s.authorize(r, tx, *cable, "cmdb.assets.update"); err != nil {
		return out, err
	}
	// Profile columns use only explicit units; bare measurements are retained in
	// reviewed_import rather than inventing metres or port speed capability.
	get := func(key string) string {
		if v := strings.TrimSpace(fields[key]); v != "" {
			return v
		}
		return "unknown"
	}
	profile := c.CmdbCableRecord{CableType: get("cable.type"), MediaType: get("cable.media_type"), ConnectorAType: get("cable.connector_a_type"), ConnectorBType: get("cable.connector_b_type"), FactState: "planned", ValidFrom: time.Now().UTC(), EvidenceRef: evidence.EvidenceIDs[0].String(), LengthMm: sourceMeasure(fields["cable.length"], in.Units["cable.length"], map[string]float64{"mm": 1, "cm": 10, "m": 1000}), RatedSpeedBps: sourceMeasure(fields["cable.speed"], in.Units["cable.speed"], map[string]float64{"g": 1e9, "gbps": 1e9, "mbps": 1e6, "bps": 1})}
	if v := fields["cable.model"]; v != "" {
		profile.PartNumber = &v
	}
	var exists bool
	if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.cable_period WHERE tenant_id=$1 AND cable_id=$2 AND fact_state='planned' AND recorded_to IS NULL AND valid_to IS NULL)`, iam.Current(r).TenantID, cable).Scan(&exists); err != nil {
		return out, err
	}
	if !exists {
		var rev int64
		if err = tx.QueryRow(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=clock_timestamp() WHERE ci_id=$1 RETURNING revision`, cable).Scan(&rev); err != nil {
			return out, err
		}
		if _, err = s.applyCableProfile(r, tx, *iam.Current(r).TenantID, *cable, time.Now().UTC(), rev, profile); err != nil {
			return out, err
		}
		if err = s.change(r, tx, *cable, rev, "CableProfileRecorded", []string{"cable_profile"}); err != nil {
			return out, err
		}
	}

	if exact := fields["cable.model_revision_id"]; exact != "" {
		modelID, e := uuid.Parse(exact)
		if e != nil {
			return out, iam.Invalid
		}
		var existing *uuid.UUID
		e = tx.QueryRow(r.Context(), `SELECT (SELECT model_revision_id FROM cmdb.model_binding_period WHERE tenant_id=$1 AND asset_id=$2 AND recorded_to IS NULL AND valid_to IS NULL LIMIT 1)`, iam.Current(r).TenantID, cable).Scan(&existing)
		if e != nil {
			return out, e
		}
		// An existing instance binding wins; a planning suggestion never overwrites it.
		if existing == nil {
			var revision int64
			if e = tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.ci WHERE ci_id=$1`, cable).Scan(&revision); e != nil {
				return out, e
			}
			canRead, e := s.tenantCatalogRead(r)
			if e != nil {
				return out, e
			}
			bound, e := s.applyOptionalImportModel(r, tx, *cable, revision, c.CmdbModelBindingCreate{ModelRevisionId: modelID}, canRead)
			if e != nil {
				return out, e
			}
			if !bound {
				out.SkippedModelRevisionID = &modelID
			}
		}
	}
	rev, err := s.recordImportDetails(r, tx, *cable, in, evidence)
	if err != nil {
		return out, err
	}
	out.Revisions[cable.String()] = rev
	if fields["network.planning_source"] == "interactive" {
		return s.applyImportedConnectionPlanning(r, tx, project, out, fields, evidence.EvidenceIDs[0])
	}
	return out, nil
}

// The explicit rack identity can exist before a geometry template. Rack identity
// and a known U coordinate do not claim an unknown device height or mounting face.
func (s *Service) resolveImportedRack(r *http.Request, tx pgx.Tx, evidence ports.ImportEvidence, project uuid.UUID, dep *uuid.UUID, in ports.ReviewedImportDetails) (*uuid.UUID, error) {
	rows, err := tx.Query(r.Context(), `SELECT DISTINCT c.ci_id FROM cmdb.ci c JOIN cmdb.asset a USING(tenant_id,ci_id) JOIN cmdb.project_ci_assignment p USING(tenant_id,ci_id) WHERE c.tenant_id=$1 AND p.project_id=$2 AND ($3::uuid IS NULL OR p.deployment_id=$3) AND a.asset_type='rack' AND c.display_name=$4 AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()`, iam.Current(r).TenantID, project, dep, in.RackName)
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(ids) == 1 {
		return &ids[0], nil
	}
	if len(ids) > 1 {
		return nil, nil
	}
	key := "kickoff:rack:" + project.String() + ":" + in.Engineering["location.site"] + ":" + in.Engineering["location.cage"] + ":" + in.RackName
	evidence.IdempotencyKey += ":rack:" + key
	out, err := s.ApplyImport(r.Context(), tx, *iam.Current(r), evidence, ports.ImportChange{ProjectID: project, DeploymentID: dep, Assign: true, Asset: &c.CmdbAssetCreate{DisplayName: in.RackName, AssetType: "rack", FactState: "planned", PlannedAssetKey: &key}})
	if err != nil {
		return nil, err
	}
	return &out.CIID, nil
}

func (s *Service) materializeSourcePlacement(r *http.Request, tx pgx.Tx, evidence ports.ImportEvidence, asset uuid.UUID, in ports.ReviewedImportDetails) error {
	var same bool
	err := tx.QueryRow(r.Context(), `SELECT rack_id=$3 AND u_start=$4 AND u_height=$5 AND mounting_face=$6 FROM cmdb.rack_placement_period WHERE tenant_id=$1 AND asset_id=$2 AND fact_state='planned' AND recorded_to IS NULL AND valid_to IS NULL`, iam.Current(r).TenantID, asset, in.RackID, in.UStart, in.UHeight, in.MountingFace).Scan(&same)
	if err == nil {
		if same {
			return nil
		}
		return failure(409, "PLACEMENT_CHANGE_REVIEW_REQUIRED", "Source position conflicts with the current planned position")
	}
	if err != pgx.ErrNoRows {
		return err
	}
	_, err = s.applyPlacement(r, tx, uuid.Nil, 0, c.CmdbPlacementCreate{AssetCiId: asset, RackCiId: *in.RackID, UStart: float32(in.UStart), UHeight: float32(in.UHeight), MountingFace: c.CmdbPlacementCreateMountingFace(in.MountingFace), FactState: "planned", ValidFrom: time.Now().UTC(), EvidenceRef: evidence.EvidenceIDs[0].String()}, c.CmdbPlacementPatch{}, c.CmdbPlacementClose{}, false)
	return err
}
