package aigateway

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/secretstore"
)

// EmbeddingConnection reads the exact current connection using the same
// egress policy and SecretStore identity as structured inference.
func (s *Service) EmbeddingConnection(ctx context.Context, provider uuid.UUID) (string, []byte, int64, error) {
	var endpoint, owner string
	var secret uuid.UUID
	var revision int64
	err := s.IAM.Pool.QueryRow(ctx, `SELECT base_url,secret_ref,secret_owner,revision
		FROM platform.ai_provider WHERE provider_id=$1 AND protocol IN ('openai_chat_completions','openai_responses')`, provider).
		Scan(&endpoint, &secret, &owner, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, 0, iam.Missing
	}
	if err != nil {
		return "", nil, 0, err
	}
	endpoint = strings.TrimSuffix(BaseURL(endpoint), "/embeddings")
	if s.Policy.Validate(endpoint) != nil {
		return "", nil, 0, &iam.Failure{Status: 422, Code: "RAGFLOW_EMBEDDING_ENDPOINT_INVALID", Message: "Check the AI Provider API endpoint"}
	}
	key, err := s.Secrets.Get(ctx, secret, secretstore.Identity{Purpose: "ai_api_key", Scope: "platform", Owner: owner})
	return endpoint, key, revision, err
}
