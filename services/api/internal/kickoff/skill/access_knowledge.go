package skill

import (
	"slices"
	"strings"

	"keel/services/api/internal/kickoff/knowledge"
	c "keel/services/api/internal/kickoffclient"
)

const (
	OutOfBandTopic      = "oob_access_architecture"
	HostAccessTopic     = "host_access_architecture"
	StorageAccessTopic  = "storage_access_architecture"
	b300NetworkDocument = "https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html"
	basepodDeployPath   = "https://docs.nvidia.com/dgx-basepod/deployment-guide-dgx-basepod/latest/"
)

func accessKnowledgeTopics(in Input) (management, storage bool) {
	input, _ := in.Context["input"].(map[string]any)
	management, _ = input["include_host_management"].(bool)
	scope, _ := input["site_scope"].(map[string]any)
	_, storage = scope["storage_groups"]
	return
}

func outOfBandKnowledgeRequested(in Input) bool {
	input, _ := in.Context["input"].(map[string]any)
	oob, _ := input["include_oob"].(bool)
	return oob
}

// Published CPU and storage evidence also applies to recommendations without
// a GPU compute reference. Model ports provide the project-specific counts.
func accessKnowledgeQueries(in Input, sources []knowledge.PlanningSource) []knowledge.PlanningQuery {
	management, storage := accessKnowledgeTopics(in)
	networks, _ := in.Context["reviewed_compute_networks"].([]c.KickoffEffectiveComputeNetwork)
	var referenceIDs []string
	for _, network := range networks {
		referenceIDs = append(referenceIDs, network.ReferenceId)
	}
	var selectedURLs []string
	if len(referenceIDs) > 0 {
		for _, ref := range append(EngineeringCatalog().References, previewHardwareReferences(referenceIDs)...) {
			if slices.Contains(referenceIDs, ref.ReferenceId) {
				selectedURLs = append(selectedURLs, ref.SourceUrls...)
			}
		}
	}
	var out []knowledge.PlanningQuery
	for _, source := range sources {
		b300 := sameReferenceDocument(b300NetworkDocument, source.URL)
		basepod := strings.HasPrefix(source.URL, basepodDeployPath) &&
			(strings.HasSuffix(source.URL, "/network-overview.html") || strings.HasSuffix(source.URL, "/DG11192005-Deployment-Guide.pdf"))
		// Search the selected architecture's network chapter before relying on
		// a general reference for management or client access.
		selected := slices.ContainsFunc(selectedURLs, func(url string) bool {
			return sameReferenceDocument(url, source.URL)
		})
		if outOfBandKnowledgeRequested(in) && (selected || b300 || basepod) {
			out = append(out, knowledge.PlanningQuery{Source: source.Revision, Topic: OutOfBandTopic,
				Query: `"out of band" OR "out-of-band" OR BMC OR IPMI`})
		}
		if management && (selected || b300 || basepod) {
			out = append(out, knowledge.PlanningQuery{Source: source.Revision, Topic: HostAccessTopic,
				Query: `"in-band management" OR "in-band network" OR "bonded interface" OR "control plane" OR "multi-chassis link aggregation"`})
		}
		if storage && (selected || b300 || basepod) {
			out = append(out, knowledge.PlanningQuery{Source: source.Revision, Topic: StorageAccessTopic,
				Query: `"dedicated storage" OR "storage fabric" OR "storage ethernet networks" OR "NFS storage"`})
		}
	}
	return out
}

func AccessKnowledgeMatches(topic string, item Evidence) bool {
	if !item.Approved {
		return false
	}
	return slices.Contains([]string{HostAccessTopic, StorageAccessTopic, OutOfBandTopic, "dedicated_storage"}, topic) &&
		(item.Locator["topic"] == topic || item.Locator[topic] == true)
}
