package skill

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/platform/aigateway"
)

//go:embed architecture_document/SKILL.md
var documentCompilerPrompt string

//go:embed architecture_document/rules.schema.json
var documentCompilerSchema json.RawMessage

type ArchitecturePage struct {
	Page int    `json:"page"`
	Text string `json:"text"`
}
type DocumentRule struct {
	Domain    string `json:"domain"`
	Scope     string `json:"scope"`
	Strength  string `json:"strength"`
	Statement string `json:"statement"`
	Anchor    string `json:"anchor"`
}
type CompiledPage struct {
	Page             int            `json:"page"`
	Heading          string         `json:"heading"`
	Rules            []DocumentRule `json:"rules"`
	UnreadableFigure string         `json:"unreadable_figure,omitempty"`
}

// Compilation is done once when authoring a knowledge revision. Project planning
// retrieves the published rules without re-reading or re-interpreting the PDF.
func (r EngineeringSkillRunner) CompileArchitecturePages(ctx context.Context, req Request, title string, pages []ArchitecturePage) ([]CompiledPage, error) {
	req.Task = "kickoff.architecture_document"
	req.Prompt, req.PromptVersion, req.SkillVersion, req.SchemaVersion = documentCompilerPrompt, "architecture-document-v2", "architecture-document-v1", "1.0.0"
	req.Schema, req.OperationID, req.MaxOutputTokens = documentCompilerSchema, uuid.New(), 8192
	req.Context = marshal(map[string]any{"document": title, "pages": pages})
	response, err := r.Gateway.GenerateStructured(ctx, req)
	var limit *aigateway.ContextLimitError
	if errors.Is(err, aigateway.ErrContext) && len(pages) > 1 {
		// Keep each approved page intact and preserve order when the configured
		// model cannot fit a group. The whole group is never silently truncated.
		mid := len(pages) / 2
		left, e := r.CompileArchitecturePages(ctx, req, title, pages[:mid])
		if e != nil {
			return nil, e
		}
		right, e := r.CompileArchitecturePages(ctx, req, title, pages[mid:])
		if e != nil {
			return nil, e
		}
		return append(left, right...), nil
	}
	if errors.As(err, &limit) && len(pages) == 1 {
		return nil, fmt.Errorf("page %d requires %d input tokens, configured route allows %d: %w", pages[0].Page, limit.Estimated, limit.Available, err)
	}
	if err != nil {
		return nil, err
	}
	var out struct {
		Pages []CompiledPage `json:"pages"`
	}
	if err = json.Unmarshal(response.JSON, &out); err != nil {
		return nil, err
	}
	if len(out.Pages) != len(pages) {
		return nil, fmt.Errorf("document coverage: received %d of %d pages", len(out.Pages), len(pages))
	}
	for i, p := range pages {
		candidate := &out.Pages[i]
		if p.Page != candidate.Page {
			return nil, fmt.Errorf("document coverage: expected page %d, got %d", p.Page, candidate.Page)
		}
		normalized := strings.Join(strings.Fields(strings.ToLower(p.Text)), " ")
		kept := candidate.Rules[:0]
		for _, rule := range candidate.Rules {
			anchor := strings.Join(strings.Fields(strings.ToLower(rule.Anchor)), " ")
			if anchor == "" || !strings.Contains(normalized, anchor) {
				candidate.UnreadableFigure = strings.TrimSpace(candidate.UnreadableFigure + " Unresolved source locator: " + rule.Anchor)
				continue
			}
			kept = append(kept, rule)
		}
		candidate.Rules = kept
	}
	return out.Pages, nil
}

// Bind the approved document's wiring to the published catalog paths once,
// so repeated project generations do not ask a model to choose peers or counts.
func (r EngineeringSkillRunner) BindAssemblyWiring(ctx context.Context, req Request, pages []CompiledPage, catalog any, overview ...string) (AssemblyWiring, error) {
	req.Task, req.Schema = "kickoff.architecture_document", AssemblyWiringSchema
	req.OperationID, req.PromptVersion, req.SkillVersion, req.SchemaVersion = uuid.New(), "assembly-wiring-v1", "architecture-document-v1", "1.0.0"
	req.Prompt = "Compile the documented rack management wiring into executable catalog template rules. Use only the supplied member, member port and component paths. For an in-rack port use the target switch assembly member path as peer. Use @row for an end-of-row management switch. Use @aggregation for rack switch uplinks, giving the documented count and rate in bps. For an individual member port give its exact port path, one rule per port. Include the source member_label and local peer_label printed on the drawing, such as its switch designation. Keep the catalog template as peer and the displayed drawing designation as peer_label. Included factory cable requirements refer to the catalog component path. Do not add guessed endpoint numbers or assign storage or NVLink ports to OOB. The page must be the page that documents these connections. Return only supported rules."
	req.Context = marshal(map[string]any{"document_pages": pages, "catalog_templates": catalog, "approved_design_context": overview})
	resp, err := r.Gateway.GenerateStructured(ctx, req)
	if err != nil {
		return AssemblyWiring{}, err
	}
	var profile AssemblyWiring
	err = json.Unmarshal(resp.JSON, &profile)
	return profile, err
}
