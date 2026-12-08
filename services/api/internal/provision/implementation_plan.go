package provision

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
	"net/http"
	"slices"
	"strconv"
)

func (s *Service) readWorkbenchPlan(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	plan, _, err := s.implementationPlan(r, p)
	if err == nil {
		iam.JSON(w, 200, plan)
	}
	return err
}

func windowBounds(r *http.Request, total, defaultSize int) (int, int, error) {
	size := defaultSize
	start := 0
	for _, v := range []struct {
		name string
		out  *int
	}{{"offset", &start}, {"limit", &size}} {
		if raw := r.URL.Query().Get(v.name); raw != "" {
			n, e := strconv.Atoi(raw)
			if e != nil || n < 0 {
				return 0, 0, iam.Invalid
			}
			*v.out = n
		}
	}
	if size < 1 || size > 200 {
		return 0, 0, iam.Invalid
	}
	start = min(start, total)
	return start, min(total, start+size), nil
}

func (s *Service) previewWorkbenchAddresses(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	batch, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	if _, err = scanBatch(s.IAM.Pool.QueryRow(r.Context(), "SELECT "+batchColumns+batchJoins+" WHERE "+scopedManifest+" AND b.batch_id=$4", p.TenantID, p.ProjectID, p.DeploymentID, batch)); err != nil {
		return visibleRowError(err)
	}
	var doc h.ProvisionImplementationDraft
	if err = iam.Decode(r, &doc); err != nil {
		return err
	}
	targets, err := s.implementationTargets(r, p, batch)
	if err != nil {
		return err
	}
	networks := addressNetworkInputs(targets)
	_, rows, _, err := s.implementationAddresses(r, targets, doc.Groups, uuid.Nil, nil, workbenchAddressOptions{scope: doc.AddressScope}, networks)
	if err != nil {
		return err
	}
	out := h.ProvisionImplementationAddressPreview{Allocations: rows, Total: len(rows)}
	if doc.AddressScope != nil {
		ports, e := addressScopePorts(*doc.AddressScope, doc.Groups, networks)
		if e != nil {
			return e
		}
		out = reviewedAddresses(*doc.AddressScope, ports, rows)
	}
	start, end, err := windowBounds(r, out.Total, 50)
	if err != nil {
		return err
	}
	out.Allocations = append([]h.ProvisionImplementationAddressAllocation{}, out.Allocations[start:end]...)
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) saveWorkbenchPlan(w http.ResponseWriter, r *http.Request, p *iam.Principal, batch uuid.UUID, doc h.ProvisionImplementationDraft, targets map[uuid.UUID]implementationTarget) error {
	status := "confirmed"
	if doc.Action != nil {
		switch *doc.Action {
		case "draft":
			status = "draft"
		case "confirm":
		default:
			return iam.Invalid
		}
	}
	if len(doc.Groups) > 100 {
		return iam.Invalid
	}
	sources := map[uuid.UUID]implementationSource{}
	for _, g := range doc.Groups {
		for _, id := range g.TargetIds {
			t, ok := targets[id]
			if !ok {
				return iam.Missing
			}
			sources[id] = implementationSource{Release: t.release, CMDB: t.revision, Parameters: t.parameters}
		}
	}
	key := uuid.NewSHA1(batch, []byte(fingerprintJSON([]any{doc, sources})))
	if doc.Action != nil {
		key = uuid.NewSHA1(batch, []byte(fingerprintJSON(doc)))
		if status == "confirmed" {
			// 回采或重新装机可改变同一规划端口的必要执行参数。相同证据的重试沿用原请求。
			evidence := map[uuid.UUID][]h.ProvisionNICBinding{}
			for _, g := range doc.Groups {
				for _, id := range g.TargetIds {
					t := bindImplementationNICs(targets[id], values(g.PortBindings))
					evidence[id] = t.bindings
				}
			}
			key = uuid.NewSHA1(batch, []byte(fingerprintJSON([]any{doc, evidence})))
		}
	}
	if status == "confirmed" && slices.ContainsFunc(doc.Groups, func(g h.ProvisionImplementationGroup) bool {
		return len(values(g.AddressRules)) > 0 || len(values(g.AddressReviews)) > 0
	}) {
		// 按编号编址的命令与旧的顺序配址工件使用独立身份。相同输入重试仍命中同一工件。
		numbers := make(map[uuid.UUID]uint32, len(sources))
		for id := range sources {
			numbers[id] = hostAddressNumber(targets[id].label)
		}
		key = uuid.NewSHA1(key, []byte(fingerprintJSON([]any{"numbered-host-address-v1", numbers})))
	}
	out := h.ProvisionImplementationPlan{PlanId: key, BatchId: &batch, Status: &status, Groups: doc.Groups}
	err := s.IAM.Transaction(r, "provision.implementation.plan", batch.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", batch.String()); e != nil {
			return e
		}
		var prior *uuid.UUID
		e := tx.QueryRow(ctx, "SELECT (SELECT plan_id FROM provision.implementation_plan WHERE batch_id=$1 ORDER BY created_at DESC,plan_id DESC LIMIT 1)", batch).Scan(&prior)
		if e != nil {
			return e
		}
		e = tx.QueryRow(ctx, "SELECT created_at,ip_plan_revision_ids FROM provision.implementation_plan WHERE plan_id=$1", key).Scan(&out.CreatedAt, &out.IpPlanRevisionIds)
		if e == nil {
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if doc.Action != nil && (prior == nil) != (doc.BasePlanId == nil) || doc.BasePlanId != nil && (prior == nil || *prior != *doc.BasePlanId) {
			return businessFailure(409, "IMPLEMENTATION_DRAFT_CHANGED", "方案已有新修订，请读回后保留本次编辑")
		}
		var nodes []h.ProvisionImplementationNode
		revisions := []uuid.UUID{}
		var script *string
		if status == "confirmed" {
			if e = validateStageGroups(doc.Groups, targets); e != nil {
				return e
			}
			if e = validateImplementation(doc.Groups, targets); e != nil {
				return e
			}
			if prior != nil {
				var previous map[uuid.UUID]implementationSource
				if e = tx.QueryRow(ctx, "SELECT source_revisions FROM provision.implementation_plan WHERE plan_id=$1", *prior).Scan(&previous); e != nil {
					return e
				}
				for id, old := range previous {
					if old.AdoptedRelease != nil {
						old.Release = *old.AdoptedRelease
						old.AdoptedRelease = nil
					}
					if next, ok := sources[id]; ok && fingerprintJSON(old) != fingerprintJSON(next) {
						return businessFailure(409, "IMPLEMENTATION_SOURCE_CHANGED", "装机批次已采用新发布，请保存新草稿并核对变更")
					}
				}
			}
			if e = resolveWorkbenchPackages(ctx, doc.Groups, targets); e != nil {
				return e
			}
			networks := addressNetworkInputs(targets)
			resolved, rows, _, e := s.implementationAddresses(r, targets, doc.Groups, key, nil, workbenchAddressOptions{}, networks)
			if e != nil {
				return e
			}
			if e = validateImplementation(resolved, targets); e != nil {
				return e
			}
			reviewedDomains := map[uuid.UUID]bool{}
			for _, g := range doc.Groups {
				for _, review := range values(g.AddressReviews) {
					if review.GroupName != g.Name || value(review.Digest) == "" {
						return iam.Invalid
					}
					ports, e := addressScopePorts(review, doc.Groups, networks)
					if e != nil {
						return e
					}
					updated := reviewedAddresses(review, ports, rows)
					if value(updated.Review.Digest) != value(review.Digest) {
						return businessFailure(409, "ADDRESS_PREVIEW_CHANGED", g.Name+" · "+review.NetworkGroup+" 的可分配地址已变化，请在网络页重新自动配址")
					}
					for _, row := range updated.Allocations {
						if row.AddressDomainId != nil {
							reviewedDomains[*row.AddressDomainId] = true
						}
					}
				}
			}
			pinned := map[addressSlot]string{}
			for _, row := range rows {
				if row.Status != "conflict" && row.AddressDomainId != nil && row.PrefixId != nil && row.Cidr != nil {
					pinned[addressSlot{row.TargetId, row.ConnectionId, *row.AddressDomainId, *row.PrefixId}] = *row.Cidr
				}
			}
			blockedDomains := blockConflictingAddressDomains(rows)
			var confirmed []h.ProvisionImplementationAddressAllocation
			resolved, confirmed, revisions, e = s.implementationAddresses(r, targets, doc.Groups, key, blockedDomains, workbenchAddressOptions{pinned: pinned, reviewedDomains: reviewedDomains}, networks)
			if e != nil {
				return e
			}
			allocationIssues := map[uuid.UUID][]string{}
			for _, row := range append(rows, confirmed...) {
				if row.Status == "conflict" && !slices.Contains(allocationIssues[row.TargetId], value(row.Reason)) {
					allocationIssues[row.TargetId] = append(allocationIssues[row.TargetId], value(row.Reason))
				}
			}
			for id, source := range sources {
				if next := targets[id].release; next != source.Release {
					source.AdoptedRelease = &next
					sources[id] = source
				}
			}
			if e = s.adoptImplementationIPReleases(r, tx, p, batch, targets, sources); e != nil {
				return e
			}
			nodes = implementationNodes(h.ProvisionImplementationPlan{Groups: resolved}, targets)
			for i := range nodes {
				if msgs := allocationIssues[nodes[i].TargetId]; len(msgs) > 0 {
					(*nodes[i].StageIssues)["network"] = append((*nodes[i].StageIssues)["network"], msgs...)
				}
			}
			script = &implementationScript
		}
		if revisions == nil {
			revisions = []uuid.UUID{}
		}
		out.IpPlanRevisionIds = &revisions
		return tx.QueryRow(ctx, `INSERT INTO provision.implementation_plan(plan_id,batch_id,groups,status,effective_nodes,source_revisions,ip_plan_revision_ids,runner_script) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING created_at`, key, batch, doc.Groups, status, nodes, sources, revisions, script).Scan(&out.CreatedAt)
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}

func (s *Service) frozenImplementationScript(r *http.Request, plan uuid.UUID) (string, error) {
	var saved *string
	err := s.IAM.Pool.QueryRow(r.Context(), "SELECT runner_script FROM provision.implementation_plan WHERE plan_id=$1", plan).Scan(&saved)
	if err != nil {
		return "", err
	}
	if saved == nil {
		return implementationScript, nil
	}
	return *saved, nil
}
func implementationFingerprint(script string, nodes []h.ProvisionImplementationNode, targets map[uuid.UUID]implementationTarget) string {
	hash := sha256.Sum256([]byte(script))
	serials := make([]string, len(nodes))
	for i, node := range nodes {
		serials[i] = value(targets[node.TargetId].serial)
	}
	return fingerprintJSON([]any{hex.EncodeToString(hash[:]), nodes, serials})
}
func (s *Service) implementationPreview(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	plan, batch, err := s.implementationPlan(r, p)
	if err != nil {
		return err
	}
	if value(plan.Status) == "draft" {
		return businessFailure(409, "IMPLEMENTATION_DRAFT", "请先确认方案并生成命令")
	}
	targets, err := s.implementationTargets(r, p, batch)
	if err != nil {
		return err
	}
	nodes, err := s.effectiveImplementationNodes(r, plan, targets)
	if err != nil {
		return err
	}
	script, err := s.frozenImplementationScript(r, plan.PlanId)
	if err != nil {
		return err
	}
	digest := implementationFingerprint(script, nodes, targets)
	if raw := r.URL.Query().Get("target_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil {
			return iam.Invalid
		}
		i := slices.IndexFunc(nodes, func(n h.ProvisionImplementationNode) bool { return n.TargetId == id })
		if i < 0 {
			return iam.Missing
		}
		nodes = nodes[i : i+1]
	}
	total := len(nodes)
	start, end, err := windowBounds(r, total, 50)
	if err != nil {
		return err
	}
	out := h.ProvisionImplementationPreview{PlanId: plan.PlanId, Nodes: nodes[start:end], Total: &total, ScriptSha256: digest}
	query := r.URL.Query()
	if query.Get("readiness_only") == "true" {
		for i := range out.Nodes {
			stages := []string{}
			for _, step := range out.Nodes[i].Steps {
				if stage := stepStage(step); !slices.Contains(stages, stage) {
					stages = append(stages, stage)
				}
			}
			out.Nodes[i].ActionStages = &stages
			out.Nodes[i].Steps = []h.ProvisionImplementationStep{}
		}
		iam.JSON(w, 200, out)
		return nil
	}

	if stage := query.Get("stage"); stage != "" {
		if query.Get("target_id") == "" || !slices.Contains(implementationStages, stage) {
			return iam.Invalid
		}
		round := 0
		if raw := query.Get("round"); raw != "" {
			round, err = strconv.Atoi(raw)
			if err != nil || round < 1 {
				return iam.Invalid
			}
		}
		if query.Get("include_script") != "false" {
			node := nodes[0]
			var host frozenExecutionNode
			host.Input.Target, host.Input.Serial, host.Input.Steps = node.TargetId, value(targets[node.TargetId].serial), node.Steps
			body, artifact := previewFlowsArtifact(script, host, stage, round)
			if round > 0 && !slices.Contains(artifact.Rounds, round) {
				return iam.Missing
			}
			out.Script, out.Artifact = body, &artifact
		}
	} else if query.Get("include_script") != "false" {
		out.Script = script
	}
	// 旧工件的阶段沿用实际调度规则。仅补展示字段，运行签名和上面生成的入参保持原样。
	for i := range out.Nodes {
		for j := range out.Nodes[i].Steps {
			step := &out.Nodes[i].Steps[j]
			if step.Stage == nil {
				stage := stepStage(*step)
				step.Stage = &stage
			}
		}
	}
	iam.JSON(w, 200, out)
	return nil
}
