package fabric

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

const lifecycleChangeSetFrom = ` FROM fabric.configuration_changeset c
 JOIN fabric.input_snapshot i ON i.workspace_id=c.workspace_id AND i.revision=c.workspace_revision
 WHERE c.tenant_id=$1 AND c.project_id=$2 AND c.deployment_id IS NOT DISTINCT FROM $3::uuid`

// A read-only collection persists its native diff separately from the post-apply readback.
type configurationOperationalReadback struct {
	Diff        []f.FabricConfigDiff `json:"diff"`
	ObservedAt  time.Time            `json:"observed_at"`
	ExecutionID uuid.UUID            `json:"execution_id"`
	EvidenceRef string               `json:"evidence_ref"`
}

func (s *Service) lifecycleAccess(ctx context.Context, p iam.Principal) error {
	if p.ProjectID == nil {
		return iam.Denied
	}
	return s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, *p.ProjectID, p.DeploymentID, "fabric.read", false)
}

// ListLifecycleSources returns scoped source handles, not readback payloads.
func (s *Service) ListLifecycleSources(ctx context.Context, p iam.Principal) ([]evidence.Source, error) {
	if err := s.lifecycleAccess(ctx, p); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `(SELECT 'fabric_changeset',c.changeset_id,
		coalesce((SELECT name FROM fabric.config_profile_revision r WHERE r.profile_id=c.profile_id AND r.revision=c.profile_revision),'Network configuration'),
		i.cmdb_revision_id,i.kickoff_release_id,i.ip_plan_revision_id,c.created_at`+lifecycleChangeSetFrom+
		` ORDER BY c.created_at DESC,c.changeset_id LIMIT 50)
	 UNION ALL (SELECT 'fabric_delivery',d.delivery_id,'Network delivery',(d.cmdb_revision->>'revision_id')::uuid,
		d.planning_release_id,i.ip_plan_revision_id,d.created_at FROM fabric.delivery d
	 JOIN fabric.input_snapshot i ON i.workspace_id=d.workspace_id AND i.revision=d.workspace_revision
	 WHERE d.tenant_id=$1 AND d.project_id=$2 AND d.deployment_id IS NOT DISTINCT FROM $3::uuid
	 ORDER BY d.created_at DESC,d.delivery_id LIMIT 50)
	 ORDER BY 7 DESC,2`, p.TenantID, p.ProjectID, p.DeploymentID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (source evidence.Source, err error) {
		err = row.Scan(&source.Kind, &source.ID, &source.Label, &source.RevisionID, &source.ReleaseID, &source.IPAMRevisionID, &source.CapturedAt)
		return
	})
}

// ValidateLifecycleReference checks the original owner and scope without polling or running anything.
func (s *Service) ValidateLifecycleReference(ctx context.Context, p iam.Principal, kind string, id uuid.UUID) error {
	if err := s.lifecycleAccess(ctx, p); err != nil {
		return err
	}
	var query string
	switch kind {
	case "fabric_changeset":
		query = `SELECT c.changeset_id` + lifecycleChangeSetFrom + ` AND c.changeset_id=$4`
	case "fabric_delivery":
		query = `SELECT delivery_id FROM fabric.delivery WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND delivery_id=$4`
	default:
		return iam.Invalid
	}
	err := s.IAM.Pool.QueryRow(ctx, query, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&id)
	if err == pgx.ErrNoRows {
		return iam.Missing
	}
	return err
}

func (s *Service) ReadLifecycleEvidence(ctx context.Context, p iam.Principal, req evidence.Request) (evidence.Snapshot, error) {
	out := evidence.Snapshot{
		Source:   evidence.Source{Kind: req.Baseline.Kind, ID: req.Baseline.ID},
		Coverage: make(map[string]evidence.Coverage, len(req.Domains)),
	}
	if err := s.lifecycleAccess(ctx, p); err != nil {
		return out, err
	}
	for _, domain := range req.Domains {
		out.Coverage[domain] = evidence.Coverage{State: "not_applicable", Reason: "This Fabric source does not capture this domain"}
	}
	var err error
	switch req.Baseline.Kind {
	case "fabric_changeset":
		err = s.readLifecycleChangeSet(ctx, p, req, &out)
	case "fabric_delivery":
		err = s.readLifecycleDelivery(ctx, p, req, &out)
	default:
		return out, iam.Invalid
	}
	if err == pgx.ErrNoRows {
		err = iam.Missing
	}
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	hash := sha256.Sum256(raw)
	out.Source.Hash = hex.EncodeToString(hash[:])
	return out, nil
}

func (s *Service) readLifecycleDelivery(ctx context.Context, p iam.Principal, req evidence.Request, out *evidence.Snapshot) error {
	var id uuid.UUID
	err := s.IAM.Pool.QueryRow(ctx, `SELECT d.delivery_id,(d.cmdb_revision->>'revision_id')::uuid,d.planning_release_id,
		i.ip_plan_revision_id,d.created_at,d.asset_ids FROM fabric.delivery d
	 JOIN fabric.input_snapshot i ON i.workspace_id=d.workspace_id AND i.revision=d.workspace_revision
	 WHERE d.tenant_id=$1 AND d.project_id=$2 AND d.deployment_id IS NOT DISTINCT FROM $3::uuid AND d.delivery_id=$4`,
		p.TenantID, p.ProjectID, p.DeploymentID, req.Baseline.ID).
		Scan(&id, &out.Source.RevisionID, &out.Source.ReleaseID, &out.Source.IPAMRevisionID, &out.Source.CapturedAt, &out.AssetIDs)
	out.Source.Label = "Network delivery"
	// The delivery identifies a published CMDB snapshot. Its members do not claim discovery of the entire project.
	for _, domain := range req.Domains {
		out.Coverage[domain] = evidence.Coverage{State: "not_observed", Reason: "Read the pinned CMDB revision for delivered members; this delivery does not prove full discovery coverage"}
	}
	return err
}

func (s *Service) readLifecycleChangeSet(ctx context.Context, p iam.Principal, req evidence.Request, out *evidence.Snapshot) error {
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var commandRevision int
	err = tx.QueryRow(ctx, `SELECT i.cmdb_revision_id,i.kickoff_release_id,i.ip_plan_revision_id,
		c.created_at,coalesce(c.submitted_command_revision,c.command_revision,0),
		coalesce((SELECT name FROM fabric.config_profile_revision r WHERE r.profile_id=c.profile_id AND r.revision=c.profile_revision),'Network configuration')`+
		lifecycleChangeSetFrom+` AND c.changeset_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, req.Baseline.ID).
		Scan(&out.Source.RevisionID, &out.Source.ReleaseID, &out.Source.IPAMRevisionID, &out.Source.CapturedAt, &commandRevision, &out.Source.Label)
	if err != nil {
		return err
	}
	if !req.Includes("network") || req.ComparisonType == "before_after" {
		if req.Includes("network") {
			out.Coverage["network"] = evidence.Coverage{State: "not_observed", Reason: "This ChangeSet does not retain a separate immutable pre-operation readback"}
		}
		return tx.Commit(ctx)
	}
	if len(req.Scope.AssetIDs) == 0 && (req.Scope.RackID != nil || req.Scope.GroupID != nil || len(req.Scope.AssetTypes) > 0 || len(req.Scope.ComponentIDs) > 0) {
		out.Coverage["network"] = evidence.Coverage{State: "not_observed", Reason: "The selected scope has no resolved Fabric device IDs"}
		return tx.Commit(ctx)
	}
	// Project only Fabric-owned comparison evidence. Credentials, CLI and raw collector payloads stay with Fabric.
	rows, err := tx.Query(ctx, `SELECT t.asset_id,t.display_name,t.status,t.configuration,t.diff,
		CASE WHEN t.raw_result->>'status'='success' THEN t.raw_result->'configuration' END,
		CASE WHEN t.raw_result->>'status'='success' THEN (t.raw_result->>'observed_at')::timestamptz END,
		t.raw_result->'operational_checks',
		coalesce(t.raw_result->>'operational_observed_at',t.raw_result->>'observed_at')::timestamptz,
		t.raw_result->>'raw_evidence_ref',t.execution_id,t.flows_batch_id,t.raw_result->'operational_configuration'
	 FROM fabric.configuration_target t WHERE t.changeset_id=$1 AND
		(cardinality($2::uuid[])=0 OR $2 IS NULL OR t.asset_id=ANY($2))
	 ORDER BY t.asset_id`, req.Baseline.ID, req.Scope.AssetIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	coverage := evidence.Coverage{State: "present", Complete: true}
	for rows.Next() {
		var target f.FabricConfigTarget
		var readback *configurationOperationalReadback
		if err = rows.Scan(&target.AssetId, &target.DisplayName, &target.Status, &target.Configuration, &target.Diff,
			&target.ObservedConfiguration, &target.ObservedAt, &target.OperationalChecks, &target.OperationalObservedAt,
			&target.ReadbackEvidenceRef, &target.ExecutionId, &target.FlowsBatchId, &readback); err != nil {
			return err
		}
		items := lifecycleFabricRecords(req, commandRevision, target, readback)
		for _, item := range items {
			if item.State != "present" && item.State != "not_applicable" {
				coverage.Complete = false
			}
		}
		if req.Side == "right" {
			observed := []*time.Time{target.ObservedAt}
			if req.ComparisonLayer != "applied" {
				observed = append(observed, target.OperationalObservedAt)
				if readback != nil {
					observed = append(observed, &readback.ObservedAt)
				}
			}
			for _, ts := range observed {
				if ts != nil && ts.After(out.Source.CapturedAt) {
					out.Source.CapturedAt = *ts
				}
			}
		}
		out.Records = append(out.Records, items...)
		out.AssetIDs = append(out.AssetIDs, target.AssetId)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(out.Records) == 0 {
		coverage = evidence.Coverage{State: "not_observed", Reason: "No ChangeSet targets intersect the selected scope"}
	} else if !coverage.Complete {
		coverage.Reason = "Some ChangeSet observations are unavailable or incomplete"
	}
	out.Coverage["network"] = coverage
	return tx.Commit(ctx)
}

func lifecycleFabricRecords(req evidence.Request, commandRevision int, target f.FabricConfigTarget, readback *configurationOperationalReadback) []evidence.Record {
	base := evidence.Reference{
		System: "fabric", Kind: "fabric_changeset", ID: req.Baseline.ID,
		EvidenceRef:    "keel://fabric/configuration/changesets/" + req.Baseline.ID.String() + "/devices/" + target.AssetId.String(),
		SourceRevision: strconv.Itoa(commandRevision), Provider: "fabric.configuration",
	}
	refs := []evidence.Reference{base}
	if req.Side == "right" {
		refs[0].ObservedAt = target.ObservedAt
		if target.ReadbackEvidenceRef != nil {
			refs[0].EvidenceRef = *target.ReadbackEvidenceRef
		}
		if target.FlowsBatchId != nil {
			refs = append(refs, evidence.Reference{
				System: "flows", Kind: "flows_script_batch", ID: *target.FlowsBatchId,
				EvidenceRef: "keel://flows/script-batches/" + target.FlowsBatchId.String(),
			})
		} else if target.ExecutionId != nil {
			refs = append(refs, evidence.Reference{System: "flows", Kind: "flows_execution", ID: *target.ExecutionId})
		}
	}
	baseRecord := evidence.Record{
		Key: target.AssetId.String(), Rule: "network.intent", Domain: "network",
		Subject: evidence.Subject{AssetID: target.AssetId, Label: target.DisplayName}, Evidence: refs,
		State: "not_observed", Explanation: "No normalized configuration evidence exists for this ChangeSet target",
	}
	if target.Status == "unsupported" {
		baseRecord.State, baseRecord.Explanation = "not_applicable", "Fabric did not qualify this adapter or model for the configuration target"
		return []evidence.Record{baseRecord}
	}
	if target.Status == "conflict" {
		baseRecord.State, baseRecord.Outcome, baseRecord.Explanation = "conflict", "identity_conflict", "Fabric reported a target or readback conflict"
		return []evidence.Record{baseRecord}
	}
	diffs := target.Diff
	postApply := target.ObservedConfiguration != nil && target.ObservedAt != nil
	operational := req.ComparisonLayer != "applied" && readback != nil && !readback.ObservedAt.IsZero() &&
		(target.ObservedAt == nil || !readback.ObservedAt.Before(*target.ObservedAt))
	configurationRefs := refs
	if operational {
		diffs = readback.Diff
		if req.Side == "right" {
			base.ObservedAt = &readback.ObservedAt
			configurationRefs = []evidence.Reference{base, {
				System: "flows", Kind: "flows_script_batch", ID: readback.ExecutionID,
				EvidenceRef: readback.EvidenceRef, ObservedAt: &readback.ObservedAt, Provider: "fabric.configuration.readback",
			}}
		}
	} else if postApply {
		// The owner compares exactly the retained readback. A later dry-run can update target.Diff independently.
		diffs = configurationDiff(*target.ObservedConfiguration, target.Configuration)
	}
	if len(diffs) == 0 {
		diffs = configurationDiff(nil, target.Configuration)
	}
	out := make([]evidence.Record, 0, len(diffs)+4)
	for _, diff := range diffs {
		record := baseRecord
		record.Key += ":config:" + diff.Path
		record.Explanation = diff.Path
		record.Evidence = configurationRefs
		if req.Side == "left" {
			record.State, record.Value = "present", lifecycleFabricValue(diff.Target)
		} else if (postApply || operational) && diff.Status != "not_collected" {
			record.State, record.Value = "present", lifecycleFabricValue(diff.Current)
			if operational {
				record.Explanation += " · read-only observation"
			} else {
				record.Explanation += " · post-apply readback"
			}
			switch diff.Status {
			case "unchanged":
				record.Outcome = "matched"
			case "change":
				record.Outcome = "value_changed"
			}
		} else if target.Status == "failed" && target.ObservedConfiguration == nil {
			record.State = "source_unavailable"
		}
		out = append(out, record)
	}
	if req.ComparisonLayer != "applied" && target.OperationalChecks != nil {
		checks := slices.Clone(*target.OperationalChecks)
		slices.SortFunc(checks, func(a, b f.FabricOperationalCheck) int {
			switch {
			case a.Code < b.Code:
				return -1
			case a.Code > b.Code:
				return 1
			default:
				return 0
			}
		})
		for _, check := range checks {
			record := baseRecord
			record.Key += ":operational:" + string(check.Code)
			record.Explanation = "Fabric operational check " + string(check.Code)
			record.Evidence = slices.Clone(refs)
			if req.Side == "left" {
				value := float64(check.Checked)
				record.State, record.Value = "present", evidence.Value{Number: &value, Unit: "checks"}
			} else if check.Status != "not_collected" && check.Checked > 0 && target.OperationalObservedAt != nil {
				record.Evidence[0].ObservedAt = target.OperationalObservedAt
				value := float64(check.Passed)
				record.State, record.Value = "present", evidence.Value{Number: &value, Unit: "checks"}
				if check.Status == "pass" {
					record.Outcome = "matched"
				} else {
					record.Outcome = "value_changed"
				}
			}
			out = append(out, record)
		}
	}
	if len(out) == 0 {
		out = append(out, baseRecord)
	}
	return out
}

func lifecycleFabricValue(value any) evidence.Value {
	switch v := value.(type) {
	case nil:
		return evidence.Value{}
	case string:
		return evidence.Value{Text: &v}
	case float64:
		return evidence.Value{Number: &v}
	case bool:
		return evidence.Value{Boolean: &v}
	default:
		// Some existing semantic differences contain structured ports or address sets.
		// This is a display value, while Fabric's typed comparison supplies the outcome.
		raw, _ := json.Marshal(v)
		text := string(raw)
		return evidence.Value{Text: &text}
	}
}
