package cmdb

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
	"net/http"
)

type FabricTopologyDeliveryReader func(context.Context, iam.Principal, c.CmdbRevisionManifest, *uuid.UUID) (*f.FabricDelivery, error)

func (s *Service) topologyFabricDelivery(r *http.Request, m c.CmdbRevisionManifest, required bool) (*f.FabricDelivery, error) {
	var id *uuid.UUID
	if v := r.URL.Query().Get("fabric_delivery_id"); v != "" {
		parsed, e := uuid.Parse(v)
		if e != nil {
			return nil, iam.Invalid
		}
		id = &parsed
	}
	if required && id == nil {
		return nil, failure(422, "FABRIC_DELIVERY_REQUIRED", "Select a qualified Fabric delivery for the actual snapshot")
	}
	if s.FabricTopologyDelivery == nil {
		if required {
			return nil, iam.Unavailable
		}
		return nil, nil
	}
	return s.FabricTopologyDelivery(r.Context(), *iam.Current(r), m, id)
}
func (s *Service) setTopologyFabricContext(r *http.Request, t *topologyRead, delivery *f.FabricDelivery) error {
	if delivery == nil {
		return nil
	}
	var value api.FabricDelivery
	raw, _ := json.Marshal(delivery)
	_ = json.Unmarshal(raw, &value)
	t.Context.FabricDelivery = &value
	var total int
	if e := s.IAM.Pool.QueryRow(r.Context(), `SELECT count(*)FROM cmdb.revision_member rm JOIN cmdb.asset_version av ON av.tenant_id=rm.tenant_id AND av.ci_id=rm.assets_ref AND av.revision=rm.version_number WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND av.asset_type IN('switch','router')`, t.Manifest.TenantId, t.Manifest.CmdbRevision.RevisionId).Scan(&total); e != nil {
		return e
	}
	t.Context.NetworkImplementation = "available"
	if len(delivery.AssetIds) < total {
		t.Context.NetworkImplementation = "partial"
	}
	if t.Context.Gaps != nil {
		gaps := []api.TopologyRequirementGap{}
		for _, gap := range *t.Context.Gaps {
			if gap.AffectedCapability != "actual_lifecycle" {
				gaps = append(gaps, gap)
			}
		}
		t.Context.Gaps = &gaps
	}
	if t.Context.StageAvailability != nil {
		for i := range *t.Context.StageAvailability {
			v := &(*t.Context.StageAvailability)[i]
			if v.Stage == "network_implementation" {
				v.State = api.TopologyStageAvailabilityState(t.Context.NetworkImplementation)
				v.Reason = nil
				v.Sources = []api.TopologyStageSource{{Producer: "fabric", CmdbRevisionId: delivery.CmdbRevision.RevisionId, SourceRevisionIds: []string{"fabric-delivery:" + delivery.DeliveryId.String()}, EvidenceRefs: []string{"keel://fabric/deliveries/" + delivery.DeliveryId.String()}}}
			}
		}
	}
	return nil
}
