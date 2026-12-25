// Package assistant is BeeProject's AI assistant (docs/assistant.md). The files config*.go are
// the instance settings (roadmap item 71): the providers with their keys, the switches an admin
// sets, and the tokens used today.
package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// The settings live in one file in the data directory, assistant.json, readable by the server
// only (0600): never in the database (a database dump or a support copy would carry the key) and
// never in git. An API key is write-only: the page learns whether there is one, never the key.

// ConfigFile and UsageFile are the files' names in the data directory.
const (
	ConfigFile = "assistant.json"
	UsageFile  = "assistant-usage.json"
)

// Bounds of the settings.
const (
	MaxProviders    = 8
	MaxInstructions = 2000
	MaxField        = 512
	MaxKey          = 4096
	MaxDomains      = 50
	// MaxWebSearches bounds the searches of one answer; DefaultWebSearches is the limit when
	// none is set.
	MaxWebSearches     = 20
	DefaultWebSearches = 5
	// MaxWebFetches bounds the pages read for one answer; DefaultWebFetches is the limit when
	// none is set.
	MaxWebFetches     = 20
	DefaultWebFetches = 5
	// A page's length in tokens: what one page read adds to the conversation, and is read again
	// with every later request. The default is llm.DefaultPageTokens.
	MinPageTokens = 1000
	MaxPageTokens = 50000
	// MaxDailyLimit is far above anything a household uses in a day; it keeps the number sane.
	MaxDailyLimit = 2_000_000_000
)

// Write access of the assistant (docs/assistant.md, Schreibzugriff).
const (
	WriteOff    = "off"    // no proposing tool exists for the model
	WriteAsk    = "ask"    // proposal cards a person applies (the default)
	WriteAlways = "always" // a proposal that passes its checks is applied at once
)

// WriteModes lists the modes in the order the page offers them.
var WriteModes = []string{WriteOff, WriteAsk, WriteAlways}

// ProviderConfig is one provider as the file holds it.
type ProviderConfig struct {
	ID      string `json:"id"`
	Label   string `json:"label,omitempty"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url,omitempty"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
	Key     string `json:"key,omitempty"`
	// Pictures says the model can look at pictures, for the kinds where that depends on the model
	// (llm.PicturesAsked); nil: what the kind assumes.
	Pictures *bool `json:"pictures,omitempty"`
}

// pictures says whether a provider's model can look at pictures.
func pictures(p ProviderConfig) bool {
	asked, assumed := llm.PicturesAsked(p.Kind)
	if !asked || p.Pictures == nil {
		return assumed
	}
	return *p.Pictures
}

// WebConfig is the web research of the assistant (D-32): the providers' own search and fetch
// tools, never a client of BeeProject's.
type WebConfig struct {
	Access bool `json:"access,omitempty"`
	// AllowedDomains or BlockedDomains, never both: "example.org" or "example.org/path".
	AllowedDomains []string `json:"allowed_domains,omitempty"`
	BlockedDomains []string `json:"blocked_domains,omitempty"`
	// MaxSearches is the searches of one answer, MaxPages the pages read for it, PageTokens the
	// length a page is cut at; 0: the default.
	MaxSearches int `json:"max_searches,omitempty"`
	MaxPages    int `json:"max_pages,omitempty"`
	PageTokens  int `json:"page_tokens,omitempty"`
}

// Config is what the file holds. The zero value is the default of every switch, so an empty
// file and a missing one mean the same.
type Config struct {
	Providers []ProviderConfig `json:"providers"`
	// Default is the id of the provider a new conversation uses.
	Default string `json:"default,omitempty"`
	// DailyLimit is the tokens a day after which the assistant refuses until midnight (0: none).
	DailyLimit int `json:"daily_limit,omitempty"`
	// WriteAccess is off, ask or always; "" is ask.
	WriteAccess string `json:"write_access,omitempty"`
	// NoWiki switches the wiki off for the assistant (default: it may read it).
	NoWiki bool `json:"no_wiki,omitempty"`
	// NoSharedNotes switches the household's shared notes off (default: on).
	NoSharedNotes bool `json:"no_shared_notes,omitempty"`
	// SharedInstructions are the household's instructions, part of every conversation.
	SharedInstructions string    `json:"shared_instructions,omitempty"`
	Web                WebConfig `json:"web,omitzero"`
}

// ProviderView is a provider as an admin's page sees it: never the key.
type ProviderView struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
	HasKey  bool   `json:"has_key"`
	// Plain says the key goes over plain http (the page warns).
	Plain bool `json:"plain"`
	// Usable says the provider can be asked: it has what its kind needs.
	Usable bool `json:"usable"`
	// Web says the provider can research on the web (its kind and address have web tools).
	Web bool `json:"web"`
	// Pictures says the model can look at pictures; Attachments the kinds of files that can be
	// attached to a message.
	Pictures    bool     `json:"pictures"`
	Attachments []string `json:"attachments"`
}

// WebView is the web research as the page sees it.
type WebView struct {
	Access         bool     `json:"access"`
	AllowedDomains []string `json:"allowed_domains"`
	BlockedDomains []string `json:"blocked_domains"`
	MaxSearches    int      `json:"max_searches"`
	MaxPages       int      `json:"max_pages"`
	PageTokens     int      `json:"page_tokens"`
}

// ConfigView is the settings as an admin's page sees them.
type ConfigView struct {
	Providers          []ProviderView `json:"providers"`
	Default            string         `json:"default"`
	DailyLimit         int            `json:"daily_limit"`
	WriteAccess        string         `json:"write_access"`
	WikiAccess         bool           `json:"wiki_access"`
	SharedNotes        bool           `json:"shared_notes"`
	SharedInstructions string         `json:"shared_instructions"`
	Web                WebView        `json:"web"`
	// Ready says the default provider can be asked.
	Ready bool      `json:"ready"`
	Usage UsageView `json:"usage"`
	// For the form: the kinds with their addresses and default models, the efforts, the limits,
	// and when the tables were last checked.
	Kinds         []KindView `json:"kinds"`
	Efforts       []string   `json:"efforts"`
	DefaultEffort string     `json:"default_effort"`
	WriteModes    []string   `json:"write_modes"`
	Limits        Limits     `json:"limits"`
	PricesDate    string     `json:"prices_date"`
	DefaultsDate  string     `json:"defaults_date"`
}

// KindView is a kind of provider for the form.
type KindView struct {
	llm.KindInfo
	// Web says providers of this kind (at the kind's own address) can research on the web.
	Web bool `json:"web"`
	// AsksPictures says an admin has to say whether the model can look at pictures; Pictures is
	// what is assumed until then.
	AsksPictures bool `json:"asks_pictures"`
	Pictures     bool `json:"pictures"`
}

// Limits are the bounds of the settings, for the form.
type Limits struct {
	Providers      int `json:"providers"`
	Instructions   int `json:"instructions"`
	Domains        int `json:"domains"`
	WebSearches    int `json:"web_searches"`
	DefaultWebUses int `json:"default_web_searches"`
	WebPages       int `json:"web_pages"`
	DefaultPages   int `json:"default_web_pages"`
	MinPageTokens  int `json:"min_page_tokens"`
	MaxPageTokens  int `json:"max_page_tokens"`
	DefaultPage    int `json:"default_page_tokens"`
}

// ProviderInput is a provider as the page sends it. A nil Key keeps the one there is; "" removes
// it.
type ProviderInput struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Kind    string  `json:"kind"`
	BaseURL string  `json:"base_url"`
	Model   string  `json:"model"`
	Effort  string  `json:"effort"`
	Key     *string `json:"key"`
	// Pictures: nil keeps what there is.
	Pictures *bool `json:"pictures"`
}

// WebInput is the web research as the page sends it; a nil field keeps what there is.
type WebInput struct {
	Access         *bool     `json:"access"`
	AllowedDomains *[]string `json:"allowed_domains"`
	BlockedDomains *[]string `json:"blocked_domains"`
	MaxSearches    *int      `json:"max_searches"`
	MaxPages       *int      `json:"max_pages"`
	PageTokens     *int      `json:"page_tokens"`
}

// ConfigInput is the settings as the page sends them. Providers and Default are the whole list
// (a provider that is not named is removed); every other field keeps its value when it is absent,
// so a page that does not know a newer switch cannot turn it off.
type ConfigInput struct {
	Providers          []ProviderInput `json:"providers"`
	Default            string          `json:"default"`
	DailyLimit         *int            `json:"daily_limit"`
	WriteAccess        *string         `json:"write_access"`
	WikiAccess         *bool           `json:"wiki_access"`
	SharedNotes        *bool           `json:"shared_notes"`
	SharedInstructions *string         `json:"shared_instructions"`
	Web                *WebInput       `json:"web"`
}

// StatusProvider is what everybody may know of the provider in use: names, no address.
type StatusProvider struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Model string `json:"model"`
}

// Status is the assistant as every signed-in user sees it: whether it is there and what it may
// do. No key, no address, no instructions.
type Status struct {
	// Ready says an admin has set up a provider that can be asked: the assistant shows itself.
	Ready       bool            `json:"ready"`
	Provider    *StatusProvider `json:"provider"`
	WriteAccess string          `json:"write_access"`
	WikiAccess  bool            `json:"wiki_access"`
	SharedNotes bool            `json:"shared_notes"`
	// WebAccess says web research is on and the provider in use can do it.
	WebAccess bool `json:"web_access"`
	// Attachments are the kinds of files the provider in use takes with a message: image, pdf,
	// text. Empty: nothing can be attached.
	Attachments []string `json:"attachments"`
	// MaxFileMB is the largest file that can be uploaded, MaxFiles how many go with one message.
	MaxFileMB int       `json:"max_file_mb"`
	MaxFiles  int       `json:"max_files"`
	Usage     UsageView `json:"usage"`
}

// Settings keeps the file and the day's usage.
type Settings struct {
	path string
	mu   sync.Mutex
	c    Config
	log  func(format string, args ...any)
	// maxUpload: Options.MaxUploadMB
	maxUpload int

	// The usage has a lock of its own, taken last and never held while another is taken: it is
	// read from views that hold other locks (one lock taken in both
	// orders would stop the server).
	usage dayUsage
}

// Options of the settings.
type Options struct {
	// Location is the time zone the day of the daily limit ends in (nil: UTC).
	Location *time.Location
	// MaxUploadMB is the instance's limit for an uploaded file, for the page.
	MaxUploadMB int
	// Now is the time (time.Now when nil).
	Now func() time.Time
	// Log receives a line when a file cannot be read or written.
	Log func(format string, args ...any)
}

// OpenSettings reads dir/assistant.json; a file that is missing is no settings, one that cannot
// be read is said and counts as none (the assistant is off until an admin sets it up again).
func OpenSettings(dir string, o Options) *Settings {
	if o.Location == nil {
		o.Location = time.UTC
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	s := &Settings{path: filepath.Join(dir, ConfigFile), log: o.Log, maxUpload: o.MaxUploadMB}
	s.usage = dayUsage{path: filepath.Join(dir, UsageFile), loc: o.Location, now: o.Now, log: s.logf}
	s.usage.load()
	data, err := os.ReadFile(s.path)
	if err != nil {
		if !os.IsNotExist(err) {
			s.logf("the assistant's settings could not be read: %v", err)
		}
		return s
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		// not the error's text: it can quote the file, and the file holds keys
		s.logf("the assistant's settings are damaged: the assistant is off until it is set up again")
		return s
	}
	s.c = c
	return s
}

func (s *Settings) logf(format string, args ...any) {
	if s.log != nil {
		s.log(format, args...)
	}
}

// Config answers a copy of the settings, keys included: for the server, never for a page.
func (s *Settings) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.c
	c.Providers = slices.Clone(s.c.Providers)
	c.Web.AllowedDomains = slices.Clone(s.c.Web.AllowedDomains)
	c.Web.BlockedDomains = slices.Clone(s.c.Web.BlockedDomains)
	return c
}

// Provider answers the provider of an id ("" the default); ok false when there is none.
func (s *Settings) Provider(id string) (ProviderConfig, bool) {
	return providerOf(s.Config(), id)
}

func providerOf(c Config, id string) (ProviderConfig, bool) {
	if id == "" {
		id = c.Default
	}
	for _, p := range c.Providers {
		if p.ID == id && id != "" {
			return p, true
		}
	}
	return ProviderConfig{}, false
}

// usable says whether a provider can be asked: what its kind needs is there.
func usable(p ProviderConfig) bool {
	k, ok := llm.InfoOf(p.Kind)
	if !ok {
		return false
	}
	if k.NeedsKey && p.Key == "" {
		return false
	}
	if k.NeedsBase && (p.BaseURL == "" || p.Model == "") {
		return false
	}
	return true
}

// Ready says the default provider can be asked.
func (s *Settings) Ready() bool {
	p, ok := s.Provider("")
	return ok && usable(p)
}

// WriteAccess answers off, ask or always.
func (s *Settings) WriteAccess() string { return writeAccess(s.Config()) }

func writeAccess(c Config) string {
	if slices.Contains(WriteModes, c.WriteAccess) {
		return c.WriteAccess
	}
	return WriteAsk
}

// WikiAccess says the assistant may read and propose wiki pages.
func (s *Settings) WikiAccess() bool { return !s.Config().NoWiki }

// SharedNotes says the household's shared notes are on.
func (s *Settings) SharedNotes() bool { return !s.Config().NoSharedNotes }

// SharedInstructions answers the household's instructions.
func (s *Settings) SharedInstructions() string { return s.Config().SharedInstructions }

// WebTools answers the web tools a session with a provider gets: nil when web research is off
// or the provider has none.
func (s *Settings) WebTools(p ProviderConfig) *llm.WebTools { return webTools(s.Config(), p) }

func webTools(c Config, p ProviderConfig) *llm.WebTools {
	if !c.Web.Access || !llm.WebSupported(p.Kind, p.BaseURL) {
		return nil
	}
	n := c.Web.MaxSearches
	if n <= 0 || n > MaxWebSearches {
		n = DefaultWebSearches
	}
	pages := c.Web.MaxPages
	if pages <= 0 || pages > MaxWebFetches {
		pages = DefaultWebFetches
	}
	length := c.Web.PageTokens
	if length < MinPageTokens || length > MaxPageTokens {
		length = llm.DefaultPageTokens
	}
	return &llm.WebTools{MaxUses: n, MaxFetches: pages, MaxContentTokens: length, AllowedDomains: slices.Clone(c.Web.AllowedDomains), BlockedDomains: slices.Clone(c.Web.BlockedDomains)}
}

// LLMConfig is the provider layer's configuration of a provider, with the web tools the
// settings give it.
func (s *Settings) LLMConfig(p ProviderConfig, userAgent string) llm.Config {
	return llm.Config{Kind: p.Kind, BaseURL: p.BaseURL, Key: p.Key, Model: p.Model, Effort: p.Effort, UserAgent: userAgent, Web: s.WebTools(p), Pictures: pictures(p)}
}

// modelOf is the model a provider asks: its own or its kind's.
func modelOf(p ProviderConfig) string {
	if p.Model != "" {
		return p.Model
	}
	return llm.DefaultModel(p.Kind)
}

// Status answers what every user may know.
func (s *Settings) Status() Status {
	c := s.Config()
	st := Status{WriteAccess: writeAccess(c), WikiAccess: !c.NoWiki, SharedNotes: !c.NoSharedNotes, Attachments: []string{}, MaxFileMB: s.maxUpload, MaxFiles: MaxAttachments, Usage: s.Usage()}
	if p, ok := providerOf(c, ""); ok && usable(p) {
		st.Ready = true
		label := p.Label
		if label == "" {
			label = p.Kind
		}
		st.Provider = &StatusProvider{Label: label, Kind: p.Kind, Model: modelOf(p)}
		st.WebAccess = webTools(c, p) != nil
		st.Attachments = llm.FileKinds(p.Kind, pictures(p))
	}
	return st
}

// View answers the settings as an admin's page sees them.
func (s *Settings) View() ConfigView {
	c := s.Config()
	v := ConfigView{Providers: []ProviderView{}, Default: c.Default, DailyLimit: c.DailyLimit, WriteAccess: writeAccess(c),
		WikiAccess: !c.NoWiki, SharedNotes: !c.NoSharedNotes, SharedInstructions: c.SharedInstructions,
		Web:   WebView{Access: c.Web.Access, AllowedDomains: orEmpty(c.Web.AllowedDomains), BlockedDomains: orEmpty(c.Web.BlockedDomains), MaxSearches: c.Web.MaxSearches, MaxPages: c.Web.MaxPages, PageTokens: c.Web.PageTokens},
		Ready: s.Ready(), Usage: s.Usage(), Efforts: llm.Efforts, DefaultEffort: llm.DefaultEffort, WriteModes: WriteModes,
		Limits: Limits{Providers: MaxProviders, Instructions: MaxInstructions, Domains: MaxDomains, WebSearches: MaxWebSearches, DefaultWebUses: DefaultWebSearches,
			WebPages: MaxWebFetches, DefaultPages: DefaultWebFetches, MinPageTokens: MinPageTokens, MaxPageTokens: MaxPageTokens, DefaultPage: llm.DefaultPageTokens},
		PricesDate: llm.PricesDate, DefaultsDate: llm.DefaultsDate}
	if v.Web.MaxSearches <= 0 {
		v.Web.MaxSearches = DefaultWebSearches
	}
	if v.Web.MaxPages <= 0 {
		v.Web.MaxPages = DefaultWebFetches
	}
	if v.Web.PageTokens <= 0 {
		v.Web.PageTokens = llm.DefaultPageTokens
	}
	for _, k := range llm.KindInfos() {
		asked, assumed := llm.PicturesAsked(k.Kind)
		v.Kinds = append(v.Kinds, KindView{KindInfo: k, Web: llm.WebSupported(k.Kind, ""), AsksPictures: asked, Pictures: assumed})
	}
	for _, p := range c.Providers {
		v.Providers = append(v.Providers, viewOf(p))
	}
	return v
}

func orEmpty(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

func viewOf(p ProviderConfig) ProviderView {
	return ProviderView{ID: p.ID, Label: p.Label, Kind: p.Kind, BaseURL: p.BaseURL, Model: p.Model, Effort: p.Effort, HasKey: p.Key != "",
		Plain:  p.Key != "" && strings.HasPrefix(strings.ToLower(p.BaseURL), "http://"),
		Usable: usable(p), Web: llm.WebSupported(p.Kind, p.BaseURL), Pictures: pictures(p), Attachments: llm.FileKinds(p.Kind, pictures(p))}
}

// ConfigError is a refused setting, with the field it is about.
type ConfigError struct {
	Field string
	Msg   string
}

func (e *ConfigError) Error() string { return e.Msg }

var idShape = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// Resolve turns an input provider into a configuration, taking the key of the stored provider
// of the same id when the input has none.
//
// A stored key stays with the address it was entered for: when the kind or the address changes
// and no key comes with the change, the change is refused. Otherwise somebody who may edit the
// settings but never saw the key could point the provider at a server of their own and read the
// key from its log.
func (s *Settings) Resolve(in ProviderInput) (ProviderConfig, error) {
	p := ProviderConfig{ID: in.ID, Label: strings.TrimSpace(in.Label), Kind: in.Kind, BaseURL: strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"),
		Model: strings.TrimSpace(in.Model), Effort: in.Effort}
	if !slices.Contains(llm.Kinds, p.Kind) {
		return p, &ConfigError{"kind", fmt.Sprintf("unknown kind of provider %q", p.Kind)}
	}
	if p.Effort != "" && !slices.Contains(llm.Efforts, p.Effort) {
		return p, &ConfigError{"effort", fmt.Sprintf("unknown effort %q", p.Effort)}
	}
	for _, f := range []struct{ name, v string }{{"label", p.Label}, {"base_url", p.BaseURL}, {"model", p.Model}} {
		if len(f.v) > MaxField || !utf8.ValidString(f.v) || strings.ContainsAny(f.v, "\r\n") {
			return p, &ConfigError{f.name, "the field is too long or holds a line break"}
		}
	}
	if p.BaseURL == llm.DefaultBase(p.Kind) {
		p.BaseURL = ""
	}
	old, stored := s.Provider(in.ID)
	stored = stored && in.ID != ""
	if asked, _ := llm.PicturesAsked(p.Kind); asked {
		p.Pictures = in.Pictures
		if in.Pictures == nil && stored && old.Kind == p.Kind {
			p.Pictures = old.Pictures
		}
	}
	switch {
	case in.Key != nil:
		p.Key = strings.TrimSpace(*in.Key)
	case stored && old.Key != "":
		if old.Kind != p.Kind || !strings.EqualFold(old.BaseURL, p.BaseURL) {
			return p, &ConfigError{"key", "enter the key again: it was saved for another address"}
		}
		p.Key = old.Key
	}
	if len(p.Key) > MaxKey || strings.ContainsAny(p.Key, "\r\n \t") {
		return p, &ConfigError{"key", "the key is too long or holds a space or line break"}
	}
	if err := llm.CheckBase(p.Kind, p.BaseURL, p.Key != ""); err != nil {
		return p, &ConfigError{"base_url", err.Error()}
	}
	return p, nil
}

// domainShape is a host name with at least one dot and an optional path, without a scheme, a
// port or a wildcard: what the providers' web tools take.
var domainShape = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}(/[!-~]*)?$`)

func cleanDomains(field string, in []string) ([]string, error) {
	var out []string
	for _, d := range in {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
		d = strings.TrimSuffix(d, "/")
		if d == "" {
			continue
		}
		if len(d) > 253 || !domainShape.MatchString(d) {
			return nil, &ConfigError{field, fmt.Sprintf("%q is not a domain such as example.org", d)}
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	if len(out) > MaxDomains {
		return nil, &ConfigError{field, fmt.Sprintf("at most %d domains", MaxDomains)}
	}
	return out, nil
}

// Set replaces the settings with the page's and writes the file.
func (s *Settings) Set(in ConfigInput) error {
	if len(in.Providers) > MaxProviders {
		return &ConfigError{"providers", fmt.Sprintf("at most %d providers", MaxProviders)}
	}
	c := s.Config()
	c.Providers, c.Default = nil, in.Default
	if in.DailyLimit != nil {
		if *in.DailyLimit < 0 || *in.DailyLimit > MaxDailyLimit {
			return &ConfigError{"daily_limit", "the daily limit is a number of tokens, 0 for none"}
		}
		c.DailyLimit = *in.DailyLimit
	}
	if in.WriteAccess != nil {
		if !slices.Contains(WriteModes, *in.WriteAccess) {
			return &ConfigError{"write_access", "write access is off, ask or always"}
		}
		c.WriteAccess = *in.WriteAccess
		if c.WriteAccess == WriteAsk {
			c.WriteAccess = ""
		}
	}
	if in.WikiAccess != nil {
		c.NoWiki = !*in.WikiAccess
	}
	if in.SharedNotes != nil {
		c.NoSharedNotes = !*in.SharedNotes
	}
	if in.SharedInstructions != nil {
		text := strings.TrimSpace(*in.SharedInstructions)
		if utf8.RuneCountInString(text) > MaxInstructions || !utf8.ValidString(text) {
			return &ConfigError{"shared_instructions", fmt.Sprintf("the instructions are longer than %d characters", MaxInstructions)}
		}
		c.SharedInstructions = text
	}
	if w := in.Web; w != nil {
		if w.Access != nil {
			c.Web.Access = *w.Access
		}
		var err error
		if w.AllowedDomains != nil {
			if c.Web.AllowedDomains, err = cleanDomains("web.allowed_domains", *w.AllowedDomains); err != nil {
				return err
			}
		}
		if w.BlockedDomains != nil {
			if c.Web.BlockedDomains, err = cleanDomains("web.blocked_domains", *w.BlockedDomains); err != nil {
				return err
			}
		}
		if len(c.Web.AllowedDomains) > 0 && len(c.Web.BlockedDomains) > 0 {
			return &ConfigError{"web.blocked_domains", "either allowed or blocked domains, not both"}
		}
		if w.MaxSearches != nil {
			if *w.MaxSearches < 1 || *w.MaxSearches > MaxWebSearches {
				return &ConfigError{"web.max_searches", fmt.Sprintf("between 1 and %d searches", MaxWebSearches)}
			}
			c.Web.MaxSearches = *w.MaxSearches
			if c.Web.MaxSearches == DefaultWebSearches {
				c.Web.MaxSearches = 0
			}
		}
		if w.MaxPages != nil {
			if *w.MaxPages < 1 || *w.MaxPages > MaxWebFetches {
				return &ConfigError{"web.max_pages", fmt.Sprintf("between 1 and %d pages", MaxWebFetches)}
			}
			c.Web.MaxPages = *w.MaxPages
			if c.Web.MaxPages == DefaultWebFetches {
				c.Web.MaxPages = 0
			}
		}
		if w.PageTokens != nil {
			if *w.PageTokens < MinPageTokens || *w.PageTokens > MaxPageTokens {
				return &ConfigError{"web.page_tokens", fmt.Sprintf("between %d and %d tokens a page", MinPageTokens, MaxPageTokens)}
			}
			c.Web.PageTokens = *w.PageTokens
			if c.Web.PageTokens == llm.DefaultPageTokens {
				c.Web.PageTokens = 0
			}
		}
	}
	seen := map[string]bool{}
	for i, pi := range in.Providers {
		if pi.ID == "" {
			pi.ID = freeID(seen, in.Providers)
		}
		if !idShape.MatchString(pi.ID) || seen[pi.ID] {
			return &ConfigError{"providers", fmt.Sprintf("provider %d: the id %q is not usable", i+1, pi.ID)}
		}
		seen[pi.ID] = true
		p, err := s.Resolve(pi)
		if err != nil {
			var ce *ConfigError
			if errors.As(err, &ce) {
				return &ConfigError{fmt.Sprintf("providers.%d.%s", i, ce.Field), ce.Msg}
			}
			return err
		}
		c.Providers = append(c.Providers, p)
	}
	if c.Default == "" && len(c.Providers) > 0 {
		c.Default = c.Providers[0].ID
	}
	if c.Default != "" && !seen[c.Default] {
		return &ConfigError{"default", fmt.Sprintf("there is no provider %q", c.Default)}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write(c); err != nil {
		return err
	}
	s.c = c
	return nil
}

func freeID(seen map[string]bool, in []ProviderInput) string {
	taken := func(id string) bool {
		if seen[id] {
			return true
		}
		for _, p := range in {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	for n := 1; ; n++ {
		if id := fmt.Sprintf("p%d", n); !taken(id) {
			return id
		}
	}
}

func (s *Settings) write(c Config) error {
	// nothing set: no file
	if len(c.Providers) == 0 && c.Default == "" && c.DailyLimit == 0 && c.WriteAccess == "" && !c.NoWiki && !c.NoSharedNotes &&
		c.SharedInstructions == "" && !c.Web.Access && len(c.Web.AllowedDomains) == 0 && len(c.Web.BlockedDomains) == 0 && c.Web.MaxSearches == 0 &&
		c.Web.MaxPages == 0 && c.Web.PageTokens == 0 {
		err := os.Remove(s.path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(s.path, append(data, '\n'))
}

// writeFile replaces a file with new content, readable by the server only: written beside it,
// synced and renamed, so a crash leaves the old file or the new one.
func writeFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
