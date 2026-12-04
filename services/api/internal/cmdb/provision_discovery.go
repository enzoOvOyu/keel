package cmdb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

type ProvisionGPUFact struct {
	UUID   string `json:"uuid"`
	PCIBDF string `json:"pci_bdf"`
	Name   string `json:"name,omitempty"`
	Slot   string `json:"slot,omitempty"`
}

// ProvisionComponentFact is the observed subset suitable for CMDB identity
// resolution. Source-specific evidence remains available on the baseline run.
type ProvisionComponentFact struct {
	ComponentType, Source, Vendor, Model, PartNumber, Serial, Slot, PCIBDF, IBGUID string
	CapacityBytes                                                                  *int64 `json:",omitempty"`
}

type ReviewedProvisionDiscovery struct {
	PlanningRevision          uuid.UUID            `json:",omitempty,omitzero"`
	PortBindings              map[string]uuid.UUID `json:",omitempty"`
	AssetID, FlowID, ReviewID uuid.UUID
	ObservedAt                time.Time
	Serial, BootID            string
	Manufacturer              string
	Software                  map[string]string
	GPU                       []ProvisionGPUFact
	Hardware                  []ProvisionComponentFact
	Interfaces                []ProvisionInterfaceFact `json:",omitempty"`
}

type provisionSoftwareReview struct{}

// ApplyReviewedProvisionDiscovery is an owning, trusted application command.
// Explicit review records observed software and reconciles applicable physical
// identities. Contradictions retain the original evidence for adjudication.
func (s *Service) ApplyReviewedProvisionDiscovery(ctx context.Context, p iam.Principal, in ReviewedProvisionDiscovery) (out c.CmdbObservationBulkResponse, err error) {
	if p.ProjectID == nil || p.TenantID == nil || in.AssetID == uuid.Nil || in.FlowID == uuid.Nil ||
		in.ReviewID == uuid.Nil || in.ObservedAt.IsZero() || strings.TrimSpace(in.Serial) == "" || len(in.GPU) > 128 || len(in.Hardware) > 176 || len(in.Interfaces) > 64 {
		return out, iam.Invalid
	}
	in.ObservedAt = in.ObservedAt.UTC().Truncate(time.Microsecond)
	if in.ObservedAt.After(time.Now().UTC()) {
		return out, iam.Invalid
	}
	evidence := fmt.Sprintf("keel://flows/jobs/%s?asset_id=%s", in.FlowID, in.AssetID)
	source, target := in.ReviewID.String(), in.AssetID.String()
	collector, version := "provision.baseline", "1"
	provenance := c.CmdbProvenanceRef{SourceSystem: "provision", CollectorId: &collector, CollectorVersion: &version,
		SourceObjectId: &target, SourceRevisionId: source, EvidenceRef: evidence, ObservedAt: in.ObservedAt, AuthorityPolicyRevision: authorityRevision}
	r := importContext(context.WithValue(ctx, provisionSoftwareReview{}, networkDiscoverySource{Provenance: provenance}), &p)
	r.Header.Set("Idempotency-Key", "provision:discovery:"+in.ReviewID.String())
	add := func(id string, ci uuid.UUID, field c.CmdbObservationField, value any) c.CmdbObservationItem {
		return c.CmdbObservationItem{ItemId: id, CiId: ci, FieldPath: field, Value: value, ValueState: "VALUE", FactState: "observed",
			ObservedAt: in.ObservedAt, EvidenceRef: evidence}
	}
	items := []c.CmdbObservationItem{}
	for _, family := range []string{"bios", "bmc_firmware", "gpu_firmware", "nic_firmware", "dpu_firmware", "os", "kernel", "gpu_driver", "cuda", "nccl", "nic_driver", "ofed", "doca"} {
		if version := strings.TrimSpace(in.Software[family]); version != "" {
			items = append(items, add("software/"+family, in.AssetID, "software.installed", map[string]any{"software_family": family, "version": version, "component_ci_id": nil}))
		}
	}
	// The reported manufacturer, rather than the selected model, scopes a
	// serial candidate. Unknown vendor labels can still be adjudicated manually.
	if vendor := strings.TrimSpace(in.Manufacturer); vendor != "" {
		var maker uuid.UUID
		var family string
		e := s.IAM.Pool.QueryRow(ctx, `SELECT m.manufacturer_id,a.asset_type
		 FROM cmdb.asset a JOIN cmdb.manufacturer m ON lower(m.name)=lower($3) OR m.normalized_name=lower($3)
		 WHERE a.tenant_id=$1 AND a.ci_id=$2 AND a.asset_type IN ('server','management_server','storage','storage_appliance','compute_tray')
		 ORDER BY (lower(m.name)=lower($3)) DESC,m.manufacturer_id LIMIT 1`,
			p.TenantID, in.AssetID, vendor).Scan(&maker, &family)
		if e != nil && e != pgx.ErrNoRows {
			return out, e
		}
		if e == nil {
			items = append(items, add("identity/serial", in.AssetID, "identity.external_ref", map[string]any{
				"provider": "provision", "entity_family": family, "identifier_type": "serial_number",
				"identifier_value": strings.TrimSpace(in.Serial), "manufacturer_id": maker,
				"provider_instance": nil, "scope_ci_id": nil, "generation": nil, "parent_external_ref_id": nil,
			}))
		}
	}
	matches, err := s.provisionInventoryObservations(ctx, p, in)
	if err != nil {
		return out, err
	}
	if len(items)+len(matches)+len(in.Interfaces) > 200 {
		return out, failure(422, "PROVISION_OBSERVATION_LIMIT", "The approved capture exceeds the CMDB observation batch limit")
	}
	for _, component := range matches {
		raw, err := json.Marshal(component.Observation)
		if err != nil {
			return out, err
		}
		var value map[string]any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return out, err
		}
		items = append(items, add(component.Item, component.CI, "hardware.inventory", value))
	}
	if len(items) == 0 {
		return out, iam.Invalid
	}
	hash := revisionHash(items)
	if len(in.Interfaces) > 0 {
		// 端点解析依赖当前已登记身份。重放用原始采集值核对，不重新分配界面身份。
		hash = revisionHash([]any{items, in.Interfaces})
	}
	batch := c.CmdbObservationBulkCreate{ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, SourceSystem: "provision", CollectorId: collector,
		CollectorVersion: version, SourceRevisionId: source, SourceObjectId: &target, ObservedAt: in.ObservedAt, PayloadHash: hash,
		EvidenceRef: evidence, SchemaVersion: "cmdb.observation.v1", AuthorityPolicyRevision: authorityRevision, Items: items}
	authorize := func(tx pgx.Tx, _ uuid.UUID) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, &p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
			return err
		}
		return s.observationCIInScope(r, tx, batch, in.AssetID)
	}
	receipt, err := s.command(r, "cmdb.provision.discovery.review", in, authorize, func(tx pgx.Tx) (commandResult, error) {
		if err := authorize(tx, in.AssetID); err != nil {
			return commandResult{}, err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "cmdb:provision:"+source); err != nil {
			return commandResult{}, err
		}
		var previous []byte
		var previousID uuid.UUID
		var previousHash string
		err := tx.QueryRow(ctx, `SELECT b.batch_id,b.payload_hash,b.response FROM cmdb.observation_batch b JOIN cmdb.observation_producer producer USING(producer_id)
         WHERE b.tenant_id=$1 AND b.source_revision_id=$2 AND b.source_object_id=$3 AND producer.project_id=$4
          AND producer.deployment_id IS NOT DISTINCT FROM $5::uuid AND producer.source_system='provision' AND producer.collector_id=$6`,
			p.TenantID, source, target, p.ProjectID, p.DeploymentID, batch.CollectorId).Scan(&previousID, &previousHash, &previous)
		if err == nil {
			if previousHash != batch.PayloadHash {
				return commandResult{}, iam.Conflict
			}
			return commandResult{Body: previous, Status: 200, ID: previousID}, nil
		}
		if err != pgx.ErrNoRows {
			return commandResult{}, err
		}

		// Bind the reviewer to this fixed collector and narrow field list, as with
		// trusted Fabric discovery. The public observation API cannot set this context.
		_, err = tx.Exec(ctx, `INSERT INTO cmdb.observation_producer AS registered(producer_id,tenant_id,actor_id,project_id,deployment_id,source_system,collector_id,field_paths)
		  VALUES($1,$2,$3,$4,$5,'provision',$6,ARRAY['software.installed','hardware.inventory','identity.external_ref','network.interface_state'])
		  ON CONFLICT(tenant_id,actor_id,project_id,deployment_id,source_system,collector_id) DO UPDATE
		    SET field_paths=array_append(registered.field_paths,'network.interface_state')
		    WHERE NOT 'network.interface_state'=ANY(registered.field_paths)`,
			uuid.New(), p.TenantID, p.UserID, p.ProjectID, p.DeploymentID, batch.CollectorId)
		if err != nil {
			return commandResult{}, err
		}
		network, err := s.provisionHostInterfaces(r, tx, in, evidence)
		if err != nil {
			return commandResult{}, err
		}
		for _, iface := range network {
			value := map[string]any{"interface_id": iface.InterfaceId.String(), "mac_address": iface.MacAddress, "oper_state": string(iface.OperState), "oper_speed_bps": iface.OperSpeedBps}
			if iface.ObservedCidrs != nil {
				value["observed_cidrs"] = *iface.ObservedCidrs
			}
			if iface.ObservedRoutes != nil {
				value["observed_routes"] = *iface.ObservedRoutes
			}
			batch.Items = append(batch.Items, add("interface/"+iface.InterfaceId.String(), in.AssetID, "network.interface_state", value))
		}
		if err := validateProvisionObservation(batch); err != nil {
			return commandResult{}, err
		}
		result, err := s.applyObservationBatch(r, tx, batch)
		if err != nil || !s.IAM.AllowedWithDB(ctx, tx, p.UserID, "cmdb.assets.update", p.TenantID, p.ProjectID, p.DeploymentID) {
			return result, err
		}
		return result, s.reconcileApprovedProvisionInventory(r, tx, result.Body)
	})
	if err == nil {
		err = json.Unmarshal(receipt.Body, &out)
	}
	if err == nil {
		actionable := make(map[string]bool, len(out.Items))
		for _, item := range out.Items {
			actionable[item.ItemId] = item.Status == "candidate" || item.Status == "accepted"
		}
		var confirmed []provisionInventoryItem
		for _, item := range matches {
			if actionable[item.Item] {
				confirmed = append(confirmed, item)
			}
		}
		err = s.linkReviewedProvisionInventory(ctx, p, in, confirmed, evidence)
	}
	if err == nil {
		err = s.applyProvisionInventoryDecisions(ctx, p, out.Items)
	}
	return
}

// 采集回执的初始候选状态保留在 CMDB。给 Provision 返回已完成身份裁决后的状态。
func (s *Service) applyProvisionInventoryDecisions(ctx context.Context, actor iam.Principal, items []c.CmdbObservationResult) error {
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		if item.Status == "candidate" && item.ObservationId != nil {
			ids = append(ids, *item.ObservationId)
		}
	}
	resolved, err := s.ProvisionResolvedObservationIDs(ctx, actor, ids)
	if err != nil {
		return err
	}
	accepted := make(map[uuid.UUID]bool, len(resolved))
	for _, id := range resolved {
		accepted[id] = true
	}
	for i := range items {
		if item := &items[i]; item.ObservationId != nil && accepted[*item.ObservationId] {
			item.Status, item.Message = "accepted", "Resolved to a canonical CI by CMDB"
			item.ConflictId, item.ErrorCode = nil, nil
		}
	}
	return nil
}

func (s *Service) ProvisionResolvedObservationIDs(ctx context.Context, actor iam.Principal, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT d.observation_id FROM cmdb.identity_decision d
		JOIN cmdb.fact_observation o ON o.tenant_id=d.tenant_id AND o.observation_id=d.observation_id
		JOIN cmdb.observation_batch b ON b.tenant_id=o.tenant_id AND b.batch_id=o.batch_id
		JOIN cmdb.observation_producer p ON p.tenant_id=b.tenant_id AND p.producer_id=b.producer_id
		WHERE d.tenant_id=$1 AND p.project_id=$2 AND p.deployment_id IS NOT DISTINCT FROM $3::uuid
		 AND p.source_system='provision' AND d.observation_id=ANY($4::uuid[]) AND d.decision IN ('same_ci','separate_ci')`,
		actor.TenantID, actor.ProjectID, actor.DeploymentID, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func validateProvisionObservation(batch c.CmdbObservationBulkCreate) error {
	raw, err := json.Marshal(batch)
	if err != nil {
		return err
	}
	payload, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	schema, err := observationSchema()
	if err != nil {
		return err
	}
	if err = schema.Validate(payload); err != nil {
		return failure(422, "OBSERVATION_SCHEMA_INVALID", err.Error())
	}
	return nil
}

// installedSoftwareDisposition keeps later observations and separately verified
// values intact. Explicit review authorizes an append, never a verified rewrite.
func installedSoftwareDisposition(ctx context.Context, tx pgx.Tx, p iam.Principal, item c.CmdbObservationItem) (status, code, message string, err error) {
	value := item.Value.(map[string]any)
	var newer, locked bool
	err = tx.QueryRow(ctx, `SELECT
	 EXISTS(SELECT 1 FROM cmdb.fact_observation WHERE tenant_id=$1 AND ci_id=$2 AND field_path='software.installed' AND status='accepted'
		 AND assertion#>>'{value,software_family}'=$3 AND observed_at>$4),
	 EXISTS(SELECT 1 FROM cmdb.fact_observation WHERE tenant_id=$1 AND ci_id=$2 AND field_path='software.installed' AND status='accepted'
		 AND fact_state='verified' AND assertion#>>'{value,software_family}'=$3 AND assertion#>>'{value,version}'<>$5)`,
		p.TenantID, item.CiId, value["software_family"], item.ObservedAt, value["version"]).Scan(&newer, &locked)
	switch {
	case newer:
		return "historical", "", "A later formal installation observation exists", err
	case locked:
		return "candidate", "VERIFIED_SOFTWARE_CONFLICT", "The observation differs from a verified value and awaits adjudication", err
	default:
		return "accepted", "", "Observed software recorded by an authorized Provision review", err
	}
}

type ProvisionDeliveryEvidence struct {
	AssetID     uuid.UUID   `json:"asset_id"`
	Serial      string      `json:"serial"`
	SoftwareIDs []uuid.UUID `json:"software_ids"`
	NetworkIDs  []uuid.UUID `json:"network_ids,omitempty"`
	GPUUUIDs    []string    `json:"gpu_uuids"`
}

// CheckProvisionDeliveryEvidence requires formal identities and the exact receipts.
// Discovery candidates do not count even if the device execution succeeded.
func (s *Service) CheckProvisionDeliveryEvidence(ctx context.Context, p iam.Principal, targets []ProvisionDeliveryEvidence) error {
	if p.ProjectID == nil || len(targets) == 0 {
		return iam.Invalid
	}
	ids := make([]uuid.UUID, 0, len(targets))
	for _, target := range targets {
		ids = append(ids, target.AssetID)
	}
	if err := s.ValidateExecutionTargets(ctx, p, *p.ProjectID, p.DeploymentID, ids, []string{}); err != nil {
		return err
	}
	input, _ := json.Marshal(targets)
	var ok bool
	err := s.IAM.Pool.QueryRow(ctx, `WITH wanted AS (
	  SELECT * FROM jsonb_to_recordset($2::jsonb) AS x(asset_id uuid,serial text,software_ids uuid[],gpu_uuids text[],network_ids uuid[]))
	 SELECT NOT EXISTS(SELECT 1 FROM wanted w WHERE
	   NOT EXISTS(SELECT 1 FROM cmdb.external_ref e WHERE e.tenant_id=$1 AND e.ci_id=w.asset_id
		   AND e.identifier_type='serial_number' AND lower(e.normalized_value)=lower(w.serial) AND e.verification_state NOT IN('candidate','rejected')
		   AND e.recorded_to IS NULL AND tstzrange(e.valid_from,e.valid_to,'[)') @> now())
	   OR cardinality(w.software_ids)<2
	   OR EXISTS(SELECT 1 FROM unnest(w.software_ids) AS software(id) WHERE NOT EXISTS(
		  SELECT 1 FROM cmdb.fact_observation o WHERE o.tenant_id=$1 AND o.observation_id=software.id AND o.ci_id=w.asset_id
		   AND o.status='accepted' AND o.field_path='software.installed'
		   AND NOT EXISTS(SELECT 1 FROM cmdb.fact_observation latest WHERE latest.tenant_id=o.tenant_id AND latest.ci_id=o.ci_id
		    AND latest.field_path=o.field_path AND latest.status='accepted' AND latest.observed_at>o.observed_at
		    AND latest.assertion#>>'{value,software_family}'=o.assertion#>>'{value,software_family}')))
	   OR EXISTS(SELECT 1 FROM unnest(w.network_ids) AS net(id) WHERE NOT EXISTS(
			SELECT 1 FROM cmdb.fact_observation o JOIN cmdb.network_interface_state_period st ON st.tenant_id=o.tenant_id
			AND st.interface_id=(o.assertion#>>'{value,interface_id}')::uuid AND st.valid_from=o.observed_at AND st.recorded_to IS NULL AND st.valid_to IS NULL
			WHERE o.tenant_id=$1 AND o.observation_id=net.id AND o.ci_id=w.asset_id AND o.status='accepted' AND o.field_path='network.interface_state'))
	   OR EXISTS(SELECT 1 FROM unnest(w.gpu_uuids) AS gpu(id) WHERE NOT EXISTS(
		  SELECT 1 FROM cmdb.hardware_component_period p JOIN cmdb.external_ref e ON e.tenant_id=p.tenant_id AND e.ci_id=p.ci_id
		   WHERE p.tenant_id=$1 AND p.root_asset_id=w.asset_id AND p.recorded_to IS NULL
		    AND tstzrange(p.valid_from,p.valid_to,'[)') @> now() AND p.fact_state IN('observed','verified')
		    AND e.identifier_type='gpu_uuid' AND lower(e.normalized_value)=lower(gpu.id) AND e.verification_state NOT IN('candidate','rejected')
		    AND e.recorded_to IS NULL AND tstzrange(e.valid_from,e.valid_to,'[)') @> now())))`, p.TenantID, input).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return failure(409, "PROVISION_DELIVERY_FACTS_INCOMPLETE", "Reconcile the retained serial, actual GPU identities and current accepted software before delivery")
	}
	return nil
}

func (s *Service) VerifyProvisionDeliverySnapshot(ctx context.Context, p iam.Principal, revision uuid.UUID, targets []ProvisionDeliveryEvidence) error {
	if _, err := s.ReadRevision(ctx, p, revision); err != nil {
		return err
	}
	input, _ := json.Marshal(targets)
	var complete bool
	// 按快照一次读取三类凭证，再做集合差，避免为每张 GPU 重扫固定快照。
	err := s.IAM.Pool.QueryRow(ctx, `WITH wanted AS (
	 SELECT * FROM jsonb_to_recordset($3::jsonb) AS x(asset_id uuid,serial text,software_ids uuid[],gpu_uuids text[],network_ids uuid[])
	), identity_refs AS MATERIALIZED (
	 SELECT e.ci_id,e.identifier_type,e.normalized_value
	 FROM cmdb.revision_member r JOIN cmdb.external_ref e ON e.tenant_id=r.tenant_id AND e.external_ref_id=r.external_refs_ref
	 WHERE r.tenant_id=$1 AND r.revision_id=$2 AND r.section='external_refs'
	   AND e.identifier_type IN('serial_number','gpu_uuid') AND e.verification_state NOT IN('candidate','rejected')
	), missing_serials AS (
	 SELECT asset_id,upper(serial) FROM wanted
	 EXCEPT
	 SELECT ci_id,upper(normalized_value) FROM identity_refs WHERE identifier_type='serial_number'
	), missing_software AS (
	 SELECT unnest(software_ids || coalesce(network_ids,ARRAY[]::uuid[])) FROM wanted
	 EXCEPT
	 SELECT observations_ref FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2 AND section='observations'
	), missing_network_states AS (
	 SELECT o.ci_id,(o.assertion#>>'{value,interface_id}')::uuid,o.observed_at FROM wanted w
	   CROSS JOIN LATERAL unnest(w.network_ids) n(id) JOIN cmdb.fact_observation o ON o.tenant_id=$1 AND o.observation_id=n.id
	 EXCEPT
	 SELECT r.object_id,p.interface_id,p.valid_from FROM cmdb.revision_network_member r
	  JOIN cmdb.network_interface_state_period p ON p.tenant_id=r.tenant_id AND p.period_id=r.interface_state_ref
	  WHERE r.tenant_id=$1 AND r.revision_id=$2 AND r.section='network_interface_states'
	), missing_gpus AS (
	 SELECT w.asset_id,lower(gpu.id) FROM wanted w CROSS JOIN LATERAL unnest(w.gpu_uuids) gpu(id)
	 EXCEPT
	 SELECT h.root_asset_id,lower(refs.normalized_value)
	 FROM cmdb.revision_member r
	 JOIN cmdb.hardware_component_period h ON h.tenant_id=r.tenant_id AND h.period_id=r.components_ref
	 JOIN identity_refs refs ON refs.ci_id=h.ci_id AND refs.identifier_type='gpu_uuid'
	 WHERE r.tenant_id=$1 AND r.revision_id=$2 AND r.section='components' AND h.fact_state IN('observed','verified')
	)
	SELECT NOT EXISTS(
	 SELECT 1 FROM missing_serials UNION ALL SELECT 1 FROM missing_software UNION ALL SELECT 1 FROM missing_gpus UNION ALL SELECT 1 FROM missing_network_states
	)`, p.TenantID, revision, input).Scan(&complete)
	if err != nil {
		return err
	}
	if !complete {
		return failure(409, "PROVISION_DELIVERY_SNAPSHOT_MISMATCH", "The actual engineering snapshot is missing reviewed device facts")
	}
	return nil
}
