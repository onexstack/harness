// Package tplgen holds the statik-generated blob of the template directory
// tree under internal/onexai/tpl/. The generated statik.go is regenerated
// via go generate.
//
//	go generate ./internal/onexai/tplgen/...
//
// The //go:generate directive below scans the tpl directory (including its
// symlinks — statik follows symlinks natively) and produces statik.go.
// statik is run from within tpl/ so that paths are relative (e.g., "project.yaml"
// not "/internal/onexai/tpl/project.yaml"). The output goes to ../tplgen/
// which is outside the scanned tree, so repeated regeneration does not suffer
// from self-inclusion bloat.
package tplgen

// The -m flag pins every zip entry's mtime to a fixed date. Without it the
// blob embeds the checkout's file timestamps, so a fresh clone regenerates
// byte-different data and "regenerate then git diff" cannot be used as a drift
// check (scripts/verify-codegen.sh relies on exactly that).
//
//go:generate sh -c "rm -f statik.go && cd ../tpl && statik -m -f -src . -dest .. -p tplgen"
