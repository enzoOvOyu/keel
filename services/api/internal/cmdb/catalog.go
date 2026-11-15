package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"net/http"
	"strings"
)

func uuidValue(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}
func textValue(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}
func (s *Service) catalogAccess(r *http.Request, scope string, write bool) error {
	return s.catalogAccessWithDB(r, s.IAM.Pool, scope, write)
}
func (s *Service) catalogAccessWithDB(r *http.Request, db database.DBTX, scope string, write bool) error {
	p := iam.Current(r)
	global := s.IAM.AllowedWithDB(r.Context(), db, p.UserID, "platform.cmdb.models.manage", nil, nil, nil)
	if scope == "global" && write {
		if !global {
			return iam.Denied
		}
		return nil
	}
	member, e := s.IAM.ActiveTenantMemberWithDB(r.Context(), db, p)
	if e != nil {
		return e
	}
	if !write {
		if member || global {
			return nil
		}
		return iam.Denied
	}
	if !member {
		return iam.Denied
	}
	tenant, e := s.IAM.TenantGrantWithDB(r.Context(), db, p, "cmdb.models.manage")
	if e != nil {
		return e
	}
	if tenant {
		return nil
	}
	// x-write-authorization 允许有效项目授权维护本租户目录，不扩展至全局。
	project, deployment, e := s.IAM.SessionEngineeringWithDB(r.Context(), db, p)
	if e != nil {
		return e
	}
	if project == nil || !s.IAM.AllowedWithDB(r.Context(), db, p.UserID, "cmdb.models.manage", p.TenantID, project, deployment) {
		return iam.Denied
	}
	return nil
}

const modelJSON = `jsonb_strip_nulls(jsonb_build_object('model_id',m.model_id,'model_type',m.model_type,'manufacturer_id',m.manufacturer_id,'model_name',m.model_name,'catalog_scope',m.catalog_scope,'tenant_id',m.tenant_id,'product_family',f.name,'latest_revision_id',(SELECT model_revision_id FROM cmdb.model_revision mr WHERE mr.model_id=m.model_id ORDER BY mr.created_at DESC,mr.model_revision_id DESC LIMIT 1)))`

func (s *Service) model(r *http.Request, db database.DBTX, id uuid.UUID) (contract.CmdbModel, error) {
	var raw []byte
	var model contract.CmdbModel
	e := db.QueryRow(r.Context(), `SELECT `+modelJSON+` FROM cmdb.product_model m LEFT JOIN cmdb.product_family f USING(family_id) WHERE m.model_id=$1 AND (m.tenant_id IS NULL OR m.tenant_id=$2)`, id, iam.Current(r).TenantID).Scan(&raw)
	if e != nil {
		return model, e
	}
	e = json.Unmarshal(raw, &model)
	return model, e
}
func (s *Service) tenantCatalogRead(r *http.Request) (bool, error) {
	p := iam.Current(r)
	if p.TenantID == nil {
		return false, nil
	}
	yes, e := s.IAM.TenantGrant(r.Context(), p, "cmdb.models.read")
	if e != nil || yes {
		return yes, e
	}
	grants, e := s.IAM.EngineeringGrants(r.Context(), p, "cmdb.models.read")
	return len(grants) > 0, e
}
func (s *Service) getModel(w http.ResponseWriter, r *http.Request) error {
	if e := s.catalogAccess(r, "", false); e != nil {
		return e
	}
	id, e := nonzeroID(r, "modelId")
	if e != nil {
		return e
	}
	model, e := s.model(r, s.IAM.Pool, id)
	if e != nil {
		return e
	}
	if model.CatalogScope == "tenant" {
		yes, e := s.tenantCatalogRead(r)
		if e != nil {
			return e
		}
		if !yes {
			return iam.Missing
		}
	}
	iam.JSON(w, 200, contract.CmdbModelResponse{Data: model})
	return nil
}
func (s *Service) createModel(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbModelCreate
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	in.ModelName = strings.TrimSpace(in.ModelName)
	if !in.ModelType.Valid() || in.ManufacturerId == uuid.Nil || in.ModelName == "" || (in.CatalogScope != "tenant" && in.CatalogScope != "global") {
		return iam.Invalid
	}
	if in.InitialConfiguration != nil {
		if e := validateVariantCategory(in.ModelType, *in.InitialConfiguration); e != nil {
			return e
		}
	}
	if e := s.catalogAccess(r, string(in.CatalogScope), true); e != nil {
		return e
	}
	var tenant *uuid.UUID
	if in.CatalogScope == "tenant" {
		tenant = iam.Current(r).TenantID
		if in.TenantId != nil && *in.TenantId != *tenant {
			return iam.Denied
		}
	} else if in.TenantId != nil {
		return iam.Invalid
	}
	result, e := s.commandInScope(r, tenant, "cmdb.catalog.create", in, func(tx pgx.Tx, id uuid.UUID) error {
		model, e := s.model(r, tx, id)
		if e != nil {
			return e
		}
		return s.catalogAccessWithDB(r, tx, string(model.CatalogScope), true)
	}, func(tx pgx.Tx) (commandResult, error) {
		if e := s.catalogAccessWithDB(r, tx, string(in.CatalogScope), true); e != nil {
			return commandResult{}, e
		}
		var family *uuid.UUID
		if in.ProductFamily != nil && strings.TrimSpace(*in.ProductFamily) != "" {
			var id uuid.UUID
			e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.product_family(family_id,manufacturer_id,name,catalog_scope,tenant_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT(owner_scope,manufacturer_id,name) DO UPDATE SET name=excluded.name RETURNING family_id`, uuid.New(), in.ManufacturerId, strings.TrimSpace(*in.ProductFamily), in.CatalogScope, tenant).Scan(&id)
			if e != nil {
				return commandResult{}, e
			}
			family = &id
		}
		description := ""
		if in.Description != nil {
			description = *in.Description
		}
		id := uuid.New()
		_, e := database.New(tx).CMDBCreateModel(r.Context(), database.CMDBCreateModelParams{ModelID: id, ModelType: string(in.ModelType), ManufacturerID: in.ManufacturerId, FamilyID: uuidValue(family), ModelName: in.ModelName, Description: description, CatalogScope: string(in.CatalogScope), TenantID: uuidValue(tenant)})
		if e != nil {
			return commandResult{}, e
		}
		model, e := s.model(r, tx, id)
		if e != nil {
			return commandResult{}, e
		}
		response := contract.CmdbModelResponse{Data: model}
		if v := in.InitialConfiguration; v != nil {
			variantID := uuid.New()
			if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.model_variant(variant_id,model_id,name,form_factor,configuration_key,entity_scope,catalog_scope,tenant_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, variantID, id, strings.TrimSpace(v.Name), v.FormFactor, strings.TrimSpace(valueOrEmpty(v.ConfigurationKey)), strings.TrimSpace(v.EntityScope), in.CatalogScope, tenant); e != nil {
				return commandResult{}, e
			}
			response.InitialVariantId = &variantID
		}
		raw, _ := json.Marshal(response)
		return commandResult{ID: id, Body: raw, Status: 201}, nil
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}
