package fabric

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

// Frozen with the qualified publication because a later collection may change a ChangeSet target.
type frozenDeliveryAssurance struct {
	AssetID     uuid.UUID                  `json:"asset_id"`
	ChangeSetID uuid.UUID                  `json:"changeset_id"`
	DisplayName string                     `json:"display_name"`
	ObservedAt  *time.Time                 `json:"observed_at,omitempty"`
	Checks      []f.FabricOperationalCheck `json:"checks,omitempty"`
	ReadbackRef *string                    `json:"readback_ref,omitempty"`
	ConfigDiff  []f.FabricConfigDiff       `json:"configuration_diff,omitempty"`
	RuntimeJob  *uuid.UUID                 `json:"runtime_job_id,omitempty"`
}

func freezeDeliveryAssurance(target f.FabricConfigTarget, changeID uuid.UUID, cutoff time.Time) frozenDeliveryAssurance {
	out := frozenDeliveryAssurance{AssetID: target.AssetId, ChangeSetID: changeID, DisplayName: target.DisplayName}
	if target.OperationalObservedAt == nil || target.OperationalObservedAt.After(cutoff) || target.OperationalChecks == nil ||
		(target.ObservedAt != nil && target.OperationalObservedAt.Before(*target.ObservedAt)) {
		return out
	}
	out.ObservedAt, out.Checks = target.OperationalObservedAt, slices.Clone(*target.OperationalChecks)
	// This reference belongs to the post-apply result only. An independent operation keeps its own frozen receipt reference.
	if target.ObservedAt != nil && target.OperationalObservedAt.Equal(*target.ObservedAt) {
		out.ReadbackRef = target.ReadbackEvidenceRef
	}
	return out
}

type deliveryRuntimeReference struct {
	ObservedAt  time.Time
	ExecutionID uuid.UUID
	EvidenceRef string
}

func (s *Service) deliveryRuntimeReferences(ctx context.Context, tx pgx.Tx, changeID uuid.UUID, targets map[uuid.UUID]f.FabricConfigTarget) (map[uuid.UUID]deliveryRuntimeReference, error) {
	ids := make([]uuid.UUID, 0, len(targets))
	for id, target := range targets {
		if target.OperationalObservedAt != nil {
			ids = append(ids, id)
		}
	}
	out := make(map[uuid.UUID]deliveryRuntimeReference, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT asset_id,(observed->>'observed_at')::timestamptz,(observed->>'execution_id')::uuid,observed->>'evidence_ref'
FROM fabric.configuration_target CROSS JOIN LATERAL (SELECT raw_result->'operational_configuration' AS observed) saved
WHERE changeset_id=$1 AND asset_id=ANY($2) AND observed ?& ARRAY['observed_at','execution_id','evidence_ref']`, changeID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var asset uuid.UUID
		var ref deliveryRuntimeReference
		if err := rows.Scan(&asset, &ref.ObservedAt, &ref.ExecutionID, &ref.EvidenceRef); err != nil {
			return nil, err
		}
		out[asset] = ref
	}
	return out, rows.Err()
}

func (s *Service) readLifecycleDelivery(ctx context.Context, p iam.Principal, req evidence.Request, out *evidence.Snapshot) error {
	var planRevision int
	var changesets, completed []uuid.UUID
	var raw json.RawMessage
	err := s.IAM.Pool.QueryRow(ctx, `SELECT (d.cmdb_revision->>'revision_id')::uuid,d.planning_release_id,
		i.ip_plan_revision_id,d.created_at,d.asset_ids,d.changeset_ids,d.plan_revision,d.assurance,d.planning_cmdb_revision_id,
		ARRAY(SELECT r.asset_id FROM fabric.device_progress_record r
		 WHERE r.delivery_id=d.delivery_id AND r.tenant_id=d.tenant_id AND r.project_id=d.project_id
		 AND r.deployment_id IS NOT DISTINCT FROM d.deployment_id AND r.state='network_complete' ORDER BY r.asset_id)
	 FROM fabric.delivery d JOIN fabric.input_snapshot i ON i.workspace_id=d.workspace_id AND i.revision=d.workspace_revision
	 WHERE d.tenant_id=$1 AND d.project_id=$2 AND d.deployment_id IS NOT DISTINCT FROM $3::uuid AND d.delivery_id=$4`,
		p.TenantID, p.ProjectID, p.DeploymentID, req.Baseline.ID).
		Scan(&out.Source.RevisionID, &out.Source.ReleaseID, &out.Source.IPAMRevisionID, &out.Source.CapturedAt, &out.AssetIDs, &changesets, &planRevision, &raw, &out.Source.InputRevisionID, &completed)
	if err != nil {
		return err
	}
	out.Source.Label = "Network delivery"
	for _, domain := range req.Domains {
		out.Coverage[domain] = evidence.Coverage{State: "not_observed", Reason: "The CMDB revision is pinned for the exact delivered network targets."}
	}
	if !req.Includes("network") {
		return nil
	}
	if len(req.Scope.AssetIDs) == 0 && (req.Scope.RackID != nil || req.Scope.GroupID != nil || len(req.Scope.AssetTypes) > 0 || len(req.Scope.ComponentIDs) > 0) {
		return nil
	}
	var assurance []frozenDeliveryAssurance
	if err := json.Unmarshal(raw, &assurance); err != nil {
		return err
	}
	out.Records = lifecycleDeliveryRecords(req, out.Source.CapturedAt, planRevision, out.AssetIDs, completed, changesets, assurance)
	coverage := evidence.Coverage{State: "present", Complete: len(out.Records) > 0}
	for _, record := range out.Records {
		if record.State != "present" && record.State != "not_applicable" {
			coverage.Complete = false
		}
	}
	if len(out.Records) == 0 {
		coverage.State, coverage.Reason = "not_observed", "The selected scope has no delivered network targets."
	} else if !coverage.Complete {
		coverage.Reason = "Some delivered network targets lack frozen operational evidence."
	}
	out.Coverage["network"] = coverage
	return nil
}

func lifecycleDeliveryRecords(req evidence.Request, deliveredAt time.Time, planRevision int, assets, completed, changesets []uuid.UUID, assurance []frozenDeliveryAssurance) []evidence.Record {
	selected := make(map[uuid.UUID]struct{}, len(req.Scope.AssetIDs))
	for _, asset := range req.Scope.AssetIDs {
		selected[asset] = struct{}{}
	}
	qualified := make(map[uuid.UUID]struct{}, len(completed))
	for _, asset := range completed {
		qualified[asset] = struct{}{}
	}
	qualifiedChanges := make(map[uuid.UUID]struct{}, len(changesets))
	for _, id := range changesets {
		qualifiedChanges[id] = struct{}{}
	}
	byAsset := make(map[uuid.UUID][]frozenDeliveryAssurance, len(assets))
	for _, result := range assurance {
		if _, allowed := qualifiedChanges[result.ChangeSetID]; allowed {
			byAsset[result.AssetID] = append(byAsset[result.AssetID], result)
		}
	}
	ref := evidence.Reference{Kind: "fabric_delivery", System: "fabric", ID: req.Baseline.ID,
		EvidenceRef: "keel://fabric/deliveries/" + req.Baseline.ID.String(), SourceRevision: strconv.Itoa(planRevision), ObservedAt: &deliveredAt}
	out := make([]evidence.Record, 0, len(assets)*2)
	for _, asset := range assets {
		if _, ok := selected[asset]; len(selected) != 0 && !ok {
			continue
		}
		forAsset := byAsset[asset]
		label := asset.String()
		refs := []evidence.Reference{ref}
		for _, snap := range forAsset {
			label = snap.DisplayName
			refs = append(refs, evidence.Reference{Kind: "fabric_changeset", System: "fabric", ID: snap.ChangeSetID,
				EvidenceRef: "keel://fabric/configuration/changesets/" + snap.ChangeSetID.String() + "/devices/" + asset.String()})
		}
		present := true
		record := evidence.Record{Key: asset.String(), Rule: "network.delivery", Domain: "network", State: "present",
			Subject: evidence.Subject{AssetID: asset, Label: label}, Value: evidence.Value{Boolean: &present}, Evidence: refs,
			Explanation: "Fabric qualified this device against the frozen plan and revalidated the canonical actual configuration at delivery."}
		if req.Side == "right" {
			if _, ok := qualified[asset]; !ok {
				record.State, record.Value = "source_unavailable", evidence.Value{}
				record.Explanation = "The published device could not be resolved to its completed network qualification."
			} else {
				record.Outcome = "matched"
			}
		}
		out = append(out, record)
		hasRuntime := false
		for _, snap := range forAsset {
			for _, diff := range snap.ConfigDiff {
				out = append(out, lifecycleFrozenConfigurationDiff(req, record.Subject, ref, snap, diff))
			}
			for _, check := range snap.Checks {
				hasRuntime = true
				out = append(out, lifecycleFrozenOperationalCheck(req, record.Subject, ref, snap, check))
			}
		}
		if !hasRuntime {
			value := evidence.Value{Boolean: &present}
			state := "present"
			if req.Side == "right" {
				state, value = "not_observed", evidence.Value{}
			}
			out = append(out, evidence.Record{Key: asset.String() + ":runtime", Rule: "network.operational", Domain: "network",
				Subject: record.Subject, State: state, Value: value, Evidence: refs,
				Explanation: "The publication did not freeze a runtime verification for this device."})
		}
	}
	return out
}

func lifecycleFrozenConfigurationDiff(req evidence.Request, subject evidence.Subject, ref evidence.Reference, snap frozenDeliveryAssurance, diff f.FabricConfigDiff) evidence.Record {
	ref.EvidenceRef += "/devices/" + snap.AssetID.String() + "/configuration/" + diff.Path
	ref.ReceivedAt, ref.ObservedAt = ref.ObservedAt, nil
	ref.Provider = "fabric.delivery.configuration"
	item := evidence.Record{Key: snap.AssetID.String() + ":" + snap.ChangeSetID.String() + ":config:" + diff.Path,
		Rule: "network.intent", Domain: "network", Subject: subject, Evidence: []evidence.Reference{ref},
		State: "present", Value: lifecycleFabricValue(diff.Target), Explanation: diff.Path}
	if req.Side == "right" {
		item.Value = lifecycleFabricValue(diff.Current)
		switch diff.Status {
		case "unchanged":
			item.Outcome = "matched"
		case "change":
			item.Outcome = "value_changed"
		default:
			item.State, item.Value = "not_observed", evidence.Value{}
		}
	}
	return item
}

func lifecycleFrozenOperationalCheck(req evidence.Request, subject evidence.Subject, ref evidence.Reference, snap frozenDeliveryAssurance, check f.FabricOperationalCheck) evidence.Record {
	ref.EvidenceRef += "/devices/" + snap.AssetID.String() + "/operational/" + string(check.Code)
	ref.ObservedAt = snap.ObservedAt
	ref.Provider = "fabric.configuration"
	refs := []evidence.Reference{ref}
	if snap.ReadbackRef != nil {
		reference := evidence.Reference{System: "fabric", Kind: "fabric_changeset", ID: snap.ChangeSetID, ObservedAt: snap.ObservedAt, EvidenceRef: *snap.ReadbackRef}
		if snap.RuntimeJob != nil {
			reference.System, reference.Kind, reference.ID = "flows", "flows_script_batch", *snap.RuntimeJob
		}
		refs = append(refs, reference)
	}
	expected, value := float64(check.Checked), float64(check.Passed)
	item := evidence.Record{Key: snap.AssetID.String() + ":" + string(check.Code),
		Rule: "network.operational", Domain: "network", Subject: subject, Evidence: refs,
		State: "present", Value: evidence.Value{Number: &expected, Unit: "checks"}, Explanation: string(check.Code)}
	if check.Code == "roce_counters" {
		item.Value.Unit = "ports"
		item.Explanation = "RoCE counter collection coverage. Health or saturation requires a measured change over a known window."
	}
	if check.Detail != nil && strings.TrimSpace(*check.Detail) != "" {
		item.Explanation += " · " + strings.TrimSpace(*check.Detail)
	}
	if req.Side == "right" {
		item.Value.Number = &value
		switch {
		case snap.ObservedAt == nil || check.Checked == 0 || check.Status == "not_collected":
			item.State, item.Value = "not_observed", evidence.Value{}
		case check.Status == "pass" && check.Passed == check.Checked:
			item.Outcome = "matched"
		case check.Status == "attention" || check.Passed != check.Checked:
			item.Outcome = "value_changed"
		default:
			item.State, item.Value = "unknown", evidence.Value{}
		}
	}
	return item
}
