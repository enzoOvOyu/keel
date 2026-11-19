package kickoff

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var rackSummaryMember = regexp.MustCompile(`(?i)^([^:：]+)[:：]\s*U\s*(\d+)(?:\s*[-–—]\s*U?\s*(\d+))?$`)

type summaryPlacement struct {
	device, rack  string
	start, height float64
	face          string
}

// A schedule is recognized from explicit device and U-range pairs, even
// when the semantic plan maps the source cell to a different location alias.
func rackSummaryPlacements(a map[string]any) []summaryPlacement {
	rack := textField(a, "rack_name")
	if rack == "" || textField(a, "display_name") != "" || textField(a, "asset_id") != "" {
		return nil
	}
	engineering, _ := a["engineering"].(map[string]any)
	detail := textField(engineering, "location.device_u_assignments")
	if detail == "" {
		detail = textField(engineering, "location.original_label")
	}
	var members []summaryPlacement
	seen := map[string]bool{}
	for _, line := range strings.Split(detail, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := rackSummaryMember.FindStringSubmatch(line)
		if m == nil {
			return nil
		}
		name := strings.TrimSpace(m[1])
		start, err := strconv.Atoi(m[2])
		if name == "" || seen[name] || err != nil || start < 1 {
			return nil
		}
		end := start
		if m[3] != "" {
			end, err = strconv.Atoi(m[3])
			if err != nil || end < start {
				return nil
			}
		}
		seen[name] = true
		members = append(members, summaryPlacement{name, rack, float64(start), float64(end - start + 1), textField(a, "mounting_face")})
	}
	if count := textField(engineering, "location.planned_device_count"); count != "" {
		if n, err := strconv.Atoi(count); err == nil && n != len(members) {
			return nil
		}
	}
	return members
}

// Lower-grain records already represent matching placements. Preserve the
// schedule as evidence and send unmatched positions through normal review.
func reconcileRackSummaries(ctx context.Context, tx pgx.Tx, importID uuid.UUID) error {
	type summary struct {
		id      uuid.UUID
		content map[string]any
		members []summaryPlacement
	}
	summaries := []summary{}
	names := []string{}
	rows, err := tx.Query(ctx, `SELECT c.candidate_id,c.content
 FROM kickoff.candidate c JOIN kickoff.import_job j USING(import_id)
 WHERE c.import_id=$1 AND j.origin_mode='source_import' AND c.content->>'entity_type'='rack_placement'
 AND coalesce(c.content->'attributes'->>'display_name','')=''
 AND c.review_state IN ('suggested','needs_input') AND c.decision_id IS NULL AND c.committed_at IS NULL`, importID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var item summary
		if err = rows.Scan(&item.id, &item.content); err != nil {
			rows.Close()
			return err
		}
		attrs, _ := item.content["attributes"].(map[string]any)
		item.members = rackSummaryPlacements(attrs)
		if len(item.members) == 0 {
			continue
		}
		summaries = append(summaries, item)
		for _, member := range item.members {
			names = append(names, member.device)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil || len(summaries) == 0 {
		return err
	}
	direct := map[string][]summaryPlacement{}
	rows, err = tx.Query(ctx, `SELECT c.content->'attributes'
 FROM kickoff.candidate c
 WHERE c.import_id=$1 AND c.content->>'entity_type' IN ('device','rack_placement')
 AND c.content->'attributes'->>'display_name'=ANY($2::text[])
 AND c.review_state NOT IN ('rejected','superseded')`, importID, names)
	if err != nil {
		return err
	}
	for rows.Next() {
		var a map[string]any
		if err = rows.Scan(&a); err != nil {
			rows.Close()
			return err
		}
		start, _ := a["u_start"].(float64)
		height, _ := a["u_height"].(float64)
		name, rack := textField(a, "display_name"), textField(a, "rack_name")
		if rack != "" && start > 0 && height > 0 {
			direct[name] = append(direct[name], summaryPlacement{name, rack, start, height, textField(a, "mounting_face")})
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	emitted := map[summaryPlacement]bool{}
	batch := &pgx.Batch{}
	for _, item := range summaries {
		for _, member := range item.members {
			if emitted[member] || coveredSummaryPlacement(member, direct[member.device]) {
				continue
			}
			emitted[member] = true
			id := uuid.NewSHA1(item.id, []byte("rack-summary:"+member.device))
			content := map[string]any{
				"candidate_id": id, "entity_type": "rack_placement",
				"attributes":          map[string]any{"display_name": member.device, "rack_name": member.rack, "u_start": member.start, "u_height": member.height, "mounting_face": member.face},
				"field_evidence":      item.content["field_evidence"],
				"identity_candidates": []any{}, "relationships": []any{}, "knowledge_evidence_refs": []any{}, "unresolved_fields": []any{}, "warnings": []any{},
			}
			batch.Queue(`INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,content,review_state,issue_type)
 SELECT $2,import_id,source_document_id,chunk_id,$3,'suggested','engineering_extracted' FROM kickoff.candidate WHERE candidate_id=$1
 ON CONFLICT(candidate_id) DO NOTHING`, item.id, id, marsh(content))
		}
		batch.Queue(`UPDATE kickoff.candidate SET content=jsonb_set(content,'{entity_type}','"engineering_evidence"'),
 review_state='needs_input',issue_type='SOURCE_CONTEXT_REFERENCE',revision=revision+1 WHERE candidate_id=$1`, item.id)
	}
	return tx.SendBatch(ctx, batch).Close()
}

func coveredSummaryPlacement(member summaryPlacement, recorded []summaryPlacement) bool {
	if len(recorded) == 0 {
		return false
	}
	for _, record := range recorded {
		if record.rack != member.rack || record.start != member.start || record.height != member.height || (member.face != "" && member.face != record.face) {
			return false
		}
		if record.face != "front" && record.face != "rear" && record.face != "both" {
			return false
		}
	}
	return true
}
