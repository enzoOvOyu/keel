package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/storage"
)

func (s *Service) previewNetworkLinks(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.read")
	if err != nil {
		return err
	}
	var req c.KickoffNetworkPreviewInput
	if err := decodeInteractiveDraft(r, &req); err != nil {
		return err
	}
	input := c.KickoffInteractiveInput{
		DeviceGroups: req.DeviceGroups, NetworkTechnology: c.KickoffInteractiveInputNetworkTechnology(req.NetworkTechnology),
		IncludeOob: req.IncludeOob, IncludeStorage: req.IncludeStorage,
		SiteConstraints: &c.KickoffSitePlanningConstraints{StorageGroups: req.StorageGroups, NetworkRequirements: req.NetworkRequirements},
	}
	if req.ComputePattern != nil {
		pattern := c.KickoffInteractiveInputComputePattern(*req.ComputePattern)
		input.ComputePattern = &pattern
	}
	if req.PlanningInput != nil {
		input = *req.PlanningInput
	}
	group := r.URL.Query().Get("network_group")
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	add := func(id *uuid.UUID) {
		if id != nil && !seen[*id] {
			seen[*id] = true
			ids = append(ids, *id)
		}
	}
	for _, g := range input.DeviceGroups {
		if req.PlanningInput != nil || deref(g.NetworkGroup) == group {
			add(g.ModelRevisionId)
		}
	}
	for _, rack := range input.Resources {
		add(rack.ModelRevisionId)
		for _, pdu := range deref(rack.Pdus) {
			add(pdu.ModelRevisionId)
		}
	}
	materialDemand := input.MaterialDemands
	for _, d := range deref(materialDemand) {
		add(&d.ModelRevisionId)
	}
	input = architecturePreviewInput(input)
	if input.SiteConstraints != nil {
		for _, route := range deref(input.SiteConstraints.OpticalShuffleRoutes) {
			for _, revision := range route.CableModelRevisionIds {
				add(&revision)
			}
			for _, optic := range []*c.KickoffOpticalShuffleOptic{route.SourceOptic, route.DestinationOptic} {
				if optic != nil {
					add(&optic.ModelRevisionId)
				}
			}
		}
	}
	reader, ok := s.CMDB.(importModelTemplates)
	if !ok {
		return iam.Unavailable
	}
	actor := iam.Current(r)
	models, err := reader.ImportModelTemplates(r.Context(), *actor, ids)
	if err != nil {
		return err
	}
	if err := applyPlanningModelProfiles(&input, models); err != nil {
		return err
	}
	if err := loadAssemblyMembers(r.Context(), *actor, reader, models); err != nil {
		return err
	}
	pack, err := s.networkKnowledgePack(r, project)
	if err != nil {
		return err
	}
	if err = s.loadDocumentPrograms(r.Context(), pack, models); err != nil {
		return err
	}
	if req.PlanningInput == nil {
		iam.JSON(w, http.StatusOK, planning.NetworkLinkPreview(input, group, models))
		return nil
	}
	catalogReader, ok := s.CMDB.(interface {
		PlanningCatalog(context.Context, iam.Principal) ([]cm.CmdbModelRevision, error)
	})
	if !ok {
		return iam.Unavailable
	}
	catalog, err := catalogReader.PlanningCatalog(r.Context(), *actor)
	if err != nil {
		return err
	}
	for _, d := range deref(materialDemand) {
		if m, ok := models[d.ModelRevisionId]; ok {
			catalog = append(catalog, m)
		}
	}
	catalog = uniquePlanningModels(catalog)
	var catalogIDs []uuid.UUID
	for id := range models {
		catalogIDs = append(catalogIDs, id)
	}
	for _, m := range catalog {
		catalogIDs = append(catalogIDs, m.ModelRevisionId)
	}
	slices.SortFunc(catalogIDs, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	kinds, err := s.planningModelTypes(r.Context(), *actor, catalogIDs)
	if err != nil {
		return err
	}
	deliveryModels := maps.Clone(models)
	var cables []cm.CmdbModelRevision
	for _, m := range catalog {
		if kinds[m.ModelRevisionId] == "optic" || kinds[m.ModelRevisionId] == "cable" {
			cables = append(cables, m)
		}
		if _, bound := deliveryModels[m.ModelRevisionId]; !bound && (kinds[m.ModelRevisionId] != "optic" && kinds[m.ModelRevisionId] != "cable" || planning.IsRubinReferenceOptic(m)) {
			deliveryModels[m.ModelRevisionId] = m
			if planning.IsRubinReferenceOptic(m) {
				models[m.ModelRevisionId] = m
			}
		}
	}
	// 已完成的推荐与确认使用同一份返回值，包含候选、画布、端口预算和证据。
	var store storage.ObjectStore
	input = planning.ResolveAccessArchitecture(input, models)
	var objectKey string
	send := func(links []c.KickoffNetworkLinkPreview) error {
		if len(links) == 0 {
			iam.JSON(w, http.StatusOK, links)
			return nil
		}
		key := ""
		if store != nil && objectKey != "" {
			key = fmt.Sprintf("%s/delivery-%x.json", objectKey, sha256.Sum256(marsh([]any{links, materialDemand, catalogIDs})))
			if b, e := store.Get(r.Context(), key); e == nil {
				var saved []c.KickoffNetworkLinkPreview
				e = json.NewDecoder(b).Decode(&saved)
				b.Close()
				if e == nil && len(saved) > 0 {
					selectDeliveryRecommendation(&saved[0])
					iam.JSON(w, http.StatusOK, saved)
					return nil
				}
			}
		}
		deliveryInput := input
		deliveryInput.MaterialDemands = materialDemand
		qualified := false
		complete := true
		for i := range deref(links[0].ComputeArchitectures) {
			ch := &(*links[0].ComputeArchitectures)[i]
			if ch.Confirmation == nil {
				continue
			}
			assessment, e := s.assessCandidate(r.Context(), deliveryInput, group, *ch, deliveryModels, cables, kinds)
			if e != nil {
				if r.Context().Err() != nil {
					return r.Context().Err()
				}
				list := append(slices.Clone(deref(ch.Findings)), c.KickoffPlanningIssue{Scope: "network", Severity: "warning", Code: "DELIVERY_SOLVER_INCOMPLETE", Subject: deref(ch.ArchitectureId), Message: e.Error(), Count: 1})
				ch.Findings = &list
				ch.Confirmation = nil
				complete = false
				continue
			}
			ch.Confirmation.Delivery = assessment
			qualified = true
		}
		selectDeliveryRecommendation(&links[0])
		if complete && qualified && key != "" {
			if e := putPlanningArtifact(r.Context(), store, key, "application/json", marsh(links)); e != nil {
				slog.WarnContext(r.Context(), "persist planning delivery assessment", "error", e)
			}
		}
		iam.JSON(w, http.StatusOK, links)
		return nil
	}
	if s.Store != nil && pack != nil && s.SkillEnabled && s.Skill != nil {
		store, err = s.Store(r.Context())
		if err == nil {
			hash := sha256.New()
			err = json.NewEncoder(hash).Encode([]any{planning.Version, skill.NetworkArchitectureVersion, pack, group, input, models, materialDemand})
			if err != nil {
				return err
			}
			objectKey = fmt.Sprintf("kickoff/%s/%s/network-previews/%s/%s/%x.json", actor.TenantID, project, deref(actor.DeploymentID), r.URL.Query().Get("plan_id"), hash.Sum(nil))
			if body, readErr := store.Get(r.Context(), objectKey); readErr == nil {
				var saved []c.KickoffNetworkLinkPreview
				readErr = json.NewDecoder(body).Decode(&saved)
				body.Close()
				if readErr == nil && len(saved) > 0 {
					w.Header().Set("X-Keel-Preview-Cache", "hit")
					return send(saved)
				}
			}
		}
	}
	refs := planning.ArchitectureReferenceTargets(input, group, models)
	var selection skill.NetworkArchitecture
	var links []c.KickoffNetworkLinkPreview
	if s.SkillEnabled && s.Skill != nil {
		solve := func(sources []string, doc *skill.FabricInterpretation) ([]c.KickoffComputeArchitectureChoice, *c.KickoffProjectFabric) {
			links = planning.ArchitecturePreview(input, group, models, sources)
			links[0].ProjectFabric = planning.ProjectFabric(input, group, models, doc, nil)
			return slices.DeleteFunc(slices.Clone(deref(links[0].ComputeArchitectures)), func(c c.KickoffComputeArchitectureChoice) bool {
				return !planning.SelectableArchitecture(c) && c.HgxNcpSizing == nil
			}), links[0].ProjectFabric
		}
		skillInput := input
		skillInput.MaterialDemands = materialDemand
		selection, err = s.selectNetworkArchitecture(r, project, pack, skillInput, models, refs, solve)
		if err != nil {
			return err
		}
		applyNetworkArchitectureEvidence(links, selection.Evidence, len(refs) > 0 && len(selection.References) == 0)
		applyProjectDesigns(&links[0], selection, input, group)
		if len(selection.Bindings) > 0 {
			links[0].ProjectFabric = planning.ProjectFabric(input, group, models, selection.Fabric, selection.Bindings)
		}
		if pack != nil {
			for i := range deref(links[0].ComputeArchitectures) {
				choice := &(*links[0].ComputeArchitectures)[i]
				if choice.HgxNcpSizing != nil && (!planning.SelectableArchitecture(*choice) || !slices.ContainsFunc(deref(choice.Evidence), func(e c.KickoffArchitectureEvidence) bool {
					return e.OriginalChunkId != nil && deref(e.Page) == fmt.Sprint(choice.HgxNcpSizing.Page)
				})) {
					continue
				}
				receipt := c.KickoffConfirmedNetworkDesign{ArchitectureId: deref(choice.ArchitectureId), KnowledgePackRevisionId: *pack, Evidence: choice.Evidence, ProjectFabric: links[0].ProjectFabric}
				var originals []uuid.UUID
				for _, ev := range deref(choice.Evidence) {
					if !slices.Contains(receipt.SourceRevisionIds, ev.SourceRevisionId) {
						receipt.SourceRevisionIds = append(receipt.SourceRevisionIds, ev.SourceRevisionId)
					}
					if ev.OriginalRevisionId != nil && !slices.Contains(originals, *ev.OriginalRevisionId) {
						originals = append(originals, *ev.OriginalRevisionId)
					}
				}
				if len(originals) > 0 {
					receipt.OriginalRevisionIds = &originals
				}
				if f := receipt.ProjectFabric; f != nil && !slices.Contains(receipt.SourceRevisionIds, f.SourceRevisionId) {
					receipt.SourceRevisionIds = append(receipt.SourceRevisionIds, f.SourceRevisionId)
				}
				if len(receipt.SourceRevisionIds) > 0 {
					receipt.DesignDigest = planning.NetworkDesignDigest(*choice, receipt.ProjectFabric)
					choice.Confirmation = &receipt
				}
			}
		}
	} else {
		links = planning.ArchitecturePreview(input, group, models, []string{})
	}
	if objectKey != "" && selection.Reviewed && len(links) > 0 && links[0].RecommendedArchitectureId != nil {
		if writeErr := putPlanningArtifact(r.Context(), store, objectKey, "application/json", marsh(links)); writeErr != nil {
			slog.WarnContext(r.Context(), "persist network recommendation", "project_id", project, "error", writeErr)
		} else {
			w.Header().Set("X-Keel-Preview-Cache", "stored")
		}
	}
	return send(links)
}

func (s *Service) networkKnowledgePack(r *http.Request, project uuid.UUID) (*uuid.UUID, error) {
	var pack *uuid.UUID
	actor := iam.Current(r)
	if raw := r.URL.Query().Get("plan_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, iam.Invalid
		}
		err = s.IAM.Pool.QueryRow(r.Context(), `SELECT (j.versions->>'knowledge_pack_revision')::uuid FROM kickoff.interactive_plan p
 JOIN kickoff.import_job j ON j.import_id=p.plan_id WHERE p.plan_id=$1 AND j.project_id=$2 AND j.tenant_id=$3
 AND j.deployment_id IS NOT DISTINCT FROM $4::uuid`, id, project, actor.TenantID, actor.DeploymentID).Scan(&pack)
		if err == pgx.ErrNoRows {
			return nil, iam.Missing
		}
		if err != nil {
			return nil, err
		}
	} else if err := s.IAM.Pool.QueryRow(r.Context(), "SELECT (SELECT revision_id FROM platform.knowledge_active WHERE singleton)").Scan(&pack); err != nil {
		return nil, err
	}
	return pack, nil
}

func (s *Service) selectNetworkArchitecture(r *http.Request, project uuid.UUID, pack *uuid.UUID, input c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, targets []c.KickoffEffectiveComputeNetwork, solve func([]string, *skill.FabricInterpretation) ([]c.KickoffComputeArchitectureChoice, *c.KickoffProjectFabric)) (skill.NetworkArchitecture, error) {
	actor := iam.Current(r)
	modelContext := make(map[string]any, len(models))
	for id, model := range models {
		modelContext[id.String()] = model
	}
	profiles := make([]string, len(input.EquipmentProfiles))
	for i, profile := range input.EquipmentProfiles {
		profiles[i] = string(profile)
	}
	selection := s.Skill.SelectNetworkArchitecture(r.Context(), skill.Input{
		TenantID: *actor.TenantID, ActorID: actor.UserID, ProjectID: project,
		PackRevision: pack, Context: skill.NetworkProjectContext(input, modelContext, targets...), EquipmentProfiles: profiles,
	}, targets, solve)
	var vector, published int
	var storageVector int
	for _, item := range selection.Evidence {
		if item.Locator["origin"] == "ragflow" {
			vector++
			if skill.AccessKnowledgeMatches("dedicated_storage", item) {
				storageVector++
			}
		} else {
			published++
		}
	}
	slog.InfoContext(r.Context(), "kickoff network architecture evidence", "project_id", project, "pack_revision", pack,
		"reviewed", selection.Reviewed, "designs", len(selection.Designs), "reference_ids", selection.References, "ragflow_chunks", vector, "storage_ragflow_chunks", storageVector, "published_chunks", published)
	return selection, nil
}

func applyNetworkArchitectureEvidence(links []c.KickoffNetworkLinkPreview, evidence []skill.Evidence, computeKnowledgeMissing bool) {
	if computeKnowledgeMissing {
		message := "当前知识包缺少适用于本组设备的计算网参考，请核对已发布资料 / The published knowledge pack has no applicable compute reference for this equipment"
		links[0].ArchitectureMissing = &message
	}
	choices := deref(links[0].ComputeArchitectures)
	for i := range choices {
		choice := &choices[i]
		applyComputeEvidence(choice, evidence)
		applyAccessEvidence(deref(choice.Preview), evidence, &choice.Reference)
	}
	applyAccessEvidence(links, evidence, nil)
}

// Page-verified facts describe different engineering decisions. Preserve all of
// them, then attach a bounded set of general references for context.
func applyComputeEvidence(choice *c.KickoffComputeArchitectureChoice, evidence []skill.Evidence) {
	for _, item := range evidence {
		if (item.Locator["original_chunk_id"] != nil || item.Locator["topic"] == "converged_fabric") && skill.EvidenceMatchesReference(choice.Reference, item) {
			addArchitectureEvidence(&choice.Evidence, item)
		}
	}
	limit := len(deref(choice.Evidence)) + 2
	for _, vector := range []bool{true, false} {
		for _, item := range evidence {
			if item.Locator["original_chunk_id"] != nil || (item.Locator["origin"] == "ragflow") != vector || !skill.EvidenceMatchesReference(choice.Reference, item) {
				continue
			}
			addArchitectureEvidence(&choice.Evidence, item)
			if len(deref(choice.Evidence)) >= limit {
				return
			}
		}
	}
}

func applyAccessEvidence(links []c.KickoffNetworkLinkPreview, evidence []skill.Evidence, reference *c.KickoffEngineeringReference) {
	if reference != nil {
		prioritized := make([]skill.Evidence, 0, len(evidence))
		for _, item := range evidence {
			if skill.EvidenceMatchesReference(*reference, item) {
				prioritized = append(prioritized, item)
			}
		}
		for _, item := range evidence {
			if !skill.EvidenceMatchesReference(*reference, item) {
				prioritized = append(prioritized, item)
			}
		}
		evidence = prioritized
	}
	for i := range links {
		link := &links[i]
		topic, product := "", ""
		switch link.Link {
		case "management_access":
			topic = skill.HostAccessTopic
		case "oob_access", "oob_uplink":
			topic = skill.OutOfBandTopic
		case "storage_access", "storage_appliance_access", "storage_converged":
			topic = skill.StorageAccessTopic
			if link.EffectiveStorageRequirement != nil && link.EffectiveStorageRequirement.Intent != nil {
				product = string(link.EffectiveStorageRequirement.Intent.Solution)
			}
		}
		for _, item := range evidence {
			if product != "" && skill.StorageProductEvidence(product, item) {
				addArchitectureEvidence(&link.ArchitectureEvidence, item)
			}
		}
		if (product == "ddn_ai400x3" || product == "vast_dase") && link.ArchitectureEvidence == nil {
			continue
		}
		for _, item := range evidence {
			if len(deref(link.ArchitectureEvidence)) >= 3 {
				break
			}
			if topic != "" && skill.AccessKnowledgeMatches(topic, item) {
				addArchitectureEvidence(&link.ArchitectureEvidence, item)
			}
		}
	}
}

func addArchitectureEvidence(out **[]c.KickoffArchitectureEvidence, item skill.Evidence) {
	id, err := uuid.Parse(fmt.Sprint(item.Locator["source_revision_id"]))
	if err != nil {
		return
	}
	runes := []rune(item.Text)
	entry := c.KickoffArchitectureEvidence{Excerpt: string(runes[:min(300, len(runes))]), SourceRevisionId: id}
	origin := c.KickoffArchitectureEvidenceOrigin("published_pack")
	if item.Locator["origin"] == "ragflow" {
		origin = "ragflow"
	}
	entry.Origin = &origin
	if original, ok := item.Locator["original_revision_id"].(uuid.UUID); ok {
		entry.OriginalRevisionId = &original
	}
	if original, ok := item.Locator["original_chunk_id"].(uuid.UUID); ok {
		entry.OriginalChunkId = &original
	}
	entry.Title, _ = item.Locator["title"].(string)
	entry.Section, _ = item.Locator["section"].(*string)
	if page, ok := item.Locator["page"].(*int); ok && page != nil {
		label := fmt.Sprint(*page)
		entry.Page = &label
	}
	if slices.ContainsFunc(deref(*out), func(previous c.KickoffArchitectureEvidence) bool {
		return previous.SourceRevisionId == entry.SourceRevisionId &&
			deref(previous.Page) == deref(entry.Page) && deref(previous.Section) == deref(entry.Section)
	}) {
		return
	}
	entries := append(deref(*out), entry)
	*out = &entries
}

// 架构按项目设备、分组和工程接线确定；库存和可采购长度留给物料求解。
func architecturePreviewInput(in c.KickoffInteractiveInput) c.KickoffInteractiveInput {
	in = automaticCablingInput(in)
	in.MaterialDemands, in.ResourceSourceIds = nil, nil
	return in
}

func automaticCablingInput(in c.KickoffInteractiveInput) c.KickoffInteractiveInput {
	in.CableChoices, in.OpticChoices, in.CablingMethod = nil, nil, nil
	if in.SiteConstraints != nil {
		site := *in.SiteConstraints
		site.PreferredCabling, site.AllowedCableMedia = nil, nil
		in.SiteConstraints = &site
	}
	return in
}
