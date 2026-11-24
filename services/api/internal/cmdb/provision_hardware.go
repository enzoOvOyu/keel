package cmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

type provisionHardwareWrite struct{}

type ProvisionHardwareReadback struct {
	OperationID, AssetID uuid.UUID
	ObservedAt           time.Time
	Versions             map[string]string
	Simulator            bool
}

// CheckProvisionHardwareIdentity keeps a conflicting BMC serial from taking
// over the verified identity of a project CI.
func (s *Service) CheckProvisionHardwareIdentity(ctx context.Context, p iam.Principal, asset, system uuid.UUID, serial string) error {
	var conflict bool
	err := s.IAM.Pool.QueryRow(ctx, `
SELECT coalesce(bool_or(found AND NOT matches),false) FROM (
 SELECT bool_or(true) AS found,bool_or(
 CASE identifier_type WHEN 'serial_number' THEN lower(normalized_value)=lower($3)
 ELSE lower(normalized_value)=$4 END) AS matches
 FROM cmdb.external_ref WHERE tenant_id=$1 AND ci_id=$2 AND verification_state='verified'
   AND (identifier_type='serial_number' OR (identifier_type='redfish_id'
     AND normalized_value ~* '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'))
   AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now()
 GROUP BY identifier_type
) identities`, p.TenantID, asset, strings.TrimSpace(serial), system.String()).Scan(&conflict)
	if err == nil && conflict {
		return failure(409, "BMC_CI_IDENTITY_CONFLICT", "Discovered identity differs from this CI's verified identity")
	}
	return err
}

// ApplyProvisionHardwareReadback appends only supported observed host software
// families. Component and BIOS attribute details remain in the owning operation.
func (s *Service) ApplyProvisionHardwareReadback(ctx context.Context, p iam.Principal, in ProvisionHardwareReadback) (out c.CmdbObservationBulkResponse, err error) {
	if p.TenantID == nil || p.ProjectID == nil || in.OperationID == uuid.Nil || in.AssetID == uuid.Nil || in.ObservedAt.IsZero() {
		return out, iam.Invalid
	}
	observed := in.ObservedAt.UTC().Truncate(time.Microsecond)
	if observed.After(time.Now()) {
		return out, iam.Invalid
	}
	source := "provision.hardware"
	if in.Simulator {
		source = "provision.hardware.sim"
	}
	evidence := fmt.Sprintf("keel://projects/%s/provision/hardware/operations/%s?asset_id=%s", p.ProjectID, in.OperationID, in.AssetID)
	items := []c.CmdbObservationItem{}
	for _, family := range []string{"bios", "bmc_firmware", "gpu_firmware", "nic_firmware", "dpu_firmware"} {
		if version := strings.TrimSpace(in.Versions[family]); version != "" {
			items = append(items, c.CmdbObservationItem{ItemId: family, CiId: in.AssetID, FieldPath: "software.installed",
				Value:      map[string]any{"software_family": family, "version": version, "component_ci_id": nil},
				ObservedAt: observed, ValueState: "VALUE", FactState: "observed", EvidenceRef: evidence})
		}
	}
	if len(items) == 0 {
		return out, iam.Invalid
	}
	target := in.AssetID.String()
	batch := c.CmdbObservationBulkCreate{ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, SourceSystem: "redfish",
		CollectorId: source, CollectorVersion: "1", SourceRevisionId: in.OperationID.String(), SourceObjectId: &target,
		ObservedAt: observed, EvidenceRef: evidence, SchemaVersion: "cmdb.observation.v1", AuthorityPolicyRevision: authorityRevision,
		Items: items, PayloadHash: revisionHash(items)}
	return s.recordProvisionHardwareObservation(ctx, p, in.AssetID, batch, "provision.hardware.execute", "software.installed")
}

func (s *Service) RecordProvisionBMCIdentity(ctx context.Context, p iam.Principal, asset, binding uuid.UUID, endpoint, systemID string, observed time.Time, simulator bool) (out c.CmdbObservationBulkResponse, err error) {
	if p.TenantID == nil || p.ProjectID == nil || asset == uuid.Nil || binding == uuid.Nil || observed.IsZero() {
		return out, iam.Invalid
	}
	id, err := uuid.Parse(systemID)
	if err != nil || id == uuid.Nil {
		return out, iam.Invalid
	}
	var family string
	if err := s.IAM.Pool.QueryRow(ctx, `SELECT asset_type FROM cmdb.asset WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, asset).Scan(&family); err != nil {
		return out, err
	}
	observed = observed.UTC().Truncate(time.Microsecond)
	if observed.After(time.Now()) {
		return out, iam.Invalid
	}
	collector := "provision.hardware.identity"
	if simulator {
		collector = "provision.hardware.sim.identity"
	}
	evidence := fmt.Sprintf("keel://projects/%s/provision/hardware/%s?binding=%s", p.ProjectID, asset, binding)
	identity := map[string]any{"provider": "redfish", "provider_instance": endpoint, "entity_family": family,
		"identifier_type": "redfish_id", "identifier_value": id.String(), "scope_ci_id": nil, "generation": nil, "parent_external_ref_id": nil}
	items := []c.CmdbObservationItem{{ItemId: "system_uuid", CiId: asset, FieldPath: "identity.external_ref",
		Value: identity, ValueState: "VALUE", FactState: "observed", ObservedAt: observed, EvidenceRef: evidence}}
	target := asset.String()
	batch := c.CmdbObservationBulkCreate{ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, SourceSystem: "redfish",
		CollectorId: collector, CollectorVersion: "1", SourceRevisionId: binding.String(), SourceObjectId: &target,
		ObservedAt: observed, EvidenceRef: evidence, SchemaVersion: "cmdb.observation.v1", AuthorityPolicyRevision: authorityRevision,
		Items: items, PayloadHash: revisionHash(items)}
	return s.recordProvisionHardwareObservation(ctx, p, asset, batch, "provision.oob.manage", "identity.external_ref")
}

func (s *Service) recordProvisionHardwareObservation(ctx context.Context, p iam.Principal, asset uuid.UUID, batch c.CmdbObservationBulkCreate, permission, field string) (out c.CmdbObservationBulkResponse, err error) {
	r := importContext(context.WithValue(ctx, provisionHardwareWrite{}, permission), &p)
	r.Header.Set("Idempotency-Key", batch.CollectorId+":"+batch.SourceRevisionId+":"+asset.String())
	auth := func(tx pgx.Tx, _ uuid.UUID) error {
		if err := s.Projects.CheckEngineeringScope(ctx, tx, &p, *p.ProjectID, p.DeploymentID, permission, true); err != nil {
			return err
		}
		return s.observationCIInScope(r, tx, batch, asset)
	}
	receipt, err := s.command(r, "cmdb.provision.hardware.readback", batch, auth, func(tx pgx.Tx) (commandResult, error) {
		if err := auth(tx, asset); err != nil {
			return commandResult{}, err
		}
		_, err := tx.Exec(ctx, `INSERT INTO cmdb.observation_producer(producer_id,tenant_id,actor_id,project_id,deployment_id,source_system,collector_id,field_paths)
		 VALUES($1,$2,$3,$4,$5,'redfish',$6,ARRAY[$7::text])
		 ON CONFLICT(tenant_id,actor_id,project_id,deployment_id,source_system,collector_id) DO NOTHING`,
			uuid.New(), p.TenantID, p.UserID, p.ProjectID, p.DeploymentID, batch.CollectorId, field)
		if err != nil {
			return commandResult{}, err
		}
		return s.applyObservationBatch(r, tx, batch)
	})
	if err == nil {
		err = json.Unmarshal(receipt.Body, &out)
	}
	return
}
