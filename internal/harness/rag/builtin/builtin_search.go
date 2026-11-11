//go:build !vectors
// +build !vectors

package builtin

import (
	"context"
	"fmt"
	"math"

	"github.com/blevesearch/bleve/v2"

	"code.feizaonet.com/ai/harness/internal/harness/rag"
)

// ---- Path B/C: Bleve BM25 (no KNN without vectors tag) -----------------------

// buildBleveIndex creates an in-memory Bleve index with BM25 text fields only.
func (r *builtinRetriever) buildBleveIndex() error {
	im := bleve.NewIndexMapping()
	dm := bleve.NewDocumentMapping()

	// Text field: "cjk" analyzer for Chinese/Japanese/Korean + English.
	tfm := bleve.NewTextFieldMapping()
	tfm.Analyzer = "cjk"
	tfm.Store = true
	dm.AddFieldMappingsAt("Content", tfm)

	// Metadata: store-only, not indexed.
	sfm := bleve.NewTextFieldMapping()
	sfm.Analyzer = "keyword"
	sfm.Store = true
	sfm.Index = false
	dm.AddFieldMappingsAt("Source", sfm)
	dm.AddFieldMappingsAt("Section", sfm)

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

// bleveRetrieve performs a pure BM25 text search (Path B / Path C fallback).
func (r *builtinRetriever) bleveRetrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	textQuery := bleve.NewMatchQuery(query)
	searchReq := bleve.NewSearchRequest(textQuery)
	searchReq.Size = topK
	searchReq.Fields = []string{"Content", "Source", "Section"}

	result, err := r.index.SearchInContext(ctx, searchReq)
	if err != nil {
		return nil, fmt.Errorf("bleveRetrieve: %w", err)
	}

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
	return docs, nil
}
