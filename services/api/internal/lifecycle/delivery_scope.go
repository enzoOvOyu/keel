package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

func normalizeDeliveryScope(scope *h.LifecycleDeliveryScope) (h.LifecycleDeliveryScope, error) {
	if scope == nil {
		return h.LifecycleDeliveryScope{Type: "project"}, nil
	}
	out := h.LifecycleDeliveryScope{Type: scope.Type, Id: scope.Id}
	switch out.Type {
	case "project", "unplaced":
		if out.Id != nil {
			return out, iam.Invalid
		}
	case "rack", "asset", "fabric_delivery", "provision_delivery", "network_group":
		if out.Id == nil || *out.Id == uuid.Nil {
			return out, iam.Invalid
		}
	default:
		return out, iam.Invalid
	}
	return out, nil
}

func deliveryQueryScope(r *http.Request) (h.LifecycleDeliveryScope, error) {
	values := r.URL.Query()
	kind := values.Get("scope_type")
	if kind == "" && values.Get("scope_id") == "" {
		return normalizeDeliveryScope(nil)
	}
	out := h.LifecycleDeliveryScope{Type: h.LifecycleDeliveryScopeType(kind)}
	if raw := values.Get("scope_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return out, iam.Invalid
		}
		out.Id = &id
	}
	return normalizeDeliveryScope(&out)
}

func deliveryPhase(phase *h.LifecycleDeliveryPhase, b h.LifecycleDeliveryBaselines) h.LifecycleDeliveryPhase {
	if phase != nil {
		return *phase
	}
	if b.Provision != nil {
		return "installed"
	}
	if b.Fabric != nil {
		return "network_implementation"
	}
	return "planning"
}

func deliveryScopeKey(scope h.LifecycleDeliveryScope) string {
	key := string(scope.Type)
	if scope.Id != nil {
		key += ":" + scope.Id.String()
	}
	return key
}

func scopeName(scope *h.LifecycleDeliveryScope, name string, total int) {
	scope.Label, scope.MemberCount = textRef(name), pointer(total)
}

func deliveryTargetIDs(targets []evidence.DeliveryTarget) []uuid.UUID {
	ids := make([]uuid.UUID, len(targets))
	for i, target := range targets {
		ids[i] = target.ID
	}
	return ids
}

// 备件调整只作用在正式发布的网络实施输入。装机目标仍沿原规划和独立交付目标。
func (s *Service) deliveryTargets(ctx context.Context, p *iam.Principal, baselines h.LifecycleDeliveryBaselines, scope h.LifecycleDeliveryScope) ([]evidence.DeliveryTarget, h.LifecycleDeliveryScope, error) {
	if baselines.Planning == nil || baselines.Planning.RevisionId == nil {
		if scope.Type != "project" {
			return nil, scope, iam.Missing
		}
		scopeName(&scope, "", 0)
		return nil, scope, nil
	}
	revision := *baselines.Planning.RevisionId
	base, err := s.CMDB.ReadLifecycleDeliveryTargets(ctx, *p, revision)
	if err != nil {
		return nil, scope, err
	}
	amended := baselines.Planning.InputRevisionId
	if amended == nil && baselines.Fabric != nil {
		amended = baselines.Fabric.InputRevisionId
	}
	if amended != nil && *amended != revision {
		network, err := s.CMDB.ReadLifecycleDeliveryTargets(ctx, *p, *amended)
		if err != nil {
			return nil, scope, err
		}
		base = slices.DeleteFunc(base, func(t evidence.DeliveryTarget) bool { return t.Group == "network" })
		for _, target := range network {
			if target.Group == "network" {
				base = append(base, target)
			}
		}
	}

	if scope.Type == "network_group" {
		if err := s.attachNetworkGroups(ctx, p, baselines, base); err != nil {
			return nil, scope, err
		}
	}
	var selected []evidence.DeliveryTarget
	var label string
	switch scope.Type {
	case "project":
		selected = base
	case "fabric_delivery", "provision_delivery":
		list, owner := baselines.FabricHistory, s.Fabric
		if scope.Type == "provision_delivery" {
			list, owner = baselines.ProvisionHistory, s.Provision
		}
		if list == nil {
			return nil, scope, iam.Missing
		}
		i := slices.IndexFunc(*list, func(source h.LifecycleSource) bool { return source.Id != nil && *source.Id == *scope.Id })
		if i < 0 {
			return nil, scope, iam.Missing
		}
		source := (*list)[i]
		set, err := owner.ReadLifecycleEvidence(ctx, *p, evidence.Request{
			Baseline: evidence.Baseline{Kind: string(source.Kind), ID: *source.Id, Layer: "observed"}, Domains: []string{},
		})
		if err != nil {
			return nil, scope, err
		}
		members := deliveryIDSet(set.AssetIDs)
		label = source.Label
		for _, target := range base {
			if members[target.ID] {
				selected = append(selected, target)
			}
		}
	default:
		for _, target := range base {
			match := false
			switch scope.Type {
			case "rack":
				match = target.RackID != nil && *target.RackID == *scope.Id
				label = deliveryScopeLabel(match, label, target.RackLabel)
			case "asset":
				match = target.ID == *scope.Id
				if !match && target.ParentID != nil && *target.ParentID == *scope.Id {
					match = true
					label = deliveryScopeLabel(true, label, target.ParentLabel)
				}
				label = deliveryScopeLabel(match, label, target.Label)
			case "network_group":
				for _, group := range target.NetworkGroups {
					if group.ID == *scope.Id {
						match = true
						label = deliveryScopeLabel(true, label, group.Label)
						break
					}
				}
			case "unplaced":
				match = target.RackID == nil
			}
			if match {
				selected = append(selected, target)
			}
		}
	}
	if scope.Type != "project" && len(selected) == 0 {
		return nil, scope, iam.Missing
	}
	slices.SortFunc(selected, func(a, b evidence.DeliveryTarget) int { return strings.Compare(a.ID.String(), b.ID.String()) })
	scopeName(&scope, label, len(selected))
	return selected, scope, nil
}

func deliveryScopeLabel(match bool, current, candidate string) string {
	if match && current == "" {
		return candidate
	}
	return current
}

func deliveryIDSet(ids []uuid.UUID) map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func filterDeliverySources(phase h.LifecycleDeliveryPhase, b h.LifecycleDeliveryBaselines) h.LifecycleDeliveryBaselines {
	if phase == "planning" {
		b.Fabric, b.FabricHistory = nil, nil
	}
	if phase != "installed" {
		b.Provision, b.ProvisionHistory = nil, nil
	}
	return b
}

// 批次可以限定规划核查的成员，但其实际事实仍归原工程阶段。
func phaseWorkspaceBaselines(phase h.LifecycleDeliveryPhase, b h.LifecycleDeliveryBaselines, scope h.LifecycleDeliveryScope) h.LifecycleDeliveryBaselines {
	selected := filterDeliverySources(phase, b)
	if scope.Type == "fabric_delivery" {
		selected.FabricHistory = b.FabricHistory
	}
	if scope.Type == "provision_delivery" {
		selected.ProvisionHistory = b.ProvisionHistory
	}
	return selected
}

type deliveryGroup struct {
	scope   h.LifecycleDeliveryScope
	members []evidence.DeliveryTarget
}

func groupDeliveryTargets(scope h.LifecycleDeliveryScope, targets []evidence.DeliveryTarget) []deliveryGroup {
	groups := map[string]*deliveryGroup{}
	for _, target := range targets {
		var row h.LifecycleDeliveryScope
		switch {
		case scope.Type != "project":
			row = h.LifecycleDeliveryScope{Type: "asset", Id: pointer(target.ID), Label: textRef(target.Label)}
		case target.RackID != nil:
			row = h.LifecycleDeliveryScope{Type: "rack", Id: target.RackID, Label: textRef(target.RackLabel)}
		default:
			row = h.LifecycleDeliveryScope{Type: "unplaced"}
		}
		key := deliveryScopeKey(row)
		if groups[key] == nil {
			groups[key] = &deliveryGroup{scope: row}
		}
		groups[key].members = append(groups[key].members, target)
	}
	out := make([]deliveryGroup, 0, len(groups))
	for _, group := range groups {
		group.scope.MemberCount = pointer(len(group.members))
		out = append(out, *group)
	}
	label := func(scope h.LifecycleDeliveryScope) string {
		if scope.Label == nil {
			return ""
		}
		return strings.ToLower(*scope.Label)
	}
	slices.SortFunc(out, func(a, b deliveryGroup) int {
		if a.scope.Type == "unplaced" || b.scope.Type == "unplaced" {
			return strings.Compare(string(a.scope.Type), string(b.scope.Type))
		}
		if order := strings.Compare(label(a.scope), label(b.scope)); order != 0 {
			return order
		}
		return strings.Compare(deliveryScopeKey(a.scope), deliveryScopeKey(b.scope))
	})
	return out
}

func (s *Service) visibleDeliveryRun(ctx context.Context, p *iam.Principal, run h.LifecycleRun) error {
	if run.DeliveryBaselines == nil {
		return nil
	}
	// 历史检查包含结果值。重新核对工程事实和所用模块的读取权，而不依赖旧执行者权限。
	b := run.DeliveryBaselines
	if run.DeliveryPhase != nil {
		selected := filterDeliverySources(*run.DeliveryPhase, *b)
		b = &selected
	}
	for _, owner := range []struct {
		included bool
		read     string
	}{
		{b.Planning != nil, "cmdb.assets.read"},
		{b.Fabric != nil, "fabric.read"},
		{b.Provision != nil, "provision.read"},
	} {
		if owner.included && !s.IAM.Allowed(ctx, p.UserID, owner.read, p.TenantID, p.ProjectID, p.DeploymentID) {
			return iam.Denied
		}
	}
	if b.Planning != nil && b.Planning.RevisionId != nil {
		_, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
			Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *b.Planning.RevisionId, Layer: "recorded"}, Domains: []string{"scope"},
		})
		if errors.Is(err, iam.Missing) {
			return iam.Denied
		}
		return err
	}
	return nil
}

func (s *Service) checkDeliveryRunByID(ctx context.Context, p *iam.Principal, id uuid.UUID) error {
	run, err := readRun(ctx, s.IAM.Pool, p, id)
	if err != nil {
		return err
	}
	return s.visibleDeliveryRun(ctx, p, run)
}

func filterVisibleDelivery[T any](ctx context.Context, s *Service, p *iam.Principal, items []T, runOf func(T) h.LifecycleRun) ([]T, error) {
	checked := map[string]error{}
	out := make([]T, 0, len(items))
	for _, item := range items {
		run := runOf(item)
		if run.DeliveryBaselines != nil {
			key := jsonHash([]any{run.DeliveryPhase, run.DeliveryBaselines})
			err, known := checked[key]
			if !known {
				err = s.visibleDeliveryRun(ctx, p, run)
				checked[key] = err
			}
			if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		out = append(out, item)
	}
	return out, nil
}
