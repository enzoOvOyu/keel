package cmdb

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
)

type noSchemaFetch struct{}

func (noSchemaFetch) Load(url string) (any, error) {
	return nil, fmt.Errorf("external schema reference is not permitted: %s", url)
}
func compileModelSchema(def map[string]any) (*jsonschema.Schema, error) {
	if def["type"] != "object" || def["additionalProperties"] != false {
		return nil, fmt.Errorf("extension schema must be a closed object")
	}
	if p, ok := def["properties"].(map[string]any); ok {
		for k := range p {
			if strings.Contains("|ci_id|asset_id|tenant_id|project_id|deployment_id|model_revision_id|fact_state|lifecycle_state|configured_speed_bps|observed|verified|vlan|ip_address|rack_position|", "|"+k+"|") {
				return nil, fmt.Errorf("core facts and project intent cannot be extension fields: %s", k)
			}
		}
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(noSchemaFetch{})
	if e := c.AddResource("https://keel.invalid/model-extension", def); e != nil {
		return nil, e
	}
	return c.Compile("https://keel.invalid/model-extension")
}
func (s *Service) createExtensionSchema(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbModelExtensionSchemaCreate
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Version) == "" || strings.TrimSpace(in.SourceRef) == "" {
		return iam.Invalid
	}
	if in.CatalogScope != "global" && in.CatalogScope != "tenant" {
		return iam.Invalid
	}
	if e := s.catalogAccess(r, string(in.CatalogScope), true); e != nil {
		return e
	}
	if _, e := compileModelSchema(in.Definition); e != nil {
		return failure(422, "EXTENSION_SCHEMA_INVALID", e.Error())
	}
	tenant := iam.Current(r).TenantID
	if in.CatalogScope == "global" {
		tenant = nil
	}
	result, e := s.commandInScope(r, tenant, "cmdb.model_extension.create", in, func(tx pgx.Tx, _ uuid.UUID) error { return s.catalogAccessWithDB(r, tx, string(in.CatalogScope), true) }, func(tx pgx.Tx) (commandResult, error) {
		if e := s.catalogAccessWithDB(r, tx, string(in.CatalogScope), true); e != nil {
			return commandResult{}, e
		}
		id := uuid.New()
		raw, _ := json.Marshal(in.Definition)
		var out []byte
		e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.model_extension_schema(schema_id,name,version,catalog_scope,tenant_id,definition,source_ref) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING jsonb_build_object('data',to_jsonb(model_extension_schema.*))`, id, in.Name, in.Version, in.CatalogScope, tenant, raw, in.SourceRef).Scan(&out)
		return commandResult{ID: id, Status: 201, Body: out}, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}
func (s *Service) listExtensionSchemas(w http.ResponseWriter, r *http.Request) error {
	if e := s.catalogAccess(r, "", false); e != nil {
		return e
	}
	can, e := s.tenantCatalogRead(r)
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "extension-schemas")
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT to_jsonb(s) FROM cmdb.model_extension_schema s WHERE(tenant_id IS NULL OR(tenant_id=$1 AND $2)) AND schema_id>$3 ORDER BY schema_id LIMIT $4`, iam.Current(r).TenantID, can, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbModelExtensionSchemaPage{Items: []contract.CmdbModelExtensionSchema{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var v contract.CmdbModelExtensionSchema
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, "", out.Items[len(out.Items)-1].SchemaId)
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) validateModelExtensions(r *http.Request, tx pgx.Tx, in contract.CmdbModelRevisionCreate, tenant *uuid.UUID) error {
	spec := in.Specification
	if spec.ExtensionSchemaId == nil {
		if spec.Extensions != nil && len(*spec.Extensions) > 0 {
			return failure(422, "EXTENSION_SCHEMA_REQUIRED", "Select an immutable extension schema")
		}
		return nil
	}
	var raw []byte
	e := tx.QueryRow(r.Context(), `SELECT definition FROM cmdb.model_extension_schema WHERE schema_id=$1 AND(tenant_id IS NULL OR tenant_id=$2)`, spec.ExtensionSchemaId, tenant).Scan(&raw)
	if e == pgx.ErrNoRows {
		return iam.Missing
	}
	if e != nil {
		return e
	}
	var def map[string]any
	if e = json.Unmarshal(raw, &def); e != nil {
		return e
	}
	schema, e := compileModelSchema(def)
	if e != nil {
		return e
	}
	value := map[string]any{}
	if spec.Extensions != nil {
		value = *spec.Extensions
	}
	if e = schema.Validate(value); e != nil {
		return failure(422, "EXTENSION_VALUE_INVALID", e.Error())
	}
	return nil
}
