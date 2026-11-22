package kickoff

import (
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/skill"
)

func TestKnowledgeRefinementChangesOnlyEvidenceBackedLocalRegion(t *testing.T) {
	projectRef, knowledgeRef := uuid.New(), uuid.New()
	base := skill.EngineeringRegion{Name: "side-table", Kind: "material_summary", Start: 8, End: 13,
		Bindings: []skill.EngineeringBinding{{Column: 6, Path: "material.model"}}}
	revised := skill.EngineeringRegion{Name: base.Name, Kind: "rack_placement", Start: 8, End: 13,
		Bindings: []skill.EngineeringBinding{
			{Column: 6, Path: "device.name"}, {Column: 7, Path: "location.rack"}, {Column: 8, Path: "location.u_start"},
		},
		ProjectRefs: []uuid.UUID{projectRef}, KnowledgeRefs: []uuid.UUID{knowledgeRef}, Knowledge: []skill.RegionKnowledge{{Ref: knowledgeRef}},
	}
	input := skill.Input{
		Context:          map[string]any{"headers": []string{"A设备名", "A设备端口", "B设备名", "B设备端口"}},
		RecognitionFocus: &skill.RecognitionKnowledgeFocus{Regions: []string{base.Name}},
		Evidence: []skill.Evidence{{ID: projectRef, Kind: "project_file", Locator: map[string]any{"row": 10},
			Raw: map[string]any{"cells": map[string]any{"6": "server12", "7": "A06", "8": "22"}},
		}},
	}
	tests := []struct {
		name string
		edit func(*skill.EngineeringRegion, *skill.EngineeringRegion)
		want bool
	}{
		{"scoped", func(_, _ *skill.EngineeringRegion) {}, true},
		{"unrecognized evidence ref", func(_ *skill.EngineeringRegion, r *skill.EngineeringRegion) { r.ProjectRefs = []uuid.UUID{uuid.New()} }, false},
		{"missing knowledge citation", func(_ *skill.EngineeringRegion, r *skill.EngineeringRegion) { r.Knowledge = nil }, false},
		{"changes native table", func(b *skill.EngineeringRegion, _ *skill.EngineeringRegion) {
			b.Bindings = []skill.EngineeringBinding{{Column: 1, Path: "endpoint_a.device"}}
		}, false},
		{"different range", func(_ *skill.EngineeringRegion, r *skill.EngineeringRegion) { r.End++ }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, r := base, revised
			tt.edit(&b, &r)
			plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{b}}
			got := applyKnowledgeRefinement(&plan, &skill.EngineeringPlan{Regions: []skill.EngineeringRegion{r}}, input)
			if (len(got) > 0) != tt.want || (plan.Regions[0].Kind == "rack_placement") != tt.want {
				t.Fatalf("regions %v, applied %v", plan.Regions, got)
			}
		})
	}
}

func TestWorkbookNativeReferenceTableDoesNotSuppressAdjacentRegion(t *testing.T) {
	row := ingestion.Row{Number: 8, Headers: []string{"点位", "地图行", "地图列", "", "", ""},
		Cells: []ingestion.Cell{{Raw: "A21"}, {Raw: "4"}, {Raw: "2"}, {}, {Raw: "PDU-7"}, {Raw: "A21"}}}
	if index := indexEngineeringRows([]ingestion.Row{row}); len(index.Uncovered) != 1 {
		t.Fatalf("adjacent table not sampled: %+v", index)
	}
	region := skill.EngineeringRegion{Name: "adjacent", Kind: "engineering_evidence", Start: 8, End: 8,
		Bindings: []skill.EngineeringBinding{{Column: 5, Path: "power.device_label"}, {Column: 6, Path: "location.rack"}}}
	got := extractEngineering(row, uuid.New(), skill.EngineeringPlan{Regions: []skill.EngineeringRegion{region}}, nil)
	if len(got) != 2 {
		t.Fatalf("got %d records, want both column bands", len(got))
	}
}

func TestUnmappedTableRecoveryRequiresOriginalCells(t *testing.T) {
	projectRef, knowledgeRef := uuid.New(), uuid.New()
	in := skill.Input{
		Context: map[string]any{},
		SourceBounds: &skill.SourceBounds{Start: 10, End: 12, Columns: 6, Spans: []skill.SourceSpan{
			{Start: 10, End: 12, Columns: []int{1, 2, 3, 4, 5, 6}, Width: 6},
		}},
		Evidence: []skill.Evidence{{ID: projectRef, Kind: "project_file", Locator: map[string]any{"row": 10},
			Raw: map[string]any{"cells": map[string]any{"1": "dgx3", "2": "H200", "3": "r1", "4": "swp7", "5": "q4", "6": "swp1"}},
		}},
	}
	native := skill.EngineeringRegion{Name: "inventory", Kind: "device", Start: 10, End: 12,
		Bindings: []skill.EngineeringBinding{{Column: 1, Path: "device.name"}, {Column: 2, Path: "device.model"}}}
	plan := skill.EngineeringPlan{Regions: []skill.EngineeringRegion{native}}
	local, ok := sourceKnowledgeGap(in, &plan)
	if !ok || local.RecognitionFocus.Topic != "port_notation" || len(local.Evidence) != 1 {
		t.Fatalf("expected a local port notation follow-up, got %+v", local.RecognitionFocus)
	}
	link := skill.EngineeringRegion{Name: "link", Kind: "physical_connection", Start: 10, End: 12,
		Bindings: []skill.EngineeringBinding{
			{Column: 3, Path: "endpoint_a.device"}, {Column: 4, Path: "endpoint_a.port"},
			{Column: 5, Path: "endpoint_b.device"}, {Column: 6, Path: "endpoint_b.port"},
		},
		ProjectRefs: []uuid.UUID{projectRef}, KnowledgeRefs: []uuid.UUID{knowledgeRef}, Knowledge: []skill.RegionKnowledge{{Ref: knowledgeRef}},
	}
	overlap := link
	overlap.Bindings = []skill.EngineeringBinding{{Column: 1, Path: "endpoint_a.device"}, {Column: 4, Path: "endpoint_a.port"}}
	if got := addGapRegions(&plan, &skill.EngineeringPlan{Regions: []skill.EngineeringRegion{overlap, link}}, local); len(got) != 1 || len(plan.Regions) != 2 {
		t.Fatalf("only append the independently supported region, got %v", got)
	}
	link.ProjectRefs = []uuid.UUID{uuid.New()}
	if supportsRegionRefinement(link, map[uuid.UUID]skill.Evidence{projectRef: in.Evidence[0]}) {
		t.Fatal("unsupported project reference accepted")
	}
}

func TestWorkbookSeparatesExplicitSpareFromConfirmedConnection(t *testing.T) {
	row := ingestion.Row{Number: 8, Headers: []string{"A设备名", "A设备端口", "B设备名", "B设备端口", "端接状态", "备注"},
		Cells: []ingestion.Cell{{Raw: "leaf1"}, {Raw: "swp1"}, {Raw: "gpu1"}, {Raw: "eth1"}, {Raw: "备线"}, {Raw: "等待货期"}}}
	got := extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(got) != 1 || got[0].Content["entity_type"] != "engineering_evidence" || got[0].Issue != "SOURCE_CONTEXT_REFERENCE" {
		t.Fatalf("spare line: %+v", got)
	}
	row.Cells[4].Raw = "已规划"
	got = extractEngineering(row, uuid.New(), skill.EngineeringPlan{}, nil)
	if len(got) != 1 || got[0].Content["entity_type"] != "physical_connection" || got[0].State != "suggested" {
		t.Fatalf("confirmed plan with unrelated note: %+v", got)
	}
}
