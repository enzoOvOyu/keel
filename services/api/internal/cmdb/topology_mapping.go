package cmdb

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	api "keel/services/api/internal/platform/httpapi"
)

// Mapping pages select a captured owner and its component tree before expanding evidence.
func (s *Service) topologyRackMapping(r *http.Request, t topologyRead, rack uuid.UUID, section string) (*api.TopologyRackMapping, int, int, bool, *string, error) {
	projection, ok := revisionEngineeringQueries[section]
	if !ok || (section != "components" && section != "expected_components" && section != "slots" && section != "realizations") {
		return nil, 0, 0, false, nil, iam.Invalid
	}
	asset, e := queryUUID(r, "asset_id")
	if e != nil || asset == uuid.Nil {
		return nil, 0, 0, false, nil, iam.Invalid
	}
	args := append([]any{}, t.Args...)
	args = append(args, asset, rack, t.Cursor.ID, t.Limit+1)
	cte := strings.Replace(topologyQueryCTE(t), "WITH members", "WITH RECURSIVE members", 1) + `, component_nodes AS MATERIALIZED (
 SELECT p.ci_id,p.parent_ci_id,p.root_asset_id FROM members rm JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref WHERE rm.section='components' AND p.root_asset_id=$6
 ), component_tree(ci_id) AS (
 SELECT $6::uuid UNION SELECT p.ci_id FROM component_nodes p JOIN component_tree parent ON parent.ci_id=p.parent_ci_id
 )`
	filter := "p.ci_id IN(SELECT ci_id FROM component_tree)"
	switch section {
	case "expected_components":
		filter = "p.asset_id=$6"
	case "slots":
		filter = "p.root_asset_id=$6 AND p.parent_ci_id IN(SELECT ci_id FROM component_tree)"
	case "realizations":
		filter = "p.component_id IN(SELECT ci_id FROM component_tree)"
	}
	body := projection.body
	if t.Summary {
		body = strings.ReplaceAll(body, "p.provenance", topologyFirstEvidence("p.provenance"))
		body = strings.ReplaceAll(body, "to_jsonb(p)", "(to_jsonb(p)||jsonb_build_object('provenance',"+topologyFirstEvidence("p.provenance")+"))")
		// Expectations carry counts and immutable model references, with no provenance column.
		if section == "expected_components" {
			body = projection.body
		}
	}
	query := cte + `, eligible AS MATERIALIZED (
 SELECT rm.version_ref FROM members rm ` + projection.join + ` WHERE rm.section=` + topologyLiteral(projection.section) + ` AND ` + filter + `
 ), page AS MATERIALIZED(SELECT version_ref FROM eligible WHERE version_ref>$8 ORDER BY version_ref LIMIT $9)
 SELECT EXISTS(SELECT 1 FROM assets a JOIN asset_locations p ON p.asset_id=a.ci_id WHERE a.ci_id=$6 AND p.rack_id=$7),
 (SELECT count(*) FROM eligible),
 coalesce((SELECT jsonb_agg(jsonb_build_object('ref',page.version_ref,'item',` + body + `) ORDER BY page.version_ref) FROM page JOIN members rm ON rm.version_ref=page.version_ref AND rm.section=` + topologyLiteral(projection.section) + ` ` + projection.join + `),'[]')`
	var authorized bool
	var total int
	var raw []byte
	if e = s.IAM.Pool.QueryRow(r.Context(), query, args...).Scan(&authorized, &total, &raw); e != nil {
		return nil, 0, 0, false, nil, e
	}
	if !authorized {
		return nil, 0, 0, false, nil, iam.Missing
	}
	var page []struct {
		Ref  uuid.UUID       `json:"ref"`
		Item json.RawMessage `json:"item"`
	}
	if e = json.Unmarshal(raw, &page); e != nil {
		return nil, 0, 0, false, nil, e
	}
	more := len(page) > t.Limit
	if more {
		page = page[:t.Limit]
	}
	var next *string
	if more {
		next = nextCatalogCursor(t.Binding, "", page[len(page)-1].Ref)
	}
	items := make([]json.RawMessage, 0, len(page))
	for _, item := range page {
		if section == "components" {
			var identity struct {
				DisplayName *string `json:"display_name"`
			}
			if e = json.Unmarshal(item.Item, &identity); e != nil {
				return nil, 0, 0, false, nil, e
			}
			if identity.DisplayName == nil {
				return nil, 0, 0, false, nil, failure(409, "SNAPSHOT_SECTION_UNAVAILABLE", "This snapshot did not capture component labels; current labels cannot replace them")
			}
		}
		items = append(items, item.Item)
	}
	value, e := json.Marshal(map[string]any{"asset_id": asset, "section": section, section: items})
	if e != nil {
		return nil, 0, 0, false, nil, e
	}
	mapping := &api.TopologyRackMapping{}
	if e = json.Unmarshal(value, mapping); e != nil {
		return nil, 0, 0, false, nil, e
	}
	return mapping, total, len(items), more, next, nil
}
