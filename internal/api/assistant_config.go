package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/llm"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The assistant's instance settings (docs/api.md, Assistant; roadmap item 71): what every user
// may know (status) and what admins set (config, with the connection test and the model list).
// The conversations are in assistant.go (item 72).

// assistantUserAgent is sent to the providers: the product, nothing of the installation.
const assistantUserAgent = "BeeProject"

// eventAssistantStatus goes to everybody when an admin changed what users see of the assistant
// (it appeared, went away, or may do something else); the data is the new status.
const eventAssistantStatus = "assistant.status"

// FakeLLMPath is where the scripted model of the end-to-end tests is mounted (BEE_DEV_FAKE_LLM).
const FakeLLMPath = "/dev/fake-llm"

func (a *API) registerAssistantConfigRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /assistant/status", a.assistantStatus)
	a.route(mux, "GET /assistant/config", a.assistantConfig)
	a.route(mux, "PUT /assistant/config", a.putAssistantConfig)
	a.route(mux, "POST /assistant/models", a.assistantModels)
	a.route(mux, "POST /assistant/test", a.assistantTest)
}

// mountFakeLLM serves the scripted model for end-to-end tests. Outside the session: the
// "provider" is asked by the server itself, and the tests script it.
func (a *API) mountFakeLLM(root *http.ServeMux) {
	if !a.cfg.FakeLLM || !a.cfg.DevAuth {
		return
	}
	a.log.Warn("the scripted language model is mounted (BEE_DEV_FAKE_LLM): for tests only", "path", FakeLLMPath)
	root.Handle(FakeLLMPath+"/", http.StripPrefix(FakeLLMPath, fakellm.New(fakellm.Script{})))
	// "a new build was deployed": another system prompt and other tool descriptions for
	// conversations begun from now on, and nothing of the running ones left in memory (B-18)
	root.HandleFunc("POST /dev/assistant/new-build", func(w http.ResponseWriter, r *http.Request) {
		if a.assist != nil {
			mark := ""
			if m := r.URL.Query().Get("mark"); m != "" {
				mark = "\n\n(build " + m + ")"
			}
			a.assist.SetBuildMark(mark)
			a.assist.Forget()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// the bounds from which a conversation rolls over, so a test need not send a million tokens:
	// roll, cold and hard in tokens, life (of the provider's cache) in milliseconds; a bound that
	// is not named gets its real value back
	real := [3]int{assistant.RollContext, assistant.ColdContext, assistant.HardContext}
	life := assistant.CacheLife
	root.HandleFunc("POST /dev/assistant/bounds", func(w http.ResponseWriter, r *http.Request) {
		num := func(name string, def int) int {
			if n, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil && n > 0 {
				return n
			}
			return def
		}
		if a.assist != nil {
			a.assist.Forget() // no turn reads the bounds while they change
		}
		assistant.RollContext, assistant.ColdContext, assistant.HardContext = num("roll", real[0]), num("cold", real[1]), num("hard", real[2])
		assistant.CacheLife = time.Duration(num("life", int(life/time.Millisecond))) * time.Millisecond
		w.WriteHeader(http.StatusNoContent)
	})
}

// meBody is the caller: the user and whether they are an admin of the instance.
type meBody struct {
	*store.User
	Admin bool `json:"admin"`
}

// isAdmin reports whether the caller is an admin of the instance (BEE_ADMINS).
func (a *API) isAdmin(r *http.Request) bool { return a.cfg.IsAdmin(currentUser(r).Email) }

// requireAdmin refuses everybody who is not an admin of the instance.
func (a *API) requireAdmin(r *http.Request) error {
	if !a.isAdmin(r) {
		return httpx.Forbidden("only an admin of this BeeProject can do this")
	}
	return nil
}

// assistantError maps a refused setting to the contract's validation error.
func assistantError(err error) error {
	var ce *assistant.ConfigError
	if errors.As(err, &ce) {
		return httpx.Invalid(ce.Field, ce.Msg)
	}
	return err
}

func (a *API) assistantStatus(w http.ResponseWriter, r *http.Request) error {
	httpx.WriteJSON(w, http.StatusOK, a.assistantSettings.Status())
	return nil
}

func (a *API) assistantConfig(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireAdmin(r); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, a.assistantSettings.View())
	return nil
}

func (a *API) putAssistantConfig(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireAdmin(r); err != nil {
		return err
	}
	var in assistant.ConfigInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	before := a.assistantSettings.Status()
	if err := a.assistantSettings.Set(in); err != nil {
		return assistantError(err)
	}
	after := a.assistantSettings.Status()
	// who changed what, without any value: the log never holds a key or an address
	a.log.Info("assistant settings changed", "user_id", currentUser(r).ID, "providers", len(in.Providers), "ready", after.Ready,
		"write_access", after.WriteAccess, "wiki_access", after.WikiAccess, "web_access", after.WebAccess)
	if before.Ready != after.Ready || before.WriteAccess != after.WriteAccess || before.WikiAccess != after.WikiAccess ||
		before.WebAccess != after.WebAccess || before.SharedNotes != after.SharedNotes || !sameProvider(before.Provider, after.Provider) ||
		!slices.Equal(before.Attachments, after.Attachments) {
		a.hub.PublishToAll(eventAssistantStatus, after)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, a.assistantSettings.View())
	return nil
}

func sameProvider(x, y *assistant.StatusProvider) bool {
	if x == nil || y == nil {
		return x == y
	}
	return *x == *y
}

// assistantProvider reads the provider a connection test or a model list is about: the form's
// values, saved or not, with the stored key when the form sends none.
func (a *API) assistantProvider(w http.ResponseWriter, r *http.Request) (llm.Provider, assistant.ProviderConfig, error) {
	if err := a.requireAdmin(r); err != nil {
		return nil, assistant.ProviderConfig{}, err
	}
	var in struct {
		Provider assistant.ProviderInput `json:"provider"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return nil, assistant.ProviderConfig{}, err
	}
	p, err := a.assistantSettings.Resolve(in.Provider)
	if err != nil {
		return nil, p, assistantError(err)
	}
	// without the web tools: a test asks the model, not the web
	cfg := a.assistantSettings.LLMConfig(p, assistantUserAgent)
	cfg.Web = nil
	prov, err := llm.New(cfg)
	if err != nil {
		return nil, p, httpx.Invalid("base_url", err.Error())
	}
	return prov, p, nil
}

func (a *API) assistantModels(w http.ResponseWriter, r *http.Request) error {
	prov, p, err := a.assistantProvider(w, r)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, a.assistantSettings.Models(r.Context(), prov, p))
	return nil
}

// assistantTest sends one tiny request with one tool and says what failed: the address, the
// key, the model, tool support.
func (a *API) assistantTest(w http.ResponseWriter, r *http.Request) error {
	prov, p, err := a.assistantProvider(w, r)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, a.assistantSettings.Probe(r.Context(), prov, p))
	return nil
}
