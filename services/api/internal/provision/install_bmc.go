package provision

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

type installBMCTarget struct {
	id     uuid.UUID
	serial *string
}

func (s *Service) prepareBatchBMC(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.oob.manage")
	if err != nil {
		return err
	}
	ctx := r.Context()
	if err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
		return err
	}
	if s.Hardware == nil || s.Hardware.Secrets == nil || s.Hardware.Connect == nil {
		return iam.Unavailable
	}
	batch, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	var in h.ProvisionInstallBmcPreparation
	if iam.Decode(r, &in) != nil || len(in.Targets) == 0 || len(in.Targets) > 20 {
		return iam.Invalid
	}
	var username string
	var password []byte
	if in.Credential != nil {
		username = strings.TrimSpace(in.Credential.Username)
		password = []byte(value(in.Credential.Password))
		defer clear(password)
		if username == "" || len(username) > 200 || len(password) == 0 || len(password) > 512 {
			return iam.Invalid
		}
	}
	ids := make([]uuid.UUID, 0, len(in.Targets))
	for _, target := range in.Targets {
		ids = append(ids, target.AssetId)
	}
	if !sortedIDs(ids) {
		return iam.Invalid
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT t.asset_id,t.target_id,COALESCE(t.expected_serial,t.installed_serial)`+targetJoins+
		` WHERE `+scopedManifest+` AND b.batch_id=$4 AND t.asset_id=ANY($5)`, p.TenantID, p.ProjectID, p.DeploymentID, batch, ids)
	if err != nil {
		return err
	}
	targets := make(map[uuid.UUID]installBMCTarget, len(ids))
	for rows.Next() {
		var asset uuid.UUID
		var target installBMCTarget
		if err = rows.Scan(&asset, &target.id, &target.serial); err != nil {
			rows.Close()
			return err
		}
		targets[asset] = target
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	if len(targets) != len(ids) {
		return iam.Missing
	}
	items := make([]h.ProvisionInstallBmcStatus, len(in.Targets))
	var group errgroup.Group
	group.SetLimit(4)
	for i, input := range in.Targets {
		group.Go(func() error {
			request := r.Clone(iam.WithEngineeringAudit(ctx, p.ProjectID, p.DeploymentID))
			items[i] = s.prepareInstallBMC(request, p, targets[input.AssetId], input, username, password)
			return nil
		})
	}
	_ = group.Wait()
	iam.JSON(w, http.StatusOK, struct {
		Items []h.ProvisionInstallBmcStatus `json:"items"`
	}{items})
	return nil
}

func (s *Service) prepareInstallBMC(r *http.Request, actor *iam.Principal, target installBMCTarget, input h.ProvisionInstallBmcTarget, username string, password []byte) h.ProvisionInstallBmcStatus {
	ctx := r.Context()
	item := h.ProvisionInstallBmcStatus{AssetId: input.AssetId, ExpectedSerial: target.serial, State: "unverified"}
	result := func(state h.ProvisionInstallBmcStatusState, message string) h.ProvisionInstallBmcStatus {
		item.State, item.Message = state, nonempty(message)
		return item
	}
	p, err := s.hardwarePrincipalForAsset(ctx, actor, input.AssetId, "provision.oob.manage", true)
	if err != nil {
		return result("unverified", hardwareErrorMessage(err))
	}
	existing, err := s.readHardwareBinding(ctx, s.IAM.Pool, p, input.AssetId)
	if err != nil && !errors.Is(err, iam.Missing) {
		return result("unverified", hardwareErrorMessage(err))
	}
	endpoint := strings.TrimSpace(value(input.Endpoint))
	if endpoint == "" {
		endpoint = existing.Endpoint
	}
	if endpoint == "" {
		return result("unbound", "Provide the management endpoint for this device")
	}
	endpoint, err = hardwareEndpoint(endpoint)
	if err != nil || len(endpoint) > 512 {
		return result("unverified", "Enter a valid HTTPS management endpoint")
	}
	item.Endpoint = &endpoint
	if s.Hardware.AuthorizeEndpoint != nil {
		if err = s.Hardware.AuthorizeEndpoint(ctx, *p, endpoint); err != nil {
			return result("unverified", hardwareErrorMessage(err))
		}
	}
	serial := strings.TrimSpace(value(target.serial))
	provided := strings.TrimSpace(value(input.ExpectedSerial))
	switch {
	case serial != "" && provided != "" && !strings.EqualFold(serial, provided):
		return result("unverified", "The supplied serial differs from the installation target")
	case serial == "" && provided != "":
		serial = provided
	case serial == "" && endpoint == existing.Endpoint:
		serial = existing.Serial
	}
	if serial == "" || len(serial) > 200 {
		return result("unverified", "Provide the device serial number to verify its identity")
	}
	item.ExpectedSerial = &serial

	reuse := existing.Endpoint == endpoint && strings.EqualFold(existing.Serial, serial) && existing.Credential != nil && existing.Simulator == s.Hardware.Simulator
	var client *redfish.Client
	if reuse && (len(password) == 0 || installBMCReady(existing, s.Hardware.Simulator)) {
		client, err = s.hardwareConnect(ctx, p, existing, *existing.Credential)
		reuse = true
	} else if len(password) != 0 {
		client, err = s.Hardware.Connect(endpoint, username, string(password))
		reuse = false
	} else {
		return result("credentials_required", "Provide the management credential for this device")
	}
	if err != nil {
		return result("unverified", hardwareErrorMessage(err))
	}
	inventory, err := client.Discover(ctx)
	if err != nil {
		return result("unverified", hardwareErrorMessage(err))
	}
	binding, err := identifyInstallBMC(inventory, input.AssetId, endpoint, serial, existing, s.Hardware.Simulator)
	if err != nil {
		return result("unverified", hardwareErrorMessage(err))
	}
	if s.Hardware.CheckIdentity != nil {
		if err = s.Hardware.CheckIdentity(ctx, *p, input.AssetId, binding.SystemUUID, binding.Serial); err != nil {
			return result("unverified", hardwareErrorMessage(err))
		}
	}
	snapshot, err := hardwareSnapshotForBinding(inventory, binding)
	if err != nil {
		return result("unverified", hardwareErrorMessage(err))
	}
	if err = s.persistInstallBMC(r, p, target, existing, binding, snapshot, username, password, reuse); err != nil {
		return result("unverified", hardwareErrorMessage(err))
	}
	if err = s.recordDiscoveredIdentity(r, p, input.AssetId); err != nil {
		return result("ready", hardwareErrorMessage(err))
	}
	return result("ready", "")
}

func identifyInstallBMC(inventory redfish.Inventory, asset uuid.UUID, endpoint, serial string, existing hardwareBinding, simulator bool) (hardwareBinding, error) {
	binding := hardwareBinding{Asset: asset, Endpoint: endpoint, Simulator: simulator}
	for _, system := range inventory.Systems {
		if !strings.EqualFold(strings.TrimSpace(system.Serial), serial) {
			continue
		}
		id, err := uuid.Parse(system.UUID)
		if err != nil || id == uuid.Nil || binding.SystemUUID != uuid.Nil {
			return binding, businessFailure(409, "PROVISION_BMC_IDENTITY_AMBIGUOUS", "The endpoint did not report one unique management system for this serial")
		}
		binding.SystemUUID, binding.Serial = id, strings.TrimSpace(system.Serial)
	}
	if binding.SystemUUID == uuid.Nil || (existing.Endpoint == endpoint &&
		(existing.SystemUUID != binding.SystemUUID || !strings.EqualFold(strings.TrimSpace(existing.Serial), binding.Serial))) {
		return binding, businessFailure(409, "PROVISION_BMC_IDENTITY_MISMATCH", "The endpoint did not confirm the installation target's identity")
	}
	return binding, nil
}

func (s *Service) persistInstallBMC(r *http.Request, p *iam.Principal, target installBMCTarget, existing, binding hardwareBinding, snapshot hardwareSnapshot, username string, password []byte, reuse bool) error {
	ctx := r.Context()
	iam.EngineeringAudit(r, p.ProjectID, p.DeploymentID)
	return s.IAM.Transaction(r, "provision.install.prepare_bmc", binding.Asset.String(), func(tx pgx.Tx) error {
		var serial *string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(expected_serial,installed_serial) FROM provision.install_target WHERE target_id=$1 FOR UPDATE`, target.id).Scan(&serial); err != nil {
			return visibleRowError(err)
		}
		if serial != nil && !strings.EqualFold(strings.TrimSpace(*serial), binding.Serial) {
			return iam.Conflict
		}
		if err := s.hardwareAssetMutation(ctx, tx, p, binding.Asset); err != nil {
			return err
		}
		active, err := s.readHardwareBinding(ctx, tx, p, binding.Asset)
		if err != nil && !errors.Is(err, iam.Missing) {
			return err
		}
		if active.ID != existing.ID || credentialID(active) != credentialID(existing) {
			return iam.Conflict
		}
		if active.Endpoint != binding.Endpoint || active.SystemUUID != binding.SystemUUID || active.Simulator != binding.Simulator {
			if _, err = tx.Exec(ctx, `UPDATE provision.oob_binding SET ended_at=now(),ended_by=$4
 WHERE tenant_id=$1 AND project_id=$2 AND asset_id=$3 AND ended_at IS NULL`, p.TenantID, p.ProjectID, binding.Asset, p.UserID); err != nil {
				return err
			}
			binding.ID = uuid.New()
			_, err = tx.Exec(ctx, `INSERT INTO provision.oob_binding(binding_id,tenant_id,project_id,deployment_id,asset_id,endpoint,system_uuid,serial,simulation,created_by)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, binding.ID, p.TenantID, p.ProjectID, p.DeploymentID, binding.Asset, binding.Endpoint, binding.SystemUUID, binding.Serial, binding.Simulator, p.UserID)
			if err != nil {
				return hardwareConflict(err)
			}
			active = binding
		} else {
			binding.ID = active.ID
		}
		now := time.Now().UTC()
		if !reuse {
			if _, err = s.saveVerifiedOobCredential(ctx, tx, p, active, username, password, now); err != nil {
				return err
			}
		} else if _, err = tx.Exec(ctx, `UPDATE provision.oob_credential SET verified_at=$2 WHERE credential_id=$1`, active.Credential.ID, now); err != nil {
			return err
		}
		if err = saveHardwareDiscovery(ctx, tx, binding.ID, snapshot, now); err != nil {
			return err
		}
		iam.Audit(r, nil, map[string]any{"target_id": target.id, "binding_id": binding.ID})
		_, err = tx.Exec(ctx, `UPDATE provision.install_target SET expected_serial=COALESCE(expected_serial,installed_serial,$2)
 WHERE target_id=$1`, target.id, binding.Serial)
		return err
	})
}

func credentialID(binding hardwareBinding) uuid.UUID {
	if binding.Credential != nil {
		return binding.Credential.ID
	}
	return uuid.Nil
}

func installBMCReady(binding hardwareBinding, simulator bool) bool {
	return binding.Simulator == simulator && binding.Credential != nil && binding.Credential.Verified != nil &&
		binding.Snapshot != nil && binding.Access == "reachable"
}

func (s *Service) readInstallBMCStates(ctx context.Context, p *iam.Principal, ids []uuid.UUID) (map[uuid.UUID]h.ProvisionInstallBmcStatus, error) {
	out := make(map[uuid.UUID]h.ProvisionInstallBmcStatus, len(ids))
	if s.Hardware == nil || !s.IAM.AllowedWithDB(ctx, s.IAM.Pool, p.UserID, "provision.oob.read", p.TenantID, p.ProjectID, p.DeploymentID) {
		return out, nil
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT target.asset_id,b.endpoint,b.serial,
 CASE WHEN b.binding_id IS NULL THEN 'unbound'
 WHEN c.verified_at IS NULL THEN 'credentials_required'
 WHEN b.access_state='reachable' AND b.discovered IS NOT NULL AND b.simulation=$5 THEN 'ready'
 ELSE 'unverified' END
 FROM unnest($4::uuid[]) target(asset_id)
 LEFT JOIN provision.oob_binding b ON b.asset_id=target.asset_id AND b.tenant_id=$1 AND b.project_id=$2
 AND ($3::uuid IS NULL OR b.deployment_id=$3) AND b.ended_at IS NULL
 LEFT JOIN provision.oob_credential c ON c.binding_id=b.binding_id AND c.status='active'`, p.TenantID, p.ProjectID, p.DeploymentID, ids, s.Hardware.Simulator)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var status h.ProvisionInstallBmcStatus
		if err = rows.Scan(&status.AssetId, &status.Endpoint, &status.ExpectedSerial, &status.State); err != nil {
			return nil, err
		}
		out[status.AssetId] = status
	}
	return out, rows.Err()
}
