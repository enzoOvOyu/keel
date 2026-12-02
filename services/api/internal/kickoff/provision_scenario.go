package kickoff

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/provision"
)

type provisionFacts interface {
	releaseRevisionReader
	ProvisionTargets(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) ([]cm.CmdbAsset, error)
	ProvisionRackCompatibility(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
}

const provisionRuleRevision = "provision-input-v5"

type provisionDraft struct {
	ID          uuid.UUID
	Scenario    k.KickoffScenario
	Preparation k.KickoffProvisionPreparation
}

type provisionResolution struct {
	Parameters            *k.KickoffImplementationParameters `json:"implementation_parameters,omitempty"`
	Catalog               uuid.UUID                          `json:"catalog"`
	Compatibility         *uuid.UUID                         `json:"compatibility"`
	Configs               []provision.InstallConfig          `json:"configs"`
	BootDeliveryRevisions map[uuid.UUID]uuid.UUID            `json:"boot_delivery_revisions,omitempty"`
}

func (s *Service) loadProvision(r *http.Request, project uuid.UUID, deployment *uuid.UUID, tx pgx.Tx) (v provisionDraft, err error) {
	v.ID = uuid.NewSHA1(project, []byte("provisioning:"+uuidText(deployment)))
	v.Scenario = k.KickoffScenario{Scope: k.KickoffScope{ProjectId: project, DeploymentId: deployment}, ScenarioKey: "provisioning",
		ScenarioRevisionId: uuid.NewSHA1(v.ID, []byte("initial")), Revision: 1, State: "not_started", PublicationState: "not_started", UpdatedAt: time.Now().UTC()}
	v.Preparation = k.KickoffProvisionPreparation{ScenarioKey: "provisioning", DeviceIds: []uuid.UUID{},
		GroupBindings: []k.KickoffProfileBinding{}, DeviceOverrides: []k.KickoffOverride{}, NetworkDependencyReleaseIds: []uuid.UUID{}}
	statement := `SELECT s.revision,s.scenario_revision_id,s.readiness_id,s.updated_at,v.preparation,c.cmdb_revision_id,
	 coalesce(c.result->>'state','in_progress'), (SELECT r.release_id FROM kickoff.scenario_release r
	 WHERE r.scenario_key='provisioning' AND r.readiness_id=s.readiness_id ORDER BY r.created_at DESC,r.release_id DESC LIMIT 1)
	 FROM kickoff.scenario_provision s JOIN kickoff.scenario_provision_version v USING(scenario_revision_id)
	 LEFT JOIN kickoff.scenario_provision_check c ON c.readiness_id=s.readiness_id
	 WHERE s.scenario_id=$1 AND s.tenant_id=$2 AND s.project_id=$3 AND s.deployment_id IS NOT DISTINCT FROM $4::uuid`
	var raw json.RawMessage
	var row pgx.Row
	if tx == nil {
		row = s.IAM.Pool.QueryRow(r.Context(), statement, v.ID, iam.Current(r).TenantID, project, deployment)
	} else {
		if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provisioning:"+v.ID.String()); err != nil {
			return v, err
		}
		row = tx.QueryRow(r.Context(), statement, v.ID, iam.Current(r).TenantID, project, deployment)
	}
	state := "in_progress"
	err = row.Scan(&v.Scenario.Revision, &v.Scenario.ScenarioRevisionId, &v.Scenario.ReadinessId, &v.Scenario.UpdatedAt, &raw, &v.Scenario.CmdbRevisionId, &state, &v.Scenario.CurrentReleaseId)
	if err == pgx.ErrNoRows {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	v.Scenario.State = k.KickoffScenarioState(state)
	if v.Scenario.CurrentReleaseId != nil {
		v.Scenario.PublicationState = "published"
	} else if state == "ready" {
		v.Scenario.PublicationState = "ready"
	}
	err = json.Unmarshal(raw, &v.Preparation)
	v.Scenario.PlanningHandoff = v.Preparation.PlanningHandoff
	if v.Scenario.CmdbRevisionId == nil && v.Preparation.PlanningHandoff != nil {
		v.Scenario.CmdbRevisionId = &v.Preparation.PlanningHandoff.CmdbRevisionId
	}
	return v, err
}

func (s *Service) provisionScenario(w http.ResponseWriter, r *http.Request) error {
	project, deployment, err := queryScope(r)
	if err != nil {
		return err
	}
	permission := "kickoff.scenario.read"
	if r.Method != http.MethodGet {
		permission = "kickoff.scenario.prepare"
	}
	if err = s.scope(r, s.IAM.Pool, project, deployment, permission); err != nil {
		return err
	}
	switch r.Method {
	case http.MethodPatch:
		return s.patchProvision(w, r, project, deployment)
	case http.MethodPost:
		return s.validateProvision(w, r, project, deployment)
	}
	v, err := s.loadProvision(r, project, deployment, nil)
	if err != nil {
		return err
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/preparation"):
		return s.provisionPreparation(w, r, v)
	case strings.HasSuffix(r.URL.Path, "/readiness/results"):
		id, err := uuid.Parse(r.URL.Query().Get("readiness_id"))
		if err != nil {
			return iam.Invalid
		}
		var exists bool
		err = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.scenario_provision_check c JOIN kickoff.scenario_provision_version v USING(scenario_revision_id) WHERE v.scenario_id=$1 AND c.readiness_id=$2)`, v.ID, id).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return iam.Missing
		}
		return s.page(w, r, `SELECT item,item->>'result_id' FROM kickoff.scenario_provision_check, jsonb_array_elements(findings) item WHERE readiness_id=$1 AND item->>'result_id'>$2 ORDER BY item->>'result_id' LIMIT $3`, id)
	case strings.HasSuffix(r.URL.Path, "/readiness"):
		version, err := uuid.Parse(r.URL.Query().Get("scenario_revision_id"))
		if err != nil {
			return iam.Invalid
		}
		return s.one(w, r, `SELECT c.result FROM kickoff.scenario_provision_check c JOIN kickoff.scenario_provision_version v USING(scenario_revision_id) WHERE v.scenario_id=$1 AND v.scenario_revision_id=$2 ORDER BY (c.result->>'calculated_at')::timestamptz DESC LIMIT 1`, v.ID, version)
	}
	iam.JSON(w, 200, v.Scenario)
	return nil
}

func (s *Service) provisionPreparation(w http.ResponseWriter, r *http.Request, v provisionDraft) error {
	version := v.Scenario.ScenarioRevisionId
	if raw := r.URL.Query().Get("scenario_revision_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return iam.Invalid
		}
		version = id
	}
	if version != v.Scenario.ScenarioRevisionId {
		var raw json.RawMessage
		err := s.IAM.Pool.QueryRow(r.Context(), `SELECT preparation FROM kickoff.scenario_provision_version WHERE scenario_id=$1 AND scenario_revision_id=$2`, v.ID, version).Scan(&raw)
		if err == pgx.ErrNoRows {
			return iam.Missing
		}
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &v.Preparation); err != nil {
			return err
		}
	}
	query := r.URL.Query()
	query.Set("scenario_revision_id", version.String())
	r.URL.RawQuery = query.Encode()
	after, limit, finger, err := pageCursor(r)
	if err != nil {
		return err
	}
	ids := []uuid.UUID{}
	for _, id := range v.Preparation.DeviceIds {
		if id.String() > after {
			ids = append(ids, id)
		}
	}
	more := len(ids) > limit
	var next *string
	if more {
		ids = ids[:limit]
		value := base64.RawURLEncoding.EncodeToString([]byte(finger + ":" + ids[len(ids)-1].String()))
		next = &value
	}
	v.Preparation.DeviceIds = ids
	overrides := []k.KickoffOverride{}
	for _, override := range v.Preparation.DeviceOverrides {
		if provisionIncludes(ids, override.AssetId) {
			overrides = append(overrides, override)
		}
	}
	v.Preparation.DeviceOverrides = overrides
	iam.JSON(w, 200, map[string]any{"scenario_revision_id": version, "items": []k.KickoffProvisionPreparation{v.Preparation}, "has_more": more, "next_cursor": next})
	return nil
}

func (s *Service) patchProvision(w http.ResponseWriter, r *http.Request, project uuid.UUID, deployment *uuid.UUID) error {
	var in k.KickoffScenarioPatch
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	prep, err := in.Preparation.AsKickoffProvisionPreparation()
	if err != nil || (in.RemoveAssetIds != nil && len(*in.RemoveAssetIds) > 200) || prep.ScenarioKey != "provisioning" || len(prep.DeviceIds) > 200 || len(prep.GroupBindings) > 200 || len(prep.DeviceOverrides) > 200 || len(prep.NetworkDependencyReleaseIds) > 200 {
		return iam.Invalid
	}
	_, raw, err := s.writeResponse(r, "provision_patch", []any{project, deployment, in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if err := s.scope(r, tx, project, deployment, "kickoff.scenario.prepare"); err != nil {
			return uuid.Nil, nil, err
		}
		v, err := s.loadProvision(r, project, deployment, tx)
		if err != nil {
			return v.ID, nil, err
		}
		if v.Scenario.Revision != in.ExpectedRevision {
			return v.ID, nil, iam.Conflict
		}
		merged, err := mergeProvisionPreparation(v.Preparation, prep, in.RemoveAssetIds)
		if err != nil {
			return v.ID, nil, err
		}
		v.Preparation = merged
		err = s.saveProvisionDraft(r, tx, &v)
		return v.ID, marsh(v.Scenario), err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, raw)
	return nil
}

func mergeProvisionPreparation(old, in k.KickoffProvisionPreparation, remove *[]uuid.UUID) (k.KickoffProvisionPreparation, error) {
	in.PlanningHandoff = old.PlanningHandoff
	ids := map[uuid.UUID]bool{}
	for _, list := range [][]uuid.UUID{old.DeviceIds, in.DeviceIds} {
		for _, id := range list {
			if id == uuid.Nil {
				return in, iam.Invalid
			}
			ids[id] = true
		}
	}
	if remove != nil {
		for _, id := range *remove {
			delete(ids, id)
		}
	}
	in.DeviceIds = []uuid.UUID{}
	for id := range ids {
		in.DeviceIds = append(in.DeviceIds, id)
	}
	sort.Slice(in.DeviceIds, func(i, j int) bool { return in.DeviceIds[i].String() < in.DeviceIds[j].String() })
	bindings := map[uuid.UUID]k.KickoffProfileBinding{}
	for _, list := range [][]k.KickoffProfileBinding{old.GroupBindings, in.GroupBindings} {
		for _, binding := range list {
			if binding.GroupId == uuid.Nil || binding.ProfileRevisionId == uuid.Nil {
				return in, iam.Invalid
			}
			bindings[binding.GroupId] = binding
		}
	}
	in.GroupBindings = []k.KickoffProfileBinding{}
	for _, binding := range bindings {
		in.GroupBindings = append(in.GroupBindings, binding)
	}
	sort.Slice(in.GroupBindings, func(i, j int) bool {
		return in.GroupBindings[i].GroupId.String() < in.GroupBindings[j].GroupId.String()
	})
	overrides := map[string]k.KickoffOverride{}
	for _, list := range [][]k.KickoffOverride{old.DeviceOverrides, in.DeviceOverrides} {
		for _, override := range list {
			if ids[override.AssetId] {
				if override.FieldPath == "" || strings.TrimSpace(override.Reason) == "" {
					return in, iam.Invalid
				}
				key := override.AssetId.String() + ":" + override.FieldPath
				if override.Value == nil && (override.FieldPath == "target_disk" || override.FieldPath == "boot_mac" || override.FieldPath == "profile_revision_id") {
					delete(overrides, key)
				} else {
					overrides[key] = override
				}
			}
		}
	}
	in.DeviceOverrides = []k.KickoffOverride{}
	for _, override := range overrides {
		in.DeviceOverrides = append(in.DeviceOverrides, override)
	}
	sort.Slice(in.DeviceOverrides, func(i, j int) bool {
		a, b := in.DeviceOverrides[i], in.DeviceOverrides[j]
		if a.AssetId == b.AssetId {
			return a.FieldPath < b.FieldPath
		}
		return a.AssetId.String() < b.AssetId.String()
	})
	return in, nil
}

func (s *Service) validateProvision(w http.ResponseWriter, r *http.Request, project uuid.UUID, deployment *uuid.UUID) error {
	var in k.KickoffValidateScenario
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	facts, ok := s.CMDB.(provisionFacts)
	if !ok {
		return iam.Unavailable
	}
	actor := *iam.Current(r)
	manifest, err := facts.ReadRevision(r.Context(), actor, in.CmdbRevisionId)
	if err != nil {
		return err
	}
	if manifest.ProjectId != project || !sameUUID(manifest.DeploymentId, deployment) {
		return iam.Missing
	}
	_, raw, err := s.writeResponse(r, "provision_validate", []any{project, deployment, in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if err := s.scope(r, tx, project, deployment, "kickoff.scenario.prepare"); err != nil {
			return uuid.Nil, nil, err
		}
		v, err := s.loadProvision(r, project, deployment, tx)
		if err != nil {
			return v.ID, nil, err
		}
		if v.Scenario.Revision != in.ExpectedRevision {
			return v.ID, nil, iam.Conflict
		}
		if v.Scenario.State == "not_started" {
			return v.ID, nil, failure("PROVISION_PREPARATION_REQUIRED")
		}
		if h := v.Preparation.PlanningHandoff; h != nil && h.CmdbRevisionId != in.CmdbRevisionId {
			return v.ID, nil, iam.Conflict
		}
		assets, err := facts.ProvisionTargets(r.Context(), actor, in.CmdbRevisionId, v.Preparation.DeviceIds)
		if err != nil {
			return v.ID, nil, err
		}
		var unboundTrays []uuid.UUID
		for _, asset := range assets {
			if asset.AssetType == "compute_tray" && asset.ModelRevisionId == nil && asset.ParentAssetId != nil {
				unboundTrays = append(unboundTrays, asset.AssetId)
			}
		}
		rackModels, err := facts.ProvisionRackCompatibility(r.Context(), actor, in.CmdbRevisionId, unboundTrays)
		if err != nil {
			return v.ID, nil, err
		}
		check := uuid.New()
		resolved, findings, err := s.resolveProvision(r, v, assets, rackModels, in.CmdbRevisionId, check)
		if err != nil {
			return v.ID, nil, err
		}
		out := k.KickoffReadiness{ReadinessId: check, Scope: v.Scenario.Scope, ScenarioKey: "provisioning", ScenarioRevisionId: v.Scenario.ScenarioRevisionId,
			CmdbRevisionId: in.CmdbRevisionId, RuleRevision: provisionRuleRevision, State: "ready", CalculatedAt: time.Now().UTC(),
			SourceRevisionIds:    append([]string{v.Scenario.ScenarioRevisionId.String()}, manifest.SourceRevisionIds...),
			DependencyReleaseIds: v.Preparation.NetworkDependencyReleaseIds, BlockingCount: len(findings)}
		if len(findings) > 0 {
			out.State = "blocked"
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_provision_check(readiness_id,scenario_revision_id,cmdb_revision_id,result,findings,resolved) VALUES($1,$2,$3,$4,$5,$6)`,
			check, v.Scenario.ScenarioRevisionId, in.CmdbRevisionId, marsh(out), marsh(findings), marsh(resolved))
		if err == nil {
			_, err = tx.Exec(r.Context(), `UPDATE kickoff.scenario_provision SET readiness_id=$1,updated_at=$2 WHERE scenario_id=$3`, check, out.CalculatedAt, v.ID)
		}
		return check, marsh(out), err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, raw)
	return nil
}

func (s *Service) resolveProvision(r *http.Request, v provisionDraft, assets []cm.CmdbAsset, rackModels map[uuid.UUID]uuid.UUID, revision, check uuid.UUID) (provisionResolution, []k.KickoffRuleResult, error) {
	out := provisionResolution{Configs: []provision.InstallConfig{}}
	findings := []k.KickoffRuleResult{}
	add := func(asset uuid.UUID, code, field, message string) {
		findings = append(findings, k.KickoffRuleResult{ResultId: uuid.NewSHA1(check, []byte(asset.String()+":"+code+":"+field)), RuleId: code, RuleRevision: provisionRuleRevision,
			EntityRef: asset.String(), FieldPath: field, Status: "fail", Severity: "error", Message: message,
			BlocksScenarios: []k.KickoffScenarioKey{"provisioning"}, EvidenceRefs: []uuid.UUID{}, ConflictRefs: []uuid.UUID{}})
	}
	if len(v.Preparation.DeviceIds) == 0 {
		add(v.ID, "PROVISION_TARGETS_REQUIRED", "device_ids", "Select at least one server or compute tray")
	}
	seen := map[uuid.UUID]bool{}
	for _, asset := range assets {
		seen[asset.AssetId] = true
	}
	for _, id := range v.Preparation.DeviceIds {
		if !seen[id] {
			add(id, "PROVISION_TARGET_NOT_IN_REVISION", "device_ids", "Target is absent from the fixed CMDB revision or is not an installable asset type")
		}
	}
	if s.ProvisionCatalog == nil || v.Preparation.ProjectProfileRevisionId == nil {
		add(v.ID, "PROVISION_PROFILE_REQUIRED", "project_profile_revision_id", "Choose a configured installation profile for this project")
		return out, findings, nil
	}
	catalog := s.ProvisionCatalog
	out.Catalog = catalog.Revision
	out.Compatibility = catalog.CompatibilityRevision
	project, dep := v.Scenario.Scope.ProjectId, v.Scenario.Scope.DeploymentId
	base, ok := catalog.Profile(*v.Preparation.ProjectProfileRevisionId, project, dep)
	if !ok {
		add(v.ID, "PROVISION_PROFILE_UNAVAILABLE", "project_profile_revision_id", "The selected profile revision is unavailable in this project")
		return out, findings, nil
	}
	groups := map[uuid.UUID]uuid.UUID{}
	profiles := map[uuid.UUID]provision.Profile{}
	ambiguous := map[uuid.UUID]bool{}
	for _, binding := range v.Preparation.GroupBindings {
		members, known := base.Groups[binding.GroupId]
		profile, available := catalog.Profile(binding.ProfileRevisionId, project, dep)
		if !known || !available {
			add(binding.GroupId, "PROVISION_GROUP_PROFILE_UNAVAILABLE", "group_bindings", "The group or its selected profile is not configured for this project")
			continue
		}
		profiles[binding.GroupId] = profile
		for _, id := range members {
			if _, assigned := groups[id]; assigned {
				ambiguous[id] = true
			}
			groups[id] = binding.GroupId
		}
	}
	networks := []k.NetworkInput{}
	for _, id := range v.Preparation.NetworkDependencyReleaseIds {
		network, err := s.networkRelease(r.Context(), *iam.Current(r), id)
		if err != nil && err != iam.Missing && err != iam.Denied {
			return out, findings, err
		}
		if err != nil || network.ProjectId != project || !sameUUID(network.DeploymentId, dep) {
			add(id, "PROVISION_NETWORK_RELEASE_UNAVAILABLE", "network_dependency_release_ids", "The selected network dependency is not a published release for this scope")
		} else {
			networks = append(networks, network)
		}
	}
	overrides := map[uuid.UUID][]k.KickoffOverride{}
	for _, override := range v.Preparation.DeviceOverrides {
		overrides[override.AssetId] = append(overrides[override.AssetId], override)
	}
	for _, asset := range assets {
		id := asset.AssetId
		if ambiguous[id] {
			add(id, "PROVISION_AMBIGUOUS_GROUP", "group_bindings", "The target has more than one applicable group profile")
			continue
		}
		profile := base
		var group *uuid.UUID
		if gid, ok := groups[id]; ok {
			profile = profiles[gid]
			group = &gid
		}
		for _, o := range overrides[id] {
			if o.FieldPath == "profile_revision_id" {
				value, _ := o.Value.(string)
				revision, err := uuid.Parse(value)
				selected, ok := catalog.Profile(revision, project, dep)
				if err != nil || !ok {
					add(id, "PROVISION_PROFILE_UNAVAILABLE", "project_profile_revision_id", "Choose a registered installation profile")
					continue
				}
				profile = selected
			}
		}
		model := rackModels[id]
		if asset.ModelRevisionId != nil {
			model = *asset.ModelRevisionId
		}
		if model == uuid.Nil || !provisionIncludes(profile.ModelRevisions, model) {
			add(id, "PROVISION_MODEL_PROFILE_MISMATCH", "model_revision_id", "Select a profile that covers the target's exact model revision")
			continue
		}
		if asset.SourceDetails != nil {
			if bootNetwork := deref(asset.SourceDetails.Engineering)["provision.boot_network"]; bootNetwork != "" {
				profile.BootNetwork = bootNetwork
			}
		}
		hostname, bootMAC := "", ""
		for _, override := range overrides[id] {
			value, ok := override.Value.(string)
			if !ok || strings.TrimSpace(value) == "" {
				add(id, "PROVISION_OVERRIDE_INVALID", override.FieldPath, "Provide a non-empty value for the installation override")
				continue
			}
			switch override.FieldPath {
			case "profile_revision_id":
				// Already resolved before checking the exact model.
			case "hostname":
				hostname = value
			case "boot_network":
				profile.BootNetwork = value
			case "target_disk":
				profile.TargetDisk = strings.TrimSpace(value)
			case "boot_mac":
				var err error
				bootMAC, err = provision.NormalizeBootMAC(value)
				if err != nil {
					add(id, "PROVISION_BOOT_MAC_INVALID", "boot_mac", "Enter the MAC of the device’s confirmed Ethernet boot port")
				}
			default:
				add(id, "PROVISION_OVERRIDE_UNSUPPORTED", override.FieldPath, "Set this value in a versioned installation profile")
			}
		}
		if profile.BootMethod == "pxe" || profile.BootMethod == "ipxe" {
			if strings.TrimSpace(profile.TargetDisk) == "" {
				add(id, "PROVISION_TARGET_DISK_REQUIRED", "target_disk", "Set the target disk for this device")
			}
			if !profile.PXEArtifactReferencesValid() {
				add(id, "PROVISION_BOOT_ARTIFACT_REQUIRED", "project_profile_revision_id", "Choose a digest-pinned install image and, for a site installer, a digest-pinned boot script")
			}
		}
		out.Configs = append(out.Configs, provision.Freeze(id, model, group, hostname, bootMAC, profile))
	}
	if err := s.bindHostImplementation(r, revision, v, assets, &out); err != nil {
		return out, findings, err
	}
	if err := s.checkProductionBoot(r.Context(), *iam.Current(r), revision, networks, &out, add); err != nil {
		return out, findings, err
	}
	bootMACs := map[string]bool{}
	for _, config := range out.Configs {
		if config.BootMAC == "" {
			continue
		}
		if bootMACs[config.BootMAC] {
			add(config.Asset, "PROVISION_BOOT_MAC_DUPLICATE", "boot_mac", "The boot MAC is used by more than one selected target")
		}
		bootMACs[config.BootMAC] = true
	}
	return out, findings, nil
}

type provisionBootFacts interface {
	ReadRevision(context.Context, iam.Principal, uuid.UUID) (cm.CmdbRevisionManifest, error)
	ProvisionBootPaths(context.Context, iam.Principal, uuid.UUID, uuid.UUID, []uuid.UUID, []uuid.UUID) ([]ports.ProvisionBootPath, error)
	ProvisionDeliveredBootPorts(context.Context, iam.Principal, []uuid.UUID, []uuid.UUID, []uuid.UUID) (map[uuid.UUID]bool, error)
}

func (s *Service) checkProductionBoot(ctx context.Context, p iam.Principal, revision uuid.UUID, networks []k.NetworkInput, out *provisionResolution, add func(uuid.UUID, string, string, string)) error {
	production := make(map[uuid.UUID]provision.InstallConfig)
	var targets []uuid.UUID
	for _, config := range out.Configs {
		if config.Profile.ProductionBoot {
			production[config.Asset] = config
			targets = append(targets, config.Asset)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	if len(networks) == 0 {
		for _, id := range targets {
			add(id, "PROVISION_NETWORK_RELEASE_REQUIRED", "network_dependency_release_ids", "请选择本设备启动网络的已发布网络输入 / Select a published input for this target’s boot network")
		}
		return nil
	}
	reader, ok := s.CMDB.(provisionBootFacts)
	if !ok || s.ProvisionBootDeliveries == nil {
		return iam.Unavailable
	}
	pathFound := map[uuid.UUID]bool{}
	portMACMismatch := map[uuid.UUID]bool{}
	checked := map[uuid.UUID][]provision.InstallBootPath{}
	out.BootDeliveryRevisions = map[uuid.UUID]uuid.UUID{}
	for _, network := range networks {
		manifest, err := reader.ReadRevision(ctx, p, network.CmdbRevisionId)
		if err != nil {
			return err
		}
		switches, _, err := s.VerifyFabricRelease(ctx, p, manifest, network.ReleaseId, network.Payload.IpPlanRevisionId)
		if err != nil {
			return err
		}
		paths, err := reader.ProvisionBootPaths(ctx, p, revision, network.CmdbRevisionId, targets, switches)
		if err != nil {
			return err
		}
		paths = slices.DeleteFunc(paths, func(path ports.ProvisionBootPath) bool {
			config := production[path.TargetID]
			if !bootPathMatches(config, path) {
				return true
			}
			if config.BootMAC != "" && len(path.ObservedMACs) > 0 && !slices.Contains(path.ObservedMACs, config.BootMAC) {
				portMACMismatch[path.TargetID] = true
				return true
			}
			return false
		})
		if len(paths) == 0 {
			continue
		}
		peers := map[uuid.UUID]bool{}
		var peerIDs []uuid.UUID
		for _, path := range paths {
			pathFound[path.TargetID] = true
			if !peers[path.SwitchID] {
				peerIDs = append(peerIDs, path.SwitchID)
				peers[path.SwitchID] = true
			}
		}
		delivery, err := s.ProvisionBootDeliveries(ctx, p, network.ProjectId, network.DeploymentId, network.ReleaseId, peerIDs)
		if err != nil {
			return err
		}
		var revisions, owners, portIDs []uuid.UUID
		for _, path := range paths {
			if deliveryRevision, ok := delivery[path.SwitchID]; ok {
				revisions, owners, portIDs = append(revisions, deliveryRevision), append(owners, path.SwitchID), append(portIDs, path.SwitchPortID)
			}
		}
		if len(revisions) == 0 {
			continue
		}
		ports, err := reader.ProvisionDeliveredBootPorts(ctx, p, revisions, owners, portIDs)
		if err != nil {
			return err
		}
		for _, path := range paths {
			if captured := delivery[path.SwitchID]; captured != uuid.Nil && ports[path.SwitchPortID] {
				checked[path.TargetID] = append(checked[path.TargetID], provision.InstallBootPath{
					NetworkReleaseID: network.ReleaseId, DeliveryRevision: captured, TargetPortID: path.TargetPortID,
					SwitchID: path.SwitchID, SwitchPortID: path.SwitchPortID, MACs: path.ObservedMACs,
				})
				if out.BootDeliveryRevisions[path.TargetID] == uuid.Nil {
					out.BootDeliveryRevisions[path.TargetID] = captured
				}
			}
		}
	}
	for _, id := range targets {
		switch {
		case !pathFound[id] && portMACMismatch[id]:
			add(id, "PROVISION_BOOT_MAC_MISMATCH", "boot_mac", "启动 MAC 不属于选定启动网的已登记网口 / The boot MAC does not belong to a recorded port on the selected boot network")
		case !pathFound[id]:
			add(id, "PROVISION_BOOT_PATH_NOT_IN_RELEASE", "boot_network", "所选发布未覆盖本设备启动网的端接，请核对启动网、端口及发布范围 / The published input does not cover this target’s boot connection")
		case out.BootDeliveryRevisions[id] == uuid.Nil:
			add(id, "PROVISION_BOOT_PORT_NOT_DELIVERED", "boot_network", "启动链路的交换机端口尚无实施交付记录 / The peer switch port has no implementation delivery")
		}
	}
	for i := range out.Configs {
		config := &out.Configs[i]
		if paths := checked[config.Asset]; len(paths) > 0 {
			config.BindBootPaths(paths)
		}
	}
	return nil
}

func bootPathMatches(config provision.InstallConfig, path ports.ProvisionBootPath) bool {
	normalize := func(s string) string {
		s = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
		switch s {
		case "inband", "in_band", "inband_management", "in_band_management", "host_management", "cpu_management":
			return "management"
		case "oob", "bmc", "out_of_band", "out_of_band_management":
			return "oob"
		}
		return s
	}
	network, plane := normalize(config.Profile.BootNetwork), normalize(path.Plane)
	if network == "" || network == "oob" || plane == "oob" {
		return false
	}
	if slices.ContainsFunc(path.Purposes, func(p string) bool {
		return normalize(p) == "oob"
	}) {
		return false
	}
	if plane == network || network == "compute" && (plane == "a" || plane == "b") {
		return true
	}
	if slices.ContainsFunc(path.Purposes, func(p string) bool { return normalize(p) == network }) {
		return true
	}
	return normalize(path.Group) == network && plane != "" && plane != "storage" && plane != "compute"
}

func provisionIncludes(ids []uuid.UUID, id uuid.UUID) bool {
	for _, candidate := range ids {
		if candidate == id {
			return true
		}
	}
	return false
}

func (s *Service) saveProvisionDraft(r *http.Request, tx pgx.Tx, v *provisionDraft) error {
	v.Scenario.Revision++
	v.Scenario.ScenarioRevisionId = uuid.New()
	v.Scenario.State = "in_progress"
	v.Scenario.ReadinessId = nil
	v.Scenario.CmdbRevisionId = nil
	v.Scenario.CurrentReleaseId = nil
	v.Scenario.PublicationState = "not_started"
	v.Scenario.UpdatedAt = time.Now().UTC()
	_, err := tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_provision(scenario_id,tenant_id,project_id,deployment_id,revision,scenario_revision_id,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(scenario_id) DO UPDATE SET revision=excluded.revision,
		 scenario_revision_id=excluded.scenario_revision_id, readiness_id=NULL, updated_at=excluded.updated_at`,
		v.ID, iam.Current(r).TenantID, v.Scenario.Scope.ProjectId, v.Scenario.Scope.DeploymentId, v.Scenario.Revision, v.Scenario.ScenarioRevisionId, v.Scenario.UpdatedAt)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO kickoff.scenario_provision_version(scenario_revision_id,scenario_id,preparation) VALUES($1,$2,$3)`, v.Scenario.ScenarioRevisionId, v.ID, marsh(v.Preparation))
	}
	v.Scenario.PlanningHandoff = v.Preparation.PlanningHandoff
	if v.Scenario.PlanningHandoff != nil {
		v.Scenario.CmdbRevisionId = &v.Scenario.PlanningHandoff.CmdbRevisionId
	}
	return err
}
