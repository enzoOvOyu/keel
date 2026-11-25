package redfish

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

const hardwareReadLimit = 64

type HardwareInventory struct {
	Components   []HardwareComponent `json:"components"`
	SourceStates map[string]string   `json:"source_states"`
	ObservedAt   time.Time           `json:"observed_at"`
	Truncated    bool                `json:"truncated,omitempty"`
}

type HardwareComponent struct {
	Kind               string   `json:"kind"`
	Source             string   `json:"source"`
	URI                string   `json:"uri,omitempty"`
	Vendor             string   `json:"vendor,omitempty"`
	Model              string   `json:"model,omitempty"`
	PartNumber         string   `json:"part_number,omitempty"`
	Serial             string   `json:"serial,omitempty"`
	Slot               string   `json:"slot,omitempty"`
	Status             string   `json:"status,omitempty"`
	Health             string   `json:"health,omitempty"`
	FirmwareVersion    string   `json:"firmware_version,omitempty"`
	CapacityBytes      *int64   `json:"capacity_bytes,omitempty"`
	PowerCapacityWatts *float64 `json:"power_capacity_watts,omitempty"`
}

type componentResource struct {
	ID, MemberID, Name, Model, Manufacturer, PartNumber, SerialNumber string
	FirmwareVersion, Revision                                         string
	CapacityBytes, CapacityMiB                                        *int64
	PowerCapacityWatts                                                *float64
	Location                                                          struct{ PartLocation struct{ ServiceLabel string } }
	Status                                                            struct{ State, Health string }
}

func (v componentResource) component(kind, source, uri string) HardwareComponent {
	version := v.FirmwareVersion
	if version == "" && kind == "drive" {
		version = v.Revision
	}
	capacity := v.CapacityBytes
	if kind == "memory" && capacity == nil && v.CapacityMiB != nil && *v.CapacityMiB >= 0 && *v.CapacityMiB < 1<<43 {
		bytes := *v.CapacityMiB << 20
		capacity = &bytes
	}
	if capacity != nil && *capacity < 0 {
		capacity = nil
	}
	watts := v.PowerCapacityWatts
	if watts != nil && *watts < 0 {
		watts = nil
	}
	return HardwareComponent{Kind: kind, Source: source, URI: uri, Vendor: inventoryText(v.Manufacturer), Model: inventoryText(v.Model), PartNumber: inventoryText(v.PartNumber),
		Serial: inventoryText(v.SerialNumber), Slot: inventoryText(v.Location.PartLocation.ServiceLabel), Status: inventoryText(v.Status.State), Health: inventoryText(v.Status.Health),
		FirmwareVersion: inventoryText(version), CapacityBytes: capacity, PowerCapacityWatts: watts}
}

func inventoryText(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 256 {
		return strings.ToValidUTF8(value[:256], "")
	}
	return value
}

type inventoryReader struct {
	client                *Client
	session               session
	systemURI, chassisURI string
	left                  int
	out                   HardwareInventory
	members               map[string]bool
}

var inventoryLimitReached = errors.New("bounded hardware read finished")

func (r *inventoryReader) read(ctx context.Context, uri string, to any) error {
	if r.left == 0 {
		r.out.Truncated = true
		return inventoryLimitReached
	}
	ref, err := r.client.normalize(uri)
	if err != nil || len(ref) > 1024 {
		return problem(0, "REDFISH_LINK_INVALID")
	}
	path := strings.SplitN(ref, "?", 2)[0]
	for prefix, allowed := range map[string]string{
		rootURI + "Systems/": r.systemURI, rootURI + "Chassis/": r.chassisURI,
	} {
		if strings.HasPrefix(path, prefix) && (allowed == "" || (path != allowed && !strings.HasPrefix(path, allowed+"/"))) {
			return problem(0, "REDFISH_LINK_INVALID")
		}
	}
	r.left--
	return r.client.get(ctx, r.session, ref, to)
}

func (r *inventoryReader) coverage(kind, state string) {
	last := r.out.SourceStates[kind]
	if last == "" || last == "not_advertised" {
		r.out.SourceStates[kind] = state
	} else if state != "not_advertised" && state != last {
		r.out.SourceStates[kind] = "partial"
	}
}

func (r *inventoryReader) scan(ctx context.Context, uri string, member func(string) bool) string {
	if uri == "" {
		return "not_advertised"
	}
	seen := map[string]bool{}
	partial := false
	for uri != "" {
		current, err := r.client.normalize(uri)
		if err != nil || seen[current] {
			partial = true
			break
		}
		seen[current] = true
		var page struct {
			Members []link
			Next    string `json:"Members@odata.nextLink"`
		}
		if err := r.read(ctx, current, &page); err != nil {
			if len(seen) == 1 && !errors.Is(err, inventoryLimitReached) {
				return "unavailable"
			}
			partial = true
			break
		}
		for _, item := range page.Members {
			if r.left == 0 {
				r.out.Truncated, partial = true, true
				break
			}
			ref, err := r.client.normalize(item.URI)
			// A collection can repeat references; count truthful resources once.
			if err != nil || !member(ref) {
				partial = true
			}
		}
		if r.left == 0 && page.Next != "" {
			r.out.Truncated, partial = true, true
		}
		if r.left == 0 {
			break
		}
		uri = page.Next
	}
	if partial {
		return "partial"
	}
	return "observed"
}

func (r *inventoryReader) component(ctx context.Context, kind, source, uri string) bool {
	key := kind + ":" + uri
	if r.members[key] {
		return true
	}
	var data componentResource
	if err := r.read(ctx, uri, &data); err != nil {
		return false
	}
	r.members[key] = true
	return r.addComponent(data, kind, source, uri)
}

func (r *inventoryReader) addComponent(data componentResource, kind, source, uri string) bool {
	if strings.EqualFold(data.Status.State, "Absent") {
		return true
	}
	if len(r.out.Components) >= hardwareReadLimit {
		r.out.Truncated = true
		return false
	}
	r.out.Components = append(r.out.Components, data.component(kind, source, uri))
	return true
}

func (r *inventoryReader) collection(ctx context.Context, kind, source, uri string) {
	r.coverage(kind, r.scan(ctx, uri, func(ref string) bool { return r.component(ctx, kind, source, ref) }))
}

func (r *inventoryReader) storage(ctx context.Context, uri string) {
	r.coverage("storage", r.scan(ctx, uri, func(ref string) bool {
		var storage struct {
			Controllers, Volumes link
			Drives               []link
			StorageControllers   []componentResource
		}
		if err := r.read(ctx, ref, &storage); err != nil {
			return false
		}
		if storage.Controllers.URI != "" {
			r.collection(ctx, "storage_controller", "redfish.storage_controller", storage.Controllers.URI)
		} else if storage.StorageControllers != nil {
			state := "observed"
			for _, item := range storage.StorageControllers {
				// Inline entries are evidence scoped to their advertised Storage URI.
				if !r.addComponent(item, "storage_controller", "redfish.storage_controller", ref) {
					state = "partial"
					break
				}
			}
			r.coverage("storage_controller", state)
		}
		if storage.Drives != nil {
			state := "observed"
			for i, item := range storage.Drives {
				drive, err := r.client.normalize(item.URI)
				if err != nil || !r.component(ctx, "drive", "redfish.drive", drive) {
					state = "partial"
				}
				if r.left == 0 && i < len(storage.Drives)-1 {
					r.out.Truncated, state = true, "partial"
					break
				}
			}
			r.coverage("drive", state)
		}
		r.collection(ctx, "storage_volume", "redfish.volume", storage.Volumes.URI)
		return true
	}))
}

func (r *inventoryReader) power(ctx context.Context, chassis []link, verified string) {
	if len(chassis) != 1 || verified == "" {
		return
	}
	uri, err := r.client.normalize(chassis[0].URI)
	if err != nil || uri != verified {
		r.coverage("psu", "unavailable")
		return
	}
	var ch struct{ PowerSubsystem link }
	if err := r.read(ctx, uri, &ch); err != nil {
		r.coverage("psu", "unavailable")
		return
	}
	if ch.PowerSubsystem.URI == "" {
		return
	}
	var subsystem struct{ PowerSupplies link }
	if err := r.read(ctx, ch.PowerSubsystem.URI, &subsystem); err != nil {
		r.coverage("psu", "unavailable")
		return
	}
	r.collection(ctx, "psu", "redfish.power_supply", subsystem.PowerSupplies.URI)
}

// ReadHardware only follows resources advertised by the verified target. A
// shared service's other Systems or Chassis never contribute inventory.
func (c *Client) ReadHardware(ctx context.Context, systemURI string, systemUUID uuid.UUID, serial, chassisURI string) (HardwareInventory, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	_, session, err := c.open(ctx)
	if err != nil {
		return HardwareInventory{}, err
	}
	defer c.close(session)
	verifiedSystem, err := c.normalize(systemURI)
	if err != nil || !strings.HasPrefix(verifiedSystem, rootURI+"Systems/") || strings.Contains(verifiedSystem, "?") {
		return HardwareInventory{}, problem(0, "REDFISH_LINK_INVALID")
	}
	r := inventoryReader{client: c, session: session, left: hardwareReadLimit, members: map[string]bool{},
		systemURI: strings.TrimSuffix(verifiedSystem, "/"), chassisURI: strings.TrimSuffix(chassisURI, "/"),
		out: HardwareInventory{Components: []HardwareComponent{}, SourceStates: map[string]string{}}}
	for _, kind := range []string{"cpu", "memory", "storage", "storage_controller", "drive", "storage_volume", "psu"} {
		r.out.SourceStates[kind] = "not_advertised"
	}
	var system struct {
		UUID, SerialNumber          string
		Processors, Memory, Storage link
		Links                       struct{ Chassis []link }
	}
	if err := r.read(ctx, systemURI, &system); err != nil {
		return HardwareInventory{}, err
	}
	id, parseErr := uuid.Parse(system.UUID)
	if parseErr != nil || systemUUID == uuid.Nil || id != systemUUID || strings.TrimSpace(system.SerialNumber) != serial {
		return HardwareInventory{}, problem(0, "REDFISH_TARGET_CHANGED")
	}
	r.power(ctx, system.Links.Chassis, chassisURI)
	r.storage(ctx, system.Storage.URI)
	if storage := r.out.SourceStates["storage"]; storage == "partial" || storage == "unavailable" {
		for _, kind := range []string{"drive", "storage_controller", "storage_volume"} {
			r.coverage(kind, storage)
		}
	}
	r.collection(ctx, "cpu", "redfish.processor", system.Processors.URI)
	r.collection(ctx, "memory", "redfish.memory", system.Memory.URI)
	r.out.ObservedAt = time.Now().UTC()
	return r.out, nil
}
