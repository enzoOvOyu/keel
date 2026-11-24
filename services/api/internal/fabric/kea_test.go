package fabric

import (
	"context"
	"fmt"
	f "keel/services/api/internal/fabricclient"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestKeaNativeProtocol(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "keel" || pass != "test" {
			t.Error("missing native authentication")
		}
		fmt.Fprint(w, `[{"result":0,"text":"2.6.3","arguments":{"uptime":10}}]`)
	}))
	defer server.Close()
	adapter := &KeaAdapter{URL: server.URL, Username: "keel", Password: "test"}
	v, e := adapter.command(context.Background(), "status-get", nil)
	if e != nil || v["uptime"] != float64(10) {
		t.Fatalf("native status: %v %v", v, e)
	}
}
func TestKeaRejectsNativeFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"result":1,"text":"DHCPv4 socket unavailable"}]`)
	}))
	defer server.Close()
	if _, e := (&KeaAdapter{URL: server.URL}).command(context.Background(), "status-get", nil); e == nil {
		t.Fatal("native failure must not report ready")
	}
}
func TestKeaManagementNetwork(t *testing.T) {
	v := f.FabricZTPEnvironment{Interface: "eno1", Subnet: "192.0.2.0/24", PoolStart: "192.0.2.100", PoolEnd: "192.0.2.200", Router: "192.0.2.1"}
	if e := validateZTPEnvironment(v); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*f.FabricZTPEnvironment){func(x *f.FabricZTPEnvironment) { x.PoolEnd = "192.0.3.200" }, func(x *f.FabricZTPEnvironment) { x.Router = "192.0.2.150" }, func(x *f.FabricZTPEnvironment) { x.PoolStart = "192.0.2.0" }, func(x *f.FabricZTPEnvironment) { x.PoolEnd = "192.0.2.255" }} {
		bad := v
		change(&bad)
		if validateZTPEnvironment(bad) == nil {
			t.Fatal("invalid pool accepted")
		}
	}
	// Image/parameter resources do not change DHCP readiness or produce execution.
	same := v
	same.NosImageUrl = "https://example.invalid/nos.bin"
	if keaNetworkTag(same) != keaNetworkTag(v) {
		t.Fatal("optional resource incorrectly changes DHCP scope")
	}
}

func TestKeaReadinessUsesTheSelectedManagementInterface(t *testing.T) {
	configured := []string{"eno1", "eno10", "unused"}
	for _, test := range []struct {
		name    string
		errors  []any
		disable bool
		want    bool
	}{
		{"other interface stopped", []any{"the interface eno10 is not running"}, false, true},
		{"selected stopped", []any{"the interface eno1 is not running"}, false, false},
		{"service-wide failure", []any{"failed to open service sockets"}, false, false},
		{"globally disabled", []any{"the interface unused is not running"}, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			status := map[string]any{"sockets": map[string]any{"status": "failed", "errors": test.errors},
				"dhcp-state": map[string]any{"globally-disabled": test.disable}}
			if got := keaInterfaceReady(status, configured, "eno1"); got != test.want {
				t.Fatalf("selected management interface readiness = %t, want %t", got, test.want)
			}
		})
	}
}

func TestKeaNativeBootReservations(t *testing.T) {
	mode := f.FabricZTPBatchBootMode("onie")
	batch := f.FabricZTPBatch{Environment: &f.FabricZTPEnvironment{Subnet: "192.0.2.0/24", NosImageUrl: "http://images.example/nos.bin"}, BootMode: &mode, Targets: []f.FabricZTPTarget{{ManagementMac: "02:00:00:00:00:01", ManagementAddress: textPointer("192.0.2.10"), BootstrapUrl: "http://keel.example/bootstrap/fixed"}}}
	subnet := map[string]any{"reservations": []any{map[string]any{"hw-address": "02:00:00:00:00:02", "ip-address": "192.0.2.11"}}}
	reservations, e := keaBatchReservations(batch, subnet)
	if e != nil || len(reservations) != 2 {
		t.Fatalf("lost unrelated reservation: %v %v", reservations, e)
	}
	options := reservations[1].(map[string]any)["option-data"].([]any)
	if len(options) != 2 {
		t.Fatal("missing ONIE114/Cumulus239 boot options")
	}
	batch.Targets[0].ManagementAddress = textPointer("192.0.2.11")
	if _, e = keaBatchReservations(batch, subnet); e == nil {
		t.Fatal("conflicting MAC/IP accepted")
	}
}

func TestKeaTFTPUsesBatchDeviceAddress(t *testing.T) {
	mode := f.FabricZTPBatchBootMode("onie")
	transport := f.FabricZTPEnvironmentBootTransport("tftp")
	batch := f.FabricZTPBatch{
		BootMode: &mode,
		Environment: &f.FabricZTPEnvironment{
			Subnet: "192.0.2.0/24", BootTransport: &transport,
			NosImageUrl: "https://images.example/nos.bin", BootstrapBaseUrl: "http://old.example",
		},
		Targets: []f.FabricZTPTarget{{
			ManagementMac: "02:00:00:00:00:01",
			BootstrapUrl:  "http://management.example:5174/api/v1/fabric/bootstrap/fixture",
		}},
	}
	out, err := keaBatchReservations(batch, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	options := out[0].(map[string]any)["option-data"].([]any)
	want := []string{"tftp://management.example/bootstrap_fixture.sh", "tftp://management.example/installer_fixture.sh"}
	for i, option := range options {
		if got := option.(map[string]any)["data"]; got != want[i] {
			t.Fatalf("boot option %d: got %v, want %s", i, got, want[i])
		}
	}
}
