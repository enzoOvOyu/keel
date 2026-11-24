package redfish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSimulator(t *testing.T) {
	endpoint := os.Getenv("KEEL_REDFISH_SIM_TEST_URL")
	if endpoint == "" {
		t.Skip("set KEEL_REDFISH_SIM_TEST_URL to an isolated SIM instance")
	}
	dir := "../../../../../infra/dev/provision-redfish"
	ca, err := os.ReadFile(filepath.Join(dir, ".keys/ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".env.sim"))
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, found := strings.Cut(line, "=")
		if found {
			values[key] = value
		}
	}
	address, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	policy := Policy{CAPEM: ca, Hosts: []string{address.Host}}
	client, err := policy.Connect(endpoint, "keel-sim-1", values["SIM_PASSWORD_1"])
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	control := func(t *testing.T, host, operation, mode string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"operation": operation, "mode": mode})
		req, err := http.NewRequest(http.MethodPost, endpoint+"/__sim/"+host, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Sim-Control", values["SIM_CONTROL_TOKEN"])
		out, err := client.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		out.Body.Close()
		if out.StatusCode != http.StatusNoContent {
			t.Fatalf("SIM control returned %d", out.StatusCode)
		}
	}
	fault := func(t *testing.T, host, operation, mode string) {
		t.Helper()
		control(t, host, operation, mode)
		t.Cleanup(func() { control(t, host, operation, "clear") })
	}
	discover := func(t *testing.T, c *Client) Inventory {
		t.Helper()
		inventory, err := c.Discover(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(inventory.Systems) != 3 || len(inventory.Chassis) != 3 || len(inventory.Managers) != 2 {
			t.Fatalf("unexpected SIM inventory: %d systems, %d chassis, %d managers", len(inventory.Systems), len(inventory.Chassis), len(inventory.Managers))
		}
		return inventory
	}
	dispatch := func(t *testing.T, c *Client, uri string, action Action) Result {
		t.Helper()
		result, err := c.Dispatch(ctx, uri, action)
		if err != nil || !result.Accepted {
			t.Fatalf("dispatch %s was rejected: %v", action.Kind, err)
		}
		return result
	}
	expectError := func(t *testing.T, want string, err error) {
		t.Helper()
		var received *Error
		if !errors.As(err, &received) || received.Code != want {
			t.Fatalf("wanted %s, received %v", want, err)
		}
	}
	inventory := discover(t, client)
	systemURI := inventory.Systems[0].URI
	if inventory.Systems[0].ManagerURI != inventory.Systems[1].ManagerURI || inventory.Systems[1].ManagerURI == inventory.Systems[2].ManagerURI ||
		inventory.CurrentAccountID != "host-1" || !inventory.SessionSupported || !inventory.TaskSupported ||
		!inventory.FirmwareUpdateSupported || inventory.Systems[0].HardwareRevision != "A1" {
		t.Fatal("missing device, manager, account or firmware capability")
	}
	t.Run("TLS and origin", func(t *testing.T) {
		withoutCA, err := (Policy{Hosts: []string{address.Host}}).Connect(endpoint, "keel-sim-1", values["SIM_PASSWORD_1"])
		if err != nil {
			t.Fatal(err)
		}
		_, err = withoutCA.Discover(ctx)
		expectError(t, "REDFISH_TLS", err)
		_, err = (Policy{CAPEM: ca, Hosts: []string{address.Hostname()}}).Connect(endpoint, "keel-sim-1", values["SIM_PASSWORD_1"])
		expectError(t, "REDFISH_ENDPOINT_DENIED", err)
		_, err = client.Dispatch(ctx, systemURI, Action{Kind: "power", PowerAction: "ForceOff", ExpectedSerial: "other-system"})
		expectError(t, "REDFISH_TARGET_CHANGED", err)
		fault(t, "host-1", "inventory", "bad_link")
		_, err = client.Discover(ctx)
		expectError(t, "REDFISH_LINK_INVALID", err)
	})
	t.Run("expired session", func(t *testing.T) {
		fault(t, "host-1", "inventory", "expired_session")
		_, err := client.Discover(ctx)
		expectError(t, "REDFISH_AUTH", err)
	})
	t.Run("boot and BIOS verification", func(t *testing.T) {
		dispatch(t, client, systemURI, Action{Kind: "boot", BootTarget: "Pxe", BootEnabled: "Once"})
		before := discover(t, client).Systems[0]
		if before.BootTarget != "Pxe" || before.BootEnabled != "Once" || !before.BIOS.Attributes["ProcVirtualization"].ResetRequired {
			t.Fatal("boot or registry readback mismatched")
		}
		_, err := client.Dispatch(ctx, systemURI, Action{Kind: "bios", BIOSAttributes: map[string]any{"AssetTag": "protected"}})
		expectError(t, "REDFISH_INPUT", err)
		_, err = client.Dispatch(ctx, systemURI, Action{Kind: "bios", BIOSAttributes: map[string]any{"PowerProfile": "Performance", "NumLock": true}})
		expectError(t, "REDFISH_BIOS_DEPENDENCY_CONFLICT", err)
		change := "Disabled"
		if before.BIOS.Current["ProcVirtualization"] == change {
			change = "Enabled"
		}
		plan := Action{Kind: "bios", IfMatch: before.BIOS.SettingsETag, BIOSAttributes: map[string]any{"ProcVirtualization": change}}
		dispatch(t, client, systemURI, plan)
		_, err = client.Dispatch(ctx, systemURI, plan)
		expectError(t, "REDFISH_PRECONDITION", err)
		staged := discover(t, client).Systems[0]
		if staged.BIOS.Current["ProcVirtualization"] == change || staged.BIOS.Pending["ProcVirtualization"] != change {
			t.Fatal("BIOS current and pending were not distinguished")
		}
		dispatch(t, client, systemURI, Action{Kind: "power", PowerAction: "GracefulRestart"})
		after := discover(t, client).Systems[0]
		if after.BIOS.Current["ProcVirtualization"] != change || len(after.BIOS.Pending) != 0 || after.LastResetTime == before.LastResetTime || after.BootEnabled != "Disabled" {
			t.Fatal("restart did not apply staged BIOS settings and consume one-time boot override")
		}
	})
	t.Run("credential rotation", func(t *testing.T) {
		next := values["SIM_PASSWORD_1"] + "a"
		fresh, err := policy.Connect(endpoint, "keel-sim-1", next)
		if err != nil {
			t.Fatal(err)
		}
		dispatch(t, client, systemURI, Action{Kind: "credential_rotate", AccountID: "host-1", NewPassword: next})
		t.Cleanup(func() {
			dispatch(t, fresh, systemURI, Action{Kind: "credential_rotate", AccountID: "host-1", NewPassword: values["SIM_PASSWORD_1"]})
		})
		_, err = client.Discover(ctx)
		expectError(t, "REDFISH_AUTH", err)
		discover(t, fresh)
	})
	t.Run("unknown response keeps device state", func(t *testing.T) {
		fault(t, "host-1", "power", "lost_response")
		_, err := client.Dispatch(ctx, systemURI, Action{Kind: "power", PowerAction: "ForceOff"})
		expectError(t, "REDFISH_DISPATCH_UNKNOWN", err)
		if discover(t, client).Systems[0].PowerState != "Off" {
			t.Fatal("authenticated read did not reconcile the lost response")
		}
	})
	firmware := func(host, version string) Action {
		raw := []byte(fmt.Sprintf(`{"version":%q}`, version))
		return Action{Kind: "firmware", ComponentURI: "/redfish/v1/UpdateService/FirmwareInventory/" + host + "-bios", Image: bytes.NewReader(raw), ImageSize: int64(len(raw))}
	}
	task := func(t *testing.T, ref string) Task {
		t.Helper()
		for attempt := 0; attempt < 15; attempt++ {
			state, err := client.ReadTask(ctx, ref)
			if err != nil {
				t.Fatal(err)
			}
			if state.Terminal {
				return state
			}
			time.Sleep(150 * time.Millisecond)
		}
		t.Fatal("SIM task did not reach a terminal state")
		return Task{}
	}
	t.Run("firmware tasks and postconditions", func(t *testing.T) {
		_, err := client.Dispatch(ctx, systemURI, firmware("host-2", "2.0.0"))
		expectError(t, "REDFISH_UNSUPPORTED", err)
		inventory := discover(t, client)
		component := inventory.Firmware[0]
		result := dispatch(t, client, systemURI, firmware("host-1", "2.0.0"))
		if state := task(t, result.TaskURI); !state.Successful {
			t.Fatal("firmware task did not complete successfully")
		}
		after := discover(t, client).Firmware[0]
		if after.Version != "2.0.0" || after.Health != "OK" || after.URI != component.URI {
			t.Fatal("firmware version or component identity mismatch")
		}
		fault(t, "host-2", "firmware", "fail")
		result = dispatch(t, client, inventory.Systems[1].URI, firmware("host-2", "2.0.0"))
		if state := task(t, result.TaskURI); state.Successful || state.State != "Exception" {
			t.Fatal("firmware task failure was lost")
		}
		fault(t, "host-3", "firmware", "no_effect")
		result = dispatch(t, client, inventory.Systems[2].URI, firmware("host-3", "2.0.0"))
		if state := task(t, result.TaskURI); !state.Successful || discover(t, client).Firmware[2].Version != inventory.Firmware[2].Version {
			t.Fatal("remote task success must remain independent from observed firmware version")
		}
	})
}
