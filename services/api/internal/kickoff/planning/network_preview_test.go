package planning

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestNetworkPreviewUsesEffectiveLinkRates(t *testing.T) {
	gpu, gpuModel := channelFixture()
	gpu.GroupKey, gpu.Quantity, gpu.ModelRevisionId = "gpu", 32, &gpuModel.ModelRevisionId
	gpu.Purpose = "compute"
	host := cm.CmdbPortTemplate{TemplatePath: "management/bmc/rj45", PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1_000_000_000}}
	*gpuModel.PortTemplates = append(*gpuModel.PortTemplates, host)
	leafModel := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), PortTemplates: ptr([]cm.CmdbPortTemplate{
		{TemplatePath: "front/p1", PortKind: "ethernet", Connector: ptr("OSFP"), SupportedSpeedBps: []int{400_000_000_000}},
	})}
	oobModel := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), PortTemplates: ptr([]cm.CmdbPortTemplate{
		{TemplatePath: "front/p1", PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1_000_000_000}},
	})}
	leaf := c.KickoffInteractiveDeviceGroup{GroupKey: "leaf", Quantity: 2, AssetType: "switch", Role: ptr("leaf"), ModelRevisionId: &leafModel.ModelRevisionId}
	oob := c.KickoffInteractiveDeviceGroup{GroupKey: "oob", Quantity: 2, AssetType: "switch", Purpose: "oob", ModelRevisionId: &oobModel.ModelRevisionId}
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{gpu, leaf, oob}}
	models := map[uuid.UUID]cm.CmdbModelRevision{gpuModel.ModelRevisionId: gpuModel, leafModel.ModelRevisionId: leafModel, oobModel.ModelRevisionId: oobModel}
	get := func(link c.KickoffNetworkLinkPreviewLink) c.KickoffNetworkLinkPreview {
		for _, item := range NetworkLinkPreview(in, "", models) {
			if item.Link == link {
				return item
			}
		}
		t.Fatalf("link %s not found", link)
		return c.KickoffNetworkLinkPreview{}
	}
	if got := get("compute_access"); got.State != "compatible" || !slices.Equal(got.SpeedsBps, []int64{400_000_000_000}) {
		t.Fatalf("a 2x400G profile must show 400G per link: %+v", got)
	}
	if got := get("oob_access"); got.State != "compatible" || !slices.Equal(got.SpeedsBps, []int64{1_000_000_000}) {
		t.Fatalf("BMC rate must come from the OOB endpoint pools: %+v", got)
	}
	in.DeviceGroups[0].PortModes = nil
	if got := get("compute_access"); got.State != "incompatible" || len(got.SpeedsBps) != 0 {
		t.Fatalf("native 800G and 400G have no common rate: %+v", got)
	}
	in.DeviceGroups[1].NetworkGroup = ptr("another")
	if got := get("compute_access"); got.State != "endpoint_missing" {
		t.Fatalf("must not borrow a leaf from another network group: %+v", got)
	}
}

func TestNetworkPreviewUsesGeneratorChoiceAndDoesNotBorrowSwitches(t *testing.T) {
	in, models := accessInput("b300", "ethernet-dual-plane", 64, dgxB300Model)
	preview := NetworkLinkPreview(in, "train", models)[0]
	design := ReferencePlans(in, RecommendComputeProposal(in, models), models)[0]
	_, networks := ApplyReferenceRequirements(design.Input, design.Proposal, models)
	if len(networks) != 1 || preview.EffectiveCompute == nil ||
		preview.EffectiveCompute.ReferenceId != networks[0].ReferenceId ||
		preview.EffectiveCompute.PatternId != networks[0].PatternId {
		t.Fatalf("preview and generated design must choose the same reference: %+v / %+v", preview, networks)
	}
	choices := value(preview.ComputeArchitectures)
	if len(choices) != 1 || choices[0].Reference.ReferenceId != "dgx-b300-spectrum" ||
		choices[0].Technology != "roce" || choices[0].Reference.ScalableUnitSize != 64 {
		t.Fatalf("only the Spectrum-X plan fits the selected Ethernet port templates: %+v", choices)
	}
	in.DeviceGroups[1].NetworkGroup = ptr("another")
	if after := NetworkLinkPreview(in, "train", models)[0]; len(value(after.ComputeArchitectures)) != 0 {
		t.Fatalf("must not offer a reference based on another group's switch: %+v", after)
	}
}

func TestNetworkPreviewOffersB300XDRWithQualifiedSwitch(t *testing.T) {
	in, models := accessInput("b300", "ib-rail-leaf-spine", 72, dgxB300Model)
	switchRevision := value(in.DeviceGroups[1].ModelRevisionId)
	switchModel := models[switchRevision]
	switchModel.Specification.Extensions = ptr(map[string]interface{}{"manufacturer_part_number": "920-9B36F-00RX-8S0"})
	models[switchRevision] = switchModel

	preview := NetworkLinkPreview(in, "train", models)[0]
	choices := value(preview.ComputeArchitectures)
	if len(choices) != 1 || choices[0].Reference.ReferenceId != "dgx-b300-xdr" ||
		choices[0].Technology != "infiniband" || choices[0].Reference.ScalableUnitSize != 72 {
		t.Fatalf("the exact XDR switch and native 800G host ports must expose the XDR option: %+v", choices)
	}
}

func TestNetworkPreviewUsesRackLocalOOBPorts(t *testing.T) {
	rack, tray, tor := uuid.New(), uuid.New(), uuid.New()
	models := map[uuid.UUID]cm.CmdbModelRevision{
		rack: {AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{
			{AssetType: "compute_tray", Quantity: 18, ModelRevisionId: &tray},
			{AssetType: "switch", Quantity: 2, ModelRevisionId: &tor, ExternalNetworkPurposes: ptr([]cm.CmdbAssemblyTemplateExternalNetworkPurposes{"oob"})},
		})},
		tray: {PortTemplates: ptr([]cm.CmdbPortTemplate{
			{Name: "BMC", TemplatePath: "oob/host-bmc", PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1_000_000_000}},
		})},
		tor: {PortTemplates: ptr([]cm.CmdbPortTemplate{
			{Name: "p1", TemplatePath: "front/p1", PortKind: "ethernet", Connector: ptr("RJ45"), SupportedSpeedBps: []int{1_000_000_000}},
		})},
	}
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{{AssetType: "rack_scale_system", ModelRevisionId: &rack, Quantity: 14}}}
	links := NetworkLinkPreview(in, "", models)
	if !slices.ContainsFunc(links, func(link c.KickoffNetworkLinkPreview) bool {
		return link.Link == "oob_access" && link.State == "compatible" && slices.Equal(link.SpeedsBps, []int64{1_000_000_000})
	}) {
		t.Fatalf("published rack-local BMC and switch ports must be usable without an external OOB access switch: %+v", links)
	}
}
