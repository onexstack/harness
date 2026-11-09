package spec

import (
	"testing"

	"github.com/onexstack/onexstack/pkg/ptr"
)

func TestMapOpenAPIType(t *testing.T) {
	tests := []struct {
		name   string
		typ    string
		format string
		want   FieldType
	}{
		{"string default", "string", "", FieldType{Go: "string", Proto: "string", GORM: "text"}},
		{"date-time", "string", "date-time", FieldType{Go: "time.Time", Proto: "google.protobuf.Timestamp", GORM: "datetime"}},
		{"date", "string", "date", FieldType{Go: "string", Proto: "string", GORM: "date"}},
		{"byte", "string", "byte", FieldType{Go: "[]byte", Proto: "bytes", GORM: "blob"}},
		{"uuid", "string", "uuid", FieldType{Go: "string", Proto: "string", GORM: "char(36)"}},
		{"email", "string", "email", FieldType{Go: "string", Proto: "string", GORM: "varchar(255)"}},
		{"int32", "integer", "int32", FieldType{Go: "int32", Proto: "int32", GORM: "int"}},
		{"int64", "integer", "int64", FieldType{Go: "int64", Proto: "int64", GORM: "bigint"}},
		{"integer default", "integer", "", FieldType{Go: "int64", Proto: "int64", GORM: "bigint"}},
		{"float", "number", "float", FieldType{Go: "float32", Proto: "float", GORM: "float"}},
		{"double", "number", "double", FieldType{Go: "float64", Proto: "double", GORM: "double"}},
		{"number default", "number", "", FieldType{Go: "float64", Proto: "double", GORM: "double"}},
		{"boolean", "boolean", "", FieldType{Go: "bool", Proto: "bool", GORM: "boolean"}},
		{"unknown", "wat", "", FieldType{Go: "string", Proto: "string", GORM: "text"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MapOpenAPIType(tt.typ, tt.format); got != tt.want {
				t.Errorf("MapOpenAPIType(%q, %q) = %+v, want %+v", tt.typ, tt.format, got, tt.want)
			}
		})
	}
}

func TestSpecFieldTypeRendering(t *testing.T) {
	tests := []struct {
		name      string
		field     *SpecField
		wantGo    string
		wantProto string
		wantTag   string
	}{
		{
			name:      "scalar string",
			field:     &SpecField{Name: "Name", JSONName: "name", ColumnName: "name", Type: FieldType{Go: "string", Proto: "string", GORM: "varchar(255)"}, Required: true, MaxLength: ptr.To(int64(255))},
			wantGo:    "string",
			wantProto: "string",
			wantTag:   "column:name;type:varchar(255);not null",
		},
		{
			name:      "array of int64",
			field:     &SpecField{Name: "Tags", JSONName: "tags", ColumnName: "tags", Type: FieldType{Go: "int64", Proto: "int64", GORM: "json"}, IsArray: true},
			wantGo:    "[]int64",
			wantProto: "repeated int64",
			wantTag:   "column:tags;type:json;serializer:json",
		},
		{
			name:      "map of string",
			field:     &SpecField{Name: "Meta", JSONName: "meta", ColumnName: "meta", Type: FieldType{Go: "string", Proto: "string", GORM: "json"}, IsMap: true},
			wantGo:    "map[string]string",
			wantProto: "map<string, string>",
			wantTag:   "column:meta;type:json;serializer:json",
		},
		{
			name:      "time",
			field:     &SpecField{Name: "CreatedAt", JSONName: "createdAt", ColumnName: "created_at", Type: FieldType{Go: "time.Time", Proto: "google.protobuf.Timestamp", GORM: "datetime"}, Required: true},
			wantGo:    "time.Time",
			wantProto: "google.protobuf.Timestamp",
			wantTag:   "column:created_at;type:datetime;not null",
		},
		{
			name:      "comment and default sanitized",
			field:     &SpecField{Name: "Note", JSONName: "note", ColumnName: "note", Type: FieldType{Go: "string", Proto: "string", GORM: "text"}, Comment: "line1\nline2", HasDefault: true, Default: "0"},
			wantGo:    "string",
			wantProto: "string",
			wantTag:   "column:note;type:text;default:0;comment:line1 line2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.field.GoType(); got != tt.wantGo {
				t.Errorf("GoType() = %q, want %q", got, tt.wantGo)
			}
			if got := tt.field.ProtoType(); got != tt.wantProto {
				t.Errorf("ProtoType() = %q, want %q", got, tt.wantProto)
			}
			if got := tt.field.GormTag(); got != tt.wantTag {
				t.Errorf("GormTag() = %q, want %q", got, tt.wantTag)
			}
		})
	}
}

func TestSpecOperationParamDetect(t *testing.T) {
	op := &SpecOperation{
		Params: []*SpecParam{
			{Name: "id", In: "path"},
			{Name: "limit", In: "query"},
		},
	}
	if !op.HasPathParams() {
		t.Error("HasPathParams() = false, want true")
	}
	if !op.HasQueryParams() {
		t.Error("HasQueryParams() = false, want true")
	}
}
