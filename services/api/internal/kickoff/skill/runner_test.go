package skill

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"os"
	"strings"
	"testing"
	"time"
)

type gatewayFunc func(context.Context, Request) (Response, error)

func (f gatewayFunc) GenerateStructured(c context.Context, r Request) (Response, error) {
	return f(c, r)
}
func TestRunnerBoundary(t *testing.T) {
	imp, project, source, ev := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	input := Input{ImportID: imp, ProjectID: project, SourceID: source, Task: "document_semantics", Authorized: true, AIAllowed: true, Attributes: map[string]any{"display_name": map[string]any{"type": "string"}}, EntityTypes: []string{"asset"}, Evidence: []Evidence{{ID: ev, ImportID: imp, ProjectID: project, SourceID: source, Kind: "project_file", Text: "gpu-01 password=hidden\n-----BEGIN PRIVATE KEY-----secret-----END PRIVATE KEY-----", Locator: map[string]any{"page": 1}}}}
	valid := func() map[string]any {
		return map[string]any{"candidates": []any{map[string]any{"entity_type": "asset", "attributes": map[string]any{"display_name": "gpu-01"}, "field_evidence": []any{map[string]any{"field_path": "display_name", "source_kind": "project_file", "project_evidence_ref": ev.String()}}, "unresolved_fields": []string{}, "warnings": []string{}}}, "warnings": []string{}}
	}
	for _, test := range []struct {
		name    string
		change  func(map[string]any)
		invalid bool
	}{
		{"valid", func(map[string]any) {}, false},
		{"model_authority_uuid", func(v map[string]any) { v["project_id"] = project.String() }, true},
		{"unknown_attribute", func(v map[string]any) {
			v["candidates"].([]any)[0].(map[string]any)["attributes"].(map[string]any)["invented_gpu_uuid"] = "x"
		}, true},
		{"unsupported_relation", func(v map[string]any) {
			v["candidates"].([]any)[0].(map[string]any)["relationships"] = []any{map[string]any{"type": "gpu_attached_to"}}
		}, true},
		{"fabricated_evidence", func(v map[string]any) {
			v["candidates"].([]any)[0].(map[string]any)["field_evidence"].([]any)[0].(map[string]any)["project_evidence_ref"] = uuid.NewString()
		}, true},
		{"missing_evidence", func(v map[string]any) { v["candidates"].([]any)[0].(map[string]any)["field_evidence"] = []any{} }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			r := Runner{Gateway: gatewayFunc(func(ctx context.Context, req Request) (Response, error) {
				calls++
				if strings.Contains(string(req.Context), "hidden") || strings.Contains(string(req.Context), "PRIVATE KEY-----") {
					t.Fatal("secret escaped")
				}
				v := valid()
				test.change(v)
				return Response{JSON: marshal(v)}, nil
			})}
			result, e := r.Run(context.Background(), input)
			if test.invalid {
				if e == nil || len(result.Envelope) > 0 {
					t.Fatal("invalid output accepted")
				}
				if calls > 2 {
					t.Fatal("unbounded repair")
				}
			} else {
				if e != nil {
					t.Fatal(e)
				}
				var out map[string]any
				json.Unmarshal(result.Envelope, &out)
				if out["project_id"] != project.String() || out["skill_version"] != Version {
					t.Fatal(out)
				}
			}
		})
	}
	t.Run("repair_once", func(t *testing.T) {
		calls := 0
		r := Runner{Gateway: gatewayFunc(func(_ context.Context, req Request) (Response, error) {
			calls++
			if calls == 1 {
				return Response{JSON: []byte("{broken")}, nil
			}
			if !req.Repair {
				t.Fatal("repair marker absent")
			}
			return Response{JSON: marshal(valid())}, nil
		})}
		out, e := r.Run(context.Background(), input)
		if e != nil || out.Attempts != 2 {
			t.Fatal(e, out)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		r := Runner{Timeout: time.Millisecond, Gateway: gatewayFunc(func(ctx context.Context, _ Request) (Response, error) { <-ctx.Done(); return Response{}, ctx.Err() })}
		_, e := r.Run(context.Background(), input)
		if !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
	})
	t.Run("disabled_zero_calls", func(t *testing.T) {
		in := input
		in.AIAllowed = false
		r := Runner{Gateway: gatewayFunc(func(context.Context, Request) (Response, error) {
			t.Fatal("external call when disabled")
			return Response{}, nil
		})}
		_, e := r.Run(context.Background(), in)
		if !errors.Is(e, ErrDisabled) {
			t.Fatal(e)
		}
	})
	t.Run("cross_project_evidence", func(t *testing.T) {
		in := input
		in.Evidence = append([]Evidence(nil), input.Evidence...)
		in.Evidence[0].ProjectID = uuid.New()
		r := Runner{Gateway: gatewayFunc(func(context.Context, Request) (Response, error) {
			t.Fatal("cross-project data sent")
			return Response{}, nil
		})}
		_, e := r.Run(context.Background(), in)
		if !errors.Is(e, ErrEvidence) {
			t.Fatal(e)
		}
	})
}
func TestSchemaMatchesAuthority(t *testing.T) {
	b, e := os.ReadFile("../../../../../keel-v2-master-spec/05-kickoff/schemas/extraction-candidate.schema.json")
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(b, schemaBytes) {
		t.Fatal("skill schema drift: update embedded authoritative schema")
	}
}

func TestCredentialRedaction(t *testing.T) {
	for _, text := range []string{`Authorization: Bearer do-not-send`, `{"api_key":"do-not-send"}`, "password=do-not-send"} {
		if strings.Contains(redact(text), "do-not-send") {
			t.Fatal("credential not redacted")
		}
	}
}
