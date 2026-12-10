package planning

import (
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// The uploaded SKU fixes the available standard length. The route solver still
// calculates the required span. Manual business choices select a cable family.
type materialPolicy struct {
	stock    map[string]map[uuid.UUID]c.KickoffPlanningMaterialDemand
	families map[string]uuid.UUID
}

func newMaterialPolicy(in c.KickoffInteractiveInput, index *cableIndex) materialPolicy {
	p := materialPolicy{map[string]map[uuid.UUID]c.KickoffPlanningMaterialDemand{}, map[string]uuid.UUID{}}
	for _, d := range value(in.MaterialDemands) {
		kind := string(d.MaterialType)
		if p.stock[kind] == nil {
			p.stock[kind] = map[uuid.UUID]c.KickoffPlanningMaterialDemand{}
		}
		p.stock[kind][d.ModelRevisionId] = d
	}
	for _, choice := range value(in.CableChoices) {
		if k, ok := strings.CutPrefix(choice.CompatibilityKey, "business/"); ok {
			p.families[k] = index.models[choice.ModelRevisionId].ModelId
		}
	}
	return p
}
func linkApplication(e pair, a, b device) string {
	plane := e.plane
	if plane == "storage_backend" {
		plane = "storage"
	}
	if plane == "management" && e.service == "hps" {
		plane = "storage"
	}
	tier := "access"
	if a.kind == "switch" && b.kind == "switch" {
		tier = "uplink"
	}
	if e.plane == "oob" && (skill.PlanningPortPurpose(e.ap.TemplatePath, a.kind == "switch") == "oob_management" || skill.PlanningPortPurpose(e.bp.TemplatePath, b.kind == "switch") == "oob_management") {
		tier = "access"
	}
	return plane + "_" + tier
}
func (p materialPolicy) allows(kind, use string, model cm.CmdbModelRevision) bool {
	if kind == "cable" {
		if family, ok := p.families[use]; ok && (family == uuid.Nil || family != model.ModelId) {
			return false
		}
	}
	stock := p.stock[kind]
	if len(stock) == 0 {
		return true
	}
	d, ok := stock[model.ModelRevisionId]
	if !ok {
		return false
	}
	if len(value(d.Applications)) == 0 {
		return true
	}
	for _, a := range *d.Applications {
		if string(a) == use {
			return true
		}
	}
	return false
}

// A single SKU can be used at both ends of an RDMA link and only on the
// aggregation side of a TCP link. Apply endpoint wording within its own service.
func (p materialPolicy) opticAllowed(use string, d device, model cm.CmdbModelRevision) bool {
	if !p.allows("optic", use, model) {
		return false
	}
	demand := p.stock["optic"][model.ModelRevisionId]
	restricted := false
	end := opticBusinessKey(use, d)
	for _, label := range value(demand.SourceUses) {
		for _, part := range strings.FieldsFunc(strings.ToUpper(label), func(r rune) bool { return r == '+' || r == ';' || r == '；' }) {
			apps := skill.BOMMaterialApplications(part)
			if apps == nil || !slices.Contains(*apps, c.KickoffMaterialApplication(use)) {
				continue
			}
			target := ""
			switch {
			case strings.Contains(part, "两端") || strings.Contains(part, "BOTH ENDS"):
				return true
			case strings.Contains(part, "TOR侧") || strings.Contains(part, "TOR SIDE"):
				target = "switch"
			case strings.Contains(part, "SPINE侧") || strings.Contains(part, "SPINE SIDE") || strings.Contains(part, "-LF侧") && strings.HasSuffix(use, "_uplink"):
				target = "spine"
			case strings.Contains(part, "服务器侧") || strings.Contains(part, "HOST SIDE"):
				target = "host"
			default:
				return true
			}
			restricted = true
			if strings.HasSuffix(end, "/"+target) {
				return true
			}
		}
	}
	return !restricted
}
