package standard

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"k8s.io/cli-runtime/pkg/genericiooptions"
)

func TestValidateJSON(t *testing.T) {
	var out bytes.Buffer
	ioStreams := genericiooptions.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: io.Discard}

	cmd := NewCmdValidate(nil, ioStreams)
	cmd.SetArgs([]string{"-k", "namespace", "--name", "infra-mw", "-o", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("output not valid JSON: %v\n%s", err, out.String())
	}
	if res["valid"] != true {
		t.Errorf("expected valid=true, got %v", res["valid"])
	}
}

func TestValidateInvalidJSON(t *testing.T) {
	var out bytes.Buffer
	ioStreams := genericiooptions.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: io.Discard}

	cmd := NewCmdValidate(nil, ioStreams)
	cmd.SetArgs([]string{"-k", "namespace", "--name", "Infra-MW", "-o", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var res map[string]any
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("output not valid JSON: %v\n%s", err, out.String())
	}
	if res["valid"] != false {
		t.Errorf("expected valid=false, got %v", res["valid"])
	}
	if issues, ok := res["issues"].([]any); !ok || len(issues) == 0 {
		t.Errorf("expected issues array, got %v", res["issues"])
	}
}

func TestDictCommandJSON(t *testing.T) {
	var out bytes.Buffer
	ioStreams := genericiooptions.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: io.Discard}

	cmd := NewCmdDict(nil, ioStreams)
	cmd.SetArgs([]string{"-d", "type", "-o", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var arr []map[string]any
	if err := json.Unmarshal(out.Bytes(), &arr); err != nil {
		t.Fatalf("dict output not valid JSON: %v\n%s", err, out.String())
	}
	if len(arr) == 0 {
		t.Errorf("expected resource types, got empty")
	}
}

func TestFormulaCommandJSON(t *testing.T) {
	var out bytes.Buffer
	ioStreams := genericiooptions.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: io.Discard}

	cmd := NewCmdFormula(nil, ioStreams)
	cmd.SetArgs([]string{"-k", "resource", "-o", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var arr []map[string]any
	if err := json.Unmarshal(out.Bytes(), &arr); err != nil {
		t.Fatalf("formula output not valid JSON: %v\n%s", err, out.String())
	}
	if len(arr) != 1 || arr[0]["kind"] != "resource" {
		t.Errorf("expected one resource formula, got %v", arr)
	}
}

func TestGenerateCommandJSON(t *testing.T) {
	var out bytes.Buffer
	ioStreams := genericiooptions.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: io.Discard}

	cmd := NewCmdGenerate(nil, ioStreams)
	cmd.SetArgs([]string{"-k", "resource", "--scope", "user-api", "--env", "prod", "--type", "mysql", "--seq", "01", "-o", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var arr []map[string]any
	if err := json.Unmarshal(out.Bytes(), &arr); err != nil {
		t.Fatalf("generate output not valid JSON: %v\n%s", err, out.String())
	}
	if len(arr) != 1 || arr[0]["name"] != "user-api-prod-mysql-01" {
		t.Errorf("expected user-api-prod-mysql-01, got %v", arr)
	}
}
