package api

import "net/http"

// Live updates (docs/api.md): GET /events, the SSE stream of the caller.
func (a *API) registerEventRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /events", func(w http.ResponseWriter, r *http.Request) error {
		// The stream ends within a heartbeat of the session's end (sign-out, expiry).
		a.hub.ServeSSE(w, r, currentUser(r).ID, func() bool { return a.auth.SessionAlive(r) })
		return nil
	})
}
