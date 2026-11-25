package cmdb

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
)

func TestReviewedProvisionInventoryLinksCanonicalIdentityAndSkipsAmbiguousEvidence(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" || os.Getenv("DATABASE_URL") == "" {
		t.Skip("requires an isolated migrated PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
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
	tenant, projectID, user := uuid.New(), uuid.New(), uuid.New()
	host, dimm := uuid.New(), uuid.New()
	maker := uuid.New()
	vendor := "provision-fixture-" + maker.String()
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	serial := "DIMM-VERIFIED-18FA"
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'Provision realization fixture',($1::uuid)::text)`, tenant)
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,($1::uuid)::text,'Provision realization reviewer','')`, user)
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,$3,'Provision realization fixture',$4)`,
		projectID, tenant, "inv-"+projectID.String()[:12], user)
	t.Cleanup(func() {
		clean, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		cleanup, err := pgxpool.New(clean, os.Getenv("DATABASE_URL"))
		if err != nil {
			t.Error(err)
			return
		}
		defer cleanup.Close()
		if _, err := cleanup.Exec(clean, "SELECT project.purge_project($1)", projectID); err != nil {
			t.Error(err)
		}
	})
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), projectID, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id)
	 SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND scope='project' AND name='DL'`, uuid.New(), user, tenant, projectID)
	exec(`INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES($1,$2,$2)`, maker, vendor)
	seedModel := func(kind, name string) uuid.UUID {
		mid, variant, revision := uuid.New(), uuid.New(), uuid.New()
		exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,$3,'global',$4)`,
			mid, maker, name, kind)
		scope := kind
		if kind == "server" {
			scope = "server_system"
		}
		exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'fixture',$3,'global')`,
			variant, mid, scope)
		exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope)
		 VALUES($1,$2,$3,'fixture','global')`, revision, mid, variant)
		return revision
	}
	hostModel := seedModel("server", "Fixture host")
	dimmModel := seedModel("memory", "Fixture exact DIMM")
	exec(`INSERT INTO cmdb.component_template(model_revision_id,template_path,component_type,component_model_revision_id,quantity,catalog_scope)
	 VALUES($1,'dimm','memory',$2,2,'global')`, hostModel, dimmModel)
	exec(`UPDATE cmdb.model_revision SET state='published',published_at=$3,published_by=$4 WHERE model_revision_id IN($1,$2)`, hostModel, dimmModel, at, user)
	exec(`INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name) VALUES($1,$3,'asset','Fixture host'),($2,$3,'hardware_component','Fixture DIMM')`,
		host, dimm, tenant)
	exec(`INSERT INTO cmdb.asset(ci_id,tenant_id,asset_type,fact_state,planned_asset_key,provenance) VALUES($1,$2,'server','planned',$3,'[{}]')`,
		host, tenant, host.String())
	exec(`INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,valid_from) VALUES($1,$2,$3,$4,$5)`,
		uuid.New(), tenant, host, projectID, at)
	exec(`INSERT INTO cmdb.hardware_component(ci_id,tenant_id,component_type) VALUES($1,$2,'memory')`, dimm, tenant)
	exec(`INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,fact_state,provenance,valid_from)
	 VALUES($1,$2,$3,$4,$4,$5,'observed','[{}]',$6)`, uuid.New(), tenant, dimm, host, dimmModel, at)
	binding, expected := uuid.New(), uuid.New()
	exec(`INSERT INTO cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id,created_by) VALUES($1,$2,$3,$4,$5)`,
		binding, tenant, host, hostModel, user)
	exec(`INSERT INTO cmdb.model_binding_period(period_id,binding_id,tenant_id,asset_id,model_revision_id,valid_from,recorded_from)
	 VALUES($1,$2,$3,$4,$5,$6,$6)`, uuid.New(), binding, tenant, host, hostModel, at)
	exec(`INSERT INTO cmdb.expected_component(expectation_id,tenant_id,asset_id,binding_id,model_revision_id,template_path,quantity)
	 VALUES($1,$2,$3,$4,$5,'dimm',2)`, expected, tenant, host, binding, hostModel)
	exec(`INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,
	   valid_from,first_seen_at,last_seen_at,verification_state,match_method)
	 VALUES($1,$2,$3,'provision','memory','serial_number',$4,$4,$5,$6,$6,$6,'verified','manual')`,
		uuid.New(), tenant, dimm, serial, host, at)
	identity := &iam.Service{Pool: pool}
	svc := &Service{IAM: identity, Projects: &project.Service{IAM: identity}}
	actor := iam.Principal{UserID: user, TenantID: &tenant, ProjectID: &projectID}
	input := ReviewedProvisionDiscovery{AssetID: host, FlowID: uuid.New(), ReviewID: uuid.New(),
		ObservedAt: time.Now().UTC().Add(-time.Minute), Serial: "HOST-SERIAL-T56", Manufacturer: vendor,
		Software: map[string]string{"os": "test", "kernel": "fixture"},
		Hardware: []ProvisionComponentFact{
			{ComponentType: "memory", Vendor: vendor, Model: "Fixture exact DIMM", Serial: serial},
			{ComponentType: "memory", Vendor: vendor, Model: "Fixture exact DIMM", Serial: "DUPLICATE-18FF", Slot: "DIMM B1"},
			{ComponentType: "memory", Vendor: vendor, Model: "Fixture exact DIMM", Serial: "DUPLICATE-18FF", Slot: "DIMM B2"},
		}}
	for range 2 {
		if _, err := svc.ApplyReviewedProvisionDiscovery(ctx, actor, input); err != nil {
			t.Fatal(err)
		}
	}
	var actual []uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT array_agg(component_id) FROM cmdb.component_realization WHERE tenant_id=$1 AND expectation_id=$2`,
		tenant, expected).Scan(&actual); err != nil {
		t.Fatal(err)
	}
	if len(actual) != 1 || actual[0] != dimm {
		t.Fatalf("want one link to the existing confirmed DIMM after replay, got %v", actual)
	}
}
