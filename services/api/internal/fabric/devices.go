package fabric

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

type devicePageReader interface {
	ReadFabricDevicePage(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, uuid.UUID, *uuid.UUID, []uuid.UUID, string, string, int, ...cmdb.FabricDeviceListOptions) (cm.CmdbFabricDevicesPage, error)
}

// Device selection belongs to Fabric intent; canonical facts are always resolved by CMDB.
func intentDeviceScope(plan f.FabricPlan, plane, role, tier, group string) []uuid.UUID {
	if plane == "" && role == "" && tier == "" && group == "" {
		return nil
	}
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, v := range plan.Devices {
		if plane != "" && v.PlaneId.String() != plane || role != "" && v.Role != role || tier != "" && (v.Tier == nil || *v.Tier != tier) || group != "" && (v.GroupId == nil || v.GroupId.String() != group) {
			continue
		}
		if !seen[v.AssetId] {
			ids = append(ids, v.AssetId)
			seen[v.AssetId] = true
		}
	}
	return ids
}

func (s *Service) listDevices(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.read", false); err != nil {
		return err
	}
	facts, ok := s.CMDB.(devicePageReader)
	if !ok {
		return iam.Unavailable
	}
	p := *iam.Current(r)
	workspace, err := s.workspace(r.Context(), p)
	if err != nil {
		return err
	}
	plan, err := s.plan(r.Context(), workspace)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	limit := 50
	if q.Get("limit") != "" {
		limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 || limit > 200 {
			return iam.Invalid
		}
	}
	ids := intentDeviceScope(plan, q.Get("plane_id"), q.Get("role"), q.Get("tier"), q.Get("group_id"))
	if raw := q.Get("asset_ids"); raw != "" {
		selected := []uuid.UUID{}
		allowed := map[uuid.UUID]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		for _, v := range strings.Split(raw, ",") {
			id, e := uuid.Parse(v)
			if e != nil {
				return iam.Invalid
			}
			if ids == nil || allowed[id] {
				selected = append(selected, id)
			}
		}
		if len(selected) > 200 {
			return iam.Invalid
		}
		ids = selected
	}
	if stage := q.Get("stage"); stage != "" {
		if stage != "planning" && stage != "network_implementing" && stage != "network_complete" {
			return iam.Invalid
		}
		scoped := ids
		if scoped == nil {
			scoped, err = s.CMDB.FabricDeviceIDs(r.Context(), p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
			if err != nil {
				return err
			}
		}
		records, e := s.DeliveryProgress(r.Context(), p, workspace.ProjectId, workspace.DeploymentId, scoped)
		if e != nil {
			return e
		}
		ids = []uuid.UUID{}
		for _, v := range records {
			if string(v.State) == stage {
				ids = append(ids, v.AssetId)
			}
		}
	}
	options := cmdb.FabricDeviceListOptions{Rack: strings.TrimSpace(q.Get("rack")), NameOrder: q.Get("name_order")}
	if len(options.Rack) > 128 || options.NameOrder != "" && options.NameOrder != "asc" && options.NameOrder != "desc" {
		return iam.Invalid
	}
	scope := []any{p.UserID, p.ProjectID, p.DeploymentID, workspace.Revision, plan.Revision, q.Get("q"), q.Get("plane_id"), q.Get("role"), q.Get("tier"), q.Get("group_id"), q.Get("asset_ids"), q.Get("stage"), limit}
	if options != (cmdb.FabricDeviceListOptions{}) {
		scope = append(scope, options)
	}
	binding := base64.RawURLEncoding.EncodeToString(iam.Digest(string(jsonBytes(scope))))
	cursor := ""
	if raw := q.Get("cursor"); raw != "" {
		parts := strings.SplitN(raw, ".", 2)
		if len(parts) != 2 || parts[0] != binding {
			return iam.Conflict
		}
		cursor = parts[1]
	}
	page, err := facts.ReadFabricDevicePage(r.Context(), p, workspace.ProjectId, workspace.DeploymentId, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, ids, q.Get("q"), cursor, limit, options)
	if err != nil {
		return err
	}
	out := f.FabricDevicePage{Activities: []f.FabricDeviceActivity{}, PlanRevision: plan.Revision, WorkspaceRevision: workspace.Revision}
	if err = json.Unmarshal(jsonBytes(page), &out); err != nil {
		return err
	}
	if out.NextCursor != nil {
		v := binding + "." + *out.NextCursor
		out.NextCursor = &v
	}
	pageIDs := []uuid.UUID{}
	for _, a := range out.Items {
		pageIDs = append(pageIDs, a.CiId)
	}
	if len(pageIDs) > 0 {
		progress, e := s.DeliveryProgress(r.Context(), p, workspace.ProjectId, workspace.DeploymentId, pageIDs)
		if e != nil {
			return e
		}
		var typedProgress []f.CmdbProjectDeliveryProgress
		if e = json.Unmarshal(jsonBytes(progress), &typedProgress); e != nil {
			return e
		}
		byID := map[uuid.UUID]f.CmdbProjectDeliveryProgress{}
		for _, v := range typedProgress {
			byID[v.AssetId] = v
		}
		for i := range out.Items {
			v := byID[out.Items[i].CiId]
			out.Items[i].DeliveryProgress = &v
		}
		// Restrict before aggregation: one page of device IDs, no per-device HTTP requests.
		rows, e := s.IAM.Pool.Query(r.Context(), `WITH activity AS (
   SELECT t.asset_id,'discovery'::text kind,j.task_id reference_id,t.status,coalesce(t.observed_at,j.updated_at) updated_at,
    (SELECT b.execution_id FROM fabric.task_batch b WHERE b.task_id=j.task_id AND t.asset_id=ANY(b.target_assets) LIMIT 1) execution_id,t.message,
    (SELECT x->>'host' FROM jsonb_array_elements(j.parameters->'targets')x WHERE x->>'asset_id'=t.asset_id::text LIMIT 1) host
   FROM fabric.task_target t JOIN fabric.implementation_task j USING(task_id)
   WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=ANY($4) AND j.state<>'preview'
   UNION ALL
   SELECT t.asset_id,'configuration',j.changeset_id,t.status,coalesce((t.raw_result->>'observed_at')::timestamptz,j.created_at),t.execution_id,t.message,t.host
   FROM fabric.configuration_target t JOIN fabric.configuration_changeset j USING(changeset_id)
   WHERE j.tenant_id=$1 AND j.project_id=$2 AND j.deployment_id IS NOT DISTINCT FROM $3::uuid AND t.asset_id=ANY($4) AND j.state IN('submitted','verified','needs_attention'))
   SELECT DISTINCT ON(asset_id) asset_id,kind,reference_id,status,updated_at,execution_id,message,host FROM activity ORDER BY asset_id,updated_at DESC,reference_id DESC`, p.TenantID, workspace.ProjectId, workspace.DeploymentId, pageIDs)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var v f.FabricDeviceActivity
			if e = rows.Scan(&v.AssetId, &v.Kind, &v.ReferenceId, &v.Status, &v.UpdatedAt, &v.ExecutionId, &v.Message, &v.Host); e != nil {
				return e
			}
			out.Activities = append(out.Activities, v)
		}
		if e = rows.Err(); e != nil {
			return e
		}
	}
	canonical, e := typedAssets(out.Items)
	if e != nil {
		return e
	}
	prep, e := s.devicePreparation(r.Context(), p, workspace, canonical)
	if e != nil {
		return e
	}
	observed, e := s.observedDevicePage(r.Context(), p, workspace, pageIDs)
	if e != nil {
		return e
	}
	observed = s.retainLegacyCollection(r.Context(), p, out.Activities, observed)
	if q.Get("include_observed_details") != "true" {
		for i := range observed {
			v := true
			observed[i].DetailsDeferred = &v
			observed[i].Interfaces = []f.FabricCollectedInterface{}
			observed[i].Neighbors = []f.FabricCollectedNeighbor{}
			observed[i].Addressing = nil
		}
	}
	out.ObservedDevices = &observed
	out.Preparation = &prep
	iam.JSON(w, 200, out)
	return nil
}
