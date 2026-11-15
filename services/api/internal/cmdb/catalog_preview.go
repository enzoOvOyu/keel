package cmdb

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// 型号绑定复用此展开函数；返回计划条目，不生成物理 CI。
func expectedTemplates(v contract.CmdbModelRevision) []contract.CmdbModelPreviewItem {
	out := []contract.CmdbModelPreviewItem{}
	quantities := map[string]int{}
	for _, c := range sliceOrEmpty(v.ComponentTemplates) {
		quantities[c.TemplatePath] = c.Quantity
		copy := c
		out = append(out, contract.CmdbModelPreviewItem{TemplatePath: c.TemplatePath, TemplateKind: "component", Action: "create", Quantity: c.Quantity, SourceModelRevisionId: v.ModelRevisionId, ComponentTemplate: &copy})
	}
	for _, c := range sliceOrEmpty(v.SlotTemplates) {
		copy := c
		out = append(out, contract.CmdbModelPreviewItem{TemplatePath: c.TemplatePath, TemplateKind: "slot", Action: "create", Quantity: 1, SourceModelRevisionId: v.ModelRevisionId, SlotTemplate: &copy})
	}
	for _, c := range sliceOrEmpty(v.InterfaceTemplates) {
		copy := c
		quantity := 1
		if c.ComponentTemplateRef != nil {
			quantity = quantities[*c.ComponentTemplateRef]
		}
		out = append(out, contract.CmdbModelPreviewItem{TemplatePath: c.TemplatePath, TemplateKind: "interface", Action: "create", Quantity: quantity, SourceModelRevisionId: v.ModelRevisionId, InterfaceTemplate: &copy})
	}
	for _, c := range sliceOrEmpty(v.PortTemplates) {
		copy := c
		quantity := 1
		if c.ComponentTemplateRef != nil {
			quantity = quantities[*c.ComponentTemplateRef]
		}
		out = append(out, contract.CmdbModelPreviewItem{TemplatePath: c.TemplatePath, TemplateKind: "port", Action: "create", Quantity: quantity, SourceModelRevisionId: v.ModelRevisionId, PortTemplate: &copy})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TemplatePath < out[j].TemplatePath })
	return out
}
func templateDiff(current, next []contract.CmdbModelPreviewItem) []contract.CmdbModelPreviewItem {
	previous := map[string]contract.CmdbModelPreviewItem{}
	for _, item := range current {
		previous[item.TemplatePath] = item
	}
	out := make([]contract.CmdbModelPreviewItem, 0, len(next))
	for _, item := range next {
		if old, ok := previous[item.TemplatePath]; ok {
			item.PreviousQuantity = old.Quantity
			a, b := old, item
			a.Action = ""
			b.Action = ""
			a.PreviousQuantity = 0
			b.PreviousQuantity = 0
			a.SourceModelRevisionId = uuid.Nil
			b.SourceModelRevisionId = uuid.Nil
			ra, _ := json.Marshal(a)
			rb, _ := json.Marshal(b)
			item.Action = "update"
			if string(ra) == string(rb) {
				item.Action = "retain"
			}
			delete(previous, item.TemplatePath)
		}
		out = append(out, item)
	}
	for _, old := range previous {
		old.Action = "remove"
		old.PreviousQuantity = old.Quantity
		old.Quantity = 0
		out = append(out, old)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TemplatePath < out[j].TemplatePath })
	return out
}
func (s *Service) previewRevision(w http.ResponseWriter, r *http.Request) error {
	model, err := s.catalogModel(r, false)
	if err != nil {
		return err
	}
	id, err := nonzeroID(r, "revisionId")
	if err != nil {
		return err
	}
	data, err := readRevision(r, s.IAM.Pool, model.ModelId, id)
	if err != nil {
		return err
	}
	out := contract.CmdbModelPreviewResponse{ModelRevisionId: id, ModelEtag: revisionETag(data), FactState: "expected", Items: []contract.CmdbModelPreviewItem{}, Issues: modelEvidenceIssues(data, false)}
	current := []contract.CmdbModelPreviewItem{}
	if raw := r.URL.Query().Get("asset_id"); raw != "" {
		assetID, err := uuid.Parse(raw)
		if err != nil || assetID == uuid.Nil {
			return iam.Invalid
		}
		if iam.Current(r).TenantID == nil {
			return iam.Denied
		}
		if _, err = s.authorize(r, s.IAM.Pool, assetID, "cmdb.assets.update"); err != nil {
			return err
		}
		asset, err := s.asset(r, s.IAM.Pool, assetID)
		if err != nil {
			return err
		}
		if p := data.Specification.Infrastructure; p != nil && p.Category != "other" && string(p.Category) != asset.AssetType {
			out.Issues = append(out.Issues, contract.CmdbModelPreviewIssue{Code: "MODEL_CATEGORY_MISMATCH", FieldPath: "specification.infrastructure.category", Message: "Model category does not match asset", Blocking: true})
		}
		if !modelMatchesAsset(string(model.ModelType), asset.AssetType, valueOrEmpty(asset.DeviceSubtype)) {
			out.Issues = append(out.Issues, contract.CmdbModelPreviewIssue{Code: "MODEL_CATEGORY_MISMATCH", FieldPath: "model_type", Message: "Model category does not match asset", Blocking: true})
		}
		out.AssetId = &assetID
		out.AssetRevision = &asset.Revision
		if asset.ModelRevisionId != nil {
			var previousModel uuid.UUID
			if err = s.IAM.Pool.QueryRow(r.Context(), `SELECT model_id FROM cmdb.model_revision WHERE model_revision_id=$1 AND (tenant_id IS NULL OR tenant_id=$2)`, asset.ModelRevisionId, iam.Current(r).TenantID).Scan(&previousModel); err != nil {
				return err
			}
			previous, err := readRevision(r, s.IAM.Pool, previousModel, *asset.ModelRevisionId)
			if err != nil {
				return err
			}
			current = expectedTemplates(previous)
		}
		if data.State != "published" {
			out.Issues = append(out.Issues, contract.CmdbModelPreviewIssue{Code: "MODEL_NOT_PUBLISHED", FieldPath: "state", Message: "Publish this revision before binding", Blocking: true})
		}
	}
	items := templateDiff(current, expectedTemplates(data))
	filter, _ := json.Marshal([]any{id, out.ModelEtag, out.AssetId, out.AssetRevision, current})
	cursor, binding, limit, err := catalogCursor(r, "preview:"+string(filter))
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.TemplatePath <= cursor.Key {
			continue
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		out.Items = append(out.Items, item)
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, out.Items[len(out.Items)-1].TemplatePath, id)
	}
	w.Header().Set("ETag", out.ModelEtag)
	iam.JSON(w, 200, out)
	return nil
}
