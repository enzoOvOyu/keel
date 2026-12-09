package planning

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Resolve the document's template identities against the selected model revision.
// The table describes expected wiring. Individual assigned endpoints are emitted by network().
func assemblyWiringLines(groups []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffAssemblyWiringLine {
	var rows []c.KickoffAssemblyWiringLine
	for _, g := range groups {
		root := models[value(g.ModelRevisionId)]
		spec := skill.CatalogAssemblyWiring(root)
		if spec == nil || g.Quantity <= 0 {
			continue
		}
		members := map[string]cm.CmdbAssemblyTemplate{}
		for _, m := range value(root.AssemblyTemplates) {
			members[m.TemplatePath] = m
		}
		for _, rule := range spec.Rules {
			member, ok := members[rule.Member]
			if !ok {
				continue
			}
			quantity := member.Quantity * max(rule.Count, 1)
			source := rule.Member
			if rule.MemberLabel != "" {
				source = rule.MemberLabel
			}
			peer := rule.Peer
			if rule.PeerLabel != "" && !strings.HasPrefix(peer, "@") {
				peer = rule.PeerLabel
			}
			if rule.Port != "" {
				child := assemblyMemberModel(root, member, models)
				found := false
				for _, p := range value(child.PortTemplates) {
					if p.TemplatePath == rule.Port {
						source = p.Name
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}
			rows = append(rows, c.KickoffAssemblyWiringLine{ModelRevisionId: root.ModelRevisionId, GroupKey: g.GroupKey, Page: spec.Page, Source: source, Target: peer, PerRack: quantity, Quantity: quantity * g.Quantity, RateBps: &rule.Rate})
		}
		for _, mat := range spec.Materials {
			for _, t := range value(root.ComponentTemplates) {
				if t.TemplatePath == mat.Component && t.Quantity > 0 {
					rows = append(rows, c.KickoffAssemblyWiringLine{ModelRevisionId: root.ModelRevisionId, GroupKey: g.GroupKey, Page: spec.Page, Source: mat.Label, Target: t.TemplatePath, PerRack: t.Quantity, Quantity: t.Quantity * g.Quantity, IncludedMaterial: ptr(true)})
				}
			}
		}
	}
	return rows
}

func includedRackMaterials(rows []c.KickoffAssemblyWiringLine) []c.KickoffPlanningRecord {
	var materials []c.KickoffPlanningRecord
	for _, row := range rows {
		if value(row.IncludedMaterial) {
			materials = append(materials, c.KickoffPlanningRecord{RecordKey: fmt.Sprintf("53-included:%s/%s", row.GroupKey, row.Target), Kind: "bom", Label: row.Source, GroupKey: ptr(row.GroupKey), AssemblyTemplatePath: ptr(row.Target), Quantity: ptr(row.Quantity), Status: "included_in_assembly", Message: ptr(fmt.Sprintf("整柜随附 · 第 %d 页 / Included in rack assembly · p. %d", row.Page, row.Page))})
		}
	}
	return materials
}

// The authoring Skill sees the same effective member port paths as the solver,
// including parent-owned port overlays.
func AssemblyDocumentTemplates(root cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision) map[string]any {
	members := map[string]any{}
	for _, m := range value(root.AssemblyTemplates) {
		child := assemblyMemberModel(root, m, models)
		ports := map[string]string{}
		for _, p := range append(deviceEndpointSlots(device{model: child, kind: string(m.AssetType)}, "oob"), Slots(child, "shared_management_ipmi")...) {
			ports[p.TemplatePath] = p.Name
		}
		members[m.TemplatePath] = map[string]any{"kind": m.AssetType, "quantity": m.Quantity, "ports": ports}
	}
	components := map[string]string{}
	for _, c := range value(root.ComponentTemplates) {
		components[c.TemplatePath] = string(c.ComponentType)
	}
	return map[string]any{"members": members, "components": components}
}

func CheckAssemblyProgram(root cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision, program skill.AssemblyWiring) error {
	members := map[string]cm.CmdbAssemblyTemplate{}
	for _, m := range value(root.AssemblyTemplates) {
		members[m.TemplatePath] = m
	}
	seen := map[[2]string]bool{}
	for _, w := range program.Rules {
		m, ok := members[w.Member]
		if !ok {
			return fmt.Errorf("unknown assembly member %s", w.Member)
		}
		key := [2]string{w.Member, w.Port}
		if seen[key] {
			return fmt.Errorf("multiple peer rules for %s/%s", w.Member, w.Port)
		}
		seen[key] = true
		if w.Peer != "@row" && w.Peer != "@aggregation" {
			if target, ok := members[w.Peer]; !ok || target.AssetType != "switch" {
				return fmt.Errorf("unknown rack switch %s", w.Peer)
			}
		}
		if w.Port == "" {
			if m.AssetType != "switch" || w.Peer != "@aggregation" || w.Count < 1 {
				return fmt.Errorf("incomplete switch uplink %s", w.Member)
			}
			continue
		}
		child := assemblyMemberModel(root, m, models)
		if !slices.ContainsFunc(value(child.PortTemplates), func(p cm.CmdbPortTemplate) bool {
			return p.TemplatePath == w.Port && slices.Contains(p.SupportedSpeedBps, int(w.Rate))
		}) {
			return fmt.Errorf("unknown port or unsupported rate %s/%s (%d bps)", w.Member, w.Port, w.Rate)
		}
	}
	for _, mat := range program.Materials {
		if !slices.ContainsFunc(value(root.ComponentTemplates), func(c cm.CmdbComponentTemplate) bool { return c.TemplatePath == mat.Component }) {
			return fmt.Errorf("unknown factory material %s", mat.Component)
		}
	}
	return nil
}
