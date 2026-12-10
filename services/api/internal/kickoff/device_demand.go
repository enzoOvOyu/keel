package kickoff

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func (s *Service) checkDeviceDemand(w http.ResponseWriter, r *http.Request) error {
	project, err := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if err != nil {
		return err
	}
	var input c.KickoffInteractiveInput
	if err = iam.Decode(r, &input); err != nil {
		return err
	}
	input = automaticCablingInput(input)
	ids := []uuid.UUID{}
	for _, group := range input.DeviceGroups {
		if group.ModelRevisionId != nil {
			ids = append(ids, *group.ModelRevisionId)
		}
	}
	actor := iam.Current(r)
	reader, ok := s.CMDB.(importModelTemplates)
	if !ok {
		return iam.Unavailable
	}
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
	language := "zh"
	if strings.HasPrefix(r.Header.Get("Accept-Language"), "en") {
		language = "en"
	}
	catalogReader, ok := s.CMDB.(interface {
		PlanningInterconnects(context.Context, iam.Principal, []uuid.UUID) ([]cm.CmdbModelRevision, map[uuid.UUID]cm.CmdbModelType, map[uuid.UUID]string, error)
	})
	if !ok {
		return iam.Unavailable
	}
	pinned := make([]uuid.UUID, 0, len(deref(input.OpticChoices)))
	for _, id := range deref(input.OpticChoices) {
		pinned = append(pinned, id)
	}
	materials, kinds, labels, err := catalogReader.PlanningInterconnects(r.Context(), *actor, pinned)
	if err != nil {
		return err
	}
	result := planning.ReviewDeviceDemandWithMaterials(input, models, language, materials, kinds)
	for _, profile := range deref(result.OpticProfiles) {
		for i, candidate := range profile.Candidates {
			if name := labels[candidate.ModelRevisionId]; name != "" {
				profile.Candidates[i].Label = name
			}
		}
	}
	sections, networks := deref(result.Sections), deref(result.ComputeNetworks)
	if s.SkillEnabled && s.Skill != nil {
		var pack *uuid.UUID
		if plan := r.URL.Query().Get("plan_id"); plan != "" {
			id, err := uuid.Parse(plan)
			if err != nil || id == uuid.Nil {
				return iam.Invalid
			}
			err = s.IAM.Pool.QueryRow(r.Context(), `SELECT (j.versions->>'knowledge_pack_revision')::uuid
 FROM kickoff.interactive_plan p JOIN kickoff.import_job j ON j.import_id=p.plan_id
 WHERE p.plan_id=$1 AND j.tenant_id=$2 AND j.project_id=$3 AND j.deployment_id IS NOT DISTINCT FROM $4::uuid`,
				id, actor.TenantID, project, actor.DeploymentID).Scan(&pack)
			if err == pgx.ErrNoRows {
				return iam.Missing
			}
			if err != nil {
				return err
			}
		} else if err := s.IAM.Pool.QueryRow(r.Context(), `SELECT (SELECT revision_id FROM platform.knowledge_active WHERE singleton)`).Scan(&pack); err != nil {
			return err
		}
		modelContext := make(map[string]any, len(models))
		for id, model := range models {
			modelContext[id.String()] = model
		}
		profiles := make([]string, 0, len(input.EquipmentProfiles))
		for _, platform := range input.EquipmentProfiles {
			profiles = append(profiles, string(platform))
		}
		searchContext := skill.PlanningContext(input, modelContext, networks...)
		searchContext["review_reference_ids"], searchContext["basepod_wiring_refs"] = planning.ReferenceSearchScope(input, planning.RecommendComputeProposal(input, models), models)
		evidence, missing, candidate, retrieval := s.Skill.DemandReferenceEvidence(r.Context(), skill.Input{
			PackRevision: pack, Context: searchContext, EquipmentProfiles: profiles,
		}, networks)
		if len(missing) > 0 {
			msg := "已按型号和定容规则核算；知识包缺少适用条款：" + strings.Join(missing, "、")
			if language == "en" {
				msg = "Calculated from catalog and sizing rules. Applicable clauses are missing from the knowledge pack: " + strings.Join(missing, ", ")
			}
			if candidate != "" {
				if language == "en" {
					msg += ". Official source to review: " + candidate
				} else {
					msg += "。发现待核对的官方资料：" + candidate
				}
			}
			if len(sections) > 0 && sections[0].Area == "equipment" {
				sections[0].Checks = append(sections[0].Checks, msg)
			} else {
				sections = append([]c.KickoffDeviceDemandSection{{Area: "equipment", Checks: []string{msg}}}, sections...)
			}
		}
		advice, err := s.Skill.ExplainDeviceDemand(r.Context(), skill.Request{
			TenantID: *actor.TenantID, ActorID: actor.UserID, ProjectID: project, PackRevision: pack,
		}, sections, deref(result.Actions), evidence)
		audit := map[string]any{"knowledge_pack_revision": pack, "reference_gaps": missing,
			"retrieval": retrieval.PlanningReceipt(nil), "ai_status": "no_action"}
		if advice != "" {
			audit["ai_status"] = "succeeded"
		} else if err != nil {
			audit["ai_status"] = planningAIFailure(err)
		}
		auditTarget := r.URL.Query().Get("plan_id")
		if auditTarget == "" {
			auditTarget = project.String()
		}
		iam.Audit(r, nil, audit)
		if auditErr := s.IAM.Transaction(r, "kickoff.device_demand_check", auditTarget, func(pgx.Tx) error { return nil }); auditErr != nil {
			slog.WarnContext(r.Context(), "kickoff device demand audit unavailable", "project_id", project)
		}
		if err == nil && advice != "" {
			result.Advice = &advice
		}
	}
	result.Checks, result.Sections = planning.FlattenDeviceDemand(sections), &sections
	iam.JSON(w, http.StatusOK, result)
	return nil
}
