package provision

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

type hardwarePlan struct {
	h.ProvisionHardwarePlan
	RecoveryEvidence string
}

type plannedHardwareTarget struct {
	BindingID                    *uuid.UUID
	CredentialID                 *uuid.UUID
	SystemURI                    string
	Manager                      string
	AccountID                    string
	Manufacturer, Model, Version string
	ComponentURI                 string
	NeedsReboot                  bool
	Before                       map[string]any
}

type hardwareTarget struct {
	h.ProvisionHardwareTarget
	BindingID, CredentialID *uuid.UUID
	Stage                   string
	DispatchedAt            *time.Time
	Plan                    plannedHardwareTarget
}

type hardwareOperation struct {
	h.ProvisionHardwareOperation
	Plan      hardwarePlan
	Targets   []hardwareTarget
	Hash      string
	Candidate *uuid.UUID
}

type hardwareQuery interface {
	queryRow
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func loadHardwareOperation(ctx context.Context, db hardwareQuery, p *iam.Principal, id uuid.UUID, lock bool) (out hardwareOperation, err error) {
	query := `SELECT kind,state,request_id,created_at,updated_at,created_by,approved_at,approved_by,parameters,request_hash,candidate_credential_id
	 FROM provision.hardware_operation WHERE ` + hardwareScope + ` AND operation_id=$4`
	if lock {
		query += " FOR UPDATE"
	}
	err = db.QueryRow(ctx, query, p.TenantID, p.ProjectID, p.DeploymentID, id).
		Scan(&out.Kind, &out.State, &out.RequestId, &out.CreatedAt, &out.UpdatedAt, &out.CreatedBy, &out.ApprovedAt, &out.ApprovedBy,
			&out.Plan, &out.Hash, &out.Candidate)
	if err != nil {
		return out, visibleRowError(err)
	}
	out.OperationId = id
	out.PowerAction, out.BootTarget, out.BiosAttributes, out.FirmwarePackageId = out.Plan.PowerAction, out.Plan.BootTarget, out.Plan.BiosAttributes, out.Plan.FirmwarePackageId
	out.Canary, out.MaxParallel, out.StopOnFailure = out.Plan.Canary, out.Plan.MaxParallel, out.Plan.StopOnFailure
	if out.Plan.BootEnabled != nil {
		out.BootEnabled = nonempty(string(*out.Plan.BootEnabled))
	}
	out.ProvisionHardwareOperation.Targets = []h.ProvisionHardwareTarget{}
	rows, err := db.Query(ctx, `SELECT asset_id,binding_id,credential_id,wave,state,stage,task_uri,task_state,message,preflight,verified,observations,updated_at,dispatched_at
	 FROM provision.hardware_target WHERE operation_id=$1 ORDER BY wave,asset_id`, id)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var target hardwareTarget
		var message, taskURI, taskState string
		if err := rows.Scan(&target.AssetId, &target.BindingID, &target.CredentialID, &target.Wave, &target.State, &target.Stage,
			&taskURI, &taskState, &message, &target.Plan, &target.Verified, &target.Observations, &target.UpdatedAt, &target.DispatchedAt); err != nil {
			return out, err
		}
		target.Message, target.TaskUri, target.TaskState = nonempty(message), nonempty(taskURI), nonempty(taskState)
		if target.Plan.Before != nil {
			target.Before = &target.Plan.Before
		}
		out.Targets = append(out.Targets, target)
		out.ProvisionHardwareOperation.Targets = append(out.ProvisionHardwareOperation.Targets, target.ProvisionHardwareTarget)
	}
	return out, rows.Err()
}

func (s *Service) planHardware(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.hardware.plan")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in hardwarePlan
	if err = iam.Decode(r, &in.ProvisionHardwarePlan); err != nil {
		return err
	}
	if in.Kind == "credential_rotate" {
		return iam.Invalid
	}
	if err = normalizeHardwarePlan(&in); err != nil {
		return err
	}
	id := hardwareID(p, key, "hardware-operation")
	op, err := s.createHardwarePlan(r, p, id, in, nil, "provision.hardware.plan")
	if err == nil {
		iam.JSON(w, 201, op.ProvisionHardwareOperation)
	}
	return err
}

func normalizeHardwarePlan(in *hardwarePlan) error {
	if !sortedIDs(in.AssetIds) {
		return iam.Invalid
	}
	canary, parallel, stop := 1, 1, true
	if in.Canary != nil {
		canary = *in.Canary
	}
	if in.MaxParallel != nil {
		parallel = *in.MaxParallel
	}
	if in.StopOnFailure != nil {
		stop = *in.StopOnFailure
	}
	if canary < 1 || canary > 20 || canary > len(in.AssetIds) || parallel < 1 || parallel > 20 {
		return iam.Invalid
	}
	in.Canary, in.MaxParallel, in.StopOnFailure = &canary, &parallel, &stop
	switch in.Kind {
	case "power":
		if in.PowerAction == nil || !slices.Contains([]string{"On", "GracefulShutdown", "ForceOff", "GracefulRestart", "ForceRestart", "PowerCycle"}, *in.PowerAction) {
			return iam.Invalid
		}
	case "boot":
		if in.BootEnabled == nil {
			mode := h.ProvisionHardwarePlanBootEnabled("Once")
			in.BootEnabled = &mode
		}
		if !slices.Contains([]string{"Once", "Continuous", "Disabled"}, string(*in.BootEnabled)) ||
			string(*in.BootEnabled) != "Disabled" && (in.BootTarget == nil || *in.BootTarget == "" || len(*in.BootTarget) > 100) {
			return iam.Invalid
		}
	case "bios":
		if in.BiosAttributes == nil || len(*in.BiosAttributes) < 1 || len(*in.BiosAttributes) > 100 {
			return iam.Invalid
		}
		for key, value := range *in.BiosAttributes {
			if key == "" || len(key) > 128 || strings.Contains(strings.ToLower(key), "password") {
				return iam.Invalid
			}
			switch v := value.(type) {
			case bool, float64:
			case string:
				if len(v) > 512 {
					return iam.Invalid
				}
			default:
				return iam.Invalid
			}
		}
	case "firmware":
		if in.FirmwarePackageId == nil || *in.FirmwarePackageId == uuid.Nil {
			return iam.Invalid
		}
	case "credential_rotate":
		if len(in.AssetIds) != 1 || in.RecoveryEvidence == "" || len(in.RecoveryEvidence) > 1000 {
			return iam.Invalid
		}
	default:
		return iam.Invalid
	}
	if in.Kind != "power" && in.PowerAction != nil || in.Kind != "boot" && (in.BootEnabled != nil || in.BootTarget != nil) ||
		in.Kind != "bios" && in.BiosAttributes != nil || in.Kind != "firmware" && in.FirmwarePackageId != nil {
		return iam.Invalid
	}
	return nil
}

func (s *Service) createHardwarePlan(r *http.Request, p *iam.Principal, id uuid.UUID, in hardwarePlan, candidateSecret []byte, permission string) (hardwareOperation, error) {
	ctx := r.Context()
	hash := fingerprintJSON(in)
	var out hardwareOperation
	if err := s.validateHardwareTargets(ctx, *p, in.AssetIds); err != nil {
		return out, err
	}
	var pkg firmwarePackage
	var err error
	if in.FirmwarePackageId != nil {
		pkg, err = readFirmwarePackage(ctx, s.IAM.Pool, p, *in.FirmwarePackageId)
		if err != nil {
			return out, err
		}
	}
	type targetCheck struct {
		plan    plannedHardwareTarget
		message string
	}
	var targets []targetCheck
	if existing, err := loadHardwareOperation(ctx, s.IAM.Pool, p, id, false); err == nil {
		return s.replayHardwarePlan(ctx, p, existing, hash, candidateSecret)
	} else if !errors.Is(err, iam.Missing) {
		return out, err
	}
	for _, asset := range in.AssetIds {
		bindingActor, err := s.hardwarePrincipalForAsset(ctx, p, asset, permission, true)
		if err != nil {
			return out, err
		}
		binding, err := s.readHardwareBinding(ctx, s.IAM.Pool, bindingActor, asset)
		if errors.Is(err, iam.Missing) {
			targets = append(targets, targetCheck{message: "Bind and verify a management endpoint first"})
			continue
		}
		if err != nil {
			return out, err
		}
		plan, message := s.prepareHardwareTarget(ctx, bindingActor, in, binding, pkg)
		targets = append(targets, targetCheck{plan: plan, message: message})
	}
	err = s.IAM.Transaction(r, "provision.hardware.plan", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, permission, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provision:hardware-plan:"+id.String()); err != nil {
			return err
		}
		if old, err := loadHardwareOperation(ctx, tx, p, id, true); err == nil {
			out, err = s.replayHardwarePlan(ctx, p, old, hash, candidateSecret)
			return err
		} else if !errors.Is(err, iam.Missing) {
			return err
		}
		valid := 0
		for _, item := range targets {
			if item.message == "" {
				valid++
			}
		}
		state := "awaiting_approval"
		if valid == 0 {
			state = "blocked"
		}
		var candidate *uuid.UUID
		if in.Kind == "credential_rotate" && valid == 1 {
			if s.Hardware == nil || s.Hardware.Secrets == nil {
				return iam.Unavailable
			}
			if err := hardwareLockAsset(ctx, tx, in.AssetIds[0]); err != nil {
				return err
			}
			if err := hardwareAssetBusy(ctx, tx, in.AssetIds[0]); err != nil {
				return err
			}
			bindingActor, err := s.hardwarePrincipalForAsset(ctx, p, in.AssetIds[0], permission, true)
			if err != nil {
				return err
			}
			binding, err := s.readHardwareBinding(ctx, tx, bindingActor, in.AssetIds[0])
			if err != nil || binding.Credential == nil || binding.Credential.ID != *targets[0].plan.CredentialID {
				return iam.Conflict
			}
			if err := ensureRotationScope(ctx, tx, bindingActor, binding); err != nil {
				return err
			}
			v := uuid.New()
			candidate = &v
			secret, err := s.Hardware.Secrets.Put(ctx, hardwareSecretIdentity(bindingActor, v), candidateSecret)
			if err != nil {
				return iam.Unavailable
			}
			if _, err = tx.Exec(ctx, `INSERT INTO provision.oob_credential(credential_id,binding_id,secret_ref,username,version,status,created_by)
			 SELECT $1,$2,$3,$4,coalesce(max(version),0)+1,'candidate',$5 FROM provision.oob_credential WHERE binding_id=$2`,
				v, binding.ID, secret, binding.Credential.Username, p.UserID); err != nil {
				return err
			}
		}
		iam.Audit(r, nil, map[string]any{"kind": in.Kind, "asset_ids": in.AssetIds, "state": state, "firmware_package_id": in.FirmwarePackageId})
		if _, err := tx.Exec(ctx, `INSERT INTO provision.hardware_operation(operation_id,tenant_id,project_id,deployment_id,request_id,request_hash,
		 kind,state,parameters,package_id,candidate_credential_id,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			id, p.TenantID, p.ProjectID, p.DeploymentID, r.Header.Get("X-Request-ID"), hash, in.Kind, state, in, in.FirmwarePackageId, candidate, p.UserID); err != nil {
			return err
		}
		index := 0
		for i, item := range targets {
			wave, targetState := 0, "queued"
			if item.message != "" {
				targetState = "blocked"
			} else {
				if index >= *in.Canary {
					wave = 1 + (index-*in.Canary) / *in.MaxParallel
				}
				index++
			}
			if _, err := tx.Exec(ctx, `INSERT INTO provision.hardware_target(operation_id,asset_id,binding_id,credential_id,wave,state,message,preflight)
			 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, in.AssetIds[i], item.plan.BindingID, item.plan.CredentialID, wave, targetState, item.message, item.plan); err != nil {
				return err
			}
		}
		var err error
		out, err = loadHardwareOperation(ctx, tx, p, id, false)
		return err
	})
	return out, err
}

func (s *Service) prepareHardwareTarget(ctx context.Context, p *iam.Principal, in hardwarePlan, binding hardwareBinding, pkg firmwarePackage) (plan plannedHardwareTarget, message string) {
	plan.BindingID = &binding.ID
	if binding.Credential == nil || binding.Snapshot == nil || binding.Access != "reachable" {
		return plan, "Verify the BMC credential, identity and connection first"
	}
	plan.CredentialID = &binding.Credential.ID
	snapshot := *binding.Snapshot
	system := snapshot.System
	plan.SystemURI = system.URI
	plan.Manufacturer, plan.Model, plan.Version = system.Manufacturer, system.Model, snapshot.Manager.FirmwareVersion
	if snapshot.Manager.URI != "" {
		plan.Manager = binding.Endpoint + snapshot.Manager.URI
	}
	if snapshot.Manager.UUID != "" {
		plan.Manager = snapshot.Manager.UUID
	}
	plan.Before = map[string]any{"system_uuid": binding.SystemUUID, "serial": binding.Serial, "model": system.Model,
		"manufacturer": system.Manufacturer, "bmc_version": snapshot.Manager.FirmwareVersion}
	var qualification string
	switch in.Kind {
	case "power":
		qualification = *in.PowerAction
		plan.Before["power_state"] = system.PowerState
		plan.Before["last_reset_time"] = system.LastResetTime
		if !slices.Contains(system.ResetModes, *in.PowerAction) || system.PowerState == "" {
			return plan, "Device did not advertise this power action or report a usable power state"
		}
		if (qualification == "GracefulRestart" || qualification == "ForceRestart" || qualification == "PowerCycle") && system.PowerState != "On" {
			return plan, "The requested restart requires a powered-on host"
		}
	case "boot":
		qualification = string(*in.BootEnabled)
		plan.Before["boot_target"] = system.BootTarget
		plan.Before["boot_enabled"] = system.BootEnabled
		if !slices.Contains(system.BootModes, qualification) || (qualification != "Disabled" && !slices.Contains(system.BootTargets, *in.BootTarget)) {
			return plan, "Device did not advertise this boot override mode and target"
		}
	case "bios":
		if system.BIOS == nil || system.BIOS.SettingsURI == "" {
			return plan, "BIOS Settings are unavailable on this device"
		}
		needsReboot, err := validateBIOSChange(system.BIOS, *in.BiosAttributes)
		plan.NeedsReboot = needsReboot
		plan.Before["bios_version"] = system.BIOSVersion
		plan.Before["bios_current"] = selectedBIOSValues(system.BIOS.Current, *in.BiosAttributes)
		plan.Before["bios_pending"] = system.BIOS.Pending
		plan.Before["bios_registry"] = system.BIOS.Registry
		plan.Before["bios_settings_etag"] = system.BIOS.SettingsETag
		plan.Before["requires_reboot"] = needsReboot
		if err != nil {
			return plan, err.Error()
		}
		if needsReboot && !slices.Contains(system.ResetModes, "GracefulRestart") {
			return plan, "The change needs a restart, but the device has not advertised GracefulRestart"
		}
	case "firmware":
		qualification = pkg.Info.Component
		plan.Before["hardware_revision"] = system.HardwareRevision
		if !snapshot.SupportsFirmware {
			return plan, "Device did not advertise the supported firmware upload capability"
		}
		if pkg.Info.State != "approved" {
			return plan, "Firmware package requires approval"
		}
		if system.Manufacturer != pkg.Info.Vendor || system.Model != pkg.Info.Model || system.HardwareRevision != pkg.Info.HardwareRevision {
			return plan, "Package vendor, model or hardware revision does not match the device"
		}
		if pkg.Info.MinimumBmcVersion != nil && !hardwareVersionAtLeast(snapshot.Manager.FirmwareVersion, *pkg.Info.MinimumBmcVersion) {
			return plan, "Management firmware does not meet the package dependency"
		}
		for _, item := range snapshot.Firmware {
			if item.Name != pkg.Info.Component && item.SoftwareID != pkg.Info.Component && item.URI != pkg.Info.Component {
				continue
			}
			if plan.ComponentURI != "" {
				return plan, "More than one component matches the package; select an exact inventoried component URI"
			}
			plan.ComponentURI = item.URI
			plan.Before["firmware_version"] = item.Version
			plan.Before["firmware_health"] = item.Health
			plan.Before["firmware_target_version"] = pkg.Info.Version
			if item.Version == "" || !slices.Contains(pkg.Info.SupportedFrom, item.Version) || !item.Updateable {
				return plan, "Installed component version or update capability is outside the approved update path"
			}
		}
		if plan.ComponentURI == "" {
			return plan, "No inventoried component matches this package"
		}
	case "credential_rotate":
		plan.AccountID = snapshot.CurrentAccountID
		if plan.AccountID == "" {
			return plan, "Device did not identify a manageable account for the current credential"
		}
		plan.Before["account_id"] = plan.AccountID
		plan.Before["credential_version"] = binding.Credential.Version
		plan.Before["recovery_evidence"] = in.RecoveryEvidence
	}
	if !s.hardwareWriteEnabled(ctx, p, snapshot, string(in.Kind), qualification) {
		return plan, "Device model, management firmware, adapter and action are pending field validation"
	}
	return plan, ""
}

func selectedBIOSValues(values, desired map[string]any) map[string]any {
	out := make(map[string]any, len(desired))
	for key := range desired {
		out[key] = values[key]
	}
	return out
}

func validateBIOSChange(bios *redfish.BIOS, attributes map[string]any) (bool, error) {
	if bios.Registry == "" {
		return false, errors.New("BIOS Attribute Registry is unavailable")
	}
	if len(bios.Pending) != 0 {
		for key, value := range bios.Pending {
			if !reflect.DeepEqual(bios.Current[key], value) {
				return false, errors.New("The device already has pending BIOS values; reconcile them before planning a change")
			}
		}
	}
	if err := redfish.ValidateBIOS(bios, attributes); err != nil {
		return false, err
	}
	for name := range attributes {
		if bios.Attributes[name].ResetRequired {
			return true, nil
		}
	}
	return false, nil
}

func hardwareVersionAtLeast(current, minimum string) bool {
	if current == minimum {
		return current != ""
	}
	parse := func(version string) ([]uint64, bool) {
		parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
		if len(parts) != 3 {
			return nil, false
		}
		out := make([]uint64, len(parts))
		for i, part := range parts {
			n, err := strconv.ParseUint(part, 10, 64)
			if err != nil {
				return nil, false
			}
			out[i] = n
		}
		return out, true
	}
	from, fromOK := parse(current)
	required, requiredOK := parse(minimum)
	return fromOK && requiredOK && slices.Compare(from, required) >= 0
}
