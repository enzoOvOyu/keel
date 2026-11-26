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
	"slices"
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
	if e := s.IAM.Pool.QueryRow(r.Context(), `WITH spares AS (`+fabricSnapshotSpareIDs+`)
		SELECT count(*) FROM cmdb.revision_member rm
		JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
		WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND `+fabricImplementationDevice+`
		AND v.ci_id NOT IN (SELECT object_id FROM spares)`, t.Manifest.TenantId, delivery.PlanningCmdbRevisionId).Scan(&total); e != nil {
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
			if v.Stage == "planning" && r.URL.Query().Get("stage") == "network_implementation" {
				v.Sources = []api.TopologyStageSource{{Producer: "kickoff", CmdbRevisionId: delivery.PlanningCmdbRevisionId,
					SourceRevisionIds: []string{}, EvidenceRefs: []string{}}}
			}
			if v.Stage == "network_implementation" {
				v.State = api.TopologyStageAvailabilityState(t.Context.NetworkImplementation)
				v.Reason = nil
				v.Sources = []api.TopologyStageSource{{Producer: "fabric", CmdbRevisionId: delivery.CmdbRevision.RevisionId, SourceRevisionIds: []string{"fabric-delivery:" + delivery.DeliveryId.String()}, EvidenceRefs: []string{"keel://fabric/deliveries/" + delivery.DeliveryId.String()}}}
			}
		}
	}
	return nil
}

type ProvisionTopologyDeliveryReader func(context.Context, iam.Principal, c.CmdbRevisionManifest, uuid.UUID) (api.ProvisionDelivery, error)

func (s *Service) topologyProvisionDelivery(r *http.Request, m c.CmdbRevisionManifest) (*api.ProvisionDelivery, error) {
	id, err := uuid.Parse(r.URL.Query().Get("provision_delivery_id"))
	if err != nil || id == uuid.Nil || s.ProvisionTopologyDelivery == nil {
		return nil, failure(422, "STAGE_UNAVAILABLE", "Select a qualified Provision delivery and exact installed snapshot")
	}
	delivery, err := s.ProvisionTopologyDelivery(r.Context(), *iam.Current(r), m, id)
	if err != nil {
		return nil, err
	}
	return &delivery, nil
}

func setTopologyProvisionContext(t *topologyRead, delivery api.ProvisionDelivery) {
	t.Context.ProvisionDelivery = &delivery
	stage := api.TopologyContextStageInstalled
	t.Context.Stage = &stage
	t.Context.DeliveryState = "installed"
	// Scope is the selected manifest target population, not all project assets.
	t.Context.Installed = "available"
	if len(delivery.AssetIds) < delivery.PlannedTargetCount {
		t.Context.Installed = "partial"
	}
	if t.Context.Gaps != nil {
		*t.Context.Gaps = slices.DeleteFunc(*t.Context.Gaps, func(gap api.TopologyRequirementGap) bool {
			return gap.AffectedCapability == "actual_lifecycle"
		})
	}
	if t.Context.StageAvailability != nil {
		for i := range *t.Context.StageAvailability {
			item := &(*t.Context.StageAvailability)[i]
			switch item.Stage {
			case "planning":
				item.Sources = []api.TopologyStageSource{{Producer: "kickoff", CmdbRevisionId: delivery.PlanningRevisionId, SourceRevisionIds: []string{}, EvidenceRefs: []string{}}}
			case "installed":
				item.State = api.TopologyStageAvailabilityState(t.Context.Installed)
				item.Reason = nil
				item.Sources = []api.TopologyStageSource{{Producer: "provision", CmdbRevisionId: delivery.CmdbRevisionId,
					SourceRevisionIds: []string{"provision-delivery:" + delivery.DeliveryId.String()},
					EvidenceRefs:      []string{"keel://provision/deliveries/" + delivery.DeliveryId.String()}}}
			}
		}
	}
}
