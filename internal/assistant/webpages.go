package assistant

import (
	"net/url"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/llm"
)

// MaxWebPages is how many pages a conversation remembers having seen; the newest are kept.
var MaxWebPages = 300

// WebPages are the pages the provider's web tools showed the model in a conversation: what its
// searches found and what it opened, addresses and titles only. A service provider's detail
// that names a page as its source must name one of these (D-34), so an address the model made
// up is refused and the card's sources are pages that were really looked at.
type WebPages []llm.WebSource

// Find answers the page with an address, as it was seen: "http" or "https", a "www." and a
// slash at the end make no difference.
func (p WebPages) Find(address string) (llm.WebSource, bool) {
	key := pageKey(address)
	if key == "" {
		return llm.WebSource{}, false
	}
	for i := len(p) - 1; i >= 0; i-- {
		if pageKey(p[i].URL) == key {
			return p[i], true
		}
	}
	return llm.WebSource{}, false
}

// OnHost answers the addresses of the pages seen on the host of an address.
func (p WebPages) OnHost(address string) []string {
	host := PageHost(address)
	var out []string
	for _, s := range p {
		if host != "" && PageHost(s.URL) == host {
			out = append(out, s.URL)
		}
	}
	return out
}

// add keeps the pages not seen before.
func (p WebPages) add(pages ...llm.WebSource) WebPages {
	for _, s := range pages {
		if _, known := p.Find(s.URL); known || pageKey(s.URL) == "" {
			continue
		}
		p = append(p, llm.WebSource{URL: s.URL, Title: oneLine(s.Title, 200)})
	}
	if n := len(p) - MaxWebPages; n > 0 {
		p = append(WebPages(nil), p[n:]...)
	}
	return p
}

// PageHost is the host of a web address without "www.", "" when it is none.
func PageHost(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Host), "www.")
}

func pageKey(address string) string {
	host := PageHost(address)
	if host == "" {
		return ""
	}
	u, _ := url.Parse(strings.TrimSpace(address))
	key := host + strings.TrimRight(u.EscapedPath(), "/")
	if u.RawQuery != "" {
		key += "?" + u.RawQuery
	}
	return key
}
