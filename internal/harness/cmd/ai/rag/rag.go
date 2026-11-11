// Package rag provides the "rag" subcommand for the ai command group,
// implementing Retrieval-Augmented Generation (RAG) over the embedded
// OneX knowledge base.
package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/convention"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	ragpkg "code.feizaonet.com/ai/harness/internal/harness/rag"
)

const ragLong = `Search the OneX knowledge base using Retrieval-Augmented Generation (RAG).

This tool performs semantic search over the curated OneX knowledge base,
which covers Go development conventions, coding standards, software
architecture patterns, REST API design rules, logging practices, error
handling conventions, code review processes, microservice patterns,
project scaffolding, and more.

By default the search runs entirely offline using the built-in retriever
(pre-computed vectors compiled into the binary — zero external API calls).
To search an external vector database instead, pass --backend and
--backend-config.

Supported backends:
  builtin   Self-contained, zero-dependency binary RAG (default)
  dify      Dify knowledge base API
  milvus    Milvus vector database
  pinecone  Pinecone vector database
  weaviate  Weaviate vector database
  pgvector  PostgreSQL with pgvector extension

Examples:
  # Search error handling conventions
  harness rag "Go error handling best practices"

  # Return top 10 results
  harness rag "REST API design patterns" --top-k 10

  # Search with an external Dify knowledge base
  harness rag "microservice architecture" --backend dify \
    --backend-config '{"endpoint":"https://api.dify.ai/v1","api_key":"...","kb_id":"..."}'

  # Semantic search with a local Ollama embedding model
  harness rag "如何处理日志" \
    --embedding-api-url "http://localhost:11434/v1/embeddings" \
    --embedding-model "nomic-embed-text"

  # Or configure via environment variables (CLI flags take precedence)
  export EMBEDDING_API_URL="http://localhost:11434/v1/embeddings"
  export EMBEDDING_MODEL="nomic-embed-text"
  harness rag "如何处理 API 错误返回"
`

// RAGOptions holds all flags and runtime state for the "rag" command.
type RAGOptions struct {
	Query         string
	Backend       string
	TopK          int
	BackendConfig string

	// Embedding API configuration (optional). CLI flags take precedence over
	// the EMBEDDING_API_URL, EMBEDDING_API_KEY, and EMBEDDING_MODEL env vars.
	EmbeddingAPIURL string
	EmbeddingAPIKey string
	EmbeddingModel  string

	genericiooptions.IOStreams
}

// NewCmdRAG returns the "rag" (Retrieval-Augmented Generation) command.
//
// This command is registered as an MCP tool. Usage:
//
//	harness rag <query> [--backend builtin|dify|milvus|...] [--top-k N] [--backend-config JSON]
//
// Positional argument <query> is the natural-language search text (required).
func NewCmdRAG(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &RAGOptions{
		Backend:   "builtin",
		TopK:      5,
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "rag <query>",
		Short: "Semantic search over the OneX knowledge base using RAG",
		Long:  ragLong,
		Args:  cobra.MinimumNArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "OneX Knowledge Base RAG Search",
			cobrax.AnnotationReadOnly:        "true",
			cobrax.AnnotationIdempotent:      "true",
			cobrax.AnnotationArgPrefix + "0": "Natural-language search query. Use complete questions or descriptive phrases in English or Chinese.",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.Complete(f, cmd, args); err != nil {
				return err
			}
			if err := o.Validate(cmd, args); err != nil {
				return err
			}
			return o.Run(args)
		},
	}

	cmd.Flags().StringVarP(&o.Backend, "backend", "b", o.Backend,
		"RAG backend (builtin, dify, milvus, pinecone, weaviate, pgvector)")
	cmd.Flags().IntVarP(&o.TopK, "top-k", "k", o.TopK,
		"Number of results to return (1-100)")
	cmd.Flags().StringVar(&o.BackendConfig, "backend-config", o.BackendConfig,
		"JSON-encoded backend configuration map (endpoint, api_key, collection, etc.)")
	cmd.Flags().StringVar(&o.EmbeddingAPIURL, "embedding-api-url", o.EmbeddingAPIURL,
		"OpenAI-compatible embedding API URL (e.g., http://localhost:11434/v1/embeddings). Also set via EMBEDDING_API_URL.")
	cmd.Flags().StringVar(&o.EmbeddingAPIKey, "embedding-api-key", o.EmbeddingAPIKey,
		"API key for the embedding service. Also set via EMBEDDING_API_KEY.")
	cmd.Flags().StringVar(&o.EmbeddingModel, "embedding-model", o.EmbeddingModel,
		"Embedding model name (must match the model used at build time). Also set via EMBEDDING_MODEL.")

	return cmd
}

// Complete finalises option defaults and extracts the query from positional args.
// CLI flags take precedence over environment variables.
func (o *RAGOptions) Complete(f cmdutil.Factory, _ *cobra.Command, args []string) error {
	o.Query = strings.TrimSpace(args[0])
	if o.TopK <= 0 {
		o.TopK = 5
	}
	// CLI flag > env var: only fall back to env var when flag is empty.
	if o.EmbeddingAPIURL == "" {
		o.EmbeddingAPIURL = os.Getenv("EMBEDDING_API_URL")
	}
	if o.EmbeddingAPIKey == "" {
		o.EmbeddingAPIKey = os.Getenv("EMBEDDING_API_KEY")
	}
	if o.EmbeddingModel == "" {
		o.EmbeddingModel = os.Getenv("EMBEDDING_MODEL")
	}
	return nil
}

// Validate checks that all required inputs are present and valid.
func (o *RAGOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.Query == "" {
		return fmt.Errorf("query is required and must not be empty")
	}
	if o.TopK <= 0 || o.TopK > 100 {
		return fmt.Errorf("--top-k must be between 1 and 100, got %d", o.TopK)
	}
	registered := ragpkg.RegisteredNames()
	valid := false
	for _, name := range registered {
		if name == o.Backend {
			valid = true
			break
		}
	}
	if !valid {
		sort.Strings(registered)
		return fmt.Errorf("unknown backend %q; available: %v", o.Backend, registered)
	}
	if o.BackendConfig != "" && !json.Valid([]byte(o.BackendConfig)) {
		return fmt.Errorf("--backend-config must be valid JSON; got: %s", o.BackendConfig)
	}
	return nil
}

// resolveFetchCommand returns the harness convention command for a source
// path, or an empty string if no convention document matches.
// The mapping is auto-generated from convention.Catalog() to stay in sync.
func resolveFetchCommand(source string) string {
	return convention.SourceToConventionMap()[source]
}

// Run executes the knowledge base query and prints results.
func (o *RAGOptions) Run(_ []string) error {
	cfg := parseBackendConfig(o.BackendConfig)

	// Inject embedding configuration so the retriever can use semantic vectors
	// when available (CLI flag or env var).
	if o.EmbeddingAPIURL != "" {
		cfg["embedding_api_url"] = o.EmbeddingAPIURL
	}
	if o.EmbeddingAPIKey != "" {
		cfg["embedding_api_key"] = o.EmbeddingAPIKey
	}
	if o.EmbeddingModel != "" {
		cfg["embedding_model"] = o.EmbeddingModel
	}

	retriever, err := ragpkg.NewRetriever(o.Backend, cfg)
	if err != nil {
		return fmt.Errorf("create retriever: %w", err)
	}
	defer func() { _ = retriever.Close() }()

	docs, err := retriever.Retrieve(context.Background(), o.Query, o.TopK)
	if err != nil {
		return fmt.Errorf("retrieve: %w", err)
	}

	// Resolve fetch commands for convention documents.
	for i := range docs {
		if src, ok := docs[i].Metadata["source"]; ok {
			docs[i].FetchCommand = resolveFetchCommand(src)
		}
	}

	if len(docs) == 0 {
		fmt.Fprintln(o.Out, "No results found for the given query.")
		return nil
	}

	fmt.Fprintf(o.Out, "=== Knowledge Base Results (backend: %s, top %d) ===\n\n", o.Backend, o.TopK)
	for i, doc := range docs {
		fmt.Fprintf(o.Out, "--- Result %d (score: %.4f) ---\n", i+1, doc.Score)
		if src, ok := doc.Metadata["source"]; ok {
			fmt.Fprintf(o.Out, "Source: %s", src)
			if sec, ok := doc.Metadata["section"]; ok && sec != "" {
				fmt.Fprintf(o.Out, " → %s", sec)
			}
			fmt.Fprintln(o.Out)
		}
		if doc.FetchCommand != "" {
			fmt.Fprintf(o.Out, "fetch_command: %s\n", doc.FetchCommand)
		}
		fmt.Fprintln(o.Out)
		// Truncate very long results for readability.
		content := doc.Content
		const maxLen = 2000
		if len(content) > maxLen {
			content = content[:maxLen] + "\n\n... (truncated)"
		}
		fmt.Fprintln(o.Out, content)
		fmt.Fprintln(o.Out)
	}

	return nil
}

func parseBackendConfig(raw string) map[string]string {
	if raw == "" {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil
	}
	return m
}
