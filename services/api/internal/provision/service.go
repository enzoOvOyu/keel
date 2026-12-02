package provision

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/aigateway"
	h "keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/project"
)

type Service struct {
	ProvisionLoginPublicKey func(context.Context, iam.Principal, string) (string, error)
	VerifyProvisionLogin    func(context.Context, uuid.UUID, string, string, string, string, string) error
	HostAddressPrefixes     func(context.Context, iam.Principal, []string) (map[string][]cmdb.HostPrefixRef, error)
	HostAddressPlan         func(context.Context, iam.Principal, uuid.UUID, uuid.UUID, []cmdb.HostAddressIntent, bool) ([]h.ProvisionImplementationAddressAllocation, []uuid.UUID, error)
	PublishAddressPlan      func(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) (uuid.UUID, error)
	Gateway                 aigateway.Gateway
	PlanningHandoff         func(context.Context, iam.Principal) (*k.KickoffProvisionHandoff, error)
	IAM                     *iam.Service
	Projects                *project.Service
	Catalog                 *Catalog
	Boot                    *BootArtifacts
	Worker                  *jobs.Worker
	Hardware                *HardwareService
	Flows                   executionFlows
	CommitBaselineFacts     func(context.Context, iam.Principal, BaselineFacts) (cm.CmdbObservationBulkResponse, error)
	ResolvedObservationIDs  func(context.Context, iam.Principal, []uuid.UUID) ([]uuid.UUID, error)
	InstallInput            func(context.Context, iam.Principal, ports.ReleaseBinding) (k.ProvisionInput, []InstallConfig, error)
	FilterTargets           func(context.Context, iam.Principal, uuid.UUID, []uuid.UUID, string, string) (map[uuid.UUID]bool, error)
	Targets                 func(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) ([]cm.CmdbAsset, error)
	Receipts                provisionReceipts
	ValidateLiveTargets     func(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, []uuid.UUID, []string) error
	CheckDeliveryEvidence   func(context.Context, iam.Principal, []DeliveryEvidence) error
	CaptureRevision         func(context.Context, iam.Principal, string, cm.CmdbRevisionCreate) (cm.CmdbRevisionManifest, error)
	VerifyDeliverySnapshot  func(context.Context, iam.Principal, uuid.UUID, []DeliveryEvidence) error
}

type provisionReceipts interface {
	ports.ConsumerReceipts
	RecordProvisionReceiptTx(context.Context, pgx.Tx, iam.Principal, string, k.ConsumerReceipt) error
}

func (s *Service) Register(mux *http.ServeMux) {
	s.registerHardware(mux)
	s.IAM.Route(mux, "POST /api/v1/provision/batches/{batch_id}/workbench/addresses", "", s.previewWorkbenchAddresses)
	s.IAM.Route(mux, "GET /api/v1/provision/implementation-plans/{plan_id}", "", s.readWorkbenchPlan)
	s.IAM.Route(mux, "GET /api/v1/provision/batches/{batch_id}/ubuntu-packages", "", s.ubuntuCatalog)
	s.IAM.Route(mux, "GET /api/v1/provision/batches/{batch_id}/workbench", "", s.implementationWorkspace)
	s.IAM.Route(mux, "POST /api/v1/provision/batches/{batch_id}/workbench", "", s.implementationWorkspace)
	s.IAM.Route(mux, "GET /api/v1/provision/implementation-plans/{plan_id}/preview", "", s.implementationPreview)
	s.IAM.Route(mux, "POST /api/v1/provision/implementation-plans/{plan_id}/assist", "", s.implementationAssist)
	s.IAM.Route(mux, "POST /api/v1/provision/implementation-plans/{plan_id}/run", "", s.implementationRun)
	s.IAM.Route(mux, "GET /api/v1/provision/implementation-runs/{run_id}", "", s.implementationRunDetail)
	s.IAM.Route(mux, "POST /api/v1/provision/implementation-runs/{run_id}/resume", "", s.implementationControl)
	s.IAM.Route(mux, "POST /api/v1/provision/implementation-runs/{run_id}/pause", "", s.implementationControl)
	s.IAM.Route(mux, "PUT /api/v1/provision/batches/{batch_id}/alignment-release", "", s.adoptAlignmentRelease)
	s.IAM.Route(mux, "POST /api/v1/provision/targets/{target_id}/command-assistance", "", s.commandAssistance)
	s.IAM.Route(mux, "GET /api/v1/provision/alignment/script", "", s.alignmentScript)
	s.IAM.Route(mux, "GET /api/v1/provision/targets/{target_id}/network-plan", "", s.targetNetworkPlan)
	s.IAM.Route(mux, "GET /api/v1/provision/batches", "", s.listBatches)
	s.IAM.Route(mux, "POST /api/v1/provision/batches", "", s.createBatch)
	s.IAM.Route(mux, "GET /api/v1/provision/batches/{batch_id}/progress", "", s.batchProgress)
	s.IAM.Route(mux, "GET /api/v1/provision/batches/{batch_id}", "", s.getBatch)
	s.IAM.Route(mux, "POST /api/v1/provision/batches/{batch_id}/oob", "", s.prepareBatchBMC)
	s.IAM.Route(mux, "POST /api/v1/provision/batches/{batch_id}/arm", "", s.prepareBatchBoot)
	s.IAM.Route(mux, "GET /api/v1/provision/batches/{batch_id}/boot-reservations", "", s.readBatchBootReservations)
	s.IAM.Route(mux, "GET /api/v1/provision/targets/{target_id}/events", "", s.readInstallEvents)
	s.IAM.Route(mux, "POST /api/v1/provision/targets/{target_id}/arm", "", s.armTarget)
	s.IAM.Route(mux, "GET /api/v1/provision/baselines/{baseline_id}", "", s.getBaseline)
	s.IAM.Route(mux, "POST /api/v1/provision/targets/{target_id}/cancel", "", s.cancelTarget)
	mux.HandleFunc("GET /api/v1/provision/boot/{token}/{artifact}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.bootArtifact(w, r); err != nil {
			iam.RespondError(w, err)
		}
	})
	mux.HandleFunc("POST /api/v1/provision/boot/{token}/report", func(w http.ResponseWriter, r *http.Request) {
		if err := s.installerReport(w, r); err != nil {
			iam.RespondError(w, err)
		}
	})
	s.IAM.Route(mux, "POST /api/v1/provision/targets/{target_id}/baseline", "", s.startBaseline)
	s.IAM.Route(mux, "POST /api/v1/provision/batches/{batch_id}/baseline", "", s.startBatchBaseline)
	s.IAM.Route(mux, "POST /api/v1/provision/baselines/{baseline_id}/reconcile", "", s.reconcileBaseline)
	s.IAM.Route(mux, "POST /api/v1/provision/baselines/{baseline_id}/record-facts", "", s.recordBaselineFacts)
	s.IAM.Route(mux, "GET /api/v1/provision/deliveries", "", s.listDeliveries)
	s.IAM.Route(mux, "GET /api/v1/provision/command-targets", "", s.listCommandTargets)
	s.IAM.Route(mux, "POST /api/v1/provision/command-batches", "", s.submitCommandBatch)
	s.IAM.Route(mux, "POST /api/v1/provision/deliveries", "", s.publishDelivery)
	s.IAM.Route(mux, "GET /api/v1/provision/workspace", "", s.workspace)
	s.IAM.Route(mux, "GET /api/v1/provision/preflight", "", s.preflight)
	s.IAM.Route(mux, "POST /api/v1/provision/manifests", "", s.freeze)
	s.IAM.Route(mux, "POST /api/v1/provision/manifests/{manifest_id}/confirm", "", s.confirm)
}

func (s *Service) scope(r *http.Request, permission string) (*iam.Principal, error) {
	p := iam.Current(r)
	if p.ProjectID == nil {
		return nil, &iam.Failure{Status: 400, Code: "PROJECT_REQUIRED", Message: "Select a project workspace"}
	}
	if err := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, p, *p.ProjectID, p.DeploymentID, permission, r.Method != http.MethodGet); err != nil {
		return nil, err
	}
	iam.EngineeringAudit(r, p.ProjectID, p.DeploymentID)
	return p, nil
}

const manifestColumns = "manifest_id,release_id,cmdb_revision_id,target_count,frozen_at,confirmed_at"
const manifestScope = "tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid"

func scanManifest(row pgx.Row) (out h.ProvisionManifest, err error) {
	err = row.Scan(&out.ManifestId, &out.ReleaseId, &out.CmdbRevisionId, &out.TargetCount, &out.FrozenAt, &out.ConfirmedAt)
	return
}

func installManifestReceipt(manifest h.ProvisionManifest) (string, k.ConsumerReceipt) {
	return "provision:manifest:" + manifest.ManifestId.String(), k.ConsumerReceipt{ConsumerModule: "provision", ReleaseId: manifest.ReleaseId,
		ConsumedRevision: manifest.CmdbRevisionId, ConsumedAt: manifest.FrozenAt.UTC(), ConsumptionStatus: "accepted", RejectionReasons: []string{}}
}

func (s *Service) workspace(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	var release *uuid.UUID
	if raw := r.URL.Query().Get("release_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil || id == uuid.Nil {
			return iam.Invalid
		}
		release = &id
	}
	profiles := []h.ProvisionProfileOption{}
	if s.Catalog != nil {
		for _, profile := range s.Catalog.Profiles {
			if !profile.inScope(*p.ProjectID, p.DeploymentID) {
				continue
			}
			name := profile.Name
			if name == "" {
				name = profile.Architecture + " · " + profile.BootMethod
			}
			var baseline *map[string]string
			if len(profile.Baseline) > 0 {
				baseline = &profile.Baseline
			}
			profiles = append(profiles, h.ProvisionProfileOption{RevisionId: profile.Revision, Name: name, Architecture: profile.Architecture,
				ImageName: nonempty(filepath.Base(profile.ImageSource)), ImageDigest: nonempty(profile.ImageDigest), TargetDisk: nonempty(profile.TargetDisk), BootNetwork: nonempty(profile.BootNetwork), Baseline: baseline,
				BootMethod: profile.BootMethod, ProductionNetworkBoot: profile.ProductionBoot, ModelRevisionIds: profile.ModelRevisions})
		}
	}
	out := h.ProvisionWorkspace{Profiles: profiles, BootService: s.bootService()}
	if release == nil && s.PlanningHandoff != nil {
		receipt, err := s.PlanningHandoff(r.Context(), *p)
		if err != nil {
			return err
		}
		if receipt != nil {
			v := h.KickoffProvisionHandoff(*receipt)
			out.PlanningHandoff = &v
		}
	}
	latest, err := scanManifest(s.IAM.Pool.QueryRow(r.Context(), `SELECT `+manifestColumns+` FROM provision.install_manifest WHERE `+manifestScope+` ORDER BY frozen_at DESC,manifest_id DESC LIMIT 1`, p.TenantID, p.ProjectID, p.DeploymentID))
	if err == nil {
		out.LatestManifest = &latest
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if release != nil {
		if out.LatestManifest != nil && latest.ReleaseId == *release {
			out.SelectedManifest = &latest
		} else {
			selected, err := scanManifest(s.IAM.Pool.QueryRow(r.Context(), `SELECT `+manifestColumns+` FROM provision.install_manifest WHERE `+manifestScope+` AND release_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, *release))
			if err == nil {
				out.SelectedManifest = &selected
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) input(r *http.Request, p *iam.Principal, release, revision uuid.UUID) (k.ProvisionInput, []InstallConfig, error) {
	return s.InstallInput(r.Context(), *p, ports.ReleaseBinding{Scope: k.KickoffScope{ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID}, ReleaseID: release, CMDBRevisionID: revision, Consumer: "provision"})
}

func (s *Service) preflight(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	query := r.URL.Query()
	release, releaseErr := uuid.Parse(query.Get("release_id"))
	revision, revisionErr := uuid.Parse(query.Get("cmdb_revision_id"))
	if releaseErr != nil || revisionErr != nil || release == uuid.Nil || revision == uuid.Nil {
		return iam.Invalid
	}
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 200 {
			return iam.Invalid
		}
	}
	search, kind := strings.TrimSpace(query.Get("target_search")), query.Get("target_kind")
	fingerprint := base64.RawURLEncoding.EncodeToString(iam.Digest(fmt.Sprintf("%s:%s:%s:%s:%d", p.TenantID, p.UserID, release, revision, limit) + ":" + search + ":" + kind))
	after := uuid.Nil
	if raw := query.Get("cursor"); raw != "" {
		decoded, e := base64.RawURLEncoding.DecodeString(raw)
		if e != nil {
			return iam.Invalid
		}
		scope, key, ok := strings.Cut(string(decoded), ":")
		if !ok || scope != fingerprint {
			return &iam.Failure{Status: 409, Code: "CURSOR_SCOPE_MISMATCH", Message: "Select the same release and revision to continue"}
		}
		after, err = uuid.Parse(key)
		if err != nil {
			return iam.Invalid
		}
	}
	source, configs, err := s.input(r, p, release, revision)
	if err != nil {
		return err
	}
	if search != "" || kind != "" {
		ids := make([]uuid.UUID, 0, len(configs))
		for _, c := range configs {
			ids = append(ids, c.Asset)
		}
		matches, err := s.FilterTargets(r.Context(), *p, revision, ids, search, kind)
		if err != nil {
			return err
		}
		filtered := make([]InstallConfig, 0, len(matches))
		for _, c := range configs {
			if matches[c.Asset] || kind == "" && strings.Contains(strings.ToLower(c.Hostname), strings.ToLower(search)) {
				filtered = append(filtered, c)
			}
		}
		configs = filtered
	}
	start := sort.Search(len(configs), func(i int) bool { return configs[i].Asset.String() > after.String() })
	end := min(start+limit, len(configs))
	out := h.ProvisionPreflight{ReleaseId: release, CmdbRevisionId: revision, SourceSnapshotHash: source.SnapshotHash, TargetCount: len(configs), HardwareCheck: "not_checked", Items: []h.ProvisionPreflightTarget{}}
	if end < len(configs) {
		value := base64.RawURLEncoding.EncodeToString([]byte(fingerprint + ":" + configs[end-1].Asset.String()))
		out.NextCursor = &value
	}
	ids := make([]uuid.UUID, 0, end-start)
	for _, config := range configs[start:end] {
		ids = append(ids, config.Asset)
	}
	assets, err := s.Targets(r.Context(), *p, revision, ids)
	if err != nil {
		return err
	}
	byID := make(map[uuid.UUID]cm.CmdbAsset, len(assets))
	for _, asset := range assets {
		byID[asset.AssetId] = asset
	}
	bmc, err := s.readInstallBMCStates(r.Context(), p, ids)
	if err != nil {
		return err
	}
	knownMACs, err := s.readPriorBootMACs(r.Context(), p, ids)
	if err != nil {
		return err
	}
	active, err := s.activeInstallBatches(r.Context(), p, ids)
	if err != nil {
		return err
	}
	for _, config := range configs[start:end] {
		asset, exists := byID[config.Asset]
		if !exists {
			return iam.Conflict
		}
		entry := h.ProvisionPreflightTarget{AssetId: config.Asset, DisplayName: asset.DisplayName, ModelName: asset.ModelName,
			ModelRevisionId: config.Model, SerialNumber: asset.PrimarySerial, ImageDigest: config.Profile.ImageDigest, Architecture: config.Profile.Architecture,
			BootMethod: config.Profile.BootMethod, ProductionNetworkBoot: config.Profile.ProductionBoot, ProfileName: nonempty(config.Profile.Name),
			PendingOnSite: []h.ProvisionPreflightTargetPendingOnSite{"identity", "boot", "image", "disk"},
			AssetType:     nonempty(string(asset.AssetType)), DeviceRole: asset.DeviceRole, ParentAssetId: asset.ParentAssetId,
			AssemblyTemplatePath: asset.AssemblyTemplatePath, ExpectedGpuCount: asset.ProvisionExpectedGpuCount}
		entry.Hostname = nonempty(config.Hostname)
		entry.BootNetwork = nonempty(config.Profile.BootNetwork)
		entry.TargetDisk = nonempty(config.Profile.TargetDisk)
		entry.Bmc = installBMCState(bmc, config.Asset, asset.PrimarySerial)
		if batch, exists := active[config.Asset]; exists {
			entry.ActiveInstallBatchId = &batch
		}
		entry.BootMac = nonempty(resolvedBootMAC(config, asset.PrimarySerial, knownMACs[config.Asset]))
		if len(config.Profile.Baseline) > 0 {
			entry.Baseline = &config.Profile.Baseline
		}
		out.Items = append(out.Items, entry)
	}
	iam.JSON(w, 200, out)
	return nil
}

func nonempty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (s *Service) freeze(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.plan.write")
	if err != nil {
		return err
	}
	var in h.ProvisionManifestCreate
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 200 || in.ReleaseId == uuid.Nil || in.CmdbRevisionId == uuid.Nil {
		return iam.Invalid
	}
	_, configs, err := s.input(r, p, in.ReleaseId, in.CmdbRevisionId)
	if err != nil {
		return err
	}
	var out h.ProvisionManifest
	err = s.IAM.Transaction(r, "provision.manifest.freeze", in.ReleaseId.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.plan.write", true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provision:manifest:"+p.ProjectID.String()+":"+p.UserID.String()+":"+key); err != nil {
			return err
		}
		prior, err := scanManifest(tx.QueryRow(ctx, `SELECT `+manifestColumns+` FROM provision.install_manifest WHERE manifest_id=(
			SELECT manifest_id FROM provision.manifest_request WHERE `+manifestScope+` AND actor_id=$4 AND request_key=$5)`,
			p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key))
		if err == nil {
			if prior.ReleaseId != in.ReleaseId || prior.CmdbRevisionId != in.CmdbRevisionId {
				return iam.Conflict
			}
			out = prior
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO provision.install_manifest(manifest_id,tenant_id,project_id,deployment_id,release_id,cmdb_revision_id,target_count,frozen_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(release_id) DO NOTHING`,
			uuid.New(), p.TenantID, p.ProjectID, p.DeploymentID, in.ReleaseId, in.CmdbRevisionId, len(configs), p.UserID); err != nil {
			return err
		}
		out, err = scanManifest(tx.QueryRow(ctx, `SELECT `+manifestColumns+` FROM provision.install_manifest WHERE `+manifestScope+` AND release_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, in.ReleaseId))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO provision.manifest_request(manifest_id,tenant_id,project_id,deployment_id,actor_id,request_key) VALUES($1,$2,$3,$4,$5,$6)`, out.ManifestId, p.TenantID, p.ProjectID, p.DeploymentID, p.UserID, key)
		return err
	})
	if err != nil {
		return err
	}
	receiptKey, receipt := installManifestReceipt(out)
	if err = s.Receipts.Record(r.Context(), *p, receiptKey, receipt); err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}

func (s *Service) confirm(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.approve")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "manifest_id")
	if err != nil {
		return err
	}
	var out h.ProvisionManifest
	err = s.IAM.Transaction(r, "provision.manifest.confirm", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
			return err
		}
		var e error
		out, e = scanManifest(tx.QueryRow(r.Context(), `UPDATE provision.install_manifest SET confirmed_at=coalesce(confirmed_at,$5),confirmed_by=coalesce(confirmed_by,$6) WHERE `+manifestScope+` AND manifest_id=$4 RETURNING `+manifestColumns,
			p.TenantID, p.ProjectID, p.DeploymentID, id, time.Now().UTC(), p.UserID))
		if errors.Is(e, pgx.ErrNoRows) {
			return iam.Missing
		}
		return e
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
