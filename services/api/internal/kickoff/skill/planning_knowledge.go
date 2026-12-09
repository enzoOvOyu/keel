package skill

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/knowledge"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/ragflow"
)

type planningKnowledge struct {
	Catalog   c.KickoffEngineeringCatalog
	Support   map[string][]uuid.UUID
	Missing   []string
	Topics    []string
	Retrieval *RetrievalEvidence
}

// PlanningReferenceIntentConflict identifies an explicit network choice that
// cannot be planned with the selected product's published reference.
type PlanningReferenceIntentConflict struct {
	ReferenceID     string
	ComputePatterns []string
}

func (e *PlanningReferenceIntentConflict) Error() string {
	return fmt.Sprintf("当前组网要求与所选设备的 %s 参考方案不兼容，请调整工程输入。参考计算网模式：%s / The network choice conflicts with the selected device's %s reference. Change the engineering input. Reference compute patterns: %s", e.ReferenceID, strings.Join(e.ComputePatterns, ", "), e.ReferenceID, strings.Join(e.ComputePatterns, ", "))
}

const BasePODNDRWiringSource = "https://docs.nvidia.com/dgx-basepod/reference-architecture-infrastructure-foundation-enterprise-ai/latest/reference-architectures.html#dgx-basepod-with-ndr400-compute-fabric"

func sameReferenceDocument(reference, source string) bool {
	a, err := url.Parse(reference)
	if err != nil {
		return false
	}
	b, err := url.Parse(source)
	if err != nil {
		return false
	}
	if a.Hostname() != b.Hostname() || a.Scheme != "https" || b.Scheme != "https" {
		return false
	}
	if a.Hostname() == "partners.nvidia.com" && strings.EqualFold(a.Path, "/DocumentDetails") {
		return strings.EqualFold(b.Path, a.Path) && a.Query().Get("DocID") != "" && a.Query().Get("DocID") == b.Query().Get("DocID")
	}
	if a.Hostname() == "partners.nvidia.com" && a.Path == "/" && a.Fragment != "" {
		return b.Path == a.Path && b.Fragment == a.Fragment
	}

	// NVIDIA 的 Enterprise RA 已从 /enterprise-reference-architectures/<产品>/latest/
	// 迁移至 /reference-architectures/<产品>/。只接受同一出版方、同一产品族。
	family := func(u *url.URL) string {
		if u.Host != "docs.nvidia.com" {
			return ""
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 3 && (parts[0] == "reference-architectures" ||
			parts[0] == "enterprise-reference-architectures" && parts[2] == "latest") {
			return parts[1]
		}
		return ""
	}
	if f := family(a); f != "" && f == family(b) {
		return true
	}
	if a.Path == b.Path {
		return true
	}
	// Exact versioned documentation family; never match by GPU substring/title.
	if i := strings.Index(a.Path, "/latest/"); i >= 0 {
		return strings.HasPrefix(b.Path, a.Path[:i+len("/latest/")])
	}
	return false
}

// Multi-platform cabling manifests have a separate port table for each tray.
func planningReferenceExcerpt(reference, source, excerpt string) bool {
	if !sameReferenceDocument(reference, source) {
		return false
	}
	page, section, _ := strings.Cut(reference, "#")
	if platform, table := strings.CutSuffix(section, "-compute-tray-connections"); table {
		sourcePage, _, _ := strings.Cut(source, "#")
		return page == sourcePage && strings.Contains(strings.ToLower(excerpt), platform)
	}
	return true
}

func EvidenceMatchesReference(ref c.KickoffEngineeringReference, item Evidence) bool {
	source, _ := item.Locator["canonical_url"].(string)
	if doc := referenceGuide(ref.ReferenceId); doc != nil {
		if !item.Approved || !sameReferenceDocument(doc.URL, source) {
			return false
		}
		if item.Locator["original_chunk_id"] != nil {
			page, _ := item.Locator["page"].(*int)
			return page != nil && slices.ContainsFunc(doc.Pages, func(p referencePage) bool { return p.Page == *page })
		}
		return true
	}
	return item.Approved && slices.ContainsFunc(ref.SourceUrls, func(url string) bool {
		return planningReferenceExcerpt(url, source, fmt.Sprint(item.Locator["section"])+" "+item.Text)
	})
}

func planningKnowledgeQueries(in Input, platforms []string, sources []knowledge.PlanningSource) (planningKnowledge, []knowledge.PlanningQuery, error) {
	catalog := EngineeringCatalog()
	state := planningKnowledge{Catalog: catalog, Support: map[string][]uuid.UUID{}}
	state.Catalog.References = nil
	input, _ := in.Context["input"].(map[string]any)
	technology := fmt.Sprint(input["network_technology"])
	requested := ""
	if p, ok := input["compute_pattern"].(*c.KickoffInteractiveInputComputePattern); ok && p != nil {
		requested = string(*p)
	}
	// Context also accepts JSON-normalized values in focused evaluations.
	if value, ok := input["compute_pattern"].(string); ok {
		requested = value
	}
	topics := map[string]string{"architecture": `"network architecture" OR "network fabric" OR "leaf" OR "spine" OR "rail" OR "dual plane"`}
	if technology == "infiniband" {
		topics["compute"] = `InfiniBand OR NDR OR Quantum`
	} else if technology == "roce" {
		topics["compute"] = `RoCE OR Spectrum OR Ethernet`
	} else {
		topics["compute"] = `InfiniBand OR RoCE OR Ethernet OR NVLink`
	}
	enabled := func(key string) bool {
		switch v := input[key].(type) {
		case *bool:
			return v != nil && *v
		case bool:
			return v
		}
		return false
	}
	if enabled("include_oob") {
		topics["oob"] = `"out of band" OR "out-of-band" OR BMC OR IPMI`
	}
	if enabled("include_host_management") {
		topics["host_management"] = `"in-band management" OR "inband network" OR "host management"`
	}
	if enabled("include_storage") {
		topics["storage"] = `"storage network" OR "storage fabric" OR storage`
	}
	reviewRefs, _ := in.Context["review_reference_ids"].([]string)
	topics["scale_out"] = `"scalable unit" OR "per SU" OR "nodes per unit" OR "component counts" OR "uplinks per leaf"`
	if scope, ok := input["site_scope"].(map[string]any); ok {
		for _, topic := range []struct{ key, name, query string }{
			{"reference_scale_review", "scale_out", `"component counts" OR "scale out" OR "spine-leaf group" OR "scalable unit" OR "uplinks per leaf" OR "oversubscription" OR "non-blocking"`},
			{"external_handoff_count", "customer_edge", `"customer edge" OR "customer gateway" OR border`},
			{"storage_groups", "site_storage", `"storage fabric" OR "converged network" OR "user storage"`},
			{"facility_group_count", "facility", `"liquid cooling" OR CDU OR "power distribution"`},
			{"path_count", "cabling", `"cable routing" OR fiber OR optical`},
		} {
			if _, ok := scope[topic.key]; ok {
				topics[topic.name] = topic.query
			}
		}
	}
	topics["compute_wiring"] = `"port mapping" OR "rails per leaf" OR "twin-planar" OR "breakout" OR "shuffle"`
	topics["compute_uplinks"] = `"uplinks per leaf" OR "inter-switch" OR "switch ISL" OR "non-blocking" OR "oversubscription"`
	topics["ports"] = `ports OR interfaces OR breakout OR transceiver OR ConnectX OR BlueField`
	for topic := range topics {
		state.Topics = append(state.Topics, topic)
	}
	sort.Strings(state.Topics)
	preferred, _ := input["preferred_references"].(map[string]string)
	if len(preferred) == 0 {
		preferred = map[string]string{}
		if raw, ok := input["preferred_references"].(map[string]any); ok {
			for platform, value := range raw {
				if id, ok := value.(string); ok {
					preferred[platform] = id
				}
			}
		}
	}
	if preview, _ := in.Context["include_document_only_references"].(bool); preview {
		catalog.References = append(catalog.References, previewHardwareReferences(reviewRefs)...)
	}
	reviewed, _ := in.Context["reviewed_compute_networks"].([]c.KickoffEffectiveComputeNetwork)
	reviewComplete, _ := in.Context["compute_review_complete"].(bool)
	if reviewComplete {
		for _, network := range reviewed {
			if !contains(reviewRefs, network.ReferenceId) {
				reviewRefs = append(reviewRefs, network.ReferenceId)
			}
		}
	}
	compatible := func(ref c.KickoffEngineeringReference) bool {
		if requested != "" {
			return contains(ref.PatternIds, requested)
		}
		if technology != "infiniband" && technology != "roce" && technology != "ethernet" {
			return true
		}
		for _, pattern := range catalog.Patterns {
			if pattern.NetworkPlane == "compute" && contains(ref.PatternIds, pattern.PatternId) &&
				(contains(pattern.Technologies, technology) || (technology == "ethernet" && contains(pattern.Technologies, "roce"))) {
				return true
			}
		}
		return false
	}
	sameProduct := func(candidate c.KickoffEngineeringReference, preferredID string) bool {
		if preferredID == candidate.ReferenceId {
			return true
		}
		for _, other := range catalog.References {
			if other.ReferenceId == preferredID && other.PreferredModelIds != nil && candidate.PreferredModelIds != nil {
				return slices.ContainsFunc(*other.PreferredModelIds, func(id uuid.UUID) bool { return slices.Contains(*candidate.PreferredModelIds, id) })
			}
		}
		return false
	}
	queries := []knowledge.PlanningQuery{}
	seen := map[string]bool{}
	for _, ref := range catalog.References {
		if reviewComplete && len(reviewRefs) == 0 {
			break
		}
		if len(reviewRefs) > 0 && !contains(reviewRefs, ref.ReferenceId) {
			continue
		}
		applicable := len(reviewRefs) > 0 // the generator has already selected these references
		for _, family := range platforms {
			if contains(ref.Platforms, family) && (preferred[family] == "" || sameProduct(ref, preferred[family])) {
				applicable = true
			}
		}
		if !applicable {
			continue
		}
		if !compatible(ref) {
			// 具体设备型号不兼容时，让操作者调整组网要求，避免候选切换到其它产品的资料。
			if slices.ContainsFunc(platforms, func(family string) bool { return preferred[family] == ref.ReferenceId }) && !slices.ContainsFunc(catalog.References, func(other c.KickoffEngineeringReference) bool {
				return sameProduct(other, ref.ReferenceId) && compatible(other)
			}) {
				conflict := &PlanningReferenceIntentConflict{ReferenceID: ref.ReferenceId}
				for _, pattern := range catalog.Patterns {
					if pattern.NetworkPlane == "compute" && contains(ref.PatternIds, pattern.PatternId) {
						conflict.ComputePatterns = append(conflict.ComputePatterns, pattern.PatternId)
					}
				}
				return state, nil, conflict
			}
			continue
		}
		// A discovery directory may list multiple tracks. Only the scoped design
		// document can justify sizing or wiring for a matrix-backed reference.
		if guide := referenceGuide(ref.ReferenceId); guide != nil {
			ref.SourceUrls = []string{guide.URL}
		}
		state.Catalog.References = append(state.Catalog.References, ref)
		for _, source := range sources {
			matches := false
			for _, u := range ref.SourceUrls {
				if sameReferenceDocument(u, source.URL) {
					matches = true
					break
				}
			}
			if !matches {
				continue
			}
			if doc := referenceGuide(ref.ReferenceId); doc != nil && sameReferenceDocument(doc.URL, source.URL) {
				for _, page := range doc.Pages {
					queries = append(queries, knowledge.PlanningQuery{Source: source.Revision, Topic: "reference_page", OriginalSHA: doc.SHA256,
						Page: page.Page, Section: page.Section, Anchor: page.Anchor, Synopsis: page.Synopsis})
				}
			}
			for topic, query := range topics {
				key := source.Revision.String() + topic
				if !seen[key] {
					seen[key] = true
					queries = append(queries, knowledge.PlanningQuery{Source: source.Revision, Query: query, Topic: topic})
				}
			}
		}
	}
	sort.Slice(queries, func(i, j int) bool {
		if queries[i].Topic != queries[j].Topic {
			return queries[i].Topic < queries[j].Topic
		}
		return queries[i].Source.String() < queries[j].Source.String()
	})
	return state, queries, nil
}

func (r Runner) addPlanningKnowledge(ctx context.Context, in *Input, platforms []string) (planningKnowledge, error) {
	sources, err := r.Knowledge.PlanningSources(ctx, *in.PackRevision)
	if err != nil {
		return planningKnowledge{}, err
	}
	sourceMetadata := map[uuid.UUID]knowledge.PlanningSource{}
	for _, source := range sources {
		sourceMetadata[source.Revision] = source
	}
	state, queries, err := planningKnowledgeQueries(*in, platforms, sources)
	if err != nil {
		return state, err
	}
	queries = append(queries, accessKnowledgeQueries(*in, sources)...)
	chunks, err := r.Knowledge.PlanningSearch(ctx, *in.PackRevision, queries)
	if err != nil {
		return state, err
	}
	sort.SliceStable(chunks, func(i, j int) bool {
		if chunks[i].Topic != chunks[j].Topic {
			return chunks[i].Topic < chunks[j].Topic
		}
		return planningTopicPriority(chunks[i]) > planningTopicPriority(chunks[j])
	})
	remaining := 32000
	used := map[uuid.UUID]bool{}
	var published []RegionKnowledge
	for _, chunk := range chunks {
		if chunk.OriginalChunkID == nil || chunk.OriginalRevision == nil {
			continue
		}
		// Keep the source original local. The skill receives its reviewed page synopsis.
		_, synopsis, _ := strings.Cut(chunk.Text, "\n")
		synopsis, _, _ = strings.Cut(strings.TrimSpace(synopsis), "\n")
		if synopsis == "" {
			continue
		}
		in.Evidence = append(in.Evidence, Evidence{ID: chunk.ChunkId, Kind: "knowledge_pack", PackRevision: *in.PackRevision, Approved: true, Text: synopsis,
			Locator: map[string]any{"topic": "reference_page", "origin": "published_pack", "source_revision_id": chunk.SourceRevisionId,
				"canonical_url": chunk.CanonicalURL, "title": chunk.Title, "page": chunk.Page, "section": chunk.Section,
				"original_revision_id": *chunk.OriginalRevision, "original_chunk_id": *chunk.OriginalChunkID}})
		published = append(published, RegionKnowledge{Ref: chunk.ChunkId, ChunkID: chunk.ChunkId.String(), DocumentID: chunk.SourceRevisionId.String(), Title: chunk.Title, Version: chunk.DocumentVersion, SourceURL: chunk.CanonicalURL})
	}
	// Guarantee a fair opportunity for every applicable reference before filling topics.
	for _, ref := range state.Catalog.References {
		topics := map[string]bool{}
		refBudget := 32000 / max(1, len(state.Catalog.References))
		for _, chunk := range chunks {
			if chunk.Topic == "reference_page" {
				continue
			}
			matches := false
			for _, u := range ref.SourceUrls {
				if planningReferenceExcerpt(u, chunk.CanonicalURL, fmt.Sprint(chunk.Section)+" "+chunk.Text) {
					matches = true
					break
				}
			}
			if !matches {
				continue
			}
			key := chunk.Topic
			if topics[key] {
				continue
			}
			if documentPageMarker.MatchString(strings.TrimSpace(chunk.Text)) {
				continue
			}
			if used[chunk.ChunkId] {
				topics[key] = true
				if !containsUUID(state.Support[ref.ReferenceId], chunk.ChunkId) {
					state.Support[ref.ReferenceId] = append(state.Support[ref.ReferenceId], chunk.ChunkId)
				}
				continue
			}
			text, start, end := documentKnowledgeExcerpt(chunk.Text, "", min(2400, min(remaining, refBudget)))
			if text == "" {
				continue
			}
			if !used[chunk.ChunkId] {
				if remaining <= 0 {
					continue
				}
				remaining -= len([]rune(text))
				refBudget -= len([]rune(text))
				used[chunk.ChunkId] = true
				in.Evidence = append(in.Evidence, Evidence{ID: chunk.ChunkId, Kind: "knowledge_pack", PackRevision: *in.PackRevision, Approved: true, Text: text, Locator: map[string]any{"source_revision_id": chunk.SourceRevisionId, "page": chunk.Page, "section": chunk.Section, "content_hash": chunk.ContentHash, "title": chunk.Title, "publisher": chunk.Publisher, "canonical_url": chunk.CanonicalURL, "applicability": sourceMetadata[chunk.SourceRevisionId].Applicability, "document_version": chunk.DocumentVersion, "topic": chunk.Topic, "excerpt_start_rune": start, "excerpt_end_rune": end}})
				published = append(published, RegionKnowledge{
					Ref: chunk.ChunkId, ChunkID: chunk.ChunkId.String(), DocumentID: chunk.SourceRevisionId.String(),
					Title: chunk.Title, Version: in.PackRevision.String(), SourceURL: chunk.CanonicalURL,
				})
			}
			topics[key] = true
			state.Support[ref.ReferenceId] = append(state.Support[ref.ReferenceId], chunk.ChunkId)
		}
		for _, topic := range state.Topics {
			if !topics[topic] {
				state.Missing = append(state.Missing, ref.ReferenceId+":"+topic)
			}
		}
	}
	// Use the same time budget for the general architecture and the storage product lookup.
	retrievalCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	storage := make(chan storageRetrieval, 1)
	storageTargets := storageKnowledgeTargets(*in)
	if r.Retriever != nil && len(storageTargets) > 0 {
		go func() { storage <- r.retrieveStorageKnowledge(retrievalCtx, sourceMetadata, storageTargets) }()
	} else {
		storage <- storageRetrieval{status: "not_configured"}
	}
	state.Retrieval = r.addPlanningRAGFlow(retrievalCtx, in, platforms, sourceMetadata, &state)
	if len(published) > 0 {
		if state.Retrieval == nil {
			state.Retrieval = &RetrievalEvidence{Profiles: platforms, Status: "published_pack"}
		}
		state.Retrieval.ApprovedPack = published
	}
	storageEvidence := <-storage
	if len(storageTargets) > 0 {
		if err := r.addPublishedStorageKnowledge(ctx, *in.PackRevision, sources, storageTargets, &storageEvidence); err != nil {
			return state, err
		}
		in.Context["storage_knowledge_support"] = storageEvidence.support
		in.Context["storage_knowledge_status"] = storageEvidence.status
		if state.Retrieval == nil {
			state.Retrieval = &RetrievalEvidence{Profiles: platforms, Status: "not_configured"}
		}
		state.Retrieval.Storage = map[string]any{
			"status": storageEvidence.status, "retrieved": storageEvidence.retrieved,
			"used_in_context": len(storageEvidence.evidence), "product_support": storageEvidence.support,
			"rag_used_in_context": len(storageEvidence.evidence) - storageEvidence.published, "rejected": storageEvidence.rejected,
		}
		state.Retrieval.ApprovedPack = append(state.Retrieval.ApprovedPack, storageEvidence.references...)
		for _, evidence := range storageEvidence.evidence {
			evidence.PackRevision = *in.PackRevision
			in.Evidence = append(in.Evidence, evidence)
		}
	}
	// Reserve evidence for each access design even when no GPU reference matched.
	for _, chunk := range chunks {
		if chunk.Topic != HostAccessTopic && chunk.Topic != StorageAccessTopic && chunk.Topic != OutOfBandTopic || documentPageMarker.MatchString(strings.TrimSpace(chunk.Text)) {
			continue
		}
		text, start, end := documentKnowledgeExcerpt(chunk.Text, "", 900)
		if text == "" {
			continue
		}
		item := Evidence{ID: chunk.ChunkId, Kind: "knowledge_pack", PackRevision: *in.PackRevision, Approved: true, Text: text,
			Locator: map[string]any{"source_revision_id": chunk.SourceRevisionId, "page": chunk.Page, "section": chunk.Section,
				"canonical_url": chunk.CanonicalURL, "title": chunk.Title, "topic": chunk.Topic,
				"content_hash": chunk.ContentHash, "excerpt_start_rune": start, "excerpt_end_rune": end}}
		if index := slices.IndexFunc(in.Evidence, func(previous Evidence) bool { return previous.ID == item.ID }); index >= 0 {
			in.Evidence[index].Locator[chunk.Topic] = true
		} else {
			in.Evidence = append(in.Evidence, item)
			if state.Retrieval == nil {
				state.Retrieval = &RetrievalEvidence{Profiles: platforms, Status: "published_pack"}
			}
			state.Retrieval.ApprovedPack = append(state.Retrieval.ApprovedPack, RegionKnowledge{
				Ref: chunk.ChunkId, ChunkID: chunk.ChunkId.String(), DocumentID: chunk.SourceRevisionId.String(),
				Title: chunk.Title, Version: chunk.DocumentVersion, SourceURL: chunk.CanonicalURL,
			})
		}
	}
	// Missing knowledge is a scoped planning gap, not a new adoption/CMDB gate.
	available := state.Catalog.References[:0]
	for _, ref := range state.Catalog.References {
		if len(state.Support[ref.ReferenceId]) > 0 {
			available = append(available, ref)
		} else {
			state.Missing = append(state.Missing, ref.ReferenceId+":no applicable published source")
		}
	}
	state.Catalog.References = available
	if in.Context == nil {
		in.Context = map[string]any{}
	}
	in.Context["reference_knowledge_support"] = state.Support
	in.Context["knowledge_gaps"] = state.Missing
	return state, nil
}

func hasPublishedSizingEvidence(state planningKnowledge, ref string) bool {
	return len(state.Support[ref]) > 0 && !slices.Contains(state.Missing, ref+":compute") &&
		!slices.Contains(state.Missing, ref+":scale_out")
}

// A planning query concerns wiring and scale, even when the catalog lists an
// architecture overview first. Prefer the approved network chapter or, failing
// that, a directly cited source or the full publication for this exact product.
func referenceWiringSource(pages []string, sources map[uuid.UUID]knowledge.PlanningSource) uuid.UUID {
	var best uuid.UUID
	bestScore := -1
	for id, source := range sources {
		sourcePage := strings.SplitN(source.URL, "#", 2)[0]
		for _, page := range pages {
			if !sameReferenceDocument(page, source.URL) {
				continue
			}
			priority := 0
			if sourcePage == strings.SplitN(page, "#", 2)[0] {
				priority = 2
			}
			if strings.Contains(sourcePage, "/network-fabrics.") || strings.Contains(sourcePage, "/network-logical-architecture") {
				priority += 4
			}
			if priority > bestScore || priority == bestScore && id.String() < best.String() {
				bestScore, best = priority, id
			}
		}
	}
	return best
}

func (r Runner) addPlanningRAGFlow(ctx context.Context, in *Input, platforms []string, sources map[uuid.UUID]knowledge.PlanningSource, state *planningKnowledge) *RetrievalEvidence {
	if r.Retriever == nil {
		return nil
	}
	names := make([]string, 0, len(state.Catalog.References))
	for _, ref := range state.Catalog.References {
		names = append(names, strings.ReplaceAll(ref.ReferenceId, "-", " "))
	}
	query := ragflow.Query{
		Profiles: platforms, Domains: []string{"gpu-platform", "network-infrastructure", "device-specifications"},
		Limit: 8, Question: strings.Join(names, " ") + " " + strings.Join(state.Topics, " ") +
			" reference architecture scalable unit rails uplink breakout, compute tray north-south point-to-point cabling table, in-band and storage port assignments",
	}
	if targets, ok := in.Context["review_reference_scale"].([]string); ok && len(targets) > 0 {
		query.Question += " " + strings.Join(targets, "; ") + " exact size table row, footnotes, compute uplinks and minimum deployment conditions"
	}
	if input, ok := in.Context["input"].(map[string]any); ok {
		if scope, ok := input["site_scope"].(map[string]any); ok && len(scope) > 0 {
			for _, item := range []struct{ key, term string }{
				{"external_handoff_count", "customer edge boundary uplink"},
				{"storage_groups", "dedicated storage converged host in-band storage connectivity"},
				{"reference_scale_review", "documented scale-out table, multi-SU shared uplinks, per-plane one-direction rail bandwidth, oversubscription and core tier"},
				{"facility_group_count", "rack power distribution liquid cooling CDU capacity"},
				{"path_count", "cable routing optical channel and installation"},
			} {
				if _, ok := scope[item.key]; ok {
					query.Question += " " + item.term
				}
			}
			query.Domains = append(query.Domains, "deployment", "facilities")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	audit := &RetrievalEvidence{Profiles: platforms, Status: "no_match", Rejected: map[string]int{}}
	reviewed, _ := in.Context["reviewed_compute_networks"].([]c.KickoffEffectiveComputeNetwork)
	type search struct {
		query        ragflow.Query
		ref          string
		topic        string
		terms        []string
		access       bool
		pageEvidence *Evidence
	}
	var searches []search
	for _, ref := range state.Catalog.References {
		var modes []string
		for _, network := range reviewed {
			if network.ReferenceId == ref.ReferenceId && !contains(modes, network.PatternId) {
				modes = append(modes, network.PatternId)
			}
		}
		targeted := query
		targeted.Profiles = slices.DeleteFunc(slices.Clone(ref.Platforms), func(family string) bool {
			return len(platforms) > 0 && !slices.Contains(platforms, family)
		})
		targeted.Limit = 4
		targeted.SourceRevision = referenceWiringSource(ref.SourceUrls, sources)
		if ref.ReferenceId == "vera-rubin-nvl72-ncp" {
			targeted.SourceRevision = referenceWiringSource([]string{"https://partners.nvidia.com/DocumentDetails?DocID=1151654"}, sources)
		}
		targeted.Question = strings.ReplaceAll(ref.ReferenceId, "-", " ") + " " + strings.Join(modes, " ") +
			" official scalable unit definition: servers or NVL72 racks per SU, number of SUs versus total deployed nodes, UFM reservation, compute fabric technology, actual rail-to-leaf pairs, failure impact per node, one-way bandwidth, inter-switch links and Leaf-Spine port counts"
		if summary, ok := in.Context["input"].(map[string]any); ok {
			if scope, ok := summary["site_scope"].(map[string]any); ok {
				if rows, ok := scope["reference_scale_review"].([]map[string]any); ok {
					var counts []string
					for _, row := range rows {
						if row["reference_id"] == ref.ReferenceId {
							count := fmt.Sprint(row["selected_nodes"])
							if !contains(counts, count) {
								counts = append(counts, count)
							}
						}
					}
					if len(counts) > 0 {
						targeted.Question += " selected node or rack quantities " + strings.Join(counts, ", ")
					}
				}
			}
		}
		if doc := referenceGuide(ref.ReferenceId); doc != nil {
			for _, page := range doc.Pages {
				if page.Question == "" {
					continue
				}
				for i := range in.Evidence {
					item := &in.Evidence[i]
					n, _ := item.Locator["page"].(*int)
					if item.Locator["topic"] != "reference_page" || n == nil || *n != page.Page || item.Locator["canonical_url"] != doc.URL {
						continue
					}
					q := targeted
					q.SourceRevision = item.Locator["source_revision_id"].(uuid.UUID)
					q.Question, q.Limit = page.Question, 4
					searches = append(searches, search{query: q, ref: ref.ReferenceId, topic: "reference_page", pageEvidence: item})
				}
			}
		}
		searches = append(searches, search{query: targeted, ref: ref.ReferenceId, topic: "scale_out",
			terms: []string{"component counts", "scalable unit", "uplinks per leaf"}})
		wiring := targeted
		wiring.Question = strings.ReplaceAll(ref.ReferenceId, "-", " ") + " " + strings.Join(modes, " ") +
			" compute fabric port-pair and cabling tables with figure captions and notes; NIC or tray port to cage and breakout lane; Rail, plane and Leaf mapping; passive shuffle if present; Leaf to Spine uplink port and line rate"
		searches = append(searches, search{query: wiring, ref: ref.ReferenceId, topic: "compute_wiring",
			terms: []string{"port mapping", "cabling", "shuffle", "breakout", "rail"}})
		if ref.ReferenceId == "vera-rubin-nvl72-ncp" && targeted.SourceRevision != uuid.Nil {
			scaleUp := targeted
			scaleUp.Limit = 2
			scaleUp.Question = "NVLink 6 rack L1 domain 72 Rubin GPU packages 18 compute trays 9 NVLink switch trays 36 NVSwitch ASICs Vera CPU"
			searches = append(searches, search{query: scaleUp, ref: ref.ReferenceId, topic: "nvlink_scale_up",
				terms: []string{"NVLink 6 rack scale-up", "NVSwitch", "L1 domain"}})
			access := scaleUp
			access.Question = "BlueField-4 two 400G Compute In-band HPS CMX Control Plane Data Lake 4 SU 32 SU OOB"
			searches = append(searches, search{query: access, ref: ref.ReferenceId, topic: "rubin_converged",
				terms: []string{"Southbound BF4", "converged", "Control Plane"}})
		}
		if basepod, _ := in.Context["basepod_wiring_refs"].([]string); slices.Contains(basepod, ref.ReferenceId) {
			var sourceID uuid.UUID
			for id, source := range sources {
				if sameReferenceDocument(BasePODNDRWiringSource, source.URL) && (sourceID == uuid.Nil || id.String() < sourceID.String()) {
					sourceID = id
				}
			}
			if sourceID != uuid.Nil {
				supplement := targeted
				supplement.SourceRevision = sourceID
				supplement.Question = "DGX BasePOD NDR400 2 to 8 systems dual QM9700 four host ports per switch switch ISL cabling table"
				searches = append(searches, search{query: supplement, ref: ref.ReferenceId, topic: "basepod_wiring", terms: []string{"ISL", "cabling"}})
			}
		}
	}
	if scoped, _ := in.Context["network_architecture_skill"].(bool); scoped {
		for _, querySource := range accessKnowledgeQueries(*in, slices.Collect(maps.Values(sources))) {
			targeted := ragflow.Query{Domains: []string{"network-infrastructure", "deployment"}, Limit: 2, SourceRevision: querySource.Source}
			var terms []string
			switch querySource.Topic {
			case HostAccessTopic:
				terms = []string{"in-band", "host management", "control plane"}
			case OutOfBandTopic:
				terms = []string{"out-of-band", "out of band", "BMC", "IPMI"}
			case StorageAccessTopic:
				terms = []string{"storage fabric", "storage network", "storage ethernet"}
			}
			targeted.Question = "Reference architecture device roles, switch and endpoint wiring: " + strings.Join(terms, ", ")
			searches = append(searches, search{query: targeted, topic: querySource.Topic, terms: terms, access: true})
		}
	}
	complete, _ := in.Context["compute_review_complete"].(bool)
	if !complete && len(state.Catalog.References) > 0 {
		searches = append(searches, search{query: query})
	}
	if len(searches) == 0 {
		return nil
	}
	type receipt struct {
		result ragflow.Result
		err    error
	}
	// The exact BOM document pages are cheap, bounded queries and take
	// precedence over generic access references in the same time budget.
	sort.SliceStable(searches, func(i, j int) bool { return searches[i].pageEvidence != nil && searches[j].pageEvidence == nil })
	results := make([]chan receipt, len(searches))
	queue := make(chan int, len(searches))
	for i := range searches {
		results[i] = make(chan receipt, 1)
		queue <- i
	}
	close(queue)
	for range min(4, len(searches)) {
		go func() {
			for i := range queue {
				if err := ctx.Err(); err != nil {
					results[i] <- receipt{err: err}
					continue
				}
				result, err := r.Retriever.Retrieve(ctx, searches[i].query)
				results[i] <- receipt{result, err}
			}
		}()
	}
	type includedExcerpt struct {
		ref  uuid.UUID
		text string
	}
	seen := map[[5]string]includedExcerpt{}
	remaining := 16000
	failed := 0
	for i, request := range searches {
		requestBudget := remaining / (len(searches) - i)
		response := <-results[i]
		if response.err != nil {
			failed++
			continue
		}
		result := response.result
		if audit.Result.ID == uuid.Nil {
			audit.Result = result
		} else if audit.Result.ID != result.ID {
			audit.RelatedResults = append(audit.RelatedResults, result)
		}
		for _, chunk := range result.Chunks {
			sourceID, _ := chunk.Metadata["keel_source_revision_id"].(string)
			id, err := uuid.Parse(sourceID)
			source, ok := sources[id]
			if err != nil || !ok || request.query.SourceRevision != uuid.Nil && id != request.query.SourceRevision {
				audit.Rejected["source_revision_outside_pack"]++
				continue
			}
			if item := request.pageEvidence; item != nil {
				// A topical hit can include neighbouring sections. Require the reviewed
				// passage itself before attributing the vector result to the PDF page.
				if strings.Contains(strings.Join(strings.Fields(chunk.Text), ""), strings.Join(strings.Fields(item.Text), "")) {
					item.Locator["origin"], item.Locator["retrieval_id"] = "ragflow", result.ID
					item.Locator["chunk_id"], item.Locator["document_id"] = chunk.ID, chunk.DocumentID
					audit.Injected = append(audit.Injected, KnowledgeInjection{Ref: item.ID, ChunkID: chunk.ID, Text: item.Text})
					break
				}
				continue
			}
			var topicScope string
			if request.topic == "nvlink_scale_up" || request.topic == "rubin_converged" {
				topicScope = request.topic
			}
			key := [5]string{id.String(), chunk.DatasetID, chunk.DocumentID, chunk.ID, topicScope}
			prior := seen[key]
			chunkRef := prior.ref
			text := redact(chunk.Text)
			lower := strings.ToLower(text)
			anchor := ""
			for _, term := range request.terms {
				if strings.Contains(lower, strings.ToLower(term)) {
					anchor = term
					break
				}
			}
			text, start, end := documentKnowledgeExcerpt(text, anchor, min(2600, requestBudget))
			if text == "" && chunkRef == uuid.Nil {
				audit.Rejected["empty_excerpt_or_budget"]++
				continue
			}
			duplicate := chunkRef != uuid.Nil
			if duplicate {
				text = prior.text
			} else {
				chunkRef = retrievalReference(result.ID, chunk)
			}
			// BasePOD proves the supplemental wiring only; it cannot vouch for a SuperPOD SU size.
			basepodRefs, _ := in.Context["basepod_wiring_refs"].([]string)
			use := request.access && id == request.query.SourceRevision && anchor != "" ||
				slices.Contains(basepodRefs, request.ref) && sameReferenceDocument(BasePODNDRWiringSource, source.URL)
			for _, ref := range state.Catalog.References {
				if request.access || request.ref != "" && ref.ReferenceId != request.ref {
					continue
				}
				if slices.ContainsFunc(ref.SourceUrls, func(v string) bool { return planningReferenceExcerpt(v, source.URL, text) }) {
					if !slices.Contains(state.Support[ref.ReferenceId], chunkRef) {
						state.Support[ref.ReferenceId] = append(state.Support[ref.ReferenceId], chunkRef)
					}
					use = true
				}
			}
			if !use {
				audit.Rejected["reference_scope_mismatch"]++
				continue
			}
			if duplicate {
				if request.topic != "" {
					if i := slices.IndexFunc(in.Evidence, func(e Evidence) bool { return e.ID == chunkRef }); i >= 0 {
						in.Evidence[i].Locator[request.topic] = true
					}
				}
				continue
			}
			seen[key] = includedExcerpt{ref: chunkRef, text: text}
			used := len([]rune(text))
			remaining -= used
			requestBudget -= used
			in.Evidence = append(in.Evidence, Evidence{
				ID: chunkRef, Kind: "knowledge_pack", PackRevision: *in.PackRevision, Approved: true, Text: text,
				Locator: map[string]any{"origin": "ragflow", "source_revision_id": id, "canonical_url": source.URL,
					"title": source.Title, "applicability": source.Applicability, "knowledge_version": result.KnowledgeVersion,
					"retrieval_id": result.ID, "chunk_id": chunk.ID, "document_id": chunk.DocumentID,
					"topic": request.topic, "positions": chunk.Positions, "excerpt_start_rune": start, "excerpt_end_rune": end},
			})
			audit.Injected = append(audit.Injected, KnowledgeInjection{Ref: chunkRef, ChunkID: chunk.ID, Text: text})
		}
	}
	if failed == len(searches) {
		audit.Status, audit.Error = "degraded", "PLANNING_RETRIEVAL_UNAVAILABLE"
	}
	if len(audit.Injected) > 0 {
		audit.Status = "retrieved"
	}
	return audit
}

type storageKnowledgeTarget struct {
	solution, product, transport         string
	gb200Scope, gb300Scope, dgxB300Scope bool
}

func storageKnowledgeTargets(in Input) []storageKnowledgeTarget {
	input, _ := in.Context["input"].(map[string]any)
	scope, _ := input["site_scope"].(map[string]any)
	groups, _ := scope["storage_groups"].([]c.KickoffSiteStorageGroup)
	devices, _ := input["device_groups"].([]c.KickoffInteractiveDeviceGroup)
	platforms := map[string]storageKnowledgeTarget{}
	for _, device := range devices {
		if device.Quantity <= 0 || device.Platform == nil || device.AssetType != "rack_scale_system" {
			continue
		}
		group := ""
		if device.NetworkGroup != nil {
			group = *device.NetworkGroup
		}
		scope := platforms[group]
		switch *device.Platform {
		case "gb200":
			scope.gb200Scope = true
		case "gb300":
			scope.gb300Scope = true
		}
		platforms[group] = scope
	}
	networks, _ := in.Context["reviewed_compute_networks"].([]c.KickoffEffectiveComputeNetwork)
	for _, n := range networks {
		if n.ReferenceId == "dgx-b300-spectrum" || n.ReferenceId == "dgx-b300-xdr" {
			scope := platforms[n.NetworkGroup]
			scope.dgxB300Scope = true
			platforms[n.NetworkGroup] = scope
		}
	}
	seen := map[storageKnowledgeTarget]bool{}
	var targets []storageKnowledgeTarget
	for _, group := range groups {
		if group.Mode != "dedicated" || group.Intent == nil {
			continue
		}
		target := platforms[group.NetworkGroup]
		target.solution, target.transport = string(group.Intent.Solution), string(group.Intent.Transport)
		switch group.Intent.Solution {
		case "ddn_ai400x3":
			target.product = "DDN AI400X3"
		case "vast_dase":
			target.product = "VAST DASE C-Node Gen 6 BF-3 D-Box"
		case "dell_powerscale_f710":
			target.product = "Dell PowerScale F710"
		default:
			target.product = "NVIDIA dedicated high performance storage fabric"
		}
		if !seen[target] {
			seen[target] = true
			targets = append(targets, target)
		}
	}
	return targets
}

type storageRetrieval struct {
	evidence   []Evidence
	references []RegionKnowledge
	retrieved  int
	support    map[string][]uuid.UUID
	status     string
	published  int
	rejected   map[string]int
}

func storageProductToken(text, product string) bool {
	return slices.Contains(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), product)
}

func ddnPlanningSource(source knowledge.PlanningSource) bool {
	u, err := url.Parse(source.URL)
	return err == nil && u.Scheme == "https" && slices.Contains([]string{"www.ddn.com", "ddn.com", "ddn.co.jp"}, u.Hostname()) &&
		storageProductToken(source.Title+" "+u.Path, "ai400x3")
}

func ddnStorageTargetMatches(target storageKnowledgeTarget, source knowledge.PlanningSource) bool {
	return ddnPlanningSource(source) && (target.gb200Scope || !storageProductToken(source.Title+" "+source.URL, "gb200"))
}

func vastStorageTargetMatches(target storageKnowledgeTarget, source knowledge.PlanningSource) bool {
	switch source.URL {
	case "https://www.vastdata.com/whitepaper":
		return true
	case "https://www.vastdata.com/resources/forms/white-papers/architecting-the-ai-data-center-with-vast-ai-os-for-nvidia-dgx-b300-superpod":
		return target.dgxB300Scope
	case "https://www.vastdata.com/resources/forms/white-papers/ncp-high-performance-storage-reference-design-for-nvidia-gb200-and-gb300":
		return target.gb200Scope || target.gb300Scope
	}
	return false
}

func StorageProductEvidence(product string, item Evidence) bool {
	if !AccessKnowledgeMatches("dedicated_storage", item) {
		return false
	}
	if products, ok := item.Locator["storage_products"].([]string); ok {
		return slices.Contains(products, product)
	}
	return false
}

func (r Runner) addPublishedStorageKnowledge(ctx context.Context, pack uuid.UUID, sources []knowledge.PlanningSource, targets []storageKnowledgeTarget, out *storageRetrieval) error {
	var queries []knowledge.PlanningQuery
	products := map[uuid.UUID]string{}
	for _, target := range targets {
		if len(out.support[target.solution]) > 0 {
			continue
		}
		for _, source := range sources {
			query := ""
			switch {
			case target.solution == "ddn_ai400x3" && ddnStorageTargetMatches(target, source):
				query = `"AI400X3" OR "RoCE" OR "400GbE" OR "GB200"`
			case target.solution == "vast_dase" && vastStorageTargetMatches(target, source):
				query = `"DASE" OR "host network" OR "front-end network" OR "NFS over RDMA"`
			}
			if query != "" && products[source.Revision] == "" {
				products[source.Revision] = target.solution
				queries = append(queries, knowledge.PlanningQuery{Source: source.Revision, Topic: "dedicated_storage", Query: query})
			}
		}
	}
	if len(queries) == 0 {
		return nil
	}
	chunks, err := r.Knowledge.PlanningSearch(ctx, pack, queries)
	if err != nil {
		return err
	}
	if out.support == nil {
		out.support = map[string][]uuid.UUID{}
	}
	for _, chunk := range chunks {
		product := products[chunk.SourceRevisionId]
		if containsUUID(out.support[product], chunk.ChunkId) {
			continue
		}
		excerpt, _, _ := documentKnowledgeExcerpt(redact(chunk.Text), "", 1400)
		if excerpt == "" {
			continue
		}
		out.support[product] = append(out.support[product], chunk.ChunkId)
		out.references = append(out.references, RegionKnowledge{Ref: chunk.ChunkId, Title: chunk.Title, SourceURL: chunk.CanonicalURL, Version: chunk.DocumentVersion})
		out.evidence = append(out.evidence, Evidence{ID: chunk.ChunkId, Kind: "knowledge_pack", Approved: true, Text: excerpt,
			Locator: map[string]any{"origin": "published_pack", "topic": "dedicated_storage", "source_revision_id": chunk.SourceRevisionId,
				"canonical_url": chunk.CanonicalURL, "title": chunk.Title, "version": chunk.DocumentVersion, "storage_products": []string{product}}})
		out.published++
	}
	if out.published > 0 {
		out.status = "published_pack"
	}
	return nil
}

func (r Runner) retrieveStorageKnowledge(ctx context.Context, sources map[uuid.UUID]knowledge.PlanningSource, targets []storageKnowledgeTarget) storageRetrieval {
	terms := make([]string, 0, len(targets))
	for _, target := range targets {
		terms = append(terms, target.product+" "+target.transport)
	}
	query := ragflow.Query{
		Domains: []string{"network-infrastructure", "device-specifications", "deployment"},
		Limit:   8, Question: strings.Join(terms, "; ") + " storage fabric reference architecture client NIC controller uplink switch port speed and topology",
	}
	if len(targets) == 1 {
		var refs []uuid.UUID
		for id, source := range sources {
			if targets[0].solution == "ddn_ai400x3" && ddnStorageTargetMatches(targets[0], source) || targets[0].solution == "vast_dase" && vastStorageTargetMatches(targets[0], source) {
				refs = append(refs, id)
			}
		}
		if len(refs) == 1 {
			query.SourceRevision = refs[0]
		}
	}
	result, err := r.Retriever.Retrieve(ctx, query)
	out := storageRetrieval{status: "no_match", support: map[string][]uuid.UUID{}, retrieved: len(result.Chunks), rejected: map[string]int{}}
	if err != nil {
		out.status = "degraded"
		return out
	}
	for _, chunk := range result.Chunks {
		id, _ := uuid.Parse(fmt.Sprint(chunk.Metadata["keel_source_revision_id"]))
		source, ok := sources[id]
		if !ok || query.SourceRevision != uuid.Nil && id != query.SourceRevision {
			out.rejected["source_revision_outside_pack"]++
			continue
		}
		text, _, _ := documentKnowledgeExcerpt(redact(chunk.Text), "", 1400)
		if text == "" {
			out.rejected["empty_excerpt"]++
			continue
		}
		material := strings.ToLower(source.Title + " " + source.URL + " " + text)
		// Only exact product or generic NVIDIA storage architecture evidence
		// belongs in the dedicated storage context. An adjacent SKU is not evidence.
		ref := retrievalReference(result.ID, chunk)
		var products []string
		for _, target := range targets {
			applies := false
			switch target.solution {
			case "ddn_ai400x3":
				applies = ddnStorageTargetMatches(target, source) && storageProductToken(material, "ai400x3")
			case "vast_dase":
				applies = vastStorageTargetMatches(target, source) && strings.Contains(material, "vast") &&
					(strings.Contains(material, "dase") || strings.Contains(material, "c-node") && strings.Contains(material, "d-box"))
			case "dell_powerscale_f710":
				applies = strings.Contains(material, "powerscale") && storageProductToken(material, "f710")
			case "custom":
				applies = strings.Contains(source.URL, "docs.nvidia.com/") &&
					(strings.Contains(material, "storage fabric") || strings.Contains(material, "storage architecture"))
			}
			if applies && !containsUUID(out.support[target.solution], ref) {
				out.support[target.solution] = append(out.support[target.solution], ref)
				products = append(products, target.solution)
			}
		}
		if len(products) == 0 {
			out.rejected["product_scope_mismatch"]++
		}
		if len(products) > 0 && !slices.ContainsFunc(out.evidence, func(e Evidence) bool { return e.ID == ref }) {
			out.references = append(out.references, RegionKnowledge{
				Ref: ref, ChunkID: chunk.ID, DocumentID: chunk.DocumentID, DatasetID: chunk.DatasetID,
				Title: source.Title, Version: result.KnowledgeVersion, SourceURL: source.URL,
			})
			out.evidence = append(out.evidence, Evidence{ID: ref, Kind: "knowledge_pack", Approved: true, Text: text,
				Locator: map[string]any{"origin": "ragflow", "topic": "dedicated_storage", "source_revision_id": id,
					"canonical_url": source.URL, "title": source.Title, "applicability": source.Applicability,
					"knowledge_version": result.KnowledgeVersion, "retrieval_id": result.ID, "chunk_id": chunk.ID, "document_id": chunk.DocumentID, "storage_products": products}})
		}
	}
	if len(out.evidence) > 0 {
		out.status = "retrieved"
	}
	return out
}

func containsUUID(values []uuid.UUID, id uuid.UUID) bool {
	for _, value := range values {
		if value == id {
			return true
		}
	}
	return false
}

// Prefer the actual chapter for the question, rather than a component-list
// mention of the same word crowding out architecture/fabric chapters.
func planningTopicPriority(chunk knowledge.PlanningChunk) int {
	u, _ := url.Parse(chunk.CanonicalURL)
	chapter := u.Path[strings.LastIndex(u.Path, "/")+1:]
	if chunk.Section != nil {
		chapter += " " + strings.ToLower(*chunk.Section)
	}
	choices := map[string][]string{
		"architecture":    {"network-logical-architecture", "dgx-superpod-architecture", "architecture overview"},
		"compute":         {"network-fabrics", "networking-physical-topologies", "compute fabric"},
		"scale_out":       {"component counts", "scale out", "spine-leaf group", "dgx-superpod-architecture", "network-fabrics"},
		"ports":           {"networking-hardware", "components", "interface", "port"},
		"storage":         {"storage-architecture", "storage fabric"},
		"oob":             {"out-of-band", "bmc", "network-fabrics"},
		"host_management": {"in-band management", "network-fabrics", "network segmentation"},
	}
	for i, term := range choices[chunk.Topic] {
		if strings.Contains(chapter, term) {
			return 100 - i
		}
	}
	return 0
}
