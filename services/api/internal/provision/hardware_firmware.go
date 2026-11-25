package provision

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/provision/redfish"
)

const firmwareUploadLimit = 1 << 30

type firmwarePackage struct {
	Info            h.ProvisionFirmwarePackage
	ObjectKey, Hash string
}

func hardwareID(p *iam.Principal, key, kind string) uuid.UUID {
	scope := kind + ":" + p.UserID.String() + ":"
	if p.DeploymentID != nil {
		scope += p.DeploymentID.String() + ":"
	}
	return uuid.NewSHA1(*p.ProjectID, []byte(scope+key))
}

func readFirmwarePackage(ctx context.Context, db queryRow, p *iam.Principal, id uuid.UUID) (out firmwarePackage, err error) {
	var state h.ProvisionFirmwarePackageState
	var timestamp time.Time
	err = db.QueryRow(ctx, `SELECT metadata,state,created_at,object_key,request_hash FROM provision.firmware_package WHERE `+
		hardwareScope+` AND package_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id).
		Scan(&out.Info, &state, &timestamp, &out.ObjectKey, &out.Hash)
	out.Info.PackageId, out.Info.CreatedAt, out.Info.State = id, timestamp, state
	return out, visibleRowError(err)
}

func (s *Service) uploadFirmwarePackage(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.hardware.plan")
	if err != nil {
		return err
	}
	if s.Hardware == nil || s.Hardware.Store == nil {
		return iam.Unavailable
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, firmwareUploadLimit+(1<<20))
	if err = r.ParseMultipartForm(1 << 20); err != nil {
		return businessFailure(422, "PROVISION_FIRMWARE_UPLOAD_INVALID", "Send a bounded multipart firmware package")
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		return iam.Invalid
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > firmwareUploadLimit || len(r.MultipartForm.File["file"]) != 1 {
		return iam.Invalid
	}
	value := func(key string) string {
		return strings.TrimSpace(r.PostForm.Get(key))
	}
	id := hardwareID(p, key, "firmware-package")
	in := h.ProvisionFirmwarePackage{Vendor: value("vendor"), Model: value("model"), HardwareRevision: value("hardware_revision"),
		Component: value("component"), Version: value("version"), Source: value("source"), Sha256: strings.ToLower(value("sha256")),
		MinimumBmcVersion: nonempty(value("minimum_bmc_version")), ReleaseNotes: nonempty(value("release_notes")), ByteSize: header.Size}
	assets, err := firmwareUploadAssets(r.MultipartForm.Value["asset_ids"])
	if err != nil {
		return err
	}
	if from := value("supported_from"); from != "" {
		for _, item := range strings.Split(from, ",") {
			item = strings.TrimSpace(item)
			if item == "" || len(item) > 100 {
				return iam.Invalid
			}
			in.SupportedFrom = append(in.SupportedFrom, item)
		}
		slices.Sort(in.SupportedFrom)
		in.SupportedFrom = slices.Compact(in.SupportedFrom)
	}
	for _, field := range []string{in.Vendor, in.Model, in.HardwareRevision, in.Component, in.Version} {
		if len(field) > 200 || (len(assets) == 0 && field == "") {
			return iam.Invalid
		}
	}
	if in.Version == "" || in.Source == "" || len(in.Source) > 2000 || len(in.SupportedFrom) > 32 ||
		(len(assets) == 0 && len(in.SupportedFrom) == 0) ||
		len(value("release_notes")) > 8000 || len(value("minimum_bmc_version")) > 100 || slices.Contains(in.SupportedFrom, in.Version) {
		return iam.Invalid
	}
	hash := sha256.New()
	n, err := io.Copy(hash, file)
	if err != nil {
		return err
	}
	digest := hash.Sum(nil)
	checksum := hex.EncodeToString(digest)
	if n != header.Size || (in.Sha256 != "" && in.Sha256 != checksum) {
		return businessFailure(422, "PROVISION_FIRMWARE_DIGEST_MISMATCH", "The uploaded binary does not match the expected SHA-256 checksum")
	}
	in.Sha256 = checksum
	requested := in
	ctx := r.Context()
	if len(assets) > 0 {
		// 重试沿用已写入的兼容性范围，设备升级后的版本变化不影响原请求。
		prior, err := readFirmwarePackage(ctx, s.IAM.Pool, p, id)
		switch {
		case err == nil:
			in = prior.Info
		case errors.Is(err, iam.Missing):
			if err := s.inferFirmwareCompatibility(ctx, p, assets, &in); err != nil {
				return err
			}
		default:
			return err
		}
	}
	signature, err := firmwareMultipartSignature(r.MultipartForm, digest, s.Hardware.FirmwareSigningRoots[in.Vendor])
	if err != nil {
		return err
	}
	signatureState := h.ProvisionFirmwarePackageSignatureState("unsigned")
	in.SignatureMethod, in.SignerFingerprint = nil, nil
	if signature.Method != "" {
		signatureState = "verified"
		in.SignatureMethod = &signature.Method
		in.SignerFingerprint = &signature.SignerFingerprint
	}
	in.SignatureState = &signatureState
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	fingerprint := fingerprintJSON(in)
	if len(assets) > 0 {
		requested.SignatureState = in.SignatureState
		requested.SignatureMethod = in.SignatureMethod
		requested.SignerFingerprint = in.SignerFingerprint
		fingerprint = fingerprintJSON(struct {
			Package h.ProvisionFirmwarePackage
			Assets  []uuid.UUID
		}{requested, assets})
	}
	pinnedKey := "tenant/" + p.TenantID.String() + "/project/" + p.ProjectID.String() + "/provision/firmware/" + id.String() + "/firmware.bin"
	err = s.IAM.Transaction(r, "provision.firmware.upload", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.hardware.plan", true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provision:firmware:"+id.String()); err != nil {
			return err
		}
		existing, err := readFirmwarePackage(ctx, tx, p, id)
		if err == nil {
			if existing.Hash != fingerprint {
				return iam.Conflict
			}
			in = existing.Info
			return nil
		}
		if !errors.Is(err, iam.Missing) {
			return err
		}
		store, err := s.Hardware.Store(ctx)
		if err != nil {
			return iam.Unavailable
		}
		if err = store.Put(ctx, pinnedKey, file, header.Size, "application/octet-stream", base64.StdEncoding.EncodeToString(digest)); err != nil {
			return businessFailure(503, "PROVISION_FIRMWARE_STORAGE_UNAVAILABLE", "Firmware object storage did not retain a checksum-verified upload")
		}
		iam.Audit(r, nil, map[string]any{"package_id": id, "sha256": in.Sha256, "byte_size": in.ByteSize})
		err = tx.QueryRow(ctx, `INSERT INTO provision.firmware_package(package_id,tenant_id,project_id,deployment_id,object_key,request_hash,metadata,created_by)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING created_at,state`, id, p.TenantID, p.ProjectID, p.DeploymentID, pinnedKey, fingerprint, in, p.UserID).
			Scan(&in.CreatedAt, &in.State)
		in.PackageId = id
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, in)
	return nil
}

func firmwareUploadAssets(values []string) ([]uuid.UUID, error) {
	if len(values) > 200 {
		return nil, iam.Invalid
	}
	assets := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			return nil, iam.Invalid
		}
		assets = append(assets, id)
	}
	slices.SortFunc(assets, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	if len(slices.Compact(assets)) != len(values) {
		return nil, iam.Invalid
	}
	return assets, nil
}

func (s *Service) inferFirmwareCompatibility(ctx context.Context, p *iam.Principal, assets []uuid.UUID, in *h.ProvisionFirmwarePackage) error {
	var vendor, model, revision string
	var selectors, versions []string
	for i, asset := range assets {
		actor, err := s.hardwarePrincipalForAsset(ctx, p, asset, "provision.hardware.plan", true)
		if err != nil {
			return err
		}
		binding, err := s.readHardwareBinding(ctx, s.IAM.Pool, actor, asset)
		if err != nil && !errors.Is(err, iam.Missing) {
			return err
		}
		if binding.Credential == nil || binding.Snapshot == nil || binding.Access != "reachable" || !binding.Snapshot.SupportsFirmware {
			return businessFailure(422, "PROVISION_FIRMWARE_TARGET_UNVERIFIED", "Verify BMC access and firmware update support for device "+asset.String())
		}
		snapshot := binding.Snapshot
		system := snapshot.System
		if i == 0 {
			vendor, model, revision = system.Manufacturer, system.Model, system.HardwareRevision
			if vendor == "" || model == "" || revision == "" {
				return businessFailure(422, "PROVISION_FIRMWARE_TARGET_IDENTITY_MISSING", "The selected device has no verified vendor, model or hardware revision")
			}
		}
		if system.Manufacturer != vendor || system.Model != model || system.HardwareRevision != revision {
			return businessFailure(422, "PROVISION_FIRMWARE_TARGETS_INCOMPATIBLE", "Select devices with the same vendor, model and hardware revision for one package")
		}
		component, ok := findFirmwareUploadComponent(snapshot.Firmware, in.Component)
		if !ok {
			return businessFailure(422, "PROVISION_FIRMWARE_COMPONENT_REQUIRED", "Choose one common inventoried component with a reported version and update support")
		}
		if in.Component == "" {
			if i == 0 {
				selectors = []string{component.SoftwareID, component.Name, component.URI}
			}
			selectors = slices.DeleteFunc(selectors, func(selector string) bool {
				if selector == "" {
					return true
				}
				match, ok := findFirmwareUploadComponent(snapshot.Firmware, selector)
				return !ok || match.URI != component.URI
			})
			if len(selectors) == 0 {
				return businessFailure(422, "PROVISION_FIRMWARE_COMPONENT_REQUIRED", "The selected devices have no common inventoried firmware component")
			}
		}
		if component.Version != in.Version {
			versions = append(versions, component.Version)
		}
	}
	if len(versions) == 0 {
		return businessFailure(422, "PROVISION_FIRMWARE_ALREADY_INSTALLED", "Every selected device already reports the target version")
	}
	slices.Sort(versions)
	versions = slices.Compact(versions)
	if len(versions) > 32 {
		return businessFailure(422, "PROVISION_FIRMWARE_SOURCE_VERSIONS", "Select devices with no more than 32 distinct installed versions per package")
	}
	if (in.Vendor != "" && in.Vendor != vendor) || (in.Model != "" && in.Model != model) ||
		(in.HardwareRevision != "" && in.HardwareRevision != revision) ||
		(len(in.SupportedFrom) > 0 && !slices.Equal(in.SupportedFrom, versions)) {
		return businessFailure(422, "PROVISION_FIRMWARE_TARGETS_INCOMPATIBLE", "The supplied package compatibility differs from the selected devices")
	}
	in.Vendor, in.Model, in.HardwareRevision = vendor, model, revision
	in.SupportedFrom = versions
	if in.Component == "" {
		in.Component = selectors[0]
	}
	return nil
}

func findFirmwareUploadComponent(items []redfish.Firmware, selector string) (redfish.Firmware, bool) {
	var component redfish.Firmware
	found := false
	for _, item := range items {
		if selector == "" && (!item.Updateable || item.Version == "" || item.URI == "") ||
			selector != "" && selector != item.Name && selector != item.SoftwareID && selector != item.URI {
			continue
		}
		if found {
			return redfish.Firmware{}, false
		}
		component, found = item, true
	}
	return component, found && component.Updateable && component.Version != "" && component.URI != ""
}

func (s *Service) listFirmwarePackages(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.oob.read")
	if err != nil {
		return err
	}
	after, limit, scope, err := scopedPage(r, p, "firmware-package")
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT package_id,metadata,state,created_at FROM provision.firmware_package
	 WHERE `+hardwareScope+` AND package_id>$4 ORDER BY package_id LIMIT $5`, p.TenantID, p.ProjectID, p.DeploymentID, after, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := h.ProvisionFirmwarePackagePage{Items: []h.ProvisionFirmwarePackage{}}
	for rows.Next() {
		if len(out.Items) == limit {
			out.NextCursor = pageToken(scope, out.Items[limit-1].PackageId)
			break
		}
		var item h.ProvisionFirmwarePackage
		var id uuid.UUID
		var created time.Time
		var state h.ProvisionFirmwarePackageState
		if err := rows.Scan(&id, &item, &state, &created); err != nil {
			return err
		}
		item.PackageId, item.CreatedAt, item.State = id, created, state
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) changeFirmwarePackage(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.hardware.approve")
	if err != nil {
		return err
	}
	id, err := hardwarePathID(r, "package_id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	state := "approved"
	current := "awaiting_approval"
	if strings.HasSuffix(r.URL.Path, "/retire") {
		state, current = "retired", "approved"
	}
	var out firmwarePackage
	err = s.IAM.Transaction(r, "provision.firmware."+state, id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.hardware.approve", true); err != nil {
			return err
		}
		var uploader uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT created_by FROM provision.firmware_package WHERE `+hardwareScope+` AND package_id=$4 FOR UPDATE`,
			p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&uploader); err != nil {
			return visibleRowError(err)
		}
		var err error
		out, err = readFirmwarePackage(ctx, tx, p, id)
		if err != nil || string(out.Info.State) == state {
			return err
		}
		if string(out.Info.State) != current {
			return iam.Conflict
		}
		if state == "approved" && uploader == p.UserID && (out.Info.SignatureState == nil || *out.Info.SignatureState != "verified") {
			return businessFailure(403, "PROVISION_FIRMWARE_UNSIGNED_REVIEW_REQUIRED", "A different authorized reviewer must approve the source of the unsigned package")
		}
		if state == "retired" {
			var active bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provision.hardware_operation WHERE package_id=$1
			 AND state IN('running','queued','waiting_device','unknown','verifying','reboot_required'))`, id).Scan(&active)
			if err != nil {
				return err
			}
			if active {
				return iam.Conflict
			}
		}
		iam.Audit(r, map[string]any{"state": current}, map[string]any{"state": state, "sha256": out.Info.Sha256})
		_, err = tx.Exec(ctx, `UPDATE provision.firmware_package SET state=$2 WHERE package_id=$1`, id, state)
		out.Info.State = h.ProvisionFirmwarePackageState(state)
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out.Info)
	return nil
}

func (s *Service) stageFirmwarePackage(ctx context.Context, pkg firmwarePackage) (*os.File, error) {
	if s.Hardware == nil || s.Hardware.Store == nil {
		return nil, iam.Unavailable
	}
	store, err := s.Hardware.Store(ctx)
	if err != nil {
		return nil, iam.Unavailable
	}
	obj, err := store.Get(ctx, pkg.ObjectKey)
	if err != nil {
		return nil, iam.Unavailable
	}
	defer obj.Close()
	file, err := os.CreateTemp("", "keel-firmware-*")
	if err != nil {
		return nil, err
	}
	// Only the unlinked descriptor is needed after verification.
	if err = os.Remove(file.Name()); err != nil {
		file.Close()
		return nil, err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(obj, pkg.Info.ByteSize+1))
	if err == nil && (n != pkg.Info.ByteSize || hex.EncodeToString(hash.Sum(nil)) != pkg.Info.Sha256) {
		err = businessFailure(409, "PROVISION_FIRMWARE_DIGEST_MISMATCH", "The stored firmware object does not match the approved package")
	}
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
