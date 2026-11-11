package rag

import (
	"context"
	"testing"
)

func TestRegisterRetriever(t *testing.T) {
	called := false
	RegisterRetriever("test-backend", func(config map[string]string) (Retriever, error) {
		called = true
		return &mockRetriever{}, nil
	})

	// Ensure it appears in registered names.
	names := RegisteredNames()
	found := false
	for _, n := range names {
		if n == "test-backend" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected 'test-backend' in registered names, got %v", names)
	}

	r, err := NewRetriever("test-backend", map[string]string{"key": "val"})
	if err != nil {
		t.Fatalf("NewRetriever failed: %v", err)
	}
	if r == nil {
		t.Fatal("expected non-nil retriever")
	}
	if !called {
		t.Fatal("expected factory to be called")
	}
}

func TestNewRetrieverUnknown(t *testing.T) {
	_, err := NewRetriever("nonexistent", nil)
	if err == nil {
		t.Fatal("expected error for unknown backend")
	}
}

type mockRetriever struct{}

func (m *mockRetriever) Retrieve(_ context.Context, _ string, _ int) ([]Document, error) {
	return []Document{{Content: "mock", Score: 1.0}}, nil
}

func (m *mockRetriever) Close() error { return nil }
