package cmdb

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// Fabric is the owner. CMDB composes the live read-side projection through this
// application port, so no duplicated state writer or manual synchronization exists.
type FabricDeliveryReader func(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, []uuid.UUID) ([]c.CmdbProjectDeliveryProgress, error)

func (s *Service) enrichDeliveryProgress(r *http.Request, items []c.CmdbAsset) {
	p := iam.Current(r)
	if s.FabricDelivery == nil || p.ProjectID == nil || len(items) == 0 {
		return
	}
	ids := []uuid.UUID{}
	for _, a := range items {
		if a.AssetType == "switch" || a.AssetType == "router" {
			ids = append(ids, a.CiId)
		}
	}
	if len(ids) == 0 {
		return
	}
	rows, err := s.FabricDelivery(r.Context(), *p, *p.ProjectID, p.DeploymentID, ids)
	if err != nil {
		return
	} // Facts stay readable when the auxiliary progress source is unavailable.
	byID := map[uuid.UUID]c.CmdbProjectDeliveryProgress{}
	for _, row := range rows {
		byID[row.AssetId] = row
	}
	for i := range items {
		if value, ok := byID[items[i].CiId]; ok {
			items[i].DeliveryProgress = &value
		}
	}
}
func (s *Service) projectDeliveryProgress(w http.ResponseWriter, r *http.Request) error {
	project, err := nonzeroID(r, "projectId")
	if err != nil {
		return err
	}
	var dep *uuid.UUID
	if raw := r.URL.Query().Get("deployment_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		dep = &id
	}
	p := iam.Current(r)
	if err = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, p, project, dep, "cmdb.assets.read", false); err != nil {
		return err
	}
	if s.FabricDelivery == nil {
		return iam.Unavailable
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT DISTINCT a.ci_id FROM cmdb.project_ci_assignment pa JOIN cmdb.asset a USING(tenant_id,ci_id) WHERE pa.tenant_id=$1 AND pa.project_id=$2 AND ($3::uuid IS NULL OR pa.deployment_id=$3) AND a.asset_type IN('switch','router') AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now() ORDER BY a.ci_id`, p.TenantID, project, dep)
	if err != nil {
		return err
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	values, err := s.FabricDelivery(r.Context(), *p, project, dep, ids)
	if err != nil {
		return err
	}
	out := c.CmdbProjectDeliverySummary{ProjectId: project, Total: len(ids)}
	for _, v := range values {
		switch v.State {
		case "planning":
			out.Planning++
		case "network_implementing":
			out.NetworkImplementing++
		case "network_complete":
			out.NetworkComplete++
		}
	}
	if raw := r.URL.Query().Get("asset_ids"); raw != "" {
		parts := strings.Split(raw, ",")
		if len(parts) > 200 {
			return iam.Invalid
		}
		requested := map[uuid.UUID]bool{}
		for _, part := range parts {
			id, e := uuid.Parse(part)
			if e != nil {
				return iam.Invalid
			}
			requested[id] = true
		}
		items := []c.CmdbProjectDeliveryProgress{}
		for _, v := range values {
			if requested[v.AssetId] {
				items = append(items, v)
			}
		}
		out.Items = &items
	}
	iam.EngineeringAudit(r, &project, dep)
	iam.JSON(w, 200, out)
	return nil
}
