package cmdb

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

const producerJSON = `jsonb_build_object('producer_id',producer_id,'actor_id',actor_id,'project_id',project_id,'deployment_id',deployment_id,'source_system',source_system,'collector_id',collector_id,'field_paths',field_paths,'approved_evidence_refs',approved_evidence_refs,'enabled',enabled)`

func (s *Service) registerManualProducer(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbManualProducerCreate
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.CollectorId) == "" || len(in.ApprovedEvidenceRefs) == 0 || len(in.ApprovedEvidenceRefs) > 100 {
		return iam.Invalid
	}
	for _, v := range in.ApprovedEvidenceRefs {
		if strings.TrimSpace(v) == "" {
			return iam.Invalid
		}
	}
	fields := []string{"hardware.inventory"}
	if in.FieldPaths != nil {
		if len(*in.FieldPaths) < 1 || len(*in.FieldPaths) > 4 {
			return iam.Invalid
		}
		fields = []string{}
		for _, field := range *in.FieldPaths {
			if field != "hardware.inventory" && field != "gpu.mig_hierarchy" && field != "topology.relationship" && field != "identity.external_ref" {
				return iam.Invalid
			}
			if !slices.Contains(fields, string(field)) {
				fields = append(fields, string(field))
			}
		}
		if len(fields) == 0 {
			return iam.Invalid
		}
	}
	auth := func(tx pgx.Tx, _ uuid.UUID) error {
		return s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), in.ProjectId, in.DeploymentId, "cmdb.sources.manage", true)
	}
	result, e := s.command(r, "cmdb.observation-producers.register", in, auth, func(tx pgx.Tx) (commandResult, error) {
		if e := auth(tx, uuid.Nil); e != nil {
			return commandResult{}, e
		}
		id := uuid.New()
		var raw []byte
		e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.observation_producer(producer_id,tenant_id,actor_id,project_id,deployment_id,source_system,collector_id,field_paths,approved_evidence_refs) VALUES($1,$2,$3,$4,$5,'manual',$6,$8,$7) RETURNING jsonb_build_object('data',`+producerJSON+`)`, id, iam.Current(r).TenantID, iam.Current(r).UserID, in.ProjectId, in.DeploymentId, strings.TrimSpace(in.CollectorId), in.ApprovedEvidenceRefs, fields).Scan(&raw)
		return commandResult{ID: id, Status: 200, Body: raw}, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}
func (s *Service) listProducers(w http.ResponseWriter, r *http.Request) error {
	project, e := uuid.Parse(r.URL.Query().Get("project_id"))
	if e != nil {
		return iam.Invalid
	}
	var deployment *uuid.UUID
	if v := r.URL.Query().Get("deployment_id"); v != "" {
		id, e := uuid.Parse(v)
		if e != nil {
			return iam.Invalid
		}
		deployment = &id
	}
	if e = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, iam.Current(r), project, deployment, "cmdb.assets.read", false); e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "producers:"+project.String()+":"+r.URL.Query().Get("deployment_id"))
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+producerJSON+` FROM cmdb.observation_producer WHERE tenant_id=$1 AND actor_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4 AND producer_id>$5 ORDER BY producer_id LIMIT $6`, iam.Current(r).TenantID, iam.Current(r).UserID, project, deployment, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbObservationProducerPage{Items: []contract.CmdbObservationProducer{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var v contract.CmdbObservationProducer
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, "", out.Items[len(out.Items)-1].ProducerId)
	}
	iam.JSON(w, 200, out)
	return nil
}

const observationProvenance = `jsonb_build_object('source_system',p.source_system,'source_revision_id',b.source_revision_id,'collector_id',p.collector_id,'collector_version',b.collector_version,'evidence_ref',o.assertion->>'evidence_ref','observed_at',o.observed_at,'received_at',o.received_at,'authority_policy_revision',b.authority_policy_revision)`
const observationJSON = `jsonb_build_object('inventory',CASE WHEN o.value_state='VALUE' AND o.field_path='hardware.inventory' THEN o.assertion->'value' END,'observation_id',o.observation_id,'assertion',o.assertion,'provenance',` + observationProvenance + `,'status',o.status,'error_code',o.error_code,'resolution',CASE WHEN d.decision='reject_candidate' OR mg.decision='rejected' OR rr.decision='rejected' THEN 'rejected' WHEN d.decision IS NOT NULL OR mg.decision='accepted' OR rr.decision='accepted' THEN 'resolved' ELSE 'pending' END,'conflict_id',ic.candidate_id,'resolved_ci_id',d.target_ci_id,'review_reason',coalesce(d.reason,mg.reason,rr.reason))`
const observationJoins = ` FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) JOIN cmdb.observation_producer p USING(producer_id) LEFT JOIN cmdb.identity_candidate ic ON ic.candidate_id=o.observation_id LEFT JOIN cmdb.identity_decision d ON d.observation_id=o.observation_id LEFT JOIN cmdb.mig_review mg ON mg.observation_id=o.observation_id LEFT JOIN cmdb.relation_review rr ON rr.observation_id=o.observation_id `

func (s *Service) listAssetObservations(w http.ResponseWriter, r *http.Request) error {
	out, err := s.observationPage(r, s.IAM.Pool)
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) observationPage(r *http.Request, db database.DBTX) (out contract.CmdbAssetObservationPage, err error) {
	asset, e := nonzeroID(r, "assetId")
	if e != nil {
		return out, e
	}
	if _, e = s.authorize(r, db, asset, "cmdb.assets.read"); e != nil {
		return out, e
	}
	field := r.URL.Query().Get("field_path")
	if field == "" {
		field = "hardware.inventory"
	}
	if field != "all" && !contract.CmdbObservationField(field).Valid() {
		return out, iam.Invalid
	}
	cursor, binding, limit, e := catalogCursor(r, "observations:"+asset.String()+":"+field+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return out, e
	}
	_, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return out, e
	}
	rows, e := db.Query(r.Context(), `SELECT `+observationJSON+observationJoins+` WHERE o.tenant_id=$1 AND ($5='all' OR o.field_path=$5) AND (o.assertion->'value'->>'parent_ci_id'=$2 OR o.ci_id::text=$2 OR EXISTS(SELECT 1 FROM cmdb.hardware_component_period hp WHERE hp.tenant_id=o.tenant_id AND hp.ci_id=o.ci_id AND hp.root_asset_id::text=$2 AND hp.recorded_to IS NULL AND tstzrange(hp.valid_from,hp.valid_to,'[)') @> now())) AND o.received_at<=$6 AND o.observation_id>$3 ORDER BY o.observation_id LIMIT $4`, iam.Current(r).TenantID, asset.String(), cursor.ID, limit+1, field, known)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	out = contract.CmdbAssetObservationPage{Items: []contract.CmdbAssetObservation{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var v contract.CmdbAssetObservation
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(known, known), out.Items[len(out.Items)-1].ObservationId)
	}
	return out, nil
}

type inventoryReview struct {
	Item             contract.CmdbObservationItem
	Inventory        contract.CmdbInventoryObservation
	AssetIdentity    *contract.CmdbIdentityKey
	Provenance       contract.CmdbProvenanceRef
	Project          uuid.UUID
	Deployment       *uuid.UUID
	Source           contract.CmdbObservationSource
	Collector        string
	Status, Decision string
	Target           *uuid.UUID
	Received         time.Time
}

func (s *Service) loadInventoryReview(r *http.Request, db database.DBTX, id uuid.UUID, permission string) (inventoryReview, error) {
	var v inventoryReview
	var assertion, provenance []byte
	e := db.QueryRow(r.Context(), `SELECT o.assertion,`+observationProvenance+`,p.project_id,p.deployment_id,p.source_system,p.collector_id,o.status,coalesce(d.decision,''),d.target_ci_id,o.received_at`+observationJoins+` WHERE o.tenant_id=$1 AND o.observation_id=$2 AND o.field_path IN('hardware.inventory','identity.external_ref') AND o.value_state='VALUE'`, iam.Current(r).TenantID, id).Scan(&assertion, &provenance, &v.Project, &v.Deployment, &v.Source, &v.Collector, &v.Status, &v.Decision, &v.Target, &v.Received)
	if e == pgx.ErrNoRows {
		return v, iam.Missing
	}
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(assertion, &v.Item); e != nil {
		return v, e
	}
	if e = json.Unmarshal(provenance, &v.Provenance); e != nil {
		return v, e
	}
	raw, _ := json.Marshal(v.Item.Value)
	if v.Item.FieldPath == "identity.external_ref" {
		var key contract.CmdbIdentityKey
		if e = json.Unmarshal(raw, &key); e != nil {
			return v, e
		}
		v.AssetIdentity = &key
		v.Inventory.ParentCiId = v.Item.CiId
		v.Inventory.ExternalRefs = []contract.CmdbIdentityKey{key}
	} else if e = json.Unmarshal(raw, &v.Inventory); e != nil {
		return v, e
	}
	if _, e = s.authorize(r, db, v.Inventory.ParentCiId, permission); e != nil {
		return v, e
	}
	if e = s.Projects.CheckEngineeringScope(r.Context(), db, iam.Current(r), v.Project, v.Deployment, permission, permission != "cmdb.assets.read"); e != nil {
		return v, e
	}
	return v, nil
}

func (s *Service) inventoryConflict(r *http.Request, db database.DBTX, id uuid.UUID, v inventoryReview) (contract.CmdbIdentityConflict, error) {
	out := contract.CmdbIdentityConflict{ConflictId: id, Candidates: []contract.CmdbCI{}, Observations: []contract.CmdbEngineeringFact{}, Reason: "Identity requires explicit human review", State: "open", Revision: 1}
	if len(v.Inventory.ExternalRefs) == 0 {
		return out, iam.Missing
	}
	out.Identifier = v.Inventory.ExternalRefs[0]
	if out.Identifier.ManufacturerId != nil {
		var name string
		if e := db.QueryRow(r.Context(), `SELECT coalesce((SELECT name FROM cmdb.manufacturer WHERE manufacturer_id=$1),'')`, out.Identifier.ManufacturerId).Scan(&name); e != nil {
			return out, e
		}
		if name != "" {
			out.ManufacturerName = &name
		}
	}
	if v.Decision != "" {
		out.State = "resolved"
		out.Revision = 2
		if v.Decision == "reject_candidate" {
			out.State = "rejected"
		}
	}
	out.Observations = append(out.Observations, contract.CmdbEngineeringFact{FactId: id, CiId: v.Item.CiId, FieldPath: string(v.Item.FieldPath), Value: v.Item.Value, ValueState: v.Item.ValueState, FactState: contract.CmdbFactState(v.Item.FactState), Provenance: v.Provenance, ValidFrom: v.Item.ObservedAt, RecordedFrom: v.Received})
	ids, e := inventoryMatches(r, db, *iam.Current(r).TenantID, v.Inventory.ExternalRefs, v.Item.ObservedAt)
	if e != nil {
		return out, e
	}
	for _, ci := range ids {
		if _, e = s.authorize(r, db, ci, "cmdb.assets.read"); e != nil {
			continue
		}
		var raw []byte
		e = db.QueryRow(r.Context(), `SELECT jsonb_build_object('ci_id',ci_id,'tenant_id',tenant_id,'ci_type',ci_type,'display_name',display_name,'lifecycle_state',lifecycle_state,'revision',revision) FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2`, iam.Current(r).TenantID, ci).Scan(&raw)
		if e != nil {
			return out, e
		}
		var c contract.CmdbCI
		if e = json.Unmarshal(raw, &c); e != nil {
			return out, e
		}
		out.Candidates = append(out.Candidates, c)
	}
	return out, nil
}
func (s *Service) listIdentityConflicts(w http.ResponseWriter, r *http.Request) error {
	asset, e := uuid.Parse(r.URL.Query().Get("asset_id"))
	if e != nil {
		return iam.Invalid
	}
	if _, e = s.authorize(r, s.IAM.Pool, asset, "cmdb.assets.read"); e != nil {
		return e
	}
	state := r.URL.Query().Get("status")
	if state == "" {
		state = "open"
	}
	if state != "open" && state != "resolved" && state != "rejected" {
		return iam.Invalid
	}
	cursor, binding, limit, e := catalogCursor(r, "identity:"+asset.String()+":"+state)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT o.observation_id`+observationJoins+` WHERE o.tenant_id=$1 AND o.field_path IN('hardware.inventory','identity.external_ref') AND o.status='candidate' AND o.value_state='VALUE' AND ic.parent_ci_id::text=$2 AND o.observation_id>$3 AND CASE WHEN d.decision='reject_candidate' OR mg.decision='rejected' OR rr.decision='rejected' THEN 'rejected' WHEN d.decision IS NOT NULL OR mg.decision='accepted' OR rr.decision='accepted' THEN 'resolved' ELSE 'open' END=$4 ORDER BY o.observation_id LIMIT $5`, iam.Current(r).TenantID, asset.String(), cursor.ID, state, limit+1)
	if e != nil {
		return e
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	out := contract.CmdbIdentityConflictListResponse{Items: []contract.CmdbIdentityConflict{}}
	for _, id := range ids {
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		v, e := s.loadInventoryReview(r, s.IAM.Pool, id, "cmdb.assets.read")
		if e != nil {
			return e
		}
		c, e := s.inventoryConflict(r, s.IAM.Pool, id, v)
		if e != nil {
			return e
		}
		out.Items = append(out.Items, c)
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, "", out.Items[len(out.Items)-1].ConflictId)
	}
	iam.JSON(w, 200, out)
	return nil
}

// UUID wins across providers; runtime identities only match their complete namespace.
func inventoryMatches(r *http.Request, db database.DBTX, tenant uuid.UUID, refs []contract.CmdbIdentityKey, at time.Time) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, raw := range refs {
		key, e := NormalizeIdentity(raw)
		if e != nil {
			return nil, e
		}
		rows, e := db.Query(r.Context(), `SELECT DISTINCT ci_id FROM cmdb.external_ref WHERE tenant_id=$1 AND identifier_type=$2 AND normalized_value=$3 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> $4::timestamptz AND verification_state NOT IN('candidate','rejected') AND ($2='gpu_uuid' OR ($2 IN('serial_number','service_tag') AND $11::uuid IS NOT NULL AND manufacturer_id=$11 AND entity_family=$7) OR (manufacturer_id IS NOT DISTINCT FROM $11 AND provider=$5 AND provider_instance IS NOT DISTINCT FROM $6 AND entity_family=$7 AND scope_ci_id IS NOT DISTINCT FROM $8 AND generation IS NOT DISTINCT FROM $9 AND parent_external_ref_id IS NOT DISTINCT FROM $10))`, tenant, key.IdentifierType, key.IdentifierValue, at, key.Provider, key.ProviderInstance, key.EntityFamily, key.ScopeCiId, key.Generation, key.ParentExternalRefId, key.ManufacturerId)
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var id uuid.UUID
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return nil, e
			}
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, e
		}
	}
	return ids, nil
}
