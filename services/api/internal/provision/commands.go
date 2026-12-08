package provision

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

type commandTarget struct {
	h.ProvisionCommandTarget
	username string
	port     *int
}

// Provision owns the delivered asset membership and the last verified access context.
// Use the newest publication for each asset in the requested scope.
const commandTargetsSQL = `
 SELECT DISTINCT ON (t.asset_id) t.asset_id,t.display_name,coalesce(t.config->>'implementation_management_address',host(t.report_address)),
   access.dispatch->'options'->>'username' AS username,
   (access.dispatch->'options'->>'port')::int AS port
 FROM provision.delivery d
 JOIN provision.install_batch b USING(batch_id)
 JOIN provision.install_manifest m USING(manifest_id)
 JOIN provision.install_target t ON t.batch_id=d.batch_id AND t.asset_id=ANY(d.asset_ids)
 JOIN LATERAL (
   SELECT dispatch FROM provision.baseline_run
   WHERE target_id=t.target_id AND result->>'state'='recorded'
   ORDER BY created_at DESC,baseline_id DESC LIMIT 1
 ) access ON true
 WHERE m.tenant_id=$1 AND m.project_id=$2 AND ($3::uuid IS NULL OR m.deployment_id=$3)
   AND d.delivered_at IS NOT NULL AND d.cmdb_revision_id IS NOT NULL
   AND t.state='installed' AND t.report_address IS NOT NULL
   AND t.asset_id>$4 AND ($5::uuid[] IS NULL OR t.asset_id=ANY($5))
 ORDER BY t.asset_id, d.delivered_at DESC, d.delivery_id DESC`

func (s *Service) readCommandTargets(ctx context.Context, p *iam.Principal, ids []uuid.UUID, after uuid.UUID, query string, limit int) ([]commandTarget, error) {
	// Apply the asset range before selecting the newest record, and the text
	// filter afterwards so an older name cannot shadow the current record.
	rows, err := s.IAM.Pool.Query(ctx, `
	  WITH eligible AS (`+commandTargetsSQL+`)
	  SELECT asset_id,display_name,host,username,port FROM eligible
	  WHERE ($6='' OR strpos(lower(display_name),lower($6))>0 OR strpos(host,$6)>0)
	  ORDER BY asset_id LIMIT $7`, p.TenantID, p.ProjectID, p.DeploymentID, after, ids, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []commandTarget
	for rows.Next() {
		var item commandTarget
		if err := rows.Scan(&item.AssetId, &item.DisplayName, &item.ManagementAddress, &item.username, &item.port); err != nil {
			return nil, err
		}
		targets = append(targets, item)
	}
	return targets, rows.Err()
}

func (s *Service) listCommandTargets(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) > 200 {
		return iam.Invalid
	}
	after, limit, scope, err := scopedPage(r, p, "command-targets:"+query)
	if err != nil {
		return err
	}
	targets, err := s.readCommandTargets(r.Context(), p, nil, after, query, limit+1)
	if err != nil {
		return err
	}
	out := h.ProvisionCommandTargetPage{Items: make([]h.ProvisionCommandTarget, 0, min(limit, len(targets)))}
	for _, target := range targets[:min(limit, len(targets))] {
		out.Items = append(out.Items, target.ProvisionCommandTarget)
	}
	if len(targets) > limit {
		out.NextCursor = pageToken(scope, out.Items[limit-1].AssetId)
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) submitCommandBatch(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "autojobs.execution.launch")
	if err != nil {
		return err
	}
	if err := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, p, *p.ProjectID, p.DeploymentID, "provision.read", false); err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.ProvisionCommandBatchCreate
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	if len(in.AssetIds) < 1 || !sortedIDs(in.AssetIds) ||
		strings.TrimSpace(in.Command) == "" || len(in.Command) > 262144 {
		return iam.Invalid
	}
	if s.Flows == nil {
		return iam.Unavailable
	}
	targets, err := s.readCommandTargets(r.Context(), p, in.AssetIds, uuid.Nil, "", len(in.AssetIds))
	if err != nil {
		return err
	}
	if len(targets) != len(in.AssetIds) {
		return businessFailure(409, "COMMAND_TARGET_NOT_DELIVERED", "Select devices with a published Provision delivery and a management address")
	}
	nodes := make([]f.ScriptBatchNode, 0, len(targets))
	for _, target := range targets {
		nodes = append(nodes, f.ScriptBatchNode{AssetId: target.AssetId, Host: target.ManagementAddress, DisplayName: &target.DisplayName, Username: target.username, Port: target.port})
	}
	out, err := s.Flows.SubmitScriptBatch(r.Context(), *p, "flows", "command-batch:"+key, f.ScriptBatchSubmit{
		Name: "Batch commands", CredentialRef: in.CredentialRef,
		Script: f.ScriptBatchScript{Language: "shell", Content: &in.Command}, Targets: nodes,
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 202, out)
	return nil
}
