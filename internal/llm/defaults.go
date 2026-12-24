package llm

import "slices"

// Everything about the providers that moves with time is in this file and in prices.go: the
// addresses, the model a new provider starts with, the efforts. A later update changes these
// tables and nothing else; an admin changes the model of a provider in the settings.
//
// DefaultsDate is when the table was last checked against the providers' documentation:
//   - Anthropic, https://platform.claude.com/docs/en/about-claude/models/overview: "If you're
//     unsure which model to use, start with Claude Opus 5.6 for most workloads"; Claude Fable 5.2
//     (claude-fable-5-2) is the more capable and twice as expensive one "for demanding reasoning
//     and long-horizon agentic work".
//   - OpenAI, https://developers.openai.com/api/docs/models: GPT-6.3 Astra is the model to start
//     with.
//   - OpenRouter, https://openrouter.ai/anthropic: the slug of the same Claude model.
const DefaultsDate = "2026-12-23"

// KindInfo is what the layer knows of a kind of provider.
type KindInfo struct {
	Kind string `json:"kind"`
	// Base is the kind's address ("" for openai-compatible: the admin's).
	Base string `json:"base_url"`
	// Model is the model of a provider that names none ("" for openai-compatible).
	Model string `json:"model"`
	// NeedsKey says the kind cannot be asked without a key; NeedsBase that it needs an address.
	NeedsKey  bool `json:"needs_key"`
	NeedsBase bool `json:"needs_base_url"`
	// Effort says the kind takes an effort (for openrouter: with the models that reason).
	Effort bool `json:"effort"`
}

// kinds is the table, in the order the page offers the kinds.
var kinds = []KindInfo{
	{Kind: KindAnthropic, Base: "https://api.anthropic.com", Model: "claude-opus-5-6", NeedsKey: true, Effort: true},
	{Kind: KindOpenAI, Base: "https://api.openai.com/v1", Model: "gpt-6.3-astra", NeedsKey: true, Effort: true},
	{Kind: KindOpenRouter, Base: "https://openrouter.ai/api/v1", Model: "anthropic/claude-opus-5.6", NeedsKey: true, Effort: true},
	{Kind: KindCompatible, NeedsBase: true},
}

// Kinds lists the kinds of provider, in the order the page offers them.
var Kinds = func() []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k.Kind
	}
	return out
}()

// KindInfos answers a copy of the table.
func KindInfos() []KindInfo { return slices.Clone(kinds) }

// InfoOf answers a kind's row; ok false for an unknown kind.
func InfoOf(kind string) (KindInfo, bool) {
	for _, k := range kinds {
		if k.Kind == kind {
			return k, true
		}
	}
	return KindInfo{}, false
}

// DefaultBase answers a kind's base URL ("" for openai-compatible: the admin's).
func DefaultBase(kind string) string {
	k, _ := InfoOf(kind)
	return k.Base
}

// DefaultModel answers a kind's model when the admin picked none.
func DefaultModel(kind string) string {
	k, _ := InfoOf(kind)
	return k.Model
}

// Efforts are the depths a model is asked to think at: Anthropic's output_config.effort,
// OpenAI's reasoning_effort, OpenRouter's reasoning.effort. DefaultEffort is the one used when
// none is set, sent explicitly: the models' own defaults differ (Claude Opus 5.6 medium, Claude
// Fable 5.2 high, some OpenAI models none).
var Efforts = []string{"low", "medium", "high", "xhigh", "max"}

// DefaultEffort is the effort when none is set.
const DefaultEffort = "medium"
