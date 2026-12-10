package skill

import (
	"context"
	_ "embed"
	"encoding/json"
)

const BOMVersion = "kickoff-bom-v3"

//go:embed bom/SKILL.md
var bomPrompt string

var bomSchema = json.RawMessage(`{
 "type":"object","additionalProperties":false,"required":["items"],
 "properties":{"items":{"type":"array","maxItems":16,"items":{
  "type":"object","additionalProperties":false,
  "required":["row","model_column","part_column","quantity_column","standard_length_m_column","designation","type","type_evidence","role","role_evidence","service_label","service_evidence"],
  "properties":{
   "row":{"type":"integer","minimum":1},
   "model_column":{"type":"integer","minimum":0,"maximum":200},
   "part_column":{"type":"integer","minimum":0,"maximum":200},
   "standard_length_m_column":{"type":"integer","minimum":0,"maximum":200},
   "quantity_column":{"type":"integer","minimum":0,"maximum":200},
   "designation":{"type":"string","maxLength":200},
   "type":{"enum":["","server","switch","storage","rack_scale_system","cable","optic"]},
   "type_evidence":{"$ref":"#/$defs/cell"},
   "role":{"enum":["","gpu_compute","cpu_compute","leaf","spine","super_spine","management_switch","management_server","storage_switch","storage_server","storage_backend_switch","oob_switch","oob_aggregation"]},
   "role_evidence":{"$ref":"#/$defs/cell"},
   "service_label":{"type":"string","maxLength":100},
   "service_evidence":{"$ref":"#/$defs/cell"}
  }
 }}},
 "$defs":{"cell":{"type":"object","additionalProperties":false,"required":["row","column"],"properties":{"row":{"type":"integer","minimum":0},"column":{"type":"integer","minimum":0,"maximum":200}}}}
}`)

type BOMCellRef struct {
	Row    int `json:"row"`
	Column int `json:"column"`
}

type BOMLine struct {
	Row                  int        `json:"row"`
	ModelColumn          int        `json:"model_column"`
	PartColumn           int        `json:"part_column"`
	StandardLengthColumn int        `json:"standard_length_m_column"`
	QuantityColumn       int        `json:"quantity_column"`
	Designation          string     `json:"designation"`
	Type                 string     `json:"type"`
	TypeEvidence         BOMCellRef `json:"type_evidence"`
	Role                 string     `json:"role"`
	RoleEvidence         BOMCellRef `json:"role_evidence"`
	ServiceLabel         string     `json:"service_label"`
	ServiceEvidence      BOMCellRef `json:"service_evidence"`
}

type BOMRow struct {
	Number int            `json:"row"`
	Cells  map[int]string `json:"cells"`
}

type BOMBlock struct {
	Sheet string   `json:"sheet"`
	First int      `json:"first_target_row"`
	Rows  []BOMRow `json:"rows"`
}

func (r EngineeringSkillRunner) InterpretBOM(ctx context.Context, req Request, category string, block BOMBlock) ([]BOMLine, error) {
	if r.Gateway == nil {
		return nil, ErrDisabled
	}
	req.Task = "kickoff.customer_bom"
	req.Prompt = bomPrompt + "\nColumn keys are one-based physical indexes. Use zero for an absent column and {row:0,column:0} for absent evidence. If there is a Part Number and the product name is generic, prefer the part number."
	req.PromptVersion, req.SkillVersion, req.SchemaVersion = BOMVersion, BOMVersion, "3"
	req.MaxOutputTokens = 3200
	req.Schema = bomSchema
	req.Context = marshal(map[string]any{"category": category, "workbook_block": block})
	reply, err := r.Gateway.GenerateStructured(ctx, req)
	if err != nil {
		return nil, err
	}
	var result struct {
		Items []BOMLine `json:"items"`
	}
	if err := json.Unmarshal(reply.JSON, &result); err != nil {
		return nil, ErrInvalid
	}
	return result.Items, nil
}
