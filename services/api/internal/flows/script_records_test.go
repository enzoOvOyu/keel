package flows

import (
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestHistoricalScriptRecordKeepsOnlySubmittedInputs(t *testing.T) {
	batch, _ := json.Marshal(wbObject{"script_base64": base64.StdEncoding.EncodeToString([]byte("echo ready")), "parameters": wbObject{"ENV": "test"}, "private_key_secret": "control-plane", "known_hosts": "internal"})
	execution := wbObject{"inputs": wbObject{"batch": string(batch), "targets": `[{"asset_id":"device","input":{"commands":["one","two"]}}]`}}
	inputs := nativeBatchInputs(execution)
	if inputs["script"] != "echo ready" || wbMap(inputs["parameters"])["ENV"] != "test" || inputs["private_key_secret"] != nil || inputs["known_hosts"] != nil {
		t.Fatalf("unexpected record: %v", inputs)
	}
	if targets := nativeBatchTargets(execution); len(targets) != 1 || wbMap(targets[0])["asset_id"] != "device" {
		t.Fatalf("unexpected frozen targets: %v", targets)
	}
}

func TestLatestScriptUnitsKeepAttemptsOnOriginalUnit(t *testing.T) {
	child := func(id, date string) wbObject {
		return wbObject{"id": id, "loopRun": wbObject{"value": `{"asset_id":"ci","host":"unit"}`}, "state": wbObject{"startDate": date}}
	}
	current := latestScriptUnits([]any{child("new", "2026-11-18T02:05:00Z"), child("old", "2026-11-18T02:00:00Z")})
	if len(current) != 1 || current["ci"]["id"] != "new" {
		t.Fatalf("unexpected attempt projection: %v", current)
	}
}

func TestTaskReportIdentifiesSubmittedStructuredResultProducer(t *testing.T) {
	id := uuid.NewString()
	presentation := wbObject{"task_output_unit_id": id}
	request := wbObject{
		"name": "report", "script": wbObject{"language": "shell", "content": "echo report"},
		"targets":      []any{wbObject{"asset_id": id, "host": "fixture", "username": "keel"}},
		"presentation": presentation, "result_schema_version": "qa.report.v1",
	}
	s := &Service{}
	r := httptest.NewRequest("POST", "/flows/script-batches", nil)
	if _, _, _, err := s.scriptInput(r, request); err != nil {
		t.Fatal(err)
	}
	delete(request, "result_schema_version")
	if _, _, _, err := s.scriptInput(r, request); err == nil {
		t.Fatal("expected the report producer to require a structured result version")
	}
}

func TestLogAnalysisSampleRedactsCredentialsAndKeepsEvidence(t *testing.T) {
	rows := []any{
		wbObject{"message": "token=private-bearer and host unreachable", "level": "ERROR"},
		wbObject{"message": "-----BEGIN OPENSSH PRIVATE KEY-----"},
		wbObject{"message": "secret-body"},
		wbObject{"message": "-----END OPENSSH PRIVATE KEY-----"},
		wbObject{"message": "connection timed out"},
	}
	out := appendLogSample(nil, rows, "unit")
	data, _ := json.Marshal(out)
	if len(out) != 5 || out[0]["line"] != 1 || out[0]["unit"] != "unit" ||
		strings.Contains(string(data), "private-bearer") || strings.Contains(string(data), "secret-body") ||
		!strings.Contains(string(data), "connection timed out") {
		t.Fatalf("unexpected sample: %s", data)
	}
}
