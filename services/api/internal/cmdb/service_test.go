package cmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
)

func TestCMDBPendingAssignmentAndIdentityConstraints(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires isolated test database")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	tenant, other, owner, peer, foreign, pr, pr2 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'CMDB tenant',$3),($2,'Other tenant',$4)`, tenant, other, tenant.String(), other.String())
	tokens := map[uuid.UUID]string{}
	for _, user := range []uuid.UUID{owner, peer, foreign} {
		exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'CMDB tester','')`, user, user.String())
		ten := tenant
		if user == foreign {
			ten = other
		}
		exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, ten, user)
		tokens[user] = iam.Random()
		exec(`INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES($1,$2,$3,'test',$4,now()+interval '1 hour')`, uuid.New(), user, iam.Digest(tokens[user]), ten)
	}
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$3,'cmdb-test','CMDB project',$4),($2,$3,'cmdb-other','Other project',$4)`, pr, pr2, tenant, owner)
	for _, user := range []uuid.UUID{owner, peer} {
		exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$4)`, uuid.New(), pr, user, owner)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, pr)
		exec(`UPDATE iam.session SET project_id=$2 WHERE user_id=$1`, user, pr)
	}
	identity := &iam.Service{Pool: pool}
	projects := &project.Service{IAM: identity}
	svc := &Service{IAM: identity, Projects: projects}
	identity.RegisterExtra = svc.Register
	mux := http.NewServeMux()
	identity.Register(mux)
	lastETag := ""
	call := func(user uuid.UUID, method, path string, body any, key string, revision any, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: tokens[user]})
		r.Header.Set("X-CSRF-Token", "test")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("If-Match", fmt.Sprint(revision))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		lastETag = w.Header().Get("ETag")
		if w.Code != status {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		var out map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}

	t.Run("IPAMAddressSpace", func(t *testing.T) {
		call(owner, "GET", "/ipam/address-domains", nil, "", 0, 403)
		exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='NE'`, uuid.New(), owner, tenant, pr)
		input := map[string]any{"name": "Engineering VRF", "scope_type": "project", "project_id": pr, "vrf_name": "engineering", "description": "Address space fixture"}
		domain := call(owner, "POST", "/ipam/address-domains", input, "domain1", 0, 201)["data"].(map[string]any)
		did := domain["address_domain_id"].(string)
		if domain["scope_type"] != "project" || domain["project_id"] != pr.String() {
			t.Fatal("domain scope lost")
		}
		if call(owner, "POST", "/ipam/address-domains", input, "domain1", 0, 201)["data"].(map[string]any)["address_domain_id"] != did {
			t.Fatal("domain replay duplicated identity")
		}
		dep, foreignDep := uuid.New(), uuid.New()
		exec(`INSERT INTO project.deployment(deployment_id,project_id,code,name) VALUES($1,$2,'ipam-deployment','IPAM deployment'),($3,$4,'other-deployment','Other deployment')`, dep, pr, foreignDep, pr2)
		deployInput := map[string]any{"name": "Deployment address space", "scope_type": "deployment", "project_id": pr, "deployment_id": dep}
		dd := call(owner, "POST", "/ipam/address-domains", deployInput, "deployment-domain", 0, 201)["data"].(map[string]any)
		if call(owner, "GET", "/ipam/address-domains/"+dd["address_domain_id"].(string), nil, "", 0, 200)["data"].(map[string]any)["deployment_id"] != dep.String() {
			t.Fatal("deployment domain scope lost")
		}
		deployInput["deployment_id"] = foreignDep
		call(owner, "POST", "/ipam/address-domains", deployInput, "wrong-deployment-domain", 0, 403)
		call(foreign, "GET", "/ipam/address-domains/"+did, nil, "", 0, 404)
		input["project_id"] = pr2
		call(owner, "POST", "/ipam/address-domains", input, "domain-other-project", 0, 403)
		call(owner, "POST", "/ipam/address-domains", map[string]any{"name": "Tenant", "scope_type": "tenant"}, "domain-tenant", 0, 403)
		call(owner, "POST", "/ipam/address-domains", map[string]any{"name": "Bad shape", "scope_type": "tenant", "project_id": pr}, "domain-bad-scope", 0, 400)
		input["project_id"] = pr
		second := call(owner, "POST", "/ipam/address-domains", input, "domain2", 0, 201)["data"].(map[string]any)["address_domain_id"].(string)
		prefix := map[string]any{"address_domain_id": did, "prefix": "10.20.30.42/24", "gateway_ip": "10.20.30.1", "description": "Management subnet"}
		first := call(owner, "POST", "/ipam/prefixes", prefix, "prefix1", 0, 201)["data"].(map[string]any)
		if first["prefix"] != "10.20.30.0/24" || first["gateway_ip"] != "10.20.30.1" || first["address_family"] != "ipv4" {
			t.Fatal("native prefix normalization or gateway lost")
		}
		if call(owner, "POST", "/ipam/prefixes", prefix, "prefix1", 0, 201)["data"].(map[string]any)["prefix_id"] != first["prefix_id"] {
			t.Fatal("prefix replay duplicated")
		}
		prefix["prefix"] = "10.20.30.0/24"
		call(owner, "POST", "/ipam/prefixes", prefix, "prefix-duplicate", 0, 409)
		prefix["address_domain_id"] = second
		call(owner, "POST", "/ipam/prefixes", prefix, "prefix-other-domain", 0, 201)
		prefix["address_domain_id"] = did
		prefix["gateway_ip"] = "10.20.31.1"
		call(owner, "POST", "/ipam/prefixes", prefix, "prefix-gateway", 0, 422)
		prefix["prefix"] = "2001:db8:1::42/64"
		prefix["gateway_ip"] = "10.20.30.1"
		call(owner, "POST", "/ipam/prefixes", prefix, "prefix-family", 0, 422)
		prefix["gateway_ip"] = "2001:db8:1::1"
		v6 := call(owner, "POST", "/ipam/prefixes", prefix, "prefix-v6", 0, 201)["data"].(map[string]any)
		if v6["prefix"] != "2001:db8:1::/64" || v6["address_family"] != "ipv6" {
			t.Fatal("IPv6 normalization failed")
		}
		prefix["prefix"] = "10.20.0.0/16"
		delete(prefix, "gateway_ip")
		parent := call(owner, "POST", "/ipam/prefixes", prefix, "prefix-parent", 0, 201)["data"].(map[string]any)
		if parent["gateway_ip"] != nil {
			t.Fatal("unknown gateway fabricated")
		}
		page := call(owner, "GET", "/ipam/prefixes?address_domain_id="+did+"&limit=1", nil, "", 0, 200)
		if page["has_more"] != true {
			t.Fatal("prefix pagination missing")
		}
		cursor := page["next_cursor"].(string)
		next := call(owner, "GET", "/ipam/prefixes?address_domain_id="+did+"&limit=1&cursor="+url.QueryEscape(cursor), nil, "", 0, 200)
		if next["items"].([]any)[0].(map[string]any)["prefix_id"] == page["items"].([]any)[0].(map[string]any)["prefix_id"] {
			t.Fatal("cursor repeated prefix")
		}
		call(owner, "GET", "/ipam/prefixes?address_domain_id="+second+"&limit=1&cursor="+url.QueryEscape(cursor), nil, "", 0, 409)
		call(peer, "GET", "/ipam/prefixes?address_domain_id="+did, nil, "", 0, 403)
		call(foreign, "POST", "/ipam/prefixes", prefix, "foreign-prefix", 0, 404)
		if _, e := pool.Exec(ctx, `INSERT INTO cmdb.ip_prefix(prefix_id,tenant_id,address_domain_id,prefix,gateway_ip,valid_from,created_by) VALUES($1,$2,$3,'10.99.0.0/24','10.99.1.1',now(),$4)`, uuid.New(), tenant, did, owner); e == nil {
			t.Fatal("DB accepted out-of-prefix gateway")
		}
		if _, e := pool.Exec(ctx, `UPDATE cmdb.ip_address_domain SET project_id=$1 WHERE address_domain_id=$2`, pr2, did); e == nil {
			t.Fatal("domain scope mutable")
		}
		if _, e := pool.Exec(ctx, `INSERT INTO cmdb.ip_prefix(prefix_id,tenant_id,address_domain_id,prefix,valid_from,created_by) VALUES($1,$2,$3,'10.99.0.0/24',now(),$4)`, uuid.New(), other, did, foreign); e == nil {
			t.Fatal("DB accepted cross-tenant domain reference")
		}
	})
	now := time.Now().UTC()
	body := map[string]any{"display_name": "Planned server", "asset_type": "server", "fact_state": "planned", "provenance": []any{map[string]any{"source_system": "manual", "source_revision_id": "initial-plan", "evidence_ref": "engineering-plan:test", "observed_at": now, "received_at": now, "authority_policy_revision": authorityRevision}}}
	call(owner, "GET", "/cmdb/authority-policy", nil, "", 0, 200)
	created := call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 201)
	data := created["data"].(map[string]any)
	id := data["ci_id"].(string)
	if data["asset_id"] != id {
		t.Fatal("dual asset identity")
	}
	replay := call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 201)
	if replay["data"].(map[string]any)["ci_id"] != id {
		t.Fatal("duplicate identity on replay")
	}
	body["display_name"] = "changed"
	call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 409)
	body["display_name"] = "Planned server"
	call(peer, "GET", "/cmdb/assets/"+id, nil, "", 0, 404)
	call(foreign, "GET", "/cmdb/assets/"+id, nil, "", 0, 404)
	list := call(peer, "GET", "/cmdb/assets", nil, "", 0, 200)
	if len(list["items"].([]any)) != 0 {
		t.Fatal("pending asset leaked")
	}
	own := call(owner, "GET", "/cmdb/assets?project_id="+pr.String(), nil, "", 0, 200)
	if len(own["items"].([]any)) != 1 {
		t.Fatal("creator cannot find pending asset")
	}
	exec(`UPDATE project.member SET status='inactive' WHERE user_id=$1 AND project_id=$2`, owner, pr)
	call(owner, "POST", "/cmdb/assets", body, "create-1", 0, 404)
	exec(`UPDATE project.member SET status='active' WHERE user_id=$1 AND project_id=$2`, owner, pr)
	call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": pr2, "valid_from": now}, "assign-other", 0, 403)
	assignBody := map[string]any{"project_id": pr, "valid_from": now}
	a := call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", assignBody, "assign-1", 0, 201)["data"].(map[string]any)
	call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", assignBody, "assign-1", 0, 201)
	call(peer, "GET", "/cmdb/assets/"+id, nil, "", 0, 200)
	call(owner, "PATCH", "/cmdb/assets/"+id, map[string]any{"display_name": "Renamed server"}, "", 1, 412)
	updated := call(owner, "PATCH", "/cmdb/assets/"+id, map[string]any{"display_name": "Renamed server"}, "", 2, 200)["data"].(map[string]any)
	if updated["ci_id"] != id {
		t.Fatal("rename changed identity")
	}
	call(owner, "GET", "/cmdb/ci/"+id+"/external-refs", nil, "", 0, 200)
	t.Run("ExternalRefTimeCuts", func(t *testing.T) {
		start := time.Now().UTC().Add(-2 * time.Hour)
		cut := start.Add(time.Hour)
		for i := 0; i < 3; i++ {
			var end any
			if i == 0 {
				end = cut
			}
			exec(`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,valid_to,recorded_from,first_seen_at,last_seen_at) VALUES($1,$2,$3,'test-history','server','external_id',$4,$4,$5,$6,$5,$5,$5)`, uuid.New(), tenant, id, fmt.Sprintf("history-%d", i), start, end)
		}
		base := "/cmdb/ci/" + id + "/external-refs"
		all := call(owner, "GET", base, nil, "", 0, 200)["items"].([]any)
		if len(all) != 3 {
			t.Fatal("all-period contract changed")
		}
		query := "?valid_at=" + url.QueryEscape(cut.Add(time.Minute).Format(time.RFC3339Nano))
		if got := len(call(owner, "GET", base+query, nil, "", 0, 200)["items"].([]any)); got != 2 {
			t.Fatalf("expired alias returned: %d", got)
		}
		past := "?valid_at=" + url.QueryEscape(start.Add(time.Minute).Format(time.RFC3339Nano))
		if len(call(owner, "GET", base+past, nil, "", 0, 200)["items"].([]any)) != 3 {
			t.Fatal("history lost")
		}
		if len(call(owner, "GET", base+past+"&known_at="+url.QueryEscape(start.Add(-time.Minute).Format(time.RFC3339Nano)), nil, "", 0, 200)["items"].([]any)) != 0 {
			t.Fatal("future knowledge leaked")
		}
		page := call(owner, "GET", base+query+"&limit=1", nil, "", 0, 200)
		next := url.QueryEscape(page["next_cursor"].(string))
		if len(call(owner, "GET", base+query+"&limit=1&cursor="+next, nil, "", 0, 200)["items"].([]any)) != 1 {
			t.Fatal("temporal cursor failed")
		}
		call(owner, "GET", base+past+"&cursor="+next, nil, "", 0, 409)
		call(owner, "GET", base+"?known_at=invalid", nil, "", 0, 400)
		call(foreign, "GET", base+query, nil, "", 0, 404)
	})
	// 相同名称不作为身份，分页游标绑定筛选和授权，过滤变化不得混页。
	call(owner, "POST", "/cmdb/assets", body, "create-2", 0, 201)
	first := call(owner, "GET", "/cmdb/assets?limit=1", nil, "", 0, 200)
	if !first["has_more"].(bool) {
		t.Fatal("cursor paging missing")
	}
	cursor := first["next_cursor"].(string)
	call(owner, "GET", "/cmdb/assets?limit=1&cursor="+cursor, nil, "", 0, 200)
	call(owner, "GET", "/cmdb/assets?limit=1&asset_type=switch&cursor="+cursor, nil, "", 0, 409)
	closeBody := map[string]any{"effective_at": time.Now().UTC(), "reason": "Engineering assignment finished"}
	closePath := "/cmdb/ci/" + id + "/project-assignments/" + a["assignment_id"].(string) + "/close"
	call(owner, "POST", closePath, closeBody, "close-1", 1, 200)
	call(owner, "POST", closePath, closeBody, "close-1", 1, 200)
	call(owner, "GET", "/cmdb/assets/"+id, nil, "", 0, 404)
	var history int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.asset_version WHERE ci_id=$1`, id).Scan(&history)
	if history != 4 {
		t.Fatalf("lost immutable versions: %d", history)
	}

	// 目录复用同一工程权限，但项目授权绝不能写全局目录或另一租户。
	manufacturers := call(owner, "GET", "/cmdb/manufacturers", nil, "", 0, 200)
	if len(manufacturers["items"].([]any)) < 2 {
		t.Fatal("manufacturer dictionary missing")
	}
	modelBody := map[string]any{"manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "model_type": "other", "model_name": "Private server", "product_family": "Private platform", "catalog_scope": "tenant"}
	model := call(owner, "POST", "/cmdb/models", modelBody, "model-1", 0, 201)["data"].(map[string]any)
	modelID := model["model_id"].(string)
	replayModel := call(owner, "POST", "/cmdb/models", modelBody, "model-1", 0, 201)["data"].(map[string]any)
	if modelID != replayModel["model_id"] {
		t.Fatal("model idempotency failed")
	}
	modelBody["catalog_scope"] = "global"
	call(owner, "POST", "/cmdb/models", modelBody, "global-denied", 0, 403)
	modelBody["catalog_scope"] = "tenant"
	modelBody["tenant_id"] = other
	call(owner, "POST", "/cmdb/models", modelBody, "tenant-denied", 0, 403)
	delete(modelBody, "tenant_id")
	call(foreign, "GET", "/cmdb/models/"+modelID, nil, "", 0, 404)
	foreignModels := call(foreign, "GET", "/cmdb/models", nil, "", 0, 200)
	for _, item := range foreignModels["items"].([]any) {
		if item.(map[string]any)["catalog_scope"] != "global" {
			t.Fatal("tenant model leaked")
		}
	}
	ownModels := call(owner, "GET", "/cmdb/models?q=Private", nil, "", 0, 200)
	if len(ownModels["items"].([]any)) != 1 {
		t.Fatal("model catalog query failed")
	}
	variantBody := map[string]any{"name": "SXM platform", "entity_scope": "server_system"}
	variantResponse := call(owner, "POST", "/cmdb/models/"+modelID+"/variants", variantBody, "variant-1", 0, 201)["data"].(map[string]any)
	variant, revisionID := uuid.MustParse(variantResponse["variant_id"].(string)), uuid.New()
	replayVariant := call(owner, "POST", "/cmdb/models/"+modelID+"/variants", variantBody, "variant-1", 0, 201)["data"].(map[string]any)
	if replayVariant["variant_id"] != variant.String() {
		t.Fatal("variant replay changed identity")
	}
	variants := call(owner, "GET", "/cmdb/models/"+modelID+"/variants", nil, "", 0, 200)
	if len(variants["items"].([]any)) != 1 {
		t.Fatal("variant list unavailable")
	}
	call(foreign, "GET", "/cmdb/models/"+modelID+"/variants", nil, "", 0, 404)
	call(foreign, "POST", "/cmdb/models/"+modelID+"/variants", variantBody, "foreign-variant", 0, 404)
	revisionBody := map[string]any{"revision_label": "R1", "variant_id": variant, "specification": map[string]any{"u_height": 2},
		"source_evidence":     []any{map[string]any{"field_path": "specification.u_height", "source_url": "urn:keel:manual-evidence", "source_title": "Confirmed OEM specification", "source_revision": "fixture-r1", "applicable_variant_id": variant, "captured_at": now, "review_state": "approved", "unit": "U"}},
		"slot_templates":      []any{map[string]any{"template_path": "slots/gpu", "slot_type": "gpu", "slot_name": "GPU slots", "capacity": 8, "supported_component_types": []string{"gpu"}}},
		"component_templates": []any{map[string]any{"template_path": "hardware/gpu", "component_type": "gpu", "model_revision_id": nil, "quantity": 8, "slot_template_ref": "slots/gpu"}}}
	revisionResponse := call(owner, "POST", "/cmdb/models/"+modelID+"/revisions", revisionBody, "revision-1", 0, 201)["data"].(map[string]any)
	revisionID = uuid.MustParse(revisionResponse["model_revision_id"].(string))
	if revisionResponse["state"] != "draft" {
		t.Fatal("revision auto-published without confirmation")
	}
	call(owner, "POST", "/cmdb/models/"+modelID+"/revisions", revisionBody, "revision-1", 0, 201)
	// 多个组件模板共享一个槽位模板时，总量也不能超过容量。
	components := revisionBody["component_templates"].([]any)
	revisionBody["component_templates"] = append(components, map[string]any{"template_path": "hardware/extra-gpu", "component_type": "gpu", "quantity": 1, "slot_template_ref": "slots/gpu"})
	call(owner, "POST", "/cmdb/models/"+modelID+"/revisions", revisionBody, "revision-over-capacity", 0, 422)
	revisionBody["component_templates"] = components
	var templates int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.component_template WHERE model_revision_id=$1`, revisionID).Scan(&templates)
	if templates != 1 {
		t.Fatal("template COPY/replay failed")
	}

	revisionPath := "/cmdb/models/" + modelID + "/revisions/" + revisionID.String()
	exact := call(owner, "GET", revisionPath, nil, "", 0, 200)["data"].(map[string]any)
	draftTag := lastETag
	if len(exact["component_templates"].([]any)) != 1 {
		t.Fatal("exact revision omitted templates")
	}
	call(foreign, "GET", revisionPath, nil, "", 0, 404)
	revisions := call(owner, "GET", "/cmdb/models/"+modelID+"/revisions?variant_id="+variant.String(), nil, "", 0, 200)
	if len(revisions["items"].([]any)) != 1 {
		t.Fatal("revision history missing")
	}
	publish := map[string]any{"action": "publish", "confirmed": true, "approve_evidence": true}
	call(owner, "POST", revisionPath+"/transitions", publish, "publish-stale", "stale", 412)
	call(owner, "POST", revisionPath+"/transitions", publish, "publish-missing-source", draftTag, 422)
	// 补齐模板来源作为草稿夹具，发布必须走正式 API。
	exec(`INSERT INTO cmdb.model_source_evidence(evidence_id,model_revision_id,catalog_scope,tenant_id,field_path,source_url,source_title,source_revision,applicable_variant_id,captured_at,review_state)
 SELECT gen_random_uuid(),$1,'tenant',$2,path,'urn:keel:test-template','Confirmed OEM BOM','r1',$3,now(),'pending_review' FROM unnest(ARRAY['component_templates.hardware/gpu','slot_templates.slots/gpu']) path`, revisionID, tenant, variant)
	call(owner, "GET", revisionPath, nil, "", 0, 200)
	draftTag = lastETag
	published := call(owner, "POST", revisionPath+"/transitions", publish, "publish-1", draftTag, 200)["data"].(map[string]any)
	publishedTag := lastETag
	preview := call(owner, "GET", revisionPath+"/preview?limit=1", nil, "", 0, 200)
	if !preview["has_more"].(bool) || len(preview["items"].([]any)) != 1 {
		t.Fatal("preview pagination failed")
	}
	previewCursor := preview["next_cursor"].(string)
	call(owner, "GET", revisionPath+"/preview?limit=1&cursor="+previewCursor, nil, "", 0, 200)
	call(foreign, "GET", revisionPath+"/preview", nil, "", 0, 404)

	if published["state"] != "published" {
		t.Fatal("publish did not transition")
	}
	call(owner, "POST", revisionPath+"/transitions", publish, "publish-1", draftTag, 200)
	call(owner, "POST", revisionPath+"/transitions", map[string]any{"action": "return_to_draft", "confirmed": true}, "published-reset", publishedTag, 409)

	bindAsset := call(owner, "POST", "/cmdb/assets", body, "binding-asset", 0, 201)["data"].(map[string]any)
	bindID := bindAsset["asset_id"].(string)
	bindBody := map[string]any{"model_revision_id": revisionID}
	call(owner, "POST", "/cmdb/assets/"+bindID+"/model-binding", bindBody, "bind-stale", 99, 412)
	bound := call(owner, "POST", "/cmdb/assets/"+bindID+"/model-binding", bindBody, "bind-1", 1, 200)["data"].(map[string]any)
	if len(bound["expected_component_ids"].([]any)) != 1 {
		t.Fatal("binding did not materialize component expectation")
	}
	call(owner, "POST", "/cmdb/assets/"+bindID+"/model-binding", bindBody, "bind-1", 1, 200)
	call(foreign, "POST", "/cmdb/assets/"+bindID+"/model-binding", bindBody, "bind-foreign", 2, 404)
	boundAsset := call(owner, "GET", "/cmdb/assets/"+bindID, nil, "", 0, 200)["data"].(map[string]any)
	filtered := call(owner, "GET", "/cmdb/assets?model_id="+modelID, nil, "", 0, 200)
	if len(filtered["items"].([]any)) != 1 || filtered["items"].([]any)[0].(map[string]any)["model_revision_id"] != revisionID.String() {
		t.Fatal("model-filtered asset list lost binding")
	}
	if boundAsset["model_revision_id"] != revisionID.String() {
		t.Fatal("asset did not read exact model binding")
	}
	impact := call(owner, "GET", revisionPath+"/preview?asset_id="+bindID, nil, "", 0, 200)
	for _, item := range impact["items"].([]any) {
		if item.(map[string]any)["action"] != "retain" {
			t.Fatal("same model binding preview changed structure")
		}
	}
	var expected, physical int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.expected_component WHERE asset_id=$1`, bindID).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.ci WHERE ci_id IN(SELECT expectation_id FROM cmdb.expected_component WHERE asset_id=$1)`, bindID).Scan(&physical); err != nil || expected != 1 || physical != 0 {
		t.Fatal("expected structure created physical CIs or duplicated on replay")
	}

	t.Run("PlanningBatch", func(t *testing.T) {
		a := map[string]any{}
		for k, v := range body {
			a[k] = v
		}
		a["planned_asset_key"] = "planning-batch-one"
		bad := map[string]any{}
		for k, v := range a {
			bad[k] = v
		}
		bad["display_name"] = ""
		bad["planned_asset_key"] = "planning-batch-bad"
		input := map[string]any{"project_id": pr, "items": []any{map[string]any{"item_id": "row-1", "asset": a}, map[string]any{"item_id": "row-2", "asset": bad}}}
		check := call(owner, "POST", "/cmdb/assets/validate", input, "", 0, 200)
		if check["valid_count"] != float64(1) || check["invalid_count"] != float64(1) {
			t.Fatal(check)
		}
		out := call(owner, "POST", "/cmdb/assets/bulk-create", input, "planning-batch", 0, 200)
		result := out["result"].(map[string]any)
		if result["succeeded_count"] != float64(1) || result["failed_count"] != float64(1) {
			t.Fatal(out)
		}
		again := call(owner, "POST", "/cmdb/assets/bulk-create", input, "planning-batch", 0, 200)
		if !reflect.DeepEqual(out, again) {
			t.Fatal("batch replay changed", again)
		}
		duplicate := call(owner, "POST", "/cmdb/assets/bulk-create", input, "planning-batch-new-key", 0, 200)["result"].(map[string]any)
		if duplicate["succeeded_count"] != float64(0) {
			t.Fatal("new key duplicated stable planning asset")
		}
		aid := result["items"].([]any)[0].(map[string]any)["result_ref"].(string)
		call(peer, "GET", "/cmdb/assets/"+aid, nil, "", 0, 404)
		call(owner, "GET", "/cmdb/assets/"+aid+"/relationships", nil, "", 0, 200)
		call(foreign, "POST", "/cmdb/assets/bulk-create", input, "planning-foreign", 0, 403)
		many := []any{}
		for i := 0; i < 200; i++ {
			v := map[string]any{}
			for k, val := range body {
				v[k] = val
			}
			v["planned_asset_key"] = fmt.Sprintf("planning-copy-%d", i)
			many = append(many, map[string]any{"item_id": fmt.Sprint(i), "asset": v})
		}
		large := call(owner, "POST", "/cmdb/assets/bulk-create", map[string]any{"project_id": pr, "items": many}, "planning-copy", 0, 200)["result"].(map[string]any)
		if large["succeeded_count"] != float64(200) {
			t.Fatal("COPY batch did not complete", large)
		}

		var n int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM integration.outbox_event WHERE aggregate_ci_id=$1`, aid).Scan(&n); e != nil || n != 1 {
			t.Fatal("outbox mismatch", n, e)
		}
	})
	t.Run("PinnedEngineering", func(t *testing.T) {
		host := call(owner, "POST", "/cmdb/assets", body, "engineering-host", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		call(owner, "POST", "/cmdb/ci/"+host+"/project-assignments", map[string]any{"project_id": pr, "valid_from": time.Now().UTC()}, "engineering-assign", 0, 201)
		prov, _ := json.Marshal(body["provenance"])
		for i := 0; i < 2; i++ {
			gpu := uuid.New()
			exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'gpu','Original GPU')`, gpu, tenant)
			exec(`INSERT INTO cmdb.hardware_component(tenant_id,ci_id,component_type) VALUES($1,$2,'gpu')`, tenant, gpu)
			exec(`INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,fact_state,provenance,valid_from) VALUES($1,$2,$3,$4,$4,'observed',$5,now())`, uuid.New(), tenant, gpu, host, prov)
		}
		endpoint := map[string]any{"name": "Original port", "port_kind": "ethernet", "supported_speed_bps": []int64{100000000000}, "fact_state": "planned", "valid_from": time.Now().UTC(), "evidence_ref": "plan:port"}
		root := call(owner, "GET", "/cmdb/assets/"+host, nil, "", 0, 200)["data"].(map[string]any)
		port := call(owner, "POST", "/cmdb/assets/"+host+"/ports", endpoint, "pinned-port", root["revision"], 201)["data"].(map[string]any)["ci_id"].(string)
		root = call(owner, "GET", "/cmdb/assets/"+host, nil, "", 0, 200)["data"].(map[string]any)
		endpoint["name"] = "Peer port"
		peerPort := call(owner, "POST", "/cmdb/assets/"+host+"/ports", endpoint, "pinned-peer-port", root["revision"], 201)["data"].(map[string]any)["ci_id"].(string)
		root = call(owner, "GET", "/cmdb/assets/"+host, nil, "", 0, 200)["data"].(map[string]any)
		endpoint["name"] = "Registered unused port"
		call(owner, "POST", "/cmdb/assets/"+host+"/ports", endpoint, "pinned-unused-port", root["revision"], 201)
		connection := call(owner, "POST", "/cmdb/connections", map[string]any{"connection_type": "physical", "a_termination_point_ci_id": port, "z_termination_point_ci_id": peerPort, "fact_state": "planned", "valid_from": time.Now().UTC(), "source_ref": "plan:topology"}, "pinned-connection", 0, 201)["data"].(map[string]any)["connection_id"].(string)
		manifest := call(owner, "POST", "/cmdb/revisions", map[string]any{"project_id": pr, "asset_ids": []string{host}, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"engineering-test"}}, "engineering-capture", 0, 201)["data"].(map[string]any)
		rid := manifest["cmdb_revision"].(map[string]any)["revision_id"].(string)
		query := "?project_id=" + pr.String() + "&scope_type=project&cmdb_revision_id=" + rid
		verifyTopologyProjectionWindows(t, call, owner, query, host, connection)
		verifyTopologySearchAndLeaf(t, call, exec, owner, tenant, pr, host, query, body["provenance"])
		graph := call(owner, "GET", "/topology/subgraph"+query, nil, "", 0, 200)
		if len(graph["nodes"].([]any)) != 1 {
			t.Fatal("missing pinned graph node", graph)
		}
		matrix := call(owner, "GET", "/topology/matrix"+query+"&axes=port_pair", nil, "", 0, 200)
		cells := matrix["cells"].([]any)
		if len(cells) != 1 || cells[0].(map[string]any)["connection_count"] != float64(1) {
			t.Fatal("incorrect matrix aggregation", matrix)
		}
		memberPath := "/topology/connections" + query + "&member_query_ref=" + url.QueryEscape(cells[0].(map[string]any)["member_query_ref"].(string))
		members := call(owner, "GET", memberPath, nil, "", 0, 200)
		if members["items"].([]any)[0].(map[string]any)["connection"].(map[string]any)["connection_id"] != connection {
			t.Fatal("matrix member identity changed", members)
		}
		summary := call(owner, "GET", "/topology/subgraph"+query+"&detail=summary", nil, "", 0, 200)
		if summary["context"].(map[string]any)["detail_level"] != "summary" || summary["nodes"].([]any)[0].(map[string]any)["details_deferred"] != true || !reflect.DeepEqual(summary["coverage"], graph["coverage"]) {
			t.Fatal("summary changed pinned scope or failed to declare deferred detail", summary)
		}
		fullMember := call(owner, "GET", "/topology/connections"+query+"&connection_id="+connection+"&detail=full", nil, "", 0, 200)
		if !reflect.DeepEqual(fullMember["items"], members["items"]) {
			t.Fatal("lazy detail changed canonical connection", fullMember)
		}
		previewMember := call(owner, "GET", memberPath+"&detail=summary", nil, "", 0, 200)
		if previewMember["items"].([]any)[0].(map[string]any)["connection"].(map[string]any)["connection_id"] != connection || previewMember["items"].([]any)[0].(map[string]any)["details_deferred"] != true {
			t.Fatal("summary lost stable member identity")
		}
		call(owner, "GET", "/topology/subgraph"+query+"&detail=invalid", nil, "", 0, 400)
		call(owner, "GET", memberPath+"&fact_state=observed", nil, "", 0, 422)
		trace := call(owner, "POST", "/topology/trace"+query, map[string]any{"from_port_id": peerPort, "mode": "physical"}, "", 0, 200)
		if trace["reason"] != "endpoint_boundary" || len(trace["items"].([]any)) != 1 {
			t.Fatal("physical trace did not resolve reverse endpoint", trace)
		}
		call(owner, "POST", "/topology/trace"+query, map[string]any{"from_port_id": port, "mode": "logical"}, "", 0, 422)
		call(foreign, "GET", "/topology/subgraph"+query, nil, "", 0, 404)
		call(owner, "GET", "/topology/subgraph"+query+"&release_id="+uuid.NewString(), nil, "", 0, 503)
		for section := range revisionEngineeringQueries {
			call(owner, "GET", "/cmdb/revisions/"+rid+"/engineering?section="+section, nil, "", 0, 200)
		}
		portPath := "/cmdb/revisions/" + rid + "/engineering?section=ports"
		portsBefore := call(owner, "GET", portPath, nil, "", 0, 200)
		root = call(owner, "GET", "/cmdb/assets/"+host, nil, "", 0, 200)["data"].(map[string]any)
		endpoint["name"] = "Changed port"
		endpoint["valid_from"] = time.Now().UTC()
		call(owner, "PUT", "/cmdb/assets/"+host+"/ports/"+port, endpoint, "pinned-port-change", root["revision"], 200)
		if after := call(owner, "GET", portPath, nil, "", 0, 200); !reflect.DeepEqual(portsBefore, after) {
			t.Fatal("later port period changed captured facts", after)
		}
		if after := call(owner, "GET", memberPath, nil, "", 0, 200); !reflect.DeepEqual(members, after) {
			t.Fatal("later port change leaked into topology", after)
		}
		path := "/cmdb/revisions/" + rid + "/engineering?section=components&limit=1"
		first := call(owner, "GET", path, nil, "", 0, 200)
		if first["has_more"] != true {
			t.Fatal("missing component paging", first)
		}
		exec(`UPDATE cmdb.ci SET display_name='Changed GPU' WHERE tenant_id=$1 AND ci_id IN(SELECT ci_id FROM cmdb.hardware_component_period WHERE root_asset_id=$2)`, tenant, host)
		after := call(owner, "GET", path, nil, "", 0, 200)
		if !reflect.DeepEqual(first, after) {
			t.Fatal("mutable label leaked into snapshot")
		}
		next := first["next_cursor"].(string)
		call(owner, "GET", path+"&cursor="+url.QueryEscape(next), nil, "", 0, 200)
		call(owner, "GET", "/cmdb/revisions/"+rid+"/engineering?section=ports&limit=1&cursor="+url.QueryEscape(next), nil, "", 0, 409)
		call(foreign, "GET", path, nil, "", 0, 404)
	})
	t.Run("AssetWorkbench", func(t *testing.T) {
		ids := []string{}
		for i := 0; i < 3; i++ {
			ids = append(ids, call(owner, "POST", "/cmdb/assets", body, fmt.Sprintf("workbench-%d", i), 0, 201)["data"].(map[string]any)["asset_id"].(string))
		}
		call(owner, "PATCH", "/cmdb/assets/"+ids[1], map[string]any{"display_name": "Concurrent change"}, "", 1, 200)
		batch := map[string]any{"items": []any{
			map[string]any{"asset_id": ids[0], "revision": 1, "patch": map[string]any{"display_name": "  Batch rename  ", "device_subtype": "training"}},
			map[string]any{"asset_id": ids[1], "revision": 1, "patch": map[string]any{"display_name": "Stale overwrite"}},
			map[string]any{"asset_id": ids[2], "revision": 1, "patch": map[string]any{"lifecycle_state": "operational"}},
		}}
		result := call(owner, "POST", "/cmdb/assets/bulk-update", batch, "workbench-bulk", 0, 200)
		if result["succeeded_count"] != float64(1) || result["failed_count"] != float64(2) {
			t.Fatal("missing per-item outcome", result)
		}
		again := call(owner, "POST", "/cmdb/assets/bulk-update", batch, "workbench-bulk", 0, 200)
		if again["batch_id"] != result["batch_id"] {
			t.Fatal("replay changed batch")
		}
		a := call(owner, "GET", "/cmdb/assets/"+ids[0], nil, "", 0, 200)["data"].(map[string]any)
		if a["display_name"] != "Batch rename" || a["revision"] != float64(2) || a["fact_state"] != "planned" {
			t.Fatal("bulk patch changed identity or fact semantics", a)
		}
		call(peer, "POST", "/cmdb/assets/bulk-update", batch, "workbench-denied", 0, 404)
		missing := map[string]any{"items": []any{map[string]any{"asset_id": ids[2], "patch": map[string]any{"display_name": "No revision"}}}}
		if call(owner, "POST", "/cmdb/assets/bulk-update", missing, "workbench-missing", 0, 200)["failed_count"] != float64(1) {
			t.Fatal("missing optimistic lock accepted")
		}
		summary := call(owner, "GET", "/cmdb/assets/"+ids[0]+"/overview", nil, "", 0, 200)
		if summary["component_count"] != float64(0) || summary["expected_component_count"] != float64(0) || summary["connection_count"] != float64(0) {
			t.Fatal("fabricated summary", summary)
		}
		call(foreign, "GET", "/cmdb/assets/"+ids[0]+"/overview", nil, "", 0, 404)
		bound := call(owner, "GET", "/cmdb/assets/"+bindID+"/overview", nil, "", 0, 200)
		var expected int
		if e := pool.QueryRow(ctx, `SELECT coalesce(sum(quantity),0) FROM cmdb.expected_component WHERE tenant_id=$1 AND asset_id=$2`, tenant, bindID).Scan(&expected); e != nil {
			t.Fatal(e)
		}
		if bound["expected_component_count"] != float64(expected) || expected == 0 {
			t.Fatal("expected quantities not counted", bound, expected)
		}
	})
	t.Run("DeliveryLifecycleSnapshot", func(t *testing.T) {
		asset := call(owner, "POST", "/cmdb/assets", body, "delivery-lifecycle-create", 0, 201)["data"].(map[string]any)
		id := asset["ci_id"].(string)
		call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": pr, "valid_from": time.Now().UTC()}, "delivery-lifecycle-assign", 0, 201)
		manifest := call(owner, "POST", "/cmdb/revisions", map[string]any{"project_id": pr, "asset_ids": []string{id}, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"delivery-planning-fixture"}}, "delivery-lifecycle-capture", 0, 201)["data"].(map[string]any)
		rid := manifest["cmdb_revision"].(map[string]any)["revision_id"].(string)
		newer := call(owner, "POST", "/cmdb/revisions", map[string]any{"project_id": pr, "asset_ids": []string{id}, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"delivery-newer-snapshot"}}, "delivery-newer-capture", 0, 201)["data"].(map[string]any)
		listPath := "/cmdb/revisions?project_id=" + pr.String() + "&limit=1"
		page := call(owner, "GET", listPath, nil, "", 0, 200)
		items := page["items"].([]any)
		if len(items) != 1 || page["has_more"] != true || items[0].(map[string]any)["asset_count"] != float64(1) || !reflect.DeepEqual(items[0].(map[string]any)["cmdb_revision"], newer["cmdb_revision"]) {
			t.Fatal("snapshot summaries must be scoped and newest first", page)
		}
		cursor := url.QueryEscape(page["next_cursor"].(string))
		older := call(owner, "GET", listPath+"&cursor="+cursor, nil, "", 0, 200)["items"].([]any)
		if older[0].(map[string]any)["cmdb_revision"].(map[string]any)["revision_id"] != rid {
			t.Fatal("snapshot cursor lost the older fixed revision", older)
		}
		call(owner, "GET", "/cmdb/revisions?project_id="+pr.String()+"&limit=2&cursor="+cursor, nil, "", 0, 409)
		call(owner, "GET", "/cmdb/revisions", nil, "", 0, 400)
		call(foreign, "GET", listPath, nil, "", 0, 403)
		call(owner, "GET", "/cmdb/revisions?project_id="+pr2.String()+"&cursor="+cursor, nil, "", 0, 403)
		query := "?project_id=" + pr.String() + "&scope_type=project&cmdb_revision_id=" + rid
		before := call(owner, "GET", "/topology/subgraph"+query, nil, "", 0, 200)
		captured := before["nodes"].([]any)[0].(map[string]any)["asset"].(map[string]any)
		if captured["ci_id"] != id || captured["lifecycle_state"] != "planned" || captured["fact_state"] != "planned" || captured["model_revision_id"] != nil {
			t.Fatal("stable planning must be consumable without install/verification/model", captured)
		}
		current := call(owner, "GET", "/cmdb/assets/"+id, nil, "", 0, 200)["data"].(map[string]any)
		call(owner, "POST", "/cmdb/assets/"+id+"/retire", map[string]any{"reason": "isolated fixture: later operations change"}, "delivery-lifecycle-retire", current["revision"], 200)
		after := call(owner, "GET", "/topology/subgraph"+query, nil, "", 0, 200)
		if !reflect.DeepEqual(before["nodes"], after["nodes"]) {
			t.Fatal("later lifecycle change invalidated the fixed delivery snapshot", before, after)
		}
		pinned := call(owner, "GET", "/cmdb/revisions/"+rid, nil, "", 0, 200)["data"].(map[string]any)
		if !reflect.DeepEqual(manifest, pinned) {
			t.Fatal("later operations mutated delivery revision", pinned)
		}
		for _, state := range []string{"planned", "expected", "observed", "verified"} {
			var verification string
			if err := pool.QueryRow(ctx, `SELECT `+connectionVerificationSQL+` FROM (SELECT $1::text fact_state) p`, state).Scan(&verification); err != nil {
				t.Fatal(err)
			}
			want := "unverified"
			if state == "verified" {
				want = "verified"
			}
			if verification != want {
				t.Fatal("verification disagrees with canonical fact", state, verification)
			}
		}
	})
	t.Run("AssetRetirement", func(t *testing.T) {
		a := call(owner, "POST", "/cmdb/assets", body, "retire-create", 0, 201)["data"].(map[string]any)
		id := a["asset_id"].(string)
		path := "/cmdb/assets/" + id + "/retire"
		call(peer, "POST", path, map[string]any{"reason": "other actor"}, "retire-peer", 1, 404)
		call(owner, "POST", path, map[string]any{"reason": ""}, "retire-empty", 1, 400)
		call(owner, "POST", path, map[string]any{"reason": "future", "effective_at": time.Now().Add(time.Hour)}, "retire-future", 1, 422)
		call(owner, "POST", path, map[string]any{"reason": "stale"}, "retire-stale", 2, 412)
		in := map[string]any{"reason": "End of engineering service", "expected_revision": 1}
		retired := call(owner, "POST", path, in, "retire-good", 1, 200)["data"].(map[string]any)
		if retired["lifecycle_state"] != "retired" || retired["fact_state"] != "planned" || retired["ci_id"] != id || retired["revision"] != float64(2) {
			t.Fatal("retirement changed identity or fact state", retired)
		}
		replay := call(owner, "POST", path, in, "retire-good", 1, 200)["data"].(map[string]any)
		if replay["revision"] != float64(2) {
			t.Fatal("replay mutated asset")
		}
		call(owner, "POST", path, in, "retire-again", 2, 422)
		call(owner, "POST", path, map[string]any{"reason": "again"}, "retire-again2", 2, 409)
		events := call(owner, "GET", "/cmdb/ci/"+id+"/history", nil, "", 0, 200)["items"].([]any)
		first := events[0].(map[string]any)
		if first["event_type"] != "AssetRetired" || first["reason"] != in["reason"] || first["valid_from"] == nil {
			t.Fatal("retirement evidence missing", first)
		}
		var versions, eventsCount, outbox int
		if e := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM cmdb.asset_version WHERE ci_id=$1),(SELECT count(*) FROM cmdb.ci_change_event WHERE ci_id=$1),(SELECT count(*) FROM integration.outbox_event WHERE aggregate_ci_id=$1)`, id).Scan(&versions, &eventsCount, &outbox); e != nil {
			t.Fatal(e)
		}
		if versions != 2 || eventsCount != 2 || outbox != 2 {
			t.Fatal("retirement transaction incomplete", versions, eventsCount, outbox)
		}
		if _, e := pool.Exec(ctx, `UPDATE cmdb.asset_retirement SET reason='rewrite' WHERE asset_id=$1`, id); e == nil {
			t.Fatal("mutable retirement evidence")
		}
	})
	t.Run("BulkRetirement", func(t *testing.T) {
		makeAsset := func(key string) string {
			return call(owner, "POST", "/cmdb/assets", body, key, 0, 201)["data"].(map[string]any)["asset_id"].(string)
		}
		a, b := makeAsset("retire-batch-a"), makeAsset("retire-batch-b")
		call(owner, "PATCH", "/cmdb/assets/"+b, map[string]any{"display_name": "Concurrent update"}, "", 1, 200)
		input := map[string]any{"reason": "Engineering decommission", "items": []any{map[string]any{"asset_id": a, "revision": 1}, map[string]any{"asset_id": b, "revision": 1}}}
		result := call(owner, "POST", "/cmdb/assets/retire/bulk", input, "retire-batch", 0, 200)
		if result["succeeded_count"] != float64(1) || result["failed_count"] != float64(1) {
			t.Fatal("batch did not preserve success", result)
		}
		replay := call(owner, "POST", "/cmdb/assets/retire/bulk", input, "retire-batch", 0, 200)
		if replay["batch_id"] != result["batch_id"] {
			t.Fatal("batch replay changed receipt")
		}
		for _, id := range []string{a, b} {
			v := call(owner, "GET", "/cmdb/assets/"+id, nil, "", 0, 200)["data"].(map[string]any)
			want := "planned"
			if id == a {
				want = "retired"
			}
			if v["lifecycle_state"] != want || v["revision"] != float64(2) {
				t.Fatal("batch item changed incorrectly", v)
			}
		}
		input["items"] = []any{map[string]any{"asset_id": b, "revision": 2}}
		success := call(owner, "POST", "/cmdb/assets/retire/bulk", input, "retire-batch-retry", 0, 200)
		if success["failed_count"] != float64(0) {
			t.Fatal("failed item retry failed", success)
		}
		call(peer, "POST", "/cmdb/assets/retire/bulk", input, "retire-batch-denied", 0, 404)
		input["reason"] = ""
		call(owner, "POST", "/cmdb/assets/retire/bulk", input, "retire-batch-empty", 0, 400)
	})
	t.Run("QueryHotPaths", func(t *testing.T) {
		ids := []string{}
		for i := 0; i < 3; i++ {
			a := call(owner, "POST", "/cmdb/assets", body, fmt.Sprintf("query-asset-%d", i), 0, 201)["data"].(map[string]any)
			id := a["asset_id"].(string)
			ids = append(ids, id)
			call(owner, "PATCH", "/cmdb/assets/"+id, map[string]any{"display_name": fmt.Sprintf("QueryFixture %d", i)}, "", 1, 200)
		}
		for _, sort := range []string{"created_at", "updated_at"} {
			for _, order := range []string{"asc", "desc"} {
				path := "/cmdb/assets?q=QueryFixture&limit=1&sort=" + sort + "&order=" + order
				pagePath := path
				seen := []string{}
				for {
					page := call(owner, "GET", pagePath, nil, "", 0, 200)
					for _, raw := range page["items"].([]any) {
						seen = append(seen, raw.(map[string]any)["asset_id"].(string))
					}
					if page["has_more"] != true {
						break
					}
					if len(seen) > 3 {
						t.Fatal("cursor repeated rows")
					}
					pagePath = path + "&cursor=" + url.QueryEscape(page["next_cursor"].(string))
				}
				if len(seen) != 3 {
					t.Fatal("timestamp pagination lost rows", seen)
				}
				for i, id := range seen {
					j := i
					if order == "desc" {
						j = 2 - i
					}
					if id != ids[j] {
						t.Fatal("timestamp sort not preserved", seen, ids)
					}
				}
			}
		}
		call(peer, "GET", "/cmdb/assets?q=QueryFixture", nil, "", 0, 200)
		exec(`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at) VALUES(gen_random_uuid(),$1,$2,'fixture','server','external_id','QUERY-ALIAS','QUERY-ALIAS',now(),now(),now())`, tenant, ids[0])
		found := call(owner, "GET", "/cmdb/assets?q=query-alias", nil, "", 0, 200)["items"].([]any)
		if len(found) != 1 || found[0].(map[string]any)["asset_id"] != ids[0] {
			t.Fatal("identity search changed", found)
		}
		denied := call(peer, "GET", "/cmdb/assets?q=query-alias", nil, "", 0, 200)["items"].([]any)
		if len(denied) != 0 {
			t.Fatal("search bypassed asset authorization")
		}
		parent, child := uuid.New(), uuid.New()
		for _, id := range []uuid.UUID{parent, child} {
			exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'gpu','Query fixture GPU')`, id, tenant)
			exec(`INSERT INTO cmdb.hardware_component(tenant_id,ci_id,component_type) VALUES($1,$2,'gpu')`, tenant, id)
		}
		insert := `INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,fact_state,provenance,valid_from) SELECT gen_random_uuid(),tenant_id,$2,ci_id,$3,'observed',provenance,now() FROM cmdb.asset WHERE ci_id=$1`
		exec(insert, ids[0], parent, ids[0])
		exec(insert, ids[0], child, parent)
		if _, e := pool.Exec(ctx, insert, ids[0], parent, child); e == nil || !strings.Contains(e.Error(), "containment cycle") {
			t.Fatal("ancestor optimization changed cycle rule", e)
		}
	})
	t.Run("Asset360BoundedPool", func(t *testing.T) {
		a := call(owner, "POST", "/cmdb/assets", body, "bounded-pool-asset", 0, 201)["data"].(map[string]any)
		config, e := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
		if e != nil {
			t.Fatal(e)
		}
		config.MaxConns = 1
		small, e := pgxpool.NewWithConfig(ctx, config)
		if e != nil {
			t.Fatal(e)
		}
		defer small.Close()
		original := identity.Pool
		identity.Pool = small
		defer func() { identity.Pool = original }()
		bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		r := httptest.NewRequest("GET", "http://keel.test/api/v1/cmdb/assets/"+a["asset_id"].(string)+"/360", nil).WithContext(bounded)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: tokens[owner]})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("360 must complete with one connection: %d %s", w.Code, w.Body.String())
		}
		boundedCall := func(path string, body any, want int) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			raw, _ := json.Marshal(body)
			r := httptest.NewRequest("POST", "http://keel.test/api/v1"+path, bytes.NewReader(raw)).WithContext(ctx)
			r.AddCookie(&http.Cookie{Name: "keel_session", Value: tokens[owner]})
			r.Header.Set("X-CSRF-Token", "test")
			r.Header.Set("Idempotency-Key", uuid.NewString())
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("bounded pool %s: %d %s", path, w.Code, w.Body.String())
			}
		}
		boundedCall("/cmdb/assets/bulk-update", map[string]any{"items": []any{map[string]any{"asset_id": a["asset_id"], "revision": 1, "patch": map[string]any{"display_name": "Bounded pool update"}}}}, 200)
		boundedCall("/cmdb/models", map[string]any{"model_name": "Bounded pool model", "model_type": "other", "manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "catalog_scope": "tenant"}, 201)

	})
	t.Run("Asset360", func(t *testing.T) {
		created := call(owner, "POST", "/cmdb/assets", body, "360-asset", 0, 201)["data"].(map[string]any)
		asset := created["asset_id"].(string)
		for i := 1; i <= 51; i++ {
			call(owner, "PATCH", "/cmdb/assets/"+asset, map[string]any{"display_name": fmt.Sprintf("360 revision %d", i)}, "", i, 200)
		}
		out := call(owner, "GET", "/cmdb/assets/"+asset+"/360", nil, "", 0, 200)
		sections := out["sections"].(map[string]any)
		if out["revision"] != float64(52) || out["partial"] != true {
			t.Fatal("360 lost revision or continuation", out)
		}
		for _, key := range []string{"overview", "hardware", "expectations", "interfaces", "ports", "placement", "connections", "identity", "facts", "history"} {
			if _, ok := sections[key]; !ok {
				t.Fatal("missing section", key)
			}
		}
		events := sections["history"].(map[string]any)["items"].([]any)
		if len(events) != 50 || events[0].(map[string]any)["aggregate_revision"] != float64(52) || events[0].(map[string]any)["valid_from"] != nil || events[0].(map[string]any)["provenance"] != nil {
			t.Fatal("history order or fabricated temporal metadata", events[0])
		}
		follow := strings.TrimPrefix(out["section_links"].(map[string]any)["history"].(string), "/api/v1")
		rest := call(owner, "GET", follow, nil, "", 0, 200)
		if len(rest["items"].([]any)) != 2 {
			t.Fatal("history page lost entries", rest)
		}
		narrow := call(owner, "GET", "/cmdb/assets/"+asset+"/360?sections=overview", nil, "", 0, 200)
		if len(narrow["sections"].(map[string]any)) != 1 || narrow["partial"] != false {
			t.Fatal("section projection not honored")
		}
		deferred := call(owner, "GET", "/cmdb/assets/"+asset+"/360?sections=configuration_refs,runtime_allocation,baseline", nil, "", 0, 200)
		if deferred["partial"] != true || deferred["sections"].(map[string]any)["runtime_allocation"].(map[string]any)["state"] != "unavailable" {
			t.Fatal("fabricated external data")
		}
		call(owner, "GET", "/cmdb/assets/"+asset+"/360?sections=invalid", nil, "", 0, 400)
		call(foreign, "GET", "/cmdb/assets/"+asset+"/360", nil, "", 0, 404)
		call(peer, "GET", "/cmdb/assets/"+asset+"/360", nil, "", 0, 404)
		call(owner, "GET", "/cmdb/ci/"+asset+"/history?valid_at="+url.QueryEscape(time.Now().UTC().Format(time.RFC3339Nano)), nil, "", 0, 422)
		call(owner, "GET", "/cmdb/assets/"+asset+"/observations?field_path=not-a-field", nil, "", 0, 400)
	})
	t.Run("AssetIdentityEnrichment", func(t *testing.T) {
		const source = "device-identity-fixture"
		const evidence = "fixture:device-identity"
		call(owner, "POST", "/cmdb/observation-producers", map[string]any{"project_id": pr, "deployment_id": nil, "collector_id": source, "approved_evidence_refs": []string{evidence}, "field_paths": []string{"identity.external_ref"}}, "device-source", 0, 200)
		makeAsset := func(key string) string {
			return call(owner, "POST", "/cmdb/assets", body, key, 0, 201)["data"].(map[string]any)["asset_id"].(string)
		}
		a, b, c := makeAsset("identity-device-a"), makeAsset("identity-device-b"), makeAsset("identity-device-c")
		maker := uuid.MustParse("49c601c7-f2f0-510f-93e5-1c9fe9cf184c")
		var otherMaker uuid.UUID
		if e := pool.QueryRow(ctx, `SELECT manufacturer_id FROM cmdb.manufacturer WHERE manufacturer_id<>$1 LIMIT 1`, maker).Scan(&otherMaker); e != nil {
			t.Fatal(e)
		}
		firstAt := time.Now().UTC().Add(-time.Hour)
		observe := func(asset, serial, provider, key string, m any, at time.Time) string {
			value := map[string]any{"provider": provider, "provider_instance": nil, "entity_family": "server", "identifier_type": "serial_number", "identifier_value": serial, "scope_ci_id": nil, "generation": nil, "parent_external_ref_id": nil, "manufacturer_id": m}
			input := map[string]any{"project_id": pr, "deployment_id": nil, "source_system": "manual", "collector_id": source, "collector_version": "fixture.v1", "source_revision_id": key, "source_sequence": nil, "observed_at": at, "evidence_ref": evidence, "payload_hash": strings.Repeat("a", 64), "schema_version": "cmdb.observation.v1", "authority_policy_revision": authorityRevision, "items": []any{map[string]any{"item_id": key, "ci_id": asset, "field_path": "identity.external_ref", "value_state": "VALUE", "fact_state": "observed", "observed_at": at, "evidence_ref": evidence, "value": value}}}
			result := call(owner, "POST", "/cmdb/observations/bulk", input, key, 0, 200)["items"].([]any)[0].(map[string]any)
			if result["status"] != "candidate" {
				t.Fatal("identity receipt not a candidate", result)
			}
			return result["observation_id"].(string)
		}
		approve := func(obs, asset, key string, status int) {
			t.Log("identity decision", key)
			call(owner, "POST", "/cmdb/identity/conflicts/"+obs+"/decision", map[string]any{"decision": "same_ci", "target_ci_id": asset, "reason": "Reviewed physical identity evidence", "evidence_refs": []string{evidence}}, key, 1, status)
		}
		one := observe(a, "SERIAL-ORIGINAL", "oem", "asset-alias-one", maker, firstAt)
		if len(call(owner, "GET", "/cmdb/ci/"+a+"/external-refs", nil, "", 0, 200)["items"].([]any)) != 0 {
			t.Fatal("candidate became canonical without review")
		}
		if len(call(owner, "GET", "/cmdb/identity/conflicts?asset_id="+a, nil, "", 0, 200)["items"].([]any)) != 1 {
			t.Fatal("device identity not in shared conflict queue")
		}
		approve(one, a, "asset-approve-one", 200)
		approve(one, a, "asset-approve-one", 200)
		current := call(owner, "GET", "/cmdb/assets/"+a, nil, "", 0, 200)["data"].(map[string]any)
		if current["ci_id"] != a || current["fact_state"] != "planned" || current["lifecycle_state"] != "planned" || current["revision"] != float64(2) {
			t.Fatal("identity enrichment replaced planning identity", current)
		}
		alias := call(owner, "GET", "/cmdb/ci/"+a+"/external-refs", nil, "", 0, 200)["items"].([]any)[0].(map[string]any)
		if alias["manufacturer_id"] != maker.String() || alias["evidence_ref"] != one {
			t.Fatal("serial scope/evidence lost", alias)
		}
		duplicate := observe(b, "SERIAL-ORIGINAL", "different-provider", "asset-alias-duplicate", maker, firstAt)
		approve(duplicate, b, "asset-approve-duplicate", 409)
		different := observe(c, "SERIAL-ORIGINAL", "oem", "asset-alias-different", otherMaker, firstAt)
		approve(different, c, "asset-approve-different", 200)
		missing := observe(b, "UNKNOWN-MAKER", "oem", "asset-alias-missing", nil, firstAt.Add(time.Minute))
		approve(missing, b, "asset-approve-missing", 409)
		call(peer, "POST", "/cmdb/identity/conflicts/"+missing+"/decision", map[string]any{"decision": "reject_candidate", "reason": "Denied", "evidence_refs": []string{evidence}}, "asset-review-peer", 1, 404)
		corrected := observe(a, "SERIAL-CORRECTED", "oem", "asset-alias-corrected", maker, firstAt.Add(30*time.Minute))
		approve(corrected, a, "asset-approve-corrected", 200)
		nowAliases := call(owner, "GET", "/cmdb/ci/"+a+"/external-refs?valid_at="+url.QueryEscape(time.Now().UTC().Format(time.RFC3339Nano)), nil, "", 0, 200)["items"].([]any)
		if len(nowAliases) != 1 || nowAliases[0].(map[string]any)["identifier_value"] != "SERIAL-CORRECTED" {
			t.Fatal("identity correction did not close old value", nowAliases)
		}
		past := call(owner, "GET", "/cmdb/ci/"+a+"/external-refs?valid_at="+url.QueryEscape(firstAt.Add(time.Minute).Format(time.RFC3339Nano)), nil, "", 0, 200)["items"].([]any)
		if len(past) != 1 || past[0].(map[string]any)["identifier_value"] != "SERIAL-ORIGINAL" {
			t.Fatal("identity correction erased valid-time history", past)
		}
		lookup := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=serial_number&value=SERIAL-ORIGINAL&manufacturer_id="+otherMaker.String()+"&entity_family=server", nil, "", 0, 200)
		if lookup["matched_ci"].(map[string]any)["ci_id"] != c {
			t.Fatal("manufacturer-scoped lookup wrong", lookup)
		}
		for _, sql := range []string{
			`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at,manufacturer_id) VALUES(gen_random_uuid(),$1,$2,'direct','server','serial_number','BYPASS','BYPASS',now(),now(),now(),NULL)`,
			`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at,manufacturer_id) SELECT gen_random_uuid(),tenant_id,$2,'direct',entity_family,identifier_type,normalized_value,raw_value,now(),now(),now(),manufacturer_id FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$3 AND recorded_to IS NULL AND valid_to IS NULL`,
		} {
			args := []any{tenant, b}
			if strings.Contains(sql, "$3") {
				args = append(args, a)
			}
			if _, e := pool.Exec(ctx, sql, args...); e == nil {
				t.Fatal("DB accepted identity scope bypass")
			}
		}
	})
	additionalBoundAssets := 0
	t.Run("BulkModelBinding", func(t *testing.T) {
		good := call(owner, "POST", "/cmdb/assets", body, "bulk-good", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		stale := call(owner, "POST", "/cmdb/assets", body, "bulk-stale", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		call(owner, "PATCH", "/cmdb/assets/"+stale, map[string]any{"display_name": "Changed after selection"}, "", 1, 200)
		items := []any{map[string]any{"asset_id": good, "revision": 1}, map[string]any{"asset_id": stale, "revision": 1}}
		for i := 2; i < 64; i++ {
			extra := call(owner, "POST", "/cmdb/assets", body, fmt.Sprintf("bulk-scale-%d", i), 0, 201)["data"].(map[string]any)["ci_id"].(string)
			items = append(items, map[string]any{"asset_id": extra, "revision": 1})
		}
		batch := map[string]any{"model_revision_id": revisionID, "items": items}
		out := call(owner, "POST", "/cmdb/assets/model-bindings/bulk", batch, "bulk-bind", 0, 200)
		if out["succeeded_count"] != float64(63) || out["failed_count"] != float64(1) {
			t.Fatal("bulk result lost item failure", out)
		}
		replay := call(owner, "POST", "/cmdb/assets/model-bindings/bulk", batch, "bulk-bind", 0, 200)
		if replay["batch_id"] != out["batch_id"] {
			t.Fatal("batch retry duplicated work")
		}
		var count int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.model_binding WHERE asset_id=$1`, good).Scan(&count); e != nil || count != 1 {
			t.Fatal("bulk replay duplicated binding", e)
		}
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.model_binding WHERE asset_id=$1`, stale).Scan(&count); e != nil || count != 0 {
			t.Fatal("failed item left facts", e)
		}
		batch["items"] = []any{map[string]any{"asset_id": stale, "revision": 2}}
		retry := call(owner, "POST", "/cmdb/assets/model-bindings/bulk", batch, "bulk-retry-failed", 0, 200)
		if retry["succeeded_count"] != float64(1) {
			t.Fatal("failed item recovery failed")
		}
		call(peer, "POST", "/cmdb/assets/model-bindings/bulk", batch, "bulk-unauthorized", 0, 404)
		additionalBoundAssets = 64
	})
	call(owner, "POST", revisionPath+"/transitions", map[string]any{"action": "deprecate", "confirmed": true}, "deprecate-1", publishedTag, 200)
	call(owner, "POST", "/cmdb/assets/"+bindID+"/model-binding", bindBody, "bind-deprecated", 2, 422)
	retained := call(owner, "GET", "/cmdb/assets/"+bindID, nil, "", 0, 200)["data"].(map[string]any)
	if retained["model_revision_id"] != revisionID.String() {
		t.Fatal("deprecation broke existing binding")
	}
	call(owner, "GET", revisionPath, nil, "", 0, 200)
	call(owner, "GET", revisionPath+"/preview?limit=1&cursor="+previewCursor, nil, "", 0, 409)
	if lastETag == publishedTag {
		t.Fatal("lifecycle ETag did not change")
	}
	var transitions int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.model_revision_transition WHERE model_revision_id=$1`, revisionID).Scan(&transitions); err != nil || transitions != 2 {
		t.Fatalf("transition audit/replay: %d %v", transitions, err)
	}
	if _, e := pool.Exec(ctx, `UPDATE cmdb.model_revision SET power_w=700 WHERE model_revision_id=$1`, revisionID); e == nil {
		t.Fatal("published specification was overwritten")
	}
	if _, e := pool.Exec(ctx, `INSERT INTO cmdb.component_template(model_revision_id,template_path,component_type,quantity,catalog_scope,tenant_id) VALUES($1,'gpu','gpu',8,'tenant',$2)`, revisionID, tenant); e == nil {
		t.Fatal("published BOM was mutated")
	}

	revisionBody["revision_label"] = "R2"
	evidence := revisionBody["source_evidence"].([]any)
	for _, path := range []string{"component_templates.hardware/gpu", "slot_templates.slots/gpu"} {
		evidence = append(evidence, map[string]any{"field_path": path, "source_url": "urn:keel:revised-oem-bom", "source_title": "Revised OEM BOM", "source_revision": "r2", "applicable_variant_id": variant, "captured_at": now, "review_state": "pending_review"})
	}
	revisionBody["source_evidence"] = evidence
	revisionBody["component_templates"].([]any)[0].(map[string]any)["quantity"] = 4
	nextRevision := call(owner, "POST", "/cmdb/models/"+modelID+"/revisions", revisionBody, "revision-2", 0, 201)["data"].(map[string]any)["model_revision_id"].(string)
	nextPath := "/cmdb/models/" + modelID + "/revisions/" + nextRevision
	call(owner, "GET", nextPath, nil, "", 0, 200)
	nextTag := lastETag
	call(owner, "POST", nextPath+"/transitions", publish, "publish-2", nextTag, 200)
	upgradePreview := call(owner, "GET", nextPath+"/preview?asset_id="+bindID, nil, "", 0, 200)
	for _, item := range upgradePreview["items"].([]any) {
		v := item.(map[string]any)
		if v["template_kind"] == "component" && (v["action"] != "update" || v["quantity"].(float64) != 4 || v["previous_quantity"].(float64) != 8) {
			t.Fatal("upgrade preview lost expected difference")
		}
	}
	var previousKnown time.Time
	if err := pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&previousKnown); err != nil {
		t.Fatal(err)
	}
	upgrade := map[string]any{"model_revision_id": nextRevision, "effective_at": bound["effective_at"], "reason": "Confirmed revised OEM BOM"}
	call(owner, "POST", "/cmdb/assets/"+bindID+"/model-binding", upgrade, "bind-upgrade", 2, 200)
	upgraded := call(owner, "GET", "/cmdb/assets/"+bindID, nil, "", 0, 200)["data"].(map[string]any)
	if upgraded["model_revision_id"] != nextRevision {
		t.Fatal("upgrade did not read new revision")
	}
	var historical uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT model_revision_id FROM cmdb.model_binding_period WHERE asset_id=$1 AND tstzrange(valid_from,valid_to,'[)') @> $2::timestamptz AND tstzrange(recorded_from,recorded_to,'[)') @> $3::timestamptz`, bindID, bound["effective_at"], previousKnown).Scan(&historical); err != nil || historical != revisionID {
		t.Fatalf("binding history lost: %v %v", historical, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.expected_component WHERE asset_id=$1`, bindID).Scan(&expected); err != nil || expected != 2 {
		t.Fatal("upgrade overwrote old expectations")
	}

	catalog := call(owner, "GET", "/cmdb/catalog?catalog_scope=tenant&model_id="+modelID+"&limit=1", nil, "", 0, 200)
	if catalog["asset_count_scope"] != "project" || len(catalog["items"].([]any)) != 1 {
		t.Fatal("catalog scope/rows incorrect")
	}
	entry := catalog["items"].([]any)[0].(map[string]any)
	if entry["manufacturer_name"] != "Generic" || entry["asset_count"].(float64) != float64(1+additionalBoundAssets) || entry["revision"].(map[string]any)["model_revision_id"] != nextRevision || entry["variant"].(map[string]any)["name"] != "SXM platform" {
		t.Fatalf("catalog projection lost facts: %v", entry)
	}
	peerCatalog := call(peer, "GET", "/cmdb/catalog?model_id="+modelID, nil, "", 0, 200)
	if peerCatalog["items"].([]any)[0].(map[string]any)["asset_count"].(float64) != 0 {
		t.Fatal("catalog count leaked another creator's pending asset")
	}
	foreignCatalog := call(foreign, "GET", "/cmdb/catalog?model_id="+modelID, nil, "", 0, 200)
	if len(foreignCatalog["items"].([]any)) != 0 {
		t.Fatal("foreign tenant model leaked through catalog projection")
	}
	call(owner, "POST", "/cmdb/models/"+modelID+"/variants", map[string]any{"name": "PCIe alternative", "entity_scope": "server_system", "form_factor": "PCIe"}, "variant-2", 0, 201)
	paged := call(owner, "GET", "/cmdb/catalog?model_id="+modelID+"&limit=1", nil, "", 0, 200)
	if !paged["has_more"].(bool) {
		t.Fatal("variant catalog lost pagination")
	}
	nextCatalog := call(owner, "GET", "/cmdb/catalog?model_id="+modelID+"&limit=1&cursor="+paged["next_cursor"].(string), nil, "", 0, 200)
	if len(nextCatalog["items"].([]any)) != 1 {
		t.Fatal("variant catalog cursor lost row")
	}
	call(owner, "GET", "/cmdb/catalog?model_id="+modelID+"&state=draft&limit=1&cursor="+paged["next_cursor"].(string), nil, "", 0, 409)
	var events, outbox int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.ci_change_event WHERE ci_id=$1`, id).Scan(&events)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM integration.outbox_event WHERE aggregate_ci_id=$1`, id).Scan(&outbox)
	if events != history || outbox != events {
		t.Fatal("fact version/event/outbox not atomic")
	}

	// 数据库直接保证 GPU 跨来源唯一所有权，同时允许同一物理 CI 的多个来源别名。
	gpu1, gpu2, host1, host2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, ci := range []uuid.UUID{gpu1, gpu2, host1, host2} {
		exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'gpu','test')`, ci, tenant)
	}
	add := func(ci uuid.UUID, provider, kind, value, family string, scope *uuid.UUID, epoch *string) error {
		_, e := pool.Exec(ctx, `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,provider_instance,valid_from,first_seen_at,last_seen_at) VALUES($1,$2,$3,$4,$5,$6,$7,$7,$8,$9,'engine',now(),now(),now())`, uuid.New(), tenant, ci, provider, family, kind, value, scope, epoch)
		return e
	}
	requireOK := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	requireOK(add(gpu1, "nvml", "gpu_uuid", "GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "gpu", nil, nil))
	requireOK(add(gpu1, "dcgm", "gpu_uuid", "GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "gpu", nil, nil))
	if add(gpu2, "redfish", "gpu_uuid", "GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "gpu", nil, nil) == nil {
		t.Fatal("GPU UUID ownership collision accepted")
	}
	requireOK(add(gpu1, "dcgm", "dcgm_entity_id", "0", "gpu", &host1, ptr("epoch-a")))
	requireOK(add(gpu2, "dcgm", "dcgm_entity_id", "0", "gpu", &host2, ptr("epoch-a")))
	requireOK(add(gpu1, "dcgm", "dcgm_entity_id", "0", "gpu", &host1, ptr("epoch-b")))
	if add(gpu2, "dcgm", "dcgm_entity_id", "1", "gpu", nil, nil) == nil {
		t.Fatal("missing runtime scope accepted")
	}
	requireOK(add(gpu1, "os", "pci_bdf", "0000:65:00.0", "gpu", &host1, ptr("boot")))
	requireOK(add(gpu2, "os", "pci_bdf", "0000:65:00.0", "gpu", &host2, ptr("boot")))
	if add(gpu1, "dcgm", "mig_ci_id", "0", "compute_instance", &gpu1, ptr("mig-a")) == nil {
		t.Fatal("MIG compute identity accepted without parent GI")
	}
	if _, e := pool.Exec(ctx, `UPDATE cmdb.ci SET tenant_id=$2 WHERE ci_id=$1`, gpu1, other); e == nil {
		t.Fatal("tenant transfer bypassed immutable CI")
	}

	// 已存在物理观察的读侧夹具，不通过型号模板伪造真实 CI。
	exec(`INSERT INTO cmdb.hardware_component(tenant_id,ci_id,component_type) VALUES($1,$2,'gpu')`, tenant, gpu1)
	period := uuid.New()
	exec(`INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,fact_state,provenance,valid_from) VALUES($1,$2,$3,$4,$4,'observed',$5,now()-interval '1 hour')`, period, tenant, gpu1, bindID, body["provenance"])
	gpuLookup := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=gpu_uuid&value=GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", nil, "", 0, 200)
	if gpuLookup["outcome"] != "MATCHED" || gpuLookup["gpu"].(map[string]any)["host_ci_id"] != bindID {
		t.Fatalf("GPU host projection: %v", gpuLookup)
	}
	call(owner, "GET", "/cmdb/ci/"+gpu1.String(), nil, "", 0, 200)
	hidden := call(peer, "GET", "/cmdb/identity/lookup?identifier_type=gpu_uuid&value=GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", nil, "", 0, 200)
	if hidden["outcome"] != "UNRESOLVED" {
		t.Fatal("pending host hardware leaked")
	}
	hw := call(owner, "GET", "/cmdb/assets/"+bindID+"/components", nil, "", 0, 200)
	if len(hw["items"].([]any)) != 1 {
		t.Fatal("hardware list missing physical GPU")
	}
	expectedHardware := call(owner, "GET", "/cmdb/assets/"+bindID+"/components?fact_state=expected", nil, "", 0, 200)
	if len(expectedHardware["items"].([]any)) != 0 {
		t.Fatal("Expected fabricated physical components")
	}
	rels := call(owner, "GET", "/cmdb/ci/"+gpu1.String()+"/relationships", nil, "", 0, 200)
	if len(rels["items"].([]any)) != 1 {
		t.Fatal("component relationship missing")
	}
	for _, state := range []string{"planned", "expected", "verified"} {
		filtered := call(owner, "GET", "/cmdb/ci/"+gpu1.String()+"/relationships?fact_state="+state, nil, "", 0, 200)
		if len(filtered["items"].([]any)) != 0 {
			t.Fatal("relationship fact filter ignored")
		}
	}
	observedRelationships := call(owner, "GET", "/cmdb/ci/"+gpu1.String()+"/relationships?fact_state=observed", nil, "", 0, 200)
	if len(observedRelationships["items"].([]any)) != 1 {
		t.Fatal("observed containment missing")
	}
	call(owner, "GET", "/cmdb/ci/"+gpu1.String()+"/relationships?fact_state=bogus", nil, "", 0, 400)
	call(foreign, "GET", "/cmdb/ci/"+gpu1.String()+"/relationships?fact_state=observed", nil, "", 0, 404)

	if _, e := pool.Exec(ctx, `UPDATE cmdb.hardware_component_period SET parent_ci_id=$2 WHERE period_id=$1`, period, host1); e == nil {
		t.Fatal("hardware history mutable")
	}
	if _, e := pool.Exec(ctx, `INSERT INTO cmdb.hardware_component_period SELECT $2,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,slot_id,fact_state,provenance,valid_from,valid_to,recorded_from,recorded_to FROM cmdb.hardware_component_period WHERE period_id=$1`, period, uuid.New()); e == nil {
		t.Fatal("overlapping physical ownership accepted")
	}

	// 更正 recorded 区间，旧 known_at 仍看到当时的型号，不读取最新值冒充历史。
	oldKnown := time.Now().UTC()
	time.Sleep(time.Millisecond)
	corrected := time.Now().UTC()
	exec(`UPDATE cmdb.hardware_component_period SET recorded_to=$2 WHERE period_id=$1`, period, corrected)
	exec(`INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,fact_state,provenance,valid_from,recorded_from) VALUES($1,$2,$3,$4,$4,$5,'observed',$6,now()-interval '1 hour',$7)`, uuid.New(), tenant, gpu1, bindID, revisionID, body["provenance"], corrected)
	past := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=gpu_uuid&value=GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee&known_at="+oldKnown.Format(time.RFC3339Nano), nil, "", 0, 200)
	if past["gpu"].(map[string]any)["model_revision_id"] != nil {
		t.Fatal("historical lookup read latest component model")
	}
	present := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=gpu_uuid&value=GPU-aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", nil, "", 0, 200)
	if present["gpu"].(map[string]any)["model_revision_id"] != revisionID.String() {
		t.Fatal("exact component model missing")
	}
	call(foreign, "GET", "/cmdb/ci/"+gpu1.String(), nil, "", 0, 404)
	if _, e := pool.Exec(ctx, `UPDATE cmdb.asset_version SET display_name='mutated' WHERE ci_id=$1`, id); e == nil {
		t.Fatal("history mutation accepted")
	}
	// 项目驱动候选：SN5610 66 个物理端口，Breakout 仅为能力，不创建全部备选子端口。
	samplesRaw, err := os.ReadFile("../../../../keel-v2-master-spec/04-cmdb/catalog-seed/infrastructure-model-examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples map[string]map[string]any
	if err = json.Unmarshal(samplesRaw, &samples); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"sn5610", "rack52u"} {
		sample := samples[kind]
		newModel := call(owner, "POST", "/cmdb/models", map[string]any{"manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "model_type": "other", "model_name": kind, "catalog_scope": "tenant"}, "infra-model-"+kind, 0, 201)["data"].(map[string]any)["model_id"].(string)
		variant := call(owner, "POST", "/cmdb/models/"+newModel+"/variants", map[string]any{"name": "evidence-backed", "entity_scope": "infrastructure"}, "infra-variant-"+kind, 0, 201)["data"].(map[string]any)["variant_id"].(string)
		spec := sample["specification"].(map[string]any)
		ports := sample["port_templates"].([]any)
		evidence := []any{}
		source := sample["sources"].([]any)[0].(map[string]any)
		addEvidence := func(path string) {
			evidence = append(evidence, map[string]any{"field_path": path, "source_url": source["url"], "source_title": source["title"], "source_revision": source["revision"], "applicable_variant_id": variant, "captured_at": now, "review_state": "pending_review"})
		}
		for k, v := range spec {
			if k == "infrastructure" {
				for f := range v.(map[string]any) {
					if f != "schema_version" {
						addEvidence("specification.infrastructure." + f)
					}
				}
			} else {
				addEvidence("specification." + k)
			}
		}
		for _, p := range ports {
			addEvidence("port_templates." + p.(map[string]any)["template_path"].(string))
		}
		candidate := map[string]any{"variant_id": variant, "revision_label": "C1", "initial_state": "candidate", "origin_project_id": pr, "specification": spec, "port_templates": ports, "source_evidence": evidence}
		if kind == "rack52u" {
			extension := call(owner, "POST", "/cmdb/model-extension-schemas", map[string]any{"name": "Rack finish", "version": "1", "catalog_scope": "tenant", "source_ref": "engineering specification fixture", "definition": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"paint_finish": map[string]any{"type": "string"}}, "required": []string{"paint_finish"}}}, "schema1", 0, 201)["data"].(map[string]any)
			spec["extension_schema_id"] = extension["schema_id"]
			spec["extensions"] = map[string]any{"paint_finish": 42}
			call(owner, "POST", "/cmdb/models/"+newModel+"/revisions", candidate, "bad-extension", 0, 422)
			spec["extensions"] = map[string]any{"paint_finish": "powder coated"}
			addEvidence("specification.extensions.paint_finish")
			candidate["source_evidence"] = evidence
		}
		rev := call(owner, "POST", "/cmdb/models/"+newModel+"/revisions", candidate, "infra-candidate-"+kind, 0, 201)["data"].(map[string]any)
		if rev["state"] != "candidate" {
			t.Fatal("candidate silently published")
		}
		path := "/cmdb/models/" + newModel + "/revisions/" + rev["model_revision_id"].(string)
		call(owner, "GET", path, nil, "", 0, 200)
		tag := lastETag
		call(owner, "POST", path+"/transitions", map[string]any{"action": "publish", "confirmed": true, "approve_evidence": true}, "skip-review-"+kind, tag, 422)
		call(owner, "POST", path+"/transitions", map[string]any{"action": "submit_review", "confirmed": true}, "review-"+kind, tag, 200)
		tag = lastETag
		call(owner, "POST", path+"/transitions", map[string]any{"action": "publish", "confirmed": true, "approve_evidence": true}, "publish-"+kind, tag, 200)
		detail := call(owner, "GET", path, nil, "", 0, 200)["data"].(map[string]any)
		cat := spec["infrastructure"].(map[string]any)["category"].(string)
		asset := call(owner, "POST", "/cmdb/assets", map[string]any{"display_name": "infrastructure fixture", "asset_type": cat, "fact_state": "planned", "provenance": body["provenance"]}, "infra-asset-"+kind, 0, 201)["data"].(map[string]any)
		aid := asset["asset_id"].(string)
		call(owner, "POST", "/cmdb/assets/"+aid+"/model-binding", map[string]any{"model_revision_id": rev["model_revision_id"]}, "infra-bind-"+kind, 1, 200)
		if kind == "sn5610" {
			var count int
			_ = pool.QueryRow(ctx, `SELECT sum(quantity) FROM cmdb.expected_port WHERE asset_id=$1`, aid).Scan(&count)
			if count != 66 {
				t.Fatalf("expected physical cages %d", count)
			}
			p := detail["port_templates"].([]any)[0].(map[string]any)
			if len(p["breakout_modes"].([]any)) != 2 {
				t.Fatal("breakout capability dropped")
			}
		}
		if kind == "rack52u" {
			t.Run("RackPlacementLifecycle", func(t *testing.T) {
				device := call(owner, "POST", "/cmdb/assets", map[string]any{"display_name": "Rack fixture device", "asset_type": "server", "fact_state": "planned", "provenance": body["provenance"]}, "placement-device", 0, 201)["data"].(map[string]any)["ci_id"].(string)
				otherDevice := call(owner, "POST", "/cmdb/assets", map[string]any{"display_name": "Other rack device", "asset_type": "switch", "fact_state": "planned", "provenance": body["provenance"]}, "placement-device2", 0, 201)["data"].(map[string]any)["ci_id"].(string)
				geo := call(owner, "GET", "/cmdb/racks/"+aid+"/geometry", nil, "", 0, 200)["data"].(map[string]any)
				if geo["rack_height_u"] != float64(52) || geo["usable_depth_mm"] != nil {
					t.Fatal("rack geometry fabricated")
				}
				at := time.Now().UTC().Truncate(time.Microsecond)
				placement := map[string]any{"rack_ci_id": aid, "asset_ci_id": device, "u_start": 1, "u_height": 2, "mounting_face": "front", "fact_state": "planned", "valid_from": at, "evidence_ref": "fixture:rack-plan"}
				for _, kind := range []string{"rack", "cable"} {
					nonMountable := call(owner, "POST", "/cmdb/assets", map[string]any{"display_name": "Non-mountable " + kind, "asset_type": kind, "fact_state": "planned", "provenance": body["provenance"]}, "placement-non-mountable-"+kind, 0, 201)["data"].(map[string]any)["ci_id"].(string)
					placement["asset_ci_id"] = nonMountable
					call(owner, "POST", "/cmdb/placements", placement, "placement-reject-"+kind, 0, 422)
					var count int
					if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.rack_placement WHERE asset_id=$1`, nonMountable).Scan(&count); e != nil || count != 0 {
						t.Fatal("non-mountable asset received rack occupancy", kind, count, e)
					}
				}
				placement["asset_ci_id"] = device
				first := call(owner, "POST", "/cmdb/placements", placement, "placement-first", 0, 201)["data"].(map[string]any)
				for _, assetID := range []string{aid, device} {
					call(owner, "POST", "/cmdb/ci/"+assetID+"/project-assignments", map[string]any{"project_id": pr, "valid_from": at}, "topology-rack-assign-"+assetID, 0, 201)
				}
				provenance, _ := json.Marshal(body["provenance"])
				mappingComponents := seedTopologyMappingFixture(exec, tenant, owner, device, otherDevice, provenance)
				manifest := call(owner, "POST", "/cmdb/revisions", map[string]any{"project_id": pr, "asset_ids": []string{aid, device}, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"rack-topology-test"}}, "topology-rack-capture", 0, 201)["data"].(map[string]any)
				rid := manifest["cmdb_revision"].(map[string]any)["revision_id"].(string)
				graphPath := "/topology/subgraph?project_id=" + pr.String() + "&scope_type=project&cmdb_revision_id=" + rid + "&limit=1"
				firstPage := call(owner, "GET", graphPath, nil, "", 0, 200)
				if firstPage["has_more"] != true || firstPage["coverage"].(map[string]any)["total"] != float64(2) {
					t.Fatal("bounded node page lost total", firstPage)
				}
				cursor := url.QueryEscape(firstPage["next_cursor"].(string))
				secondPage := call(owner, "GET", graphPath+"&cursor="+cursor, nil, "", 0, 200)
				if secondPage["has_more"] != false || reflect.DeepEqual(firstPage["nodes"], secondPage["nodes"]) {
					t.Fatal("node page repeated", secondPage)
				}
				call(owner, "GET", graphPath+"&cursor="+cursor+"&q=changed", nil, "", 0, 409)
				rackView := call(owner, "GET", "/topology/racks/"+aid+"/detail?project_id="+pr.String()+"&scope_type=project&cmdb_revision_id="+rid+"&limit=1", nil, "", 0, 200)
				if rackView["occupied_u"] != float64(2) || len(rackView["devices"].([]any)) != 1 || rackView["has_more"] != false {
					t.Fatal("rack page or occupancy incorrect", rackView)
				}
				verifyTopologyRackSummary(t, call, owner, graphPath, aid, rackView)
				exec(`UPDATE cmdb.ci SET display_name='Later current component label' WHERE ci_id=ANY($1::uuid[])`, mappingComponents)
				verifyTopologyMappingWindow(t, call, owner, graphPath[strings.Index(graphPath, "?"):], aid, device, otherDevice, mappingComponents)
				exec(`UPDATE cmdb.ci SET display_name='Captured mapping component' WHERE ci_id=ANY($1::uuid[])`, mappingComponents)
				model := rackView["rack"].(map[string]any)["model"].(map[string]any)
				if model["specification"].(map[string]any)["infrastructure"].(map[string]any)["rack_height_u"] != float64(52) {
					t.Fatal("pinned rack geometry missing", model)
				}
				pid := first["placement_id"].(string)
				known := first["recorded_from"].(string)
				if first["dimension_evaluation"] != "not_evaluable" {
					t.Fatal("missing physical dimensions reported passed")
				}
				again := call(owner, "POST", "/cmdb/placements", placement, "placement-first", 0, 201)["data"].(map[string]any)
				if again["placement_id"] != pid {
					t.Fatal("replay created new placement")
				}
				placement["asset_ci_id"] = otherDevice
				call(owner, "POST", "/cmdb/placements", placement, "placement-conflict", 0, 409)
				placement["mounting_face"] = "both"
				call(owner, "POST", "/cmdb/placements", placement, "placement-both-conflict", 0, 409)
				placement["mounting_face"] = "rear"
				placement["u_start"], placement["u_height"] = 1.5, 1.5
				call(owner, "POST", "/cmdb/placements", placement, "placement-rear", 0, 201)
				call(owner, "POST", "/cmdb/ci/"+otherDevice+"/project-assignments", map[string]any{"project_id": pr, "valid_from": at}, "topology-rear-assign", 0, 201)
				rearManifest := call(owner, "POST", "/cmdb/revisions", map[string]any{"project_id": pr, "asset_ids": []string{aid, device, otherDevice}, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"rack-topology-rear-test"}}, "topology-rear-capture", 0, 201)["data"].(map[string]any)
				rearRevision := rearManifest["cmdb_revision"].(map[string]any)["revision_id"].(string)
				rearQuery := "?project_id=" + pr.String() + "&scope_type=project&cmdb_revision_id=" + rearRevision
				rearOne := call(owner, "GET", "/topology/racks/"+aid+"/detail"+rearQuery+"&limit=1", nil, "", 0, 200)
				rearAll := call(owner, "GET", "/topology/racks/"+aid+"/detail"+rearQuery+"&limit=200", nil, "", 0, 200)
				verifyTopologyMappingWindow(t, call, owner, rearQuery+"&limit=1", aid, device, uuid.NewString(), mappingComponents)
				if rearOne["has_more"] != true || rearOne["occupied_u"] != float64(2) || !reflect.DeepEqual(rearOne["summary"], rearAll["summary"]) || !reflect.DeepEqual(rearOne["free_u_intervals"], rearAll["free_u_intervals"]) {
					t.Fatal("full rack union depends on page or double-counts rear half U", rearOne, rearAll)
				}
				placement["u_start"], placement["u_height"] = 1, 2
				placement["u_start"] = 53
				placement["fact_state"] = "observed"
				call(owner, "POST", "/cmdb/placements", placement, "placement-bounds", 0, 422)
				placement["u_start"] = 1
				call(owner, "POST", "/cmdb/placements", placement, "placement-observed", 0, 201)
				call(foreign, "GET", "/cmdb/racks/"+aid+"/placements", nil, "", 0, 404)
				change := map[string]any{"u_start": 5.5, "valid_from": time.Now().UTC(), "evidence_ref": "fixture:position-correction"}
				call(owner, "PATCH", "/cmdb/placements/"+pid, change, "placement-stale", 999, 412)
				corrected := call(owner, "PATCH", "/cmdb/placements/"+pid, change, "placement-correct", 1, 200)["data"].(map[string]any)
				if corrected["placement_id"] != pid || corrected["u_start"] != 5.5 {
					t.Fatal("correction lost identity")
				}
				old := call(owner, "GET", "/cmdb/assets/"+device+"/placements?valid_at="+url.QueryEscape(at.Format(time.RFC3339Nano))+"&known_at="+url.QueryEscape(known), nil, "", 0, 200)["items"].([]any)
				if len(old) != 1 || old[0].(map[string]any)["u_start"] != float64(1) {
					t.Fatal("placement historical knowledge lost")
				}
				end := map[string]any{"valid_to": time.Now().UTC(), "evidence_ref": "fixture:removed"}
				call(owner, "POST", "/cmdb/placements/"+pid+"/close", end, "placement-close", 2, 200)
				call(owner, "POST", "/cmdb/placements/"+pid+"/close", end, "placement-close", 2, 200)
				if len(call(owner, "GET", "/cmdb/assets/"+device+"/placements", nil, "", 0, 200)["items"].([]any)) != 0 {
					t.Fatal("ended placement current")
				}
				placement["asset_ci_id"] = device
				placement["fact_state"] = "planned"
				placement["mounting_face"] = "both"
				placement["u_start"] = 5.5
				placement["valid_from"] = end["valid_to"]
				call(owner, "POST", "/cmdb/placements", placement, "placement-reuse", 0, 201)
				// 已发布型号高度不能静默被位置覆盖；显式例外保留来源，DB 同样拒绝绕过。
				heightModel := call(owner, "POST", "/cmdb/models", map[string]any{"manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "model_type": "server", "model_name": "Placement height fixture", "catalog_scope": "tenant"}, "height-model", 0, 201)["data"].(map[string]any)["model_id"].(string)
				heightVariant := call(owner, "POST", "/cmdb/models/"+heightModel+"/variants", map[string]any{"name": "4U fixture", "entity_scope": "server_system"}, "height-variant", 0, 201)["data"].(map[string]any)["variant_id"].(string)
				heightRevision := call(owner, "POST", "/cmdb/models/"+heightModel+"/revisions", map[string]any{"variant_id": heightVariant, "revision_label": "height", "initial_state": "candidate", "specification": map[string]any{"u_height": 4}, "source_evidence": []any{map[string]any{"field_path": "specification.u_height", "source_url": "urn:fixture:height", "source_title": "Synthetic height fixture", "source_revision": "1", "applicable_variant_id": heightVariant, "captured_at": now, "review_state": "pending_review"}}}, "height-revision", 0, 201)["data"].(map[string]any)
				serverModel := heightRevision["model_revision_id"].(string)
				heightPath := "/cmdb/models/" + heightModel + "/revisions/" + serverModel
				for _, action := range []string{"submit_review", "publish"} {
					call(owner, "GET", heightPath, nil, "", 0, 200)
					tag := lastETag
					call(owner, "POST", heightPath+"/transitions", map[string]any{"action": action, "confirmed": true, "approve_evidence": true}, "height-"+action, tag, 200)
				}
				fresh := call(owner, "POST", "/cmdb/assets", map[string]any{"display_name": "Height checked device", "asset_type": "server", "fact_state": "planned", "provenance": body["provenance"]}, "height-device", 0, 201)["data"].(map[string]any)["ci_id"].(string)
				call(owner, "POST", "/cmdb/assets/"+fresh+"/model-binding", map[string]any{"model_revision_id": serverModel}, "height-bind", 1, 200)
				placement["asset_ci_id"] = fresh
				placement["u_start"] = 20
				placement["u_height"] = 0.5
				placement["valid_from"] = time.Now().UTC()
				call(owner, "POST", "/cmdb/placements", placement, "height-mismatch", 0, 422)
				placement["height_exception_reason"] = "Explicit fixture rail adapter evidence"
				exceptionRow := call(owner, "POST", "/cmdb/placements", placement, "height-exception", 0, 201)["data"].(map[string]any)
				call(owner, "PATCH", "/cmdb/placements/"+exceptionRow["placement_id"].(string), map[string]any{"height_exception_reason": "", "valid_from": time.Now().UTC(), "evidence_ref": "fixture:clear-exception"}, "clear-required-exception", 1, 422)
				if _, e := pool.Exec(ctx, `INSERT INTO cmdb.rack_placement_period SELECT gen_random_uuid(),tenant_id,placement_id,rack_id,asset_id,fact_state,revision,60,u_height,mounting_face,rack_model_revision_id,asset_model_revision_id,rack_height_u,height_exception_reason,valid_from,valid_to,recorded_from,recorded_to,provenance FROM cmdb.rack_placement_period WHERE placement_id=$1 AND recorded_to IS NULL`, exceptionRow["placement_id"]); e == nil {
					t.Fatal("DB allowed out-of-rack interval")
				}
				filtered := call(owner, "GET", "/cmdb/assets?rack_id="+aid, nil, "", 0, 200)["items"].([]any)
				if len(filtered) != 3 {
					t.Fatalf("rack filter did not use current placements: %d", len(filtered))
				}
				rels := call(owner, "GET", "/cmdb/ci/"+fresh+"/relationships", nil, "", 0, 200)["items"].([]any)
				if len(rels) != 1 || rels[0].(map[string]any)["relationship_type"] != "mounted_at" {
					t.Fatal("relationship projection diverged")
				}
				smallRaw, _ := json.Marshal(spec)
				var smallSpec map[string]any
				_ = json.Unmarshal(smallRaw, &smallSpec)
				smallSpec["infrastructure"].(map[string]any)["rack_height_u"] = 1
				small := call(owner, "POST", "/cmdb/models/"+newModel+"/revisions", map[string]any{"variant_id": variant, "revision_label": "small-fixture", "initial_state": "candidate", "specification": smallSpec, "source_evidence": evidence}, "small-rack-revision", 0, 201)["data"].(map[string]any)
				smallPath := "/cmdb/models/" + newModel + "/revisions/" + small["model_revision_id"].(string)
				for _, action := range []string{"submit_review", "publish"} {
					call(owner, "GET", smallPath, nil, "", 0, 200)
					tag := lastETag
					call(owner, "POST", smallPath+"/transitions", map[string]any{"action": action, "confirmed": true, "approve_evidence": true}, "small-rack-"+action, tag, 200)
				}
				currentRack := call(owner, "GET", "/cmdb/assets/"+aid, nil, "", 0, 200)["data"].(map[string]any)
				call(owner, "POST", "/cmdb/assets/"+aid+"/model-binding", map[string]any{"model_revision_id": small["model_revision_id"]}, "shrink-occupied-rack", currentRack["revision"], 422)
				if call(owner, "GET", "/cmdb/racks/"+aid+"/geometry", nil, "", 0, 200)["data"].(map[string]any)["rack_height_u"] != float64(52) {
					t.Fatal("failed model binding changed rack capacity")
				}
				if _, e := pool.Exec(ctx, `UPDATE cmdb.rack_placement SET rack_id=$1 WHERE placement_id=$2`, device, pid); e == nil {
					t.Fatal("placement identity mutable")
				}
			})

			infra := detail["specification"].(map[string]any)["infrastructure"].(map[string]any)
			if infra["rack_height_u"] != float64(52) || infra["usable_depth_mm"] != nil {
				t.Fatal("52U geometry fabricated unknown dimensions")
			}
			if _, err := pool.Exec(ctx, `UPDATE cmdb.infrastructure_profile SET rack_height_u=54 WHERE model_revision_id=$1`, rev["model_revision_id"]); err == nil {
				t.Fatal("published geometry mutable")
			}
		}
		call(foreign, "GET", path, nil, "", 0, 404)
	}

	t.Run("observation receipts preserve authority and project isolation", func(t *testing.T) {
		host := call(owner, "POST", "/cmdb/assets", map[string]any{"display_name": "Observation host", "asset_type": "server", "fact_state": "planned", "provenance": []any{map[string]any{"source_system": "manual", "source_revision_id": "observation-host", "evidence_ref": "fixture:host", "observed_at": now, "received_at": now, "authority_policy_revision": authorityRevision}}}, "obs-host", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		item := map[string]any{"item_id": "software-1", "ci_id": host, "field_path": "software.installed", "value_state": "VALUE", "fact_state": "observed", "observed_at": now, "evidence_ref": "fixture:discovery", "value": map[string]any{"software_family": "os", "version": "fixture-os", "component_ci_id": nil}}
		batch := map[string]any{"source_system": "provision", "collector_id": "fixture-provision", "collector_version": "1", "observed_at": now, "source_revision_id": "discovery-1", "evidence_ref": "fixture:discovery", "items": []any{item}, "source_sequence": nil, "payload_hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "schema_version": "cmdb.observation.v1", "project_id": pr, "authority_policy_revision": authorityRevision}
		path := "/cmdb/observations/bulk"
		call(owner, "POST", path, batch, "obs-unregistered", 0, 403)
		producer := uuid.New()
		exec(`INSERT INTO cmdb.observation_producer(producer_id,tenant_id,actor_id,project_id,source_system,collector_id,field_paths) VALUES($1,$2,$3,$4,'provision','fixture-provision',ARRAY['software.installed','hardware.inventory'])`, producer, tenant, owner, pr)
		out := call(owner, "POST", path, batch, "obs-first", 0, 200)
		first := out["items"].([]any)[0].(map[string]any)
		if first["status"] != "candidate" || first["aggregate_revision"] != nil {
			t.Fatal("observation promoted into canonical facts")
		}
		if call(owner, "POST", path, batch, "obs-first", 0, 200)["batch_id"] != out["batch_id"] {
			t.Fatal("idempotency changed receipt")
		}
		if call(owner, "POST", path, batch, "obs-new-key", 0, 200)["batch_id"] != out["batch_id"] {
			t.Fatal("source replay duplicated assertions")
		}
		previousPolicy := authorityRevision
		authorityRevision = uuid.New()
		replayPolicy := call(owner, "POST", path, batch, "obs-first", 0, 200)
		authorityRevision = previousPolicy
		if replayPolicy["batch_id"] != out["batch_id"] {
			t.Fatal("policy change altered original receipt")
		}
		batch["payload_hash"] = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		conflict := call(owner, "POST", path, batch, "obs-conflict", 0, 200)["items"].([]any)[0].(map[string]any)
		if conflict["status"] != "conflict" || conflict["conflict_id"] == nil {
			t.Fatal("source conflict was not retained")
		}
		batch["source_revision_id"] = "discovery-older"
		item["observed_at"] = now.Add(-time.Hour)
		if call(owner, "POST", path, batch, "obs-history", 0, 200)["items"].([]any)[0].(map[string]any)["status"] != "historical" {
			t.Fatal("out of order assertion not historical")
		}
		batch["source_revision_id"] = "discovery-verified"
		item["fact_state"] = "verified"
		item["verification_evidence_ref"] = "fabricated:verification"
		if call(owner, "POST", path, batch, "obs-verified", 0, 200)["items"].([]any)[0].(map[string]any)["status"] != "rejected" {
			t.Fatal("self declared verified accepted")
		}
		item["fact_state"] = "observed"
		delete(item, "verification_evidence_ref")
		batch["authority_policy_revision"] = uuid.New()
		batch["source_revision_id"] = "wrong-policy"
		call(owner, "POST", path, batch, "obs-policy", 0, 409)
		batch["authority_policy_revision"] = authorityRevision
		batch["source_revision_id"] = "discovery-foreign"
		item["ci_id"] = id
		// The original host's assignment was closed earlier; registration never bypasses scope.
		call(owner, "POST", path, batch, "obs-wrong-ci", 0, 404)
		item["ci_id"] = host
		batch["source_system"] = "dcgm"
		call(owner, "POST", path, batch, "obs-source-impersonation", 0, 422)
		batch["source_system"] = "redfish"
		call(owner, "POST", path, batch, "obs-unregistered-compatible-source", 0, 403)
		batch["source_system"] = "provision"
		item["value"].(map[string]any)["extra_field"] = true
		call(owner, "POST", path, batch, "obs-malformed", 0, 422)
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) WHERE b.producer_id=$1`, producer).Scan(&count); err != nil || count != 4 {
			t.Fatalf("receipt count %d: %v", count, err)
		}
		proposed := uuid.New()
		inventory := map[string]any{"item_id": "gpu-1", "ci_id": proposed, "field_path": "hardware.inventory", "value_state": "VALUE", "fact_state": "observed", "observed_at": now, "evidence_ref": "fixture:gpu", "value": map[string]any{"component_type": "gpu", "parent_ci_id": host, "model_revision_id": nil, "slot_id": nil, "external_refs": []any{map[string]any{"provider": "nvidia", "entity_family": "gpu", "identifier_type": "gpu_uuid", "identifier_value": "GPU-" + uuid.NewString(), "provider_instance": nil, "scope_ci_id": nil, "generation": nil, "parent_external_ref_id": nil}}}}
		batch["items"] = []any{inventory}
		batch["source_revision_id"] = "gpu-inventory"
		if call(owner, "POST", path, batch, "obs-gpu", 0, 200)["items"].([]any)[0].(map[string]any)["status"] != "candidate" {
			t.Fatal("GPU inventory not retained as candidate")
		}
		call(owner, "GET", "/cmdb/ci/"+proposed.String(), nil, "", 0, 404)
		batch["items"] = []any{item}
		if _, err := pool.Exec(ctx, `UPDATE cmdb.fact_observation SET status='rejected' WHERE batch_id=$1`, out["batch_id"]); err == nil {
			t.Fatal("observation history mutable")
		}
		state := call(owner, "GET", "/cmdb/assets/"+host, nil, "", 0, 200)["data"].(map[string]any)
		if state["fact_state"] != "planned" || state["revision"] != float64(1) {
			t.Fatal("candidate overwrote planned facts")
		}
		exec(`UPDATE cmdb.observation_producer SET enabled=false WHERE producer_id=$1`, producer)
		delete(item["value"].(map[string]any), "extra_field")
		batch["source_revision_id"] = "discovery-1"
		batch["payload_hash"] = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		item["observed_at"] = now
		call(owner, "POST", path, batch, "obs-first", 0, 403)
	})

	// Type ownership and mutable configuration editing are enforced independently of the UI.
	typedModel := call(owner, "POST", "/cmdb/models", map[string]any{"manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "model_name": "Typed server", "model_type": "server", "catalog_scope": "tenant"}, "typed-model", 0, 201)["data"].(map[string]any)["model_id"].(string)
	call(owner, "POST", "/cmdb/models/"+typedModel+"/variants", map[string]any{"name": "wrong", "entity_scope": "switch_system"}, "typed-wrong-variant", 0, 422)
	typedVariant := call(owner, "POST", "/cmdb/models/"+typedModel+"/variants", map[string]any{"name": "server configuration", "entity_scope": "server_system"}, "typed-variant", 0, 201)["data"].(map[string]any)["variant_id"].(string)
	typedBody := map[string]any{"variant_id": typedVariant, "revision_label": "editable", "specification": map[string]any{"infrastructure": map[string]any{"schema_version": "cmdb.infrastructure.v1", "category": "switch"}}, "source_evidence": []any{map[string]any{"field_path": "specification.u_height", "source_url": "urn:keel:typed-fixture", "source_title": "Typed fixture", "source_revision": "1", "applicable_variant_id": typedVariant, "captured_at": now, "review_state": "draft"}}}
	call(owner, "POST", "/cmdb/models/"+typedModel+"/revisions", typedBody, "typed-wrong-profile", 0, 422)
	typedBody["specification"] = map[string]any{"u_height": 2}
	typedRevision := call(owner, "POST", "/cmdb/models/"+typedModel+"/revisions", typedBody, "typed-draft", 0, 201)["data"].(map[string]any)["model_revision_id"].(string)
	editPath := "/cmdb/models/" + typedModel + "/revisions/" + typedRevision
	call(owner, "GET", editPath, nil, "", 0, 200)
	oldTag := lastETag
	typedBody["specification"] = map[string]any{"u_height": 4}
	editedConfig := call(owner, "PUT", editPath, typedBody, "typed-edit", oldTag, 200)["data"].(map[string]any)
	if editedConfig["model_revision_id"] != typedRevision || editedConfig["specification"].(map[string]any)["u_height"] != float64(4) {
		t.Fatal("draft edit did not update exact revision")
	}
	call(owner, "PUT", editPath, typedBody, "typed-edit", oldTag, 200)
	call(owner, "PUT", editPath, typedBody, "typed-edit-stale", oldTag, 412)
	call(foreign, "PUT", editPath, typedBody, "typed-edit-foreign", oldTag, 404)
	exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, typedRevision, owner)
	call(owner, "GET", editPath, nil, "", 0, 200)
	call(owner, "PUT", editPath, typedBody, "typed-edit-published", lastETag, 409)
	if _, err := pool.Exec(ctx, `INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope,tenant_id) VALUES($1,$2,'wrong DB category','rack','tenant',$3)`, uuid.New(), typedModel, tenant); err == nil {
		t.Fatal("database accepted mismatched configuration")
	}
	t.Run("InventoryObservationReconciliation", func(t *testing.T) {
		collector := "manual-inventory-review"
		evidence := "urn:keel:test:inventory-review"
		register := map[string]any{"project_id": pr, "deployment_id": nil, "collector_id": collector, "approved_evidence_refs": []string{evidence}}
		call(owner, "POST", "/cmdb/observation-producers", register, "review-source", 0, 200)
		call(owner, "POST", "/cmdb/observation-producers", register, "review-source", 0, 200)
		call(foreign, "POST", "/cmdb/observation-producers", register, "review-source-foreign", 0, 403)
		call(owner, "GET", "/cmdb/observation-producers?project_id="+pr.String(), nil, "", 0, 200)
		assetBody := map[string]any{"display_name": "Reconciliation Host", "asset_type": "server", "fact_state": "planned", "provenance": []any{map[string]any{"source_system": "manual", "source_revision_id": "review-plan", "evidence_ref": evidence, "observed_at": now, "received_at": now, "authority_policy_revision": authorityRevision}}}
		host := call(owner, "POST", "/cmdb/assets", assetBody, "review-host", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		physical := uuid.New()
		gpuUUID := "GPU-" + uuid.New().String()
		at := time.Now().UTC().Add(-time.Hour)
		identityKey := func(kind, value string, scope any, generation any, instance any) map[string]any {
			return map[string]any{"provider": "manual", "provider_instance": instance, "entity_family": "gpu", "identifier_type": kind, "identifier_value": value, "scope_ci_id": scope, "generation": generation, "parent_external_ref_id": nil}
		}
		refs := []any{identityKey("gpu_uuid", gpuUUID, nil, nil, nil), identityKey("pci_bdf", "0000:41:00.0", host, "boot1", nil), identityKey("dcgm_entity_id", "0", host, "engine1", "hostengine-a")}
		batch := func(proposed uuid.UUID, stamp time.Time, refs []any, source string) map[string]any {
			return map[string]any{"source_system": "manual", "collector_id": collector, "collector_version": "test1", "observed_at": stamp, "source_revision_id": source, "source_sequence": nil, "evidence_ref": evidence, "payload_hash": strings.Repeat("b", 64), "schema_version": "cmdb.observation.v1", "project_id": pr, "deployment_id": nil, "authority_policy_revision": authorityRevision, "items": []any{map[string]any{"item_id": "gpu", "ci_id": proposed, "field_path": "hardware.inventory", "value_state": "VALUE", "fact_state": "observed", "observed_at": stamp, "evidence_ref": evidence, "value": map[string]any{"component_type": "gpu", "parent_ci_id": host, "model_revision_id": nil, "slot_id": nil, "external_refs": refs}}}}
		}
		gpuModel := call(owner, "POST", "/cmdb/models", map[string]any{"manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "model_type": "gpu", "model_name": "Reviewed GPU", "catalog_scope": "tenant"}, "review-gpu-model", 0, 201)["data"].(map[string]any)["model_id"].(string)
		gpuVariant := call(owner, "POST", "/cmdb/models/"+gpuModel+"/variants", map[string]any{"name": "SXM", "entity_scope": "gpu_component"}, "review-gpu-variant", 0, 201)["data"].(map[string]any)["variant_id"]
		gpuRevision := call(owner, "POST", "/cmdb/models/"+gpuModel+"/revisions", map[string]any{"revision_label": "R1", "variant_id": gpuVariant, "specification": map[string]any{"gpu_form_factor": "sxm"}, "source_evidence": []any{map[string]any{"field_path": "specification.gpu_form_factor", "source_url": evidence, "source_title": "Reviewed GPU specification", "source_revision": "R1", "applicable_variant_id": gpuVariant, "captured_at": now, "review_state": "approved"}}}, "review-gpu-revision", 0, 201)["data"].(map[string]any)["model_revision_id"].(string)
		gpuRevisionPath := "/cmdb/models/" + gpuModel + "/revisions/" + gpuRevision
		call(owner, "GET", gpuRevisionPath, nil, "", 0, 200)
		call(owner, "POST", gpuRevisionPath+"/transitions", publish, "review-gpu-publish", lastETag, 200)
		first := batch(physical, at, refs, "review1")
		first["items"].([]any)[0].(map[string]any)["value"].(map[string]any)["model_revision_id"] = gpuRevision
		obs := call(owner, "POST", "/cmdb/observations/bulk", first, "review-observation", 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
		pending := call(owner, "GET", "/cmdb/assets/"+host+"/observations", nil, "", 0, 200)["items"].([]any)
		if len(pending) != 1 || pending[0].(map[string]any)["resolution"] != "pending" {
			t.Fatal("observation projection")
		}
		conflicts := call(owner, "GET", "/cmdb/identity/conflicts?asset_id="+host, nil, "", 0, 200)["items"].([]any)
		if len(conflicts) != 1 {
			t.Fatal("missing candidate")
		}
		decision := map[string]any{"decision": "separate_ci", "reason": "Physical label and collection evidence reviewed", "evidence_refs": []string{evidence}}
		path := "/cmdb/identity/conflicts/" + obs + "/decision"
		call(peer, "POST", path, decision, "review-peer", 1, 404) // pending creator scope remains private
		call(owner, "POST", path, decision, "review-accept", 1, 200)
		call(owner, "POST", path, decision, "review-accept", 1, 200)
		call(owner, "POST", path, decision, "review-accept-again", 1, 412)
		inventory := call(owner, "GET", "/cmdb/assets/"+host+"/components", nil, "", 0, 200)["items"].([]any)
		if len(inventory) != 1 || inventory[0].(map[string]any)["ci_id"] != physical.String() || inventory[0].(map[string]any)["fact_state"] != "observed" {
			t.Fatal("physical inventory missing or fabricated verification")
		}
		lookup := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=gpu_uuid&value="+gpuUUID, nil, "", 0, 200)
		if lookup["outcome"] != "MATCHED" || lookup["gpu"].(map[string]any)["host_ci_id"] != host {
			t.Fatal("GPU Host lookup")
		}
		if lookup["gpu"].(map[string]any)["model_revision_id"] != gpuRevision {
			t.Fatal("reviewed GPU lost its exact published model revision")
		}
		before := time.Now().UTC()
		refs[2] = identityKey("dcgm_entity_id", "0", host, "engine2", "hostengine-b")
		second := call(owner, "POST", "/cmdb/observations/bulk", batch(uuid.New(), at.Add(20*time.Minute), refs, "review2"), "review-observation2", 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
		secondPath := "/cmdb/identity/conflicts/" + second + "/decision"
		call(owner, "POST", secondPath, decision, "review-duplicate-uuid", 1, 409)
		same := map[string]any{"decision": "same_ci", "target_ci_id": physical, "reason": "Confirmed same physical GPU after hostengine restart", "evidence_refs": []string{evidence}}
		call(owner, "POST", secondPath, same, "review-same", 1, 200)
		lookup = call(owner, "GET", "/cmdb/identity/lookup?identifier_type=gpu_uuid&value="+gpuUUID, nil, "", 0, 200)
		if lookup["matched_ci"].(map[string]any)["ci_id"] != physical.String() {
			t.Fatal("restart changed GPU identity")
		}
		if lookup["gpu"].(map[string]any)["model_revision_id"] != gpuRevision {
			t.Fatal("unknown model in later observation erased the reviewed model revision")
		}
		var oldCurrent int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.external_ref WHERE ci_id=$1 AND identifier_type='dcgm_entity_id' AND generation='engine1' AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()`, physical).Scan(&oldCurrent); e != nil {
			t.Fatal(e)
		}
		if oldCurrent != 0 {
			t.Fatal("obsolete runtime epoch remains current")
		}
		var historicalAlias int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.external_ref WHERE ci_id=$1 AND identifier_type='dcgm_entity_id' AND generation='engine1' AND tstzrange(valid_from,valid_to,'[)') @> $2::timestamptz AND tstzrange(recorded_from,recorded_to,'[)') @> $3::timestamptz`, physical, at.Add(30*time.Minute), before).Scan(&historicalAlias); e != nil {
			t.Fatal(e)
		}
		if historicalAlias != 1 {
			t.Fatal("runtime reconciliation erased prior knowledge")
		}

		history := call(owner, "GET", "/cmdb/assets/"+host+"/components?valid_at="+at.Add(30*time.Minute).Format(time.RFC3339Nano)+"&known_at="+before.Format(time.RFC3339Nano), nil, "", 0, 200)["items"].([]any)
		if len(history) != 1 {
			t.Fatal("lost bitemporal prior knowledge")
		}
		stale := call(owner, "POST", "/cmdb/observations/bulk", batch(uuid.New(), at.Add(10*time.Minute), refs, "review-stale"), "review-stale", 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
		call(owner, "POST", "/cmdb/identity/conflicts/"+stale+"/decision", same, "review-stale-decision", 1, 409)
		var events, receipts int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM integration.outbox_event WHERE aggregate_ci_id=$1`, physical).Scan(&events); e != nil {
			t.Fatal(e)
		}
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.identity_decision WHERE target_ci_id=$1`, physical).Scan(&receipts); e != nil {
			t.Fatal(e)
		}
		if events != 2 || receipts != 2 {
			t.Fatalf("atomic reconciliation/outbox: %d %d", events, receipts)
		}
		unknownBatch := batch(physical, at.Add(35*time.Minute), refs, "review-unknown")
		unknownItem := unknownBatch["items"].([]any)[0].(map[string]any)
		unknownItem["value_state"] = "UNKNOWN"
		unknownItem["value"] = nil
		unknownID := call(owner, "POST", "/cmdb/observations/bulk", unknownBatch, "review-unknown", 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"]
		unknownPage := call(owner, "GET", "/cmdb/assets/"+host+"/observations", nil, "", 0, 200)["items"].([]any)
		foundUnknown := false
		for _, entry := range unknownPage {
			o := entry.(map[string]any)
			if o["observation_id"] == unknownID {
				foundUnknown = true
				if o["inventory"] != nil || o["conflict_id"] != nil {
					t.Fatal("unknown observation fabricated an inventory candidate")
				}
			}
		}
		if !foundUnknown {
			t.Fatal("unknown physical observation missing from Host evidence")
		}
		if len(call(owner, "GET", "/cmdb/assets/"+host+"/components", nil, "", 0, 200)["items"].([]any)) != 1 {
			t.Fatal("unknown observation removed physical inventory")
		}
		// Contradictory GPU UUID cannot be joined through a matching runtime alias.
		badRefs := []any{identityKey("gpu_uuid", "GPU-"+uuid.New().String(), nil, nil, nil), refs[1]}
		bad := call(owner, "POST", "/cmdb/observations/bulk", batch(uuid.New(), at.Add(40*time.Minute), badRefs, "review-bad"), "review-bad", 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
		call(owner, "POST", "/cmdb/identity/conflicts/"+bad+"/decision", same, "review-bad-decision", 1, 409)
		call(owner, "POST", "/cmdb/identity/conflicts/"+bad+"/decision", map[string]any{"decision": "reject_candidate", "reason": "Contradictory GPU UUID", "evidence_refs": []string{evidence}}, "review-reject", 1, 200)
		secondary := call(owner, "POST", "/cmdb/observations/bulk", batch(uuid.New(), at.Add(45*time.Minute), []any{identityKey("serial_number", "BOARD-SERIAL-SECONDARY", host, nil, nil)}, "review-secondary"), "review-secondary", 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
		call(owner, "POST", "/cmdb/identity/conflicts/"+secondary+"/decision", decision, "review-secondary-accept", 1, 200)
		t.Run("ExpectedRealization", func(t *testing.T) {
			body := map[string]any{"variant_id": variant, "revision_label": "Realization R1", "specification": map[string]any{"u_height": 2}, "component_templates": []any{map[string]any{"template_path": "gpu", "component_type": "gpu", "model_revision_id": gpuRevision, "quantity": 1}}, "source_evidence": []any{
				map[string]any{"field_path": "specification.u_height", "source_url": evidence, "source_title": "Reviewed chassis", "applicable_variant_id": variant, "source_revision": "R1", "captured_at": now, "review_state": "approved"},
				map[string]any{"field_path": "component_templates.gpu", "source_url": evidence, "source_title": "Reviewed BOM", "applicable_variant_id": variant, "source_revision": "R1", "captured_at": now, "review_state": "approved"}}}
			rid := call(owner, "POST", "/cmdb/models/"+modelID+"/revisions", body, "real-model-rev", 0, 201)["data"].(map[string]any)["model_revision_id"].(string)
			rpath := "/cmdb/models/" + modelID + "/revisions/" + rid
			call(owner, "GET", rpath, nil, "", 0, 200)
			call(owner, "POST", rpath+"/transitions", publish, "real-model-publish", lastETag, 200)
			bound := call(owner, "POST", "/cmdb/assets/"+host+"/model-binding", map[string]any{"model_revision_id": rid}, "real-binding", 1, 200)["data"].(map[string]any)
			base := "/cmdb/assets/" + host
			expected := call(owner, "GET", base+"/component-expectations", nil, "", 0, 200)["items"].([]any)[0].(map[string]any)
			if expected["quantity"] != float64(1) || expected["realized_count"] != float64(0) {
				t.Fatal("expected count must not imply physical inventory")
			}
			input := map[string]any{"expectation_id": expected["expectation_id"], "component_id": physical, "reason": "BOM and physical identity reviewed", "evidence_ref": evidence}
			call(foreign, "POST", base+"/component-realizations", input, "real-foreign", 2, 404)
			link := call(owner, "POST", base+"/component-realizations", input, "real-create", 2, 201)["data"].(map[string]any)
			call(owner, "POST", base+"/component-realizations", input, "real-create", 2, 201)
			call(owner, "POST", base+"/component-realizations", input, "real-stale", 2, 412)
			call(owner, "POST", base+"/component-realizations", input, "real-full", 3, 409)
			linkedAt := time.Now().UTC().Format(time.RFC3339Nano)
			linked := call(owner, "GET", base+"/component-expectations", nil, "", 0, 200)["items"].([]any)[0].(map[string]any)
			if linked["realized_count"] != float64(1) || linked["unlinked_count"] != float64(0) {
				t.Fatal("realization comparison mismatch")
			}
			closePath := base + "/component-realizations/" + link["realization_id"].(string) + "/close"
			closeBody := map[string]any{"reason": "Association corrected, hardware remains", "evidence_ref": evidence}
			call(owner, "POST", closePath, closeBody, "real-close", 3, 200)
			call(owner, "POST", closePath, closeBody, "real-close", 3, 200)
			if len(call(owner, "GET", base+"/component-realizations", nil, "", 0, 200)["items"].([]any)) != 0 {
				t.Fatal("closed link still current")
			}
			if len(call(owner, "GET", base+"/component-realizations?valid_at="+linkedAt+"&known_at="+linkedAt, nil, "", 0, 200)["items"].([]any)) != 1 {
				t.Fatal("closing erased historical link")
			}
			call(owner, "POST", base+"/component-realizations", input, "real-reconnect", 4, 201)
			// Backdated rebinding withdraws the old association, preserving what was known before correction.
			call(owner, "POST", base+"/model-binding", map[string]any{"model_revision_id": rid, "effective_at": bound["effective_at"]}, "real-rebind", 5, 200)
			if len(call(owner, "GET", base+"/component-realizations", nil, "", 0, 200)["items"].([]any)) != 0 {
				t.Fatal("rebind carried old realization into new expectation")
			}
			if len(call(owner, "GET", base+"/component-realizations?valid_at="+linkedAt+"&known_at="+linkedAt, nil, "", 0, 200)["items"].([]any)) != 1 {
				t.Fatal("rebind erased prior knowledge")
			}
			if len(call(owner, "GET", base+"/components", nil, "", 0, 200)["items"].([]any)) != 2 {
				t.Fatal("closing realization deleted hardware")
			}
			slotBody := map[string]any{"slot_name": "GPU slot 1", "slot_type": "SXM", "supported_component_types": []string{"gpu"}, "evidence_ref": evidence}
			slot := call(owner, "POST", base+"/slots", slotBody, "slot-create", 6, 201)["data"].(map[string]any)
			installBody := map[string]any{"slot_ci_id": slot["ci_id"], "component_ci_id": physical, "fact_state": "observed", "source_ref": evidence}
			installed := call(owner, "POST", base+"/component-installations", installBody, "install", 7, 201)["data"].(map[string]any)
			call(owner, "POST", base+"/component-installations", installBody, "install", 7, 201)
			installedAt := time.Now().UTC().Format(time.RFC3339Nano)
			var replacement uuid.UUID
			if e := pool.QueryRow(ctx, `SELECT ci_id FROM cmdb.hardware_component_period WHERE root_asset_id=$1 AND ci_id<>$2 AND recorded_to IS NULL AND valid_to IS NULL`, host, physical).Scan(&replacement); e != nil {
				t.Fatal(e)
			}
			installBody["component_ci_id"] = replacement
			call(owner, "POST", base+"/component-installations", installBody, "occupied", 8, 409)
			installBody["replaces_component_ci_id"] = physical
			replaced := call(owner, "POST", base+"/component-installations", installBody, "replace", 8, 201)["data"].(map[string]any)
			old := call(owner, "GET", base+"/component-installations?valid_at="+installedAt+"&known_at="+installedAt, nil, "", 0, 200)["items"].([]any)
			if len(old) != 1 || old[0].(map[string]any)["installation_id"] != installed["installation_id"] {
				t.Fatal("replacement lost historical installation")
			}
			current := call(owner, "GET", base+"/component-installations", nil, "", 0, 200)["items"].([]any)
			if len(current) != 1 || current[0].(map[string]any)["component_id"] != replacement.String() {
				t.Fatal("replacement not current")
			}
			call(owner, "POST", base+"/component-installations/"+replaced["installation_id"].(string)+"/close", closeBody, "remove", 9, 200)
			if len(call(owner, "GET", base+"/component-installations", nil, "", 0, 200)["items"].([]any)) != 0 {
				t.Fatal("removed installation remains current")
			}
			if len(call(owner, "GET", base+"/components", nil, "", 0, 200)["items"].([]any)) != 2 {
				t.Fatal("removal deleted physical identity")
			}
			slotBody["slot_name"] = "Nested GPU position"
			slotBody["parent_ci_id"] = physical
			nestedSlot := call(owner, "POST", base+"/slots", slotBody, "nested-slot", 10, 201)["data"].(map[string]any)
			delete(installBody, "replaces_component_ci_id")
			installBody["slot_ci_id"] = nestedSlot["ci_id"]
			call(owner, "POST", base+"/component-installations", installBody, "nested-install", 11, 201)
			slotBody["slot_name"] = "Cycle attempt position"
			slotBody["parent_ci_id"] = replacement
			cycleSlot := call(owner, "POST", base+"/slots", slotBody, "cycle-slot", 12, 201)["data"].(map[string]any)
			installBody["slot_ci_id"] = cycleSlot["ci_id"]
			installBody["component_ci_id"] = physical
			call(owner, "POST", base+"/component-installations", installBody, "cycle-install", 13, 409)
			call(foreign, "GET", base+"/slots", nil, "", 0, 404)
			call(owner, "GET", "/cmdb/ci/"+nestedSlot["ci_id"].(string), nil, "", 0, 200)

		})

		t.Run("HardwareRelationshipEvidenceAndHistory", func(t *testing.T) {
			source := "manual-relation-review"
			call(owner, "POST", "/cmdb/observation-producers", map[string]any{"project_id": pr, "deployment_id": nil, "collector_id": source, "approved_evidence_refs": []string{evidence}, "field_paths": []string{"topology.relationship"}}, "rel-source", 0, 200)
			// Physical endpoints are created through the inventory identity review API.
			createGPU := func(key, kind, root string) uuid.UUID {
				id := uuid.New()
				input := batch(id, at, []any{identityKey("gpu_uuid", "GPU-"+uuid.New().String(), nil, nil, nil)}, key)
				value := input["items"].([]any)[0].(map[string]any)["value"].(map[string]any)
				value["component_type"] = kind
				value["parent_ci_id"] = root
				if kind != "gpu" {
					ref := identityKey("serial_number", key, nil, nil, nil)
					ref["entity_family"] = kind
					value["external_refs"] = []any{ref}
				}

				obs := call(owner, "POST", "/cmdb/observations/bulk", input, "relation-"+key, 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
				call(owner, "GET", "/cmdb/assets/"+host, nil, "", 0, 200)
				call(owner, "POST", "/cmdb/identity/conflicts/"+obs+"/decision", map[string]any{"decision": "separate_ci", "reason": "Captured physical endpoint", "evidence_refs": []string{evidence}}, key+"-review", 1, 200)
				return id
			}
			peer, other := createGPU("rel-peer", "gpu", host), createGPU("rel-other", "gpu", host)

			hca := createGPU("rel-hca", "hca", host)
			nvswitch := createGPU("rel-nvswitch", "nvswitch", host)
			hostBody := map[string]any{"display_name": "NVLink peer host", "asset_type": "server", "fact_state": "planned", "provenance": assetBody["provenance"]}
			peerHost := call(owner, "POST", "/cmdb/assets", hostBody, "rel-peer-host", 0, 201)["data"].(map[string]any)["ci_id"].(string)
			remote := createGPU("rel-remote-gpu", "gpu", peerHost)
			t.Run("NetworkEndpointIdentityAndHistory", func(t *testing.T) {
				base := "/cmdb/assets/" + host
				stamp := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Microsecond)
				record := func(method, path, key string, body map[string]any, status int) map[string]any {
					rev := call(owner, "GET", base, nil, "", 0, 200)["data"].(map[string]any)["revision"]
					return call(owner, method, path, body, key, rev, status)
				}
				port := map[string]any{"name": "IB1", "component_id": hca, "port_kind": "infiniband", "supported_speed_bps": []int64{400000000000}, "ib_port_guid": "0x1122334455667788", "fact_state": "observed", "valid_from": stamp, "evidence_ref": evidence}
				created := record("POST", base+"/ports", "endpoint-port", port, 201)["data"].(map[string]any)
				portID := created["ci_id"].(string)
				if created["ib_port_guid"] != "1122334455667788" || created["oper_speed_bps"] != nil || created["configured_speed_bps"] != nil {
					t.Fatal("GUID or speed semantics incorrect")
				}
				guid := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=ib_port_guid&entity_family=port&value=1122334455667788&scope_ci_id="+hca.String(), nil, "", 0, 200)
				if guid["matched_ci"].(map[string]any)["ci_id"] != portID {
					t.Fatal("IB port alias did not resolve")
				}
				call(foreign, "GET", "/cmdb/ci/"+portID, nil, "", 0, 404)
				port["name"] = "IB2"
				record("POST", base+"/ports", "endpoint-duplicate-guid", port, 409)
				port["ib_port_guid"] = nil
				port["component_id"] = physical
				record("POST", base+"/ports", "endpoint-gpu-owner", port, 422)
				port["component_id"] = hca
				port["name"] = "IB1"
				port["ib_port_guid"] = "1122334455667788"
				iface := map[string]any{"name": "ib0", "component_id": hca, "interface_kind": "physical", "network_purpose": "compute", "mac_address": "02:11:22:33:44:55", "port_id": portID, "fact_state": "observed", "valid_from": stamp, "evidence_ref": evidence}
				nic := record("POST", base+"/interfaces", "endpoint-interface", iface, 201)["data"].(map[string]any)
				ifaceID := nic["ci_id"].(string)
				search := call(owner, "GET", "/cmdb/search?q=02-11-22-33-44-55", nil, "", 0, 200)["items"].([]any)
				if len(search) != 1 || search[0].(map[string]any)["ci_id"] != ifaceID {
					t.Fatal("search did not find exact interface MAC")
				}
				hosts := call(owner, "GET", "/cmdb/assets?q=02-11-22-33-44-55", nil, "", 0, 200)["items"].([]any)
				if len(hosts) != 1 || hosts[0].(map[string]any)["ci_id"] != host {
					t.Fatal("interface MAC did not resolve owning asset")
				}
				if len(call(foreign, "GET", "/cmdb/search?q=02-11-22-33-44-55", nil, "", 0, 200)["items"].([]any)) != 0 {
					t.Fatal("search leaked tenant identity")
				}

				iface["name"] = "wrong-parent"
				iface["component_id"] = nil
				record("POST", base+"/interfaces", "endpoint-mapping-mismatch", iface, 422)
				iface["component_id"] = hca
				iface["name"] = "ib0"
				known := time.Now().UTC()
				iface["name"] = "ib-renamed"
				iface["valid_from"] = stamp.Add(time.Minute)
				iface["mac_address"] = "02:11:22:33:44:66"
				renamed := record("PUT", base+"/interfaces/"+ifaceID, "endpoint-correct", iface, 200)["data"].(map[string]any)
				if renamed["ci_id"] != ifaceID || renamed["mac_address"] != "02:11:22:33:44:66" {
					t.Fatal("interface correction changed identity")
				}
				prior := call(owner, "GET", base+"/interfaces?valid_at="+url.QueryEscape(stamp.Add(30*time.Second).Format(time.RFC3339Nano))+"&known_at="+url.QueryEscape(known.Format(time.RFC3339Nano)), nil, "", 0, 200)["items"].([]any)
				if len(prior) != 1 || prior[0].(map[string]any)["name"] != "ib0" {
					t.Fatal("interface history lost")
				}
				relationships := call(owner, "GET", "/cmdb/ci/"+hca.String()+"/relationships", nil, "", 0, 200)["items"].([]any)
				found := false
				for _, raw := range relationships {
					r := raw.(map[string]any)
					if r["relationship_type"] == "hca_port" && r["to_ci_id"] == portID {
						found = true
					}
				}
				if !found {
					t.Fatal("HCA port engineering relation missing")
				}
				t.Run("UnknownPortGUIDEnrichment", func(t *testing.T) {
					port["name"] = "IB3"
					port["ib_port_guid"] = nil
					unknown := record("POST", base+"/ports", "endpoint-unknown-guid", port, 201)["data"].(map[string]any)
					id := unknown["ci_id"].(string)
					known := time.Now().UTC()
					port["ib_port_guid"] = "1122334455667700"
					port["valid_from"] = stamp.Add(time.Minute)
					enriched := record("PUT", base+"/ports/"+id, "endpoint-enrich-guid", port, 200)["data"].(map[string]any)
					if enriched["ci_id"] != id || enriched["ib_port_guid"] != "1122334455667700" {
						t.Fatal("unknown GUID enrichment replaced physical identity")
					}
					page := call(owner, "GET", base+"/ports?valid_at="+url.QueryEscape(stamp.Add(30*time.Second).Format(time.RFC3339Nano))+"&known_at="+url.QueryEscape(known.Format(time.RFC3339Nano)), nil, "", 0, 200)["items"].([]any)
					for _, raw := range page {
						v := raw.(map[string]any)
						if v["ci_id"] == id && v["ib_port_guid"] != nil {
							t.Fatal("later GUID leaked into historical knowledge")
						}
					}
					port["valid_from"] = stamp
				})

				t.Run("PhysicalConnectionLifecycle", func(t *testing.T) {
					port["name"] = "IB2"
					port["ib_port_guid"] = "1122334455667799"
					secondPort := record("POST", base+"/ports", "connection-port-b", port, 201)["data"].(map[string]any)["ci_id"].(string)
					start := stamp.Add(2 * time.Minute)
					input := map[string]any{"connection_type": "physical", "a_termination_point_ci_id": ifaceID, "z_termination_point_ci_id": secondPort, "fact_state": "observed", "valid_from": start, "source_ref": evidence}
					link := call(owner, "POST", "/cmdb/connections", input, "connection-create", 0, 201)["data"].(map[string]any)
					id := link["connection_id"].(string)
					if link["verification_state"] != "unverified" || link["physical_port_a_id"] != portID {
						t.Fatal("connection invented verification or lost mapped physical port")
					}
					replay := call(owner, "POST", "/cmdb/connections", input, "connection-create", 0, 201)["data"].(map[string]any)
					if replay["connection_id"] != id {
						t.Fatal("connection replay duplicated identity")
					}
					call(owner, "POST", "/cmdb/connections", input, "connection-conflict", 0, 409)
					call(foreign, "POST", "/cmdb/connections", input, "connection-foreign", 0, 404)
					call(owner, "GET", "/cmdb/ci/"+id, nil, "", 0, 200)
					page := call(owner, "GET", "/cmdb/termination-points/"+portID+"/connections", nil, "", 0, 200)["items"].([]any)
					if len(page) != 1 {
						t.Fatal("mapped port connection query missing")
					}
					input["fact_state"] = "planned"
					call(owner, "POST", "/cmdb/connections", input, "connection-planned", 0, 201)
					iface["valid_from"] = start.Add(time.Second)
					iface["port_id"] = nil
					record("PUT", base+"/interfaces/"+ifaceID, "connection-remap-blocked", iface, 422)
					iface["port_id"] = portID
					known := time.Now().UTC()
					end := start.Add(time.Minute)
					close := map[string]any{"valid_to": end, "evidence_ref": evidence}
					call(owner, "POST", "/cmdb/connections/"+id+"/close", close, "connection-close-stale", 2, 412)
					call(owner, "POST", "/cmdb/connections/"+id+"/close", close, "connection-close", 1, 200)
					call(owner, "POST", "/cmdb/connections/"+id+"/close", close, "connection-close", 1, 200)
					current := call(owner, "GET", "/cmdb/connections?asset_id="+host+"&fact_state=observed", nil, "", 0, 200)["items"].([]any)
					if len(current) != 0 {
						t.Fatal("ended connection still current")
					}
					past := call(owner, "GET", "/cmdb/connections?asset_id="+host+"&fact_state=observed&valid_at="+url.QueryEscape(start.Add(time.Second).Format(time.RFC3339Nano))+"&known_at="+url.QueryEscape(known.Format(time.RFC3339Nano)), nil, "", 0, 200)["items"].([]any)
					if len(past) != 1 || past[0].(map[string]any)["connection_id"] != id {
						t.Fatal("connection history not preserved")
					}
					input["fact_state"] = "observed"
					input["valid_from"] = end
					call(owner, "POST", "/cmdb/connections", input, "connection-port-reuse", 0, 201)
					call(foreign, "GET", "/cmdb/ci/"+id, nil, "", 0, 404)
				})

				iface["name"] = "planned-bmc"
				iface["component_id"] = nil
				iface["mac_address"] = nil
				iface["port_id"] = nil
				iface["fact_state"] = "planned"
				record("POST", base+"/interfaces", "endpoint-planned", iface, 201)
				if _, e := pool.Exec(ctx, `UPDATE cmdb.termination_point SET component_id=$2 WHERE ci_id=$1`, portID, physical); e == nil {
					t.Fatal("mutable physical port identity")
				}
			})

			start := time.Now().UTC().Add(-10 * time.Minute)
			send := func(from, to uuid.UUID, kind string, begin time.Time, end *time.Time, observed time.Time, key string, bandwidth ...int) string {
				direction, tech := "directed", "pcie"
				if kind == "nvlink_connected_to" {
					direction, tech = "bidirectional", "nvlink"
				}
				input := map[string]any{"source_system": "manual", "collector_id": source, "collector_version": "capture.v1", "observed_at": observed, "source_revision_id": key, "source_sequence": nil, "evidence_ref": evidence, "payload_hash": strings.Repeat("e", 64), "schema_version": "cmdb.observation.v1", "project_id": pr, "deployment_id": nil, "authority_policy_revision": authorityRevision, "items": []any{map[string]any{"item_id": key, "ci_id": from, "field_path": "topology.relationship", "value_state": "VALUE", "fact_state": "observed", "observed_at": observed, "evidence_ref": evidence, "value": map[string]any{"from_ci_id": from, "to_ci_id": to, "relation_type": kind, "direction": direction, "technology": tech, "bandwidth_bps": nil, "valid_from": begin, "valid_to": end}}}}
				if len(bandwidth) > 0 {
					input["items"].([]any)[0].(map[string]any)["value"].(map[string]any)["bandwidth_bps"] = bandwidth[0]
				}
				return call(owner, "POST", "/cmdb/observations/bulk", input, key, 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
			}
			review := func(from uuid.UUID, obs, key string, status int) {
				rev := call(owner, "GET", "/cmdb/ci/"+from.String(), nil, "", 0, 200)["data"].(map[string]any)["revision"]
				call(owner, "POST", "/cmdb/ci/"+from.String()+"/relation-observations/"+obs+"/review", map[string]any{"decision": "accept", "reason": "Captured topology reviewed", "evidence_ref": evidence}, key, rev, status)
			}
			first := send(physical, peer, "pcie_parent", start, nil, start, "rel-first")
			review(physical, first, "rel-review-first", 200)

			// Replay is checked before optimistic concurrency and does not create a second fact/event.
			var receiptRevision any
			original := call(owner, "GET", "/cmdb/ci/"+physical.String(), nil, "", 0, 200)["data"].(map[string]any)["revision"].(float64)
			receiptRevision = original - 1
			call(owner, "POST", "/cmdb/ci/"+physical.String()+"/relation-observations/"+first+"/review", map[string]any{"decision": "accept", "reason": "Captured topology reviewed", "evidence_ref": evidence}, "rel-review-first", receiptRevision, 200)
			known := time.Now().UTC()
			page := call(owner, "GET", "/cmdb/ci/"+physical.String()+"/relationships", nil, "", 0, 200)
			var relationID string
			for _, raw := range page["items"].([]any) {
				v := raw.(map[string]any)
				if v["relationship_type"] == "pcie_parent" {
					relationID = v["relationship_id"].(string)
				}
			}
			if relationID == "" {
				t.Fatal("review did not publish typed relation")
			}
			lookupFacts := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=gpu_uuid&value="+gpuUUID, nil, "", 0, 200)["gpu"].(map[string]any)["relationships"].([]any)
			lookupEdge := false
			for _, edge := range lookupFacts {
				if edge.(map[string]any)["relationship_id"] == relationID {
					lookupEdge = true
				}
			}
			if !lookupEdge {
				t.Fatal("GPU identity projection diverges from relationship facts")
			}

			review(physical, send(physical, other, "pcie_parent", start, nil, start.Add(time.Second), "rel-second-parent"), "rel-second-parent-review", 409)
			review(peer, send(peer, physical, "pcie_parent", start, nil, start, "rel-cycle"), "rel-cycle-review", 422)
			review(physical, send(physical, physical, "pcie_parent", start, nil, start, "rel-self"), "rel-self-review", 422)
			review(physical, send(physical, remote, "pcie_parent", start, nil, start, "rel-cross-host"), "rel-cross-host-review", 422)
			review(physical, send(physical, hca, "nvlink_connected_to", start, nil, start, "rel-invalid-type"), "rel-invalid-type-review", 422)
			review(physical, send(physical, nvswitch, "nvlink_connected_to", start, nil, start, "rel-nvswitch"), "rel-nvswitch-review", 200)
			review(physical, send(physical, remote, "nvlink_connected_to", start, nil, start, "rel-cross-host-nv"), "rel-cross-host-nv-review", 200)
			// NVLink allows multiple distinct peers and canonicalizes reversed endpoints.
			review(physical, send(physical, peer, "nvlink_connected_to", start, nil, start, "rel-nv1"), "rel-nv1-review", 200)
			review(physical, send(physical, other, "nvlink_connected_to", start, nil, start, "rel-nv2"), "rel-nv2-review", 200)
			review(peer, send(peer, physical, "nvlink_connected_to", start, nil, start, "rel-nv-reverse"), "rel-nv-reverse-review", 409)
			end := start.Add(time.Minute)
			review(physical, send(physical, peer, "pcie_parent", start, &end, end, "rel-close-mutation", 1000), "rel-close-mutation-review", 409)
			review(physical, send(physical, peer, "pcie_parent", start, &end, end, "rel-close"), "rel-close-review", 200)
			live := call(owner, "GET", "/cmdb/ci/"+physical.String()+"/relationships", nil, "", 0, 200)
			for _, raw := range live["items"].([]any) {
				if raw.(map[string]any)["relationship_type"] == "pcie_parent" {
					t.Fatal("closed edge remains current")
				}
			}
			historical := call(owner, "GET", "/cmdb/ci/"+physical.String()+"/relationships?valid_at="+url.QueryEscape(start.Add(30*time.Second).Format(time.RFC3339Nano))+"&known_at="+url.QueryEscape(known.Format(time.RFC3339Nano)), nil, "", 0, 200)
			found := false
			for _, raw := range historical["items"].([]any) {
				if raw.(map[string]any)["relationship_id"] == relationID {
					found = true
				}
			}
			if !found {
				t.Fatal("relationship identity/history lost")
			}
			review(physical, send(physical, other, "pcie_parent", end, nil, end.Add(time.Second), "rel-reparent"), "rel-reparent-review", 200)
			review(physical, send(physical, peer, "pcie_parent", start, nil, start, "rel-stale"), "rel-stale-review", 409)
			call(foreign, "GET", "/cmdb/ci/"+physical.String()+"/relation-observations", nil, "", 0, 404)
			if _, e := pool.Exec(ctx, `UPDATE cmdb.hardware_relation SET to_ci_id=$2 WHERE relationship_id=$1`, relationID, other); e == nil {
				t.Fatal("mutable relation identity")
			}
		})
		t.Run("MIGGenerationReconciliation", func(t *testing.T) {
			migCollector := "manual-mig-review"
			call(owner, "POST", "/cmdb/observation-producers", map[string]any{"project_id": pr, "deployment_id": nil, "collector_id": migCollector, "approved_evidence_refs": []string{evidence}, "field_paths": []string{"gpu.mig_hierarchy"}}, "mig-producer", 0, 200)
			resource := func(id uuid.UUID, gi int, ci *int, parent *uuid.UUID, gen string) map[string]any {
				family := "instance"
				if ci != nil {
					family = "compute_instance"
				}
				return map[string]any{"resource_ci_id": id, "parent_gpu_ci_id": physical, "parent_gi_ci_id": parent, "entity_family": family, "gi_id": gi, "compute_instance_id": ci, "generation": gen, "profile": "captured-profile", "mig_uuid": nil}
			}
			send := func(gen string, complete bool, resources []any, stamp time.Time, key string) string {
				input := map[string]any{"source_system": "manual", "collector_id": migCollector, "collector_version": "captured-v1", "observed_at": stamp, "source_revision_id": key, "source_sequence": nil, "evidence_ref": evidence, "payload_hash": strings.Repeat("c", 64), "schema_version": "cmdb.observation.v1", "project_id": pr, "deployment_id": nil, "authority_policy_revision": authorityRevision, "items": []any{map[string]any{"item_id": "mig", "ci_id": physical, "field_path": "gpu.mig_hierarchy", "value_state": "VALUE", "fact_state": "observed", "observed_at": stamp, "evidence_ref": evidence, "value": map[string]any{"parent_gpu_ci_id": physical, "generation": gen, "complete_snapshot": complete, "resources": resources}}}}
				return call(owner, "POST", "/cmdb/observations/bulk", input, key, 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
			}
			gpuBase := "/cmdb/gpus/" + physical.String()
			approve := func(obs, key string, status int) {
				rev := call(owner, "GET", "/cmdb/ci/"+physical.String(), nil, "", 0, 200)["data"].(map[string]any)["revision"]
				call(owner, "POST", gpuBase+"/mig-observations/"+obs+"/review", map[string]any{"decision": "accept", "reason": "Captured driver hierarchy reviewed", "evidence_ref": evidence}, key, rev, status)
			}
			gi0, gi1, ci0, ci1 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
			zero := 0
			start := time.Now().UTC().Add(-20 * time.Minute)
			first := []any{resource(gi0, 0, nil, nil, "config-a"), resource(gi1, 1, nil, nil, "config-a"), resource(ci0, 0, &zero, &gi0, "config-a"), resource(ci1, 1, &zero, &gi1, "config-a")}
			obs := send("config-a", true, first, start, "mig-first")
			firstRevision := call(owner, "GET", "/cmdb/ci/"+physical.String(), nil, "", 0, 200)["data"].(map[string]any)["revision"]
			approve(obs, "mig-accept", 200)
			call(owner, "POST", gpuBase+"/mig-observations/"+obs+"/review", map[string]any{"decision": "accept", "reason": "Captured driver hierarchy reviewed", "evidence_ref": evidence}, "mig-accept", firstRevision, 200)

			page := call(owner, "GET", gpuBase+"/mig-resources", nil, "", 0, 200)
			if page["generation"] != "config-a" || len(page["items"].([]any)) != 4 {
				t.Fatal("MIG hierarchy missing")
			}
			call(foreign, "GET", gpuBase+"/mig-resources", nil, "", 0, 404)
			call(foreign, "GET", "/cmdb/ci/"+ci0.String(), nil, "", 0, 404)
			for _, pair := range []struct{ GI, CI uuid.UUID }{{gi0, ci0}, {gi1, ci1}} {
				aliases := call(owner, "GET", "/cmdb/ci/"+pair.GI.String()+"/external-refs", nil, "", 0, 200)["items"].([]any)
				ref := aliases[0].(map[string]any)["external_ref_id"].(string)
				lookup := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=mig_ci_id&value=0&entity_family=compute_instance&scope_ci_id="+physical.String()+"&generation=config-a&parent_external_ref_id="+ref, nil, "", 0, 200)
				if lookup["outcome"] != "MATCHED" || lookup["matched_ci"].(map[string]any)["ci_id"] != pair.CI.String() {
					t.Fatal("CI=0 collided between GI parents")
				}
				if lookup["gpu"].(map[string]any)["gpu_ci_id"] != physical.String() || lookup["gpu"].(map[string]any)["host_ci_id"] != host {
					t.Fatal("MIG lookup lost physical GPU/Host context")
				}

			}
			partial := send("config-a", false, first[:1], start.Add(time.Minute), "mig-partial")
			approve(partial, "mig-partial-review", 200)
			if len(call(owner, "GET", gpuBase+"/mig-resources", nil, "", 0, 200)["items"].([]any)) != 4 {
				t.Fatal("partial snapshot removed missing children")
			}
			rejected := send("config-incomplete", false, []any{}, start.Add(2*time.Minute), "mig-incomplete")
			approve(rejected, "mig-incomplete-review", 422)
			known := time.Now().UTC().Format(time.RFC3339Nano)
			giNew, ciNew := uuid.New(), uuid.New()
			next := []any{resource(giNew, 0, nil, nil, "config-b"), resource(ciNew, 0, &zero, &giNew, "config-b")}
			nextObs := send("config-b", true, next, start.Add(5*time.Minute), "mig-next")
			approve(nextObs, "mig-next-review", 200)
			current := call(owner, "GET", gpuBase+"/mig-resources", nil, "", 0, 200)
			if current["generation"] != "config-b" || len(current["items"].([]any)) != 2 {
				t.Fatal("generation replacement failed")
			}
			past := start.Add(3 * time.Minute).Format(time.RFC3339Nano)
			if len(call(owner, "GET", gpuBase+"/mig-resources?valid_at="+past+"&known_at="+known, nil, "", 0, 200)["items"].([]any)) != 4 {
				t.Fatal("MIG history erased")
			}
			if len(call(owner, "GET", gpuBase+"/mig-resources?valid_at="+past, nil, "", 0, 200)["items"].([]any)) != 4 {
				t.Fatal("latest knowledge lost prior MIG interval")
			}
			aliasHistory := call(owner, "GET", "/cmdb/ci/"+gi0.String()+"/external-refs", nil, "", 0, 200)["items"].([]any)
			var historicalParent string
			for _, v := range aliasHistory {
				a := v.(map[string]any)
				if a["recorded_to"] == nil && a["valid_to"] != nil {
					historicalParent = a["external_ref_id"].(string)
				}
			}
			lookupPast := call(owner, "GET", "/cmdb/identity/lookup?identifier_type=mig_ci_id&value=0&entity_family=compute_instance&scope_ci_id="+physical.String()+"&generation=config-a&parent_external_ref_id="+historicalParent+"&valid_at="+past, nil, "", 0, 200)
			if lookupPast["outcome"] != "MATCHED" || lookupPast["matched_ci"].(map[string]any)["ci_id"] != ci0.String() {
				t.Fatal("historical CI alias lost its parent GI reference")
			}
			stale := send("config-a", true, first, start.Add(6*time.Minute), "mig-reopen")
			approve(stale, "mig-reopen-review", 409)
			ended := send("config-c", true, []any{}, start.Add(7*time.Minute), "mig-empty")
			approve(ended, "mig-empty-review", 200)
			empty := call(owner, "GET", gpuBase+"/mig-resources", nil, "", 0, 200)
			if empty["generation"] != "config-c" || len(empty["items"].([]any)) != 0 {
				t.Fatal("explicit empty hierarchy must differ from unknown collection")
			}
			if _, err := pool.Exec(ctx, `UPDATE cmdb.mig_resource SET generation='tampered' WHERE ci_id=$1`, gi0); err == nil {
				t.Fatal("mutable MIG identity")
			}
			var physicalRows int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.hardware_component WHERE ci_id=ANY($1)`, []uuid.UUID{gi0, gi1, ci0, ci1}).Scan(&physicalRows); err != nil || physicalRows != 0 {
				t.Fatal("MIG masquerades as physical hardware")
			}
		})

		assetBody["display_name"] = "Second reconciliation Host"
		host2 := call(owner, "POST", "/cmdb/assets", assetBody, "review-host2", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		refs2 := []any{identityKey("gpu_uuid", "GPU-"+uuid.New().String(), nil, nil, nil), identityKey("pci_bdf", "0000:41:00.0", host2, "boot1", nil), identityKey("dcgm_entity_id", "0", host2, "engine1", "hostengine-a")}
		secondHostBatch := batch(uuid.New(), at, refs2, "review-host2-inventory")
		secondHostBatch["items"].([]any)[0].(map[string]any)["value"].(map[string]any)["parent_ci_id"] = host2
		host2Observation := call(owner, "POST", "/cmdb/observations/bulk", secondHostBatch, "review-host2-observation", 0, 200)["items"].([]any)[0].(map[string]any)["observation_id"].(string)
		call(owner, "POST", "/cmdb/identity/conflicts/"+host2Observation+"/decision", decision, "review-host2-accept", 1, 200)
		if len(call(owner, "GET", "/cmdb/assets/"+host2+"/components", nil, "", 0, 200)["items"].([]any)) != 1 {
			t.Fatal("scoped BDF/DCGM 0 conflated across Hosts")
		}

	})

	t.Run("CableProfileHistory", func(t *testing.T) {
		cable := call(owner, "POST", "/cmdb/assets", map[string]any{"display_name": "Cable fixture", "asset_type": "cable", "fact_state": "planned", "provenance": body["provenance"]}, "cable-create", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		call(peer, "GET", "/cmdb/cables/"+cable, nil, "", 0, 404)
		call(owner, "POST", "/cmdb/ci/"+cable+"/project-assignments", map[string]any{"project_id": pr, "valid_from": time.Now().UTC().Add(-time.Hour)}, "cable-assign", 0, 201)
		start := time.Now().UTC().Add(-time.Minute)
		payload := map[string]any{"cable_type": "DAC", "media_type": "copper", "connector_a_type": "QSFP", "connector_b_type": "QSFP", "fact_state": "planned", "valid_from": start, "evidence_ref": "cable-datasheet:fixture", "length_mm": 1000}
		call(owner, "GET", "/cmdb/cables/"+cable, nil, "", 0, 404)
		call(owner, "PUT", "/cmdb/cables/"+cable, payload, "cable-profile", 2, 200)
		call(owner, "PUT", "/cmdb/cables/"+cable, payload, "cable-profile", 2, 200)
		recorded := time.Now().UTC()
		payload["length_mm"] = 2000
		payload["valid_from"] = start.Add(10 * time.Second)
		call(owner, "PUT", "/cmdb/cables/"+cable, payload, "cable-correct", 3, 200)
		if call(owner, "GET", "/cmdb/cables/"+cable, nil, "", 0, 200)["data"].(map[string]any)["length_mm"] != float64(2000) {
			t.Fatal("cable correction missing")
		}
		past := url.QueryEscape(start.Add(time.Second).Format(time.RFC3339Nano))
		if call(owner, "GET", "/cmdb/cables/"+cable+"?valid_at="+past, nil, "", 0, 200)["data"].(map[string]any)["length_mm"] != float64(1000) {
			t.Fatal("cable effective history missing")
		}
		if call(owner, "GET", "/cmdb/cables/"+cable+"?known_at="+url.QueryEscape(recorded.Format(time.RFC3339Nano)), nil, "", 0, 200)["data"].(map[string]any)["length_mm"] != float64(1000) {
			t.Fatal("cable knowledge history missing")
		}
		payload["fact_state"] = "observed"
		payload["length_mm"] = nil
		observed := call(owner, "PUT", "/cmdb/cables/"+cable, payload, "cable-observed", 4, 200)["data"].(map[string]any)
		if observed["length_mm"] != nil || observed["fact_state"] != "observed" {
			t.Fatal("unknown or observed fact lost")
		}
		if call(owner, "GET", "/cmdb/cables/"+cable+"?fact_state=planned", nil, "", 0, 200)["data"].(map[string]any)["length_mm"] != float64(2000) {
			t.Fatal("observed overwrote planning")
		}
		call(foreign, "GET", "/cmdb/cables/"+cable, nil, "", 0, 404)
	})

	t.Run("BulkAssignment", func(t *testing.T) {
		create := func(key string) string {
			return call(owner, "POST", "/cmdb/assets", body, key, 0, 201)["data"].(map[string]any)["asset_id"].(string)
		}
		a, b := create("batch-assign-a"), create("batch-assign-b")
		call(peer, "GET", "/cmdb/assets/"+a, nil, "", 0, 404)
		call(owner, "PATCH", "/cmdb/assets/"+b, map[string]any{"display_name": "Updated pending asset"}, "", 1, 200)
		input := map[string]any{"project_id": pr2, "valid_from": time.Now().UTC(), "items": []any{map[string]any{"asset_id": a, "revision": 1}, map[string]any{"asset_id": b, "revision": 1}}}
		call(owner, "POST", "/cmdb/assets/project-assignments/bulk", input, "batch-assign-denied", 0, 403)
		input["project_id"] = pr
		result := call(owner, "POST", "/cmdb/assets/project-assignments/bulk", input, "batch-assign-ok", 0, 200)
		if result["succeeded_count"] != float64(1) || result["failed_count"] != float64(1) {
			t.Fatal("assignment item results wrong", result)
		}
		replay := call(owner, "POST", "/cmdb/assets/project-assignments/bulk", input, "batch-assign-ok", 0, 200)
		if replay["batch_id"] != result["batch_id"] {
			t.Fatal("assignment replay duplicated")
		}
		call(peer, "GET", "/cmdb/assets/"+a, nil, "", 0, 200)
		call(peer, "GET", "/cmdb/assets/"+b, nil, "", 0, 404)
		var pending int
		if e := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.pending_asset_access WHERE ci_id=ANY($1::uuid[]) AND consumed_at IS NULL`, []string{a, b}).Scan(&pending); e != nil || pending != 1 {
			t.Fatal("failed assignment consumed pending access", pending, e)
		}
		input["items"] = []any{map[string]any{"asset_id": b, "revision": 2}}
		result = call(owner, "POST", "/cmdb/assets/project-assignments/bulk", input, "batch-assign-retry", 0, 200)
		if result["failed_count"] != float64(0) {
			t.Fatal("retry failed", result)
		}
		call(peer, "GET", "/cmdb/assets/"+b, nil, "", 0, 200)
		input["items"] = []any{map[string]any{"asset_id": b, "revision": 3}}
		duplicate := call(owner, "POST", "/cmdb/assets/project-assignments/bulk", input, "batch-assign-duplicate", 0, 200)
		if duplicate["failed_count"] != float64(1) {
			t.Fatal("overlapping assignment was duplicated", duplicate)
		}
	})
	t.Run("CatalogResourceTypes", func(t *testing.T) {
		for _, kind := range []string{"server", "switch", "rack", "gpu", "baseboard", "rack_scale_system", "pdu", "ups", "storage", "cable", "optic", "adapter", "power_shelf", "patch_panel", "cpu", "memory", "nic", "hca", "dpu", "nvswitch", "pcie_switch", "drive", "storage_controller", "psu", "fan", "board", "tray_module", "other"} {
			base := kind
			input := map[string]any{"model_name": "Resource QA " + kind, "manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "model_type": base, "catalog_scope": "tenant", "initial_configuration": map[string]any{"name": "Reference", "entity_scope": modelEntityScope(contract.CmdbModelType(kind))}}
			created := call(owner, "POST", "/cmdb/models", input, "resource-"+kind, 0, 201)
			data := created["data"].(map[string]any)
			if data["model_type"] != kind || created["initial_variant_id"] == nil {
				t.Fatal("missing category/atomic configuration", created)
			}
			replay := call(owner, "POST", "/cmdb/models", input, "resource-"+kind, 0, 201)
			if replay["initial_variant_id"] != created["initial_variant_id"] {
				t.Fatal("idempotent retry duplicated configuration")
			}
			page := call(owner, "GET", "/cmdb/catalog?model_type="+kind+"&model_id="+data["model_id"].(string), nil, "", 0, 200)
			if len(page["items"].([]any)) != 1 {
				t.Fatal("type-filtered model disappeared", page)
			}
			call(owner, "GET", "/cmdb/models?model_type="+kind, nil, "", 0, 200)
			revisionInput := map[string]any{"variant_id": created["initial_variant_id"], "revision_label": "Draft", "specification": map[string]any{}, "source_evidence": []any{}}
			saved := call(owner, "POST", "/cmdb/models/"+data["model_id"].(string)+"/revisions", revisionInput, "draft-"+kind, 0, 201)["data"].(map[string]any)
			detail := call(owner, "GET", "/cmdb/models/"+data["model_id"].(string)+"/revisions/"+saved["model_revision_id"].(string), nil, "", 0, 200)
			if detail["data"].(map[string]any)["state"] != "draft" {
				t.Fatal("unknown specs should be saved as draft")
			}
			publish := map[string]any{"action": "publish", "confirmed": true, "approve_evidence": true}
			call(owner, "POST", "/cmdb/models/"+data["model_id"].(string)+"/revisions/"+saved["model_revision_id"].(string)+"/transitions", publish, "publish-empty-"+kind, lastETag, 422)
			typed := call(owner, "GET", "/cmdb/catalog?model_id="+data["model_id"].(string), nil, "", 0, 200)
			summary := typed["items"].([]any)[0].(map[string]any)["revision"].(map[string]any)
			if summary["model_revision_id"] != saved["model_revision_id"] || summary["specification"] == nil {
				t.Fatal("catalog summary mixes revisions", summary)
			}

			if kind == "cable" {
				call(owner, "POST", "/cmdb/models/"+data["model_id"].(string)+"/variants", map[string]any{"name": "Wrong", "entity_scope": "optic"}, "wrong-resource", 0, 422)
			}
		}
		call(owner, "GET", "/cmdb/catalog?model_type=imaginary", nil, "", 0, 400)
		call(owner, "GET", "/cmdb/catalog?manufacturer_id=not-a-uuid", nil, "", 0, 400)
		bad := map[string]any{"model_name": "Atomic rollback", "manufacturer_id": "49c601c7-f2f0-510f-93e5-1c9fe9cf184c", "model_type": "cable", "catalog_scope": "tenant", "initial_configuration": map[string]any{"name": "Wrong", "entity_scope": "server_system"}}
		call(owner, "POST", "/cmdb/models", bad, "atomic-wrong", 0, 422)
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.product_model WHERE model_name='Atomic rollback' AND tenant_id=$1`, tenant).Scan(&n); err != nil || n != 0 {
			t.Fatal("failed atomic creation left model", err, n)
		}
		// Use the actual catalog query to catch invalid SQL/scope parentheses and exact revision summaries.
		page := call(owner, "GET", "/cmdb/catalog?limit=1", nil, "", 0, 200)
		if cursor, ok := page["next_cursor"].(string); ok && cursor != "" {
			call(owner, "GET", "/cmdb/catalog?limit=1&cursor="+url.QueryEscape(cursor)+"&model_type=cable", nil, "", 0, 409)
		}
	})
	t.Run("PinnedCatalog", func(t *testing.T) {
		a := call(owner, "POST", "/cmdb/assets", body, "pinned-catalog-asset", 0, 201)["data"].(map[string]any)
		id := a["asset_id"].(string)
		call(owner, "POST", "/cmdb/ci/"+id+"/project-assignments", map[string]any{"project_id": pr, "valid_from": time.Now().UTC()}, "pinned-catalog-assign", 0, 201)
		current := call(owner, "GET", "/cmdb/assets/"+id, nil, "", 0, 200)["data"].(map[string]any)
		call(owner, "POST", "/cmdb/assets/"+id+"/model-binding", map[string]any{"model_revision_id": nextRevision}, "pinned-catalog-model", current["revision"], 200)
		alias := uuid.New()
		exec(`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at) VALUES($1,$2,$3,'fixture','server','external_id','ORIGINAL','ORIGINAL',now(),now(),now())`, alias, tenant, id)
		frozen := call(owner, "POST", "/cmdb/revisions", map[string]any{"project_id": pr, "asset_ids": []string{id}, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"catalog-fixture"}}, "pinned-catalog-capture", 0, 201)["data"].(map[string]any)
		rid := frozen["cmdb_revision"].(map[string]any)["revision_id"].(string)
		models := call(owner, "GET", "/cmdb/revisions/"+rid+"/model-revisions", nil, "", 0, 200)
		found := false
		for _, raw := range models["items"].([]any) {
			v := raw.(map[string]any)
			if v["model_revision_id"] == nextRevision {
				found = true
				if _, ok := v["state"]; ok {
					t.Fatal("mutable catalog state leaked into pinned contents")
				}
				if len(v["component_templates"].([]any)) == 0 {
					t.Fatal("expected template missing")
				}
			}
		}
		if !found {
			t.Fatal("pinned model not returned")
		}
		before := call(owner, "GET", "/cmdb/revisions/"+rid+"/external-refs", nil, "", 0, 200)
		exec(`UPDATE cmdb.external_ref SET recorded_to=clock_timestamp() WHERE external_ref_id=$1`, alias)
		exec(`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at) VALUES($1,$2,$3,'fixture','server','external_id','CORRECTED','CORRECTED',now(),now(),now())`, uuid.New(), tenant, id)
		after := call(owner, "GET", "/cmdb/revisions/"+rid+"/external-refs", nil, "", 0, 200)
		one, _ := json.Marshal(before)
		two, _ := json.Marshal(after)
		if !bytes.Equal(one, two) {
			t.Fatal("pinned identity followed correction", before, after)
		}
		rows := after["items"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["identifier_value"] != "ORIGINAL" {
			t.Fatal("wrong captured identity", rows)
		}
		call(foreign, "GET", "/cmdb/revisions/"+rid+"/model-revisions", nil, "", 0, 404)
		call(owner, "GET", "/cmdb/revisions/"+uuid.NewString()+"/external-refs", nil, "", 0, 404)
	})
	t.Run("PinnedCMDBRevision", func(t *testing.T) {
		fresh := call(owner, "POST", "/cmdb/assets", body, "revision-asset", 0, 201)["data"].(map[string]any)["ci_id"].(string)
		call(owner, "POST", "/cmdb/ci/"+fresh+"/project-assignments", map[string]any{"project_id": pr, "valid_from": time.Now().UTC()}, "revision-assign", 0, 201)

		input := map[string]any{"project_id": pr, "valid_at": time.Now().UTC(), "source_revision_ids": []string{"engineering:test"}}
		frozen := call(owner, "POST", "/cmdb/revisions", input, "revision-capture", 0, 201)["data"].(map[string]any)
		ref := frozen["cmdb_revision"].(map[string]any)
		rid := ref["revision_id"].(string)
		replay := call(owner, "POST", "/cmdb/revisions", input, "revision-capture", 0, 201)["data"].(map[string]any)
		if replay["cmdb_revision"].(map[string]any)["revision_id"] != rid {
			t.Fatal("capture replay duplicated revision")
		}
		input["source_revision_ids"] = []string{"different"}
		call(owner, "POST", "/cmdb/revisions", input, "revision-capture", 0, 409)
		before := call(owner, "GET", "/cmdb/revisions/"+rid, nil, "", 0, 200)
		call(foreign, "GET", "/cmdb/revisions/"+rid, nil, "", 0, 404)
		call(owner, "GET", "/cmdb/revisions/"+uuid.NewString(), nil, "", 0, 404)
		var aid uuid.UUID
		var originalName string
		var originalRevision int64
		if e := pool.QueryRow(ctx, `SELECT v.ci_id,v.display_name,v.revision FROM cmdb.revision_member rm JOIN cmdb.asset_version v ON v.ci_id=rm.assets_ref AND v.revision=rm.version_number WHERE rm.revision_id=$1 LIMIT 1`, rid).Scan(&aid, &originalName, &originalRevision); e != nil {
			t.Fatal(e)
		}
		current := call(owner, "GET", "/cmdb/assets/"+aid.String(), nil, "", 0, 200)["data"].(map[string]any)
		call(owner, "PATCH", "/cmdb/assets/"+aid.String(), map[string]any{"display_name": "After frozen revision"}, "", current["revision"], 200)
		page := call(owner, "GET", "/cmdb/revisions/"+rid+"/assets?limit=1", nil, "", 0, 200)
		seenPinned := false
		for {
			if page["cmdb_revision"].(map[string]any)["snapshot_hash"] != frozen["cmdb_revision"].(map[string]any)["snapshot_hash"] {
				t.Fatal("snapshot reference lost")
			}
			for _, raw := range page["items"].([]any) {
				a := raw.(map[string]any)
				if a["asset_id"] == aid.String() {
					seenPinned = true
					if a["display_name"] != originalName || a["revision"] != float64(originalRevision) {
						t.Fatal("snapshot asset followed latest", a)
					}
				}
			}
			if !page["has_more"].(bool) {
				break
			}
			page = call(owner, "GET", "/cmdb/revisions/"+rid+"/assets?limit=1&cursor="+url.QueryEscape(page["next_cursor"].(string)), nil, "", 0, 200)
		}
		if !seenPinned {
			t.Fatal("captured asset missing from read projection")
		}
		call(foreign, "GET", "/cmdb/revisions/"+rid+"/assets", nil, "", 0, 404)
		call(owner, "GET", "/cmdb/revisions/"+uuid.NewString()+"/assets", nil, "", 0, 404)
		after := call(owner, "GET", "/cmdb/revisions/"+rid, nil, "", 0, 200)
		b, _ := json.Marshal(before)
		a, _ := json.Marshal(after)
		if !bytes.Equal(a, b) {
			t.Fatal("immutable manifest changed with live asset")
		}
		var name string
		if e := pool.QueryRow(ctx, `SELECT v.display_name FROM cmdb.revision_member rm JOIN cmdb.asset_version v ON v.ci_id=rm.assets_ref AND v.revision=rm.version_number WHERE rm.revision_id=$1 AND rm.object_id=$2 AND rm.section='assets'`, rid, aid).Scan(&name); e != nil || name != originalName {
			t.Fatal("pinned fact followed latest", e)
		}
		for _, sql := range []string{`UPDATE cmdb.revision SET snapshot_hash=repeat('0',64) WHERE revision_id=$1`, `DELETE FROM cmdb.revision_member WHERE revision_id=$1`, `INSERT INTO cmdb.revision_member SELECT * FROM cmdb.revision_member WHERE revision_id=$1 LIMIT 1`} {
			if _, e := pool.Exec(ctx, sql, rid); e == nil {
				t.Fatal("sealed revision accepted mutation")
			}
		}
		exec(`UPDATE project.member SET status='inactive' WHERE user_id=$1 AND project_id=$2`, owner, pr)
		call(owner, "GET", "/cmdb/revisions/"+rid, nil, "", 0, 403)
		call(owner, "GET", "/cmdb/revisions/"+rid+"/assets", nil, "", 0, 403)
		exec(`UPDATE project.member SET status='active' WHERE user_id=$1 AND project_id=$2`, owner, pr)
	})

}
