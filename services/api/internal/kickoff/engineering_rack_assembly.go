package kickoff

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type sourceAssemblyItem struct {
	ID       uuid.UUID      `json:"id"`
	Evidence uuid.UUID      `json:"evidence"`
	Kind     string         `json:"kind"`
	Values   map[string]any `json:"attrs"`
}

type sourceAssemblyMember struct {
	ID       uuid.UUID `json:"id"`
	Category string    `json:"category"`
	System   string    `json:"system"`
	Rack     string    `json:"rack"`
	Path     string    `json:"path"`
}

var sourceAssemblyPaths = map[string]string{
	"compute_tray": "compute-trays",
	"switch_tray":  "switch-trays",
	"power_shelf":  "power-shelves",
	"switch":       "management-tor",
}

func sourceRackAssembly(importID uuid.UUID, inventory map[rackSourceKey][]rackSourceMember, profiles []string) ([]sourceAssemblyItem, []sourceAssemblyMember) {
	items := []sourceAssemblyItem{}
	updates := []sourceAssemblyMember{}
	scopes := map[string]int{}
	for key := range inventory {
		scopes[key.rack]++
	}
	for _, match := range rackSourceArchitecture(inventory, profiles) {
		if match.Conflict || match.Platform == "" {
			continue
		}
		key := rackSourceKey{match.Site, match.Cage, match.Rack}
		members := inventory[key]
		sort.Slice(members, func(i, j int) bool {
			a, b := engineeringName(members[i].name), engineeringName(members[j].name)
			if a == b {
				return members[i].candidate.String() < members[j].candidate.String()
			}
			return a < b
		})
		rack := key.rack
		for _, member := range members {
			if label := strings.TrimSpace(member.rackLabel); label != "" {
				rack = label
				break
			}
		}
		if scopes[key.rack] > 1 {
			rack = key.site + "/" + key.cage + "/" + rack
		}
		root := match.SystemName
		if root == "" {
			root = "NVL72 " + rack
		}
		rootID := uuid.NewSHA1(importID, []byte("nvl72-system:"+key.site+"|"+key.cage+"|"+key.rack))
		anchor := uuid.Nil
		seen := map[string]bool{}
		for _, member := range members {
			category := sourceRackCategory(member)
			path := sourceAssemblyPaths[category]
			name := engineeringName(member.name)
			if path == "" || name == "" || member.assetType == "rack_scale_system" || seen[name] {
				continue
			}
			seen[name] = true
			if anchor == uuid.Nil {
				anchor = member.candidate
			}
			// The suffix identifies the imported member. Physical tray slots and
			// U positions require separate explicit source evidence.
			path += "/source-" + uuid.NewSHA1(uuid.NameSpaceOID, []byte(name)).String()
			updates = append(updates, sourceAssemblyMember{member.candidate, category, root, rack, path})
			items = append(items, sourceAssemblyItem{uuid.NewSHA1(rootID, []byte("member:"+name)), member.candidate, "asset_assembly", map[string]any{
				"display_name": member.name, "parent_asset_name": root, "assembly_template_path": path, "source_nvl72_assembly": true,
			}})
		}
		if anchor == uuid.Nil {
			continue
		}
		if match.SystemName == "" {
			// The selected platform selects a catalog reference, without making
			// any assertion about the serial or an OEM-specific configuration.
			model := "GB300 NVL72"
			if match.Platform == "gb200" {
				model = "DGX GB200 NVL72"
			}
			items = append(items, sourceAssemblyItem{rootID, anchor, "device", map[string]any{
				"display_name": root, "asset_type": "rack_scale_system", "model_name": model, "rack_name": rack,
				"engineering": map[string]string{"location.site": key.site, "location.cage": key.cage, "device.platform_reference": strings.ToUpper(match.Platform), "device.platform_basis": match.PlatformBasis},
			}})
		}
		items = append(items, sourceAssemblyItem{uuid.NewSHA1(rootID, []byte("location")), anchor, "asset_assembly", map[string]any{
			"display_name": root, "parent_asset_name": rack, "assembly_template_path": "rack-system", "source_nvl72_assembly": true,
		}})
	}
	return items, updates
}

func persistSourceRackAssembly(ctx context.Context, tx pgx.Tx, importID uuid.UUID, items []sourceAssemblyItem, members []sourceAssemblyMember) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	inserted, err := tx.Exec(ctx, `INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,content,review_state,issue_type)
 SELECT x.id,c.import_id,c.source_document_id,c.chunk_id,jsonb_build_object('candidate_id',x.id,'entity_type',x.kind,'attributes',x.attrs,
 'field_evidence',c.content->'field_evidence','identity_candidates','[]'::jsonb,'relationships','[]'::jsonb,'knowledge_evidence_refs','[]'::jsonb,'unresolved_fields','[]'::jsonb,'warnings','[]'::jsonb),
 'suggested','engineering_extracted'
 FROM jsonb_to_recordset($2::jsonb) AS x(id uuid,evidence uuid,kind text,attrs jsonb)
 JOIN kickoff.candidate c ON c.candidate_id=x.evidence AND c.import_id=$1
 ON CONFLICT(candidate_id) DO NOTHING`, importID, marsh(items))
	if err != nil {
		return 0, err
	}
	updated, err := tx.Exec(ctx, `UPDATE kickoff.candidate c
 SET content=jsonb_set(c.content,'{attributes}',(c.content->'attributes')||jsonb_build_object(
 'source_nvl72_member',true,'parent_asset_name',x.system,'rack_name',x.rack,'assembly_template_path',x.path,
 'device_role',CASE WHEN x.category='switch' THEN 'assembly_management_switch' ELSE c.content->'attributes'->>'device_role' END,
 'asset_type',CASE WHEN NOT EXISTS (SELECT 1 FROM jsonb_array_elements(c.content->'field_evidence') e
     WHERE e->>'field_path'='asset_type' AND e->>'resolution_rule_ref' IN ('kickoff-normalize-v1')) THEN x.category
     ELSE COALESCE(NULLIF(c.content->'attributes'->>'asset_type',''),x.category) END)),revision=revision+1
 FROM jsonb_to_recordset($2::jsonb) AS x(id uuid,category text,system text,rack text,path text)
 WHERE c.candidate_id=x.id AND c.import_id=$1 AND c.decision_id IS NULL AND c.committed_at IS NULL
 AND NOT (c.content->'attributes' @> jsonb_build_object('source_nvl72_member',true,'parent_asset_name',x.system,'assembly_template_path',x.path))`, importID, marsh(members))
	return inserted.RowsAffected() + updated.RowsAffected(), err
}
