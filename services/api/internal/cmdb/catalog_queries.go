package cmdb

import (
	"encoding/base64"
	"encoding/json"
	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strconv"
)

// 目录游标同时绑定筛选及主体/租户，不能拼接其他范围的数据。
func catalogCursor(r *http.Request, extra string) (listCursor, string, int, error) {
	q := r.URL.Query()
	limit := 50
	var e error
	if v := q.Get("limit"); v != "" {
		limit, e = strconv.Atoi(v)
		if e != nil || limit < 1 || limit > 200 {
			return listCursor{}, "", 0, iam.Invalid
		}
	}
	p := iam.Current(r)
	raw, _ := json.Marshal([]any{p.TenantID, p.UserID, extra, limit})
	binding := base64.RawURLEncoding.EncodeToString(iam.Digest(string(raw)))
	cursor := listCursor{}
	if v := q.Get("cursor"); v != "" {
		b, e := base64.RawURLEncoding.DecodeString(v)
		if e != nil || json.Unmarshal(b, &cursor) != nil {
			return cursor, binding, limit, iam.Invalid
		}
		if cursor.Scope != binding {
			return cursor, binding, limit, failure(409, "CURSOR_SCOPE_MISMATCH", "Catalog filters changed")
		}
	}
	return cursor, binding, limit, nil
}
func nextCatalogCursor(binding, key string, id uuid.UUID) *string {
	raw, _ := json.Marshal(listCursor{Scope: binding, Key: key, ID: id})
	v := base64.RawURLEncoding.EncodeToString(raw)
	return &v
}
func (s *Service) manufacturers(w http.ResponseWriter, r *http.Request) error {
	if e := s.catalogAccess(r, "", false); e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "manufacturers:"+r.URL.Query().Get("q"))
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT manufacturer_id,name,normalized_name,website FROM cmdb.manufacturer WHERE (name,manufacturer_id)>($1,$2) AND ($3='' OR name ILIKE '%'||$3||'%') ORDER BY name,manufacturer_id LIMIT $4`, cursor.Key, cursor.ID, r.URL.Query().Get("q"), limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbManufacturerListResponse{Items: []contract.CmdbManufacturer{}}
	for rows.Next() {
		var item contract.CmdbManufacturer
		if e = rows.Scan(&item.ManufacturerId, &item.Name, &item.NormalizedName, &item.Website); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		last := out.Items[len(out.Items)-1]
		out.NextCursor = nextCatalogCursor(binding, last.Name, last.ManufacturerId)
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) listModels(w http.ResponseWriter, r *http.Request) error {
	if e := s.catalogAccess(r, "", false); e != nil {
		return e
	}
	canReadTenant, e := s.tenantCatalogRead(r)
	if e != nil {
		return e
	}
	q := r.URL.Query()
	scope := q.Get("catalog_scope")
	if scope != "" && scope != "global" && scope != "tenant" {
		return iam.Invalid
	}
	resource := q.Get("model_type")
	if resource != "" && !contract.CmdbModelType(resource).Valid() {
		return iam.Invalid
	}
	published := q.Get("published_only")
	if published != "" && published != "true" && published != "false" {
		return iam.Invalid
	}
	filters := []string{resource, scope, q.Get("q"), q.Get("manufacturer_id"), q.Get("product_family_id"), q.Get("compute_platform")}
	if published == "true" {
		filters = append(filters, "published-only")
	}
	filter, _ := json.Marshal(filters)
	cursor, binding, limit, e := catalogCursor(r, "models:"+string(filter))
	if e != nil {
		return e
	}
	var manufacturer, family *uuid.UUID
	for k, out := range map[string]**uuid.UUID{"manufacturer_id": &manufacturer, "product_family_id": &family} {
		if raw := q.Get(k); raw != "" {
			id, e := uuid.Parse(raw)
			if e != nil || id == uuid.Nil {
				return iam.Invalid
			}
			*out = &id
		}
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+modelJSON+` FROM cmdb.product_model m LEFT JOIN cmdb.product_family f USING(family_id)
 WHERE (m.tenant_id IS NULL OR (m.tenant_id=$1 AND $9::boolean)) AND (m.model_name,m.model_id)>($2,$3)
 AND (NOT $12::boolean OR EXISTS (SELECT 1 FROM cmdb.model_revision usable WHERE usable.model_id=m.model_id AND usable.state='published'))
 AND ($4='' OR m.model_name ILIKE '%'||$4||'%' OR f.name ILIKE '%'||$4||'%') AND ($5='' OR m.catalog_scope=$5)
 AND ($11='' OR EXISTS(SELECT 1 FROM cmdb.model_revision cr JOIN cmdb.infrastructure_profile cp ON cp.model_revision_id=cr.model_revision_id WHERE cr.model_id=m.model_id AND cr.state='published' AND cp.compute_platform=$11)) AND ($10='' OR m.model_type=$10) AND ($6::uuid IS NULL OR m.manufacturer_id=$6) AND ($7::uuid IS NULL OR m.family_id=$7) ORDER BY m.model_name,m.model_id LIMIT $8`, iam.Current(r).TenantID, cursor.Key, cursor.ID, q.Get("q"), scope, manufacturer, family, limit+1, canReadTenant, resource, q.Get("compute_platform"), published == "true")
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbModelListResponse{Items: []contract.CmdbModel{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbModel
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		last := out.Items[len(out.Items)-1]
		out.NextCursor = nextCatalogCursor(binding, last.ModelName, last.ModelId)
	}
	iam.JSON(w, 200, out)
	return nil
}
