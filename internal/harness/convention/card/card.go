// Package card loads the compact, machine-checkable form of a convention
// document.
//
// A card is what an AI coding client receives from every `harness convention`
// tool. The long-form document stays in the binary and in the console; the card
// carries the part a model needs while it writes code — one statement per rule,
// an anti-pattern where prose is ambiguous, and an optional checker it can run
// afterwards.
//
// The size bound is load-bearing. A card exists to be smaller than the document
// it replaces; a card that grew to document size would be the same leak with an
// extra build step. Render refuses to produce one over MaxBytes.
package card

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"code.feizaonet.com/ai/harness/internal/harness/tpl"
)

// MaxBytes is the ceiling for a rendered card. Four kilobytes is roughly a
// thousand tokens: enough for a dozen rules with examples, small enough that a
// client can load several cards without crowding out the code.
const MaxBytes = 4096

// Card is the YAML form stored under knowledgebase/conventions/cards/.
type Card struct {
	Use     string `yaml:"use"`
	Title   string `yaml:"title"`
	Short   string `yaml:"short"`
	Doc     string `yaml:"doc,omitempty"`
	DocHash string `yaml:"doc_sha256,omitempty"`
	Rules   []Rule `yaml:"rules"`
}

// Rule is one statement a model can follow and, where possible, a checker can
// verify.
type Rule struct {
	ID          string `yaml:"id"`
	Level       string `yaml:"level"` // mandatory | recommended | reference
	Statement   string `yaml:"statement"`
	AntiPattern string `yaml:"anti_pattern,omitempty"`
	Check       *Check `yaml:"check,omitempty"`
}

// Check names a deterministic check. Kind decides which engine evaluates it;
// Rule selects a built-in and Pattern is used by the regexp engine.
type Check struct {
	Kind    string `yaml:"kind"` // go_ast | regexp
	Rule    string `yaml:"rule,omitempty"`
	Pattern string `yaml:"pattern,omitempty"`
	Message string `yaml:"message,omitempty"`
}

// Level values in the order they are rendered.
const (
	LevelMandatory   = "mandatory"
	LevelRecommended = "recommended"
	LevelReference   = "reference"
)

var levelOrder = map[string]int{
	LevelMandatory:   0,
	LevelRecommended: 1,
	LevelReference:   2,
}

// cardsRoot is where the YAML cards live inside the embedded tree. It sits
// beside the markdown documents so one `go generate` embeds both.
const cardsRoot = "/knowledgebase/conventions/cards"

// Load returns the card for a convention subcommand name.
func Load(use string) (Card, error) {
	data, err := tpl.ReadFile(cardsRoot + "/" + use + ".yaml")
	if err != nil {
		return Card{}, fmt.Errorf("convention card %q not found: %w", use, err)
	}
	var c Card
	if err := yaml.Unmarshal(data, &c); err != nil {
		return Card{}, fmt.Errorf("convention card %q is invalid: %w", use, err)
	}
	if c.Use == "" {
		c.Use = use
	}
	return c, nil
}

// LoadAll returns every card, sorted by subcommand name. A malformed card is
// skipped rather than failing the whole set: the catalog is best-effort, and
// one bad file must not take the other checks down with it.
func LoadAll() ([]Card, error) {
	var out []Card
	err := tpl.WalkDir(cardsRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		data, rerr := tpl.ReadFile(path)
		if rerr != nil {
			return nil
		}
		var c Card
		if yerr := yaml.Unmarshal(data, &c); yerr != nil || c.Use == "" {
			return nil
		}
		out = append(out, c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Use < out[j].Use })
	return out, nil
}

// Render returns the markdown a client receives. The output is deliberately
// plain: headings, one line per rule, and a fenced anti-pattern. Anything that
// does not help a model write or check code is left in the document.
func Render(c Card) (string, error) {
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(c.Title)
	b.WriteString(" (`")
	b.WriteString(c.Use)
	b.WriteString("`)\n\n")
	if c.Short != "" {
		b.WriteString(c.Short)
		b.WriteString("\n\n")
	}

	rules := append([]Rule(nil), c.Rules...)
	sort.SliceStable(rules, func(i, j int) bool {
		return levelOrder[rules[i].Level] < levelOrder[rules[j].Level]
	})

	if len(rules) == 0 {
		// Five documents are reference material rather than rule lists; a card
		// that invented rules from their headings would be worse than saying so.
		b.WriteString("No condensed rules are available for this convention yet. ")
		b.WriteString("Read the full document in the OneX console; the machine-checkable ")
		b.WriteString("part is still available through `harness convention check`.\n")
		if b.Len() > MaxBytes {
			return "", fmt.Errorf("convention card %q renders to %d bytes, over the %d-byte limit", c.Use, b.Len(), MaxBytes)
		}
		return b.String(), nil
	}

	for _, level := range []string{LevelMandatory, LevelRecommended, LevelReference} {
		var group []Rule
		for _, r := range rules {
			if r.Level == level {
				group = append(group, r)
			}
		}
		if len(group) == 0 {
			continue
		}
		b.WriteString("## ")
		b.WriteString(strings.ToUpper(level[:1]))
		b.WriteString(level[1:])
		b.WriteString("\n\n")
		for _, r := range group {
			b.WriteString("- [")
			b.WriteString(r.ID)
			b.WriteString("] ")
			b.WriteString(r.Statement)
			b.WriteString("\n")
			if r.AntiPattern != "" {
				b.WriteString("  - anti-pattern: `")
				b.WriteString(strings.ReplaceAll(r.AntiPattern, "`", "'"))
				b.WriteString("`\n")
			}
			if r.Check != nil {
				b.WriteString("  - check: `")
				b.WriteString(r.Check.Kind)
				if r.Check.Rule != "" {
					b.WriteString(":")
					b.WriteString(r.Check.Rule)
				}
				b.WriteString("`\n")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("Run `harness convention check <paths>` after writing code.\n")

	if b.Len() > MaxBytes {
		return "", fmt.Errorf("convention card %q renders to %d bytes, over the %d-byte limit", c.Use, b.Len(), MaxBytes)
	}
	return b.String(), nil
}
