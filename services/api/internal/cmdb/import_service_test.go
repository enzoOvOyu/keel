package cmdb

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	"keel/services/api/internal/project"
)

func TestImportDomainTransaction(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	tenant, user, pr := uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1::uuid,'Import domain',$1::text)`, tenant)
	exec(`INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1::uuid,$1::text,'Import tester','')`, user)
	exec(`INSERT INTO iam.membership(tenant_id,user_id) VALUES($1,$2)`, tenant, user)
	exec(`INSERT INTO project.project(project_id,tenant_id,code,name,owner_user_id) VALUES($1,$2,'import-domain','Import domain',$3)`, pr, tenant, user)
	exec(`INSERT INTO project.member(member_id,project_id,user_id,invited_by) VALUES($1,$2,$3,$3)`, uuid.New(), pr, user)
	exec(`INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id,project_id) SELECT $1,$2,role_id,$3,$4 FROM iam.role WHERE protected AND name='DL'`, uuid.New(), user, tenant, pr)
	identity := &iam.Service{Pool: pool}
	svc := &Service{IAM: identity, Projects: &project.Service{IAM: identity}}
	p := iam.Principal{UserID: user, TenantID: &tenant}
	evidence := ports.ImportEvidence{ImportID: uuid.New(), ChunkID: uuid.New(), DecisionID: uuid.New(), SourceRevisionID: uuid.New(), EvidenceIDs: []uuid.UUID{uuid.New()}, IdempotencyKey: "reviewed-chunk"}
	key := "kickoff:test:server-a"
	in := ports.ImportChange{ProjectID: pr, Assign: true, Asset: &c.CmdbAssetCreate{DisplayName: "server-a", AssetType: "server", FactState: "planned", PlannedAssetKey: &key}}
	tx, e := pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	first, e := svc.ApplyImport(ctx, tx, p, evidence, in)
	if e != nil {
		tx.Rollback(ctx)
		t.Fatal(e)
	}
	// Simulate a later review/checkpoint failure in the caller-owned transaction.
	if e = tx.Rollback(ctx); e != nil {
		t.Fatal(e)
	}
	var n int
	for _, table := range []string{"cmdb.ci", "cmdb.pending_asset_access", "cmdb.project_ci_assignment", "cmdb.ci_change_event"} {
		if e = pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE tenant_id=$1", tenant).Scan(&n); e != nil || n != 0 {
			t.Fatal("rollback leaked", table, n, e)
		}
	}
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM integration.outbox_event WHERE aggregate_ci_id=$1`, first.CIID).Scan(&n); e != nil || n != 0 {
		t.Fatal("outbox leaked", n, e)
	}
	tx, e = pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	result, e := svc.ApplyImport(ctx, tx, p, evidence, in)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if result.Revision != 2 {
		t.Fatal("project assignment missing", result)
	}
	var source string
	var consumed bool
	if e = pool.QueryRow(ctx, `SELECT a.provenance->0->>'source_system',pa.consumed_at IS NOT NULL FROM cmdb.asset a JOIN cmdb.pending_asset_access pa USING(ci_id) WHERE a.ci_id=$1`, result.CIID).Scan(&source, &consumed); e != nil || source != "kickoff" || !consumed {
		t.Fatal("trusted origin/association lost", source, consumed, e)
	}
	found, e := svc.LookupImports(ctx, p, pr, nil, []ports.ImportLookup{{ItemID: "row", Name: "server-a", AssetType: "server", PlanningKey: key}})
	if e != nil || len(found) != 1 || len(found[0].Assets) != 1 || found[0].Assets[0].CiId != result.CIID {
		t.Fatal("batch lookup", found, e)
	}
	tx, e = pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = svc.ApplyImport(ctx, tx, p, evidence, in); e == nil {
		t.Fatal("duplicate stable planning key accepted")
	}
	tx.Rollback(ctx)
	tx, e = pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	stale := ports.ImportChange{ProjectID: pr, TargetID: &result.CIID, ExpectedRevision: 1, Assign: true}
	if _, e = svc.ApplyImport(ctx, tx, p, evidence, stale); e == nil {
		t.Fatal("stale asset accepted")
	}
	if e = validatePlanningAsset(&c.CmdbAssetCreate{DisplayName: "spoof", AssetType: "server", FactState: "planned", Provenance: []c.CmdbProvenanceRef{{SourceSystem: "kickoff"}}}); e == nil {
		t.Fatal("HTTP accepted trusted producer")
	}
	tx.Rollback(ctx)
	t.Run("ApprovedPlanningSpare", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		key := "kickoff:test:leaf-spare"
		spare, err := svc.ApplyImport(ctx, tx, p, evidence, ports.ImportChange{ProjectID: pr, Assign: true,
			PlanningSpare: true, Asset: &c.CmdbAssetCreate{DisplayName: "leaf-spare", AssetType: "switch", FactState: "planned", PlannedAssetKey: &key}})
		if err != nil {
			t.Fatal(err)
		}
		revision, err := svc.CaptureImportBaseline(ctx, tx, p, pr, nil)
		if err != nil {
			t.Fatal(err)
		}
		var excluded uuid.UUID
		if err := tx.QueryRow(ctx, fabricSnapshotSpareIDs, tenant, revision).Scan(&excluded); err != nil || excluded != spare.CIID {
			t.Fatalf("planned spare was not excluded from implementation in its first snapshot: %v, %v", excluded, err)
		}
	})
	t.Run("CandidateSerialAndTypedRelations", func(t *testing.T) {
		manufacturer, model, variant, modelRevision := uuid.New(), uuid.New(), uuid.New(), uuid.New()
		exec(`INSERT INTO cmdb.manufacturer(manufacturer_id,name,normalized_name) VALUES($1,$2,$2)`, manufacturer, "P4-Lab-"+manufacturer.String())
		tx, e := pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		identity := ports.ImportChange{ProjectID: pr, TargetID: &result.CIID, ExpectedRevision: result.Revision, Assign: true, Identity: &c.CmdbIdentityKey{Provider: "caller-is-ignored", EntityFamily: "server", IdentifierType: "serial_number", IdentifierValue: "LAB-SN-001", ManufacturerId: &manufacturer}}
		withIdentity, e := svc.ApplyImport(ctx, tx, p, evidence, identity)
		if e != nil {
			tx.Rollback(ctx)
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		var verification, provider string
		if e = pool.QueryRow(ctx, `SELECT verification_state,provider FROM cmdb.external_ref WHERE ci_id=$1 AND identifier_type='serial_number'`, result.CIID).Scan(&verification, &provider); e != nil || verification != "candidate" || provider != "kickoff" {
			t.Fatal("planning promoted or spoofed identity", verification, provider, e)
		}
		tx, e = pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		changed := identity
		changed.ExpectedRevision = withIdentity.Revision
		other := *identity.Identity
		other.IdentifierValue = "DIFFERENT"
		changed.Identity = &other
		if _, e = svc.ApplyImport(ctx, tx, p, evidence, changed); e == nil {
			t.Fatal("serial overwritten")
		}
		tx.Rollback(ctx)
		create := func(name, kind string, model *uuid.UUID) ports.ImportResult {
			t.Helper()
			key := "p4:" + name
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			v, e := svc.ApplyImport(ctx, tx, p, evidence, ports.ImportChange{ProjectID: pr, Assign: true, ModelRevisionID: model, Asset: &c.CmdbAssetCreate{DisplayName: name, AssetType: kind, FactState: "planned", PlannedAssetKey: &key}})
			if e != nil {
				tx.Rollback(ctx)
				t.Fatal(e)
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			return v
		}
		otherAsset := create("server-b", "server", nil)
		// Controlled test catalog fixture; no claim of a real manufacturer specification.
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, `UPDATE cmdb.model_revision SET state='deprecated'
				WHERE model_id=$1 AND state='published'`, model); err != nil {
				t.Errorf("retire rack test revisions: %v", err)
			}
		})
		exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'Lab 52U fixture','global','rack')`, model, manufacturer)
		exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'Lab','rack','global')`, variant, model)
		exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,created_by) VALUES($1,$2,$3,'fixture-v1','global',$4)`, modelRevision, model, variant, user)
		exec(`INSERT INTO cmdb.infrastructure_profile(model_revision_id,schema_version,category,rack_height_u) VALUES($1,'cmdb.infrastructure.v1','rack',52)`, modelRevision)
		exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, modelRevision, user)

		t.Run("exact matching selects a revision per variant and preserves explicit pins", func(t *testing.T) {
			newer := uuid.New()
			exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,created_by) VALUES($1,$2,$3,'fixture-v2','global',$4)`, newer, model, variant, user)
			exec(`INSERT INTO cmdb.infrastructure_profile(model_revision_id,schema_version,category,rack_height_u) VALUES($1,'cmdb.infrastructure.v1','rack',52)`, newer)
			exec(`UPDATE cmdb.model_revision SET state='published',published_at=now()+interval '1 second',published_by=$2 WHERE model_revision_id=$1`, newer, user)
			lookup := ports.ImportLookup{ItemID: "model-lookup", AssetType: "rack", ModelName: "Lab 52U fixture", Manufacturer: "P4-Lab-" + manufacturer.String()}
			found, err := svc.LookupImports(ctx, p, pr, nil, []ports.ImportLookup{lookup})
			if err != nil || len(found) != 1 || len(found[0].Models) != 1 || found[0].Models[0] != newer {
				t.Fatal("revision history treated as different configurations", found, err)
			}
			lookup.ModelRevisionID = &modelRevision
			found, err = svc.LookupImports(ctx, p, pr, nil, []ports.ImportLookup{lookup})
			if err != nil || len(found) != 1 || len(found[0].Models) != 1 || found[0].Models[0] != modelRevision {
				t.Fatal("explicit revision changed", found, err)
			}
			otherVariant, otherRevision := uuid.New(), uuid.New()
			exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'Other configuration','rack','global')`, otherVariant, model)
			exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,created_by) VALUES($1,$2,$3,'fixture-other','global',$4)`, otherRevision, model, otherVariant, user)
			exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, otherRevision, user)
			lookup.ModelRevisionID = nil
			found, err = svc.LookupImports(ctx, p, pr, nil, []ports.ImportLookup{lookup})
			if err != nil || len(found) != 1 || len(found[0].Models) != 2 {
				t.Fatal("different variants silently collapsed", found, err)
			}
		})
		t.Run("retired optional template preserves imported facts", func(t *testing.T) {
			retired := uuid.New()
			exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,created_by) VALUES($1,$2,$3,'retired-import-template','global',$4)`, retired, model, variant, user)
			exec(`UPDATE cmdb.model_revision SET state='deprecated' WHERE model_revision_id=$1`, retired)
			imported := create("untemplated-rack", "rack", &retired)
			if imported.SkippedModelRevisionID == nil || *imported.SkippedModelRevisionID != retired {
				t.Fatal("missing binding outcome", imported)
			}
			var bindings int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.model_binding WHERE asset_id=$1`, imported.CIID).Scan(&bindings); err != nil || bindings != 0 {
				t.Fatal("retired template bound", err, bindings)
			}
		})
		t.Run("auxiliary model lookup matches final binding compatibility", func(t *testing.T) {
			optic, variantID, rev := uuid.New(), uuid.New(), uuid.New()
			t.Cleanup(func() {
				if _, err := pool.Exec(ctx, `UPDATE cmdb.model_revision SET state='deprecated' WHERE model_revision_id=$1 AND state='published'`, rev); err != nil {
					t.Errorf("retire optic fixture: %v", err)
				}
			})
			exec(`INSERT INTO cmdb.product_model(model_id,manufacturer_id,model_name,catalog_scope,model_type) VALUES($1,$2,'Typed auxiliary fixture','global','optic')`, optic, manufacturer)
			exec(`INSERT INTO cmdb.model_variant(variant_id,model_id,name,entity_scope,catalog_scope) VALUES($1,$2,'Optic','optic','global')`, variantID, optic)
			exec(`INSERT INTO cmdb.model_revision(model_revision_id,model_id,variant_id,revision_label,catalog_scope,created_by) VALUES($1,$2,$3,'aux-v1','global',$4)`, rev, optic, variantID, user)
			exec(`UPDATE cmdb.model_revision SET state='published',published_at=now(),published_by=$2 WHERE model_revision_id=$1`, rev, user)
			found, err := svc.LookupImports(ctx, p, pr, nil, []ports.ImportLookup{{ItemID: "optic", AssetType: "other", AssetSubtype: "optic", ModelName: "Typed auxiliary fixture"}, {ItemID: "wrong", AssetType: "server", ModelRevisionID: &rev}})
			if err != nil || len(found) != 2 {
				t.Fatal(found, err)
			}
			for _, match := range found {
				if match.ItemID == "optic" && (len(match.Models) != 1 || match.Models[0] != rev) {
					t.Fatal("auxiliary omitted", match)
				}
				if match.ItemID == "wrong" && len(match.Models) != 0 {
					t.Fatal("incompatible explicit template matched", match)
				}
			}
			kinds, err := svc.ImportModelTypes(ctx, p, []uuid.UUID{rev})
			if err != nil || kinds[rev] != "optic" {
				t.Fatal("classification requires legacy metadata", kinds, err)
			}
		})
		rack := create("rack-a", "rack", &modelRevision)
		applyRelation := func(q ports.ImportRelationQuery) ports.ImportResult {
			t.Helper()
			plans, e := svc.PlanImportRelations(ctx, p, pr, nil, []ports.ImportRelationQuery{q})
			if e != nil {
				t.Fatal(e)
			}
			plan := plans[q.ItemID]
			if plan.Issue != "" {
				t.Fatal(plan)
			}
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			v, e := svc.ApplyImportRelation(ctx, tx, p, evidence, pr, nil, plan)
			if e != nil {
				tx.Rollback(ctx)
				t.Fatal(e)
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			return v
		}
		applyRelation(ports.ImportRelationQuery{ItemID: "port-a", Kind: "port", AssetID: &result.CIID, AssetName: "server-a", EndpointName: "eth1", PortKind: "ethernet", SupportedSpeeds: []int{100000000000}})
		applyRelation(ports.ImportRelationQuery{ItemID: "port-b", Kind: "port", AssetID: &otherAsset.CIID, AssetName: "server-b", EndpointName: "eth1", PortKind: "ethernet", SupportedSpeeds: []int{100000000000}})
		link := applyRelation(ports.ImportRelationQuery{ItemID: "link", Kind: "physical_connection", EndpointA: "server-a/eth1", EndpointB: "server-b/eth1"})
		if e = pool.QueryRow(ctx, `SELECT provenance->0->>'source_system' FROM cmdb.connection_period WHERE connection_id=$1`, link.CIID).Scan(&source); e != nil || source != "kickoff" {
			t.Fatal("connection origin", source, e)
		}

		t.Run("actual wiring reuses planned port identities", func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			r := importContext(ctx, &p)
			ref := evidence.EvidenceIDs[0].String()
			at := time.Now().UTC().Add(-time.Millisecond)
			var endpoints []uuid.UUID
			for _, asset := range []uuid.UUID{result.CIID, otherAsset.CIID} {
				var id uuid.UUID
				err = tx.QueryRow(ctx, `SELECT ci_id FROM cmdb.network_port_period WHERE owner_asset_id=$1 AND name='eth1' AND fact_state='planned'`, asset).Scan(&id)
				if err != nil {
					t.Fatal(err)
				}
				port := c.CmdbPortRecord{Name: "swp1", PortKind: "ethernet", SupportedSpeedBps: []int{100000000000}}
				if _, err = svc.applyEndpoint(r, tx, tenant, asset, at, id, "port", port.Name, nil, "observed", at, ref, nil, nil, port); err != nil {
					t.Fatal(err)
				}
				endpoints = append(endpoints, id)
			}
			observed, err := svc.applyConnection(r, tx, c.CmdbConnectionCreate{
				ConnectionType: "physical", ATerminationPointCiId: endpoints[0], ZTerminationPointCiId: endpoints[1],
				FactState: "observed", ValidFrom: at, SourceRef: ref,
			})
			if err != nil {
				t.Fatal(err)
			}
			var actual, planning string
			err = tx.QueryRow(ctx, `SELECT a.fact_state,p.fact_state
 FROM cmdb.connection_period a CROSS JOIN cmdb.connection_period p
 WHERE a.connection_id=$1 AND p.connection_id=$2 AND p.recorded_to IS NULL`, observed.ID, link.CIID).Scan(&actual, &planning)
			if err != nil || actual != "observed" || planning != "planned" {
				t.Fatalf("fact layers: observed=%q planned=%q: %v", actual, planning, err)
			}
		})

		t.Run("planning cable preserves explicit tray owner", func(t *testing.T) {
			root := create("qualified-rack", "server", nil)
			tray := create("qualified-rack/tray-01", "server", nil)
			peer := create("qualified-peer", "switch", nil)
			for _, item := range []struct {
				owner      ports.ImportResult
				name, port string
			}{
				{root, "qualified-rack", "tray-01/p1"},
				{root, "qualified-rack", "tray-02/p1"},
				{tray, "qualified-rack/tray-01", "p1"},
				{peer, "qualified-peer", "p1"},
			} {
				applyRelation(ports.ImportRelationQuery{ItemID: "port", Kind: "port", AssetID: &item.owner.CIID,
					AssetName: item.name, EndpointName: item.port, PortKind: "ethernet", SupportedSpeeds: []int{400_000_000_000}})
			}
			link := applyRelation(ports.ImportRelationQuery{ItemID: "link", Kind: "physical_connection",
				EndpointA: "qualified-rack/tray-01/p1", EndpointB: "qualified-peer/p1",
				SourceEndpointOwners: [2]string{"qualified-rack/tray-01", "qualified-peer"}})
			var a, b uuid.UUID
			if err := pool.QueryRow(ctx, `SELECT owner_asset_a_id,owner_asset_b_id FROM cmdb.connection_period WHERE connection_id=$1`, link.CIID).Scan(&a, &b); err != nil || a != tray.CIID || b != peer.CIID {
				t.Fatal("connection owner", a, b, err)
			}
			plans, err := svc.PlanImportRelations(ctx, p, pr, nil, []ports.ImportRelationQuery{
				{ItemID: "root", Kind: "port", AssetID: &root.CIID, AssetName: "qualified-rack", EndpointName: "tray-02/p1"},
				{ItemID: "missing", Kind: "physical_connection", EndpointA: "qualified-rack/tray-02/p1", EndpointB: "qualified-peer/p1",
					SourceEndpointOwners: [2]string{"qualified-rack/tray-02", "qualified-peer"}},
			})
			if err != nil || plans["missing"].Issue != "CONNECTION_ENDPOINTS_REQUIRED" {
				t.Fatal("unexpected fallback for missing owner", plans["missing"], err)
			}
		})

		t.Run("source slot and breakout keep homonymous ports distinct", func(t *testing.T) {
			q := ports.ImportRelationQuery{ItemID: "scoped-link", Kind: "physical_connection", EndpointA: "server-a/eth1", EndpointB: "server-b/eth1",
				EndpointAScope: ports.EndpointScope{Slot: "slot-1"}, EndpointBScope: ports.EndpointScope{Channel: "1"}}
			first := applyRelation(q)
			q.EndpointAScope.Slot = "slot-2"
			q.EndpointBScope.Channel = "2"
			second := applyRelation(q)
			if first.CIID == second.CIID || first.CIID == link.CIID || second.CIID == link.CIID {
				t.Fatal("scoped source endpoints collapsed into an existing connection")
			}
			if reused := applyRelation(q); reused.CIID != second.CIID {
				t.Fatal("qualified endpoint pair was not reused")
			}
		})

		t.Run("generic physical planning ports preserve unknown technology", func(t *testing.T) {
			for _, owner := range []struct {
				id   uuid.UUID
				name string
			}{{result.CIID, "server-a"}, {otherAsset.CIID, "server-b"}} {
				applyRelation(ports.ImportRelationQuery{ItemID: owner.name + "-generic", Kind: "port", AssetID: &owner.id, AssetName: owner.name, EndpointName: "generic-planned", PortKind: "physical", SupportedSpeeds: []int{100000000000}})
			}
			link := applyRelation(ports.ImportRelationQuery{ItemID: "generic-link", Kind: "physical_connection", EndpointA: "server-a/generic-planned", EndpointB: "server-b/generic-planned"})
			var technology string
			if e := pool.QueryRow(ctx, `SELECT technology FROM cmdb.physical_connection WHERE ci_id=$1`, link.CIID).Scan(&technology); e != nil || technology != "unknown" {
				t.Fatal("generic port became an invalid protocol", technology, e)
			}
			plan, e := svc.PlanImportRelations(ctx, p, pr, nil, []ports.ImportRelationQuery{{ItemID: "reuse-planning-port", Kind: "port", AssetID: &result.CIID, AssetName: "server-a", EndpointName: "generic-planned", PortKind: "ethernet", SupportedSpeeds: []int{100000000000}}})
			if e != nil || plan["reuse-planning-port"].Issue != "" || plan["reuse-planning-port"].NoChangeCIID == nil {
				t.Fatal("rerunning a plan rejected its own stable generic endpoint", plan, e)
			}
			var portID uuid.UUID
			if e = pool.QueryRow(ctx, `SELECT ci_id FROM cmdb.network_port_period WHERE owner_asset_id=$1 AND name='generic-planned'`, result.CIID).Scan(&portID); e != nil {
				t.Fatal(e)
			}
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			now := time.Now().UTC()
			observed := c.CmdbPortRecord{Name: "swp7s1", PortKind: "ethernet", SupportedSpeedBps: []int{400000000000}}
			if _, e = svc.applyEndpoint(importContext(ctx, &p), tx, tenant, result.CIID, now, portID, "port", observed.Name, nil, "observed", now, evidence.EvidenceIDs[0].String(), nil, nil, observed); e != nil {
				t.Fatal(e)
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			plan, e = svc.PlanImportRelations(ctx, p, pr, nil, []ports.ImportRelationQuery{{ItemID: "reuse-renamed-port", Kind: "port", AssetID: &result.CIID, AssetName: "server-a", EndpointName: "generic-planned", PortKind: "ethernet", SupportedSpeeds: []int{100000000000}}})
			reused := plan["reuse-renamed-port"]
			if e != nil || reused.NoChangeCIID == nil || reused.Revisions[portID.String()] == 0 {
				t.Fatal("discovery alias lost the stable planning port", plan, e)
			}
			linkPlan := ports.ImportRelationQuery{ItemID: "replay-link", Kind: "physical_connection", EndpointA: "server-a/generic-planned", EndpointB: "server-b/generic-planned"}
			if replayed := applyRelation(linkPlan); replayed.CIID != link.CIID {
				t.Fatal("replay duplicated the original connection", replayed)
			}

		})

		t.Run("reviewed details survive optional model and geometry gaps", func(t *testing.T) {
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			details := ports.ReviewedImportDetails{EntityType: "device", ModelName: "unpublished-source-model", RackName: "source-rack", UStart: 27, DeviceRole: "leaf", Engineering: map[string]string{"device.alias": "source-name"}}
			enriched, e := svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, result, details)
			if e != nil {
				t.Fatal(e)
			}
			var model, role string
			var position float64
			if e = tx.QueryRow(ctx, `SELECT attributes->'reviewed_import'->>'model_name',attributes->>'device_role',(attributes->'reviewed_import'->>'u_start')::float FROM cmdb.asset WHERE ci_id=$1`, result.CIID).Scan(&model, &role, &position); e != nil || model != details.ModelName || role != "leaf" || position != 27 {
				t.Fatal(model, role, position, e)
			}
			again, e := svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, enriched, details)
			if e != nil || again.Revision != enriched.Revision {
				t.Fatal("duplicate enrichment", again, e)
			}
			initial := ports.ReviewedImportDetails{EntityType: "physical_connection", Engineering: map[string]string{"network.technology": "ethernet"}}
			registered, e := svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, link, initial)
			if e != nil {
				t.Fatal(e)
			}
			cableDetails := ports.ReviewedImportDetails{EntityType: "physical_connection", Engineering: map[string]string{"cable.model": "reviewed-cable", "cable.length": "15m", "cable.speed": "400G", "endpoint_a.module.model": "reviewed-module"}}
			connected, e := svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, registered, cableDetails)
			if e != nil {
				t.Fatal(e)
			}
			var length, speed int64
			var origin, module string
			if e = tx.QueryRow(ctx, `SELECT p.length_mm,p.rated_speed_bps,p.provenance->0->>'source_system',a.attributes->'reviewed_import'->'engineering'->>'endpoint_a.module.model' FROM cmdb.physical_connection l JOIN cmdb.cable_period p ON p.cable_id=l.cable_id JOIN cmdb.asset a ON a.ci_id=l.cable_id WHERE l.ci_id=$1 AND p.recorded_to IS NULL AND p.valid_to IS NULL`, connected.CIID).Scan(&length, &speed, &origin, &module); e != nil || length != 15000 || speed != 400000000000 || origin != "kickoff" || module != "reviewed-module" {
				t.Fatal(length, speed, origin, module, e)
			}
			replay, e := svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, connected, cableDetails)
			if e != nil || replay.CIID != registered.CIID || replay.CIID != connected.CIID {
				t.Fatal("connection duplicated", replay, e)
			}

			var rackID uuid.UUID
			if e = tx.QueryRow(ctx, `SELECT (attributes->'reviewed_import'->>'rack_id')::uuid FROM cmdb.asset WHERE ci_id=$1`, result.CIID).Scan(&rackID); e != nil {
				t.Fatal(e)
			}
			details.UHeight = 2
			details.MountingFace = "front"
			if _, e = svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, enriched, details); e != nil {
				t.Fatal("optional rack catalog blocked known planned position", e)
			}

			var old int
			if e = tx.QueryRow(ctx, `SELECT count(*) FROM cmdb.connection_period WHERE connection_id=$1`, link.CIID).Scan(&old); e != nil || old == 0 {
				t.Fatal("history lost", e)
			}
		})
		applyRelation(ports.ImportRelationQuery{ItemID: "placement", Kind: "rack_placement", AssetID: &result.CIID, RackID: &rack.CIID, UStart: 1, UHeight: 2, MountingFace: "front"})
		if e = pool.QueryRow(ctx, `SELECT provenance->0->>'source_system' FROM cmdb.rack_placement_period WHERE asset_id=$1 AND recorded_to IS NULL`, result.CIID).Scan(&source); e != nil || source != "kickoff" {
			t.Fatal("placement origin", source, e)
		}
		plans, e := svc.PlanImportRelations(ctx, p, pr, nil, []ports.ImportRelationQuery{{ItemID: "overlap", Kind: "rack_placement", AssetID: &otherAsset.CIID, RackID: &rack.CIID, UStart: 1, UHeight: 2, MountingFace: "front"}})
		if e != nil {
			t.Fatal(e)
		}
		tx, e = pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = svc.ApplyImportRelation(ctx, tx, p, evidence, pr, nil, plans["overlap"]); e == nil {
			t.Fatal("rack overlap accepted")
		}
		tx.Rollback(ctx)
		t.Run("generated PDU does not materialize a shadow rack", func(t *testing.T) {
			pdu := create("generated-pdu-before-rack", "pdu", nil)
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			const rackName = "generated-rack-after-pdu"
			_, err = svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, pdu, ports.ReviewedImportDetails{
				EntityType: "device", RackName: rackName, GeneratedPlanning: true,
				Engineering: map[string]string{"location.rack_resource_key": "R-PDU", "power.feed_reference": "A"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			rack := create(rackName, "rack", nil)
			var count int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.project_ci_assignment a JOIN cmdb.ci c USING(tenant_id,ci_id)
				WHERE a.tenant_id=$1 AND a.project_id=$2 AND c.display_name=$3`, tenant, pr, rackName).Scan(&count); err != nil || count != 1 {
				t.Fatal("duplicate generated rack", rack.CIID, count, err)
			}
		})

		t.Run("planned location resolves same rack labels by resource key", func(t *testing.T) {
			first := create("R01", "rack", &modelRevision)
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			key := "p4:room-B-R01"
			second, err := svc.ApplyImport(ctx, tx, p, evidence, ports.ImportChange{ProjectID: pr, Assign: true, ModelRevisionID: &modelRevision, Asset: &c.CmdbAssetCreate{
				DisplayName: "R01", AssetType: "rack", FactState: "planned", PlannedAssetKey: &key,
			}})
			if err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			plans, err := svc.PlanImportRelations(ctx, p, pr, nil, []ports.ImportRelationQuery{
				{ItemID: "room-A", Kind: "rack_placement", AssetID: &otherAsset.CIID, RackName: "R01",
					RackPlanningKey: "p4:R01", RackResourceKey: "room-A-R01", UStart: 12, UHeight: 2, MountingFace: "front"},
				{ItemID: "room-B", Kind: "rack_placement", AssetID: &otherAsset.CIID, RackName: "R01",
					RackPlanningKey: key, RackResourceKey: "room-B-R01", UStart: 12, UHeight: 2, MountingFace: "front"},
			})
			if err != nil || plans["room-A"].Placement == nil || plans["room-B"].Placement == nil ||
				plans["room-A"].Placement.RackCiId != first.CIID || plans["room-B"].Placement.RackCiId != second.CIID {
				t.Fatal("planned rack identity mismatch", plans, err)
			}
		})

		t.Run("compute trace uses captured SU, plane and rack facts", func(t *testing.T) {
			withDetails := func(out ports.ImportResult, kind, role string, fields map[string]string) {
				t.Helper()
				tx, err := pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback(ctx)
				if _, err = svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, out, ports.ReviewedImportDetails{EntityType: kind, DeviceRole: role, Engineering: fields}); err != nil {
					t.Fatal(err)
				}
				if err = tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
			}
			withDetails(result, "device", "gpu_compute", map[string]string{
				"network.group": "training", "network.compute_unit": "dgx-b300-spectrum/SU-1",
				"network.compute_reference": "dgx-b300-spectrum", "network.compute_reference_nodes": "64", "network.compute_cluster": "QA-Cluster",
				"network.compute_gpu_count": "8", "power.planned_device_w": "15000",
				"location.rack_resource_key": "r-a", "power.planned_psu_feeds": `["B","A"]`,
			})
			withDetails(rack, "device", "", map[string]string{
				"location.rack_resource_key": "r-a", "location.failure_domain": "power-A",
				"facility.power.A": "A", "facility.liquid_cooling.CDU1": "CDU1",
				"power.declared_feeds":    `[{"feed_key":"A","capacity_w":50000,"existing_load_w":0,"failure_domain":"power-A"},{"feed_key":"B","capacity_w":50000,"existing_load_w":0,"failure_domain":"power-B"}]`,
				"power.planning_coverage": "n_minus_one_capacity_only", "power.planned_feed_loads_w": `{"A":7500,"B":7500}`,
				"power.planned_feed_failover_loads_w": `{"A":15000,"B":15000}`,
			})
			pdu := create("pdu-a", "pdu", nil)
			withDetails(pdu, "device", "", map[string]string{"location.rack_resource_key": "r-a", "power.feed_reference": "A", "power.available_outlets": "12"})
			leaf := create("leaf-twin", "switch", nil)
			spine := create("spine-a", "switch", nil)
			withDetails(leaf, "device", "leaf", nil)
			withDetails(spine, "device", "spine", nil)
			for _, item := range []struct {
				a, b                ports.ImportResult
				an, bn, port, plane string
			}{
				{result, leaf, "server-a", "leaf-twin", "twin-a", "A"},
				{result, leaf, "server-a", "leaf-twin", "twin-b", "B"},
				{leaf, spine, "leaf-twin", "spine-a", "spine-a", "A"},
			} {
				applyRelation(ports.ImportRelationQuery{ItemID: "a", Kind: "port", AssetID: &item.a.CIID, AssetName: item.an, EndpointName: item.port, PortKind: "ethernet", SupportedSpeeds: []int{400_000_000_000},
					PortPlanning: &c.CmdbPlannedPortTopology{TemplatePath: "cluster/OSFP1"}})
				applyRelation(ports.ImportRelationQuery{ItemID: "b", Kind: "port", AssetID: &item.b.CIID, AssetName: item.bn, EndpointName: item.port, PortKind: "ethernet", SupportedSpeeds: []int{400_000_000_000}})
				q := ports.ImportRelationQuery{ItemID: "edge", Kind: "physical_connection", EndpointA: item.an + "/" + item.port, EndpointB: item.bn + "/" + item.port}
				edge := applyRelation(q)
				if item.port == "twin-a" {
					// Prove both the existing draft path and the direct confirmed path use distinct, stable endpoint pairs.
					applyRelation(ports.ImportRelationQuery{ItemID: "direct-a", Kind: "port", AssetID: &item.a.CIID, AssetName: item.an, EndpointName: "direct-a", PortKind: "ethernet", SupportedSpeeds: []int{400_000_000_000}})
					applyRelation(ports.ImportRelationQuery{ItemID: "direct-b", Kind: "port", AssetID: &item.b.CIID, AssetName: item.bn, EndpointName: "direct-b", PortKind: "ethernet", SupportedSpeeds: []int{400_000_000_000}})
					direct := ports.ImportRelationQuery{ItemID: "direct", Kind: "physical_connection", EndpointA: item.an + "/direct-a", EndpointB: item.bn + "/direct-b"}
					plans, err := svc.PlanImportRelations(ctx, p, pr, nil, []ports.ImportRelationQuery{direct})
					if err != nil || plans["direct"].Connection == nil {
						t.Fatal(err, plans)
					}
					plan := plans["direct"]
					plan.NewPlanningCableName = "Planned direct cable"
					fields := map[string]string{"network.planning_source": "interactive", "network.planning_usage": "oob", "cable.length": "7m"}
					plan.NewConnectionPlanning = fields
					tx, err := pool.Begin(ctx)
					if err != nil {
						t.Fatal(err)
					}
					committed, err := svc.ApplyImportRelation(ctx, tx, p, evidence, pr, nil, plan)
					if err == nil {
						committed, err = svc.ApplyImportDetails(ctx, tx, p, evidence, pr, nil, committed, ports.ReviewedImportDetails{
							EntityType: "physical_connection", GeneratedPlanning: true, Engineering: fields,
						})
					}
					if err != nil {
						tx.Rollback(ctx)
						t.Fatal(err)
					}
					if err := tx.Commit(ctx); err != nil {
						t.Fatal(err)
					}
					var copies, periods, length int
					var purpose string
					err = pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM cmdb.physical_connection p WHERE p.tenant_id=l.tenant_id AND p.endpoint_a_id=l.endpoint_a_id AND p.endpoint_b_id=l.endpoint_b_id),
 (SELECT count(*) FROM cmdb.connection_period WHERE connection_id=l.ci_id), cp.length_mm,
 (SELECT planning_network_purpose FROM cmdb.connection_period WHERE connection_id=l.ci_id AND recorded_to IS NULL)
 FROM cmdb.physical_connection l JOIN cmdb.cable_period cp ON cp.tenant_id=l.tenant_id AND cp.cable_id=l.cable_id
 WHERE l.ci_id=$1 AND cp.recorded_to IS NULL`, committed.CIID).Scan(&copies, &periods, &length, &purpose)
					if err != nil || copies != 1 || periods != 1 || length != 7000 || purpose != "oob" {
						t.Fatal("direct connection did not retain its stable CI and planning fields", copies, periods, length, purpose, err)
					}
				}
				withDetails(edge, "physical_connection", "", map[string]string{
					"network.group": "training", "network.planning_plane": item.plane,
					"network.planning_rail": "1", "network.planning_line_rate_bps": "400000000000",
					"network.planning_source": "interactive", "network.planning_family": "compute",
					"network.planning_usage": "roce", "network.technology": "ethernet",
					"network.planning_endpoint_a_affinity": `{"model_revision_id":"` + modelRevision.String() + `","gpu_slot":0,"nic_label":"test-nic","source_url":"https://example.invalid/fixture"}`,
				})
			}
			manifest, err := svc.CaptureEngineeringRevision(ctx, p, uuid.NewString(), c.CmdbRevisionCreate{ProjectId: pr, ValidAt: time.Now(), SourceRevisionIds: []string{"compute-trace-fixture"}})
			if err != nil {
				t.Fatal(err)
			}
			read := func(section string, dst any) {
				t.Helper()
				r := httptest.NewRequest("GET", "/cmdb/revisions/x/engineering?section="+section, nil)
				r = r.WithContext(iam.WithPrincipal(r.Context(), &p))
				r.SetPathValue("revisionId", manifest.CmdbRevision.RevisionId.String())
				r.Header.Set("X-Project-ID", pr.String())
				w := httptest.NewRecorder()
				if err := svc.revisionEngineering(w, r); err != nil {
					t.Fatal(section, err)
				}
				if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
					t.Fatal(section, w.Body.String(), err)
				}
			}
			var units c.CmdbRevisionComputeUnitsPage
			read("compute_units", &units)
			if len(units.Items) != 1 || units.Items[0].NodeCount != 1 || units.Items[0].GpuCount == nil || *units.Items[0].GpuCount != 8 || units.Items[0].ClusterId == nil {
				t.Fatalf("incorrect SU rollup: %+v", units)
			}
			var members c.CmdbRevisionComputeMembersPage
			read("compute_members&compute_unit_id="+units.Items[0].UnitId.String(), &members)
			if len(members.Items) != 1 || members.Items[0].Facility.RackId == nil || *members.Items[0].Facility.RackId != rack.CIID ||
				len(members.Items[0].Facility.PduAssetIds) != 1 || len(members.Items[0].Facility.CoolingZones) != 1 {
				t.Fatalf("incorrect member facility: %+v", members)
			}
			var resources c.CmdbRevisionPlanningRackResourcesPage
			read("planning_rack_resources&asset_id="+rack.CIID.String(), &resources)
			if len(resources.Items) != 1 || len(resources.Items[0].Feeds) != 2 || len(resources.Items[0].Zones) != 2 ||
				len(resources.Items[0].Pdus) != 1 || resources.Items[0].Pdus[0].FeedId == nil {
				t.Fatalf("rack resource relationships were lost: %+v", resources)
			}
			res := resources.Items[0]
			feeds := map[string]uuid.UUID{}
			for _, f := range res.Feeds {
				feeds[f.FeedKey] = f.FeedId
				if f.ProjectedLoadW == nil || *f.ProjectedLoadW != 7500 || f.ProjectedFailoverLoadW == nil || *f.ProjectedFailoverLoadW != 15000 {
					t.Fatalf("planned feed loads were lost: %+v", f)
				}
			}
			if *res.Pdus[0].FeedId != feeds["A"] || res.PlannedPsuAssignments == nil ||
				len(*res.PlannedPsuAssignments) != 2 || res.PowerCoverage == nil || *res.PowerCoverage != "n_minus_one_capacity_only" {
				t.Fatalf("planned PSU relationships were lost: %+v", res)
			}
			for i, assignment := range *res.PlannedPsuAssignments {
				key := []string{"B", "A"}[i]
				if assignment.AssetId != result.CIID || assignment.FeedId != feeds[key] || assignment.FeedKey != key || assignment.PsuOrdinal != i+1 {
					t.Fatalf("planned PSU references the wrong device or feed: %+v", assignment)
				}
			}
			var fabrics c.CmdbRevisionPlanningFabricsPage
			read("planning_fabrics", &fabrics)
			if len(fabrics.Items) != 1 || fabrics.Items[0].ConnectionCount != 3 || len(fabrics.Items[0].PlaneIds) != 2 {
				t.Fatalf("planned fabric membership was lost: %+v", fabrics)
			}
			var fabricLinks c.CmdbRevisionConnectionsPage
			read("connections&planning_fabric_id="+fabrics.Items[0].FabricId.String(), &fabricLinks)
			for _, link := range fabricLinks.Items {
				if link.PlanningRoceVersion == nil || *link.PlanningRoceVersion != 2 {
					t.Fatal("frozen RoCE member lost protocol version", link.ConnectionId)
				}
			}
			if len(fabricLinks.Items) != 3 || fabricLinks.Items[0].PlanningNetworkPurpose == nil ||
				*fabricLinks.Items[0].PlanningNetworkPurpose != "roce" {
				t.Fatalf("fixed Fabric member query dropped confirmed connection facts: %+v", fabricLinks)
			}
			var plannedPorts c.CmdbRevisionPortsPage
			read("ports", &plannedPorts)
			foundTopology := false
			for _, p := range plannedPorts.Items {
				foundTopology = foundTopology || p.PlanningTopology != nil && p.PlanningTopology.TemplatePath == "cluster/OSFP1"
			}
			if !foundTopology {
				t.Fatal("fixed port facts omitted the confirmed template path")
			}
			var planes c.CmdbRevisionComputePlanesPage
			read("compute_planes", &planes)
			for _, plane := range planes.Items {
				if plane.Isolation != "shared" || plane.SharedSwitchCount != 1 || plane.SharedHostNicCount != 1 {
					t.Fatalf("common resources were lost: %+v", plane)
				}
			}
			var trace c.CmdbRevisionComputeTracePage
			read("compute_trace&asset_id="+result.CIID.String(), &trace)
			if len(planes.Items) != 2 || len(trace.Items) != 3 {
				t.Fatalf("wrong trace or plane count: %+v / %+v", trace, planes)
			}
			for _, link := range trace.Items {
				if link.Connection.PhysicalPortAId == nil || link.Connection.PlanningLineRateBps == nil ||
					*link.Connection.PlanningLineRateBps != 400_000_000_000 ||
					(link.Hop == "leaf_spine" && (link.Connection.PlanningPlane == nil || *link.Connection.PlanningPlane != "A")) {
					t.Fatalf("trace hop lacks its exact endpoint or mixes planes: %+v", link)
				}
			}
		})
		applyRelation(ports.ImportRelationQuery{ItemID: "move", Kind: "rack_placement", Action: "replace", AssetID: &result.CIID, RackID: &rack.CIID, UStart: 5, UHeight: 2, MountingFace: "front"})
		applyRelation(ports.ImportRelationQuery{ItemID: "remove-placement", Kind: "rack_placement", Action: "remove", AssetID: &result.CIID, RackID: &rack.CIID})
		applyRelation(ports.ImportRelationQuery{ItemID: "remove-link", Kind: "physical_connection", Action: "remove", EndpointA: "server-a/eth1", EndpointB: "server-b/eth1"})
		var active int
		if e = pool.QueryRow(ctx, `SELECT count(*) FROM cmdb.connection_period WHERE connection_id=$1 AND recorded_to IS NULL AND valid_to IS NULL`, link.CIID).Scan(&active); e != nil || active != 0 {
			t.Fatal("connection close lost temporal boundary", active, e)
		}
	})

}
