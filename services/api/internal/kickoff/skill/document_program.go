package skill

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// A program binds a reviewed reference to one exact BOM revision. Individual
// clauses occupy independent knowledge chunks, so long tables cannot split JSON.
type NodeFabricRule struct {
	PublishedNodes    []int `json:"published_nodes"`
	Page              int   `json:"page"`
	Table             int   `json:"table"`
	NodesPerSU        int   `json:"nodes_per_su"`
	Tiers             int   `json:"tiers"`
	Planes            int   `json:"planes"`
	RailsPerLeaf      int   `json:"rails_per_leaf"`
	LaneGbps          int   `json:"lane_gbps"`
	MaximumNodes      int   `json:"maximum_nodes"`
	UplinkShuffleFrom int   `json:"uplink_shuffle_from"`
}
type NodeFabricProgram struct {
	Revision string           `json:"revision"`
	Rules    []NodeFabricRule `json:"rules"`
}

func ReviewedNodeProgram(m cm.CmdbModelRevision, checksum string) *NodeFabricProgram {
	for _, row := range hardwareReferences {
		if row.Document != nil && row.Document.SHA256 == checksum && slices.Contains(row.ModelIDs, m.ModelId) && slices.Contains(row.VariantIDs, m.VariantId) {
			return row.NodeFabric
		}
	}
	return nil
}

// Runtime only consumes clauses loaded from the project's pinned knowledge pack.
func NodeProgram(m cm.CmdbModelRevision) *NodeFabricProgram {
	if m.Specification.Extensions != nil {
		if p, ok := (*m.Specification.Extensions)["kickoff_node_program"].(*NodeFabricProgram); ok {
			return p
		}
	}
	return nil
}

type DocumentProgram struct {
	NodeFabric  *NodeFabricProgram
	Fabric      *BoundFabricProgram
	SwitchLanes map[string][]c.KickoffReferenceTrayLane
	Facts       []PageFact
	Assembly    *AssemblyWiring
	Lanes       []c.KickoffReferenceTrayLane
	Switches    []DocumentSwitch
}

type DocumentSwitch struct {
	LaneTable        *SourceLaneTable             `json:"lane_table,omitempty"`
	TrayLanes        []c.KickoffReferenceTrayLane `json:"tray_lanes,omitempty"`
	Optics           string                       `json:"optics"`
	RacksPerSU       int                          `json:"racks_per_su"`
	MaximumSU        int                          `json:"maximum_su"`
	TraysPerRack     int                          `json:"trays_per_rack"`
	Planes           int                          `json:"planes"`
	Rails            int                          `json:"rails"`
	LaneGbps         int                          `json:"lane_gbps"`
	Radix            int                          `json:"lane_positions_per_plane"`
	Uplinks          int                          `json:"uplinks_per_plane"`
	Name             string                       `json:"name"`
	PartNumber       string                       `json:"part_number,omitempty"`
	PlanesPerChassis int                          `json:"planes_per_chassis"`
	AccessShuffle    bool                         `json:"access_shuffle"`
	Pages            []int                        `json:"pages"`
}

func ProgramSwitches(m cm.CmdbModelRevision) []DocumentSwitch {
	if m.Specification.Extensions == nil {
		return nil
	}
	raw := (*m.Specification.Extensions)["kickoff_document_switches"]
	if raw == nil {
		return nil
	}
	if value, ok := raw.([]DocumentSwitch); ok {
		return value
	}
	data, err := json.Marshal(raw)
	var value []DocumentSwitch
	if err != nil || json.Unmarshal(data, &value) != nil {
		return nil
	}
	return value
}

func (r EngineeringSkillRunner) CompileSwitchImplementations(ctx context.Context, req Request, pages []CompiledPage, sourceTables map[int]string, approvedContext ...string) ([]DocumentSwitch, error) {
	var evidence []CompiledPage
	for _, page := range pages {
		var rules []DocumentRule
		for _, rule := range page.Rules {
			if rule.Domain == "compute" || rule.Domain == "cabling" || rule.Domain == "assembly" {
				rules = append(rules, rule)
			}
		}
		if len(rules) > 0 {
			page.Rules = rules
			evidence = append(evidence, page)
		}
	}
	if len(evidence) == 0 {
		return nil, nil
	}
	req.Task = "kickoff.architecture_document"
	req.PromptVersion, req.SkillVersion, req.SchemaVersion = "document-switches-v2", "architecture-document-v1", "1.0.0"
	req.OperationID, req.MaxOutputTokens = uuid.New(), 2400
	req.Prompt = "Extract switch implementations of the Spectrum-X compute fabric explicitly defined by this design. Give the exact published switch model name, part number only if printed, number of different compute planes sharing one physical switch chassis, whether host access uses an optical shuffle, and the supporting PDF page numbers. For each rack-scale design point specified in the document, use its actual plane count and extract its SU size (racks), maximum compute SUs, compute trays per rack, rails, planes, lane rate (Gbps), lane radix per logical switch plane, and standard full-SU uplink lanes PER plane on a leaf. Convert aggregate socket count to per-plane lanes when multiple planes share a chassis. Use the documented full reference case, not a partial rack or an alternate uplink budget. Leave lane_positions_per_plane unset when the index supplies no radix. Published chassis capacity is resolved separately. State optics as pluggable, single_asic_cpo, or multi_asic_cpo. Keep distinct physical implementations separate. Never list a capability overview, southbound, illustrative comparison, InfiniBand, or unspecified alternative as a compute implementation. If plane sharing or shuffle topology is not specified, omit that alternative. If the approved tables include explicit numeric coordinates for this implementation, return lane_table with its applicable pages and the exact column headings for plane, rail, cage, mpo, lane, cx9 (NIC ASIC), and gpu. A shared tray table can serve multiple switch implementations if it explicitly applies. Omit lane_table for examples, capability tables or insufficient source cells. Return an empty list when not applicable."
	req.Schema = json.RawMessage(`{"type":"object","required":["switches"],"additionalProperties":false,"properties":{"switches":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["name","planes_per_chassis","access_shuffle","pages","racks_per_su","maximum_su","trays_per_rack","planes","rails","lane_gbps","uplinks_per_plane","optics"],"properties":{"lane_table":{"type":"object","additionalProperties":false,"required":["pages","columns"],"properties":{"pages":{"type":"array","items":{"type":"integer","minimum":1},"minItems":1},"columns":{"type":"object","properties":{"plane":{"type":"string","minLength":1},"rail":{"type":"string","minLength":1},"cage":{"type":"string","minLength":1},"mpo":{"type":"string","minLength":1},"lane":{"type":"string","minLength":1},"cx9":{"type":"string","minLength":1},"gpu":{"type":"string","minLength":1}},"required":["plane","rail","cage","mpo","lane","cx9","gpu"],"additionalProperties":false}}},"optics":{"enum":["pluggable","single_asic_cpo","multi_asic_cpo"]},"racks_per_su":{"type":"integer","minimum":1},"maximum_su":{"type":"integer","minimum":1},"trays_per_rack":{"type":"integer","minimum":1},"planes":{"type":"integer","minimum":1},"rails":{"type":"integer","minimum":1},"lane_gbps":{"type":"integer","minimum":1},"lane_positions_per_plane":{"type":"integer","minimum":1},"uplinks_per_plane":{"type":"integer","minimum":1},"name":{"type":"string","minLength":1},"part_number":{"type":"string"},"planes_per_chassis":{"type":"integer","minimum":1},"access_shuffle":{"type":"boolean"},"pages":{"type":"array","minItems":1,"items":{"type":"integer","minimum":1}}}}}}}`)
	req.Context = marshal(map[string]any{"page_rules": evidence, "approved_tables": sourceTables, "approved_design_context": approvedContext})
	resp, err := r.Gateway.GenerateStructured(ctx, req)
	if err != nil {
		return nil, err
	}
	var out struct {
		Switches []DocumentSwitch `json:"switches"`
	}
	if err = json.Unmarshal(resp.JSON, &out); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i := range out.Switches {
		s := &out.Switches[i]
		if t := s.LaneTable; t != nil {
			lanes, err := readSourceLaneTable(*t, sourceTables, s.Planes, s.Rails)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Name, err)
			}
			s.TrayLanes = lanes
			s.Pages = slices.Compact(slices.Sorted(slices.Values(append(s.Pages, t.Pages...))))
			s.LaneTable = nil
		}
		if seen[strings.ToLower(s.Name)] {
			return nil, fmt.Errorf("repeated implementation %s", s.Name)
		}
		seen[strings.ToLower(s.Name)] = true
		for _, n := range s.Pages {
			if !slices.ContainsFunc(evidence, func(p CompiledPage) bool { return p.Page == n }) {
				return nil, fmt.Errorf("implementation %s cites unavailable page %d", s.Name, n)
			}
		}
	}
	return out.Switches, nil
}

type PageFact struct {
	Page int `json:"page"`
	DocumentRule
}
type DocumentClause struct {
	NodeFabric     *NodeFabricProgram          `json:"node_fabric,omitempty"`
	Fabric         *ConvergedRule              `json:"converged_fabric,omitempty"`
	Implementation string                      `json:"implementation,omitempty"`
	Lane           *c.KickoffReferenceTrayLane `json:"lane,omitempty"`
	Fact           *PageFact                   `json:"fact,omitempty"`

	Page     int               `json:"page,omitempty"`
	Wire     *AssemblyWire     `json:"wire,omitempty"`
	Material *AssemblyMaterial `json:"material,omitempty"`
	Switch   *DocumentSwitch   `json:"switch,omitempty"`
}
