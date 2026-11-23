package kickoff

import (
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
	"net/http"
	"strings"
)

const candidateJSON = `jsonb_build_object('model_enrichment',c.model_enrichment,'review_lane',` + reviewLaneSQL + `,'candidate_id',c.candidate_id,'import_id',c.import_id,'source_document_id',c.source_document_id,'revision',c.revision,'review_state',c.review_state,'change_kind',c.change_kind,'content',c.content,'chunk_id',c.chunk_id,'target_ci_id',c.target_ci_id,'target_revision',c.target_revision,'model_revision_id',c.model_revision_id,'diff',c.diff,'choices',c.choices,'result_ci_id',c.result_ci_id,'committed_at',c.committed_at,'semantic_suggestion',c.semantic_suggestion,'risk',c.risk,'rule_results',c.rule_results)`

// Selection and detail pages share predicates; selection never downloads evidence payloads.
const candidateSelectionJSON = `jsonb_build_object('inferences',coalesce(c.content->'attributes'->'inference_proposals','[]'::jsonb),'candidate_id',c.candidate_id,'revision',c.revision,'review_state',c.review_state,'review_lane',` + reviewLaneSQL + `,'change_kind',c.change_kind,'display_name',coalesce(nullif(c.content->'attributes'->>'display_name',''),nullif(c.content->'attributes'->>'serial_number',''),nullif(concat_ws(' ↔ ',c.content->'attributes'->>'endpoint_a',c.content->'attributes'->>'endpoint_b'),''),c.content->'attributes'->'engineering'->>'material.model','—'),'entity_type',coalesce(c.content->>'entity_type',''),'asset_type',coalesce(c.content->'attributes'->>'asset_type',''),'model_name',coalesce(c.content->'attributes'->>'model_name',''),'issue_type',c.issue_type,'committed',c.committed_at IS NOT NULL)`
const candidateFilter = ` FROM kickoff.candidate c` + reviewEndpointJoin + ` WHERE c.import_id=$1 AND c.review_state<>'superseded'
 AND (` + visibleResultSQL + ` OR $3='` + filteredAuxiliaryIssue + `')
 AND ($2='' OR c.review_state=$2) AND ($3='' OR c.issue_type=$3 OR c.import_id::text||':'||c.issue_type=$3 OR (` + reviewGroupSQL + `)=$3 OR (` + reviewIssueSQL + `)=$3
 OR c.candidate_id IN (SELECT m.candidate_id FROM review_decision_members m WHERE m.group_id=$3)
 OR (c.content->>'entity_type'='device' AND c.review_state<>'rejected' AND (` + sourceModelGroupSQL + `)=$3)) AND ($4='' OR (` + reviewLaneSQL + `)=$4)`
const candidatePage = ` AND ($5='' OR c.candidate_id>nullif($5,'')::uuid) ORDER BY c.candidate_id LIMIT $6`
const endpointOwnerSelectionSQL = `WITH owners AS MATERIALIZED (
 SELECT c.* FROM kickoff.candidate c WHERE c.import_id=$1 AND ` + endpointOwnerEligibleSQL + `
 AND ($2='' OR strpos(lower(concat_ws(' ',c.content#>>'{attributes,display_name}',c.content#>>'{attributes,serial_number}',
  c.content#>>'{attributes,model_name}',c.content#>>'{attributes,engineering,device.alias}',c.content#>>'{attributes,rack_name}')),lower($2))>0
  OR c.candidate_id::text=$2 OR c.result_ci_id::text=$2)
 AND ($3='' OR c.candidate_id>nullif($3,'')::uuid) ORDER BY c.candidate_id LIMIT $4
) SELECT ` + candidateSelectionJSON + ` || jsonb_build_object('owner_context',jsonb_strip_nulls(jsonb_build_object(
  'serial_number',nullif(a.attrs->>'serial_number',''),'site',nullif(a.attrs#>>'{engineering,location.site}',''),
  'cage',nullif(a.attrs#>>'{engineering,location.cage}',''),'rack_name',nullif(a.attrs->>'rack_name',''),
  'u_position',a.attrs->>'u_start','sheet',proof.locator->>'sheet','cell_range',proof.locator->>'cell_range'))),c.candidate_id::text
 FROM owners c LEFT JOIN (SELECT NULL::text[] AS names,false AS waiting_on_owner) endpoint_review ON false
 CROSS JOIN LATERAL (SELECT c.content->'attributes' attrs) a
 LEFT JOIN LATERAL (SELECT value->'resolved_locator' locator FROM jsonb_array_elements(c.content->'field_evidence')
   WHERE value->>'field_path'='display_name' LIMIT 1) proof ON true
 ORDER BY c.candidate_id`
const candidateByIDSQL = `WITH review_imports AS (
 SELECT import_id FROM kickoff.candidate
 WHERE candidate_id=$1 AND issue_type='CONNECTION_ENDPOINTS_REQUIRED' AND review_state='needs_input' AND committed_at IS NULL
), ` + sourceEndpointReviewCTE + ` SELECT ` + candidateJSON + ` FROM kickoff.candidate c` + reviewEndpointJoin + ` WHERE c.candidate_id=$1`

func recognitionCandidateFilter(group string) (string, string) {
	switch group {
	case "topology:assembly":
		return reviewImportCTE + " ", ` FROM kickoff.candidate c` + reviewEndpointJoin + `
 WHERE c.import_id=$1 AND ($2='' OR c.review_state=$2) AND $3='topology:assembly'
 AND ($4='' OR (` + reviewLaneSQL + `)=$4) AND ` + topologyAssemblyCandidateSQL
	case "topology:endpoints":
		return reviewImportCTE + " ", ` FROM kickoff.candidate c` + reviewEndpointJoin + `
 WHERE c.import_id=$1 AND ($2='' OR c.review_state=$2) AND $3='topology:endpoints'
 AND ($4='' OR $4='attention') AND ` + topologyUnresolvedEndpointSQL
	case "engineering:gpu", "engineering:infrastructure", "engineering:other":
		return reviewImportCTE + "," + recognitionClassCTE,
			` FROM kickoff.candidate c JOIN recognition_classes rc USING(candidate_id)` + reviewEndpointJoin + `
			   WHERE c.import_id=$1 AND ($2='' OR c.review_state=$2) AND ('engineering:'||rc.class)=$3 AND ($4='' OR rc.lane=$4)`
	}
	if strings.Contains(group, ":"+missingSourceEndpointGroup+":") || strings.Contains(group, ":SOURCE_PORT_MULTIPLE_PEERS:") || strings.Contains(group, ":unmapped-region:") {
		return reviewImportCTE + " ", ` FROM kickoff.candidate c` + reviewEndpointJoin + `
 WHERE c.import_id=$1 AND ($2='' OR c.review_state=$2)
 AND c.candidate_id IN (SELECT m.candidate_id FROM review_decision_members m WHERE m.group_id=$3)
 AND ($4='' OR (` + reviewLaneSQL + `)=$4)`
	}
	return reviewImportCTE + " ", candidateFilter
}

func (s *Service) importCollection(w http.ResponseWriter, r *http.Request) error {
	id, _, _, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.import.read")
	if e != nil {
		return e
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/files"):
		return s.page(w, r, `SELECT `+fileJSON+` || jsonb_build_object('parse_state',CASE i.state WHEN 'pending' THEN 'not_started' WHEN 'processing' THEN 'processing' WHEN 'succeeded' THEN 'completed' ELSE 'failed' END,'failure',i.failure),f.source_document_id::text FROM kickoff.source_document f JOIN kickoff.import_file i USING(source_document_id) WHERE i.import_id=$1 AND ($2='' OR f.source_document_id::text>$2) ORDER BY f.source_document_id LIMIT $3`, id)
	case strings.HasSuffix(r.URL.Path, "/chunks"):
		return s.page(w, r, `SELECT jsonb_build_object('chunk_id',chunk_id,'import_id',import_id,'source_document_id',source_document_id,'stage',stage,'state',state,'attempt',attempt,'row_start',row_start,'row_count',row_count,'checkpoint_revision',checkpoint_revision,'ready_for_commit',(commit_state IN('pending','failed') AND EXISTS(SELECT 1 FROM kickoff.candidate c WHERE c.chunk_id=kickoff.chunk_run.chunk_id AND c.review_state='accepted' AND c.committed_at IS NULL)),'commit_state',commit_state,'commit_failure',commit_failure,'change_set_id',change_set_id,'failure',failure,'counts',jsonb_build_object('total',row_count,'processed',row_count,'created',(SELECT count(*) FROM kickoff.candidate c WHERE c.chunk_id=kickoff.chunk_run.chunk_id AND c.committed_at IS NOT NULL AND change_kind='create'),'enriched',(SELECT count(*) FROM kickoff.candidate c WHERE c.chunk_id=kickoff.chunk_run.chunk_id AND c.committed_at IS NOT NULL AND change_kind='enrich'),'updated',(SELECT count(*) FROM kickoff.candidate c WHERE c.chunk_id=kickoff.chunk_run.chunk_id AND c.committed_at IS NOT NULL AND change_kind='update'),'conflicting',0,'unresolved',0,'failed',CASE WHEN commit_state='failed' THEN row_count ELSE 0 END,'skipped',(SELECT count(*) FROM kickoff.candidate c WHERE c.chunk_id=kickoff.chunk_run.chunk_id AND review_state='rejected'),'committed',(SELECT count(*) FROM kickoff.candidate c WHERE c.chunk_id=kickoff.chunk_run.chunk_id AND c.committed_at IS NOT NULL))),chunk_id::text FROM kickoff.chunk_run WHERE import_id=$1 AND ($2='' OR chunk_id::text>$2) ORDER BY chunk_id LIMIT $3`, id)
	case strings.HasSuffix(r.URL.Path, "/sections"):
		return s.page(w, r, `SELECT to_jsonb(s),s.section_id::text FROM kickoff.section s WHERE import_id=$1 AND ($2='' OR section_id::text>$2) ORDER BY section_id LIMIT $3`, id)
	default:
		projection := candidateJSON
		if strings.HasSuffix(r.URL.Path, "/candidate-selection") {
			if r.URL.Query().Has("owner_query") {
				return s.page(w, r, endpointOwnerSelectionSQL, id, strings.TrimSpace(r.URL.Query().Get("owner_query")))
			}
			projection = candidateSelectionJSON
		}
		group := r.URL.Query().Get("issue_group_id")
		prefix, filter := recognitionCandidateFilter(group)
		return s.page(w, r, prefix+`SELECT `+projection+`,c.candidate_id::text`+filter+candidatePage, id, r.URL.Query().Get("review_state"), group, r.URL.Query().Get("review_lane"))
	}
}
func (s *Service) childScope(r *http.Request, table, col, path string) (uuid.UUID, error) {
	id, e := iam.ID(r, path)
	if e != nil {
		return id, e
	}
	var p uuid.UUID
	var d *uuid.UUID
	var origin string
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT j.project_id,j.deployment_id,j.origin_mode FROM kickoff.`+table+` c JOIN kickoff.import_job j USING(import_id) WHERE c.`+col+`=$1 AND j.tenant_id=$2`, id, iam.Current(r).TenantID).Scan(&p, &d, &origin)
	if e != nil {
		return id, iam.Missing
	}
	setImportOrigin(r, origin)
	return id, s.scope(r, s.IAM.Pool, p, d, "kickoff.review.read")
}
func (s *Service) candidate(w http.ResponseWriter, r *http.Request) error {
	id, e := s.childScope(r, "candidate", "candidate_id", "candidateId")
	if e != nil {
		return e
	}
	return s.one(w, r, candidateByIDSQL, id)
}
func (s *Service) evidence(w http.ResponseWriter, r *http.Request) error {
	id, e := s.childScope(r, "evidence", "evidence_id", "evidenceId")
	if e != nil {
		return e
	}
	return s.one(w, r, `SELECT jsonb_build_object('evidence_id',e.evidence_id,'scope',jsonb_build_object('project_id',j.project_id,'deployment_id',j.deployment_id),'source_document_id',e.source_document_id,'locator',e.locator,'raw_value',e.raw_value,'normalized_value',e.normalized_value,'normalization_rule_revision',e.normalization_rule_revision) FROM kickoff.evidence e JOIN kickoff.import_job j USING(import_id) WHERE evidence_id=$1`, id)
}
func (s *Service) reviewQueues(w http.ResponseWriter, r *http.Request) error {
	p, d, e := queryScope(r)
	if e != nil {
		return e
	}
	if e = s.scope(r, s.IAM.Pool, p, d, "kickoff.review.read"); e != nil {
		return e
	}

	var id *uuid.UUID
	if raw := r.URL.Query().Get("import_id"); raw != "" {
		v, err := uuid.Parse(raw)
		if err != nil {
			return iam.Invalid
		}
		id = &v
		var yes bool
		if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.import_job WHERE import_id=$1 AND project_id=$2 AND tenant_id=$3 AND ($4::uuid IS NULL OR deployment_id=$4))`, id, p, iam.Current(r).TenantID, d).Scan(&yes); e != nil {
			return e
		}
		if !yes {
			return iam.Missing
		}
	}

	if r.URL.Query().Get("group_by") == "source_model" {
		return s.page(w, r, `WITH grouped AS (
        SELECT `+sourceModelGroupSQL+` group_id,c.import_id,`+sourceModelSubjectSQL+` subject_label,coalesce(min(c.content->'attributes'->>'asset_type'),'') asset_type,coalesce(min(c.content->'attributes'->>'model_name'),'') source_model_name,coalesce(min(c.content->'attributes'->>'manufacturer'),'') manufacturer,count(*) n,array_agg(candidate_id ORDER BY candidate_id) members,count(*) FILTER(WHERE c.committed_at IS NULL AND c.review_state IN('suggested','needs_input')) editable_count,
        count(coalesce(c.model_revision_id::text,nullif(c.model_enrichment#>>'{model_revision,model_revision_id}',''))) matched,
        count(*) FILTER(WHERE coalesce(c.model_revision_id::text,nullif(c.model_enrichment#>>'{model_revision,model_revision_id}','')) IS NULL) unmatched
        FROM kickoff.candidate c JOIN kickoff.import_job j USING(import_id)
        WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3) AND ($4::uuid IS NULL OR c.import_id=$4)
        AND c.review_state NOT IN('superseded','rejected') AND c.content->>'entity_type'='device'
        AND NOT (c.content->'attributes' @> '{"source_nvl72_member":true}')
        GROUP BY 1,2,3), paged AS MATERIALIZED (
          SELECT * FROM grouped WHERE ($5='' OR group_id>$5) ORDER BY group_id LIMIT $6)
        SELECT jsonb_build_object('group_id',g.group_id,'import_id',g.import_id,'asset_type',g.asset_type,'source_model_name',g.source_model_name,'manufacturer',g.manufacturer,'editable_count',g.editable_count,'model_matched',g.matched,'model_unmatched',g.unmatched,'matched_models',COALESCE(models.items,'[]'),'issue_type','source_model','review_lane','reference','subject_label',g.subject_label,'severity','info','count',g.n,'affected_scenarios','["topology","fabric","provisioning"]'::jsonb,'sample_candidate_ids',g.members[1:5],'allowed_actions','["resolve"]'::jsonb,'model_task',mt.task,'operation_active',EXISTS(SELECT 1 FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id WHERE t.import_id=g.import_id AND (`+reviewTaskStateSQL+`) IN('preparing','ready','running','frozen','committing')
          AND (t.action IS DISTINCT FROM 'match_models' OR EXISTS(
            SELECT 1 FROM kickoff.review_task_item i
            WHERE i.task_id=t.task_id AND i.candidate_id=ANY(g.members))))),g.group_id
        FROM paged g LEFT JOIN LATERAL (
          SELECT jsonb_agg(jsonb_build_object('model_revision_id',m.id,'label',m.label,'count',m.n) ORDER BY m.label,m.id) items
          FROM(
            SELECT r.id,COALESCE(max(choice.value->>'display_name'),max(NULLIF(c.model_enrichment#>>'{model_revision,revision_label}','')),'') label,count(*) n
            FROM kickoff.candidate c
            CROSS JOIN LATERAL (SELECT COALESCE(c.model_revision_id::text,NULLIF(c.model_enrichment#>>'{model_revision,model_revision_id}','')) id) r
            LEFT JOIN LATERAL (SELECT value FROM jsonb_array_elements(c.choices) WHERE value->>'kind'='model_revision' AND value->>'id'=r.id LIMIT 1) choice ON true
            WHERE c.candidate_id=ANY(g.members) AND r.id IS NOT NULL GROUP BY r.id
          ) m
        ) models ON true LEFT JOIN LATERAL (
          SELECT `+modelMatchingTaskJSON+` task FROM kickoff.review_task t JOIN kickoff.job w ON w.job_id=t.worker_job_id
          WHERE t.import_id=g.import_id AND t.action='match_models' AND w.payload->>'model_group_id'=g.group_id ORDER BY t.task_id DESC LIMIT 1
        ) mt ON true ORDER BY g.group_id`, iam.Current(r).TenantID, p, d, id)
	}
	const groupsSQL = `WITH review_imports AS (
 SELECT j.import_id FROM kickoff.import_job j WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3) AND ($4::uuid IS NULL OR j.import_id=$4)
), ` + sourceEndpointReviewCTE + `, review_rows AS MATERIALIZED (
 SELECT c.candidate_id,c.import_id,c.review_state,` + reviewIssueSQL + ` issue_type,
 coalesce(membership.lane,(` + reviewLaneSQL + `)) review_lane,
 coalesce(membership.subject,` + reviewSubjectSQL + `) subject_label,
 membership.group_id,concat_ws(' · ',f.filename,membership.context) source_context
 FROM kickoff.candidate c JOIN review_imports USING(import_id)` + reviewEndpointJoin + reviewMembershipJoin + `
 LEFT JOIN kickoff.source_document f ON f.source_document_id=c.source_document_id
 WHERE c.review_state IN('needs_input','suggested') AND ` + visibleResultSQL + `
  AND ($5 NOT IN ('attention','processing') OR c.review_state='needs_input')
  AND (membership.lane IS NULL OR $5='' OR membership.lane=$5)
), grouped AS (
 SELECT coalesce(group_id,import_id::text||':'||issue_type||':'||review_lane||':'||md5(subject_label)) group_id,
 import_id,issue_type,review_lane,min(subject_label) subject_label,count(*) n,
 (array_agg(candidate_id ORDER BY candidate_id))[1:5] samples,bool_and(review_state='suggested') ready,
 min(source_context) source_context
 FROM review_rows WHERE ($5='' OR review_lane=$5)
 GROUP BY 1,2,3,4)
 SELECT jsonb_build_object('group_id',group_id,'import_id',import_id,'issue_type',issue_type,'review_lane',review_lane,'subject_label',subject_label,'source_context',source_context,'severity',CASE WHEN review_lane='attention' THEN 'warning' ELSE 'info' END,'count',n,'affected_scenarios','["topology","fabric","provisioning"]'::jsonb,'sample_candidate_ids',samples,'allowed_actions',CASE WHEN ready THEN '["accept","reject","resolve"]'::jsonb ELSE '["reject","resolve","defer"]'::jsonb END),group_id
 FROM grouped WHERE ($5='' OR review_lane=$5) AND ($6='' OR group_id=$6)
 AND ($7='' OR strpos(lower(concat_ws(' ',subject_label,source_context,issue_type)),lower($7))>0)
 AND ($8='' OR group_id>$8) ORDER BY group_id LIMIT $9`
	return s.page(w, r, groupsSQL, iam.Current(r).TenantID, p, d, id, r.URL.Query().Get("review_lane"), r.URL.Query().Get("group_id"), strings.TrimSpace(r.URL.Query().Get("q")))
}

const mappingJSON = `jsonb_strip_nulls(jsonb_build_object('profile_id',p.profile_id,'project_id',p.project_id,'display_name',p.display_name,'revision',m.revision,'mapping_revision_id',m.mapping_revision_id,'intent',m.intent,'fields',m.fields,'source_region',m.source_region,'created_at',m.created_at))`

func (s *Service) checkMappings(r *http.Request, tx pgx.Tx, p uuid.UUID, ids []uuid.UUID) error {
	for _, id := range ids {
		var yes bool
		e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.mapping_revision m JOIN kickoff.mapping_profile p USING(profile_id) WHERE mapping_revision_id=$1 AND p.project_id=$2 AND p.tenant_id=$3)`, id, p, iam.Current(r).TenantID).Scan(&yes)
		if e != nil {
			return e
		}
		if !yes {
			return iam.Missing
		}
	}
	return nil
}
func (s *Service) mappings(w http.ResponseWriter, r *http.Request) error {
	p, d, e := queryScope(r)
	if e != nil {
		return e
	}
	if e = s.scope(r, s.IAM.Pool, p, d, "kickoff.import.read"); e != nil {
		return e
	}
	return s.page(w, r, `SELECT `+mappingJSON+`,p.profile_id::text FROM kickoff.mapping_profile p JOIN kickoff.mapping_revision m ON m.profile_id=p.profile_id AND m.revision=p.revision WHERE p.project_id=$1 AND p.tenant_id=$2 AND ($3='' OR p.profile_id::text>$3) ORDER BY p.profile_id LIMIT $4`, p, iam.Current(r).TenantID)
}
func (s *Service) mappingScope(r *http.Request, permission string) (uuid.UUID, uuid.UUID, error) {
	id, e := iam.ID(r, "profileId")
	if e != nil {
		return id, uuid.Nil, e
	}
	var p uuid.UUID
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT project_id FROM kickoff.mapping_profile WHERE profile_id=$1 AND tenant_id=$2`, id, iam.Current(r).TenantID).Scan(&p)
	if e != nil {
		return id, p, iam.Missing
	}
	return id, p, s.scope(r, s.IAM.Pool, p, nil, permission)
}
func (s *Service) getMapping(w http.ResponseWriter, r *http.Request) error {
	id, _, e := s.mappingScope(r, "kickoff.import.read")
	if e != nil {
		return e
	}
	if raw := r.PathValue("revisionId"); raw != "" {
		rev, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		return s.one(w, r, `SELECT `+mappingJSON+` FROM kickoff.mapping_profile p JOIN kickoff.mapping_revision m USING(profile_id) WHERE p.profile_id=$1 AND m.mapping_revision_id=$2`, id, rev)
	}
	return s.one(w, r, `SELECT `+mappingJSON+` FROM kickoff.mapping_profile p JOIN kickoff.mapping_revision m ON p.profile_id=m.profile_id AND p.revision=m.revision WHERE p.profile_id=$1`, id)
}
func (s *Service) mappingHistory(w http.ResponseWriter, r *http.Request) error {
	id, _, e := s.mappingScope(r, "kickoff.import.read")
	if e != nil {
		return e
	}
	return s.page(w, r, `SELECT `+mappingJSON+`,m.mapping_revision_id::text FROM kickoff.mapping_profile p JOIN kickoff.mapping_revision m USING(profile_id) WHERE p.profile_id=$1 AND ($2='' OR m.mapping_revision_id::text>$2) ORDER BY m.mapping_revision_id LIMIT $3`, id)
}
func (s *Service) saveMapping(w http.ResponseWriter, r *http.Request) error {
	var in c.KickoffMappingCreate
	var expected int64
	var pid uuid.UUID
	reason := "Initial mapping"
	if r.PathValue("profileId") != "" {
		var e error
		pid, in.ProjectId, e = s.mappingScope(r, "kickoff.import.create")
		if e != nil {
			return e
		}
		var v c.KickoffMappingRevisionCreate
		if e = iam.Decode(r, &v); e != nil {
			return e
		}
		in.Fields = v.Fields
		in.SourceRegion = v.SourceRegion
		in.Intent = v.Intent
		expected = v.ExpectedRevision
		reason = v.Reason
	} else {
		if e := iam.Decode(r, &in); e != nil {
			return e
		}
		if strings.TrimSpace(in.DisplayName) == "" {
			return iam.Invalid
		}
	}
	if e := s.scope(r, s.IAM.Pool, in.ProjectId, nil, "kickoff.import.create"); e != nil {
		return e
	}
	if len(in.Fields) == 0 || len(in.Fields) > 200 || !in.Intent.Valid() {
		return iam.Invalid
	}
	if in.SourceRegion != nil {
		region := in.SourceRegion
		if region.HeaderStart < 1 || region.HeaderEnd < region.HeaderStart || region.DataStart <= region.HeaderEnd || region.DataEnd < region.DataStart || region.DataEnd > 100001 || region.ColumnStart < 1 || region.ColumnEnd < region.ColumnStart || region.ColumnEnd > 200 {
			return iam.Invalid
		}
		var sourceProject uuid.UUID
		if e := s.IAM.Pool.QueryRow(r.Context(), `SELECT project_id FROM kickoff.source_document WHERE source_document_id=$1 AND tenant_id=$2`, region.SourceDocumentId, iam.Current(r).TenantID).Scan(&sourceProject); e != nil || sourceProject != in.ProjectId {
			return iam.Missing
		}
	}
	seen := map[string]bool{}
	for _, f := range in.Fields {
		if (!allowedField(f.TargetFieldPath) && f.TargetFieldPath != "_ignore") || f.SourceColumn == "" || seen[f.SourceColumn] || !f.Normalizer.Valid() {
			return iam.Invalid
		}
		seen[f.SourceColumn] = true
		if f.Normalizer == "unit" && (f.SourceUnit == nil || f.TargetUnit == nil) {
			return iam.Invalid
		}
	}
	id, e := s.write(r, "mapping", map[string]any{"profile": pid, "input": in, "expected": expected, "reason": reason}, func(tx pgx.Tx) (uuid.UUID, error) {
		if e := s.scope(r, tx, in.ProjectId, nil, "kickoff.import.create"); e != nil {
			return uuid.Nil, e
		}
		rev := int64(1)
		if pid == uuid.Nil {
			pid = uuid.New()
			if _, e := tx.Exec(r.Context(), `INSERT INTO kickoff.mapping_profile(profile_id,tenant_id,project_id,display_name,created_by) VALUES($1,$2,$3,$4,$5)`, pid, iam.Current(r).TenantID, in.ProjectId, in.DisplayName, iam.Current(r).UserID); e != nil {
				return uuid.Nil, e
			}
		} else {
			if e := tx.QueryRow(r.Context(), `SELECT revision FROM kickoff.mapping_profile WHERE profile_id=$1 FOR UPDATE`, pid).Scan(&rev); e != nil {
				return uuid.Nil, e
			}
			if rev != expected {
				return uuid.Nil, iam.Conflict
			}
			rev++
			if _, e := tx.Exec(r.Context(), `UPDATE kickoff.mapping_profile SET revision=$2 WHERE profile_id=$1`, pid, rev); e != nil {
				return uuid.Nil, e
			}
		}
		id := uuid.New()
		_, e := tx.Exec(r.Context(), `INSERT INTO kickoff.mapping_revision(mapping_revision_id,profile_id,revision,intent,fields,reason,source_region) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, pid, rev, in.Intent, marsh(in.Fields), reason, in.SourceRegion)
		return id, e
	})
	if e != nil {
		return e
	}
	return s.one(w, r, `SELECT `+mappingJSON+` FROM kickoff.mapping_profile p JOIN kickoff.mapping_revision m USING(profile_id) WHERE mapping_revision_id=$1`, id)
}
