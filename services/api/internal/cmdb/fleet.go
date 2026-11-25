package cmdb

import (
	"context"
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

	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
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
	parent                         *uuid.UUID
	scope, view, search, assetType string
	fact, filter, cursor, kind     string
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
		assetType: q.Get("asset_type"), fact: q.Get("fact_state"), filter: q.Get("filter"), cursor: q.Get("cursor"), kind: q.Get("fleet_kind"), limit: 30}
	for key, dst := range map[string]**uuid.UUID{"project_id": &out.project, "deployment_id": &out.deployment, "asset_id": &out.asset, "parent_asset_ci_id": &out.parent} {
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
		!slices.Contains([]string{"", "server", "management_server", "compute_tray", "rack_scale_system", "storage", "storage_appliance", "switch_tray", "power_shelf", "switch"}, out.assetType) ||
		!slices.Contains([]string{"", "gpu_server", "cpu_server", "compute_tray", "rack_scale", "storage", "rack_member", "unclassified_server"}, out.kind) ||
		!slices.Contains([]string{"", "planned", "observed", "verified"}, out.fact) ||
		!slices.Contains([]string{"", "actual", "software", "unlocated", "identity_conflict", "gpu_inventory_gap"}, out.filter) ||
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
	args := []any{actor.UserID, query.project, query.deployment, page.AsOf, query.asset, query.assetType, query.fact, query.search, query.filter, query.kind, query.parent}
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
			search := query.search
			if id, parseErr := uuid.Parse(query.search); parseErr == nil && query.asset != nil {
				ci, search = &id, ""
			}
			args[7] = ""
			args = append(args, ci, search)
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
		if field == "items" && s.FleetProvision != nil {
			var typed []c.FleetServer
			typed, err = s.enrichFleetProvision(ctx, *actor, tx, page.AsOf, args[:11], items)
			if err != nil {
				return err
			}
			out[field] = typed
		} else {
			out[field] = items
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}

type FleetProvisionReader func(context.Context, database.DBTX, iam.Principal, uuid.UUID, *uuid.UUID, []uuid.UUID, time.Time) (map[uuid.UUID]c.FleetProvision, bool, error)

type fleetProjectScope struct {
	project    uuid.UUID
	deployment uuid.UUID
}

func fleetScopeFor(project uuid.UUID, deployment *uuid.UUID) fleetProjectScope {
	scope := fleetProjectScope{project: project}
	if deployment != nil {
		scope.deployment = *deployment
	}
	return scope
}

func (s *Service) enrichFleetProvision(ctx context.Context, actor iam.Principal, tx pgx.Tx, asOf time.Time, args []any, raw []json.RawMessage) ([]c.FleetServer, error) {
	items := make([]c.FleetServer, len(raw))
	scopes := make(map[fleetProjectScope][]uuid.UUID)
	racks := make([]uuid.UUID, 0)
	for i, item := range raw {
		if err := json.Unmarshal(item, &items[i]); err != nil {
			return nil, err
		}
		a := items[i]
		scope := fleetScopeFor(a.ProjectId, a.DeploymentId)
		scopes[scope] = append(scopes[scope], a.AssetId)
		if a.AssetType == "rack_scale_system" {
			racks = append(racks, a.AssetId)
		}
	}
	type member struct {
		parent, id uuid.UUID
		scope      fleetProjectScope
	}
	members := make([]member, 0)
	if len(racks) > 0 {
		rows, err := tx.Query(ctx, fleetGrants+fleetScope+fleetAuthorizedAssets+`
 SELECT a.parent_asset_id,a.ci_id,a.project_id,a.deployment_id FROM authorized_assets a
 JOIN authorized_assets parent ON a.parent_asset_id=parent.ci_id AND a.project_id=parent.project_id AND a.tenant_id=parent.tenant_id
 WHERE a.asset_type='compute_tray' AND parent.ci_id=ANY($5)`, append(args[:4:4], racks)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m member
			var project uuid.UUID
			var deployment *uuid.UUID
			if err = rows.Scan(&m.parent, &m.id, &project, &deployment); err != nil {
				rows.Close()
				return nil, err
			}
			m.scope = fleetScopeFor(project, deployment)
			members = append(members, m)
			scopes[m.scope] = append(scopes[m.scope], m.id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	provision := make(map[fleetProjectScope]map[uuid.UUID]c.FleetProvision, len(scopes))
	deliveryAccess := make(map[fleetProjectScope]bool, len(scopes))
	for scope, ids := range scopes {
		var deployment *uuid.UUID
		if scope.deployment != uuid.Nil {
			id := scope.deployment
			deployment = &id
		}
		data, canReadDelivery, err := s.FleetProvision(ctx, tx, actor, scope.project, deployment, ids, asOf)
		if err != nil {
			return nil, err
		}
		provision[scope] = data
		deliveryAccess[scope] = canReadDelivery
	}
	delivered := make(map[uuid.UUID]int)
	redacted := make(map[uuid.UUID]bool)
	for _, m := range members {
		status := provision[m.scope]
		redacted[m.parent] = redacted[m.parent] || !deliveryAccess[m.scope]
		if status[m.id].DeliveryRevisionId != nil {
			delivered[m.parent]++
		}
	}
	for i := range items {
		a := &items[i]
		scope := fleetScopeFor(a.ProjectId, a.DeploymentId)
		status := provision[scope]
		if p, ok := status[a.AssetId]; ok {
			a.Provision = &p
		}
		if a.AssetType == "rack_scale_system" && deliveryAccess[scope] && !redacted[a.AssetId] {
			count := delivered[a.AssetId]
			a.DeliveredTrayCount = &count
		}
	}
	return items, nil
}
