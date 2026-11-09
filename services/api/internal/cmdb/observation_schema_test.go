package cmdb

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestObservationRuntimeSchemaMatchesContract(t *testing.T) {
	raw, e := os.ReadFile("../../../../packages/contracts/cmdb.json")
	if e != nil {
		t.Fatal(e)
	}
	var source, runtime map[string]any
	if e = json.Unmarshal(raw, &source); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(observationSchemaJSON, &runtime); e != nil {
		t.Fatal(e)
	}
	original := source["components"].(map[string]any)["schemas"].(map[string]any)
	selected := runtime["components"].(map[string]any)["schemas"].(map[string]any)
	for name, value := range selected {
		if !reflect.DeepEqual(value, original[name]) {
			t.Fatalf("runtime schema %s drifted from OpenAPI", name)
		}
	}
	schema, e := observationSchema()
	if e != nil {
		t.Fatal(e)
	}
	casesRaw, e := os.ReadFile("../../../../contracts/examples/cmdb-contract-cases.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []struct {
		Name, Schema string
		Valid        bool
		Value        any
	}
	if e = json.Unmarshal(casesRaw, &cases); e != nil {
		t.Fatal(e)
	}
	for _, tc := range cases {
		if tc.Schema == "CmdbObservationBulkCreate" {
			t.Run(tc.Name, func(t *testing.T) {
				err := schema.Validate(tc.Value)
				if (err == nil) != tc.Valid {
					t.Fatalf("valid=%t: %v", tc.Valid, err)
				}
			})
		}
	}
}
