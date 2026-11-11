// Package milvus implements a RAG retriever backed by the Milvus vector database.
//
// Configuration keys:
//
//	endpoint      — Milvus gRPC endpoint (required, e.g. "localhost:19530")
//	collection    — collection name (required)
//	db_name       — database name (default: "default")
//	user          — username (optional)
//	password      — password (optional)
//	dim           — vector dimension for query embedding (default: "768")
//
// Note: This implementation uses the Milvus RESTful API (v2) to keep
// dependencies minimal. Production use should use the official milvus-go SDK
// for better performance and full feature support.
package milvus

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
	rag.RegisterRetriever("milvus", New)
}

// New creates a Milvus vector-database retriever.
func New(config map[string]string) (rag.Retriever, error) {
	endpoint := config["endpoint"]
	collection := config["collection"]
	if endpoint == "" || collection == "" {
		return nil, fmt.Errorf("milvus: endpoint and collection are required config keys")
	}
	dbName := config["db_name"]
	if dbName == "" {
		dbName = "default"
	}
	emb, err := rag.NewEmbedderFromConfig(config)
	if err != nil {
		return nil, fmt.Errorf("milvus: embedder: %w", err)
	}
	return &milvusRetriever{
		endpoint:   endpoint,
		collection: collection,
		dbName:     dbName,
		user:       config["user"],
		password:   config["password"],
		embedder:   emb,
		client:     &http.Client{Timeout: 30 * time.Second},
	}, nil
}

type milvusRetriever struct {
	endpoint   string
	collection string
	dbName     string
	user       string
	password   string
	embedder   rag.Embedder
	client     *http.Client
}

type milvusSearchReq struct {
	CollectionName string    `json:"collectionName"`
	DbName         string    `json:"dbName"`
	Vector         []float32 `json:"vector"`
	Limit          int       `json:"limit"`
	OutputFields   []string  `json:"outputFields"`
}

type milvusSearchResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    []struct {
		Score    float64           `json:"score"`
		Content  string            `json:"content"`
		Metadata map[string]string `json:"metadata"`
	} `json:"data"`
}

// Retrieve searches the Milvus collection by vector similarity.
//
// Because the builtin binary does not include an embedding service, the query
// vector is a random placeholder. When using Milvus in production, you should
// pass a real embedding vector via the query mechanism or configure the client
// to use an embedding proxy.
func (r *milvusRetriever) Retrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	vec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("milvus: embed: %w", err)
	}

	reqBody := milvusSearchReq{
		CollectionName: r.collection,
		DbName:         r.dbName,
		Vector:         vec,
		Limit:          topK,
		OutputFields:   []string{"content", "metadata"},
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("milvus: marshal: %w", err)
	}

	url := r.endpoint + "/v2/vectordb/entities/search"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("milvus: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if r.user != "" {
		req.SetBasicAuth(r.user, r.password)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("milvus: call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("milvus: HTTP %d: %s", resp.StatusCode, string(b))
	}

	var result milvusSearchResp
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("milvus: decode: %w", err)
	}
	if result.Code != 0 {
		return nil, fmt.Errorf("milvus: error code %d: %s", result.Code, result.Message)
	}

	docs := make([]rag.Document, 0, len(result.Data))
	for _, d := range result.Data {
		docs = append(docs, rag.Document{
			Content:  d.Content,
			Score:    d.Score,
			Metadata: d.Metadata,
		})
	}
	return docs, nil
}

// Close releases resources.
func (r *milvusRetriever) Close() error { return nil }
