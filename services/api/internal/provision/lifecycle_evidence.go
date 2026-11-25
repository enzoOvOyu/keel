package provision

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

const lifecycleBaselineFrom = ` FROM provision.baseline_run x JOIN provision.install_target t USING(target_id)
 JOIN provision.install_batch b USING(batch_id) JOIN provision.install_manifest m USING(manifest_id) WHERE `

func (s *Service) lifecycleAccess(ctx context.Context, p iam.Principal, permission string) error {
	if p.ProjectID == nil {
		return iam.Denied
	}
	return s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, permission, false)
}

func (s *Service) ListLifecycleSources(ctx context.Context, p iam.Principal) ([]evidence.Source, error) {
	if err := s.lifecycleAccess(ctx, p, "provision.read"); err != nil {
		return nil, err
	}
	canReadHardware := s.lifecycleAccess(ctx, p, "provision.oob.read") == nil
	rows, err := s.IAM.Pool.Query(ctx, `(SELECT 'provision_baseline',x.baseline_id,t.display_name,m.cmdb_revision_id,
		m.release_id,coalesce(x.collected_at,x.created_at)`+lifecycleBaselineFrom+scopedManifest+
		` ORDER BY x.created_at DESC,x.baseline_id LIMIT 50)
	 UNION ALL (SELECT 'provision_operation',operation_id,CASE kind WHEN 'bios' THEN 'BIOS operation' ELSE 'Firmware operation' END,
		NULL::uuid,NULL::uuid,updated_at FROM provision.hardware_operation WHERE `+hardwareScope+
		` AND $4 AND kind IN ('bios','firmware') ORDER BY created_at DESC,operation_id LIMIT 50)
	 UNION ALL (SELECT 'provision_delivery',d.delivery_id,'Installation delivery',d.cmdb_revision_id,m.release_id,d.delivered_at`+
		deliveryJoins+` WHERE `+scopedManifest+` AND d.delivered_at IS NOT NULL ORDER BY d.delivered_at DESC,d.delivery_id LIMIT 50)
	 ORDER BY 6 DESC,2`, p.TenantID, p.ProjectID, p.DeploymentID, canReadHardware)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (source evidence.Source, err error) {
		err = row.Scan(&source.Kind, &source.ID, &source.Label, &source.RevisionID, &source.ReleaseID, &source.CapturedAt)
		return
	})
}

// ValidateLifecycleReference looks up an original Provision resource without device or Flows access.
func (s *Service) ValidateLifecycleReference(ctx context.Context, p iam.Principal, kind string, id uuid.UUID) error {
	permission := "provision.read"
	if kind == "provision_operation" {
		permission = "provision.oob.read"
	}
	if err := s.lifecycleAccess(ctx, p, permission); err != nil {
		return err
	}
	var query string
	switch kind {
	case "provision_operation":
		op, err := loadHardwareOperation(ctx, s.IAM.Pool, &p, id, false)
		if err != nil {
			return err
		}
		return s.validateHardwareTargets(ctx, p, op.Plan.AssetIds)
	case "provision_baseline":
		query = `SELECT x.baseline_id` + lifecycleBaselineFrom + scopedManifest + ` AND x.baseline_id=$4`
	case "provision_manifest":
		query = `SELECT manifest_id FROM provision.install_manifest WHERE ` + manifestScope + ` AND manifest_id=$4`
	case "provision_delivery":
		query = `SELECT d.delivery_id` + deliveryJoins + ` WHERE ` + scopedManifest + ` AND d.delivery_id=$4 AND d.delivered_at IS NOT NULL`
	default:
		return iam.Invalid
	}
	err := s.IAM.Pool.QueryRow(ctx, query, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&id)
	return visibleRowError(err)
}

func (s *Service) ReadLifecycleEvidence(ctx context.Context, p iam.Principal, req evidence.Request) (evidence.Snapshot, error) {
	out := evidence.Snapshot{
		Source:   evidence.Source{Kind: req.Baseline.Kind, ID: req.Baseline.ID},
		Coverage: make(map[string]evidence.Coverage, len(req.Domains)),
	}
	permission := "provision.read"
	if req.Baseline.Kind == "provision_operation" {
		permission = "provision.oob.read"
	}
	if err := s.lifecycleAccess(ctx, p, permission); err != nil {
		return out, err
	}
	for _, domain := range req.Domains {
		out.Coverage[domain] = evidence.Coverage{State: "not_applicable", Reason: "This Provision source does not capture this domain"}
	}
	var err error
	switch req.Baseline.Kind {
	case "provision_baseline":
		err = s.readLifecycleBaseline(ctx, p, req, &out)
	case "provision_operation":
		err = s.readLifecycleOperation(ctx, p, req, &out)
	case "provision_delivery":
		delivery, readErr := scanDelivery(s.IAM.Pool.QueryRow(ctx, `SELECT `+deliveryColumns+deliveryJoins+
			` WHERE `+scopedManifest+` AND d.delivery_id=$4 AND d.delivered_at IS NOT NULL`,
			p.TenantID, p.ProjectID, p.DeploymentID, req.Baseline.ID))
		err = readErr
		out.Source.Label, out.Source.CapturedAt = "Installation delivery", delivery.DeliveredAt
		out.Source.RevisionID, out.Source.ReleaseID = &delivery.CmdbRevisionId, &delivery.ReleaseId
		out.AssetIDs = delivery.AssetIds
		for _, domain := range req.Domains {
			out.Coverage[domain] = evidence.Coverage{State: "not_observed", Reason: "Read the pinned CMDB revision for delivered members; this delivery does not prove full discovery coverage"}
		}
	default:
		return out, iam.Invalid
	}
	if err != nil {
		return out, visibleRowError(err)
	}
	if req.Includes("software") && req.Baseline.Kind != "provision_delivery" {
		coverage := evidence.Coverage{State: "present", Complete: len(out.Records) > 0}
		for _, record := range out.Records {
			if record.State != "present" && record.State != "not_applicable" {
				coverage.Complete = false
			}
		}
		switch {
		case len(out.Records) == 0:
			coverage.State, coverage.Reason = "not_observed", "No comparable records intersect the selected scope"
		case !coverage.Complete:
			coverage.Reason = "Provision has missing, partial or failed observations for this scope"
		}
		out.Coverage["software"] = coverage
	}
	out.Source.Hash = fingerprintJSON(out)
	return out, nil
}

func (s *Service) readLifecycleBaseline(ctx context.Context, p iam.Principal, req evidence.Request, out *evidence.Snapshot) error {
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	run, err := readBaseline((&http.Request{}).WithContext(ctx), tx, &p, req.Baseline.ID, "")
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT t.display_name,m.release_id,x.created_at`+lifecycleBaselineFrom+scopedManifest+
		` AND x.baseline_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, req.Baseline.ID).
		Scan(&out.Source.Label, &out.Source.ReleaseID, &out.Source.CapturedAt)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if req.Side == "left" {
		out.Source.RevisionID = &run.PlanningRevision
	} else if run.Record.CollectedAt != nil {
		out.Source.CapturedAt = *run.Record.CollectedAt
	}
	if !req.Includes("software") || !lifecycleProvisionScope(req.Scope, run.AssetID) {
		return nil
	}
	out.Records = lifecycleBaselineRecords(req, run, out.Source.Label)
	out.AssetIDs = []uuid.UUID{run.AssetID}
	return nil
}

func lifecycleProvisionScope(scope evidence.Scope, asset uuid.UUID) bool {
	if len(scope.AssetIDs) != 0 {
		return slices.Contains(scope.AssetIDs, asset)
	}
	return scope.RackID == nil && scope.GroupID == nil && len(scope.AssetTypes) == 0 && len(scope.ComponentIDs) == 0
}

func lifecycleBaselineRecords(req evidence.Request, run baselineState, label string) []evidence.Record {
	targets := run.Config.Profile.Baseline
	keys := make(map[string]bool, len(targets)+len(run.Record.Actual))
	for family := range targets {
		keys[family] = true
	}
	for family := range run.Record.Actual {
		keys[family] = true
	}
	refs := []evidence.Reference{{
		System: "provision", Kind: "provision_baseline", ID: req.Baseline.ID,
		EvidenceRef:    "keel://provision/baselines/" + req.Baseline.ID.String(),
		SourceRevision: run.Config.Profile.Revision.String(), Provider: collectorVersion,
	}}
	byFamily := make(map[string]uuid.UUID)
	if req.Side == "right" {
		refs[0].ObservedAt = run.Record.CollectedAt
		if run.Record.FlowBatchId != nil {
			refs = append(refs, evidence.Reference{
				System: "flows", Kind: "flows_script_batch", ID: *run.Record.FlowBatchId,
				EvidenceRef: "keel://flows/script-batches/" + run.Record.FlowBatchId.String(),
			})
		}
		if run.Record.Observations != nil {
			for _, observation := range *run.Record.Observations {
				if family, ok := strings.CutPrefix(observation.ItemId, "software/"); ok && observation.ObservationId != nil {
					byFamily[family] = *observation.ObservationId
				}
			}
		}
	}
	out := make([]evidence.Record, 0, len(keys))
	for _, family := range slices.Sorted(maps.Keys(keys)) {
		record := evidence.Record{
			Key: run.AssetID.String() + ":software:" + family, Rule: "software.baseline", Domain: "software",
			Subject: evidence.Subject{AssetID: run.AssetID, Label: label}, Evidence: refs, State: "not_observed",
			Explanation: "Provision software family " + family,
		}
		wanted, declared := targets[family]
		actual := run.Record.Actual[family]
		if observation, ok := byFamily[family]; ok {
			record.Evidence = append(slices.Clone(refs), evidence.Reference{System: "cmdb", Kind: "observation", ID: observation, ObservedAt: run.Record.CollectedAt})
		}
		if !declared || strings.TrimSpace(wanted) == "" {
			record.State, record.Outcome = "unknown", "rule_not_found"
			record.Explanation = "No approved version requirement for " + family
			if req.Side == "right" && actual != "" {
				record.Value.Text = &actual
			}
		} else if req.Side == "left" {
			record.State, record.Value = "present", evidence.Value{Text: &wanted}
		} else if run.Record.State == "failed" {
			record.State = "source_unavailable"
		} else if actual != "" && run.Record.CollectedAt != nil {
			record.State, record.Value = "present", evidence.Value{Text: &actual}
			// The pinned Provision evaluator uses exact versions for this profile.
			if _, differs := run.Record.Differences[family]; differs {
				record.Outcome = "version_mismatch"
			} else {
				record.Outcome = "matched"
			}
		}
		out = append(out, record)
	}
	return out
}

func (s *Service) readLifecycleOperation(ctx context.Context, p iam.Principal, req evidence.Request, out *evidence.Snapshot) error {
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	operation, err := loadHardwareOperation(ctx, tx, &p, req.Baseline.ID, false)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if err = s.validateHardwareTargets(ctx, p, operation.Plan.AssetIds); err != nil {
		return err
	}
	out.Source.Label, out.Source.CapturedAt = string(operation.Kind), operation.CreatedAt
	if req.Side == "right" {
		out.Source.CapturedAt = operation.UpdatedAt
	}
	if req.ComparisonType != "before_after" || !req.Includes("software") {
		return nil
	}
	for _, target := range operation.Targets {
		if lifecycleProvisionScope(req.Scope, target.AssetId) {
			out.Records = append(out.Records, lifecycleOperationRecords(req, operation, target)...)
			out.AssetIDs = append(out.AssetIDs, target.AssetId)
		}
	}
	return nil
}

func lifecycleOperationRecords(req evidence.Request, op hardwareOperation, target hardwareTarget) []evidence.Record {
	before := target.Plan.Before
	var verified map[string]any
	if target.Verified != nil && (target.State == "succeeded" || target.State == "failed") {
		verified = *target.Verified
	}
	refs := []evidence.Reference{{
		System: "provision", Kind: "provision_operation", ID: op.OperationId,
		EvidenceRef:    "keel://provision/hardware-operations/" + op.OperationId.String() + "/devices/" + target.AssetId.String(),
		SourceRevision: op.OperationId.String(), Provider: "provision.redfish",
	}}
	if req.Side == "right" {
		if raw, ok := verified["observed_at"].(string); ok {
			if observed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
				refs[0].ObservedAt = &observed
			}
		}
		refs[0].ReceivedAt = &target.UpdatedAt
		if target.Observations != nil {
			for _, observation := range *target.Observations {
				refs = append(refs, evidence.Reference{System: "cmdb", Kind: "observation", ID: observation.ObservationId})
			}
		}
	}
	recordFor := func(key string, old, current, desired any) evidence.Record {
		record := evidence.Record{
			Key: target.AssetId.String() + ":" + string(op.Kind) + ":" + key, Rule: "software.operation", Domain: "software",
			Subject: evidence.Subject{AssetID: target.AssetId}, Evidence: refs, State: "not_observed",
			Explanation: "Provision operation " + key,
		}
		if label, ok := target.Plan.Before["model"].(string); ok {
			record.Subject.Label = label
		}
		value := old
		if req.Side == "right" {
			value = current
			if target.State == "reboot_required" {
				record.Explanation = "Intermediate BIOS settings are staged; restart and post-operation verification are pending"
			} else if current == nil && target.State == "failed" {
				record.State = "source_unavailable"
			} else if current != nil && !reflect.DeepEqual(current, desired) {
				record.Explanation = "Post-operation readback differs from the approved value"
				if raw, err := json.Marshal(desired); err == nil {
					record.Explanation += " (" + string(raw) + ")"
				}
				if reflect.DeepEqual(old, current) {
					// 保留真实前后值，避免把未生效的操作描述成状态发生了变化。
					record.Outcome = "comparison_error"
				}
			}
		}
		if value != nil {
			record.State, record.Value = "present", lifecycleOperationValue(value)
		}
		return record
	}
	switch op.Kind {
	case "bios":
		if op.BiosAttributes == nil {
			return nil
		}
		previous, _ := before["bios_current"].(map[string]any)
		current, _ := verified["current"].(map[string]any)
		out := make([]evidence.Record, 0, len(*op.BiosAttributes))
		for _, key := range slices.Sorted(maps.Keys(*op.BiosAttributes)) {
			out = append(out, recordFor(key, previous[key], current[key], (*op.BiosAttributes)[key]))
		}
		return out
	case "firmware":
		record := recordFor("firmware_version", before["firmware_version"], verified["version"], before["firmware_target_version"])
		if req.Side == "right" && reflect.DeepEqual(verified["version"], before["firmware_target_version"]) {
			if health, ok := verified["health"].(string); ok && !strings.EqualFold(health, "OK") {
				record.Explanation = "Firmware version was read back, but the device reported component health " + health
				record.Outcome = "comparison_error"
			}
		}
		return []evidence.Record{record}
	default:
		return nil
	}
}

func lifecycleOperationValue(value any) evidence.Value {
	switch v := value.(type) {
	case string:
		return evidence.Value{Text: &v}
	case bool:
		return evidence.Value{Boolean: &v}
	case float64:
		return evidence.Value{Number: &v}
	default:
		raw, _ := json.Marshal(value)
		text := string(raw)
		return evidence.Value{Text: &text}
	}
}
