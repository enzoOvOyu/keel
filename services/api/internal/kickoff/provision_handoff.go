package kickoff

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
)

// 交接固定本次规划的装机范围；镜像、目标盘及启动网络仍在正式发布装机输入时核定。
func (s *Service) handoffProvisionPlanning(w http.ResponseWriter, r *http.Request) error {
	project, dep, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, dep, "kickoff.scenario.prepare"); err != nil {
		return err
	}
	var in k.KickoffHandoffProvisionPlanningJSONRequestBody
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if in.GenerationId == uuid.Nil {
		return iam.Invalid
	}
	revision, err := s.completedScenarioInput(r, project, dep, scenarioInputSelection{GenerationID: &in.GenerationId})
	if err != nil {
		return err
	}
	_, raw, err := s.writeResponse(r, "provision_plan_handoff", []any{project, dep, in, revision}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		v, err := s.loadProvision(r, project, dep, tx)
		if err != nil {
			return v.ID, nil, err
		}
		if h := v.Preparation.PlanningHandoff; h != nil && h.GenerationId == in.GenerationId && h.CmdbRevisionId == revision {
			return v.ID, marsh(h), nil
		}
		if v.Scenario.Revision != in.ExpectedRevision {
			return v.ID, nil, iam.Conflict
		}
		reader, ok := s.CMDB.(interface {
			ProvisionPlanningTargetIDs(context.Context, pgx.Tx, iam.Principal, uuid.UUID) ([]uuid.UUID, error)
		})
		if !ok {
			return v.ID, nil, iam.Unavailable
		}
		ids, err := reader.ProvisionPlanningTargetIDs(r.Context(), tx, *iam.Current(r), revision)
		if err != nil {
			return v.ID, nil, err
		}
		h := k.KickoffProvisionHandoff{GenerationId: in.GenerationId, CmdbRevisionId: revision, TargetCount: len(ids)}
		// 保留本项目既有配置和仍属于本期目标的人工覆盖，失效的网络依赖由 PXE 重新选择。
		previous := v.Preparation
		previous.DeviceIds = nil
		next := previous
		next.DeviceIds = ids
		next.DeviceOverrides = nil
		if v.Scenario.CmdbRevisionId == nil || *v.Scenario.CmdbRevisionId != revision {
			next.NetworkDependencyReleaseIds = []uuid.UUID{}
		}
		v.Preparation, err = mergeProvisionPreparation(previous, next, nil)
		if err != nil {
			return v.ID, nil, err
		}
		v.Preparation.PlanningHandoff = &h
		err = s.saveProvisionDraft(r, tx, &v)
		return v.ID, marsh(h), err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, raw)
	return nil
}

// ReadProvisionPlanningHandoff returns the current project planning receipt independently of an installation release.
func (s *Service) ReadProvisionPlanningHandoff(ctx context.Context, actor iam.Principal) (*k.KickoffProvisionHandoff, error) {
	if actor.ProjectID == nil {
		return nil, iam.Invalid
	}
	var raw []byte
	err := s.IAM.Pool.QueryRow(ctx, `SELECT v.preparation->'planning_handoff'
	  FROM kickoff.scenario_provision s JOIN kickoff.scenario_provision_version v USING (scenario_revision_id)
	  WHERE s.scenario_id=$1 AND s.tenant_id=$2 AND s.project_id=$3 AND s.deployment_id IS NOT DISTINCT FROM $4::uuid`,
		uuid.NewSHA1(*actor.ProjectID, []byte("provisioning:"+uuidText(actor.DeploymentID))), actor.TenantID, actor.ProjectID, actor.DeploymentID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && len(raw) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var receipt *k.KickoffProvisionHandoff
	err = json.Unmarshal(raw, &receipt)
	return receipt, err
}
