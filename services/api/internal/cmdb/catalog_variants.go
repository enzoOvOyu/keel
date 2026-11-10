package cmdb

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

const variantJSON = `jsonb_strip_nulls(jsonb_build_object('variant_id',variant_id,'model_id',model_id,'name',name,'form_factor',form_factor,'configuration_key',configuration_key,'entity_scope',entity_scope))`

func (s *Service) catalogModel(r *http.Request, write bool) (contract.CmdbModel, error) {
	id, err := nonzeroID(r, "modelId")
	if err != nil {
		return contract.CmdbModel{}, err
	}
	if err = s.catalogAccess(r, "", false); err != nil {
		return contract.CmdbModel{}, err
	}
	model, err := s.model(r, s.IAM.Pool, id)
	if err != nil {
		return model, err
	}
	if write {
		return model, s.catalogAccess(r, string(model.CatalogScope), true)
	}
	if model.CatalogScope == "tenant" {
		yes, err := s.tenantCatalogRead(r)
		if err != nil {
			return model, err
		}
		if !yes {
			return model, iam.Missing
		}
	}
	return model, nil
}

func variant(r *http.Request, db database.DBTX, model, id uuid.UUID) (contract.CmdbModelVariant, error) {
	var raw []byte
	var out contract.CmdbModelVariant
	err := db.QueryRow(r.Context(), `SELECT `+variantJSON+` FROM cmdb.model_variant WHERE model_id=$1 AND variant_id=$2`, model, id).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

func (s *Service) createVariant(w http.ResponseWriter, r *http.Request) error {
	model, err := s.catalogModel(r, true)
	if err != nil {
		return err
	}
	var in contract.CmdbModelVariantCreate
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	in.Name = strings.TrimSpace(in.Name)
	in.EntityScope = strings.TrimSpace(in.EntityScope)
	if in.Name == "" || in.EntityScope == "" {
		return iam.Invalid
	}
	expectedScope := map[string]string{"server": "server_system", "gpu": "gpu_component", "switch": "switch_system"}[string(model.ModelType)]
	if expectedScope == "" {
		expectedScope = string(model.ModelType)
	}
	if model.ModelType != "other" && in.EntityScope != expectedScope {
		return failure(422, "MODEL_CATEGORY_MISMATCH", "Configuration type must inherit the model type")
	}
	configuration := ""
	if in.ConfigurationKey != nil {
		configuration = strings.TrimSpace(*in.ConfigurationKey)
	}
	if in.FormFactor != nil {
		value := strings.TrimSpace(*in.FormFactor)
		if value == "" {
			return iam.Invalid
		}
		in.FormFactor = &value
	}
	var tenant *uuid.UUID
	if model.CatalogScope == "tenant" {
		tenant = iam.Current(r).TenantID
	}
	payload := struct {
		ModelID uuid.UUID
		Input   contract.CmdbModelVariantCreate
	}{model.ModelId, in}
	result, err := s.commandInScope(r, tenant, "cmdb.catalog.variant.create", payload, func(tx pgx.Tx, id uuid.UUID) error {
		if _, err := variant(r, tx, model.ModelId, id); err != nil {
			return err
		}
		return s.catalogAccessWithDB(r, tx, string(model.CatalogScope), true)
	}, func(tx pgx.Tx) (commandResult, error) {
		if err := s.catalogAccessWithDB(r, tx, string(model.CatalogScope), true); err != nil {
			return commandResult{}, err
		}
		id := uuid.New()
		_, err := tx.Exec(r.Context(), `INSERT INTO cmdb.model_variant(variant_id,model_id,name,form_factor,configuration_key,entity_scope,catalog_scope,tenant_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, model.ModelId, in.Name, in.FormFactor, configuration, in.EntityScope, model.CatalogScope, tenant)
		if err != nil {
			return commandResult{}, err
		}
		item, err := variant(r, tx, model.ModelId, id)
		if err != nil {
			return commandResult{}, err
		}
		raw, err := json.Marshal(contract.CmdbModelVariantResponse{Data: item})
		return commandResult{ID: id, Status: 201, Body: raw}, err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) listVariants(w http.ResponseWriter, r *http.Request) error {
	model, err := s.catalogModel(r, false)
	if err != nil {
		return err
	}
	cursor, binding, limit, err := catalogCursor(r, "variants:"+model.ModelId.String())
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT `+variantJSON+` FROM cmdb.model_variant WHERE model_id=$1 AND (name,variant_id)>($2,$3) ORDER BY name,variant_id LIMIT $4`, model.ModelId, cursor.Key, cursor.ID, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := contract.CmdbModelVariantListResponse{Items: []contract.CmdbModelVariant{}}
	for rows.Next() {
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var raw []byte
		var item contract.CmdbModelVariant
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &item); err != nil {
			return err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if out.HasMore {
		last := out.Items[len(out.Items)-1]
		out.NextCursor = nextCatalogCursor(binding, last.Name, last.VariantId)
	}
	iam.JSON(w, 200, out)
	return nil
}
