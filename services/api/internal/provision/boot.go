package provision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/sync/singleflight"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

const bootRoute = "/api/v1/provision/boot/"
const bootLifetime = 24 * time.Hour

type BootArtifacts struct {
	// Source files are installed under Root by the deployment operator. Only
	// verified content is served, from the private Cache on the same volume.
	Root, Cache, PublicURL string
	staging                singleflight.Group
}

func (b *BootArtifacts) base(id uuid.UUID) (string, error) {
	if b == nil || b.Root == "" || b.Cache == "" {
		return "", businessFailure(503, "PROVISION_BOOT_UNCONFIGURED", "Configure the site's boot artifact root and cache")
	}
	u, err := url.Parse(b.PublicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(u.Host, "$<>") {
		return "", businessFailure(503, "PROVISION_BOOT_UNCONFIGURED", "Configure the site's HTTP boot origin")
	}
	return strings.TrimRight(u.String(), "/") + bootRoute + id.String(), nil
}

func (s *Service) bootPreparationConfiguration() error {
	if s.Worker == nil {
		return businessFailure(http.StatusServiceUnavailable, "PROVISION_BOOT_UNCONFIGURED", "The boot preparation worker is unavailable")
	}
	_, err := s.Boot.base(uuid.Nil)
	return err
}

func (s *Service) bootService() *h.ProvisionBootService {
	if err := s.bootPreparationConfiguration(); err != nil {
		var failure *iam.Failure
		if errors.As(err, &failure) {
			return &h.ProvisionBootService{Message: &failure.Message}
		}
		return &h.ProvisionBootService{Message: nonempty(err.Error())}
	}
	return &h.ProvisionBootService{Configured: true}
}

func (b *BootArtifacts) stage(source, want string) error {
	if !digest.MatchString(want) || !filepath.IsLocal(source) {
		return businessFailure(422, "BOOT_ARTIFACT_REFERENCE_INVALID", "The profile must reference a local artifact and its SHA-256 digest")
	}
	_, err, _ := b.staging.Do(want, func() (any, error) {
		if stat, err := os.Stat(filepath.Join(b.Cache, want)); err == nil && stat.Mode().IsRegular() {
			return nil, nil
		}
		root, err := os.OpenRoot(b.Root)
		if err != nil {
			return nil, businessFailure(503, "BOOT_SOURCE_UNAVAILABLE", "The boot artifact source is unavailable")
		}
		defer root.Close()
		file, err := root.Open(source)
		if err != nil {
			return nil, businessFailure(422, "BOOT_SOURCE_MISSING", "The pinned boot artifact is missing")
		}
		defer file.Close()
		stat, err := file.Stat()
		if err != nil || !stat.Mode().IsRegular() {
			return nil, businessFailure(422, "BOOT_SOURCE_INVALID", "The boot artifact must be a regular file")
		}
		if err = os.MkdirAll(b.Cache, 0700); err != nil {
			return nil, err
		}
		partial, err := os.CreateTemp(b.Cache, "stage-")
		if err != nil {
			return nil, err
		}
		defer os.Remove(partial.Name())
		hash := sha256.New()
		if _, err = io.Copy(io.MultiWriter(partial, hash), file); err != nil {
			partial.Close()
			return nil, err
		}
		if err = partial.Close(); err != nil {
			return nil, err
		}
		if hex.EncodeToString(hash.Sum(nil)) != want {
			return nil, businessFailure(422, "BOOT_ARTIFACT_DIGEST_MISMATCH", "Boot artifact bytes do not match the frozen SHA-256 digest")
		}
		if err = os.Chmod(partial.Name(), 0400); err != nil {
			return nil, err
		}
		return nil, os.Rename(partial.Name(), filepath.Join(b.Cache, want))
	})
	return err
}

// NormalizeBootMAC accepts the unicast Ethernet address of the selected boot port.
func NormalizeBootMAC(raw string) (string, error) {
	mac, err := net.ParseMAC(strings.TrimSpace(raw))
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return "", iam.Invalid
	}
	return mac.String(), nil
}

func eligibleArm(t targetRecord, key, hash string, now time.Time) (replay bool, err error) {
	if t.ArmKey != nil && *t.ArmKey == key {
		if t.ArmHash == nil || *t.ArmHash != hash {
			return false, iam.Conflict
		}
		if t.Target.State == "armed" && t.Expires != nil && t.Expires.After(now) {
			return true, nil
		}
		return false, businessFailure(409, "BOOT_ATTEMPT_CLOSED", "The previous boot attempt cannot be reissued")
	}
	switch t.Target.State {
	case "prepared", "failed":
		return false, nil
	case "armed":
		if t.Expires != nil && !t.Expires.After(now) {
			return false, nil
		}
	}
	return false, businessFailure(409, "INSTALL_TARGET_NOT_ARMABLE", "A target with a live boot attempt or a running installation cannot be armed again")
}

func (s *Service) armTarget(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "target_id")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.ProvisionArmTarget
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	mac, err := NormalizeBootMAC(in.BootMac)
	if err != nil {
		return err
	}
	row, err := s.armInstallTarget(r, p, id, key, mac, nil)
	if err != nil {
		return err
	}
	out, err := s.bootReservation(row)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	iam.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) armInstallTarget(r *http.Request, p *iam.Principal, id uuid.UUID, key, mac string, job *uuid.UUID) (targetRecord, error) {
	hash := fingerprintJSON(mac)
	row, err := readTarget(r, s.IAM.Pool, p, id, "")
	if err != nil {
		return targetRecord{}, err
	}
	replay, err := eligibleArm(row, key, hash, time.Now())
	if err != nil {
		return targetRecord{}, err
	}
	if !row.Config.allowsBootMAC(mac) {
		return targetRecord{}, invalidProductionBootMAC()
	}
	if _, err = s.Boot.base(uuid.Nil); err != nil {
		return targetRecord{}, err
	}
	if !replay {
		if s.ValidateLiveTargets == nil {
			return targetRecord{}, iam.Unavailable
		}
		if err = s.ValidateLiveTargets(r.Context(), *p, *p.ProjectID, p.DeploymentID, []uuid.UUID{row.Target.AssetId}, []string{}); err != nil {
			return targetRecord{}, err
		}
		profile := row.Config.Profile
		if profile.BootMethod != "pxe" && profile.BootMethod != "ipxe" {
			return targetRecord{}, businessFailure(422, "BOOT_METHOD_UNSUPPORTED", "This backend stages PXE/iPXE boot artifacts")
		}
		if profile.TargetDisk == "" {
			return targetRecord{}, businessFailure(422, "TARGET_DISK_REQUIRED", "The frozen profile must explicitly identify the installation disk")
		}
		if !row.Config.Bootstrap.managedInstaller() {
			if profile.BootScript == "" {
				return targetRecord{}, businessFailure(422, "SITE_INSTALLER_REQUIRED", "现场安装模式需要登记引导脚本；Ubuntu Live Server ISO 可在创建批次时选择自动交接")
			}
			if err = s.Boot.stage(profile.BootScript, profile.BootScriptSHA256); err != nil {
				return targetRecord{}, err
			}
		}
		if err = s.Boot.stage(profile.ImageSource, profile.ImageDigest); err != nil {
			return targetRecord{}, err
		}
		if row.Config.Bootstrap.managedInstaller() {
			iso, e := os.Open(filepath.Join(s.Boot.Cache, profile.ImageDigest))
			if e != nil {
				return targetRecord{}, e
			}
			for _, name := range []string{"vmlinuz", "initrd"} {
				if _, e = ubuntuKernelFile(iso, name); e != nil {
					break
				}
			}
			iso.Close()
			if e != nil {
				return targetRecord{}, businessFailure(422, "UBUNTU_INSTALL_MEDIA", "托管 Ubuntu 安装需要包含 casper/vmlinuz 和 initrd 的 Live Server ISO")
			}
		}
	}
	err = s.IAM.Transaction(r, "provision.target.arm", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
			return err
		}
		var err error
		row, err = readTarget(r, tx, p, id, " FOR UPDATE OF t")
		if err != nil {
			return err
		}
		if job != nil && (row.PreparationJob == nil || *row.PreparationJob != *job) {
			return iam.Conflict
		}
		if job == nil && row.PreparationJob != nil {
			var status string
			if err := tx.QueryRow(r.Context(), `SELECT status FROM kickoff.job WHERE job_id=$1`, row.PreparationJob).Scan(&status); err != nil {
				return err
			}
			if status == "queued" || status == "running" {
				return businessFailure(409, "BOOT_PREPARATION_QUEUED", "Use the batch workspace to continue this preparation")
			}
		}
		now := time.Now().UTC()
		already, err := eligibleArm(row, key, hash, now)
		if err != nil || already {
			return err
		}
		if err := hardwareLockAsset(r.Context(), tx, row.Target.AssetId); err != nil {
			return err
		}
		if err := hardwareAssetBusy(r.Context(), tx, row.Target.AssetId); err != nil {
			return err
		}
		bootID := uuid.New()
		expiry := now.Add(bootLifetime)
		iam.Audit(r, nil, map[string]any{"target_id": id, "attempt": row.Target.Attempt + 1})
		_, err = tx.Exec(r.Context(), `UPDATE provision.install_target SET state='armed',attempt=attempt+1,boot_mac=$2,boot_id=$3,expires_at=$4,arm_key=$5,arm_hash=$6,updated_at=$7,message=NULL,installed_serial=NULL,config=config-'first_boot_reported_at'-'first_boot_nic_count'-'discovery_task_id'-'implementation_management_address',boot_prepare_job_id=NULL,boot_prepare_message=NULL WHERE target_id=$1`, id, mac, bootID, expiry, key, hash, now)
		if err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.ConstraintName == "provision_one_live_boot_mac" {
				return businessFailure(409, "BOOT_MAC_IN_USE", "A live installation already reserves this boot MAC")
			}
			return err
		}
		row.BootID = &bootID
		row.Expires = &expiry
		row.Target.State = "armed"
		row.Target.Attempt++
		row.Target.BootMac = &mac
		row.Target.UpdatedAt = now
		row.Target.Message = nil
		row.Target.FirstBootReportedAt = nil
		return nil
	})
	if err != nil {
		return targetRecord{}, err
	}
	return row, nil
}

func (s *Service) bootReservation(row targetRecord) (h.ProvisionBootReservation, error) {
	base, err := s.Boot.base(*row.BootID)
	if err != nil {
		return h.ProvisionBootReservation{}, err
	}
	out := h.ProvisionBootReservation{Target: row.Target, BootUrl: base + "/boot.ipxe", ExpiresAt: *row.Expires}
	if subnet := row.Config.Profile.KeaSubnetID; subnet > 0 {
		reservation := map[string]any{"subnet-id": subnet, "hw-address": value(row.Target.BootMac), "option-data": []map[string]string{{
			"name": "boot-file-name", "data": out.BootUrl,
		}}}
		raw, _ := json.Marshal(reservation)
		if err = json.Unmarshal(raw, &out.KeaReservation); err != nil {
			return h.ProvisionBootReservation{}, err
		}
	}
	return out, nil
}

func (s *Service) bootToken(r *http.Request, db queryRow, receipt bool) (targetRecord, error) {
	id, err := uuid.Parse(r.PathValue("token"))
	if err != nil || id == uuid.Nil {
		return targetRecord{}, iam.Missing
	}
	condition := ` AND t.expires_at>now()`
	if receipt {
		// The token cannot initiate another installation after expiry. An already-started
		// attempt keeps its receipt identity so a late first boot can still complete it.
		condition = ` AND (t.expires_at>now() OR t.state IN ('installing','installed','failed')) FOR UPDATE OF t`
	}
	row, err := scanTarget(db.QueryRow(r.Context(), `SELECT `+targetColumns+targetPrivate+targetJoins+` WHERE t.boot_id=$1`+condition, id))
	return row, err
}

func (s *Service) bootArtifact(w http.ResponseWriter, r *http.Request) error {
	row, err := s.bootToken(r, s.IAM.Pool, false)
	if err != nil {
		return err
	}
	if row.Target.State != "armed" && row.Target.State != "installing" {
		return iam.Missing
	}
	base, err := s.Boot.base(*row.BootID)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	kind := r.PathValue("artifact")
	if row.Config.Bootstrap.managedInstaller() {
		switch kind {
		case "boot.ipxe", "vmlinuz", "initrd", "user-data", "meta-data", "vendor-data":
			return s.managedUbuntuArtifact(w, r, row, base, kind)
		}
	}
	switch kind {
	case "management-netplan.yaml":
		if row.Config.Bootstrap == nil {
			return iam.Missing
		}
		return writeBootstrapNetwork(w, row)
	case "boot.ipxe":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, err = fmt.Fprintf(w, "#!ipxe\nset keel_plan %s/plan.json\nset keel_image %s/image\nset keel_report %s/report\nchain --autofree %s/entry.ipxe\n", base, base, base, base)
		return err
	case "nic-inventory.py":
		w.Header().Set("Content-Type", "text/x-python; charset=utf-8")
		_, err = io.WriteString(w, physicalNICProbe+"\nprint(json.dumps(physical_nic_inventory()))\n")
		return err
	case "plan.json":
		probeURL := base + "/nic-inventory.py"
		plan := h.ProvisionBootPlan{NicProbeUrl: &probeURL, AssetId: row.Target.AssetId, Attempt: row.Target.Attempt, BootMac: *row.Target.BootMac,
			SerialNumber: row.ExpectedSerial, Hostname: nonempty(row.Config.Hostname), Architecture: row.Config.Profile.Architecture,
			TargetDisk: nonempty(row.Config.Profile.TargetDisk), ImageSha256: row.Config.Profile.ImageDigest, ImageUrl: base + "/image", ReportUrl: base + "/report"}
		if b := row.Config.Bootstrap; b != nil {
			plan.SshAuthorizedKey, plan.SshUsername, plan.ManagementNetplanUrl = &b.PublicKey, &b.Access.Username, nonempty(base+"/management-netplan.yaml")
		}
		iam.JSON(w, 200, plan)
		return nil
	case "entry.ipxe", "image":
		hash := row.Config.Profile.ImageDigest
		name := "image"
		ct := "application/octet-stream"
		if r.PathValue("artifact") == "entry.ipxe" {
			hash = row.Config.Profile.BootScriptSHA256
			name = "entry.ipxe"
			ct = "text/plain; charset=utf-8"
		}
		if !digest.MatchString(hash) {
			return iam.Missing
		}
		file, err := os.Open(filepath.Join(s.Boot.Cache, hash))
		if err != nil {
			return businessFailure(503, "BOOT_CACHE_UNAVAILABLE", "The staged artifact is temporarily unavailable")
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("ETag", `"`+hash+`"`)
		http.ServeContent(w, r, name, info.ModTime(), file)
		return nil
	default:
		return iam.Missing
	}
}

func (s *Service) installerReport(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	var in h.ProvisionInstallerReport
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	if in.EventId == uuid.Nil || !in.Stage.Valid() || !validReportText(in.SerialNumber, 256) ||
		!validReportText(in.OsVersion, 256) || !validReportText(in.KernelVersion, 256) || !validReportText(in.TargetDisk, 256) || !validReportText(in.Message, 1024) {
		return iam.Invalid
	}
	mac, err := NormalizeBootMAC(in.BootMac)
	if err != nil {
		return err
	}
	in.BootMac = mac
	var address *string
	var reportedAt time.Time
	if in.Stage == "installed" {
		ip, parseErr := netip.ParseAddr(value(in.ManagementIp))
		if parseErr != nil || !ip.IsGlobalUnicast() || ip.Zone() != "" || value(in.SerialNumber) == "" || value(in.OsVersion) == "" || value(in.KernelVersion) == "" {
			return businessFailure(422, "FIRST_BOOT_EVIDENCE_REQUIRED", "First boot must report serial, management address, operating system and kernel")
		}
		normalized := ip.Unmap().String()
		in.ManagementIp = &normalized
		address = &normalized
		reportedAt = time.Now().UTC().Truncate(time.Microsecond)
	}
	if in.Stage == "installed" {
		initial, e := s.bootToken(r, s.IAM.Pool, true)
		if e != nil {
			return e
		}
		if b := initial.Config.Bootstrap; b != nil && initial.Target.State == "installing" {
			if initial.Target.BootMac == nil || *initial.Target.BootMac != mac || !strings.EqualFold(value(initial.InstalledSerial), value(in.SerialNumber)) || !b.accepts(*address) || in.SshHostKey == nil {
				return businessFailure(422, "PXE_MANAGEMENT_IDENTITY", "首启管理地址、序列号或 SSH 主机身份与安装记录不符")
			}
			if s.VerifyProvisionLogin == nil {
				return iam.Unavailable
			}
			if e = s.VerifyProvisionLogin(r.Context(), b.Project, b.Access.CredentialRef, b.Access.Username, *address, *in.SshHostKey, *in.SerialNumber); e != nil {
				message := "首启已回报，等待通过管理地址 " + *address + " 验证 SSH 登录与设备序列号"
				_, err = s.IAM.Pool.Exec(r.Context(), `UPDATE provision.install_target SET message=$2,updated_at=now(),
     config=config || jsonb_build_object('first_boot_reported_at',coalesce((config->>'first_boot_reported_at')::timestamptz,$4::timestamptz))
     WHERE target_id=$1 AND boot_id=$3 AND state='installing' AND (message IS DISTINCT FROM $2 OR NOT (config ? 'first_boot_reported_at'))`, initial.Target.TargetId, message, initial.BootID, reportedAt)
				if err != nil {
					return err
				}
				return businessFailure(503, "PXE_SSH_RECONNECT", message)
			}
		}
	}
	tx, err := s.IAM.Pool.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	row, err := s.bootToken(r, tx, true)
	if err != nil {
		return err
	}
	if row.Target.BootMac == nil || *row.Target.BootMac != mac {
		return iam.Missing
	}
	if row.ExpectedSerial != nil && (in.Stage != "failed" || in.SerialNumber != nil) && !strings.EqualFold(strings.TrimSpace(*row.ExpectedSerial), strings.TrimSpace(value(in.SerialNumber))) {
		return businessFailure(409, "INSTALL_SERIAL_MISMATCH", "Installer identity differs from the pinned CMDB device")
	}
	if in.Stage == "installing" && (value(in.SerialNumber) == "" || value(in.TargetDisk) != row.Config.Profile.TargetDisk) {
		return businessFailure(422, "INSTALL_DISK_OR_IDENTITY_MISMATCH", "Before writing, report the detected serial and exact disk selected in the confirmed manifest")
	}
	if in.Stage == "installed" && (row.InstalledSerial == nil || !strings.EqualFold(strings.TrimSpace(*row.InstalledSerial), strings.TrimSpace(value(in.SerialNumber)))) {
		return businessFailure(409, "INSTALL_SERIAL_MISMATCH", "First boot must use the same device identity reported by the installer")
	}
	ctx := r.Context()
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	var identical bool
	err = tx.QueryRow(ctx, `SELECT payload=$4::jsonb FROM provision.install_event WHERE target_id=$1 AND attempt=$2 AND event_id=$3`, row.Target.TargetId, row.Target.Attempt, in.EventId, raw).Scan(&identical)
	if err == nil {
		if !identical {
			return iam.Conflict
		}
		row.Target.FirstBootNicCount, row.Target.DiscoveryTaskId = row.Config.FirstBootNICCount, row.Config.DiscoveryTask
		iam.JSON(w, 200, row.Target)
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if (in.Stage == "installing" && row.Target.State != "armed") ||
		(in.Stage == "installed" && row.Target.State != "installing") ||
		(in.Stage == "failed" && row.Target.State != "armed" && row.Target.State != "installing") {
		return businessFailure(409, "INSTALL_REPORT_OUT_OF_ORDER", "The installer report does not follow the active attempt")
	}
	if _, err = tx.Exec(ctx, `INSERT INTO provision.install_event(target_id,attempt,event_id,payload) VALUES($1,$2,$3,$4)`, row.Target.TargetId, row.Target.Attempt, in.EventId, raw); err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `UPDATE provision.install_target SET state=$2,updated_at=now(),message=$3,
	 report_address=CASE WHEN $2='installed' THEN $4::inet ELSE report_address END,
	 installed_serial=CASE WHEN $2 IN ('installing','installed') THEN $5 ELSE installed_serial END,
	 config=CASE WHEN $2='installed' AND config ? 'bootstrap' AND $6::text IS NOT NULL THEN jsonb_set(config,'{bootstrap,host_key}',to_jsonb($6::text)) ELSE config END,
	 installed_at=CASE WHEN $2='installed' THEN now() ELSE installed_at END
	 WHERE target_id=$1 RETURNING updated_at`, row.Target.TargetId, in.Stage, in.Message, address, in.SerialNumber, in.SshHostKey).Scan(&row.Target.UpdatedAt)
	if err != nil {
		return err
	}
	if in.Stage == "installed" {
		if row.Target.FirstBootReportedAt == nil {
			row.Target.FirstBootReportedAt = &reportedAt
		}
		if in.Interfaces != nil {
			count := len(*in.Interfaces)
			row.Target.FirstBootNicCount = &count
		}
		if row.Config.Bootstrap != nil {
			job, e := s.enqueueFirstBootDiscovery(ctx, tx, row, in)
			if e != nil {
				return e
			}
			row.Target.DiscoveryTaskId = &job
		}
		if _, e := tx.Exec(ctx, `UPDATE provision.install_target SET config=config || jsonb_strip_nulls(jsonb_build_object(
            'first_boot_nic_count',$2::integer,'discovery_task_id',$3::uuid,'first_boot_reported_at',$4::timestamptz)) WHERE target_id=$1`,
			row.Target.TargetId, row.Target.FirstBootNicCount, row.Target.DiscoveryTaskId, row.Target.FirstBootReportedAt); e != nil {
			return e
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	row.Target.State = h.ProvisionInstallTargetState(in.Stage)
	row.Target.Message = in.Message
	iam.JSON(w, 200, row.Target)
	return nil
}

func validReportText(p *string, limit int) bool {
	return p == nil || len(*p) <= limit
}

func value(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}
