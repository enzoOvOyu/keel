package cmdb

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
)

// ReadPlanningRackResources is an owning-domain batch read. It reuses the same
// CI visibility rule as CMDB APIs and never lets Kickoff query private tables.
func (s *Service) ReadPlanningRackResources(ctx context.Context, p iam.Principal, ids []uuid.UUID, projected bool) ([]k.KickoffInteractiveRackResource, error) {
	if p.ProjectID == nil || len(ids) == 0 || len(ids) > 2000 {
		return nil, iam.Invalid
	}
	r := importContext(ctx, &p)
	tx, e := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	scope, e := s.scopeWithDB(r, tx, "cmdb.assets.read")
	if e != nil {
		return nil, e
	}
	var readAt time.Time
	if e = tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&readAt); e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT c.ci_id,c.display_name,c.revision,b.model_revision_id,i.rack_height_u,coalesce(a.attributes->'reviewed_import','{}'::jsonb)
 FROM cmdb.ci c JOIN cmdb.asset a USING(tenant_id,ci_id)
 LEFT JOIN cmdb.model_binding_period b ON b.tenant_id=c.tenant_id AND b.asset_id=c.ci_id AND tstzrange(b.valid_from,b.valid_to,'[)') @> now() AND tstzrange(b.recorded_from,b.recorded_to,'[)') @> now()
 LEFT JOIN cmdb.infrastructure_profile i ON i.model_revision_id=b.model_revision_id
 WHERE c.tenant_id=$1 AND c.ci_id=ANY($6::uuid[]) AND a.asset_type='rack' AND `+directVisibleCI+`
 AND (EXISTS(SELECT 1 FROM cmdb.project_ci_assignment x WHERE x.tenant_id=c.tenant_id AND x.ci_id=c.ci_id AND x.project_id=$7 AND x.recorded_to IS NULL AND tstzrange(x.valid_from,x.valid_to,'[)') @> now())
 OR EXISTS(SELECT 1 FROM cmdb.pending_asset_access x WHERE x.tenant_id=c.tenant_id AND x.ci_id=c.ci_id AND x.creator_id=$2 AND x.authorization_project_id=$7 AND x.consumed_at IS NULL))`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, ids, *p.ProjectID)
	if e != nil {
		return nil, e
	}
	byID := map[uuid.UUID]*k.KickoffInteractiveRackResource{}
	heights := map[uuid.UUID]int{}
	for rows.Next() {
		var id uuid.UUID
		var name string
		var revision int
		var model *uuid.UUID
		var height *int
		var raw []byte
		if e = rows.Scan(&id, &name, &revision, &model, &height, &raw); e != nil {
			rows.Close()
			return nil, e
		}
		resource := &k.KickoffInteractiveRackResource{ResourceKey: name, RackCiId: &id, ModelRevisionId: model, SourceReadAt: &readAt, SourceCiRevision: &revision, AvailableU: []struct {
			Height float32 `json:"height"`
			Start  float32 `json:"start"`
		}{}}
		basis := k.KickoffInteractiveRackResourceAvailabilityBasisUnknown
		resource.AvailabilityBasis = &basis
		var details c.CmdbReviewedImportDetails
		if e = json.Unmarshal(raw, &details); e != nil {
			rows.Close()
			return nil, e
		}
		if details.Engineering != nil {
			for field, target := range map[string]**string{"location.site": &resource.Site, "location.room": &resource.Room, "location.row": &resource.Row} {
				if text := (*details.Engineering)[field]; text != "" {
					copy := text
					*target = &copy
				}
			}
			if n, err := strconv.Atoi((*details.Engineering)["location.row_order"]); err == nil && n >= 0 {
				resource.RowOrder = &n
			}
		}
		byID[id] = resource
		if height != nil {
			heights[id] = *height
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	// A project-scoped selection cannot reuse a rack from a different project.
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		seen[id] = true
		if byID[id] == nil {
			return nil, iam.Missing
		}
	}
	rows, e = tx.Query(ctx, `SELECT p.rack_id,p.u_start,p.u_height,p.mounting_face FROM cmdb.rack_placement_period p
 WHERE p.tenant_id=$1 AND p.rack_id=ANY($6::uuid[]) AND tstzrange(p.valid_from,p.valid_to,'[)') @> now() AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> now()
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=p.asset_id AND c.tenant_id=p.tenant_id AND `+directVisibleCI+`)
 ORDER BY p.rack_id,p.u_start,p.u_height,p.mounting_face`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, ids)
	if e != nil {
		return nil, e
	}
	last := map[uuid.UUID]k.KickoffPlanningInterval{}
	for rows.Next() {
		var id uuid.UUID
		var start, height float32
		var face string
		if e = rows.Scan(&id, &start, &height, &face); e != nil {
			rows.Close()
			return nil, e
		}
		interval := k.KickoffPlanningInterval{Start: start, Height: height}
		f := k.KickoffPlanningIntervalFace(face)
		interval.Face = &f
		previous, exists := last[id]
		if exists && previous.Start == start && previous.Height == height && previous.Face != nil && *previous.Face == f {
			continue
		}
		last[id] = interval
		occupied := []k.KickoffPlanningInterval{}
		if byID[id].OccupiedU != nil {
			occupied = *byID[id].OccupiedU
		}
		occupied = append(occupied, interval)
		byID[id].OccupiedU = &occupied
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := []k.KickoffInteractiveRackResource{}
	for _, id := range ids {
		if !seen[id] {
			continue
		}
		delete(seen, id)
		resource := byID[id]
		if projected && heights[id] > 0 {
			basis := k.KickoffInteractiveRackResourceAvailabilityBasisRegisteredCapacityProjection
			resource.AvailabilityBasis = &basis
			resource.AvailableU = registeredPlanningSpace(heights[id], resource.OccupiedU)
		}
		out = append(out, *resource)
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return out, nil
}

// Union occupancy once across fact layers and faces. This is explicitly a
// planning projection of registered space, not a field-availability assertion.
func registeredPlanningSpace(height int, occupied *[]k.KickoffPlanningInterval) []struct {
	Height float32 `json:"height"`
	Start  float32 `json:"start"`
} {
	used := make([]bool, height*2)
	if occupied != nil {
		for _, v := range *occupied {
			for n := max(0, int((v.Start-1)*2)); n < min(len(used), int((v.Start-1+v.Height)*2)); n++ {
				used[n] = true
			}
		}
	}
	out := []struct {
		Height float32 `json:"height"`
		Start  float32 `json:"start"`
	}{}
	for start := 0; start < len(used); {
		if used[start] {
			start++
			continue
		}
		end := start
		for end < len(used) && !used[end] {
			end++
		}
		out = append(out, struct {
			Height float32 `json:"height"`
			Start  float32 `json:"start"`
		}{float32(end-start) / 2, 1 + float32(start)/2})
		start = end
	}
	return out
}
