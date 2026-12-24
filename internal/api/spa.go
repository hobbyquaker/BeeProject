package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"html"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// placeholderPage is served when the binary was built without the frontend.
const placeholderPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>BeeProject</title>
<style>
body{font-family:system-ui,sans-serif;background:#fafaf9;color:#292524;display:grid;place-items:center;min-height:100vh;margin:0}
main{max-width:34rem;padding:2rem}h1{color:#b45309}code{background:#f5f5f4;padding:.1em .35em;border-radius:.3em}
</style>
</head>
<body><main>
<h1>BeeProject</h1>
<p>The backend is running, but this binary was built without the web frontend.</p>
<p>Build the complete binary with <code>make build</code>, or run the frontend's dev server with
<code>make dev</code> and open it instead. The API is at <code>/api/v1</code>.</p>
</main></body></html>
`

// spaHandler serves the built frontend: files as they are, and index.html for every other
// path, so that the client-side router handles deep links such as /p/BEE/board.
type spaHandler struct {
	files fs.FS // nil: no frontend
	index []byte
	csp   string // the Content-Security-Policy of the page

	mu    sync.Mutex
	etags map[string]string
}

// newSPAHandler reads index.html once and makes its Open Graph tags absolute with baseURL (the
// public URL without a trailing slash), see absoluteOpenGraph.
func newSPAHandler(files fs.FS, baseURL string) http.Handler {
	h := &spaHandler{index: []byte(placeholderPage), etags: map[string]string{}}
	if files != nil {
		if index, err := fs.ReadFile(files, "index.html"); err == nil {
			h.files, h.index = files, absoluteOpenGraph(index, baseURL)
		}
	}
	h.csp = contentSecurityPolicy(h.index)
	return h
}

// inlineScript matches a <script> element without a src: its content runs from the page itself.
var inlineScript = regexp.MustCompile(`(?s)<script(?:\s[^>]*)?>(.*?)</script>`)

// contentSecurityPolicy builds the policy for the page: scripts only from this server, plus the
// inline scripts that index.html itself contains (the theme before the first paint, SvelteKit's
// start), each allowed by its hash. So a script that gets into the page any other way does not run,
// whatever slipped past the markdown sanitiser.
//
// What stays open on purpose:
//   - Pictures from anywhere (img-src): markdown may embed external images (D-8), and the profile
//     picture of the sign-in is an address at the identity provider.
//   - Inline style attributes (style-src-attr): the editor, the drag and drop and the positioned
//     menus set them; they cannot run script. Style sheets come from this server only.
func contentSecurityPolicy(index []byte) string {
	scripts := "script-src 'self'"
	for _, m := range inlineScript.FindAllSubmatch(index, -1) {
		if bytes.Contains(m[0][:bytes.IndexByte(m[0], '>')], []byte("src=")) {
			continue
		}
		sum := sha256.Sum256(m[1])
		scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return strings.Join([]string{
		"default-src 'self'",
		scripts,
		"style-src 'self'",
		"style-src-attr 'unsafe-inline'",
		"img-src 'self' data: blob: https: http:",
		"font-src 'self' data:", // the wordmark's letters are embedded in the style sheet
		"connect-src 'self'",
		"worker-src 'self'",
		"manifest-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

var (
	// A <meta> tag for og:image or og:url whose content is a path on this server ("/…", not "//…").
	ogRelativeTag = regexp.MustCompile(`(<meta\s+property="og:(?:image|url)"\s+content=")(/(?:[^/"][^"]*)?)(")`)
	ogURLTag      = regexp.MustCompile(`<meta\s+property="og:url"\s`)
	ogImageTag    = regexp.MustCompile(`([ \t]*)<meta\s+property="og:image"\s`)
)

// absoluteOpenGraph rewrites the Open Graph tags of the SPA's index.html for link previews:
// scrapers want absolute URLs, and the static frontend does not know its public address. A
// relative og:image (and og:url) gets baseURL in front, and og:url, the canonical address of the
// site, is added when the page has none. Every other tag stays as it is. The same HTML answers
// every path, so og:url names the site's root, not the requested page.
func absoluteOpenGraph(index []byte, baseURL string) []byte {
	base := html.EscapeString(strings.TrimRight(baseURL, "/"))
	if base == "" {
		return index
	}
	out := ogRelativeTag.ReplaceAll(index, []byte("${1}"+strings.ReplaceAll(base, "$", "$$")+"${2}${3}"))
	if ogURLTag.Match(out) {
		return out
	}
	tag := `<meta property="og:url" content="` + base + `/" />`
	if loc := ogImageTag.FindSubmatchIndex(out); loc != nil {
		indent := string(out[loc[2]:loc[3]])
		return []byte(string(out[:loc[0]]) + indent + tag + "\n" + string(out[loc[0]:]))
	}
	if i := strings.Index(string(out), "</head>"); i >= 0 {
		return []byte(string(out[:i]) + tag + "\n" + string(out[i:]))
	}
	return out
}

func (h *spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// On everything served here: the page, and the service worker, which has a policy of its own.
	w.Header().Set("Content-Security-Policy", h.csp)
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if h.files != nil && name != "" && name != "index.html" {
		if name == manifestName {
			w.Header().Add("Vary", "Accept-Language")
			name = manifestFor(r.Header.Get("Accept-Language"))
		}
		if info, err := fs.Stat(h.files, name); err == nil && !info.IsDir() {
			h.serveFile(w, r, name)
			return
		}
	}
	// A missing asset must be a 404, not the app's HTML with a 200: a stale tab asking for an
	// old chunk would otherwise get HTML where it expects JavaScript.
	if strings.HasPrefix(name, "_app/") || (path.Ext(name) != "" && name != "index.html") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodHead {
		return
	}
	w.Write(h.index) //nolint:errcheck // the client went away
}

// The manifest of the installed app, whose shortcuts have names: in English, and in German under
// the same address for a browser that prefers it.
const (
	manifestName   = "manifest.webmanifest"
	manifestGerman = "manifest.de.webmanifest"
)

// manifestFor picks the manifest for an Accept-Language header: the language of the two that is
// wanted most, the first one named on a tie, as the frontend picks its language (i18n, detect).
func manifestFor(acceptLanguage string) string {
	name, best := manifestName, 0.0
	for _, item := range strings.Split(acceptLanguage, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(item), ";")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			q, _ = strconv.ParseFloat(v, 64) // unreadable: 0, not wanted
		}
		if q <= best {
			continue
		}
		lang, _, _ := strings.Cut(strings.ToLower(tag), "-")
		switch lang {
		case "de":
			name, best = manifestGerman, q
		case "en":
			name, best = manifestName, q
		}
	}
	return name
}

func (h *spaHandler) serveFile(w http.ResponseWriter, r *http.Request, name string) {
	if strings.HasPrefix(name, "_app/immutable/") {
		// SvelteKit puts a content hash into these names.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		// Everything else (icons, manifest, version.json) is revalidated; the ETag makes that cheap.
		w.Header().Set("Cache-Control", "no-cache")
		if etag := h.etag(name); etag != "" {
			w.Header().Set("ETag", etag)
		}
	}
	http.ServeFileFS(w, r, h.files, name)
}

func (h *spaHandler) etag(name string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if etag, ok := h.etags[name]; ok {
		return etag
	}
	etag := ""
	if data, err := fs.ReadFile(h.files, name); err == nil {
		sum := sha256.Sum256(data)
		etag = `"` + hex.EncodeToString(sum[:12]) + `"`
	}
	h.etags[name] = etag
	return etag
}
