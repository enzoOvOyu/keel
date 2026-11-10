package cmdb

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

const migJSON = `jsonb_build_object('resource_ci_id',m.ci_id,'parent_gpu_ci_id',m.parent_gpu_ci_id,'parent_gi_ci_id',m.parent_gi_ci_id,'entity_family',m.entity_family,'gi_id',m.gi_id,'compute_instance_id',m.compute_instance_id,'generation',m.generation,'profile',m.profile,'mig_uuid',m.mig_uuid)`
const migStateJSON = `jsonb_build_object('fact_state','observed','resource',` + migJSON + `,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'provenance',p.provenance)`
const migObservationJSON = `jsonb_build_object('observation_id',o.observation_id,'status',o.status,'resolution',coalesce(d.decision,'pending'),'assertion',o.assertion,'hierarchy',CASE WHEN o.value_state='VALUE' THEN o.assertion->'value' END,'provenance',` + observationProvenance + `,'review_reason',d.reason)`
const migObservationJoins = ` FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) JOIN cmdb.observation_producer p USING(producer_id) LEFT JOIN cmdb.mig_review d ON d.tenant_id=o.tenant_id AND d.observation_id=o.observation_id `

func validateMIG(h contract.CmdbMIGHierarchyObservation) error {
	if h.ParentGpuCiId == uuid.Nil || strings.TrimSpace(h.Generation) == "" || len(h.Resources) > 200 {
		return iam.Invalid
	}
	ids := map[uuid.UUID]bool{}
	positions := map[string]bool{}
	for _, r := range h.Resources {
		if r.ResourceCiId == uuid.Nil || r.ResourceCiId == h.ParentGpuCiId || r.ParentGpuCiId != h.ParentGpuCiId || r.Generation != h.Generation || r.GiId < 0 || strings.TrimSpace(r.Profile) == "" || r.MigUuid != nil && strings.TrimSpace(*r.MigUuid) == "" {
			return failure(422, "MIG_IDENTITY_INVALID", "MIG identity must match its physical GPU and generation")
		}
		key := fmt.Sprintf("%s:%d", r.EntityFamily, r.GiId)
		if r.EntityFamily == "instance" {
			if r.ParentGiCiId != nil || r.ComputeInstanceId != nil {
				return iam.Invalid
			}
		} else if r.EntityFamily == "compute_instance" {
			if r.ParentGiCiId == nil || *r.ParentGiCiId == uuid.Nil || *r.ParentGiCiId == r.ResourceCiId || r.ComputeInstanceId == nil || *r.ComputeInstanceId < 0 {
				return iam.Invalid
			}
			key += ":" + strconv.Itoa(*r.ComputeInstanceId)
		} else {
			return iam.Invalid
		}
		if ids[r.ResourceCiId] || positions[key] {
			return failure(422, "MIG_IDENTITY_INVALID", "Duplicate resource or GI/CI position in snapshot")
		}
		ids[r.ResourceCiId] = true
		positions[key] = true
	}
	return nil
}
func (s *Service) migResources(w http.ResponseWriter, r *http.Request) error {
	gpu, e := nonzeroID(r, "gpuId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, gpu, "cmdb.assets.read")
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "mig:"+gpu.String()+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return e
	}
	out := contract.CmdbMIGResourcePage{Items: []contract.CmdbMIGResourceState{}}
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT c.revision FROM cmdb.ci c JOIN cmdb.hardware_component h USING(tenant_id,ci_id) WHERE c.tenant_id=$1 AND c.ci_id=$2 AND h.component_type='gpu'`, scope.Tenant, gpu).Scan(&out.GpuRevision)
	if e != nil {
		return e
	}
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT generation,observed_at FROM cmdb.mig_review WHERE tenant_id=$1 AND gpu_id=$2 AND decision='accepted' AND observed_at<=$3 AND recorded_at<=$4 ORDER BY observed_at DESC LIMIT 1`, scope.Tenant, gpu, valid, known).Scan(&out.Generation, &out.ObservedAt)
	if e != nil && e != pgx.ErrNoRows {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+migStateJSON+` FROM cmdb.mig_resource m JOIN cmdb.mig_resource_period p USING(tenant_id,ci_id) WHERE m.tenant_id=$1 AND m.parent_gpu_ci_id=$2 AND m.ci_id>$3 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $5::timestamptz ORDER BY m.ci_id LIMIT $6`, scope.Tenant, gpu, cursor.ID, valid, known, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbMIGResourceState
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].Resource.ResourceCiId)
	}
	etag(w, int64(out.GpuRevision))
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) migObservations(w http.ResponseWriter, r *http.Request) error {
	gpu, e := nonzeroID(r, "gpuId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, gpu, "cmdb.assets.read")
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "mig-observations:"+gpu.String())
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+migObservationJSON+migObservationJoins+` WHERE o.tenant_id=$1 AND o.ci_id=$2 AND o.field_path='gpu.mig_hierarchy' AND o.observation_id>$3 ORDER BY o.observation_id LIMIT $4`, scope.Tenant, gpu, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbMIGObservationPage{Items: []contract.CmdbMIGObservation{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbMIGObservation
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, "", out.Items[len(out.Items)-1].ObservationId)
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) reviewMIG(w http.ResponseWriter, r *http.Request) error {
	gpu, e := nonzeroID(r, "gpuId")
	if e != nil {
		return e
	}
	observation, e := nonzeroID(r, "observationId")
	if e != nil {
		return e
	}
	revision, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var in contract.CmdbMIGReviewCreate
	if iam.Decode(r, &in) != nil || (in.Decision != "accept" && in.Decision != "reject") || strings.TrimSpace(in.Reason) == "" || strings.TrimSpace(in.EvidenceRef) == "" {
		return iam.Invalid
	}
	if _, e = s.authorize(r, s.IAM.Pool, gpu, "cmdb.assets.update"); e != nil {
		return e
	}
	payload := struct {
		GPU, Observation uuid.UUID
		Revision         int64
		Input            contract.CmdbMIGReviewCreate
	}{gpu, observation, revision, in}
	result, e := s.command(r, "cmdb.mig.review", payload, func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.authorize(r, tx, gpu, "cmdb.assets.update"); return e }, func(tx pgx.Tx) (commandResult, error) {
		tenant := *iam.Current(r).TenantID
		var root uuid.UUID
		e := tx.QueryRow(r.Context(), `SELECT root_asset_id FROM cmdb.hardware_component_period p JOIN cmdb.hardware_component h USING(tenant_id,ci_id) WHERE p.tenant_id=$1 AND p.ci_id=$2 AND h.component_type='gpu' AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now()`, tenant, gpu).Scan(&root)
		if e != nil {
			return commandResult{}, e
		}
		if _, e = tx.Exec(r.Context(), `SELECT ci_id FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, tenant, root); e != nil {
			return commandResult{}, e
		}
		var current int64
		if e = tx.QueryRow(r.Context(), `SELECT revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, tenant, gpu).Scan(&current); e != nil {
			return commandResult{}, e
		}
		if _, e = s.authorize(r, tx, gpu, "cmdb.assets.update"); e != nil {
			return commandResult{}, e
		}
		if e = s.writeScope(r, tx, root); e != nil {
			return commandResult{}, e
		}
		if revision != current {
			return commandResult{}, failure(412, "REVISION_MISMATCH", "GPU changed; refresh before reviewing")
		}
		var raw []byte
		var project uuid.UUID
		var deployment *uuid.UUID
		var enabled bool
		e = tx.QueryRow(r.Context(), `SELECT `+migObservationJSON+`,p.project_id,p.deployment_id,p.enabled`+migObservationJoins+` WHERE o.tenant_id=$1 AND o.ci_id=$2 AND o.observation_id=$3 AND o.field_path='gpu.mig_hierarchy' FOR SHARE OF p`, tenant, gpu, observation).Scan(&raw, &project, &deployment, &enabled)
		if e != nil {
			return commandResult{}, e
		}
		if !enabled {
			return commandResult{}, failure(403, "OBSERVATION_PRODUCER_DISABLED", "Producer is disabled")
		}
		if e = s.observationCIInScope(r, tx, contract.CmdbObservationBulkCreate{ProjectId: project, DeploymentId: deployment}, gpu); e != nil {
			return commandResult{}, e
		}
		var candidate contract.CmdbMIGObservation
		if e = json.Unmarshal(raw, &candidate); e != nil {
			return commandResult{}, e
		}
		if candidate.Resolution != "pending" {
			return commandResult{}, failure(409, "MIG_ALREADY_REVIEWED", "Observation has already been reviewed")
		}
		if candidate.Status != "candidate" || candidate.Hierarchy == nil || candidate.Assertion.ValueState != "VALUE" {
			return commandResult{}, failure(409, "OBSERVATION_NOT_ACTIONABLE", "Only eligible hierarchy candidates may be reviewed")
		}
		if in.EvidenceRef != candidate.Provenance.EvidenceRef {
			return commandResult{}, failure(422, "REVIEW_EVIDENCE_REQUIRED", "Reference the captured source evidence")
		}
		var known time.Time
		if e = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&known); e != nil {
			return commandResult{}, e
		}
		status := "rejected"
		next := revision
		if in.Decision == "accept" {
			if candidate.Provenance.AuthorityPolicyRevision != authorityRevision {
				return commandResult{}, failure(409, "POLICY_REVISION_MISMATCH", "Reconcile against the active field authority policy")
			}
			if candidate.Assertion.ObservedAt.After(known) {
				return commandResult{}, failure(422, "FUTURE_OBSERVATION", "Future snapshots cannot become current")
			}
			var parentKnown bool
			if e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.hardware_component_period WHERE tenant_id=$1 AND ci_id=$2 AND tstzrange(valid_from,valid_to,'[)') @> $3::timestamptz AND tstzrange(recorded_from,recorded_to,'[)') @> $4::timestamptz)`, tenant, gpu, candidate.Assertion.ObservedAt, known).Scan(&parentKnown); e != nil {
				return commandResult{}, e
			}
			if !parentKnown {
				return commandResult{}, failure(422, "MIG_PARENT_MISMATCH", "Physical GPU has no evidenced lifetime at the observation time")
			}
			if e = s.applyMIG(r, tx, tenant, gpu, observation, *candidate.Hierarchy, candidate.Provenance, candidate.Assertion.ObservedAt, known); e != nil {
				return commandResult{}, e
			}
			status = "accepted"
			next++
			if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, gpu, known); e != nil {
				return commandResult{}, e
			}
			if e = s.componentChange(r, tx, gpu, next, "MIGHierarchyReconciled", []string{"mig_hierarchy"}); e != nil {
				return commandResult{}, e
			}
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.mig_review(observation_id,tenant_id,gpu_id,generation,decision,reason,evidence_ref,actor_id,observed_at,recorded_at,gpu_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, observation, tenant, gpu, candidate.Hierarchy.Generation, status, in.Reason, in.EvidenceRef, iam.Current(r).UserID, candidate.Assertion.ObservedAt, known, next)
		if e != nil {
			return commandResult{}, e
		}
		body, e := json.Marshal(contract.CmdbMIGReviewResponse{ObservationId: observation, Resolution: contract.CmdbMIGReviewResponseResolution(status), GpuRevision: int(next)})
		return commandResult{ID: gpu, Status: 200, Body: body}, e
	})
	if e != nil {
		return e
	}
	var out contract.CmdbMIGReviewResponse
	if e = json.Unmarshal(result.Body, &out); e != nil {
		return e
	}
	etag(w, int64(out.GpuRevision))
	iam.JSON(w, 200, result.Body)
	return nil
}

func (s *Service) applyMIG(r *http.Request, tx pgx.Tx, tenant, gpu, observation uuid.UUID, h contract.CmdbMIGHierarchyObservation, provenance contract.CmdbProvenanceRef, at, known time.Time) error {
	if e := validateMIG(h); e != nil {
		return e
	}
	if h.ParentGpuCiId != gpu {
		return iam.Invalid
	}
	var generation string
	var latest time.Time
	e := tx.QueryRow(r.Context(), `SELECT generation,observed_at FROM cmdb.mig_review WHERE tenant_id=$1 AND gpu_id=$2 AND decision='accepted' ORDER BY observed_at DESC LIMIT 1`, tenant, gpu).Scan(&generation, &latest)
	if e != nil && e != pgx.ErrNoRows {
		return e
	}
	if !latest.IsZero() && !at.After(latest) {
		return failure(409, "MIG_STALE_SNAPSHOT", "Older or equal-time snapshots remain evidence; they cannot roll back canonical hierarchy")
	}
	newGeneration := generation != h.Generation
	if newGeneration && !h.CompleteSnapshot {
		return failure(422, "MIG_COMPLETE_REQUIRED", "A new configuration generation requires a complete snapshot")
	}
	if newGeneration {
		var seen bool
		if e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.mig_generation WHERE tenant_id=$1 AND gpu_id=$2 AND generation=$3)`, tenant, gpu, h.Generation).Scan(&seen); e != nil {
			return e
		}
		if seen {
			return failure(409, "MIG_GENERATION_CLOSED", "A closed generation cannot be reopened")
		}
	}
	existing := map[uuid.UUID]contract.CmdbMIGResource{}
	active := map[uuid.UUID]bool{}
	rows, e := tx.Query(r.Context(), `SELECT `+migJSON+`,EXISTS(SELECT 1 FROM cmdb.mig_resource_period p WHERE p.tenant_id=m.tenant_id AND p.ci_id=m.ci_id AND p.recorded_to IS NULL AND p.valid_to IS NULL) FROM cmdb.mig_resource m WHERE m.tenant_id=$1 AND m.parent_gpu_ci_id=$2 AND m.generation=$3`, tenant, gpu, h.Generation)
	if e != nil {
		return e
	}
	for rows.Next() {
		var raw []byte
		var live bool
		if e = rows.Scan(&raw, &live); e != nil {
			rows.Close()
			return e
		}
		var item contract.CmdbMIGResource
		if e = json.Unmarshal(raw, &item); e != nil {
			rows.Close()
			return e
		}
		existing[item.ResourceCiId] = item
		active[item.ResourceCiId] = live
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	incoming := map[uuid.UUID]contract.CmdbMIGResource{}
	fresh := []contract.CmdbMIGResource{}
	for _, v := range h.Resources {
		incoming[v.ResourceCiId] = v
		if old, ok := existing[v.ResourceCiId]; ok {
			a, _ := json.Marshal(old)
			b, _ := json.Marshal(v)
			if string(a) != string(b) || !active[v.ResourceCiId] {
				return failure(409, "MIG_IDENTITY_IMMUTABLE", "Existing resource identity/profile is immutable; reconfiguration needs a new generation and resource CI")
			}
		} else {
			fresh = append(fresh, v)
		}
	}
	// 部分采集可引用同代际仍有效的 GI；完整快照必须包含所有保留的父级。
	for _, v := range h.Resources {
		if v.ParentGiCiId != nil {
			parent, ok := incoming[*v.ParentGiCiId]
			if !ok && !h.CompleteSnapshot && active[*v.ParentGiCiId] {
				parent, ok = existing[*v.ParentGiCiId]
			}
			if !ok || parent.EntityFamily != "instance" || parent.GiId != v.GiId {
				return failure(422, "MIG_PARENT_MISMATCH", "Compute instance must reference a retained GI of the same GPU, generation and GI number")
			}
		}
	}
	closing := []uuid.UUID{}
	rows, e = tx.Query(r.Context(), `SELECT m.ci_id FROM cmdb.mig_resource m JOIN cmdb.mig_resource_period p USING(tenant_id,ci_id) WHERE m.tenant_id=$1 AND m.parent_gpu_ci_id=$2 AND p.recorded_to IS NULL AND p.valid_to IS NULL`, tenant, gpu)
	if e != nil {
		return e
	}
	for rows.Next() {
		var id uuid.UUID
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		if _, retained := incoming[id]; newGeneration || h.CompleteSnapshot && !retained {
			closing = append(closing, id)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(closing) > 0 {
		if e = closeMIGResources(r, tx, tenant, closing, at, known); e != nil {
			return e
		}
	}
	if newGeneration {
		if _, e = tx.Exec(r.Context(), `WITH closed AS(UPDATE cmdb.mig_configuration_period SET recorded_to=$4 WHERE tenant_id=$1 AND gpu_id=$2 AND recorded_to IS NULL AND valid_to IS NULL RETURNING *) INSERT INTO cmdb.mig_configuration_period(period_id,tenant_id,gpu_id,generation,valid_from,valid_to,recorded_from) SELECT gen_random_uuid(),tenant_id,gpu_id,generation,valid_from,$3,$4 FROM closed`, tenant, gpu, at, known); e != nil {
			return e
		}
		if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.mig_generation(tenant_id,gpu_id,generation) VALUES($1,$2,$3)`, tenant, gpu, h.Generation); e != nil {
			return e
		}
		if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.mig_configuration_period(period_id,tenant_id,gpu_id,generation,valid_from,recorded_from) VALUES($1,$2,$3,$4,$5,$6)`, uuid.New(), tenant, gpu, h.Generation, at, known); e != nil {
			return e
		}
	}
	// 两批 COPY 保证 GI 先于 CI；不逐个资源查询型号、父级或身份。
	ciRows := [][]any{}
	for _, v := range fresh {
		label := fmt.Sprintf("GI %d · %s", v.GiId, v.Profile)
		if v.ComputeInstanceId != nil {
			label = fmt.Sprintf("GI %d / CI %d · %s", v.GiId, *v.ComputeInstanceId, v.Profile)
		}
		ciRows = append(ciRows, []any{v.ResourceCiId, tenant, "mig_resource", label, "inventoried"})
	}
	if len(ciRows) > 0 {
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "ci"}, []string{"ci_id", "tenant_id", "ci_type", "display_name", "lifecycle_state"}, pgx.CopyFromRows(ciRows)); e != nil {
			return e
		}
	}
	rawProvenance, _ := json.Marshal([]contract.CmdbProvenanceRef{provenance})
	giAliases := map[uuid.UUID]uuid.UUID{}
	rows, e = tx.Query(r.Context(), `SELECT ci_id,external_ref_id FROM cmdb.external_ref WHERE tenant_id=$1 AND scope_ci_id=$2 AND generation=$3 AND identifier_type='mig_gi_id' AND recorded_to IS NULL AND valid_to IS NULL ORDER BY external_ref_id`, tenant, gpu, h.Generation)
	if e != nil {
		return e
	}
	for rows.Next() {
		var id, alias uuid.UUID
		if e = rows.Scan(&id, &alias); e != nil {
			rows.Close()
			return e
		}
		giAliases[id] = alias
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, family := range []string{"instance", "compute_instance"} {
		resources, periods, aliases := [][]any{}, [][]any{}, [][]any{}
		for _, v := range fresh {
			if string(v.EntityFamily) != family {
				continue
			}
			resources = append(resources, []any{tenant, v.ResourceCiId, gpu, v.ParentGiCiId, family, v.GiId, v.ComputeInstanceId, h.Generation, v.Profile, v.MigUuid})
			periods = append(periods, []any{uuid.New(), tenant, v.ResourceCiId, at, known, rawProvenance})
			kind := "mig_gi_id"
			value := strconv.Itoa(v.GiId)
			var parent *uuid.UUID
			if v.ParentGiCiId != nil {
				kind = "mig_ci_id"
				value = strconv.Itoa(*v.ComputeInstanceId)
				id := giAliases[*v.ParentGiCiId]
				if id == uuid.Nil {
					return failure(422, "MIG_PARENT_MISMATCH", "GI identity alias is missing")
				}
				parent = &id
			}
			alias := uuid.New()
			if family == "instance" {
				giAliases[v.ResourceCiId] = alias
			}
			aliases = append(aliases, []any{alias, tenant, v.ResourceCiId, string(provenance.SourceSystem), family, kind, value, value, gpu, h.Generation, parent, at, known, at, at, observation, provenance.SourceRevisionId, "verified", "manual"})
			if v.MigUuid != nil {
				aliases = append(aliases, []any{uuid.New(), tenant, v.ResourceCiId, string(provenance.SourceSystem), family, "mig_uuid", *v.MigUuid, *v.MigUuid, gpu, h.Generation, nil, at, known, at, at, observation, provenance.SourceRevisionId, "verified", "manual"})
			}
		}
		if len(resources) == 0 {
			continue
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "mig_resource"}, []string{"tenant_id", "ci_id", "parent_gpu_ci_id", "parent_gi_ci_id", "entity_family", "gi_id", "compute_instance_id", "generation", "profile", "mig_uuid"}, pgx.CopyFromRows(resources)); e != nil {
			return e
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "mig_resource_period"}, []string{"period_id", "tenant_id", "ci_id", "valid_from", "recorded_from", "provenance"}, pgx.CopyFromRows(periods)); e != nil {
			return e
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "external_ref"}, []string{"external_ref_id", "tenant_id", "ci_id", "provider", "entity_family", "identifier_type", "normalized_value", "raw_value", "scope_ci_id", "generation", "parent_external_ref_id", "valid_from", "recorded_from", "first_seen_at", "last_seen_at", "evidence_ref", "source_revision", "verification_state", "match_method"}, pgx.CopyFromRows(aliases)); e != nil {
			return e
		}
	}
	newIDs := []uuid.UUID{}
	for _, v := range fresh {
		newIDs = append(newIDs, v.ResourceCiId)
	}
	if len(closing) > 0 {
		if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=ANY($2)`, tenant, closing, known); e != nil {
			return e
		}
	}
	for _, group := range []struct {
		IDs  []uuid.UUID
		Kind string
	}{{newIDs, "MIGResourceCreated"}, {closing, "MIGResourceEnded"}} {
		if len(group.IDs) == 0 {
			continue
		}
		_, e = tx.Exec(r.Context(), `WITH events AS(INSERT INTO cmdb.ci_change_event(event_id,tenant_id,ci_id,aggregate_revision,event_type,changed_fields,actor_id) SELECT gen_random_uuid(),tenant_id,ci_id,revision,$3,ARRAY['mig_hierarchy'],$4 FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=ANY($2) RETURNING *) INSERT INTO integration.outbox_event(event_id,tenant_id,aggregate_ci_id,aggregate_revision,event_type) SELECT event_id,tenant_id,ci_id,aggregate_revision,event_type FROM events`, tenant, group.IDs, group.Kind, iam.Current(r).UserID)
		if e != nil {
			return e
		}
	}

	return nil
}
func closeMIGResources(r *http.Request, tx pgx.Tx, tenant uuid.UUID, ids []uuid.UUID, at, known time.Time) error {
	// 关闭全部旧获知区间后，先复制 GI 左段，再复制 CI 左段，保留双时态父子完整性。
	_, e := tx.Exec(r.Context(), `WITH closed AS(UPDATE cmdb.mig_resource_period SET recorded_to=$4 WHERE tenant_id=$1 AND ci_id=ANY($2) AND recorded_to IS NULL AND valid_to IS NULL RETURNING *) INSERT INTO cmdb.mig_resource_period(period_id,tenant_id,ci_id,valid_from,valid_to,recorded_from,provenance) SELECT gen_random_uuid(),p.tenant_id,p.ci_id,p.valid_from,$3,$4,p.provenance FROM closed p JOIN cmdb.mig_resource m USING(tenant_id,ci_id) ORDER BY (m.entity_family='instance') DESC`, tenant, ids, at, known)
	if e != nil {
		return e
	}
	// 一次集合写入复制外部引用；CI 的 parent_external_ref_id 同步指向新的 GI 历史行。
	_, e = tx.Exec(r.Context(), `WITH mapping AS MATERIALIZED(SELECT external_ref_id,gen_random_uuid() new_id FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=ANY($2) AND recorded_to IS NULL AND valid_to IS NULL),
 closed AS(UPDATE cmdb.external_ref SET recorded_to=$4 WHERE external_ref_id IN(SELECT external_ref_id FROM mapping) RETURNING *)
 INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,valid_to,recorded_from,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method)
 SELECT m.new_id,c.tenant_id,c.ci_id,c.provider,c.provider_instance,c.entity_family,c.identifier_type,c.normalized_value,c.raw_value,c.scope_ci_id,c.generation,coalesce(parent.new_id,c.parent_external_ref_id),c.valid_from,$3,$4,c.first_seen_at,c.last_seen_at,c.evidence_ref,c.source_revision,c.verification_state,c.match_method FROM closed c JOIN mapping m USING(external_ref_id) LEFT JOIN mapping parent ON parent.external_ref_id=c.parent_external_ref_id`, tenant, ids, at, known)
	return e
}
