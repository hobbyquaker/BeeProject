package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/mail"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Limits of a commission. The one on the amounts keeps every sum far away from the end of an int64.
const (
	maxCommissionTitle = 300
	maxCommissionNote  = 20000
	maxCommissionCents = maxCents
	maxPaymentNote     = 300
)

// Commissions (docs/api.md, Contractors and commissions).
func (a *API) registerCommissionRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /tasks/{id}/commissions", a.listCommissions)
	a.route(mux, "POST /tasks/{id}/commissions", a.createCommission)
	a.route(mux, "PATCH /commissions/{id}", a.updateCommission)
	a.route(mux, "DELETE /commissions/{id}", a.deleteCommission)
	a.route(mux, "GET /projects/{id}/commissions", a.projectCommissions)
	a.route(mux, "POST /commissions/{id}/payments", a.createPayment)
	a.route(mux, "PATCH /commission-payments/{id}", a.updatePayment)
	a.route(mux, "DELETE /commission-payments/{id}", a.deletePayment)
}

// commissionInput is the body of create and update.
type commissionInput struct {
	TaskID               httpx.Optional[int64]  `json:"task_id"` // only for update
	Title                httpx.Optional[string] `json:"title"`
	ContractorID         httpx.Optional[int64]  `json:"contractor_id"`
	State                httpx.Optional[string] `json:"state"`
	QuoteCents           httpx.Optional[int64]  `json:"quote_cents"`
	FinalCents           httpx.Optional[int64]  `json:"final_cents"`
	Paid                 httpx.Optional[bool]   `json:"paid"`
	AppointmentStart     httpx.Optional[string] `json:"appointment_start"`
	AppointmentEnd       httpx.Optional[string] `json:"appointment_end"`
	AppointmentStartTime httpx.Optional[string] `json:"appointment_start_time"`
	AppointmentEndTime   httpx.Optional[string] `json:"appointment_end_time"`
	Note                 httpx.Optional[string] `json:"note"`
}

// apply puts the fields that are present into f and validates the result.
func (in *commissionInput) apply(f *store.CommissionFields) error {
	var v httpx.Validator
	if in.TaskID.Set {
		f.TaskID = in.TaskID.Value
		v.Check(!in.TaskID.Null, "task_id", "is required")
	}
	if in.Title.Set {
		f.Title = strings.TrimSpace(in.Title.Value) // null and empty: it stands for its task
	}
	checkTextLength(&v, "title", f.Title, maxCommissionTitle)
	if in.ContractorID.Set {
		f.ContractorID = in.ContractorID.Ptr()
	}
	if in.State.Set {
		f.State = in.State.Value
		v.Check(slices.Contains(store.CommissionStates, f.State), "state", "must be one of "+strings.Join(store.CommissionStates, ", "))
	}
	cents := func(field string, in httpx.Optional[int64], to **int64) {
		if in.Set {
			*to = in.Ptr()
			v.Check(in.Value >= 0, field, "must not be negative")
			v.Check(in.Value <= maxCommissionCents, field, "is too large")
		}
	}
	cents("quote_cents", in.QuoteCents, &f.QuoteCents)
	cents("final_cents", in.FinalCents, &f.FinalCents)

	if in.Paid.Set {
		v.Check(!in.Paid.Null, "paid", "must be true or false")
		v.Check(!in.Paid.Value || f.State == store.CommissionCommissioned || f.State == store.CommissionDone,
			"paid", "is only possible once it is commissioned")
		f.Paid = in.Paid.Ptr()
	}

	date := func(field string, in httpx.Optional[string], to **string) {
		if in.Set {
			*to = in.Ptr()
			v.Check(in.Null || store.ValidDate(in.Value), field, msgWrongDate)
		}
	}
	date("appointment_start", in.AppointmentStart, &f.AppointmentStart)
	date("appointment_end", in.AppointmentEnd, &f.AppointmentEnd)
	if f.AppointmentEnd != nil && v.Check(f.AppointmentStart != nil, "appointment_start", "is required with an end") {
		v.Check(*f.AppointmentStart <= *f.AppointmentEnd, "appointment_end", "must not be before the start")
	}
	in.applyTimes(f, &v)

	if in.Note.Set {
		if f.Note = optionalText(in.Note); f.Note != nil {
			checkTextLength(&v, "note", *f.Note, maxCommissionNote)
		}
	}
	return v.Err()
}

// applyTimes puts the times of day into f, after its dates. A time that this request does not name goes
// away when the new dates leave no place for it, without an error: a client that knows only dates can
// remove or move an appointment as ever.
func (in *commissionInput) applyTimes(f *store.CommissionFields, v *httpx.Validator) {
	clock := func(field string, in httpx.Optional[string], to **string) {
		if in.Set {
			*to = in.Ptr()
			v.Check(in.Null || mail.ValidClock(in.Value), field, "must be a time of day (HH:MM)")
		}
	}
	clock("appointment_start_time", in.AppointmentStartTime, &f.AppointmentStartTime)
	clock("appointment_end_time", in.AppointmentEndTime, &f.AppointmentEndTime)

	if f.AppointmentStart == nil {
		v.Check(!in.AppointmentStartTime.HasValue() && !in.AppointmentEndTime.HasValue(), "appointment_start", "is required with a time")
		f.AppointmentStartTime, f.AppointmentEndTime = nil, nil
	}
	if f.AppointmentStartTime == nil && f.AppointmentStart != nil {
		v.Check(!in.AppointmentEndTime.HasValue(), "appointment_start_time", "is required with an end time")
		f.AppointmentEndTime = nil
	}
	oneDay := f.AppointmentStart != nil && (f.AppointmentEnd == nil || *f.AppointmentEnd == *f.AppointmentStart)
	if oneDay && f.AppointmentEndTime != nil && *f.AppointmentEndTime <= *f.AppointmentStartTime {
		v.Check(!in.AppointmentStartTime.HasValue() && !in.AppointmentEndTime.HasValue(), "appointment_end_time", "must be after the start")
		f.AppointmentEndTime = nil
	}
}

func (a *API) listCommissions(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleViewer)
	if err != nil {
		return err
	}
	includeSubtasks, err := httpx.QueryBool(r, "include_subtasks", false)
	if err != nil {
		return err
	}
	load := a.store.TaskCommissions
	if includeSubtasks {
		load = a.store.TaskAndSubtaskCommissions
	}
	list, err := load(r.Context(), a.store.DB(), taskID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createCommission(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in commissionInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	in.TaskID.Set = false // the path says which one
	// null means "the default" for a new commission.
	in.State.Set = in.State.HasValue()
	in.Paid.Set = in.Paid.HasValue()
	f := store.CommissionFields{State: store.CommissionPlanned}
	if err := in.apply(&f); err != nil {
		return err
	}
	c, err := a.store.CreateCommission(r.Context(), currentUser(r).ID, taskID, f)
	if err != nil {
		return commissionError(err)
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

func commissionError(err error) error {
	if errors.Is(err, store.ErrCommissionTask) {
		// The same for an unknown task and one in a project the caller may not know.
		return httpx.Invalid("task_id", "must be a task of the same project")
	}
	if errors.Is(err, store.ErrUnknownContractor) {
		return httpx.Invalid("contractor_id", "does not exist")
	}
	return err
}

// pathCommission reads the {id} path value as a commission id and checks that the caller may
// change it. An unknown commission and one in a project of others are the same 404.
func (a *API) pathCommission(r *http.Request) (int64, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return 0, err
	}
	c, err := a.store.Commission(r.Context(), a.store.DB(), id)
	if err == nil {
		_, _, err = a.requireTaskRole(r, c.TaskID, store.RoleMember)
	}
	var he *httpx.Error
	if errors.Is(err, store.ErrNotFound) || errors.As(err, &he) && he.Code == httpx.CodeNotFound {
		return 0, httpx.NotFound("commission not found")
	}
	return id, err
}

func (a *API) updateCommission(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathCommission(r)
	if err != nil {
		return err
	}
	var in commissionInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, err := a.store.UpdateCommission(r.Context(), currentUser(r).ID, id, in.apply)
	if err != nil {
		return commissionError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

func (a *API) deleteCommission(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathCommission(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteCommission(r.Context(), currentUser(r).ID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// Payments.

type paymentInput struct {
	AmountCents httpx.Optional[int64]  `json:"amount_cents"`
	Date        httpx.Optional[string] `json:"date"`
	Note        httpx.Optional[string] `json:"note"`
}

func (in *paymentInput) apply(p *store.Payment) error {
	var v httpx.Validator
	if in.AmountCents.Set {
		p.AmountCents = in.AmountCents.Value
		if v.Check(!in.AmountCents.Null, "amount_cents", "is required") {
			v.Check(p.AmountCents >= 0, "amount_cents", "must not be negative")
			v.Check(p.AmountCents <= maxCommissionCents, "amount_cents", "is too large")
		}
	}
	if in.Date.Set {
		p.Date = in.Date.Value
		v.Check(store.ValidDate(p.Date), "date", msgWrongDate)
	}
	if in.Note.Set {
		if p.Note = optionalText(in.Note); p.Note != nil {
			checkTextLength(&v, "note", *p.Note, maxPaymentNote)
		}
	}
	return v.Err()
}

func (a *API) createPayment(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathCommission(r)
	if err != nil {
		return err
	}
	var in paymentInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if !in.AmountCents.HasValue() {
		return httpx.Invalid("amount_cents", "is required")
	}
	in.Date.Set = in.Date.HasValue() // null means today
	p := store.Payment{Date: time.Now().Format(store.DateFormat)}
	if err := in.apply(&p); err != nil {
		return err
	}
	if err := a.store.AddPayment(r.Context(), currentUser(r).ID, id, &p); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
	return nil
}

// pathPayment is pathCommission for the id of a payment.
func (a *API) pathPayment(r *http.Request) (int64, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return 0, err
	}
	taskID, err := a.store.PaymentTaskID(r.Context(), a.store.DB(), id)
	if err == nil {
		_, _, err = a.requireTaskRole(r, taskID, store.RoleMember)
	}
	var he *httpx.Error
	if errors.Is(err, store.ErrNotFound) || errors.As(err, &he) && he.Code == httpx.CodeNotFound {
		return 0, httpx.NotFound("payment not found")
	}
	return id, err
}

func (a *API) updatePayment(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathPayment(r)
	if err != nil {
		return err
	}
	var in paymentInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := a.store.UpdatePayment(r.Context(), currentUser(r).ID, id, in.apply)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (a *API) deletePayment(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathPayment(r)
	if err != nil {
		return err
	}
	if err := a.store.DeletePayment(r.Context(), currentUser(r).ID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// The overview.

type commissionOverview struct {
	Currency     string                 `json:"currency"`
	Totals       store.CommissionTotals `json:"totals"`
	NextActions  []commissionAction     `json:"next_actions"`
	Appointments []commissionWithTask   `json:"appointments"`
	Groups       []commissionGroup      `json:"groups"`
}

type commissionAction struct {
	Action            string             `json:"action"`
	Commission        *store.Commission  `json:"commission"`
	Task              *store.TaskSummary `json:"task"`
	EffectivePriority store.Priority     `json:"effective_priority"`
}

type commissionWithTask struct {
	Commission *store.Commission  `json:"commission"`
	Task       *store.TaskSummary `json:"task"`
}

type commissionGroup struct {
	Task        *store.TaskSummary  `json:"task"`
	Parent      *store.TaskSummary  `json:"parent"`
	Commissions []*store.Commission `json:"commissions"`
}

func (a *API) projectCommissions(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	states, err := commissionStates(r.URL.Query().Get("state"))
	if err != nil {
		return err
	}
	ctx, db := r.Context(), a.store.DB()
	data, err := a.store.ProjectCommissions(ctx, db, projectID)
	if err != nil {
		return err
	}
	rank, err := a.store.TodoRanking(ctx, db, projectID)
	if err != nil {
		return err
	}
	today := time.Now().Format(store.DateFormat)
	httpx.WriteJSON(w, http.StatusOK, buildCommissionOverview(data, rank, states, today))
	return nil
}

// commissionStates reads the comma-separated state filter; empty means every state.
func commissionStates(raw string) ([]string, error) {
	if raw == "" {
		return store.CommissionStates, nil
	}
	states := strings.Split(raw, ",")
	for i, s := range states {
		states[i] = strings.TrimSpace(s)
		if !slices.Contains(store.CommissionStates, states[i]) {
			return nil, httpx.BadRequest("state must be a list of %s", strings.Join(store.CommissionStates, ", "))
		}
	}
	return states, nil
}

// buildCommissionOverview puts the commissions into the todo order of their tasks and derives
// the actions, appointments and groups. The states filter only the groups.
func buildCommissionOverview(data *store.ProjectCommissions, rank *store.TodoRanking, states []string, today string) commissionOverview {
	out := commissionOverview{Currency: data.Currency, Totals: store.SumCommissions(data.Commissions),
		NextActions: []commissionAction{}, Appointments: []commissionWithTask{}, Groups: []commissionGroup{}}

	list := slices.Clone(data.Commissions) // by task and position; the stable sort keeps the latter
	slices.SortStableFunc(list, func(x, y store.Commission) int {
		return cmp.Or(rank.Compare(x.TaskID, y.TaskID), cmp.Compare(x.TaskID, y.TaskID))
	})
	for i := range list {
		c := &list[i]
		task := data.Tasks[c.TaskID]
		if task == nil {
			continue // created between the two queries
		}
		if action := c.NextActionOn(task.IsDone() || task.NotNeeded != nil, today); action != "" {
			out.NextActions = append(out.NextActions, commissionAction{action, c, task, rank.EffectivePriority(task.ID)})
		}
		if c.State != store.CommissionDone && c.State != store.CommissionRejected && c.LastDay() >= today {
			out.Appointments = append(out.Appointments, commissionWithTask{c, task})
		}
		if !slices.Contains(states, c.State) {
			continue
		}
		if n := len(out.Groups); n == 0 || out.Groups[n-1].Task != task {
			g := commissionGroup{Task: task}
			if task.ParentID != nil {
				g.Parent = data.Tasks[*task.ParentID]
			}
			out.Groups = append(out.Groups, g)
		}
		g := &out.Groups[len(out.Groups)-1]
		g.Commissions = append(g.Commissions, c)
	}
	slices.SortStableFunc(out.Appointments, func(x, y commissionWithTask) int {
		return cmp.Or(x.Commission.CompareAppointment(y.Commission), cmp.Compare(x.Commission.LastDay(), y.Commission.LastDay()))
	})
	return out
}
