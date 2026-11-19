package kickoff

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestKnownSourceLayoutSurvivesOmittedAIRegion(t *testing.T) {
	headers := []string{"序号", "本端设备名称", "本端端口名称", "对端端口名称", "对端设备名称", "Cable Type"}
	row := func(number int, values ...string) ingestion.Row {
		out := ingestion.Row{Number: number, Headers: headers}
		for _, value := range values {
			out.Cells = append(out.Cells, ingestion.Cell{Raw: value})
		}
		return out
	}
	state := map[string]string{}
	plan := skill.EngineeringPlan{}
	heading := extractEngineering(row(23, "OOB-SPINE-BORDER", "-", "-", "-", "-", "-"), uuid.New(), plan, state)
	if heading[0].Content["entity_type"] != "engineering_evidence" {
		t.Fatal(heading[0].Content)
	}
	output := extractEngineering(row(24, "1", "spine01", "swp1", "swp3", "border01", "400G"), uuid.New(), plan, state)
	attrs := output[0].Content["attributes"].(map[string]any)
	engineering := attrs["engineering"].(map[string]any)
	if attrs["endpoint_a"] != "spine01/swp1" || attrs["endpoint_b"] != "border01/swp3" || attrs["source_group"] != "OOB-SPINE-BORDER" || engineering["cable.speed"] != "400G" {
		t.Fatal(attrs)
	}
	output = extractEngineering(row(25, "2", "spine01", "swp2", "-", "-", "400G"), uuid.New(), plan, state)
	if output[0].Content["attributes"].(map[string]any)["endpoint_b"] != nil {
		t.Fatal("placeholder became an endpoint")
	}
}

func TestSourceArchitectureFromWorkbook(t *testing.T) {
	source := os.Getenv("KEEL_QA_SOURCE_WORKBOOK")
	if source == "" {
		t.Skip("set KEEL_QA_SOURCE_WORKBOOK to the engineering sample")
	}
	states := map[string]map[string]string{}
	members := map[rackSourceKey][]rackSourceMember{}
	groups := map[string]int{}
	err := ingestion.Parse(context.Background(), source, filepath.Base(source), func(row ingestion.Row) error {
		state := states[row.Section]
		if state == nil {
			state = map[string]string{}
			states[row.Section] = state
		}
		for _, v := range extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, state) {
			a := v.Content["attributes"].(map[string]any)
			eng, _ := a["engineering"].(map[string]any)
			switch v.Content["entity_type"] {
			case "device":
				key := rackSourceKey{textField(eng, "location.site"), textField(eng, "location.cage"), engineeringName(textField(a, "rack_name"))}
				members[key] = append(members[key], rackSourceMember{name: textField(a, "display_name"), model: textField(a, "model_name")})
			case "physical_connection":
				if row.Section == "Sheet4" && a["endpoint_a"] != nil && a["endpoint_b"] != nil {
					groups[textField(a, "source_group")+"/"+textField(eng, "cable.speed")]++
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := rackSourceArchitecture(members, []string{"gb300"})
	if len(got) != 18 {
		t.Fatalf("recognized %d rack structures, want 18", len(got))
	}
	for _, rack := range got {
		if rack.Conflict || rack.Platform != "gb300" || rack.PlatformBasis != "selected_profile" ||
			rack.ComputeTrays != 18 || rack.SwitchTrays != 9 || rack.PowerShelves != 8 || rack.OOBDevices != 2 {
			t.Fatal(rack)
		}
	}
	trays := 0
	for _, rack := range got {
		for _, member := range members[rackSourceKey{rack.Site, rack.Cage, rack.Rack}] {
			if sourceRackCategory(member) == "compute_tray" {
				trays++
			}
		}
	}
	if trays != 324 {
		t.Fatalf("recognized %d compute trays, want 324", trays)
	}
	want := map[string]int{"OOB-SW-SW-MGMT/1G": 170, "OOB-SW-LF-SPINE/100G": 12, "OOB-CPU HDD SSD-LF-SPINE/100G": 10, "OOB-POWER-SPINE/100G": 8, "OOB-SPINE-BORDER/400G": 16}
	if !reflect.DeepEqual(groups, want) {
		t.Fatalf("OOB groups = %v, want %v", groups, want)
	}
}
