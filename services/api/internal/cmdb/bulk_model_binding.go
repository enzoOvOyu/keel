package cmdb

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"net/http"
)

func (s *Service) bulkBindModels(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbBulkModelBindingCreate
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if in.ModelRevisionId == uuid.Nil || len(in.Items) == 0 || len(in.Items) > 200 {
		return iam.Invalid
	}
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, item := range in.Items {
		if item.AssetId == uuid.Nil || item.Revision < 1 || seen[item.AssetId] {
			return iam.Invalid
		}
		seen[item.AssetId] = true
		ids = append(ids, item.AssetId)
	}
	canRead, e := s.tenantCatalogRead(r)
	if e != nil {
		return e
	}
	authorize := func(tx pgx.Tx, _ uuid.UUID) error {
		for _, id := range ids {
			if _, e := s.authorize(r, tx, id, "cmdb.assets.update"); e != nil {
				return e
			}
			if e := s.writeScope(r, tx, id); e != nil {
				return e
			}
		}
		return nil
	}
	result, e := s.command(r, "cmdb.asset.bulk_model_binding", in, authorize, func(tx pgx.Tx) (commandResult, error) {
		if e := authorize(tx, uuid.Nil); e != nil {
			return commandResult{}, e
		}
		if _, e := tx.Exec(r.Context(), `SELECT ci_id FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=ANY($2::uuid[]) ORDER BY ci_id FOR UPDATE`, iam.Current(r).TenantID, ids); e != nil {
			return commandResult{}, e
		}
		out := contract.CmdbBulkResult{BatchId: uuid.New(), AcceptedCount: len(in.Items), Items: []contract.CmdbBulkItemResult{}}
		for _, item := range in.Items {
			savepoint, e := tx.Begin(r.Context())
			if e != nil {
				return commandResult{}, e
			}
			_, e = s.applyModelBinding(r, savepoint, item.AssetId, int64(item.Revision), contract.CmdbModelBindingCreate{ModelRevisionId: in.ModelRevisionId, Reason: in.Reason}, canRead)
			entry := contract.CmdbBulkItemResult{ItemId: item.AssetId.String(), Status: "succeeded", ResultRef: &item.AssetId}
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
					code = "MODEL_BINDING_CONSTRAINT"
					message = "Binding conflicts with existing engineering facts"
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
