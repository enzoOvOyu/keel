package skill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

// SuggestMapping uses the same candidate envelope as other Skill tasks. It never
// saves a profile or creates asset candidates from a few representative rows.
func (r Runner) SuggestMapping(ctx context.Context, in Input, columns, targets []string) (Result, *c.KickoffMappingSuggestion, error) {
	in.Task = "document_semantics"
	in.RequiresKnowledge = false
	in.EntityTypes = []string{"field_mapping"}
	in.MaxCandidates = min(len(columns), 200)
	in.Attributes = map[string]any{
		"source_column":     map[string]any{"type": "string", "enum": columns},
		"target_field_path": map[string]any{"type": "string", "enum": targets},
		"intent":            map[string]any{"type": "string", "enum": []string{"asset_inventory", "rack_placement", "physical_connectivity", "hardware_inventory", "ip_plan", "provisioning_target", "power_plan"}},
		"normalizer":        map[string]any{"type": "string", "enum": []string{"identity", "trim", "integer", "decimal", "unit", "enum"}},
		"source_unit":       map[string]any{"type": "string"},
		"target_unit":       map[string]any{"type": "string"},
		"enum_map":          map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
	}
	regionProperties := map[string]any{"sheet": map[string]any{"type": "string"}}
	for _, key := range []string{"header_start", "header_end", "data_start", "data_end", "column_start", "column_end"} {
		regionProperties[key] = map[string]any{"type": "integer", "minimum": 1, "maximum": 100001}
	}
	in.Attributes["source_region"] = map[string]any{"type": "object", "additionalProperties": false, "properties": regionProperties, "required": []string{"sheet", "header_start", "header_end", "data_start", "data_end", "column_start", "column_end"}}

	result, err := r.Run(ctx, in)
	if err != nil {
		return result, nil, err
	}
	var envelope struct {
		Candidates []struct {
			Attributes struct {
				c.KickoffMappingField
				Intent       c.KickoffIntent        `json:"intent"`
				SourceRegion *c.KickoffSourceRegion `json:"source_region"`
			} `json:"attributes"`
			Evidence []struct {
				Ref *uuid.UUID `json:"project_evidence_ref"`
			} `json:"field_evidence"`
			Warnings   []string `json:"warnings"`
			Unresolved []string `json:"unresolved_fields"`
		} `json:"candidates"`
		Warnings []string `json:"warnings"`
	}
	if err = json.Unmarshal(result.Envelope, &envelope); err != nil {
		return result, nil, err
	}
	suggestion := &c.KickoffMappingSuggestion{Fields: []c.KickoffMappingField{}, EvidenceRefs: []uuid.UUID{}, Warnings: envelope.Warnings, SkillVersion: Version}
	seen := map[string]bool{}
	refs := map[uuid.UUID]bool{}
	evidenceColumns := map[uuid.UUID]string{}
	evidencePositions := map[uuid.UUID]int{}
	for _, ev := range in.Evidence {
		if ev.Kind == "project_file" {
			evidenceColumns[ev.ID] = ev.Column
			evidencePositions[ev.ID] = ev.ColumnIndex
		}
	}
	for _, candidate := range envelope.Candidates {
		f := candidate.Attributes.KickoffMappingField
		region := candidate.Attributes.SourceRegion
		if region != nil {
			region.SourceDocumentId = in.SourceID
			if region.HeaderEnd < region.HeaderStart || region.DataStart <= region.HeaderEnd || region.DataEnd < region.DataStart || region.ColumnEnd < region.ColumnStart || region.ColumnEnd > 200 {
				return result, nil, ErrInvalid
			}
			if suggestion.SourceRegion != nil && string(marshal(suggestion.SourceRegion)) != string(marshal(region)) {
				return result, nil, errors.New("MIXED_REGION_REQUIRES_REVIEW")
			}
			suggestion.SourceRegion = region
		}
		if f.SourceColumn == "" || f.TargetFieldPath == "" || !f.Normalizer.Valid() || !candidate.Attributes.Intent.Valid() || seen[f.SourceColumn] {
			return result, nil, ErrInvalid
		}
		if suggestion.Intent != "" && suggestion.Intent != candidate.Attributes.Intent {
			return result, nil, errors.New("MIXED_REGION_REQUIRES_REVIEW")
		}
		if f.Normalizer == "unit" && (f.SourceUnit == nil || f.TargetUnit == nil) {
			return result, nil, ErrInvalid
		}
		if f.Normalizer == "enum" && (f.EnumMap == nil || len(*f.EnumMap) == 0) {
			return result, nil, ErrInvalid
		}
		matchingSource := false
		for _, ev := range candidate.Evidence {
			if ev.Ref != nil && (evidenceColumns[*ev.Ref] == f.SourceColumn || (evidencePositions[*ev.Ref] > 0 && fmt.Sprintf("column_%d", evidencePositions[*ev.Ref]) == f.SourceColumn)) {
				matchingSource = true
			}
		}
		if !matchingSource {
			return result, nil, ErrEvidence
		}
		// A guessed unit must not turn a length into an apparently precise engineering fact.
		canonicalUnit := map[string]string{"length_mm": "mm", "power_w": "W"}[f.TargetFieldPath]
		if canonicalUnit != "" {
			unit := canonicalUnit
			if f.Normalizer == "unit" {
				unit = *f.SourceUnit
				if *f.TargetUnit != canonicalUnit {
					return result, nil, ErrInvalid
				}
			}
			if !regexp.MustCompile(`(?i)(?:^|[\s(_/])` + regexp.QuoteMeta(unit) + `(?:$|[\s)])`).MatchString(f.SourceColumn) {
				suggestion.Warnings = append(suggestion.Warnings, "UNIT_REQUIRES_CONFIRMATION: "+f.SourceColumn)
				continue
			}
		}
		suggestion.Intent = candidate.Attributes.Intent
		seen[f.SourceColumn] = true
		suggestion.Fields = append(suggestion.Fields, f)
		suggestion.Warnings = append(suggestion.Warnings, candidate.Unresolved...)
		for _, ev := range candidate.Evidence {
			if ev.Ref != nil {
				refs[*ev.Ref] = true
			}
		}
	}
	if len(suggestion.Fields) == 0 {
		return result, nil, errors.New("MAPPING_UNRESOLVED")
	}
	for ref := range refs {
		suggestion.EvidenceRefs = append(suggestion.EvidenceRefs, ref)
	}
	sort.Slice(suggestion.EvidenceRefs, func(i, j int) bool { return suggestion.EvidenceRefs[i].String() < suggestion.EvidenceRefs[j].String() })
	return result, suggestion, nil
}
