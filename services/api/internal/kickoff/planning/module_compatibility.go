package planning

import (
	"encoding/json"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
)

// 低频型号约束按Revision解析一次；端口路径引用原模板，不按设备名称推导壳型。
type portModuleRequirement struct {
	TemplatePaths []string `json:"template_paths"`
	CoolingShell  string   `json:"cooling_shell"`
}

func (index *cableIndex) moduleRequirement(model cm.CmdbModelRevision, p cm.CmdbPortTemplate) string {
	requirements, ok := index.requirements[model.ModelRevisionId]
	if !ok {
		requirements = map[string]string{}
		raw, _ := json.Marshal(Ext(model)["port_module_requirements"])
		var rows []portModuleRequirement
		_ = json.Unmarshal(raw, &rows)
		for _, r := range rows {
			for _, path := range r.TemplatePaths {
				requirements[path] = r.CoolingShell
			}
		}
		index.requirements[model.ModelRevisionId] = requirements
	}
	parent := strings.SplitN(p.TemplatePath, planningModePath, 2)[0]
	return requirements[parent]
}

func opticalConnector(connector string) string {
	c := strings.ToUpper(strings.TrimSpace(connector))
	// 历史LC-LC描述的是双工接口，不能被误当成一种不同的笼口。
	if c == "LC-LC" || c == "DUPLEX LC" {
		return "LC"
	}
	return c
}
func fiberFits(a, b, fiber cm.CmdbModelRevision) (bool, bool) {
	ax, bx, x := Ext(a), Ext(b), Ext(fiber)
	complete := str(ax, "standard") != "" && str(bx, "standard") != ""
	if sa, sb := str(ax, "standard"), str(bx, "standard"); sa != "" && sb != "" && sa != sb {
		return false, false
	}
	for _, optic := range []map[string]interface{}{ax, bx} {
		need := int64Number(optic, "active_fiber_count")
		have := int64Number(x, "active_fiber_count")
		if have == 0 {
			have = int64Number(x, "fiber_count")
		}
		if need > 0 && have > 0 && have < need {
			return false, false
		}
		if need == 0 || have == 0 {
			complete = false
		}
		required, actual := str(optic, "polarity"), str(x, "polarity")
		if required != "" && actual != "" && !strings.EqualFold(required, actual) {
			return false, false
		}
		if required != "" && actual == "" {
			complete = false
		}
	}
	return true, complete
}
func opticCompatibleStatus(known bool) string {
	if known {
		return "catalog_sku"
	}
	return "conditional_sku"
}
func opticalModuleRefs(eng map[string]string, option opticalAssembly) {
	eng["optics.a.model_revision_id"] = option.a.ModelRevisionId.String()
	eng["optics.b.model_revision_id"] = option.b.ModelRevisionId.String()
	eng["optics.a.match_status"] = opticCompatibleStatus(option.knownA)
	eng["optics.b.match_status"] = opticCompatibleStatus(option.knownB)
	eng["optics.match_basis"] = "catalog_specification"
	if note := qualificationConditions(option.a); note != "" {
		eng["optics.a.qualification_conditions"] = note
	}
	if note := qualificationConditions(option.b); note != "" {
		eng["optics.b.qualification_conditions"] = note
	}
}

// 固定Revision是缓存身份；同一OSFP规格不能让服务器端和平顶/鳍片顶交换机端共享结果。
func moduleCacheKey(a, b cm.CmdbModelRevision, ap, bp cm.CmdbPortTemplate) string {
	pa := strings.SplitN(ap.TemplatePath, planningModePath, 2)[0]
	pb := strings.SplitN(bp.TemplatePath, planningModePath, 2)[0]
	return a.ModelRevisionId.String() + "/" + pa + "|" + b.ModelRevisionId.String() + "/" + pb
}

func opticReach(optic, fiber cm.CmdbModelRevision) float32 {
	x := Ext(optic)
	reach := number(x, "reach_m")
	if cap := number(x, "planning_reach_limit_m"); cap > 0 && (reach == 0 || cap < reach) {
		reach = cap
	}
	raw, _ := json.Marshal(x["fiber_reach_profiles"])
	var profiles []struct {
		Grade string  `json:"fiber_grade"`
		Reach float32 `json:"reach_m"`
	}
	_ = json.Unmarshal(raw, &profiles)
	if len(profiles) > 0 {
		grade := str(Ext(fiber), "fiber_grade")
		matched := float32(0)
		for _, p := range profiles {
			if grade == p.Grade {
				return p.Reach
			}
			if matched == 0 || p.Reach < matched {
				matched = p.Reach
			}
		}
		if grade != "" {
			return 0
		}
		return matched // 没有OM等级时仅使用所有已登记等级共同支持的保守范围。
	}
	return reach
}

// 既有厂商资格记录带设备/软件适用域；目录规格匹配不意味着项目已经满足这些条件。
func qualificationConditions(m cm.CmdbModelRevision) string {
	raw, _ := json.Marshal(Ext(m)["qualified_compatibility"])
	var rows []struct {
		Family      string `json:"device_family"`
		Software    string `json:"software_context"`
		Restriction string `json:"restriction"`
	}
	_ = json.Unmarshal(raw, &rows)
	notes := []string{}
	for _, r := range rows {
		notes = append(notes, r.Family+" / "+r.Software+": "+r.Restriction)
	}
	return strings.Join(notes, "; ")
}
