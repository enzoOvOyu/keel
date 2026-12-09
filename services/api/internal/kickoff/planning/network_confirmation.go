package planning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// The identity of the published architecture deliberately excludes rack positions and tray
// lengths. Those are inputs to placement and procurement when the confirmed program runs.
func NetworkDesignDigest(choice c.KickoffComputeArchitectureChoice, fabric *c.KickoffProjectFabric) string {
	if fabric != nil {
		clean := *fabric
		clean.Demands = slices.Clone(fabric.Demands)
		for i := range clean.Demands {
			clean.Demands[i].EvidenceId = nil
		}
		clean.Gaps = nil
		fabric = &clean
	}
	payload := struct {
		Architecture string
		NodeFabric   *c.KickoffHgxNcpSizing `json:",omitempty"`
		Sizing       *c.KickoffComputeReferenceSizing
		Layout       *c.KickoffComputeReferenceLayout
		Groups       []string
		Fabric       *c.KickoffProjectFabric
	}{NodeFabric: choice.HgxNcpSizing, Architecture: value(choice.ArchitectureId), Sizing: choice.ReferenceSizing, Layout: choice.ReferenceLayout, Fabric: fabric}
	for _, g := range value(choice.DeviceGroups) {
		entry, _ := json.Marshal([]any{g.GroupKey, g.AssetType, g.Purpose, g.Role, g.Quantity, g.ModelRevisionId})
		if choice.HgxNcpSizing != nil {
			entry, _ = json.Marshal(g)
		}
		payload.Groups = append(payload.Groups, string(entry))
	}
	slices.Sort(payload.Groups)
	raw, _ := json.Marshal(payload)
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func ConfirmedNetworkChoice(input c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, evaluated []c.KickoffPlanningReferenceChoices) (c.KickoffComputeArchitectureChoice, bool) {
	req := networkRequirements(input.SiteConstraints)[networkRequirementKey{group, "compute"}]
	var choices []c.KickoffComputeArchitectureChoice
	for _, g := range evaluated {
		if g.NetworkGroup == group {
			choices = g.Choices
			break
		}
	}
	if choices == nil {
		choices = architectureOptions(input, group, models, false)
	}
	for _, v := range choices {
		if value(v.ArchitectureId) == value(req.ComputeArchitectureId) && SelectableArchitecture(v) {
			return v, true
		}
	}
	return c.KickoffComputeArchitectureChoice{}, false
}

// The generation request receives this proposal only after every compute group's
// selected revision and reconstructed design have been verified against its pack.
func ConfirmedProposal(in c.KickoffInteractiveInput, verified map[string]bool) (c.KickoffEngineeringProposal, bool) {
	p := c.KickoffEngineeringProposal{Assumptions: []string{}, Warnings: []string{}, NetworkPlanes: []string{}, KnowledgeEvidenceRefs: []uuid.UUID{},
		Rationale: "按本期已确认的网络架构、设备型号修订和文档端口预算展开工程规划。"}
	if len(verified) == 0 {
		return p, false
	}
	for _, g := range in.DeviceGroups {
		if g.Quantity > 0 && usesGPUFabric(g.AssetType, hostPlanningRole(g)) && !verified[value(g.NetworkGroup)] {
			return p, false
		}
	}
	var refs []string
	for _, r := range value(value(in.SiteConstraints).NetworkRequirements) {
		if r.Plane != "compute" || !verified[r.NetworkGroup] {
			continue
		}
		ref := value(r.ComputeReference)
		if p.ReferenceId == "" {
			p.ReferenceId = ref
		} else if ref != p.ReferenceId && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
		if pattern := string(value(r.ComputePattern)); pattern != "" && !slices.Contains(p.PatternIds, pattern) {
			p.PatternIds = append(p.PatternIds, pattern)
		}
		if f := r.ConfirmedDesign.ProjectFabric; f != nil {
			for _, d := range f.Demands {
				if d.EvidenceId != nil && !slices.Contains(p.KnowledgeEvidenceRefs, *d.EvidenceId) {
					p.KnowledgeEvidenceRefs = append(p.KnowledgeEvidenceRefs, *d.EvidenceId)
				}
			}
		}
	}
	if len(refs) > 0 {
		p.ReferenceIds = &refs
	}
	return p, p.ReferenceId != ""
}
