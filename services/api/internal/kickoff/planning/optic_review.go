package planning

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// A profile groups interchangeable project ports, not individual links or rack positions.
type opticPort struct {
	group, connector, tech, shell string
	channels, rate                int
}

func (index *cableIndex) profile(d device, p cm.CmdbPortTemplate, e pair) opticPort {
	return opticPort{d.group, strings.ToUpper(value(p.Connector)), e.technology, index.endpointShell(d, p), opticChannelCount(p), pairRate(e)}
}
func (p opticPort) key() string {
	return fmt.Sprintf("%s/%s/%s/%dx%d/%s", url.QueryEscape(p.group), p.tech, url.QueryEscape(p.connector), p.channels, p.rate, p.shell)
}
func (p opticPort) label(local func(string, string) string) string {
	label := fmt.Sprintf("%s · %d×%g Gb/s · %s", p.connector, p.channels, float64(p.rate)/1e9, p.tech)
	switch p.shell {
	case "finned_top":
		return label + local(" · 鳍片", " · finned top")
	case "flat_top":
		return label + local(" · 平顶", " · flat top")
	}
	return label
}

// Without a recorded cage requirement, leave incompatible shell alternatives
// unassigned. A single catalog shell type retains its conditional qualification.
func (index *cableIndex) ambiguousShell(d device, port cm.CmdbPortTemplate, e pair) bool {
	if !strings.EqualFold(value(port.Connector), "OSFP") || opticChannelCount(port) < 2 || index.endpointShell(d, port) != "" {
		return false
	}
	spec := index.profile(d, port, e)
	if ambiguous, ok := index.shellAmbiguity[spec]; ok {
		return ambiguous
	}
	shells := map[string]bool{}
	for _, m := range index.endpointOptics(port, int64(spec.rate), spec.tech, "") {
		if shell := str(Ext(m), "cooling_shell"); shell != "" {
			shells[shell] = true
		}
	}
	ambiguous := len(shells) > 1
	index.shellAmbiguity[spec] = ambiguous
	return ambiguous
}

type opticPins struct{ a, b uuid.UUID }

func (index *cableIndex) pins(in c.KickoffInteractiveInput, e pair, a, b device) opticPins {
	if len(value(in.OpticChoices)) == 0 {
		return opticPins{}
	}
	choices := *in.OpticChoices
	use := linkApplication(e, a, b)
	pin := func(d device, port cm.CmdbPortTemplate) uuid.UUID {
		if id := choices[opticBusinessKey(use, d)]; id != uuid.Nil {
			return id
		}
		return choices[index.profile(d, port, e).key()]
	}
	return opticPins{pin(a, e.ap), pin(b, e.bp)}
}
func (p opticPins) allows(a, b uuid.UUID) bool {
	return (p.a == uuid.Nil || p.a == a) && (p.b == uuid.Nil || p.b == b)
}

type opticPairOption struct{ a, b uuid.UUID }

func reviewOptics(in c.KickoffInteractiveInput, ds []device, pairs []pair, index *cableIndex, local func(string, string) string, action func(string, string, c.KickoffDeviceDemandActionFocus, string)) []c.KickoffOpticProfile {
	devices := make(map[string]device, len(ds))
	for _, d := range ds {
		devices[d.key] = d
	}
	type groupReview struct {
		choices               map[uuid.UUID]bool
		needsPair, usesOptics bool
	}
	groups := map[opticPort]*groupReview{}
	seen := map[[2]opticPort]bool{}
	rules := newMaterialPolicy(in, index)
	splitters := indexOpticalSplitters(index)
	for _, link := range pairs {
		e := cableLinkProfile(link)
		if !opticalCage(value(e.ap.Connector)) || !opticalCage(value(e.bp.Connector)) {
			continue
		}
		a, b := devices[e.a], devices[e.b]
		application := linkApplication(e, a, b)
		scope := [2]opticPort{index.profile(a, e.ap, e), index.profile(b, e.bp, e)}
		// Management has its own medium policy even when it shares the same port specs.
		typeOnly := value(in.CablingMethod) == "optical_transceiver" || value(in.CablingMethod) == "apc"
		pinned := index.pins(in, e, a, b)
		if !isManagementPlane(e.plane) && (value(in.CablingMethod) == "aoc" || value(in.CablingMethod) == "dac" || !allowsCableMedium("fiber", in)) && pinned == (opticPins{}) {
			continue
		}
		if isManagementPlane(e.plane) {
			typeOnly = false
		}
		// Distinguish planes when cabling_method applies to one but not the other.
		key := scope
		key[1].tech += "/" + application
		if isManagementPlane(e.plane) {
			key[0].tech += "/management"
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		options := map[opticPairOption]bool{}
		if isManagementPlane(e.plane) || (value(in.CablingMethod) != "dac" && value(in.CablingMethod) != "aoc") {
			for _, o := range index.optical(e, a, b) {
				if opticalMethodFits(e, o.fiber, in) && rules.allows("cable", application, o.fiber) && rules.opticAllowed(application, a, o.a) && rules.opticAllowed(application, b, o.b) {
					options[opticPairOption{o.a.ModelRevisionId, o.b.ModelRevisionId}] = true
				}
			}
			for _, s := range splitters {
				if !s.matchesEndpoints(e, index, devices, in) || !rules.allows("cable", application, s.fiber) || !rules.allows("optic", application, s.source) || !rules.allows("optic", application, s.branch) {
					continue
				}
				o := opticPairOption{s.source.ModelRevisionId, s.branch.ModelRevisionId}
				if !isPlannedChannel(e.ap) {
					o.a, o.b = o.b, o.a
				}
				options[o] = true
			}
		}
		directAlternative := false
		if !typeOnly && pinned == (opticPins{}) {
			directAlternative = slices.ContainsFunc(index.direct[connectorKey(scope[0].connector, scope[1].connector)], func(m cm.CmdbModelRevision) bool {
				return rules.allows("cable", application, m) && (directCableFits(e, m, in) || channelCableFits(e, m, in))
			})
			if len(options) == 0 && directAlternative {
				continue
			}
		}
		for side, p := range scope {
			own, peer := pinned.a, pinned.b
			if side == 1 {
				own, peer = peer, own
			}
			valid := map[uuid.UUID]bool{}
			available := map[uuid.UUID]bool{}
			peerValid := false
			for o := range options {
				x, y := o.a, o.b
				if side == 1 {
					x, y = y, x
				}
				available[x] = true
				if peer == uuid.Nil || y == peer {
					valid[x] = true
					peerValid = true
				}
			}
			// An invalid peer choice is actionable on that peer, not on both ends.
			if !peerValid {
				valid = available
			}
			g := groups[p]
			if g == nil {
				g = &groupReview{choices: valid}
				groups[p] = g
			} else {
				for id := range g.choices {
					if !valid[id] {
						delete(g.choices, id)
					}
				}
			}
			g.needsPair = g.needsPair || (len(options) == 0 && !directAlternative)
			g.usesOptics = g.usesOptics || !directAlternative || own != uuid.Nil
		}
	}
	profiles := make([]c.KickoffOpticProfile, 0, len(groups))
	active := map[string]bool{}
	for _, p := range slices.SortedFunc(maps.Keys(groups), func(a, b opticPort) int { return strings.Compare(a.key(), b.key()) }) {
		g := groups[p]
		choices := make([]c.KickoffPlanningCableCandidate, 0, len(g.choices))
		for id := range g.choices {
			choices = append(choices, c.KickoffPlanningCableCandidate{ModelRevisionId: id, Label: cableRevisionLabel(index.models[id])})
		}
		slices.SortFunc(choices, func(a, b c.KickoffPlanningCableCandidate) int {
			return strings.Compare(a.ModelRevisionId.String(), b.ModelRevisionId.String())
		})
		profile := c.KickoffOpticProfile{Key: p.key(), GroupKey: p.group, Label: p.label(local), Candidates: choices}
		profiles = append(profiles, profile)
		active[profile.Key] = true
		message, focus, subject := "", c.KickoffDeviceDemandActionFocus("cabling"), profile.Key
		switch id := value(in.OpticChoices)[profile.Key]; {
		case id != uuid.Nil && !g.choices[id]:
			message = local("指定光模块与本组端口或对端不匹配。请更换为兼容型号，或恢复自动选型。", "The selected optic does not fit this port group or its peers. Choose a compatible model or restore automatic selection.")
		case g.usesOptics && p.connector == "OSFP" && p.channels > 1 && p.shell == "":
			message = local("本组型号修订未登记双通道 OSFP 笼口的散热壳型。请选择已补齐的型号配置。", "This model revision lacks the twin-port OSFP cooling requirement. Select a catalog configuration with this specification.")
			focus, subject = "model", p.group
		case g.needsPair:
			message = local("所选接法在已发布目录中没有匹配两端的光模块和光纤。请核对线缆方案或补齐型号库。", "The published catalog has no optic and fiber assembly for these endpoints. Review the cabling method or complete the catalog.")
		}
		if message != "" {
			action("equipment", p.group+" · "+profile.Label+" · "+message, focus, subject)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(value(in.OpticChoices))) {
		if !active[key] && !strings.HasPrefix(key, "business/") {
			action("equipment", local("先前指定光模块的端口组已变更。请在光模块选型中恢复自动匹配，或为当前端口组重新选择。", "A previously selected port profile has changed. Restore automatic optic selection or choose a model for the current profile."), "cabling", key)
		}
	}
	return profiles
}

func opticBusinessKey(use string, d device) string {
	end := "host"
	if d.kind == "switch" {
		end = "switch"
		if strings.Contains(d.role, "spine") || strings.Contains(d.role, "aggregation") {
			end = "spine"
		}
	}
	return "business/" + use + "/" + end
}
