package kickoff

import (
	"slices"
	"strings"
)

type sourceIdentityKey struct {
	kind, value string
}

type sourceIdentity struct {
	candidate   string
	name        string
	proof       workbookDatum
	identifiers map[string]string
	aliases     []string
}

type sourceDeviceIndex map[sourceIdentityKey]sourceIdentity

var sourceIdentityKinds = [...]struct{ device, endpoint string }{
	{"customer_asset_id", "asset_number"},
	{"serial_number", "serial_number"},
	{"guid", "guid"},
}

func workbookDeviceIdentity(r workbookRecord) sourceIdentity {
	name := textField(r.attrs, "display_name")
	identifiers := map[string]string{"manufacturer": engineeringName(textField(r.attrs, "manufacturer"))}
	for _, kind := range sourceIdentityKinds {
		identifiers[kind.device] = r.value("device." + kind.device)
	}
	return sourceIdentity{candidate: r.id.String(), name: name, proof: workbookDatum{name, workbookDeviceNameEvidence(r)}, identifiers: identifiers,
		aliases: []string{engineeringName(r.value("device.alias")), engineeringName(r.value("location.original_label"))}}
}

func identityKey(kind, label string) sourceIdentityKey {
	label = strings.TrimSpace(label)
	if kind == "guid" {
		label = strings.ToLower(strings.Trim(label, "{}"))
	}
	return sourceIdentityKey{kind: kind, value: label}
}

func (index sourceDeviceIndex) add(kind, value string, owner sourceIdentity) {
	if value == "" || owner.proof.evidence == nil {
		return
	}
	key := identityKey(kind, value)
	if previous, found := index[key]; found {
		if previous.candidate != owner.candidate && !sameExplicitSourceDevice(previous, owner) {
			index[key] = sourceIdentity{}
		}
		return
	}
	index[key] = owner
}

func (index sourceDeviceIndex) owner(r workbookRecord, side string) (match sourceIdentity, conflict bool) {
	explicitName := textField(r.attrs, side+"_device")
	for _, kind := range sourceIdentityKinds {
		value := r.value(side + "." + kind.endpoint)
		if value == "" {
			continue
		}
		owner, found := index[identityKey(kind.device, value)]
		if !found {
			continue
		}
		if owner.candidate == "" ||
			(match.candidate != "" && match.candidate != owner.candidate && !sameExplicitSourceDevice(match, owner)) ||
			(explicitName != "" && owner.name != "" && engineeringName(explicitName) != engineeringName(owner.name) &&
				!slices.Contains(owner.aliases, engineeringName(explicitName))) {
			return sourceIdentity{}, true
		}
		match = owner
	}
	if match.candidate != "" {
		for _, kind := range sourceIdentityKinds {
			given := r.value(side + "." + kind.endpoint)
			known := match.identifiers[kind.device]
			if given != "" && known != "" && identityKey(kind.device, given) != identityKey(kind.device, known) {
				return sourceIdentity{}, true
			}
		}
	}
	return match, false
}

// An inventory view may repeat an already indexed strong ID. Preserve the
// canonical candidate chosen in stable source order when all printed identifiers agree.
func sameExplicitSourceDevice(a, b sourceIdentity) bool {
	if a.candidate == "" || a.name == "" || engineeringName(a.name) != engineeringName(b.name) {
		return false
	}
	shared := false
	for field, x := range a.identifiers {
		if y := b.identifiers[field]; x != "" && y != "" {
			if identityKey(field, x) != identityKey(field, y) {
				return false
			}
			shared = shared || field != "manufacturer"
		}
	}
	return shared
}
