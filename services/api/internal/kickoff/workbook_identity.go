package kickoff

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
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
	placement   [4]string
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
		aliases:   []string{engineeringName(r.value("device.alias")), engineeringName(r.value("location.original_label")), engineeringName(r.value("device.source_number"))},
		placement: sourcePlacement(r, "location")}
}

func sourcePlacement(r workbookRecord, prefix string) [4]string {
	unit := r.value(prefix + ".u_start")
	if match := rackPosition.FindStringSubmatch(unit); len(match) > 0 {
		if value, err := strconv.ParseFloat(match[1], 64); err == nil {
			unit = strconv.FormatFloat(value, 'f', -1, 64)
		}
	}
	rack := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune("-_.|", r) {
			return -1
		}
		return r
	}, workbookRackKey(r.value(prefix+".rack")))
	return [4]string{engineeringName(r.value(prefix + ".site")), engineeringName(r.value(prefix + ".cage")),
		rack, unit}
}

func sourceScopedName(label string, placement [4]string) string {
	return strings.Join([]string{engineeringName(label), placement[0], placement[1], placement[2], placement[3]}, "\x00")
}

func sourceEndpointKey(r workbookRecord, side string) string {
	return r.document.String() + "\x00" + sourceScopedName(textField(r.attrs, side+"_device"), sourcePlacement(r, side))
}

func (owner sourceIdentity) contradicts(r workbookRecord, side string) bool {
	for _, kind := range sourceIdentityKinds {
		given, known := r.value(side+"."+kind.endpoint), owner.identifiers[kind.device]
		if given != "" && known != "" && identityKey(kind.device, given) != identityKey(kind.device, known) {
			return true
		}
	}
	for i, given := range sourcePlacement(r, side) {
		if known := owner.placement[i]; given != "" && known != "" && given != known {
			return true
		}
	}
	return false
}

func (index sourceDeviceIndex) namedOwner(r workbookRecord, side, label string) (sourceIdentity, bool) {
	qualified := sourcePlacement(r, side)
	if owner, exists := index[identityKey("scoped_name", sourceScopedName(label, qualified))]; qualified != [4]string{} && exists {
		return owner, owner.candidate == "" || owner.contradicts(r, side)
	}
	owner, exists := index[identityKey("name", engineeringName(label))]
	return owner, exists && (owner.candidate == "" || owner.contradicts(r, side))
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
	if match.candidate != "" && match.contradicts(r, side) {
		return sourceIdentity{}, true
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
