// Package tplgen holds the generated, plaintext zip archive of the template
// tree under internal/harness/tpl/. The archive is embedded into the harness
// binary and exposed through package tpl.
//
//	go generate ./internal/harness/tplgen/...
//
// The generator walks the template directory (following file symlinks, which is
// why the templates are not embedded with a plain //go:embed) and writes a
// deterministic assets.zip. Regeneration is required after changing any file
// under internal/harness/tpl/; `make verify.assets` fails when the committed
// archive is stale.
package tplgen

//go:generate go run gen.go
