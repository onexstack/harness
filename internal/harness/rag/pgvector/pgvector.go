// Package pgvector implements a RAG retriever backed by PostgreSQL with the
// pgvector extension.
//
// Configuration keys:
//
//	dsn         — PostgreSQL connection string (required, e.g.
//	              "postgres://user:pass@localhost:5432/db?sslmode=disable")
//	table       — table name (required)
//	embed_col   — name of the vector/embedding column (default: "embedding")
//	content_col — name of the content column (default: "content")
//	metadata_col — name of the metadata/jsonb column (optional)
//
// Note: The query vector is a placeholder. Embed the query text before
// calling Retrieve, or use a database function that handles embedding on the
// server side.
package pgvector

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/rag"
)

func init() {
	rag.RegisterRetriever("pgvector", New)
}

// New creates a pgvector retriever.
func New(config map[string]string) (rag.Retriever, error) {
	dsn := config["dsn"]
	table := config["table"]
	if dsn == "" || table == "" {
		return nil, fmt.Errorf("pgvector: dsn and table are required config keys")
	}
	embedCol := config["embed_col"]
	if embedCol == "" {
		embedCol = "embedding"
	}
	contentCol := config["content_col"]
	if contentCol == "" {
		contentCol = "content"
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("pgvector: open: %w", err)
	}
	// Verify connectivity.
	pingCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("pgvector: ping: %w", err)
	}

	emb, err := rag.NewEmbedderFromConfig(config)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("pgvector: embedder: %w", err)
	}
	return &pgvectorRetriever{
		db:          db,
		table:       table,
		embedCol:    embedCol,
		contentCol:  contentCol,
		metadataCol: config["metadata_col"],
		embedder:    emb,
	}, nil
}

type pgvectorRetriever struct {
	db          *sql.DB
	table       string
	embedCol    string
	contentCol  string
	metadataCol string
	embedder    rag.Embedder
}

// Retrieve performs cosine-similarity search using pgvector's <=> operator.
// The query vector is a random placeholder (1536-dimensional for ada-002).
//
// Production use: embed the query text before calling Retrieve, or use a
// server-side function like ai.embedding() via pgai.
func (r *pgvectorRetriever) Retrieve(ctx context.Context, query string, topK int) ([]rag.Document, error) {
	vec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("pgvector: embed: %w", err)
	}

	// Format vector as pgvector literal.
	vecStr := "ARRAY[" + float32Slice(vec) + "]::vector"

	columns := []string{r.contentCol, "1 - (" + r.embedCol + " <=> " + vecStr + ")::float4 AS score"}
	if r.metadataCol != "" {
		columns = append(columns, r.metadataCol)
	}

	queryStr := fmt.Sprintf(
		"SELECT %s FROM %s ORDER BY %s <=> %s LIMIT %d",
		strings.Join(columns, ", "),
		r.table,
		r.embedCol, vecStr,
		topK,
	)

	var rows *sql.Rows
	rows, err = r.db.QueryContext(ctx, queryStr)
	if err != nil {
		return nil, fmt.Errorf("pgvector: query: %w", err)
	}
	defer rows.Close()

	var docs []rag.Document
	for rows.Next() {
		var content string
		var score float64
		var metadataStr sql.NullString

		scanArgs := []interface{}{&content, &score}
		if r.metadataCol != "" {
			scanArgs = append(scanArgs, &metadataStr)
		}
		if err := rows.Scan(scanArgs...); err != nil {
			return nil, fmt.Errorf("pgvector: scan: %w", err)
		}

		meta := map[string]string{"table": r.table, "backend": "pgvector"}
		if r.metadataCol != "" && metadataStr.Valid {
			meta["raw"] = metadataStr.String
		}

		docs = append(docs, rag.Document{
			Content:  content,
			Score:    score,
			Metadata: meta,
		})
	}
	return docs, rows.Err()
}

func float32Slice(v []float32) string {
	var b strings.Builder
	for i, x := range v {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%v", x)
	}
	return b.String()
}

// Close releases the database connection.
func (r *pgvectorRetriever) Close() error {
	return r.db.Close()
}
