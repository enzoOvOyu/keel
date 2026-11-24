package provision

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/provision/redfish"
)

type HardwareService struct {
	Connect              func(endpoint, username, password string) (*redfish.Client, error)
	Secrets              secretstore.SecretStore
	Store                func(context.Context) (storage.ObjectStore, error)
	ScheduleFirmware     func(context.Context, iam.Principal, uuid.UUID, string) error
	FirmwareReferences   func(context.Context, iam.Principal, uuid.UUID) ([]h.ProvisionHardwareFlowReference, error)
	FirmwareSigningRoots map[string]*x509.CertPool
	// Simulator is a deployment property and must only be enabled on an isolated management origin.
	Simulator bool
	// AuthorizeEndpoint can narrow the deployment allowlist to the saved engineering scope.
	AuthorizeEndpoint func(context.Context, iam.Principal, string) error
	ResolveDeployment func(context.Context, iam.Principal, uuid.UUID) (*uuid.UUID, error)
	// Enable is an optional field qualification check for an exact hardware tuple and action.
	Enable func(context.Context, iam.Principal, HardwareQualification) bool
	// CheckIdentity verifies existing retained CMDB identifiers before binding an expected identity.
	CheckIdentity   func(context.Context, iam.Principal, uuid.UUID, uuid.UUID, string) error
	RecordFacts     func(context.Context, iam.Principal, HardwareFacts) ([]HardwareFactReceipt, error)
	RecordDiscovery func(context.Context, iam.Principal, HardwareFacts) ([]HardwareFactReceipt, error)
}

type HardwareQualification struct {
	Manufacturer, Model, BMCVersion, AdapterVersion, Kind, Action string
}

type HardwareFacts struct {
	OperationID, BindingID, AssetID         uuid.UUID
	Endpoint, SystemURI, SystemUUID, Serial string
	ObservedAt                              time.Time
	// Versions consists of the supported normalized host-scoped software families.
	Versions  map[string]string
	Simulator bool
}

type HardwareFactReceipt = h.ProvisionHardwareObservation

const hardwareScope = "tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid"
const unbound = "unbound"
const pendingIdentity = "identity_pending"
const bound = "bound"

func (s *Service) registerHardware(mux *http.ServeMux) {
	for path, handler := range map[string]iam.Handler{
		"GET /assets/{asset_id}/oob":                         s.getOob,
		"PUT /assets/{asset_id}/oob/binding":                 s.bindOob,
		"DELETE /assets/{asset_id}/oob/binding":              s.unbindOob,
		"PUT /assets/{asset_id}/oob/credential":              s.replaceOobCredential,
		"DELETE /assets/{asset_id}/oob/credential":           s.unbindOobCredential,
		"POST /assets/{asset_id}/oob/credential/rotate":      s.planOobRotation,
		"POST /assets/{asset_id}/oob/refresh":                s.refreshOob,
		"GET /assets/{asset_id}/bios":                        s.getHardwareBIOS,
		"GET /firmware-packages":                             s.listFirmwarePackages,
		"POST /firmware-packages":                            s.uploadFirmwarePackage,
		"POST /firmware-packages/{package_id}/approve":       s.changeFirmwarePackage,
		"POST /firmware-packages/{package_id}/retire":        s.changeFirmwarePackage,
		"POST /hardware-inspections":                         s.inspectHardwareBatch,
		"GET /hardware-operations":                           s.listHardwareOperations,
		"POST /hardware-operations":                          s.planHardware,
		"GET /hardware-operations/{operation_id}":            s.getHardwareOperation,
		"POST /hardware-operations/{operation_id}/approve":   s.approveHardware,
		"POST /hardware-operations/{operation_id}/execute":   s.runHardware,
		"POST /hardware-operations/{operation_id}/reconcile": s.runHardware,
		"POST /hardware-operations/{operation_id}/reboot":    s.runHardware,
		"POST /hardware-operations/{operation_id}/cancel":    s.cancelHardware,
	} {
		s.IAM.Route(mux, strings.Replace(path, " /", " /api/v1/provision/", 1), "", handler)
	}
}

func hardwarePathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, iam.Invalid
	}
	return id, nil
}

func (s *Service) hardwareAsset(r *http.Request, permission string) (*iam.Principal, uuid.UUID, error) {
	p, err := s.scope(r, permission)
	if err != nil {
		return nil, uuid.Nil, err
	}
	id, err := hardwarePathID(r, "asset_id")
	if err != nil {
		return nil, id, err
	}
	boundPrincipal, err := s.hardwarePrincipalForAsset(r.Context(), p, id, permission, r.Method != http.MethodGet)
	if err != nil {
		return nil, id, err
	}
	iam.EngineeringAudit(r, boundPrincipal.ProjectID, boundPrincipal.DeploymentID)
	return boundPrincipal, id, nil
}

func (s *Service) hardwarePrincipalForAsset(ctx context.Context, p *iam.Principal, id uuid.UUID, permission string, write bool) (*iam.Principal, error) {
	bound := *p
	if s.Hardware != nil && s.Hardware.ResolveDeployment != nil {
		deployment, err := s.Hardware.ResolveDeployment(ctx, *p, id)
		if err != nil {
			return nil, err
		}
		bound.DeploymentID = deployment
	} else if err := s.validateHardwareTargets(ctx, *p, []uuid.UUID{id}); err != nil {
		return nil, err
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &bound, *bound.ProjectID, bound.DeploymentID, permission, write); err != nil {
		return nil, err
	}
	return &bound, nil
}

func (s *Service) validateHardwareTargets(ctx context.Context, p iam.Principal, ids []uuid.UUID) error {
	if s.ValidateLiveTargets == nil {
		return iam.Unavailable
	}
	return s.ValidateLiveTargets(ctx, p, *p.ProjectID, p.DeploymentID, ids, []string{
		"server", "management_server", "storage", "storage_appliance", "compute_tray",
	})
}

type hardwareCredential struct {
	ID, Secret uuid.UUID
	Username   string
	Version    int
	Verified   *time.Time
}

type hardwareBinding struct {
	ID, Asset, SystemUUID    uuid.UUID
	Endpoint, Serial, Access string
	ObservedAt               *time.Time
	Simulator                bool
	Snapshot                 *hardwareSnapshot
	Credential               *hardwareCredential
}

type hardwareSnapshot struct {
	System           redfish.System
	Manager          redfish.Manager
	Firmware         []redfish.Firmware
	SupportsFirmware bool
	CurrentAccountID string
}

func (s *Service) readHardwareBinding(ctx context.Context, db queryRow, p *iam.Principal, asset uuid.UUID) (out hardwareBinding, err error) {
	out.Asset = asset
	err = db.QueryRow(ctx, `SELECT binding_id,system_uuid,endpoint,serial,access_state,observed_at,simulation,discovered
	 FROM provision.oob_binding WHERE `+hardwareScope+` AND asset_id=$4 AND ended_at IS NULL`,
		p.TenantID, p.ProjectID, p.DeploymentID, asset).Scan(&out.ID, &out.SystemUUID, &out.Endpoint, &out.Serial, &out.Access, &out.ObservedAt, &out.Simulator, &out.Snapshot)
	if err != nil {
		return out, visibleRowError(err)
	}
	credential, err := getHardwareCredential(ctx, db, out.ID, uuid.Nil)
	if err == nil {
		out.Credential = &credential
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	return out, nil
}

func getHardwareCredential(ctx context.Context, db queryRow, binding, credential uuid.UUID) (out hardwareCredential, err error) {
	err = db.QueryRow(ctx, `SELECT credential_id,secret_ref,username,version,verified_at FROM provision.oob_credential
	 WHERE binding_id=$1 AND (($2::uuid='00000000-0000-0000-0000-000000000000' AND status='active') OR credential_id=$2)`,
		binding, credential).Scan(&out.ID, &out.Secret, &out.Username, &out.Version, &out.Verified)
	return
}

func hardwareSecretIdentity(p *iam.Principal, id uuid.UUID) secretstore.Identity {
	scope := fmt.Sprintf("tenant/%s/project/%s", p.TenantID, p.ProjectID)
	if p.DeploymentID != nil {
		scope += "/deployment/" + p.DeploymentID.String()
	}
	return secretstore.Identity{Purpose: "provision_bmc_password", Scope: scope, Owner: id.String()}
}

func (s *Service) hardwareConnect(ctx context.Context, p *iam.Principal, binding hardwareBinding, credential hardwareCredential) (*redfish.Client, error) {
	if s.Hardware == nil || s.Hardware.Connect == nil || s.Hardware.Secrets == nil || binding.Simulator != s.Hardware.Simulator {
		return nil, iam.Unavailable
	}
	if s.Hardware.AuthorizeEndpoint != nil {
		if err := s.Hardware.AuthorizeEndpoint(ctx, *p, binding.Endpoint); err != nil {
			return nil, iam.Denied
		}
	}
	password, err := s.Hardware.Secrets.Get(ctx, credential.Secret, hardwareSecretIdentity(p, credential.ID))
	if err != nil {
		return nil, iam.Unavailable
	}
	defer clear(password)
	return s.Hardware.Connect(binding.Endpoint, credential.Username, string(password))
}

func (s *Service) discoverHardware(ctx context.Context, client *redfish.Client, binding hardwareBinding) (hardwareSnapshot, error) {
	inventory, err := client.Discover(ctx)
	if err != nil {
		return hardwareSnapshot{}, err
	}
	return hardwareSnapshotForBinding(inventory, binding)
}

func hardwareSnapshotForBinding(inventory redfish.Inventory, binding hardwareBinding) (hardwareSnapshot, error) {
	var out hardwareSnapshot
	for _, system := range inventory.Systems {
		found, parseErr := uuid.Parse(system.UUID)
		if parseErr != nil || found != binding.SystemUUID || strings.TrimSpace(system.Serial) != binding.Serial {
			continue
		}
		if out.System.URI != "" {
			return hardwareSnapshot{}, businessFailure(409, "PROVISION_BMC_IDENTITY_AMBIGUOUS", "The service reports more than one matching system")
		}
		out.System = system
	}
	if out.System.URI == "" {
		return hardwareSnapshot{}, businessFailure(409, "PROVISION_BMC_IDENTITY_MISMATCH", "The management service did not confirm the saved system UUID and serial")
	}
	for _, manager := range inventory.Managers {
		if manager.URI == out.System.ManagerURI {
			out.Manager = manager
			break
		}
	}
	if bios := out.System.BIOS; bios != nil {
		// 独立回读也可能遇到 BIOS Registry 未公开的密码类属性。
		for _, values := range []map[string]any{bios.Current, bios.Pending} {
			for name := range values {
				if strings.Contains(strings.ToLower(name), "password") {
					delete(values, name)
				}
			}
		}
		for name, definition := range bios.Attributes {
			if definition.WriteOnly || strings.EqualFold(definition.Type, "Password") || strings.Contains(strings.ToLower(name), "password") {
				delete(bios.Current, name)
				delete(bios.Pending, name)
				delete(bios.Attributes, name)
			}
		}
	}
	for _, item := range inventory.Firmware {
		if len(item.RelatedURIs) == 0 {
			// An unscoped inventory cannot identify a component on a multi-system service.
			if len(inventory.Systems) != 1 {
				continue
			}
		} else {
			match := false
			for _, related := range item.RelatedURIs {
				if related == out.System.URI || related == out.System.ManagerURI || related == out.System.ChassisURI {
					match = true
					break
				}
			}
			if !match {
				continue
			}
		}
		out.Firmware = append(out.Firmware, item)
	}
	out.SupportsFirmware = inventory.FirmwareUpdateSupported
	out.CurrentAccountID = inventory.CurrentAccountID
	return out, nil
}

func (s *Service) hardwareWriteEnabled(ctx context.Context, p *iam.Principal, snapshot hardwareSnapshot, kind, action string) bool {
	if s.Hardware == nil {
		return false
	}
	if s.Hardware.Simulator {
		return true
	}
	return s.Hardware.Enable != nil && s.Hardware.Enable(ctx, *p, HardwareQualification{
		Manufacturer: snapshot.System.Manufacturer, Model: snapshot.System.Model,
		BMCVersion: snapshot.Manager.FirmwareVersion, AdapterVersion: redfish.Version, Kind: kind, Action: action,
	})
}

func hardwareEndpoint(value string) (string, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", iam.Invalid
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = ""
	if u.Port() == "443" {
		u.Host = strings.TrimSuffix(u.Host, ":443")
	}
	return u.String(), nil
}

func hardwareAccess(err error) string {
	if err == nil {
		return "reachable"
	}
	var remote *redfish.Error
	if errors.As(err, &remote) {
		switch remote.Code {
		case "REDFISH_AUTH":
			return "auth_failed"
		case "REDFISH_FORBIDDEN":
			return "permission_denied"
		case "REDFISH_TLS":
			return "tls_error"
		case "REDFISH_NOT_FOUND", "REDFISH_UNSUPPORTED":
			return "unsupported"
		}
	}
	return "unavailable"
}

func hardwareRemoteError(err error) error {
	var remote *redfish.Error
	if !errors.As(err, &remote) {
		return err
	}
	status := 503
	switch remote.Code {
	case "REDFISH_AUTH", "REDFISH_FORBIDDEN", "REDFISH_ENDPOINT_DENIED":
		status = 403
	case "REDFISH_UNSUPPORTED", "REDFISH_INPUT", "REDFISH_ENDPOINT_INVALID":
		status = 422
	}
	return businessFailure(status, remote.Code, remote.Message)
}

func hardwareLockAsset(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provision:hardware:"+id.String())
	return err
}

func hardwareAssetBusy(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provision.hardware_lock WHERE lock_key=$1)`, "host:"+id.String()).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return businessFailure(409, "PROVISION_HARDWARE_BUSY", "An active hardware operation must be reconciled first")
	}
	return nil
}

func hardwareConflict(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return iam.Conflict
	}
	return err
}
