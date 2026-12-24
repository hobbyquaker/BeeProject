package api

import (
	"net/http"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Notifications (docs/api.md, Notifications). They are personal: every query is bound to the
// signed-in user.
func (a *API) registerNotificationRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /notifications", a.listNotifications)
	a.route(mux, "POST /notifications/{id}/read", a.readNotification)
	a.route(mux, "POST /notifications/read-all", a.readAllNotifications)
}

func (a *API) listNotifications(w http.ResponseWriter, r *http.Request) error {
	unread, err := httpx.QueryBool(r, "unread", false)
	if err != nil {
		return err
	}
	limit, err := httpx.QueryInt(r, "limit", 50, 1, 200)
	if err != nil {
		return err
	}
	items, err := a.store.UserNotifications(r.Context(), a.store.DB(), currentUser(r).ID, unread, limit)
	if err != nil {
		return err
	}
	count, err := a.store.UnreadNotificationCount(r.Context(), a.store.DB(), currentUser(r).ID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Items       []store.Notification `json:"items"`
		UnreadCount int                  `json:"unread_count"`
	}{items, count})
	return nil
}

func (a *API) readNotification(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := a.store.MarkNotificationRead(r.Context(), id, currentUser(r).ID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) readAllNotifications(w http.ResponseWriter, r *http.Request) error {
	if err := a.store.MarkAllNotificationsRead(r.Context(), currentUser(r).ID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}
