package cmdb

import (
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"math"
	"slices"
	"strings"
)

func validateAssemblyTemplates(in c.CmdbModelRevisionCreate) error {
	seen := map[string]bool{}
	for _, v := range sliceOrEmpty(in.AssemblyTemplates) {
		if strings.TrimSpace(v.TemplatePath) == "" || seen[v.TemplatePath] || v.Quantity < 1 || v.Quantity > 10000 {
			return iam.Invalid
		}
		seen[v.TemplatePath] = true
		if v.UPositions != nil {
			positions := slices.Clone(*v.UPositions)
			if len(positions) != v.Quantity || v.UStart != nil || v.UStep != nil || v.UHeight == nil {
				return iam.Invalid
			}
			slices.Sort(positions)
			for i, position := range positions {
				if position < 1 || math.Mod(float64(position), .5) != 0 ||
					i > 0 && position < positions[i-1]+*v.UHeight {
					return iam.Invalid
				}
				if infra := in.Specification.Infrastructure; infra != nil && infra.RackHeightU != nil &&
					position+*v.UHeight > float32(*infra.RackHeightU)+1 {
					return iam.Invalid
				}
			}
		}
		if v.PortTemplatePrefix != nil {
			found := false
			for _, p := range sliceOrEmpty(in.PortTemplates) {
				if strings.HasPrefix(p.TemplatePath, *v.PortTemplatePrefix+"/") {
					found = true
				}
			}
			if !found {
				return failure(422, "ASSEMBLY_PORT_TEMPLATE_MISSING", "Assembly ports must reference an explicit prefix in this revision")
			}
		}
		for _, n := range []*float32{v.UStart, v.UStep, v.UHeight} {
			if n != nil && (*n <= 0 || math.Mod(float64(*n), .5) != 0) {
				return iam.Invalid
			}
		}
	}
	return nil
}

func assemblyPurposes(v c.CmdbAssemblyTemplate) []string {
	out := []string{}
	for _, p := range sliceOrEmpty(v.ExternalNetworkPurposes) {
		out = append(out, string(p))
	}
	return out
}
