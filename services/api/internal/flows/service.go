package flows

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/project"
)

type Service struct {
	ValidateArtifact func(context.Context, iam.Principal, string, uuid.UUID, string, f.AutoJobLaunch) error

	IAM             *iam.Service
	Projects        *project.Service
	Adapter         *Adapter
	Firmware        *FirmwareOrchestration
	Gateway         aigateway.Gateway
	Secrets         *secretstore.Store
	ValidateTargets func(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, []uuid.UUID, []string) error
	ValidateRelease func(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, string) error
}

func dependency(e error) error {
	return &iam.Failure{Status: 503, Code: "KESTRA_UNAVAILABLE", Message: e.Error()}
}
func (s *Service) scope(r *http.Request, permission string, write bool) (uuid.UUID, error) {
	p := iam.Current(r)
	if p.ProjectID == nil {
		return uuid.Nil, &iam.Failure{Status: 400, Code: "PROJECT_REQUIRED", Message: "Select a project workspace"}
	}
	id := *p.ProjectID
	if e := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, p, id, p.DeploymentID, permission, write); e != nil {
		return id, e
	}
	iam.EngineeringAudit(r, &id, p.DeploymentID)
	return id, nil
}
func (s *Service) Register(m *http.ServeMux) {
	routes := map[string]iam.Handler{"GET /flows/context": s.context, "POST /flows/assistant": s.assist, "GET /auto-jobs/definitions": s.listDefinitions, "GET /flows/bindings": s.bindings, "PUT /flows/bindings": s.bind, "POST /auto-jobs/executions": s.launch, "GET /auto-jobs/executions": s.list, "GET /auto-jobs/executions/{execution_id}": s.get, "GET /auto-jobs/executions/{execution_id}/logs": s.logs, "POST /auto-jobs/executions/{execution_id}/cancel": s.cancel}
	for path, h := range routes {
		s.IAM.Route(m, strings.Replace(path, " /", " /api/v1/", 1), "", h)
	}
	s.IAM.Route(m, "POST /api/v1/flows/script-batches", "", s.submitScript)
	s.IAM.Route(m, "GET /api/v1/flows/script-batches", "", s.listScripts)
	s.IAM.Route(m, "GET /api/v1/flows/script-batches/options", "", s.scriptOptions)
	s.IAM.Route(m, "POST /api/v1/flows/script-batches/ssh-profiles", "", s.createScriptSSHProfile)
	s.IAM.Route(m, "GET /api/v1/flows/script-batches/{batch_id}", "", s.getScript)
	s.IAM.Route(m, "GET /api/v1/flows/script-batches/{batch_id}/record", "", s.getScriptRecord)
	s.IAM.Route(m, "POST /api/v1/flows/script-batches/{batch_id}/log-analysis", "", s.analyzeScriptLogs)
	s.registerFirmware(m)
	s.registerNative(m)
	s.registerWorkbench(m)
}
func (s *Service) listDefinitions(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "flows.read", false); e != nil {
		return e
	}
	return s.IAM.List(w, r, `SELECT task_key,definition FROM flows.job_definition WHERE task_key>$1 AND ($3='' OR definition->>'display_name' ILIKE '%'||$3||'%') AND ($4='' OR domain=$4) ORDER BY task_key LIMIT $2`, r.URL.Query().Get("domain"))
}
func (s *Service) bindings(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.read", false)
	if e != nil {
		return e
	}
	query := r.URL.Query()
	query.Set("project_id", p.String())
	r.URL.RawQuery = query.Encode()
	return s.IAM.List(w, r, `SELECT b.task_key,to_jsonb(b) FROM flows.binding b JOIN flows.job_definition d USING(task_key) WHERE project_id=$4 AND b.task_key>$1 AND ($3='' OR flow_id ILIKE '%'||$3||'%') AND ($5='' OR d.domain=$5) ORDER BY b.task_key LIMIT $2`, p, r.URL.Query().Get("domain"))
}
func (s *Service) bind(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "flows.manage", true)
	if e != nil {
		return e
	}
	var in f.FlowBindingWrite
	if iam.Decode(r, &in) != nil || in.FlowRevision < 1 || !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(in.FlowId) {
		return iam.Invalid
	}
	if _, e = s.definition(r.Context(), in.TaskKey); e != nil {
		return e
	}
	var native struct {
		ID, Namespace string
		Revision      int
		Inputs        []struct{ ID, Type string }
	}
	path := fmt.Sprintf("/api/v1/main/flows/%s/%s?revision=%d", namespace(p), in.FlowId, in.FlowRevision)
	if e = s.Adapter.JSON(r.Context(), "GET", path, nil, &native); e != nil {
		return dependency(e)
	}
	if native.Namespace != namespace(p) || native.Revision != in.FlowRevision {
		return iam.Invalid
	}
	found := false
	for _, i := range native.Inputs {
		if i.ID == "keel_request" && strings.EqualFold(i.Type, "JSON") {
			found = true
		}
	}
	if !found {
		return &iam.Failure{Status: 422, Code: "FLOW_INPUT_CONTRACT", Message: "Flow requires a JSON input named keel_request"}
	}
	rev, e := strconv.Atoi(strings.Trim(r.Header.Get("If-Match"), "\""))
	if e != nil || rev < 0 {
		return iam.Invalid
	}
	e = s.IAM.Transaction(r, "flows.binding.save", in.TaskKey, func(tx pgx.Tx) error {
		var b []byte
		e := tx.QueryRow(r.Context(), `INSERT INTO flows.binding(project_id,task_key,namespace,flow_id,flow_revision) SELECT $1,$2,$3,$4,$5 WHERE $6::bigint=0 ON CONFLICT(project_id,task_key) DO NOTHING RETURNING to_jsonb(binding)`, p, in.TaskKey, namespace(p), in.FlowId, in.FlowRevision, rev).Scan(&b)
		if e == pgx.ErrNoRows {
			e = tx.QueryRow(r.Context(), `UPDATE flows.binding SET flow_id=$3,flow_revision=$4,binding_revision=binding_revision+1,updated_at=now() WHERE project_id=$1 AND task_key=$2 AND binding_revision=$5 RETURNING to_jsonb(binding)`, p, in.TaskKey, in.FlowId, in.FlowRevision, rev).Scan(&b)
		}
		if e == pgx.ErrNoRows {
			return iam.Conflict
		}
		if e != nil {
			return e
		}
		iam.Audit(r, nil, map[string]any{"task_key": in.TaskKey, "flow_id": in.FlowId, "flow_revision": in.FlowRevision})
		return nil
	})
	if e != nil {
		return e
	}
	return s.IAM.One(w, r, `SELECT to_jsonb(b) FROM flows.binding b WHERE project_id=$1 AND task_key=$2`, p, in.TaskKey)
}
func hash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (s *Service) launch(w http.ResponseWriter, r *http.Request) error {
	var in f.AutoJobLaunch
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if in.TaskKey == specialistTaskKey {
		return &iam.Failure{Status: 422, Code: "VALIDATION_PROTOCOL_REQUIRED", Message: "Launch this task from its approved Validation protocol."}
	}
	out, err := s.LaunchAutoJob(r.Context(), *iam.Current(r), r.Header.Get("Idempotency-Key"), in)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

// LaunchAutoJob is the owning module's authenticated domain boundary, shared by HTTP and Fabric.
func (s *Service) LaunchAutoJob(ctx context.Context, actor iam.Principal, key string, in f.AutoJobLaunch) (out f.KeelExecution, err error) {
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, &actor), http.MethodPost, "http://keel.internal/api/v1/auto-jobs/executions", nil)
	r.Header.Set("Idempotency-Key", key)
	err = func() error {
		p, e := s.scope(r, "autojobs.execution.launch", true)
		if e != nil {
			return e
		}
		if in.RequestId == uuid.Nil || key == "" || len(key) > 128 {
			return iam.Invalid
		}
		d, e := s.definition(r.Context(), in.TaskKey)
		if e != nil {
			return e
		}
		if in.InputSchemaVersion != d.InputSchemaVersion {
			return &iam.Failure{Status: 422, Code: "JOB_SCHEMA_VERSION", Message: "Unsupported input schema version"}
		}
		if e = validate(d.InputSchema, in.Parameters); e != nil {
			return &iam.Failure{Status: 422, Code: "JOB_INPUT_INVALID", Message: e.Error()}
		}
		if in.DryRun != nil && *in.DryRun && !d.Capabilities.SupportsDryRun {
			return iam.Invalid
		}
		actor := iam.Current(r)
		for _, perm := range d.RequiredPermissions {
			if !s.IAM.Allowed(r.Context(), actor.UserID, perm, actor.TenantID, &p, actor.DeploymentID) {
				return iam.Denied
			}
		}
		if len(in.TargetAssets) > 0 {
			if e = s.ValidateTargets(r.Context(), *actor, p, actor.DeploymentID, in.TargetAssets, d.TargetTypes); e != nil {
				return e
			}
		}
		if in.SourceReleaseId != nil {
			if s.ValidateRelease == nil {
				return iam.Unavailable
			}
			if e = s.ValidateRelease(r.Context(), *actor, p, actor.DeploymentID, *in.SourceReleaseId, string(d.Domain)); e != nil {
				return e
			}
		}
		if d.RequiresConfigArtifact != nil && *d.RequiresConfigArtifact && in.ConfigArtifactId == nil {
			return &iam.Failure{Status: 422, Code: "CONFIG_ARTIFACT_REQUIRED", Message: "Select an owning module configuration artifact"}
		}
		if in.ConfigArtifactId != nil {
			if s.ValidateArtifact == nil {
				return &iam.Failure{Status: 422, Code: "ARTIFACT_PRODUCER_UNAVAILABLE", Message: "No configuration artifact producer is registered"}
			}
			if e = s.ValidateArtifact(r.Context(), *actor, string(d.Domain), *in.ConfigArtifactId, key, in); e != nil {
				return e
			}
		}
		var id uuid.UUID
		created := false
		fingerprint := hash(struct {
			Input      f.AutoJobLaunch
			Deployment *uuid.UUID
		}{in, actor.DeploymentID})
		e = s.IAM.Transaction(r, "autojobs.execution.launch", in.TaskKey, func(tx pgx.Tx) error {
			_, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.String()+key)
			if e != nil {
				return e
			}
			var old string
			e = tx.QueryRow(r.Context(), `SELECT keel_execution_id,request_hash FROM flows.execution WHERE project_id=$1 AND idempotency_key=$2`, p, key).Scan(&id, &old)
			if e == nil {
				if old != fingerprint {
					return iam.Conflict
				}
				return nil
			}
			if e != pgx.ErrNoRows {
				return e
			}
			var b f.FlowBinding
			e = tx.QueryRow(r.Context(), `SELECT namespace,flow_id,flow_revision,binding_revision FROM flows.binding WHERE project_id=$1 AND task_key=$2 FOR SHARE`, p, in.TaskKey).Scan(&b.Namespace, &b.FlowId, &b.FlowRevision, &b.BindingRevision)
			if e != nil {
				return &iam.Failure{Status: 409, Code: "FLOW_BINDING_REQUIRED", Message: "Bind a published Flow revision to this Job first"}
			}
			if in.ExpectedBindingRevision != nil && b.BindingRevision != *in.ExpectedBindingRevision {
				return &iam.Failure{Status: 409, Code: "FLOW_BINDING_CHANGED", Message: "Flow binding changed after preview; create a new preview"}
			}
			id = uuid.New()
			request, _ := json.Marshal(in)
			_, e = tx.Exec(r.Context(), `INSERT INTO flows.execution(keel_execution_id,project_id,deployment_id,initiated_by,task_key,namespace,flow_id,flow_revision,binding_revision,idempotency_key,request_hash,request) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, p, actor.DeploymentID, actor.UserID, in.TaskKey, b.Namespace, b.FlowId, b.FlowRevision, b.BindingRevision, key, fingerprint, request)
			created = e == nil
			iam.Audit(r, nil, map[string]any{"keel_execution_id": id, "task_key": in.TaskKey, "target_count": len(in.TargetAssets)})
			return e
		})
		if e != nil {
			return e
		}
		if created {
			dispatch, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
			defer cancel()
			ex, e := s.execution(dispatch, p, id)
			if e != nil {
				return e
			}
			env := map[string]any{"request_id": in.RequestId, "project_id": p, "deployment_id": actor.DeploymentID, "initiated_by": actor.UserID, "target_assets": in.TargetAssets, "source_release_id": in.SourceReleaseId, "config_artifact_id": in.ConfigArtifactId, "task_key": in.TaskKey, "input_schema_version": in.InputSchemaVersion, "parameters": in.Parameters, "idempotency_key": key, "dry_run": in.DryRun, "keel_execution_id": id}
			native, err := s.Adapter.Launch(dispatch, ex.Namespace, ex.FlowId, ex.FlowRevision, id.String(), env)
			if err != nil {
				_, e = s.IAM.Pool.Exec(dispatch, `UPDATE flows.execution SET status='unknown',error=$2 WHERE keel_execution_id=$1`, id, err.Error())
			} else {
				_, _, e = s.sync(dispatch, id, native, d)
			}
			if e != nil {
				return e
			}
		}
		out, e = s.readExecution(r.Context(), p, id, true)
		return e
	}()
	return out, err
}

func (s *Service) execution(ctx context.Context, p, id uuid.UUID) (out f.KeelExecution, e error) {
	var b []byte
	e = s.IAM.Pool.QueryRow(ctx, `SELECT to_jsonb(e)-'idempotency_key'-'request_hash' FROM flows.execution e WHERE project_id=$1 AND keel_execution_id=$2`, p, id).Scan(&b)
	if e == nil {
		e = json.Unmarshal(b, &out)
	}
	return
}
func (s *Service) sync(ctx context.Context, id uuid.UUID, n nativeExecution, d f.AutoJobDefinition) (*bool, *string, error) {
	var valid *bool
	var problem *string
	if state(n.State.Current) == "success" || state(n.State.Current) == "warning" {
		if e := s.Adapter.JSON(ctx, "GET", "/api/v1/main/outputs/executions/"+n.ID, nil, &n.Outputs); e != nil {
			return nil, nil, dependency(e)
		}
		v := validate(d.OutputSchema, n.Outputs) == nil
		valid = &v
		if !v {
			message := "Flow succeeded but its output does not match the registered Job schema"
			problem = &message
		}
	}
	_, e := s.IAM.Pool.Exec(ctx, `UPDATE flows.execution SET kestra_execution_id=$2,status=$3,native_state=$4,outputs=$5,result_valid=$6,error=$7,started_at=$8,ended_at=$9,last_synced_at=now() WHERE keel_execution_id=$1`, id, n.ID, state(n.State.Current), n.State.Current, n.Outputs, valid, problem, n.State.StartDate, n.State.EndDate)
	return valid, problem, e
}
func (s *Service) respondExecution(w http.ResponseWriter, r *http.Request, p, id uuid.UUID, refresh bool) error {
	out, err := s.readExecution(r.Context(), p, id, refresh)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) readExecution(ctx context.Context, p, id uuid.UUID, refresh bool) (out f.KeelExecution, err error) {
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://keel.internal/auto-jobs/executions", nil)
	err = func() error {
		ex, e := s.execution(r.Context(), p, id)
		if e != nil {
			return e
		}
		if refresh && ex.KestraExecutionId == nil && time.Since(ex.CreatedAt) > 5*time.Second {
			q := url.Values{"filters[namespace][EQUALS]": {namespace(p)}, "filters[labels][EQUALS][keel_execution_id]": {id.String()}, "size": {"2"}}
			var found struct{ Results []nativeExecution }
			if e = s.Adapter.JSON(r.Context(), "GET", "/api/v1/main/executions/search?"+q.Encode(), nil, &found); e != nil {
				return dependency(e)
			}
			if len(found.Results) == 1 && found.Results[0].Namespace == namespace(p) {
				d, e := s.definition(r.Context(), ex.TaskKey)
				if e != nil {
					return e
				}
				if _, _, e = s.sync(r.Context(), id, found.Results[0], d); e != nil {
					return e
				}
				ex, e = s.execution(r.Context(), p, id)
				if e != nil {
					return e
				}
			}
		}
		if refresh && ex.KestraExecutionId != nil && ((!terminalState(string(ex.Status))) || (ex.Status == f.KeelExecutionStatusSuccess && ex.Outputs == nil)) {
			var n nativeExecution
			if e = s.Adapter.JSON(r.Context(), "GET", "/api/v1/main/executions/"+*ex.KestraExecutionId, nil, &n); e != nil {
				return dependency(e)
			}
			if n.Namespace != namespace(p) {
				return iam.Denied
			}
			d, e := s.definition(r.Context(), ex.TaskKey)
			if e != nil {
				return e
			}
			if _, _, e = s.sync(r.Context(), id, n, d); e != nil {
				return e
			}
			ex, e = s.execution(r.Context(), p, id)
			if e != nil {
				return e
			}
		}
		out = ex
		return nil
	}()
	return out, err
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "autojobs.execution.read", false)
	if e != nil {
		return e
	}
	id, e := iam.ID(r, "execution_id")
	if e != nil {
		return e
	}
	return s.respondExecution(w, r, p, id, true)
}
func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "autojobs.execution.read", false)
	if e != nil {
		return e
	}
	query := r.URL.Query()
	query.Set("project_id", p.String())
	r.URL.RawQuery = query.Encode()
	page, e := s.IAM.ReadPage(r, `SELECT (to_char(e.created_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS.US')||'|'||e.keel_execution_id::text),jsonb_build_object('keel_execution_id',e.keel_execution_id,'project_id',e.project_id,'deployment_id',e.deployment_id,'initiated_by',e.initiated_by,'task_key',e.task_key,'namespace',e.namespace,'flow_id',e.flow_id,'flow_revision',e.flow_revision,'binding_revision',e.binding_revision,'kestra_execution_id',e.kestra_execution_id,'status',e.status,'native_state',e.native_state,'business_status',e.business_status,'result_valid',e.result_valid,'error',e.error,'created_at',e.created_at,'started_at',e.started_at,'ended_at',e.ended_at,'last_synced_at',e.last_synced_at,'target_count',jsonb_array_length(e.request->'target_assets')) FROM flows.execution e JOIN flows.job_definition d USING(task_key) WHERE project_id=$4 AND ($1='' OR (to_char(e.created_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS.US')||'|'||e.keel_execution_id::text)<$1) AND ($3='' OR e.task_key ILIKE '%'||$3||'%') AND ($5='' OR d.domain=$5) ORDER BY e.created_at DESC,e.keel_execution_id DESC LIMIT $2`, p, r.URL.Query().Get("domain"))
	if e != nil {
		return e
	}
	group, ctx := errgroup.WithContext(r.Context())
	group.SetLimit(4)
	for i, raw := range page.Items {
		var item f.KeelExecutionSummary
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		if terminalState(string(item.Status)) || (item.LastSyncedAt != nil && time.Since(*item.LastSyncedAt) < 3*time.Second) {
			continue
		}
		group.Go(func() error {
			var n nativeExecution
			if item.KestraExecutionId == nil {
				if time.Since(item.CreatedAt) < 5*time.Second {
					return nil
				}
				q := url.Values{"filters[namespace][EQUALS]": {namespace(p)}, "filters[labels][EQUALS][keel_execution_id]": {item.KeelExecutionId.String()}, "size": {"2"}}
				var found struct{ Results []nativeExecution }
				if err := s.Adapter.JSON(ctx, "GET", "/api/v1/main/executions/search?"+q.Encode(), nil, &found); err != nil {
					return nil // Preserve the last synchronized row; one failed refresh must not hide history.
				}
				if len(found.Results) != 1 {
					return nil
				}
				n = found.Results[0]
			} else {
				if err := s.Adapter.JSON(ctx, "GET", "/api/v1/main/executions/"+*item.KestraExecutionId, nil, &n); err != nil {
					return nil
				}
			}
			if n.Namespace != namespace(p) || n.FlowID != item.FlowId || n.FlowRevision != item.FlowRevision {
				return iam.Denied
			}
			definition, err := s.definition(ctx, item.TaskKey)
			if err != nil {
				return err
			}
			valid, problem, err := s.sync(ctx, item.KeelExecutionId, n, definition)
			if err != nil {
				return nil
			}
			item.KestraExecutionId = &n.ID
			item.Status = f.KeelExecutionSummaryStatus(state(n.State.Current))
			item.NativeState = n.State.Current
			item.StartedAt = n.State.StartDate
			item.EndedAt = n.State.EndDate
			item.ResultValid = valid
			item.Error = problem
			now := time.Now().UTC()
			item.LastSyncedAt = &now
			page.Items[i], err = json.Marshal(item)
			return err
		})
	}
	if e = group.Wait(); e != nil {
		return e
	}
	iam.JSON(w, 200, page)
	return nil

}
func (s *Service) cancel(w http.ResponseWriter, r *http.Request) error {
	if r.Header.Get("Idempotency-Key") == "" {
		return iam.Invalid
	}
	p, e := s.scope(r, "autojobs.execution.manage", true)
	if e != nil {
		return e
	}
	id, e := iam.ID(r, "execution_id")
	if e != nil {
		return e
	}
	ex, e := s.execution(r.Context(), p, id)
	if e != nil {
		return e
	}
	d, e := s.definition(r.Context(), ex.TaskKey)
	if e != nil {
		return e
	}
	if !d.Capabilities.SupportsCancel || ex.KestraExecutionId == nil {
		return iam.Conflict
	}
	if ex.Status == f.KeelExecutionStatusCancelled || ex.Status == f.KeelExecutionStatusSuccess || ex.Status == f.KeelExecutionStatusFailed {
		return s.respondExecution(w, r, p, id, false)
	}
	if e = s.Adapter.JSON(r.Context(), "DELETE", "/api/v1/main/executions/"+*ex.KestraExecutionId+"/actions/kill", nil, nil); e != nil {
		return dependency(e)
	}
	e = s.IAM.Transaction(r, "autojobs.execution.cancel", id.String(), func(tx pgx.Tx) error { iam.Audit(r, nil, map[string]any{"keel_execution_id": id}); return nil })
	if e != nil {
		return e
	}
	return s.respondExecution(w, r, p, id, true)
}
func (s *Service) logs(w http.ResponseWriter, r *http.Request) error {
	p, e := s.scope(r, "autojobs.execution.read", false)
	if e != nil {
		return e
	}
	id, e := iam.ID(r, "execution_id")
	if e != nil {
		return e
	}
	ex, e := s.execution(r.Context(), p, id)
	if e != nil {
		return e
	}
	if ex.KestraExecutionId == nil {
		iam.JSON(w, 200, f.FlowLogPage{Items: []f.FlowLog{}})
		return nil
	}
	// Kestra's search endpoint pages on the server; never fetch all execution logs to paginate locally.
	q := r.URL.Query()
	offset := 0
	if q.Get("cursor") != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(q.Get("cursor"))
		if err != nil {
			return iam.Invalid
		}
		parts := strings.Split(string(decoded), ":")
		if len(parts) != 3 || parts[0] != id.String() {
			return iam.Invalid
		}
		offset, e = strconv.Atoi(parts[2])
		if e != nil || offset < 0 {
			return iam.Invalid
		}
	}
	limit := 50
	if q.Get("limit") != "" {
		limit, e = strconv.Atoi(q.Get("limit"))
		if e != nil || limit < 1 || limit > 200 {
			return iam.Invalid
		}
	}
	if q.Get("cursor") != "" {
		decoded, _ := base64.RawURLEncoding.DecodeString(q.Get("cursor"))
		if strings.Split(string(decoded), ":")[1] != strconv.Itoa(limit) {
			return iam.Invalid
		}
	}
	path := fmt.Sprintf("/api/v1/main/logs/search?page=%d&size=%d&sort=timestamp:asc&filters[executionId][EQUALS]=%s", offset+1, limit, *ex.KestraExecutionId)
	var out struct {
		Results []struct {
			Timestamp, Level, Message string
			TaskID                    *string `json:"taskId"`
			TaskRunID                 *string `json:"taskRunId"`
		}
		Total int
	}
	if e = s.Adapter.JSON(r.Context(), "GET", path, nil, &out); e != nil {
		return dependency(e)
	}
	result := f.FlowLogPage{Items: []f.FlowLog{}, HasMore: (offset+1)*limit < out.Total}
	for _, l := range out.Results {
		result.Items = append(result.Items, f.FlowLog{Timestamp: l.Timestamp, Level: l.Level, Message: l.Message, TaskId: l.TaskID, TaskRunId: l.TaskRunID})
	}
	if result.HasMore {
		c := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%d:%d", id, limit, offset+1)))
		result.NextCursor = &c
	}
	iam.JSON(w, 200, result)
	return nil
}

// ReadExecution exposes authorized Keel execution evidence to domain consumers.
// Fabric never handles Kestra credentials or calls the native adapter itself.
func (s *Service) ReadExecution(ctx context.Context, p iam.Principal, id uuid.UUID) (f.KeelExecution, error) {
	if p.ProjectID == nil {
		return f.KeelExecution{}, iam.Denied
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "autojobs.execution.read", false); err != nil {
		return f.KeelExecution{}, err
	}
	return s.readExecution(ctx, *p.ProjectID, id, true)
}

// TaskBinding resolves actual schema and fixed project binding for a business preview.
func (s *Service) TaskBinding(ctx context.Context, p iam.Principal, key string, parameters map[string]any) (f.AutoJobDefinition, f.FlowBinding, error) {
	var b f.FlowBinding
	if p.ProjectID == nil {
		return f.AutoJobDefinition{}, b, iam.Denied
	}
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "flows.read", false); e != nil {
		return f.AutoJobDefinition{}, b, e
	}
	d, e := s.definition(ctx, key)
	if e != nil {
		return d, b, e
	}
	if e = validate(d.InputSchema, parameters); e != nil {
		return d, b, &iam.Failure{Status: 422, Code: "JOB_INPUT_INVALID", Message: e.Error()}
	}
	e = s.IAM.Pool.QueryRow(ctx, `SELECT project_id,task_key,namespace,flow_id,flow_revision,binding_revision FROM flows.binding WHERE project_id=$1 AND task_key=$2`, p.ProjectID, key).Scan(&b.ProjectId, &b.TaskKey, &b.Namespace, &b.FlowId, &b.FlowRevision, &b.BindingRevision)
	if e == pgx.ErrNoRows {
		return d, b, &iam.Failure{Status: 409, Code: "FLOW_BINDING_REQUIRED", Message: "Bind a saved Flow revision to this task in Flows"}
	}
	return d, b, e
}
