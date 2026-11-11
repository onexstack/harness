// Package tplgen holds the generated encrypted container of the template tree
// under internal/harness/tpl/.
//
// The container is produced by gen.go:
//
//	go generate ./internal/harness/tplgen/...
//
// gen.go walks the tpl directory with the same rules statik used (directories
// and dot-prefixed basenames are skipped, file symlinks are followed), deflates
// and encrypts each file, and emits assets.bin plus the //go:embed wrapper in
// assets_gen.go.
package tplgen

//go:generate go run gen.go
