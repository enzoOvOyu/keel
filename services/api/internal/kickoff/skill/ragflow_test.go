package skill

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/ragflow"
)

type retrieveFunc func(context.Context, ragflow.Query) (ragflow.Result, error)

func (f retrieveFunc) Retrieve(ctx context.Context, q ragflow.Query) (ragflow.Result, error) {
	return f(ctx, q)
}

func TestRecognitionRAGDisclosesActualUseAndFallsBack(t *testing.T) {
	for _, mode := range []string{"used", "unavailable", "context_limit"} {
		t.Run(mode, func(t *testing.T) {
			project, doc, imp, evidence := uuid.New(), uuid.New(), uuid.New(), uuid.New()
			const manual = "NVIDIA reference chunk: OSFP port label"
			in := Input{ProjectID: project, SourceID: doc, ImportID: imp, Task: "cross_file_resolution", Authorized: true, AIAllowed: true,
				EquipmentProfiles: []string{"b300"}, EntityTypes: []string{"engineering_role"},
				Attributes: map[string]any{"role": map[string]any{"type": "string"}},
				Context:    map[string]any{"needs_network_identity_knowledge": true},
				Evidence:   []Evidence{{ProjectID: project, SourceID: doc, ImportID: imp, ID: evidence, Kind: "project_file", Text: "private-host-009 SN5610 RoCE", Locator: map[string]any{"sheet": "Links", "cell_range": "B2"}}}}
			calls := 0
			runner := Runner{
				Retriever: retrieveFunc(func(_ context.Context, q ragflow.Query) (ragflow.Result, error) {
					if !strings.Contains(strings.ToUpper(q.Question), "B300") || !strings.Contains(q.Question, "SN5610") || strings.Contains(q.Question, "private-host") {
						t.Fatalf("retrieval inputs: %+v", q)
					}
					if mode == "unavailable" {
						return ragflow.Result{}, ragflow.ErrUnavailable
					}
					return ragflow.Result{ID: uuid.New(), Chunks: []ragflow.Chunk{{ID: "c1", DatasetID: "d", DocumentID: "doc", Title: "Manual", Text: manual}}}, nil
				}),
				Gateway: gatewayFunc(func(_ context.Context, req Request) (Response, error) {
					calls++
					hasChunk := strings.Contains(string(req.Context), manual)
					if hasChunk != (mode == "used" || mode == "context_limit" && calls == 1) {
						t.Fatalf("provider payload mismatch, mode %s call %d", mode, calls)
					}
					if mode == "context_limit" && calls == 1 {
						return Response{}, aigateway.ErrContext
					}
					return Response{JSON: []byte(fmt.Sprintf(`{"candidates":[{"entity_type":"engineering_role","attributes":{"role":"leaf"},"field_evidence":[{"field_path":"role","source_kind":"project_file","project_evidence_ref":%q}],"unresolved_fields":[],"warnings":[]}],"warnings":[]}`, evidence.String())), Tokens: 19}, nil
				}),
			}
			result, err := runner.Run(context.Background(), in)
			want := map[string]string{"used": "retrieved", "unavailable": "degraded", "context_limit": "context_limit"}[mode]
			if err != nil || result.Knowledge == nil || result.Knowledge.Status != want || result.Knowledge.ProviderTokens != 19 {
				t.Fatalf("result %+v %v", result, err)
			}
		})
	}
}
