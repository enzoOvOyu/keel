package cmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
)

func TestComputeAddressOrderFollowsUnitNodeAndRail(t *testing.T) {
	intents := []HostAddressIntent{
		{ComputeUnit: "SU-10", NodeName: "GPU-1"},
		{ComputeUnit: "SU-2", NodeName: "GPU-10"},
		{ComputeUnit: "SU-2", NodeName: "GPU-2"},
	}
	slices.SortFunc(intents, compareHostAddressIntents)
	if intents[0].NodeName != "GPU-2" || intents[1].NodeName != "GPU-10" || intents[2].ComputeUnit != "SU-10" {
		t.Fatal("address allocation must follow engineering node order")
	}

	project, pool := uuid.New(), uuid.New()
	networks := []HostAddressIntent{
		{Prefix: pool, Segment: "B/2", Plane: "B", Rail: "2"},
		{Prefix: pool, Segment: "A/10", Plane: "A", Rail: "10"},
		{Prefix: pool, Segment: "A/2", Plane: "A", Rail: "2"},
	}
	segments := hostSegments(project, ipAddressSpace{prefixes: map[uuid.UUID]c.CmdbPrefix{
		pool: {PrefixId: pool, Prefix: "192.0.2.0/24"},
	}}, networks, nil)
	for i, want := range []string{"192.0.2.8/30", "192.0.2.4/30", "192.0.2.0/30"} {
		got := segments[segmentID(project, networks[i])].prefix
		if got != netip.MustParsePrefix(want) {
			t.Fatalf("%s got %s, want %s", networks[i].Segment, got, want)
		}
	}
}

func TestNumberedIPv4ComputeAddressUsesTheEntireNodeNumber(t *testing.T) {
	for _, prefix := range []string{"172.16.6.0/24", "172.16.7.0/24", "172.16.8.0/25"} {
		net := netip.MustParsePrefix(prefix)
		ip, got := numberedHostAddress(net, 35, nil)
		base := net.Addr().As4()
		base[3] = 35
		if got != "" || ip != netip.AddrFrom4(base) {
			t.Fatal(prefix, ip, got)
		}
	}
	if _, got := numberedHostAddress(netip.MustParsePrefix("172.16.6.0/25"), 128, nil); got == "" {
		t.Fatal("node 128 must not wrap into an occupied or invalid address")
	}
	project, pool := uuid.New(), uuid.New()
	intent := HostAddressIntent{Prefix: pool, Segment: "A/1", NodeNumber: 128}
	segments := hostSegments(project, ipAddressSpace{prefixes: map[uuid.UUID]c.CmdbPrefix{
		pool: {PrefixId: pool, Prefix: "172.16.8.0/23"},
	}}, []HostAddressIntent{intent}, nil)
	if got := segments[segmentID(project, intent)].prefix.String(); got != "172.16.8.0/24" {
		t.Fatal("generated subnet does not fit node 128", got)
	}
}

// Two ports in one subnet exercise reservation order, true Interface ownership,
// idempotent commit, domain isolation and immutable release readback together.
func TestHostAddressPlanCommittedAndPinned(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires isolated migrated database")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenant, actor, projectID := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'IP planning test',$2)", tenant, tenant.String())
	exec("INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Address test','')", actor, actor.String())
	exec("INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)", tenant, actor)
	exec("INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'test-ipam','Address planning test',$3)", projectID, tenant, actor)
	exec("INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES(gen_random_uuid(),$1,$2,$2)", projectID, actor)
	exec("INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT gen_random_uuid(),$1,role_id,$2,$3 FROM iam.role WHERE protected AND name='DL' AND scope='project'", actor, tenant, projectID)
	asset, dom, prefix := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'asset','Host')", asset, tenant)
	exec("INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,fact_state,planned_asset_key,provenance) VALUES($1,$2,'server','planned','host','[{}]')", asset, tenant)
	exec(`INSERT INTO cmdb.asset_version(tenant_id,ci_id,revision,ci_type,display_name,lifecycle_state,asset_type,fact_state,planned_asset_key,provenance,attributes,created_at,updated_at) SELECT c.tenant_id,c.ci_id,c.revision,c.ci_type,c.display_name,c.lifecycle_state,a.asset_type,a.fact_state,a.planned_asset_key,a.provenance,a.attributes,c.created_at,c.updated_at FROM cmdb.asset a JOIN cmdb.ci c USING(tenant_id,ci_id) WHERE c.ci_id=$1 ON CONFLICT DO NOTHING`, asset)
	exec("INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,valid_from) VALUES(gen_random_uuid(),$1,$2,$3,now())", tenant, asset, projectID)
	exec("INSERT INTO cmdb.ip_address_domain(address_domain_id,tenant_id,project_id,name,scope_type,created_by) VALUES($1,$2,$3,'test','project',$4)", dom, tenant, projectID, actor)
	exec("INSERT INTO cmdb.ip_prefix(prefix_id,tenant_id,address_domain_id,prefix,gateway_ip,valid_from,created_by) VALUES($1,$2,$3,'10.0.0.0/29','10.0.0.1',now(),$4)", prefix, tenant, dom, actor)
	var req []HostAddressIntent
	target := uuid.New()
	for _, name := range []string{"p0", "p1"} {
		port := uuid.New()
		exec("INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$2,'port',$3)", port, tenant, name)
		exec("INSERT INTO cmdb.termination_point(tenant_id,ci_id,asset_id,endpoint_kind) VALUES($1,$2,$3,'port')", tenant, port, asset)
		exec("INSERT INTO cmdb.network_port_period(period_id,tenant_id,ci_id,owner_asset_id,name,port_kind,supported_speed_bps,fact_state,revision,valid_from,recorded_from,provenance) VALUES(gen_random_uuid(),$1,$2,$3,$4,'ethernet',ARRAY[400000000000],'planned',1,now(),now(),'[{}]')", tenant, port, asset, name)
		req = append(req, HostAddressIntent{Target: target, Asset: asset, Port: port, Attachment: uuid.New(), Domain: dom, Prefix: prefix, Purpose: "gpu_compute"})
	}
	req[0].NodeNumber = 5
	req[1].Fixed = []string{"10.0.0.2/29"}
	identity := &iam.Service{Pool: pool}
	s := &Service{IAM: identity, Projects: &project.Service{IAM: identity}}
	p := iam.Principal{UserID: actor, TenantID: &tenant, ProjectID: &projectID}

	token := iam.Random()
	exec("INSERT INTO iam.session(session_id,user_id,token_hash,csrf_token,tenant_id,expires_at) VALUES(gen_random_uuid(),$1,$2,'ipam',$3,now()+interval '1 hour')", actor, iam.Digest(token), tenant)
	mux := http.NewServeMux()
	identity.RegisterExtra = func(m *http.ServeMux) { s.Projects.Register(m); s.Register(m) }
	identity.Register(mux)
	call := func(path string, status int) string {
		t.Helper()
		r := httptest.NewRequest("GET", "http://keel.test/api/v1"+path, nil)
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", projectID.String())
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if status != w.Code {
			t.Fatalf("%s HTTP %d: %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call("/ipam/address-domains?project_id="+projectID.String(), 403)
	exec("INSERT INTO iam.role_binding(binding_id,user_id,role_id) SELECT gen_random_uuid(),$1,role_id FROM iam.role WHERE protected AND name='Platform Admin' AND scope='platform'", actor)
	if !strings.Contains(call("/ipam/address-domains?project_id="+projectID.String(), 200), dom.String()) || !strings.Contains(call("/ipam/prefixes?address_domain_id="+dom.String(), 200), prefix.String()) {
		t.Fatal("authorized domains or prefixes missing")
	}
	if !strings.Contains(call("/auth/engineering-context", 200), "cmdb.ipam.manage") {
		t.Fatal("frontend engineering context differs from grant")
	}
	options, e := s.HostAddressPrefixes(ctx, p, []string{"10.0.0.2/29"})
	if e != nil || len(options["10.0.0.2/29"]) != 1 || options["10.0.0.2/29"][0].Prefix != prefix {
		t.Fatal("prefix resolution", options, e)
	}
	m, err := s.CaptureEngineeringRevision(ctx, p, uuid.NewString(), c.CmdbRevisionCreate{ProjectId: projectID, ValidAt: time.Now().UTC(), SourceRevisionIds: []string{projectID.String()}})
	if err != nil {
		t.Fatal("base revision", err)
	}
	base := m.CmdbRevision.RevisionId
	key := uuid.New()
	rows, refs, err := s.HostAddressPlan(ctx, p, base, key, req, false)
	if err != nil || len(refs) != 0 || len(rows) != 2 {
		t.Fatal("preview", rows, refs, err)
	}
	for _, r := range rows {
		want := "10.0.0.5/29"
		if r.ConnectionId == req[1].Attachment {
			want = req[1].Fixed[0]
		}
		if r.Cidr == nil || *r.Cidr != want || r.InterfaceId != nil {
			t.Fatalf("preview owner or CIDR %v", r)
		}
	}
	conflicting := slices.Clone(req)
	conflicting[0].NodeNumber = 2
	conflictRows, _, err := s.HostAddressPlan(ctx, p, base, key, conflicting, false)
	if err != nil || !slices.ContainsFunc(conflictRows, func(r h.ProvisionImplementationAddressAllocation) bool {
		return r.ConnectionId == req[0].Attachment && r.Status == "conflict" && r.Cidr == nil
	}) {
		t.Fatal("occupied node offset must not silently move to the next IP", conflictRows, err)
	}
	var prior uuid.UUID
	for range 2 {
		rows, refs, err = s.HostAddressPlan(ctx, p, base, key, req, true)
		if err != nil || len(refs) != 1 {
			t.Fatal("commit", rows, refs, err)
		}
		if prior != uuid.Nil && prior != refs[0] {
			t.Fatal("replay created another revision")
		}
		prior = refs[0]
		for _, r := range rows {
			if r.Status != "allocated" || r.InterfaceId == nil || *r.InterfaceId == r.ConnectionId {
				t.Fatalf("invalid IP owner %v", r)
			}
		}
	}
	bindings, err := s.ProvisionIPBindings(ctx, p, projectID, nil, base, refs)
	if err != nil || len(bindings) != 2 || !slices.ContainsFunc(bindings, func(v k.KickoffHostAddress) bool {
		return v.AssetId == asset && v.AttachmentId == req[1].Attachment && v.Cidr == "10.0.0.2/29"
	}) {
		t.Fatal("frozen readback", bindings, err)
	}
	var revision c.CmdbIPPlanRevisionResponse
	if err = json.Unmarshal([]byte(call("/ipam/revisions/"+prior.String()+"?limit=1", 200)), &revision); err != nil || !revision.Data.HasMore || revision.Data.NextCursor == nil || len(revision.Data.Assignments) != 1 {
		t.Fatal("revision pagination", revision, err)
	}
	call("/ipam/assignments?interface_id="+rows[0].InterfaceId.String(), 200)
	command := func(method, path string, body any, tag, key string, status int) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://keel.test/api/v1"+path, bytes.NewReader(raw))
		r.AddCookie(&http.Cookie{Name: "keel_session", Value: token})
		r.Header.Set("X-Project-ID", projectID.String())
		r.Header.Set("X-CSRF-Token", "ipam")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("If-Match", tag)
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if status != w.Code {
			t.Fatalf("%s %s HTTP %d: %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	draft := c.CmdbIPPlanDraftCreate{AddressDomainId: dom, ProjectId: projectID, Items: []c.CmdbIPPlanDraftItem{{ItemId: "one", InterfaceId: *rows[0].InterfaceId, AddressFamily: "ipv4", IpAddress: "10.0.0.4", PrefixLength: 29, AssignmentState: "planned", AddressUsage: "unicast_exclusive", FactState: "planned"}}}
	var created c.CmdbIPPlanDraftResponse
	if e = json.Unmarshal(command("POST", "/ipam/plan-drafts", draft, "", uuid.NewString(), 201), &created); e != nil {
		t.Fatal(e)
	}
	path := "/ipam/plan-drafts/" + created.Data.DraftId.String()
	command("POST", path+"/validate", struct{}{}, "", uuid.NewString(), 200)
	commitKey := uuid.NewString()
	first := command("POST", path+"/commit", c.CmdbIPPlanCommit{ExpectedRevision: 1}, "1", commitKey, 200)
	replay := command("POST", path+"/commit", c.CmdbIPPlanCommit{ExpectedRevision: 1}, "1", commitKey, 200)
	var one, two c.CmdbIPPlanCommitResponse
	if e = json.Unmarshal(first, &one); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(replay, &two); e != nil || one.IpPlanRevisionId != two.IpPlanRevisionId || two.SucceededCount != 1 {
		t.Fatal("public commit idempotency", e, one, two)
	}
	wrong := uuid.New()
	if s.VerifyIPPlanBindings(ctx, p, wrong, nil, base, refs) == nil {
		t.Fatal("cross-project IP revision accepted")
	}
}
