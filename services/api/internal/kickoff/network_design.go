package kickoff

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Preserve an explicitly selected, still applicable design while showing the
// recommended alternatives for this project. Diagnostic cases stay outside the picker.
func applyProjectDesigns(head *c.KickoffNetworkLinkPreview, result skill.NetworkArchitecture, input c.KickoffInteractiveInput, group string) {
	all := deref(head.ComputeArchitectures)
	if len(all) == 0 {
		return
	}
	var selected string
	for _, req := range deref(deref(input.SiteConstraints).NetworkRequirements) {
		if req.NetworkGroup == group && req.Plane == "compute" {
			selected = deref(req.ComputeArchitectureId)
			break
		}
	}
	var display []c.KickoffComputeArchitectureChoice
	seen := map[string]bool{}
	families := map[string]bool{}
	add := func(choice c.KickoffComputeArchitectureChoice) {
		id := deref(choice.ArchitectureId)
		family := architectureTradeoff(choice)
		if id != "" && !seen[id] && (!families[family] || id == selected) && (planning.SelectableArchitecture(choice) || choice.HgxNcpSizing != nil) {
			families[family] = true
			seen[id] = true
			display = append(display, choice)
		}
	}
	for _, d := range result.Designs {
		i := slices.IndexFunc(all, func(v c.KickoffComputeArchitectureChoice) bool { return deref(v.ArchitectureId) == d.ID })
		j := slices.IndexFunc(result.Evidence, func(e skill.Evidence) bool { return e.ID == d.EvidenceID })
		if i < 0 || j < 0 {
			continue
		}
		source, err := uuid.Parse(fmt.Sprint(result.Evidence[j].Locator["source_revision_id"]))
		if err != nil {
			continue
		}
		choice := all[i]
		choice.Recommendation = &c.KickoffArchitectureRecommendation{Reason: d.Reason, ReasonEn: d.ReasonEN, SourceRevisionId: source, EvidenceId: &d.EvidenceID}
		cited := choice.Evidence
		choice.Evidence = nil
		addArchitectureEvidence(&choice.Evidence, result.Evidence[j])
		for _, e := range deref(cited) {
			if !slices.ContainsFunc(deref(choice.Evidence), func(other c.KickoffArchitectureEvidence) bool {
				return other.SourceRevisionId == e.SourceRevisionId && deref(other.Section) == deref(e.Section) && deref(other.Page) == deref(e.Page)
			}) {
				*choice.Evidence = append(*choice.Evidence, e)
			}
		}
		add(choice)
	}
	// Model ranking can vary. Preserve materially different, independently
	// supported implementations present in this BOM.
	for _, choice := range all {
		published := len(deref(choice.Evidence)) > 0
		if layout := choice.ReferenceLayout; layout != nil {
			published = slices.ContainsFunc(deref(choice.Evidence), func(e c.KickoffArchitectureEvidence) bool {
				return e.OriginalChunkId != nil && deref(e.Page) == fmt.Sprint(layout.Page)
			})
		}
		if published && (deref(choice.Feasible) || choice.ReferenceSizing != nil || choice.ReferenceLayout != nil || choice.HgxNcpSizing != nil) {
			add(choice)
		}
	}
	slices.SortStableFunc(display, func(a, b c.KickoffComputeArchitectureChoice) int {
		if deref(a.Feasible) == deref(b.Feasible) {
			return 0
		}
		if deref(a.Feasible) {
			return -1
		}
		return 1
	})
	// NVIS138 v2 p.13 recommends grouped quad-plane; dual-plane and rail
	// isolation remain supported alternatives. AI supplies the project rationale.
	if len(display) > 0 && display[0].HgxNcpSizing != nil {
		i := slices.IndexFunc(display, func(c c.KickoffComputeArchitectureChoice) bool {
			s := c.HgxNcpSizing
			return s != nil && s.Planes == 4 && s.RailsPerLeaf == 2 && deref(c.Feasible)
		})
		if i > 0 {
			preferred := display[i]
			copy(display[1:i+1], display[:i])
			display[0] = preferred
		}
	}
	// Keep the recommended reference and qualification level. Within it, the preferred optics may change the implementation.
	if len(display) > 1 && planning.PreferSeparateOptics(input) && display[0].ReferenceSizing != nil {
		first := display[0]
		i := slices.IndexFunc(display, func(c c.KickoffComputeArchitectureChoice) bool {
			return c.Reference.ReferenceId == first.Reference.ReferenceId && c.PatternId == first.PatternId && deref(c.Feasible) == deref(first.Feasible) &&
				c.ReferenceSizing != nil && deref(c.ReferenceSizing.OpticalTechnology) == "pluggable"
		})
		if i > 0 {
			preferred := display[i]
			copy(display[1:i+1], display[:i])
			display[0] = preferred
		}
	}
	if len(display) > 0 {
		head.ArchitectureMissing = nil
		setRecommendedNetwork(head, &display[0])
	} else {
		setRecommendedNetwork(head, nil)
	}
	if selected != "" {
		for _, d := range all {
			if deref(d.ArchitectureId) == selected {
				add(d)
				break
			}
		}
	}
	head.ComputeArchitectures = &display
	if len(display) == 0 {
		for _, candidate := range all {
			if l := candidate.ReferenceLayout; l != nil && slices.ContainsFunc(deref(candidate.Evidence), func(e c.KickoffArchitectureEvidence) bool {
				return e.OriginalChunkId != nil && deref(e.Page) == fmt.Sprint(l.Page)
			}) {
				head.DocumentedLayout = l
				head.ArchitectureEvidence = candidate.Evidence
				break
			}
		}
	}
	if len(display) == 0 && head.ArchitectureMissing == nil {
		for _, c := range all {
			if findings := deref(c.Findings); len(findings) > 0 {
				head.ArchitectureMissing = &findings[0].Message
				return
			}
		}
		message := "当前设备和知识包没有匹配的网络方案 / No design in the published pack matches the current equipment"
		head.ArchitectureMissing = &message
	}
}

// Model names are not design differences. The distinguishing quantities are
// the failure boundary, optical implementation, tiers, wiring and port budget.
func architectureTradeoff(choice c.KickoffComputeArchitectureChoice) string {
	prefix := fmt.Sprintf("%s/%s/%s/%s", choice.Technology, choice.PatternId, choice.Reference.ReferenceId, deref(choice.AccessWiring))
	if s := choice.HgxNcpSizing; s != nil {
		return fmt.Sprintf("%s/ncp/%d/%d/%d", prefix, s.Tiers, s.Planes, s.NodesPerSu)
	}
	if l := choice.ReferenceLayout; l != nil {
		return fmt.Sprintf("%s/layout/%d/%d", prefix, l.Tiers, l.Planes)
	}
	if s := choice.ReferenceSizing; s != nil {
		return fmt.Sprintf("%s/%d/%d/%d/%d/%d/%d/%d/%d/%s/%t/%t", prefix, s.Planes, s.Rails, deref(s.PlanesPerSwitch), s.AccessLaneGbps, s.LeafCount, s.SpineCount, s.UplinksPerLeaf, s.RacksPerSu, deref(s.OpticalTechnology), s.AccessShuffle, s.UplinkShuffle)
	}
	return prefix
}

func setRecommendedNetwork(head *c.KickoffNetworkLinkPreview, choice *c.KickoffComputeArchitectureChoice) {
	head.RecommendedArchitectureId, head.EffectiveCompute, head.EffectiveComputeRequirement = nil, nil, nil
	if choice == nil {
		return
	}
	head.RecommendedArchitectureId = choice.ArchitectureId
	for _, link := range deref(choice.Preview) {
		if link.Link == "compute_access" {
			head.EffectiveCompute, head.EffectiveComputeRequirement = link.EffectiveCompute, link.EffectiveComputeRequirement
			return
		}
	}
}

// 保留文档顺序；首选能够完整展开的接法，再展示受项目物料或空间限制的可选接法。
func selectDeliveryRecommendation(head *c.KickoffNetworkLinkPreview) {
	if len(deref(head.ComputeArchitectures)) == 0 {
		return
	}
	var conditional *c.KickoffComputeArchitectureChoice
	for i := range deref(head.ComputeArchitectures) {
		choice := &(*head.ComputeArchitectures)[i]
		if choice.Confirmation == nil || choice.Confirmation.Delivery == nil {
			continue
		}
		a := choice.Confirmation.Delivery
		if a.UnmatchedCables == 0 && a.ReferenceLanes == 0 && a.MissingEndpoints == 0 && a.UnplacedDevices == 0 && len(a.Findings) == 0 {
			setRecommendedNetwork(head, choice)
			return
		}
		if conditional == nil {
			conditional = choice
		}
	}
	setRecommendedNetwork(head, conditional)
}
