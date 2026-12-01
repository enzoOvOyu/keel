package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type topologyContextReader interface {
	TopologyPreparationContexts(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) (map[uuid.UUID]map[string]any, error)
}

func (s *Service) topologyGapContexts(r *http.Request, p uuid.UUID, d *uuid.UUID, revision uuid.UUID, targets []uuid.UUID, selectedViews []string, issues *[]k.KickoffRuleResult, knownAt time.Time, imports []uuid.UUID) ([]map[string]any, error) {
	followups, assemblyMembers, err := s.topologySourceFollowups(r, p, d, revision, knownAt, selectedViews, imports)
	if err != nil {
		return nil, err
	}
	adapter, ok := s.CMDB.(topologyContextReader)
	if !ok {
		return nil, iam.Unavailable
	}
	contexts, e := adapter.TopologyPreparationContexts(r.Context(), *iam.Current(r), revision, targets)
	if e != nil {
		return nil, e
	}
	// Only stable, already resolved candidate-to-CI associations can prefill a gap.
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT coalesce(c.result_ci_id,c.target_ci_id),c.candidate_id,c.import_id,c.revision,c.content FROM kickoff.candidate c JOIN kickoff.import_job j USING(import_id) WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3) AND coalesce(c.result_ci_id,c.target_ci_id)=ANY($4::uuid[]) AND c.review_state='accepted' AND c.committed_at IS NOT NULL AND c.committed_at<=$5 AND c.content->>'entity_type'='device' AND ($6::uuid[] IS NULL OR j.import_id=ANY($6)) ORDER BY c.committed_at DESC,c.candidate_id`, iam.Current(r).TenantID, p, d, targets, knownAt, imports)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	type source struct {
		ref   map[string]any
		attrs map[string]any
	}
	sources := map[uuid.UUID][]source{}
	for rows.Next() {
		var id, candidate, importID uuid.UUID
		var rev int64
		var content map[string]any
		if e = rows.Scan(&id, &candidate, &importID, &rev, &content); e != nil {
			return nil, e
		}
		attrs, _ := content["attributes"].(map[string]any)
		refs := candidateEvidence(reviewCandidate{Content: content})
		sources[id] = append(sources[id], source{map[string]any{"candidate_id": candidate, "import_id": importID, "revision": rev, "evidence_refs": refs}, attrs})
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	aliases := map[string][]uuid.UUID{}
	addAlias := func(name string, id uuid.UUID) {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" {
			return
		}
		for _, old := range aliases[key] {
			if old == id {
				return
			}
		}
		aliases[key] = append(aliases[key], id)
	}
	for id, c := range contexts {
		if name, ok := c["display_name"].(string); ok {
			addAlias(name, id)
		}
	}
	for id, all := range sources {
		for _, src := range all {
			if name, ok := src.attrs["display_name"].(string); ok {
				addAlias(name, id)
			}
			if engineering, ok := src.attrs["engineering"].(map[string]any); ok {
				for _, field := range []string{"device.alias", "location.original_label"} {
					if value, ok := engineering[field].(string); ok {
						addAlias(value, id)
					}
				}
			}
		}
	}
	recognizedPorts, err := s.topologySourcePorts(r, p, d, aliases, knownAt, imports)
	if err != nil {
		return nil, err
	}
	// 比较来源明确的端口集合，而不是用“端口数>0”冒充完整；模板不生成实例。
	for id, sourcePorts := range recognizedPorts {
		missing := []map[string]any{}
		registered := map[string]bool{}
		if names, ok := contexts[id]["registered_port_names"].([]any); ok {
			for _, name := range names {
				registered[fmt.Sprint(name)] = true
			}
		}
		for _, port := range sourcePorts {
			if !registered[fmt.Sprint(port["name"])] {
				missing = append(missing, port)
			}
		}
		recognizedPorts[id] = missing
		if len(missing) > 0 && (hasPreparationView(selectedViews, "physical_cabling") || hasPreparationView(selectedViews, "link_tracing")) {
			*issues = append(*issues, preparationIssue(revision, id, "PORTS_REQUIRED", "ports", fmt.Sprintf("已确认来源中有 %d 个规划端点未出现在该版本；仅补来源明确的缺失端点。", len(missing))))
		}
	}
	out := []map[string]any{}
	applicableIssues := (*issues)[:0]
	for _, issue := range *issues {
		id, _ := uuid.Parse(issue.EntityRef)
		if issue.RuleId == "PLACEMENT_REQUIRED" && assemblyMembers[id] {
			continue
		}
		applicableIssues = append(applicableIssues, issue)
		base := contexts[id]
		c := map[string]any{}
		for key, v := range base {
			if key != "registered_port_names" {
				c[key] = v
			}
		}
		if c["display_name"] == nil {
			c["display_name"] = ""
			c["asset_type"] = ""
		}
		requirement, views := []string{}, []string{}
		switch issue.RuleId {
		case "MODEL_REQUIRED":
			requirement = []string{"R01"}
			views = []string{"rack_detail"}
		case "PLACEMENT_REQUIRED":
			requirement = []string{"R02"}
			views = []string{"rack_detail"}
			if issue.FieldPath == "placement" {
				requirement = append(requirement, "G02")
				views = append(views, "global")
			}
		case "RACK_GEOMETRY_REQUIRED", "RACK_GEOMETRY_CONFLICT":
			requirement = []string{"R01", "R04"}
			views = []string{"rack_detail"}
		case "PORTS_REQUIRED":
			requirement = []string{"C01", "C02", "L01"}
			views = []string{"physical_cabling", "link_tracing"}

		case "NETWORK_ROLE_UNKNOWN":
			requirement = []string{"N01"}
			views = []string{"network_architecture"}
		}
		applicable := []string{}
		for _, view := range views {
			for _, selected := range selectedViews {
				if view == selected {
					applicable = append(applicable, view)
					break
				}
			}
		}
		c["requirement_ids"] = requirement
		c["affected_views"] = applicable
		c["input_state"] = "missing"
		c["source_candidates"] = []map[string]any{}
		c["recognized_ports"] = recognizedPorts[id]
		if c["recognized_ports"] == nil {
			c["recognized_ports"] = []map[string]any{}
		}
		values := map[string]any{}
		pinned := map[string]bool{}
		if details, ok := c["source_details"].(map[string]any); ok {
			if eng, ok := details["engineering"].(map[string]any); ok && values["device_role"] == nil && eng["device.role"] != nil {
				values["device_role"] = eng["device.role"]
				pinned["device_role"] = true
			}
			for _, key := range []string{"model_name", "rack_id", "rack_name", "u_start", "u_height", "mounting_face", "device_role"} {
				if value, ok := details[key]; ok && value != nil && fmt.Sprint(value) != "" {
					values[key] = value
					pinned[key] = true
				}
			}
		}
		delete(c, "source_details")
		refs := []map[string]any{}
		conflicting := map[string]bool{}
		for _, src := range sources[id] {
			refs = append(refs, src.ref)
			for _, key := range []string{"model_name", "rack_id", "rack_name", "u_start", "u_height", "mounting_face", "device_role"} {
				if pinned[key] {
					continue
				}
				if value, ok := src.attrs[key]; ok && value != nil && fmt.Sprint(value) != "" {
					if key == "u_start" || key == "u_height" {
						number, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(value)), 64)
						if err != nil {
							continue
						}
						value = number
					} else {
						if _, ok := value.(string); !ok {
							continue
						}
					}
					if old, exists := values[key]; exists && fmt.Sprint(old) != fmt.Sprint(value) {
						conflicting[key] = true
						values[key] = value
					} else {
						values[key] = value
					}
				}
			}
		}
		// Catalog dimensions are fallback expectations, never conflicting instance values.
		if values["u_height"] == nil && c["model_u_height"] != nil {
			values["u_height"] = c["model_u_height"]
		}
		fields := []string{}
		for key := range conflicting {
			if issue.RuleId == "PLACEMENT_REQUIRED" && key != "model_name" && key != "device_role" || (issue.RuleId == "MODEL_REQUIRED" || issue.RuleId == "RACK_GEOMETRY_REQUIRED") && key == "model_name" || issue.RuleId == "NETWORK_ROLE_UNKNOWN" && key == "device_role" {
				fields = append(fields, key)
			}
		}
		sort.Strings(fields)
		c["conflicting_fields"] = fields
		c["source_candidates"] = refs
		c["suggested_values"] = values
		if issue.RuleId == "MODEL_REQUIRED" && values["model_name"] != nil {
			c["input_state"] = "source_available"
		}
		if issue.RuleId == "PLACEMENT_REQUIRED" && (values["rack_id"] != nil || values["rack_name"] != nil) && values["u_start"] != nil {
			c["input_state"] = "source_available"
		}
		if issue.RuleId == "PORTS_REQUIRED" {
			if len(recognizedPorts[id]) > 0 {
				c["input_state"] = "source_available"
			}
			if n, ok := c["expected_port_count"].(float64); ok && n > 0 {
				if len(recognizedPorts[id]) == 0 {
					c["input_state"] = "template_available"
				}
			}
		}
		if issue.RuleId == "NETWORK_ROLE_UNKNOWN" {
			if values["device_role"] != nil {
				c["input_state"] = "source_available"
			}
		}
		if len(fields) > 0 {
			c["input_state"] = "conflict"
		}
		raw := marsh(issue)
		payload := map[string]any{}
		_ = json.Unmarshal(raw, &payload)
		payload["preparation_context"] = c
		out = append(out, payload)
	}
	*issues = applicableIssues
	sourceGaps, err := s.topologySourceRecordGaps(r, p, d, revision, knownAt, selectedViews, imports)
	if err != nil {
		return nil, err
	}
	for _, entry := range append(sourceGaps, followups...) {
		var issue k.KickoffRuleResult
		raw := marsh(entry)
		if err = json.Unmarshal(raw, &issue); err != nil {
			return nil, err
		}
		*issues = append(*issues, issue)
		out = append(out, entry)
	}
	// 冻结契约已登记的读侧缺项只作能力说明，不计入人工补录或发布阻断。
	for _, gap := range []struct{ view, code, message string }{
		{"global", "LOCATION_PROJECTION_UNAVAILABLE", "DC/Region/Pod 上层位置投影尚未提供；按已登记机柜和未定位对象展示，无需为绘图创建 Pod。"},
		{"network_architecture", "NETWORK_PROJECTION_UNAVAILABLE", "正式 Fabric 身份及逻辑/运行证据投影待所属模块提供；已有规划物理连接与登记角色可正常消费。"},
		{"rack_detail", "RACK_PROJECTION_UNAVAILABLE", "0U/full-depth、实测空间及供电端接等读侧缺项沿冻结契约记录；不要求在此补填，不阻断已知 U 位展示。"},
	} {
		if !hasPreparationView(selectedViews, gap.view) {
			continue
		}
		issue := preparationIssue(revision, revision, gap.code, "", gap.message)
		issue.Severity = "info"
		issue.Status = "not_applicable"
		entry := map[string]any{}
		_ = json.Unmarshal(marsh(issue), &entry)
		entry["preparation_context"] = map[string]any{"display_name": "消费能力边界", "asset_type": "", "input_state": "contract_unavailable", "affected_views": []string{gap.view}, "requirement_ids": []string{}, "source_candidates": []any{}, "suggested_values": map[string]any{}}
		*issues = append(*issues, issue)
		out = append(out, entry)
	}
	return out, nil
}

func hasPreparationView(views []string, target string) bool {
	for _, view := range views {
		if view == target {
			return true
		}
	}
	return false
}
func preparationIssue(revision, id uuid.UUID, code, field, message string) k.KickoffRuleResult {
	return k.KickoffRuleResult{ResultId: uuid.NewSHA1(revision, []byte(id.String()+code)), RuleId: code, RuleRevision: "topology-preparation-v7", EntityRef: id.String(), FieldPath: field, Status: "unknown", Severity: "warning", Message: message, EvidenceRefs: []uuid.UUID{}, ConflictRefs: []uuid.UUID{}, BlocksScenarios: []k.KickoffScenarioKey{}}
}
