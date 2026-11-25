package lifecycle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

const ruleSetRevision = "keel-lifecycle-2026-11.1"
const engineVersion = "1.0.0"

func pointer[T any](v T) *T { return &v }

func textRef(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func uuidRef(value uuid.UUID) *uuid.UUID {
	if value == uuid.Nil {
		return nil
	}
	return &value
}

func jsonHash(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

var rules = []h.LifecycleRule{
	newRule("inventory.presence", "inventory", "set_membership", "high", true, "Compare stable CI membership. A missing device requires complete successful discovery."),
	newRule("inventory.model", "inventory", "scalar_equality", "high", true, "Compare the verified model revision of the same CI."),
	newRule("inventory.role", "inventory", "scalar_equality", "medium", false, "Compare registered roles of the same CI."),
	newRule("inventory.identity", "inventory", "identity_match", "critical", true, "Compare scoped canonical identities and report conflicts without merging candidates."),
	newRule("hardware.count", "hardware", "count_comparison", "high", true, "Compare the expected and observed component count for this host and component class."),
	newRule("hardware.composition", "hardware", "component_composition", "high", true, "Compare the predicted and observed hardware at an identified slot or component."),
	newRule("placement.location", "placement", "relationship_match", "medium", false, "Compare the registered rack, mount face and U coordinates."),
	newRule("connectivity.endpoints", "connectivity", "relationship_match", "high", true, "Compare authorized physical endpoints and preserve their physical fact states."),
	newRule("connectivity.lldp", "connectivity", "relationship_match", "high", true, "Compare the expected peer and captured LLDP peer by the same stable local port. A missing observation cannot establish cable absence."),
	newRule("ipam.assignment", "ipam", "set_membership", "high", true, "Compare assignments on the same scoped interface and address family."),
	newRule("ipam.revision", "ipam", "scalar_equality", "high", true, "Compare the published and consumed IPAM references."),
	newRule("network.intent", "network", "configuration_semantic", "high", true, "Use Fabric's normalized configuration and operational determinations."),
	newRule("software.baseline", "software", "version_policy", "high", true, "Use the exact approved Provision baseline policy for the component."),
	newRule("software.operation", "software", "temporal_state", "medium", false, "Compare the recorded before and verified after evidence for one operation."),
	newRule("gpu.identity", "gpu", "identity_match", "critical", true, "Use CMDB GPU UUID and stable host-scoped identity."),
	newRule("gpu.topology", "gpu", "relationship_match", "high", true, "Compare recorded GPU hardware relationships by stable endpoints."),
	newRule("lifecycle.state", "lifecycle", "temporal_state", "medium", false, "Compare the lifecycle values owned by the selected source."),
	newRule("evidence.coverage", "evidence", "evidence_completeness", "medium", false, "The source must provide an evaluable fact or a declared absence."),
}

func newRule(key string, domain h.LifecycleDomain, comparator string, severity h.LifecycleSeverity, blocking bool, explanation string) h.LifecycleRule {
	return h.LifecycleRule{
		Key: key, Version: "1", Domain: domain, Comparator: comparator, Severity: severity, Blocking: blocking, Explanation: explanation,
		AuthorityPolicy: pointer("source-authority"), FreshnessPolicy: pointer("source-published-freshness"),
		IdentityStrategy: pointer("stable-ci-and-typed-relationship"), MissingPolicy: pointer("requires-declared-coverage"),
	}
}

var profiles = []h.LifecycleProfile{
	profile("planned_observed", "Planning against discovery", "inventory", "placement", "connectivity", "ipam", "gpu", "evidence"),
	profile("expected_observed", "Expected hardware against discovery", "hardware", "gpu", "evidence"),
	profile("desired_operational", "Fabric intent against devices", "network", "connectivity", "ipam", "evidence"),
	profile("baseline_installed", "Approved software against installation", "software", "hardware", "gpu", "evidence"),
	profile("before_after", "Operation before and after", "software", "evidence"),
	profile("revision_as_of", "Fixed revision and history", "inventory", "hardware", "placement", "connectivity", "ipam", "gpu", "lifecycle", "evidence"),
	profile("cross_stage", "Cross-stage consistency", "inventory", "hardware", "placement", "connectivity", "ipam", "gpu", "lifecycle", "evidence"),
}

func profile(kind h.LifecycleComparisonType, label string, domains ...h.LifecycleDomain) h.LifecycleProfile {
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("keel:validation:"+string(kind)))
	revision := uuid.NewSHA1(id, []byte(ruleSetRevision))
	out := h.LifecycleProfile{Id: id, RevisionId: revision, ComparisonType: kind, Label: label, RuleSetRevision: ruleSetRevision, Domains: domains, Rules: []h.LifecycleRule{}}
	for _, rule := range rules {
		if slices.Contains(domains, rule.Domain) {
			out.Rules = append(out.Rules, rule)
		}
	}
	return out
}

type comparisonRow struct {
	Key     string
	Finding h.LifecycleFinding
}

type comparison struct {
	Rows     []comparisonRow
	Coverage h.LifecycleCoverage
	Domains  []h.LifecycleDomainSummary
}

type sidePair struct {
	left, right evidence.Record
}

func compare(runID uuid.UUID, now time.Time, input h.LifecycleCreate, left, right evidence.Snapshot) comparison {
	return compareRules(runID, now, input, left, right, rules)
}

func compareRules(runID uuid.UUID, now time.Time, input h.LifecycleCreate, left, right evidence.Snapshot, ruleTable []h.LifecycleRule) comparison {
	pairs := make(map[string]sidePair)
	byRule := make(map[string]h.LifecycleRule, len(ruleTable))
	for _, rule := range ruleTable {
		byRule[rule.Key] = rule
	}
	add := func(snapshot evidence.Snapshot, leftSide bool) {
		for _, record := range snapshot.Records {
			rule := byRule[record.Rule]
			domain := h.LifecycleDomain(record.Domain)
			if domain == "" {
				domain = rule.Domain
				record.Domain = string(domain)
			}
			if !slices.Contains(input.Domains, domain) || record.Key == "" {
				continue
			}
			key := record.Rule + ":" + record.Key
			pair := pairs[key]
			if leftSide {
				pair.left = combineRecord(pair.left, record)
			} else {
				pair.right = combineRecord(pair.right, record)
			}
			pairs[key] = pair
		}
	}
	add(left, true)
	add(right, false)

	out := comparison{
		Rows:    make([]comparisonRow, 0, len(pairs)+len(input.Domains)),
		Domains: make([]h.LifecycleDomainSummary, 0, len(input.Domains)),
	}
	summaries := map[h.LifecycleDomain]*h.LifecycleDomainSummary{}
	for _, domain := range input.Domains {
		l, r := left.Coverage[string(domain)], right.Coverage[string(domain)]
		if l.State == "" {
			l.State = "not_observed"
		}
		if r.State == "" {
			r.State = "not_observed"
		}
		summaries[domain] = &h.LifecycleDomainSummary{
			Domain: domain, LeftState: pointer(h.LifecycleValueState(l.State)), RightState: pointer(h.LifecycleValueState(r.State)),
			LeftReason: textRef(l.Reason), RightReason: textRef(r.Reason),
		}
	}
	keys := make([]string, 0, len(pairs))
	for key := range pairs {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		pair := pairs[key]
		record := pair.left
		if record.Key == "" {
			record = pair.right
		}
		domain := h.LifecycleDomain(record.Domain)
		rule, exists := byRule[record.Rule]
		if !exists {
			rule = newRule(record.Rule, domain, "unregistered", "medium", false, "This source does not provide a published comparator.")
		}
		ls := sideState(pair.left, left.Coverage[record.Domain], rule.Key)
		rs := sideState(pair.right, right.Coverage[record.Domain], rule.Key)
		lv, rv := normalize(rule, pair.left.Value), normalize(rule, pair.right.Value)
		finding := h.LifecycleFinding{
			Id: uuid.NewSHA1(runID, []byte(key)), RunId: runID, Domain: domain, Rule: rule, DetectedAt: now, Disposition: "open",
			Left: toSide(ls, pair.left, lv), Right: toSide(rs, pair.right, rv),
			Subject: h.LifecycleSubject{AssetId: uuidRef(record.Subject.AssetID), ComponentId: record.Subject.ComponentID,
				InterfaceId: record.Subject.InterfaceID, RelationshipId: record.Subject.RelationshipID, Label: record.Subject.Label},
			Severity: rule.Severity, Explanation: rule.Explanation,
		}
		finding.Outcome = outcome(rule, exists, ls, rs, lv, rv, pair.right.Outcome)
		if rule.Key == "hardware.count" && input.ComparisonType != "revision_as_of" &&
			ls == "present" && rs == "present" && lv.Number != nil && rv.Number != nil &&
			*rv.Number < *lv.Number && !right.Coverage[record.Domain].Complete && pair.right.Outcome == "" {
			finding.Outcome = "evidence_insufficient"
			finding.Explanation = "The recorded component count is lower. The source has not established complete discovery for this host."
		}
		if pair.right.Explanation != "" {
			finding.Explanation = pair.right.Explanation
		}
		finding.Blocking = rule.Blocking && finding.Outcome != "matched" && finding.Outcome != "not_applicable" && input.ComparisonType != "before_after"
		out.Rows = append(out.Rows, comparisonRow{Key: key, Finding: finding})
		count(&summaries[domain].Coverage, finding)
		count(&out.Coverage, finding)
	}
	for _, domain := range input.Domains {
		summary := summaries[domain]
		if summary.Coverage.ScopeTotal == 0 {
			key := string(domain) + ":coverage"
			result := h.LifecycleOutcome("evidence_insufficient")
			if *summary.LeftState == "source_unavailable" || *summary.RightState == "source_unavailable" {
				result = "source_unavailable"
			} else if *summary.LeftState == "not_applicable" && *summary.RightState == "not_applicable" {
				result = "not_applicable"
			}
			finding := h.LifecycleFinding{
				Id: uuid.NewSHA1(runID, []byte(key)), RunId: runID, Domain: domain, Rule: newRule("evidence.coverage", domain, "evidence_completeness", "medium", false, "No comparable facts were supplied for this domain."),
				Outcome: result, Severity: "medium", Disposition: "open", DetectedAt: now, Subject: h.LifecycleSubject{Label: string(domain)},
				Left: toSide(string(*summary.LeftState), evidence.Record{}, evidence.Value{}), Right: toSide(string(*summary.RightState), evidence.Record{}, evidence.Value{}),
				Explanation: "No comparable facts were supplied for this domain. Check the baseline coverage and source reason.",
			}
			out.Rows = append(out.Rows, comparisonRow{Key: key, Finding: finding})
			count(&summary.Coverage, finding)
			count(&out.Coverage, finding)
		}
		out.Domains = append(out.Domains, *summary)
	}
	return out
}

func combineRecord(current, incoming evidence.Record) evidence.Record {
	if current.Key == "" {
		return incoming
	}
	if !equalValue(current.Value, incoming.Value) || current.State != incoming.State {
		current.State = "conflict"
		current.Explanation = "The source supplies more than one value for the same stable subject."
	}
	current.Evidence = append(current.Evidence, incoming.Evidence...)
	return current
}

func sideState(record evidence.Record, coverage evidence.Coverage, rule string) string {
	if record.Key != "" {
		if record.State != "" {
			return record.State
		}
		return "present"
	}
	// 盘点完整只证明设备集合的范围，不能据此将未登记的型号或角色判为已缺失。
	if rule == "inventory.presence" && coverage.Complete && coverage.State == "present" {
		return "missing"
	}
	switch coverage.State {
	case "source_unavailable", "stale", "not_applicable", "conflict":
		return coverage.State
	default:
		return "not_observed"
	}
}

func normalize(rule h.LifecycleRule, in evidence.Value) evidence.Value {
	out := in
	if in.Text != nil {
		text := strings.TrimSpace(*in.Text)
		if rule.Key == "inventory.role" {
			text = strings.ToLower(text)
		}
		out.Text = &text
	}
	if in.Items != nil && rule.Comparator == "set_membership" {
		out.Items = slices.Clone(in.Items)
		slices.Sort(out.Items)
		out.Items = slices.Compact(out.Items)
	}
	return out
}

func outcome(rule h.LifecycleRule, registered bool, left, right string, lv, rv evidence.Value, native string) h.LifecycleOutcome {
	if !registered {
		return "rule_not_found"
	}
	if native == "rule_not_found" || native == "comparison_error" {
		return h.LifecycleOutcome(native)
	}
	switch {
	case left == "source_unavailable" || right == "source_unavailable":
		return "source_unavailable"
	case left == "stale" || right == "stale":
		return "source_stale"
	case left == "conflict" || right == "conflict":
		return "identity_conflict"
	case left == "not_applicable" || right == "not_applicable":
		return "not_applicable"
	}
	// 专业比较结论由 Fabric/Provision 发出，保留源证据和独立的数据质量。
	if supplied := h.LifecycleOutcome(native); supplied.Valid() &&
		(supplied != "matched" || evaluatable(left) && evaluatable(right)) {
		return supplied
	}
	if !evaluatable(left) || !evaluatable(right) {
		if rule.Comparator == "identity_match" {
			return "identity_unresolved"
		}
		return "evidence_insufficient"
	}
	if left == right && (left == "missing" || left == "tombstone") {
		return "matched"
	}
	if left == "missing" || left == "tombstone" {
		return "extra_on_right"
	}
	if right == "missing" || right == "tombstone" {
		return "missing_on_right"
	}
	if equivalent(rule, lv, rv) && left == right {
		return "matched"
	}
	switch rule.Comparator {
	case "relationship_match":
		return "relationship_changed"
	case "version_policy":
		return "version_mismatch"
	case "identity_match":
		return "identity_conflict"
	default:
		return "value_changed"
	}
}

func equivalent(rule h.LifecycleRule, left, right evidence.Value) bool {
	if left.Number != nil && right.Number != nil && left.Unit == right.Unit && rule.Tolerance != nil {
		return math.Abs(*left.Number-*right.Number) <= float64(*rule.Tolerance)
	}
	return equalValue(left, right)
}

func equalValue(left, right evidence.Value) bool {
	return equalOptional(left.Text, right.Text) && equalOptional(left.Number, right.Number) &&
		equalOptional(left.Boolean, right.Boolean) && left.Unit == right.Unit &&
		(left.IDs == nil) == (right.IDs == nil) && slices.Equal(left.IDs, right.IDs) &&
		(left.Items == nil) == (right.Items == nil) && slices.Equal(left.Items, right.Items)
}

func equalOptional[T comparable](left, right *T) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func evaluatable(state string) bool {
	return state == "present" || state == "missing" || state == "tombstone" || state == "explicit_clear"
}

func toSide(state string, record evidence.Record, normalized evidence.Value) h.LifecycleSide {
	out := h.LifecycleSide{State: h.LifecycleValueState(state), Evidence: []h.LifecycleEvidence{}}
	for _, ref := range record.Evidence {
		out.Evidence = append(out.Evidence, h.LifecycleEvidence{
			System: ref.System, Kind: ref.Kind, Id: uuidRef(ref.ID), EvidenceRef: textRef(ref.EvidenceRef), SourceRevision: textRef(ref.SourceRevision),
			Hash: textRef(ref.Hash), Provider: textRef(ref.Provider), ObservedAt: ref.ObservedAt, ReceivedAt: ref.ReceivedAt,
		})
	}
	if record.Key != "" {
		out.Value, out.Normalized = toValue(record.Value), toValue(normalized)
	}
	return out
}

func toValue(value evidence.Value) *h.LifecycleValue {
	out := h.LifecycleValue{Text: value.Text, Unit: textRef(value.Unit), Boolean: value.Boolean}
	if value.Number != nil {
		out.Number = pointer(float32(*value.Number))
	}
	if value.IDs != nil {
		out.Ids = &value.IDs
	}
	if value.Items != nil {
		out.Items = &value.Items
	}
	return &out
}

func count(stat *h.LifecycleCoverage, f h.LifecycleFinding) {
	stat.ScopeTotal++
	if f.Blocking {
		stat.Blocking++
	}
	if f.Outcome == "not_applicable" {
		stat.NotApplicable++
		return
	}
	stat.Eligible++
	switch f.Outcome {
	case "matched":
		stat.Compared++
		stat.Passed++
	case "value_changed", "missing_on_right", "extra_on_right", "relationship_changed", "version_mismatch":
		stat.Compared++
		stat.Differences++
	case "identity_conflict":
		stat.Compared++
		stat.Differences++
	case "identity_unresolved":
		stat.Unresolved++
	case "source_stale":
		stat.StaleEvidence++
	case "source_unavailable", "evidence_insufficient", "rule_not_found":
		stat.MissingEvidence++
	default:
		stat.Failed++
	}
}
