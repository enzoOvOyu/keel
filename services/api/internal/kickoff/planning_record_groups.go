package kickoff

import (
	"github.com/google/uuid"
	"net/http"
)

// 分组只聚合固定方案内真实生成的端接；设备组来自该方案的设备记录，不解析设备名称。
const planningConnectionGroups = `WITH devices AS MATERIALIZED (
 SELECT record->>'label' name,record->>'group_key' device_group FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 AND kind='device'
), links AS (
 SELECT p.record,p.record_key,coalesce(a.device_group,'') a_group,coalesce(b.device_group,'') b_group,
 md5(jsonb_build_array(p.record->>'plane',p.record->>'technology',coalesce(a.device_group,''),coalesce(b.device_group,''))::text) cohort
 FROM kickoff.planning_record p
 LEFT JOIN devices a ON a.name=p.record#>>'{item,attributes,endpoint_a_device}'
 LEFT JOIN devices b ON b.name=p.record#>>'{item,attributes,endpoint_b_device}'
 WHERE p.generation_id=$1 AND p.solution_key=$2 AND p.kind='connection'
 AND ($3='' OR p.record->>'plane'=$3)
 AND ($4='' OR concat_ws(' ',p.record->>'endpoint_a',p.record->>'endpoint_b') ILIKE '%'||$4||'%')
)`

func (s *Service) planningConnectionRecords(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	q := r.URL.Query()
	if q.Get("kind") == "connection_group" {
		return s.page(w, r, planningConnectionGroups+` SELECT jsonb_build_object('record_key',cohort,'group_key',cohort,'kind','connection_group','label',a_group||' ↔ '||b_group,'endpoint_a_group',a_group,'endpoint_b_group',b_group,'plane',record->>'plane','technology',record->>'technology','quantity',count(*),'status','planned'),cohort FROM links GROUP BY cohort,a_group,b_group,record->>'plane',record->>'technology' HAVING cohort>$5 ORDER BY cohort LIMIT $6`, id, q.Get("solution"), q.Get("plane"), q.Get("q"))
	}
	return s.page(w, r, planningConnectionGroups+` SELECT record,record_key FROM links WHERE cohort=$5 AND record_key>$6 ORDER BY record_key LIMIT $7`, id, q.Get("solution"), q.Get("plane"), q.Get("q"), q.Get("group"))
}
