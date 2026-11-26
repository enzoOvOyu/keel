package cmdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

type observationProducer struct {
	ID               uuid.UUID
	Fields, Evidence []string
}

// Registration is a separate privileged command. Intake cannot self-register a
// producer or gain field authority by naming a source in its payload.
func (s *Service) authorizeObservation(r *http.Request, tx pgx.Tx, in contract.CmdbObservationBulkCreate) (observationProducer, error) {
	var p observationProducer
	actor := iam.Current(r)
	permission := networkWritePermission(r)
	if r.Context().Value(provisionSoftwareReview{}) != nil {
		permission = "provision.approve"
	}
	if in.CollectorId == "provision.hardware" || strings.HasPrefix(in.CollectorId, "provision.hardware.") {
		authorized, ok := r.Context().Value(provisionHardwareWrite{}).(string)
		if !ok {
			return p, iam.Denied
		}
		permission = authorized
	}
	if e := s.Projects.CheckEngineeringScope(r.Context(), tx, actor, in.ProjectId, in.DeploymentId, permission, true); e != nil {
		return p, e
	}
	e := tx.QueryRow(r.Context(), `SELECT producer_id,field_paths,approved_evidence_refs FROM cmdb.observation_producer WHERE tenant_id=$1 AND actor_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4 AND source_system=$5 AND collector_id=$6 AND enabled FOR SHARE`, actor.TenantID, actor.UserID, in.ProjectId, in.DeploymentId, in.SourceSystem, in.CollectorId).Scan(&p.ID, &p.Fields, &p.Evidence)
	if e == pgx.ErrNoRows {
		return p, failure(403, "OBSERVATION_PRODUCER_NOT_REGISTERED", "This actor and collector are not registered for this source and scope")
	}
	if e != nil {
		return p, e
	}
	for _, item := range in.Items {
		if !slices.Contains(p.Fields, string(item.FieldPath)) {
			return p, failure(403, "OBSERVATION_FIELD_FORBIDDEN", "Producer is not registered for this field")
		}
		if in.SourceSystem == "manual" && (!slices.Contains(p.Evidence, item.EvidenceRef) || !slices.Contains(p.Evidence, in.EvidenceRef)) {
			return p, failure(403, "OBSERVATION_EVIDENCE_NOT_APPROVED", "Manual corrections require approved evidence")
		}
		target := item.CiId
		// New inventory identities inherit scope from the collected physical parent.
		var exists bool
		if e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.ci WHERE ci_id=$1)`, target).Scan(&exists); e != nil {
			return p, e
		}
		value, _ := item.Value.(map[string]any)
		if !exists && item.FieldPath == "hardware.inventory" && item.ValueState == "VALUE" {
			target, e = uuid.Parse(stringValue(value, "parent_ci_id"))
			if e != nil {
				return p, iam.Invalid
			}
		}
		if e = s.observationCIInScope(r, tx, in, target); e != nil {
			return p, e
		}
		if item.FieldPath == "gpu.mig_hierarchy" && item.ValueState == "VALUE" {
			raw, _ := json.Marshal(item.Value)
			var hierarchy contract.CmdbMIGHierarchyObservation
			if json.Unmarshal(raw, &hierarchy) != nil || hierarchy.ParentGpuCiId != item.CiId {
				return p, iam.Invalid
			}
			if err := validateMIG(hierarchy); err != nil {
				return p, err
			}
			continue
		}
		// All explicit CI references in typed values must remain in the producer's scope.
		var visit func(any) error
		visit = func(v any) error {
			switch v := v.(type) {
			case map[string]any:
				if _, ok := v["identifier_type"]; ok {
					raw, _ := json.Marshal(v)
					var identity contract.CmdbIdentityKey
					if err := json.Unmarshal(raw, &identity); err != nil {
						return iam.Invalid
					}
					if _, err := NormalizeIdentity(identity); err != nil {
						return failure(422, "INVALID_IDENTITY_VALUE", err.Error())
					}
					if identity.ParentExternalRefId != nil {
						var parent uuid.UUID
						if err := tx.QueryRow(r.Context(), `SELECT ci_id FROM cmdb.external_ref WHERE tenant_id=$1 AND external_ref_id=$2`, actor.TenantID, identity.ParentExternalRefId).Scan(&parent); err != nil {
							return iam.Missing
						}
						if err := s.observationCIInScope(r, tx, in, parent); err != nil {
							return err
						}
					}
				}
				if revision, ok := v["model_revision_id"]; ok && revision != nil {
					var visible bool
					if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.model_revision WHERE model_revision_id=$1 AND (tenant_id IS NULL OR tenant_id=$2) AND state IN('published','deprecated'))`, revision, actor.TenantID).Scan(&visible); err != nil {
						return err
					}
					if !visible {
						return iam.Missing
					}
				}
				for key, child := range v {
					if slices.Contains([]string{"parent_ci_id", "scope_ci_id", "from_ci_id", "to_ci_id", "host_ci_id", "interface_ci_id", "port_ci_id", "interface_id", "local_port_id", "remote_port_id", "parent_gpu_ci_id", "component_ci_id", "slot_id"}, key) && child != nil {
						id, err := uuid.Parse(stringValue(v, key))
						if err != nil {
							return iam.Invalid
						}
						if err = s.observationCIInScope(r, tx, in, id); err != nil {
							return err
						}
					}
					if err := visit(child); err != nil {
						return err
					}
				}
			case []any:
				for _, child := range v {
					if err := visit(child); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if e = visit(value); e != nil {
			return p, e
		}
	}
	return p, nil
}
func stringValue(value map[string]any, key string) string { s, _ := value[key].(string); return s }
func (s *Service) observationCIInScope(r *http.Request, tx pgx.Tx, in contract.CmdbObservationBulkCreate, id uuid.UUID) error {
	if _, e := s.authorize(r, tx, id, networkReadPermission(r)); e != nil {
		return e
	}
	var allowed bool
	e := tx.QueryRow(r.Context(), `WITH root AS(SELECT coalesce((SELECT coalesce(ep.asset_id,(SELECT root_asset_id FROM cmdb.hardware_component_period hp WHERE hp.tenant_id=ep.tenant_id AND hp.ci_id=ep.component_id AND hp.recorded_to IS NULL AND tstzrange(hp.valid_from,hp.valid_to,'[)') @> now())) FROM cmdb.termination_point ep WHERE ep.tenant_id=$2 AND ep.ci_id=$1),(SELECT root_asset_id FROM cmdb.hardware_component_period WHERE tenant_id=$2 AND ci_id=$1 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()),$1) id)
 SELECT EXISTS(SELECT 1 FROM root JOIN cmdb.project_ci_assignment a ON a.ci_id=root.id WHERE a.tenant_id=$2 AND a.project_id=$3 AND ($4::uuid IS NULL OR a.deployment_id=$4) AND a.recorded_to IS NULL AND tstzrange(a.valid_from,a.valid_to,'[)') @> now()) OR EXISTS(SELECT 1 FROM root JOIN cmdb.pending_asset_access p ON p.ci_id=root.id WHERE p.tenant_id=$2 AND p.authorization_project_id=$3 AND ($4::uuid IS NULL OR p.authorization_deployment_id=$4) AND p.creator_id=$5 AND p.consumed_at IS NULL)`, id, iam.Current(r).TenantID, in.ProjectId, in.DeploymentId, iam.Current(r).UserID).Scan(&allowed)
	if e != nil {
		return e
	}
	if !allowed {
		return iam.Missing
	}
	return nil
}

func (s *Service) ingestObservations(w http.ResponseWriter, r *http.Request) error {
	var raw json.RawMessage
	if e := iam.Decode(r, &raw); e != nil {
		return e
	}
	value, e := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if e != nil {
		return iam.Invalid
	}
	schema, e := observationSchema()
	if e != nil {
		return e
	}
	if e = schema.Validate(value); e != nil {
		return failure(422, "OBSERVATION_SCHEMA_INVALID", e.Error())
	}
	var in contract.CmdbObservationBulkCreate
	if e = json.Unmarshal(raw, &in); e != nil {
		return iam.Invalid
	}
	seen := map[string]bool{}
	for _, item := range in.Items {
		if seen[item.ItemId] || item.CiId == uuid.Nil {
			return iam.Invalid
		}
		seen[item.ItemId] = true
	}
	result, e := s.ingestObservationBatch(r, in)

	if e != nil {
		return e
	}
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) ingestObservationBatch(r *http.Request, in contract.CmdbObservationBulkCreate) (commandResult, error) {
	return s.command(r, "cmdb.observations.ingest", in, func(tx pgx.Tx, _ uuid.UUID) error { _, err := s.authorizeObservation(r, tx, in); return err }, func(tx pgx.Tx) (commandResult, error) { return s.applyObservationBatch(r, tx, in) })
}
func (s *Service) applyObservationBatch(r *http.Request, tx pgx.Tx, in contract.CmdbObservationBulkCreate) (commandResult, error) {

	producer, err := s.authorizeObservation(r, tx, in)
	if err != nil {
		return commandResult{}, err
	}
	if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, producer.ID.String()); err != nil {
		return commandResult{}, err
	}
	normalized, _ := json.Marshal(in)
	hash := sha256.Sum256(normalized)
	var oldResponse []byte
	var oldID uuid.UUID
	err = tx.QueryRow(r.Context(), `SELECT batch_id,response FROM cmdb.observation_batch WHERE producer_id=$1 AND request_hash=$2 ORDER BY received_at LIMIT 1`, producer.ID, hash[:]).Scan(&oldID, &oldResponse)
	if err == nil {
		return commandResult{Body: oldResponse, Status: 200, ID: oldID}, nil
	}
	if err != pgx.ErrNoRows {
		return commandResult{}, err
	}
	var conflictingBatch *uuid.UUID
	err = tx.QueryRow(r.Context(), `SELECT batch_id FROM cmdb.observation_batch WHERE producer_id=$1 AND source_revision_id=$2 AND source_sequence IS NOT DISTINCT FROM $3 AND source_object_id IS NOT DISTINCT FROM $4 ORDER BY received_at LIMIT 1`, producer.ID, in.SourceRevisionId, in.SourceSequence, in.SourceObjectId).Scan(&oldID)
	if err == nil {
		conflictingBatch = &oldID
	} else if err != pgx.ErrNoRows {
		return commandResult{}, err
	}

	if in.AuthorityPolicyRevision != authorityRevision && in.AuthorityPolicyRevision != networkConfigurationAuthorityRevision {
		return commandResult{}, failure(409, "POLICY_REVISION_MISMATCH", "Read the active authority policy before submitting new observations")
	}
	var policyRaw []byte
	if err = tx.QueryRow(r.Context(), `SELECT policy FROM cmdb.field_authority_policy WHERE revision_id=$1`, in.AuthorityPolicyRevision).Scan(&policyRaw); err != nil {
		return commandResult{}, err
	}
	var policy struct {
		Fields []struct {
			FieldPath      string   `json:"field_path"`
			AllowedSources []string `json:"allowed_sources"`
		}
	}
	if err = json.Unmarshal(policyRaw, &policy); err != nil {
		return commandResult{}, err
	}
	out := contract.CmdbObservationBulkResponse{BatchId: uuid.New(), Items: []contract.CmdbObservationResult{}}
	var conflictID *uuid.UUID
	if conflictingBatch != nil {
		id := uuid.New()
		conflictID = &id
	}
	rows := make([][]any, 0, len(in.Items))
	for _, item := range in.Items {
		id := uuid.New()
		status, code, message := "candidate", "", "Retained for authorized reconciliation; canonical facts are unchanged"
		allowed := false
		for _, rule := range policy.Fields {
			if rule.FieldPath == string(item.FieldPath) {
				allowed = slices.Contains(rule.AllowedSources, string(in.SourceSystem))
			}
		}
		switch {
		case conflictID != nil:
			status, code, message = "conflict", "OBSERVATION_SOURCE_CONFLICT", "Same source revision and sequence carry different content; retained for resolution"
		case !allowed:
			status, code, message = "rejected", "OBSERVATION_SOURCE_FORBIDDEN", "Source is not authoritative for this field"
		case item.FactState == "verified":
			status, code, message = "rejected", "VERIFICATION_RECORD_REQUIRED", "An authorized verification record is required; JSON cannot declare verification"
		case item.ValueState == "EXPLICIT_CLEAR":
			status, code, message = "rejected", "FIELD_CLEAR_FORBIDDEN", "Active policy does not allow clearing this field"
		}
		if status == "candidate" {
			var later bool
			err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.fact_observation o JOIN cmdb.observation_batch b USING(batch_id) WHERE b.producer_id=$1 AND o.ci_id=$2 AND o.field_path=$3 AND o.status IN('candidate','historical','accepted') AND o.observed_at>$4 AND ($3<>'software.installed' OR o.assertion#>>'{value,software_family}'=$5::jsonb->>'software_family') AND ($3<>'network.interface_state' OR o.assertion#>>'{value,interface_id}'=$5::jsonb->>'interface_id') AND ($3<>'topology.relationship' OR (o.assertion->'value'->>'relation_type'=$5::jsonb->>'relation_type' AND o.assertion->'value'->>'from_ci_id'=$5::jsonb->>'from_ci_id' AND o.assertion->'value'->>'to_ci_id'=$5::jsonb->>'to_ci_id')))`, producer.ID, item.CiId, item.FieldPath, item.ObservedAt, item.Value).Scan(&later)
			if err != nil {
				return commandResult{}, err
			}
			if later {
				status, message = "historical", "Retained as an older source assertion; current facts are unchanged"
			}
		}
		if status == "candidate" && r.Context().Value(networkDiscoveryKey{}) != nil {
			if err = s.materializeNetworkObservation(r, tx, item); err != nil {
				return commandResult{}, err
			}
			status = "accepted"
			message = "Applied by the authorized Fabric discovery domain service"
		}
		if status == "candidate" && r.Context().Value(provisionSoftwareReview{}) != nil && item.FieldPath == "network.interface_state" {
			id := stringValue(item.Value.(map[string]any), "interface_id")
			var later bool
			err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.network_interface_state_period
			 WHERE tenant_id=$1 AND interface_id=$2 AND recorded_to IS NULL AND valid_to IS NULL AND valid_from >= $3)`,
				iam.Current(r).TenantID, id, item.ObservedAt).Scan(&later)
			if err != nil {
				return commandResult{}, err
			}
			if later {
				status, message = "historical", "Retained as an older endpoint observation"
			} else {
				if err := s.materializeNetworkObservation(r, tx, item); err != nil {
					return commandResult{}, err
				}
				status, message = "accepted", "Recorded by an authorized Provision baseline review"
			}
		}
		if status == "candidate" && (r.Context().Value(provisionSoftwareReview{}) != nil || r.Context().Value(provisionHardwareWrite{}) != nil) &&
			item.FieldPath == "software.installed" && item.ValueState == "VALUE" {
			status, code, message, err = installedSoftwareDisposition(r.Context(), tx, *iam.Current(r), item)
			if err != nil {
				return commandResult{}, err
			}
		}

		receipt := contract.CmdbObservationResult{ItemId: item.ItemId, ObservationId: &id, ConflictId: conflictID, Status: contract.CmdbObservationResultStatus(status), AuthorityPolicyRevision: in.AuthorityPolicyRevision, Message: message}
		if code != "" {
			receipt.ErrorCode = &code
		}
		out.Items = append(out.Items, receipt)
		assertion, _ := json.Marshal(item)
		rows = append(rows, []any{id, *iam.Current(r).TenantID, out.BatchId, item.ItemId, item.CiId, string(item.FieldPath), string(item.ValueState), string(item.FactState), assertion, item.ObservedAt, status, receipt.ErrorCode})
	}
	response, _ := json.Marshal(out)
	_, err = tx.Exec(r.Context(), `INSERT INTO cmdb.observation_batch(batch_id,tenant_id,producer_id,source_revision_id,source_sequence,source_object_id,request_hash,response,collector_version,observed_at,payload_hash,schema_version,evidence_ref,authority_policy_revision) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, out.BatchId, iam.Current(r).TenantID, producer.ID, in.SourceRevisionId, in.SourceSequence, in.SourceObjectId, hash[:], response, in.CollectorVersion, in.ObservedAt, in.PayloadHash, in.SchemaVersion, in.EvidenceRef, in.AuthorityPolicyRevision)
	if err != nil {
		return commandResult{}, err
	}
	if conflictID != nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO cmdb.observation_source_conflict(conflict_id,tenant_id,original_batch_id,conflicting_batch_id) VALUES($1,$2,$3,$4)`, conflictID, iam.Current(r).TenantID, conflictingBatch, out.BatchId)
		if err != nil {
			return commandResult{}, err
		}
	}
	_, err = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "fact_observation"}, []string{"observation_id", "tenant_id", "batch_id", "item_id", "ci_id", "field_path", "value_state", "fact_state", "assertion", "observed_at", "status", "error_code"}, pgx.CopyFromRows(rows))
	if err != nil {
		return commandResult{}, err
	}
	// Candidate identity is separate from canonical CI; identifiers remain in immutable typed assertions.
	_, err = tx.Exec(r.Context(), `INSERT INTO cmdb.identity_candidate(candidate_id,tenant_id,proposed_ci_id,parent_ci_id) SELECT observation_id,tenant_id,ci_id,(assertion->'value'->>'parent_ci_id')::uuid FROM cmdb.fact_observation WHERE batch_id=$1 AND field_path='hardware.inventory' AND value_state='VALUE' AND status='candidate' AND jsonb_array_length(assertion->'value'->'external_refs')>0`, out.BatchId)
	if err != nil {
		return commandResult{}, err
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO cmdb.identity_candidate(candidate_id,tenant_id,proposed_ci_id,parent_ci_id) SELECT o.observation_id,o.tenant_id,o.ci_id,o.ci_id FROM cmdb.fact_observation o JOIN cmdb.asset a USING(tenant_id,ci_id) WHERE o.batch_id=$1 AND o.field_path='identity.external_ref' AND o.value_state='VALUE' AND o.status='candidate'`, out.BatchId)
	return commandResult{Body: response, Status: 200, ID: out.BatchId}, err
}
