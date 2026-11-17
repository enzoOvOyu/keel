package flows

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

//go:embed execution-environments.json
var defaultExecutionEnvironments []byte

func executionEnvironments() ([]f.WorkbenchExecutionEnvironment, error) {
	data := defaultExecutionEnvironments
	if file := os.Getenv("KEEL_FLOWS_EXECUTION_ENVIRONMENTS_FILE"); file != "" {
		var err error
		data, err = os.ReadFile(file)
		if err != nil {
			return nil, err
		}
	}
	var catalog struct {
		Items []f.WorkbenchExecutionEnvironment `json:"items"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		return nil, err
	}
	return catalog.Items, nil
}
func (s *Service) wbEnvironments(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "flows.read", false); err != nil {
		return err
	}
	entries, err := executionEnvironments()
	if err != nil {
		return iam.Unavailable
	}
	iam.JSON(w, 200, map[string]any{"items": entries})
	return nil
}
func trialProblem(code, message string) error {
	return &iam.Failure{Status: 422, Code: code, Message: message}
}

var trialUnavailableContext = regexp.MustCompile(`(?is)\{[{%].*?\b(secret\s*\(|kv\s*\(|read\s*\(|render\s*\(|outputs\b|item\b|trigger\b|taskrun\b|execution\b).*?[}%]\}`)
var trialEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// A trial takes only the selected script and explicit test inputs. It does not
// inherit executable hooks, device credentials, namespace files, triggers or runner settings.
func buildScriptTrial(in f.WorkbenchScriptTrialRequest, environment f.WorkbenchExecutionEnvironment, ns, id string) (string, error) {
	if len(in.Source) == 0 || len(in.Source) > 262144 {
		return "", iam.Invalid
	}
	var root wbObject
	if yaml.Unmarshal([]byte(in.Source), &root) != nil {
		return "", iam.Invalid
	}
	if wbString(root["namespace"]) != ns {
		return "", iam.Missing
	}
	var selected wbObject
	count := 0
	var visit func(any)
	visit = func(value any) {
		switch node := value.(type) {
		case map[string]any:
			if node["id"] == in.TaskId && strings.HasPrefix(wbString(node["type"]), "io.kestra.plugin.") {
				selected = node
				count++
			}
			for _, key := range []string{"tasks", "task", "then", "else", "errors", "finally"} {
				visit(node[key])
			}
		case []any:
			for _, child := range node {
				visit(child)
			}
		}
	}
	for _, key := range []string{"tasks", "errors", "finally"} {
		visit(root[key])
	}
	if count != 1 {
		return "", trialProblem("TRIAL_TASK_REQUIRED", "Select one uniquely identified Shell or Python task")
	}
	typ := wbString(selected["type"])
	language := "shell"
	filename := ".keel_payload.sh"
	command := "bash .keel_payload.sh"
	var script string
	switch typ {
	case "io.kestra.plugin.scripts.shell.Commands":
		switch commands := selected["commands"].(type) {
		case []any:
			var lines []string
			for _, line := range commands {
				value, ok := line.(string)
				if !ok {
					return "", iam.Invalid
				}
				lines = append(lines, value)
			}
			script = strings.Join(lines, "\n")
		case string:
			script = commands
		default:
			return "", iam.Invalid
		}
	case "io.kestra.plugin.scripts.shell.Script":
		script = wbString(selected["script"])
	case "io.kestra.plugin.scripts.python.Script":
		language = "python"
		filename = ".keel_payload.py"
		command = "python3 .keel_payload.py"
		script = wbString(selected["script"])
	default:
		return "", trialProblem("TRIAL_TASK_UNSUPPORTED", "Container dry-run supports Shell and Python scripts")
	}
	if language == "shell" && selected["failFast"] != false {
		script = "set -e\n" + script
	}
	env := wbMap(selected["env"])
	for name, value := range in.EnvironmentVariables {
		if !trialEnvName.MatchString(name) {
			return "", iam.Invalid
		}
		env[name] = value
	}
	files := wbObject{filename: script}
	for name, value := range in.Files {
		if path.IsAbs(name) || path.Clean(name) != name || strings.HasPrefix(name, ".keel_") || strings.Contains(name, "\\") || strings.Contains(name, "\x00") || name == "." || name == ".." || strings.HasPrefix(name, "../") {
			return "", trialProblem("TRIAL_FILE_PATH", "Test files require a relative path outside the reserved .keel_ names")
		}
		files[name] = value
	}
	// Native Pebble inputs/vars remain available. Context that cannot exist in a
	// standalone script must be supplied explicitly rather than silently fabricated.
	contextData, _ := json.Marshal([]any{files, env, root["variables"]})
	if trialUnavailableContext.Match(contextData) {
		return "", trialProblem("TRIAL_CONTEXT_REQUIRED", "This script references a secret, prior task, loop or runtime context. Replace it with explicit local test inputs/environment values before running")
	}
	inputs := wbArray(root["inputs"])
	for _, raw := range inputs {
		entry := wbMap(raw)
		if entry["type"] == "SECRET" || entry["type"] == "FILE" {
			return "", trialProblem("TRIAL_INPUT_UNSUPPORTED", "Secret and FILE flow inputs are not imported into container dry-run; provide local test environment values/files")
		}
	}
	if environment.ImageRef == nil || !strings.HasPrefix(*environment.ImageRef, "sha256:") {
		return "", trialProblem("TRIAL_ENVIRONMENT_UNVERIFIED", "The environment has no verified immutable image")
	}
	sourceHash := wbSourceHash(in.Source)
	wrapper := fmt.Sprintf(`set +e
%s > .keel_stdout.txt 2> .keel_stderr.txt
_keel_status=$?
cat .keel_stdout.txt
cat .keel_stderr.txt >&2
python3 - "$_keel_status" <<'KEEL_RESULT'
import json, sys
result = {"exit_code": int(sys.argv[1]), "source_hash": %q, "task_id": %q, "environment_id": %q, "image_ref": %q}
with open('.keel_result.json', 'w') as stream:
    json.dump(result, stream)
print('::' + json.dumps({"outputs": {"keel_trial_exit_code": result["exit_code"], "keel_trial_source_hash": result["source_hash"]}}) + '::')
KEEL_RESULT
exit 0
`, command, sourceHash, in.TaskId, environment.EnvironmentId, *environment.ImageRef)
	outputFiles := []any{".keel_stdout.txt", ".keel_stderr.txt", ".keel_result.json"}
	for _, pattern := range wbArray(selected["outputFiles"]) {
		outputFiles = append(outputFiles, pattern)
	}
	task := wbObject{"id": "script_trial", "type": "io.kestra.plugin.scripts.shell.Commands", "containerImage": *environment.ImageRef, "taskRunner": wbObject{"type": "io.kestra.plugin.scripts.runner.docker.Docker", "pullPolicy": "NEVER", "networkMode": "none", "privileged": false, "cpu": wbObject{"cpus": 1}, "memory": wbObject{"memory": "1024MB"}}, "timeout": "PT2M", "failFast": false, "inputFiles": files, "env": env, "outputFiles": outputFiles, "commands": []any{wrapper}}
	if environment.EntryPoint != nil {
		wbMap(task["taskRunner"])["entryPoint"] = *environment.EntryPoint
	}
	flow := wbObject{"id": id, "namespace": ns, "description": "Keel isolated local container dry-run. Script exit code is in keel_trial_exit_code and .keel_result.json.", "labels": []any{wbObject{"key": "keel_script_trial", "value": "true"}, wbObject{"key": "keel_source_hash", "value": sourceHash}, wbObject{"key": "keel_environment_id", "value": in.EnvironmentId}, wbObject{"key": "keel_source_task", "value": in.TaskId}}, "tasks": []any{task}}
	if len(inputs) > 0 {
		flow["inputs"] = inputs
	}
	if root["variables"] != nil {
		flow["variables"] = root["variables"]
	}
	data, err := yaml.Marshal(flow)
	return string(data), err
}
func (s *Service) wbScriptTrial(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "autojobs.execution.launch", true)
	if err != nil {
		return err
	}
	actor := iam.Current(r)
	if !s.IAM.Allowed(r.Context(), actor.UserID, "flows.manage", actor.TenantID, &p, actor.DeploymentID) {
		return iam.Denied
	}
	var in f.WorkbenchScriptTrialRequest
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	fingerprint := hash(in)
	if previous, found, e := s.wbPreviousReceipt(r.Context(), p, r.Header.Get("Idempotency-Key"), fingerprint); e != nil {
		return e
	} else if found {
		return wbTyped[f.WorkbenchLaunchReceipt](w, 202, previous)
	}
	entries, e := executionEnvironments()
	if e != nil {
		return iam.Unavailable
	}
	var environment *f.WorkbenchExecutionEnvironment
	for i := range entries {
		if entries[i].EnvironmentId == in.EnvironmentId {
			environment = &entries[i]
			break
		}
	}
	if environment == nil || !environment.Available || environment.Kind != "container" {
		return trialProblem("TRIAL_ENVIRONMENT_UNAVAILABLE", "The selected environment is not verified and available for local container execution")
	}
	flowID := "keel_dry_run_" + hash([]any{p.String(), r.Header.Get("Idempotency-Key")})[:24]
	source, e := buildScriptTrial(in, *environment, namespace(p), flowID)
	if e != nil {
		return e
	}
	validated, e := s.wbValidateRaw(r.Context(), source)
	if e != nil {
		return e
	}
	if validated["valid"] != true {
		return trialProblem("TRIAL_VALIDATION_FAILED", fmt.Sprint(validated["diagnostics"]))
	}
	id, created, e := s.wbReserve(r, p, r.Header.Get("Idempotency-Key"), fingerprint, flowID, 1)
	if e != nil {
		return e
	}
	if created {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 45*time.Second)
		defer cancel()
		_, e = s.wbDo(ctx, "POST", "/api/v1/main/flows", "application/x-yaml", []byte(source))
		if e != nil {
			_, updateErr := s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET dispatch_state='failed',error=$2 WHERE request_id=$1`, id, e.Error())
			if updateErr != nil {
				return updateErr
			}
		} else {
			_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET dispatch_state='unknown' WHERE request_id=$1`, id)
			if e != nil {
				return e
			}
			inputs := map[string]string{}
			for key, value := range in.Inputs {
				if text, ok := value.(string); ok {
					inputs[key] = text
				} else {
					data, _ := json.Marshal(value)
					inputs[key] = string(data)
				}
			}
			ex, launchErr := s.Adapter.LaunchFlow(ctx, namespace(p), flowID, 1, []string{"keel_request_id:" + id.String(), "keel_script_trial:true"}, inputs, nil)
			if launchErr != nil {
				dispatch := "unknown"
				var native *RuntimeError
				if errors.As(launchErr, &native) && native.StatusCode >= 400 && native.StatusCode < 500 {
					dispatch = "failed"
				}
				_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET error=$2,dispatch_state=$3 WHERE request_id=$1`, id, launchErr.Error(), dispatch)
			} else {
				_, e = s.IAM.Pool.Exec(ctx, `UPDATE flows.workbench_command SET dispatch_state='dispatched',kestra_execution_id=$2 WHERE request_id=$1`, id, ex.ID)
			}
			if e != nil {
				return e
			}
		}
	}
	receipt, e := s.wbReadReceipt(r.Context(), p, id)
	if e != nil {
		return e
	}
	return wbTyped[f.WorkbenchLaunchReceipt](w, 202, receipt)
}
