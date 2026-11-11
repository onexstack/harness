// Package pinecone implements a RAG retriever backed by the Pinecone vector database.
//
// Configuration keys:
//
//	endpoint    — Pinecone index endpoint (required, e.g. "https://my-index-xxx.svc.pinecone.io")
//	api_key     — Pinecone API key (required)
//	namespace   — namespace within the index (optional)
package pinecone

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/rag"
)

func init() {
	rag.RegisterRetriever("pinecone", New)
}

// New creates a Pinecone vector-database retriever.
func New(config map[string]string) (rag.Retriever, error) {
	endpoint := config["endpoint"]
	apiKey := config["api_key"]
	if endpoint == "" || apiKey == "" {
		return nil, fmt.Errorf("pinecone: endpoint and api_key are required config keys")
	}
	emb, err := rag.NewEmbedderFromConfig(config)
	if err != nil {
		return nil, fmt.Errorf("pinecone: embedder: %w", err)
	}
	return &pineconeRetriever{
		endpoint:  endpoint,
		apiKey:    apiKey,
		namespace: config["namespace"],
		embedder:  emb,
		client:    &http.Client{Timeout: 30 * time.Second},
	}, nil
}

type pineconeRetriever struct {
	endpoint  string
	apiKey    string
	namespace string
	embedder  rag.Embedder
	client    *http.Client
}

type pineconeQueryReq struct {
	Vector          []float32 `json:"vector"`
	TopK            int       `json:"topK"`
	IncludeValues   bool      `json:"includeValues"`
	IncludeMetadata bool      `json:"includeMetadata"`
	Namespace       string    `json:"namespace,omitempty"`
}

type pineconeQueryResp struct {
	Matches []struct {
		ID       string            `json:"id"`
		Score    float64           `json:"score"`
		Metadata map[string]string `json:"metadata"`
	} `json:"matches"`
}

// Retrieve queries the Pinecone index by vector similarity.
//
// The query vector is a random placeholder. For production use, embed the
// query text into a vector before calling Retrieve or use Pinecone's built-in
// embedding integration.
func (r *pineconeRetriever) Retrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	vec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("pinecone: embed: %w", err)
	}

	reqBody := pineconeQueryReq{
		Vector:          vec,
		TopK:            topK,
		IncludeMetadata: true,
		Namespace:       r.namespace,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("pinecone: marshal: %w", err)
	}

	url := r.endpoint + "/query"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("pinecone: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Api-Key", r.apiKey)

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pinecone: call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("pinecone: HTTP %d: %s", resp.StatusCode, string(b))
	}

	var result pineconeQueryResp
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("pinecone: decode: %w", err)
	}

	docs := make([]rag.Document, 0, len(result.Matches))
	for _, m := range result.Matches {
		docs = append(docs, rag.Document{
			Content:  "",
			Score:    m.Score,
			Metadata: m.Metadata,
		})
	}
	return docs, nil
}

// Close releases resources.
func (r *pineconeRetriever) Close() error { return nil }
