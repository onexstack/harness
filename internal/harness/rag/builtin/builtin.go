package builtin

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/blevesearch/bleve/v2"
	_ "github.com/blevesearch/bleve/v2/analysis/lang/cjk" // register cjk analyzer

	"code.feizaonet.com/ai/harness/internal/harness/rag"
)

func init() {
	rag.RegisterRetriever("builtin", New)
}

// New creates a builtin Retriever with three-layer retrieval:
//
//	Path A — LLM direct cosine similarity (same model at build + runtime)
//	Path B — Bleve KNN + BM25 hybrid (vectors available, embedder configured)
//	Path C — Bleve BM25 full-text search (always available, zero dependency)
//
// Path B requires Faiss (go build -tags vectors). Without the vectors tag,
// the retriever falls through from Path A directly to Path C.
func New(config map[string]string) (rag.Retriever, error) {
	r := &builtinRetriever{chunks: builtinChunks}

	// Determine if embedding vectors are available from build time.
	r.hasEmbed = EmbedDim > 0 && len(builtinChunks) > 0 && len(builtinChunks[0].EmbedVec) > 0

	// Extract runtime model config.
	var runtimeModel, runtimeURL string
	if config != nil {
		runtimeURL = config["embedding_api_url"]
		runtimeModel = config["embedding_model"]
	}

	// Build Bleve index (BM25 only, or BM25 + vector field when vectors tag is on).
	if err := r.buildBleveIndex(); err != nil {
		return nil, fmt.Errorf("builtin: build bleve index: %w", err)
	}

	// Determine if Path A is available: same LLM model at build time AND runtime.
	goGenModel := EmbedModel
	if goGenModel != "" && runtimeModel != "" && goGenModel == runtimeModel && runtimeURL != "" {
		r.canUseLLM = true
		emb, err := rag.NewEmbedderFromConfig(config)
		if err == nil {
			r.embedder = emb
		}
	} else if r.hasEmbed && runtimeModel != "" && runtimeURL != "" {
		// Path B: different model, but vectors exist + runtime embedder available.
		// The embedder generates KNN query vectors for Bleve hybrid search.
		r.useBleveKNN = true
		emb, err := rag.NewEmbedderFromConfig(config)
		if err == nil {
			r.embedder = emb
		}
	}
	// Otherwise: Path C — no embedder, Bleve BM25 only.

	return r, nil
}

type builtinRetriever struct {
	chunks      []chunkData
	index       bleve.Index
	embedder    rag.Embedder // HTTP embedding service (optional)
	canUseLLM   bool         // Path A: same model at build and runtime
	useBleveKNN bool         // Path B: vectors exist + embedder configured
	hasEmbed    bool         // chunks carry EmbedVec
}

// ---- Retrieve ----------------------------------------------------------------

// Retrieve searches the knowledge base. Path selection is automatic:
//
//	Path A — LLM direct cosine (same model)
//	Path B — Bleve KNN + BM25 hybrid (vectors available, embedder configured)
//	Path C — Bleve BM25 (always available)
func (r *builtinRetriever) Retrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	if topK <= 0 {
		topK = 5
	}

	// Path A: LLM direct vector retrieval (same model, best quality).
	if r.canUseLLM {
		docs, err := r.llmRetrieve(ctx, query, topK)
		if err == nil {
			return docs, nil
		}
		// API failure → fall through to Bleve paths.
	}

	// Path B/C: Bleve KNN hybrid or BM25 (depends on build tags and config).
	return r.bleveRetrieve(ctx, query, topK)
}

// Close releases the Bleve index.
func (r *builtinRetriever) Close() error {
	if r.index != nil {
		return r.index.Close()
	}
	return nil
}

// ---- Path A: LLM direct cosine similarity ------------------------------------

func (r *builtinRetriever) llmRetrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	qVec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("llmRetrieve: %w", err)
	}

	type scored struct {
		idx   int
		score float64
	}
	var scores []scored
	for i, c := range r.chunks {
		if len(c.EmbedVec) == 0 {
			continue
		}
		s := cosineSimilarity(qVec, c.EmbedVec)
		if s > 0 {
			scores = append(scores, scored{idx: i, score: s})
		}
	}

	sort.Slice(scores, func(i, j int) bool {
		return scores[i].score > scores[j].score
	})

	if topK > len(scores) {
		topK = len(scores)
	}

	docs := make([]rag.Document, topK)
	for i := 0; i < topK; i++ {
		s := scores[i]
		c := r.chunks[s.idx]
		docs[i] = rag.Document{
			Content:  c.Content,
			Metadata: c.Metadata,
			Score:    math.Round(s.score*10000) / 10000,
		}
	}
	return docs, nil
}

// ---- cosine similarity -------------------------------------------------------

func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var dot, normA, normB float64
	for i := 0; i < n; i++ {
		dot += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}
