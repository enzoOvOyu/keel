package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Overlay derived planning rules on this run's copy. CMDB model revisions stay
// immutable. Recalculation reuses the run's pinned catalog and knowledge pack.
func (s *Service) loadDocumentPrograms(ctx context.Context, pack *uuid.UUID, models map[uuid.UUID]cm.CmdbModelRevision) error {
	if pack == nil || s.Knowledge == nil || len(models) == 0 {
		return nil
	}
	rows, err := s.Knowledge.BoundDocumentClauses(ctx, *pack, slices.Collect(maps.Keys(models)))
	if err != nil {
		return err
	}
	byModel := map[uuid.UUID]*skill.DocumentProgram{}
	sources := map[uuid.UUID]uuid.UUID{}
	for _, row := range rows {
		if previous, ok := sources[row.Model]; ok && previous != row.Source {
			return fmt.Errorf("conflicting published architecture programs for model revision %s", row.Model)
		}
		sources[row.Model] = row.Source
		p := byModel[row.Model]
		if p == nil {
			p = &skill.DocumentProgram{}
			byModel[row.Model] = p
		}
		_, body, ok := strings.Cut(row.Text, "\n")
		if !ok {
			return fmt.Errorf("missing architecture clause in %s", row.Source)
		}
		var x skill.DocumentClause
		if err := json.Unmarshal([]byte(body), &x); err != nil {
			return fmt.Errorf("read published architecture clause: %w", err)
		}
		if x.NodeFabric != nil {
			p.NodeFabric = x.NodeFabric
		}
		if x.Fabric != nil {
			p.Fabric = &skill.BoundFabricProgram{Model: row.Model, Source: row.Source, Clause: row.Chunk, URL: row.URL, Rule: *x.Fabric}
		}
		if x.Fact != nil {
			p.Facts = append(p.Facts, *x.Fact)
		}
		if x.Lane != nil {
			if x.Implementation == "" {
				p.Lanes = append(p.Lanes, *x.Lane)
			} else {
				if p.SwitchLanes == nil {
					p.SwitchLanes = make(map[string][]c.KickoffReferenceTrayLane)
				}
				p.SwitchLanes[x.Implementation] = append(p.SwitchLanes[x.Implementation], *x.Lane)
			}
		}
		if x.Switch != nil {
			p.Switches = append(p.Switches, *x.Switch)
		}
		if x.Wire != nil || x.Material != nil {
			if p.Assembly == nil {
				p.Assembly = &skill.AssemblyWiring{Page: x.Page}
			}
			if x.Wire != nil {
				p.Assembly.Rules = append(p.Assembly.Rules, *x.Wire)
			}
			if x.Material != nil {
				p.Assembly.Materials = append(p.Assembly.Materials, *x.Material)
			}
		}
	}
	for id, p := range byModel {
		m := models[id]
		ext := maps.Clone(deref(m.Specification.Extensions))
		if ext == nil {
			ext = map[string]any{}
		}
		if p.NodeFabric != nil {
			ext["kickoff_node_program"] = p.NodeFabric
		}
		if p.Fabric != nil {
			ext["kickoff_converged_fabric"] = *p.Fabric
		}
		if p.Assembly != nil {
			ext["assembly_wiring"] = p.Assembly
		}
		if len(p.Switches) > 0 {
			for i := range p.Switches {
				lanes, ok := p.SwitchLanes[p.Switches[i].Name]
				if !ok {
					lanes = p.Lanes // Previously published programs used a shared tray map.
				}
				p.Switches[i].TrayLanes = lanes
			}
			ext["kickoff_document_switches"] = p.Switches
		}
		if len(p.Facts) > 0 {
			ext["kickoff_document_facts"] = p.Facts
		}
		ext["kickoff_document_source"] = sources[id]
		m.Specification.Extensions = &ext
		models[id] = m
	}
	return nil
}
