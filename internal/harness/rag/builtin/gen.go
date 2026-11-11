//go:build ignore
// +build ignore

// gen reads markdown files from internal/harness/tpl/knowledgebase/,
// chunks them, optionally calls an embedding API, and emits vectors_gen.go
// with all chunk data compiled into the binary.
//
// Usage:
//
//	go generate ./internal/harness/rag/builtin/...
//
// Environment variables (all optional):
//
//	EMBEDDING_API_URL   OpenAI-compatible /v1/embeddings endpoint
//	EMBEDDING_API_KEY   API key for the endpoint
//	EMBEDDING_MODEL     Model name (default: "text-embedding-3-small")
//	VECTOR_DIM          Vector dimension (default: 256 for hash fallback,
//	                    overridden by API response dimension when API is used)
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// ---- configuration ----------------------------------------------------------

const (
	knowledgeBaseDir = "../../tpl/knowledgebase" // relative to rag/builtin/
	outputFile       = "vectors_gen.go"
	minChunkLen      = 100  // minimum characters per chunk
	maxChunkLen      = 1500 // soft maximum; we prefer to split at headings
)

// ---- entry point ------------------------------------------------------------

func main() {
	chunks, err := readAndChunk(knowledgeBaseDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gen: error reading knowledgebase: %v\n", err)
		os.Exit(1)
	}
	if len(chunks) == 0 {
		fmt.Fprintln(os.Stderr, "gen: warning — no chunks produced, emitting empty slice")
	}

	// Optionally generate real semantic vectors via embedding API.
	embedDim := 0
	embedModel := ""
	apiURL := os.Getenv("EMBEDDING_API_URL")
	if apiURL != "" {
		model := os.Getenv("EMBEDDING_MODEL")
		if model == "" {
			model = "text-embedding-3-small"
		}
		vecs, d, err := embedChunks(apiURL, os.Getenv("EMBEDDING_API_KEY"), model, chunks)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gen: embedding API error (%v) — embedding disabled\n", err)
		} else {
			for i := range chunks {
				chunks[i].EmbedVec = vecs[i]
			}
			embedDim = d
			embedModel = model
		}
	}

	if err := writeOutput(outputFile, chunks, embedDim, embedModel); err != nil {
		fmt.Fprintf(os.Stderr, "gen: error writing %s: %v\n", outputFile, err)
		os.Exit(1)
	}
	status := "text-only"
	if embedDim > 0 {
		status = fmt.Sprintf("embedding (%dd, model=%s)", embedDim, embedModel)
	}
	fmt.Printf("gen: wrote %d chunks (%s) to %s\n", len(chunks), status, outputFile)
}

// ---- chunking ---------------------------------------------------------------

type chunk struct {
	Content  string
	Metadata map[string]string
	EmbedVec []float32 // optional: real semantic vector from embedding API
}

// headingRE matches markdown ATX headings (##, ###, …).
var headingRE = regexp.MustCompile(`(?m)^#{2,}\s+`)

func readAndChunk(dir string) ([]chunk, error) {
	var chunks []chunk
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		chunks = append(chunks, chunkFile(rel, string(data))...)
		return nil
	})
	return chunks, err
}

func chunkFile(name, text string) []chunk {
	var out []chunk
	// Split on ## headings.
	locs := headingRE.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		// No headings; treat the whole file as one chunk (split by length if needed).
		for _, c := range splitLong(text, name, "") {
			out = append(out, chunk{
				Content: c,
				Metadata: map[string]string{
					"source": name,
				},
			})
		}
		return out
	}

	// Text before the first heading.
	if locs[0][0] > 0 {
		pre := strings.TrimSpace(text[:locs[0][0]])
		if len(pre) >= minChunkLen {
			out = append(out, chunk{
				Content: pre,
				Metadata: map[string]string{
					"source":  name,
					"section": "(preamble)",
				},
			})
		}
	}

	for i, loc := range locs {
		heading := strings.TrimSpace(text[loc[0]:loc[1]])
		heading = strings.TrimLeft(heading, "# ")
		var body string
		if i+1 < len(locs) {
			body = text[loc[1]:locs[i+1][0]]
		} else {
			body = text[loc[1]:]
		}
		body = strings.TrimSpace(body)
		if len(body) < minChunkLen && utf8.RuneCountInString(body) < minChunkLen {
			continue
		}
		for _, c := range splitLong(body, name, heading) {
			out = append(out, chunk{
				Content: c,
				Metadata: map[string]string{
					"source":  name,
					"section": heading,
				},
			})
		}
	}
	return out
}

func splitLong(text, source, section string) []string {
	if utf8.RuneCountInString(text) <= maxChunkLen {
		return []string{text}
	}
	var parts []string
	// Split by double-newline (paragraph boundaries) then recombine.
	paras := strings.Split(text, "\n\n")
	var buf strings.Builder
	for _, p := range paras {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if buf.Len() > 0 && buf.Len()+len(p)+2 > maxChunkLen {
			parts = append(parts, buf.String())
			buf.Reset()
		}
		if buf.Len() > 0 {
			buf.WriteString("\n\n")
		}
		buf.WriteString(p)
	}
	if buf.Len() > 0 {
		parts = append(parts, buf.String())
	}
	if len(parts) == 0 {
		parts = append(parts, text)
	}
	return parts
}

// ---- embedding API client ---------------------------------------------------

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Data []struct {
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
}

func embedChunks(apiURL, apiKey, model string, chunks []chunk) ([][]float32, int, error) {
	if model == "" {
		model = "text-embedding-3-small"
	}

	// Build texts.
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Content
	}

	body, err := json.Marshal(embedRequest{Model: model, Input: texts})
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequest(http.MethodPost, apiURL, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}

	var er embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&er); err != nil {
		return nil, 0, err
	}

	dim := 0
	vecs := make([][]float32, len(er.Data))
	for i, d := range er.Data {
		v := make([]float32, len(d.Embedding))
		for j, x := range d.Embedding {
			v[j] = float32(x)
		}
		vecs[i] = v
		dim = len(v)
	}
	return vecs, dim, nil
}

// ---- Go source output -------------------------------------------------------

func writeOutput(path string, chunks []chunk, embedDim int, embedModel string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintf(f, `// Code generated by gen.go; DO NOT EDIT.
// Run "go generate ./internal/harness/rag/builtin/..." to regenerate.

package builtin

// EmbedDim is the dimensionality of pre-computed embedding vectors.
// It is 0 when EMBEDDING_API_URL was not set at build time.
const EmbedDim = %d

// EmbedModel is the name of the embedding model used at build time.
// It is empty when EMBEDDING_API_URL was not set.
const EmbedModel = %s

// builtinChunks contains all knowledge-base chunks with optional
// embedding vectors (populated when EMBEDDING_API_URL was set).
var builtinChunks = []chunkData{
`, embedDim, goString(embedModel))

	for _, c := range chunks {
		fmt.Fprintf(f, "\t{\n")
		fmt.Fprintf(f, "\t\tContent: %s,\n", goString(c.Content))
		fmt.Fprintf(f, "\t\tMetadata: map[string]string{\n")
		keys := make([]string, 0, len(c.Metadata))
		for k := range c.Metadata {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(f, "\t\t\t%s: %s,\n", goString(k), goString(c.Metadata[k]))
		}
		fmt.Fprintf(f, "\t\t},\n")
		fmt.Fprintf(f, "\t\tEmbedVec: %s,\n", floatSlice(c.EmbedVec))
		fmt.Fprintf(f, "\t},\n")
	}

	fmt.Fprintf(f, "}\n")
	return nil
}

func goString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func floatSlice(v []float32) string {
	if len(v) == 0 {
		return "nil"
	}
	var buf bytes.Buffer
	buf.WriteString("[]float32{")
	for i, x := range v {
		if i > 0 {
			buf.WriteString(", ")
		}
		fmt.Fprintf(&buf, "%v", x)
	}
	buf.WriteString("}")
	return buf.String()
}
