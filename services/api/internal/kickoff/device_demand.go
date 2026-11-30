package kickoff

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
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
	sections := planning.DeviceDemand(input, models, language)
	result := c.KickoffDeviceDemandCheck{Checks: planning.FlattenDeviceDemand(sections), Sections: &sections}
	if s.SkillEnabled && s.Skill != nil {
		advice, err := s.Skill.ExplainDeviceDemand(r.Context(), skill.Request{
			TenantID: *actor.TenantID, ActorID: actor.UserID, ProjectID: project,
		}, sections, language)
		if err == nil && advice != "" {
			result.Advice = &advice
		}
	}
	iam.JSON(w, http.StatusOK, result)
	return nil
}
