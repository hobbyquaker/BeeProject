package api

import (
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
)

// Session and users (docs/api.md): GET /me, GET /users, and the profile pictures (avatars.go).
func (a *API) registerSessionRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /me", a.handleMe)
	a.route(mux, "GET /users", a.handleUsers)
	a.registerAvatarRoutes(mux)
}

func (a *API) handleMe(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, meBody{User: currentUser(r), Admin: a.isAdmin(r)})
	return nil
}

func (a *API) handleUsers(w http.ResponseWriter, r *http.Request) error {
	users, err := a.store.Users(r.Context(), a.store.DB())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, users)
	return nil
}
