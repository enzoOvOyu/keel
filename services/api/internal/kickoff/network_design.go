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
		if id != "" && !seen[id] && (!families[family] || id == selected) && planning.SelectableArchitecture(choice) {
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
	// supported implementations and scope-only layouts present in this BOM.
	for _, choice := range all {
		published := len(deref(choice.Evidence)) > 0
		if layout := choice.ReferenceLayout; layout != nil {
			published = slices.ContainsFunc(deref(choice.Evidence), func(e c.KickoffArchitectureEvidence) bool {
				return e.OriginalChunkId != nil && deref(e.Page) == fmt.Sprint(layout.Page)
			})
		}
		if !result.Reviewed || (published && (deref(choice.Feasible) || choice.ReferenceSizing != nil || choice.ReferenceLayout != nil)) {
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
	head.RecommendedArchitectureId = nil
	head.EffectiveCompute = nil
	head.EffectiveComputeRequirement = nil
	if len(display) > 0 {
		head.RecommendedArchitectureId = display[0].ArchitectureId
		for _, l := range deref(display[0].Preview) {
			if l.Link == "compute_access" {
				head.EffectiveCompute = l.EffectiveCompute
				head.EffectiveComputeRequirement = l.EffectiveComputeRequirement
				break
			}
		}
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
	if l := choice.ReferenceLayout; l != nil {
		return fmt.Sprintf("%s/layout/%d/%d", prefix, l.Tiers, l.Planes)
	}
	if s := choice.ReferenceSizing; s != nil {
		return fmt.Sprintf("%s/%d/%d/%d/%d/%d/%d/%d/%d/%s/%t/%t", prefix, s.Planes, s.Rails, deref(s.PlanesPerSwitch), s.AccessLaneGbps, s.LeafCount, s.SpineCount, s.UplinksPerLeaf, s.RacksPerSu, deref(s.OpticalTechnology), s.AccessShuffle, s.UplinkShuffle)
	}
	return prefix
}
