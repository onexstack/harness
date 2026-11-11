// Package ai provides side-effect registration for RAG backends.
//
// AI subcommands (rag, prd, ide) are registered at the top level in
// cmd/cmd.go — there is no "harness ai" parent command.
//
// The RAG backends are only linked when the `rag` build tag is set. The RAG
// command is currently disabled (cmd/cmd.go), so a default build must not pull
// in the built-in corpus: vectors_gen.go embeds the convention prose as plain
// Go string literals. See rag.go.
package ai
