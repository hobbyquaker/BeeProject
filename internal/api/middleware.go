package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
)

// statusWriter remembers the status for the request log.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and friends (the SSE stream needs it).
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// requestLog logs API and auth requests at info level, everything else (assets) at debug.
func (a *API) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		level := slog.LevelDebug
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/auth/") {
			level = slog.LevelInfo
		}
		if sw.status >= 500 {
			level = slog.LevelError
		}
		// The path only: query strings can carry the OIDC code (and logPath leaves out the secret of a calendar link).
		a.log.Log(r.Context(), level, "http", "method", r.Method, "path", logPath(r), "status", sw.status,
			"ms", time.Since(start).Milliseconds())
	})
}

// recoverer turns a panic in a handler into a 500 and a log entry with the stack.
func (a *API) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			a.log.Error("panic in handler", "method", r.Method, "path", logPath(r), "panic", fmt.Sprint(rec), "stack", string(debug.Stack()))
			httpx.WriteJSON(w, http.StatusInternalServerError, map[string]any{
				"error": &httpx.Error{Code: httpx.CodeInternal, Message: "internal error"},
			})
		}()
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// jsonMux serves a mux but answers its "no such route" and "wrong method" cases in the
// contract's error envelope instead of net/http's plain text.
func jsonMux(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		// Let the mux's own handler say whether it is a 404 or a 405 (with its Allow header).
		probe := &probeWriter{header: http.Header{}}
		h.ServeHTTP(probe, r)
		if probe.status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", probe.header.Get("Allow"))
			httpx.WriteError(w, r, &httpx.Error{Status: http.StatusMethodNotAllowed, Code: httpx.CodeBadRequest, Message: "method not allowed"})
			return
		}
		httpx.WriteError(w, r, httpx.NotFound("no such endpoint"))
	})
}

type probeWriter struct {
	header http.Header
	status int
}

func (p *probeWriter) Header() http.Header { return p.header }
func (p *probeWriter) WriteHeader(code int) {
	if p.status == 0 {
		p.status = code
	}
}
func (p *probeWriter) Write(b []byte) (int, error) {
	if p.status == 0 {
		p.status = http.StatusOK
	}
	return len(b), nil
}
