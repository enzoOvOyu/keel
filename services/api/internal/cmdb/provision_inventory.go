package cmdb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

// Reuse the CMDB identity adjudicator after an explicit Provision review. A
// scoped runtime address can corroborate a strong identity, never create one.
func (s *Service) reconcileApprovedProvisionInventory(r *http.Request, tx pgx.Tx, payload []byte) error {
	ctx := r.Context()
	actor := iam.Current(r)
	var receipt c.CmdbObservationBulkResponse
	if err := json.Unmarshal(payload, &receipt); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, actor.TenantID.String()+":inventory-identity"); err != nil {
		return err
	}
	for _, result := range receipt.Items {
		if result.Status != "candidate" || result.ObservationId == nil ||
			(!strings.HasPrefix(result.ItemId, "gpu/") && !strings.HasPrefix(result.ItemId, "hardware/")) {
			continue
		}
		id := *result.ObservationId
		review, err := s.loadInventoryReview(r, tx, id, "cmdb.assets.update")
		if err != nil {
			return err
		}
		if review.Decision != "" {
			continue
		}
		var strong []c.CmdbIdentityKey
		for _, ref := range review.Inventory.ExternalRefs {
			switch ref.IdentifierType {
			case "gpu_uuid", "serial_number", "ib_guid":
				strong = append(strong, ref)
			}
		}
		if len(strong) == 0 {
			continue
		}
		ids, err := inventoryMatches(r, tx, *actor.TenantID, strong, review.Item.ObservedAt)
		if err != nil {
			return err
		}
		in := c.CmdbIdentityConflictDecision{Decision: "separate_ci", Reason: "Stable physical identity from an approved Provision capture",
			EvidenceRefs: []string{review.Item.EvidenceRef}}
		switch len(ids) {
		case 0:
		case 1:
			in.Decision, in.TargetCiId = "same_ci", &ids[0]
		default:
			continue
		}
		savepoint, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		ci, err := s.materializeInventory(r, savepoint, id, review, in)
		if err != nil {
			if rollbackErr := savepoint.Rollback(ctx); rollbackErr != nil {
				return rollbackErr
			}
			var conflict *iam.Failure
			if errors.As(err, &conflict) && conflict.Status >= 400 && conflict.Status < 500 {
				continue
			}
			return err
		}
		_, err = savepoint.Exec(ctx, `INSERT INTO cmdb.identity_decision(observation_id,tenant_id,target_ci_id,decision,reason,evidence_refs,actor_id)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, id, actor.TenantID, ci, in.Decision, in.Reason, in.EvidenceRefs, actor.UserID)
		if err != nil {
			return err
		}
		if err = savepoint.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

type provisionInventoryItem struct {
	CI          uuid.UUID
	Item        string
	Slot        string
	Observation c.CmdbInventoryObservation
}

func (s *Service) provisionInventoryObservations(ctx context.Context, actor iam.Principal, in ReviewedProvisionDiscovery) ([]provisionInventoryItem, error) {
	type modelKey struct{ kind, vendor, name, part string }
	models := map[modelKey]*uuid.UUID{}
	model := func(key modelKey) (*uuid.UUID, error) {
		if key.vendor == "" || (key.name == "" && key.part == "") {
			return nil, nil
		}
		if id, ok := models[key]; ok {
			return id, nil
		}
		rows, err := s.IAM.Pool.Query(ctx, `SELECT r.model_revision_id
		 FROM cmdb.model_revision r JOIN cmdb.product_model m USING(model_id)
		 JOIN cmdb.manufacturer maker USING(manufacturer_id)
		 WHERE (r.tenant_id IS NULL OR r.tenant_id=$1) AND m.model_type=$2
		  AND (lower(maker.name)=lower($3) OR maker.normalized_name=lower($3))
		  AND r.state IN ('published','deprecated') AND r.published_at<=$6
		  AND (($5<>'' AND lower(coalesce(r.extensions->>'manufacturer_part_number',''))=lower($5))
		    OR ($5='' AND $4<>'' AND lower(m.model_name)=lower($4))) LIMIT 2`,
			actor.TenantID, key.kind, key.vendor, key.name, key.part, in.ObservedAt)
		if err != nil {
			return nil, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return nil, err
		}
		if len(ids) == 1 {
			models[key] = &ids[0]
		} else {
			models[key] = nil
		}
		return models[key], nil
	}
	boot, bootErr := uuid.Parse(in.BootID)
	appendBDF := func(refs []c.CmdbIdentityKey, kind, value string) []c.CmdbIdentityKey {
		if bootErr != nil || boot == uuid.Nil || value == "" {
			return refs
		}
		generation := boot.String()
		key, err := NormalizeIdentity(c.CmdbIdentityKey{Provider: "provision", EntityFamily: kind, IdentifierType: "pci_bdf",
			IdentifierValue: value, ScopeCiId: &in.AssetID, Generation: &generation})
		if err != nil {
			return refs
		}
		return append(refs, key)
	}

	seenGPUs := map[string]bool{}
	var out []provisionInventoryItem
	label := func(value string) *string {
		if value = strings.TrimSpace(value); value != "" {
			return &value
		}
		return nil
	}
	for _, gpu := range in.GPU {
		key, err := NormalizeIdentity(c.CmdbIdentityKey{Provider: "nvml", EntityFamily: "gpu", IdentifierType: "gpu_uuid", IdentifierValue: gpu.UUID})
		if err != nil {
			return nil, failure(422, "PROVISION_GPU_IDENTITY_INVALID", "The collector produced an invalid GPU UUID")
		}
		if seenGPUs[key.IdentifierValue] {
			return nil, failure(422, "PROVISION_GPU_IDENTITY_DUPLICATE", "The collector reported the same GPU more than once")
		}
		seenGPUs[key.IdentifierValue] = true
		exact, err := model(modelKey{kind: "gpu", vendor: "NVIDIA", name: strings.TrimSpace(gpu.Name)})
		if err != nil {
			return nil, err
		}
		out = append(out, provisionInventoryItem{
			CI: uuid.NewSHA1(in.AssetID, []byte("provision-gpu-candidate:"+key.IdentifierValue)), Item: "gpu/" + key.IdentifierValue, Slot: gpu.Slot,
			Observation: c.CmdbInventoryObservation{ParentCiId: in.AssetID, ComponentType: "gpu",
				ExternalRefs: appendBDF([]c.CmdbIdentityKey{key}, "gpu", gpu.PCIBDF), ModelRevisionId: exact,
				Model: label(gpu.Name), ReportedSlot: label(gpu.Slot)},
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Item < out[j].Item })

	strong := make([][]c.CmdbIdentityKey, len(in.Hardware))
	occurrences := map[string]int{}
	for i, data := range in.Hardware {
		strong[i] = provisionComponentIdentities(in.AssetID, data)
		for _, key := range strong[i] {
			occurrences[provisionComponentIdentityKey(key)]++
		}
	}
	for i, data := range in.Hardware {
		refs := strong[i]
		if len(refs) == 0 || slices.ContainsFunc(refs, func(key c.CmdbIdentityKey) bool {
			return occurrences[provisionComponentIdentityKey(key)] != 1
		}) {
			continue
		}
		exact, err := model(modelKey{data.ComponentType, strings.TrimSpace(data.Vendor), strings.TrimSpace(data.Model), strings.TrimSpace(data.PartNumber)})
		if err != nil {
			return nil, err
		}
		id := uuid.NewSHA1(in.AssetID, []byte("provision-hardware-candidate:"+provisionComponentIdentityKey(refs[0])))
		capacity := data.CapacityBytes
		if capacity != nil && *capacity <= 0 {
			capacity = nil
		}
		out = append(out, provisionInventoryItem{
			CI: id, Item: "hardware/" + id.String(), Slot: data.Slot,
			Observation: c.CmdbInventoryObservation{ParentCiId: in.AssetID,
				ComponentType: c.CmdbInventoryObservationComponentType(data.ComponentType),
				ExternalRefs:  appendBDF(refs, data.ComponentType, data.PCIBDF), ModelRevisionId: exact,
				Manufacturer: label(data.Vendor), Model: label(data.Model), PartNumber: label(data.PartNumber),
				ReportedSlot: label(data.Slot), CapacityBytes: capacity},
		})
	}
	return out, nil
}

func provisionComponentIdentityKey(key c.CmdbIdentityKey) string {
	return key.EntityFamily + ":" + string(key.IdentifierType) + ":" + key.IdentifierValue
}

func provisionComponentIdentities(asset uuid.UUID, data ProvisionComponentFact) []c.CmdbIdentityKey {
	switch data.ComponentType {
	case "cpu", "memory", "nic", "hca", "drive", "storage_controller", "psu":
	default:
		return nil
	}
	if data.ComponentType == "drive" && data.Source == "linux.block.logical" {
		return nil
	}
	var keys []c.CmdbIdentityKey
	if data.ComponentType == "hca" {
		key, err := NormalizeIdentity(c.CmdbIdentityKey{Provider: "infiniband", EntityFamily: "hca", IdentifierType: "ib_guid", IdentifierValue: data.IBGUID})
		if err == nil && key.IdentifierValue != "0000000000000000" && key.IdentifierValue != "ffffffffffffffff" {
			keys = append(keys, key)
		}
	}
	if value := usableProvisionComponentSerial(data.Serial); value != "" {
		keys = append(keys, c.CmdbIdentityKey{Provider: "provision", EntityFamily: data.ComponentType, IdentifierType: "serial_number",
			IdentifierValue: value, ScopeCiId: &asset})
	}
	return keys
}

func usableProvisionComponentSerial(value string) string {
	v := strings.TrimSpace(value)
	if len(v) < 3 || len(v) > 160 {
		return ""
	}
	lower := strings.ToLower(v)
	switch lower {
	case "unknown", "none", "not specified", "not available", "not provided", "to be filled by o.e.m.", "default string", "n/a", "123456789":
		return ""
	}
	alnum := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, lower)
	if len(alnum) < 3 || strings.Trim(alnum, "0") == "" || strings.Trim(alnum, "f") == "" || strings.Trim(alnum, "x") == "" {
		return ""
	}
	return v
}
