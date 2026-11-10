package cmdb

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// 工程编制按成员精确版本读取。执行消费者仍须通过自己的 published Release 校验。
func (s *Service) revisionCatalog(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "revisionId")
	if e != nil {
		return e
	}
	m, e := s.revisionAccess(r, s.IAM.Pool, id, false)
	if e != nil {
		return e
	}
	models := strings.HasSuffix(r.URL.Path, "/model-revisions")
	section := "external_refs"
	if models {
		section = "models"
	}
	cursor, binding, limit, e := catalogCursor(r, "revision-catalog:"+id.String()+":"+m.CmdbRevision.SnapshotHash+":"+section)
	if e != nil {
		return e
	}
	projection := `SELECT rm.version_ref,to_jsonb(p)||jsonb_build_object('identifier_value',p.normalized_value,'recorded_to',NULL) FROM cmdb.revision_member rm JOIN cmdb.external_ref p ON p.tenant_id=rm.tenant_id AND p.external_ref_id=rm.external_refs_ref`
	if models {
		projection = `SELECT rm.version_ref,(` + revisionJSON + `)-'state' FROM cmdb.revision_member rm JOIN cmdb.model_revision m ON m.model_revision_id=rm.models_ref`
	}
	rows, e := s.IAM.Pool.Query(r.Context(), projection+` WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section=$3 AND rm.version_ref>$4 ORDER BY rm.version_ref LIMIT $5`, iam.Current(r).TenantID, id, section, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	aliases := []contract.CmdbExternalRef{}
	catalog := []contract.CmdbPinnedModelRevision{}
	count := 0
	more := false
	var last uuid.UUID
	for rows.Next() {
		var raw []byte
		var member uuid.UUID
		if e = rows.Scan(&member, &raw); e != nil {
			return e
		}
		if count == limit {
			more = true
			break
		}
		count++
		last = member
		if models {
			var v contract.CmdbPinnedModelRevision
			if e = json.Unmarshal(raw, &v); e != nil {
				return e
			}
			catalog = append(catalog, v)
		} else {
			var v contract.CmdbExternalRef
			if e = json.Unmarshal(raw, &v); e != nil {
				return e
			}
			aliases = append(aliases, v)
		}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	var next *string
	if more {
		next = nextCatalogCursor(binding, "", last)
	}
	w.Header().Set("ETag", `"`+m.CmdbRevision.SnapshotHash+`"`)
	if models {
		iam.JSON(w, 200, contract.CmdbRevisionModelsPage{CmdbRevision: m.CmdbRevision, Items: catalog, HasMore: more, NextCursor: next})
	} else {
		iam.JSON(w, 200, contract.CmdbRevisionExternalRefsPage{CmdbRevision: m.CmdbRevision, Items: aliases, HasMore: more, NextCursor: next})
	}
	return nil
}
