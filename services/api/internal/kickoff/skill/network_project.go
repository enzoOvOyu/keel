package skill

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// The network group scopes the compute design. Shared equipment and other host
// roles must remain visible when the model interprets the project as a whole.
func NetworkProjectContext(input c.KickoffInteractiveInput, models map[string]any, targets ...c.KickoffEffectiveComputeNetwork) map[string]any {
	ctx := PlanningContext(input, models, targets...)
	project := ctx["input"].(map[string]any)
	project["material_demands"] = input.MaterialDemands
	project["cable_choices"] = input.CableChoices
	if site := input.SiteConstraints; site != nil {
		project["facilities"] = site.FacilityGroups
		project["external_links"] = site.ExternalLinks
		// The compiled circuit table remains authoritative and can contain thousands of lanes.
		project["explicit_optical_routes"] = len(valueOrEmpty(site.OpticalShuffleRoutes))
	}
	profileCounts := map[string]int{}
	for _, r := range input.Resources {
		data, _ := json.Marshal(map[string]any{"site": r.Site, "room": r.Room, "row": r.Row, "revision": r.ModelRevisionId, "free_u": r.AvailableU, "power_w": r.AvailablePowerW, "failure_domain": r.FailureDomain, "cable_exit": r.CableExit})
		profileCounts[string(data)]++
	}
	type roomProfile struct {
		Count   int             `json:"count"`
		Profile json.RawMessage `json:"profile"`
	}
	var rooms []roomProfile
	for _, k := range slices.Sorted(maps.Keys(profileCounts)) {
		rooms = append(rooms, roomProfile{profileCounts[k], json.RawMessage(k)})
	}
	project["rack_profiles"] = rooms
	// Keep the CAD source locator and the planning geometry. Full drawing graphics
	// have already been interpreted into rack resources and clearance records.
	var layouts []map[string]any
	for _, layout := range valueOrEmpty(input.RoomLayouts) {
		room := map[string]any{"id": layout.LayoutId, "room": layout.Room, "row_counts": layout.RowCounts, "model_revision": layout.ModelRevisionId,
			"room_width_m": layout.RoomWidthM, "room_depth_m": layout.RoomDepthM, "rack_gap_m": layout.RackGapM, "cold_aisle_m": layout.ColdAisleM,
			"hot_aisle_m": layout.HotAisleM, "routing": layout.RoutingKind, "routing_offset_m": layout.RoutingOffsetM, "cross_row_at": layout.CrossRowAt}
		if drawing := layout.Drawing; drawing != nil {
			room["drawing"] = map[string]any{"source": drawing.SourceDocumentId, "page": drawing.Page, "scale": drawing.Scale, "row_clearances": drawing.RowClearances}
		}
		layouts = append(layouts, room)
	}
	project["room_layouts"] = layouts
	project["path_segments"] = input.PathSegments
	project["optic_choices"] = input.OpticChoices
	modelScope := map[string]any{}
	for id, raw := range models {
		m, ok := raw.(cm.CmdbModelRevision)
		if !ok {
			continue
		}
		type cap struct {
			Purpose   string   `json:"purpose"`
			Kind      string   `json:"kind"`
			Connector *string  `json:"connector,omitempty"`
			Rates     []int    `json:"rates_bps"`
			Modes     []string `json:"modes,omitempty"`
			First     string   `json:"first_path"`
			Last      string   `json:"last_path"`
			Count     int      `json:"ports"`
		}
		var caps []cap
		sw := m.Specification.Infrastructure != nil && m.Specification.Infrastructure.Category == "switch"
		if m.PortTemplates != nil {
			for _, p := range *m.PortTemplates {
				kind := PlanningPortPurpose(p.TemplatePath, sw)
				modes := []string{}
				for _, b := range valuePlanningModes(p) {
					modes = append(modes, b.ModeName)
				}
				connector := ""
				if p.Connector != nil {
					connector = *p.Connector
				}
				i := slices.IndexFunc(caps, func(x cap) bool {
					other := ""
					if x.Connector != nil {
						other = *x.Connector
					}
					return x.Kind == p.PortKind && x.Purpose == kind && connector == other && slices.Equal(x.Rates, p.SupportedSpeedBps) && slices.Equal(x.Modes, modes)
				})
				if i < 0 {
					caps = append(caps, cap{kind, p.PortKind, p.Connector, p.SupportedSpeedBps, modes, p.TemplatePath, p.TemplatePath, 1})
				} else {
					caps[i].Count++
					caps[i].Last = p.TemplatePath
				}
			}
		}
		data := map[string]any{"ports": caps, "model_id": m.ModelId, "variant": m.VariantId}
		if ext := m.Specification.Extensions; ext != nil {
			data["part_number"] = (*ext)["manufacturer_part_number"]
		}
		if m.AssemblyTemplates != nil {
			var members []map[string]any
			for _, a := range *m.AssemblyTemplates {
				members = append(members, map[string]any{"path": a.TemplatePath, "type": a.AssetType, "revision": a.ModelRevisionId, "quantity": a.Quantity, "external_purposes": a.ExternalNetworkPurposes})
			}
			data["members"] = members
		}
		modelScope[id] = data
	}
	var programs []BoundFabricProgram
	for _, g := range input.DeviceGroups {
		if g.Quantity < 1 || g.ModelRevisionId == nil {
			continue
		}
		m, _ := models[g.ModelRevisionId.String()].(cm.CmdbModelRevision)
		if m.Specification.Extensions != nil {
			if program, ok := (*m.Specification.Extensions)["kickoff_converged_fabric"].(BoundFabricProgram); ok {
				programs = append(programs, program)
			}
		}
	}
	ctx["bound_fabric_programs"] = programs
	ctx["architecture_models"] = modelScope
	return ctx
}

type ConvergedBand struct {
	Min    int    `json:"min_units"`
	Max    int    `json:"max_units"`
	Tiers  int    `json:"tiers"`
	Shared string `json:"shared"`
	Groups int    `json:"groups"`
}
type ConvergedAttachment struct {
	Anchor              string `json:"anchor,omitempty"`
	UsableTBPerGPU      int    `json:"usable_tb_per_gpu,omitempty"`
	SustainedGbpsPerGPU int    `json:"sustained_gbps_per_gpu,omitempty"`
	GPUPerRack          int    `json:"gpu_per_rack,omitempty"`
	MaxChassisPerUnit   int    `json:"max_chassis_per_unit,omitempty"`
	LinksPerChassis     int    `json:"links_per_chassis,omitempty"`
	LinkGbps            int    `json:"link_gbps,omitempty"`
	Page                int    `json:"page,omitempty"`
	Partition           string `json:"partition"`
	Purpose             string `json:"purpose"`
}
type ConvergedRule struct {
	DualHomedNodeGbps    int                            `json:"dual_homed_node_gbps,omitempty"`
	ServiceAttachments   map[string]ConvergedAttachment `json:"service_attachments,omitempty"`
	LeafPartitionsByPart map[string][]string            `json:"leaf_partitions_by_part,omitempty"`
	UpperModels          []uuid.UUID                    `json:"upper_model_ids,omitempty"`
	UpperParts           []string                       `json:"upper_part_numbers,omitempty"`
	Anchor               string                         `json:"anchor,omitempty"`
	Page                 int                            `json:"page"`
	RacksPerUnit         int                            `json:"racks_per_unit,omitempty"`
	NodesPerUnit         int                            `json:"nodes_per_unit,omitempty"`
	Partitions           []string                       `json:"partitions"`
	Bands                []ConvergedBand                `json:"bands"`
}
type FabricInterpretation struct {
	Model     uuid.UUID
	Rule      *ConvergedRule
	Reference string
	Source    uuid.UUID
	Evidence  uuid.UUID
}

func InterpretedFabric(refs []string, evidence []Evidence) *FabricInterpretation {
	for _, ref := range hardwareReferences {
		if ref.Fabric == nil || ref.Document == nil || !slices.ContainsFunc(refs, func(id string) bool {
			doc := referenceGuide(id)
			return doc != nil && doc.SHA256 == ref.Document.SHA256
		}) {
			continue
		}
		for _, e := range evidence {
			page, _ := e.Locator["page"].(*int)
			source, ok := e.Locator["source_revision_id"].(uuid.UUID)
			if ok && page != nil && *page == ref.Fabric.Page && e.Approved && e.Locator["original_chunk_id"] != nil && e.Locator["canonical_url"] == ref.Document.URL {
				return &FabricInterpretation{Rule: ref.Fabric, Reference: applicableFabricReference(ref.ID, refs, ref.Document.SHA256), Source: source, Evidence: e.ID}
			}
		}
	}
	return nil
}

// A shared source can have separate platform bindings; preserve the selected reference identity.
func applicableFabricReference(owner string, refs []string, checksum string) string {
	for _, id := range refs {
		if doc := referenceGuide(id); doc != nil && doc.SHA256 == checksum {
			return id
		}
	}
	return owner
}

// Replay the same published document program without repeating retrieval or AI classification.
func ConfirmedFabricProgram(ref, url string, source uuid.UUID, m cm.CmdbModelRevision) *FabricInterpretation {
	if p, ok := valueFabricProgram(m); ok && p.Source == source && p.URL == url {
		return &FabricInterpretation{Model: p.Model, Reference: ref, Source: source, Evidence: p.Clause, Rule: &p.Rule}
	}
	for _, r := range hardwareReferences {
		if r.ID == ref && r.Fabric != nil && r.Document != nil && r.Document.URL == url {
			return &FabricInterpretation{Reference: ref, Source: source, Rule: r.Fabric}
		}
	}
	return nil
}
func valueFabricProgram(m cm.CmdbModelRevision) (BoundFabricProgram, bool) {
	if m.Specification.Extensions != nil {
		p, ok := (*m.Specification.Extensions)["kickoff_converged_fabric"].(BoundFabricProgram)
		return p, ok
	}
	return BoundFabricProgram{}, false
}

type PartitionBinding struct {
	Service   string    `json:"service"`
	Group     string    `json:"group_key"`
	Purpose   string    `json:"purpose"`
	Partition string    `json:"partition"`
	Evidence  uuid.UUID `json:"evidence_id"`
}

// Explicit BOM service labels survive catalog matching. Never infer a service from a vendor.
func BOMConvergedService(label string) string {
	normalized := strings.ToLower(strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(label)))
	switch normalized {
	case "hps", "high performance storage", "高性能存储":
		return "hps"
	case "cmx", "context memory storage", "上下文存储":
		return "cmx"
	case "data lake", "数据湖":
		return "data_lake"
	case "misc", "misc node", "misc nodes", "其他业务节点":
		return "misc"
	case "control", "control plane", "tenant control", "provider control", "控制面":
		return "control"
	}
	return ""
}

func DeclaredConvergedService(g c.KickoffInteractiveDeviceGroup) string {
	if g.ConvergedService != nil {
		return string(*g.ConvergedService)
	}
	if g.Role != nil {
		if service := BOMConvergedService(*g.Role); service != "" {
			return service
		}
	}
	return BOMConvergedService(g.Purpose)
}

// Published programs predating service-level binding still refer to the same approved document.
func (d FabricInterpretation) ServiceAttachments() map[string]ConvergedAttachment {
	if len(d.Rule.ServiceAttachments) > 0 {
		return d.Rule.ServiceAttachments
	}
	guide := referenceGuide(d.Reference)
	if guide != nil {
		for _, ref := range hardwareReferences {
			if ref.Document != nil && ref.Document.SHA256 == guide.SHA256 && ref.Fabric != nil {
				return ref.Fabric.ServiceAttachments
			}
		}
	}
	return nil
}

// A previously compiled revision may predate the partition-specific switch matrix.
func (d FabricInterpretation) AccessSwitchParts() map[string][]string {
	if d.Rule.LeafPartitionsByPart != nil {
		return d.Rule.LeafPartitionsByPart
	}
	if guide := referenceGuide(d.Reference); guide != nil {
		for _, ref := range hardwareReferences {
			if ref.Document != nil && ref.Document.SHA256 == guide.SHA256 && ref.Fabric != nil {
				return ref.Fabric.LeafPartitionsByPart
			}
		}
	}
	return nil
}

func projectBindings(proposed []PartitionBinding, input map[string]any, fabric *FabricInterpretation) []PartitionBinding {
	if fabric == nil || len(fabric.ServiceAttachments()) > 0 {
		return nil
	}
	groups, _ := input["device_groups"].([]c.KickoffInteractiveDeviceGroup)
	var out []PartitionBinding
	for _, b := range proposed {
		if b.Evidence != fabric.Evidence || !slices.Contains(fabric.Rule.Partitions, b.Partition) {
			continue
		}
		i := slices.IndexFunc(groups, func(g c.KickoffInteractiveDeviceGroup) bool { return g.GroupKey == b.Group && g.Quantity > 0 })
		if i < 0 {
			continue
		}
		g := groups[i]
		if g.AssetType == "switch" {
			continue
		}
		// Role and port ownership bound by the project take precedence over a suggested classification.
		declared := g.Purpose + " " + g.ModelDescription
		if g.Role != nil {
			declared += " " + *g.Role
		}
		declared = strings.NewReplacer("-", " ", "_", " ").Replace(strings.ToLower(declared))
		valid := false
		switch b.Service {
		case "cmx":
			valid = b.Partition == "compute_inband" && b.Purpose == "storage" && strings.Contains(declared, "cmx")
		case "data_lake":
			valid = b.Partition == "control" && b.Purpose == "storage" && (strings.Contains(declared, "data lake") || strings.Contains(declared, "数据湖"))
		case "control":
			valid = b.Partition == "control" && b.Purpose == "management" && (g.Purpose == "management" || strings.Contains(declared, "control plane") || strings.Contains(declared, "控制面"))
		case "compute_inband":
			valid = b.Partition == "compute_inband" && b.Purpose == "management" && g.Purpose != "management"
		case "hps":
			valid = b.Partition == "hps" && b.Purpose == "storage"
		}
		if valid && !slices.ContainsFunc(out, func(x PartitionBinding) bool { return x.Group == b.Group && x.Purpose == b.Purpose }) {
			out = append(out, b)
		}
	}
	return out
}

func valueOrEmpty[T any](v *[]T) []T {
	if v == nil {
		return nil
	}
	return *v
}
