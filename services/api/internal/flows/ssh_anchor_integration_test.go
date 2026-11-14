package flows

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/secretstore"
)

// Opt-in fixture only: reuse the real SecretStore instead of introducing SSH credential services.
func TestSSHAnchorCredentialFixture(t *testing.T) {
	if os.Getenv("KEEL_FLOWS_SSH_ACCEPTANCE") != "1" {
		t.Skip("requires isolated non-production SSH fixture")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	owner := "flows-stage1-ssh-acceptance"
	if os.Getenv("KEEL_FLOWS_SSH_CLEANUP") == "1" {
		_, err = pool.Exec(ctx, `DELETE FROM platform.secret_record WHERE owner=$1 AND scope='platform' AND purpose IN ('ssh_private_key','ssh_known_hosts')`, owner)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	version := os.Getenv("KEEL_SECRET_KEY_VERSION")
	if version == "" {
		version = "v1"
	}
	store, err := secretstore.New(database.New(pool), version, map[string]string{version: os.Getenv("KEEL_SECRET_MASTER_KEY")})
	if err != nil {
		t.Fatal(err)
	}
	root := os.Getenv("KEEL_FLOWS_SSH_FIXTURE")
	env := []string{}
	for _, entry := range []struct{ file, purpose, variable string }{
		{"client_key", "ssh_private_key", "SECRET_KEEL_SSH_PRIVATE_KEY"},
		{"known_hosts", "ssh_known_hosts", "SECRET_KEEL_SSH_KNOWN_HOSTS"},
	} {
		value, e := os.ReadFile(filepath.Join(root, entry.file))
		if e != nil {
			t.Fatal(e)
		}
		identity := secretstore.Identity{Purpose: entry.purpose, Scope: "platform", Owner: owner}
		ref, e := store.Bootstrap(ctx, identity, value)
		if e != nil {
			t.Fatal(e)
		}
		restored, e := store.Get(ctx, ref, identity)
		if e != nil || !bytes.Equal(restored, value) {
			t.Fatal("credential roundtrip failed")
		}
		env = append(env, entry.variable+"="+base64.StdEncoding.EncodeToString(restored))
		clear(value)
		clear(restored)
	}
	if err = os.WriteFile(filepath.Join(root, "runtime.env"), []byte(strings.Join(env, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSSHAnchorLive(t *testing.T) {
	if os.Getenv("KEEL_FLOWS_SSH_ACCEPTANCE") != "1" {
		t.Skip("requires Docker Runner and non-production SSH fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	a := &Adapter{BaseURL: os.Getenv("KESTRA_URL"), Username: os.Getenv("KESTRA_ADMIN_USERNAME"), Password: os.Getenv("KESTRA_ADMIN_PASSWORD")}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var project uuid.UUID
	if err = pool.QueryRow(ctx, `SELECT project_id FROM project.project WHERE name=$1 AND status<>'archived' LIMIT 1`, os.Getenv("KEEL_FLOWS_SSH_PROJECT")).Scan(&project); err != nil {
		t.Fatal(err)
	}
	ns := namespace(project)
	fixture := os.Getenv("KEEL_FLOWS_SSH_FIXTURE")
	root := "/workspace/infra/dev/kestra/ssh-anchor"
	source, err := os.ReadFile(filepath.Join(root, "acceptance-flow.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	id := "keel_stage1_ssh_" + time.Now().UTC().Format("20060102_150405")
	source = bytes.ReplaceAll(source, []byte("replaced_by_project_namespace"), []byte(ns))
	source = bytes.Replace(source, []byte("keel_stage1_ssh_acceptance"), []byte(id), 1)
	call := func(method, path, typ string, body []byte) []byte {
		t.Helper()
		b, _, e := a.Do(ctx, method, path, typ, body)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	var validation any
	if json.Unmarshal(call("POST", "/api/v1/main/flows/validate", "application/x-yaml", source), &validation) != nil || !validFlowValidation(validation) {
		t.Fatalf("native validation failed: %v", validation)
	}
	var flow struct {
		Revision int `json:"revision"`
	}
	if json.Unmarshal(call("POST", "/api/v1/main/flows", "application/x-yaml", source), &flow) != nil || flow.Revision < 1 {
		t.Fatal("saved revision missing")
	}
	// The existing namespace file service holds the script; a fixed revision is read and uploaded as native FILE input.
	script := []byte("set -eu\nprintf 'KEEL_SSH_ACCEPTANCE_OK\\n'\nuname -s\n")
	path := "/scripts/" + id + ".sh"
	// Namespace upload uses the same native multipart writer as other API uploads.
	body, contentType := namespaceFileForm(t, script)
	call("POST", "/api/v1/main/namespaces/"+ns+"/files?path="+url.QueryEscape(path), contentType, body)
	var revisions []struct {
		Revision int `json:"revision"`
	}
	if json.Unmarshal(call("GET", "/api/v1/main/namespaces/"+ns+"/files/revisions?path="+url.QueryEscape(path), "", nil), &revisions) != nil || len(revisions) == 0 {
		t.Fatal("file revision missing")
	}
	fileRevision := revisions[0].Revision
	pinned := call("GET", fmt.Sprintf("/api/v1/main/namespaces/%s/files?path=%s&revision=%d", ns, url.QueryEscape(path), fileRevision), "", nil)
	if !bytes.Equal(pinned, script) {
		t.Fatal("pinned script differs")
	}
	ex, err := a.LaunchFlow(ctx, ns, id, flow.Revision, []string{"keel_stage:stage1_ssh_acceptance"}, nil, map[string][]byte{"script": pinned})
	if err != nil {
		t.Fatal(err)
	}
	var execution struct {
		ID           string `json:"id"`
		FlowRevision int    `json:"flowRevision"`
		State        struct {
			Current string `json:"current"`
		} `json:"state"`
		TaskRunList []struct {
			ID     string `json:"id"`
			TaskID string `json:"taskId"`
		} `json:"taskRunList"`
	}
	for {
		data := call("GET", "/api/v1/main/executions/"+ex.ID, "", nil)
		if json.Unmarshal(data, &execution) != nil {
			t.Fatal("execution decode failed")
		}
		if terminalState(state(execution.State.Current)) {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("execution timed out; do not blindly relaunch")
		case <-time.After(time.Second):
		}
	}
	if execution.State.Current != "SUCCESS" {
		t.Fatalf("SSH execution %s ended %s; inspect native logs", ex.ID, execution.State.Current)
	}
	if execution.FlowRevision != flow.Revision || len(execution.TaskRunList) != 1 {
		t.Fatal("execution revision/task identity mismatch")
	}
	taskRun := execution.TaskRunList[0].ID
	var outputs struct {
		OutputFiles map[string]string `json:"outputFiles"`
	}
	if json.Unmarshal(call("GET", "/api/v1/main/outputs/tasks/"+ex.ID+"/"+taskRun, "", nil), &outputs) != nil {
		t.Fatal("task outputs decode failed")
	}
	files := map[string][]byte{}
	for _, name := range []string{"result.json", "stdout.txt", "stderr.txt"} {
		uri := outputs.OutputFiles[name]
		if uri == "" {
			t.Fatalf("missing %s in TaskRun output", name)
		}
		files[name] = call("GET", "/api/v1/main/executions/"+ex.ID+"/file?path="+url.QueryEscape(uri), "", nil)
	}
	if !bytes.Contains(files["stdout.txt"], []byte("KEEL_SSH_ACCEPTANCE_OK")) {
		t.Fatal("SSH stdout marker missing")
	}
	var result struct {
		Targets []struct {
			TargetID string `json:"target_id"`
			Status   string `json:"status"`
			ExitCode int    `json:"exit_code"`
		} `json:"targets"`
	}
	if json.Unmarshal(files["result.json"], &result) != nil || len(result.Targets) != 1 || result.Targets[0].Status != "success" || result.Targets[0].ExitCode != 0 {
		t.Fatal("device output missing or failed")
	}
	logs := call("GET", "/api/v1/main/logs/search?size=50&filters[executionId][EQUALS]="+ex.ID, "", nil)
	// Evidence contains only public execution IDs and output. Secrets must never leave the runtime fixture.
	key, err := os.ReadFile(filepath.Join(fixture, "client_key"))
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{source, logs, files["result.json"], files["stdout.txt"], files["stderr.txt"]} {
		if bytes.Contains(b, key) || bytes.Contains(b, []byte("BEGIN OPENSSH PRIVATE KEY")) {
			t.Fatal("credential leaked into source/output/logs")
		}
	}
	clear(key)
	digest := sha256.Sum256(script)
	evidence := map[string]any{"project_id": project, "namespace": ns, "flow_id": id, "flow_revision": flow.Revision, "execution_id": ex.ID, "task_run_id": taskRun, "native_state": execution.State.Current, "script_path": path, "script_revision": fileRevision, "script_sha256": hex.EncodeToString(digest[:]), "strict_host_key_checking": true, "result": json.RawMessage(files["result.json"]), "stdout": string(files["stdout.txt"]), "stderr": string(files["stderr.txt"]), "verified_at": time.Now().UTC()}
	encoded, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(os.Getenv("KEEL_FLOWS_SSH_EVIDENCE"), append(encoded, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("real SSH succeeded: execution=%s revision=%d task_run=%s", ex.ID, flow.Revision, taskRun)
}

func namespaceFileForm(t *testing.T, value []byte) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	part, err := form.CreateFormFile("fileContent", "engineering-check.sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(value); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), form.FormDataContentType()
}
