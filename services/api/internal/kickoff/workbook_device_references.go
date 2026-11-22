package kickoff

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var workbookNetworkFields = []string{
	"network.management_ip", "network.management_gateway", "network.management_interface",
	"network.loopback_ip", "network.loopback_interface", "network.as_number", "network.anycast_soo_ip",
}

// Address and routing worksheets can name an inventory device without
// defining another asset. Evidence of a distinct device takes precedence.
func workbookNetworkReference(r workbookRecord) bool {
	if !sourceValuePresent(textField(r.attrs, "display_name")) || workbookDeviceNameEvidence(r) == nil {
		return false
	}
	for _, key := range []string{"asset_type", "model_name", "asset_id", "rack_name", "parent_asset_name"} {
		if sourceValuePresent(textField(r.attrs, key)) {
			if key == "asset_type" && r.evidence("device.category") == nil && workbookRoleCategoryOnly(r) {
				continue
			}
			return false
		}
	}
	if sourceValuePresent(textField(r.attrs, "serial_number")) && !sourceValuePresent(r.value("device.serial_number")) {
		return false
	}
	for _, path := range workbookNetworkFields {
		if sourceValuePresent(r.value(path)) && r.evidence(path) != nil {
			return true
		}
	}
	return false
}

func workbookRoleCategoryOnly(r workbookRecord) bool {
	if r.value("device.category") != "" {
		return false
	}
	inferred := false
	for _, f := range r.fields {
		if f["field_path"] == "asset_type" {
			if f["resolution_rule_ref"] != "engineering-role-inference-v3" {
				return false
			}
			inferred = true
		}
	}
	return inferred
}

func workbookDeviceNameEvidence(r workbookRecord) map[string]any {
	if proof := r.evidence("device.name"); proof != nil {
		return proof
	}
	for _, proof := range r.fields {
		if proof["field_path"] == "display_name" {
			return proof
		}
	}
	return nil
}

func workbookDeviceLabels(r workbookRecord) []string {
	return []string{textField(r.attrs, "display_name"), r.value("device.alias"), r.value("location.original_label")}
}

type workbookDeviceReference struct {
	ID    uuid.UUID `json:"id"`
	Owner uuid.UUID `json:"owner"`
}

func workbookNetworkReferenceOwner(index sourceDeviceIndex, ref workbookRecord) sourceIdentity {
	name := engineeringName(textField(ref.attrs, "display_name"))
	named := index[identityKey("name", ref.document.String()+"\x00"+name)]
	var owner sourceIdentity
	for _, kind := range sourceIdentityKinds {
		path := "device." + kind.device
		value := ref.value(path)
		if !sourceValuePresent(value) {
			continue
		}
		match := index[identityKey(kind.device, value)]
		if ref.evidence(path) == nil || match.candidate == "" || (owner.candidate != "" && owner.candidate != match.candidate) ||
			(named.candidate != "" && named.candidate != match.candidate) {
			return sourceIdentity{}
		}
		owner = match
	}
	if owner.candidate == "" {
		return named
	}
	return owner
}

// Resolve references against the independent inventory. All independent
// candidates participate in uniqueness, including ones awaiting review.
func workbookDeviceReferences(devices []workbookRecord, editable map[uuid.UUID]bool) (map[uuid.UUID]sourceIdentity, []workbookPatch) {
	index := sourceDeviceIndex{}
	owners := make(map[string]workbookRecord, len(devices))
	var refs []workbookRecord
	for _, r := range devices {
		if editable[r.id] && workbookNetworkReference(r) {
			refs = append(refs, r)
			continue
		}
		identity := workbookDeviceIdentity(r)
		owners[identity.candidate] = r
		for _, label := range workbookDeviceLabels(r) {
			if sourceValuePresent(label) {
				index.add("name", r.document.String()+"\x00"+engineeringName(label), identity)
			}
		}
		for _, kind := range sourceIdentityKinds {
			identityProof := r.evidence("device." + kind.device)
			if identityProof != nil {
				identified := identity
				identified.proof.evidence = identityProof
				index.add(kind.device, identity.identifiers[kind.device], identified)
			}
		}
	}
	links := make(map[uuid.UUID]sourceIdentity, len(refs))
	values := map[uuid.UUID]workbookEvidence{}
	for _, ref := range refs {
		owner := workbookNetworkReferenceOwner(index, ref)
		r := owners[owner.candidate]
		if r.id == uuid.Nil || !sourceValuePresent(textField(r.attrs, "asset_type")) {
			continue
		}
		links[ref.id] = owner
		if !editable[r.id] {
			continue
		}
		if values[r.id] == nil {
			values[r.id] = workbookEvidence{}
		}
		for _, path := range workbookNetworkFields {
			if value := ref.value(path); sourceValuePresent(value) && !sourceValuePresent(r.value(path)) {
				values[r.id].add(path, value, ref.evidence(path))
			}
		}
	}
	var patches []workbookPatch
	for id, fields := range values {
		patch := workbookPatch{ID: id, Engineering: map[string]any{}}
		for _, path := range workbookNetworkFields {
			if datum := fields[path]; datum.value != "" {
				patch.Engineering[path] = datum.value
				patch.link("engineering."+path, datum.value, datum)
			}
		}
		if len(patch.Engineering) > 0 {
			patches = append(patches, patch)
		}
	}
	return links, patches
}

func persistWorkbookDeviceReferences(ctx context.Context, tx pgx.Tx, importID uuid.UUID, links map[uuid.UUID]sourceIdentity, patches []workbookPatch) error {
	if len(links) == 0 {
		return nil
	}
	refs := make([]workbookDeviceReference, 0, len(links))
	for id, owner := range links {
		refs = append(refs, workbookDeviceReference{ID: id, Owner: uuid.MustParse(owner.candidate)})
	}
	// Keep the original row and its evidence available in source records.
	if _, err := tx.Exec(ctx, `UPDATE kickoff.candidate c
 SET content=jsonb_set(jsonb_set(c.content,'{entity_type}','"engineering_evidence"'),'{attributes}',
  (c.content->'attributes')||jsonb_build_object('source_context',true,'engineering',
   coalesce(c.content#>'{attributes,engineering}','{}')||jsonb_build_object('source.record_kind','network_plan','device.owner_candidate_id',x.owner)),true),
  review_state='needs_input',issue_type='SOURCE_CONTEXT_REFERENCE',change_kind='no_change',
  rule_results='[]',domain_plan=NULL,revision=c.revision+1
 FROM jsonb_to_recordset($2::jsonb) x(id uuid,owner uuid)
 WHERE c.import_id=$1 AND c.candidate_id=x.id AND c.committed_at IS NULL AND c.decision_id IS NULL`, importID, marsh(refs)); err != nil {
		return err
	}
	if len(patches) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `UPDATE kickoff.candidate c
 SET content=jsonb_set(jsonb_set(c.content,'{attributes,engineering}',
   coalesce(c.content#>'{attributes,engineering}','{}')||x.engineering,true),'{field_evidence}',
   coalesce(c.content->'field_evidence','[]')||x.evidence,true),revision=c.revision+1
 FROM jsonb_to_recordset($2::jsonb) x(id uuid,engineering jsonb,evidence jsonb)
 WHERE c.import_id=$1 AND c.candidate_id=x.id AND c.committed_at IS NULL AND c.decision_id IS NULL`, importID, marsh(patches))
	return err
}
