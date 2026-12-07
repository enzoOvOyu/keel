package kickoff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/cmdb"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
	"keel/services/api/internal/provision"
)

const fixtureGPUCount = 8

func TestProvisionFrozenRelease(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, user, projectID, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'provision',$2)`, tenant, tenant.String())
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'provision reviewer','')`, user, user.String())
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	for _, id := range []uuid.UUID{projectID, other} {
		exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,$3,'provision fixture',$4)`, id, tenant, "prov-"+id.String()[:12], user)
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), id, user)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, id)
	}
	defer func() {
		for _, id := range []uuid.UUID{projectID, other} {
			if _, err := pool.Exec(ctx, `SELECT project.purge_project($1)`, id); err != nil {
				t.Error(err)
			}
		}
	}()
	deployment := uuid.New()
	exec(`INSERT INTO project.deployment(deployment_id,project_id,code,name) VALUES($1,$2,'provision-fixture','Provision fixture deployment')`, deployment, projectID)
	token := iam.Random()
	exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(token), tenant)
	manufacturer, model, variant, modelRev := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	makerName := "provision-" + manufacturer.String()
	exec(`INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES($1,$2,$2)`, manufacturer, makerName)
	exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'provision model','global','server')`, model, manufacturer)
	exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'fixture','server_system','global')`, variant, model)
	exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope) VALUES($1,$2,$3,'fixture','global')`, modelRev, model, variant)
	exec(`INSERT INTO cmdb.component_template(model_revision_id,template_path,component_type,quantity,catalog_scope) VALUES($1,'gpu','gpu',$2,'global')`, modelRev, fixtureGPUCount)
	dimm, dimmVariant, dimmRevision := uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'fixture DIMM','global','memory')`, dimm, manufacturer)
	exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'fixture','memory','global')`, dimmVariant, dimm)
	exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope) VALUES($1,$2,$3,'fixture','global')`, dimmRevision, dimm, dimmVariant)
	exec(`INSERT INTO cmdb.component_template(model_revision_id,template_path,component_type,component_model_revision_id,quantity,catalog_scope)
	 VALUES($1,'dimm','memory',$2,1,'global')`, modelRev, dimmRevision)
	exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$3 WHERE model_revision_id IN ($1,$2)`, modelRev, dimmRevision, user)

	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	facts := &cmdb.Service{IAM: identity, Projects: projects}
	artifactRoot := t.TempDir()
	image := []byte("fixture-image-content")
	script := []byte("#!ipxe\necho fixture entry\n")
	for name, body := range map[string][]byte{"fixture.iso": image, "entry.ipxe": script} {
		if err := os.WriteFile(filepath.Join(artifactRoot, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	profile := provision.Profile{Revision: uuid.New(), Project: projectID, ModelRevisions: []uuid.UUID{modelRev}, ImageID: uuid.New(),
		ImageDigest: fmt.Sprintf("%x", sha256.Sum256(image)), ImageSource: "fixture.iso", Architecture: "amd64", BootMethod: "pxe", BootNetwork: "lab", TargetDisk: "/dev/vda",
		BootScript: "entry.ipxe", BootScriptSHA256: fmt.Sprintf("%x", sha256.Sum256(script)), KeaSubnetID: 27}
	svc := &Service{IAM: identity, Projects: projects, CMDB: facts, ProvisionCatalog: &provision.Catalog{Revision: uuid.New(), Profiles: []provision.Profile{profile}}}
	facts.ProvisionRelease = svc.VerifyProvisionRelease
	worker := &jobs.Worker{Pool: pool, Concurrency: 1, Lease: 30 * time.Second}
	installation := &provision.Service{IAM: identity, Projects: projects, Catalog: svc.ProvisionCatalog, InstallInput: svc.ReadProvisionInstallation, Targets: facts.ProvisionTargets, FilterTargets: facts.FilterProvisionMembers, Receipts: svc, Worker: worker}
	worker.Handlers = map[string]jobs.Handler{jobs.KindProvisionBoot: installation.HandleBootPreparation}
	flow := &fixtureProvisionFlow{t: t, id: uuid.New(), manufacturer: makerName}
	installation.Boot = &provision.BootArtifacts{Root: artifactRoot, Cache: t.TempDir(), PublicURL: "http://keel.test"}
	installation.Flows = flow
	installation.HostAddressPrefixes, installation.HostAddressPlan = facts.HostAddressPrefixes, facts.HostAddressPlan
	installation.PublishAddressPlan = svc.PublishProvisionIPPlan
	installation.ValidateLiveTargets = facts.ValidateExecutionTargets
	installation.CaptureRevision = facts.CaptureEngineeringRevision
	installation.VerifyDeliverySnapshot = func(ctx context.Context, p iam.Principal, revision uuid.UUID, in []provision.DeliveryEvidence) error {
		return facts.VerifyProvisionDeliverySnapshot(ctx, p, revision, []cmdb.ProvisionDeliveryEvidence{cmdb.ProvisionDeliveryEvidence(in[0])})
	}
	installation.CommitBaselineFacts = func(ctx context.Context, p iam.Principal, in provision.BaselineFacts) (c.CmdbObservationBulkResponse, error) {
		gpus := make([]cmdb.ProvisionGPUFact, 0, len(in.Discovery.GPU))
		for _, gpu := range in.Discovery.GPU {
			gpus = append(gpus, cmdb.ProvisionGPUFact{UUID: gpu.UUID, PCIBDF: gpu.PCIBDF, Name: gpu.Name, Slot: gpu.Slot})
		}
		hardware := make([]cmdb.ProvisionComponentFact, 0, len(in.Discovery.Hardware))
		for _, item := range in.Discovery.Hardware {
			hardware = append(hardware, cmdb.ProvisionComponentFact{ComponentType: item.ComponentType, Source: item.Source,
				Vendor: item.Vendor, Model: item.Model, PartNumber: item.PartNumber, Serial: item.Serial, Slot: item.Slot, PCIBDF: item.PCIBDF, IBGUID: item.IBGUID, CapacityBytes: item.CapacityBytes})
		}
		interfaces := make([]cmdb.ProvisionInterfaceFact, 0, len(in.Discovery.Interfaces))
		for _, item := range in.Discovery.Interfaces {
			interfaces = append(interfaces, cmdb.ProvisionInterfaceFact(item))
		}
		result, err := facts.ApplyReviewedProvisionDiscovery(ctx, p, cmdb.ReviewedProvisionDiscovery{
			AssetID: in.AssetID, FlowID: in.FlowID, ReviewID: in.BaselineID, ObservedAt: in.ObservedAt,
			Serial: in.Discovery.Serial, Software: in.Discovery.Software, Manufacturer: in.Discovery.Manufacturer,
			BootID: in.Discovery.BootID, GPU: gpus, Hardware: hardware, Interfaces: interfaces,
		})
		if err != nil {
			t.Logf("CMDB writeback: %v", err)
		}
		return result, err
	}
	installation.CheckDeliveryEvidence = func(ctx context.Context, p iam.Principal, in []provision.DeliveryEvidence) error {
		return facts.CheckProvisionDeliveryEvidence(ctx, p, []cmdb.ProvisionDeliveryEvidence{cmdb.ProvisionDeliveryEvidence(in[0])})
	}
	facts.ProvisionTopologyDelivery = installation.ReadTopologyInstallDelivery
	facts.ProvisionSoftwareEvidence = installation.TopologyInstallSoftware
	facts.FleetProvision = installation.FleetStatus
	identity.RegisterExtra = func(m *http.ServeMux) { svc.Register(m); facts.Register(m); installation.Register(m) }
	mux := http.NewServeMux()
	identity.Register(mux)
	requestProject := projectID
	var requestDeployment uuid.UUID
	match := "1"
	call := func(method, path string, body any, key string, status int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(marsh(body)))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", requestProject.String())
		if requestDeployment != uuid.Nil {
			r.Header.Set("X-Deployment-ID", requestDeployment.String())
		}
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("If-Match", match)
		if key == "" {
			key = uuid.NewString()
		}
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if status == http.StatusOK && strings.HasSuffix(path, "/boot-reservations") && !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("boot reservations may be cached: %s", w.Header().Get("Cache-Control"))
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	now := time.Now().UTC()
	policy := uuid.MustParse("14ec8826-7a61-5f34-8d75-d6847ed5d260")
	provenance := []any{map[string]any{"source_system": "manual", "source_revision_id": "fixture", "evidence_ref": "fixture:planning", "observed_at": now, "received_at": now, "authority_policy_revision": policy}}
	ids := []string{}
	for _, name := range []string{"first", "second", "outside selection"} {
		asset := call("POST", "/cmdb/assets", map[string]any{"display_name": name, "asset_type": "server", "fact_state": "planned",
			"provenance": provenance}, "", 201)
		id := asset["data"].(map[string]any)["asset_id"].(string)
		call("POST", "/cmdb/assets/"+id+"/model-binding", map[string]any{"model_revision_id": modelRev}, "", 200)
		call("POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": projectID, "valid_from": now}, "", 201)
		ids = append(ids, id)
	}
	rack := call("POST", "/cmdb/assets", map[string]any{"display_name": "Provision fixture rack", "asset_type": "rack", "fact_state": "planned", "provenance": provenance}, "", 201)["data"].(map[string]any)["asset_id"].(string)
	call("POST", "/cmdb/ci/"+rack+"/project-assignments", map[string]any{"project_id": projectID, "valid_from": now}, "", 201)
	call("POST", "/cmdb/placements", map[string]any{"rack_ci_id": rack, "asset_ci_id": ids[0], "u_start": 1,
		"u_height": 1, "mounting_face": "front", "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "fixture:planning"}, "", 201)
	capture := func(source string) string {
		body := call("POST", "/cmdb/revisions", map[string]any{"project_id": projectID, "asset_ids": append(ids, rack), "valid_at": time.Now().UTC(), "source_revision_ids": []string{source}}, "", 201)
		return body["data"].(map[string]any)["cmdb_revision"].(map[string]any)["revision_id"].(string)
	}
	revision := capture("fixture-first")
	base := "/kickoff/scenarios/provisioning"
	scope := "?project_id=" + projectID.String()
	save := func(expected any, profileRev any, overrides ...map[string]any) map[string]any {
		if overrides == nil {
			overrides = []map[string]any{}
		}
		return call("PATCH", base+scope, map[string]any{"expected_revision": expected, "preparation": map[string]any{"scenario_key": "provisioning", "device_ids": ids[:2], "project_profile_revision_id": profileRev, "group_bindings": []any{}, "device_overrides": overrides, "network_dependency_release_ids": []any{}}}, "", 200)
	}
	validate := func(draft map[string]any) map[string]any {
		return call("POST", base+"/validate"+scope, map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": revision}, "", 200)
	}
	first := save(1, nil)
	blocked := validate(first)
	if blocked["state"] != "blocked" || blocked["blocking_count"] != float64(1) {
		t.Fatal(blocked)
	}
	results := call("GET", base+"/readiness/results"+scope+"&readiness_id="+blocked["readiness_id"].(string), nil, "", 200)
	if items := results["items"].([]any); len(items) != 1 || items[0].(map[string]any)["rule_id"] != "PROVISION_PROFILE_REQUIRED" {
		t.Fatal(results)
	}
	macPrefix := fmt.Sprintf("02:%02x:%02x:%02x:%02x:", projectID[0], projectID[1], projectID[2], projectID[3])
	bootMAC := macPrefix + "01"
	alternate := profile
	alternate.Revision = uuid.New()
	alternate.Name = "Alternate configuration"
	svc.ProvisionCatalog.Profiles = append(svc.ProvisionCatalog.Profiles, alternate)
	readyDraft := save(first["revision"], profile.Revision, map[string]any{
		"asset_id": ids[0], "field_path": "boot_mac", "value": strings.ToUpper(strings.ReplaceAll(bootMAC, ":", "-")),
		"reason": "Fixture boot port", "evidence_refs": []string{},
	}, map[string]any{"asset_id": ids[1], "field_path": "profile_revision_id", "value": alternate.Revision.String(), "reason": "Select compatible profile", "evidence_refs": []string{}})
	ready := validate(readyDraft)
	if ready["state"] != "ready" {
		t.Fatal(ready)
	}
	publish := map[string]any{"expected_revision": readyDraft["revision"], "scenario_revision_id": readyDraft["scenario_revision_id"],
		"readiness_id": ready["readiness_id"], "cmdb_revision_id": revision, "ip_plan_revision_id": nil, "acknowledged_warning_ids": []any{}, "reason": "fixture"}
	release := call("POST", base+"/releases"+scope, publish, "provision-publish", 201)
	releaseID := release["release_id"].(string)
	if replay := call("POST", base+"/releases"+scope, publish, "provision-publish", 201); replay["release_id"] != releaseID {
		t.Fatal(replay)
	}
	call("GET", "/kickoff/releases/"+releaseID, nil, "", 200)
	actor := iam.Principal{TenantID: &tenant, UserID: user, ProjectID: &projectID}
	binding := ports.ReleaseBinding{Scope: k.KickoffScope{ProjectId: projectID}, ReleaseID: uuid.MustParse(releaseID), Consumer: "provision", CMDBRevisionID: uuid.MustParse(revision)}
	if _, err := svc.ReadPublished(ctx, actor, binding); err != nil {
		t.Fatal(err)
	}

	preflight := "/provision/preflight?release_id=" + releaseID + "&cmdb_revision_id=" + revision
	alternateTarget := call("GET", preflight+"&target_search="+ids[1], nil, "", 200)["items"].([]any)
	if len(alternateTarget) != 1 || alternateTarget[0].(map[string]any)["profile_name"] != alternate.Name {
		t.Fatal("per-target installation profile not retained", alternateTarget)
	}
	filtered := call("GET", preflight+"&target_search="+ids[0], nil, "", 200)
	if len(filtered["items"].([]any)) != 1 || filtered["items"].([]any)[0].(map[string]any)["asset_id"] != ids[0] {
		t.Fatal("filtered preflight returned the wrong CI", filtered)
	}
	preview := call("GET", preflight+"&limit=1", nil, "", 200)
	if preview["target_count"] != float64(2) || preview["hardware_check"] != "not_checked" || len(preview["items"].([]any)) != 1 || preview["next_cursor"] == nil {
		t.Fatal(preview)
	}
	pageTwo := call("GET", preflight+"&limit=1&cursor="+preview["next_cursor"].(string), nil, "", 200)
	if pageTwo["next_cursor"] != nil || len(pageTwo["items"].([]any)) != 1 || pageTwo["items"].([]any)[0].(map[string]any)["asset_id"] == preview["items"].([]any)[0].(map[string]any)["asset_id"] {
		t.Fatal(pageTwo)
	}
	for _, page := range []map[string]any{preview, pageTwo} {
		item := page["items"].([]any)[0].(map[string]any)
		if item["asset_id"] == ids[0] && item["boot_mac"] != bootMAC ||
			item["asset_id"] == ids[1] && item["boot_mac"] != nil {
			t.Fatal(item)
		}
	}
	newManifest := map[string]any{"release_id": releaseID, "cmdb_revision_id": revision}
	frozen := call("POST", "/provision/manifests", newManifest, "freeze-manifest", 201)
	frozenID := frozen["manifest_id"].(string)
	if old := call("POST", "/provision/manifests", newManifest, "freeze-manifest", 201); old["manifest_id"] != frozenID || frozen["confirmed_at"] != nil {
		t.Fatal(old)
	}
	manifests := call("GET", "/provision/workspace?release_id="+releaseID, nil, "", 200)
	if manifests["selected_manifest"].(map[string]any)["manifest_id"] != frozenID || manifests["boot_service"].(map[string]any)["configured"] != true {
		t.Fatal(manifests)
	}
	requestProject = other
	call("POST", "/provision/manifests/"+frozenID+"/confirm", nil, "", 404)
	requestProject = projectID

	query := "/cmdb/projects/" + projectID.String() + "/provision-input?cmdb_revision_id=" + revision + "&kickoff_release_id=" + releaseID + "&section="
	seen := map[string]bool{}
	page := call("GET", query+"devices&limit=1", nil, "", 200)
	if !page["has_more"].(bool) {
		t.Fatal(page)
	}
	if item := page["items"].([]any)[0].(map[string]any); item["model_revision_id"] != modelRev.String() ||
		item["provision_expected_gpu_count"] != float64(fixtureGPUCount) {
		t.Fatal("The frozen CMDB consumer omits the same model expectations as Provision preflight", item)
	}
	seen[page["items"].([]any)[0].(map[string]any)["asset_id"].(string)] = true
	cursor := page["next_cursor"].(string)
	page = call("GET", query+"devices&limit=1&cursor="+cursor, nil, "", 200)
	seen[page["items"].([]any)[0].(map[string]any)["asset_id"].(string)] = true
	if !seen[ids[0]] || !seen[ids[1]] || seen[ids[2]] || page["has_more"].(bool) {
		t.Fatal(seen, page)
	}
	call("GET", query+"model_revisions&limit=1&cursor="+cursor, nil, "", 409)
	for _, section := range []string{"model_revisions", "expected_components", "components", "realizations", "slots", "interfaces", "ports", "external_refs", "observed_facts", "observed_software_facts"} {
		out := call("GET", query+section, nil, "", 200)
		want := 0
		switch section {
		case "model_revisions":
			want = 2
		case "expected_components":
			want = 4
		}
		if got := len(out["items"].([]any)); got != want {
			t.Fatalf("%s: got %d want %d", section, got, want)
		}
	}
	newer := capture("fixture-next")
	call("GET", strings.Replace(query, revision, newer, 1)+"devices", nil, "", 409)
	requestProject = other
	call("GET", query+"devices", nil, "", 403)
	requestProject = projectID
	save(readyDraft["revision"], nil)
	call("GET", query+"devices", nil, "", 200)
	status := call("GET", "/kickoff/releases/"+releaseID+"/status", nil, "", 200)
	if status["freshness"] != "stale" {
		t.Fatal(status)
	}
	batchInput := map[string]any{
		"release_id":       releaseID,
		"cmdb_revision_id": revision,
		"asset_ids":        ids[:2],
		"boot_targets":     []any{},
	}
	call("POST", "/provision/batches", map[string]any{"manifest_id": frozenID, "asset_ids": ids[:2]}, "install-unconfirmed", 409)
	batch := call("POST", "/provision/batches", batchInput, "install-batch", 201)
	batchID := batch["batch_id"].(string)
	if batch["manifest_id"] != frozenID || call("GET", "/provision/workspace?release_id="+releaseID, nil, "", 200)["selected_manifest"].(map[string]any)["confirmed_at"] == nil {
		t.Fatal(batch)
	}
	if replay := call("POST", "/provision/batches", batchInput, "install-batch", 201); replay["batch_id"] != batchID {
		t.Fatal(replay)
	}
	batchPath := "/provision/batches/" + batchID
	progress := call("GET", batchPath+"/progress", nil, "", 200)
	if progress["updated_at"] == nil || progress["installed"] != float64(0) {
		t.Fatal("unexpected initial batch progress", progress)
	}
	reservationPath := batchPath + "/boot-reservations"
	list := call("GET", batchPath, nil, "", 200)
	targets := list["targets"].([]any)
	if len(targets) != 2 {
		t.Fatal(list)
	}
	target, second := targets[0].(map[string]any), targets[1].(map[string]any)
	if target["asset_id"] != ids[0] || target["state"] != "prepared" || target["boot_preparation_state"] != "queued" || target["model_name"] != "provision model" ||
		second["asset_id"] != ids[1] || second["state"] != "prepared" || second["boot_preparation_state"] != nil {
		t.Fatal(list)
	}
	targetID, assetID := target["target_id"].(string), target["asset_id"].(string)
	flow.asset = assetID
	targetPath := "/provision/targets/" + targetID
	prepare := map[string]any{"targets": []map[string]any{{"target_id": targetID, "boot_mac": bootMAC}}}
	if queued := call("POST", batchPath+"/arm", prepare, "install-batch", 202); queued["items"].([]any)[0].(map[string]any)["state"] != "queued" {
		t.Fatal(queued)
	}
	conflicting := map[string]any{"targets": []map[string]any{{"target_id": targetID, "boot_mac": macPrefix + "03"}}}
	if result := call("POST", batchPath+"/arm", conflicting, "install-conflict", 202); result["items"].([]any)[0].(map[string]any)["state"] != "failed" {
		t.Fatal(result)
	}
	if active := call("GET", preflight, nil, "", 200)["items"].([]any); active[0].(map[string]any)["active_install_batch_id"] != batchID {
		t.Fatal(active)
	}
	configured := installation.Boot
	installation.Boot = nil
	if runtime := call("GET", batchPath, nil, "", 200)["boot_service"].(map[string]any); runtime["configured"] != false || runtime["message"] == nil {
		t.Fatal(runtime)
	}
	call("POST", batchPath+"/arm", prepare, "install-unconfigured", 503)
	secondMAC := macPrefix + "02"
	saveMAC := map[string]any{"prepare_boot": false, "targets": []map[string]any{{"target_id": second["target_id"], "boot_mac": secondMAC}}}
	if result := call("POST", batchPath+"/arm", saveMAC, "install-save-mac", 202); result["items"].([]any)[0].(map[string]any)["state"] != "saved" {
		t.Fatal(result)
	}
	if saved := call("GET", batchPath, nil, "", 200)["targets"].([]any)[1].(map[string]any); saved["boot_mac"] != secondMAC || saved["boot_preparation_state"] != nil {
		t.Fatal(saved)
	}
	installation.Boot = configured
	if before := call("GET", reservationPath, nil, "", 200); len(before["items"].([]any)) != 0 {
		t.Fatal(before)
	}
	var prepJob uuid.UUID
	if err = pool.QueryRow(ctx, `SELECT boot_prepare_job_id FROM provision.install_target WHERE target_id=$1`, targetID).Scan(&prepJob); err != nil {
		t.Fatal(err)
	}
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan error, 1)
	go func() { workerDone <- worker.Run(workerCtx) }()
	defer func() {
		stopWorker()
		if err := <-workerDone; !errors.Is(err, context.Canceled) {
			t.Errorf("boot worker: %v", err)
		}
	}()
	deadline := time.Now().Add(15 * time.Second)
	for {
		state, err := worker.Status(ctx, prepJob, tenant, projectID)
		if err != nil {
			t.Fatal(err)
		}
		if state == "succeeded" {
			break
		}
		if state == "failed" || state == "cancelled" || time.Now().After(deadline) {
			t.Fatalf("boot preparation job state %q", state)
		}
		time.Sleep(100 * time.Millisecond)
	}
	items := call("GET", reservationPath, nil, "", 200)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one active reservation, got %v. Batch targets %v", items, call("GET", batchPath, nil, "", 200)["targets"])
	}
	reservation := items[0].(map[string]any)
	armed := reservation["target"].(map[string]any)
	if armed["target_id"] != targetID || armed["boot_mac"] != bootMAC || armed["state"] != "armed" || armed["attempt"] != float64(1) {
		t.Fatal(reservation)
	}
	bootURL := reservation["boot_url"].(string)
	kea := reservation["kea_reservation"].(map[string]any)
	if kea["subnet-id"] != float64(27) || kea["hw-address"] != bootMAC {
		t.Fatal(reservation)
	}
	if replay := call("POST", batchPath+"/arm", prepare, "install-batch", 202); replay["items"].([]any)[0].(map[string]any)["state"] != "armed" {
		t.Fatal(replay)
	}
	requestProject = other
	call("GET", reservationPath, nil, "", 404)
	requestProject, requestDeployment = projectID, deployment
	call("GET", reservationPath, nil, "", 404)
	requestDeployment = uuid.Nil
	secondPath := "/provision/targets/" + second["target_id"].(string)
	secondArm := map[string]any{"boot_mac": secondMAC}
	secondReservation := call("POST", secondPath+"/arm", secondArm, "arm-two", 200)
	if replay := call("POST", secondPath+"/arm", secondArm, "arm-two", 200); replay["boot_url"] != secondReservation["boot_url"] {
		t.Fatal(replay)
	}
	apiRoot := strings.TrimSuffix(bootURL, "/boot.ipxe")
	r := httptest.NewRequest("GET", apiRoot+"/image", nil)
	r.Header.Set("Range", "bytes=0-6")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "fixture" {
		t.Fatal(w.Code, w.Body.String())
	}
	r = httptest.NewRequest("GET", apiRoot+"/boot.ipxe", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "chain --autofree "+apiRoot+"/entry.ipxe") {
		t.Fatal(w.Code, w.Body.String())
	}

	reportPath := strings.TrimPrefix(apiRoot, "http://keel.test/api/v1") + "/report"
	start := map[string]any{"event_id": uuid.New(), "stage": "installing", "boot_mac": bootMAC, "serial_number": "FIXTURE-SERVER", "target_disk": "/dev/wrong"}
	call("POST", reportPath, start, "", 422)
	start["target_disk"] = "/dev/vda"
	call("POST", reportPath, start, "", 200)
	call("POST", reportPath, start, "", 200)
	call("POST", targetPath+"/cancel", nil, "", 409)
	exec(`UPDATE provision.install_target SET expires_at=now()-interval '1 minute' WHERE target_id=$1`, targetID)
	call("GET", strings.TrimSuffix(reportPath, "/report")+"/boot.ipxe", nil, "", 404)
	call("POST", reportPath, map[string]any{"event_id": uuid.New(), "stage": "installing", "boot_mac": bootMAC, "serial_number": "FIXTURE-SERVER", "target_disk": "/dev/vda"}, "", 409)

	call("POST", reportPath, map[string]any{"event_id": uuid.New(), "stage": "installed", "boot_mac": bootMAC,
		"serial_number": "FIXTURE-SERVER", "management_ip": "192.0.2.20", "os_version": "fixture OS", "kernel_version": "6.1"}, "", 200)
	events := call("GET", targetPath+"/events", nil, "", 200)["items"].([]any)
	if len(events) != 2 || events[0].(map[string]any)["report"].(map[string]any)["stage"] != "installed" ||
		events[1].(map[string]any)["report"].(map[string]any)["stage"] != "installing" {
		t.Fatal(events)
	}
	if replay := call("POST", batchPath+"/arm", prepare, "install-batch", 202); replay["items"].([]any)[0].(map[string]any)["state"] != "failed" {
		t.Fatal(replay)
	}
	remaining := call("GET", reservationPath, nil, "", 200)["items"].([]any)
	if len(remaining) != 1 || remaining[0].(map[string]any)["boot_url"] != secondReservation["boot_url"] {
		t.Fatal(remaining)
	}

	deliveryInput := map[string]any{"batch_id": batchID, "target_ids": []string{targetID}}
	call("POST", "/provision/deliveries", deliveryInput, "deliver", 409)
	flow.incompleteInventory = true
	incompleteJob := call("POST", targetPath+"/baseline", map[string]any{"credential_ref": "fixture-credential", "username": "keel"}, "baseline-incomplete", 202)
	incompletePath := "/provision/baselines/" + incompleteJob["baseline_id"].(string)
	if out := call("POST", incompletePath+"/reconcile", nil, "", 200); out["state"] != "mismatch" ||
		out["gpu_inventory_state"] != "not_collected" || out["observed_gpu_count"] != nil ||
		out["inventory_coverage"].(map[string]any)["counts"].(map[string]any)["gpu"] != float64(fixtureGPUCount-1) {
		t.Fatal(out)
	}
	flow.incompleteInventory = false
	flow.id = uuid.New()
	job := call("POST", targetPath+"/baseline", map[string]any{"credential_ref": "fixture-credential", "username": "keel"}, "baseline", 202)
	jobPath := "/provision/baselines/" + job["baseline_id"].(string)
	if out := call("POST", jobPath+"/reconcile", nil, "", 200); out["state"] != "passed" ||
		out["gpu_inventory_state"] != "observed" || out["expected_gpu_count"] != float64(fixtureGPUCount) ||
		out["observed_gpu_count"] != float64(fixtureGPUCount) {
		t.Fatal(out)
	}
	factResult := call("POST", jobPath+"/record-facts", nil, "", 200)
	if factResult["state"] != "recorded" {
		t.Fatal(factResult)
	}
	call("POST", "/provision/deliveries", deliveryInput, "deliver", 409)
	var identityObservation string
	for _, item := range factResult["observations"].([]any) {
		o := item.(map[string]any)
		if o["item_id"] == "identity/serial" && o["status"] == "candidate" {
			identityObservation = o["observation_id"].(string)
		}
	}
	if identityObservation == "" {
		t.Fatal(factResult)
	}
	call("POST", "/cmdb/identity/conflicts/"+identityObservation+"/decision", map[string]any{"decision": "same_ci", "target_ci_id": assetID,
		"reason": "Reviewed independent installer and SSH device identities", "evidence_refs": []string{"keel://flows/jobs/" + flow.id.String() + "?asset_id=" + assetID}}, "", 200)
	delivery := call("POST", "/provision/deliveries", deliveryInput, "deliver", 201)
	actual := delivery["cmdb_revision_id"].(string)
	deliveryID := delivery["delivery_id"].(string)
	if members := delivery["asset_ids"].([]any); actual == revision || len(members) != 1 || members[0] != assetID {
		t.Fatal(delivery)
	}
	revisionRead := func(id, section string) []any {
		t.Helper()
		out := call("GET", "/cmdb/revisions/"+id+"/engineering?section="+section, nil, "", 200)
		if out["cmdb_revision"].(map[string]any)["revision_id"] != id {
			t.Fatal("revision drift", out)
		}
		return out["items"].([]any)
	}
	if planned := revisionRead(revision, "components"); len(planned) != 0 {
		t.Fatal("actual hardware leaked into the planning revision", planned)
	}
	if planned := revisionRead(revision, "network_interface_states"); len(planned) != 0 {
		t.Fatal("the planning revision gained runtime interfaces", planned)
	}
	interfaces := revisionRead(actual, "network_interface_states")
	if len(interfaces) != 2 {
		t.Fatal("actual revision does not contain the recorded host interfaces", interfaces)
	}
	byName := map[string]map[string]any{}
	for _, item := range interfaces {
		row := item.(map[string]any)
		byName[row["interface_name"].(string)] = row
		source := row["provenance"].([]any)[0].(map[string]any)
		if row["asset_id"] != assetID || row["port_id"] != nil || source["source_system"] != "provision" || source["source_revision_id"] != job["baseline_id"] {
			t.Fatal("runtime interface changed owner, fabricated a physical port or lost its baseline evidence", row)
		}
	}
	if ether, ib := byName["enp4s0"], byName["ib0"]; ether["oper_speed_bps"] != float64(100_000_000_000) ||
		ether["mac_address"] != "02:02:03:04:05:06" || ether["oper_state"] != "up" || ib["oper_state"] != "down" || ib["oper_speed_bps"] != nil {
		t.Fatal("host MAC and observed state/line rate lost in pinned snapshot", byName)
	}
	physical := revisionRead(actual, "components")
	if len(physical) != fixtureGPUCount+1 {
		t.Fatal("actual revision component coverage", physical)
	}
	var memoryID any
	for _, item := range physical {
		component := item.(map[string]any)
		if component["component_type"] == "memory" && component["model_revision_id"] == dimmRevision.String() {
			memoryID = component["component_id"]
		}
	}
	realizations := revisionRead(actual, "realizations")
	if memoryID == nil || len(realizations) != 1 || realizations[0].(map[string]any)["component_id"] != memoryID {
		t.Fatal("actual revision must contain the expected DIMM link", realizations)
	}
	fleetScope := "/fleet/inventory?scope=project&project_id=" + projectID.String() + "&asset_id=" + assetID
	fleet := call("GET", fleetScope+"&view=servers", nil, "", 200)["items"].([]any)
	if len(fleet) != 1 {
		t.Fatal("Fleet must preserve the original stable asset ID", fleet)
	}
	server := fleet[0].(map[string]any)
	if server["asset_id"] != assetID || server["fleet_kind"] != "gpu_server" ||
		server["expected_gpu_count"] != float64(fixtureGPUCount) || server["gpu_count"] != float64(fixtureGPUCount) ||
		server["memory_count"] != float64(1) || server["software"].(map[string]any)["os"] != "fixture OS" ||
		server["provision"].(map[string]any)["delivery_revision_id"] != actual {
		t.Fatal("Fleet lost realized facts or the exact delivery revision", server)
	}
	if gpus := call("GET", fleetScope+"&view=gpus", nil, "", 200)["gpus"].([]any); len(gpus) != fixtureGPUCount {
		t.Fatal("Fleet must expose every individual GPU from Provision", gpus)
	}
	if replay := call("POST", "/provision/deliveries", deliveryInput, "deliver", 201); replay["delivery_id"] != deliveryID {
		t.Fatal(replay)
	}
	actualQuery := "/topology/context?include_networks=false&scope_type=project&project_id=" + projectID.String() + "&stage=installed&fact_state=observed&provision_delivery_id=" + deliveryID + "&cmdb_revision_id="
	if actualContext := call("GET", actualQuery+actual, nil, "", 200); actualContext["installed"] != "partial" || actualContext["stage"] != "installed" {
		t.Fatal(actualContext)
	}
	// The Installed reader must retain the exact delivery and target, independently of planned rack context.
	scoped := "/engineering?provision_delivery_id=" + deliveryID + "&asset_id=" + assetID + "&section="
	installedFacts := func(section string) []any {
		t.Helper()
		out := call("GET", "/cmdb/revisions/"+actual+scoped+section, nil, "", 200)
		if out["cmdb_revision"].(map[string]any)["revision_id"] != actual {
			t.Fatal("Installed engineer details returned a different revision", out)
		}
		return out["items"].([]any)
	}
	if got := installedFacts("components"); len(got) != fixtureGPUCount+1 {
		t.Fatal("Installed component coverage", got)
	}
	if got := installedFacts("network_interface_states"); len(got) != 2 {
		t.Fatal("Installed interface state coverage", got)
	}
	hasDIMMSpecification := false
	for _, record := range installedFacts("observed_facts") {
		fact := record.(map[string]any)
		value := fact["value"].(map[string]any)
		if value["component_type"] == "memory" && value["model"] == "fixture DIMM" &&
			value["reported_slot"] == "DIMM A1" && value["capacity_bytes"] == float64(128<<30) &&
			value["manufacturer"] == makerName && value["slot_id"] == nil && fact["ci_id"] == memoryID {
			hasDIMMSpecification = true
		}
	}
	if !hasDIMMSpecification {
		t.Fatal("Provision DIMM capacity/model/reported slot missing from the fixed installed hardware facts")
	}
	software := map[string]any{}
	for _, record := range installedFacts("observed_software_facts") {
		fact := record.(map[string]any)
		software[fact["software_family"].(string)] = fact["version"]
	}
	if len(software) != 2 || software["os"] != "fixture OS" || software["kernel"] != "6.1" {
		t.Fatal("Installed software must resolve the exact delivery evidence", software)
	}
	aliases := installedFacts("external_refs")
	var verifiedSerial, gpuRefs int
	for _, raw := range aliases {
		ref := raw.(map[string]any)
		if ref["identifier_type"] == "serial_number" && ref["ci_id"] == assetID {
			verifiedSerial++
		}
		if ref["identifier_type"] == "gpu_uuid" {
			gpuRefs++
		}
	}
	if verifiedSerial != 1 || gpuRefs != fixtureGPUCount {
		t.Fatal("Installed identity coverage", aliases)
	}
	if len(installedFacts("placements")) != 0 || len(installedFacts("mig_resources")) != 0 {
		t.Fatal("Missing observed placement and MIG must stay empty in the installed facts")
	}
	call("GET", "/cmdb/revisions/"+revision+scoped+"components", nil, "", 409)
	call("GET", "/cmdb/revisions/"+actual+"/engineering?provision_delivery_id="+deliveryID+"&asset_id="+uuid.NewString()+"&section=components", nil, "", 404)
	topologyRack := strings.Replace(actualQuery+actual, "/topology/context", "/topology/racks/"+rack+"/detail", 1)
	rackDevices := call("GET", topologyRack, nil, "", 200)["devices"].([]any)
	if len(rackDevices) != 1 || rackDevices[0].(map[string]any)["placement"].(map[string]any)["fact_state"] != "planned" {
		t.Fatal("rack context must retain the original location fact state and delivery scope", rackDevices)
	}
	mapping := call("GET", topologyRack+"&view=components&asset_id="+assetID, nil, "", 200)["mapping"].(map[string]any)
	if mapping["asset_id"] != assetID || len(mapping["components"].([]any)) != fixtureGPUCount+1 {
		t.Fatal("Topology Installed must render the actual components", mapping)
	}
	t.Logf("verified one delivered node with %d GPUs, one realized DIMM, and OS readback in Fleet and exact Installed topology revision", fixtureGPUCount)
	call("GET", actualQuery+revision, nil, "", 409)
	requestProject = other
	call("GET", "/provision/batches/"+batchID, nil, "", 404)
	requestProject = projectID

	t.Run("production_boot_binds_exact_release_ports_and_mac", func(t *testing.T) {
		host := ids[2]
		peer := call("POST", "/cmdb/assets", map[string]any{"display_name": "PXE fixture switch", "asset_type": "switch", "fact_state": "planned",
			"provenance": provenance}, "", 201)["data"].(map[string]any)["asset_id"].(string)
		call("POST", "/cmdb/ci/"+peer+"/project-assignments", map[string]any{"project_id": projectID, "valid_from": now}, "", 201)
		newPort := func(owner, name string) string {
			match = fmt.Sprint(call("GET", "/cmdb/assets/"+owner, nil, "", 200)["data"].(map[string]any)["revision"])
			port := map[string]any{"name": name, "port_kind": "ethernet", "fact_state": "planned", "supported_speed_bps": []int64{25_000_000_000}, "valid_from": time.Now().UTC(), "evidence_ref": "fixture:production-boot-plan"}
			id := call("POST", "/cmdb/assets/"+owner+"/ports", port, "", 201)["data"].(map[string]any)["ci_id"].(string)
			match = fmt.Sprint(call("GET", "/cmdb/assets/"+owner, nil, "", 200)["data"].(map[string]any)["revision"])
			port["fact_state"] = "observed"
			port["evidence_ref"] = "fixture:production-boot-readback"
			call("PUT", "/cmdb/assets/"+owner+"/ports/"+id, port, "", 200)
			return id
		}
		hostPort, peerPort := newPort(host, "eno7"), newPort(peer, "swp7")
		mac := macPrefix + "07"
		match = fmt.Sprint(call("GET", "/cmdb/assets/"+host, nil, "", 200)["data"].(map[string]any)["revision"])
		call("POST", "/cmdb/assets/"+host+"/interfaces", map[string]any{"name": "eno7", "interface_kind": "ethernet", "network_purpose": "management",
			"port_id": hostPort, "mac_address": mac, "fact_state": "observed", "valid_from": time.Now().UTC(), "evidence_ref": "fixture:production-readback"}, "", 201)
		// The import path materializes compute and in-band roles on the planned period.
		link := uuid.New()
		exec("INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'connection','Planned in-band link')", link, tenant)
		exec(`INSERT INTO cmdb.physical_connection(tenant_id,ci_id,endpoint_a_id,endpoint_b_id,physical_port_a_id,physical_port_b_id,connection_kind,technology) VALUES($1,$2,$3,$4,$3,$4,'physical','ethernet')`, tenant, link, hostPort, peerPort)
		exec(`INSERT INTO cmdb.connection_period(period_id,tenant_id,connection_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision,valid_from,recorded_from,provenance,planning_network_group,planning_network_purpose)
 VALUES(gen_random_uuid(),$1,$2,$3,$4,'planned',1,now(),now(),$5,'management','inband')`, tenant, link, host, peer, marsh(provenance))
		computeLinks := map[string]string{}
		for _, plane := range []string{"A", "B"} {
			local, remote := newPort(host, "compute"+plane), newPort(peer, "swp"+plane)
			id := uuid.New()
			computeLinks[id.String()] = plane
			exec("INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'connection','Planned compute link')", id, tenant)
			exec("INSERT INTO cmdb.physical_connection(tenant_id,ci_id,endpoint_a_id,endpoint_b_id,physical_port_a_id,physical_port_b_id,connection_kind,technology) VALUES($1,$2,$3,$4,$3,$4,'physical','ethernet')", tenant, id, local, remote)
			exec(`INSERT INTO cmdb.connection_period(period_id,tenant_id,connection_id,owner_asset_a_id,owner_asset_b_id,fact_state,revision,valid_from,recorded_from,provenance,planning_network_group,planning_network_purpose,planning_plane,planning_rail,planning_roce_version)
				VALUES(gen_random_uuid(),$1,$2,$3,$4,'planned',1,now(),now(),$5,'training','gpu_compute',$6,'1',2)`, tenant, id, host, peer, marsh(provenance), plane)
		}

		match = "1"

		captureBoot := func(source string) string {
			v := call("POST", "/cmdb/revisions", map[string]any{"project_id": projectID, "asset_ids": []string{host, peer},
				"valid_at": time.Now().UTC(), "source_revision_ids": []string{source}}, "", 201)
			return v["data"].(map[string]any)["cmdb_revision"].(map[string]any)["revision_id"].(string)
		}
		plan := captureBoot("fixture-production-plan")
		networkBase := "/kickoff/scenarios/fabric"
		network := call("GET", networkBase+scope, nil, "", 200)
		check := call("POST", networkBase+"/validate"+scope, map[string]any{"expected_revision": network["revision"], "cmdb_revision_id": plan}, "", 200)
		netRelease := call("POST", networkBase+"/releases"+scope, map[string]any{"expected_revision": network["revision"], "readiness_id": check["readiness_id"],
			"scenario_revision_id": check["scenario_revision_id"], "cmdb_revision_id": plan, "reason": "fixture production network", "acknowledged_warning_ids": []any{}}, "", 201)["release_id"].(string)
		production := profile
		production.Revision, production.BootNetwork, production.ProductionBoot = uuid.New(), "management", true
		svc.ProvisionCatalog.Profiles = append(svc.ProvisionCatalog.Profiles, production)
		current := call("GET", base+scope, nil, "", 200)
		draft := call("PATCH", base+scope, map[string]any{"expected_revision": current["revision"], "remove_asset_ids": ids[:2], "preparation": map[string]any{
			"scenario_key": "provisioning", "device_ids": []string{host}, "project_profile_revision_id": production.Revision,
			"group_bindings": []any{}, "device_overrides": []any{}, "network_dependency_release_ids": []string{netRelease}}}, "", 200)
		var delivered uuid.UUID
		svc.ProvisionBootDeliveries = func(_ context.Context, _ iam.Principal, gotProject uuid.UUID, _ *uuid.UUID, release uuid.UUID, switches []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
			if gotProject != projectID || release.String() != netRelease || len(switches) != 1 || switches[0].String() != peer {
				t.Fatalf("incorrect production boot dependency %v %v %v", gotProject, release, switches)
			}
			if delivered == uuid.Nil {
				return nil, nil
			}
			return map[uuid.UUID]uuid.UUID{switches[0]: delivered}, nil
		}
		validateBoot := func() map[string]any {
			return call("POST", base+"/validate"+scope, map[string]any{"expected_revision": draft["revision"], "cmdb_revision_id": plan}, "", 200)
		}
		before := validateBoot()
		if before["state"] != "blocked" {
			t.Fatal(before)
		}
		results := call("GET", base+"/readiness/results"+scope+"&readiness_id="+before["readiness_id"].(string), nil, "", 200)
		if got := results["items"].([]any)[0].(map[string]any)["rule_id"]; got != "PROVISION_BOOT_PORT_NOT_DELIVERED" {
			t.Fatal(results)
		}
		observed := time.Now().UTC()
		state := c.CmdbNetworkPortConfigAdminState("up")
		peerID := uuid.MustParse(peer)
		peerPortID := uuid.MustParse(peerPort)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id)
			SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='NE'`, uuid.New(), user, tenant, projectID)
		if _, err := facts.ApplyNetworkDiscovery(ctx, actor, "fixture-production-port", cmdb.NetworkDiscovery{AssetID: peerID, ExecutionID: uuid.New(),
			ObservedAt: observed, CollectorVersion: "cumulus-nvue-5.16.v1", Configuration: &c.CmdbNetworkConfiguration{
				Ports: &[]c.CmdbNetworkPortConfig{{PortId: peerPortID, AdminState: &state}},
			}}); err != nil {
			t.Fatal(err)
		}
		delivered = uuid.MustParse(captureBoot("fixture-production-delivery"))
		check = validateBoot()
		if check["state"] != "ready" {
			t.Fatal(check)
		}
		published := call("POST", base+"/releases"+scope, map[string]any{"expected_revision": draft["revision"], "scenario_revision_id": draft["scenario_revision_id"],
			"readiness_id": check["readiness_id"], "cmdb_revision_id": plan, "reason": "fixture production boot", "acknowledged_warning_ids": []any{}}, "", 201)
		publishedID := published["release_id"].(string)
		_, installs, err := svc.ReadProvisionInstallation(ctx, actor, ports.ReleaseBinding{Scope: k.KickoffScope{ProjectId: projectID},
			ReleaseID: uuid.MustParse(publishedID), Consumer: "provision", CMDBRevisionID: uuid.MustParse(plan)})
		if err != nil || len(installs) != 1 || installs[0].BootMAC != mac || len(installs[0].BootPaths) != 1 {
			t.Fatal(installs, err)
		}
		path := installs[0].BootPaths[0]
		if path.NetworkReleaseID.String() != netRelease || path.DeliveryRevision != delivered || path.TargetPortID.String() != hostPort ||
			path.SwitchID != peerID || path.SwitchPortID != peerPortID {
			t.Fatal(path)
		}
		batch := call("POST", "/provision/batches", map[string]any{"release_id": publishedID, "cmdb_revision_id": plan, "asset_ids": []string{host}, "prepare_boot": false}, "", 201)
		batchURL := "/provision/batches/" + batch["batch_id"].(string)
		target := call("GET", batchURL, nil, "", 200)["targets"].([]any)[0].(map[string]any)
		if target["boot_mac"] != mac || target["boot_network"] != "management" {
			t.Fatal(target)
		}
		targetID := target["target_id"].(string)
		wrongMAC := macPrefix + "17"
		call("POST", "/provision/targets/"+targetID+"/arm", map[string]any{"boot_mac": wrongMAC}, "", 422)
		queued := call("POST", batchURL+"/arm", map[string]any{"prepare_boot": false,
			"targets": []any{map[string]any{"target_id": targetID, "boot_mac": wrongMAC}}}, "", 202)
		if queued["items"].([]any)[0].(map[string]any)["state"] != "failed" {
			t.Fatal(queued)
		}

		// Confirm addressing on the installed server without replacing the original PXE manifest.
		exec(`UPDATE provision.install_target SET state='installed',installed_serial='HOST-IPAM', report_address='192.0.2.20', installed_at=now(), display_name='qa-room-a01-u10-srv-gpu-00005' WHERE target_id=$1`, targetID)
		domain, prefix := uuid.New(), uuid.New()
		exec("INSERT INTO cmdb.ip_address_domain(address_domain_id,tenant_id,project_id,name,scope_type,created_by) VALUES($1,$2,$3,'Management','project',$4)", domain, tenant, projectID, user)
		exec("INSERT INTO cmdb.ip_prefix(prefix_id,tenant_id,address_domain_id,prefix,gateway_ip,valid_from,created_by) VALUES($1,$2,$3,'198.51.100.0/29','198.51.100.1',now(),$4)", prefix, tenant, domain, user)
		exec("INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT gen_random_uuid(),$1,role_id FROM iam.role WHERE protected AND name='Platform Admin' AND scope='platform'", user)
		workbench := batchURL + "/workbench"
		entry := call("GET", workbench, nil, "", 200)["targets"].([]any)[0].(map[string]any)
		group := map[string]any{"kind": entry["kind"], "name": "Linux management", "target_ids": []string{targetID}, "addresses": []any{}, "packages": []any{}, "services": []any{},
			"address_rules": []any{map[string]any{"address_domain_id": domain, "prefix_id": prefix, "purpose": "management", "network_group": "management"}},
			"post":          map[string]any{"timezone": "Etc/UTC"}}
		computeDomain, computePool := uuid.New(), uuid.New()
		exec("INSERT INTO cmdb.ip_address_domain(address_domain_id,tenant_id,project_id,name,scope_type,created_by) VALUES($1,$2,$3,'RoCE test','project',$4)", computeDomain, tenant, projectID, user)
		exec("INSERT INTO cmdb.ip_prefix(prefix_id,tenant_id,address_domain_id,prefix,valid_from,created_by) VALUES($1,$2,$3,'10.67.0.0/24',now(),$4)", computePool, tenant, computeDomain, user)
		group["address_rules"] = append(group["address_rules"].([]any), map[string]any{"address_domain_id": computeDomain, "prefix_id": computePool, "purpose": "compute", "network_group": "training", "address_family": "ipv4", "subnet_by": "plane"})
		doc := map[string]any{"action": "confirm", "groups": []any{group}}
		addressPreview := func(purpose, network string) map[string]any {
			return call("POST", workbench+"/addresses", map[string]any{"groups": []any{group}, "address_scope": map[string]any{"group_name": group["name"], "purpose": purpose, "network_group": network, "address_family": "ipv4"}}, "", 200)
		}
		management := addressPreview("management", "management")
		allocations := management["allocations"].([]any)
		if len(allocations) != 1 || allocations[0].(map[string]any)["cidr"] != "198.51.100.5/29" ||
			allocations[0].(map[string]any)["gateway"] != "198.51.100.1" || allocations[0].(map[string]any)["route_table"] != nil {
			t.Fatal("wrong management preview", allocations)
		}
		training := addressPreview("compute", "training")
		compute := training["allocations"].([]any)
		if len(compute) != 2 {
			t.Fatal("compute scope did not return both planes", training)
		}
		assigned := map[string]string{}
		tables := map[string]int{"A": 1101, "B": 1201}
		expectedCIDRs := map[string]string{"A": "10.67.0.5/29", "B": "10.67.0.13/29"}
		subnets := map[string]bool{}
		for _, row := range compute {
			v := row.(map[string]any)
			id := v["connection_id"].(string)
			cidr, ok := v["cidr"].(string)
			plane := computeLinks[id]
			if !ok || cidr != expectedCIDRs[plane] || v["status"] != "proposed" ||
				v["route_table"] != float64(tables[plane]) || v["rule_priority"] != float64(tables[plane]) ||
				v["source_cidr"] != strings.Split(cidr, "/")[0]+"/32" {
				t.Fatal("invalid RoCE address or route", v)
			}
			assigned[id] = cidr
			subnets[v["subnet_cidr"].(string)] = true
		}
		var beforeAssign, beforePrefix int
		if err = pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM cmdb.ip_assignment WHERE address_domain_id=$1), (SELECT count(*) FROM cmdb.ip_prefix WHERE address_domain_id=$1)", computeDomain).Scan(&beforeAssign, &beforePrefix); err != nil || beforeAssign != 0 || beforePrefix != 1 || len(subnets) != 2 {
			t.Fatal("preview wrote to IPAM or mixed planes", beforeAssign, beforePrefix, subnets, err)
		}
		group["address_reviews"] = []any{management["review"], training["review"]}

		planDoc := call("POST", workbench, doc, "", 201)
		if len(planDoc["ip_plan_revision_ids"].([]any)) != 2 {
			t.Fatal("missing IP revision", planDoc)
		}
		replay := call("POST", workbench, doc, "", 201)
		if replay["plan_id"] != planDoc["plan_id"] || string(marsh(replay["ip_plan_revision_ids"])) != string(marsh(planDoc["ip_plan_revision_ids"])) {
			t.Fatal("replayed confirmation changed IP revisions", replay)
		}

		adopted := call("GET", workbench, nil, "", 200)["targets"].([]any)[0].(map[string]any)
		if adopted["release_id"] == publishedID || !strings.Contains(string(marsh(adopted["networks"])), "198.51.100.5/29") {
			t.Fatal("installation target did not adopt the IP plan", adopted)
		}
		var count int
		if err = pool.QueryRow(ctx, "SELECT count(*) FROM kickoff.consumer_receipt WHERE release_id=$1 AND consumer_module='provision'", adopted["release_id"]).Scan(&count); err != nil || count != 1 {
			t.Fatal("missing revision receipt", count, err)
		}
		planURL := "/provision/implementation-plans/" + planDoc["plan_id"].(string)
		preview := call("GET", planURL+"/preview?include_script=false", nil, "", 200)
		var nodes []h.ProvisionImplementationNode
		if e := json.Unmarshal(marsh(preview["nodes"]), &nodes); e != nil || len(nodes) != 1 || nodes[0].TargetId.String() != targetID {
			t.Fatal("confirmed node", e)
		}
		routes := map[string]string{}
		rdma := map[string]string{}
		managementInCommand := false
		for _, step := range nodes[0].Steps {
			switch step.Kind {
			case "host_network_batch":
				var settings []h.ProvisionAlignmentSetting
				if e := json.Unmarshal([]byte(step.Arguments[0]), &settings); e != nil {
					t.Fatal(e)
				}
				for _, setting := range settings {
					var intent struct {
						Policy  k.KickoffHostNetwork `json:"policy"`
						Compute bool                 `json:"roce_compute"`
					}
					if e := json.Unmarshal([]byte(setting.Value), &intent); e != nil {
						t.Fatal(e)
					}
					if intent.Policy.Addresses != nil {
						for _, addr := range *intent.Policy.Addresses {
							if addr.Cidr == "198.51.100.5/29" && addr.Gateway != nil && *addr.Gateway == "198.51.100.1" && addr.RouteTable == nil {
								managementInCommand = true
							}
							if addr.RouteTable != nil && addr.SourceCidr != nil {
								plane := computeLinks[setting.Name]
								if !intent.Compute || addr.RulePriority == nil || *addr.RouteTable != tables[plane] || *addr.RulePriority != tables[plane] ||
									*addr.SourceCidr != strings.Split(addr.Cidr, "/")[0]+"/32" {
									t.Fatal("confirmed routing differs from the preview", setting.Name, addr)
								}
								routes[setting.Name] = addr.Cidr
							}
						}
					}
				}
			case "rdma_binding":
				var binding struct {
					Link  h.ProvisionHostLink `json:"link"`
					CIDRs []string            `json:"cidrs"`
				}
				if e := json.Unmarshal([]byte(step.Arguments[0]), &binding); e != nil || len(binding.CIDRs) != 1 {
					t.Fatal("host RDMA command", e, binding)
				}
				rdma[binding.Link.ConnectionId.String()] = binding.CIDRs[0]
			}
		}
		if !managementInCommand {
			t.Fatal("reviewed management CIDR and gateway are missing from the network command")
		}
		for id, cidr := range assigned {
			if routes[id] != cidr || rdma[id] != cidr {
				t.Fatal("reviewed CIDR differs from network or RDMA command", id, cidr, routes, rdma)
			}
			var exact int
			if err = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.ip_plan_revision_item WHERE asset_id=$1 AND attachment_id=$2 AND (assignment->>'ip_address') || '/' || (assignment->>'prefix_length')=$3
 AND route_table=$4 AND rule_priority=$4 AND source_cidr=$5::cidr`, host, id, cidr, tables[computeLinks[id]], strings.Split(cidr, "/")[0]+"/32").Scan(&exact); err != nil || exact != 1 {
				t.Fatal("reviewed connection does not own the confirmed IP", id, cidr, exact, err)
			}
		}

		run := call("POST", planURL+"/run", map[string]any{"credential_ref": "fixture-ssh", "username": "runner", "target_ids": []string{targetID}, "script_sha256": preview["script_sha256"]}, "ipam-execution", 202)
		if run["run_id"] == nil {
			t.Fatal("no scheduled run", run)
		}
		// One missing prefix leaves this host's Network stage open, while the independent IPv6 domain commits.
		delete(group, "address_reviews")
		nextDomain, nextPrefix, invalidDomain := uuid.New(), uuid.New(), uuid.New()
		for _, d := range []uuid.UUID{nextDomain, invalidDomain} {
			exec("INSERT INTO cmdb.ip_address_domain(address_domain_id,tenant_id,project_id,name,scope_type,created_by) VALUES($1,$2,$3,$5,'project',$4)", d, tenant, projectID, user, d.String())
		}
		exec("INSERT INTO cmdb.ip_prefix(prefix_id,tenant_id,address_domain_id,prefix,valid_from,created_by) VALUES($1,$2,$3,'2001:db8:123::/64',now(),$4)", nextPrefix, tenant, nextDomain, user)
		group["address_rules"] = []any{
			map[string]any{"address_domain_id": nextDomain, "prefix_id": nextPrefix, "purpose": "management", "network_group": "management"},
			map[string]any{"address_domain_id": invalidDomain, "prefix_id": uuid.New(), "purpose": "management", "network_group": "management"},
		}
		doc["base_plan_id"] = planDoc["plan_id"]
		partial := call("POST", workbench, doc, "", 201)
		partialPreview := call("GET", "/provision/implementation-plans/"+partial["plan_id"].(string)+"/preview?include_script=false", nil, "", 200)
		node := partialPreview["nodes"].([]any)[0].(map[string]any)
		if !strings.Contains(string(marsh(node["stage_issues"])), "前缀") {
			t.Fatal("network conflict missing", node["stage_issues"])
		}
		adopted = call("GET", workbench, nil, "", 200)["targets"].([]any)[0].(map[string]any)
		if !strings.Contains(string(marsh(adopted["networks"])), "2001:db8:123::1/64") {
			t.Fatal("independent IPv6 address did not publish", adopted["networks"])
		}
		if err = pool.QueryRow(ctx, "SELECT count(*) FROM cmdb.ip_assignment WHERE address_domain_id=$1", invalidDomain).Scan(&count); err != nil || count != 0 {
			t.Fatal("partial commit in invalid domain", count, err)
		}
	})
}

type fixtureProvisionFlow struct {
	t                   *testing.T
	id                  uuid.UUID
	asset               string
	manufacturer        string
	incompleteInventory bool
}

func (fxt *fixtureProvisionFlow) SubmitScriptBatch(_ context.Context, _ iam.Principal, caller string, _ string, in f.ScriptBatchSubmit) (f.ScriptBatchSummary, error) {
	if caller != "provision" || len(in.Targets) != 1 || in.Targets[0].AssetId.String() != fxt.asset || in.Targets[0].Host != "192.0.2.20" || in.Script.Language != "python" {
		fxt.t.Fatalf("unexpected Flows submission %+v", in)
	}
	return f.ScriptBatchSummary{BatchId: fxt.id, DispatchState: "dispatched"}, nil
}
func (fxt *fixtureProvisionFlow) ReadScriptBatch(_ context.Context, _ iam.Principal, id uuid.UUID, _ string, _ int) (f.ScriptBatchDetail, error) {
	if id != fxt.id {
		fxt.t.Fatal(id)
	}
	gpus := make([]provision.DiscoveryGPU, fixtureGPUCount)
	for i := range gpus {
		gpus[i] = provision.DiscoveryGPU{
			UUID:   "GPU-" + uuid.NewSHA1(fxt.id, []byte(fmt.Sprintf("gpu-%d", i))).String(),
			PCIBDF: fmt.Sprintf("0000:%02x:00.0", 0x20+i),
			Name:   "Fixture GPU",
		}
	}
	gpuState := "observed"
	if fxt.incompleteInventory {
		gpus[len(gpus)-1].UUID = strings.ToUpper(gpus[0].UUID)
		gpuState = "not_collected"
	}
	now := time.Now().UTC()
	operSpeed := 100_000_000_000
	capacity := int64(128 << 30)
	return f.ScriptBatchDetail{Progress: &f.WorkbenchBatchPage{Items: []f.WorkbenchBatchTarget{{
		Completed: true, TargetId: fxt.asset, Status: "success", EndedAt: &now,
		ScriptOutput: &f.ScriptBatchOutput{SchemaVersion: "provision.baseline.v1", Data: map[string]any{
			"boot_id": uuid.NewSHA1(fxt.id, []byte("boot")).String(), "serial_number": "FIXTURE-SERVER", "manufacturer": fxt.manufacturer,
			"software": map[string]string{"os": "fixture OS", "kernel": "6.1"}, "gpu": gpus, "gpu_inventory_state": gpuState,
			"hardware": []provision.DiscoveryHardware{{ComponentType: "memory", Source: "smbios.memory_device",
				Vendor: fxt.manufacturer, Model: "fixture DIMM", Serial: "FIXTURE-DIMM", Slot: "DIMM A1", CapacityBytes: &capacity}},
			"interfaces": []provision.DiscoveryInterface{
				{Name: "enp4s0", Kind: "ethernet", MAC: "02:02:03:04:05:06", OperState: "up", OperSpeedBPS: &operSpeed},
				{Name: "ib0", Kind: "infiniband", OperState: "down"},
			},
		}},
	}}}}, nil
}
