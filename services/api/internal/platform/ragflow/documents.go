package ragflow

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// RAGFlow 1.0 applies metadata conditions during retrieval but does not include
// document metadata in the returned chunks. Read only the documents that hit.
func (c *Client) approvedChunks(ctx context.Context, datasets, profiles []string, hits []Chunk) ([]Chunk, error) {
	documentIDs := make(map[string][]string)
	valid := make([]Chunk, 0, len(hits))
	for _, hit := range hits {
		if hit.ID == "" || hit.DocumentID == "" || strings.TrimSpace(hit.Text) == "" || !slices.Contains(datasets, hit.DatasetID) {
			continue
		}
		if version, ok := hit.Metadata["effective_version"].(string); ok && version != c.cfg.KnowledgeVersion {
			return nil, ErrKnowledgeVersion
		}
		if !slices.Contains(documentIDs[hit.DatasetID], hit.DocumentID) {
			documentIDs[hit.DatasetID] = append(documentIDs[hit.DatasetID], hit.DocumentID)
		}
		valid = append(valid, hit)
	}
	type sourceRef struct{ dataset, document string }
	sources := make(map[sourceRef]map[string]any, len(valid))
	for dataset, ids := range documentIDs {
		params := url.Values{"ids": ids, "page_size": {strconv.Itoa(len(ids))}}
		var response struct {
			Docs []struct {
				ID       string         `json:"id"`
				Metadata map[string]any `json:"meta_fields"`
			} `json:"docs"`
		}
		if err := c.do(ctx, http.MethodGet, "/api/v1/datasets/"+url.PathEscape(dataset)+"/documents?"+params.Encode(), nil, &response); err != nil {
			return nil, err
		}
		for _, document := range response.Docs {
			if !slices.Contains(ids, document.ID) || document.Metadata["approval_status"] != "approved" {
				continue
			}
			if document.Metadata["effective_version"] != c.cfg.KnowledgeVersion {
				return nil, ErrKnowledgeVersion
			}
			sources[sourceRef{dataset, document.ID}] = document.Metadata
		}
	}
	approved := make([]Chunk, 0, len(valid))
	for _, hit := range valid {
		metadata := sources[sourceRef{hit.DatasetID, hit.DocumentID}]
		if metadata == nil || !matchesEquipmentProfile(metadata, profiles) {
			continue
		}
		if title, ok := metadata["title"].(string); ok && strings.TrimSpace(title) != "" {
			hit.Title = title
		}
		if hit.Title != "" {
			hit.Metadata = metadata
			approved = append(approved, hit)
		}
	}
	return approved, nil
}

var gpuFamily = regexp.MustCompile(`(?i)\b(?:GB200|GB300|B200|B300|H100|H200)\b`)

// An explicitly scoped engineering reference is useful only for the equipment
// named by the query. General port, cabling and standard references remain usable.
func matchesEquipmentProfile(metadata map[string]any, profiles []string) bool {
	requested := gpuFamily.FindAllString(strings.ToUpper(strings.Join(profiles, " ")), -1)
	if len(requested) == 0 {
		return true
	}
	title, _ := metadata["title"].(string)
	scoped := gpuFamily.FindAllString(strings.ToUpper(title), -1)
	if len(scoped) == 0 {
		topics, _ := metadata["topic"].([]any)
		for _, topic := range topics {
			if text, ok := topic.(string); ok {
				scoped = append(scoped, gpuFamily.FindAllString(strings.ToUpper(text), -1)...)
			}
		}
	}
	return len(scoped) == 0 || slices.ContainsFunc(scoped, func(family string) bool {
		return slices.Contains(requested, family)
	})
}
