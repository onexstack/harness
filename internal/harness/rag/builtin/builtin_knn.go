//go:build vectors
// +build vectors

package builtin

import (
	"context"
	"fmt"
	"math"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
	index "github.com/blevesearch/bleve_index_api"

	"code.feizaonet.com/ai/harness/internal/harness/rag"
)

// ---- Bleve KNN index builder -------------------------------------------------

// buildBleveIndex creates an in-memory Bleve index with BM25 text fields and
// an optional vector field for KNN search (when chunks carry EmbedVec).
func (r *builtinRetriever) buildBleveIndex() error {
	im := bleve.NewIndexMapping()
	dm := bleve.NewDocumentMapping()

	// Text field: "cjk" analyzer.
	tfm := bleve.NewTextFieldMapping()
	tfm.Analyzer = "cjk"
	tfm.Store = true
	dm.AddFieldMappingsAt("Content", tfm)

	// Metadata: store-only.
	sfm := bleve.NewTextFieldMapping()
	sfm.Analyzer = "keyword"
	sfm.Store = true
	sfm.Index = false
	dm.AddFieldMappingsAt("Source", sfm)
	dm.AddFieldMappingsAt("Section", sfm)

	// Vector field for KNN (only when embedding vectors exist at build time).
	if r.hasEmbed && EmbedDim > 0 {
		vfm := mapping.NewVectorFieldMapping()
		vfm.Dims = EmbedDim
		vfm.Similarity = index.CosineSimilarity
		dm.AddFieldMappingsAt("EmbedVec", vfm)
	}

	im.AddDocumentMapping("chunk", dm)

	idx, err := bleve.NewMemOnly(im)
	if err != nil {
		return err
	}

	batch := idx.NewBatch()
	for i, c := range r.chunks {
		doc := map[string]interface{}{
			"Content": c.Content,
			"Source":  c.Metadata["source"],
			"Section": c.Metadata["section"],
		}
		if r.hasEmbed && len(c.EmbedVec) > 0 {
			doc["EmbedVec"] = c.EmbedVec
		}
		if err := batch.Index(fmt.Sprintf("%d", i), doc); err != nil {
			return fmt.Errorf("index chunk %d: %w", i, err)
		}
	}
	if err := idx.Batch(batch); err != nil {
		return fmt.Errorf("batch index: %w", err)
	}

	r.index = idx
	return nil
}

// ---- Path B: Bleve KNN + BM25 hybrid -----------------------------------------

// bleveRetrieve performs search with adaptive strategy:
//   - Path B: when useBleveKNN is true, try KNN + BM25 hybrid first,
//     falling back to pure BM25 on KNN failure.
//   - Path C: pure BM25 text search.
func (r *builtinRetriever) bleveRetrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	// Path B: Bleve hybrid (KNN + BM25).
	if r.useBleveKNN && r.embedder != nil {
		docs, err := r.bleveKNNRetrieve(ctx, query, topK)
		if err == nil {
			return docs, nil
		}
		// KNN failed — fall through to Path C.
	}

	// Path C: Bleve BM25 pure text search.
	return r.bleveBM25Retrieve(ctx, query, topK)
}

// bleveKNNRetrieve uses Bleve's built-in KNN + BM25 hybrid search.
func (r *builtinRetriever) bleveKNNRetrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	qVec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("bleveKNN: embed query: %w", err)
	}

	textQuery := bleve.NewMatchQuery(query)
	searchReq := bleve.NewSearchRequest(textQuery)
	searchReq.Size = topK
	searchReq.Fields = []string{"Content", "Source", "Section"}
	// Bleve internally merges BM25 + KNN scores: ftsMatch.Score += knnMatch.Score.
	searchReq.AddKNN("EmbedVec", qVec, int64(topK*3), 1.0)

	result, err := r.index.SearchInContext(ctx, searchReq)
	if err != nil {
		return nil, fmt.Errorf("bleveKNN: search: %w", err)
	}

	return mapBleveHits(result, topK), nil
}

// bleveBM25Retrieve performs a pure BM25 text search (Path C fallback).
func (r *builtinRetriever) bleveBM25Retrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	textQuery := bleve.NewMatchQuery(query)
	searchReq := bleve.NewSearchRequest(textQuery)
	searchReq.Size = topK
	searchReq.Fields = []string{"Content", "Source", "Section"}

	result, err := r.index.SearchInContext(ctx, searchReq)
	if err != nil {
		return nil, fmt.Errorf("bleveBM25: %w", err)
	}

	return mapBleveHits(result, topK), nil
}

// mapBleveHits converts Bleve SearchResult hits to []rag.Document.
func mapBleveHits(result *bleve.SearchResult, topK int) []rag.Document {
	n := topK
	if len(result.Hits) < n {
		n = len(result.Hits)
	}
	docs := make([]rag.Document, n)
	for i := 0; i < n; i++ {
		hit := result.Hits[i]
		content, _ := hit.Fields["Content"].(string)
		source, _ := hit.Fields["Source"].(string)
		section, _ := hit.Fields["Section"].(string)

		score := math.Tanh(hit.Score)

		docs[i] = rag.Document{
			Content: content,
			Metadata: map[string]string{
				"source":  source,
				"section": section,
			},
			Score: math.Round(score*10000) / 10000,
		}
	}
	return docs
}
