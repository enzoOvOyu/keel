package cmdb

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

func (s *Service) bindModel(w http.ResponseWriter, r *http.Request) error {
	assetID, err := nonzeroID(r, "assetId")
	if err != nil {
		return err
	}
	revision, err := iam.Revision(r)
	if err != nil {
		return err
	}
	var in contract.CmdbModelBindingCreate
	if iam.Decode(r, &in) != nil || in.ModelRevisionId == uuid.Nil {
		return iam.Invalid
	}
	if _, err = s.authorize(r, s.IAM.Pool, assetID, "cmdb.assets.update"); err != nil {
		return err
	}
	canRead, err := s.tenantCatalogRead(r)
	if err != nil {
		return err
	}
	payload := struct {
		Asset    uuid.UUID
		Revision int64
		Input    contract.CmdbModelBindingCreate
	}{assetID, revision, in}
	result, err := s.command(r, "cmdb.asset.model_binding", payload, func(tx pgx.Tx, _ uuid.UUID) error {
		_, err := s.authorize(r, tx, assetID, "cmdb.assets.update")
		return err
	}, func(tx pgx.Tx) (commandResult, error) {
		return s.applyModelBinding(r, tx, assetID, revision, in, canRead)
	})
	if err != nil {
		return err
	}
	var response contract.CmdbModelBindingResponse
	if err = json.Unmarshal(result.Body, &response); err != nil {
		return err
	}
	etag(w, int64(response.Data.Revision))
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) applyModelBinding(r *http.Request, tx pgx.Tx, assetID uuid.UUID, revision int64, in contract.CmdbModelBindingCreate, canRead bool) (commandResult, error) {
	tenant := *iam.Current(r).TenantID
	ci, err := database.New(tx).CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: tenant, CiID: assetID})
	if err != nil {
		return commandResult{}, err
	}
	if _, err = s.authorize(r, tx, assetID, "cmdb.assets.update"); err != nil {
		return commandResult{}, err
	}
	if ci.Revision != revision {
		return commandResult{}, failure(412, "REVISION_MISMATCH", "Asset changed; preview the binding again")
	}
	if err = s.writeScope(r, tx, assetID); err != nil {
		return commandResult{}, err
	}
	var modelID uuid.UUID
	var state string
	err = tx.QueryRow(r.Context(), `SELECT model_id,state FROM cmdb.model_revision WHERE model_revision_id=$1 AND (tenant_id IS NULL OR(tenant_id=$2 AND $3)) FOR SHARE`, in.ModelRevisionId, tenant, canRead).Scan(&modelID, &state)
	if err != nil {
		return commandResult{}, err
	}
	if state != "published" {
		return commandResult{}, failure(422, "MODEL_NOT_PUBLISHED", "Choose a published model revision")
	}
	model, err := readRevision(r, tx, modelID, in.ModelRevisionId)
	if err != nil {
		return commandResult{}, err
	}
	if p := model.Specification.Infrastructure; p != nil && p.Category != "other" {
		var kind string
		if err = tx.QueryRow(r.Context(), `SELECT asset_type FROM cmdb.asset WHERE ci_id=$1 AND tenant_id=$2`, assetID, tenant).Scan(&kind); err != nil {
			return commandResult{}, err
		}
		if kind != string(p.Category) {
			return commandResult{}, failure(422, "MODEL_CATEGORY_MISMATCH", "Choose a model matching the asset category")
		}
	}
	var modelType, assetType, subtype string
	if err = tx.QueryRow(r.Context(), `SELECT m.model_type,a.asset_type,coalesce(a.device_subtype,'') FROM cmdb.product_model m JOIN cmdb.asset a ON a.ci_id=$2 WHERE m.model_id=$1`, model.ModelId, assetID).Scan(&modelType, &assetType, &subtype); err != nil {
		return commandResult{}, err
	}
	if !modelMatchesAsset(modelType, assetType, subtype) {
		return commandResult{}, failure(422, "MODEL_CATEGORY_MISMATCH", "Model and asset must share the same category")
	}

	items := expectedTemplates(model)
	var recorded time.Time
	if err = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&recorded); err != nil {
		return commandResult{}, err
	}
	effective := recorded
	if in.EffectiveAt != nil {
		effective = in.EffectiveAt.UTC()
	}
	bindingID := uuid.New()
	reason := ""
	if in.Reason != nil {
		reason = *in.Reason
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO cmdb.model_binding(binding_id,tenant_id,asset_id,model_revision_id,created_by,reason) VALUES($1,$2,$3,$4,$5,$6)`, bindingID, tenant, assetID, in.ModelRevisionId, iam.Current(r).UserID, reason)
	if err != nil {
		return commandResult{}, err
	}
	if err = closeRealizationPeriods(r, tx, tenant, assetID, nil, effective, recorded); err != nil {
		return commandResult{}, err
	}
	// 新绑定从 effective_at 生效。旧事实关闭 recorded range，保留左段；历史 known_at 仍能还原旧时间线。
	_, err = tx.Exec(r.Context(), `WITH closed AS(UPDATE cmdb.model_binding_period SET recorded_to=$4 WHERE tenant_id=$1 AND asset_id=$2 AND recorded_to IS NULL AND (valid_to IS NULL OR valid_to>$3) RETURNING *)
 INSERT INTO cmdb.model_binding_period(period_id,binding_id,tenant_id,asset_id,model_revision_id,valid_from,valid_to,recorded_from)
 SELECT gen_random_uuid(),binding_id,tenant_id,asset_id,model_revision_id,valid_from,$3,$4 FROM closed WHERE valid_from<$3`, tenant, assetID, effective, recorded)
	if err != nil {
		return commandResult{}, err
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO cmdb.model_binding_period(period_id,binding_id,tenant_id,asset_id,model_revision_id,valid_from,recorded_from) VALUES($1,$2,$3,$4,$5,$6,$7)`, uuid.New(), bindingID, tenant, assetID, in.ModelRevisionId, effective, recorded)
	if err != nil {
		return commandResult{}, placementError(err)
	}
	groups := map[string][][]any{}
	ids := []uuid.UUID{}
	for _, item := range items {
		expectation := uuid.New()
		kind := string(item.TemplateKind)
		groups[kind] = append(groups[kind], []any{expectation, tenant, assetID, bindingID, in.ModelRevisionId, item.TemplatePath, item.Quantity})
		if kind == "component" {
			ids = append(ids, expectation)
		}
	}
	for _, kind := range []string{"component", "slot", "interface", "port"} {
		rows := groups[kind]
		if len(rows) == 0 {
			continue
		}
		_, err = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "expected_" + kind}, []string{"expectation_id", "tenant_id", "asset_id", "binding_id", "model_revision_id", "template_path", "quantity"}, pgx.CopyFromRows(rows))
		if err != nil {
			return commandResult{}, err
		}
	}
	_, err = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, assetID, recorded)
	if err != nil {
		return commandResult{}, err
	}
	if err = s.change(r, tx, assetID, revision+1, "ModelBound", []string{"model_revision_id", "expected_structure"}); err != nil {
		return commandResult{}, err
	}
	response := contract.CmdbModelBindingResponse{Data: contract.CmdbModelBinding{AssetId: assetID, ModelRevisionId: in.ModelRevisionId, EffectiveAt: effective, Revision: int(revision + 1), ExpectedComponentIds: ids}}
	raw, err := json.Marshal(response)
	return commandResult{ID: assetID, Status: 200, Body: raw}, err
}
