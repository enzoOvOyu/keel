package planning

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestArchitectureRejectsIncompatibleOpticForActivePortProfile(t *testing.T) {
	in, models := accessInput("b300", "ethernet-dual-plane", 32, dgxB300Model)
	for _, model := range models {
		for i := range *model.PortTemplates {
			(*model.PortTemplates)[i].Connector = ptr("OSFP")
		}
	}
	design := ReferencePlans(in, RecommendComputeProposal(in, models), models)[0]
	sized, findings := architectureSizing(in, "train", models, design)
	if len(findings) != 0 {
		t.Fatal(findings)
	}
	devices, _ := planningDevices(sized, models, Policy(sized))
	links, _ := networkWithSite(devices, design.Proposal, sized.SiteConstraints)
	var key string
	for _, link := range links {
		if link.plane != "compute" {
			continue
		}
		link = cableLinkProfile(link)
		i := slices.IndexFunc(devices, func(d device) bool { return d.key == link.a })
		key = makeCableIndex(nil, nil).profile(devices[i], link.ap, link).key()
		break
	}
	if key == "" {
		t.Fatal("expected an active compute port profile")
	}
	id := uuid.New()
	models[id] = cm.CmdbModelRevision{ModelRevisionId: id}
	sized.OpticChoices = ptr(map[string]uuid.UUID{key: id, "unrelated/profile": uuid.New()})
	findings = architectureOpticFindings(sized, design.Proposal, "train", models)
	if len(findings) != 1 || findings[0].Code != "ARCHITECTURE_OPTIC_MISMATCH" ||
		findings[0].Detail == nil || value(findings[0].Detail.ModelRevisionId) != id {
		t.Fatalf("want one finding for the active optic choice, got %+v", findings)
	}
	options := architectureOptions(in, "train", models, false)
	for _, option := range options {
		if !value(option.Feasible) {
			continue
		}
		req := &(*in.SiteConstraints.NetworkRequirements)[0]
		req.ComputeArchitectureId = option.ArchitectureId
		req.ComputeReference = &option.Reference.ReferenceId
		req.AccessWiring = ptr(c.KickoffSiteNetworkRequirementAccessWiring(value(option.AccessWiring)))
		in.OpticChoices = sized.OpticChoices
		if err := ValidateArchitectureSelections(in, models); err != nil && strings.Contains(err.Error(), "selected optic") {
			return
		}
	}
	t.Fatal("generation must report why a previously available architecture became incompatible")
}

func TestArchitectureRecommendsFromHostBOMWithNoSwitches(t *testing.T) {
	in, models := accessInput("b300", "ethernet-dual-plane", 64, dgxB300Model)
	in.DeviceGroups = in.DeviceGroups[:1]
	preview := ArchitecturePreview(in, "train", models)[0]
	if preview.RecommendedArchitectureId == nil ||
		!slices.ContainsFunc(value(preview.ComputeArchitectures), func(option c.KickoffComputeArchitectureChoice) bool {
			return option.Reference.ReferenceId == "dgx-b300-spectrum" && !value(option.Feasible) &&
				slices.ContainsFunc(value(option.Findings), func(f c.KickoffPlanningIssue) bool {
					return f.Code == "COMPUTE_SWITCH_MODEL_REQUIRED" || f.Code == "COMPUTE_LEAF_REQUIRED"
				})
		}) {
		t.Fatalf("host-only BOM needs a conditional reference and the actual inventory gap: %+v", preview)
	}
}

func TestArchitectureSelectedWiringSurvivesGenerationAndInventoryChanges(t *testing.T) {
	in, models := accessInput("b300", "ethernet-dual-plane", 64, dgxB300Model)
	choices := architectureOptions(in, "train", models, true)
	index := slices.IndexFunc(choices, func(option c.KickoffComputeArchitectureChoice) bool {
		return value(option.AccessWiring) == "paired_rails"
	})
	if len(choices) < 2 || index < 0 || !value(choices[index].Feasible) {
		for _, c := range choices {
			t.Logf("%s %v %+v", value(c.AccessWiring), value(c.Feasible), value(c.Findings))
		}
		t.Fatal("both Spectrum-X wiring choices must be offered when BOM inventory supports them")
	}
	choice := choices[index]
	if value(choice.Preview)[0].EffectiveComputeRequirement.AccessWiring == nil {
		t.Fatal("the alternate preview lost its exact access wiring")
	}
	req := &(*in.SiteConstraints.NetworkRequirements)[0]
	req.ComputeArchitectureId = choice.ArchitectureId
	req.ComputeReference = &choice.Reference.ReferenceId
	req.AccessWiring = ptr(pairedRails)
	if err := ValidateArchitectureSelections(in, models); err != nil {
		t.Fatal(err)
	}
	plans := ReferencePlans(in, RecommendComputeProposal(in, models), models)
	if len(plans) != 1 || value(networkRequirements(plans[0].Input.SiteConstraints)[networkRequirementKey{"train", "compute"}].AccessWiring) != pairedRails {
		t.Fatalf("generation must preserve the selected non-default wiring: %+v", plans)
	}
	in.DeviceGroups = in.DeviceGroups[:1]
	if err := ValidateArchitectureSelections(in, models); err == nil {
		t.Fatal("the old confirmation must be rejected if its switch inventory is removed")
	}
}

func TestArchitectureRubinReferencesStayConditional(t *testing.T) {
	in, models := accessInput("b300", "ethernet-dual-plane", 14, uuid.MustParse("8992dfd6-bcfa-436b-92df-4a45335ace43"))
	in.DeviceGroups[0].AssetType = "rack_scale_system"
	in.DeviceGroups[0].Platform = nil
	options := architectureOptions(in, "train", models, false)
	if len(options) != 4 || options[0].ReferenceSizing == nil || options[0].Reference.ScalableUnitSize != 14 ||
		options[3].Reference.ScalableUnitSize != 3 ||
		slices.ContainsFunc(options, func(o c.KickoffComputeArchitectureChoice) bool { return value(o.Feasible) }) {
		t.Fatalf("NCP switch sizing and Enterprise SU must remain distinct, and require qualified paths: %+v", options)
	}
	compiled, review := ResolveRubinReferenceChoices(in, models)
	if len(review) != 1 || len(review[0].Choices) != 3 || value(review[0].Choices[0].ReferenceSizing.PlannedAccessLanes) != 8064 ||
		len(value(review[0].Choices[0].ReferenceSizing.TrayLanes)) != 32 {
		t.Fatalf("generation must retain all calculated NCP choices against one input: %+v", review)
	}
	if networkRequirements(compiled.SiteConstraints)[networkRequirementKey{"train", "compute"}].ComputeArchitectureId != nil {
		t.Fatal("reference counts must not pin an unqualified physical fit")
	}
	in.NetworkTechnology = "infiniband"
	(*in.SiteConstraints.NetworkRequirements)[0].ComputeTechnology = nil
	(*in.SiteConstraints.NetworkRequirements)[0].ComputePattern = nil
	options = architectureOptions(in, "train", models, false)
	if len(options) != 1 || options[0].Technology != "infiniband" || value(options[0].Feasible) {
		t.Fatalf("explicit InfiniBand must expose only the matching evidence gap: %+v", options)
	}
	if _, review := ResolveRubinReferenceChoices(in, models); len(review) != 0 {
		t.Fatal("the Spectrum-X solver must not override explicit InfiniBand intent")
	}
	proposal := c.KickoffEngineeringProposal{ReferenceId: "dgx-b300-xdr", PatternIds: []string{"ib-rail-leaf-spine"}}
	if recipe := matchComputeRecipes(proposal, in.DeviceGroups, models, in.SiteConstraints)["train"]; !recipe.missingWiring {
		t.Fatalf("a neighboring executable reference cannot generate speculative wires for Rubin: %+v", recipe)
	}
}

func TestArchitecturePreviewUsesOnlyKnowledgeSupportedReferences(t *testing.T) {
	in, models := accessInput("b300", "ethernet-dual-plane", 64, dgxB300Model)
	targets := ArchitectureReferenceTargets(in, "train", models)
	if !slices.ContainsFunc(targets, func(target c.KickoffEffectiveComputeNetwork) bool {
		return target.ReferenceId == "dgx-b300-spectrum" && target.Technology == "roce"
	}) {
		t.Fatalf("BOM must be able to request the applicable source: %+v", targets)
	}
	for _, references := range [][]string{nil, {"dgx-b200-quantum"}} {
		preview := ArchitecturePreview(in, "train", models, references)[0]
		if preview.ComputeArchitectures != nil || preview.RecommendedArchitectureId != nil || preview.EffectiveCompute != nil || preview.EffectiveComputeRequirement != nil {
			t.Fatal("an unsupported reference was turned into a selectable architecture")
		}
	}
	preview := ArchitecturePreview(in, "train", models, []string{"dgx-b300-spectrum"})[0]
	if options := value(preview.ComputeArchitectures); len(options) < 2 || slices.ContainsFunc(options, func(o c.KickoffComputeArchitectureChoice) bool {
		return o.Reference.ReferenceId != "dgx-b300-spectrum"
	}) {
		t.Fatalf("the selected reference must keep its applicable wiring options: %+v", options)
	}
	in.DeviceGroups = in.DeviceGroups[:1]
	conditional := ArchitecturePreview(in, "train", models, []string{"dgx-b300-spectrum"})[0]
	if len(value(conditional.ComputeArchitectures)) == 0 || conditional.RecommendedArchitectureId != nil {
		t.Fatalf("an inventory gap should show a diagnostic reference without recommending it: %+v", conditional)
	}
}
