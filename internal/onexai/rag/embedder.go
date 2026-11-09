// Package rag defines the Retriever interface and registry for knowledge base
// RAG (Retrieval-Augmented Generation) operations.
package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// httpEmbedder calls an OpenAI-compatible /v1/embeddings endpoint to produce
// dense vector representations.
type httpEmbedder struct {
	apiURL string
	apiKey string
	model  string
	client *http.Client
}

// NewEmbedderFromConfig creates an Embedder by reading embedding configuration
// from a string→string map. Keys recognised:
//
//	embedding_api_url  — OpenAI-compatible /v1/embeddings endpoint (required)
//	embedding_api_key  — API key (optional; local services like Ollama don't need one)
//	embedding_model    — model name (e.g. "text-embedding-ada-002", "nomic-embed-text")
func NewEmbedderFromConfig(config map[string]string) (Embedder, error) {
	apiURL := config["embedding_api_url"]
	if apiURL == "" {
		return nil, fmt.Errorf("embedding_api_url is required")
	}
	model := config["embedding_model"]
	if model == "" {
		model = "text-embedding-ada-002"
	}
	return &httpEmbedder{
		apiURL: apiURL,
		apiKey: config["embedding_api_key"],
		model:  model,
		client: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Data []struct {
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
}

// Embed sends text to the embedding API and returns the first embedding vector.
func (e *httpEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	body, err := json.Marshal(embedRequest{Model: e.model, Input: []string{text}})
	if err != nil {
		return nil, fmt.Errorf("embed: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.apiURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("embed: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if e.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+e.apiKey)
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embed: call API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("embed: HTTP %d: %s", resp.StatusCode, string(b))
	}

	var er embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&er); err != nil {
		return nil, fmt.Errorf("embed: decode response: %w", err)
	}
	if len(er.Data) == 0 || len(er.Data[0].Embedding) == 0 {
		return nil, fmt.Errorf("embed: API returned empty embedding")
	}

	vec := make([]float32, len(er.Data[0].Embedding))
	for i, v := range er.Data[0].Embedding {
		vec[i] = float32(v)
	}
	return vec, nil
}
