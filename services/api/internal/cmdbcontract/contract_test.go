// Package cmdbcontract tests wire contracts, not unimplemented runtime services.
package cmdbcontract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func readJSON(t *testing.T, path string) any {
	t.Helper()
	f, err := os.Open(path)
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

func TestConsumerContractExamples(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	doc := readJSON(t, filepath.Join(root, "packages/contracts/cmdb.json"))
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	if err := compiler.AddResource("https://keel.invalid/cmdb", doc); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "contracts/examples/cmdb-contract-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name   string
		Schema string
		Valid  bool
		Value  json.RawMessage
	}
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			schema, err := compiler.Compile("https://keel.invalid/cmdb#/components/schemas/" + tc.Schema)
			if err != nil {
				t.Fatal(err)
			}
			value, err := jsonschema.UnmarshalJSON(strings.NewReader(string(tc.Value)))
			if err != nil {
				t.Fatal(err)
			}
			err = schema.Validate(value)
			if tc.Valid && err != nil {
				t.Fatal(err)
			}
			if !tc.Valid && err == nil {
				t.Fatal("invalid fixture was accepted")
			}
		})
	}
}

func TestConsumersUseCanonicalFactsAndPinRevision(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	doc := readJSON(t, filepath.Join(root, "packages/contracts/cmdb.json")).(map[string]any)
	paths := doc["paths"].(map[string]any)
	for _, consumer := range []string{"topology", "fabric", "provision"} {
		op := paths["/cmdb/projects/{projectId}/"+consumer+"-input"].(map[string]any)["get"].(map[string]any)
		required := map[string]bool{}
		for _, p := range op["parameters"].([]any) {
			p := p.(map[string]any)
			if p["required"] == true {
				required[p["name"].(string)] = true
			}
		}
		for _, name := range []string{"projectId", "cmdb_revision_id", "kickoff_release_id", "section"} {
			if !required[name] {
				t.Fatalf("%s does not require %s", consumer, name)
			}
		}
		sections := op["x-section-schemas"].(map[string]any)
		for section, schema := range map[string]string{"interfaces": "CmdbInterface", "ports": "CmdbPort", "model_revisions": "CmdbModelRevision"} {
			if sections[section] != "#/components/schemas/"+schema {
				t.Fatalf("%s uses a different %s fact DTO", consumer, section)
			}
		}
	}
}

func TestReleaseSchema(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	if err := compiler.AddResource("https://keel.invalid/release", readJSON(t, filepath.Join(root, "contracts/schemas/cmdb-consumer-release.schema.json"))); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("https://keel.invalid/release")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "contracts/examples/cmdb-release-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string
		Valid bool
		Value json.RawMessage
	}
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			value, err := jsonschema.UnmarshalJSON(strings.NewReader(string(tc.Value)))
			if err != nil {
				t.Fatal(err)
			}
			err = schema.Validate(value)
			if tc.Valid && err != nil {
				t.Fatal(err)
			}
			if !tc.Valid && err == nil {
				t.Fatal("invalid release was accepted")
			}
		})
	}
}

func TestConsumerExamplesPreserveIdentityAndRevision(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	cases := readJSON(t, filepath.Join(root, "contracts/examples/cmdb-contract-cases.json")).([]any)
	shared := map[string]string{}
	for _, c := range cases {
		c := c.(map[string]any)
		if c["valid"] != true || !strings.HasSuffix(c["schema"].(string), "InputResponse") {
			continue
		}
		value := c["value"].(map[string]any)
		rev := value["cmdb_revision"].(map[string]any)
		if value["source_snapshot_hash"] != rev["snapshot_hash"] {
			t.Fatal("snapshot hash drift")
		}
		for _, name := range []string{"project_id", "kickoff_release_id"} {
			v := value[name].(string)
			if previous, ok := shared[name]; ok && previous != v {
				t.Fatalf("shared %s drift", name)
			}
			shared[name] = v
		}
		section := value["section"].(string)
		if section == "assets" {
			section = "devices"
		}
		b, err := json.Marshal(value["items"])
		if err != nil {
			t.Fatal(err)
		}
		if previous, ok := shared[section]; ok && previous != string(b) {
			t.Fatalf("consumers do not share identical %s facts", section)
		}
		shared[section] = string(b)
	}
}

func TestObservationAtomicAndRecoveryWire(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	doc := readJSON(t, filepath.Join(root, "packages/contracts/cmdb.json")).(map[string]any)
	paths := doc["paths"].(map[string]any)
	for _, path := range []string{"/cmdb/observations/bulk", "/ipam/assignments/bulk", "/ipam/plan-drafts/{draftId}/commit"} {
		op := paths[path].(map[string]any)["post"].(map[string]any)
		responses := op["responses"].(map[string]any)
		if responses["200"] == nil || responses["202"] != nil {
			t.Fatalf("%s has no synchronous recoverable receipt", path)
		}
	}
	for _, path := range []string{"/ipam/plan-drafts/{draftId}", "/ipam/revisions/{revisionId}", "/cmdb/revisions/{revisionId}", "/cmdb/authority-policy"} {
		if paths[path].(map[string]any)["get"] == nil {
			t.Fatalf("missing recovery/policy query %s", path)
		}
	}
}
