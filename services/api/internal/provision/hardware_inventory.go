package provision

import (
	"context"
	"time"

	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

func readOobComponentEvidence(ctx context.Context, client *redfish.Client, binding hardwareBinding, snapshot *hardwareSnapshot) {
	inventory, err := client.ReadHardware(ctx, snapshot.System.URI, binding.SystemUUID, binding.Serial, snapshot.System.ChassisURI)
	if err != nil {
		inventory = redfish.HardwareInventory{ObservedAt: time.Now().UTC(), SourceStates: map[string]string{"system": "unavailable"}}
	}
	snapshot.System.Hardware = &inventory
}

func hardwareInventoryEvidence(inventory *redfish.HardwareInventory) (*[]h.ProvisionInventoryComponent, *h.ProvisionInventoryCoverage) {
	if inventory == nil {
		return nil, nil
	}
	components := make([]h.ProvisionInventoryComponent, 0, len(inventory.Components))
	states := make(map[string]h.ProvisionInventoryCoverageSourceStates, len(inventory.SourceStates))
	coverage := &h.ProvisionInventoryCoverage{Counts: map[string]int{}, ObservedAt: &inventory.ObservedAt, SourceStates: &states}
	if inventory.Truncated {
		coverage.Truncated = &inventory.Truncated
	}
	for kind, state := range inventory.SourceStates {
		states[kind] = h.ProvisionInventoryCoverageSourceStates(state)
	}
	for _, item := range inventory.Components {
		coverage.Counts[item.Kind]++
		components = append(components, h.ProvisionInventoryComponent{ComponentType: item.Kind, Source: item.Source,
			Device: nonempty(item.URI), Vendor: nonempty(item.Vendor), Model: nonempty(item.Model), PartNumber: nonempty(item.PartNumber),
			Serial: nonempty(item.Serial), Slot: nonempty(item.Slot), Status: nonempty(item.Status), Health: nonempty(item.Health),
			FirmwareVersion: nonempty(item.FirmwareVersion), CapacityBytes: item.CapacityBytes, PowerCapacityWatts: item.PowerCapacityWatts})
	}
	return &components, coverage
}
