package provision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	h "keel/services/api/internal/platform/httpapi"
)

const stageSourceV1 = "# Keel Provision stage source v1\n"

// 方案保存完整的带阶段标记的源文件。历史方案和运行中的旧任务沿用它们冻结的原始程序。
func flowsStageScript(frozen, stage string) string {
	if !strings.HasPrefix(frozen, stageSourceV1) || stage == "" {
		return frozen
	}
	var source strings.Builder
	include := true
	for line := range strings.SplitAfterSeq(frozen, "\n") {
		scope, found := strings.CutPrefix(strings.TrimSpace(line), "# keel:scope ")
		if found {
			owner, _, _ := strings.Cut(scope, " ")
			include = owner == "*" || slices.Contains(strings.Split(owner, ","), stage)
		} else if include {
			source.WriteString(line)
		}
	}
	return source.String()
}

func wireArguments(step h.ProvisionImplementationStep) []any {
	args := make([]any, len(step.Arguments))
	for i, value := range step.Arguments {
		args[i] = value
		var decoded any
		switch step.Kind {
		case "apt_packages", "volume", "rdma_binding":
			if i != 0 {
				continue
			}
		case "host_network_batch":
		case "host_network", "host_roce", "host_roce_version":
			if i != 1 {
				continue
			}
		default:
			continue
		}
		decoder := json.NewDecoder(strings.NewReader(value))
		decoder.UseNumber()
		if decoder.Decode(&decoded) != nil {
			continue
		}
		switch decoded.(type) {
		case []any, map[string]any:
			args[i] = decoded
		}
		if step.Kind == "host_network_batch" && i == 0 {
			settings, _ := decoded.([]any)
			for _, item := range settings {
				setting, _ := item.(map[string]any)
				raw, _ := setting["value"].(string)
				var spec map[string]any
				nested := json.NewDecoder(strings.NewReader(raw))
				nested.UseNumber()
				if nested.Decode(&spec) == nil && spec != nil {
					setting["value"] = spec
				}
			}
		}
	}
	return args
}

// 同一份工程输入用于命令预览、分批预算和实际提交。运行标识、SSH 传输参数由派发单独补上。
func roundEngineeringInput(n frozenExecutionNode, stage string, round int, steps []h.ProvisionImplementationStep, structured bool) map[string]any {
	fields := map[string]any{"target_id": n.Input.Target, "serial": n.Input.Serial, "stage": stage, "round": round}
	if len(steps) == 0 {
		return fields
	}
	fields["command_set"] = fingerprintJSON(steps)
	if !structured {
		fields["steps"] = steps
		return fields
	}
	rows := make([]map[string]any, 0, len(steps))
	for _, step := range steps {
		row := map[string]any{"kind": step.Kind, "arguments": wireArguments(step), "readback": step.Readback}
		if step.StepId != nil {
			row["step_id"] = *step.StepId
		}
		rows = append(rows, row)
	}
	fields["steps"] = rows
	return fields
}

type sourceLines struct{ start, end int }

// 使用冻结源文件本身定位实现，包括旧方案；显示行号不参与脚本的构造或运行。
func actionSourceLines(script string, kinds map[string]sourceLines) {
	bodies := map[string]string{"apt_packages": "approved_packages", "volume": "volume_action",
		"rdma_binding": "verify_rdma_binding", "host_network_batch": "apply_network_group",
		"startup_script": "startup_action", "host_network": "align_network",
		"host_roce": "align_roce", "host_roce_version": "align_roce_version"}
	lines := strings.Split(script, "\n")
	var action bool
	for i, line := range lines {
		if name, found := strings.CutPrefix(line, "def "); found {
			name, _, _ = strings.Cut(name, "(")
			action = name == "implementation_action"
			for kind := range kinds {
				if bodies[kind] == name {
					kinds[kind] = blockLines(lines, i, 0)
				}
			}
		}
		if !action || !strings.HasPrefix(line, "    if kind") {
			continue
		}
		condition := line
		if strings.HasSuffix(line, "{") {
			for _, part := range lines[i+1:] {
				condition += part
				if strings.HasSuffix(part, ":") {
					break
				}
			}
		}
		for kind, location := range kinds {
			if location.start == 0 && strings.Contains(condition, `"`+kind+`"`) {
				kinds[kind] = blockLines(lines, i, 4)
			}
		}
	}
}

func blockLines(lines []string, start, indentation int) sourceLines {
	last := start
	for i := start + 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line)-len(strings.TrimLeft(line, " ")) <= indentation && !strings.HasPrefix(strings.TrimSpace(line), "}:") {
			break
		}
		last = i
	}
	return sourceLines{start + 1, last + 1}
}

func previewFlowsArtifact(frozen string, host frozenExecutionNode, stage string, round int) (string, h.ProvisionFlowsArtifact) {
	artifact := h.ProvisionFlowsArtifact{Round: round, Rounds: []int{}, Sections: []h.ProvisionFlowsArtifactSection{}}
	for _, step := range host.Input.Steps {
		if stepStage(step) == stage && !slices.Contains(artifact.Rounds, stepRound(step)) {
			artifact.Rounds = append(artifact.Rounds, stepRound(step))
		}
	}
	slices.Sort(artifact.Rounds)
	if round == 0 && len(artifact.Rounds) > 0 {
		round = artifact.Rounds[0]
		artifact.Round = round
	}
	steps := currentSteps(host, stage, round)
	if len(steps) == 0 {
		return "", artifact
	}
	script := flowsStageScript(frozen, stage)
	hash := sha256.Sum256([]byte(script))
	artifact.ScriptSha256 = hex.EncodeToString(hash[:])
	input := roundEngineeringInput(host, stage, round, steps, strings.HasPrefix(frozen, stageSourceV1))
	data, _ := json.MarshalIndent(input, "", "  ")
	artifact.InputJson = string(data)
	kinds := map[string]sourceLines{}
	for _, step := range steps {
		kinds[step.Kind] = sourceLines{}
	}
	actionSourceLines(script, kinds)
	// 根对象只有 steps 包含操作行。嵌套参数保留原结构与顺序。
	start, index := 0, 0
	for i, line := range strings.Split(artifact.InputJson, "\n") {
		switch line {
		case "    {":
			start = i + 1
		case "    }", "    },":
			if start == 0 || index == len(steps) {
				continue
			}
			kind := steps[index].Kind
			section := h.ProvisionFlowsArtifactSection{Kind: kind, InputStart: start, InputEnd: i + 1}
			if loc := kinds[kind]; loc.start > 0 {
				section.ScriptStart, section.ScriptEnd = &loc.start, &loc.end
			}
			artifact.Sections = append(artifact.Sections, section)
			start, index = 0, index+1
		}
	}
	return script, artifact
}
