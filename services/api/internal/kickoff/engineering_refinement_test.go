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
