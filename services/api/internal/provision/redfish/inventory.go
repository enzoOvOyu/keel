package redfish

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type Inventory struct {
	RedfishVersion          string            `json:"redfish_version,omitempty"`
	ServiceUUID             string            `json:"service_uuid,omitempty"`
	Systems                 []System          `json:"systems"`
	Managers                []Manager         `json:"managers"`
	Chassis                 []Chassis         `json:"chassis"`
	SessionSupported        bool              `json:"session_supported"`
	AccountIDs              []string          `json:"account_ids"`
	CurrentAccountID        string            `json:"current_account_id,omitempty"`
	Firmware                []Firmware        `json:"firmware"`
	FirmwareUpdateSupported bool              `json:"firmware_update_supported"`
	TaskSupported           bool              `json:"task_supported"`
	Issues                  map[string]string `json:"issues,omitempty"`
	multipartURI            string
	accountURIs             map[string]string
}

type System struct {
	URI              string             `json:"uri"`
	ID               string             `json:"id"`
	UUID             string             `json:"uuid,omitempty"`
	Serial           string             `json:"serial,omitempty"`
	Model            string             `json:"model,omitempty"`
	Manufacturer     string             `json:"manufacturer,omitempty"`
	HardwareRevision string             `json:"hardware_revision,omitempty"`
	BIOSVersion      string             `json:"bios_version,omitempty"`
	Health           string             `json:"health,omitempty"`
	LastResetTime    string             `json:"last_reset_time,omitempty"`
	PowerState       string             `json:"power_state,omitempty"`
	Hardware         *HardwareInventory `json:"hardware,omitempty"`
	BootTarget       string             `json:"boot_target,omitempty"`
	BootEnabled      string             `json:"boot_enabled,omitempty"`
	ManagerURI       string             `json:"manager_uri,omitempty"`
	ChassisURI       string             `json:"chassis_uri,omitempty"`
	ResetModes       []string           `json:"reset_modes,omitempty"`
	BootTargets      []string           `json:"boot_targets,omitempty"`
	BootModes        []string           `json:"boot_modes,omitempty"`
	BIOS             *BIOS              `json:"bios,omitempty"`
	resetURI         string
}

type BIOS struct {
	URI          string                   `json:"uri"`
	SettingsETag string                   `json:"settings_etag,omitempty"`
	SettingsURI  string                   `json:"settings_uri,omitempty"`
	Registry     string                   `json:"registry,omitempty"`
	Current      map[string]any           `json:"current"`
	Pending      map[string]any           `json:"pending"`
	Attributes   map[string]BIOSAttribute `json:"attributes,omitempty"`
	Dependencies []json.RawMessage        `json:"dependencies,omitempty"`
}

type BIOSAttribute struct {
	Type          string   `json:"type"`
	ReadOnly      bool     `json:"read_only"`
	WriteOnly     bool     `json:"write_only"`
	Allowed       []string `json:"allowed,omitempty"`
	ResetRequired bool     `json:"reset_required"`
	LowerBound    *float64 `json:"lower_bound,omitempty"`
	UpperBound    *float64 `json:"upper_bound,omitempty"`
	MinLength     *int     `json:"min_length,omitempty"`
	MaxLength     *int     `json:"max_length,omitempty"`
}

type Manager struct {
	URI             string `json:"uri"`
	ID              string `json:"id"`
	UUID            string `json:"uuid,omitempty"`
	FirmwareVersion string `json:"firmware_version,omitempty"`
	Model           string `json:"model,omitempty"`
	Manufacturer    string `json:"manufacturer,omitempty"`
}

type Chassis struct {
	URI    string `json:"uri"`
	ID     string `json:"id"`
	Serial string `json:"serial,omitempty"`
	Model  string `json:"model,omitempty"`
}

type Firmware struct {
	URI         string   `json:"uri"`
	ID          string   `json:"id"`
	Name        string   `json:"name,omitempty"`
	Version     string   `json:"version,omitempty"`
	SoftwareID  string   `json:"software_id,omitempty"`
	Health      string   `json:"health,omitempty"`
	Updateable  bool     `json:"updateable"`
	RelatedURIs []string `json:"related_uris,omitempty"`
}

type link struct {
	URI string `json:"@odata.id"`
}

func (c *Client) members(ctx context.Context, s session, collection string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for collection != "" {
		current, err := c.normalize(collection)
		if err != nil {
			return nil, err
		}
		if seen[current] || len(seen) == 32 {
			return nil, problem(0, "REDFISH_RESPONSE")
		}
		seen[current] = true
		var page struct {
			Members []link
			Next    string `json:"Members@odata.nextLink"`
		}
		if err := c.get(ctx, s, current, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Members {
			itemURI, err := c.normalize(item.URI)
			if err != nil {
				return nil, err
			}
			out = append(out, itemURI)
		}
		if len(out) > 1024 {
			return nil, problem(0, "REDFISH_RESPONSE")
		}
		collection = page.Next
	}
	return out, nil
}

func (c *Client) optionalURI(uri string) (string, error) {
	if uri == "" {
		return "", nil
	}
	return c.normalize(uri)
}

func (c *Client) Discover(ctx context.Context) (Inventory, error) {
	root, s, err := c.open(ctx)
	if err != nil {
		return Inventory{}, err
	}
	defer c.close(s)
	return c.discover(ctx, root, s)
}

func (c *Client) discover(ctx context.Context, root serviceRoot, s session) (Inventory, error) {
	out := Inventory{
		RedfishVersion: root.RedfishVersion, ServiceUUID: root.UUID, SessionSupported: s.token != "", TaskSupported: root.TaskService.URI != "",
		Systems: []System{}, Managers: []Manager{}, Chassis: []Chassis{}, Firmware: []Firmware{}, AccountIDs: []string{},
		accountURIs: map[string]string{}, Issues: map[string]string{},
	}
	if root.Systems.URI == "" {
		return out, problem(0, "REDFISH_RESPONSE")
	}
	var err error
	out.Systems, err = c.systems(ctx, root, s, &out)
	if err != nil {
		return out, err
	}
	for _, read := range []struct {
		key string
		get func() error
	}{
		{"managers", func() error { return c.managers(ctx, root, s, &out) }},
		{"chassis", func() error { return c.chassis(ctx, root, s, &out) }},
		{"accounts", func() error { return c.accounts(ctx, root, s, &out) }},
		{"firmware", func() error { return c.firmware(ctx, root, s, &out) }},
	} {
		if err := read.get(); err != nil && !recordIssue(out.Issues, read.key, err) {
			return out, err
		}
	}
	return out, nil
}

func recordIssue(issues map[string]string, key string, err error) bool {
	var re *Error
	if !errors.As(err, &re) || re.Code == "REDFISH_LINK_INVALID" || re.Code == "REDFISH_AUTH" {
		return false
	}
	issues[key] = re.Code
	return true
}

func (c *Client) systems(ctx context.Context, root serviceRoot, s session, inventory *Inventory) ([]System, error) {
	uris, err := c.members(ctx, s, root.Systems.URI)
	if err != nil {
		return nil, err
	}
	out := make([]System, 0, len(uris))
	var firstUnavailable error
	for _, uri := range uris {
		var data struct {
			ID, UUID, SerialNumber, Model, Manufacturer, PowerState string
			HardwareRevision, BIOSVersion, LastResetTime            string
			Status                                                  struct{ Health string }
			Bios                                                    link
			Boot                                                    struct {
				Target         string   `json:"BootSourceOverrideTarget"`
				Enabled        string   `json:"BootSourceOverrideEnabled"`
				AllowedTargets []string `json:"BootSourceOverrideTarget@Redfish.AllowableValues"`
				AllowedModes   []string `json:"BootSourceOverrideEnabled@Redfish.AllowableValues"`
			}
			Links   struct{ ManagedBy, Chassis []link }
			Actions struct {
				Reset struct {
					Target     string
					Modes      []string `json:"ResetType@Redfish.AllowableValues"`
					ActionInfo string   `json:"@Redfish.ActionInfo"`
				} `json:"#ComputerSystem.Reset"`
			}
		}
		if err := c.get(ctx, s, uri, &data); err != nil {
			if !recordIssue(inventory.Issues, "system:"+uri, err) {
				return nil, err
			}
			if firstUnavailable == nil {
				firstUnavailable = err
			}
			continue
		}
		system := System{URI: uri, ID: data.ID, UUID: data.UUID, Serial: data.SerialNumber, Model: data.Model, Manufacturer: data.Manufacturer,
			PowerState: data.PowerState, HardwareRevision: data.HardwareRevision, BIOSVersion: data.BIOSVersion, Health: data.Status.Health, LastResetTime: data.LastResetTime, BootTarget: data.Boot.Target, BootEnabled: data.Boot.Enabled, BootTargets: data.Boot.AllowedTargets, BootModes: data.Boot.AllowedModes}
		for _, rel := range []struct {
			links []link
			value *string
		}{{data.Links.ManagedBy, &system.ManagerURI}, {data.Links.Chassis, &system.ChassisURI}} {
			for _, l := range rel.links {
				normalized, err := c.normalize(l.URI)
				if err != nil {
					return nil, err
				}
				if len(rel.links) == 1 {
					*rel.value = normalized
				}
			}
		}
		system.resetURI, err = c.optionalURI(data.Actions.Reset.Target)
		if err != nil {
			return nil, err
		}
		system.ResetModes = data.Actions.Reset.Modes
		if system.resetURI != "" && len(system.ResetModes) == 0 && data.Actions.Reset.ActionInfo != "" {
			var info struct {
				Parameters []struct {
					Name            string
					AllowableValues []string
				}
			}
			if err := c.get(ctx, s, data.Actions.Reset.ActionInfo, &info); err != nil {
				if !recordIssue(inventory.Issues, "reset:"+uri, err) {
					return nil, err
				}
			} else {
				for _, p := range info.Parameters {
					if p.Name == "ResetType" {
						system.ResetModes = p.AllowableValues
					}
				}
			}
		}
		if data.Bios.URI != "" {
			system.BIOS, err = c.bios(ctx, root, s, data.Bios.URI, inventory.Issues)
			if err != nil && !recordIssue(inventory.Issues, "bios:"+uri, err) {
				return nil, err
			}
		}
		out = append(out, system)
	}
	if len(out) == 0 && firstUnavailable != nil {
		return nil, firstUnavailable
	}
	return out, nil
}

func (c *Client) bios(ctx context.Context, root serviceRoot, s session, uri string, issues map[string]string) (*BIOS, error) {
	var data struct {
		Attributes        map[string]any
		AttributeRegistry string
		Settings          struct{ SettingsObject link } `json:"@Redfish.Settings"`
	}
	ref, err := c.normalize(uri)
	if err != nil {
		return nil, err
	}
	if err := c.get(ctx, s, ref, &data); err != nil {
		return nil, err
	}
	out := &BIOS{URI: ref, Current: data.Attributes, Registry: data.AttributeRegistry}
	out.SettingsURI, err = c.optionalURI(data.Settings.SettingsObject.URI)
	if err != nil {
		return nil, err
	}
	if out.SettingsURI != "" {
		var pending struct{ Attributes map[string]any }
		res, err := c.requestJSON(ctx, s, http.MethodGet, out.SettingsURI, nil)
		if err == nil && json.Unmarshal(res.body, &pending) != nil {
			err = problem(res.status, "REDFISH_RESPONSE")
		}
		if err != nil {
			if !recordIssue(issues, "bios_settings:"+ref, err) {
				return nil, err
			}
		} else {
			out.Pending = pending.Attributes
			out.SettingsETag = res.etag
		}
	}
	if out.Registry != "" && root.Registries.URI != "" {
		err := c.biosRegistry(ctx, s, root.Registries.URI, out)
		if err != nil && !recordIssue(issues, "bios_registry:"+ref, err) {
			return nil, err
		}
	}
	return out, nil
}

func (c *Client) biosRegistry(ctx context.Context, s session, collection string, bios *BIOS) error {
	uris, err := c.members(ctx, s, collection)
	if err != nil {
		return err
	}
	for _, uri := range uris {
		var file struct {
			ID, Registry string
			Location     []struct{ Language, URI string }
		}
		if err := c.get(ctx, s, uri, &file); err != nil {
			return err
		}
		if file.ID != bios.Registry && file.Registry != bios.Registry {
			continue
		}
		var registryURI string
		for _, location := range file.Location {
			if location.URI == "" {
				continue
			}
			if registryURI == "" || strings.HasPrefix(strings.ToLower(location.Language), "en") {
				registryURI = location.URI
			}
		}
		if registryURI == "" {
			break
		}
		var registry struct {
			RegistryEntries struct {
				Attributes []struct {
					AttributeName, Type                string
					ReadOnly, ResetRequired, WriteOnly bool
					LowerBound, UpperBound             *float64
					MinLength, MaxLength               *int
					Value                              []struct{ ValueName string }
				}
				Dependencies []json.RawMessage
			}
		}
		if err := c.get(ctx, s, registryURI, &registry); err != nil {
			return err
		}
		bios.Attributes = map[string]BIOSAttribute{}
		bios.Dependencies = registry.RegistryEntries.Dependencies
		for _, attr := range registry.RegistryEntries.Attributes {
			rule := BIOSAttribute{Type: attr.Type, ReadOnly: attr.ReadOnly, WriteOnly: attr.WriteOnly, ResetRequired: attr.ResetRequired, LowerBound: attr.LowerBound, UpperBound: attr.UpperBound, MinLength: attr.MinLength, MaxLength: attr.MaxLength}
			for _, value := range attr.Value {
				rule.Allowed = append(rule.Allowed, value.ValueName)
			}
			bios.Attributes[attr.AttributeName] = rule
			if rule.Type == "Password" || rule.WriteOnly {
				delete(bios.Current, attr.AttributeName)
				delete(bios.Pending, attr.AttributeName)
			}
		}
		return nil
	}
	return problem(http.StatusNotFound, "REDFISH_NOT_FOUND")
}

func (c *Client) managers(ctx context.Context, root serviceRoot, s session, inventory *Inventory) error {
	uris, err := c.members(ctx, s, root.Managers.URI)
	if err != nil {
		return err
	}
	for _, uri := range uris {
		var item struct{ ID, UUID, FirmwareVersion, Model, Manufacturer string }
		if err := c.get(ctx, s, uri, &item); err != nil {
			return err
		}
		inventory.Managers = append(inventory.Managers, Manager{URI: uri, ID: item.ID, UUID: item.UUID,
			FirmwareVersion: item.FirmwareVersion, Model: item.Model, Manufacturer: item.Manufacturer})
	}
	return nil
}

func (c *Client) chassis(ctx context.Context, root serviceRoot, s session, inventory *Inventory) error {
	uris, err := c.members(ctx, s, root.Chassis.URI)
	if err != nil {
		return err
	}
	for _, uri := range uris {
		var item struct{ ID, SerialNumber, Model string }
		if err := c.get(ctx, s, uri, &item); err != nil {
			return err
		}
		inventory.Chassis = append(inventory.Chassis, Chassis{URI: uri, ID: item.ID, Serial: item.SerialNumber, Model: item.Model})
	}
	return nil
}

func (c *Client) accounts(ctx context.Context, root serviceRoot, s session, inventory *Inventory) error {
	if root.AccountService.URI == "" {
		return nil
	}
	var service struct{ Accounts link }
	if err := c.get(ctx, s, root.AccountService.URI, &service); err != nil {
		return err
	}
	uris, err := c.members(ctx, s, service.Accounts.URI)
	if err != nil {
		return err
	}
	for _, uri := range uris {
		var item struct{ ID, UserName string }
		if err := c.get(ctx, s, uri, &item); err != nil {
			return err
		}
		inventory.AccountIDs = append(inventory.AccountIDs, item.ID)
		inventory.accountURIs[item.ID] = uri
		if item.UserName == c.username {
			inventory.CurrentAccountID = item.ID
		}
	}
	return nil
}

func (c *Client) firmware(ctx context.Context, root serviceRoot, s session, inventory *Inventory) error {
	if root.UpdateService.URI == "" {
		return nil
	}
	var data struct {
		ServiceEnabled       *bool
		MultipartHttpPushURI string `json:"MultipartHttpPushUri"`
		FirmwareInventory    link
	}
	if err := c.get(ctx, s, root.UpdateService.URI, &data); err != nil {
		return err
	}
	var err error
	inventory.multipartURI, err = c.optionalURI(data.MultipartHttpPushURI)
	if err != nil {
		return err
	}
	uris, err := c.members(ctx, s, data.FirmwareInventory.URI)
	if err != nil {
		return err
	}
	for _, uri := range uris {
		var item struct {
			ID, Name, Version, SoftwareID string
			Updateable                    bool
			Status                        struct{ Health string }
			RelatedItem                   []link
		}
		if err := c.get(ctx, s, uri, &item); err != nil {
			return err
		}
		f := Firmware{URI: uri, ID: item.ID, Name: item.Name, Version: item.Version, SoftwareID: item.SoftwareID, Health: item.Status.Health, Updateable: item.Updateable}
		for _, rel := range item.RelatedItem {
			safe, err := c.normalize(rel.URI)
			if err != nil {
				return err
			}
			f.RelatedURIs = append(f.RelatedURIs, safe)
		}
		inventory.Firmware = append(inventory.Firmware, f)
	}
	inventory.FirmwareUpdateSupported = inventory.multipartURI != "" && (data.ServiceEnabled == nil || *data.ServiceEnabled) && len(inventory.Firmware) > 0
	return nil
}
