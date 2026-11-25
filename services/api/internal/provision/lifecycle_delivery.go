package provision

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const lifecycleDeliveryBaselines = `
SELECT t.asset_id,t.display_name,t.config,run.baseline_id,run.result
FROM provision.delivery d
JOIN provision.delivery_member member ON member.delivery_id=d.delivery_id
JOIN provision.install_target t ON t.target_id=member.target_id AND t.batch_id=d.batch_id
JOIN jsonb_to_recordset(d.evidence) f(asset_id uuid,baseline_id uuid,software_ids jsonb) ON f.asset_id=t.asset_id
LEFT JOIN LATERAL (
 SELECT x.baseline_id,x.result FROM provision.baseline_run x
 WHERE x.target_id=t.target_id AND x.collected_at<=d.valid_at AND x.result->>'state'='recorded'
 AND x.result->'observation_ids'=f.software_ids AND (f.baseline_id IS NULL OR x.baseline_id=f.baseline_id)
 -- A former delivery can be resolved by its exact observations only when that set identifies one baseline.
 ORDER BY x.baseline_id LIMIT 2
) run ON true
WHERE d.delivery_id=$1 AND t.asset_id=ANY($2) AND t.target_id=ANY(d.target_ids)
ORDER BY t.asset_id,run.baseline_id`

func (s *Service) readLifecycleDelivery(ctx context.Context, p iam.Principal, req evidence.Request, out *evidence.Snapshot) error {
	delivery, err := scanDelivery(s.IAM.Pool.QueryRow(ctx, `SELECT `+deliveryColumns+deliveryJoins+
		` WHERE `+scopedManifest+` AND d.delivery_id=$4 AND d.delivered_at IS NOT NULL`,
		p.TenantID, p.ProjectID, p.DeploymentID, req.Baseline.ID))
	if err != nil {
		return err
	}
	out.Source.Label, out.Source.CapturedAt = "Installation delivery", delivery.DeliveredAt
	out.Source.RevisionID, out.Source.ReleaseID = &delivery.CmdbRevisionId, &delivery.ReleaseId
	out.Source.InputRevisionID = &delivery.PlanningRevisionId
	out.AssetIDs = delivery.AssetIds
	for _, domain := range req.Domains {
		out.Coverage[domain] = evidence.Coverage{State: "not_observed", Reason: "The CMDB revision is pinned for the exact delivered installation targets."}
	}
	if !req.Includes("software") {
		return nil
	}
	selected := lifecycleDeliveryAssets(req.Scope, delivery.AssetIds)
	coverage := evidence.Coverage{State: "not_observed", Reason: "The selected scope has no delivered installation targets."}
	if len(selected) == 0 {
		out.Coverage["software"] = coverage
		return nil
	}
	rows, err := s.IAM.Pool.Query(ctx, lifecycleDeliveryBaselines, req.Baseline.ID, selected)
	if err != nil {
		return err
	}
	defer rows.Close()
	type savedBaseline struct {
		state     baselineState
		baseline  *uuid.UUID
		label     string
		ambiguous bool
	}
	baselines := make(map[uuid.UUID]savedBaseline, len(selected))
	for rows.Next() {
		var asset uuid.UUID
		var row savedBaseline
		var profile, payload json.RawMessage
		if err := rows.Scan(&asset, &row.label, &profile, &row.baseline, &payload); err != nil {
			return err
		}
		if prior, ok := baselines[asset]; ok {
			prior.ambiguous = true
			baselines[asset] = prior
			continue
		}
		row.state.AssetID = asset
		if err := json.Unmarshal(profile, &row.state.Config); err != nil {
			return err
		}
		if row.baseline != nil {
			if err := json.Unmarshal(payload, &row.state.Record); err != nil {
				return err
			}
		}
		baselines[asset] = row
	}
	if err := rows.Err(); err != nil {
		return err
	}
	coverage = evidence.Coverage{State: "present", Complete: true}
	for _, asset := range selected {
		row := baselines[asset]
		if row.label == "" {
			row.label = asset.String()
		}
		if row.baseline == nil || row.ambiguous || len(row.state.Config.Profile.Baseline) == 0 {
			coverage.Complete = false
			out.Records = append(out.Records, lifecycleDeliverySoftwareGap(req, delivery, asset, row.label, row.baseline != nil && !row.ambiguous))
			continue
		}
		baselineReq := req
		baselineReq.Baseline.ID = *row.baseline
		for _, record := range lifecycleBaselineRecords(baselineReq, row.state, row.label) {
			// Optional inventory outside the approved profile is retained by Provision but is outside delivery version conformance.
			family, _ := strings.CutPrefix(record.Key, asset.String()+":software:")
			if _, required := row.state.Config.Profile.Baseline[family]; !required {
				continue
			}
			if record.State != "present" {
				coverage.Complete = false
			}
			out.Records = append(out.Records, record)
		}
	}
	if !coverage.Complete {
		coverage.Reason = "Some installation targets lack a uniquely identified recorded baseline or approved version criteria."
	}
	out.Coverage["software"] = coverage
	return nil
}

func lifecycleDeliveryAssets(scope evidence.Scope, assets []uuid.UUID) []uuid.UUID {
	if len(scope.AssetIDs) == 0 {
		if lifecycleProvisionScope(scope, uuid.Nil) {
			return assets
		}
		return nil
	}
	selected := make(map[uuid.UUID]struct{}, len(scope.AssetIDs))
	for _, id := range scope.AssetIDs {
		selected[id] = struct{}{}
	}
	covered := make([]uuid.UUID, 0, min(len(assets), len(selected)))
	for _, id := range assets {
		if _, allowed := selected[id]; allowed {
			covered = append(covered, id)
		}
	}
	return covered
}

func lifecycleDeliverySoftwareGap(req evidence.Request, delivery h.ProvisionDelivery, asset uuid.UUID, label string, noPolicy bool) evidence.Record {
	record := evidence.Record{
		Key: asset.String() + ":software:delivery", Rule: "software.baseline", Domain: "software",
		Subject: evidence.Subject{AssetID: asset, Label: label},
		Evidence: []evidence.Reference{{System: "provision", Kind: "provision_delivery", ID: req.Baseline.ID,
			EvidenceRef: "keel://provision/deliveries/" + req.Baseline.ID.String(), ObservedAt: &delivery.DeliveredAt}},
		State: "source_unavailable", Explanation: "The delivery observations do not identify one recorded baseline for this installation target.",
	}
	if noPolicy {
		record.State, record.Outcome, record.Explanation = "unknown", "rule_not_found", "The delivered installation profile declares no version criteria."
	}
	return record
}
