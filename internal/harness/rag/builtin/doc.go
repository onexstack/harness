// Package builtin implements the self-contained binary RAG retriever.
//
// # How it works
//
// At build time (via go:generate), gen.go reads markdown files from
// internal/harness/tpl/knowledgebase/, chunks them, and optionally calls
// an embedding API to produce real semantic vectors (EmbedVec). Both are
// written to vectors_gen.go and compiled into the binary.
//
// At runtime, retrieval follows three paths in priority order:
//
//	Path A — LLM direct vector retrieval:
//	  When the same embedding model was used at build time AND is configured
//	  at runtime, queries are embedded with the same model and matched against
//	  pre-computed EmbedVec vectors via cosine similarity. Best semantic quality.
//
//	Path B — Bleve hybrid (KNN + BM25):
//	  When embedding vectors exist in the index but models don't match (or Path A
//	  is unavailable), Bleve performs hybrid search combining KNN vector search
//	  with BM25 text scoring.
//
//	Path C — Bleve BM25:
//	  Pure full-text search with the "cjk" analyzer (Chinese/Japanese/Korean
//	  bigram tokenization + English standard tokenization). Zero external
//	  dependency, always available.
//
// # Generation
//
//	go generate ./internal/harness/rag/builtin/...
//
// Environment variables:
//
//	EMBEDDING_API_URL  — OpenAI-compatible /v1/embeddings endpoint (optional)
//	EMBEDDING_API_KEY  — API key for the endpoint (optional)
//	EMBEDDING_MODEL    — model name, e.g. "text-embedding-3-small" (optional)
//
// When EMBEDDING_API_URL is not set, the generator emits chunks with nil
// EmbedVec and EmbedDim=0, EmbedModel="". The binary remains self-contained.

//go:generate go run gen.go
package builtin

// chunkData is the serialised form of a knowledge-base chunk stored in
// the generated vectors_gen.go file.
type chunkData struct {
	Content  string            // chunk text content
	Metadata map[string]string // source file, section heading
	EmbedVec []float32         // optional: real semantic vector, nil when not generated
}
