package provision

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

func (s *Service) loadOob(r *http.Request, p *iam.Principal, asset uuid.UUID) (h.ProvisionOobDevice, error) {
	binding, err := s.readHardwareBinding(r.Context(), s.IAM.Pool, p, asset)
	if errors.Is(err, iam.Missing) {
		return s.oobResponse(r.Context(), p, binding), nil
	}
	return s.oobResponse(r.Context(), p, binding), err
}

func (s *Service) oobResponse(ctx context.Context, p *iam.Principal, binding hardwareBinding) h.ProvisionOobDevice {
	out := h.ProvisionOobDevice{
		AssetId: binding.Asset, BindingState: unbound, AccessState: "not_checked",
		ResetModes: []string{}, BootTargets: []string{}, BootModes: []string{},
		Firmware: []h.ProvisionFirmwareComponent{}, Capabilities: map[string]h.ProvisionOobDeviceCapabilities{},
	}
	for _, kind := range []string{"power", "boot", "bios_read", "bios", "firmware_read", "firmware", "credential_rotate"} {
		out.Capabilities[kind] = "needs_discovery"
	}
	if binding.ID == uuid.Nil {
		return out
	}
	environment := h.ProvisionOobDeviceEnvironment("hardware")
	if binding.Simulator {
		environment = "simulator"
	}
	out.Environment = &environment
	out.BindingId, out.Endpoint, out.SystemUuid = &binding.ID, &binding.Endpoint, &binding.SystemUUID
	out.Serial, out.ObservedAt = &binding.Serial, binding.ObservedAt
	out.BindingState = pendingIdentity
	out.AccessState = h.ProvisionOobDeviceAccessState(binding.Access)
	if binding.Credential != nil && binding.Credential.Verified != nil {
		out.Credential = &h.ProvisionOobCredential{CredentialRef: binding.Credential.ID,
			Username: binding.Credential.Username, Version: binding.Credential.Version, VerifiedAt: *binding.Credential.Verified}
	}
	if binding.Snapshot == nil {
		return out
	}
	out.BindingState = bound
	snapshot := *binding.Snapshot
	system := snapshot.System
	out.Inventory, out.InventoryCoverage = hardwareInventoryEvidence(system.Hardware)
	out.SystemUri, out.ManagerUri = nonempty(system.URI), nonempty(snapshot.Manager.URI)
	out.PowerState, out.BootTarget, out.BootEnabled = nonempty(system.PowerState), nonempty(system.BootTarget), nonempty(system.BootEnabled)
	out.Manufacturer, out.Model, out.BmcVersion = nonempty(system.Manufacturer), nonempty(system.Model), nonempty(snapshot.Manager.FirmwareVersion)
	out.HardwareRevision = nonempty(system.HardwareRevision)
	out.ResetModes = append(out.ResetModes, system.ResetModes...)
	out.BootTargets = append(out.BootTargets, system.BootTargets...)
	out.BootModes = append(out.BootModes, system.BootModes...)
	for _, f := range snapshot.Firmware {
		out.Firmware = append(out.Firmware, h.ProvisionFirmwareComponent{Uri: f.URI, Name: f.Name, SoftwareId: nonempty(f.SoftwareID),
			Version: f.Version, Health: f.Health, Updateable: f.Updateable})
	}
	qualified := func(kind string, actions []string) bool {
		enabled := false
		for _, action := range actions {
			if action == "" {
				continue
			}
			if s.hardwareWriteEnabled(ctx, p, snapshot, kind, action) {
				out.Capabilities[kind+"."+action] = "supported"
				enabled = true
			} else {
				out.Capabilities[kind+"."+action] = "pending_field_validation"
			}
		}
		return enabled
	}
	powerQualified := qualified("power", system.ResetModes)
	bootQualified := qualified("boot", system.BootModes)
	firmwareActions := make([]string, 0, len(snapshot.Firmware)*2)
	for _, component := range snapshot.Firmware {
		if component.Updateable {
			firmwareActions = append(firmwareActions, component.Name, component.SoftwareID)
		}
	}
	firmwareQualified := qualified("firmware", firmwareActions)
	hasWritableBIOS := system.BIOS != nil && system.BIOS.SettingsURI != "" && len(system.BIOS.Attributes) > 0
	for kind, discovered := range map[string]bool{
		"power": len(system.ResetModes) > 0, "boot": len(system.BootTargets) > 0 && len(system.BootModes) > 0,
		"bios_read": system.BIOS != nil, "bios": hasWritableBIOS, "firmware_read": len(snapshot.Firmware) > 0,
		"firmware": snapshot.SupportsFirmware, "credential_rotate": snapshot.CurrentAccountID != "",
	} {
		switch {
		case !discovered:
			out.Capabilities[kind] = "unsupported"
		case kind == "bios_read" || kind == "firmware_read" ||
			kind == "power" && powerQualified || kind == "boot" && bootQualified || kind == "firmware" && firmwareQualified ||
			(kind == "bios" || kind == "credential_rotate") && s.hardwareWriteEnabled(ctx, p, snapshot, kind, ""):
			out.Capabilities[kind] = "supported"
		default:
			out.Capabilities[kind] = "pending_field_validation"
		}
	}
	return out
}

func (s *Service) getOob(w http.ResponseWriter, r *http.Request) error {
	p, asset, err := s.hardwareAsset(r, "provision.oob.read")
	if err != nil {
		return err
	}
	out, err := s.loadOob(r, p, asset)
	if err == nil {
		iam.JSON(w, 200, out)
	}
	return err
}

func (s *Service) bindOob(w http.ResponseWriter, r *http.Request) error {
	p, asset, err := s.hardwareAsset(r, "provision.oob.manage")
	if err != nil {
		return err
	}
	if s.Hardware == nil || s.Hardware.Connect == nil {
		return iam.Unavailable
	}
	var in h.ProvisionOobBindingWrite
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	endpoint, err := hardwareEndpoint(strings.TrimSpace(in.Endpoint))
	serial := strings.TrimSpace(in.ExpectedSerial)
	if err != nil || len(endpoint) > 512 || serial == "" || len(serial) > 200 || in.ExpectedSystemUuid == uuid.Nil {
		return iam.Invalid
	}
	ctx := r.Context()
	if s.Hardware.AuthorizeEndpoint != nil {
		if err = s.Hardware.AuthorizeEndpoint(ctx, *p, endpoint); err != nil {
			return iam.Denied
		}
	}
	if _, err := s.Hardware.Connect(endpoint, "validation", "validation"); err != nil {
		return hardwareRemoteError(err)
	}
	if s.Hardware.CheckIdentity != nil {
		if err = s.Hardware.CheckIdentity(ctx, *p, asset, in.ExpectedSystemUuid, serial); err != nil {
			return err
		}
	}
	err = s.IAM.Transaction(r, "provision.oob.bind", asset.String(), func(tx pgx.Tx) error {
		if err := s.hardwareAssetMutation(ctx, tx, p, asset); err != nil {
			return err
		}
		binding, err := s.readHardwareBinding(ctx, tx, p, asset)
		if err != nil && !errors.Is(err, iam.Missing) {
			return err
		}
		if binding.ID != uuid.Nil && binding.Endpoint == endpoint && binding.SystemUUID == in.ExpectedSystemUuid &&
			binding.Serial == serial && binding.Simulator == s.Hardware.Simulator {
			return nil
		}
		// 设备移到同一项目的另一个部署时，仅关闭旧绑定并保留历史。新作用域重新验证凭据。
		if _, err := tx.Exec(ctx, `UPDATE provision.oob_binding SET ended_at=now(),ended_by=$4
		 WHERE tenant_id=$1 AND project_id=$2 AND asset_id=$3 AND ended_at IS NULL`, p.TenantID, p.ProjectID, asset, p.UserID); err != nil {
			return err
		}
		id := uuid.New()
		iam.Audit(r, nil, map[string]any{"binding_id": id, "system_uuid": in.ExpectedSystemUuid})
		_, err = tx.Exec(ctx, `INSERT INTO provision.oob_binding(binding_id,tenant_id,project_id,deployment_id,asset_id,endpoint,system_uuid,serial,simulation,created_by)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, p.TenantID, p.ProjectID, p.DeploymentID, asset, endpoint, in.ExpectedSystemUuid, serial, s.Hardware.Simulator, p.UserID)
		return hardwareConflict(err)
	})
	if err != nil {
		return err
	}
	return s.getOobAfterMutation(w, r, p, asset)
}

func (s *Service) hardwareAssetMutation(ctx context.Context, tx pgx.Tx, p *iam.Principal, asset uuid.UUID) error {
	if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.oob.manage", true); err != nil {
		return err
	}
	if err := hardwareLockAsset(ctx, tx, asset); err != nil {
		return err
	}
	return hardwareAssetBusy(ctx, tx, asset)
}

func (s *Service) unbindOob(w http.ResponseWriter, r *http.Request) error {
	return s.removeOobReference(w, r, true)
}

func (s *Service) unbindOobCredential(w http.ResponseWriter, r *http.Request) error {
	return s.removeOobReference(w, r, false)
}

func (s *Service) removeOobReference(w http.ResponseWriter, r *http.Request, removeBinding bool) error {
	p, asset, err := s.hardwareAsset(r, "provision.oob.manage")
	if err != nil {
		return err
	}
	ctx := r.Context()
	action := "provision.oob.credential.remove"
	if removeBinding {
		action = "provision.oob.unbind"
	}
	err = s.IAM.Transaction(r, action, asset.String(), func(tx pgx.Tx) error {
		if err := s.hardwareAssetMutation(ctx, tx, p, asset); err != nil {
			return err
		}
		binding, err := s.readHardwareBinding(ctx, tx, p, asset)
		if errors.Is(err, iam.Missing) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE provision.oob_credential SET status='retired' WHERE binding_id=$1 AND status='active'`, binding.ID); err != nil {
			return err
		}
		if removeBinding {
			_, err = tx.Exec(ctx, `UPDATE provision.oob_binding SET ended_at=now(),ended_by=$2 WHERE binding_id=$1`, binding.ID, p.UserID)
		} else {
			_, err = tx.Exec(ctx, `UPDATE provision.oob_binding SET access_state='not_checked' WHERE binding_id=$1`, binding.ID)
		}
		return err
	})
	if err != nil {
		return err
	}
	return s.getOobAfterMutation(w, r, p, asset)
}

func (s *Service) getOobAfterMutation(w http.ResponseWriter, r *http.Request, p *iam.Principal, asset uuid.UUID) error {
	out, err := s.loadOob(r, p, asset)
	if err == nil {
		iam.JSON(w, 200, out)
	}
	return err
}

func (s *Service) replaceOobCredential(w http.ResponseWriter, r *http.Request) error {
	p, asset, err := s.hardwareAsset(r, "provision.oob.manage")
	if err != nil {
		return err
	}
	if s.Hardware == nil || s.Hardware.Secrets == nil || s.Hardware.Connect == nil {
		return iam.Unavailable
	}
	var in h.ProvisionOobCredentialWrite
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	username := strings.TrimSpace(in.Username)
	if in.Password == nil || *in.Password == "" || len(*in.Password) > 512 || username == "" || len(username) > 200 {
		return iam.Invalid
	}
	ctx := r.Context()
	binding, err := s.readHardwareBinding(ctx, s.IAM.Pool, p, asset)
	if err != nil {
		return err
	}
	if binding.Simulator != s.Hardware.Simulator {
		return businessFailure(409, "PROVISION_BMC_ENVIRONMENT_CHANGED", "Verify a binding in the current management environment")
	}
	if s.Hardware.AuthorizeEndpoint != nil {
		if err = s.Hardware.AuthorizeEndpoint(ctx, *p, binding.Endpoint); err != nil {
			return iam.Denied
		}
	}
	client, err := s.Hardware.Connect(binding.Endpoint, username, *in.Password)
	if err != nil {
		return hardwareRemoteError(err)
	}
	snapshot, err := s.discoverHardware(ctx, client, binding)
	if err != nil {
		return hardwareRemoteError(err)
	}
	readOobComponentEvidence(ctx, client, binding, &snapshot)
	now := time.Now().UTC()
	err = s.IAM.Transaction(r, "provision.oob.credential.replace", asset.String(), func(tx pgx.Tx) error {
		if err := s.hardwareAssetMutation(ctx, tx, p, asset); err != nil {
			return err
		}
		active, err := s.readHardwareBinding(ctx, tx, p, asset)
		if err != nil || active.ID != binding.ID {
			return iam.Conflict
		}
		password := []byte(*in.Password)
		defer clear(password)
		id, err := s.saveVerifiedOobCredential(ctx, tx, p, active, username, password, now)
		if err != nil {
			return err
		}
		iam.Audit(r, nil, map[string]any{"binding_id": binding.ID, "credential_ref": id})
		return saveHardwareDiscovery(ctx, tx, binding.ID, snapshot, now)
	})
	if err != nil {
		return err
	}
	if err := s.recordDiscoveredIdentity(r, p, asset); err != nil {
		return err
	}
	return s.getOobAfterMutation(w, r, p, asset)
}

func (s *Service) saveVerifiedOobCredential(ctx context.Context, tx pgx.Tx, p *iam.Principal, binding hardwareBinding, username string, password []byte, now time.Time) (uuid.UUID, error) {
	if active := binding.Credential; active != nil && active.Username == username {
		old, err := s.Hardware.Secrets.Get(ctx, active.Secret, hardwareSecretIdentity(p, active.ID))
		same := err == nil && subtle.ConstantTimeCompare(old, password) == 1
		clear(old)
		if same {
			return active.ID, nil
		}
	}
	id := uuid.New()
	secret, err := s.Hardware.Secrets.Put(ctx, hardwareSecretIdentity(p, id), password)
	if err != nil {
		return uuid.Nil, iam.Unavailable
	}
	if _, err := tx.Exec(ctx, `UPDATE provision.oob_credential SET status='retired' WHERE binding_id=$1 AND status='active'`, binding.ID); err != nil {
		return uuid.Nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO provision.oob_credential(credential_id,binding_id,secret_ref,username,version,status,created_by,verified_at)
 SELECT $1,$2,$3,$4,coalesce(max(version),0)+1,'active',$5,$6 FROM provision.oob_credential WHERE binding_id=$2`,
		id, binding.ID, secret, username, p.UserID, now)
	return id, err
}

func saveHardwareDiscovery(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, binding uuid.UUID, snapshot hardwareSnapshot, now time.Time) error {
	// Power/firmware readback refreshes the ordinary discovery snapshot too. Keep
	// previously collected inventory with its own timestamp when that lightweight
	// path did not query inventory and the resolved System is unchanged.
	_, err := db.Exec(ctx, `UPDATE provision.oob_binding SET discovered=CASE
	 WHEN $2::jsonb#>'{System,hardware}' IS NULL AND discovered#>'{System,hardware}' IS NOT NULL
	  AND $2::jsonb#>>'{System,uri}'=discovered#>>'{System,uri}'
	 THEN jsonb_set($2::jsonb,'{System,hardware}',discovered#>'{System,hardware}')
	 ELSE $2::jsonb END,observed_at=$3,identity_observed_at=coalesce(identity_observed_at,$3),access_state='reachable'
	 WHERE binding_id=$1 AND ended_at IS NULL AND (observed_at IS NULL OR observed_at<=$3)`, binding, snapshot, now)
	return err
}

func (s *Service) refreshOob(w http.ResponseWriter, r *http.Request) error {
	p, asset, err := s.hardwareAsset(r, "provision.oob.manage")
	if err != nil {
		return err
	}
	ctx := r.Context()
	binding, err := s.readHardwareBinding(ctx, s.IAM.Pool, p, asset)
	if err != nil {
		return err
	}
	if binding.Credential == nil {
		return businessFailure(409, "PROVISION_BMC_CREDENTIAL_REQUIRED", "Verify and bind a BMC credential first")
	}
	client, err := s.hardwareConnect(ctx, p, binding, *binding.Credential)
	if err != nil {
		return hardwareRemoteError(err)
	}
	now := time.Now().UTC()
	snapshot, discoveryErr := s.discoverHardware(ctx, client, binding)
	if discoveryErr == nil {
		readOobComponentEvidence(ctx, client, binding, &snapshot)
		now = time.Now().UTC()
	}
	err = s.IAM.Transaction(r, "provision.oob.refresh", asset.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.oob.manage", true); err != nil {
			return err
		}
		latest, err := s.readHardwareBinding(ctx, tx, p, asset)
		if err != nil || latest.ID != binding.ID || latest.Credential == nil || latest.Credential.ID != binding.Credential.ID {
			return iam.Conflict
		}
		if discoveryErr != nil {
			status := hardwareAccess(discoveryErr)
			iam.Audit(r, nil, map[string]any{"access_state": status})
			_, err := tx.Exec(ctx, `UPDATE provision.oob_binding SET access_state=$2 WHERE binding_id=$1 AND (observed_at IS NULL OR observed_at<=$3)`, binding.ID, status, now)
			return err
		}
		return saveHardwareDiscovery(ctx, tx, binding.ID, snapshot, now)
	})
	if err != nil {
		return err
	}
	if discoveryErr != nil && hardwareAccess(discoveryErr) == "unavailable" {
		var bad *iam.Failure
		if errors.As(discoveryErr, &bad) && bad.Status == 409 {
			return discoveryErr
		}
	}
	if discoveryErr == nil {
		if err := s.recordDiscoveredIdentity(r, p, asset); err != nil {
			return err
		}
	}
	return s.getOobAfterMutation(w, r, p, asset)
}

func (s *Service) recordDiscoveredIdentity(r *http.Request, p *iam.Principal, asset uuid.UUID) error {
	if s.Hardware == nil || s.Hardware.RecordDiscovery == nil {
		return nil
	}
	ctx := r.Context()
	return s.IAM.Transaction(r, "provision.oob.identity_observation", asset.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.oob.manage", true); err != nil {
			return err
		}
		binding, err := s.readHardwareBinding(ctx, tx, p, asset)
		if err != nil || binding.Snapshot == nil || binding.Access != "reachable" {
			return err
		}
		var observedAt, recordedAt *time.Time
		err = tx.QueryRow(ctx, `SELECT identity_observed_at,identity_recorded_at FROM provision.oob_binding
		 WHERE binding_id=$1 AND ended_at IS NULL FOR UPDATE`, binding.ID).Scan(&observedAt, &recordedAt)
		if err != nil || observedAt == nil || recordedAt != nil {
			return visibleRowError(err)
		}
		facts := HardwareFacts{BindingID: binding.ID, AssetID: asset, Endpoint: binding.Endpoint, SystemURI: binding.Snapshot.System.URI,
			SystemUUID: binding.SystemUUID.String(), Serial: binding.Serial, ObservedAt: *observedAt, Simulator: binding.Simulator}
		if _, err := s.Hardware.RecordDiscovery(ctx, *p, facts); err != nil {
			return businessFailure(503, "PROVISION_BMC_OBSERVATION_PENDING", "BMC identity was verified; refresh to retry the CMDB receipt")
		}
		_, err = tx.Exec(ctx, `UPDATE provision.oob_binding SET identity_recorded_at=now() WHERE binding_id=$1`, binding.ID)
		return err
	})
}

func (s *Service) getHardwareBIOS(w http.ResponseWriter, r *http.Request) error {
	p, asset, err := s.hardwareAsset(r, "provision.oob.read")
	if err != nil {
		return err
	}
	binding, err := s.readHardwareBinding(r.Context(), s.IAM.Pool, p, asset)
	if err != nil && !errors.Is(err, iam.Missing) {
		return err
	}
	iam.JSON(w, 200, hardwareBIOSResponse(binding))
	return nil
}

func hardwareBIOSResponse(binding hardwareBinding) h.ProvisionBiosSnapshot {
	out := h.ProvisionBiosSnapshot{AssetId: binding.Asset, State: "not_checked", Current: map[string]any{}, Pending: map[string]any{}, Attributes: map[string]h.ProvisionBiosAttribute{}}
	if binding.Snapshot != nil {
		out.ObservedAt = binding.ObservedAt
		out.State = "unsupported"
		system := binding.Snapshot.System
		if system.BIOS != nil {
			out.State = "available"
			if binding.Access != "reachable" {
				out.State = "unavailable"
			}
			out.Registry, out.Version, out.Etag = nonempty(system.BIOS.Registry), nonempty(system.BIOSVersion), nonempty(system.BIOS.SettingsETag)
			if system.BIOS.Current != nil {
				out.Current = system.BIOS.Current
			}
			if system.BIOS.Pending != nil {
				out.Pending = system.BIOS.Pending
			}
			for k, v := range system.BIOS.Attributes {
				out.Attributes[k] = h.ProvisionBiosAttribute{Allowed: append([]string{}, v.Allowed...), Type: v.Type, ReadOnly: v.ReadOnly, ResetRequired: v.ResetRequired}
			}
		}
	} else if slices.Contains([]string{"auth_failed", "unavailable", "permission_denied", "tls_error"}, binding.Access) {
		out.State = "unavailable"
	}
	return out
}
