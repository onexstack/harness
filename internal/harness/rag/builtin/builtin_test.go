package builtin

import (
	"context"
	"errors"
	"testing"
)

// mockEmbedder is a controllable embedder for tests.
type mockEmbedder struct {
	vec []float32
	err error
}

func (m *mockEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return m.vec, m.err
}

func TestNewCreatesRetriever(t *testing.T) {
	r, err := New(nil)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	if r == nil {
		t.Fatal("expected non-nil retriever")
	}
}

func TestNewWithEmbeddingConfig(t *testing.T) {
	config := map[string]string{
		"embedding_api_url": "http://localhost:11434/v1/embeddings",
		"embedding_model":   "nomic-embed-text",
	}
	r, err := New(config)
	if err != nil {
		t.Fatalf("New with embedding config failed: %v", err)
	}
	if r == nil {
		t.Fatal("expected non-nil retriever")
	}
}

func TestRetrieveReturnsResults(t *testing.T) {
	r, err := New(nil)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	docs, err := r.Retrieve(context.Background(), "Go error handling", 5)
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected at least one result for a known topic")
	}
	if len(docs) > 5 {
		t.Fatalf("expected at most 5 results, got %d", len(docs))
	}

	for i, doc := range docs {
		if doc.Content == "" {
			t.Errorf("result %d has empty content", i)
		}
		if doc.Score <= 0 {
			t.Errorf("result %d has non-positive score %f", i, doc.Score)
		}
		if doc.Metadata == nil {
			t.Errorf("result %d has nil metadata", i)
		}
	}
}

func TestRetrieveZeroTopK(t *testing.T) {
	r, err := New(nil)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	docs, err := r.Retrieve(context.Background(), "test", 0)
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected default (5) results for topK=0")
	}
}

func TestRetrieveNoMatch(t *testing.T) {
	r, err := New(nil)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	docs, err := r.Retrieve(context.Background(), "xyznonexistentpattern12345", 3)
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	for _, doc := range docs {
		if doc.Score > 0.1 {
			t.Logf("relatively high match for nonsense query: %s (score=%f)", doc.Metadata["source"], doc.Score)
		}
	}
}

// TestLLMRetrieveWithEmbedder verifies Path A when a mock embedder is
// injected (simulating same-model LLM retrieval).
func TestLLMRetrieveWithEmbedder(t *testing.T) {
	// Create chunks with mock EmbedVec for testing.
	testChunks := []chunkData{
		{Content: "Go error handling best practices", Metadata: map[string]string{"source": "test1.md"}, EmbedVec: []float32{1, 0, 0}},
		{Content: "REST API design patterns", Metadata: map[string]string{"source": "test2.md"}, EmbedVec: []float32{0, 1, 0}},
		{Content: "微服务架构设计指南", Metadata: map[string]string{"source": "test3.md"}, EmbedVec: []float32{0, 0, 1}},
	}

	r := &builtinRetriever{
		chunks:    testChunks,
		embedder:  &mockEmbedder{vec: []float32{1, 0, 0}},
		canUseLLM: true,
		hasEmbed:  true,
	}
	if err := r.buildBleveIndex(); err != nil {
		t.Fatalf("buildBleveIndex failed: %v", err)
	}

	docs, err := r.Retrieve(context.Background(), "error handling in Go", 3)
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected results")
	}
	// First result should be test1.md (cosine 1.0 with [1,0,0]).
	if docs[0].Metadata["source"] != "test1.md" {
		t.Errorf("expected test1.md as top result, got %s", docs[0].Metadata["source"])
	}
	if docs[0].Score != 1.0 {
		t.Errorf("expected score 1.0, got %f", docs[0].Score)
	}
}

// TestRetrieveEmbedderFallback verifies that when the embedder returns an
// error, retrieval falls back to Bleve without failing.
func TestRetrieveEmbedderFallback(t *testing.T) {
	if len(builtinChunks) == 0 {
		t.Skip("no builtin chunks compiled in")
	}

	r := &builtinRetriever{
		chunks:    builtinChunks,
		embedder:  &mockEmbedder{err: errors.New("connection refused")},
		canUseLLM: true,
		hasEmbed:  true,
	}
	if err := r.buildBleveIndex(); err != nil {
		t.Fatalf("buildBleveIndex failed: %v", err)
	}

	docs, err := r.Retrieve(context.Background(), "Go error handling", 5)
	if err != nil {
		t.Fatalf("Retrieve should not fail on embedder error: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected results via Bleve fallback when embedder fails")
	}
	for _, doc := range docs {
		if doc.Score <= 0 {
			t.Error("expected positive score via fallback")
		}
	}
}

func TestBleveBM25Retrieval(t *testing.T) {
	if len(builtinChunks) == 0 {
		t.Skip("no builtin chunks compiled in")
	}

	r := &builtinRetriever{
		chunks: builtinChunks,
	}
	if err := r.buildBleveIndex(); err != nil {
		t.Fatalf("buildBleveIndex failed: %v", err)
	}

	// Pure Bleve BM25 (no embedder at all).
	docs, err := r.Retrieve(context.Background(), "Go 错误处理规范", 5)
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected BM25 results for Chinese query")
	}
	for _, doc := range docs {
		if doc.Content == "" {
			t.Error("result has empty content")
		}
	}
}
