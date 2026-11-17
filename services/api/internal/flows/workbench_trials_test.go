package flows

import (
	"gopkg.in/yaml.v3"
	f "keel/services/api/internal/flowsclient"
	"strings"
	"testing"
)

func trialFixture() (f.WorkbenchScriptTrialRequest, f.WorkbenchExecutionEnvironment) {
	image := "sha256:" + strings.Repeat("a", 64)
	in := f.WorkbenchScriptTrialRequest{Source: "id: source\nnamespace: keel.test\ntriggers:\n  - id: scheduled\n    type: io.kestra.plugin.core.trigger.Schedule\n    cron: '* * * * *'\ntasks:\n  - id: script\n    type: io.kestra.plugin.scripts.shell.Commands\n    commands: ['echo hello; exit 7']\n    beforeCommands: ['ssh production reboot']\n    taskRunner:\n      type: io.kestra.plugin.core.runner.Process\n      privileged: true\n", TaskId: "script", EnvironmentId: "ubuntu", Inputs: map[string]any{}, EnvironmentVariables: map[string]string{}, Files: map[string]string{}}
	return in, f.WorkbenchExecutionEnvironment{EnvironmentId: "ubuntu", Available: true, ImageRef: &image}
}
func TestScriptTrialIsPinnedIsolatedAndPreservesOriginal(t *testing.T) {
	in, env := trialFixture()
	entryPoint := []string{"/usr/local/bin/keel-nvue-entrypoint"}
	env.EntryPoint = &entryPoint
	original := in.Source
	source, err := buildScriptTrial(in, env, "keel.test", "keel_dry_run_test")
	if err != nil {
		t.Fatal(err)
	}
	var doc wbObject
	if err = yaml.Unmarshal([]byte(source), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["triggers"] != nil || strings.Contains(source, "ssh production") || in.Source != original {
		t.Fatal("original hooks/flow changed or copied")
	}
	task := wbMap(wbArray(doc["tasks"])[0])
	runner := wbMap(task["taskRunner"])
	if runner["networkMode"] != "none" || runner["privileged"] != false || runner["type"] != "io.kestra.plugin.scripts.runner.docker.Docker" || task["containerImage"] != *env.ImageRef {
		t.Fatal("runner/image isolation lost")
	}
	if wbString(wbArray(runner["entryPoint"])[0]) != entryPoint[0] || wbMap(runner["memory"])["memory"] != "1024MB" {
		t.Fatal("verified environment startup or memory limit lost")
	}
	wrapper := wbString(wbArray(task["commands"])[0])
	if !strings.Contains(wrapper, "_keel_status=$?") || !strings.Contains(wrapper, "keel_trial_exit_code") || !strings.Contains(wrapper, "exit 0") {
		t.Fatal("script result must be captured separately from collector state")
	}
}
func TestScriptTrialRejectsUnavailableContextAndSupportsExplicitOverrides(t *testing.T) {
	in, env := trialFixture()
	in.Source = "id: source\nnamespace: keel.test\ntasks:\n  - id: script\n    type: io.kestra.plugin.scripts.python.Script\n    script: print('local test')\n    env:\n      TARGET: '{{ item.value }}'\n"
	if _, err := buildScriptTrial(in, env, "keel.test", "test"); err == nil {
		t.Fatal("missing loop context silently accepted")
	}
	in.EnvironmentVariables["TARGET"] = "test-device"
	source, err := buildScriptTrial(in, env, "keel.test", "test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(source, "test-device") || strings.Contains(source, "item.value") {
		t.Fatal("override not applied")
	}
	in.Source = strings.Replace(in.Source, "print('local test')", "{{ secret('DEVICE_KEY') }}", 1)
	if _, err = buildScriptTrial(in, env, "keel.test", "test"); err == nil {
		t.Fatal("secret inherited")
	}
}
func TestScriptTrialRejectsPathsOtherProjectAndUnsupportedTask(t *testing.T) {
	in, env := trialFixture()
	for _, name := range []string{"../outside", "/etc/passwd", ".keel_payload.sh", "a/../../outside", "bad\\file"} {
		in.Files = map[string]string{name: "data"}
		if _, err := buildScriptTrial(in, env, "keel.test", "test"); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	in.Files = map[string]string{"data/config.json": "{}"}
	if _, err := buildScriptTrial(in, env, "keel.test", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := buildScriptTrial(in, env, "keel.other", "test"); err == nil {
		t.Fatal("cross-project source accepted")
	}
	in.Source = strings.Replace(in.Source, "io.kestra.plugin.scripts.shell.Commands", "io.kestra.plugin.core.flow.Subflow", 1)
	if _, err := buildScriptTrial(in, env, "keel.test", "test"); err == nil {
		t.Fatal("non-script executed")
	}
}
