package convention

import (
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/tpl"
)

func TestCatalogIsSortedAndComplete(t *testing.T) {
	cs := Catalog()
	if len(cs) == 0 {
		t.Fatal("empty catalog")
	}

	for i := 1; i < len(cs); i++ {
		if cs[i-1].Use >= cs[i].Use {
			t.Errorf("catalog not sorted: %q >= %q", cs[i-1].Use, cs[i].Use)
		}
	}

	for _, c := range cs {
		if c.Use == "" || c.Title == "" || c.Short == "" {
			t.Errorf("entry missing metadata: %+v", c)
		}
		if c.Group == "" {
			t.Errorf("entry missing group: %q", c.Use)
		}
		if !strings.HasSuffix(c.DocPath, ".md") {
			t.Errorf("bad doc path for %s: %q", c.Use, c.DocPath)
		}
	}
}

// TestCatalogExcludesOrphans ensures legacy markdown files without frontmatter
// (e.g. coding/code-commit.md, devops/version.md) do not leak into the catalog.
func TestCatalogExcludesOrphans(t *testing.T) {
	seen := make(map[string]bool)
	for _, c := range Catalog() {
		seen[c.Use] = true
	}
	// coding/code-commit.md is a legacy doc with no frontmatter; its would-be
	// use-name "code-commit" must not appear.
	if seen["code-commit"] {
		t.Errorf("orphan coding/code-commit.md leaked into catalog")
	}
	if !seen["coding"] {
		t.Errorf("expected 'coding' in catalog")
	}
	// devops/version.md is an orphan, but "version" is also a legitimate
	// convention (from ops/versioning-convention.md), so we only assert the
	// orphan's doc path is absent.
	for _, c := range Catalog() {
		if c.DocPath == "devops/version.md" {
			t.Errorf("orphan devops/version.md leaked into catalog")
		}
	}
}

// TestOverviewContentGenerated verifies overview is generated from Catalog(),
// not read from a static file.
func TestOverviewContentGenerated(t *testing.T) {
	content := OverviewContent()
	if !strings.Contains(content, "harness convention coding") {
		t.Errorf("overview missing coding command")
	}
	if !strings.Contains(content, "强制") || !strings.Contains(content, "Mandatory") {
		t.Errorf("overview missing level labels")
	}
	if !strings.Contains(content, "Coding Standards") {
		t.Errorf("overview missing category grouping")
	}
	// The exact MCP tool name must be surfaced with hyphens preserved so the
	// LLM does not reconstruct the tool name (e.g. `error_return`) from Title.
	if !strings.Contains(content, "`convention_error-return`") {
		t.Errorf("overview missing exact MCP tool name `convention_error-return`")
	}
	if strings.Contains(content, "convention_error_return") {
		t.Errorf("overview leaked an underscore tool name `convention_error_return`")
	}
}

// TestParseConventionMarkdownStripsFrontmatter verifies the catalog parser
// returns only the body, with the YAML frontmatter removed.
func TestParseConventionMarkdownStripsFrontmatter(t *testing.T) {
	data, err := tpl.ReadFile(conventionsRoot + "/coding/concurrency.md")
	if err != nil {
		t.Fatal(err)
	}
	fm, body, ok, err := parseConventionMarkdown(data)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || fm.Use != "concurrency" {
		t.Fatalf("frontmatter not parsed: ok=%v use=%q", ok, fm.Use)
	}
	if strings.Contains(body, "use: concurrency") || strings.Contains(body, "group: Coding Standards") {
		t.Errorf("frontmatter not stripped")
	}
	if !strings.HasPrefix(body, "The specification documents") {
		t.Errorf("body does not start with original content: %q", body[:60])
	}
	if !strings.Contains(body, "Go Concurrency Conventions") {
		t.Errorf("body missing title")
	}
}

// TestRoutingTableGrouped verifies RoutingTable groups by category (not level)
// and lists commands.
func TestRoutingTableGrouped(t *testing.T) {
	rt := RoutingTable()
	if !strings.Contains(rt, "### Coding Standards") {
		t.Errorf("routing table missing Coding Standards group")
	}
	if !strings.Contains(rt, "### API & Error Handling") {
		t.Errorf("routing table missing API & Error Handling group")
	}
	if !strings.Contains(rt, "harness convention error-return") {
		t.Errorf("routing table missing error-return command")
	}
	// The exact MCP tool name (hyphens preserved) must be present so the LLM
	// does not rewrite it to an underscore-heavy name from the Title.
	if !strings.Contains(rt, "`convention_error-return`") {
		t.Errorf("routing table missing exact MCP tool name `convention_error-return`")
	}
	if strings.Contains(rt, "convention_error_return") {
		t.Errorf("routing table leaked an underscore tool name `convention_error_return`")
	}
	// Levels must not be used as a grouping dimension.
	if strings.Contains(rt, "### ⚠️ Mandatory") {
		t.Errorf("routing table incorrectly groups by Mandatory level")
	}
}
