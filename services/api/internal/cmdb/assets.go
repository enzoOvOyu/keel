package cmdb

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

func assetValue(c database.CmdbCi, a database.CmdbAsset) contract.CmdbAsset {
	out := contract.CmdbAsset{AssetId: c.CiID, CiId: c.CiID, TenantId: c.TenantID, DisplayName: c.DisplayName, AssetType: a.AssetType, LifecycleState: contract.CmdbLifecycleState(c.LifecycleState), Revision: int(c.Revision), FactState: contract.CmdbFactState(a.FactState), CreatedAt: &c.CreatedAt.Time, UpdatedAt: &c.UpdatedAt.Time, Provenance: []contract.CmdbProvenanceRef{}}
	if a.ParentAssetID.Valid {
		id := uuid.UUID(a.ParentAssetID.Bytes)
		out.ParentAssetId = &id
	}
	if a.AssemblyTemplatePath.Valid {
		out.AssemblyTemplatePath = &a.AssemblyTemplatePath.String
	}
	if a.DeviceSubtype.Valid {
		out.DeviceSubtype = &a.DeviceSubtype.String
	}
	_ = json.Unmarshal(a.Provenance, &out.Provenance)
	var details struct {
		Source *contract.CmdbReviewedImportDetails `json:"reviewed_import"`
		Role   *string                             `json:"device_role"`
	}
	_ = json.Unmarshal(a.Attributes, &details)
	out.SourceDetails = details.Source
	out.DeviceRole = details.Role
	if (out.DeviceRole == nil || *out.DeviceRole == "") && details.Source != nil && details.Source.Engineering != nil {
		if role := (*details.Source.Engineering)["device.role"]; role != "" {
			out.DeviceRole = &role
		}
	}
	return out
}
func (s *Service) asset(r *http.Request, db database.DBTX, id uuid.UUID) (contract.CmdbAsset, error) {
	q := database.New(db)
	c, e := q.CMDBGetCI(r.Context(), database.CMDBGetCIParams{TenantID: *iam.Current(r).TenantID, CiID: id})
	if e != nil {
		return contract.CmdbAsset{}, e
	}
	a, e := q.CMDBGetAsset(r.Context(), database.CMDBGetAssetParams{TenantID: c.TenantID, CiID: id})
	if e != nil {
		return contract.CmdbAsset{}, e
	}
	value := assetValue(c, a)
	var assignments []uuid.UUID
	e = db.QueryRow(r.Context(), `SELECT coalesce(array_agg(assignment_id),'{}'::uuid[]) FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND ci_id=$2 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()`, c.TenantID, id).Scan(&assignments)
	value.ProjectAssignments = &assignments
	if e != nil {
		return value, e
	}
	e = db.QueryRow(r.Context(), `SELECT mb.model_revision_id,pm.manufacturer_id FROM (SELECT 1) anchor LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=$1 AND mb.asset_id=$2 AND mb.recorded_to IS NULL AND tstzrange(mb.valid_from,mb.valid_to,'[)') @> now() LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id LEFT JOIN cmdb.product_model pm ON pm.model_id=mr.model_id`, c.TenantID, id).Scan(&value.ModelRevisionId, &value.ManufacturerId)

	return value, e
}
func (s *Service) getAsset(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	if _, e = s.authorize(r, s.IAM.Pool, id, "cmdb.assets.read"); e != nil {
		return e
	}
	a, e := s.asset(r, s.IAM.Pool, id)
	if e != nil {
		return e
	}
	values := []contract.CmdbAsset{a}
	s.enrichDeliveryProgress(r, values)
	a = values[0]
	etag(w, int64(a.Revision))
	iam.JSON(w, 200, contract.CmdbAssetResponse{Data: a})
	return nil
}
func (s *Service) getCI(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "ciId")
	if e != nil {
		return e
	}
	if _, e = s.authorize(r, s.IAM.Pool, id, "cmdb.assets.read"); e != nil {
		return e
	}
	c, e := database.New(s.IAM.Pool).CMDBGetCI(r.Context(), database.CMDBGetCIParams{TenantID: *iam.Current(r).TenantID, CiID: id})
	if e != nil {
		return e
	}
	etag(w, c.Revision)
	iam.JSON(w, 200, contract.CmdbCIResponse{Data: contract.CmdbCI{CiId: c.CiID, TenantId: c.TenantID, CiType: c.CiType, DisplayName: c.DisplayName, LifecycleState: contract.CmdbLifecycleState(c.LifecycleState), Revision: int(c.Revision)}})
	return nil
}

func (s *Service) createAsset(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbAssetCreate
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e := validatePlanningAsset(&in); e != nil {
		return e
	}
	principal := iam.Current(r)
	project, deployment, e := s.IAM.SessionEngineering(r.Context(), principal)
	if e != nil {
		return e
	}
	if project == nil {
		return failure(409, "PROJECT_CONTEXT_REQUIRED", "Select a project before creating an asset")
	}
	iam.EngineeringAudit(r, project, deployment)
	result, e := s.command(r, "cmdb.asset.create", in, func(tx pgx.Tx, id uuid.UUID) error { _, e := s.authorize(r, tx, id, "cmdb.assets.create"); return e }, func(tx pgx.Tx) (commandResult, error) {
		for _, p := range in.Provenance {
			if p.AuthorityPolicyRevision != authorityRevision {
				return commandResult{}, failure(409, "POLICY_REVISION_MISMATCH", "Refresh the authority policy before creating new facts")
			}
		}
		if e := s.Projects.CheckEngineeringScope(r.Context(), tx, principal, *project, deployment, "cmdb.assets.create", true); e != nil {
			return commandResult{}, e
		}
		if in.PlannedAssetKey != nil {
			if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, principal.TenantID.String()+project.String()+strings.TrimSpace(*in.PlannedAssetKey)); e != nil {
				return commandResult{}, e
			}
		}
		id := uuid.New()
		q := database.New(tx)
		c, e := q.CMDBCreateCI(r.Context(), database.CMDBCreateCIParams{CiID: id, TenantID: *principal.TenantID, CiType: in.AssetType, DisplayName: in.DisplayName, LifecycleState: "planned"})
		if e != nil {
			return commandResult{}, e
		}
		planning := id.String()
		if in.PlannedAssetKey != nil {
			planning = strings.TrimSpace(*in.PlannedAssetKey)
			if planning == "" {
				return commandResult{}, iam.Invalid
			}
		}
		provenance, _ := json.Marshal(in.Provenance)
		subtype := pgtype.Text{}
		if in.DeviceSubtype != nil {
			subtype = pgtype.Text{String: *in.DeviceSubtype, Valid: true}
		}
		e = q.CMDBCreateAsset(r.Context(), database.CMDBCreateAssetParams{CiID: id, TenantID: *principal.TenantID, AssetType: in.AssetType, DeviceSubtype: subtype, FactState: "planned", PlannedAssetKey: planning, Provenance: provenance, Attributes: []byte(`{}`)})
		if e != nil {
			return commandResult{}, e
		}
		if in.ParentAssetId != nil {
			var assigned bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND project_id=$2 AND ci_id=$3 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now())`, principal.TenantID, project, in.ParentAssetId).Scan(&assigned); e != nil {
				return commandResult{}, e
			}
			if !assigned {
				return commandResult{}, failure(422, "ASSEMBLY_PARENT_SCOPE_MISMATCH", "Assembly parent must belong to this project")
			}
			if _, e := s.authorize(r, tx, *in.ParentAssetId, "cmdb.assets.update"); e != nil {
				return commandResult{}, e
			}
			if _, e := tx.Exec(r.Context(), `UPDATE cmdb.asset SET parent_asset_id=$3,assembly_template_path=$4 WHERE tenant_id=$1 AND ci_id=$2`, principal.TenantID, id, in.ParentAssetId, in.AssemblyTemplatePath); e != nil {
				return commandResult{}, e
			}
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.pending_asset_access(tenant_id,ci_id,creator_id,authorization_project_id,authorization_deployment_id,planned_asset_key) VALUES($1,$2,$3,$4,$5,$6)`, principal.TenantID, id, principal.UserID, project, deployment, planning)
		if e != nil {
			return commandResult{}, e
		}
		if e = s.change(r, tx, id, c.Revision, "AssetCreated", []string{"display_name", "asset_type", "fact_state"}); e != nil {
			return commandResult{}, e
		}
		a, e := s.asset(r, tx, id)
		if e != nil {
			return commandResult{}, e
		}
		data, _ := json.Marshal(contract.CmdbAssetResponse{Data: a})
		return commandResult{Body: data, Status: 201, ID: id}, nil
	})
	if e != nil {
		return e
	}
	var response contract.CmdbAssetResponse
	_ = json.Unmarshal(result.Body, &response)
	etag(w, int64(response.Data.Revision))
	iam.JSON(w, result.Status, result.Body)
	return nil
}
func (s *Service) updateAsset(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	revision, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var in contract.CmdbAssetPatch
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e = validateAssetPatch(in); e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "cmdb.asset.update", id.String(), func(tx pgx.Tx) error {
		return s.applyAssetPatch(r, tx, id, revision, in)
	})
	if e != nil {
		return e
	}
	return s.getAsset(w, r)
}

func validateAssetPatch(in contract.CmdbAssetPatch) error {
	if in.DeviceRole != nil {
		*in.DeviceRole = strings.TrimSpace(*in.DeviceRole)
		if *in.DeviceRole == "" {
			return iam.Invalid
		}
	}
	if in.Attributes != nil && len(*in.Attributes) > 0 {
		return failure(422, "EXTENSION_SCHEMA_REQUIRED", "Extensions require a registered type schema")
	}
	if in.DisplayName != nil {
		*in.DisplayName = strings.TrimSpace(*in.DisplayName)
		if *in.DisplayName == "" {
			return iam.Invalid
		}
	}
	return nil
}
func (s *Service) applyAssetPatch(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, in contract.CmdbAssetPatch) error {
	if e := validateAssetPatch(in); e != nil {
		return e
	}

	q := database.New(tx)
	c, e := q.CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: *iam.Current(r).TenantID, CiID: id})
	if e != nil {
		return e
	}
	if _, e := s.authorize(r, tx, id, "cmdb.assets.update"); e != nil {
		return e
	}
	if c.Revision != revision {
		return failure(412, "REVISION_MISMATCH", "Reload this asset before saving")
	}
	if in.LifecycleState != nil && string(*in.LifecycleState) != c.LifecycleState {
		return failure(422, "LIFECYCLE_TRANSITION_REQUIRED", "Lifecycle changes require transition evidence")
	}
	if e = s.writeScope(r, tx, id); e != nil {
		return e
	}
	if in.DeviceRole != nil {
		var state string
		if e = tx.QueryRow(r.Context(), `SELECT fact_state FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id).Scan(&state); e != nil {
			return e
		}
		if state != "planned" {
			return failure(422, "OBSERVATION_REQUIRED", "Observed roles require the observation workflow")
		}
		_, e = tx.Exec(r.Context(), `UPDATE cmdb.asset SET attributes=jsonb_set(coalesce(attributes,'{}'::jsonb),'{device_role}',to_jsonb($3::text)) WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id, *in.DeviceRole)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET display_name=coalesce($3,display_name),revision=revision+1,updated_at=now() WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id, in.DisplayName)
	if e != nil {
		return e
	}
	_, e = tx.Exec(r.Context(), `UPDATE cmdb.asset SET device_subtype=coalesce($3,device_subtype) WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, id, in.DeviceSubtype)
	if e != nil {
		return e
	}
	return s.change(r, tx, id, c.Revision+1, "AssetUpdated", []string{"display_name", "device_subtype", "device_role"})
}

type listCursor struct {
	Scope string    `json:"scope"`
	Key   string    `json:"key"`
	ID    uuid.UUID `json:"id"`
}

const assetJSON = `jsonb_build_object('ci_id',c.ci_id,'asset_id',c.ci_id,'tenant_id',c.tenant_id,'display_name',c.display_name,'asset_type',a.asset_type,'parent_asset_id',a.parent_asset_id,'assembly_template_path',a.assembly_template_path,'source_details',a.attributes->'reviewed_import','device_role',coalesce(nullif(a.attributes->>'device_role',''),a.attributes#>>'{reviewed_import,engineering,device.role}'),'device_subtype',a.device_subtype,'lifecycle_state',c.lifecycle_state,'fact_state',a.fact_state,'revision',c.revision,'provenance',a.provenance,'created_at',c.created_at,'updated_at',c.updated_at,'model_revision_id',mb.model_revision_id,'manufacturer_id',pm.manufacturer_id,'project_assignments',(SELECT coalesce(jsonb_agg(pa.assignment_id),'[]'::jsonb) FROM cmdb.project_ci_assignment pa WHERE pa.ci_id=c.ci_id AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now()))`

func (s *Service) listAssets(w http.ResponseWriter, r *http.Request) error {
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return e
	}
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		limit, e = strconv.Atoi(raw)
		if e != nil || limit < 1 || limit > 200 {
			return iam.Invalid
		}
	}
	sort := q.Get("sort")
	if sort == "" {
		sort = "display_name"
	}
	columns := map[string]string{"display_name": "c.display_name", "created_at": "c.created_at", "updated_at": "c.updated_at", "lifecycle_state": "c.lifecycle_state"}
	column, ok := columns[sort]
	if !ok {
		return iam.Invalid
	}
	keyColumn, cursorColumn := column, "$12"
	if sort == "created_at" || sort == "updated_at" {
		keyColumn = "to_char(" + column + " AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS.US')"
		cursorColumn = "(nullif($12,'')::timestamp AT TIME ZONE 'UTC')"
	}
	order := q.Get("order")
	if order == "" {
		order = "asc"
	}
	if order != "asc" && order != "desc" {
		return iam.Invalid
	}
	compare := ">"
	if order == "desc" {
		compare = "<"
	}
	project := q.Get("project_id")
	if path := r.PathValue("projectId"); path != "" {
		project = path
	}
	role := q.Get("assignment_role")
	var deployment *uuid.UUID
	if raw := q.Get("deployment_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil || role != "spare" {
			return iam.Invalid
		}
		deployment = &id
	}
	if role != "" && (role != "spare" || project == "") {
		return iam.Invalid
	}
	if project != "" {
		id, e := uuid.Parse(project)
		if e != nil || id == uuid.Nil {
			return iam.Invalid
		}
		if role == "spare" {
			if e := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, iam.Current(r), id, deployment, "cmdb.assets.read", false); e != nil {
				return e
			}
		} else if !s.IAM.Allowed(r.Context(), scope.Actor, "cmdb.assets.read", &scope.Tenant, &id, nil) {
			return iam.Denied
		}
	}
	rackID := q.Get("rack_id")
	if rackID != "" {
		rid, err := uuid.Parse(rackID)
		if err != nil || rid == uuid.Nil {
			return iam.Invalid
		}
		if _, err = s.authorize(r, s.IAM.Pool, rid, "cmdb.assets.read"); err != nil {
			return err
		}
	}
	fingerprint, _ := json.Marshal([]any{scope.Tenant, scope.Actor, json.RawMessage(scope.Grants), json.RawMessage(scope.Pending), scope.TenantGrant, project, q.Get("q"), q.Get("asset_type"), q.Get("lifecycle_state"), q.Get("fact_state"), sort, order, limit, q.Get("model_id"), q.Get("manufacturer_id"), rackID, role, deployment})
	binding := base64.RawURLEncoding.EncodeToString(iam.Digest(string(fingerprint)))
	cursor := listCursor{}
	if raw := q.Get("cursor"); raw != "" {
		data, e := base64.RawURLEncoding.DecodeString(raw)
		if e != nil || json.Unmarshal(data, &cursor) != nil || cursor.ID == uuid.Nil {
			return iam.Invalid
		}
		if cursor.Scope != binding {
			return failure(409, "CURSOR_SCOPE_MISMATCH", "Filters or authorization changed; restart the list")
		}
	}
	searchPrefix, searchFilter := "", " AND $7::text=''"
	if searchTerm(q.Get("q")) != "" {
		// Resolve matching asset IDs once, rather than probing all identity paths for every asset row.
		searchPrefix = `WITH search_assets AS MATERIALIZED (
 SELECT n.ci_id FROM cmdb.ci n JOIN cmdb.asset a USING(tenant_id,ci_id) WHERE n.tenant_id=$1 AND n.display_name ILIKE '%'||$7||'%'
 UNION SELECT a.ci_id FROM cmdb.asset a WHERE a.tenant_id=$1 AND a.ci_id=CASE WHEN $7 ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN $7::uuid ELSE NULL END
 UNION SELECT b.asset_id FROM cmdb.model_binding_period b JOIN cmdb.model_revision mr USING(model_revision_id) JOIN cmdb.product_model pm USING(model_id) WHERE b.tenant_id=$1 AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> now() AND pm.model_name ILIKE '%'||$7||'%'
 UNION SELECT e.ci_id FROM cmdb.external_ref e WHERE e.tenant_id=$1 AND lower(e.normalized_value)=lower($7) AND e.recorded_to IS NULL AND tstzrange(e.valid_from,e.valid_to,'[)') @> now()
 UNION SELECT n.owner_asset_id FROM cmdb.external_ref e JOIN cmdb.network_interface_period n ON n.tenant_id=e.tenant_id AND n.ci_id=e.ci_id WHERE e.tenant_id=$1 AND lower(e.normalized_value)=lower($7) AND e.recorded_to IS NULL AND tstzrange(e.valid_from,e.valid_to,'[)') @> now() AND n.recorded_to IS NULL AND tstzrange(n.valid_from,n.valid_to,'[)') @> now()
 UNION SELECT h.root_asset_id FROM cmdb.external_ref e JOIN cmdb.hardware_component_period h ON h.tenant_id=e.tenant_id AND h.ci_id=e.ci_id WHERE e.tenant_id=$1 AND lower(e.normalized_value)=lower($7) AND e.recorded_to IS NULL AND tstzrange(e.valid_from,e.valid_to,'[)') @> now() AND h.recorded_to IS NULL AND tstzrange(h.valid_from,h.valid_to,'[)') @> now()
 ) `
		searchFilter = " AND c.ci_id IN (SELECT ci_id FROM search_assets)"
	}
	sql := searchPrefix + `SELECT ` + keyColumn + `,c.ci_id,` + assetJSON + ` FROM cmdb.ci c JOIN cmdb.asset a USING(tenant_id,ci_id)
 LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=c.tenant_id AND mb.asset_id=c.ci_id AND mb.recorded_to IS NULL AND tstzrange(mb.valid_from,mb.valid_to,'[)') @> now()
 LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id LEFT JOIN cmdb.product_model pm ON pm.model_id=mr.model_id
 WHERE c.tenant_id=$1 AND ` + directVisibleCI + `
 AND ($6='' OR EXISTS(SELECT 1 FROM cmdb.project_ci_assignment pa WHERE pa.ci_id=c.ci_id AND pa.project_id::text=$6 AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now())
 OR EXISTS(SELECT 1 FROM cmdb.pending_asset_access pa WHERE pa.ci_id=c.ci_id AND pa.creator_id=$2 AND pa.consumed_at IS NULL AND pa.authorization_project_id::text=$6))
` + searchFilter + `
 AND ($17='' OR EXISTS(SELECT 1 FROM cmdb.rack_placement_period rp WHERE rp.tenant_id=c.tenant_id AND rp.asset_id=c.ci_id AND rp.rack_id::text=$17 AND rp.recorded_to IS NULL AND tstzrange(rp.valid_from,rp.valid_to,'[)') @> now()))
 AND ($15='' OR pm.model_id::text=$15) AND ($16='' OR pm.manufacturer_id::text=$16)
 AND ($8='' OR a.asset_type=$8) AND ($9='' OR c.lifecycle_state=$9) AND ($10='' OR a.fact_state=$10)
 AND ($18='' OR EXISTS(SELECT 1 FROM cmdb.project_ci_assignment pa
   WHERE pa.tenant_id=c.tenant_id AND pa.ci_id=c.ci_id AND pa.project_id=nullif($6,'')::uuid
   AND ($19::uuid IS NULL OR pa.deployment_id=$19) AND pa.assignment_role=$18
   AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now()))
 AND ($11='' OR (` + column + `,c.ci_id) ` + compare + ` (` + cursorColumn + `,$13::uuid)) ORDER BY ` + column + ` ` + order + `,c.ci_id ` + order + ` LIMIT $14`
	rows, e := s.IAM.Pool.Query(r.Context(), sql, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, project, searchTerm(q.Get("q")), q.Get("asset_type"), q.Get("lifecycle_state"), q.Get("fact_state"), q.Get("cursor"), cursor.Key, cursor.ID, limit+1, q.Get("model_id"), q.Get("manufacturer_id"), rackID, role, deployment)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbAssetListResponse{Items: []contract.CmdbAsset{}}
	last := cursor
	for rows.Next() {
		var key string
		var id uuid.UUID
		var data []byte
		if e = rows.Scan(&key, &id, &data); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var a contract.CmdbAsset
		if e = json.Unmarshal(data, &a); e != nil {
			return e
		}
		out.Items = append(out.Items, a)
		last = listCursor{Scope: binding, Key: key, ID: id}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		data, _ := json.Marshal(last)
		v := base64.RawURLEncoding.EncodeToString(data)
		out.NextCursor = &v
	}
	rows.Close()
	s.enrichDeliveryProgress(r, out.Items)
	if e = s.enrichAssetList(r, scope, out.Items); e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) writeScope(r *http.Request, tx pgx.Tx, id uuid.UUID) error {
	var project uuid.UUID
	var dep *uuid.UUID
	e := tx.QueryRow(r.Context(), `SELECT authorization_project_id,authorization_deployment_id FROM cmdb.pending_asset_access WHERE tenant_id=$1 AND ci_id=$2 AND creator_id=$3 AND consumed_at IS NULL`, iam.Current(r).TenantID, id, iam.Current(r).UserID).Scan(&project, &dep)
	if e == nil {
		return s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), project, dep, "cmdb.assets.create", true)
	}
	if e != pgx.ErrNoRows {
		return e
	}
	e = tx.QueryRow(r.Context(), `SELECT project_id,deployment_id FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND ci_id=$2 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()`, iam.Current(r).TenantID, id).Scan(&project, &dep)
	if e != nil {
		return e
	}
	iam.EngineeringAudit(r, &project, dep)
	return s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), project, dep, "cmdb.assets.update", true)
}

func validatePlanningAsset(in *contract.CmdbAssetCreate) error {
	return validatePlanningAssetSource(in, "manual")
}

// source is selected by the domain adapter, never by the HTTP caller.
func validatePlanningAssetSource(in *contract.CmdbAssetCreate, source string) error {
	if (in.ParentAssetId == nil) != (in.AssemblyTemplatePath == nil) {
		return iam.Invalid
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.DisplayName == "" || strings.TrimSpace(in.AssetType) == "" || in.FactState != "planned" || len(in.Provenance) == 0 {
		return iam.Invalid
	}
	if in.LifecycleState != nil && *in.LifecycleState != "planned" {
		return failure(422, "LIFECYCLE_TRANSITION_REQUIRED", "Create a planned asset before applying lifecycle evidence")
	}
	if in.Attributes != nil && len(*in.Attributes) > 0 {
		return failure(422, "EXTENSION_SCHEMA_REQUIRED", "Extensions require a registered type schema")
	}
	if in.ModelId != nil || in.ModelRevisionId != nil || in.ManufacturerId != nil || in.SerialNumber != nil {
		return failure(422, "MODEL_BINDING_REQUIRED", "Model and serial binding require the catalog and identity workflow")
	}
	for _, p := range in.Provenance {
		if string(p.SourceSystem) != source || strings.TrimSpace(p.EvidenceRef) == "" || p.SourceRevisionId == "" || p.ObservedAt.IsZero() || p.ReceivedAt.IsZero() || p.AuthorityPolicyRevision == uuid.Nil {
			return failure(422, "PROVENANCE_REQUIRED", "Planning requires evidence and the current authority policy")
		}
	}
	return nil
}
