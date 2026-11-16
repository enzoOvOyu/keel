package cmdb

import (
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"math"
	"strings"
)

func validateAssemblyTemplates(in c.CmdbModelRevisionCreate) error {
	seen := map[string]bool{}
	for _, v := range sliceOrEmpty(in.AssemblyTemplates) {
		if strings.TrimSpace(v.TemplatePath) == "" || seen[v.TemplatePath] || v.Quantity < 1 || v.Quantity > 10000 {
			return iam.Invalid
		}
		seen[v.TemplatePath] = true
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
