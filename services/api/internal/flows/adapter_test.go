package flows

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAdapterSessionAndPinnedExecution(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/login" {
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["password"] != "server-only" {
				t.Error("bad server credential")
			}
			http.SetCookie(w, &http.Cookie{Name: "BASIC_AUTH", Value: "session", Path: "/"})
			w.WriteHeader(204)
			return
		}
		if r.URL.Path == "/ui/" {
			_, _ = w.Write([]byte(`<meta name="csrf-token" content="test-csrf">`))
			return
		}
		if _, e := r.Cookie("BASIC_AUTH"); e != nil {
			t.Error("session missing")
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("basic credentials leaked")
		}
		if r.Method == "POST" {
			calls++
			if r.URL.Query().Get("revision") != "7" || r.URL.Query().Get("labels") != "keel_execution_id:keel-id" {
				t.Error("unpinned execution")
			}
			if e := r.ParseMultipartForm(1 << 20); e != nil {
				t.Fatal(e)
			}
			var env map[string]any
			if json.Unmarshal([]byte(r.FormValue("keel_request")), &env) != nil || env["project_id"] != "project" {
				t.Error("envelope missing")
			}
		}
		_, _ = w.Write([]byte(`{"id":"native-id","namespace":"keel.project","flowId":"check","flowRevision":7,"state":{"current":"SUCCESS"},"outputs":{"domain":"fabric","message":"ok"}}`))
	}))
	defer server.Close()
	a := &Adapter{BaseURL: server.URL, Username: "service", Password: "server-only"}
	ex, e := a.Launch(context.Background(), "keel.project", "check", 7, "keel-id", map[string]any{"project_id": "project"})
	if e != nil || ex.ID != "native-id" || ex.FlowRevision != 7 {
		t.Fatalf("%+v %v", ex, e)
	}
	if calls != 1 {
		t.Fatal("duplicate dispatch")
	}
	if state("SUCCESS") != "success" || state("KILLED") != "cancelled" || state("new_state") != "unknown" {
		t.Fatal("state mapping")
	}
}
func TestIndependentJobContracts(t *testing.T) {
	d := definitions()
	if validate(d[0].InputSchema, map[string]any{"message": "ok"}) != nil {
		t.Fatal("fabric input")
	}
	if validate(d[1].InputSchema, map[string]any{"note": "ok"}) != nil {
		t.Fatal("provision input")
	}
	if validate(d[0].InputSchema, map[string]any{"note": "ok"}) == nil {
		t.Fatal("cross-domain input accepted")
	}
	if validate(d[0].OutputSchema, map[string]any{"domain": "provision", "message": "ok"}) == nil {
		t.Fatal("cross-domain output accepted")
	}
	if checkNamespaces(map[string]any{"namespace": "other"}, "own", true) == nil {
		t.Fatal("cross namespace accepted")
	}
	if checkNamespaces(map[string]any{"namespace": "own"}, "own", true) != nil {
		t.Fatal("own namespace rejected")
	}
	if checkNamespaces(map[string]any{}, "own", true) == nil {
		t.Fatal("missing namespace accepted")
	}
}
func TestNativeFlowCreateScope(t *testing.T) {
	p := uuid.MustParse("76cd3c7c-9648-4418-b437-f04f466086e6")
	r := httptest.NewRequest("POST", "/", nil)
	s := &Service{}
	if e := s.authorizeNative(r, p, namespace(p), "/api/v1/main/flows", []byte("id: demo\nnamespace: "+namespace(p)+"\ntasks: []")); e != nil {
		t.Fatal(e)
	}
}

func TestNativeScopeDoesNotBlockDraftValidation(t *testing.T) {
	s := &Service{}
	p := uuid.New()
	if e := s.authorizeNative(httptest.NewRequest("POST", "/", nil), p, namespace(p), "/api/v1/main/flows/validate", []byte("tasks:\n - id: [")); e != nil {
		t.Fatal("native validator must own draft syntax errors", e)
	}
	if checkNamespaces([]any{map[string]any{"id": "missing_namespace"}}, "own", true) == nil {
		t.Fatal("bulk item escaped namespace ownership")
	}
	if validateNativeSources([]byte("id: allowed\nnamespace: own\ntasks: []\n---\nid: foreign\nnamespace: other\ntasks: []"), "own") == nil {
		t.Fatal("second YAML document escaped namespace ownership")
	}
}

// The native SSH plugin omits null object members; both omission and explicit
// null must retain "not reported", not reject an otherwise valid discovery.
func TestFabricNativeCollectionContract(t *testing.T) {
	d := fabricCollectionDefinition()
	for _, entry := range []struct {
		file   string
		schema map[string]any
	}{{"FabricCollectParameters.json", d.InputSchema}, {"FabricCollectionOutput.json", d.OutputSchema}} {
		raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "examples", "payloads", entry.file))
		if e != nil {
			t.Fatal(e)
		}
		var payload map[string]any
		if e = json.Unmarshal(raw, &payload); e != nil {
			t.Fatal(e)
		}
		if e = validate(entry.schema, payload); e != nil {
			t.Fatal(entry.file, e)
		}
		if entry.file == "FabricCollectionOutput.json" {
			targets := payload["targets"].([]any)
			target := targets[0].(map[string]any)
			target["error"] = nil
			if e = validate(entry.schema, payload); e != nil {
				t.Fatal("nullable value", e)
			}
			target["asset_id"] = "hostname-is-not-a-stable-ci"
			if validate(entry.schema, payload) == nil {
				t.Fatal("invalid target identity accepted")
			}
		}
	}
}
