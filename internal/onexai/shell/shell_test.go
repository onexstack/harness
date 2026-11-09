package shell

import (
	"testing"
)

func TestCompletionArgsFromInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "empty input",
			input: "",
			want:  []string{""},
		},
		{
			name:  "whitespace only",
			input: "   ",
			want:  []string{""},
		},
		{
			name:  "single token",
			input: "create",
			want:  []string{"create"},
		},
		{
			name:  "single token with trailing space",
			input: "create ",
			want:  []string{"create", ""},
		},
		{
			name:  "multiple tokens",
			input: "create webserver",
			want:  []string{"create", "webserver"},
		},
		{
			name:  "multiple tokens with trailing space",
			input: "create webserver ",
			want:  []string{"create", "webserver", ""},
		},
		{
			name:  "partial prefix match",
			input: "create we",
			want:  []string{"create", "we"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := completionArgsFromInput(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("completionArgsFromInput(%q) = %v (len=%d), want %v (len=%d)",
					tt.input, got, len(got), tt.want, len(tt.want))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("arg[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestParseCompletionOutput(t *testing.T) {
	output := "create\tCreate projects\nsemver\tSemantic versioning\nconvention\tShow conventions\n:4\n"
	items := parseCompletionOutput(output)
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	if items[0].Choice != "create" || items[0].Description != "Create projects" {
		t.Errorf("bad first item: %+v", items[0])
	}
}

func TestParseCompletionOutput_SkipsDirectives(t *testing.T) {
	output := "webserver\tCreate REST API\n:4\nmcpserver\tCreate MCP server\n:0\n"
	items := parseCompletionOutput(output)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
}

func TestParseCompletionOutput_Empty(t *testing.T) {
	items := parseCompletionOutput("\n\n:4\n")
	if len(items) != 0 {
		t.Errorf("expected 0 items, got %d", len(items))
	}
}

func TestParseCompletionOutput_NoDescription(t *testing.T) {
	items := parseCompletionOutput("foo\nbar\nbaz\n")
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	if items[0].Description != "" {
		t.Errorf("expected no description, got %q", items[0].Description)
	}
}

func TestHistory_AddAndNavigate(t *testing.T) {
	h := NewHistory(100, nil)
	h.Add("cmd1")
	h.Add("cmd2")
	h.Add("cmd3")

	if s := h.Prev(); s != "cmd3" {
		t.Errorf("expected cmd3, got %q", s)
	}
	if s := h.Prev(); s != "cmd2" {
		t.Errorf("expected cmd2, got %q", s)
	}
	if s := h.Prev(); s != "cmd1" {
		t.Errorf("expected cmd1, got %q", s)
	}
	if s := h.Prev(); s != "" {
		t.Errorf("expected empty, got %q", s)
	}
}

func TestHistory_Deduplicate(t *testing.T) {
	h := NewHistory(100, nil)
	h.Add("cmd1")
	h.Add("cmd1")
	h.Add("cmd2")

	if s := h.Prev(); s != "cmd2" {
		t.Errorf("expected cmd2, got %q", s)
	}
	if s := h.Prev(); s != "cmd1" {
		t.Errorf("expected cmd1, got %q", s)
	}
	if s := h.Prev(); s != "" {
		t.Errorf("expected empty, got %q", s)
	}
}
