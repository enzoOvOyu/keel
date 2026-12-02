package provision

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

// 地址、Bond、Rail、QoS 和对端均取自已确认的工件。只解析原来留空的现场 MAC，
// 正式派发时固化解析结果。如果一块已确认的网卡换了，原命令不会被静默改写。
func resolveFrozenPorts(node *h.ProvisionImplementationNode, t implementationTarget, selected []h.ProvisionNICSelection) {
	if t.nics == nil || node.StageIssues == nil {
		return
	}
	observed := bindImplementationNICs(t, selected)
	ports := map[uuid.UUID]h.ProvisionNICBinding{}
	labels := map[uuid.UUID]string{}
	for _, b := range observed.bindings {
		ports[b.PortId] = b
	}
	for _, l := range t.links {
		if l.LocalPortId != nil {
			labels[*l.LocalPortId] = value(l.LocalPortName)
		}
	}
	issues := (*node.StageIssues)["network"]
	setIssue := func(message string, needed bool) {
		if needed {
			if !slices.Contains(issues, message) {
				issues = append(issues, message)
			}
		} else {
			issues = slices.DeleteFunc(issues, func(x string) bool { return x == message })
		}
	}
	resolve := func(id uuid.UUID, original *string) (*string, bool) {
		b, ok := ports[id]
		if !ok {
			return original, false
		}
		if b.State == "matched" {
			if value(original) == "" {
				return b.PermanentMac, true
			}
			if strings.EqualFold(value(original), value(b.PermanentMac)) {
				return original, false
			}
		}
		if b.State == "conflict" || value(original) != "" {
			setIssue("现场网卡与已确认的规划端口不符："+id.String(), true)
		}
		return original, false
	}
	patchSettings := func(s *h.ProvisionAlignmentSetting) bool {
		var doc map[string]json.RawMessage
		if json.Unmarshal([]byte(s.Value), &doc) != nil {
			return false
		}
		changed := false
		apply := func(id uuid.UUID, m map[string]json.RawMessage) bool {
			var before *string
			_ = json.Unmarshal(m["mac"], &before)
			mac, filled := resolve(id, before)
			if filled {
				m["mac"], _ = json.Marshal(mac)
				changed = true
			}
			return value(mac) != ""
		}
		label := s.Name
		if id, e := uuid.Parse(s.Name); e == nil && labels[id] != "" {
			label = labels[id]
		}
		if s.Kind == "host_network" {
			var members []map[string]json.RawMessage
			var count int
			if json.Unmarshal(doc["members"], &members) != nil || json.Unmarshal(doc["expected_members"], &count) != nil {
				return false
			}
			complete := len(members) == count && count > 0
			for _, m := range members {
				var id uuid.UUID
				if json.Unmarshal(m["port_id"], &id) != nil || id == uuid.Nil || !apply(id, m) {
					complete = false
				}
			}
			setIssue("已发布网络目标缺少完整的端口与 MAC 绑定："+label, !complete)
			if changed {
				doc["members"], _ = json.Marshal(members)
			}
		} else {
			id, err := uuid.Parse(s.Name)
			if err != nil {
				return false
			}
			setIssue("已发布 RoCE 目标缺少现场 MAC 绑定："+label, !apply(id, doc))
		}
		if changed {
			s.Value = jsonText(doc)
		}
		return changed
	}
	for i := range node.Steps {
		step := &node.Steps[i]
		changed := false
		switch step.Kind {
		case "host_network_batch":
			if len(step.Arguments) == 0 {
				continue
			}
			var settings []h.ProvisionAlignmentSetting
			if json.Unmarshal([]byte(step.Arguments[0]), &settings) != nil {
				continue
			}
			for n := range settings {
				if patchSettings(&settings[n]) {
					changed = true
				}
			}
			if changed {
				step.Arguments[0] = jsonText(settings)
			}
			if len(step.Arguments) > 1 {
				var links []h.ProvisionHostLink
				if json.Unmarshal([]byte(step.Arguments[1]), &links) == nil {
					linked := false
					for j := range links {
						if links[j].LocalPortId != nil {
							if mac, ok := resolve(*links[j].LocalPortId, links[j].PermanentMac); ok {
								links[j].PermanentMac = mac
								linked = true
							}
						}
					}
					if linked {
						step.Arguments[1] = jsonText(links)
						changed = true
					}
				}
			}
		case "host_roce", "host_roce_version":
			if len(step.Arguments) != 2 {
				continue
			}
			s := h.ProvisionAlignmentSetting{Kind: h.ProvisionAlignmentSettingKind(step.Kind), Name: step.Arguments[0], Value: step.Arguments[1]}
			if patchSettings(&s) {
				step.Arguments[1] = s.Value
				changed = true
			}
		case "rdma_binding":
			if len(step.Arguments) != 1 {
				continue
			}
			var doc map[string]json.RawMessage
			var l h.ProvisionHostLink
			if json.Unmarshal([]byte(step.Arguments[0]), &doc) == nil && json.Unmarshal(doc["link"], &l) == nil && l.LocalPortId != nil {
				if mac, ok := resolve(*l.LocalPortId, l.PermanentMac); ok {
					l.PermanentMac = mac
					doc["link"], _ = json.Marshal(l)
					step.Arguments[0] = jsonText(doc)
					changed = true
				}
			}
		}
		if changed {
			identifyStep(node.AssetId, step)
		}
	}
	(*node.StageIssues)["network"] = issues
}

func identifyStep(asset uuid.UUID, step *h.ProvisionImplementationStep) {
	step.StepId, step.Command = nil, nil
	id := uuid.NewSHA1(asset, []byte(jsonText(step))).String()
	step.StepId = &id
	cmd := stageCommand(*step)
	step.Command = &cmd
}
