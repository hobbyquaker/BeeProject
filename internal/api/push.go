package api

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/push"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Notifications on the phone (docs/api.md): the devices of the signed-in user. Every query is bound to
// them; a device's address and keys never leave the server again.
func (a *API) registerPushRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /me/push", a.getPush)
	a.route(mux, "POST /me/push/devices", a.addPushDevice)
	a.route(mux, "POST /me/push/devices/seen", a.seePushDevice)
	a.route(mux, "DELETE /me/push/devices/{id}", a.removePushDevice)
	a.route(mux, "POST /me/push/devices/{id}/test", a.testPushDevice)
}

func (a *API) getPush(w http.ResponseWriter, r *http.Request) error {
	key, err := a.push.PublicKey(r.Context())
	if err != nil {
		return err
	}
	devices, err := a.store.PushDevices(r.Context(), a.store.DB(), currentUser(r).ID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"public_key": key, "devices": devices})
	return nil
}

func sessionToken(r *http.Request) string {
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a *API) addPushDevice(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		Name     string `json:"name"`
		Replaces string `json:"replaces"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	if err := a.push.CheckEndpoint(in.Endpoint); err != nil {
		v.Check(false, "endpoint", err.Error())
	}
	sub := store.PushSubscription{UserID: currentUser(r).ID, Endpoint: in.Endpoint}
	var err1, err2 error
	sub.P256dh, err1 = decodeKey(in.Keys.P256dh)
	sub.Auth, err2 = decodeKey(in.Keys.Auth)
	v.Check(err1 == nil && err2 == nil && push.CheckKeys(sub.P256dh, sub.Auth) == nil, "keys", "must be the keys of a push subscription")
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	v.Check((in.Name != "" || in.Replaces != "") && utf8.RuneCountInString(in.Name) <= 60, "name", "must have 1 to 60 characters")
	if err := v.Err(); err != nil {
		return err
	}
	var d *store.PushDevice
	var err error
	if in.Replaces != "" {
		d, err = a.store.RenewPushDevice(r.Context(), in.Replaces, sub)
	} else {
		d, err = a.store.AddPushDevice(r.Context(), sub, in.Name, sessionToken(r))
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, d)
	return nil
}

// decodeKey reads base64url with or without padding; browsers send it without.
func decodeKey(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

func (a *API) seePushDevice(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d, err := a.store.SeePushDevice(r.Context(), currentUser(r).ID, in.Endpoint, sessionToken(r))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, d)
	return nil
}

func (a *API) removePushDevice(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := a.store.RemovePushDevice(r.Context(), currentUser(r).ID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// codePushFailed: the push service could not be reached or did not take the message.
const codePushFailed = "push_failed"

func (a *API) testPushDevice(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	user := currentUser(r).ID
	if _, err := a.store.PushSubscriptionOf(r.Context(), a.store.DB(), user, id); err != nil {
		return err
	}
	if !a.testPushes.allow(user) {
		return &httpx.Error{Status: http.StatusTooManyRequests, Code: httpx.CodeConflict, Message: "a test was sent a moment ago; try again in a few seconds"}
	}
	err = a.push.SendTest(r.Context(), user, id)
	var pe *push.Error
	switch {
	case err == nil:
		httpx.NoContent(w)
		return nil
	case errors.As(err, &pe) && pe.Gone:
		return httpx.Conflict("this device no longer takes notifications; switch them on there again")
	case errors.As(err, &pe):
		// Written here, not returned: see sendTestMail.
		a.log.Warn("push: test failed", "user_id", user, "device_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{"error": &httpx.Error{Code: codePushFailed, Message: "the push service cannot be reached or did not take the message"}})
		return nil
	}
	return err
}
