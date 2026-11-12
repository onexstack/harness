// Package templatecheck holds tests that exercise the project generator's
// text/template rendering in a build with obfuscated identifiers (garble).
//
// It is a separate package on purpose. Run through `garble test`, the test
// binary of the create package itself would pull in testify, whose go-spew
// bypass panics on Go 1.27 once garble renames reflect.Value's fields. This
// package imports only production code, so garble can build and run it.
package templatecheck
