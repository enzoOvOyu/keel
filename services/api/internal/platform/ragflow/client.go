package ragflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

const Version = "1.0.0"

var (
	ErrConfiguration    = errors.New("RAGFLOW_CONFIGURATION_REQUIRED")
	ErrUnavailable      = errors.New("RAGFLOW_UNAVAILABLE")
	ErrAuthentication   = errors.New("RAGFLOW_AUTHENTICATION_FAILED")
	ErrRequest          = errors.New("RAGFLOW_REQUEST_REJECTED")
	ErrKnowledgeVersion = errors.New("RAGFLOW_KNOWLEDGE_VERSION_MISMATCH")
)

type Config struct {
	URL, Key, KnowledgeVersion, Reranker string
	Datasets                             map[string]string
}

type Query struct {
	Question       string    `json:"question"`
	Domains        []string  `json:"domains,omitempty"`
	Profiles       []string  `json:"equipment_profiles,omitempty"`
	Limit          int       `json:"limit,omitempty"`
	SourceRevision uuid.UUID `json:"-"`
}

type Chunk struct {
	ID               string          `json:"id"`
	DatasetID        string          `json:"dataset_id"`
	DocumentID       string          `json:"document_id"`
	Title            string          `json:"document_keyword"`
	Text             string          `json:"content"`
	Positions        json.RawMessage `json:"positions,omitempty"`
	Similarity       *float64        `json:"similarity,omitempty"`
	TermSimilarity   *float64        `json:"term_similarity,omitempty"`
	VectorSimilarity *float64        `json:"vector_similarity,omitempty"`
	RerankScore      *float64        `json:"rerank_score,omitempty"`
	Metadata         map[string]any  `json:"document_metadata,omitempty"`
}

type Result struct {
	ID               uuid.UUID `json:"retrieval_id"`
	Version          string    `json:"version"`
	KnowledgeVersion string    `json:"knowledge_version"`
	Datasets         []string  `json:"dataset_ids"`
	Question         string    `json:"question"`
	Chunks           []Chunk   `json:"chunks"`
	Millis           int64     `json:"duration_ms"`
	Attempts         int       `json:"attempts"`
	Cached           bool      `json:"cached"`
}

type cachedResult struct {
	Result
	until time.Time
}

type Retriever interface {
	Retrieve(context.Context, Query) (Result, error)
}

type Client struct {
	cfg      Config
	http     *http.Client
	mu       sync.Mutex
	cache    map[string]cachedResult
	requests singleflight.Group
	models   sync.Mutex
}

func New(cfg Config) (*Client, error) {
	if cfg.KnowledgeVersion == "" || len(cfg.Datasets) == 0 {
		return nil, ErrConfiguration
	}
	return newClient(cfg, 3*time.Second)
}

func NewManagement(baseURL, key string) (*Client, error) {
	return newClient(Config{URL: baseURL, Key: key}, 20*time.Second)
}

func newClient(cfg Config, timeout time.Duration) (*Client, error) {
	base, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") ||
		base.User != nil || base.RawQuery != "" || base.Fragment != "" ||
		cfg.Key == "" {
		return nil, ErrConfiguration
	}
	cfg.URL = strings.TrimRight(base.String(), "/")
	return &Client{cfg: cfg, http: &http.Client{Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		cache: make(map[string]cachedResult)}, nil
}

type response struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// A GET of the configured datasets checks connectivity, bearer authentication and scope.
func (c *Client) Check(ctx context.Context) (map[string]int, error) {
	result := make(map[string]int, len(c.cfg.Datasets))
	for name, id := range c.cfg.Datasets {
		var datasets []struct {
			ID        string `json:"id"`
			Documents int    `json:"document_count"`
			Chunks    int    `json:"chunk_count"`
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/datasets?id="+url.QueryEscape(id), nil, &datasets)
		if err != nil {
			return nil, err
		}
		result[name] = -1
		for _, dataset := range datasets {
			if dataset.ID == id {
				result[name] = dataset.Chunks
			}
		}
	}
	return result, nil
}

func (c *Client) Retrieve(ctx context.Context, q Query) (Result, error) {
	ids := []string{}
	for _, domain := range q.Domains {
		if id := c.cfg.Datasets[domain]; id != "" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 || strings.TrimSpace(q.Question) == "" {
		return Result{}, ErrRequest
	}
	limit := min(max(q.Limit, 1), 10)
	pageSize := limit
	if len(q.Profiles) > 0 {
		pageSize = min(2*limit, 10)
	}
	conditions := []map[string]string{
		{"name": "approval_status", "comparison_operator": "=", "value": "approved"},
		{"name": "effective_version", "comparison_operator": "=", "value": c.cfg.KnowledgeVersion},
	}
	if q.SourceRevision != uuid.Nil {
		conditions = append(conditions, map[string]string{
			"name": "keel_source_revision_id", "comparison_operator": "=", "value": q.SourceRevision.String(),
		})
	}
	payload := map[string]any{
		"question": q.Question, "dataset_ids": ids, "page": 1, "page_size": pageSize, "keyword": true,
		"rerank_id": c.cfg.Reranker, "include_knowledge_compilation": false,
		"metadata_condition": map[string]any{"logic": "and", "conditions": conditions},
	}
	body, _ := json.Marshal(payload)
	key := string(body) + "\n" + strings.Join(q.Profiles, ",") + "\n" + strconv.Itoa(limit)
	c.mu.Lock()
	cached, found := c.cache[key]
	c.mu.Unlock()
	if found && time.Now().Before(cached.until) {
		cached.Cached = true
		return cached.Result, nil
	}
	wait := c.requests.DoChan(key, func() (any, error) {
		retrievalCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Second)
		defer cancel()
		result := Result{ID: uuid.New(), Version: Version, KnowledgeVersion: c.cfg.KnowledgeVersion, Datasets: ids, Question: q.Question}
		start := time.Now()
		var data struct {
			Chunks []Chunk `json:"chunks"`
		}
		var err error
		for result.Attempts = 1; ; result.Attempts++ {
			err = c.do(retrievalCtx, http.MethodPost, "/api/v1/retrieval", body, &data)
			if !errors.Is(err, ErrUnavailable) || result.Attempts == 2 || retrievalCtx.Err() != nil {
				break
			}
		}
		if err == nil {
			result.Chunks, err = c.approvedChunks(retrievalCtx, ids, q.Profiles, data.Chunks)
			result.Chunks = result.Chunks[:min(limit, len(result.Chunks))]
		}
		result.Millis = time.Since(start).Milliseconds()
		if err == nil {
			c.mu.Lock()
			if len(c.cache) >= 128 {
				clear(c.cache)
			}
			c.cache[key] = cachedResult{Result: result, until: time.Now().Add(5 * time.Minute)}
			c.mu.Unlock()
		}
		return result, err
	})
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case value := <-wait:
		return value.Val.(Result), value.Err
	}
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, value any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.URL+path, bytes.NewReader(body))
	if err != nil {
		return ErrConfiguration
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 401 || res.StatusCode == 403:
		return ErrAuthentication
	case res.StatusCode == 429 || res.StatusCode >= 500:
		return ErrUnavailable
	case res.StatusCode < 200 || res.StatusCode >= 300:
		return ErrRequest
	}
	var envelope response
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&envelope) != nil {
		return ErrUnavailable
	}
	// RAGFlow wraps the upstream model failure in its own error envelope.
	// Return a stable code, never the raw upstream response or credentials.
	if path == verifyEmbeddingPath && envelope.Code == 500 {
		if strings.Contains(envelope.Message, `"model_not_allowed"`) {
			return ErrEmbeddingModelDenied
		}
		return ErrEmbedding
	}
	switch envelope.Code {
	case 0:
		if value != nil && json.Unmarshal(envelope.Data, value) != nil {
			return ErrUnavailable
		}
		return nil
	case 108, 109, 401, 403:
		return ErrAuthentication
	case 105, 111, 330, 500:
		return ErrUnavailable
	default:
		slog.Warn("ragflow_api_rejected", "code", envelope.Code)
		return ErrRequest
	}
}
