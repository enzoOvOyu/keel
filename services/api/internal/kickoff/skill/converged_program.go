package skill

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

//go:embed converged_program.schema.json
var convergedProgramSchema json.RawMessage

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
	req.PromptVersion = "partition-program-v2"
	req.SkillVersion = req.PromptVersion
	req.SchemaVersion = "1.0.0"
	req.Prompt = "From the supplied approved page rules compile a converged rack-based fabric only when the document specifies all partition roles, scale bands, topology tiers and shared groups. Use compute_inband, hps and control only when the corresponding functions are explicit. A two-tier design has a common spine, a three-tier design has independently grouped common cores. Retain a contiguous anchor from the provided page's evidence. Do not generalize an example, infer missing boundaries or convert a server-scale design to racks. For each explicitly attached service, include its partition, endpoint port purpose, page and a verbatim rule anchor. Include numerical requirements only when specified for that service. Never derive sustained IO from link rate. Return no program if the operators do not apply."
	req.Schema = convergedProgramSchema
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
	for service, attachment := range v.ServiceAttachments {
		found := slices.ContainsFunc(applicable, func(page CompiledPage) bool {
			return page.Page == attachment.Page && slices.ContainsFunc(page.Rules, func(rule DocumentRule) bool {
				return rule.Strength != "example" && attachment.Anchor != "" && strings.Contains(strings.ToLower(rule.Statement+" "+rule.Anchor), strings.ToLower(attachment.Anchor))
			})
		})
		if !found || !attachmentMetricsSupported(attachment, applicable) || !slices.Contains(v.Partitions, attachment.Partition) || (attachment.LinksPerChassis > 0 && attachment.LinkGbps == 0) {
			return nil, fmt.Errorf("service %s: unsupported attachment on page %d", service, attachment.Page)
		}
	}
	return &v, nil
}

// Numeric claims are checked against the quoted source text, with their units.
func attachmentMetricsSupported(a ConvergedAttachment, pages []CompiledPage) bool {
	var anchors []string
	for _, page := range pages {
		if page.Page != a.Page {
			continue
		}
		for _, r := range page.Rules {
			if r.Strength != "example" {
				anchors = append(anchors, r.Anchor)
			}
		}
	}
	evidence := strings.Join(anchors, "\n")
	check := func(n int, suffix string) bool {
		if n == 0 {
			return true
		}
		return regexp.MustCompile("(?i)\\b" + strconv.Itoa(n) + suffix).MatchString(evidence)
	}
	return check(a.GPUPerRack, `\s*(?:gpu(?:s| packages?)?)\b`) &&
		check(a.UsableTBPerGPU, `\s*TB(?:\s+usable capacity)?\s*(?:/|per)\s*GPU`) &&
		check(a.SustainedGbpsPerGPU, `\s*(?:Gbit/s|Gbps|Gb/s)\s+sustained`) &&
		check(a.MaxChassisPerUnit, `\s*(?:CMX\s+)?chassis\s*(?:/|per)\s*SU`) &&
		check(a.LinksPerChassis, `\s*[x×]\s*`+strconv.Itoa(a.LinkGbps)+`\s*G`) &&
		(a.LinkGbps == 0 || regexp.MustCompile("(?i)(?:^|[^0-9])"+strconv.Itoa(a.LinkGbps)+`\s*G(?:b(?:it)?(?:ps|/s))?\b`).MatchString(evidence))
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
