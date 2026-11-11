//go:build rag

package ai

import (
	// Register every RAG retriever backend. Only linked with -tags rag, since
	// the built-in backend embeds the knowledgebase as plaintext.
	_ "code.feizaonet.com/ai/harness/internal/harness/rag/builtin"
	_ "code.feizaonet.com/ai/harness/internal/harness/rag/dify"
	_ "code.feizaonet.com/ai/harness/internal/harness/rag/milvus"
	_ "code.feizaonet.com/ai/harness/internal/harness/rag/pgvector"
	_ "code.feizaonet.com/ai/harness/internal/harness/rag/pinecone"
	_ "code.feizaonet.com/ai/harness/internal/harness/rag/weaviate"
)
