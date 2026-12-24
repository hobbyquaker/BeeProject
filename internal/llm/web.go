package llm

import (
	"encoding/json"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Web research (D-32) runs through the provider's own tools, never through a client of
// BeeProject's: the server fetches nothing itself. Wired for Anthropic, whose Messages API has
// server-side web_search and web_fetch tools that sit beside our own tools in one request.
//
// Checked on 2026-12-23:
//   - Anthropic (platform.claude.com/docs, web search tool and web fetch tool): types
//     web_search_20260318 and web_fetch_20260318, no beta header, on every current model; options
//     max_uses, allowed_domains or blocked_domains (not both), citations; the calls and their
//     results arrive as server_tool_use, web_search_tool_result and web_fetch_tool_result blocks
//     that must be sent back unchanged (encrypted_content, encrypted_index); an error is a result
//     block with an error object in an answer of status 200; a long turn can end with pause_turn;
//     usage.server_tool_use counts the requests; a search costs $10 per 1,000, a fetch nothing
//     beyond its tokens.
//   - OpenAI (developers.openai.com, web search guide): in chat completions only through
//     dedicated search models, without domain filters, and "for new integrations" the Responses
//     API is recommended. It does not fit this adapter (chat completions with our tool calls).
//   - OpenRouter (openrouter.ai/docs, server tools): the openrouter:web_search tool is documented
//     with the Responses API only; how its calls appear in a streamed chat completion beside
//     function calls is not documented, and the older web plugin and ":online" are deprecated.
//     Not wired: a guess here would break the tool loop.
//
// So web research is available with providers of kind anthropic, and the settings say so.

// WebTools switches the provider's web tools on for a session.
type WebTools struct {
	// MaxUses bounds the searches of one answer (0: 5); MaxFetches the pages read (0: as many
	// as searches). The provider counts both over the whole answer, tool rounds included.
	MaxUses    int
	MaxFetches int
	// AllowedDomains or BlockedDomains, not both: "example.org" or "example.org/path".
	AllowedDomains []string
	BlockedDomains []string
	// MaxContentTokens bounds what one fetched page adds to the conversation (0:
	// DefaultPageTokens). The provider cuts a longer page; it stays in the conversation and is
	// read again with every later request, so this is what a page costs. A search result has no
	// such option.
	MaxContentTokens int
}

// DefaultPageTokens is the bound of one fetched page when none is set: about 6,000 words, more
// than a product page, a manual's chapter or an article has (the provider's figure for an average
// page is 2,500 tokens).
const DefaultPageTokens = 8000

// WebSupported says whether providers of a kind have web tools this layer can use. The address
// is asked too, for the day one kind has them only at its own.
func WebSupported(kind, base string) bool { return kind == KindAnthropic }

// Kinds of web call.
const (
	WebSearch = "search"
	WebFetch  = "fetch"
)

// WebSource is a page: a search result, a page that was read, or one an answer cites.
type WebSource struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// WebCall is one use of a web tool by the provider. It appears twice in a stream: when the
// model has written the query or the address (Done false), and when the result is there.
type WebCall struct {
	ID string `json:"id"`
	// Kind is search or fetch.
	Kind  string `json:"kind"`
	Query string `json:"query,omitempty"`
	URL   string `json:"url,omitempty"`
	// Done says the result arrived; Error is then the provider's code when the call failed
	// (max_uses_exceeded, url_not_accessible, url_not_in_prior_context, too_many_requests …).
	Done  bool   `json:"done"`
	Error string `json:"error,omitempty"`
	// Results are the pages a search found (titles and addresses, never their text), or the one
	// page a fetch read.
	Results []WebSource `json:"results,omitempty"`
}

// anthropicWebTools are the two server tools as the request declares them.
func anthropicWebTools(w *WebTools) []anthropic.ToolUnionParam {
	if w == nil {
		return nil
	}
	uses := int64(w.MaxUses)
	if uses <= 0 {
		uses = 5
	}
	fetches := int64(w.MaxFetches)
	if fetches <= 0 {
		fetches = uses
	}
	content := int64(w.MaxContentTokens)
	if content <= 0 {
		content = DefaultPageTokens
	}
	// Called directly, not from the provider's code execution ("dynamic filtering"): every
	// search and page then is a block of its own that the chat can show as one line.
	direct := []string{"direct"}
	none := anthropic.NewWebFetchURLSourceNoneParam()
	search := anthropic.WebSearchTool20260318Param{MaxUses: anthropic.Int(uses), AllowedCallers: direct}
	fetch := anthropic.WebFetchTool20260318Param{
		MaxUses: anthropic.Int(fetches), AllowedCallers: direct, MaxContentTokens: anthropic.Int(content),
		Citations: anthropic.CitationsConfigParam{Enabled: anthropic.Bool(true)},
		// Only addresses a person wrote or a search found may be fetched. What our own tools
		// answer does not count: a tool that quotes the model's input back (an error message,
		// a proposal) would let the model compose an address with private data in it.
		URLSources: anthropic.WebFetchURLSourcesParam{ClientToolResults: anthropic.WebFetchURLSourcesClientToolResultsUnionParam{OfNone: &none}},
	}
	switch {
	case len(w.AllowedDomains) > 0:
		search.AllowedDomains, fetch.AllowedDomains = w.AllowedDomains, w.AllowedDomains
	case len(w.BlockedDomains) > 0:
		search.BlockedDomains, fetch.BlockedDomains = w.BlockedDomains, w.BlockedDomains
	}
	return []anthropic.ToolUnionParam{{OfWebFetchTool20260318: &fetch}, {OfWebSearchTool20260318: &search}}
}

// webBlock is what this layer reads of a content block of an answer, in Anthropic's JSON.
type webBlock struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	Citations []struct {
		Type          string `json:"type"`
		URL           string `json:"url"`
		Title         string `json:"title"`
		DocumentTitle string `json:"document_title"`
	} `json:"citations"`
}

func webKind(tool string) string {
	switch tool {
	case "web_search":
		return WebSearch
	case "web_fetch":
		return WebFetch
	}
	return ""
}

// start reads a server_tool_use block; ok false when it is no web call.
func (b webBlock) start() (WebCall, bool) {
	if b.Type != "server_tool_use" || webKind(b.Name) == "" {
		return WebCall{}, false
	}
	var in struct {
		Query string `json:"query"`
		URL   string `json:"url"`
	}
	_ = json.Unmarshal(b.Input, &in)
	return WebCall{ID: b.ID, Kind: webKind(b.Name), Query: in.Query, URL: in.URL}, true
}

// finish reads a result block into its call; ok false when the block is no web result.
func (b webBlock) finish(c WebCall) (WebCall, bool) {
	var failed struct {
		ErrorCode string `json:"error_code"`
	}
	switch b.Type {
	case "web_search_tool_result":
		c.Kind = WebSearch
		var results []struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		}
		if json.Unmarshal(b.Content, &results) == nil {
			for _, r := range results {
				if r.URL != "" {
					c.Results = append(c.Results, WebSource{URL: r.URL, Title: r.Title})
				}
			}
		} else if json.Unmarshal(b.Content, &failed) == nil {
			c.Error = failed.ErrorCode
		}
	case "web_fetch_tool_result":
		c.Kind = WebFetch
		var page struct {
			ErrorCode string `json:"error_code"`
			URL       string `json:"url"`
			Content   struct {
				Title string `json:"title"`
			} `json:"content"`
		}
		_ = json.Unmarshal(b.Content, &page)
		c.Error = page.ErrorCode
		if page.URL != "" {
			c.URL = page.URL
			c.Results = []WebSource{{URL: page.URL, Title: page.Content.Title}}
		}
	default:
		return c, false
	}
	c.ID, c.Done = b.ToolUseID, true
	if c.Error == "" && b.Content == nil {
		c.Error = "unavailable"
	}
	return c, true
}

// webOf reads the web calls and the cited pages out of an answer as it is stored (the JSON of
// the assistant message): what is shown is what is sent back.
func webOf(message []byte) (calls []WebCall, sources []WebSource) {
	var m struct {
		Content []webBlock `json:"content"`
	}
	if json.Unmarshal(message, &m) != nil {
		return nil, nil
	}
	at := map[string]int{}
	seen := map[string]bool{}
	for _, b := range m.Content {
		if c, ok := b.start(); ok {
			at[c.ID] = len(calls)
			calls = append(calls, c)
			continue
		}
		if i, ok := at[b.ToolUseID]; ok && b.ToolUseID != "" {
			if c, ok := b.finish(calls[i]); ok {
				calls[i] = c
			}
			continue
		}
		for _, ct := range b.Citations {
			if ct.URL == "" || seen[ct.URL] {
				continue
			}
			seen[ct.URL] = true
			sources = append(sources, WebSource{URL: ct.URL, Title: ct.Title})
		}
	}
	// a page that was read and cited carries no address in its citations (they point into the
	// document): the pages read count as sources of the answer that follows them
	for _, c := range calls {
		if c.Kind == WebFetch && c.Done && c.Error == "" && c.URL != "" && !seen[c.URL] {
			seen[c.URL] = true
			title := ""
			if len(c.Results) > 0 {
				title = c.Results[0].Title
			}
			sources = append(sources, WebSource{URL: c.URL, Title: title})
		}
	}
	return calls, sources
}
