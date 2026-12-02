package provision

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"net/http"
)

// 装机镜像、引导参数和安装记录保持固定；可独立采用同一规划 Revision 的新配置方案。
type alignmentPlan struct {
	Requirements map[string]string             `json:"runtime_requirements,omitempty"`
	Release      uuid.UUID                     `json:"release_id"`
	Revision     *uuid.UUID                    `json:"parameter_revision_id"`
	Baseline     map[string]string             `json:"baseline"`
	Settings     []h.ProvisionAlignmentSetting `json:"approved_settings"`
	Links        []h.ProvisionHostLink         `json:"host_links"`
}

func (s *Service) adoptAlignmentRelease(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.plan.write")
	if err != nil {
		return err
	}
	batch, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	var in struct {
		Release uuid.UUID `json:"release_id"`
	}
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	if in.Release == uuid.Nil {
		return iam.Invalid
	}
	original, err := scanBatch(s.IAM.Pool.QueryRow(r.Context(), `SELECT `+batchColumns+batchJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, batch))
	if err != nil {
		return visibleRowError(err)
	}
	_, configs, err := s.input(r, p, in.Release, original.CmdbRevisionId)
	if err != nil {
		return err
	}
	byAsset := map[uuid.UUID]InstallConfig{}
	for _, cfg := range configs {
		byAsset[cfg.Asset] = cfg
	}
	count := 0
	err = s.IAM.Transaction(r, "provision.alignment.adopt", batch.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if e := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.plan.write", true); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT target_id,asset_id FROM provision.install_target t WHERE batch_id=$1 AND NOT EXISTS(SELECT 1 FROM provision.delivery_member dm WHERE dm.target_id=t.target_id) ORDER BY target_id FOR UPDATE`, batch)
		if e != nil {
			return e
		}
		type member struct{ target, asset uuid.UUID }
		members, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (member, error) {
			var m member
			e := r.Scan(&m.target, &m.asset)
			return m, e
		})
		if e != nil {
			return e
		}
		if len(members) == 0 {
			return businessFailure(409, "NO_ALIGNMENT_TARGETS", "本批次已无待实施设备")
		}
		writes := &pgx.Batch{}
		for _, m := range members {
			cfg, ok := byAsset[m.asset]
			if !ok {
				return businessFailure(409, "INCOMPLETE_ALIGNMENT_RELEASE", "所选发布未包含批次内所有待实施设备")
			}
			plan := alignmentPlan{cfg.RuntimeRequirements, in.Release, cfg.ParameterRevision, cfg.Profile.Baseline, cfg.ApprovedSettings, cfg.HostLinks}
			raw, e := json.Marshal(plan)
			if e != nil {
				return e
			}
			writes.Queue(`UPDATE provision.install_target SET config=jsonb_set(config,'{alignment_plan}',$2::jsonb) WHERE target_id=$1`, m.target, raw)
		}
		count = len(members)
		return tx.SendBatch(ctx, writes).Close()
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, count)
	return nil
}

// 历史运行始终可读，当前配置的预览与交付只接受同一发布的运行。
const currentAlignmentRun = `(dispatch->>'alignment_release_id') IS NOT DISTINCT FROM (t.config#>>'{alignment_plan,release_id}')`
