// Package ai provides side-effect registration for RAG backends.
// Importing this package triggers init() functions that register
// all available RAG retriever backends via the rag.RegisterRetriever
// factory. The cmd package imports ai as a blank import.
//
// AI subcommands (rag, prd, ide) are registered at the top level in
// cmd/cmd.go — there is no "onexai ai" parent command.
package ai

import (
	_ "code.feizaonet.com/ai/harness/internal/onexai/rag/builtin"
	_ "code.feizaonet.com/ai/harness/internal/onexai/rag/dify"
	_ "code.feizaonet.com/ai/harness/internal/onexai/rag/milvus"
	_ "code.feizaonet.com/ai/harness/internal/onexai/rag/pgvector"
	_ "code.feizaonet.com/ai/harness/internal/onexai/rag/pinecone"
	_ "code.feizaonet.com/ai/harness/internal/onexai/rag/weaviate"
)
