package flows

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"gopkg.in/yaml.v3"

	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

//go:embed provision-firmware.yaml
var firmwareTemplate string

type FirmwareOrchestration struct {
	CallbackURL, CallbackToken string
	AllowHTTP                  bool
	Process                    func(context.Context, iam.Principal, uuid.UUID, string) (h.ProvisionHardwareOperation, error)
}

type FirmwareReference struct {
	DispatchID        uuid.UUID
	Phase             string
	KestraExecutionID *string
	DispatchState     string
	NativeState       *string
}

type firmwareDispatch struct {
	FirmwareReference
	OperationID, TenantID, ProjectID, InitiatedBy uuid.UUID
	DeploymentID                                  *uuid.UUID
	Namespace, FlowID                             string
	Revision                                      int
	InitialAt                                     *time.Time
	BusinessState                                 *string
}

const firmwareSelect = `dispatch_id,phase,native_execution_id,dispatch_state,native_state,operation_id,tenant_id,
 project_id,initiated_by,deployment_id,namespace,flow_id,flow_revision,initial_at,business_state`

func readFirmwareDispatch(row pgx.Row) (d firmwareDispatch, err error) {
	err = row.Scan(&d.DispatchID, &d.Phase, &d.KestraExecutionID, &d.DispatchState, &d.NativeState, &d.OperationID, &d.TenantID,
		&d.ProjectID, &d.InitiatedBy, &d.DeploymentID, &d.Namespace, &d.FlowID, &d.Revision, &d.InitialAt, &d.BusinessState)
	return
}

func firmwareNamespace(project uuid.UUID) string {
	return "keel.system.provision.p" + strings.ReplaceAll(project.String(), "-", "")
}

func firmwareError(code, message string, status int) error {
	return &iam.Failure{Code: code, Message: message, Status: status}
}

func (s *Service) firmwareOrigin() (string, error) {
	unavailable := firmwareError("PROVISION_FIRMWARE_ORCHESTRATOR_UNCONFIGURED", "Firmware execution requires a configured Kestra callback and service credential", 503)
	if s.Firmware == nil || s.Firmware.Process == nil || len(s.Firmware.CallbackToken) < 32 || s.Adapter == nil || s.Adapter.BaseURL == "" {
		return "", unavailable
	}
	u, err := url.Parse(s.Firmware.CallbackURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" ||
		u.Opaque != "" || !firmwareCallbackHost.MatchString(u.Host) || u.ForceQuery || (u.Path != "" && u.Path != "/") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && s.Firmware.AllowHTTP)) {
		return "", unavailable
	}
	return u.Scheme + "://" + u.Host, nil
}

func managedFirmwareFlow(project uuid.UUID, origin string) (string, []byte, error) {
	var source map[string]any
	if err := yaml.Unmarshal([]byte(strings.ReplaceAll(firmwareTemplate, "CALLBACK_ORIGIN", origin)), &source); err != nil {
		return "", nil, err
	}
	source["namespace"] = firmwareNamespace(project)
	id := "keel_provision_firmware_" + hash(source)[:20]
	source["id"] = id
	content, err := yaml.Marshal(source)
	return id, content, err
}

func (s *Service) ensureFirmwareFlow(ctx context.Context, namespace, id string, content []byte) error {
	endpoint := "/api/v1/main/flows/" + namespace + "/" + id + "?source=true&revision=1"
	b, status, err := s.Adapter.Do(ctx, http.MethodGet, endpoint, "", nil)
	if status == http.StatusNotFound {
		_, createStatus, createErr := s.Adapter.Do(ctx, http.MethodPost, "/api/v1/main/flows", "application/x-yaml", content)
		if createErr == nil {
			return nil
		}
		if createStatus != http.StatusConflict && createStatus != http.StatusUnprocessableEntity {
			return dependency(createErr)
		}
		// Some engine versions report a duplicate definition as 422.
		// Preserve the original rejection when there is no existing Flow.
		b, status, err = s.Adapter.Do(ctx, http.MethodGet, endpoint, "", nil)
		if status == http.StatusNotFound {
			return dependency(createErr)
		}
	}
	if err != nil {
		return dependency(err)
	}
	var published struct{ Source string }
	var got, want map[string]any
	if json.Unmarshal(b, &published) != nil || yaml.Unmarshal([]byte(published.Source), &got) != nil ||
		yaml.Unmarshal(content, &want) != nil || hash(got) != hash(want) {
		return firmwareError("PROVISION_FIRMWARE_FLOW_CHANGED", "The managed firmware Flow differs from its fixed source", 409)
	}
	return nil
}

// ScheduleFirmware is the trusted owning-Provision entry point. It persists
// dispatch identity before calling the external engine and never resends an
// ambiguous launch.
func (s *Service) ScheduleFirmware(ctx context.Context, actor iam.Principal, operationID uuid.UUID, phase string) error {
	origin, err := s.firmwareOrigin()
	if err != nil {
		return err
	}
	if operationID == uuid.Nil || actor.ProjectID == nil || actor.TenantID == nil || !firmwarePhase(phase) {
		return iam.Invalid
	}
	project := *actor.ProjectID
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &actor, project, actor.DeploymentID, "provision.hardware.execute", true); err != nil {
		return err
	}

	var last firmwareDispatch
	var found bool
	previous, err := readFirmwareDispatch(s.IAM.Pool.QueryRow(ctx, `SELECT `+firmwareSelect+` FROM flows.firmware_dispatch
 WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3 AND operation_id=$4
 ORDER BY created_at DESC,dispatch_id DESC LIMIT 1`, actor.TenantID, project, actor.DeploymentID, operationID))
	if err == nil {
		last, found = previous, true
		active, err := s.refreshFirmwareDispatch(ctx, &last)
		if err != nil {
			return err
		}
		if active {
			return nil
		}
		if last.KestraExecutionID == nil && last.DispatchState == "unknown" {
			return firmwareError("PROVISION_FIRMWARE_DISPATCH_UNKNOWN", "The original firmware Flow could not be confirmed. Reconcile its receipt before another launch", 409)
		}
		if phase == "execute" {
			return nil
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	} else if phase != "execute" {
		return firmwareError("PROVISION_FIRMWARE_NOT_STARTED", "Start the approved firmware operation before requesting reconciliation", 409)
	}

	flowID, content, err := managedFirmwareFlow(project, origin)
	if err != nil {
		return err
	}
	ns := firmwareNamespace(project)
	if err := s.ensureFirmwareFlow(ctx, ns, flowID, content); err != nil {
		return err
	}
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	id := uuid.New()
	run = iam.WithEngineeringAudit(iam.WithPrincipal(run, &actor), actor.ProjectID, actor.DeploymentID)
	request, err := http.NewRequestWithContext(run, http.MethodPost, "http://keel.internal/provision/firmware/dispatch", nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-Request-ID", "provision-firmware-dispatch:"+id.String())
	replay := errors.New("firmware dispatch already reserved")
	err = s.IAM.Transaction(request, "flows.provision.firmware.dispatch", operationID.String(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(run, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "firmware-flow:"+operationID.String()); err != nil {
			return err
		}
		if err := s.Projects.CheckEngineeringScope(run, tx, &actor, project, actor.DeploymentID, "provision.hardware.execute", true); err != nil {
			return err
		}
		var current uuid.UUID
		err := tx.QueryRow(run, `SELECT dispatch_id FROM flows.firmware_dispatch WHERE operation_id=$1 ORDER BY created_at DESC,dispatch_id DESC LIMIT 1`, operationID).Scan(&current)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if (found && current != last.DispatchID) || (!found && current != uuid.Nil) {
			return replay
		}
		iam.Audit(request, nil, map[string]any{"dispatch_id": id, "phase": phase, "flow_id": flowID, "flow_revision": 1})
		_, err = tx.Exec(run, `INSERT INTO flows.firmware_dispatch(dispatch_id,operation_id,tenant_id,project_id,deployment_id,initiated_by,phase,namespace,flow_id,flow_revision)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,1)`, id, operationID, actor.TenantID, project, actor.DeploymentID, actor.UserID, phase, ns, flowID)
		return err
	})
	if errors.Is(err, replay) {
		return nil
	}
	if err != nil {
		return err
	}
	native, err := s.Adapter.LaunchFlow(run, ns, flowID, 1, []string{"keel_provision_firmware_dispatch:" + id.String()},
		map[string]string{"dispatch_id": id.String(), "phase": phase}, nil)
	if err != nil {
		var rejection *RuntimeError
		if errors.As(err, &rejection) && rejection.StatusCode >= 400 && rejection.StatusCode < 500 {
			if _, e := s.IAM.Pool.Exec(run, `UPDATE flows.firmware_dispatch SET dispatch_state='rejected' WHERE dispatch_id=$1 AND native_execution_id IS NULL`, id); e != nil {
				return e
			}
			return firmwareError("PROVISION_FIRMWARE_FLOW_REJECTED", "Kestra rejected the managed firmware Flow launch", 503)
		}
		return firmwareError("PROVISION_FIRMWARE_DISPATCH_UNKNOWN", "Firmware Flow submission may have reached Kestra; the existing dispatch receipt will be used for recovery", 503)
	}
	if !matchesFirmwareNative(native, firmwareDispatch{Namespace: ns, FlowID: flowID, Revision: 1}) {
		return firmwareError("PROVISION_FIRMWARE_DISPATCH_UNKNOWN", "Kestra did not return the expected firmware execution identity", 503)
	}
	return s.recordFirmwareNative(run, id, native)
}

func firmwarePhase(phase string) bool { return phase == "execute" || phase == "reconcile" }

var firmwareCallbackHost = regexp.MustCompile(`^[A-Za-z0-9.:[\]-]+$`)
var firmwareNativeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func matchesFirmwareNative(native nativeExecution, dispatch firmwareDispatch) bool {
	return firmwareNativeID.MatchString(native.ID) && native.Namespace == dispatch.Namespace &&
		native.FlowID == dispatch.FlowID && native.FlowRevision == dispatch.Revision
}

type labeledFirmwareNative struct {
	nativeExecution
	Labels []struct{ Key, Value string }
	Inputs struct {
		DispatchID string `json:"dispatch_id"`
		Phase      string
	}
	TaskRunList []struct {
		TaskID string
		State  struct{ Current string }
	}
}

func (n labeledFirmwareNative) matches(d firmwareDispatch) bool {
	if !matchesFirmwareNative(n.nativeExecution, d) {
		return false
	}
	for _, label := range n.Labels {
		if label.Key == "keel_provision_firmware_dispatch" && label.Value == d.DispatchID.String() {
			return true
		}
	}
	return false
}

func (n labeledFirmwareNative) authorizesPhase(d firmwareDispatch, phase string) bool {
	if n.Inputs.DispatchID != d.DispatchID.String() || n.Inputs.Phase != d.Phase || n.State.Current != "RUNNING" {
		return false
	}
	for _, run := range n.TaskRunList {
		if run.State.Current != "RUNNING" && run.State.Current != "SUBMITTED" {
			continue
		}
		if (run.TaskID == "initial" && phase == d.Phase) || (run.TaskID == "reconcile" && phase == "reconcile") {
			return true
		}
	}
	return false
}

func (s *Service) refreshFirmwareDispatch(ctx context.Context, d *firmwareDispatch) (bool, error) {
	if d.DispatchState == "rejected" {
		return false, nil
	}
	var known labeledFirmwareNative
	if d.KestraExecutionID == nil {
		query := url.Values{"size": {"2"}, "filters[namespace][EQUALS]": {d.Namespace},
			"filters[flowId][EQUALS]": {d.FlowID}, "filters[labels][EQUALS][keel_provision_firmware_dispatch]": {d.DispatchID.String()}}
		var found struct{ Results []labeledFirmwareNative }
		if err := s.Adapter.JSON(ctx, http.MethodGet, "/api/v1/main/executions/search?"+query.Encode(), nil, &found); err != nil {
			return false, dependency(err)
		}
		if len(found.Results) != 1 {
			return false, nil
		}
		known = found.Results[0]
	} else {
		if d.NativeState != nil && (terminalState(state(*d.NativeState)) || *d.NativeState == "DELETED") {
			return false, nil
		}
		if err := s.Adapter.JSON(ctx, http.MethodGet, "/api/v1/main/executions/"+url.PathEscape(*d.KestraExecutionID), nil, &known); err != nil {
			var upstream *RuntimeError
			if errors.As(err, &upstream) && upstream.StatusCode == http.StatusNotFound {
				_, err = s.IAM.Pool.Exec(ctx, `UPDATE flows.firmware_dispatch SET native_state='DELETED' WHERE dispatch_id=$1`, d.DispatchID)
				deleted := "DELETED"
				d.NativeState = &deleted
				return false, err
			}
			return false, dependency(err)
		}
	}
	if !known.matches(*d) {
		return false, firmwareError("PROVISION_FIRMWARE_EXECUTION_MISMATCH", "The firmware receipt could not be matched to its saved Flow", 409)
	}
	if err := s.recordFirmwareNative(ctx, d.DispatchID, known.nativeExecution); err != nil {
		return false, err
	}
	d.DispatchState, d.KestraExecutionID, d.NativeState = "dispatched", &known.ID, &known.State.Current
	return !terminalState(state(known.State.Current)), nil
}

func (s *Service) recordFirmwareNative(ctx context.Context, id uuid.UUID, native nativeExecution) error {
	result, err := s.IAM.Pool.Exec(ctx, `UPDATE flows.firmware_dispatch SET dispatch_state='dispatched',native_state=$2,native_execution_id=$3
 WHERE dispatch_id=$1 AND (native_execution_id IS NULL OR native_execution_id=$3)`, id, native.State.Current, native.ID)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return iam.Conflict
	}
	return nil
}

func (s *Service) registerFirmware(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/internal/flows/provision-firmware/{dispatch_id}/{phase}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.firmwareCallback(w, r); err != nil {
			iam.RespondError(w, err)
		}
	})
}

func (s *Service) firmwareCallback(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.firmwareOrigin(); err != nil {
		return err
	}
	supplied, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	got, want := sha256.Sum256([]byte(supplied)), sha256.Sum256([]byte(s.Firmware.CallbackToken))
	if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		return iam.Denied
	}
	id, err := iam.ID(r, "dispatch_id")
	phase := r.PathValue("phase")
	if err != nil || !firmwarePhase(phase) {
		return iam.Invalid
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512)
	var input struct {
		ExecutionID string `json:"execution_id"`
	}
	if iam.Decode(r, &input) != nil || !firmwareNativeID.MatchString(input.ExecutionID) {
		return iam.Invalid
	}

	ctx := r.Context()
	d, err := readFirmwareDispatch(s.IAM.Pool.QueryRow(ctx, `SELECT `+firmwareSelect+` FROM flows.firmware_dispatch WHERE dispatch_id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return iam.Denied
	}
	if err != nil {
		return err
	}
	if d.DispatchState == "rejected" || phase == "execute" && d.Phase != "execute" ||
		phase == "reconcile" && d.Phase == "execute" && d.InitialAt == nil ||
		d.KestraExecutionID != nil && *d.KestraExecutionID != input.ExecutionID {
		return iam.Denied
	}
	var native labeledFirmwareNative
	if err := s.Adapter.JSON(ctx, http.MethodGet, "/api/v1/main/executions/"+url.PathEscape(input.ExecutionID), nil, &native); err != nil {
		return dependency(err)
	}
	if native.ID != input.ExecutionID || !native.matches(d) || !native.authorizesPhase(d, phase) {
		return iam.Denied
	}
	p := iam.Principal{TenantID: &d.TenantID, ProjectID: &d.ProjectID, DeploymentID: d.DeploymentID, UserID: d.InitiatedBy}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, d.ProjectID, d.DeploymentID, "provision.hardware.execute", true); err != nil {
		return err
	}
	if err := s.recordFirmwareNative(ctx, id, native.nativeExecution); err != nil {
		return err
	}
	if phase == "execute" {
		result, err := s.IAM.Pool.Exec(ctx, `UPDATE flows.firmware_dispatch SET initial_at=now() WHERE dispatch_id=$1 AND initial_at IS NULL`, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			firmwareReply(w, "running")
			return nil
		}
	}
	// Provision persists claims before hardware I/O and owns the decision
	// to reconcile an existing device task or start the next approved wave.
	op, err := s.Firmware.Process(ctx, p, d.OperationID, phase)
	if err != nil {
		return err
	}
	_, err = s.IAM.Pool.Exec(ctx, `UPDATE flows.firmware_dispatch SET business_state=$2 WHERE dispatch_id=$1`, id, op.State)
	if err != nil {
		return err
	}
	firmwareReply(w, string(op.State))
	return nil
}

func firmwareReply(w http.ResponseWriter, status string) {
	done := true
	switch status {
	case "approved", "queued", "running", "waiting_device", "verifying":
		done = false
	}
	iam.JSON(w, http.StatusOK, map[string]any{"state": status, "done": done})
}

// FirmwareReferences returns only an existing operation's project-scoped
// receipt pointers. Provision owns authorization to view the operation.
func (s *Service) FirmwareReferences(ctx context.Context, actor iam.Principal, operationID uuid.UUID) ([]FirmwareReference, error) {
	if actor.ProjectID == nil || actor.TenantID == nil {
		return nil, iam.Denied
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT `+firmwareSelect+` FROM flows.firmware_dispatch WHERE tenant_id=$1 AND project_id=$2
 AND deployment_id IS NOT DISTINCT FROM $3 AND operation_id=$4 ORDER BY created_at DESC,dispatch_id DESC LIMIT 20`,
		actor.TenantID, actor.ProjectID, actor.DeploymentID, operationID)
	if err != nil {
		return nil, err
	}
	var refs []firmwareDispatch
	for rows.Next() {
		d, err := readFirmwareDispatch(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		refs = append(refs, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]FirmwareReference, 0, len(refs))
	for i := range refs {
		if i == 0 && s.Adapter != nil && s.Adapter.BaseURL != "" {
			// A stopped engine must not hide the last durable receipt or the
			// owning operation's independent per-target outcome.
			_, _ = s.refreshFirmwareDispatch(ctx, &refs[i])
		}
		out = append(out, refs[i].FirmwareReference)
	}
	return out, nil
}
