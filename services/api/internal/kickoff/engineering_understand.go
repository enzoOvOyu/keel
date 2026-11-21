package kickoff

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

		split := state == "split" || len(in.Evidence) > 32
		evidenceFailure := out.Failure == skill.ErrEvidence.Error()
		if !split {
			var err error
			out.Result, out.Plan, err = s.Skill.Understand(ctx, in)
			if err == nil && out.Plan != nil && s.Skill.Retriever != nil {
				focuses := skill.RecognitionKnowledgeQuestions(in, out.Plan)
				if len(focuses) == 0 {
					if terms := skill.PortKnowledgeFocus(in, out.Plan.UnresolvedPortTerms); len(terms) > 0 {
						focuses = append(focuses, skill.RecognitionKnowledgeFocus{Topic: "port_notation", Terms: terms})
					}
				}
				for _, focus := range focuses {
					refinement := in
					refinement.RecognitionFocus = &focus
					refinement.Context = maps.Clone(in.Context)
					focusedBounds := *in.SourceBounds
					focusedBounds.Spans = nil
					refinement.SourceBounds = &focusedBounds
					refinement.Context["knowledge_focus"] = map[string]any{"topic": focus.Topic, "terms": focus.Terms, "regions": focus.Regions}
					refinement.Context["current_regions"] = out.Plan.Regions
					local, cancel := context.WithTimeout(ctx, 25*time.Second)
					result, revised, followupErr := s.Skill.Understand(local, refinement)
					cancel()
					out.Followups = append(out.Followups, result)
					if followupErr == nil && revised != nil && result.Knowledge != nil && result.Knowledge.Status == "retrieved" {
						applyKnowledgeRefinement(out.Plan, revised, focus.Regions)
					}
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

func splitUnderstandingInput(in skill.Input) (skill.Input, skill.Input) {
	bounds := in.SourceBounds
	middle := len(in.Evidence) / 2
	// Favor a nearby structural boundary. A balanced median still lets a
	// single large region be partitioned when its samples exceed the window.
	starts := make(map[int]bool, len(bounds.Spans))
	for _, span := range bounds.Spans {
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

// Local knowledge can refine the interpretation of a known region. Adding or
// deleting an unrelated region would require a separate structure pass.
func applyKnowledgeRefinement(plan, revised *skill.EngineeringPlan, targets []string) {
	for i, base := range plan.Regions {
		if len(targets) > 0 && !slices.Contains(targets, base.Name) {
			continue
		}
		for _, candidate := range revised.Regions {
			if base.Name != candidate.Name || base.Kind != candidate.Kind || base.Start != candidate.Start || base.End != candidate.End || len(candidate.Knowledge) == 0 {
				continue
			}
			for _, binding := range candidate.Bindings {
				column := slices.IndexFunc(base.Bindings, func(b skill.EngineeringBinding) bool { return b.Column == binding.Column })
				if column >= 0 {
					base.Bindings[column] = binding
				} else {
					base.Bindings = append(base.Bindings, binding)
				}
			}
			base.Knowledge = append(base.Knowledge, candidate.Knowledge...)
			plan.Regions[i] = base
			break
		}
	}
}
