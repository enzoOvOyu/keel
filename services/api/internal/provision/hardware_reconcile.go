package provision

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

func (s *Service) planOobRotation(w http.ResponseWriter, r *http.Request) error {
	_, asset, err := s.hardwareAsset(r, "provision.oob.manage")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var input h.ProvisionOobRotateWrite
	if err = iam.Decode(r, &input); err != nil {
		return err
	}
	if input.Password == nil || *input.Password == "" || len(*input.Password) > 512 {
		return iam.Invalid
	}
	in := hardwarePlan{ProvisionHardwarePlan: h.ProvisionHardwarePlan{Kind: "credential_rotate", AssetIds: []uuid.UUID{asset}},
		RecoveryEvidence: strings.TrimSpace(input.RecoveryEvidence)}
	if err := normalizeHardwarePlan(&in); err != nil {
		return err
	}
	password := []byte(*input.Password)
	defer clear(password)
	p := iam.Current(r)
	iam.EngineeringAudit(r, p.ProjectID, p.DeploymentID)
	op, err := s.createHardwarePlan(r, p, hardwareID(p, key, "credential-rotate:"+asset.String()), in, password, "provision.oob.manage")
	if err == nil {
		iam.JSON(w, 201, op.ProvisionHardwareOperation)
	}
	return err
}

func (s *Service) replayHardwarePlan(ctx context.Context, p *iam.Principal, existing hardwareOperation, hash string, password []byte) (hardwareOperation, error) {
	if existing.Hash != hash {
		return existing, iam.Conflict
	}
	if len(password) == 0 || existing.Candidate == nil {
		return existing, nil
	}
	bindingActor, err := s.hardwarePrincipalForAsset(ctx, p, existing.Targets[0].AssetId, "provision.oob.manage", true)
	if err != nil {
		return existing, err
	}
	credential, err := getHardwareCredential(ctx, s.IAM.Pool, *existing.Targets[0].BindingID, *existing.Candidate)
	if err != nil {
		return existing, err
	}
	value, err := s.Hardware.Secrets.Get(ctx, credential.Secret, hardwareSecretIdentity(bindingActor, credential.ID))
	defer clear(value)
	if err != nil {
		return existing, iam.Unavailable
	}
	if subtle.ConstantTimeCompare(password, value) != 1 {
		return existing, iam.Conflict
	}
	return existing, nil
}

func ensureRotationScope(ctx context.Context, db queryRow, p *iam.Principal, binding hardwareBinding) error {
	var shared bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provision.oob_binding b JOIN provision.oob_credential c USING(binding_id)
	 WHERE b.tenant_id=$1 AND b.endpoint=$2 AND b.binding_id<>$3 AND b.ended_at IS NULL AND c.status='active' AND c.username=$4)`,
		p.TenantID, binding.Endpoint, binding.ID, binding.Credential.Username).Scan(&shared)
	if err != nil {
		return err
	}
	if shared {
		return businessFailure(409, "PROVISION_BMC_CREDENTIAL_SHARED", "This account is active on another binding; use a separately authorized account before rotating")
	}
	return nil
}

func (s *Service) processHardwareClaim(ctx context.Context, p *iam.Principal, op hardwareOperation, claim hardwareClaim) hardwareResult {
	target := claim.Target
	initial := claim.Action == "dispatch"
	fallback := "unknown"
	if initial {
		fallback = "failed"
	}
	result := hardwareResult{State: h.ProvisionHardwareState(fallback), Stage: claim.Stage}
	if target.TaskUri != nil {
		result.TaskURI = *target.TaskUri
	}
	if target.TaskState != nil {
		result.TaskState = *target.TaskState
	}
	fail := func(message string) hardwareResult {
		result.Message = message
		return result
	}
	if claim.Action == "verify" && claim.Stage == "facts_pending" {
		var previous map[string]any
		if target.Verified != nil {
			previous = *target.Verified
		}
		return s.recordVerifiedHardware(ctx, p, op, target, result, previous)
	}
	operationActor := p
	bindingActor, err := s.hardwarePrincipalForAsset(ctx, p, target.AssetId, "provision.hardware.execute", true)
	if err != nil {
		return fail("Execution permission or engineering scope no longer authorizes this target")
	}
	p = bindingActor
	binding, err := s.readHardwareBinding(ctx, s.IAM.Pool, p, target.AssetId)
	if err != nil || target.BindingID == nil || binding.ID != *target.BindingID ||
		target.CredentialID == nil || binding.Credential == nil || binding.Credential.ID != *target.CredentialID {
		return fail("The approved binding or credential changed; review the original operation")
	}
	if op.Kind == "credential_rotate" && !initial && op.Candidate != nil {
		return s.reconcileRotation(ctx, p, op, claim, binding, result)
	}
	client, err := s.hardwareConnect(ctx, p, binding, *binding.Credential)
	if err != nil {
		return fail(hardwareErrorMessage(err))
	}
	if claim.Action == "verify" {
		return s.verifyHardwareClaim(ctx, p, op, claim, binding, client, result)
	}
	snapshot, err := s.discoverHardware(ctx, client, binding)
	if err != nil {
		return fail(hardwareErrorMessage(err))
	}
	var pkg firmwarePackage
	if op.FirmwarePackageId != nil {
		pkg, err = readFirmwarePackage(ctx, s.IAM.Pool, operationActor, *op.FirmwarePackageId)
		if err != nil {
			return fail("The approved firmware package is unavailable")
		}
	}
	binding.Snapshot, binding.Access = &snapshot, "reachable"
	action := redfish.Action{Kind: string(op.Kind), ExpectedSystemUUID: binding.SystemUUID.String(), ExpectedSerial: binding.Serial}
	if initial {
		current, problem := s.prepareHardwareTarget(ctx, p, op.Plan, binding, pkg)
		if problem != "" {
			return fail(problem)
		}
		if current.SystemURI != target.Plan.SystemURI || current.Manager != target.Plan.Manager ||
			current.ComponentURI != target.Plan.ComponentURI || current.AccountID != target.Plan.AccountID ||
			fingerprintJSON(current.Before) != fingerprintJSON(target.Plan.Before) {
			return fail("Device identity, position or preflight values changed; create and approve a new plan")
		}
	} else {
		if snapshot.System.URI != target.Plan.SystemURI || !s.hardwareWriteEnabled(ctx, p, snapshot, "bios", "GracefulRestart") ||
			!slices.Contains(snapshot.System.ResetModes, "GracefulRestart") || snapshot.System.PowerState != "On" ||
			!desiredBIOSValues(snapshot.System.BIOS, *op.Plan.BiosAttributes, true) {
			result.State, result.Stage = "reboot_required", "bios_staged"
			return fail("Approved BIOS values are no longer staged, the host is off, or GracefulRestart is unavailable")
		}
		action.Kind, action.PowerAction = "power", "GracefulRestart"
	}
	switch action.Kind {
	case "power":
		if initial {
			action.PowerAction = *op.Plan.PowerAction
		}
	case "boot":
		action.BootEnabled = string(*op.Plan.BootEnabled)
		if op.Plan.BootTarget != nil {
			action.BootTarget = *op.Plan.BootTarget
		} else {
			action.BootTarget = snapshot.System.BootTarget
		}
	case "bios":
		action.BIOSAttributes, action.IfMatch = *op.Plan.BiosAttributes, snapshot.System.BIOS.SettingsETag
	case "firmware":
		binary, err := s.stageFirmwarePackage(ctx, pkg)
		if err != nil {
			return fail(hardwareErrorMessage(err))
		}
		defer binary.Close()
		action.Image, action.ImageSize, action.ImageFilename = binary, pkg.Info.ByteSize, "firmware.bin"
		action.ComponentURI = target.Plan.ComponentURI
	case "credential_rotate":
		if op.Candidate == nil {
			return fail("No candidate credential is stored for this operation")
		}
		if err := ensureRotationScope(ctx, s.IAM.Pool, p, binding); err != nil {
			return fail(hardwareErrorMessage(err))
		}
		candidate, err := getHardwareCredential(ctx, s.IAM.Pool, binding.ID, *op.Candidate)
		if err != nil {
			return fail("The staged credential reference is unavailable")
		}
		password, err := s.Hardware.Secrets.Get(ctx, candidate.Secret, hardwareSecretIdentity(p, candidate.ID))
		if err != nil {
			return fail("The staged credential cannot be resolved")
		}
		defer clear(password)
		action.AccountID, action.NewPassword = target.Plan.AccountID, string(password)
	}
	receipt, err := client.Dispatch(ctx, target.Plan.SystemURI, action)
	if err != nil {
		var remote *redfish.Error
		if receipt.Accepted || (errors.As(err, &remote) && remote.Uncertain) || ctx.Err() != nil {
			result.State = "unknown"
		}
		if !initial && result.State != "unknown" {
			result.State, result.Stage = "reboot_required", "bios_staged"
		}
		return fail(hardwareErrorMessage(err))
	}
	if !receipt.Accepted {
		return fail("The adapter did not confirm that the device accepted the request")
	}
	result.State = "waiting_device"
	result.TaskURI = receipt.TaskURI
	result.TaskState = ""
	result.Stage = "accepted"
	if !initial {
		result.Stage = "reboot_accepted"
	}
	result.Message = "Device accepted the request; post-operation verification is required"
	return result
}

func (s *Service) verifyHardwareClaim(ctx context.Context, p *iam.Principal, op hardwareOperation, claim hardwareClaim,
	binding hardwareBinding, client *redfish.Client, result hardwareResult) hardwareResult {
	confirmedTerminal := false
	if result.TaskURI != "" {
		status, err := client.ReadTask(ctx, result.TaskURI)
		if err != nil {
			// Tasks may expire during a controller restart; independent readback can still confirm the device.
			result.TaskState, result.Message = "unavailable", hardwareErrorMessage(err)
		} else {
			result.TaskState = status.State
			if !status.Terminal {
				result.State, result.Message = "waiting_device", "The original remote task is still in progress"
				return result
			}
			if !status.Successful {
				result.State, result.Message = "failed", "The original remote task reported failure"
				return result
			}
			confirmedTerminal = true
		}
	}
	snapshot, err := s.discoverHardware(ctx, client, binding)
	if err != nil {
		result.Message = hardwareErrorMessage(err)
		return result
	}
	if snapshot.System.URI != claim.Target.Plan.SystemURI {
		result.Message = "Device readback returned another system URI and requires identity review"
		return result
	}
	if err := saveHardwareDiscovery(ctx, s.IAM.Pool, binding.ID, snapshot, time.Now().UTC()); err != nil {
		result.State, result.Message = "unknown", "Device answered, but saving the discovery receipt failed"
		return result
	}
	passed, needsReboot, verified := readHardwareOutcome(op, claim.Target, snapshot)
	result.Verified = verified
	if needsReboot && !strings.HasPrefix(claim.Stage, "reboot_") {
		result.State, result.Stage, result.Message = "reboot_required", "bios_staged", "Approved BIOS values are staged and require a controlled reboot"
		return result
	}
	if !passed {
		result.Message = "The original mutation is not confirmed by device readback; it will not be sent again"
		if confirmedTerminal || (result.TaskURI == "" && strings.HasSuffix(claim.Stage, "accepted") &&
			claim.Target.DispatchedAt != nil && time.Since(*claim.Target.DispatchedAt) > time.Minute) {
			result.State, result.Message = "failed", "The original task ended without the expected observed value and health"
		} else if strings.HasSuffix(claim.Stage, "accepted") && (result.TaskURI == "" || result.TaskState != "unavailable") {
			result.State = "waiting_device"
		}
		return result
	}
	versions := map[string]string{}
	if op.Kind == "bios" && snapshot.System.BIOSVersion != "" {
		versions["bios"] = snapshot.System.BIOSVersion
	}
	if op.Kind == "firmware" && op.FirmwarePackageId != nil {
		for _, item := range snapshot.Firmware {
			if item.URI != claim.Target.Plan.ComponentURI {
				continue
			}
			switch {
			case (item.Version == snapshot.System.BIOSVersion && slices.Contains(item.RelatedURIs, snapshot.System.URI) &&
				(strings.EqualFold(item.Name, "System BIOS") || strings.EqualFold(item.Name, "BIOS"))):
				versions["bios"] = item.Version
			case (item.Version == snapshot.Manager.FirmwareVersion && slices.Contains(item.RelatedURIs, snapshot.Manager.URI)):
				versions["bmc_firmware"] = item.Version
			}
		}
	}
	if len(versions) != 0 && s.Hardware.RecordFacts != nil {
		verified["versions"] = versions
		verified["observed_at"] = time.Now().UTC().Format(time.RFC3339Nano)
		result.State, result.Stage, result.Message = "verifying", "facts_pending", "Device verification passed; CMDB writeback is pending"
		return result
	}
	result.State, result.Stage, result.Message = "succeeded", "verified", "Requested outcome confirmed by device readback"
	return result
}

func readHardwareOutcome(op hardwareOperation, target hardwareTarget, snapshot hardwareSnapshot) (passed, reboot bool, evidence map[string]any) {
	system := snapshot.System
	switch op.Kind {
	case "power":
		action := *op.Plan.PowerAction
		evidence = map[string]any{"power_state": system.PowerState, "last_reset_time": system.LastResetTime}
		switch action {
		case "On":
			passed = system.PowerState == "On"
		case "ForceOff", "GracefulShutdown":
			passed = system.PowerState == "Off"
		default:
			passed = system.PowerState == "On" && system.LastResetTime != "" && system.LastResetTime != target.Plan.Before["last_reset_time"]
		}
	case "boot":
		evidence = map[string]any{"boot_target": system.BootTarget, "boot_enabled": system.BootEnabled}
		mode := string(*op.Plan.BootEnabled)
		passed = system.BootEnabled == mode && (mode == "Disabled" || system.BootTarget == *op.Plan.BootTarget)
	case "bios":
		evidence = map[string]any{"bios_version": system.BIOSVersion}
		if system.BIOS != nil {
			evidence["current"] = selectedBIOSValues(system.BIOS.Current, *op.Plan.BiosAttributes)
			evidence["pending"] = selectedBIOSValues(system.BIOS.Pending, *op.Plan.BiosAttributes)
			passed = desiredBIOSValues(system.BIOS, *op.Plan.BiosAttributes, false)
			reboot = !passed && target.Plan.NeedsReboot && desiredBIOSValues(system.BIOS, *op.Plan.BiosAttributes, true)
		}
	case "firmware":
		evidence = map[string]any{"component_uri": target.Plan.ComponentURI}
		for _, item := range snapshot.Firmware {
			if item.URI == target.Plan.ComponentURI {
				evidence["version"], evidence["health"] = item.Version, item.Health
				passed = item.Version == target.Plan.Before["firmware_target_version"] && strings.EqualFold(item.Health, "OK")
				break
			}
		}
	}
	return passed, reboot, evidence
}

func desiredBIOSValues(bios *redfish.BIOS, desired map[string]any, pending bool) bool {
	if bios == nil {
		return false
	}
	for key, value := range desired {
		actual, exists := bios.Current[key]
		if pending {
			if staged, stagedExists := bios.Pending[key]; stagedExists {
				actual, exists = staged, true
			}
		}
		if !exists || !reflect.DeepEqual(actual, value) {
			return false
		}
	}
	return true
}

func (s *Service) reconcileRotation(ctx context.Context, p *iam.Principal, op hardwareOperation, claim hardwareClaim, binding hardwareBinding, result hardwareResult) hardwareResult {
	result.Message = "Neither changed account state nor a verified replacement reference has been confirmed"
	candidate, err := getHardwareCredential(ctx, s.IAM.Pool, binding.ID, *op.Candidate)
	if err != nil {
		return result
	}
	newClient, err := s.hardwareConnect(ctx, p, binding, candidate)
	if err != nil {
		return result
	}
	snapshot, err := s.discoverHardware(ctx, newClient, binding)
	if err != nil {
		var remote *redfish.Error
		if errors.As(err, &remote) && remote.Code == "REDFISH_AUTH" {
			if retained, connectErr := s.hardwareConnect(ctx, p, binding, *binding.Credential); connectErr == nil {
				if current, discoverErr := s.discoverHardware(ctx, retained, binding); discoverErr == nil && current.System.URI == claim.Target.Plan.SystemURI {
					result.Message = "Existing credential still works and the candidate is not verified; review the original outcome"
				}
			}
		}
		return result
	}
	if snapshot.System.URI != claim.Target.Plan.SystemURI || snapshot.CurrentAccountID != claim.Target.Plan.AccountID {
		return result
	}
	result.ActivateCredential = &candidate.ID
	result.Verified = map[string]any{"credential_version": candidate.Version, "account_id": snapshot.CurrentAccountID}
	result.State, result.Stage, result.Message = "succeeded", "verified", "The candidate credential independently verified the approved device and account"
	return result
}

func (s *Service) recordVerifiedHardware(ctx context.Context, p *iam.Principal, op hardwareOperation, target hardwareTarget, result hardwareResult, evidence map[string]any) hardwareResult {
	result.State, result.Stage = "verifying", "facts_pending"
	result.Message = "Device verification passed; retry CMDB writeback without repeating the device action"
	if s.Hardware.RecordFacts == nil || target.BindingID == nil {
		return result
	}
	bindingActor, err := s.hardwarePrincipalForAsset(ctx, p, target.AssetId, "provision.hardware.execute", true)
	if err != nil {
		return result
	}
	p = bindingActor
	binding, err := s.readHardwareBinding(ctx, s.IAM.Pool, p, target.AssetId)
	if err != nil || binding.ID != *target.BindingID {
		return result
	}
	raw, ok := evidence["versions"].(map[string]any)
	if !ok {
		return result
	}
	versions := make(map[string]string, len(raw))
	for key, value := range raw {
		if v, ok := value.(string); ok && v != "" {
			versions[key] = v
		}
	}
	stamp, _ := evidence["observed_at"].(string)
	observed, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || len(versions) == 0 {
		return result
	}
	receipts, err := s.Hardware.RecordFacts(ctx, *p, HardwareFacts{OperationID: op.OperationId, BindingID: binding.ID, AssetID: target.AssetId,
		Endpoint: binding.Endpoint, SystemURI: target.Plan.SystemURI, SystemUUID: binding.SystemUUID.String(), Serial: binding.Serial,
		ObservedAt: observed, Versions: versions, Simulator: s.Hardware.Simulator})
	if err != nil {
		return result
	}
	result.State, result.Stage, result.Message = "succeeded", "recorded", "Device verification and CMDB receipt were recorded"
	result.Observations = receipts
	return result
}

func hardwareErrorMessage(err error) string {
	var remote *redfish.Error
	var business *iam.Failure
	switch {
	case errors.As(err, &remote):
		return remote.Message
	case errors.As(err, &business):
		return business.Message
	default:
		return "The required device or storage request did not complete"
	}
}
