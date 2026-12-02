package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/database"
)

func (s *Service) commitIPPlan(r *http.Request, tx pgx.Tx, d ipDraft) (uuid.UUID, error) {
	if d.IpPlanRevisionId != nil {
		return *d.IpPlanRevisionId, nil
	}
	if e := s.checkDomainForProject(r, tx, d.ProjectId, d.DeploymentId, d.AddressDomainId, true); e != nil {
		return uuid.Nil, e
	}
	items, e := loadDraftItems(r, tx, d.DraftId)
	if e != nil {
		return uuid.Nil, e
	}
	validation, e := s.validateIPItems(r, tx, d, items)
	if e != nil {
		return uuid.Nil, e
	}
	if !validation.Valid {
		return uuid.Nil, &ipConflict{validation}
	}
	rev := uuid.New()
	// 在地址域锁内复用已分配给同一接口、相同掩码的地址。批量写入、事实版本和回执同事务提交。
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.ip_assignment(assignment_id,tenant_id,project_id,deployment_id,address_domain_id,interface_id,address,prefix_length,address_usage,state,fact_state,provenance_ref,source_import_id,revision_id)
 SELECT gen_random_uuid(),$2,$3,$4,$5,(item->>'interface_id')::uuid,(item->>'ip_address')::inet,(item->>'prefix_length')::int,item->>'address_usage',item->>'assignment_state',item->>'fact_state',item->>'provenance_ref',$6,$7 FROM cmdb.ip_plan_draft_item i WHERE draft_id=$1 AND NOT EXISTS(SELECT 1 FROM cmdb.ip_assignment a WHERE a.address_domain_id=$5 AND a.address=(item->>'ip_address')::inet AND a.state<>'released')`, d.DraftId, d.Tenant, d.ProjectId, d.DeploymentId, d.AddressDomainId, d.Source, rev)
	if e != nil {
		return uuid.Nil, e
	}
	var assets []uuid.UUID
	e = tx.QueryRow(r.Context(), `SELECT array_agg(DISTINCT i.owner_asset_id) FROM cmdb.network_interface_period i JOIN cmdb.ip_plan_draft_item di ON i.ci_id=(di.item->>'interface_id')::uuid WHERE di.draft_id=$1 AND i.tenant_id=$2 AND i.recorded_to IS NULL AND i.valid_to IS NULL`, d.DraftId, d.Tenant).Scan(&assets)
	if e != nil {
		return uuid.Nil, e
	}
	src := []string{d.DraftId.String(), rev.String()}
	if d.Base != nil {
		src = append(src, d.Base.String())
	}
	captured, e := s.captureRevision(r, tx, c.CmdbRevisionCreate{ProjectId: d.ProjectId, DeploymentId: d.DeploymentId, AssetIds: &assets, ValidAt: time.Now().UTC(), SourceRevisionIds: src}, "cmdb.ipam.manage", "cmdb.ipam.read", false, true, rev)
	if e != nil {
		return uuid.Nil, e
	}
	var manifest c.CmdbRevisionResponse
	if e = json.Unmarshal(captured.Body, &manifest); e != nil {
		return uuid.Nil, e
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.ip_plan_revision(revision_id,draft_id,cmdb_revision_id,snapshot_hash) VALUES($1,$2,$3,$4)`, rev, d.DraftId, captured.ID, manifest.Data.CmdbRevision.SnapshotHash)
	if e != nil {
		return uuid.Nil, e
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.ip_plan_revision_item(revision_id,item_id,assignment) SELECT $1,i.item_id,`+assignmentJSON+` FROM cmdb.ip_plan_draft_item i JOIN cmdb.ip_assignment a ON a.address_domain_id=$2 AND a.address=(i.item->>'ip_address')::inet AND a.interface_id=(i.item->>'interface_id')::uuid AND a.state<>'released' WHERE i.draft_id=$3`, rev, d.AddressDomainId, d.DraftId)
	if e != nil {
		return uuid.Nil, e
	}
	_, e = tx.Exec(r.Context(), `WITH events AS(INSERT INTO cmdb.ci_change_event(event_id,tenant_id,ci_id,aggregate_revision,event_type,changed_fields,actor_id) SELECT gen_random_uuid(),i.tenant_id,i.ci_id,i.revision,'IPPlanCommitted',ARRAY['ip_assignment'],$2 FROM cmdb.ci i WHERE i.tenant_id=$3 AND i.ci_id IN(SELECT (item->>'interface_id')::uuid FROM cmdb.ip_plan_draft_item WHERE draft_id=$1) RETURNING *) INSERT INTO integration.outbox_event(event_id,tenant_id,aggregate_ci_id,aggregate_revision,event_type) SELECT event_id,tenant_id,ci_id,aggregate_revision,event_type FROM events`, d.DraftId, iam.Current(r).UserID, d.Tenant)
	if e != nil {
		return uuid.Nil, e
	}
	val, e := json.Marshal(validation)
	if e != nil {
		return uuid.Nil, e
	}
	_, e = tx.Exec(r.Context(), "UPDATE cmdb.ip_plan_draft SET state='committed',committed_id=$2,validation=$3 WHERE draft_id=$1", d.DraftId, rev, val)
	return rev, e
}

type ipConflict struct{ c.CmdbIPPlanValidationResponse }

func (e *ipConflict) Error() string { return "IPAM_CONFLICT" }

func (s *Service) revisionPage(r *http.Request, db database.DBTX, id uuid.UUID) (v c.CmdbIPPlanRevision, err error) {
	v.IpPlanRevisionId = id
	err = db.QueryRow(r.Context(), `SELECT d.draft_id,d.revision,d.project_id,d.deployment_id,d.address_domain_id,v.cmdb_revision_id,v.snapshot_hash,v.created_at FROM cmdb.ip_plan_revision v JOIN cmdb.ip_plan_draft d USING(draft_id) WHERE v.revision_id=$1 AND d.tenant_id=$2`, id, iam.Current(r).TenantID).Scan(&v.SourceDraftId, &v.SourceDraftRevision, &v.ProjectId, &v.DeploymentId, &v.AddressDomainId, &v.CmdbRevisionId, &v.SnapshotHash, &v.CreatedAt)
	if err == pgx.ErrNoRows {
		return v, iam.Missing
	}
	if err != nil {
		return
	}
	if err = s.checkDomainForProject(r, db, v.ProjectId, v.DeploymentId, v.AddressDomainId, false); err != nil {
		return
	}
	cur, b, limit, err := catalogCursor(r, "ip-plan-revision:"+id.String())
	if err != nil {
		return
	}
	rows, err := db.Query(r.Context(), "SELECT item_id,assignment FROM cmdb.ip_plan_revision_item WHERE revision_id=$1 AND item_id>$2 ORDER BY item_id LIMIT $3", id, cur.Key, limit+1)
	if err != nil {
		return
	}
	defer rows.Close()
	v.Assignments = []c.CmdbIPAssignment{}
	v.ItemResults = []c.CmdbBulkItemResult{}
	for rows.Next() {
		var key string
		var a c.CmdbIPAssignment
		if err = rows.Scan(&key, &a); err != nil {
			return
		}
		if len(v.Assignments) == limit {
			v.HasMore = true
			v.NextCursor = nextCatalogCursor(b, v.ItemResults[limit-1].ItemId, uuid.Nil)
			break
		}
		v.Assignments = append(v.Assignments, a)
		v.ItemResults = append(v.ItemResults, c.CmdbBulkItemResult{ItemId: key, ResultRef: &a.AssignmentId, Status: "succeeded"})
	}
	return v, rows.Err()
}
func (s *Service) getIPRevision(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "revisionId")
	if e != nil {
		return e
	}
	v, e := s.revisionPage(r, s.IAM.Pool, id)
	if e == nil {
		w.Header().Set("ETag", `"`+v.SnapshotHash+`"`)
		iam.JSON(w, 200, c.CmdbIPPlanRevisionResponse{Data: v})
	}
	return e
}
func (s *Service) commitIPDraft(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "draftId")
	if e != nil {
		return e
	}
	expected, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var in c.CmdbIPPlanCommit
	if iam.Decode(r, &in) != nil || int64(in.ExpectedRevision) != expected {
		return iam.Invalid
	}
	res, e := s.command(r, "ipam.draft.commit:"+id.String(), in, func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.ipDraft(r, tx, id, true); return e }, func(tx pgx.Tx) (commandResult, error) {
		var res commandResult
		d, e := s.ipDraft(r, tx, id, true)
		if e != nil {
			return res, e
		}
		if d.Revision != in.ExpectedRevision {
			return res, failure(412, "STALE_DRAFT", "The draft has been edited")
		}
		rev, e := s.commitIPPlan(r, tx, d)
		if e != nil {
			return res, e
		}
		v, e := s.revisionPage(r, tx, rev)
		if e != nil {
			return res, e
		}
		var count int
		if e = tx.QueryRow(r.Context(), "SELECT count(*) FROM cmdb.ip_plan_revision_item WHERE revision_id=$1", rev).Scan(&count); e != nil {
			return res, e
		}
		raw, e := json.Marshal(c.CmdbIPPlanCommitResponse{AcceptedCount: count, SucceededCount: count, DraftId: id, DraftRevision: d.Revision, IpPlanRevisionId: rev, CmdbRevisionId: v.CmdbRevisionId, SnapshotHash: v.SnapshotHash, Items: v.ItemResults, NextCursor: v.NextCursor, HasMore: v.HasMore})
		return commandResult{ID: id, Body: raw, Status: 200}, e
	})
	if conflict, ok := e.(*ipConflict); ok {
		iam.JSON(w, 409, map[string]any{"error": map[string]any{"code": "IPAM_CONFLICT", "message": "Review conflicting addresses", "details": conflict.CmdbIPPlanValidationResponse}})
		return nil
	}
	if e == nil {
		iam.JSON(w, res.Status, res.Body)
	}
	return e
}

// VerifyIPPlanBindings validates the fixed scope of every referenced commit.
// A release can retain earlier, independently committed groups in the same domain.
func (s *Service) VerifyIPPlanBindings(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, base uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	r := importContext(ctx, &p)
	rows, e := s.IAM.Pool.Query(ctx, `SELECT d.address_domain_id,v.revision_id FROM cmdb.ip_plan_revision v JOIN cmdb.ip_plan_draft d USING(draft_id) WHERE d.tenant_id=$1 AND d.project_id=$2 AND d.deployment_id IS NOT DISTINCT FROM $3::uuid AND (d.base_revision_id=$4 OR v.cmdb_revision_id=$4) AND v.revision_id=ANY($5)`, p.TenantID, project, dep, base, ids)
	if e != nil {
		return e
	}
	domains := map[uuid.UUID]bool{}
	members := map[uuid.UUID]bool{}
	for rows.Next() {
		var domain, rev uuid.UUID
		if e = rows.Scan(&domain, &rev); e != nil {
			rows.Close()
			return e
		}
		domains[domain] = true
		members[rev] = true
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	if len(members) != len(ids) {
		return failure(422, "IP_PLAN_SCOPE_MISMATCH", "Select a committed address revision for this project and planning version")
	}
	for d := range domains {
		if e = s.checkDomainForProject(r, s.IAM.Pool, project, dep, d, false); e != nil {
			return e
		}
	}
	return nil
}

// ProvisionIPBindings reads the confirmed attachment and routing policy from the immutable IP revisions.
func (s *Service) ProvisionIPBindings(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, base uuid.UUID, refs []uuid.UUID) ([]k.KickoffHostAddress, error) {
	if e := s.VerifyIPPlanBindings(ctx, p, project, dep, base, refs); e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (asset_id,attachment_id,assignment->>'address_family') asset_id,attachment_id,(assignment->>'ip_address')||'/'||(assignment->>'prefix_length'),host(gateway),source_cidr::text,route_table,rule_priority FROM cmdb.ip_plan_revision_item JOIN cmdb.ip_plan_revision rev USING(revision_id) WHERE revision_id=ANY($1) AND attachment_id IS NOT NULL ORDER BY asset_id,attachment_id,assignment->>'address_family',rev.created_at DESC,revision_id DESC`, refs)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v k.KickoffHostAddress, err error) {
		err = r.Scan(&v.AssetId, &v.AttachmentId, &v.Cidr, &v.Gateway, &v.SourceCidr, &v.RouteTable, &v.RulePriority)
		return
	})
}
