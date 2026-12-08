package cmdb

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

const modelSpecificationJSON = `jsonb_strip_nulls(jsonb_build_object('u_height',m.u_height,'width_mm',m.width_mm,'height_mm',m.height_mm,'depth_mm',m.depth_mm,'weight_kg',m.weight_kg,'power_w',m.power_w,'gpu_memory_bytes',m.gpu_memory_bytes,'gpu_form_factor',m.gpu_form_factor,'mig_capable',m.mig_capable,'extensions',m.extensions-'keel.optical_shuffle.v1','optical_shuffle',m.extensions->'keel.optical_shuffle.v1','extension_schema_id',m.extension_schema_id,'infrastructure',(SELECT jsonb_strip_nulls(to_jsonb(ip)-'model_revision_id') FROM cmdb.infrastructure_profile ip WHERE ip.model_revision_id=m.model_revision_id)))`

const revisionJSON = `jsonb_build_object(
 'model_revision_id',m.model_revision_id,'model_id',m.model_id,'variant_id',m.variant_id,'revision_label',m.revision_label,'catalog_scope',m.catalog_scope,'tenant_id',m.tenant_id,'state',m.state,'created_at',m.created_at,'origin_project_id',m.origin_project_id,'based_on_revision_id',m.based_on_revision_id,
 'assembly_templates',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('template_path',template_path,'asset_type',asset_type,'quantity',quantity,'model_revision_id',member_model_revision_id,'port_template_prefix',port_template_prefix,'external_network_purposes',external_network_purposes,'u_positions',u_positions,'u_start',u_start,'u_step',u_step,'u_height',u_height,'mounting_face',mounting_face)) ORDER BY template_path) FROM cmdb.assembly_template WHERE model_revision_id=m.model_revision_id),'[]'),
 'specification',` + modelSpecificationJSON + `,
 'source_evidence',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('field_path',field_path,'source_url',source_url,'source_title',source_title,'source_revision',source_revision,'applicable_variant_id',applicable_variant_id,'captured_at',captured_at,'unit',unit,'review_state',review_state)) ORDER BY field_path,evidence_id) FROM cmdb.model_source_evidence WHERE model_revision_id=m.model_revision_id),'[]'),
 'component_templates',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('template_path',template_path,'component_type',component_type,'model_revision_id',component_model_revision_id,'quantity',quantity,'slot_template_ref',slot_template_ref)) ORDER BY template_path) FROM cmdb.component_template WHERE model_revision_id=m.model_revision_id),'[]'),
 'slot_templates',coalesce((SELECT jsonb_agg(jsonb_build_object('template_path',template_path,'slot_type',slot_type,'slot_name',slot_name,'capacity',capacity,'supported_component_types',supported_component_types) ORDER BY template_path) FROM cmdb.slot_template WHERE model_revision_id=m.model_revision_id),'[]'),
 'interface_templates',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('template_path',template_path,'component_template_ref',component_template_ref,'name',name,'interface_kind',interface_kind,'network_purpose',network_purpose)) ORDER BY template_path) FROM cmdb.interface_template WHERE model_revision_id=m.model_revision_id),'[]'),
 'port_templates',coalesce((SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('template_path',template_path,'component_template_ref',component_template_ref,'name',name,'port_kind',port_kind,'supported_speed_bps',supported_speed_bps,'connector',connector,'breakout_modes',(SELECT jsonb_agg(to_jsonb(b)-'model_revision_id'-'template_path' ORDER BY mode_name) FROM cmdb.port_breakout_mode b WHERE b.model_revision_id=p.model_revision_id AND b.template_path=p.template_path))) ORDER BY template_path) FROM cmdb.port_template p WHERE model_revision_id=m.model_revision_id),'[]'))`

// 停用版仍计入发布顺序。目录编号不参加工程快照、版本身份及写入 ETag。
const publicationNumberSQL = `CASE WHEN m.published_at IS NOT NULL THEN (
 SELECT count(*) FROM cmdb.model_revision prior WHERE prior.model_id=m.model_id AND prior.variant_id=m.variant_id
 AND (prior.published_at,prior.model_revision_id)<=(m.published_at,m.model_revision_id)
) END`

const catalogRevisionJSON = `(` + revisionJSON + `)||jsonb_strip_nulls(jsonb_build_object('publication_number',` + publicationNumberSQL + `))`

func readRevision(r *http.Request, db database.DBTX, model, id uuid.UUID) (contract.CmdbModelRevision, error) {
	var raw []byte
	var out contract.CmdbModelRevision
	err := db.QueryRow(r.Context(), `SELECT `+catalogRevisionJSON+` FROM cmdb.model_revision m WHERE m.model_id=$1 AND m.model_revision_id=$2`, model, id).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}
func revisionETag(v contract.CmdbModelRevision) string {
	v.PublicationNumber = nil
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}
func (s *Service) getRevision(w http.ResponseWriter, r *http.Request) error {
	model, err := s.catalogModel(r, false)
	if err != nil {
		return err
	}
	id, err := nonzeroID(r, "revisionId")
	if err != nil {
		return err
	}
	data, err := readRevision(r, s.IAM.Pool, model.ModelId, id)
	if err != nil {
		return err
	}
	w.Header().Set("ETag", revisionETag(data))
	iam.JSON(w, 200, contract.CmdbModelRevisionResponse{Data: data})
	return nil
}
func (s *Service) listRevisions(w http.ResponseWriter, r *http.Request) error {
	model, err := s.catalogModel(r, false)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	state := q.Get("state")
	if state != "" && state != "draft" && state != "candidate" && state != "pending_review" && state != "published" && state != "deprecated" {
		return iam.Invalid
	}
	var variant *uuid.UUID
	if raw := q.Get("variant_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return iam.Invalid
		}
		variant = &id
	}
	filter, _ := json.Marshal([]any{model.ModelId, variant, state})
	cursor, binding, limit, err := catalogCursor(r, "revisions:"+string(filter))
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT `+catalogRevisionJSON+` FROM cmdb.model_revision m WHERE m.model_id=$1 AND ($2::uuid IS NULL OR m.variant_id=$2) AND ($3='' OR m.state=$3) AND (m.revision_label,m.model_revision_id)>($4,$5) ORDER BY m.revision_label,m.model_revision_id LIMIT $6`, model.ModelId, variant, state, cursor.Key, cursor.ID, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := contract.CmdbModelRevisionListResponse{Items: []contract.CmdbModelRevision{}}
	for rows.Next() {
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var raw []byte
		var item contract.CmdbModelRevision
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &item); err != nil {
			return err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if out.HasMore {
		last := out.Items[len(out.Items)-1]
		out.NextCursor = nextCatalogCursor(binding, last.RevisionLabel, last.ModelRevisionId)
	}
	iam.JSON(w, 200, out)
	return nil
}
