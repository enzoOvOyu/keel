package skill

import (
	"context"
	"encoding/json"
	"keel/services/api/internal/platform/aigateway"
	"slices"
	"testing"
)

func TestArchitectureDocumentRetainsEveryPageWhenInputWindowIsSmall(t *testing.T) {
	var calls []int
	runner := EngineeringSkillRunner{Gateway: gatewayFunc(func(_ context.Context, r Request) (Response, error) {
		var input struct {
			Pages []ArchitecturePage `json:"pages"`
		}
		if err := json.Unmarshal(r.Context, &input); err != nil {
			t.Fatal(err)
		}
		if len(input.Pages) > 1 {
			return Response{}, &aigateway.ContextLimitError{Estimated: 1200, Available: 1000}
		}
		page := input.Pages[0]
		calls = append(calls, page.Page)
		data, _ := json.Marshal(map[string]any{"pages": []CompiledPage{{Page: page.Page, Rules: []DocumentRule{{Anchor: page.Text}}}}})
		return Response{JSON: data}, nil
	})}
	out, err := runner.CompileArchitecturePages(context.Background(), Request{}, "approved index", []ArchitecturePage{{2, "copper"}, {3, "optical"}, {4, "control"}})
	if err != nil || len(out) != 3 || !slices.Equal(calls, []int{2, 3, 4}) {
		t.Fatalf("pages %v, calls %v, error %v", out, calls, err)
	}
	for _, page := range out {
		if len(page.Rules) != 1 {
			t.Errorf("lost rule on page %d", page.Page)
		}
	}
}

func TestApprovedLaneColumnsBindExactPrintedCells(t *testing.T) {
	table := SourceLaneTable{
		Pages:   []int{11},
		Columns: map[string]string{"rail": "R", "plane": "P", "cage": "OSFP", "lane": "CH", "mpo": "MPO", "gpu": "GPU", "cx9": "NIC"},
	}
	src := map[int]string{11: "| GPU | NIC | OSFP | MPO | CH | P | R |\n|---|---|---|---|---|---|---|\n| 2 | 3 | 1 | 1 | 4 | 2 | 1 |\n| 2 | 8 | 7 | 7 | 1 | 1 | 1 |"}
	rows, err := readSourceLaneTable(table, src, 2, 1)
	if err != nil || len(rows) != 2 || rows[0].Plane != 1 || rows[0].Cx9 != 8 || rows[1].Lane != 4 {
		t.Fatalf("source mapping: %+v %v", rows, err)
	}
	if _, err := readSourceLaneTable(table, src, 3, 1); err == nil {
		t.Fatal("missing table rows were accepted")
	}
}

func TestConvergedAttachmentMetricsRequireSourceUnits(t *testing.T) {
	p := []CompiledPage{{Page: 48, Rules: []DocumentRule{
		{Strength: "requirement", Anchor: "8x400 Gbps Links per chassis"},
		{Strength: "requirement", Anchor: "16TB usable capacity/GPU"},
		{Strength: "requirement", Anchor: "At least 32Gbps sustained I/O throughput per GPU"},
		{Strength: "requirement", Anchor: "up to 32 CMX chassis per SU"},
	}}}
	spec := ConvergedAttachment{Page: 48, LinksPerChassis: 8, LinkGbps: 400, UsableTBPerGPU: 16, SustainedGbpsPerGPU: 32, MaxChassisPerUnit: 32}
	if !attachmentMetricsSupported(spec, p) {
		t.Fatal("documented dimensions rejected")
	}
	spec.SustainedGbpsPerGPU = 400
	if attachmentMetricsSupported(spec, p) {
		t.Fatal("network line rate accepted as sustained IO")
	}
}
