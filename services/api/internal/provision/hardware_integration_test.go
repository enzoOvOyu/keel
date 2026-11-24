package provision

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"keel/services/api/internal/cmdb"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/project"
	"keel/services/api/internal/provision/redfish"
)

func TestHardwareMaintenanceSimulator(t *testing.T) {
	endpoint, db := os.Getenv("KEEL_PROVISION_HTTP_SIM_URL"), os.Getenv("DATABASE_URL")
	if os.Getenv("INTEGRATION") != "1" || endpoint == "" || db == "" {
		t.Skip("set INTEGRATION, DATABASE_URL and KEEL_PROVISION_HTTP_SIM_URL for an isolated simulator and PostgreSQL database")
	}
	address, err := url.Parse(endpoint)
	if err != nil || address.Scheme != "https" || address.Hostname() != "127.0.0.1" || address.Port() == "" || address.Port() == "9445" {
		t.Fatal("use a dedicated loopback SIM instance, separate from the shared browser QA simulator")
	}
	dir := "../../../../infra/dev/provision-redfish"
	ca, err := os.ReadFile(filepath.Join(dir, ".keys", "ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(dir, ".env.sim"))
	if err != nil {
		t.Fatal(err)
	}
	credentials := map[string]string{}
	for _, line := range strings.Split(string(config), "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			credentials[key] = value
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenant, projectID, outside := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'isolated hardware fixture',$2)", tenant, tenant.String())
	operator, reviewer, stranger := uuid.New(), uuid.New(), uuid.New()
	for _, user := range []uuid.UUID{operator, reviewer, stranger} {
		exec("INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'SIM user','')", user, user.String())
		exec("INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)", tenant, user)
	}
	for _, projectID := range []uuid.UUID{projectID, outside} {
		exec("INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,$3,'SIM hardware fixture',$4)",
			projectID, tenant, "sim-"+projectID.String()[:12], operator)
	}
	t.Cleanup(func() {
		clean, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		cleanupPool, err := pgxpool.New(clean, db)
		if err != nil {
			t.Error(err)
			return
		}
		defer cleanupPool.Close()
		for _, id := range []uuid.UUID{projectID, outside} {
			if _, err := cleanupPool.Exec(clean, "SELECT project.purge_project($1)", id); err != nil {
				t.Error(err)
			}
		}
		if _, err := cleanupPool.Exec(clean, "DELETE FROM platform.secret_record WHERE scope=$1 AND purpose='provision_bmc_password'",
			"tenant/"+tenant.String()+"/project/"+projectID.String()); err != nil {
			t.Error(err)
		}
	})
	type account struct {
		Project    uuid.UUID
		Deployment *uuid.UUID
		Token      string
	}
	seedUser := func(id, projectID uuid.UUID, role string) account {
		t.Helper()
		exec("INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)", uuid.New(), projectID, id)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id)
		 SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND scope='project' AND name=$5`, uuid.New(), id, tenant, projectID, role)
		token := iam.Random()
		exec("INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'hardware',$4,now()+interval '5 minutes')",
			uuid.New(), id, iam.Digest(token), tenant)
		return account{Project: projectID, Token: token}
	}
	op := seedUser(operator, projectID, "SE")
	review := seedUser(reviewer, projectID, "DL")
	other := seedUser(stranger, outside, "DL")
	deployment := uuid.New()
	exec(`INSERT INTO project.deployment(deployment_id,project_id,code,name,status)
	 VALUES($1,$2,'sim-hardware','SIM hardware deployment','active')`, deployment, projectID)
	assets := []uuid.UUID{uuid.New(), uuid.New()}
	slices.SortFunc(assets, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	for i, asset := range assets {
		exec("INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'asset',$3)", asset, tenant, fmt.Sprint("SIM Host ", i+1))
		exec(`INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,fact_state,planned_asset_key,provenance)
		 VALUES($1,$2,'server','planned',$3,'[{}]'::jsonb)`, asset, tenant, asset.String())
		var dep *uuid.UUID
		if i == 0 {
			dep = &deployment
		}
		exec(`INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,deployment_id,valid_from)
		 VALUES($1,$2,$3,$4,$5,now()-interval '1 minute')`, uuid.New(), tenant, asset, projectID, dep)
	}
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	facts := &cmdb.Service{IAM: identity, Projects: projects}
	secrets, err := secretstore.New(database.New(pool), "isolated-hardware-test", map[string]string{"isolated-hardware-test": strings.Repeat("08", 32)})
	if err != nil {
		t.Fatal(err)
	}
	objects := &hardwareTestObjects{Data: map[string][]byte{}}
	policy := redfish.Policy{CAPEM: ca, Hosts: []string{address.Host}}
	service := &Service{IAM: identity, Projects: projects, ValidateLiveTargets: facts.ValidateExecutionTargets,
		Hardware: &HardwareService{Connect: policy.Connect, Secrets: secrets, Simulator: true,
			Store:         func(context.Context) (storage.ObjectStore, error) { return objects, nil },
			CheckIdentity: facts.CheckProvisionHardwareIdentity, ResolveDeployment: facts.ResolveProvisionHardwareDeployment,
			RecordFacts: func(ctx context.Context, actor iam.Principal, in HardwareFacts) ([]HardwareFactReceipt, error) {
				record, err := facts.ApplyProvisionHardwareReadback(ctx, actor, cmdb.ProvisionHardwareReadback{
					OperationID: in.OperationID, AssetID: in.AssetID, Versions: in.Versions, ObservedAt: in.ObservedAt, Simulator: true,
				})
				var receipts []HardwareFactReceipt
				for _, item := range record.Items {
					if item.ObservationId != nil {
						receipts = append(receipts, HardwareFactReceipt{ObservationId: *item.ObservationId, Status: string(item.Status)})
					}
				}
				return receipts, err
			},
		}}
	mux := http.NewServeMux()
	service.Register(mux)
	call := func(who account, method, path string, body io.Reader, contentType, key string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "http://keel.test/api/v1/provision"+path, body).WithContext(ctx)
		req.AddCookie(&http.Cookie{Name: "keel_session", Value: who.Token})
		req.Header.Set("X-Project-ID", who.Project.String())
		if who.Deployment != nil {
			req.Header.Set("X-Deployment-ID", who.Deployment.String())
		}
		req.Header.Set("X-CSRF-Token", "hardware")
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Idempotency-Key", key)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s returned %d, expected %d: %s", method, path, res.Code, want, res.Body.String())
		}
		return res.Body.Bytes()
	}
	jsonCall := func(who account, method, path string, body any, key string, want int) []byte {
		t.Helper()
		var input io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			input = bytes.NewReader(b)
		}
		return call(who, method, path, input, "application/json", key, want)
	}
	var rootCA = x509.NewCertPool()
	if !rootCA.AppendCertsFromPEM(ca) {
		t.Fatal("missing simulator test CA")
	}
	simClient := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: rootCA, MinVersion: tls.VersionTLS12}}, Timeout: 5 * time.Second}
	control := func(host, operation, mode string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"operation": operation, "mode": mode})
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/__sim/"+host, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Sim-Control", credentials["SIM_CONTROL_TOKEN"])
		resp, err := simClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("simulator control returned %d", resp.StatusCode)
		}
	}
	for i, asset := range assets {
		n := i + 1
		path := "/assets/" + asset.String() + "/oob"
		binding := map[string]any{"endpoint": endpoint, "expected_system_uuid": fmt.Sprintf("7a000000-0000-4000-8000-00000000000%d", n), "expected_serial": fmt.Sprintf("KEEL-SIM-00%d", n)}
		fixture := credentials[fmt.Sprintf("SIM_PASSWORD_%d", n)]
		jsonCall(op, "PUT", path+"/binding", binding, "", 200)
		jsonCall(other, "GET", path, nil, "", 403)
		jsonCall(op, "PUT", path+"/credential", map[string]string{"username": fmt.Sprintf("keel-sim-%d", n), "password": "incorrect"}, "", 403)
		raw := jsonCall(op, "PUT", path+"/credential", map[string]string{"username": fmt.Sprintf("keel-sim-%d", n), "password": fixture}, "", 200)
		if bytes.Contains(raw, []byte(fixture)) || bytes.Contains(raw, []byte("secret_ref")) {
			t.Fatal("stored credential leaked in the hardware view")
		}
		var device h.ProvisionOobDevice
		if err := json.Unmarshal(raw, &device); err != nil || device.BindingState != "bound" || device.AccessState != "reachable" {
			t.Fatalf("device did not verify: %s, %v", raw, err)
		}
		if i == 0 {
			narrow := op
			narrow.Deployment = &deployment
			narrowRaw := jsonCall(narrow, "GET", path, nil, "", 200)
			var narrowDevice h.ProvisionOobDevice
			if err := json.Unmarshal(narrowRaw, &narrowDevice); err != nil || narrowDevice.BindingId == nil ||
				device.BindingId == nil || *narrowDevice.BindingId != *device.BindingId || narrowDevice.Credential == nil {
				t.Fatalf("project and deployment links did not resolve the same verified binding: %s", narrowRaw)
			}
		}
	}
	step := func(id uuid.UUID, actor account, action string) h.ProvisionHardwareOperation {
		t.Helper()
		var state h.ProvisionHardwareOperation
		raw := jsonCall(actor, "POST", "/hardware-operations/"+id.String()+"/"+action, nil, "", 200)
		if err := json.Unmarshal(raw, &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	createPlan := func(plan any, key string) h.ProvisionHardwareOperation {
		t.Helper()
		raw := jsonCall(op, "POST", "/hardware-operations", plan, key, 201)
		var state h.ProvisionHardwareOperation
		if err := json.Unmarshal(raw, &state); err != nil || state.State != "awaiting_approval" {
			t.Fatalf("valid plan did not pass preflight: %s, %v", raw, err)
		}
		return state
	}
	power := map[string]any{"kind": "power", "asset_ids": assets[:1], "power_action": "On"}
	powerPlan := createPlan(power, "power")
	if same := createPlan(power, "power"); same.OperationId != powerPlan.OperationId {
		t.Fatal("idempotent plan returned a different operation")
	}
	power["power_action"] = "ForceOff"
	jsonCall(op, "POST", "/hardware-operations", power, "power", 409)
	jsonCall(op, "POST", "/hardware-operations/"+powerPlan.OperationId.String()+"/execute", nil, "", 409)
	step(powerPlan.OperationId, review, "approve")
	control("host-1", "power", "lost_response")
	if state := step(powerPlan.OperationId, op, "execute"); state.State != "unknown" {
		t.Fatalf("lost device receipt must be uncertain: %#v", state.Targets)
	}
	if state := step(powerPlan.OperationId, op, "reconcile"); state.State != "succeeded" {
		t.Fatalf("power must reconcile actual readback: %#v", state.Targets)
	}
	control("host-1", "power", "clear")
	bios := createPlan(map[string]any{"kind": "bios", "asset_ids": assets[:1], "bios_attributes": map[string]any{"ProcVirtualization": "Disabled"}}, "bios")
	step(bios.OperationId, review, "approve")
	step(bios.OperationId, op, "execute")
	if state := step(bios.OperationId, op, "reconcile"); state.State != "reboot_required" {
		t.Fatalf("staged BIOS must wait for reboot: %#v", state.Targets)
	}
	step(bios.OperationId, op, "reboot")
	if state := step(bios.OperationId, op, "reconcile"); state.State != "verifying" {
		t.Fatalf("rebooted BIOS must record writeback receipt: %#v", state.Targets)
	}
	if state := step(bios.OperationId, op, "reconcile"); state.State != "succeeded" || state.Targets[0].Observations == nil {
		t.Fatalf("BIOS fact was not recorded: %#v", state.Targets)
	}
	object := []byte(`{"version":"2.0.0"}`)
	hash := sha256.Sum256(object)
	var multi bytes.Buffer
	form := multipart.NewWriter(&multi)
	for field, value := range map[string]string{"vendor": "Keel Laboratory", "model": "Keel SIM Server", "hardware_revision": "A1",
		"component": "SIM-BIOS", "version": "2.0.0", "source": "isolated simulator fixture", "supported_from": "1.0.0", "sha256": hex.EncodeToString(hash[:])} {
		if err := form.WriteField(field, value); err != nil {
			t.Fatal(err)
		}
	}
	file, err := form.CreateFormFile("file", "test.firmware")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(object); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	pkgRaw := call(op, "POST", "/firmware-packages", &multi, form.FormDataContentType(), "fixture-pkg", 201)
	var pkg h.ProvisionFirmwarePackage
	if err := json.Unmarshal(pkgRaw, &pkg); err != nil {
		t.Fatal(err)
	}
	jsonCall(review, "POST", "/firmware-packages/"+pkg.PackageId.String()+"/approve", nil, "", 200)
	firmware := createPlan(map[string]any{"kind": "firmware", "asset_ids": assets, "firmware_package_id": pkg.PackageId, "canary": 1, "max_parallel": 2}, "firmware")
	step(firmware.OperationId, review, "approve")
	control("host-2", "firmware", "no_effect")
	step(firmware.OperationId, op, "execute")
	var final h.ProvisionHardwareOperation
	for i := 0; i < 16; i++ {
		final = step(firmware.OperationId, op, "reconcile")
		if final.State == "partial" {
			break
		}
		time.Sleep(350 * time.Millisecond)
	}
	if final.State != "partial" || final.Targets[0].State != "succeeded" || final.Targets[1].State != "failed" {
		t.Fatalf("expected first device verified and second unchanged, got %#v", final.Targets)
	}
}

type hardwareTestObjects struct {
	mu   sync.Mutex
	Data map[string][]byte
}

func (s *hardwareTestObjects) Put(_ context.Context, key string, body io.Reader, _ int64, _, _ string) error {
	b, err := io.ReadAll(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Data[key] = b
	return err
}
func (s *hardwareTestObjects) Get(_ context.Context, key string) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return io.NopCloser(bytes.NewReader(s.Data[key])), nil
}
func (*hardwareTestObjects) Head(context.Context, string) (*s3.HeadObjectOutput, error) {
	return nil, nil
}
func (s *hardwareTestObjects) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Data, key)
	return nil
}
