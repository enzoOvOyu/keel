package flows

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

func TestManagedFirmwareFlowIdentity(t *testing.T) {
	project := uuid.New()
	origin := "http://host.docker.internal:18082"
	id, first, err := managedFirmwareFlow(project, origin)
	if err != nil {
		t.Fatal(err)
	}
	again, second, err := managedFirmwareFlow(project, origin)
	if err != nil || id != again || string(first) != string(second) {
		t.Fatal("managed source and Flow id must remain pinned")
	}
	foreign, _, err := managedFirmwareFlow(uuid.New(), origin)
	if err != nil || foreign == id || firmwareNamespace(project) == namespace(project) {
		t.Fatal("firmware must be scoped to a private per-project namespace")
	}
	source := string(first)
	for _, wanted := range []string{origin, "secret('KEEL_PROVISION_FIRMWARE_CALLBACK')", "maxIterations: 60", "maxDuration: PT20M", "followRedirects: false"} {
		if !strings.Contains(source, wanted) {
			t.Fatalf("missing managed template field %q", wanted)
		}
	}
	for _, forbidden := range []string{"password", "tenant_id", "initiated_by", "deployment_id", "CALLBACK_ORIGIN"} {
		if strings.Contains(source, forbidden) {
			t.Fatalf("private business data must not appear in Flow source: %s", forbidden)
		}
	}
}

func TestManagedFirmwareCallbackRequiresExactNativeIdentity(t *testing.T) {
	d := firmwareDispatch{
		FirmwareReference: FirmwareReference{DispatchID: uuid.New(), Phase: "execute"},
		Namespace:         firmwareNamespace(uuid.New()),
		FlowID:            "keel_provision_firmware_identity",
		Revision:          1,
	}
	payload := map[string]any{"id": "native-id", "namespace": d.Namespace, "flowId": d.FlowID, "flowRevision": d.Revision,
		"state":       map[string]any{"current": "RUNNING"},
		"labels":      []any{map[string]any{"key": "keel_provision_firmware_dispatch", "value": d.DispatchID}},
		"inputs":      map[string]any{"dispatch_id": d.DispatchID, "phase": d.Phase},
		"taskRunList": []any{map[string]any{"taskId": "initial", "state": map[string]any{"current": "RUNNING"}}}}
	b, _ := json.Marshal(payload)
	var native labeledFirmwareNative
	if err := json.Unmarshal(b, &native); err != nil {
		t.Fatal(err)
	}
	if !native.matches(d) || !native.authorizesPhase(d, "execute") || native.authorizesPhase(d, "reconcile") {
		t.Fatal("initial active task may advance only the exact saved initial phase")
	}
	native.TaskRunList[0].TaskID = "reconcile"
	if native.authorizesPhase(d, "execute") || !native.authorizesPhase(d, "reconcile") {
		t.Fatal("reconcile active task cannot re-enter initial device dispatch")
	}
	native.Inputs.DispatchID = uuid.NewString()
	if native.authorizesPhase(d, "reconcile") {
		t.Fatal("mismatched persisted dispatch")
	}
	native.FlowRevision++
	if native.matches(d) {
		t.Fatal("mismatched fixed Flow revision")
	}
}

func TestManagedFirmwareRequiresConfiguration(t *testing.T) {
	s := &Service{}
	err := s.ScheduleFirmware(t.Context(), iam.Principal{}, uuid.New(), "execute")
	var expected *iam.Failure
	if !errors.As(err, &expected) || expected.Code != "PROVISION_FIRMWARE_ORCHESTRATOR_UNCONFIGURED" {
		t.Fatalf("missing dependencies must explicitly stop firmware scheduling: %v", err)
	}
	for _, status := range []string{"queued", "running", "waiting_device", "verifying", "unknown", "succeeded", "partial", "failed", "cancelled"} {
		r := httptest.NewRecorder()
		firmwareReply(r, status)
		var reply struct {
			Done  bool
			State string
		}
		err := json.Unmarshal(r.Body.Bytes(), &reply)
		active := status == "queued" || status == "running" || status == "waiting_device" || status == "verifying"
		if err != nil || r.Code != http.StatusOK || reply.State != status || reply.Done == active {
			t.Fatalf("unexpected polling state for %s (%+v)", status, reply)
		}
	}
}
