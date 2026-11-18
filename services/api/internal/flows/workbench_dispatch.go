package flows

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

func validateExecutionTimes(r *http.Request) error {
	var bounds [2]time.Time
	for i, name := range []string{"started_after", "started_before"} {
		if value := r.URL.Query().Get(name); value != "" {
			parsed, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				return iam.Invalid
			}
			bounds[i] = parsed
		}
	}
	if !bounds[0].IsZero() && !bounds[1].IsZero() && bounds[0].After(bounds[1]) {
		return iam.Invalid
	}
	return nil
}

// Enrich only the current native page. Submitted scope comes from persisted
// Keel requests, never from parsing scripts or guessing device IDs in logs.
func (s *Service) wbDispatchMetadata(r *http.Request, p uuid.UUID, executions []any) error {
	ids, requests := []string{}, []string{}
	for _, raw := range executions {
		v := wbMap(raw)
		ids = append(ids, wbString(v["execution_id"]))
		for _, rawLabel := range wbArray(v["labels"]) {
			label := wbMap(rawLabel)
			if label["key"] == "keel_request_id" {
				requests = append(requests, wbString(label["value"]))
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	actor := iam.Current(r)
	canReadJobs := s.IAM.Allowed(r.Context(), actor.UserID, "autojobs.execution.read", actor.TenantID, &p, actor.DeploymentID)
	rows, err := s.IAM.Pool.Query(r.Context(), `
SELECT e.kestra_execution_id,e.flow_id,e.flow_revision,jsonb_build_object(
 'submitted_at',e.created_at,'initiated_by',e.initiated_by,'initiator_name',u.display_name,
 'scope_kind','assets','target_count',(SELECT count(DISTINCT target) FROM jsonb_array_elements_text(e.request->'target_assets') target),
 'task_key',e.task_key,'job_name',d.definition->>'display_name','module',d.domain)
FROM flows.execution e JOIN flows.job_definition d USING(task_key)
LEFT JOIN iam.app_user u ON u.user_id=e.initiated_by
WHERE e.project_id=$1 AND e.kestra_execution_id=ANY($2::text[]) AND $4
 AND ($5::uuid IS NULL OR e.deployment_id=$5)
UNION ALL
SELECT c.kestra_execution_id,c.flow_id,c.flow_revision,jsonb_build_object(
 'submitted_at',c.created_at,'initiated_by',c.initiated_by,'initiator_name',u.display_name,
 'scope_kind',CASE WHEN sb.batch_id IS NULL THEN 'flow_inputs' ELSE 'assets' END,'target_count',sb.target_count,'job_name',sb.name,'module',NULLIF(sb.caller_module,'flows'))
FROM flows.workbench_command c LEFT JOIN iam.app_user u ON u.user_id=c.initiated_by LEFT JOIN flows.script_batch sb ON sb.batch_id=c.request_id
WHERE c.project_id=$1 AND c.kestra_execution_id=ANY($2::text[])
 AND c.request_id::text=ANY($3::text[])`, p, ids, requests, canReadJobs, actor.DeploymentID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, flow string
		var revision int
		var data []byte
		if err = rows.Scan(&id, &flow, &revision, &data); err != nil {
			return err
		}
		var metadata wbObject
		if err = json.Unmarshal(data, &metadata); err != nil {
			return err
		}
		for _, raw := range executions {
			v := wbMap(raw)
			if v["execution_id"] == id && v["flow_id"] == flow && wbInt(v["flow_revision"]) == revision {
				attachDispatch(v, metadata)
			}
		}
	}
	return rows.Err()
}

func attachDispatch(summary, metadata wbObject) {
	if metadata["scope_kind"] == "flow_inputs" {
		for _, raw := range wbArray(summary["labels"]) {
			label := wbMap(raw)
			if label["key"] == "keel_script_trial" && label["value"] == "true" {
				metadata["scope_kind"] = "local_container"
				metadata["target_count"] = 0
			}
		}
	}
	summary["dispatch"] = metadata
}
