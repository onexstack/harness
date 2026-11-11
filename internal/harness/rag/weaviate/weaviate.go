// Package weaviate implements a RAG retriever backed by the Weaviate vector database.
//
// Configuration keys:
//
//	endpoint    — Weaviate instance URL (required, e.g. "http://localhost:8080/v1")
//	api_key     — API key for auth (optional)
//	class       — Weaviate class/collection name (required)
//	tenant      — tenant name for multi-tenancy (optional)
package weaviate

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
	rag.RegisterRetriever("weaviate", New)
}

// New creates a Weaviate retriever.
func New(config map[string]string) (rag.Retriever, error) {
	endpoint := config["endpoint"]
	class := config["class"]
	if endpoint == "" || class == "" {
		return nil, fmt.Errorf("weaviate: endpoint and class are required config keys")
	}
	emb, err := rag.NewEmbedderFromConfig(config)
	if err != nil {
		return nil, fmt.Errorf("weaviate: embedder: %w", err)
	}
	return &weaviateRetriever{
		endpoint: endpoint,
		apiKey:   config["api_key"],
		class:    class,
		tenant:   config["tenant"],
		embedder: emb,
		client:   &http.Client{Timeout: 30 * time.Second},
	}, nil
}

type weaviateRetriever struct {
	endpoint string
	apiKey   string
	class    string
	tenant   string
	embedder rag.Embedder
	client   *http.Client
}

type weaviateNearVector struct {
	Vector []float32 `json:"vector"`
}

type weaviateGraphQLReq struct {
	Query string `json:"query"`
}

type weaviateGraphQLResp struct {
	Data struct {
		Get map[string][]struct {
			Content    string                 `json:"content"`
			Score      float64                `json:"_additional{ certainty }"` // handled via raw
			Additional map[string]interface{} `json:"_additional"`
		} `json:"Get"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// Retrieve performs a near-vector search against the Weaviate class.
//
// The query vector is a random placeholder. For production use, embed the
// query text first.
func (r *weaviateRetriever) Retrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	vec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("weaviate: embed: %w", err)
	}

	nearVec := weaviateNearVector{Vector: vec}
	nearVecJSON, err := json.Marshal(nearVec)
	if err != nil {
		return nil, fmt.Errorf("weaviate: marshal nearVector: %w", err)
	}

	gql := fmt.Sprintf(`{
		Get {
			%s(
				nearVector: %s
				limit: %d
				tenant: %q
			) {
				content
				_additional { certainty }
			}
		}
	}`, r.class, string(nearVecJSON), topK, r.tenant)

	reqBody := weaviateGraphQLReq{Query: gql}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("weaviate: marshal: %w", err)
	}

	url := r.endpoint + "/graphql"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("weaviate: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if r.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+r.apiKey)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("weaviate: call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("weaviate: HTTP %d: %s", resp.StatusCode, string(b))
	}

	var result weaviateGraphQLResp
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("weaviate: decode: %w", err)
	}
	if len(result.Errors) > 0 {
		return nil, fmt.Errorf("weaviate: graphql error: %s", result.Errors[0].Message)
	}

	var docs []rag.Document
	if objs, ok := result.Data.Get[r.class]; ok {
		for _, obj := range objs {
			certainty := 0.0
			if cert, ok := obj.Additional["certainty"].(float64); ok {
				certainty = cert
			}
			docs = append(docs, rag.Document{
				Content:  obj.Content,
				Score:    certainty,
				Metadata: map[string]string{"class": r.class, "backend": "weaviate"},
			})
		}
	}
	return docs, nil
}

// Close releases resources.
func (r *weaviateRetriever) Close() error { return nil }
