package kickoff

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/ragflow"
)

func RegisterRAGFlowEmbedding(m *http.ServeMux, identity *iam.Service, client *ragflow.Client, gateway *aigateway.Service) {
	const path = "/api/v1/admin/ai/kickoff-ragflow/embedding"
	const permission = "platform.ai.providers.manage"
	identity.Route(m, "GET "+path, permission, func(w http.ResponseWriter, r *http.Request) error {
		out := map[string]any{"status": "not_connected", "version": ragflow.Version}
		if client != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			name, err := client.DefaultEmbedding(ctx)
			if err != nil {
				return ragflowEmbeddingError(err)
			}
			out["status"] = "awaiting_model"
			if name != "" {
				out["status"], out["model_name"] = "configured", name
			}
		}
		iam.JSON(w, http.StatusOK, out)
		return nil
	})
	identity.Route(m, "PUT "+path, permission, func(w http.ResponseWriter, r *http.Request) error {
		if client == nil {
			return ragflowEmbeddingError(ragflow.ErrConfiguration)
		}
		var in kickoffclient.KickoffRAGFlowEmbeddingRequest
		if err := iam.Decode(r, &in); err != nil {
			return err
		}
		name := strings.TrimSpace(in.ModelName)
		tokens := 0
		if in.MaxInputTokens != nil {
			tokens = *in.MaxInputTokens
			if tokens < 1 || tokens > 1048576 {
				return iam.Invalid
			}
		}
		if name == "" || utf8.RuneCountInString(name) > 255 || in.ProviderId == uuid.Nil {
			return iam.Invalid
		}
		endpoint, key, revision, err := gateway.EmbeddingConnection(r.Context(), in.ProviderId)
		if err != nil {
			return err
		}
		defer clear(key)
		// Each provider revision/model keeps its own native ID. Changing the
		// default must not change the meaning of an existing Dataset index.
		signature := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d/%s", in.ProviderId, revision, tokens, name)))
		ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
		defer cancel()
		if err := client.ConfigureEmbedding(ctx, fmt.Sprintf("keel-%x", signature[:12]), endpoint, name, key, tokens); err != nil {
			return ragflowEmbeddingError(err)
		}
		iam.Audit(r, nil, map[string]any{"provider_id": in.ProviderId.String(), "provider_revision": revision, "model_name": name})
		if err := identity.Transaction(r, "ai.ragflow.embedding.configure", in.ProviderId.String(), func(pgx.Tx) error { return nil }); err != nil {
			return err
		}
		iam.JSON(w, http.StatusOK, map[string]any{"status": "configured", "version": ragflow.Version, "model_name": name})
		return nil
	})
}

func ragflowEmbeddingError(err error) error {
	switch {
	case errors.Is(err, ragflow.ErrAuthentication):
		return &iam.Failure{Status: 503, Code: err.Error(), Message: "RAGFlow rejected the Keel service credential"}
	case errors.Is(err, ragflow.ErrRequest):
		return &iam.Failure{Status: 422, Code: err.Error(), Message: "RAGFlow rejected the provider or embedding model settings"}
	case errors.Is(err, ragflow.ErrEmbeddingModelDenied):
		return &iam.Failure{Status: 422, Code: err.Error(), Message: "The selected AI Provider credential is not authorized to use this embedding model (403 model_not_allowed)"}
	case errors.Is(err, ragflow.ErrEmbedding):
		return &iam.Failure{Status: 422, Code: err.Error(), Message: "RAGFlow could not obtain a vector. Check the provider endpoint, credentials and exact embedding model name"}
	default:
		return &iam.Failure{Status: 503, Code: "RAGFLOW_UNAVAILABLE", Message: "RAGFlow is not reachable or its service connection is not configured"}
	}
}
