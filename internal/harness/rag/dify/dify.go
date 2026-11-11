// Package dify implements a RAG retriever backed by the Dify Knowledge Base API.
//
// Configuration keys:
//
//	endpoint    — Dify API base URL (required, e.g. "https://api.dify.ai/v1")
//	api_key     — Dify API key (required)
//	kb_id       — Knowledge Base ID (required)
package dify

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
	rag.RegisterRetriever("dify", New)
}

// New creates a Dify knowledge-base retriever.
func New(config map[string]string) (rag.Retriever, error) {
	endpoint := config["endpoint"]
	apiKey := config["api_key"]
	kbID := config["kb_id"]
	if endpoint == "" || apiKey == "" || kbID == "" {
		return nil, fmt.Errorf("dify: endpoint, api_key, and kb_id are required config keys")
	}
	return &difyRetriever{
		endpoint: endpoint,
		apiKey:   apiKey,
		kbID:     kbID,
		client:   &http.Client{Timeout: 30 * time.Second},
	}, nil
}

type difyRetriever struct {
	endpoint string
	apiKey   string
	kbID     string
	client   *http.Client
}

type difyRetrieveReq struct {
	Query            string `json:"query"`
	KnowledgeID      string `json:"knowledge_id"`
	RetrievalSetting struct {
		TopK           int     `json:"top_k"`
		ScoreThreshold float64 `json:"score_threshold"`
	} `json:"retrieval_setting"`
}

type difyRetrieveResp struct {
	Records []struct {
		Content string  `json:"content"`
		Score   float64 `json:"score"`
		Title   string  `json:"title"`
	} `json:"records"`
}

// Retrieve queries the Dify knowledge base.
func (r *difyRetriever) Retrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	reqBody := difyRetrieveReq{
		Query:       query,
		KnowledgeID: r.kbID,
	}
	reqBody.RetrievalSetting.TopK = topK
	reqBody.RetrievalSetting.ScoreThreshold = 0.0

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("dify: marshal: %w", err)
	}

	url := r.endpoint + "/knowledge/retrieval"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("dify: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.apiKey)

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dify: call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("dify: HTTP %d: %s", resp.StatusCode, string(b))
	}

	var result difyRetrieveResp
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("dify: decode: %w", err)
	}

	docs := make([]rag.Document, 0, len(result.Records))
	for _, rec := range result.Records {
		docs = append(docs, rag.Document{
			Content:  rec.Content,
			Score:    rec.Score,
			Metadata: map[string]string{"title": rec.Title, "backend": "dify"},
		})
	}
	return docs, nil
}

// Close releases resources.
func (r *difyRetriever) Close() error {
	r.client.CloseIdleConnections()
	return nil
}
