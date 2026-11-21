package ragflow

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

const compatibleProvider = "OpenAI-API-Compatible"

var ErrEmbedding = errors.New("RAGFLOW_EMBEDDING_UNAVAILABLE")

type EmbeddingModel struct {
	Name string `json:"model_name"`
	Type string `json:"model_type"`
}

func (c *Client) DefaultEmbedding(ctx context.Context) (string, error) {
	var defaults struct {
		Models []EmbeddingModel `json:"models"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/models/default", nil, &defaults); err != nil {
		return "", err
	}
	for _, model := range defaults.Models {
		if model.Type == "embedding" {
			return model.Name, nil
		}
	}
	return "", nil
}

func (c *Client) ConfigureEmbedding(ctx context.Context, instance, endpoint, model string, key []byte, inputTokens int) (int, error) {
	c.models.Lock()
	defer c.models.Unlock()

	base := "/api/v1/providers"
	if err := c.modelRequest(ctx, http.MethodPut, base, map[string]string{"provider_name": compatibleProvider}, nil); err != nil {
		return 0, err
	}
	instances := base + "/" + compatibleProvider + "/instances"
	var registered []struct {
		Name string `json:"instance_name"`
	}
	if err := c.do(ctx, http.MethodGet, instances, nil, &registered); err != nil {
		return 0, err
	}
	exists := false
	for _, item := range registered {
		if item.Name == instance {
			exists = true
			break
		}
	}
	if !exists {
		if err := c.modelRequest(ctx, http.MethodPost, instances, map[string]any{
			"instance_name": instance, "api_key": string(key), "base_url": endpoint,
			"model_info": []map[string]any{{"model_name": model, "model_type": []string{"embedding"}, "max_tokens": inputTokens}},
		}, nil); err != nil {
			return 0, err
		}
	}
	var models []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := c.do(ctx, http.MethodGet, instances+"/"+instance+"/models", nil, &models); err != nil {
		return 0, err
	}
	for _, saved := range models {
		if saved.Name != model || saved.ID == "" {
			continue
		}
		var vectors []struct {
			Embedding []float64 `json:"embedding"`
		}
		err := c.modelRequest(ctx, http.MethodPost, "/api/v1/embeddings", map[string]any{
			"model_id": saved.ID, "texts": []string{"Keel embedding connection check"},
		}, &vectors)
		if err != nil || len(vectors) != 1 || len(vectors[0].Embedding) == 0 {
			return 0, ErrEmbedding
		}
		err = c.modelRequest(ctx, http.MethodPatch, "/api/v1/models/default", map[string]string{
			"model_type": "embedding", "model_id": saved.ID,
		}, nil)
		return len(vectors[0].Embedding), err
	}
	return 0, ErrRequest
}

func (c *Client) modelRequest(ctx context.Context, method, path string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.do(ctx, method, path, payload, out)
}
