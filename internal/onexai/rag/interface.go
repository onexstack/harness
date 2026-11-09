// Package rag defines the Retriever interface and registry for knowledge base
// RAG (Retrieval-Augmented Generation) operations.
//
// Built-in backends:
//   - "builtin": self-contained binary RAG with pre-computed vectors
//   - "dify": Dify knowledge base API
//   - "milvus": Milvus vector database
//   - "pinecone": Pinecone vector database
//   - "weaviate": Weaviate vector database
//   - "pgvector": PostgreSQL with pgvector extension
//
// New backends register themselves via RegisterRetriever in an init() function.
package rag

import (
	"context"
	"fmt"
	"sync"
)

// Document represents a single retrieved chunk from a knowledge base query.
type Document struct {
	// Content is the text content of the retrieved chunk.
	Content string

	// Metadata holds per-document metadata such as the source file name,
	// section heading, chunk index, etc.
	Metadata map[string]string

	// Score is the relevance score (0.0–1.0) assigned by the retriever.
	Score float64

	// FetchCommand is the CLI command to fetch the full document text.
	// For convention documents this is "harness convention <subcommand>".
	// AI assistants should invoke this command to get the complete document.
	// Empty string means no command is available for this document.
	FetchCommand string
}

// Embedder converts text into a dense vector representation.
// Implementations may call local or remote embedding services
// (OpenAI-compatible /v1/embeddings endpoints, Ollama, etc.).
type Embedder interface {
	// Embed returns a dense vector for the given text.
	Embed(ctx context.Context, text string) ([]float32, error)
}

// Retriever queries a knowledge base and returns the top-K most relevant
// document chunks for the given query.
type Retriever interface {
	// Retrieve searches the knowledge base for documents relevant to query,
	// returning up to topK results sorted by descending relevance.
	Retrieve(ctx context.Context, query string, topK int) ([]Document, error)
	// Close releases any resources held by the retriever (connections, etc.).
	Close() error
}

// Factory creates a Retriever from a string→string configuration map.
// Each backend defines its own set of recognised keys (endpoint, api_key,
// collection, etc.).
type Factory func(config map[string]string) (Retriever, error)

var (
	mu         sync.RWMutex
	retrievers = map[string]Factory{}
)

// RegisterRetriever registers a named retriever factory. It is typically
// called from an init() function in the backend's package.
func RegisterRetriever(name string, factory Factory) {
	mu.Lock()
	defer mu.Unlock()
	retrievers[name] = factory
}

// NewRetriever creates a Retriever by name with the supplied configuration.
// Registered backends: "builtin", "dify", "milvus", "pinecone", "weaviate", "pgvector".
func NewRetriever(name string, config map[string]string) (Retriever, error) {
	mu.RLock()
	factory, ok := retrievers[name]
	mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown RAG backend %q; available: %v", name, registeredNames())
	}
	return factory(config)
}

// RegisteredNames returns the list of all registered retriever names.
func RegisteredNames() []string {
	mu.RLock()
	defer mu.RUnlock()
	return registeredNames()
}

func registeredNames() []string {
	names := make([]string, 0, len(retrievers))
	for name := range retrievers {
		names = append(names, name)
	}
	return names
}
