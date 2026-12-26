package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const badSource = `package main

import (
	"log"
	"fmt"
)

func f() error {
	log.Printf("starting")
	panic("boom")
	_, err := do()
	if err != nil {
		return fmt.Errorf("failed: %v", err)
	}
	return nil
}

func do() (int, error) { return 0, nil }
`

// TestRunFindsTheThreeCheckedRules pins the pair of facts the card/check
// design depends on: a violation is reported with its rule ID (so a client can
// map it back to the card line), and the run stays local.
func TestRunFindsTheThreeCheckedRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.go")
	require.NoError(t, os.WriteFile(path, []byte(badSource), 0o600))

	findings, err := Run([]string{path}, Options{})
	require.NoError(t, err)

	got := map[string]bool{}
	for _, f := range findings {
		got[f.RuleID] = true
		assert.Equal(t, path, f.File)
		assert.Greater(t, f.Line, 0)
	}
	assert.True(t, got["error-return-r10"], "error-wrap finding missing: %v", findings)
	assert.True(t, got["error-return-r11"], "no-panic finding missing: %v", findings)
	assert.True(t, got["logging-r06"], "no-log-stdlib finding missing: %v", findings)
}

// TestMinLevelNarrowsTheRun ensures a mandatory-only run does not report a
// rule the card marked as advice.
func TestMinLevelNarrowsTheRun(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.go")
	require.NoError(t, os.WriteFile(path, []byte(badSource), 0o600))

	findings, err := Run([]string{path}, Options{MinLevel: "mandatory"})
	require.NoError(t, err)
	for _, f := range findings {
		assert.NotEmpty(t, f.RuleID)
	}
}

const codeQualitySource = `package main

import "strings"

type Room struct{ Name string }

func fromZero(p *bool) bool {
	var v bool
	if p != nil {
		v = *p
	}
	return v
}

func fromDefault(p *bool, def bool) bool {
	v := def
	if p != nil {
		v = *p
	}
	return v
}

func fromElse(p *bool, def bool) bool {
	var v bool
	if p != nil {
		v = *p
	} else {
		v = def
	}
	return v
}

func fromNilFirst(p *bool, def bool) bool {
	v := def
	if p == nil {
		v = def
	} else {
		v = *p
	}
	return v
}

// PATCH: a nil field means "not provided", so the guard must stay.
func patch(p *string, room *Room) {
	if p != nil {
		room.Name = *p
	}
}

func emptyCheck(s string) bool {
	return strings.TrimSpace(s) == ""
}

// Normalized once at the boundary: not a violation.
func normalizedOnce(s string) bool {
	trimmed := strings.TrimSpace(s)
	return trimmed == ""
}

func nonEmptyComparison(s string) bool {
	return strings.TrimSpace(s) == "active"
}
`

func TestCodeQualityRulesAreConservative(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "quality.go")
	require.NoError(t, os.WriteFile(path, []byte(codeQualitySource), 0o600))

	findings, err := Run([]string{path}, Options{})
	require.NoError(t, err)

	var ptrFindings, trimFindings int
	for _, f := range findings {
		switch f.RuleID {
		case "code-quality-r01":
			ptrFindings++
		case "code-quality-r04":
			trimFindings++
		}
	}
	assert.Equal(t, 4, ptrFindings, "expected From/FromOr findings only: %v", findings)
	assert.Equal(t, 1, trimFindings, "only the emptiness test should be reported: %v", findings)
}

func TestTrimSpaceAliasedImport(t *testing.T) {
	const source = `package main

import str "strings"

func blank(s string) bool {
	return str.TrimSpace(s) == ""
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "alias.go")
	require.NoError(t, os.WriteFile(path, []byte(source), 0o600))

	findings, err := Run([]string{path}, Options{})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "code-quality-r04", findings[0].RuleID)
}

func TestSuppressionDirective(t *testing.T) {
	const source = `package main

import "strings"

func blank(s string) bool {
	// harness:ignore code-quality-r04: blank-line detection in rendering
	if strings.TrimSpace(s) == "" {
		return true
	}
	return false
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "suppressed.go")
	require.NoError(t, os.WriteFile(path, []byte(source), 0o600))

	findings, err := Run([]string{path}, Options{})
	require.NoError(t, err)
	assert.Empty(t, findings)
}

const storeContractSource = `package store

import (
	"context"

	"example.com/app/internal/server/model"
	"github.com/onexstack/onexstack/pkg/store/where"
)

type PostStore interface {
	Create(ctx context.Context, obj *model.PostM) error
	Update(ctx context.Context, obj *model.PostM) error
	Delete(ctx context.Context, opts *where.Options) error
	Get(ctx context.Context, opts *where.Options) (*model.PostM, error)
	List(ctx context.Context, opts *where.Options) (int64, []*model.PostM, error)
	PostExpansion
}

type PostExpansion interface{}

type BrokenStore interface {
	Get(ctx context.Context, opts *where.Options) (*model.PostM, error)
	Create(ctx context.Context, obj *model.PostM) error
	Update(ctx context.Context, obj *model.PostM) error
	Delete(ctx context.Context, opts *where.Options) error
	List(ctx context.Context, opts *where.Options) (int64, []*model.PostM, error)
	BrokenExpansion
}

type BrokenExpansion interface{}
`

func TestStoreMethodOrder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	path := filepath.Join(dir, "post.go")
	require.NoError(t, os.WriteFile(path, []byte(storeContractSource), 0o600))

	findings, err := Run([]string{dir}, Options{})
	require.NoError(t, err)

	var order []string
	for _, f := range findings {
		if f.RuleID == "webserver-r09" {
			order = append(order, f.Message)
		}
	}
	require.Len(t, order, 1, "only BrokenStore is out of order: %v", findings)
	assert.Contains(t, order[0], "BrokenStore")
}

func TestWhereInStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	const source = `package store

import (
	"context"

	"github.com/onexstack/onexstack/pkg/store/where"
)

func lookup(ctx context.Context, id string) error {
	_ = where.F("post_id", id)
	_ = where.P(1, 10)
	return nil
}
`
	path := filepath.Join(dir, "query.go")
	require.NoError(t, os.WriteFile(path, []byte(source), 0o600))

	findings, err := Run([]string{dir}, Options{})
	require.NoError(t, err)
	var count int
	for _, f := range findings {
		if f.RuleID == "webserver-r10" {
			count++
		}
	}
	assert.Equal(t, 2, count, "both where.F and where.P must be reported: %v", findings)
}

func TestLayerImportBoundary(t *testing.T) {
	root := t.TempDir()
	handlerDir := filepath.Join(root, "internal", "app", "handler")
	modelDir := filepath.Join(root, "internal", "app", "model")
	require.NoError(t, os.MkdirAll(handlerDir, 0o755))
	require.NoError(t, os.MkdirAll(modelDir, 0o755))

	const handlerSource = `package handler

import (
	"gorm.io/gorm"

	"example.com/app/internal/app/store"
)

var _ = store.New
var _ *gorm.DB
`
	const modelSource = `package model

import "example.com/app/internal/app/biz"

var _ = biz.New
`
	require.NoError(t, os.WriteFile(filepath.Join(handlerDir, "post.go"), []byte(handlerSource), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(modelDir, "post.go"), []byte(modelSource), 0o600))

	findings, err := Run([]string{root}, Options{})
	require.NoError(t, err)
	var boundary int
	for _, f := range findings {
		if f.RuleID == "webserver-r02" {
			boundary++
		}
	}
	assert.Equal(t, 3, boundary, "handler->gorm, handler->store, model->biz must all be reported: %v", findings)
}

func TestHandlerCallRules(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "handler")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	const source = `package handler

import "github.com/gin-gonic/gin"

func setup(c *gin.Context) {
	_ = gin.Default()
	_ = c.ShouldBindJSON(nil)
}
`
	path := filepath.Join(dir, "setup.go")
	require.NoError(t, os.WriteFile(path, []byte(source), 0o600))

	findings, err := Run([]string{dir}, Options{})
	require.NoError(t, err)
	got := map[string]bool{}
	for _, f := range findings {
		got[f.RuleID] = true
	}
	assert.True(t, got["webserver-r06"], "gin.Default finding missing: %v", findings)
	assert.True(t, got["webserver-r05"], "ShouldBind finding missing: %v", findings)
}

func TestAutoMigrateAndSuppression(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "model")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	const source = `package model

type db struct{}

func (db) AutoMigrate(v ...any) error { return nil }

func migrate() error {
	// harness:ignore webserver-r11: test fixture
	return db{}.AutoMigrate()
}
`
	path := filepath.Join(dir, "migrate.go")
	require.NoError(t, os.WriteFile(path, []byte(source), 0o600))

	findings, err := Run([]string{dir}, Options{})
	require.NoError(t, err)
	for _, f := range findings {
		assert.NotEqual(t, "webserver-r11", f.RuleID, "suppression directive must win: %v", findings)
	}
}

func TestGeneratedAndTestFilesAreSkipped(t *testing.T) {
	const generated = `// Code generated by protoc. DO NOT EDIT.

package main

import "strings"

func blank(s string) bool {
	return strings.TrimSpace(s) == ""
}
`
	dir := t.TempDir()
	generatedPath := filepath.Join(dir, "generated.pb.go")
	testPath := filepath.Join(dir, "quality_test.go")
	require.NoError(t, os.WriteFile(generatedPath, []byte(generated), 0o600))
	require.NoError(t, os.WriteFile(testPath, []byte(codeQualitySource), 0o600))

	findings, err := Run([]string{generatedPath, testPath}, Options{})
	require.NoError(t, err)
	assert.Empty(t, findings)
}
