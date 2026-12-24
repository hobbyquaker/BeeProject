package llm

import "strings"

// PricesDate is when the price table below was taken from Anthropic's list prices
// (https://platform.claude.com/docs/en/about-claude/pricing). A cost computed from it is shown
// as "about": prices change, and a model not in the table has none.
const PricesDate = "2026-12-23"

// price is per million tokens in US dollars: input, output, cache read; a cache write (5
// minutes) is 1.25 times the input.
type price struct{ in, out, read float64 }

// Claude Haiku 5.5 costs five times as much for a prompt over 100,000 tokens; the table has the
// price below that, one more reason for "about".
var anthropicPrices = map[string]price{
	"claude-fable-5-2":  {8, 40, 0.20},
	"claude-fable-5-1":  {10, 50, 0.25},
	"claude-fable-5":    {10, 50, 1.00},
	"claude-opus-5-6":   {4, 20, 0.20},
	"claude-opus-5-5":   {4, 20, 0.20},
	"claude-opus-5":     {5, 25, 0.50},
	"claude-opus-4-8":   {5, 25, 0.50},
	"claude-opus-4-7":   {5, 25, 0.50},
	"claude-opus-4-6":   {5, 25, 0.50},
	"claude-sonnet-5-6": {2, 10, 0.10},
	"claude-sonnet-5-5": {2, 10, 0.10},
	"claude-sonnet-5":   {2, 10, 0.20},
	"claude-sonnet-4-6": {3, 15, 0.30},
	"claude-haiku-5-5":  {0.10, 0.50, 0.01},
	"claude-haiku-4-5":  {1, 5, 0.10},
}

// anthropicSearchPrice is what one web search costs on top of its tokens ($10 per 1,000); a page
// read costs nothing beyond its tokens.
const anthropicSearchPrice = 0.01

// Cost answers what a usage cost: the provider's own figure when it gave one (exact), else for
// Anthropic's models from the table (approx true), else nil.
func Cost(kind, model string, u Usage) (cost *float64, approx bool) {
	if u.Cost != nil {
		return u.Cost, false
	}
	if kind != KindAnthropic {
		return nil, false
	}
	p, ok := anthropicPrices[strings.TrimSpace(model)]
	if !ok {
		return nil, false
	}
	c := (float64(u.Input)*p.in + float64(u.Output)*p.out + float64(u.CacheRead)*p.read + float64(u.CacheWrite)*p.in*1.25) / 1e6
	c += float64(u.WebSearches) * anthropicSearchPrice
	return &c, true
}

// ContextCap answers how much context a conversation with a model should carry at most before
// its older part is set aside, where the model gives a reason to stay below the general bound
// (0: none known). Claude Haiku 5.5 costs five times as much for a prompt over 100,000 tokens;
// Claude Haiku 4.5 has a window of 200,000 tokens. Every other current Claude model takes
// 1,000,000 tokens at one price. For other providers the window is not known here: a request
// that is too long is refused by the provider, and TooLong says so.
func ContextCap(kind, model string) int {
	if kind != KindAnthropic {
		return 0
	}
	switch m := strings.TrimSpace(model); {
	case strings.HasPrefix(m, "claude-haiku-5-5"):
		return 90_000
	case strings.HasPrefix(m, "claude-haiku-4-5"):
		return 120_000
	}
	return 0
}

// ContextCost answers what it costs to send a context of so many tokens once more:
// read from the provider's cache, and after the cache has run out (written anew). ok false when
// the model has no price here.
func ContextCost(kind, model string, tokens int) (warm, cold float64, ok bool) {
	if kind != KindAnthropic {
		return 0, 0, false
	}
	p, ok := anthropicPrices[strings.TrimSpace(model)]
	if !ok {
		return 0, 0, false
	}
	return float64(tokens) * p.read / 1e6, float64(tokens) * p.in * 1.25 / 1e6, true
}
