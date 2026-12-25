package api

import (
	"net"
	"net/http"
	"net/url"
	"strconv"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// What the administration page shows about the installation (docs/api.md, Administration). It is
// read only: all of it is set in the server's environment.
func (a *API) registerInstanceRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /instance", a.getInstance)
}

type instanceBody struct {
	Version string `json:"version"`
	BaseURL string `json:"base_url"`
	// SignIn is the host of the identity provider, empty without one.
	SignIn          string   `json:"sign_in"`
	DevAuth         bool     `json:"dev_auth"`
	Admins          []string `json:"admins"`
	MaxUploadMB     int      `json:"max_upload_mb"`
	DefaultLocale   string   `json:"default_locale"`
	DefaultTimezone string   `json:"default_timezone"`
	WikiMirror      bool     `json:"wiki_mirror"`
	store.InstanceCounts
	Mail instanceMail `json:"mail"`
}

type instanceMail struct {
	Available bool   `json:"available"`
	Server    string `json:"server"` // host:port, never the account
	From      string `json:"from"`
	*store.MailQueue
}

func (a *API) getInstance(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireAdmin(r); err != nil {
		return err
	}
	counts, err := a.store.InstanceCounts(r.Context(), a.store.DB())
	if err != nil {
		return err
	}
	queue, err := a.store.MailQueue(r.Context(), a.store.DB())
	if err != nil {
		return err
	}
	c := a.cfg
	out := instanceBody{
		Version: c.Version, BaseURL: c.BaseURL, DevAuth: c.DevAuth, Admins: c.Admins, MaxUploadMB: c.MaxUploadMB,
		DefaultLocale: c.DefaultLocale, DefaultTimezone: c.DefaultTimezone, WikiMirror: c.WikiRemoteURL != "",
		InstanceCounts: counts,
		Mail:           instanceMail{Available: a.mail.Available(), MailQueue: queue},
	}
	if c.OIDCEnabled() {
		out.SignIn = c.OIDCIssuer
		if u, err := url.Parse(c.OIDCIssuer); err == nil && u.Host != "" {
			out.SignIn = u.Host
		}
	}
	if c.MailEnabled() {
		out.Mail.Server = net.JoinHostPort(c.SMTPHost, strconv.Itoa(c.SMTPPort))
		out.Mail.From = c.SMTPFrom
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
