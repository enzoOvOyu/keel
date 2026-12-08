package kickoff

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/kickoffclient"
)

type planningCohort struct{ plane, technology, aGroup, bGroup string }

type planningConnectionGroups struct {
	devices map[string]string
	keys    map[planningCohort]string
}

func (groups planningConnectionGroups) connection(record c.KickoffPlanningRecord) planningCohort {
	var a, b string
	if record.Item != nil {
		a = groups.devices[deref(record.Item.Attributes.EndpointADevice)]
		b = groups.devices[deref(record.Item.Attributes.EndpointBDevice)]
	} else if record.ReferenceCircuit != nil {
		a = groups.devices[record.ReferenceCircuit.DeviceA]
		b = groups.devices[record.ReferenceCircuit.DeviceB]
	}
	return planningCohort{deref(record.Plane), deref(record.Technology), a, b}
}

func indexPlanningConnectionGroups(records []c.KickoffPlanningRecord) planningConnectionGroups {
	groups := planningConnectionGroups{devices: map[string]string{}, keys: map[planningCohort]string{}}
	for _, record := range records {
		if record.Kind == "device" {
			groups.devices[record.Label] = deref(record.GroupKey)
		}
	}
	return groups
}

// 按固定方案的设备归属生成分组键，成员查询直接走索引分页。
func preparePlanningCohorts(ctx context.Context, tx pgx.Tx, records []c.KickoffPlanningRecord) (planningConnectionGroups, error) {
	groups := indexPlanningConnectionGroups(records)
	var planes, technologies, source, target []string
	for _, record := range records {
		if record.Kind != "connection" {
			continue
		}
		dim := groups.connection(record)
		if _, seen := groups.keys[dim]; seen {
			continue
		}
		groups.keys[dim] = ""
		planes = append(planes, dim.plane)
		technologies = append(technologies, dim.technology)
		source = append(source, dim.aGroup)
		target = append(target, dim.bGroup)
	}
	if len(planes) == 0 {
		return groups, nil
	}
	rows, err := tx.Query(ctx, `SELECT plane,technology,a,b,md5(jsonb_build_array(plane,technology,a,b)::text)
		FROM unnest($1::text[],$2::text[],$3::text[],$4::text[]) AS dim(plane,technology,a,b)`,
		planes, technologies, source, target)
	if err != nil {
		return groups, err
	}
	defer rows.Close()
	for rows.Next() {
		var d planningCohort
		var key string
		if err := rows.Scan(&d.plane, &d.technology, &d.aGroup, &d.bGroup, &key); err != nil {
			return groups, err
		}
		groups.keys[d] = key
	}
	return groups, rows.Err()
}

const planningConnectionOverview = `WITH matching AS (
 SELECT m.group_key, min(m.record_key) AS sample_key, count(*) AS members
 FROM kickoff.planning_connection_cohort m
 LEFT JOIN kickoff.planning_record p
 ON (p.generation_id,p.solution_key,p.record_key)=(m.generation_id,m.solution_key,m.record_key) AND ($3<>'' OR $4<>'')
 WHERE m.generation_id=$1 AND m.solution_key=$2 AND m.group_key>$5
 AND ($3='' OR p.record->>'plane'=$3)
 AND ($4='' OR concat_ws(' ',p.record->>'endpoint_a',p.record->>'endpoint_b') ILIKE '%'||$4||'%')
 GROUP BY m.group_key ORDER BY m.group_key LIMIT $6
), devices AS MATERIALIZED (
 SELECT record->>'label' name,group_key FROM kickoff.planning_record
 WHERE generation_id=$1 AND solution_key=$2 AND kind='device'
), groups AS (
 SELECT m.group_key,p.record,m.members,coalesce(a.group_key,'') a_group,coalesce(b.group_key,'') b_group
 FROM matching m
 JOIN kickoff.planning_record p ON p.generation_id=$1 AND p.solution_key=$2 AND p.record_key=m.sample_key
 LEFT JOIN devices a ON a.name=coalesce(p.record#>>'{item,attributes,endpoint_a_device}',p.record#>>'{reference_circuit,device_a}')
 LEFT JOIN devices b ON b.name=coalesce(p.record#>>'{item,attributes,endpoint_b_device}',p.record#>>'{reference_circuit,device_b}')
)
SELECT jsonb_build_object('record_key',group_key,'group_key',group_key,'kind','connection_group',
 'label',a_group||' ↔ '||b_group,'endpoint_a_group',a_group,'endpoint_b_group',b_group,
 'plane',record->>'plane','technology',record->>'technology','quantity',members,'status','planned'),
 group_key FROM groups ORDER BY group_key`

const planningConnectionMembers = `SELECT p.record,m.record_key
 FROM kickoff.planning_connection_cohort m JOIN kickoff.planning_record p USING(generation_id,solution_key,record_key)
 WHERE m.generation_id=$1 AND m.solution_key=$2 AND m.group_key=$5
 AND ($3='' OR p.record->>'plane'=$3)
 AND ($4='' OR concat_ws(' ',p.record->>'endpoint_a',p.record->>'endpoint_b') ILIKE '%'||$4||'%')
 AND m.record_key>$6 ORDER BY m.record_key LIMIT $7`

// 旧批次复用固定方案的设备映射，不回写历史。概览只排序分组标量，避免将设备映射和端接正文带入大排序。
const legacyConnectionDeviceIndex = `WITH device_index AS MATERIALIZED (
 SELECT coalesce(jsonb_object_agg(record->>'label',group_key),'{}'::jsonb) AS groups
 FROM kickoff.planning_record WHERE generation_id=$1 AND solution_key=$2 AND kind='device'
 AND record->>'label' IS NOT NULL
)`

const legacyConnectionDimensions = `coalesce(d.groups->>coalesce(p.record#>>'{item,attributes,endpoint_a_device}',p.record#>>'{reference_circuit,device_a}'),'') a_group,
  coalesce(d.groups->>coalesce(p.record#>>'{item,attributes,endpoint_b_device}',p.record#>>'{reference_circuit,device_b}'),'') b_group,
  p.record->>'plane' AS plane,p.record->>'technology' AS technology
 FROM kickoff.planning_record p CROSS JOIN device_index d
 WHERE p.generation_id=$1 AND p.solution_key=$2 AND p.kind='connection'
 AND ($3='' OR p.record->>'plane'=$3)
 AND ($4='' OR concat_ws(' ',p.record->>'endpoint_a',p.record->>'endpoint_b') ILIKE '%'||$4||'%')`

const planningLegacyConnectionOverview = legacyConnectionDeviceIndex + `, mapped AS MATERIALIZED (
 SELECT ` + legacyConnectionDimensions + `
), grouped AS (
 SELECT md5(jsonb_build_array(plane,technology,a_group,b_group)::text) AS cohort,
  a_group,b_group,plane,technology,count(*) AS members
 FROM mapped GROUP BY a_group,b_group,plane,technology
)
SELECT jsonb_build_object('record_key',cohort,'group_key',cohort,'kind','connection_group',
 'label',a_group||' ↔ '||b_group,'endpoint_a_group',a_group,'endpoint_b_group',b_group,
 'plane',plane,'technology',technology,'quantity',members,'status','planned'),cohort
 FROM grouped WHERE cohort>$5 ORDER BY cohort LIMIT $6`

const planningLegacyConnectionMembers = legacyConnectionDeviceIndex + `, mapped AS (
 SELECT p.record,p.record_key,` + legacyConnectionDimensions + `
)
SELECT record,record_key FROM mapped
 WHERE md5(jsonb_build_array(plane,technology,a_group,b_group)::text)=$5
 AND record_key>$6 ORDER BY record_key LIMIT $7`

func (s *Service) planningConnectionRecords(w http.ResponseWriter, r *http.Request, id uuid.UUID) error {
	q := r.URL.Query()
	solution := q.Get("solution")
	var indexed bool
	err := s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(
		SELECT 1 FROM kickoff.planning_connection_cohort WHERE generation_id=$1 AND solution_key=$2
	)`, id, solution).Scan(&indexed)
	if err != nil {
		return err
	}
	if q.Get("kind") == "connection_group" {
		query := planningConnectionOverview
		if !indexed {
			query = planningLegacyConnectionOverview
		}
		return s.page(w, r, query, id, solution, q.Get("plane"), q.Get("q"))
	}
	query := planningConnectionMembers
	if !indexed {
		query = planningLegacyConnectionMembers
	}
	return s.page(w, r, query, id, solution, q.Get("plane"), q.Get("q"), q.Get("group"))
}
