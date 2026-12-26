package card

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEveryCardRendersUnderTheLimit is the load-bearing test for the size
// promise. A card exists to be smaller than the document it replaces; one that
// grew past MaxBytes would be the same leak with an extra build step.
func TestEveryCardRendersUnderTheLimit(t *testing.T) {
	cards, err := LoadAll()
	require.NoError(t, err)
	require.NotEmpty(t, cards, "no cards were embedded; did `go generate ./internal/harness/tplgen/...` run?")

	for _, c := range cards {
		out, rerr := Render(c)
		require.NoError(t, rerr, "card %q", c.Use)
		assert.LessOrEqual(t, len(out), MaxBytes, "card %q", c.Use)
	}
}

// TestTheErrorReturnCardCarriesItsChecks pins the one card a client will use
// first: it must keep the two machine-checkable rules that make `convention
// check` useful.
func TestTheErrorReturnCardCarriesItsChecks(t *testing.T) {
	c, err := Load("error-return")
	require.NoError(t, err)

	var kinds []string
	for _, r := range c.Rules {
		if r.Check != nil {
			kinds = append(kinds, r.Check.Rule)
		}
	}
	assert.Contains(t, kinds, "error-wrap")
	assert.Contains(t, kinds, "no-panic")

	out, err := Render(c)
	require.NoError(t, err)
	assert.Contains(t, out, "Run `harness convention check <paths>`")
}

// TestTheCodeQualityCardCarriesItsChecks keeps the consolidated rule set from
// silently losing its machine-checkable half: a YAML typo would make LoadAll
// skip the card, and convention check would report nothing.
func TestTheCodeQualityCardCarriesItsChecks(t *testing.T) {
	c, err := Load("code-quality")
	require.NoError(t, err)

	var kinds []string
	for _, r := range c.Rules {
		if r.Check != nil {
			kinds = append(kinds, r.Check.Rule)
		}
	}
	assert.Contains(t, kinds, "ptr-if-deref")
	assert.Contains(t, kinds, "trimspace-empty")
}

// TestAnEmptyCardSaysSoRatherThanInventingRules keeps the five reference-style
// documents honest: a card with no extractable rules must not fabricate a
// heading list that reads like guidance.
func TestAnEmptyCardSaysSoRatherThanInventingRules(t *testing.T) {
	out, err := Render(Card{Use: "x", Title: "X", Short: "s"})
	require.NoError(t, err)
	assert.True(t, strings.Contains(out, "No condensed rules"))
}
