package cmdb

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/kickoff/ports"
	"os"
	"reflect"
	"testing"
)

func TestH3CModelLookupTokens(t *testing.T) {
	cases := []struct {
		name, manufacturer, token string
		ap                        bool
	}{
		{"HDD Storage_R4300G6", "", "r4300g6", false},
		{"SSD Storage_R4900G6", "", "r4900g6", false},
		{"CPU-MGMT-NODE_R4900G6", "H3C", "r4900g6", false},
		{"CTRL-CPU_R4900G7AP", "", "r4900g7", true},
		{"H3C UniServer R4900 G7 (AP)", "", "r4900g7", true},
		{"R4900 G7", "", "r4900g7", false},
		{"R4900G7AP", "Other vendor", "", false},
		{"R4900 G6 Ultra", "H3C", "", false},
		{"R4900 G8", "H3C", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name+tc.manufacturer, func(t *testing.T) {
			in := ports.ImportLookup{ItemID: "source", ModelName: tc.name, Manufacturer: tc.manufacturer}
			got := importModelLookupInputs([]ports.ImportLookup{in})[0]
			if got.H3CModelToken != tc.token || got.H3CAP != tc.ap || got.ImportLookup != in {
				t.Fatalf("unexpected normalization: %+v", got)
			}
		})
	}
}

// This integration test only evaluates VALUES rows: no fixture or project writes.
func TestH3CModelLookupSQL(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, tc := range []struct {
		source, manufacturer string
		want                 []string
	}{
		{"CTRL-CPU_R4900G7AP", "", []string{"customer-ap", "factory-fixed-ap"}},
		{"H3C UniServer R4900 G7", "", []string{"customer-sp", "factory-fixed"}},
		{"R4900 G7", "Other vendor", nil},
		{"R4900 G6 Ultra", "H3C", nil},
	} {
		t.Run(tc.source+tc.manufacturer, func(t *testing.T) {
			raw, _ := json.Marshal(importModelLookupInputs([]ports.ImportLookup{{ModelName: tc.source, Manufacturer: tc.manufacturer}}))
			rows, err := pool.Query(ctx, `WITH m(model_name) AS (VALUES ('H3C UniServer R4900 G7')), mf(name) AS (VALUES ('H3C')), mv(name,configuration_key) AS (VALUES ('Factory fixed rack form','factory-fixed'),('AP factory fixed rack form','factory-fixed-ap'),('AP configured customer BOM','customer-ap'),('SP configured customer BOM','customer-sp')) SELECT mv.configuration_key FROM jsonb_to_recordset($1::jsonb) AS i(model_name text,manufacturer text,h3c_model_token text,h3c_ap boolean),m,mf,mv WHERE (`+importModelNameMatchSQL+`) AND (i.manufacturer='' OR lower(mf.name)=lower(i.manufacturer)) ORDER BY mv.configuration_key`, raw)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var got []string
			for rows.Next() {
				var key string
				if err = rows.Scan(&key); err != nil {
					t.Fatal(err)
				}
				got = append(got, key)
			}
			if err = rows.Err(); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
