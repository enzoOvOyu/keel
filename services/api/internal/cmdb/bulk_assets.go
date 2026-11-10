package cmdb

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
)

func (s *Service) bulkUpdateAssets(w http.ResponseWriter, r *http.Request) error {
	type bulkItem struct {
		ID       uuid.UUID
		Revision *int
		Patch    contract.CmdbAssetPatch
	}
	items := []bulkItem{}
	var payload any
	permission, operation := "cmdb.assets.update", "cmdb.asset.bulk_update"
	retiring := strings.HasSuffix(r.URL.Path, "/retire/bulk")
	assigning := strings.HasSuffix(r.URL.Path, "/project-assignments/bulk")
	reason := ""
	var assignment contract.CmdbProjectCIAssignmentCreate
	switch {
	case retiring:
		var request contract.CmdbBulkRetirementCreate
		if e := iam.Decode(r, &request); e != nil {
			return e
		}
		if strings.TrimSpace(request.Reason) == "" || len(request.Items) < 1 || len(request.Items) > 200 {
			return iam.Invalid
		}
		reason = request.Reason
		payload = request
		permission = "cmdb.assets.retire"
		operation = "cmdb.asset.bulk_retire"
		for _, item := range request.Items {
			revision := item.Revision
			items = append(items, bulkItem{ID: item.AssetId, Revision: &revision})
		}
	case assigning:
		var request contract.CmdbBulkAssignmentCreate
		if e := iam.Decode(r, &request); e != nil {
			return e
		}
		if request.ProjectId == uuid.Nil || request.ValidFrom.IsZero() || request.DeploymentId != nil && *request.DeploymentId == uuid.Nil || len(request.Items) < 1 || len(request.Items) > 200 {
			return iam.Invalid
		}
		assignment = contract.CmdbProjectCIAssignmentCreate{ProjectId: request.ProjectId, DeploymentId: request.DeploymentId, ValidFrom: request.ValidFrom, Reason: request.Reason}
		payload = request
		operation = "cmdb.asset.bulk_assign"
		iam.EngineeringAudit(r, &assignment.ProjectId, assignment.DeploymentId)
		for _, item := range request.Items {
			revision := item.Revision
			items = append(items, bulkItem{ID: item.AssetId, Revision: &revision})
		}
	default:
		var request contract.CmdbAssetBulkUpdate
		if e := iam.Decode(r, &request); e != nil {
			return e
		}
		payload = request
		if len(request.Items) == 0 || len(request.Items) > 1000 {
			return iam.Invalid
		}
		for _, item := range request.Items {
			items = append(items, bulkItem{ID: item.AssetId, Revision: item.Revision, Patch: item.Patch})
		}
	}
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, item := range items {
		if item.ID == uuid.Nil || seen[item.ID] {
			return iam.Invalid
		}
		seen[item.ID] = true
		ids = append(ids, item.ID)
	}
	// One request-level grant snapshot; item/root and destination checks still run in the transaction.
	access, e := s.scope(r, permission)
	if e != nil {
		return e
	}
	r = r.WithContext(context.WithValue(r.Context(), accessScopeKey{permission}, access))
	authorize := func(tx pgx.Tx, _ uuid.UUID) error {
		if assigning {
			if e := s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), assignment.ProjectId, assignment.DeploymentId, "cmdb.assets.update", true); e != nil {
				return e
			}
		}
		for _, id := range ids {
			if _, e := s.authorize(r, tx, id, permission); e != nil {
				return e
			}
			if e := s.writeScope(r, tx, id); e != nil {
				return e
			}
		}
		return nil
	}
	result, e := s.command(r, operation, payload, authorize, func(tx pgx.Tx) (commandResult, error) {
		if e := authorize(tx, uuid.Nil); e != nil {
			return commandResult{}, e
		}
		if _, e := tx.Exec(r.Context(), `SELECT ci_id FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=ANY($2::uuid[]) ORDER BY ci_id FOR UPDATE`, iam.Current(r).TenantID, ids); e != nil {
			return commandResult{}, e
		}
		out := contract.CmdbBulkResult{BatchId: uuid.New(), AcceptedCount: len(items), Items: []contract.CmdbBulkItemResult{}}
		for _, item := range items {
			savepoint, e := tx.Begin(r.Context())
			if e != nil {
				return commandResult{}, e
			}
			if item.Revision == nil || *item.Revision < 1 {
				e = failure(412, "REVISION_REQUIRED", "Each item requires its current asset revision")
			} else if assigning {
				_, e = s.applyAssignment(r, savepoint, item.ID, int64(*item.Revision), assignment)
			} else if retiring {
				_, e = s.applyRetirement(r, savepoint, item.ID, int64(*item.Revision), contract.CmdbLifecycleTransition{Reason: reason})
			} else {
				e = s.applyAssetPatch(r, savepoint, item.ID, int64(*item.Revision), item.Patch)
			}
			entry := contract.CmdbBulkItemResult{ItemId: item.ID.String(), Status: "succeeded", ResultRef: &item.ID}
			if e != nil {
				if rollback := savepoint.Rollback(r.Context()); rollback != nil {
					return commandResult{}, rollback
				}
				var f *iam.Failure
				var db *pgconn.PgError
				code, message := "", ""
				if errors.As(e, &f) {
					code = f.Code
					message = f.Message
					if f.Status == 409 || f.Status == 412 {
						entry.Status = "conflict"
					} else {
						entry.Status = "failed"
					}
				} else if errors.As(e, &db) && (db.Code == "23514" || db.Code == "23P01" || db.Code == "23505") {
					code = "ASSET_UPDATE_CONSTRAINT"
					message = "Update conflicts with existing engineering facts"
					entry.Status = "conflict"
				} else {
					return commandResult{}, e
				}
				entry.ErrorCode = &code
				entry.Message = &message
				entry.ResultRef = nil
				out.FailedCount++
			} else {
				if e = savepoint.Commit(r.Context()); e != nil {
					return commandResult{}, e
				}
				out.SucceededCount++
			}
			out.Items = append(out.Items, entry)
		}
		body, e := json.Marshal(out)
		return commandResult{ID: out.BatchId, Status: 200, Body: body}, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, json.RawMessage(result.Body))
	return nil
}
