package kickoff

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/ragflow"
)

func RegisterRAGFlowDiagnostics(m *http.ServeMux, identity *iam.Service, client, management *ragflow.Client) {
	identity.Route(m, "POST /api/v1/admin/ai/kickoff-ragflow/diagnostics", "platform.ai.knowledge.manage", func(w http.ResponseWriter, r *http.Request) error {
		var in kickoffclient.KickoffRAGFlowDiagnosticRequest
		if err := iam.Decode(r, &in); err != nil {
			return err
		}
		var profile, question string
		if in.GpuModel != nil {
			profile = strings.TrimSpace(*in.GpuModel)
		}
		if in.Question != nil {
			question = strings.TrimSpace(*in.Question)
		}
		if utf8.RuneCountInString(profile) > 60 || utf8.RuneCountInString(question) > 400 {
			return iam.Invalid
		}
		out := map[string]any{"status": "not_configured", "version": ragflow.Version}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if client == nil {
			if management != nil {
				if _, err := management.DefaultEmbedding(ctx); err != nil {
					out["status"], out["error_code"] = "failed", err.Error()
				} else {
					out["status"] = "connected"
				}
			}
			iam.JSON(w, http.StatusOK, out)
			return nil
		}
		datasets, err := client.Check(ctx)
		if err == nil {
			out["status"], out["dataset_chunks"] = "ready", datasets
		}
		if err == nil && question != "" {
			result, searchErr := client.Retrieve(ctx, ragflow.Query{Question: strings.TrimSpace(profile + " " + question), Profiles: strings.Fields(profile),
				Domains: []string{"gpu-platform", "network-infrastructure", "device-specifications", "engineering-standards", "engineering-cases"}, Limit: 5})
			err = searchErr
			if searchErr == nil {
				hits := []map[string]any{}
				for _, chunk := range result.Chunks {
					hit := map[string]any{"dataset_id": chunk.DatasetID, "document_id": chunk.DocumentID, "chunk_id": chunk.ID, "title": chunk.Title, "text": chunk.Text}
					if chunk.Similarity != nil {
						hit["similarity"] = chunk.Similarity
					}
					hits = append(hits, hit)
				}
				out["hits"], out["retrieval_id"], out["duration_ms"] = hits, result.ID, result.Millis
				if len(hits) == 0 {
					out["status"] = "no_match"
				}
			}
		}
		if err != nil {
			out["status"], out["error_code"] = "failed", err.Error()
		}
		iam.JSON(w, http.StatusOK, out)
		return nil
	})
}
