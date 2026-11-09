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
	if strings.TrimSpace(in.RevisionLabel) == "" || in.VariantId == uuid.Nil || len(in.SourceEvidence) == 0 {
		return iam.Invalid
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
		if !strings.Contains(issue.Message, "required") {
			return failure(422, issue.Code, issue.FieldPath+": "+issue.Message)
		}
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
	var tenant *uuid.UUID
	if model.CatalogScope == "tenant" {
		tenant = iam.Current(r).TenantID
	}
	payload := struct {
		ModelID uuid.UUID
		Input   contract.CmdbModelRevisionCreate
	}{modelID, in}
	result, e := s.commandInScope(r, tenant, "cmdb.catalog.revision.create", payload, func(tx pgx.Tx, _ uuid.UUID) error { return s.catalogAccess(r, string(model.CatalogScope), true) }, func(tx pgx.Tx) (commandResult, error) {
		if e := s.catalogAccess(r, string(model.CatalogScope), true); e != nil {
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
		var count int
		if e := tx.QueryRow(r.Context(), `SELECT count(DISTINCT model_revision_id) FROM cmdb.model_revision WHERE model_revision_id=ANY($1::uuid[]) AND state='published' AND (tenant_id IS NULL OR tenant_id=$2)`, refs, tenant).Scan(&count); e != nil {
			return commandResult{}, e
		}
		unique := map[uuid.UUID]bool{}
		for _, id := range refs {
			unique[id] = true
		}
		if count != len(unique) {
			return commandResult{}, failure(422, "MODEL_REVISION_UNAVAILABLE", "Component models must be published and visible in this catalog scope")
		}
		if e = s.validateModelExtensions(r, tx, in, tenant); e != nil {
			return commandResult{}, e
		}
		id := uuid.New()
		spec := in.Specification
		var created time.Time
		e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,tenant_id,u_height,width_mm,height_mm,depth_mm,weight_kg,power_w,gpu_memory_bytes,gpu_form_factor,mig_capable,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16) RETURNING created_at`, id, modelID, in.VariantId, in.RevisionLabel, model.CatalogScope, tenant, spec.UHeight, spec.WidthMm, spec.HeightMm, spec.DepthMm, spec.WeightKg, spec.PowerW, spec.GpuMemoryBytes, spec.GpuFormFactor, spec.MigCapable, iam.Current(r).UserID).Scan(&created)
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
		return commandResult{ID: id, Body: raw, Status: 201}, nil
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
