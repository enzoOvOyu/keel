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
)

func (s *Service) decideInventoryIdentity(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "conflictId")
	if e != nil {
		return e
	}
	var in contract.CmdbIdentityConflictDecision
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Reason) == "" || in.EvidenceRefs == nil || len(in.EvidenceRefs) == 0 {
		return iam.Invalid
	}
	if in.Decision != "same_ci" && in.Decision != "separate_ci" && in.Decision != "reject_candidate" {
		return iam.Invalid
	}
	for _, ref := range in.EvidenceRefs {
		if strings.TrimSpace(ref) == "" {
			return iam.Invalid
		}
	}
	payload := struct {
		ID   uuid.UUID
		ETag string
		Body contract.CmdbIdentityConflictDecision
	}{id, r.Header.Get("If-Match"), in}
	result, e := s.command(r, "cmdb.identity.decide", payload, func(tx pgx.Tx, _ uuid.UUID) error {
		_, e := s.loadInventoryReview(r, tx, id, "cmdb.assets.update")
		return e
	}, func(tx pgx.Tx) (commandResult, error) {
		// Serialize inventory identity decisions inside the tenant, including aliases not yet present.
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, iam.Current(r).TenantID.String()+":inventory-identity"); e != nil {
			return commandResult{}, e
		}
		v, e := s.loadInventoryReview(r, tx, id, "cmdb.assets.update")
		if e != nil {
			return commandResult{}, e
		}
		if strings.Trim(r.Header.Get("If-Match"), `"`) != "1" || v.Decision != "" {
			return commandResult{}, failure(412, "REVISION_CONFLICT", "Refresh the candidate; it has already been reviewed or its revision is missing")
		}
		if v.Status != "candidate" || len(v.Inventory.ExternalRefs) == 0 {
			return commandResult{}, failure(409, "OBSERVATION_NOT_ACTIONABLE", "Only eligible identity candidates can be reconciled")
		}
		var target *uuid.UUID
		if in.Decision != "reject_candidate" {
			if !slices.Contains(in.EvidenceRefs, v.Item.EvidenceRef) {
				return commandResult{}, failure(422, "REVIEW_EVIDENCE_REQUIRED", "Review must explicitly reference the observation evidence")
			}
			var ci uuid.UUID
			if v.AssetIdentity != nil {
				ci, e = s.materializeAssetIdentity(r, tx, id, v, in)
			} else {
				ci, e = s.materializeInventory(r, tx, id, v, in)
			}
			if e != nil {
				return commandResult{}, e
			}
			target = &ci
		} else if in.TargetCiId != nil {
			return commandResult{}, iam.Invalid
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.identity_decision(observation_id,tenant_id,target_ci_id,decision,reason,evidence_refs,actor_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, iam.Current(r).TenantID, target, in.Decision, strings.TrimSpace(in.Reason), in.EvidenceRefs, iam.Current(r).UserID)
		if e != nil {
			return commandResult{}, e
		}
		v.Decision = string(in.Decision)
		v.Target = target
		out, e := s.inventoryConflict(r, tx, id, v)
		if e != nil {
			return commandResult{}, e
		}
		raw, _ := json.Marshal(contract.CmdbIdentityConflictResponse{Data: out})
		return commandResult{ID: id, Status: 200, Body: raw}, nil
	})
	if e != nil {
		return e
	}
	etag(w, 2)
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) materializeInventory(r *http.Request, tx pgx.Tx, observation uuid.UUID, v inventoryReview, in contract.CmdbIdentityConflictDecision) (uuid.UUID, error) {
	tenant := *iam.Current(r).TenantID
	ctx := r.Context()
	ci := v.Item.CiId
	invalid := func(code, msg string) (uuid.UUID, error) { return uuid.Nil, failure(409, code, msg) }
	if v.Item.ObservedAt.After(time.Now().UTC()) {
		return invalid("FUTURE_OBSERVATION", "Future observations cannot become current inventory")
	}
	// Review never impersonates the producer. It revalidates its original grant and physical scope.
	var enabled bool
	if e := tx.QueryRow(ctx, `SELECT p.enabled FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) JOIN cmdb.observation_producer p USING(producer_id) WHERE o.observation_id=$1 FOR SHARE OF p`, observation).Scan(&enabled); e != nil {
		return uuid.Nil, e
	}
	if !enabled {
		return invalid("OBSERVATION_PRODUCER_DISABLED", "The observation producer has been disabled")
	}
	batch := contract.CmdbObservationBulkCreate{ProjectId: v.Project, DeploymentId: v.Deployment}
	if e := s.observationCIInScope(r, tx, batch, v.Inventory.ParentCiId); e != nil {
		return uuid.Nil, e
	}
	root := v.Inventory.ParentCiId
	// Hardware writes and realization commands share root-before-component lock ordering.
	if _, e := tx.Exec(ctx, `SELECT ci_id FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, tenant, root); e != nil {
		return uuid.Nil, e
	}
	var asset bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2)`, tenant, root).Scan(&asset); e != nil {
		return uuid.Nil, e
	}
	if !asset {
		return invalid("NESTED_INVENTORY_REQUIRES_PARENT_PERIOD", "This review supports direct physical Host components; nested assembly reconciliation is not yet available")
	}
	if v.Inventory.SlotId != nil {
		return invalid("PHYSICAL_SLOT_REQUIRED", "Physical slot installation is a separate temporal assertion; an expected slot cannot be used")
	}
	keys := []contract.CmdbIdentityKey{}
	strong := false
	for _, raw := range v.Inventory.ExternalRefs {
		key, e := NormalizeIdentity(raw)
		if e != nil {
			return uuid.Nil, failure(422, "INVALID_IDENTITY_VALUE", e.Error())
		}
		kind := string(key.IdentifierType)
		if strings.HasPrefix(kind, "mig_") || key.EntityFamily == "instance" || key.EntityFamily == "compute_instance" {
			return invalid("RESOURCE_IDENTITY_NOT_PHYSICAL", "MIG instances require resource-family reconciliation, not physical inventory")
		}
		if key.ManufacturerId != nil {
			return invalid("ASSET_SERIAL_SCOPE_REQUIRED", "Manufacturer serial scope belongs to device assets; component serials use physical parent scope")
		}
		if kind == "gpu_uuid" && (v.Inventory.ComponentType != "gpu" || key.EntityFamily != "gpu" || key.ScopeCiId != nil || key.Generation != nil) {
			return invalid("GPU_IDENTITY_FAMILY_MISMATCH", "Physical GPU UUID is an unscoped GPU-family identity")
		}
		if (kind == "pci_bdf" || kind == "dcgm_entity_id") && (key.ScopeCiId == nil || *key.ScopeCiId != root) {
			return invalid("IDENTITY_HOST_MISMATCH", "Runtime identity scope must be the physical Host")
		}
		if kind == "dcgm_entity_id" && key.EntityFamily != string(v.Inventory.ComponentType) {
			return invalid("IDENTITY_FAMILY_MISMATCH", "DCGM entity family must match the physical component type")
		}
		if key.ScopeCiId != nil {
			if e := s.observationCIInScope(r, tx, batch, *key.ScopeCiId); e != nil {
				return uuid.Nil, e
			}
		}
		if kind == "gpu_uuid" || kind == "serial_number" || (v.Inventory.ComponentType != "gpu" && (kind == "redfish_id" || kind == "ib_guid")) {
			strong = true
		}
		keys = append(keys, key)
	}
	if !strong {
		return invalid("STABLE_IDENTITY_REQUIRED", "Physical inventory requires GPU UUID, a serial with physical Host context, or a typed Redfish/IB identity. Position/runtime indices alone cannot create physical identity")
	}
	matches, e := inventoryMatches(r, tx, tenant, keys, v.Item.ObservedAt)
	if e != nil {
		return uuid.Nil, e
	}
	if in.Decision == "same_ci" {
		if in.TargetCiId == nil {
			return uuid.Nil, iam.Invalid
		}
		ci = *in.TargetCiId
		if _, e = s.authorize(r, tx, ci, "cmdb.assets.update"); e != nil {
			return uuid.Nil, e
		}
		if e = s.observationCIInScope(r, tx, batch, ci); e != nil {
			return uuid.Nil, e
		}
		if len(matches) != 1 || matches[0] != ci {
			return invalid("IDENTITY_CONFLICT", "Selected CI must be the unique exact scoped match; contradictory identities cannot be merged")
		}
	} else {
		if in.TargetCiId != nil {
			return uuid.Nil, iam.Invalid
		}
		if len(matches) > 0 {
			return invalid("IDENTITY_ALREADY_EXISTS", "An identity is already in use; review its authorized match instead of creating another physical CI")
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.ci WHERE ci_id=$1)`, ci).Scan(&exists); e != nil {
			return uuid.Nil, e
		}
		if exists {
			return invalid("CI_ALREADY_EXISTS", "Proposed CI already exists; review a matching existing component")
		}
	}
	if v.Inventory.ModelRevisionId != nil {
		var valid bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.model_revision r JOIN cmdb.product_model m USING(model_id) WHERE r.model_revision_id=$1 AND (r.tenant_id IS NULL OR r.tenant_id=$2) AND r.state IN('published','deprecated') AND (m.model_type=$3 OR m.model_type='other'))`, v.Inventory.ModelRevisionId, tenant, v.Inventory.ComponentType).Scan(&valid)
		if e != nil {
			return uuid.Nil, e
		}
		if !valid {
			return invalid("MODEL_REVISION_TYPE_MISMATCH", "Select a visible published component model revision of the matching type")
		}
	}
	revision := int64(1)
	physicalParent := root
	var physicalSlot *uuid.UUID
	retainedProvenance := []contract.CmdbProvenanceRef{}
	if in.Decision == "same_ci" {
		var componentType string
		var period uuid.UUID
		var from time.Time
		var state string
		var previousRoot uuid.UUID
		var previousModel *uuid.UUID
		e = tx.QueryRow(ctx, `SELECT h.component_type,c.revision,p.period_id,p.valid_from,p.fact_state,p.root_asset_id,p.model_revision_id,p.parent_ci_id,p.slot_id FROM cmdb.hardware_component h JOIN cmdb.ci c USING(tenant_id,ci_id) JOIN cmdb.hardware_component_period p USING(tenant_id,ci_id) WHERE h.tenant_id=$1 AND h.ci_id=$2 AND p.recorded_to IS NULL AND p.valid_to IS NULL FOR UPDATE OF c,p`, tenant, ci).Scan(&componentType, &revision, &period, &from, &state, &previousRoot, &previousModel, &physicalParent, &physicalSlot)
		if e == pgx.ErrNoRows {
			return invalid("COMPONENT_NOT_CURRENT", "Selected CI has no current physical inventory period")
		}
		if e != nil {
			return uuid.Nil, e
		}
		if previousRoot != root {
			return invalid("HOST_MOVE_REQUIRES_INSTALLATION", "A Host change requires an explicit installation transition; inventory review cannot silently move a component")
		}
		if v.Inventory.ModelRevisionId == nil {
			v.Inventory.ModelRevisionId = previousModel
			if previousModel != nil {
				var raw []byte
				if e = tx.QueryRow(ctx, `SELECT provenance FROM cmdb.hardware_component_period WHERE period_id=$1`, period).Scan(&raw); e != nil {
					return uuid.Nil, e
				}
				if e = json.Unmarshal(raw, &retainedProvenance); e != nil {
					return uuid.Nil, e
				}
			}
		}
		if componentType != string(v.Inventory.ComponentType) {
			return invalid("COMPONENT_TYPE_IMMUTABLE", "Physical component type cannot change")
		}
		if state == "verified" {
			return invalid("VERIFIED_FACT_LOCKED", "Observed inventory cannot replace a verified physical fact")
		}
		if !v.Item.ObservedAt.After(from) {
			return invalid("STALE_OBSERVATION", "Older or same-time assertions remain evidence and cannot overwrite current facts")
		}
		// Strong UUID cannot change, even when a weaker runtime alias happens to match.
		for _, key := range keys {
			if key.IdentifierType == "gpu_uuid" {
				var mismatch bool
				e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type='gpu_uuid' AND normalized_value<>$3 AND verification_state NOT IN('candidate','rejected'))`, tenant, ci, key.IdentifierValue).Scan(&mismatch)
				if e != nil {
					return uuid.Nil, e
				}
				if mismatch {
					return invalid("GPU_UUID_IMMUTABLE", "A physical GPU cannot acquire a different GPU UUID")
				}
			}
		}
		if previousModel != nil && v.Inventory.ModelRevisionId != nil && *previousModel != *v.Inventory.ModelRevisionId {
			var links []uuid.UUID
			rows, err := tx.Query(ctx, `SELECT l.realization_id FROM cmdb.component_realization l JOIN cmdb.expected_component e USING(tenant_id,asset_id,expectation_id) JOIN cmdb.component_template t USING(model_revision_id,template_path) WHERE l.tenant_id=$1 AND l.component_id=$2 AND t.component_model_revision_id IS NOT NULL AND t.component_model_revision_id<>$3`, tenant, ci, v.Inventory.ModelRevisionId)
			if err != nil {
				return uuid.Nil, err
			}
			for rows.Next() {
				var id uuid.UUID
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return uuid.Nil, err
				}
				links = append(links, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return uuid.Nil, err
			}
			var recorded time.Time
			if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&recorded); err != nil {
				return uuid.Nil, err
			}
			for _, id := range links {
				if err = closeRealizationPeriods(r, tx, tenant, root, &id, v.Item.ObservedAt, recorded); err != nil {
					return uuid.Nil, err
				}
			}
		}
		// Supersede knowledge, retain the old valid interval for both time axes.
		_, e = tx.Exec(ctx, `UPDATE cmdb.hardware_component_period SET recorded_to=now() WHERE period_id=$1`, period)
		if e != nil {
			return uuid.Nil, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,slot_id,fact_state,provenance,valid_from,valid_to) SELECT $2,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,slot_id,fact_state,provenance,valid_from,$3 FROM cmdb.hardware_component_period WHERE period_id=$1`, period, uuid.New(), v.Item.ObservedAt)
		if e != nil {
			return uuid.Nil, e
		}
		revision++
		_, e = tx.Exec(ctx, `UPDATE cmdb.ci SET revision=$3,updated_at=now() WHERE tenant_id=$1 AND ci_id=$2`, tenant, ci, revision)
		if e != nil {
			return uuid.Nil, e
		}
	} else {
		name := strings.ToUpper(string(v.Inventory.ComponentType)) + " · " + keys[0].IdentifierValue
		for _, key := range keys {
			if key.IdentifierType == "gpu_uuid" || key.IdentifierType == "serial_number" {
				name = strings.ToUpper(string(v.Inventory.ComponentType)) + " · " + key.IdentifierValue
				break
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name,lifecycle_state) VALUES($1,$2,'hardware_component',$3,'inventoried')`, ci, tenant, name)
		if e != nil {
			return uuid.Nil, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO cmdb.hardware_component(tenant_id,ci_id,component_type) VALUES($1,$2,$3)`, tenant, ci, v.Inventory.ComponentType)
		if e != nil {
			return uuid.Nil, e
		}
	}
	provenance, _ := json.Marshal(append([]contract.CmdbProvenanceRef{v.Provenance}, retainedProvenance...))
	_, e = tx.Exec(ctx, `INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,fact_state,provenance,valid_from,slot_id) VALUES($1,$2,$3,$4,$8,$5,'observed',$6,$7,$9)`, uuid.New(), tenant, ci, root, v.Inventory.ModelRevisionId, provenance, v.Item.ObservedAt, physicalParent, physicalSlot)
	if e != nil {
		return uuid.Nil, e
	}
	for _, key := range keys {
		var exists bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND provider=$3 AND provider_instance IS NOT DISTINCT FROM $4 AND entity_family=$5 AND identifier_type=$6 AND normalized_value=$7 AND scope_ci_id IS NOT DISTINCT FROM $8 AND generation IS NOT DISTINCT FROM $9 AND parent_external_ref_id IS NOT DISTINCT FROM $10 AND recorded_to IS NULL AND valid_to IS NULL AND valid_from<=$11 AND verification_state NOT IN('candidate','rejected'))`, tenant, ci, key.Provider, key.ProviderInstance, key.EntityFamily, key.IdentifierType, key.IdentifierValue, key.ScopeCiId, key.Generation, key.ParentExternalRefId, v.Item.ObservedAt).Scan(&exists)
		if e != nil {
			return uuid.Nil, e
		}
		if exists {
			continue
		}
		// Same epoch with contradictory addresses is not silently relabeled. A new epoch is explicit evidence.
		if key.IdentifierType == "pci_bdf" || key.IdentifierType == "dcgm_entity_id" {
			var conflict bool
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND provider=$3 AND provider_instance IS NOT DISTINCT FROM $4 AND entity_family=$5 AND identifier_type=$6 AND scope_ci_id IS NOT DISTINCT FROM $7 AND generation IS NOT DISTINCT FROM $8 AND normalized_value<>$9 AND recorded_to IS NULL AND valid_to IS NULL)`, tenant, ci, key.Provider, key.ProviderInstance, key.EntityFamily, key.IdentifierType, key.ScopeCiId, key.Generation, key.IdentifierValue).Scan(&conflict)
			if e != nil {
				return uuid.Nil, e
			}
			if conflict {
				return invalid("IDENTITY_EPOCH_CONFLICT", "Conflicting runtime aliases in the same epoch require corrected evidence")
			}
		}
		if key.IdentifierType == "pci_bdf" || key.IdentifierType == "dcgm_entity_id" {
			if e = closeRuntimeEpoch(r, tx, tenant, ci, key, v.Item.ObservedAt); e != nil {
				return uuid.Nil, e
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9,$10,$11,$12,$12,$12,$13,$14,'verified','manual')`, uuid.New(), tenant, ci, key.Provider, key.ProviderInstance, key.EntityFamily, key.IdentifierType, key.IdentifierValue, key.ScopeCiId, key.Generation, key.ParentExternalRefId, v.Item.ObservedAt, observation, v.Provenance.SourceRevisionId)
		if e != nil {
			return uuid.Nil, e
		}
	}
	e = s.componentChange(r, tx, ci, revision, "component.inventory_reconciled", []string{"hardware.inventory", "identity.external_ref"})
	return ci, e
}

// An explicit newer runtime epoch closes earlier aliases without erasing what was known then.
func closeRuntimeEpoch(r *http.Request, tx pgx.Tx, tenant, ci uuid.UUID, key contract.CmdbIdentityKey, at time.Time) error {
	rows, e := tx.Query(r.Context(), `SELECT external_ref_id,valid_from FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND provider=$3 AND entity_family=$4 AND identifier_type=$5 AND scope_ci_id IS NOT DISTINCT FROM $6 AND (generation IS DISTINCT FROM $7 OR provider_instance IS DISTINCT FROM $8) AND recorded_to IS NULL AND valid_to IS NULL FOR UPDATE`, tenant, ci, key.Provider, key.EntityFamily, key.IdentifierType, key.ScopeCiId, key.Generation, key.ProviderInstance)
	if e != nil {
		return e
	}
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var from time.Time
		if e = rows.Scan(&id, &from); e != nil {
			rows.Close()
			return e
		}
		if !at.After(from) {
			rows.Close()
			return failure(409, "STALE_OBSERVATION", "Runtime epoch cannot precede its current alias")
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, id := range ids {
		if _, e = tx.Exec(r.Context(), `UPDATE cmdb.external_ref SET recorded_to=now() WHERE external_ref_id=$1`, id); e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,valid_to,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method) SELECT $2,tenant_id,ci_id,provider,provider_instance,entity_family,identifier_type,normalized_value,raw_value,scope_ci_id,generation,parent_external_ref_id,valid_from,$3,first_seen_at,last_seen_at,evidence_ref,source_revision,verification_state,match_method FROM cmdb.external_ref WHERE external_ref_id=$1`, id, uuid.New(), at)
		if e != nil {
			return e
		}
	}
	return nil
}
