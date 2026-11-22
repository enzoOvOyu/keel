package kickoff

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
	"keel/services/api/internal/platform/aigateway"
)

type sourceUnderstanding struct {
	Start     int                    `json:"start_row"`
	End       int                    `json:"end_row"`
	Samples   int                    `json:"sample_rows"`
	Plan      *skill.EngineeringPlan `json:"plan,omitempty"`
	Result    skill.Result           `json:"result"`
	Failure   string                 `json:"failure_code,omitempty"`
	Followups []skill.Result         `json:"followups,omitempty"`
}

func (s *Service) understandSourceRange(ctx context.Context, j jobs.Job, id uuid.UUID, generation int64, section uuid.UUID, input skill.Input) (sourceUnderstanding, error) {
	var understand func(skill.Input, bool) (sourceUnderstanding, error)
	understand = func(in skill.Input, recoverEvidence bool) (sourceUnderstanding, error) {
		bounds := in.SourceBounds
		subject := uuid.NewSHA1(section, []byte(fmt.Sprintf("%d:%d", bounds.Start, bounds.End)))
		out := sourceUnderstanding{Start: bounds.Start, End: bounds.End, Samples: len(in.Evidence)}
		var state string
		err := s.IAM.Pool.QueryRow(ctx, `SELECT state,result FROM kickoff.engineering_checkpoint
			 WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='understand_range' AND subject_id=$4
			 AND (state IN ('succeeded','split') OR worker_job_id=$5)`,
			id, generation, skill.Version, subject, j.ID).Scan(&state, &out)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return out, err
		}
		if state == "succeeded" || state == "unavailable" {
			return out, nil
		}
		save := func(state string) error {
			tx, err := s.IAM.Pool.Begin(ctx)
			if err != nil {
				return err
			}
			defer tx.Rollback(ctx)
			if err = fence(ctx, tx, j); err != nil {
				return err
			}
			if err = engineeringCheckpoint(ctx, tx, j, id, generation, "understand_range", subject, state, out); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}

		inputBytes := 0
		for _, evidence := range in.Evidence {
			inputBytes += len(evidence.Text)
		}
		split := len(in.Evidence) > 1 && (state == "split" || inputBytes > 52000)
		evidenceFailure := out.Failure == skill.ErrEvidence.Error()
		if !split {
			var err error
			out.Result, out.Plan, err = s.Skill.Understand(ctx, in)
			if err == nil && out.Plan != nil {
				focuses := skill.RecognitionKnowledgeQuestions(in, out.Plan)
				if len(focuses) == 0 {
					if terms := skill.PortKnowledgeFocus(in, out.Plan.UnresolvedPortTerms); len(terms) > 0 {
						focuses = append(focuses, skill.RecognitionKnowledgeFocus{Topic: "port_notation", Terms: terms})
					}
				}
				for _, focus := range focuses {
					targets := make([]skill.EngineeringRegion, 0, len(out.Plan.Regions))
					for _, region := range out.Plan.Regions {
						if len(focus.Regions) == 0 || slices.Contains(focus.Regions, region.Name) {
							targets = append(targets, region)
						}
					}
					if len(targets) == 0 {
						continue
					}
					refinement := in
					refinement.RecognitionFocus = &focus
					refinement.Context = maps.Clone(in.Context)
					focusedBounds := *in.SourceBounds
					focusedBounds.Spans = nil
					refinement.SourceBounds = &focusedBounds
					refinement.Evidence = slices.DeleteFunc(slices.Clone(in.Evidence), func(e skill.Evidence) bool {
						row, ok := e.Locator["row"].(int)
						return !ok || !slices.ContainsFunc(targets, func(region skill.EngineeringRegion) bool {
							return row >= region.Start-2 && row <= region.End
						})
					})
					if len(refinement.Evidence) == 0 {
						continue
					}
					refinement.Context["knowledge_focus"] = map[string]any{"topic": focus.Topic, "terms": focus.Terms, "regions": focus.Regions}
					refinement.Context["current_regions"] = targets
					out.Followups = append(out.Followups, s.refineSourcePlan(ctx, out.Plan, refinement, applyKnowledgeRefinement))
				}
				if refinement, ok := sourceKnowledgeGap(in, out.Plan); ok {
					out.Followups = append(out.Followups, s.refineSourcePlan(ctx, out.Plan, refinement, addGapRegions))
				}
			}
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			if err != nil {
				out.Failure = err.Error()
			}
			var limit *aigateway.ContextLimitError
			if errors.As(err, &limit) {
				slog.Info("kickoff_document_context_limit", "import_id", id, "section", section,
					"start_row", bounds.Start, "end_row", bounds.End, "sample_rows", len(in.Evidence),
					"estimated_input_tokens", limit.Estimated, "available_input_tokens", limit.Available)
			}
			evidenceFailure = errors.Is(err, skill.ErrEvidence)
			split = len(in.Evidence) > 1 && (errors.Is(err, aigateway.ErrContext) || recoverEvidence && evidenceFailure)
		}
		if !split {
			state = "succeeded"
			if out.Failure != "" {
				state = "unavailable"
			}
			if err := save(state); err != nil {
				return out, err
			}
			return out, jobs.ErrYield
		}
		if state != "split" {
			if err := save("split"); err != nil {
				return out, err
			}
		}
		left, right := splitUnderstandingInput(in)
		first, err := understand(left, recoverEvidence && !evidenceFailure)
		if err != nil {
			return out, err
		}
		second, err := understand(right, recoverEvidence && !evidenceFailure)
		if err != nil {
			return out, err
		}
		return mergeUnderstanding(first, second), nil
	}
	return understand(input, true)
}

func (s *Service) refineSourcePlan(ctx context.Context, plan *skill.EngineeringPlan, in skill.Input,
	apply func(*skill.EngineeringPlan, *skill.EngineeringPlan, skill.Input) []string,
) skill.Result {
	local, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	result, revised, err := s.Skill.Understand(local, in)
	if result.Knowledge == nil && revised != nil {
		result.Knowledge = &skill.RetrievalEvidence{Status: "source_only"}
	}
	if audit := result.Knowledge; audit != nil {
		audit.RefinementStatus = "model_output_unavailable"
		if err == nil && revised != nil {
			audit.AppliedRegions = apply(plan, revised, in)
			audit.RefinementStatus = "no_supported_change"
			if len(audit.AppliedRegions) > 0 {
				audit.RefinementStatus = "applied"
			}
		}
	}
	return result
}

func sourceKnowledgeGap(in skill.Input, plan *skill.EngineeringPlan) (skill.Input, bool) {
	var best skill.Input
	bestScore := 0
	headers, _ := in.Context["headers"].([]string)
	native := nativeSourceColumns(headers)
	spans := append(slices.Clone(in.SourceBounds.Spans), in.SourceBounds.OptionalSpans...)
	for _, span := range spans {
		var evidence []skill.Evidence
		var values []string
		missing := map[int]bool{}
		for _, e := range in.Evidence {
			row, _ := e.Locator["row"].(int)
			if row < span.Start || row > span.End {
				continue
			}
			raw, _ := e.Raw.(map[string]any)
			cells, _ := raw["cells"].(map[string]any)
			if len(cells) == 0 {
				continue
			}
			bound := map[int]bool{}
			for _, region := range plan.Regions {
				if row >= region.Start && row <= region.End {
					for _, b := range region.Bindings {
						bound[b.Column] = true
					}
				}
			}
			n := len(values)
			for _, col := range span.Columns {
				value, _ := cells[strconv.Itoa(col)].(string)
				if !bound[col] && !native[col] && sourceValuePresent(value) {
					values = append(values, value)
					missing[col] = true
				}
			}
			if len(values) > n {
				evidence = append(evidence, e)
			}
		}
		if len(missing) == 0 || len(values) <= bestScore {
			continue
		}
		focus, ok := skill.SourceKnowledgeFocus(values)
		technicalHeader := false
		columns := make([]int, 0, len(missing))
		for col := range missing {
			columns = append(columns, col)
			technicalHeader = technicalHeader || col <= len(headers) && sourceTechnicalHeader.MatchString(headers[col-1])
		}
		if !ok && !technicalHeader {
			continue
		}
		slices.Sort(columns)
		bestScore = len(values)
		best = in
		best.Evidence = evidence
		best.Context = maps.Clone(in.Context)
		best.SourceBounds = &skill.SourceBounds{Start: span.Start, End: span.End, Columns: in.SourceBounds.Columns}
		if ok {
			best.RecognitionFocus = &focus
		}
		best.Context["source_gap_followup"] = true
		best.Context["knowledge_focus"] = map[string]any{"topic": focus.Topic, "terms": focus.Terms, "columns": columns, "action": "interpret populated source columns missing from the current plan; copy necessary source proof and preserve known columns"}
		best.Context["source_bounds"] = best.SourceBounds
		best.Context["current_regions"] = slices.DeleteFunc(slices.Clone(plan.Regions), func(region skill.EngineeringRegion) bool {
			return region.Start > span.End || region.End < span.Start
		})
	}
	return best, bestScore > 0
}

func addGapRegions(plan, revised *skill.EngineeringPlan, in skill.Input) []string {
	evidence := make(map[uuid.UUID]skill.Evidence, len(in.Evidence))
	for _, e := range in.Evidence {
		evidence[e.ID] = e
	}
	var applied []string
	for _, region := range revised.Regions {
		if region.Kind == "engineering_evidence" || len(region.Knowledge) != len(region.KnowledgeRefs) ||
			!supportsRegionRefinement(region, evidence) {
			continue
		}
		for i := range plan.Regions {
			current := &plan.Regions[i]
			if current.Name == region.Name && current.Kind == region.Kind && current.Start == region.Start && current.End == region.End {
				if appendSourceBindings(current, region) {
					applied = append(applied, current.Name)
				}
				break
			}
		}
		overlap := slices.ContainsFunc(plan.Regions, func(current skill.EngineeringRegion) bool {
			return region.Start <= current.End && current.Start <= region.End &&
				slices.ContainsFunc(region.Bindings, func(b skill.EngineeringBinding) bool {
					return slices.ContainsFunc(current.Bindings, func(c skill.EngineeringBinding) bool { return b.Column == c.Column })
				})
		})
		if !overlap {
			plan.Regions = append(plan.Regions, region)
			applied = append(applied, region.Name)
		}
	}
	return applied
}

func appendSourceBindings(current *skill.EngineeringRegion, candidate skill.EngineeringRegion) bool {
	changed := false
	for _, binding := range candidate.Bindings {
		if !slices.ContainsFunc(current.Bindings, func(previous skill.EngineeringBinding) bool {
			return previous.Column == binding.Column || previous.Path == binding.Path
		}) {
			current.Bindings = append(current.Bindings, binding)
			changed = true
		}
	}
	if changed {
		current.Knowledge = append(current.Knowledge, candidate.Knowledge...)
		current.ProjectRefs = candidate.ProjectRefs
	}
	return changed
}

func splitUnderstandingInput(in skill.Input) (skill.Input, skill.Input) {
	bounds := in.SourceBounds
	middle := len(in.Evidence) / 2
	// Favor a nearby structural boundary. A balanced median still lets a
	// single large region be partitioned when its samples exceed the window.
	starts := make(map[int]bool, len(bounds.Spans))
	for _, span := range bounds.Spans {
		starts[span.Start] = true
	}
	for _, span := range bounds.OptionalSpans {
		starts[span.Start] = true
	}
	cut, distance := middle, max(1, middle/2)
	end := min(len(in.Evidence), middle+distance+1)
	for i := max(1, middle-distance); i < end; i++ {
		row := in.Evidence[i].Locator["row"].(int)
		delta := max(i-middle, middle-i)
		if starts[row] && delta < distance {
			cut, distance = i, delta
		}
	}
	row := in.Evidence[cut].Locator["row"].(int)
	sliceInput := func(start, end int, evidence []skill.Evidence) skill.Input {
		child := in
		child.Evidence = evidence
		child.Context = maps.Clone(in.Context)
		child.Context["source_bounds"] = map[string]int{"start_row": start, "end_row": end, "columns": bounds.Columns}
		child.Context["data_rows"] = end - start + 1
		child.SourceBounds = &skill.SourceBounds{Start: start, End: end, Columns: bounds.Columns}
		for _, span := range bounds.Spans {
			if span.Start <= end && span.End >= start {
				span.Start, span.End = max(start, span.Start), min(end, span.End)
				child.SourceBounds.Spans = append(child.SourceBounds.Spans, span)
			}
		}
		for _, span := range bounds.OptionalSpans {
			if span.Start <= end && span.End >= start {
				span.Start, span.End = max(start, span.Start), min(end, span.End)
				child.SourceBounds.OptionalSpans = append(child.SourceBounds.OptionalSpans, span)
			}
		}
		return child
	}
	return sliceInput(bounds.Start, row-1, in.Evidence[:cut]), sliceInput(row, bounds.End, in.Evidence[cut:])
}

func mergeUnderstanding(first, second sourceUnderstanding) sourceUnderstanding {
	out := sourceUnderstanding{Start: first.Start, End: second.End, Samples: first.Samples + second.Samples, Result: first.Result, Failure: first.Failure}
	out.Result.Attempts += second.Result.Attempts
	if first.Result.ModelID == uuid.Nil {
		out.Result.ModelID, out.Result.ProviderID = second.Result.ModelID, second.Result.ProviderID
	}
	if out.Failure == "" {
		out.Failure = second.Failure
	}
	for _, part := range []sourceUnderstanding{first, second} {
		if part.Plan != nil {
			if out.Plan == nil {
				out.Plan = &skill.EngineeringPlan{}
			}
			out.Plan.Regions = append(out.Plan.Regions, part.Plan.Regions...)
			out.Plan.Warnings = append(out.Plan.Warnings, part.Plan.Warnings...)
		}
	}
	if out.Plan != nil {
		for _, part := range []sourceUnderstanding{first, second} {
			if part.Plan == nil && part.Failure != "" {
				out.Plan.Warnings = append(out.Plan.Warnings, fmt.Sprintf("rows %d–%d: %s", part.Start, part.End, part.Failure))
			}
		}
	}
	// Each range keeps its own provider envelope in its checkpoint.
	out.Result.Envelope = marsh(map[string]any{"plan": out.Plan})
	return out
}

func applyKnowledgeRefinement(plan, revised *skill.EngineeringPlan, input skill.Input) []string {
	headers, _ := input.Context["headers"].([]string)
	native := nativeSourceColumns(headers)
	evidence := make(map[uuid.UUID]skill.Evidence, len(input.Evidence))
	for _, e := range input.Evidence {
		if e.Kind == "project_file" {
			evidence[e.ID] = e
		}
	}
	var applied []string
	for i, base := range plan.Regions {
		targets := input.RecognitionFocus.Regions
		if len(targets) > 0 && !slices.Contains(targets, base.Name) {
			continue
		}
		for _, candidate := range revised.Regions {
			if base.Name != candidate.Name || base.Start != candidate.Start || base.End != candidate.End ||
				len(candidate.Knowledge) == 0 || len(candidate.Knowledge) != len(candidate.KnowledgeRefs) ||
				!supportsRegionRefinement(candidate, evidence) {
				continue
			}
			if base.Kind != candidate.Kind {
				if slices.ContainsFunc(append(slices.Clone(base.Bindings), candidate.Bindings...), func(b skill.EngineeringBinding) bool { return native[b.Column] }) {
					continue
				}
				plan.Regions[i] = candidate
				applied = append(applied, base.Name)
				break
			}
			changed := false
			for _, binding := range candidate.Bindings {
				column := slices.IndexFunc(base.Bindings, func(b skill.EngineeringBinding) bool { return b.Column == binding.Column })
				if column < 0 && !native[binding.Column] {
					base.Bindings = append(base.Bindings, binding)
					changed = true
				} else if column >= 0 && base.Bindings[column] != binding &&
					(!native[binding.Column] || base.Bindings[column].Path == binding.Path && base.Bindings[column].Unit == "") {
					base.Bindings[column] = binding
					changed = true
				}
			}
			if !changed {
				continue
			}
			base.Knowledge = append(base.Knowledge, candidate.Knowledge...)
			base.ProjectRefs = candidate.ProjectRefs
			plan.Regions[i] = base
			applied = append(applied, base.Name)
			break
		}
	}
	return applied
}

// An official excerpt can explain a field. An in-range source row must still
// contain the minimum engineering fields for a changed interpretation.
func supportsRegionRefinement(region skill.EngineeringRegion, evidence map[uuid.UUID]skill.Evidence) bool {
	if len(region.ProjectRefs) == 0 {
		return false
	}
	supported := false
	for _, ref := range region.ProjectRefs {
		ev, found := evidence[ref]
		row, _ := ev.Locator["row"].(int)
		if !found || row < region.Start-2 || row > region.End {
			return false
		}
		if row < region.Start {
			continue // A nearby header may support the interpretation, alongside a data row.
		}
		raw, _ := ev.Raw.(map[string]any)
		cells, _ := raw["cells"].(map[string]any)
		present := map[string]bool{}
		for _, binding := range region.Bindings {
			value, _ := cells[strconv.Itoa(binding.Column)].(string)
			if sourceBindingValue(ingestion.Cell{Raw: value}, binding.Path) != "" {
				present[binding.Path] = true
			}
		}
		switch region.Kind {
		case "physical_connection":
			supported = supported || (present["endpoint_a.device"] || present["endpoint_a.device_reference"]) && present["endpoint_a.port"] ||
				(present["endpoint_b.device"] || present["endpoint_b.device_reference"]) && present["endpoint_b.port"]
		case "device":
			supported = supported || present["device.name"] && (present["device.model"] || present["device.category"] || present["device.serial_number"])
		case "rack_placement":
			supported = supported || present["location.rack"] && present["location.u_start"] && (present["device.name"] || present["device.serial_number"])
		case "material_summary":
			supported = supported || present["material.model"] && (present["material.quantity"] || present["material.quantity_with_spares"])
		case "interface":
			supported = supported || present["device.name"] && present["interface.name"]
		default:
			supported = supported || len(present) > 0
		}
	}
	return supported
}
