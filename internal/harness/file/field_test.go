package file

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleModel = `package model

type PostM struct {
	ID int64 ` + "`gorm:\"column:id;primaryKey;autoIncrement:true\" json:\"id\"`" + `
	PostID string ` + "`gorm:\"column:post_id\" json:\"post_id\"`" + `
}
`

func TestAddStructFieldsAddsMissingOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "post.gen.go")
	if err := os.WriteFile(path, []byte(sampleModel), 0o644); err != nil {
		t.Fatal(err)
	}

	fm := NewFileManager(dir, false)
	err := fm.AddStructFields(path, "PostM", []FieldSpec{
		{Name: "PostID", GoType: "string", GormTag: "column:post_id", JSONName: "post_id"},
		{Name: "Title", GoType: "string", GormTag: "column:title;type:varchar(255)", JSONName: "title"},
		{Name: "Views", GoType: "int64", GormTag: "column:views;type:bigint", JSONName: "views"},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := string(got)

	// PostID already exists and must not be duplicated.
	if strings.Count(src, "PostID") != 1 {
		t.Fatalf("PostID duplicated:\n%s", src)
	}
	for _, want := range []string{"Title", "Views", "column:title", "column:views", "type:varchar(255)", "type:bigint"} {
		if !strings.Contains(src, want) {
			t.Fatalf("expected %q in output:\n%s", want, src)
		}
	}
}

func TestAddStructFieldsNoopWhenAllExist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "post.gen.go")
	if err := os.WriteFile(path, []byte(sampleModel), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	fm := NewFileManager(dir, false)
	err := fm.AddStructFields(path, "PostM", []FieldSpec{
		{Name: "PostID", GoType: "string", GormTag: "column:post_id", JSONName: "post_id"},
	})
	if err != nil {
		t.Fatal(err)
	}

	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatalf("file changed despite no new fields:\n%s", after)
	}
}

func TestAddStructFieldsMissingStruct(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "post.gen.go")
	if err := os.WriteFile(path, []byte("package model\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	fm := NewFileManager(dir, false)
	if err := fm.AddStructFields(path, "PostM", []FieldSpec{{Name: "Title", GoType: "string"}}); err == nil {
		t.Fatal("AddStructFields() for a missing struct should error")
	}
}
