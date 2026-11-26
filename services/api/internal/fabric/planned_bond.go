package fabric

import (
	"slices"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	f "keel/services/api/internal/fabricclient"
)

// Peer ports are configuration targets for review. A host's Bond intent does
// not by itself authorize LACP, a switch Bond name or a cross-chassis scheme.
func planningBonds(links []cmdb.FabricPlanningLink) []f.FabricPlannedBond {
	groups := map[uuid.UUID]*f.FabricPlannedBond{}
	for _, link := range links {
		if link.BondID == uuid.Nil || link.BondMemberCount < 2 {
			continue
		}
		local, peer := link.A, link.B
		if link.BondOwnerID == peer.AssetID {
			local, peer = peer, local
		}
		if local.AssetID != link.BondOwnerID {
			continue
		}
		group := groups[link.BondID]
		if group == nil {
			group = &f.FabricPlannedBond{BondId: link.BondID, OwnerAssetId: local.AssetID, OwnerName: textPointer(local.DisplayName),
				NetworkGroup: textPointer(link.PlanningNetworkGroup), ExpectedMemberCount: link.BondMemberCount}
			groups[link.BondID] = group
		}
		group.Members = append(group.Members, f.FabricPlannedBondMember{ConnectionId: link.ID, LocalPortId: local.PortID,
			LocalPortName: textPointer(local.PortName), PeerAssetId: peer.AssetID, PeerName: textPointer(peer.DisplayName),
			PeerPortId: peer.PortID, PeerPortName: textPointer(peer.PortName)})
	}
	result := make([]f.FabricPlannedBond, 0, len(groups))
	for _, group := range groups {
		slices.SortFunc(group.Members, func(a, b f.FabricPlannedBondMember) int {
			return strings.Compare(a.LocalPortId.String(), b.LocalPortId.String())
		})
		result = append(result, *group)
	}
	slices.SortFunc(result, func(a, b f.FabricPlannedBond) int {
		if c := strings.Compare(a.OwnerAssetId.String(), b.OwnerAssetId.String()); c != 0 {
			return c
		}
		return strings.Compare(a.BondId.String(), b.BondId.String())
	})
	return result
}
