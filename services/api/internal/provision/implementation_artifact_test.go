package provision

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/google/uuid"
	h "keel/services/api/internal/platform/httpapi"
)

func TestFlowsStageProgramAndNodeInput(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python unavailable")
	}
	host := frozenExecutionNode{}
	host.Input.Target, host.Input.Serial = uuid.New(), "test-node"
	network := "network"
	spec := `{"policy":{"addresses":[{"cidr":"192.0.2.3/28"}],"vlan_id":22},"members":[{"port_id":"00000000-0000-4000-8000-000000000011","mac":"02:00:00:00:00:11"}],"expected_members":1,"planned_bond":false}`
	host.Input.Steps = []h.ProvisionImplementationStep{{Kind: "host_network_batch", Stage: &network,
		Arguments: []string{jsonText([]map[string]string{{"kind": "host_network", "name": "compute-A", "value": spec}}), "[]"}, Readback: []string{"netplan", "get"}}}
	script, art := previewFlowsArtifact(implementationScript, host, network, 0)
	if len(art.Sections) != 1 || art.Sections[0].ScriptStart == nil || art.Sections[0].ScriptEnd == nil ||
		!strings.Contains(strings.Split(script, "\n")[*art.Sections[0].ScriptStart-1], "def apply_network_group") ||
		!strings.Contains(art.InputJson, `"192.0.2.3/28"`) {
		t.Fatal("network configuration or executable line mapping is missing")
	}
	scripts := map[string]string{}
	for _, stage := range implementationStages {
		scripts[stage] = flowsStageScript(implementationScript, stage)
	}
	check := `
import json, sys
data = json.load(sys.stdin)
for stage, source in data["scripts"].items():
    context = {"__name__": "keel_test"}
    exec(compile(source, stage + ".py", "exec"), context)
    for owner, action in {"os":"approved_packages", "network":"apply_network_group", "disk":"volume_action", "post":"startup_action"}.items():
        assert (action in context) == (stage == owner), (stage, action)
    if stage == "post":
        context["execute_argv"] = lambda *argv: "ActiveState=active\nUnitFileState=enabled"
        step = {"kind":"service", "arguments":["nvidia-dcgm.service","start","enable","dcgm"], "readback":[]}
        context["probe"] = lambda *argv: ("0 GPUs found", "")
        assert context["implementation_action"](step, False)["status"] == "drift"
        context["probe"] = lambda *argv: ("8 GPUs found", "")
        assert context["implementation_action"](step, False)["status"] == "aligned"
        step["arguments"][3] = "containerd"
        context["probe"] = lambda *argv: ("Client: present", "")
        assert context["implementation_action"](step, False)["status"] == "drift"
        context["probe"] = lambda *argv: ("Client: present\nServer: available", "")
        assert context["implementation_action"](step, False)["status"] == "aligned"

    if stage == "network":
        steps = data["input"]["steps"]
        context["restore_step_arguments"](steps)
        context["apply_network_group"] = lambda settings, apply, *trial: (json.loads(settings[0]["value"]), apply)
        result, applied = context["implementation_action"](steps[0], False)
        assert result == json.loads(data["expected"]) and applied is False
`
	data, _ := json.Marshal(map[string]any{"scripts": scripts, "input": json.RawMessage(art.InputJson), "expected": spec})
	cmd := exec.Command(python, "-c", check)
	cmd.Stdin = strings.NewReader(string(data))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stage execution: %v %s", err, output)
	}
	legacy := "frozen legacy source\n"
	source, old := previewFlowsArtifact(legacy, host, network, 1)
	var previous struct {
		Steps []h.ProvisionImplementationStep
	}
	if source != legacy || json.Unmarshal([]byte(old.InputJson), &previous) != nil || len(previous.Steps) != 1 ||
		previous.Steps[0].Arguments[0] != host.Input.Steps[0].Arguments[0] {
		t.Fatal("legacy source or wire arguments changed")
	}
	source, empty := previewFlowsArtifact(implementationScript, host, "disk", 0)
	if source != "" || len(empty.Rounds) != 0 || len(empty.Sections) != 0 {
		t.Fatal("empty stage displayed commands")
	}
}
