package provision

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

const batchJoins = ` FROM provision.install_batch b JOIN provision.install_manifest m USING(manifest_id)`
const batchColumns = `b.batch_id,b.manifest_id,m.release_id,m.cmdb_revision_id,b.created_at,b.target_count`
const scopedManifest = `m.tenant_id=$1 AND m.project_id=$2 AND m.deployment_id IS NOT DISTINCT FROM $3::uuid`
const targetJoins = ` FROM provision.install_target t JOIN provision.install_batch b USING(batch_id)
 JOIN provision.install_manifest m USING(manifest_id)`
const targetColumns = `t.target_id,t.asset_id,t.display_name,t.state,t.attempt,t.updated_at,t.message,t.boot_mac`

func businessFailure(status int, code, message string) error {
	return &iam.Failure{Status: status, Code: code, Message: message}
}

func requestKey(r *http.Request) (string, error) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 200 {
		return "", iam.Invalid
	}
	return key, nil
}

func fingerprintJSON(v any) string {
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func sortedIDs(ids []uuid.UUID) bool {
	if len(ids) == 0 || len(ids) > 200 {
		return false
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for i, id := range ids {
		if id == uuid.Nil || (i > 0 && ids[i-1] == id) {
			return false
		}
	}
	return true
}

func scanBatch(row pgx.Row) (out h.ProvisionBatch, err error) {
	err = row.Scan(&out.BatchId, &out.ManifestId, &out.ReleaseId, &out.CmdbRevisionId, &out.CreatedAt, &out.TargetCount)
	return out, visibleRowError(err)
}

func visibleRowError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return iam.Missing
	}
	return err
}

func (s *Service) activeInstallBatches(ctx context.Context, p *iam.Principal, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT t.asset_id,t.batch_id`+targetJoins+
		` WHERE `+scopedManifest+` AND t.asset_id=ANY($4) AND t.state IN ('prepared','armed','installing')`,
		p.TenantID, p.ProjectID, p.DeploymentID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	batches := make(map[uuid.UUID]uuid.UUID)
	for rows.Next() {
		var asset, batch uuid.UUID
		if err = rows.Scan(&asset, &batch); err != nil {
			return nil, err
		}
		batches[asset] = batch
	}
	return batches, rows.Err()
}

func (s *Service) createBatch(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.ProvisionBatchCreate
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if !sortedIDs(in.AssetIds) {
		return iam.Invalid
	}
	bootMACs := map[uuid.UUID]string{}
	if in.BootTargets != nil {
		if len(*in.BootTargets) > len(in.AssetIds) {
			return iam.Invalid
		}
		for _, target := range *in.BootTargets {
			if !slices.Contains(in.AssetIds, target.AssetId) || bootMACs[target.AssetId] != "" {
				return iam.Invalid
			}
			mac, err := NormalizeBootMAC(target.BootMac)
			if err != nil {
				return businessFailure(422, "BOOT_MAC_INVALID", "Enter a valid boot MAC for each included target")
			}
			bootMACs[target.AssetId] = mac
		}
	}
	var manifest h.ProvisionManifest
	var release, revision, auditTarget uuid.UUID
	if in.ManifestId != nil {
		if *in.ManifestId == uuid.Nil || in.ReleaseId != nil || in.CmdbRevisionId != nil {
			return iam.Invalid
		}
		manifest, err = scanManifest(s.IAM.Pool.QueryRow(r.Context(), `SELECT `+manifestColumns+` FROM provision.install_manifest WHERE `+manifestScope+` AND manifest_id=$4`,
			p.TenantID, p.ProjectID, p.DeploymentID, *in.ManifestId))
		if err != nil {
			return visibleRowError(err)
		}
		if manifest.ConfirmedAt == nil {
			return businessFailure(409, "MANIFEST_NOT_CONFIRMED", "Confirm the installation manifest before creating a batch")
		}
		release, revision, auditTarget = manifest.ReleaseId, manifest.CmdbRevisionId, manifest.ManifestId
	} else {
		if in.ReleaseId == nil || in.CmdbRevisionId == nil || *in.ReleaseId == uuid.Nil || *in.CmdbRevisionId == uuid.Nil {
			return iam.Invalid
		}
		release, revision, auditTarget = *in.ReleaseId, *in.CmdbRevisionId, *in.ReleaseId
	}
	_, configs, err := s.input(r, p, release, revision)
	if err != nil {
		return err
	}
	byID := make(map[uuid.UUID]InstallConfig, len(configs))
	for _, config := range configs {
		byID[config.Asset] = config
	}
	for _, asset := range in.AssetIds {
		if _, exists := byID[asset]; !exists {
			return businessFailure(422, "TARGET_OUTSIDE_INSTALL_MANIFEST", "An installation target is not in the confirmed manifest")
		}
	}
	assets, err := s.Targets(r.Context(), *p, revision, in.AssetIds)
	if err != nil {
		return err
	}
	if len(assets) != len(in.AssetIds) {
		return iam.Conflict
	}
	seenMACs := map[string]bool{}
	for _, asset := range assets {
		config := byID[asset.AssetId]
		mac := bootMACs[asset.AssetId]
		if mac == "" {
			mac = config.BootMAC
		}
		if mac == "" {
			continue
		}
		if !config.allowsBootMAC(mac) {
			return invalidProductionBootMAC()
		}
		if seenMACs[mac] {
			return businessFailure(422, "DUPLICATE_BOOT_MAC", "Each device in this batch needs its own boot MAC")
		}
		bootMACs[asset.AssetId] = mac
		seenMACs[mac] = true
	}
	hash := fingerprintJSON(in)
	prepare := (in.PrepareBoot == nil || *in.PrepareBoot) && len(bootMACs) > 0 && s.bootPreparationConfiguration() == nil
	var out h.ProvisionBatch
	err = s.IAM.Transaction(r, "provision.batch.create", auditTarget.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
			return err
		}
		if in.ManifestId == nil {
			var err error
			manifest, err = s.confirmBatchManifest(ctx, tx, p, release, revision, len(configs))
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provision:batch:"+manifest.ManifestId.String()+":"+p.UserID.String()+":"+key); err != nil {
			return err
		}
		var savedID uuid.UUID
		var savedHash string
		err := tx.QueryRow(ctx, `SELECT batch_id,request_hash FROM provision.install_batch WHERE manifest_id=$1 AND created_by=$2 AND request_key=$3`, manifest.ManifestId, p.UserID, key).Scan(&savedID, &savedHash)
		if err == nil {
			if savedHash != hash {
				return iam.Conflict
			}
			out, err = scanBatch(tx.QueryRow(ctx, `SELECT `+batchColumns+batchJoins+` WHERE b.batch_id=$1`, savedID))
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := s.prepareUbuntuBatch(r, p, in, byID, bootMACs, release, revision, uuid.NewSHA1(manifest.ManifestId, []byte(key+"/"+hash))); err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO provision.install_batch(batch_id,manifest_id,request_key,request_hash,created_by,target_count) VALUES($1,$2,$3,$4,$5,$6)`,
			id, manifest.ManifestId, key, hash, p.UserID, len(in.AssetIds)); err != nil {
			return err
		}
		rows := make([][]any, 0, len(assets))
		boot := make(map[uuid.UUID]string, len(bootMACs))
		for _, asset := range assets {
			install := byID[asset.AssetId]
			config, err := json.Marshal(install)
			if err != nil {
				return err
			}
			target := uuid.New()
			mac := bootMACs[asset.AssetId]
			rows = append(rows, []any{target, id, asset.AssetId, asset.DisplayName, asset.PrimarySerial, config, nonempty(mac)})
			if prepare && mac != "" && supportsPXE(install.Profile) {
				boot[target] = mac
			}
		}
		if _, err = tx.CopyFrom(ctx, pgx.Identifier{"provision", "install_target"}, []string{"target_id", "batch_id", "asset_id", "display_name", "expected_serial", "config", "boot_mac"}, pgx.CopyFromRows(rows)); err != nil {
			var constraint *pgconn.PgError
			if errors.As(err, &constraint) && constraint.ConstraintName == "provision_one_live_install" {
				return businessFailure(409, "ACTIVE_INSTALL_TARGET", "A selected device already has an active installation target")
			}
			return err
		}
		if len(boot) > 0 {
			if _, err = s.writeBatchBoot(ctx, tx, p, id, key, boot, true); err != nil {
				return err
			}
		}
		if in.ManifestId == nil {
			receiptKey, receipt := installManifestReceipt(manifest)
			if err = s.Receipts.RecordProvisionReceiptTx(ctx, tx, *p, receiptKey, receipt); err != nil {
				return err
			}
		}
		iam.Audit(r, nil, map[string]any{"manifest_id": manifest.ManifestId, "batch_id": id})
		out, err = scanBatch(tx.QueryRow(ctx, `SELECT `+batchColumns+batchJoins+` WHERE b.batch_id=$1`, id))
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}

func supportsPXE(profile Profile) bool {
	return (profile.BootMethod == "pxe" || profile.BootMethod == "ipxe") && strings.TrimSpace(profile.TargetDisk) != ""
}

func (s *Service) confirmBatchManifest(ctx context.Context, tx pgx.Tx, p *iam.Principal, release, revision uuid.UUID, targetCount int) (h.ProvisionManifest, error) {
	scope := []any{p.TenantID, p.ProjectID, p.DeploymentID, release}
	lookup := `SELECT ` + manifestColumns + ` FROM provision.install_manifest WHERE ` + manifestScope + ` AND release_id=$4 FOR UPDATE`
	manifest, err := scanManifest(tx.QueryRow(ctx, lookup, scope...))
	if errors.Is(err, pgx.ErrNoRows) {
		if err = s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.plan.write", true); err != nil {
			return manifest, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO provision.install_manifest(manifest_id,tenant_id,project_id,deployment_id,release_id,cmdb_revision_id,target_count,frozen_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(release_id) DO NOTHING`, uuid.New(), p.TenantID, p.ProjectID, p.DeploymentID, release, revision, targetCount, p.UserID); err != nil {
			return manifest, err
		}
		manifest, err = scanManifest(tx.QueryRow(ctx, lookup, scope...))
	}
	if err != nil {
		return manifest, visibleRowError(err)
	}
	if manifest.CmdbRevisionId != revision {
		return manifest, iam.Conflict
	}
	if manifest.ConfirmedAt == nil {
		if err = s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
			return manifest, err
		}
		manifest, err = scanManifest(tx.QueryRow(ctx, `UPDATE provision.install_manifest SET confirmed_at=now(),confirmed_by=$2 WHERE manifest_id=$1 RETURNING `+manifestColumns,
			manifest.ManifestId, p.UserID))
	}
	return manifest, err
}

func scopedPage(r *http.Request, p *iam.Principal, resource string) (uuid.UUID, int, string, error) {
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		size, err := strconv.Atoi(raw)
		if err != nil || size < 1 || size > 200 {
			return uuid.Nil, 0, "", iam.Invalid
		}
		limit = size
	}
	key := base64.RawURLEncoding.EncodeToString(iam.Digest(fmt.Sprintf("%s:%s:%s:%v:%s:%d", p.TenantID, p.UserID, p.ProjectID, p.DeploymentID, resource, limit)))
	// Deployment IDs are values, not pointer addresses, in a persisted cursor.
	if p.DeploymentID != nil {
		key = base64.RawURLEncoding.EncodeToString(iam.Digest(fmt.Sprintf("%s:%s:%s:%s:%s:%d", p.TenantID, p.UserID, p.ProjectID, p.DeploymentID.String(), resource, limit)))
	}
	if raw := q.Get("cursor"); raw != "" {
		b, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return uuid.Nil, 0, "", iam.Invalid
		}
		scope, next, ok := strings.Cut(string(b), ":")
		if !ok || scope != key {
			return uuid.Nil, 0, "", businessFailure(409, "CURSOR_SCOPE_MISMATCH", "The cursor belongs to a different project or query")
		}
		id, err := uuid.Parse(next)
		if err != nil {
			return uuid.Nil, 0, "", iam.Invalid
		}
		return id, limit, key, nil
	}
	return uuid.Nil, limit, key, nil
}

func pageToken(scope string, id uuid.UUID) *string {
	token := base64.RawURLEncoding.EncodeToString([]byte(scope + ":" + id.String()))
	return &token
}

func (s *Service) listBatches(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	cursor, limit, scope, err := scopedPage(r, p, "batches")
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `WITH page AS MATERIALIZED (SELECT `+batchColumns+batchJoins+` WHERE `+scopedManifest+
		` AND ($4::uuid='00000000-0000-0000-0000-000000000000' OR b.batch_id<$4) ORDER BY b.batch_id DESC LIMIT $5)
        SELECT page.*,counts.installed,counts.failed FROM page CROSS JOIN LATERAL
        (SELECT count(*) FILTER(WHERE t.state='installed') installed,count(*) FILTER(WHERE t.state='failed' OR t.boot_prepare_message IS NOT NULL OR j.status IN ('failed','cancelled')) failed
        FROM provision.install_target t LEFT JOIN kickoff.job j ON j.job_id=t.boot_prepare_job_id WHERE t.batch_id=page.batch_id) counts ORDER BY page.batch_id DESC`, p.TenantID, p.ProjectID, p.DeploymentID, cursor, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := h.ProvisionBatchPage{Items: []h.ProvisionBatch{}}
	for rows.Next() {
		if len(out.Items) == limit {
			out.NextCursor = pageToken(scope, out.Items[len(out.Items)-1].BatchId)
			break
		}
		var item h.ProvisionBatch
		err := rows.Scan(&item.BatchId, &item.ManifestId, &item.ReleaseId, &item.CmdbRevisionId, &item.CreatedAt, &item.TargetCount, &item.InstalledCount, &item.FailedCount)
		if err != nil {
			return err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

const pxeDiscoveryJoins = `
 LEFT JOIN kickoff.job dj ON dj.job_id=(t.config->>'discovery_task_id')::uuid
 LEFT JOIN LATERAL (SELECT x.result,x.collected_at FROM provision.baseline_run x
  WHERE x.target_id=t.target_id AND x.result->>'collection_id'=t.config->>'discovery_task_id'
  ORDER BY x.created_at DESC,x.baseline_id DESC LIMIT 1) discovery ON true`

func (s *Service) batchProgress(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	var out h.ProvisionBatchProgress
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT count(*) FILTER(WHERE t.state='installed'),
 count(*) FILTER(WHERE t.state='failed' OR t.boot_prepare_message IS NOT NULL OR j.status IN ('failed','cancelled')),
 count(*) FILTER(WHERE t.state='installing' OR (t.state='armed' AND t.expires_at>now()) OR j.status IN ('queued','running')
  OR (discovery.result->>'state'='pending' AND dj.status IN ('queued','running'))),
 max(greatest(t.updated_at,j.updated_at,dj.updated_at,discovery.collected_at))`+targetJoins+` LEFT JOIN kickoff.job j ON j.job_id=t.boot_prepare_job_id`+pxeDiscoveryJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4 GROUP BY b.batch_id`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&out.Installed, &out.Failed, &out.Active, &out.UpdatedAt)
	if err != nil {
		return visibleRowError(err)
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) getBatch(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	batch, err := scanBatch(s.IAM.Pool.QueryRow(r.Context(), `SELECT `+batchColumns+batchJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id))
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT `+targetColumns+`,last.result,d.cmdb_revision_id,
		v.asset_type,coalesce(nullif(v.attributes->>'device_role',''),nullif(v.attributes#>>'{reviewed_import,device_role}',''),nullif(v.attributes#>>'{reviewed_import,engineering,device.role}','')),v.parent_asset_id,v.assembly_template_path,model.model_name,
		t.expires_at,coalesce(t.expected_serial,t.installed_serial),(t.config-'host_links') || jsonb_build_object('alignment_plan',(t.config->'alignment_plan')-'host_links'),coalesce(jsonb_array_length(nullif(coalesce(t.config#>'{alignment_plan,host_links}',t.config->'host_links'),'null'::jsonb)),0),
		t.installed_at,t.installed_serial,host(t.report_address),CASE WHEN discovery.result->>'state'='pending' AND dj.status IN ('failed','cancelled') THEN 'failed'
   ELSE discovery.result->>'state' END,(discovery.result->>'flow_batch_id')::uuid,
  coalesce(discovery.result->>'message',CASE WHEN discovery.result->>'state'='pending' AND dj.status IN ('failed','cancelled') THEN 'Automatic discovery did not finish.' END),
		CASE WHEN t.boot_prepare_message IS NOT NULL OR j.status IN ('failed','cancelled') THEN 'failed'
		 WHEN j.status IN ('queued','running') THEN j.status END,
		coalesce(t.boot_prepare_message,CASE WHEN j.status IN ('failed','cancelled') THEN 'Boot preparation did not finish. Retry preparation.' END)`+targetJoins+
		` LEFT JOIN kickoff.job j ON j.job_id=t.boot_prepare_job_id`+
		pxeDiscoveryJoins+
		` LEFT JOIN LATERAL(SELECT result FROM provision.baseline_run WHERE target_id=t.target_id AND `+currentAlignmentRun+` ORDER BY created_at DESC,baseline_id DESC LIMIT 1) last ON true
		 LEFT JOIN provision.delivery_member dm ON dm.target_id=t.target_id LEFT JOIN provision.delivery d USING(delivery_id)
		 LEFT JOIN cmdb.revision_member rm ON rm.tenant_id=m.tenant_id AND rm.revision_id=m.cmdb_revision_id AND rm.section='assets' AND rm.object_id=t.asset_id
		 LEFT JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
		 LEFT JOIN cmdb.revision_member binding ON binding.tenant_id=m.tenant_id AND binding.revision_id=m.cmdb_revision_id AND binding.section='bindings' AND binding.object_id=t.asset_id
		 LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=binding.tenant_id AND mb.period_id=binding.bindings_ref
		 LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id
		 LEFT JOIN cmdb.product_model model ON model.model_id=mr.model_id
		 WHERE t.batch_id=$1 ORDER BY t.display_name,t.target_id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := h.ProvisionBatchDetail{Batch: batch, Targets: []h.ProvisionInstallTarget{}, BootService: s.bootService()}
	ids := make([]uuid.UUID, 0, batch.TargetCount)
	serials := make([]*string, 0, batch.TargetCount)
	for rows.Next() {
		var item h.ProvisionInstallTarget
		var raw json.RawMessage
		var config InstallConfig
		var serial *string
		if err = rows.Scan(targetDest(&item, &raw, &item.DeliveredRevisionId,
			&item.AssetType, &item.DeviceRole, &item.ParentAssetId, &item.AssemblyTemplatePath, &item.ModelName,
			&item.BootExpiresAt, &serial, &config, &item.HostLinkCount,
			&item.InstalledAt, &item.InstalledSerialNumber, &item.InstalledManagementAddress, &item.DiscoveryState, &item.DiscoveryFlowId, &item.DiscoveryMessage,
			&item.BootPreparationState, &item.BootPreparationMessage)...); err != nil {
			return err
		}
		item.FirstBootReportedAt = config.FirstBootReportedAt
		item.FirstBootNicCount, item.DiscoveryTaskId = config.FirstBootNICCount, config.DiscoveryTask
		if config.Bootstrap != nil {
			item.SshAccess = &config.Bootstrap.Access
		}
		if plan := config.AlignmentPlan; plan != nil {
			item.AlignmentReleaseId = &plan.Release
			config.ParameterRevision = plan.Revision
			config.ApprovedSettings = plan.Settings
			config.Profile.Baseline = plan.Baseline
		}
		profile := config.Profile
		item.ParameterRevisionId = config.ParameterRevision
		if len(config.ApprovedSettings) > 0 {
			item.ApprovedSettings = &config.ApprovedSettings
		}

		if profile.ImageSource != "" {
			item.ImageName = nonempty(filepath.Base(profile.ImageSource))
		}
		item.ImageArchitecture = nonempty(profile.Architecture)
		item.ProfileName, item.ImageDigest = nonempty(profile.Name), nonempty(profile.ImageDigest)
		item.TargetDisk, item.BootMethod, item.BootNetwork = nonempty(profile.TargetDisk), nonempty(profile.BootMethod), nonempty(profile.BootNetwork)
		if len(profile.Baseline) > 0 {
			item.DesiredSoftware = &profile.Baseline
		}
		if raw != nil {
			item.Baseline = &h.ProvisionBaselineRecord{}
			if err = json.Unmarshal(raw, item.Baseline); err != nil {
				return err
			}
		}
		out.Targets = append(out.Targets, item)
		ids, serials = append(ids, item.AssetId), append(serials, serial)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	bmc, err := s.readInstallBMCStates(r.Context(), p, ids)
	if err != nil {
		return err
	}
	for i := range out.Targets {
		out.Targets[i].Bmc = installBMCState(bmc, ids[i], serials[i])
	}
	baselines := make([]*h.ProvisionBaselineRecord, 0, len(out.Targets))
	for i := range out.Targets {
		baselines = append(baselines, out.Targets[i].Baseline)
	}
	if err := s.refreshBaselineObservations(r.Context(), *p, baselines...); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func targetDest(out *h.ProvisionInstallTarget, tail ...any) []any {
	return append([]any{&out.TargetId, &out.AssetId, &out.DisplayName, &out.State, &out.Attempt, &out.UpdatedAt, &out.Message, &out.BootMac}, tail...)
}

func installBMCState(states map[uuid.UUID]h.ProvisionInstallBmcStatus, id uuid.UUID, serial *string) *h.ProvisionInstallBmcStatus {
	state, exists := states[id]
	if !exists {
		return nil
	}
	if serial != nil && state.ExpectedSerial != nil && !strings.EqualFold(*serial, *state.ExpectedSerial) {
		state.State = "unverified"
		state.Message = nonempty("The management binding serial differs from the installation target")
	}
	if serial != nil {
		state.ExpectedSerial = serial
	}
	return &state
}

type targetRecord struct {
	Target                         h.ProvisionInstallTarget
	Config                         InstallConfig
	ExpectedSerial                 *string
	BootID                         *uuid.UUID
	Expires                        *time.Time
	ArmKey, ArmHash                *string
	ReportAddress, InstalledSerial *string
	PreparationJob                 *uuid.UUID
}

const targetPrivate = `,t.config,t.expected_serial,t.boot_id,t.expires_at,t.arm_key,t.arm_hash,host(t.report_address),t.installed_serial,t.boot_prepare_job_id`

func scanTarget(row pgx.Row) (out targetRecord, err error) {
	var raw json.RawMessage
	err = row.Scan(targetDest(&out.Target, &raw, &out.ExpectedSerial, &out.BootID, &out.Expires, &out.ArmKey, &out.ArmHash, &out.ReportAddress, &out.InstalledSerial, &out.PreparationJob)...)
	if err == nil {
		err = json.Unmarshal(raw, &out.Config)
		out.Target.FirstBootReportedAt = out.Config.FirstBootReportedAt
	}
	return out, visibleRowError(err)
}

type queryRow interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func readTarget(r *http.Request, db queryRow, p *iam.Principal, id uuid.UUID, lock string) (targetRecord, error) {
	return scanTarget(db.QueryRow(r.Context(), `SELECT `+targetColumns+targetPrivate+targetJoins+` WHERE `+scopedManifest+` AND t.target_id=$4`+lock, p.TenantID, p.ProjectID, p.DeploymentID, id))
}

func (s *Service) cancelTarget(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "target_id")
	if err != nil {
		return err
	}
	var out h.ProvisionInstallTarget
	err = s.IAM.Transaction(r, "provision.target.cancel", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
			return err
		}
		row, err := readTarget(r, tx, p, id, " FOR UPDATE OF t")
		if err != nil {
			return err
		}
		out = row.Target
		switch out.State {
		case "cancelled":
			return nil
		case "prepared", "armed":
			return tx.QueryRow(r.Context(), `UPDATE provision.install_target SET state='cancelled',updated_at=now(),boot_id=NULL,expires_at=NULL,boot_prepare_job_id=NULL,boot_prepare_message=NULL WHERE target_id=$1 RETURNING state,updated_at`, id).Scan(&out.State, &out.UpdatedAt)
		default:
			return businessFailure(409, "INSTALL_ALREADY_STARTED", "An installation already started or ended; the original evidence is retained")
		}
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) targetNetworkPlan(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "target_id")
	if err != nil {
		return err
	}
	var links json.RawMessage
	err = s.IAM.Pool.QueryRow(r.Context(), `SELECT coalesce(nullif(coalesce(t.config#>'{alignment_plan,host_links}',t.config->'host_links'),'null'::jsonb),'[]'::jsonb)`+targetJoins+` WHERE `+scopedManifest+` AND t.target_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&links)
	if err != nil {
		return visibleRowError(err)
	}
	iam.JSON(w, 200, links)
	return nil
}
