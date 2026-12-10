package skill

import (
	_ "embed"
	"encoding/json"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

//go:embed network_architecture/recommendation.schema.json
var networkRecommendationSchema json.RawMessage

type NetworkDesignChoice struct {
	ID         string    `json:"architecture_id"`
	EvidenceID uuid.UUID `json:"evidence_id"`
	Reason     string    `json:"reason"`
	ReasonEN   string    `json:"reason_en"`
}

func networkDesignInput(d c.KickoffComputeArchitectureChoice) map[string]any {
	item := map[string]any{"id": d.ArchitectureId, "reference_id": d.Reference.ReferenceId, "technology": d.Technology, "pattern": d.PatternId, "access_wiring": d.AccessWiring, "eligible_for_architecture_selection": true, "physical_wiring_qualified": d.Feasible}
	item["planning_findings"] = d.Findings
	if d.DeviceGroups != nil {
		var groups []map[string]any
		for _, g := range *d.DeviceGroups {
			groups = append(groups, map[string]any{"group": g.GroupKey, "role": g.Role, "quantity": g.Quantity, "revision": g.ModelRevisionId})
		}
		item["device_groups"] = groups
	}
	if d.HgxNcpSizing != nil {
		item["node_fabric"] = d.HgxNcpSizing
		item["physical_wiring_qualified"] = false
		item["eligible_for_architecture_selection"] = d.Feasible
	}
	if d.ReferenceSizing != nil {
		sizing := *d.ReferenceSizing
		// All candidate lanes remain in the solver. Share the per-tray mapping only
		// once in the source evidence; comparing switches needs its plane/rate budget.
		sizing.TrayLanes = nil
		item["sizing"] = sizing
	}
	if d.ReferenceLayout != nil {
		item["layout"] = d.ReferenceLayout
	}
	type accessLink struct {
		Kind  c.KickoffNetworkLinkPreviewLink  `json:"link"`
		State c.KickoffNetworkLinkPreviewState `json:"state"`
		Rates []int64                          `json:"rates_bps"`
	}
	var links []accessLink
	if d.Preview != nil {
		for _, l := range *d.Preview {
			links = append(links, accessLink{l.Link, l.State, l.SpeedsBps})
		}
	}
	item["connections"] = links
	return item
}
