// Package api holds the HTTP handlers: the router and middleware here, one file per resource
// next to it. A resource file has a register…Routes method that Handler calls; handlers are
// methods on *API that return an error (see API.route) and never contain SQL.
package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/events"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/licenses"
	"github.com/hobbyquaker/BeeProject/internal/mail"
	"github.com/hobbyquaker/BeeProject/internal/push"
	"github.com/hobbyquaker/BeeProject/internal/store"
	"github.com/hobbyquaker/BeeProject/internal/wiki"
)

// Prefix is where the API lives.
const Prefix = "/api/v1"

// API is the HTTP side of BeeProject.
type API struct {
	cfg   *config.Config
	store *store.Store
	hub   *events.Hub
	auth  *auth.Service
	log   *slog.Logger
	web   fs.FS // the built frontend, nil when none is embedded
	wiki  *wiki.Service
	mail  *mail.Service
	push  *push.Service
	// assistantSettings are the assistant's instance settings (item 71): providers, switches,
	// the day's usage.
	assistantSettings *assistant.Settings

	// The assistant's conversations (assistant.go) and the router it reads and writes through.
	assist   *assistant.Assistant
	instance assistant.Instance
	inner    http.Handler

	testMails     testLimit
	testPushes    testLimit
	calendarLimit calendarLimit
	jobs          []job
}

// New wires the API. web is the built frontend or nil (then a placeholder page is served).
func New(cfg *config.Config, st *store.Store, hub *events.Hub, authSvc *auth.Service, log *slog.Logger, web fs.FS) *API {
	if cfg.DefaultLocale != "" && cfg.DefaultTimezone != "" {
		st.SetDefaults(cfg.DefaultLocale, cfg.DefaultTimezone)
	}
	settings := assistant.OpenSettings(cfg.DataDir, assistant.Options{Location: cfg.AssistantLocation(), MaxUploadMB: cfg.MaxUploadMB, Log: func(format string, args ...any) {
		log.Warn(fmt.Sprintf(format, args...))
	}})
	if len(cfg.Admins) == 0 {
		log.Info("no admins are named (BEE_ADMINS): nobody can set up the assistant, it stays off")
	}
	mails := mail.New(cfg, st, log)
	return &API{cfg: cfg, store: st, hub: hub, auth: authSvc, log: log, web: web, mail: mails, push: push.New(cfg, st, mails, log), assistantSettings: settings,
		wiki: wiki.New(cfg.WikiDir(), cfg.BaseURL, st, log, wiki.Remote{
			URL: cfg.WikiRemoteURL, Token: cfg.WikiRemoteToken, SSHKey: cfg.WikiRemoteSSHKey, KnownHosts: cfg.WikiKnownHosts(),
		})}
}

// HandlerFunc is a handler that reports failure by returning an error: an *httpx.Error for
// the contract's errors, store.ErrNotFound for a 404, anything else for a 500.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// route registers an API handler. The pattern is relative to /api/v1, in the form of
// net/http: "GET /projects/{id}". All routes registered this way require a session; the
// user is in the context (currentUser).
func (a *API) route(mux *http.ServeMux, pattern string, h HandlerFunc) {
	method, path, ok := cutPattern(pattern)
	if !ok {
		panic("api: route pattern must be \"METHOD /path\": " + pattern)
	}
	mux.HandleFunc(method+" "+Prefix+path, func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			writeError(w, r, err)
		}
	})
}

func cutPattern(pattern string) (method, path string, ok bool) {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == ' ' {
			method, path = pattern[:i], pattern[i+1:]
			return method, path, method != "" && len(path) > 0 && path[0] == '/'
		}
	}
	return "", "", false
}

// writeError sends an error from a handler; store.ErrNotFound becomes the contract's 404.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var he *httpx.Error
	if !errors.As(err, &he) && errors.Is(err, store.ErrNotFound) {
		err = httpx.NotFound("not found")
	}
	httpx.WriteError(w, r, err)
}

// Handler builds the complete HTTP handler: /api/v1/*, /auth/*, /calendar/*, /healthz, /licenses.txt,
// /guide/* and the SPA.
// Features add their routes in their file's register…Routes method, not here.
func (a *API) Handler() http.Handler {
	api := http.NewServeMux()
	a.registerSessionRoutes(api)
	a.registerEventRoutes(api)
	a.registerProjectRoutes(api)
	a.registerStatusRoutes(api)
	a.registerLabelRoutes(api)
	a.registerTaskRoutes(api)
	a.registerTrashRoutes(api)
	a.registerDependencyRoutes(api)
	a.registerSearchRoutes(api)
	a.registerCommentRoutes(api)
	a.registerActivityRoutes(api)
	a.registerAttachmentRoutes(api)
	a.registerTodoRoutes(api)
	a.registerGraphRoutes(api)
	a.registerTimelineRoutes(api)
	a.registerShoppingRoutes(api)
	a.registerDecisionRoutes(api)
	a.registerContractorRoutes(api)
	a.registerCommissionRoutes(api)
	a.registerCostRoutes(api)
	a.registerNotificationRoutes(api)
	a.registerWatchRoutes(api)
	a.registerSettingsRoutes(api)
	a.registerCalendarRoutes(api)
	a.registerPushRoutes(api)
	a.registerInstanceRoutes(api)
	a.registerWikiRoutes(api)
	a.registerAssistantConfigRoutes(api)
	a.registerAssistantRoutes(api)
	a.inner = jsonMux(api)

	authMux := http.NewServeMux()
	a.auth.Register(authMux)

	root := http.NewServeMux()
	root.Handle("/api/", a.auth.CSRF(a.auth.RequireUser(jsonMux(api))))
	// Outside the session and the same-origin rule on purpose; see handleUnsubscribe.
	root.HandleFunc("GET "+mail.UnsubscribePath, a.handleUnsubscribe)
	root.HandleFunc("POST "+mail.UnsubscribePath, a.handleUnsubscribe)
	// Without a session, too: the token in the address is the authority; see handleCalendar.
	root.HandleFunc("GET "+calendarPath+"{file}", a.handleCalendar)
	root.Handle("/auth/", a.auth.CSRF(jsonMux(authMux)))
	a.mountFakeLLM(root)
	root.HandleFunc("GET /healthz", a.handleHealth)
	root.HandleFunc("GET /licenses.txt", licenses.Serve)
	root.HandleFunc("GET /guide/", handleGuide)
	root.Handle("/", newSPAHandler(a.web, a.cfg.BaseURL))

	return a.recoverer(a.requestLog(securityHeaders(root)))
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.store.DB().PingContext(ctx); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// job is a periodic background task.
type job struct {
	name  string
	every time.Duration
	fn    func(ctx context.Context) error
}

// addJob registers a periodic background task (a cleanup, say). Call it from a
// register…Routes method; the jobs start with Start. fn runs once shortly after the start and
// then every interval; an error is logged and the job goes on.
func (a *API) addJob(name string, every time.Duration, fn func(ctx context.Context) error) {
	a.jobs = append(a.jobs, job{name, every, fn})
}

// Start opens the wiki and runs the queues of mail and push and the background jobs until ctx is cancelled. Call
// it after Handler.
func (a *API) Start(ctx context.Context) {
	a.wiki.Start(ctx)
	go a.mail.Run(ctx)
	go a.push.Run(ctx)
	a.startAssistant(ctx)
	a.addJob("expired sessions", time.Hour, func(ctx context.Context) error {
		_, err := a.store.DeleteExpiredSessions(ctx)
		return err
	})
	for _, j := range a.jobs {
		go func() {
			timer := time.NewTimer(10 * time.Second)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
				if err := j.fn(ctx); err != nil && ctx.Err() == nil {
					a.log.Error("background job failed", "job", j.name, "err", err)
				}
				timer.Reset(j.every)
			}
		}()
	}
}
