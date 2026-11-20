package kickoff

import (
	"context"

	"github.com/google/uuid"
)

type reprocessModelKey struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	SourceModel string `json:"source_model"`
	Rack        string `json:"rack"`
}

func reprocessKey(a map[string]any) reprocessModelKey {
	return reprocessModelKey{textField(a, "display_name"), textField(a, "asset_type"), textField(a, "model_name"), textField(a, "rack_name")}
}

// A reprocess creates different candidate IDs. Carry the user's exact revision
// using the same source object in the parent import, then run normal catalog
// compatibility and project-scope checks against the selected revision.
func (s *Service) inheritReviewedModelSelections(ctx context.Context, parent uuid.UUID, candidates []reviewCandidate) error {
	keys := make([]reprocessModelKey, 0, len(candidates))
	for _, candidate := range candidates {
		if textField(candidate.Content, "entity_type") == "device" && idField(candidate.Resolution, "model_revision_id") == nil {
			if key := reprocessKey(attributes(candidate)); key.Name != "" {
				keys = append(keys, key)
			}
		}
	}
	if len(keys) == 0 {
		return nil
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT k.name,k.category,k.source_model,k.rack,min(c.resolution->>'model_revision_id')
 FROM (SELECT DISTINCT * FROM jsonb_to_recordset($2::jsonb) AS x(name text,category text,source_model text,rack text)) k
 JOIN kickoff.candidate c ON c.import_id=$1 AND c.content->>'entity_type'='device'
  AND c.content->'attributes'->>'display_name'=k.name AND coalesce(c.content->'attributes'->>'asset_type','')=k.category
  AND coalesce(c.content->'attributes'->>'model_name','')=k.source_model AND coalesce(c.content->'attributes'->>'rack_name','')=k.rack
 WHERE c.review_state NOT IN ('superseded','rejected') AND c.resolution ? 'model_revision_id'
 GROUP BY 1,2,3,4 HAVING count(DISTINCT c.resolution->>'model_revision_id')=1`, parent, marsh(keys))
	if err != nil {
		return err
	}
	defer rows.Close()
	selections := make(map[reprocessModelKey]string)
	for rows.Next() {
		var key reprocessModelKey
		var revision string
		if err := rows.Scan(&key.Name, &key.Category, &key.SourceModel, &key.Rack, &revision); err != nil {
			return err
		}
		selections[key] = revision
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range candidates {
		v := &candidates[i]
		if textField(v.Content, "entity_type") != "device" || idField(v.Resolution, "model_revision_id") != nil {
			continue
		}
		if rev := selections[reprocessKey(attributes(*v))]; rev != "" {
			if v.Resolution == nil {
				v.Resolution = map[string]any{}
			}
			v.Resolution["model_revision_id"] = rev
		}
	}
	return nil
}
