package skill

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

type BoundFabricProgram struct {
	Model  uuid.UUID
	Source uuid.UUID
	Clause uuid.UUID
	URL    string
	Rule   ConvergedRule
}

// Compile only explicitly dimensioned, multi-partition fabrics. The reusable
// operators are dedicated leaves, shared spines and independently grouped cores.
func (r EngineeringSkillRunner) CompileConvergedProgram(ctx context.Context, req Request, pages []CompiledPage, digest string) (*ConvergedRule, error) {
	for _, h := range hardwareReferences {
		if h.Document != nil && h.Document.SHA256 == digest && h.Fabric != nil {
			return h.Fabric, nil
		}
	}
	var applicable []CompiledPage
	for _, p := range pages {
		if slices.ContainsFunc(p.Rules, func(r DocumentRule) bool { return r.Domain == "inband" || r.Domain == "storage" }) {
			applicable = append(applicable, p)
		}
	}
	if len(applicable) == 0 {
		return nil, nil
	}
	req.Task = "kickoff.architecture_document"
	req.OperationID = uuid.New()
	req.PromptVersion = "partition-program-v1"
	req.SkillVersion = req.PromptVersion
	req.SchemaVersion = "1.0.0"
	req.Prompt = "From the supplied approved page rules compile a converged rack-based fabric only when the document specifies all partition roles, scale bands, topology tiers and shared groups. Use compute_inband, hps and control only when the corresponding functions are explicit. A two-tier design has a common spine, a three-tier design has independently grouped common cores. Retain a contiguous anchor from the provided page's evidence. Do not generalize an example, infer missing boundaries or convert a server-scale design to racks. Return no program if the operators do not apply."
	req.Schema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["programs"],"properties":{"programs":{"type":"array","maxItems":1,"items":{"type":"object","additionalProperties":false,"required":["page","anchor","racks_per_unit","partitions","bands"],"properties":{"page":{"type":"integer","minimum":1},"anchor":{"type":"string"},"racks_per_unit":{"type":"integer","minimum":1},"partitions":{"type":"array","items":{"enum":["compute_inband","hps","control"]}},"bands":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["min_units","max_units","tiers","shared","groups"],"properties":{"min_units":{"type":"integer","minimum":1},"max_units":{"type":"integer","minimum":1},"tiers":{"enum":[2,3]},"shared":{"enum":["spine","core"]},"groups":{"type":"integer","minimum":1}}}}}}}}}`)
	req.Context = marshal(map[string]any{"pages": applicable})
	resp, err := r.Gateway.GenerateStructured(ctx, req)
	if err != nil {
		return nil, err
	}
	var out struct {
		Programs []ConvergedRule `json:"programs"`
	}
	if err = json.Unmarshal(resp.JSON, &out); err != nil {
		return nil, err
	}
	if len(out.Programs) == 0 {
		return nil, nil
	}
	v := out.Programs[0]
	authorized := slices.ContainsFunc(applicable, func(p CompiledPage) bool {
		return p.Page == v.Page && slices.ContainsFunc(p.Rules, func(r DocumentRule) bool {
			return r.Strength != "example" && v.Anchor != "" && strings.Contains(strings.ToLower(r.Statement+" "+r.Anchor), strings.ToLower(v.Anchor))
		})
	})
	if !authorized || !v.valid() {
		return nil, fmt.Errorf("converged fabric on page %d has no applicable anchor or scale bands", v.Page)
	}
	return &v, nil
}
func (r ConvergedRule) valid() bool {
	if r.RacksPerUnit < 1 || r.Page < 1 || len(r.Partitions) == 0 || len(r.Bands) == 0 {
		return false
	}
	end := 0
	for _, b := range r.Bands {
		if b.Min <= end || b.Max < b.Min || b.Groups < 1 || !(b.Tiers == 2 && b.Shared == "spine" || b.Tiers == 3 && b.Shared == "core") {
			return false
		}
		end = b.Max
	}
	return true
}
