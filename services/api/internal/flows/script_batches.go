package flows

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
	"gopkg.in/yaml.v3"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
)

//go:embed script_batch_driver.py
var scriptBatchDriver string

var scriptResultVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,119}$`)

type scriptSSHProfile struct {
	ID         string    `json:"credential_ref"`
	Name       string    `json:"name"`
	Projects   []string  `json:"project_ids"`
	Image      string    `json:"image_ref"`
	Network    string    `json:"network"`
	KeySecret  string    `json:"private_key_secret"`
	KnownHosts string    `json:"known_hosts"`
	SecretRef  uuid.UUID `json:"-"`
}

func scriptProfiles(project uuid.UUID) ([]scriptSSHProfile, error) {
	raw := os.Getenv("KEEL_FLOWS_SCRIPT_SSH_PROFILES")
	result := []scriptSSHProfile{}
	if raw == "" {
		return result, nil
	}
	var profiles []scriptSSHProfile
	if json.Unmarshal([]byte(raw), &profiles) != nil {
		return nil, trialProblem("SCRIPT_SSH_CONFIG", "Invalid deployment SSH profile configuration")
	}
	for _, profile := range profiles {
		for _, p := range profile.Projects {
			if p == project.String() {
				if profile.ID == "" || profile.Name == "" || !strings.HasPrefix(profile.Image, "sha256:") || profile.Network == "" || strings.TrimSpace(profile.KnownHosts) == "" || !regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`).MatchString(profile.KeySecret) {
					return nil, trialProblem("SCRIPT_SSH_CONFIG", "SSH profile requires a pinned image, trusted host keys and deployment secret reference")
				}
				result = append(result, profile)
				break
			}
		}
	}
	return result, nil
}

// ResolveScriptCredential returns a project profile reference. Existing callers
// can pass their stored Secret reference; secret resolution stays in Flows.
func (s *Service) ResolveScriptCredential(ctx context.Context, actor iam.Principal, ref string) (string, error) {
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &actor), http.MethodPost, "http://keel.internal/flows/script-batches", nil)
	project, err := s.scope(r, "autojobs.execution.launch", true)
	if err != nil {
		return "", err
	}
	profiles, err := s.projectScriptProfiles(ctx, project)
	if err != nil {
		return "", err
	}
	match := ""
	matches := 0
	for _, profile := range profiles {
		if ref != "" && profile.ID == ref {
			return profile.ID, nil
		}
		if ref == "" || profile.KeySecret == ref {
			match = profile.ID
			matches++
		}
	}
	if matches != 1 {
		return "", trialProblem("SCRIPT_CREDENTIAL_REQUIRED", "Select an SSH execution profile authorized for this project")
	}
	return match, nil
}
func (s *Service) scriptOptions(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	profiles, e := s.projectScriptProfiles(r.Context(), p)
	if e != nil {
		return e
	}
	items := []any{}
	for _, profile := range profiles {
		items = append(items, wbObject{"credential_ref": profile.ID, "name": profile.Name, "image_ref": profile.Image})
	}
	return wbTyped[f.ScriptBatchOptions](w, 200, wbObject{"profiles": items})
}
func (s *Service) submitScript(w http.ResponseWriter, r *http.Request) error {
	var in f.ScriptBatchSubmit
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	out, e := s.SubmitScriptBatch(r.Context(), *iam.Current(r), "flows", r.Header.Get("Idempotency-Key"), in)
	if e != nil {
		return e
	}
	iam.JSON(w, 202, out)
	return nil
}

// SubmitScriptBatch is shared by the engineering-task HTTP entry and owning
// Fabric/Provision application services. caller is trusted Go context, never a body field.
func (s *Service) SubmitScriptBatch(ctx context.Context, actor iam.Principal, caller, key string, in f.ScriptBatchSubmit) (out f.ScriptBatchSummary, err error) {
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &actor), http.MethodPost, "http://keel.internal/flows/script-batches", nil)
	r.Header.Set("Idempotency-Key", key)
	p, e := s.scope(r, "autojobs.execution.launch", true)
	if e != nil {
		return out, e
	}
	// Owning services authorize their business operation before calling this shared executor.
	// Flows enforces the same execution and target/project permissions for every caller.
	switch caller {
	case "flows", "fabric", "provision":
	default:
		return out, iam.Invalid
	}
	fingerprint := hash([]any{"direct-script", caller, actor.DeploymentID, in})
	if old, found, e := s.wbPreviousReceipt(r.Context(), p, key, fingerprint); e != nil {
		return out, e
	} else if found {
		id, e := uuid.Parse(wbString(old["request_id"]))
		if e != nil {
			return out, e
		}
		return s.readScriptSummary(ctx, p, actor.DeploymentID, id)
	}
	raw, _ := json.Marshal(in)
	if len(raw) > 1<<20 {
		return out, trialProblem("SCRIPT_BATCH_INPUT_TOO_LARGE", "Script batch input must be at most 1 MiB; split larger batches")
	}
	var request wbObject
	_ = json.Unmarshal(raw, &request)
	content, targets, ids, e := s.scriptInput(r, request)
	if e != nil {
		return out, e
	}
	if s.ValidateTargets == nil {
		return out, iam.Unavailable
	}
	if e = s.ValidateTargets(ctx, actor, p, actor.DeploymentID, ids, []string{}); e != nil {
		return out, e
	}
	profiles, e := s.projectScriptProfiles(ctx, p)
	if e != nil {
		return out, e
	}
	var profile *scriptSSHProfile
	for i := range profiles {
		if profiles[i].ID == wbString(request["credential_ref"]) {
			profile = &profiles[i]
			break
		}
	}
	if profile == nil {
		return out, &iam.Failure{Status: 403, Code: "SCRIPT_CREDENTIAL_SCOPE", Message: "Select an SSH execution profile authorized for this project"}
	}
	concurrency := wbInt(request["concurrency"])
	if _, supplied := request["concurrency"]; !supplied {
		concurrency = 10
	}
	timeout := wbInt(request["timeout_seconds"])
	if _, supplied := request["timeout_seconds"]; !supplied {
		timeout = 600
	}
	if concurrency < 1 || concurrency > 50 || timeout < 10 || timeout > 86400 {
		return out, iam.Invalid
	}
	var privateKey []byte
	if profile.SecretRef != uuid.Nil {
		if s.Secrets == nil || !s.Secrets.Available() {
			return out, iam.Unavailable
		}
		privateKey, e = s.Secrets.Get(ctx, profile.SecretRef, scriptKeyIdentity(p, profile.ID))
		if e != nil {
			return out, e
		}
		defer clear(privateKey)
	}
	language := wbString(wbMap(request["script"])["language"])
	source, flow := scriptBatchTemplate(namespace(p), profile, concurrency, timeout)
	targetMetadata := make([]wbObject, 0, len(targets))
	for _, raw := range targets {
		node := wbMap(raw)
		targetMetadata = append(targetMetadata, node)
	}
	metadata := wbObject{
		"targets": targetMetadata, "credential_ref": profile.ID, "concurrency": concurrency, "timeout_seconds": timeout,
		"presentation": request["presentation"],
		"shared":       wbObject{"script": string(content), "parameters": wbMap(request["parameters"]), "arguments": wbArray(request["arguments"])},
	}
	metadataBytes, _ := json.Marshal(metadata)
	id, created, e := s.wbReserveWith(r, p, key, fingerprint, flow, 1, func(tx pgx.Tx, id uuid.UUID) error {
		_, e := tx.Exec(ctx, `INSERT INTO flows.script_batch(batch_id,project_id,deployment_id,name,caller_module,business_ref,language,script_sha256,target_count,metadata)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, p, actor.DeploymentID, request["name"], caller, request["business_ref"], language, fmt.Sprintf("%x", sha256Bytes(content)), len(targets), metadataBytes)
		return e
	})
	if e != nil {
		return out, e
	}
	if created {
		dispatchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
		defer cancel()
		fail := func(problem error) error {
			_, e := s.IAM.Pool.Exec(dispatchCtx, `UPDATE flows.workbench_command SET dispatch_state='failed',error=$2 WHERE request_id=$1`, id, problem.Error())
			return e
		}
		// Content-addressed server template; no user Flow/Job registration or latest revision.
		current, status, readErr := s.Adapter.Do(dispatchCtx, "GET", "/api/v1/main/flows/"+namespace(p)+"/"+flow+"?source=true&revision=1", "", nil)
		if status == 404 {
			_, e = s.wbDo(dispatchCtx, "POST", "/api/v1/main/flows", "application/x-yaml", []byte(source))
		} else if readErr != nil {
			e = dependency(readErr)
		} else {
			var found wbObject
			_ = json.Unmarshal(current, &found)
			var got, want wbObject
			if yaml.Unmarshal([]byte(wbString(found["source"])), &got) != nil || yaml.Unmarshal([]byte(source), &want) != nil || hash(got) != hash(want) {
				e = trialProblem("SCRIPT_TEMPLATE_CONFLICT", "The internal execution template was changed; do not modify managed script batch templates")
			}
		}
		if e != nil {
			if updateErr := fail(e); updateErr != nil {
				return out, updateErr
			}
		} else {
			parameters := wbMap(request["parameters"])
			if parameters == nil {
				parameters = wbObject{}
			}
			arguments := wbArray(request["arguments"])
			batch := wbObject{"batch_id": id.String(), "script_base64": base64.StdEncoding.EncodeToString(content), "language": language, "parameters": parameters, "arguments": arguments, "known_hosts": profile.KnownHosts}
			if caller == "provision" {
				batch["provision_host"] = true
			}
			// Network appliance CLIs consume native commands, not a remote shell script.
			if caller == "fabric" && strings.HasPrefix(wbString(request["business_ref"]), "fabric:cli:") {
				batch["fabric_native_cli"] = true
			}
			if profile.SecretRef == uuid.Nil {
				batch["private_key_secret"] = profile.KeySecret
			}
			if version, ok := request["result_schema_version"]; ok {
				batch["result_schema_version"] = version
			}
			batchJSON, _ := json.Marshal(batch)
			targetJSON, _ := json.Marshal(targets)
			_, e = s.IAM.Pool.Exec(dispatchCtx, `UPDATE flows.workbench_command SET dispatch_state='unknown' WHERE request_id=$1`, id)
			if e != nil {
				return out, e
			}
			inputs := map[string]string{"batch": string(batchJSON), "targets": string(targetJSON)}
			if profile.SecretRef != uuid.Nil {
				inputs["project_ssh_key"] = string(privateKey)
			}
			ex, launchErr := s.Adapter.LaunchFlow(dispatchCtx, namespace(p), flow, 1, []string{"keel_request_id:" + id.String(), "keel_script_batch_id:" + id.String()}, inputs, nil)
			state, message := "dispatched", any(nil)
			var engineID any = ex.ID
			if launchErr != nil {
				state = "unknown"
				message = "Kestra response uncertain; inspect this batch before submitting again"
				engineID = nil
				if native, ok := launchErr.(*RuntimeError); ok && native.StatusCode >= 400 && native.StatusCode < 500 {
					state = "failed"
					message = native.Message
					if profile.SecretRef != uuid.Nil {
						message = "Kestra rejected the script batch; verify the runtime supports encrypted SECRET inputs"
					}
				}
			}
			_, e = s.IAM.Pool.Exec(dispatchCtx, `UPDATE flows.workbench_command SET dispatch_state=$2,error=$3,kestra_execution_id=$4 WHERE request_id=$1`, id, state, message, engineID)
			if e != nil {
				return out, e
			}
		}
	}
	return s.readScriptSummary(ctx, p, actor.DeploymentID, id)
}
func (s *Service) scriptInput(r *http.Request, request wbObject) ([]byte, []any, []uuid.UUID, error) {
	name := strings.TrimSpace(wbString(request["name"]))
	script := wbMap(request["script"])
	language := wbString(script["language"])
	if name == "" || len(name) > 120 || (language != "shell" && language != "python") {
		return nil, nil, nil, iam.Invalid
	}
	request["name"] = name
	inline, hasInline := script["content"].(string)
	ref, hasRef := script["file_ref"].(string)
	if hasInline == hasRef {
		return nil, nil, nil, trialProblem("SCRIPT_SOURCE_REQUIRED", "Supply script content or a fixed file reference, not both")
	}
	content := []byte(inline)
	if hasRef {
		_, bytes, e := s.ReadNamespaceFile(r.Context(), *iam.Current(r), ref)
		if e != nil {
			return nil, nil, nil, e
		}
		content = bytes
	}
	if len(content) == 0 || len(content) > 262144 || strings.ContainsRune(string(content), 0) {
		return nil, nil, nil, trialProblem("SCRIPT_CONTENT_INVALID", "Script must be nonempty text no larger than 256 KiB")
	}
	if business := wbString(request["business_ref"]); len(business) > 256 {
		return nil, nil, nil, iam.Invalid
	}
	if version, supplied := request["result_schema_version"]; supplied && !scriptResultVersion.MatchString(wbString(version)) {
		return nil, nil, nil, trialProblem("SCRIPT_RESULT_VERSION_INVALID", "Supply a valid result schema version")
	}
	for key, value := range wbMap(request["parameters"]) {
		if !trialEnvName.MatchString(key) || strings.HasPrefix(key, "KEEL_") {
			return nil, nil, nil, trialProblem("SCRIPT_PARAMETER_INVALID", "Environment variable names must be valid and cannot use KEEL_ reserved names")
		}
		if _, ok := value.(string); !ok {
			return nil, nil, nil, iam.Invalid
		}
	}
	if len(wbArray(request["arguments"])) > 100 {
		return nil, nil, nil, iam.Invalid
	}
	targets := wbArray(request["targets"])
	if len(targets) < 1 || len(targets) > 1000 {
		return nil, nil, nil, iam.Invalid
	}
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, raw := range targets {
		target := wbMap(raw)
		id, e := uuid.Parse(wbString(target["asset_id"]))
		if e != nil || seen[id] {
			return nil, nil, nil, trialProblem("SCRIPT_TARGET_INVALID", "Each target must have a distinct stable project asset ID")
		}
		seen[id] = true
		ids = append(ids, id)
		host, user := wbString(target["host"]), wbString(target["username"])
		if len(host) > 253 || host == "" || strings.HasPrefix(host, "-") || (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`).MatchString(host) && net.ParseIP(host) == nil) || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._-]{0,127}$`).MatchString(user) {
			return nil, nil, nil, trialProblem("SCRIPT_TARGET_INVALID", "Check the target hostname/IP and SSH username")
		}
		port := wbInt(target["port"])
		if _, supplied := target["port"]; !supplied {
			port = 22
		}
		if port < 1 || port > 65535 {
			return nil, nil, nil, iam.Invalid
		}
		target["port"] = port
		if input, supplied := target["input"]; supplied {
			if _, ok := input.(map[string]any); !ok {
				return nil, nil, nil, iam.Invalid
			}
			bytes, err := json.Marshal(input)
			if err != nil || len(bytes) > 32768 {
				return nil, nil, nil, trialProblem("SCRIPT_TARGET_INPUT_INVALID", "Each node input must be at most 32768 bytes of JSON")
			}
		}
	}
	if reportID := wbString(wbMap(request["presentation"])["task_output_unit_id"]); reportID != "" {
		id, err := uuid.Parse(reportID)
		if err != nil || !seen[id] {
			return nil, nil, nil, trialProblem("SCRIPT_REPORT_UNIT_INVALID", "The report producer must be one of the submitted units")
		}
		if wbString(request["result_schema_version"]) == "" {
			return nil, nil, nil, trialProblem("SCRIPT_REPORT_SCHEMA_REQUIRED", "The report producer requires a structured result version")
		}
	}
	return content, targets, ids, nil
}
func scriptBatchTemplate(ns string, profile *scriptSSHProfile, concurrency, timeout int) (string, string) {
	inputs := []any{wbObject{"id": "batch", "type": "JSON"}, wbObject{"id": "targets", "type": "JSON"}}
	env := wbObject{
		"SSH_PRIVATE_KEY": "{{ secret(inputs.batch.private_key_secret) }}",
		"KEEL_TARGET_B64": "{{ item.value | base64encode }}",
	}
	if profile.SecretRef != uuid.Nil {
		inputs = append(inputs, wbObject{"id": "project_ssh_key", "type": "SECRET"})
		env["SSH_PRIVATE_KEY"] = "{{ inputs.project_ssh_key }}"
	}
	task := wbObject{
		"id": "run_script", "type": "io.kestra.plugin.scripts.shell.Commands", "containerImage": profile.Image,
		"taskRunner": wbObject{
			"type": "io.kestra.plugin.scripts.runner.docker.Docker", "pullPolicy": "NEVER",
			"networkMode": profile.Network, "fileHandlingStrategy": "VOLUME",
			"cpu": wbObject{"cpus": 1}, "memory": wbObject{"memory": "512MB"},
		},
		"timeout": fmt.Sprintf("PT%dS", timeout), "env": env,
		"inputFiles": wbObject{
			"keel_driver.py": scriptBatchDriver,
			// The batch contains the script and can exceed Linux's per-variable limit.
			"keel_batch.json": "{{ inputs.batch | toJson }}",
		},
		"commands": []any{"python3 keel_driver.py"}, "outputFiles": []any{"stdout.txt", "stderr.txt", "result.json"},
	}
	flow := wbObject{
		"id": "managed", "namespace": ns, "labels": []any{wbObject{"key": "keel_script_batch_template", "value": "true"}},
		"description": "Keel managed script execution adapter. Submit scripts and nodes through /flows/script-batches.",
		"inputs":      inputs,
		"tasks": []any{wbObject{
			"id": "devices", "type": "io.kestra.plugin.core.flow.Loop", "values": "{{ inputs.targets | toJson }}",
			"concurrencyLimit": concurrency, "transmitFailed": false, "tasks": []any{task},
		}},
	}
	id := "keel_script_batch_" + hash(flow)[:20]
	flow["id"] = id
	b, _ := yaml.Marshal(flow)
	return string(b), id
}

const scriptSummarySQL = `SELECT jsonb_build_object('batch_id',b.batch_id,'name',b.name,'caller_module',b.caller_module,'business_ref',b.business_ref,'language',b.language,'script_sha256',b.script_sha256,'target_count',b.target_count,'submitted_at',c.created_at,'dispatch_state',c.dispatch_state,'execution_id',c.kestra_execution_id,'message',c.error) FROM flows.script_batch b JOIN flows.workbench_command c ON c.request_id=b.batch_id `

func (s *Service) readScriptSummary(ctx context.Context, p uuid.UUID, dep *uuid.UUID, id uuid.UUID) (out f.ScriptBatchSummary, err error) {
	var b []byte
	err = s.IAM.Pool.QueryRow(ctx, scriptSummarySQL+`WHERE b.project_id=$1 AND b.batch_id=$2 AND ($3::uuid IS NULL OR b.deployment_id=$3)`, p, id, dep).Scan(&b)
	if err == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	return
}
func (s *Service) listScripts(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "autojobs.execution.read", false)
	if e != nil {
		return e
	}
	offset, limit, key, e := wbWindow(r, p)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), scriptSummarySQL+`WHERE b.project_id=$1 AND ($2::uuid IS NULL OR b.deployment_id=$2) AND ($3='' OR b.name ILIKE '%'||$3||'%') ORDER BY c.created_at DESC,b.batch_id DESC OFFSET $4 LIMIT $5`, p, iam.Current(r).DeploymentID, r.URL.Query().Get("q"), offset, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return e
		}
		var item wbObject
		_ = json.Unmarshal(b, &item)
		items = append(items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	total := offset + len(items)
	if len(items) > limit {
		items = items[:limit]
	}
	// Read-only live projection; failed engine reads leave history visible with unknown runtime.
	group, ctx := errgroup.WithContext(r.Context())
	group.SetLimit(4)
	for _, raw := range items {
		item := wbMap(raw)
		item["runtime"] = nil
		if wbString(item["execution_id"]) == "" {
			continue
		}
		group.Go(func() error {
			native, e := s.wbExecutionSnapshot(r.WithContext(ctx), p, wbString(item["execution_id"]))
			if e != nil {
				return nil
			}
			children, e := s.wbLoopChildren(r.WithContext(ctx), p, wbString(item["execution_id"]))
			if e != nil {
				return nil
			}
			done, failed := 0, 0
			for _, rawChild := range children {
				state, complete := batchStatus(wbString(wbMap(wbMap(rawChild)["state"])["current"]))
				if complete {
					done++
				}
				if state == "failed" {
					failed++
				}
			}
			item["runtime"] = scriptBatchRuntime(native, wbInt(item["target_count"]), done, failed)
			return nil
		})
	}
	_ = group.Wait()
	return wbTyped[f.ScriptBatchPage](w, 200, wbPage(items, total, offset, limit, key))
}
func (s *Service) getScript(w http.ResponseWriter, r *http.Request) error {
	id, e := iam.ID(r, "batch_id")
	if e != nil {
		return e
	}
	out, e := s.readScriptBatch(r, id)
	if e != nil {
		return e
	}
	return wbTyped[f.ScriptBatchDetail](w, 200, out)
}

// ReadScriptBatch gives owning services the same scoped result and recovery as HTTP.
func (s *Service) ReadScriptBatch(ctx context.Context, actor iam.Principal, id uuid.UUID, cursor string, limit int) (f.ScriptBatchDetail, error) {
	var out f.ScriptBatchDetail
	query := url.Values{}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	if limit != 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &actor), http.MethodGet, "http://keel.internal/api/v1/flows/script-batches/"+id.String()+"?"+query.Encode(), nil)
	data, err := s.readScriptBatch(r, id)
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

func (s *Service) readScriptBatch(r *http.Request, id uuid.UUID) (wbObject, error) {
	p, e := s.scope(r, "autojobs.execution.read", false)
	if e != nil {
		return nil, e
	}
	if _, _, _, e = wbWindow(r, p); e != nil {
		return nil, e
	}
	summary, e := s.readScriptSummary(r.Context(), p, iam.Current(r).DeploymentID, id)
	if e != nil {
		return nil, e
	}
	switch r.URL.Query().Get("view") {
	case "", "directory":
	default:
		return nil, iam.Invalid
	}
	if string(summary.DispatchState) == "unknown" {
		var flow string
		var revision int
		e = s.IAM.Pool.QueryRow(r.Context(), `SELECT flow_id,flow_revision FROM flows.workbench_command WHERE request_id=$1 AND project_id=$2`, id, p).Scan(&flow, &revision)
		if e != nil {
			return nil, e
		}
		q := url.Values{"size": {"2"}, "filters[namespace][EQUALS]": {namespace(p)}, "filters[flowId][EQUALS]": {flow}, "filters[labels][EQUALS][keel_request_id]": {id.String()}}
		found, e := s.wbGet(r.Context(), "/api/v1/main/executions/search?"+q.Encode())
		if e != nil {
			return nil, e
		}
		values := wbArray(found["results"])
		if len(values) == 1 {
			v := wbMap(values[0])
			if v["namespace"] == namespace(p) && wbString(v["flowId"]) == flow && wbInt(v["flowRevision"]) == revision {
				_, e = s.IAM.Pool.Exec(r.Context(), `UPDATE flows.workbench_command SET dispatch_state='dispatched',kestra_execution_id=$2,error=NULL WHERE request_id=$1 AND project_id=$3`, id, wbString(v["id"]), p)
				if e != nil {
					return nil, e
				}
				summary, e = s.readScriptSummary(r.Context(), p, iam.Current(r).DeploymentID, id)
				if e != nil {
					return nil, e
				}
			}
		}
	}
	data := wbObject{"summary": summary, "execution": nil, "progress": nil}
	if r.URL.Query().Get("view") == "directory" {
		var raw []byte
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT metadata->'presentation' FROM flows.script_batch WHERE batch_id=$1 AND project_id=$2`, id, p).Scan(&raw); e != nil {
			return nil, e
		}
		if len(raw) != 0 && string(raw) != "null" {
			data["presentation"] = json.RawMessage(raw)
		}
	}
	if summary.ExecutionId != nil {
		native, e := s.wbExecutionSnapshot(r, p, *summary.ExecutionId)
		if e != nil {
			return nil, e
		}
		var projection wbObject
		if r.URL.Query().Get("view") == "directory" {
			projection, e = s.scriptDirectory(r, p, native)
		} else {
			projection, e = s.readBatch(r, p, native)
		}
		if e != nil {
			return nil, e
		}
		summaryBytes, _ := json.Marshal(summary)
		var summaryObject wbObject
		_ = json.Unmarshal(summaryBytes, &summaryObject)
		counts := wbMap(projection["counts"])
		summaryObject["runtime"] = scriptBatchRuntime(native, wbInt(counts["total"]), wbInt(counts["completed"]), wbInt(counts["failed"]))
		data["summary"] = summaryObject
		data["execution"] = wbExecutionSummary(native)
		data["progress"] = projection
	}
	return data, nil
}

// Parent Loop success does not override a failed target; completion is independent of success.
func scriptBatchRuntime(native wbObject, total, completed, failed int) wbObject {
	status := "running"
	nativeState, terminal := batchStatus(wbString(wbMap(native["state"])["current"]))
	if terminal {
		status = nativeState
		if completed < total {
			status = "unknown"
		}
	} else if nativeState == "pending" {
		status = "pending"
	}
	if completed == total && failed > 0 {
		status = "failed"
	}
	return wbObject{"status": status, "completed_count": completed, "failed_count": failed}
}
