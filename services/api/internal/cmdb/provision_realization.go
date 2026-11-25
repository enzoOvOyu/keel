package cmdb

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

// A Provision approval can link an already canonical physical identity to an
// exact current expectation when the reviewer also has CMDB write permissions.
func (s *Service) linkReviewedProvisionInventory(ctx context.Context, p iam.Principal, in ReviewedProvisionDiscovery,
	items []provisionInventoryItem, evidence string) error {
	var withModel []provisionInventoryItem
	for _, item := range items {
		if item.Observation.ModelRevisionId != nil {
			withModel = append(withModel, item)
		}
	}
	if len(withModel) == 0 || !s.IAM.Allowed(ctx, p.UserID, "cmdb.assets.update", p.TenantID, p.ProjectID, p.DeploymentID) {
		return nil
	}
	r := importContext(iam.WithEngineeringAudit(ctx, p.ProjectID, p.DeploymentID), &p)
	return s.IAM.Transaction(r, "cmdb.provision.discovery.realize", in.AssetID.String(), func(tx pgx.Tx) error {
		if _, err := s.authorize(r, tx, in.AssetID, "cmdb.assets.update"); err != nil {
			if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
				return nil
			}
			return err
		}
		if err := s.writeScope(r, tx, in.AssetID); err != nil {
			return err
		}
		tenant := *p.TenantID
		ci, err := database.New(tx).CMDBLockCI(ctx, database.CMDBLockCIParams{TenantID: tenant, CiID: in.AssetID})
		if err != nil {
			return err
		}
		collector, version, object := "provision.baseline", "1", in.AssetID.String()
		source := c.CmdbProvenanceRef{SourceSystem: "provision", CollectorId: &collector, CollectorVersion: &version,
			SourceObjectId: &object, SourceRevisionId: in.ReviewID.String(), EvidenceRef: evidence, ObservedAt: in.ObservedAt,
			AuthorityPolicyRevision: authorityRevision}
		linked := []uuid.UUID{}
		for _, item := range withModel {
			identity, err := inventoryMatches(r, tx, tenant, item.Observation.ExternalRefs, in.ObservedAt)
			if err != nil {
				return err
			}
			if len(identity) != 1 {
				continue
			}
			var now time.Time
			if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
				return err
			}
			confirmed, err := currentProvisionInventoryIdentity(ctx, tx, tenant, identity[0], item.Observation.ExternalRefs, in.ObservedAt, now)
			if err != nil {
				return err
			}
			if !confirmed {
				continue
			}
			rows, err := tx.Query(ctx, `SELECT e.expectation_id
			 FROM cmdb.expected_component e JOIN cmdb.component_template t USING(model_revision_id,template_path)
			 JOIN cmdb.model_binding_period b ON b.tenant_id=e.tenant_id AND b.asset_id=e.asset_id
			   AND b.binding_id=e.binding_id AND b.model_revision_id=e.model_revision_id
			 JOIN cmdb.hardware_component_period p ON p.tenant_id=e.tenant_id AND p.root_asset_id=e.asset_id AND p.ci_id=$3
			 JOIN cmdb.hardware_component h ON h.tenant_id=p.tenant_id AND h.ci_id=p.ci_id AND h.component_type=t.component_type
			 LEFT JOIN cmdb.hardware_slot h_slot ON h_slot.tenant_id=p.tenant_id AND h_slot.ci_id=p.slot_id
			 LEFT JOIN cmdb.slot_template t_slot ON t_slot.model_revision_id=t.model_revision_id AND t_slot.template_path=t.slot_template_ref
			 WHERE e.tenant_id=$1 AND e.asset_id=$2 AND t.component_model_revision_id=$4 AND p.model_revision_id=$4
			   AND b.recorded_to IS NULL AND tstzrange(b.valid_from,b.valid_to,'[)') @> $5::timestamptz
			   AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> $5::timestamptz
			   AND p.fact_state IN('observed','verified')
			   AND ($6='' OR h_slot.ci_id IS NULL OR lower(h_slot.slot_name)=lower($6))
			   AND (t.slot_template_ref IS NULL OR lower(h_slot.slot_name)=lower(t_slot.slot_name))
			   AND NOT EXISTS(SELECT 1 FROM cmdb.component_realization_period rp WHERE rp.tenant_id=e.tenant_id
			     AND rp.component_id=p.ci_id AND rp.recorded_to IS NULL AND (rp.valid_to IS NULL OR rp.valid_to>$5))
			   AND (SELECT count(*) FROM cmdb.component_realization_period rp WHERE rp.tenant_id=e.tenant_id
			     AND rp.expectation_id=e.expectation_id AND rp.recorded_to IS NULL AND (rp.valid_to IS NULL OR rp.valid_to>$5)) < e.quantity
			 LIMIT 2`, tenant, in.AssetID, identity[0], item.Observation.ModelRevisionId, now, strings.TrimSpace(item.Slot))
			if err != nil {
				return err
			}
			expectations, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			if err != nil {
				return err
			}
			if len(expectations) != 1 {
				continue
			}
			input := c.CmdbComponentRealizationCreate{ComponentId: identity[0], ExpectationId: expectations[0],
				Reason: "Unique current component identity and exact model verified by Provision", EvidenceRef: evidence}
			if _, err := createComponentRealization(r, tx, tenant, in.AssetID, input, now, source); err != nil {
				return err
			}
			linked = append(linked, identity[0])
		}
		if len(linked) == 0 {
			return nil
		}
		iam.Audit(r, nil, map[string]any{"components": linked, "provision_baseline_id": in.ReviewID})
		if _, err := tx.Exec(ctx, `UPDATE cmdb.ci SET revision=revision+1,updated_at=clock_timestamp() WHERE tenant_id=$1 AND ci_id=$2`, tenant, in.AssetID); err != nil {
			return err
		}
		return s.change(r, tx, in.AssetID, ci.Revision+1, "ComponentRealized", []string{"component_realizations"})
	})
}

func currentProvisionInventoryIdentity(ctx context.Context, tx pgx.Tx, tenant, ci uuid.UUID, keys []c.CmdbIdentityKey, observed, current time.Time) (bool, error) {
	for _, key := range keys {
		switch key.IdentifierType {
		case "serial_number", "gpu_uuid", "ib_guid":
		default:
			continue
		}
		var confirmed bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.external_ref
		 WHERE tenant_id=$1 AND ci_id=$2 AND identifier_type=$3 AND normalized_value=$4 AND verification_state='verified'
		   AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> $5::timestamptz
		   AND tstzrange(valid_from,valid_to,'[)') @> $6::timestamptz
		   AND ($3='gpu_uuid' OR (provider=$7 AND entity_family=$8 AND scope_ci_id IS NOT DISTINCT FROM $9::uuid)))`,
			tenant, ci, key.IdentifierType, key.IdentifierValue, observed, current, key.Provider, key.EntityFamily, key.ScopeCiId).Scan(&confirmed)
		if confirmed || err != nil {
			return confirmed, err
		}
	}
	return false, nil
}
