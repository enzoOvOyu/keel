package provision

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

const hardwareLease = 3 * time.Minute

func (s *Service) getHardwareOperation(w http.ResponseWriter, r *http.Request) error {
	p, id, err := s.operationScope(r, "provision.oob.read")
	if err != nil {
		return err
	}
	return s.respondHardwareOperation(w, r, p, id)
}

func (s *Service) operationScope(r *http.Request, permission string) (*iam.Principal, uuid.UUID, error) {
	p, err := s.scope(r, permission)
	if err != nil {
		return nil, uuid.Nil, err
	}
	id, err := hardwarePathID(r, "operation_id")
	return p, id, err
}

func (s *Service) respondHardwareOperation(w http.ResponseWriter, r *http.Request, p *iam.Principal, id uuid.UUID) error {
	op, err := loadHardwareOperation(r.Context(), s.IAM.Pool, p, id, false)
	if err != nil {
		return err
	}
	if err = s.validateHardwareTargets(r.Context(), *p, op.Plan.AssetIds); err != nil {
		return err
	}
	if op.Kind == "firmware" && s.Hardware != nil && s.Hardware.FirmwareReferences != nil {
		refs, err := s.Hardware.FirmwareReferences(r.Context(), *p, id)
		if err != nil && !errors.Is(err, iam.Denied) && !errors.Is(err, iam.Unavailable) {
			return err
		}
		if len(refs) > 0 {
			op.FirmwareExecutions = &refs
		}
	}
	iam.JSON(w, 200, op.ProvisionHardwareOperation)
	return nil
}

func (s *Service) listHardwareOperations(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.oob.read")
	if err != nil {
		return err
	}
	after, limit, scope, err := scopedPage(r, p, "hardware-operation")
	if err != nil {
		return err
	}
	ctx := r.Context()
	rows, err := s.IAM.Pool.Query(ctx, `SELECT operation_id FROM provision.hardware_operation WHERE `+hardwareScope+
		` AND operation_id>$4 ORDER BY operation_id LIMIT $5`, p.TenantID, p.ProjectID, p.DeploymentID, after, limit+1)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	out := h.ProvisionHardwareOperationPage{Items: []h.ProvisionHardwareOperation{}}
	if len(ids) > limit {
		out.NextCursor = pageToken(scope, ids[limit-1])
		ids = ids[:limit]
	}
	for _, id := range ids {
		op, err := loadHardwareOperation(ctx, s.IAM.Pool, p, id, false)
		if err != nil {
			return err
		}
		if err := s.validateHardwareTargets(ctx, *p, op.Plan.AssetIds); err != nil {
			if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
				continue
			}
			return err
		}
		out.Items = append(out.Items, op.ProvisionHardwareOperation)
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) approveHardware(w http.ResponseWriter, r *http.Request) error {
	const permission = "provision.hardware.approve"
	p, id, err := s.operationScope(r, permission)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.IAM.Transaction(r, "provision.hardware.approve", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, permission, true); err != nil {
			return err
		}
		op, err := loadHardwareOperation(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if err := s.validateHardwareTargets(ctx, *p, op.Plan.AssetIds); err != nil {
			return err
		}
		if op.ApprovedAt != nil {
			return nil
		}
		if op.State != "awaiting_approval" {
			return iam.Conflict
		}
		if op.CreatedBy != nil && *op.CreatedBy == p.UserID &&
			(op.Kind == "bios" || op.Kind == "firmware" || op.Kind == "credential_rotate" ||
				op.Kind == "power" && *op.Plan.PowerAction == "ForceOff") {
			return businessFailure(403, "PROVISION_HARDWARE_INDEPENDENT_APPROVAL_REQUIRED", "A different authorized reviewer must approve this operation")
		}
		iam.Audit(r, map[string]any{"state": op.State}, map[string]any{"state": "approved", "plan_digest": op.Hash})
		_, err = tx.Exec(ctx, `UPDATE provision.hardware_operation SET state='approved',approved_at=now(),approved_by=$2,updated_at=now() WHERE operation_id=$1`, id, p.UserID)
		return err
	})
	if err != nil {
		return err
	}
	return s.respondHardwareOperation(w, r, p, id)
}

func (s *Service) cancelHardware(w http.ResponseWriter, r *http.Request) error {
	const permission = "provision.hardware.execute"
	p, id, err := s.operationScope(r, permission)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.IAM.Transaction(r, "provision.hardware.cancel", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, permission, true); err != nil {
			return err
		}
		op, err := loadHardwareOperation(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if err := s.validateHardwareTargets(ctx, *p, op.Plan.AssetIds); err != nil {
			return err
		}
		if op.State == "cancelled" {
			return nil
		}
		changed, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET state='cancelled',message='Undispatched work cancelled',updated_at=now()
		 WHERE operation_id=$1 AND state IN('queued','blocked')`, id)
		if err != nil {
			return err
		}
		if changed.RowsAffected() == 0 {
			return businessFailure(409, "PROVISION_HARDWARE_CANNOT_CANCEL", "No undispatched targets remain; reconcile accepted device tasks")
		}
		if op.Candidate != nil {
			_, err = tx.Exec(ctx, `UPDATE provision.oob_credential SET status='invalid' WHERE credential_id=$1 AND status='candidate'
			 AND NOT EXISTS (SELECT 1 FROM provision.hardware_lock WHERE operation_id=$2)`, *op.Candidate, id)
			if err != nil {
				return err
			}
		}
		return refreshHardwareOperationState(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	return s.respondHardwareOperation(w, r, p, id)
}

type hardwareClaim struct {
	Target hardwareTarget
	Time   time.Time
	Stage  string
	Action string
}

func (s *Service) runHardware(w http.ResponseWriter, r *http.Request) error {
	const permission = "provision.hardware.execute"
	p, id, err := s.operationScope(r, permission)
	if err != nil {
		return err
	}
	phase := "execute"
	if strings.HasSuffix(r.URL.Path, "/reconcile") {
		phase = "reconcile"
	} else if strings.HasSuffix(r.URL.Path, "/reboot") {
		phase = "reboot"
	}
	ctx := r.Context()
	if s.Hardware != nil && s.Hardware.ScheduleFirmware != nil {
		op, err := loadHardwareOperation(ctx, s.IAM.Pool, p, id, false)
		if err != nil {
			return err
		}
		if op.Kind == "firmware" {
			if phase == "reboot" {
				return iam.Invalid
			}
			if err := s.validateHardwareTargets(ctx, *p, op.Plan.AssetIds); err != nil {
				return err
			}
			if op.ApprovedAt == nil {
				return businessFailure(409, "PROVISION_HARDWARE_APPROVAL_REQUIRED", "Approve the fixed hardware plan before scheduling it")
			}
			if phase != "execute" && op.State == "approved" {
				return businessFailure(409, "PROVISION_HARDWARE_DISPATCH_REQUIRED", "Start the approved operation before recovery")
			}
			if !slices.Contains([]string{"succeeded", "failed", "partial", "cancelled"}, string(op.State)) {
				if err := s.Hardware.ScheduleFirmware(ctx, *p, id, phase); err != nil {
					return err
				}
			}
			return s.respondHardwareOperation(w, r, p, id)
		}
	}
	if err := s.advanceHardware(r, p, id, phase, false); err != nil {
		return err
	}
	return s.respondHardwareOperation(w, r, p, id)
}

// ProcessFirmware advances only an existing scoped, approved firmware operation.
// It is an owning-service interface for an authenticated infrastructure worker.
func (s *Service) ProcessFirmware(ctx context.Context, actor iam.Principal, operationID uuid.UUID, phase string) (h.ProvisionHardwareOperation, error) {
	if operationID == uuid.Nil || actor.ProjectID == nil || actor.TenantID == nil || (phase != "execute" && phase != "reconcile") {
		return h.ProvisionHardwareOperation{}, iam.Invalid
	}
	ctx = iam.WithPrincipal(ctx, &actor)
	ctx = iam.WithEngineeringAudit(ctx, actor.ProjectID, actor.DeploymentID)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://keel.internal/api/v1/provision/hardware-operations/"+operationID.String()+"/"+phase, nil)
	if err != nil {
		return h.ProvisionHardwareOperation{}, err
	}
	r.Header.Set("X-Request-ID", "provision-firmware:"+operationID.String())
	if err = s.advanceHardware(r, &actor, operationID, phase, true); err != nil {
		return h.ProvisionHardwareOperation{}, err
	}
	op, err := loadHardwareOperation(ctx, s.IAM.Pool, &actor, operationID, false)
	return op.ProvisionHardwareOperation, err
}

func (s *Service) advanceHardware(r *http.Request, p *iam.Principal, id uuid.UUID, phase string, firmwareOnly bool) error {
	const permission = "provision.hardware.execute"
	if s.Hardware == nil || s.Hardware.Connect == nil || s.Hardware.Secrets == nil {
		return iam.Unavailable
	}
	ctx := r.Context()
	var op hardwareOperation
	var claims []hardwareClaim
	err := s.IAM.Transaction(r, "provision.hardware."+phase, id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, permission, true); err != nil {
			return err
		}
		var err error
		op, err = loadHardwareOperation(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if firmwareOnly && op.Kind != "firmware" {
			return iam.Denied
		}
		if err := s.validateHardwareTargets(ctx, *p, op.Plan.AssetIds); err != nil {
			return err
		}
		if op.ApprovedAt == nil {
			return businessFailure(409, "PROVISION_HARDWARE_APPROVAL_REQUIRED", "Approve the fixed hardware plan before running it")
		}
		if phase == "reboot" && op.Kind != "bios" {
			return iam.Invalid
		}
		if phase != "execute" && op.State == "approved" {
			return businessFailure(409, "PROVISION_HARDWARE_DISPATCH_REQUIRED", "Start the approved operation before recovery")
		}
		if phase == "execute" && op.State != "approved" {
			return nil
		}
		if slices.Contains([]string{"succeeded", "failed", "partial", "cancelled"}, string(op.State)) {
			return nil
		}
		claims, err = s.claimHardwareTargets(ctx, tx, op, phase)
		if err != nil {
			return err
		}
		var targets []uuid.UUID
		for _, claim := range claims {
			targets = append(targets, claim.Target.AssetId)
		}
		iam.Audit(r, nil, map[string]any{"plan_digest": op.Hash, "claimed_assets": targets})
		return refreshHardwareOperationState(ctx, tx, op.OperationId)
	})
	if err != nil {
		return err
	}
	// Each claim is durable before the Redfish call. A disconnect leaves a receipt to reconcile instead of sending again.
	var wg sync.WaitGroup
	type completed struct {
		Claim  hardwareClaim
		Result hardwareResult
	}
	results := make(chan completed, len(claims))
	for _, claim := range claims {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run, cancel := context.WithTimeout(ctx, hardwareLease-time.Second)
			defer cancel()
			results <- completed{Claim: claim, Result: s.processHardwareClaim(run, p, op, claim)}
		}()
	}
	wg.Wait()
	close(results)
	for completed := range results {
		persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		err = errors.Join(err, s.saveHardwareResult(r.Clone(persist), p, op, completed.Claim, completed.Result))
		cancel()
	}
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) claimHardwareTargets(ctx context.Context, tx pgx.Tx, op hardwareOperation, phase string) ([]hardwareClaim, error) {
	active := func(state h.ProvisionHardwareState) bool {
		return slices.Contains([]string{"queued", "running", "waiting_device", "verifying", "unknown", "reboot_required"}, string(state))
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	wave := -1
	canaryFailed, previousFailed := false, false
	for _, target := range op.Targets {
		if active(target.State) && (wave == -1 || target.Wave < wave) {
			wave = target.Wave
		}
		if target.State == "failed" || target.State == "unknown" {
			canaryFailed = canaryFailed || target.Wave == 0
			previousFailed = previousFailed || wave >= 0 && target.Wave < wave
		}
	}
	if wave < 0 {
		return nil, nil
	}
	for _, target := range op.Targets {
		if target.Wave < wave && target.State == "failed" {
			previousFailed = true
		}
	}
	if wave > 0 && (canaryFailed || (previousFailed && *op.Plan.StopOnFailure)) {
		_, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET state='cancelled',message='Earlier wave failed verification',updated_at=now()
		 WHERE operation_id=$1 AND state='queued'`, op.OperationId)
		return nil, err
	}
	if phase == "reconcile" && canaryFailed {
		_, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET state='cancelled',message='Canary could not be verified',updated_at=now()
		 WHERE operation_id=$1 AND wave>0 AND state='queued'`, op.OperationId)
		if err != nil {
			return nil, err
		}
	}
	var claims []hardwareClaim
	activeTasks := 0
	for _, target := range op.Targets {
		if target.Wave == wave && active(target.State) && target.State != "queued" {
			activeTasks++
		}
	}
	for _, target := range op.Targets {
		if target.Wave != wave || len(claims) >= *op.Plan.MaxParallel {
			continue
		}
		claim := hardwareClaim{Target: target, Time: now, Stage: target.Stage}
		switch {
		case target.State == "queued" && phase != "reboot" && activeTasks < *op.Plan.MaxParallel:
			busy, err := claimHardwareLock(ctx, tx, op.OperationId, target)
			if err != nil {
				return nil, err
			}
			if busy {
				continue
			}
			claim.Stage, claim.Action = "dispatching", "dispatch"
			activeTasks++
		case target.State == "reboot_required" && phase == "reboot":
			claim.Stage, claim.Action = "reboot_dispatching", "reboot"
		case phase == "reconcile" && (target.State == "waiting_device" || target.State == "unknown" || target.State == "verifying" ||
			target.State == "running" && now.Sub(target.UpdatedAt) > hardwareLease):
			claim.Action = "verify"
		default:
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET state='running',stage=$3,updated_at=$4,
		 dispatched_at=CASE WHEN $5 THEN $4 ELSE dispatched_at END
		 WHERE operation_id=$1 AND asset_id=$2`, op.OperationId, target.AssetId, claim.Stage, now, claim.Action != "verify"); err != nil {
			return nil, err
		}
		claims = append(claims, claim)
	}
	return claims, nil
}

func claimHardwareLock(ctx context.Context, tx pgx.Tx, operation uuid.UUID, target hardwareTarget) (bool, error) {
	if err := hardwareLockAsset(ctx, tx, target.AssetId); err != nil {
		return false, err
	}
	var installing bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provision.install_target WHERE asset_id=$1 AND state IN('armed','installing'))`, target.AssetId).
		Scan(&installing); err != nil {
		return false, err
	}
	if installing {
		_, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET message='A PXE installation is active; waiting for this host',updated_at=now()
		 WHERE operation_id=$1 AND asset_id=$2`, operation, target.AssetId)
		return true, err
	}
	keys := []string{"host:" + target.AssetId.String()}
	if target.Plan.Manager != "" {
		managerKey := "manager:" + target.Plan.Manager
		var acquired bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, "provision:"+managerKey).Scan(&acquired); err != nil {
			return false, err
		}
		if !acquired {
			return markHardwareConflict(ctx, tx, operation, target.AssetId)
		}
		keys = append(keys, managerKey)
	}
	for _, key := range keys {
		res, err := tx.Exec(ctx, `INSERT INTO provision.hardware_lock(lock_key,operation_id,asset_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`,
			key, operation, target.AssetId)
		if err != nil {
			return false, err
		}
		if res.RowsAffected() == 0 {
			if _, err = tx.Exec(ctx, `DELETE FROM provision.hardware_lock WHERE operation_id=$1 AND asset_id=$2`, operation, target.AssetId); err != nil {
				return false, err
			}
			return markHardwareConflict(ctx, tx, operation, target.AssetId)
		}
	}
	return false, nil
}

func markHardwareConflict(ctx context.Context, tx pgx.Tx, operation, asset uuid.UUID) (bool, error) {
	_, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET message='A conflicting host or manager task must finish first',updated_at=now()
	 WHERE operation_id=$1 AND asset_id=$2`, operation, asset)
	return true, err
}

type hardwareResult struct {
	State                              h.ProvisionHardwareState
	Stage, Message, TaskURI, TaskState string
	Verified                           map[string]any
	Observations                       []HardwareFactReceipt
	ActivateCredential                 *uuid.UUID
}

func (s *Service) saveHardwareResult(r *http.Request, p *iam.Principal, op hardwareOperation, claim hardwareClaim, result hardwareResult) error {
	ctx := r.Context()
	return s.IAM.Transaction(r, "provision.hardware.result", op.OperationId.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.hardware.execute", true); err != nil {
			return err
		}
		if _, err := loadHardwareOperation(ctx, tx, p, op.OperationId, true); err != nil {
			return err
		}
		if result.Stage == "" {
			result.Stage = claim.Stage
		}
		iam.Audit(r, nil, map[string]any{"asset_id": claim.Target.AssetId, "state": result.State, "stage": result.Stage, "task_state": result.TaskState})
		res, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET state=$4,stage=$5,message=$6,task_uri=$7,task_state=$8,
		 verified=coalesce($9,verified),observations=coalesce($10,observations),updated_at=now()
		 WHERE operation_id=$1 AND asset_id=$2 AND state='running' AND updated_at=$3`,
			op.OperationId, claim.Target.AssetId, claim.Time, result.State, result.Stage, result.Message, result.TaskURI, result.TaskState,
			nullableHardwareJSON(result.Verified), nullableHardwareJSON(result.Observations))
		if err != nil || res.RowsAffected() == 0 {
			return err
		}
		if result.ActivateCredential != nil {
			if _, err = tx.Exec(ctx, `UPDATE provision.oob_credential SET status='retired' WHERE binding_id=$1 AND status='active'`, claim.Target.BindingID); err != nil {
				return err
			}
			res, err = tx.Exec(ctx, `UPDATE provision.oob_credential SET status='active',verified_at=now()
			 WHERE credential_id=$1 AND status='candidate' AND binding_id=$2`, *result.ActivateCredential, claim.Target.BindingID)
			if err != nil || res.RowsAffected() == 0 {
				return errors.Join(err, iam.Conflict)
			}
		}
		if result.State == "succeeded" || result.State == "failed" {
			if _, err = tx.Exec(ctx, `DELETE FROM provision.hardware_lock WHERE operation_id=$1 AND asset_id=$2`, op.OperationId, claim.Target.AssetId); err != nil {
				return err
			}
		}
		if claim.Target.Wave == 0 && (result.State == "failed" || result.State == "unknown") {
			if _, err := tx.Exec(ctx, `UPDATE provision.hardware_target SET state='cancelled',message='Canary could not be verified',updated_at=now()
			 WHERE operation_id=$1 AND wave>0 AND state='queued'`, op.OperationId); err != nil {
				return err
			}
		}
		return refreshHardwareOperationState(ctx, tx, op.OperationId)
	})
}

func nullableHardwareJSON(v any) any {
	switch value := v.(type) {
	case map[string]any:
		if value == nil {
			return nil
		}
	case []HardwareFactReceipt:
		if value == nil {
			return nil
		}
	}
	return v
}

func refreshHardwareOperationState(ctx context.Context, tx pgx.Tx, operation uuid.UUID) error {
	_, err := tx.Exec(ctx, `WITH stats AS (
	  SELECT count(*) total,count(*) FILTER(WHERE state='succeeded') succeeded,count(*) FILTER(WHERE state='queued') queued,
	   count(*) FILTER(WHERE state='running') running,count(*) FILTER(WHERE state='unknown') unknown,
	   count(*) FILTER(WHERE state='waiting_device') waiting,count(*) FILTER(WHERE state='reboot_required') reboot,
	   count(*) FILTER(WHERE state='verifying') verifying,count(*) FILTER(WHERE state='cancelled') cancelled
	  FROM provision.hardware_target WHERE operation_id=$1)
	 UPDATE provision.hardware_operation o SET state=CASE
	  WHEN s.running>0 THEN 'running' WHEN s.unknown>0 THEN 'unknown' WHEN s.reboot>0 THEN 'reboot_required'
	  WHEN s.waiting>0 THEN 'waiting_device' WHEN s.verifying>0 THEN 'verifying' WHEN s.queued>0 THEN 'queued'
	  WHEN s.succeeded=s.total THEN 'succeeded' WHEN s.succeeded>0 THEN 'partial'
	  WHEN s.cancelled=s.total THEN 'cancelled' ELSE 'failed' END,updated_at=now()
	 FROM stats s WHERE o.operation_id=$1`, operation)
	return err
}
