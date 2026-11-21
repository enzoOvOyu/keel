package ragflow

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

const compatibleProvider = "OpenAI-API-Compatible"
const verifyEmbeddingPath = "/api/v1/providers/" + compatibleProvider + "/connection"

var ErrEmbedding = errors.New("RAGFLOW_EMBEDDING_UNAVAILABLE")
var ErrEmbeddingModelDenied = errors.New("RAGFLOW_EMBEDDING_MODEL_NOT_ALLOWED")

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

func (c *Client) ConfigureEmbedding(ctx context.Context, instance, endpoint, model string, key []byte, inputTokens int) error {
	c.models.Lock()
	defer c.models.Unlock()

	base := "/api/v1/providers"
	if err := c.modelRequest(ctx, http.MethodPut, base, map[string]string{"provider_name": compatibleProvider}, nil); err != nil {
		return err
	}
	instances := base + "/" + compatibleProvider + "/instances"
	var registered []struct {
		ID   string `json:"id"`
		Name string `json:"instance_name"`
	}
	findInstance := func() (string, error) {
		if err := c.do(ctx, http.MethodGet, instances, nil, &registered); err != nil {
			return "", err
		}
		for _, item := range registered {
			if item.Name == instance {
				return item.ID, nil
			}
		}
		return "", nil
	}
	instanceID, err := findInstance()
	if err != nil {
		return err
	}
	if instanceID == "" {
		if err := c.modelRequest(ctx, http.MethodPost, instances, map[string]any{
			"instance_name": instance, "api_key": string(key), "base_url": endpoint,
			"model_info": []map[string]any{{"model_name": model, "model_type": []string{"embedding"}, "max_tokens": inputTokens}},
		}, nil); err != nil {
			return err
		}
		instanceID, err = findInstance()
		if err != nil {
			return err
		}
		if instanceID == "" {
			return ErrRequest
		}
	}
	var models []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := c.do(ctx, http.MethodGet, instances+"/"+instanceID+"/models", nil, &models); err != nil {
		return err
	}
	for _, saved := range models {
		if saved.Name != model || saved.ID == "" {
			continue
		}
		// The native provider check uses the model's default vector dimensions
		// and the saved endpoint/key, as ingestion and retrieval do.
		if err := c.modelRequest(ctx, http.MethodPost, verifyEmbeddingPath, map[string]any{
			"instance_id": instanceID, "use_saved_credentials": true,
			"model_info": []map[string]any{{"model_name": model, "model_type": []string{"embedding"}}},
		}, nil); err != nil {
			return err
		}
		return c.modelRequest(ctx, http.MethodPatch, "/api/v1/models/default", map[string]string{
			"model_type": "embedding", "model_id": saved.ID,
		}, nil)
	}
	return ErrRequest
}

func (c *Client) modelRequest(ctx context.Context, method, path string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.do(ctx, method, path, payload, out)
}
