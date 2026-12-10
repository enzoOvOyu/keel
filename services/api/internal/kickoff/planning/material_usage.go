package planning

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func plannedMaterialUse(e pair, a, b device) c.KickoffPlannedMaterialUse {
	app := linkApplication(e, a, b)
	if e.passive != nil && e.passive.application != "" {
		app = e.passive.application
	}
	use := c.KickoffPlannedMaterialUse{Application: app, EndpointARole: cmp.Or(a.role, a.kind), EndpointBRole: cmp.Or(b.role, b.kind)}
	if e.service != "" {
		use.Service = &e.service
	}
	return use
}

// 从最终配线回读用途。共用同一根分支线或同一个笼口时，只增加用途，不重复计采购数量。
func describeMaterialBOM(bom, connections []c.KickoffPlanningRecord, models map[uuid.UUID]cm.CmdbModelRevision) {
	uses := map[string]map[string]c.KickoffPlannedMaterialUse{}
	add := func(id, side string, u c.KickoffPlannedMaterialUse) {
		if id == "" {
			return
		}
		if side != "" {
			u.InstalledSide = ptr(c.KickoffPlannedMaterialUseInstalledSide(side))
		}
		if uses[id] == nil {
			uses[id] = map[string]c.KickoffPlannedMaterialUse{}
		}
		key := strings.Join([]string{u.Application, value(u.Service), u.EndpointARole, u.EndpointBRole, side}, "|")
		uses[id][key] = u
	}
	for _, r := range connections {
		if r.Item == nil || r.MaterialUses == nil || r.ReferenceCircuit != nil {
			continue
		}
		e := value(r.Item.Attributes.Engineering)
		for _, u := range *r.MaterialUses {
			if r.ModelRevisionId != nil {
				add(r.ModelRevisionId.String(), "", u)
			}
			add(e["expected.cable_assembly.model_revision_id"], "", u)
			for _, s := range []string{"a", "b"} {
				add(e["optics."+s+".model_revision_id"], s, u)
			}
		}
	}
	for i := range bom {
		r := &bom[i]
		if r.ModelRevisionId == nil {
			continue
		}
		if ls := uses[r.ModelRevisionId.String()]; len(ls) > 0 && (r.Status == "catalog_sku" || r.Status == "conditional_sku" || strings.HasPrefix(r.RecordKey, "51-optic-sku:")) {
			rows := make([]c.KickoffPlannedMaterialUse, 0, len(ls))
			for _, k := range slices.Sorted(maps.Keys(ls)) {
				rows = append(rows, ls[k])
			}
			r.MaterialUses = &rows
		}
		if value(r.ProcurementKind) == "optic_requirement" {
			x := Ext(models[*r.ModelRevisionId])
			if s := str(x, "electrical_connector"); s != "" {
				r.ConnectorA = &s
			}
			if s := str(x, "optical_connector"); s != "" {
				r.ConnectorB = &s
			}
			if s := str(x, "fiber_mode"); s != "" {
				r.Medium = &s
			}
		}
		if value(r.ProcurementKind) != "cable" {
			continue
		}
		x := Ext(models[*r.ModelRevisionId])
		if s := str(x, "connector_a"); s != "" {
			r.ConnectorA = &s
		}
		if s := str(x, "connector_b"); s != "" {
			r.ConnectorB = &s
		}
		if s := cmp.Or(str(x, "fiber_mode"), str(x, "cable_construction")); s != "" {
			r.Medium = &s
		}
	}
}
