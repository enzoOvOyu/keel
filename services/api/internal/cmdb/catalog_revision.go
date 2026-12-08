package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func sliceOrEmpty[T any](v *[]T) []T {
	if v == nil {
		return []T{}
	}
	return *v
}
func validateRevision(in contract.CmdbModelRevisionCreate) error {
	if strings.TrimSpace(in.RevisionLabel) == "" || in.VariantId == uuid.Nil {
		return iam.Invalid
	}
	if e := validateAssemblyTemplates(in); e != nil {
		return e
	}
	spec := in.Specification
	for _, v := range []*float32{spec.UHeight, spec.WidthMm, spec.HeightMm, spec.DepthMm, spec.WeightKg, spec.PowerW} {
		if v != nil && (*v < 0 || math.IsNaN(float64(*v)) || math.IsInf(float64(*v), 0)) {
			return iam.Invalid
		}
	}
	if spec.UHeight != nil && math.Mod(float64(*spec.UHeight), 0.5) != 0 {
		return iam.Invalid
	}
	if spec.GpuMemoryBytes != nil && *spec.GpuMemoryBytes < 0 {
		return iam.Invalid
	}
	if spec.GpuFormFactor != nil && *spec.GpuFormFactor != "sxm" && *spec.GpuFormFactor != "pcie" && *spec.GpuFormFactor != "other" {
		return iam.Invalid
	}

	paths := map[string]bool{}
	path := func(v string) bool {
		if strings.TrimSpace(v) == "" || paths[v] {
			return false
		}
		paths[v] = true
		return true
	}
	componentTypes := map[string]bool{}
	for _, v := range strings.Fields("cpu gpu memory nic hca dpu nvswitch pcie_switch drive storage_controller psu fan optic board tray_module other") {
		componentTypes[v] = true
	}
	slots := map[string]contract.CmdbSlotTemplate{}
	for _, v := range sliceOrEmpty(in.SlotTemplates) {
		if !path(v.TemplatePath) || v.Capacity < 1 || v.SlotName == "" || v.SlotType == "" {
			return iam.Invalid
		}
		slots[v.TemplatePath] = v
	}
	components := map[string]bool{}
	slotQuantities := map[string]int{}
	for _, v := range sliceOrEmpty(in.ComponentTemplates) {
		if !path(v.TemplatePath) || v.Quantity < 1 || !componentTypes[string(v.ComponentType)] {
			return iam.Invalid
		}
		components[v.TemplatePath] = true
		if v.ModelRevisionId != nil && *v.ModelRevisionId == uuid.Nil {
			return iam.Invalid
		}
		if v.SlotTemplateRef != nil {
			slot, ok := slots[*v.SlotTemplateRef]
			if !ok || v.Quantity > slot.Capacity-slotQuantities[*v.SlotTemplateRef] {
				return failure(422, "TEMPLATE_SLOT_MISMATCH", "Component template exceeds or references a missing slot")
			}
			slotQuantities[*v.SlotTemplateRef] += v.Quantity
			supported := false
			for _, k := range slot.SupportedComponentTypes {
				if k == string(v.ComponentType) {
					supported = true
				}
			}
			if !supported {
				return failure(422, "TEMPLATE_SLOT_MISMATCH", "Slot does not support the component type")
			}
		}
	}
	for _, v := range sliceOrEmpty(in.InterfaceTemplates) {
		if !path(v.TemplatePath) || v.Name == "" || v.InterfaceKind == "" || v.NetworkPurpose == "" || v.ComponentTemplateRef != nil && !components[*v.ComponentTemplateRef] {
			return iam.Invalid
		}
	}
	for _, v := range sliceOrEmpty(in.PortTemplates) {
		if !path(v.TemplatePath) || v.Name == "" || v.PortKind == "" || v.ComponentTemplateRef != nil && !components[*v.ComponentTemplateRef] {
			return iam.Invalid
		}
		for _, speed := range v.SupportedSpeedBps {
			if speed < 0 {
				return iam.Invalid
			}
		}
	}
	for _, e := range in.SourceEvidence {
		if e.ApplicableVariantId != in.VariantId || e.FieldPath == "" || e.SourceTitle == "" || e.SourceRevision == "" || e.CapturedAt.IsZero() {
			return iam.Invalid
		}
		u, err := url.Parse(e.SourceUrl)
		if err != nil || u.Scheme == "" {
			return iam.Invalid
		}
		switch e.ReviewState {
		case "draft", "pending_review", "approved", "rejected":
		default:
			return iam.Invalid
		}
	}
	for _, issue := range infrastructureIssues(contract.CmdbModelRevision{Specification: in.Specification, PortTemplates: in.PortTemplates}) {
		profile := in.Specification.Infrastructure
		incomplete := profile != nil && ((profile.Category == "rack" && profile.RackHeightU == nil && issue.FieldPath == "specification.infrastructure.rack_height_u") || (profile.Category == "switch" && len(sliceOrEmpty(in.PortTemplates)) == 0 && issue.FieldPath == "port_templates"))
		if incomplete {
			continue
		} // Completeness belongs to preview/review, not draft persistence.
		return failure(422, issue.Code, issue.FieldPath+": "+issue.Message)
	}
	return nil
}

func (s *Service) createModelRevision(w http.ResponseWriter, r *http.Request) error {
	modelID, e := nonzeroID(r, "modelId")
	if e != nil {
		return e
	}
	var in contract.CmdbModelRevisionCreate
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e = validateRevision(in); e != nil {
		return e
	}
	model, e := s.model(r, s.IAM.Pool, modelID)
	if e != nil {
		return e
	}
	if e = s.catalogAccess(r, string(model.CatalogScope), true); e != nil {
		return e
	}
	if e = validateModelCategory(model, in); e != nil {
		return e
	}
	var tenant *uuid.UUID
	if model.CatalogScope == "tenant" {
		tenant = iam.Current(r).TenantID
	}
	editing := r.Method == http.MethodPut
	var editID uuid.UUID
	if editing {
		editID, e = nonzeroID(r, "revisionId")
		if e != nil {
			return e
		}
	}
	operation := "cmdb.catalog.revision.create"
	if editing {
		operation = "cmdb.catalog.revision.edit:" + editID.String()
	}
	payload := struct {
		ETag    string
		ModelID uuid.UUID
		Input   contract.CmdbModelRevisionCreate
	}{r.Header.Get("If-Match"), modelID, in}
	result, e := s.commandInScope(r, tenant, operation, payload, func(tx pgx.Tx, _ uuid.UUID) error {
		return s.catalogAccessWithDB(r, tx, string(model.CatalogScope), true)
	}, func(tx pgx.Tx) (commandResult, error) {
		if e := s.catalogAccessWithDB(r, tx, string(model.CatalogScope), true); e != nil {
			return commandResult{}, e
		}
		var exists bool
		if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.model_variant WHERE variant_id=$1 AND model_id=$2 AND (tenant_id IS NULL OR tenant_id=$3))`, in.VariantId, modelID, tenant).Scan(&exists); e != nil {
			return commandResult{}, e
		}
		if !exists {
			return commandResult{}, failure(422, "MODEL_VARIANT_MISMATCH", "Select a variant belonging to this model")
		}
		refs := []uuid.UUID{}
		for _, c := range sliceOrEmpty(in.ComponentTemplates) {
			if c.ModelRevisionId != nil {
				refs = append(refs, *c.ModelRevisionId)
			}
		}
		for _, member := range sliceOrEmpty(in.AssemblyTemplates) {
			if member.ModelRevisionId != nil {
				refs = append(refs, *member.ModelRevisionId)
			}
		}
		// Resolve each distinct model once for the complete template batch.
		rows, err := tx.Query(r.Context(), `SELECT r.model_revision_id,m.model_type FROM cmdb.model_revision r JOIN cmdb.product_model m USING(model_id) WHERE r.model_revision_id=ANY($1::uuid[]) AND r.state='published' AND (r.tenant_id IS NULL OR r.tenant_id=$2)`, refs, tenant)
		if err != nil {
			return commandResult{}, err
		}
		modelTypes := map[uuid.UUID]string{}
		for rows.Next() {
			var id uuid.UUID
			var kind string
			if err = rows.Scan(&id, &kind); err != nil {
				rows.Close()
				return commandResult{}, err
			}
			modelTypes[id] = kind
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return commandResult{}, err
		}
		for _, component := range sliceOrEmpty(in.ComponentTemplates) {
			if component.ModelRevisionId == nil {
				continue
			}
			kind, ok := modelTypes[*component.ModelRevisionId]
			if !ok {
				return commandResult{}, failure(422, "MODEL_REVISION_UNAVAILABLE", "Component models must be published and visible in this catalog scope")
			}
			if !componentModelCompatible(string(component.ComponentType), kind) {
				return commandResult{}, failure(422, "MODEL_CATEGORY_MISMATCH", "Component template must reference a compatible component model")
			}
		}
		for _, member := range sliceOrEmpty(in.AssemblyTemplates) {
			if member.ModelRevisionId != nil {
				kind, ok := modelTypes[*member.ModelRevisionId]
				if !ok {
					return commandResult{}, failure(422, "MODEL_REVISION_UNAVAILABLE", "Assembly member model must be published and visible")
				}
				if !modelMatchesAsset(kind, string(member.AssetType), "") {
					return commandResult{}, failure(422, "MODEL_CATEGORY_MISMATCH", "Assembly member model must match its asset type")
				}
			}
		}
		if in.Specification.OpticalShuffle != nil && model.ModelType != "patch_panel" {
			return commandResult{}, failure(422, "MODEL_CATEGORY_MISMATCH", "An optical shuffle is modeled as a passive patch panel")
		}

		if e = s.validateModelExtensions(r, tx, in, tenant); e != nil {
			return commandResult{}, e
		}

		id := uuid.New()
		spec := in.Specification
		if editing {
			id = editID
			if _, e := tx.Exec(r.Context(), `SELECT model_revision_id FROM cmdb.model_revision WHERE model_revision_id=$1 FOR UPDATE`, id); e != nil {
				return commandResult{}, e
			}
			old, err := readRevision(r, tx, modelID, id)
			if err != nil {
				return commandResult{}, err
			}
			if old.State != "draft" && old.State != "candidate" {
				return commandResult{}, failure(409, "MODEL_REVISION_IMMUTABLE", "Return review to draft, or create a new revision for published content")
			}
			if revisionETag(old) != payload.ETag {
				return commandResult{}, failure(412, "REVISION_MISMATCH", "Configuration changed; reload before editing")
			}
			if old.VariantId != in.VariantId {
				return commandResult{}, failure(422, "MODEL_VARIANT_MISMATCH", "Editing cannot move content to another configuration")
			}
			in.BasedOnRevisionId = old.BasedOnRevisionId
			for _, table := range []string{"assembly_template", "port_breakout_mode", "port_template", "interface_template", "component_template", "slot_template", "model_source_evidence", "infrastructure_profile"} {
				if _, err = tx.Exec(r.Context(), "DELETE FROM cmdb."+table+" WHERE model_revision_id=$1", id); err != nil {
					return commandResult{}, err
				}
			}
			_, e = tx.Exec(r.Context(), `UPDATE cmdb.model_revision SET revision_label=$2,u_height=$3,width_mm=$4,height_mm=$5,depth_mm=$6,weight_kg=$7,power_w=$8,gpu_memory_bytes=$9,gpu_form_factor=$10,mig_capable=$11 WHERE model_revision_id=$1`, id, in.RevisionLabel, spec.UHeight, spec.WidthMm, spec.HeightMm, spec.DepthMm, spec.WeightKg, spec.PowerW, spec.GpuMemoryBytes, spec.GpuFormFactor, spec.MigCapable)
		} else {
			_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,tenant_id,u_height,width_mm,height_mm,depth_mm,weight_kg,power_w,gpu_memory_bytes,gpu_form_factor,mig_capable,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, modelID, in.VariantId, in.RevisionLabel, model.CatalogScope, tenant, spec.UHeight, spec.WidthMm, spec.HeightMm, spec.DepthMm, spec.WeightKg, spec.PowerW, spec.GpuMemoryBytes, spec.GpuFormFactor, spec.MigCapable, iam.Current(r).UserID)
		}
		if e != nil {
			return commandResult{}, e
		}

		if e = s.copyTemplates(r, tx, id, tenant, string(model.CatalogScope), in); e != nil {
			return commandResult{}, e
		}
		if model.CatalogScope == "global" && in.OriginProjectId != nil {
			return commandResult{}, failure(422, "TENANT_MODEL_REQUIRED", "Project evidence belongs to Tenant Catalog")
		}
		if e = s.saveInfrastructure(r, tx, id, in); e != nil {
			return commandResult{}, e
		}
		data, e := readRevision(r, tx, modelID, id)
		if e != nil {
			return commandResult{}, e
		}
		raw, _ := json.Marshal(contract.CmdbModelRevisionResponse{Data: data})
		status := 201
		if editing {
			status = 200
		}
		return commandResult{ID: id, Body: raw, Status: status}, nil
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}

// 每类模板一个 COPY；不存在逐条 INSERT 或逐行外键查询。
func (s *Service) copyTemplates(r *http.Request, tx pgx.Tx, id uuid.UUID, tenant *uuid.UUID, scope string, in contract.CmdbModelRevisionCreate) error {
	copyRows := func(table string, cols []string, rows [][]any) error {
		if len(rows) == 0 {
			return nil
		}
		_, e := tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", table}, cols, pgx.CopyFromRows(rows))
		return e
	}
	rows := [][]any{}
	for _, v := range sliceOrEmpty(in.AssemblyTemplates) {
		rows = append(rows, []any{id, v.TemplatePath, string(v.AssetType), v.Quantity, v.ModelRevisionId, v.PortTemplatePrefix, v.UPositions, v.UStart, v.UStep, v.UHeight, v.MountingFace, assemblyPurposes(v)})
	}
	if e := copyRows("assembly_template", []string{"model_revision_id", "template_path", "asset_type", "quantity", "member_model_revision_id", "port_template_prefix", "u_positions", "u_start", "u_step", "u_height", "mounting_face", "external_network_purposes"}, rows); e != nil {
		return e
	}
	rows = [][]any{}
	for _, v := range sliceOrEmpty(in.SlotTemplates) {
		rows = append(rows, []any{id, v.TemplatePath, v.SlotType, v.SlotName, v.Capacity, v.SupportedComponentTypes, scope, tenant})
	}
	if e := copyRows("slot_template", []string{"model_revision_id", "template_path", "slot_type", "slot_name", "capacity", "supported_component_types", "catalog_scope", "tenant_id"}, rows); e != nil {
		return e
	}
	rows = [][]any{}
	for _, v := range sliceOrEmpty(in.ComponentTemplates) {
		rows = append(rows, []any{id, v.TemplatePath, string(v.ComponentType), v.ModelRevisionId, v.Quantity, v.SlotTemplateRef, scope, tenant})
	}
	if e := copyRows("component_template", []string{"model_revision_id", "template_path", "component_type", "component_model_revision_id", "quantity", "slot_template_ref", "catalog_scope", "tenant_id"}, rows); e != nil {
		return e
	}
	rows = [][]any{}
	for _, v := range sliceOrEmpty(in.InterfaceTemplates) {
		rows = append(rows, []any{id, v.TemplatePath, v.ComponentTemplateRef, v.Name, v.InterfaceKind, v.NetworkPurpose, scope, tenant})
	}
	if e := copyRows("interface_template", []string{"model_revision_id", "template_path", "component_template_ref", "name", "interface_kind", "network_purpose", "catalog_scope", "tenant_id"}, rows); e != nil {
		return e
	}
	rows = [][]any{}
	for _, v := range sliceOrEmpty(in.PortTemplates) {
		rows = append(rows, []any{id, v.TemplatePath, v.ComponentTemplateRef, v.Name, v.PortKind, v.SupportedSpeedBps, scope, tenant, v.Connector})
	}
	if e := copyRows("port_template", []string{"model_revision_id", "template_path", "component_template_ref", "name", "port_kind", "supported_speed_bps", "catalog_scope", "tenant_id", "connector"}, rows); e != nil {
		return e
	}
	rows = [][]any{}
	for _, v := range in.SourceEvidence {
		var reviewer *uuid.UUID
		var reviewedAt *time.Time
		if v.ReviewState == "approved" || v.ReviewState == "rejected" {
			reviewer = &iam.Current(r).UserID
			now := time.Now().UTC()
			reviewedAt = &now
		}
		rows = append(rows, []any{uuid.New(), id, scope, tenant, v.FieldPath, v.SourceUrl, v.SourceTitle, v.SourceRevision, v.ApplicableVariantId, v.CapturedAt, v.Unit, string(v.ReviewState), reviewer, reviewedAt})
	}
	return copyRows("model_source_evidence", []string{"evidence_id", "model_revision_id", "catalog_scope", "tenant_id", "field_path", "source_url", "source_title", "source_revision", "applicable_variant_id", "captured_at", "unit", "review_state", "reviewed_by", "reviewed_at"}, rows)
}
