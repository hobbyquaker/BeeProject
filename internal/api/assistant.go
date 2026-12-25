package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/auth"
	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/llm"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// The assistant's conversations, proposals and memory (docs/api.md, Assistant; roadmap item 72).
// A message starts a turn in the server (202); its steps are read as events, as a server-sent
// event stream or (without Accept: text/event-stream) as a long poll. Everything belongs to the
// signed-in user: another user's conversation is a 404 like one that does not exist.

// assistantLongPoll is how long the events route waits for something new without a stream.
var assistantLongPoll = 25 * time.Second

func (a *API) registerAssistantRoutes(mux *http.ServeMux) {
	a.assist = a.newAssistant()
	a.route(mux, "GET /assistant/conversations", a.listConversations)
	a.route(mux, "POST /assistant/conversations", a.createConversation)
	a.route(mux, "GET /assistant/conversations/{id}", a.getConversation)
	a.route(mux, "PATCH /assistant/conversations/{id}", a.renameConversation)
	a.route(mux, "DELETE /assistant/conversations/{id}", a.deleteConversation)
	a.route(mux, "POST /assistant/conversations/{id}/messages", a.sendMessage)
	a.route(mux, "POST /assistant/conversations/{id}/cancel", a.cancelTurn)
	a.route(mux, "GET /assistant/conversations/{id}/events", a.conversationEvents)
	a.route(mux, "POST /assistant/conversations/{id}/proposals/{proposal}/{action}", a.proposalAction)
	a.route(mux, "POST /assistant/conversations/{id}/note-events/{seq}/undo", a.undoNoteEvent)
	a.route(mux, "POST /assistant/conversations/{id}/pending-notes/{pending}/{action}", a.pendingNoteAction)
	a.route(mux, "POST /assistant/attachments", a.uploadAssistantAttachment)
	a.route(mux, "GET /assistant/attachments/{id}/{form}", a.serveAssistantAttachment)
	a.route(mux, "DELETE /assistant/attachments/{id}", a.deleteAssistantAttachment)
	a.route(mux, "GET /assistant/notes", a.listNotes)
	a.route(mux, "POST /assistant/notes", a.addNote)
	a.route(mux, "PATCH /assistant/notes/{id}", a.editNote)
	a.route(mux, "DELETE /assistant/notes/{id}", a.deleteNote)
	a.route(mux, "DELETE /assistant/notes", a.clearNotes)
	a.route(mux, "GET /assistant/instructions", a.getInstructions)
	a.route(mux, "PUT /assistant/instructions", a.setInstructions)
	a.route(mux, "GET /assistant/prompt", a.assistantPrompt)
}

// newAssistant makes the conversations' side of the assistant: it reads and writes through this
// API as the user who asks.
func (a *API) newAssistant() *assistant.Assistant {
	return assistant.New(assistant.Setup{
		Instance: liveInstance{a},
		Store:    a.store,
		Backend:  assistantBackend{a},
		Applier:  &assistantApplier{a},
		Files:    assistantFiles{a},
		Log:      a.log,
	})
}

// startAssistant ends what a restart interrupted and stops the turns when the server stops (open
// event streams of running turns would keep the shutdown waiting).
func (a *API) startAssistant(ctx context.Context) {
	if a.assist == nil {
		return
	}
	if err := a.assist.Start(ctx); err != nil {
		a.log.Error("assistant: interrupted conversations could not be ended", "err", err)
	}
	go func() {
		<-ctx.Done()
		a.assist.Close()
	}()
}

// Close ends what runs in the background and has to be written before the database closes: the
// assistant's turns. Call it when the server has stopped serving.
func (a *API) Close() {
	if a.assist != nil {
		a.assist.Close()
	}
}

// conversationError turns the assistant's refusals into the contract's errors. The code is the
// assistant's own (docs/api.md lists them), so the page can say it in plain words.
func conversationError(err error) error {
	var ae *assistant.Error
	var le *llm.Error
	switch {
	case errors.As(err, &ae):
		status := map[string]int{
			assistant.CodeNotFound: http.StatusNotFound, assistant.CodeBusy: http.StatusConflict, assistant.CodeNotReady: http.StatusConflict,
			assistant.CodeFull: http.StatusConflict, assistant.CodeState: http.StatusConflict, assistant.CodeOff: http.StatusConflict,
			assistant.CodeLimit: http.StatusTooManyRequests,
		}[ae.Code]
		if status == 0 {
			status = http.StatusUnprocessableEntity
		}
		return &httpx.Error{Status: status, Code: ae.Code, Message: ae.Msg}
	case errors.As(err, &le):
		return &httpx.Error{Status: http.StatusBadGateway, Code: le.Code, Message: le.Msg}
	}
	return err
}

func (a *API) conversation(r *http.Request) (*assistant.Conversation, error) {
	c, err := a.assist.Get(r.Context(), currentUser(r).ID, r.PathValue("id"))
	return c, conversationError(err)
}

func (a *API) listConversations(w http.ResponseWriter, r *http.Request) error {
	list, err := a.assist.List(r.Context(), currentUser(r).ID)
	if err != nil {
		return conversationError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversations": list, "ready": a.assist.Ready()})
	return nil
}

func (a *API) createConversation(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Lang string `json:"lang"`
		// From is a conversation of the same user that the new one continues, with its texts.
		From string `json:"from"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, err := a.assist.Create(r.Context(), currentUser(r).ID, in.Lang, in.From)
	if err != nil {
		return conversationError(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, a.assist.View(c))
	return nil
}

// conversationDetail is a conversation with what the page needs to draw it besides the events.
type conversationDetail struct {
	assistant.View
	Proposals    []assistant.Proposal    `json:"proposals"`
	PendingNotes []assistant.PendingNote `json:"pending_notes"`
}

func (a *API) getConversation(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, conversationDetail{a.assist.View(c), c.Proposals(), c.PendingNotes()})
	return nil
}

func (a *API) renameConversation(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if err := a.assist.Rename(r.Context(), c, in.Title); err != nil {
		return conversationError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, a.assist.View(c))
	return nil
}

func (a *API) deleteConversation(w http.ResponseWriter, r *http.Request) error {
	if err := a.assist.Delete(r.Context(), currentUser(r).ID, r.PathValue("id")); err != nil {
		return conversationError(err)
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) sendMessage(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	var in struct {
		Text string `json:"text"`
		// Attachments are the ids of uploaded files, in their order.
		Attachments []string          `json:"attachments"`
		Context     assistant.Context `json:"context"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if err := a.assist.Send(r.Context(), c, in.Text, in.Attachments, in.Context); err != nil {
		return conversationError(err)
	}
	httpx.WriteJSON(w, http.StatusAccepted, a.assist.View(c))
	return nil
}

func (a *API) cancelTurn(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	c.Stop()
	httpx.WriteJSON(w, http.StatusOK, a.assist.View(c))
	return nil
}

// conversationEvents answers the events after ?after=n: as a stream while a turn runs (the
// stream ends with the turn), or as one JSON answer that waits up to assistantLongPoll for
// something new.
func (a *API) conversationEvents(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	after := 0
	if s := r.URL.Query().Get("after"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return httpx.BadRequest("after is the number of an event")
		}
		after = n
	}
	if id := r.Header.Get("Last-Event-ID"); id != "" {
		if n, err := strconv.Atoi(id); err == nil && n > after {
			after = n
		}
	}
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		ctx, cancel := context.WithTimeout(r.Context(), assistantLongPoll)
		defer cancel()
		evs, running := c.Events(ctx, after, true)
		if evs == nil {
			evs = []assistant.Event{}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"events": evs, "running": running})
		return nil
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // asks a proxy in front not to collect the answer
	w.WriteHeader(http.StatusOK)
	write := func(evs []assistant.Event) {
		for _, e := range evs {
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "id: %d\ndata: %s\n\n", e.Seq, b)
			after = e.Seq
		}
		rc.Flush() //nolint:errcheck // a client that went away ends the loop below
	}
	// a comment first, so a proxy that waits for the first bytes passes the headers on
	fmt.Fprint(w, ": stream\n\n")
	rc.Flush() //nolint:errcheck
	for {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		evs, running := c.Events(ctx, after, true)
		cancel()
		write(evs)
		if r.Context().Err() != nil {
			return nil
		}
		if !running {
			// the rest that came with the end, then the stream ends
			rest, _ := c.Events(r.Context(), after, false)
			write(rest)
			fmt.Fprint(w, "event: end\ndata: {}\n\n")
			rc.Flush() //nolint:errcheck
			return nil
		}
		if len(evs) == 0 {
			fmt.Fprint(w, ": keep-alive\n\n")
			rc.Flush() //nolint:errcheck
		}
	}
}

func (a *API) proposalAction(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	var p assistant.Proposal
	id := r.PathValue("proposal")
	switch r.PathValue("action") {
	case "apply":
		p, err = a.assist.Apply(r.Context(), c, id)
	case "discard":
		p, err = a.assist.Discard(c, id)
	case "undo":
		p, err = a.assist.Undo(r.Context(), c, id)
	default:
		return httpx.NotFound("no such endpoint")
	}
	if err != nil {
		// a failed apply or undo still answers with the card, which says why
		var ae *assistant.Error
		if errors.As(err, &ae) && ae.Code == assistant.CodeInvalid && p.ID != "" {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error":    &httpx.Error{Code: "apply_failed", Message: ae.Msg},
				"proposal": p,
			})
			return nil
		}
		return conversationError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *API) undoNoteEvent(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	seq, err := strconv.Atoi(r.PathValue("seq"))
	if err != nil {
		return httpx.NotFound("not found")
	}
	if err := a.assist.UndoNote(r.Context(), c, seq); err != nil {
		return conversationError(err)
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) pendingNoteAction(w http.ResponseWriter, r *http.Request) error {
	c, err := a.conversation(r)
	if err != nil {
		return err
	}
	action := r.PathValue("action")
	if action != "confirm" && action != "decline" {
		return httpx.NotFound("no such endpoint")
	}
	if err := a.assist.ResolvePending(r.Context(), c, r.PathValue("pending"), action == "confirm"); err != nil {
		return conversationError(err)
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) listNotes(w http.ResponseWriter, r *http.Request) error {
	uid := currentUser(r).ID
	personal, shared, err := a.assist.Notes(r.Context(), uid)
	if err != nil {
		return conversationError(err)
	}
	us, err := a.assist.UserSettings(r.Context(), uid)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"personal": personal, "shared": shared,
		"personal_enabled": us.Notes, "shared_enabled": a.assistantInstance().Access().SharedNotes,
		"max_notes": assistant.MaxNotes, "max_length": assistant.MaxNoteLen,
	})
	return nil
}

func (a *API) addNote(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Scope string `json:"scope"`
		Text  string `json:"text"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	n, err := a.assist.AddNote(r.Context(), currentUser(r).ID, in.Scope, in.Text)
	if err != nil {
		return conversationError(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, n)
	return nil
}

func (a *API) editNote(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	n, err := a.assist.EditNote(r.Context(), currentUser(r).ID, id, in.Text)
	if err != nil {
		return conversationError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, n)
	return nil
}

func (a *API) deleteNote(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := a.assist.DeleteNote(r.Context(), currentUser(r).ID, id); err != nil {
		return conversationError(err)
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) clearNotes(w http.ResponseWriter, r *http.Request) error {
	if err := a.assist.ClearNotes(r.Context(), currentUser(r).ID, r.URL.Query().Get("scope")); err != nil {
		return conversationError(err)
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) getInstructions(w http.ResponseWriter, r *http.Request) error {
	us, err := a.assist.UserSettings(r.Context(), currentUser(r).ID)
	if err != nil {
		return err
	}
	// shared: the household's instructions, which admins set (item 74). Everybody may read what
	// shapes the answers they get; nobody changes them here.
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"instructions": us.Instructions, "notes": us.Notes, "max_length": assistant.MaxUserInstructions,
		"shared": a.assistantInstance().Access().SharedInstructions})
	return nil
}

func (a *API) setInstructions(w http.ResponseWriter, r *http.Request) error {
	uid := currentUser(r).ID
	us, err := a.assist.UserSettings(r.Context(), uid)
	if err != nil {
		return err
	}
	var in struct {
		Instructions *string `json:"instructions"`
		Notes        *bool   `json:"notes"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.Instructions != nil {
		us.Instructions = *in.Instructions
	}
	if in.Notes != nil {
		us.Notes = *in.Notes
	}
	if err := a.assist.SetUserSettings(r.Context(), uid, us); err != nil {
		return conversationError(err)
	}
	return a.getInstructions(w, r)
}

// assistantPrompt shows the system prompt a new conversation of the caller would get: what the
// assistant is told, for those who want to know.
func (a *API) assistantPrompt(w http.ResponseWriter, r *http.Request) error {
	text, err := a.assist.Prompt(r.Context(), currentUser(r).ID, r.URL.Query().Get("lang"))
	if err != nil {
		return conversationError(err)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(text))
	return nil
}

// inProcess sends a request to this API as a user, without the network: the handlers, their
// permission checks and their validation are the ones a browser reaches. This is the only way
// the assistant reads and writes. via marks what it writes as proposed by the assistant.
func (a *API) inProcess(ctx context.Context, userID int64, method, path string, body any, via bool) (int, []byte, error) {
	user, err := a.store.User(ctx, a.store.DB(), userID)
	if err != nil {
		return 0, nil, fmt.Errorf("the user is gone: %w", err)
	}
	if strings.HasPrefix(path, "/assistant") {
		return 0, nil, errors.New("the assistant does not call itself")
	}
	var reader *bytes.Reader
	contentType := "application/json"
	if up, ok := body.(*uploadBody); ok {
		reader, contentType = bytes.NewReader(up.data), up.contentType
	} else if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	ctx = auth.WithUser(ctx, user)
	if via {
		ctx = store.ViaAssistant(ctx)
	}
	req, err := http.NewRequestWithContext(ctx, method, Prefix+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	rec := &memoryResponse{header: http.Header{}}
	a.inner.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.status >= 300 && rec.status < 400 {
		// the router answers an unclean path with a redirect: not an answer of the API
		return rec.status, nil, &assistant.APIError{Status: http.StatusNotFound, Code: httpx.CodeNotFound, Message: "not found"}
	}
	if rec.status >= 400 {
		var env struct {
			Error struct {
				Code    string            `json:"code"`
				Message string            `json:"message"`
				Fields  map[string]string `json:"fields"`
			} `json:"error"`
		}
		_ = json.Unmarshal(rec.body.Bytes(), &env)
		return rec.status, rec.body.Bytes(), &assistant.APIError{Status: rec.status, Code: env.Error.Code, Message: env.Error.Message, Fields: env.Error.Fields}
	}
	return rec.status, rec.body.Bytes(), nil
}

// memoryResponse collects a handler's answer.
type memoryResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (m *memoryResponse) Header() http.Header { return m.header }
func (m *memoryResponse) WriteHeader(code int) {
	if m.status == 0 {
		m.status = code
	}
}
func (m *memoryResponse) Write(p []byte) (int, error) {
	if m.status == 0 {
		m.status = http.StatusOK
	}
	return m.body.Write(p)
}

// assistantBackend is the tools' view of the API: GET, as the user. Nothing else.
type assistantBackend struct{ a *API }

func (b assistantBackend) Get(ctx context.Context, userID int64, path string) (json.RawMessage, error) {
	_, body, err := b.a.inProcess(ctx, userID, http.MethodGet, path, nil, false)
	if err != nil {
		return nil, err
	}
	return body, nil
}
