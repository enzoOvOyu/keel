// Package kickoffcontract 验证真实可生成的协议，不把未实现的业务 handler 当作已验收。
package kickoffcontract

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"keel/services/api/internal/kickoffclient"
)

const root = "../../../.."

func read(t *testing.T, name string) any {
	t.Helper()
	f, err := os.Open(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	v, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestWireCases(t *testing.T) {
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("https://keel.invalid/kickoff", read(t, "packages/contracts/kickoff.json")); err != nil {
		t.Fatal(err)
	}
	for name := range read(t, "packages/contracts/kickoff.json").(map[string]any)["components"].(map[string]any)["schemas"].(map[string]any) {
		if _, err := c.Compile("https://keel.invalid/kickoff#/components/schemas/" + name); err != nil {
			t.Fatalf("schema %s: %v", name, err)
		}
	}
	for _, raw := range read(t, "contracts/examples/kickoff-contract-cases.json").([]any) {
		tc := raw.(map[string]any)
		t.Run(tc["name"].(string), func(t *testing.T) {
			sch, err := c.Compile("https://keel.invalid/kickoff#/components/schemas/" + tc["schema"].(string))
			if err != nil {
				t.Fatal(err)
			}
			err = sch.Validate(tc["value"])
			if tc["valid"] == true && err != nil {
				t.Fatal(err)
			}
			if tc["valid"] == false && err == nil {
				t.Fatal("invalid payload accepted")
			}
		})
	}
}
func TestOperationsScopeAndPermissions(t *testing.T) {
	d := read(t, "packages/contracts/kickoff.json").(map[string]any)
	platform := read(t, "packages/contracts/openapi.json").(map[string]any)
	seed, err := os.ReadFile(filepath.Join(root, "db/migrations/00004_permission_seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for path, raw := range d["paths"].(map[string]any) {
		if _, ok := platform["paths"].(map[string]any)[path]; !ok {
			t.Fatalf("root omits %s", path)
		}
		for method, r := range raw.(map[string]any) {
			op := r.(map[string]any)
			id := op["operationId"].(string)
			if ids[id] {
				t.Fatalf("duplicate operation %s", id)
			}
			ids[id] = true
			if !strings.Contains(string(seed), "'"+op["x-permission"].(string)+"'") {
				t.Fatalf("unseeded permission %s", id)
			}
			if len(op["security"].([]any)) == 0 {
				t.Fatalf("missing auth %s", id)
			}
			params := map[string]map[string]any{}
			for _, raw := range op["parameters"].([]any) {
				p := raw.(map[string]any)
				params[p["name"].(string)] = p
			}
			if method != "get" {
				for _, n := range []string{"X-CSRF-Token", "Idempotency-Key"} {
					if params[n]["required"] != true {
						t.Fatalf("%s missing %s", id, n)
					}
				}
			}
			if strings.Contains(path, "{scenarioKey}") && params["project_id"]["required"] != true {
				t.Fatalf("unscoped scenario %s", id)
			}
			if strings.Contains(id, "List") && (params["cursor"] == nil || params["limit"] == nil) {
				t.Fatalf("unpaged list %s", id)
			}
			if strings.Contains(path, "/consumers") && method != "get" {
				t.Fatal("browser must not forge consumption receipts")
			}
		}
	}
}

// Generated transport is exercised independently of runtime availability.
func TestGeneratedClient(t *testing.T) {
	id := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	var release any
	for _, raw := range read(t, "contracts/examples/kickoff-contract-cases.json").([]any) {
		tc := raw.(map[string]any)
		if tc["schema"] == "KickoffRelease" && tc["valid"] == true {
			release = tc["value"]
			break
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/kickoff/releases/"+id.String() {
			t.Errorf("incorrect route %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(release)
	}))
	defer server.Close()
	client, err := kickoffclient.NewClientWithResponses(server.URL + "/api/v1")
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.KickoffGetReleaseWithResponse(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if response.JSON200 == nil {
		t.Fatal("generated client failed to decode release")
	}
	value, err := response.JSON200.AsTopologyInput()
	if err != nil {
		t.Fatal(err)
	}
	expected := release.(map[string]any)
	if value.CmdbRevisionId.String() != expected["cmdb_revision_id"] || value.SnapshotHash != expected["snapshot_hash"] {
		t.Fatal("generated client lost pinned dependency")
	}
}
