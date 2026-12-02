package flows

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestDirectScriptInputDoesNotRequireJobOrFlow(t *testing.T) {
	s := &Service{}
	body := wbObject{"name": "install", "script": wbObject{"language": "shell", "content": "echo '{{ preserved }}'\n"}, "targets": []any{wbObject{"asset_id": uuid.NewString(), "host": "node-01", "username": "operator"}}}
	content, targets, ids, err := s.scriptInput(httptest.NewRequest("POST", "/", nil), body)
	if err != nil || string(content) != "echo '{{ preserved }}'\n" || len(ids) != 1 || wbMap(targets[0])["port"] != 22 {
		t.Fatal(string(content), targets, ids, err)
	}
}
func TestDirectScriptRejectsAmbiguousOrUnsafeInputs(t *testing.T) {
	for _, kind := range []string{"dual-source", "host-command", "invalid-user", "zero-port", "duplicate", "reserved-env", "invalid-node-input", "large-node-input", "invalid-result-version"} {
		t.Run(kind, func(t *testing.T) {
			id := uuid.NewString()
			body := wbObject{"name": "test", "script": wbObject{"language": "shell", "content": "echo ok"}, "targets": []any{wbObject{"asset_id": id, "host": "node-01", "username": "operator"}}}
			target := wbMap(wbArray(body["targets"])[0])
			switch kind {
			case "dual-source":
				wbMap(body["script"])["file_ref"] = "signed-ref"
			case "host-command":
				target["host"] = "node;id"
			case "invalid-user":
				target["username"] = "root;id"
			case "zero-port":
				target["port"] = 0
			case "duplicate":
				body["targets"] = append(wbArray(body["targets"]), target)
			case "reserved-env":
				body["parameters"] = wbObject{"KEEL_TARGET_ID": "fake"}
			case "invalid-node-input":
				target["input"] = []string{"not an object"}
			case "large-node-input":
				target["input"] = wbObject{"value": strings.Repeat("x", 32768)}
			case "invalid-result-version":
				body["result_schema_version"] = "invalid version"
			}
			if _, _, _, e := (&Service{}).scriptInput(httptest.NewRequest("POST", "/", nil), body); e == nil {
				t.Fatal("accepted", kind)
			}
		})
	}
}
func TestScriptProfilesAreProjectScoped(t *testing.T) {
	project := uuid.New()
	data, _ := json.Marshal([]scriptSSHProfile{{ID: "key", Name: "anchor", Projects: []string{project.String()}, Image: "sha256:abc", Network: "dev", KeySecret: "SSH_KEY", KnownHosts: "host ssh-ed25519 PUBLIC"}})
	t.Setenv("KEEL_FLOWS_SCRIPT_SSH_PROFILES", string(data))
	own, e := scriptProfiles(project)
	if e != nil || len(own) != 1 {
		t.Fatal(own, e)
	}
	foreign, e := scriptProfiles(uuid.New())
	if e != nil || len(foreign) != 0 {
		t.Fatal(foreign, e)
	}
}
func TestManagedScriptTemplateIsPinnedAndUsesNativeLoop(t *testing.T) {
	profile := &scriptSSHProfile{Image: "sha256:abc", Network: "dev"}
	source, id := scriptBatchTemplate("keel.project", profile, 2, 60)
	same, id2 := scriptBatchTemplate("keel.project", profile, 2, 60)
	_, changed := scriptBatchTemplate("keel.project", profile, 3, 60)
	if source != same || id != id2 || id == changed {
		t.Fatal("template identity")
	}
	for _, part := range []string{"io.kestra.plugin.core.flow.Loop", "concurrencyLimit: 2", "pullPolicy: NEVER", "StrictHostKeyChecking=yes", "result.json", "keel_script_batch_template"} {
		if !strings.Contains(source, part) {
			t.Fatal("missing", part)
		}
	}
	if !strings.Contains(source, "keel_batch.json: '{{ inputs.batch | toJson }}'") || strings.Contains(source, "KEEL_BATCH_B64") {
		t.Fatal("the script batch payload must travel in an input file")
	}
}

func TestScriptBatchRuntimeDoesNotTreatParentSuccessAsDeviceSuccess(t *testing.T) {
	parent := wbObject{"state": wbObject{"current": "SUCCESS"}}
	if got := scriptBatchRuntime(parent, 3, 3, 1); got["status"] != "failed" || got["completed_count"] != 3 {
		t.Fatal(got)
	}
	if got := scriptBatchRuntime(parent, 3, 2, 0); got["status"] != "unknown" {
		t.Fatal(got)
	}
	if got := scriptBatchRuntime(parent, 3, 3, 0); got["status"] != "success" {
		t.Fatal(got)
	}
}
