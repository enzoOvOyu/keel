package redfish

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

func TestReadHardwareIsBoundedAndConstrainedToVerifiedTarget(t *testing.T) {
	hostUUID := uuid.New()
	host := "/redfish/v1/Systems/host-1"
	storage := host + "/Storage"
	chassis := "/redfish/v1/Chassis/managed"
	members := func(uris ...string) map[string]any {
		items := []map[string]string{}
		for _, uri := range uris {
			items = append(items, map[string]string{"@odata.id": uri})
		}
		return map[string]any{"Members": items}
	}
	linkTo := func(uri string) map[string]string { return map[string]string{"@odata.id": uri} }
	var requests, forbidden atomic.Int32
	var oversized atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet {
			t.Error("inventory must not mutate devices")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		fixtures := map[string]any{
			"/redfish/v1": map[string]any{"Systems": linkTo("/redfish/v1/Systems")},
			host: map[string]any{"UUID": hostUUID, "SerialNumber": "fixture-host", "Storage": linkTo(storage),
				"Links": map[string]any{"Chassis": []map[string]string{linkTo(chassis)}}},
			storage: members(storage + "/controller"),
			storage + "/controller": map[string]any{
				"StorageControllers": []map[string]string{{"Model": "Exact controller", "SerialNumber": "c-100"}},
				"Drives":             []map[string]string{linkTo(storage + "/controller/drive-1"), linkTo("/redfish/v1/Systems/unrelated/drive"), linkTo("https://elsewhere.invalid/redfish/v1/drive")},
				"Volumes":            linkTo(storage + "/controller/Volumes")},
			storage + "/controller/drive-1":           map[string]any{"Model": "Drive 1", "CapacityBytes": 2000},
			storage + "/controller/Volumes":           members(storage + "/controller/Volumes/1"),
			storage + "/controller/Volumes/1":         map[string]any{"CapacityBytes": 1000},
			chassis:                                   map[string]any{"PowerSubsystem": linkTo(chassis + "/PowerSubsystem")},
			chassis + "/PowerSubsystem":               map[string]any{"PowerSupplies": linkTo(chassis + "/PowerSubsystem/PowerSupplies")},
			chassis + "/PowerSubsystem/PowerSupplies": members(chassis + "/PowerSubsystem/PowerSupplies/1"),
			chassis + "/PowerSubsystem/PowerSupplies/1": map[string]any{
				"Model": "PSU", "PowerCapacityWatts": 900,
				"Status": map[string]string{"State": "Enabled", "Health": "OK"}},
		}
		if oversized.Load() {
			uris := []string{}
			for i := 0; i < 100; i++ {
				uri := storage + "/s" + strconv.Itoa(i)
				uris = append(uris, uri)
				fixtures[uri] = map[string]any{"StorageControllers": []map[string]string{{"Model": "Exact controller"}}}
			}
			fixtures[storage] = members(uris...)
		}
		val, ok := fixtures[strings.TrimSuffix(r.URL.Path, "/")]
		if !ok {
			forbidden.Add(1)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewEncoder(w).Encode(val); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	addr, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	client, err := (Policy{CAPEM: pemBytes, Hosts: []string{addr.Host}}).Connect(server.URL, "reader", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	out, err := client.ReadHardware(context.Background(), host, hostUUID, "fixture-host", chassis)
	if err != nil {
		t.Fatal(err)
	}
	if forbidden.Load() != 0 || out.SourceStates["drive"] != "partial" || out.SourceStates["memory"] != "not_advertised" {
		t.Fatalf("scope or availability was not preserved: %#v, escaped links = %d", out.SourceStates, forbidden.Load())
	}
	rows := map[string]HardwareComponent{}
	for _, item := range out.Components {
		rows[item.Kind] = item
	}
	if len(rows) != 4 || rows["drive"].CapacityBytes == nil || *rows["drive"].CapacityBytes != 2000 ||
		rows["storage_volume"].CapacityBytes == nil || *rows["storage_volume"].CapacityBytes != 1000 ||
		rows["psu"].PowerCapacityWatts == nil || *rows["psu"].PowerCapacityWatts != 900 || rows["psu"].Health != "OK" {
		t.Fatalf("unexpected physical, logical or PSU readback: %#v", rows)
	}
	if _, err := client.ReadHardware(context.Background(), host, uuid.New(), "fixture-host", chassis); err == nil {
		t.Fatal("different system UUID must fail before optional reads")
	}
	oversized.Store(true)
	requests.Store(0)
	out, err = client.ReadHardware(context.Background(), host, hostUUID, "fixture-host", chassis)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || requests.Load() > hardwareReadLimit+1 || len(out.Components) > hardwareReadLimit || out.SourceStates["storage"] != "partial" {
		t.Fatalf("unbounded/inaccurate inventory: %d requests, %d components, %#v", requests.Load(), len(out.Components), out.SourceStates)
	}
}
