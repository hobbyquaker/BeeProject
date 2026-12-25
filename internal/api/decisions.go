package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Limits of a decision and its options, in characters.
const (
	maxDecisionTitle = 300 // the question and an option's title
	maxDecisionText  = 20000
)

// Decisions (docs/api.md, Decisions). Roadmap item 21.
func (a *API) registerDecisionRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /tasks/{id}/decisions", a.listDecisions)
	a.route(mux, "POST /tasks/{id}/decisions", a.createDecision)
	a.route(mux, "PATCH /decisions/{id}", a.updateDecision)
	a.route(mux, "DELETE /decisions/{id}", a.deleteDecision)
	a.route(mux, "POST /decisions/{id}/options", a.addDecisionOption)
	a.route(mux, "PUT /decisions/{id}/options/order", a.orderDecisionOptions)
	a.route(mux, "PATCH /decision-options/{id}", a.updateDecisionOption)
	a.route(mux, "DELETE /decision-options/{id}", a.deleteDecisionOption)
	a.route(mux, "POST /decisions/{id}/decide", a.decide)
	a.route(mux, "POST /decisions/{id}/reopen", a.reopenDecision)
	a.route(mux, "GET /projects/{id}/decisions", a.projectDecisions)
}

type decisionInput struct {
	Question httpx.Optional[string] `json:"question"`
	Context  httpx.Optional[string] `json:"context"`
}

// check puts the fields that are present into f and validates the result.
func (in *decisionInput) check(v *httpx.Validator, f *store.DecisionFields) {
	applyDecisionTitle(v, "question", in.Question, &f.Question)
	applyDecisionText(v, "context", in.Context, &f.Context)
}

func (in *decisionInput) apply(f *store.DecisionFields) error {
	var v httpx.Validator
	in.check(&v, f)
	return v.Err()
}

type decisionOptionInput struct {
	Title       httpx.Optional[string] `json:"title"`
	Description httpx.Optional[string] `json:"description"`
	PriceCents  httpx.Optional[int64]  `json:"price_cents"`
}

// apply puts the fields that are present into f and validates the result.
func (in *decisionOptionInput) apply(f *store.DecisionOptionFields) error {
	var v httpx.Validator
	applyDecisionTitle(&v, "title", in.Title, &f.Title)
	applyDecisionText(&v, "description", in.Description, &f.Description)
	if in.PriceCents.Set {
		f.PriceCents = in.PriceCents.Ptr()
		v.Check(in.PriceCents.Value >= 0, "price_cents", "must not be negative")
		v.Check(in.PriceCents.Value <= maxCents, "price_cents", "is too large")
	}
	return v.Err()
}

func applyDecisionTitle(v *httpx.Validator, field string, in httpx.Optional[string], dst *string) {
	if in.Set {
		*dst = strings.TrimSpace(in.Value)
	}
	if v.Check(*dst != "", field, "is required") {
		checkTextLength(v, field, *dst, maxDecisionTitle)
	}
}

func applyDecisionText(v *httpx.Validator, field string, in httpx.Optional[string], dst **string) {
	if !in.Set {
		return
	}
	if *dst = optionalText(in); *dst != nil {
		checkTextLength(v, field, **dst, maxDecisionText)
	}
}

func (a *API) listDecisions(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleViewer)
	if err != nil {
		return err
	}
	list, err := a.store.TaskDecisions(r.Context(), a.store.DB(), taskID)
	if err != nil {
		return err
	}
	decisions := make([]*store.Decision, len(list))
	for i := range list {
		decisions[i] = &list[i]
	}
	if err := a.store.AttachDependents(r.Context(), a.store.DB(), currentUser(r).ID, decisions...); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createDecision(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in struct {
		decisionInput
		Options   []decisionOptionInput `json:"options"`
		TaskWaits bool                  `json:"task_waits"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var (
		v       httpx.Validator
		f       store.DecisionFields
		options = make([]store.DecisionOptionFields, len(in.Options))
	)
	in.check(&v, &f)
	v.Check(len(options) <= store.MaxDecisionOptions, "options", fmt.Sprintf("must be at most %d", store.MaxDecisionOptions))
	for i := range in.Options {
		var he *httpx.Error
		if err := in.Options[i].apply(&options[i]); errors.As(err, &he) {
			v.Add("options", fmt.Sprintf("option %d: %s", i+1, he.Message))
		}
	}
	if err := v.Err(); err != nil {
		return err
	}
	d, err := a.store.CreateDecision(r.Context(), currentUser(r).ID, taskID, f, options, in.TaskWaits)
	return a.writeDecision(w, r, http.StatusCreated, d, err)
}

// writeDecision ends a request that changed a decision: it sends the decision, or turns the
// store's error into the contract's.
func (a *API) writeDecision(w http.ResponseWriter, r *http.Request, status int, d *store.Decision, err error) error {
	switch {
	case errors.Is(err, store.ErrNotAnOption):
		return httpx.Invalid("option_id", "is not an option of this decision")
	case errors.Is(err, store.ErrOptionOrder):
		return httpx.Invalid("ids", "must hold every option of the decision exactly once")
	case errors.Is(err, store.ErrOptionChosen):
		return httpx.Conflict("the chosen option cannot be deleted; reopen the decision or choose another one first")
	case errors.Is(err, store.ErrTooManyOptions):
		return httpx.Conflict("a decision has at most %d options", store.MaxDecisionOptions)
	case err != nil:
		return err
	}
	if err := a.store.AttachDependents(r.Context(), a.store.DB(), currentUser(r).ID, d); err != nil {
		return err
	}
	httpx.WriteJSON(w, status, d)
	return nil
}

// pathDecision reads the {id} path value as a decision id and checks that the caller may
// change it. An unknown decision and one in a project of others are the same 404.
func (a *API) pathDecision(r *http.Request) (int64, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return 0, err
	}
	return id, a.requireDecision(r, id, "decision not found")
}

// pathDecisionOption does the same for the id of an option.
func (a *API) pathDecisionOption(r *http.Request) (decisionID, optionID int64, err error) {
	const missing = "decision option not found"
	if optionID, err = httpx.PathID(r, "id"); err != nil {
		return 0, 0, err
	}
	decisionID, err = a.store.DecisionOfOption(r.Context(), a.store.DB(), optionID)
	if errors.Is(err, store.ErrNotFound) {
		return 0, 0, httpx.NotFound(missing)
	}
	if err != nil {
		return 0, 0, err
	}
	return decisionID, optionID, a.requireDecision(r, decisionID, missing)
}

func (a *API) requireDecision(r *http.Request, id int64, missing string) error {
	d, err := a.store.Decision(r.Context(), a.store.DB(), id)
	if err == nil {
		_, _, err = a.requireTaskRole(r, d.TaskID, store.RoleMember)
	}
	var he *httpx.Error
	if errors.Is(err, store.ErrNotFound) || errors.As(err, &he) && he.Code == httpx.CodeNotFound {
		return httpx.NotFound("%s", missing)
	}
	return err
}

func (a *API) updateDecision(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathDecision(r)
	if err != nil {
		return err
	}
	var in decisionInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d, err := a.store.UpdateDecision(r.Context(), currentUser(r).ID, id, in.apply)
	return a.writeDecision(w, r, http.StatusOK, d, err)
}

func (a *API) deleteDecision(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathDecision(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteDecision(r.Context(), currentUser(r).ID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (a *API) addDecisionOption(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathDecision(r)
	if err != nil {
		return err
	}
	var in decisionOptionInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var f store.DecisionOptionFields
	if err := in.apply(&f); err != nil {
		return err
	}
	d, err := a.store.AddDecisionOption(r.Context(), currentUser(r).ID, id, f)
	return a.writeDecision(w, r, http.StatusOK, d, err)
}

func (a *API) orderDecisionOptions(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathDecision(r)
	if err != nil {
		return err
	}
	var in struct {
		IDs httpx.Optional[[]int64] `json:"ids"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if !in.IDs.HasValue() {
		return httpx.Invalid("ids", "is required")
	}
	d, err := a.store.OrderDecisionOptions(r.Context(), currentUser(r).ID, id, in.IDs.Value)
	return a.writeDecision(w, r, http.StatusOK, d, err)
}

func (a *API) updateDecisionOption(w http.ResponseWriter, r *http.Request) error {
	id, optionID, err := a.pathDecisionOption(r)
	if err != nil {
		return err
	}
	var in decisionOptionInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d, err := a.store.UpdateDecisionOption(r.Context(), currentUser(r).ID, id, optionID, in.apply)
	return a.writeDecision(w, r, http.StatusOK, d, err)
}

func (a *API) deleteDecisionOption(w http.ResponseWriter, r *http.Request) error {
	id, optionID, err := a.pathDecisionOption(r)
	if err != nil {
		return err
	}
	d, err := a.store.DeleteDecisionOption(r.Context(), currentUser(r).ID, id, optionID)
	return a.writeDecision(w, r, http.StatusOK, d, err)
}

func (a *API) decide(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathDecision(r)
	if err != nil {
		return err
	}
	var in struct {
		OptionID  httpx.Optional[int64]  `json:"option_id"`
		Rationale httpx.Optional[string] `json:"rationale"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var (
		v         httpx.Validator
		rationale *string
	)
	v.Check(in.OptionID.HasValue(), "option_id", "is required")
	applyDecisionText(&v, "rationale", in.Rationale, &rationale)
	if err := v.Err(); err != nil {
		return err
	}
	d, err := a.store.Decide(r.Context(), currentUser(r).ID, id, in.OptionID.Value, in.Rationale.Set, rationale)
	return a.writeDecision(w, r, http.StatusOK, d, err)
}

func (a *API) reopenDecision(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathDecision(r)
	if err != nil {
		return err
	}
	d, err := a.store.ReopenDecision(r.Context(), currentUser(r).ID, id)
	return a.writeDecision(w, r, http.StatusOK, d, err)
}

func (a *API) projectDecisions(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	var open, decided bool
	switch r.URL.Query().Get("state") {
	case "", store.DecisionOpen:
		open = true
	case store.DecisionDecided:
		decided = true
	case "all":
		open, decided = true, true
	default:
		return httpx.BadRequest("state must be open, decided or all")
	}
	list, err := a.store.ProjectDecisions(r.Context(), a.store.DB(), projectID, open, decided)
	if err != nil {
		return err
	}
	decisions := make([]*store.Decision, len(list))
	for i := range list {
		decisions[i] = &list[i].Decision
	}
	if err := a.store.AttachDependents(r.Context(), a.store.DB(), currentUser(r).ID, decisions...); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}
