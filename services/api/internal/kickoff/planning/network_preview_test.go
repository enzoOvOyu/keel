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
