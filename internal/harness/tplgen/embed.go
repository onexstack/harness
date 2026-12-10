package tplgen

import _ "embed"

// Assets is the deterministic, plaintext zip archive of internal/harness/tpl.
//
// Regenerate with: go generate ./internal/harness/tplgen/...
//
//go:embed assets.zip
var Assets []byte
