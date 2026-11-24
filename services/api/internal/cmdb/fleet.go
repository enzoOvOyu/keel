package cmdb

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"keel/services/api/internal/iam"
)

const fleetGrants = `
WITH project_permissions AS MATERIALIZED (
 SELECT p.tenant_id,p.project_id,p.name,b.deployment_id,rp.permission_code
 FROM project.member m JOIN project.project p USING(project_id)
 JOIN iam.membership membership ON membership.user_id=m.user_id AND membership.tenant_id=p.tenant_id
 JOIN iam.tenant tenant ON tenant.tenant_id=p.tenant_id AND tenant.status='active'
 JOIN iam.role_binding b ON b.user_id=m.user_id AND b.project_id=p.project_id AND b.tenant_id=p.tenant_id
 JOIN iam.role r USING(role_id) JOIN iam.role_permission rp USING(role_id)
 WHERE m.user_id=$1 AND m.status='active' AND r.scope IN('project','deployment')
   AND rp.permission_code IN('fleet.read','cmdb.assets.read','project.read','provision.oob.read')
), scopes AS (
 SELECT DISTINCT tenant_id,project_id,name,NULL::uuid AS deployment_id,NULL::text AS deployment_name FROM project_permissions
 UNION ALL
 SELECT DISTINCT g.tenant_id,g.project_id,g.name,d.deployment_id,d.name FROM project_permissions g
 JOIN project.deployment d ON d.project_id=g.project_id AND (g.deployment_id IS NULL OR g.deployment_id=d.deployment_id)
), grants AS MATERIALIZED (
 SELECT s.*,bool_or(p.permission_code='provision.oob.read') AS provision
 FROM scopes s JOIN project_permissions p ON p.project_id=s.project_id
   AND (p.deployment_id IS NULL OR p.deployment_id=s.deployment_id)
 GROUP BY s.tenant_id,s.project_id,s.name,s.deployment_id,s.deployment_name
 HAVING count(DISTINCT p.permission_code) FILTER(WHERE p.permission_code IN('fleet.read','cmdb.assets.read','project.read'))=3
)`

type fleetQuery struct {
	project, deployment, asset     *uuid.UUID
	scope, view, search, assetType string
	fact, filter, cursor           string
	limit                          int
	readAt                         time.Time
}

type fleetCursor struct {
	Binding [32]byte
	AsOf    time.Time
	Key     string
	ID      uuid.UUID
}

func readFleetQuery(q url.Values) (out fleetQuery, err error) {
	out = fleetQuery{scope: q.Get("scope"), view: q.Get("view"), search: strings.TrimSpace(q.Get("q")),
		assetType: q.Get("asset_type"), fact: q.Get("fact_state"), filter: q.Get("filter"), cursor: q.Get("cursor"), limit: 30}
	for key, dst := range map[string]**uuid.UUID{"project_id": &out.project, "deployment_id": &out.deployment, "asset_id": &out.asset} {
		if raw := q.Get(key); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil || id == uuid.Nil {
				return out, iam.Invalid
			}
			*dst = &id
		}
	}
	if raw := q.Get("read_at"); raw != "" {
		out.readAt, err = time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return out, iam.Invalid
		}
	}
	if raw := q.Get("limit"); raw != "" {
		out.limit, err = strconv.Atoi(raw)
		if err != nil || out.limit < 1 || out.limit > 100 {
			return out, iam.Invalid
		}
	}
	if !slices.Contains([]string{"overview", "servers", "gpus", "exceptions"}, out.view) ||
		!slices.Contains([]string{"", "server", "management_server", "compute_tray"}, out.assetType) ||
		!slices.Contains([]string{"", "planned", "observed", "verified"}, out.fact) ||
		!slices.Contains([]string{"", "actual", "software", "unlocated", "identity_conflict"}, out.filter) ||
		len(out.search) > 200 {
		return out, iam.Invalid
	}
	switch out.scope {
	case "authorized":
		if out.project == nil && out.deployment == nil {
			return out, nil
		}
	case "project":
		if out.project != nil && out.deployment == nil {
			return out, nil
		}
	case "deployment":
		if out.project != nil && out.deployment != nil {
			return out, nil
		}
	}
	return out, iam.Invalid
}

func (s *Service) registerFleet(m *http.ServeMux) {
	s.IAM.Route(m, "GET /api/v1/fleet/scopes", "", s.fleetScopes)
	s.IAM.Route(m, "GET /api/v1/fleet/inventory", "", s.fleetInventory)
}

func (s *Service) fleetScopes(w http.ResponseWriter, r *http.Request) error {
	var payload json.RawMessage
	err := s.IAM.Pool.QueryRow(r.Context(), fleetGrants+`
 SELECT coalesce(jsonb_agg(to_jsonb(projects) ORDER BY project_name,project_id),'[]'::jsonb)
 FROM (
  SELECT project_id,name AS project_name,bool_or(deployment_id IS NULL) AS project_wide,
    coalesce(jsonb_agg(jsonb_build_object('deployment_id',deployment_id,'name',deployment_name)
        ORDER BY deployment_name,deployment_id) FILTER(WHERE deployment_id IS NOT NULL),'[]') AS deployments
  FROM grants GROUP BY project_id,name
 ) projects`, iam.Current(r).UserID).Scan(&payload)
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, map[string]json.RawMessage{"items": payload})
	return nil
}

const fleetScope = `
, selected_grants AS MATERIALIZED (
 SELECT * FROM grants WHERE ($2::uuid IS NULL OR project_id=$2) AND ($3::uuid IS NULL OR deployment_id=$3)
)`

// Fleet authorization always uses account grants and explicit query scope. A
// stale cursor must not read old scope after project membership is revoked.
func (s *Service) fleetInventory(w http.ResponseWriter, r *http.Request) error {
	query, err := readFleetQuery(r.URL.Query())
	if err != nil {
		return err
	}
	ctx := r.Context()
	actor := iam.Current(r)
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var authorization []byte
	var asOf time.Time
	if err = tx.QueryRow(ctx, fleetGrants+fleetScope+`
 SELECT coalesce(jsonb_agg(jsonb_build_array(tenant_id,project_id,deployment_id,provision)
   ORDER BY project_id,deployment_id),'[]'::jsonb),transaction_timestamp() FROM selected_grants`,
		actor.UserID, query.project, query.deployment).Scan(&authorization, &asOf); err != nil {
		return err
	}
	if string(authorization) == "[]" {
		return iam.Denied
	}
	key := r.URL.Query()
	key.Del("cursor")
	binding := sha256.Sum256([]byte(actor.UserID.String() + ":" + string(authorization) + ":" + key.Encode()))
	page := fleetCursor{Binding: binding, AsOf: asOf}
	if !query.readAt.IsZero() {
		if query.readAt.After(asOf) || asOf.Sub(query.readAt) > 30*time.Minute {
			return failure(409, "FLEET_CURSOR_EXPIRED", "The Fleet read has expired. Refresh the list.")
		}
		page.AsOf = query.readAt
	}
	if query.cursor != "" {
		raw, decodeErr := base64.RawURLEncoding.DecodeString(query.cursor)
		if decodeErr != nil || json.Unmarshal(raw, &page) != nil || page.Binding != binding ||
			page.AsOf.After(asOf) || asOf.Sub(page.AsOf) > 30*time.Minute || page.ID == uuid.Nil {
			return failure(409, "FLEET_CURSOR_EXPIRED", "The Fleet scope or read has changed. Refresh the list.")
		}
	}
	args := []any{actor.UserID, query.project, query.deployment, page.AsOf, query.asset, query.assetType, query.fact, query.search, query.filter}
	common := fleetGrants + fleetScope + fleetInventorySQL
	out := map[string]any{"as_of": page.AsOf, "has_more": false, "items": []any{}, "gpus": []any{}}
	if query.view == "overview" {
		var data json.RawMessage
		if err := tx.QueryRow(ctx, common+fleetSummarySQL, args...).Scan(&data); err != nil {
			return err
		}
		out["summary"] = data
	} else {
		sql, field := fleetServersSQL, "items"
		if query.view == "exceptions" && query.filter == "" {
			args[8] = "exceptions"
		}
		args = append(args, page.Key, page.ID, query.limit+1)
		if query.view == "gpus" {
			sql, field = fleetGPUsSQL, "gpus"
			var ci *uuid.UUID
			if id, parseErr := uuid.Parse(query.search); parseErr == nil && query.asset != nil {
				ci, args[7] = &id, ""
			}
			args = append(args, ci)
		}
		rows, err := tx.Query(ctx, common+sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		items := make([]json.RawMessage, 0, query.limit)
		for rows.Next() {
			if len(items) == query.limit {
				out["has_more"] = true
				raw, _ := json.Marshal(page)
				out["next_cursor"] = base64.RawURLEncoding.EncodeToString(raw)
				break
			}
			var data json.RawMessage
			if err := rows.Scan(&page.Key, &page.ID, &data); err != nil {
				return err
			}
			items = append(items, data)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		out[field] = items
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}
