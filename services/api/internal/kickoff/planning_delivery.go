package kickoff

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/planning"
	c "keel/services/api/internal/kickoffclient"
)

type preparedDesign struct {
	input    c.KickoffInteractiveInput
	proposal c.KickoffEngineeringProposal
	networks []c.KickoffEffectiveComputeNetwork
	issues   []c.KickoffPlanningIssue
	spares   []c.KickoffPlanningRecord
}

func prepareDesign(d planning.ReferencePlan, demand c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, fabrics map[string]*planning.ConfirmedFabric, referenceChoices []c.KickoffPlanningReferenceChoices, constraintIssues []c.KickoffPlanningIssue) preparedDesign {
	design, networks := planning.ApplyReferenceRequirements(d.Input, d.Proposal, models)
	design, modes := planning.ApplyProposalModes(design, d.Proposal, models)
	design = planning.ApplyWiringLayout(design, d.Proposal, models)
	sized, issues := planning.SizeSwitches(design, d.Proposal, models)
	sized, stockIssues := planning.SizeConfirmedFabrics(sized, fabrics)
	issues = append(issues, stockIssues...)
	for _, group := range referenceChoices {
		for _, choice := range group.Choices {
			if choice.HgxNcpSizing != nil && choice.Confirmation != nil {
				issues = append(issues, planning.NodeFabricSpares(design, group.NetworkGroup, choice)...)
				sized = planning.ApplyNodeFabricGroups(sized, group.NetworkGroup, choice)
			}
		}
	}
	sized = planning.ApplyRubinDesignModes(sized, models, d)
	for _, group := range referenceChoices {
		var chosen *c.KickoffComputeArchitectureChoice
		for _, req := range deref(deref(design.SiteConstraints).NetworkRequirements) {
			if req.NetworkGroup != group.NetworkGroup || req.Plane != "compute" {
				continue
			}
			for j := range group.Choices {
				if deref(req.ComputeArchitectureId) == deref(group.Choices[j].ArchitectureId) {
					chosen = &group.Choices[j]
					break
				}
			}
		}
		if chosen == nil {
			continue
		}
		issues = append(issues, deref(chosen.Findings)...)
		if _, exists := d.Rubin[group.NetworkGroup]; exists {
			version, requiresSpine := 2, true
			networks = append(networks, c.KickoffEffectiveComputeNetwork{NetworkGroup: group.NetworkGroup,
				ReferenceId: chosen.Reference.ReferenceId, PatternId: "roce-rail-leaf-spine",
				Technology: "roce", RoceVersion: &version, SpineRequired: &requiresSpine})
		}
	}
	issues = append(issues, d.Spares...)
	return preparedDesign{sized, d.Proposal, networks, append(append(modes, issues...), constraintIssues...), planning.PlannedSpareRecords(demand, issues)}
}

// 预测和正式生成共用定容、交换机工作模式、落位、配线路由与 SKU 求解。
func (s *Service) assessCandidate(ctx context.Context, input c.KickoffInteractiveInput, group string, candidate c.KickoffComputeArchitectureChoice, models map[uuid.UUID]cm.CmdbModelRevision, cables []cm.CmdbModelRevision, kinds planning.ModelKinds) (*c.KickoffDeliveryAssessment, error) {
	site := deref(input.SiteConstraints)
	reqs := slices.Clone(deref(site.NetworkRequirements))
	i := slices.IndexFunc(reqs, func(r c.KickoffSiteNetworkRequirement) bool { return r.NetworkGroup == group && r.Plane == "compute" })
	if i < 0 {
		i = len(reqs)
		reqs = append(reqs, c.KickoffSiteNetworkRequirement{NetworkGroup: group, Plane: "compute"})
	}
	r := &reqs[i]
	r.ComputeArchitectureId = candidate.ArchitectureId
	r.ComputeReference = &candidate.Reference.ReferenceId
	pattern := c.KickoffSiteNetworkRequirementComputePattern(candidate.PatternId)
	tech := c.KickoffSiteNetworkRequirementComputeTechnology(candidate.Technology)
	r.ComputePattern = &pattern
	r.ComputeTechnology = &tech
	r.AccessWiring = (*c.KickoffSiteNetworkRequirementAccessWiring)(candidate.AccessWiring)
	r.ConfirmedDesign = candidate.Confirmation
	site.NetworkRequirements = &reqs
	input.SiteConstraints = &site
	pinned := map[string]bool{}
	fabrics := map[string]*planning.ConfirmedFabric{}
	nodes := map[string]c.KickoffHgxNcpSizing{}
	var options []c.KickoffPlanningReferenceChoices
	for _, req := range reqs {
		if req.Plane != "compute" || req.ConfirmedDesign == nil {
			continue
		}
		ch := candidate
		if req.NetworkGroup != group {
			var ok bool
			ch, ok = planning.ConfirmedNetworkChoice(input, req.NetworkGroup, models, nil)
			if !ok {
				return nil, fmt.Errorf("网络组 %s 的已选方案不适用于当前输入", req.NetworkGroup)
			}
			ch.Confirmation = req.ConfirmedDesign
		}
		pinned[req.NetworkGroup] = true
		options = append(options, c.KickoffPlanningReferenceChoices{NetworkGroup: req.NetworkGroup, Choices: []c.KickoffComputeArchitectureChoice{ch}})
		if ch.HgxNcpSizing != nil {
			nodes[req.NetworkGroup] = *ch.HgxNcpSizing
		}
		if f := req.ConfirmedDesign.ProjectFabric; f != nil {
			var url string
			if err := s.IAM.Pool.QueryRow(ctx, "SELECT canonical_url FROM platform.knowledge_source WHERE source_revision_id=$1", f.SourceRevisionId).Scan(&url); err != nil {
				return nil, err
			}
			compiled, err := planning.CompileConfirmedFabric(input, req.NetworkGroup, url, f, models)
			if err != nil {
				return nil, err
			}
			fabrics[req.NetworkGroup] = compiled
		}
	}
	proposal, ok := planning.ConfirmedProposal(input, pinned)
	if !ok {
		proposal = planning.RecommendComputeProposal(input, models)
	}
	proposal = planning.ApplyNetworkIntent(planning.WithoutDraftAccessGrouping(input), proposal)
	input, issues := planning.ApplyPlacementConstraints(input, proposal)
	designs := planning.RubinDesigns(planning.ReferencePlans(input, proposal, models), options)
	if len(designs) != 1 {
		return nil, fmt.Errorf("本期仍有 %d 套布线展开结果，需确定其余网络组选型", len(designs))
	}
	d := designs[0]
	plan := prepareDesign(d, input, models, fabrics, options, issues)
	out, err := planning.ComputeConfirmed(plan.input, plan.proposal, models, cables, kinds, func(string) error { return ctx.Err() }, d.Rubin, fabrics, nodes)
	if err != nil {
		return nil, err
	}
	sol := out.Solutions[0]
	records := out.Records[sol.SolutionKey]
	materials := map[uuid.UUID]cm.CmdbModelRevision{}
	for _, d := range deref(input.MaterialDemands) {
		materials[d.ModelRevisionId] = models[d.ModelRevisionId]
	}
	_, short := materialSpares(deref(input.MaterialDemands), materials, records)
	sol.Issues = append(sol.Issues, plan.issues...)
	sol.Issues = append(sol.Issues, short...)
	a := deliveryAssessment(plan.input, sol, records, cables)
	if h := candidate.HgxNcpSizing; h != nil {
		n := h.Nodes * 8 * h.Planes
		a.ExpectedHostLanes = &n
	} else if p := candidate.ReferenceSizing; p != nil {
		a.ExpectedHostLanes = p.PlannedAccessLanes
	}
	return &a, nil
}

func deliveryAssessment(input c.KickoffInteractiveInput, sol c.KickoffPlanningSolution, records []c.KickoffPlanningRecord, cables []cm.CmdbModelRevision) c.KickoffDeliveryAssessment {
	site := deref(input.SiteConstraints)
	reqs := slices.Clone(deref(site.NetworkRequirements))
	for i := range reqs {
		reqs[i].ConfirmedDesign = nil
	}
	site.NetworkRequirements = &reqs
	input.SiteConstraints = &site
	input.DisplayName = ""
	input.ResourceSourceIds = nil
	ids := make([]string, 0, len(cables))
	for _, m := range cables {
		ids = append(ids, m.ModelRevisionId.String())
	}
	slices.Sort(ids)
	a := c.KickoffDeliveryAssessment{AlgorithmVersion: planning.Version, InputDigest: fmt.Sprintf("%x", sha256.Sum256(marsh([]any{input, ids}))), PhysicalSegments: sol.ConnectionCount, ReferenceLanes: deref(sol.ReferenceConnectionCount), MissingEndpoints: deref(sol.UnconnectedEndpoints), UnmatchedCables: deref(sol.UnselectedCables), UnplacedDevices: sol.UnplacedCount, CableUnits: sol.CableCount, Findings: []c.KickoffPlanningIssue{}}
	for _, i := range sol.Issues {
		if i.Severity != "info" {
			a.Findings = append(a.Findings, i)
		}
	}
	var rows []string
	for _, r := range records {
		switch r.Kind {
		case "device", "placement", "connection", "bom", "interface", "assembly", "port", "resource":
			if r.Status == "planned_spare" {
				continue
			}
			var eng *map[string]string
			if r.Item != nil {
				eng = r.Item.Attributes.Engineering
			}
			row := []any{r.Kind, r.Label, r.Status, r.GroupKey, r.DeviceRole, r.ModelRevisionId, r.RackKey, r.UStart, r.UHeight, r.ParentLabel, r.EndpointA, r.EndpointB, r.Plane, r.ReferenceCircuit, r.TargetSpeedBps, r.LengthM, r.Quantity, r.AssemblyTemplatePath, r.PlanningPowerW, r.ConnectorA, r.ConnectorB, r.MountingFace, r.Technology, eng}
			rows = append(rows, fmt.Sprintf("%x", sha256.Sum256(marsh(row))))
		}
	}
	slices.Sort(rows)
	a.OutputDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(rows, ""))))
	return a
}
