package provision

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

func validHardwareInspection(in h.ProvisionHardwareInspectionRequest) bool {
	if len(in.AssetIds) == 0 || len(in.AssetIds) > 20 {
		return false
	}
	switch in.Kind {
	case "verify", "inventory", "bios":
	default:
		return false
	}
	seen := make(map[uuid.UUID]bool, len(in.AssetIds))
	for _, id := range in.AssetIds {
		if id == uuid.Nil || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

type hardwareInspectionTarget struct {
	index   int
	actor   *iam.Principal
	binding hardwareBinding
}

func (s *Service) inspectHardwareBatch(w http.ResponseWriter, r *http.Request) error {
	const permission = "provision.oob.read"
	ctx := r.Context()
	p := iam.Current(r)
	if p.ProjectID == nil {
		return businessFailure(400, "PROJECT_REQUIRED", "Select a project workspace")
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, p, *p.ProjectID, p.DeploymentID, permission, false); err != nil {
		return err
	}
	var in h.ProvisionHardwareInspectionRequest
	if err := iam.Decode(r, &in); err != nil || !validHardwareInspection(in) {
		return iam.Invalid
	}
	if s.Hardware == nil || s.Hardware.Connect == nil || s.Hardware.Secrets == nil {
		return iam.Unavailable
	}

	// 先核对整批资产范围再访问凭据与设备，不能借由未授权目标探测管理网。
	out := h.ProvisionHardwareInspectionResponse{Kind: in.Kind, Items: make([]h.ProvisionHardwareInspectionItem, len(in.AssetIds))}
	byEndpoint := make(map[string][]hardwareInspectionTarget)
	for i, id := range in.AssetIds {
		actor, err := s.hardwarePrincipalForAsset(ctx, p, id, permission, false)
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, iam.Missing) {
			return iam.Denied
		}
		if err != nil {
			return err
		}
		binding, err := s.readHardwareBinding(ctx, s.IAM.Pool, actor, id)
		switch {
		case errors.Is(err, iam.Missing):
			out.Items[i] = hardwareInspectionIssue(id, "not_configured", "PROVISION_BMC_BINDING_REQUIRED", "Configure a BMC binding first")
		case err != nil:
			return err
		case binding.Credential == nil:
			out.Items[i] = hardwareInspectionIssue(id, "not_configured", "PROVISION_BMC_CREDENTIAL_REQUIRED", "Configure a verified BMC credential first")
		default:
			byEndpoint[binding.Endpoint] = append(byEndpoint[binding.Endpoint], hardwareInspectionTarget{index: i, actor: actor, binding: binding})
		}
	}

	var workers errgroup.Group
	workers.SetLimit(4)
	for _, group := range byEndpoint {
		workers.Go(func() error {
			// 同一管理端点上的共享 Manager 顺序回查，避免批量创建过多会话。
			for _, target := range group {
				deviceCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				out.Items[target.index] = s.inspectHardwareTarget(deviceCtx, target, in.Kind)
				cancel()
			}
			return nil
		})
	}
	if err := workers.Wait(); err != nil {
		return err
	}
	out.Status = hardwareInspectionRollup(out.Items)
	items := make([]map[string]any, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, map[string]any{"asset_id": item.AssetId, "status": item.Status, "code": item.Code})
	}
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	audit := r.Clone(auditCtx)
	iam.EngineeringAudit(audit, p.ProjectID, p.DeploymentID)
	iam.Audit(audit, nil, map[string]any{"kind": out.Kind, "status": out.Status, "items": items})
	if err := s.IAM.Transaction(audit, "provision.oob.batch_inspect", p.ProjectID.String(), func(pgx.Tx) error { return nil }); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) inspectHardwareTarget(ctx context.Context, target hardwareInspectionTarget, kind h.ProvisionHardwareInspectionKind) h.ProvisionHardwareInspectionItem {
	binding := target.binding
	client, err := s.hardwareConnect(ctx, target.actor, binding, *binding.Credential)
	if err != nil {
		return hardwareInspectionReadError(binding.Asset, err)
	}
	inventory, err := client.Discover(ctx)
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return hardwareInspectionReadError(binding.Asset, err)
	}
	snapshot, err := hardwareSnapshotForBinding(inventory, binding)
	if err != nil {
		return hardwareInspectionReadError(binding.Asset, err)
	}
	now := time.Now().UTC()
	out := h.ProvisionHardwareInspectionItem{AssetId: binding.Asset, Status: "succeeded", ObservedAt: &now}
	binding.Access, binding.Snapshot, binding.ObservedAt = "reachable", &snapshot, &now
	switch kind {
	case "bios":
		if snapshot.System.BIOS == nil {
			if code := inventory.Issues["bios:"+snapshot.System.URI]; code != "" {
				return hardwareInspectionReadError(binding.Asset, &redfish.Error{Code: code})
			}
			out.Status, out.Code, out.Message = "unsupported", nonempty("PROVISION_BIOS_UNSUPPORTED"), nonempty("The device does not advertise BIOS settings")
			break
		}
		bios := hardwareBIOSResponse(binding)
		out.Bios = &bios
	case "inventory":
		device := s.oobResponse(ctx, target.actor, binding)
		device.Credential = nil
		if inventory.Issues["firmware"] != "" {
			device.Capabilities["firmware_read"] = "needs_discovery"
			device.Capabilities["firmware"] = "needs_discovery"
		}
		if inventory.Issues["bios:"+snapshot.System.URI] != "" {
			device.Capabilities["bios_read"] = "needs_discovery"
			device.Capabilities["bios"] = "needs_discovery"
		}
		out.System = &device
		if inventory.Issues["firmware"] != "" || inventory.Issues["managers"] != "" || inventory.Issues["chassis"] != "" {
			out.Status, out.Code, out.Message = "unknown", nonempty("PROVISION_BMC_INVENTORY_PARTIAL"), nonempty("Some devices or components could not be verified in the current inventory read")
		}
	}
	return out
}

func hardwareInspectionIssue(asset uuid.UUID, status h.ProvisionHardwareInspectionItemStatus, code, message string) h.ProvisionHardwareInspectionItem {
	return h.ProvisionHardwareInspectionItem{AssetId: asset, Status: status, Code: nonempty(code), Message: nonempty(message)}
}

func hardwareInspectionReadError(asset uuid.UUID, err error) h.ProvisionHardwareInspectionItem {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return hardwareInspectionIssue(asset, "unavailable", "PROVISION_BMC_INSPECTION_TIMEOUT", "The device read did not finish within the inspection window")
	}
	var remote *redfish.Error
	if errors.As(err, &remote) {
		message := remote.Message
		if message == "" {
			message = "The management service could not verify the requested resource"
		}
		switch remote.Code {
		case "REDFISH_NOT_FOUND", "REDFISH_UNSUPPORTED":
			return hardwareInspectionIssue(asset, "unsupported", remote.Code, message)
		case "REDFISH_AUTH", "REDFISH_FORBIDDEN", "REDFISH_ENDPOINT_DENIED", "REDFISH_TLS":
			return hardwareInspectionIssue(asset, "failed", remote.Code, message)
		default:
			return hardwareInspectionIssue(asset, "unavailable", remote.Code, message)
		}
	}
	var failure *iam.Failure
	if errors.As(err, &failure) {
		switch failure.Code {
		case "PROVISION_BMC_IDENTITY_MISMATCH", "PROVISION_BMC_IDENTITY_AMBIGUOUS":
			return hardwareInspectionIssue(asset, "unknown", failure.Code, failure.Message)
		case iam.Denied.Code:
			return hardwareInspectionIssue(asset, "failed", failure.Code, failure.Message)
		}
	}
	return hardwareInspectionIssue(asset, "unavailable", "PROVISION_BMC_INSPECTION_UNAVAILABLE", "The device read could not be completed")
}

func hardwareInspectionRollup(items []h.ProvisionHardwareInspectionItem) h.ProvisionHardwareInspectionResponseStatus {
	var succeeded int
	for _, item := range items {
		if item.Status == "succeeded" {
			succeeded++
		}
	}
	switch {
	case succeeded == 0:
		return "failed"
	case succeeded == len(items):
		return "succeeded"
	default:
		return "partial"
	}
}
