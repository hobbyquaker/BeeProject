package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// The states of a commission.
const (
	CommissionPlanned      = "planned"
	CommissionRequested    = "requested"
	CommissionQuoted       = "quoted"
	CommissionCommissioned = "commissioned"
	CommissionDone         = "done"
	CommissionRejected     = "rejected"
)

// CommissionStates are all states of a commission, in the order they are usually passed.
var CommissionStates = []string{CommissionPlanned, CommissionRequested, CommissionQuoted, CommissionCommissioned,
	CommissionDone, CommissionRejected}

// ErrUnknownContractor is returned when a commission is to get a contractor that does not exist.
var ErrUnknownContractor = errors.New("unknown contractor")

// ErrCommissionTask is returned when a commission is to move to a task that is not in its project.
var ErrCommissionTask = errors.New("not a task of the same project")

// Commission is the hiring or booking of a contractor for a task (docs/api.md, Objects).
type Commission struct {
	ID               int64       `json:"id"`
	TaskID           int64       `json:"task_id"`
	Contractor       *Contractor `json:"contractor"`
	Title            string      `json:"title"` // empty: it is about the task as a whole
	State            string      `json:"state"`
	StateSince       Time        `json:"state_since"`
	QuoteOverdue     bool        `json:"quote_overdue"` // requested QuoteOverdueDays ago or earlier, and no answer
	QuoteCents       *int64      `json:"quote_cents"`
	FinalCents       *int64      `json:"final_cents"`
	Payments         []Payment   `json:"payments"`   // by date
	PaidCents        int64       `json:"paid_cents"` // their sum
	OpenCents        *int64      `json:"open_cents"` // still to be paid; null while nobody knows the price
	Paid             bool        `json:"paid"`       // ordered and nothing left to pay
	AppointmentStart *string     `json:"appointment_start"`
	AppointmentEnd   *string     `json:"appointment_end"`
	// The time of day, HH:MM without a zone: when they come on the first day, and when it ends on the last.
	AppointmentStartTime *string `json:"appointment_start_time"`
	AppointmentEndTime   *string `json:"appointment_end_time"`
	Note                 *string `json:"note"`
	Position             float64 `json:"position"`
	CreatedBy            *User   `json:"created_by"`
	CreatedAt            Time    `json:"created_at"`
	UpdatedAt            Time    `json:"updated_at"`

	// AddedPaymentID is the payment that this very change added for "paid": true.
	AddedPaymentID *int64 `json:"added_payment_id,omitempty"`

	// TaskNotNeeded: its task is not needed (needs.go).
	TaskNotNeeded bool `json:"-"`
}

// Payment is money that was paid for a commission: a deposit, a part or all of it.
type Payment struct {
	ID          int64   `json:"id"`
	AmountCents int64   `json:"amount_cents"`
	Date        string  `json:"date"`
	Note        *string `json:"note"`
	CreatedAt   Time    `json:"created_at"`
}

// CommissionFields are the fields of a commission that a client sets.
type CommissionFields struct {
	TaskID               int64 // another task of the same project moves it there; not used for a new one
	Title                string
	ContractorID         *int64
	State                string
	QuoteCents           *int64
	FinalCents           *int64
	Paid                 *bool // a wish, nil for none: pay the rest, or take the last payment back
	AppointmentStart     *string
	AppointmentEnd       *string
	AppointmentStartTime *string
	AppointmentEndTime   *string
	Note                 *string
}

func (c *Commission) fields() CommissionFields {
	f := CommissionFields{TaskID: c.TaskID, Title: c.Title, State: c.State, QuoteCents: c.QuoteCents, FinalCents: c.FinalCents,
		AppointmentStart: c.AppointmentStart, AppointmentEnd: c.AppointmentEnd,
		AppointmentStartTime: c.AppointmentStartTime, AppointmentEndTime: c.AppointmentEndTime, Note: c.Note}
	if c.Contractor != nil {
		f.ContractorID = &c.Contractor.ID
	}
	return f
}

// LastDay is the last day of the appointment or booked period, "" if there is none.
func (c *Commission) LastDay() string {
	switch {
	case c.AppointmentEnd != nil:
		return *c.AppointmentEnd
	case c.AppointmentStart != nil:
		return *c.AppointmentStart
	}
	return ""
}

// CompareAppointment orders commissions by when they begin; on the same day those without a time come
// first. One without a date comes last.
func (c *Commission) CompareAppointment(other *Commission) int {
	begin := func(c *Commission) string {
		switch {
		case c.AppointmentStart == nil:
			return "~" // after every digit
		case c.AppointmentStartTime == nil:
			return *c.AppointmentStart
		}
		return *c.AppointmentStart + " " + *c.AppointmentStartTime
	}
	return cmp.Compare(begin(c), begin(other))
}

// price is what a commission costs as far as one knows, nil if one does not.
func price(final, quote *int64) *int64 {
	if final != nil {
		return final
	}
	return quote
}

func paidCents(payments []Payment) int64 {
	var sum int64
	for _, p := range payments {
		sum += p.AmountCents
	}
	return sum
}

// settled reports whether the payments cover the price. Without a price only a payment of 0 says
// so: it is what "paid" leaves behind when nobody knows how much it was. settledSQL is the same rule.
func settled(price *int64, payments []Payment) bool {
	if price != nil {
		return len(payments) > 0 && paidCents(payments) >= *price
	}
	return slices.ContainsFunc(payments, func(p Payment) bool { return p.AmountCents == 0 })
}

// settledSQL is settled for the row c of commissions.
const settledSQL = `(SELECT coalesce(sum(p.amount_cents) >= coalesce(c.final_cents, c.quote_cents), min(p.amount_cents) = 0, 0)
         FROM commission_payments p WHERE p.commission_id = c.id)`

// Ordered reports whether the contractor has the job: from then on there is something to pay.
func (c *Commission) Ordered() bool {
	return c.State == CommissionCommissioned || c.State == CommissionDone
}

// derive fills the fields that follow from the payments.
func (c *Commission) derive() {
	price := price(c.FinalCents, c.QuoteCents)
	c.PaidCents = paidCents(c.Payments)
	c.Paid = c.Ordered() && settled(price, c.Payments)
	var open int64
	if c.Ordered() && !c.Paid {
		if price == nil {
			c.OpenCents = nil
			return
		}
		open = *price - c.PaidCents
	}
	c.OpenCents = &open
}

// commissions is the one query shape for Commission. The tail may use the aliases c
// (commissions), t (its task), k (the contractor, LEFT JOINed) and u (the creator).
func (s *Store) commissions(ctx context.Context, q Queryer, tail string, args ...any) ([]Commission, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.task_id, c.title, c.state, c.state_since, c.quote_cents, c.final_cents,
		       c.appointment_start, c.appointment_end, c.appointment_start_time, c.appointment_end_time, c.note, c.position, c.created_at, c.updated_at,
		       u.id, u.name, u.email, u.avatar_url,
		       k.id, coalesce(k.name, ''), k.trade, k.contact_person, k.phone, k.email, k.website, k.address, k.note, k.created_at,
		       (SELECT json_group_array(json_object('id', p.id, 'amount_cents', p.amount_cents, 'date', p.date, 'note', p.note,
		                                            'created_at', p.created_at) ORDER BY p.date, p.id)
		        FROM commission_payments p WHERE p.commission_id = c.id),
		       t.id IN `+notNeededSQL+` AND (SELECT category FROM statuses WHERE id = t.status_id) <> 'done'
		FROM commissions c
		JOIN tasks t ON t.id = c.task_id
		JOIN users u ON u.id = c.created_by
		LEFT JOIN contractors k ON k.id = c.contractor_id
		`+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, today := []Commission{}, time.Now().Format(DateFormat)
	for rows.Next() {
		var (
			c                 Commission
			u                 User
			k                 Contractor
			contractorID      *int64
			contractorCreated *Time
			payments          string
		)
		if err := rows.Scan(&c.ID, &c.TaskID, &c.Title, &c.State, &c.StateSince, &c.QuoteCents, &c.FinalCents,
			&c.AppointmentStart, &c.AppointmentEnd, &c.AppointmentStartTime, &c.AppointmentEndTime, &c.Note, &c.Position, &c.CreatedAt, &c.UpdatedAt,
			&u.ID, &u.Name, &u.Email, &u.AvatarURL,
			&contractorID, &k.Name, &k.Trade, &k.ContactPerson, &k.Phone, &k.Email, &k.Website, &k.Address, &k.Note,
			&contractorCreated, &payments, &c.TaskNotNeeded); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(payments), &c.Payments); err != nil {
			return nil, err
		}
		c.derive()
		c.QuoteOverdue = c.quoteOverdue(today)
		c.CreatedBy = &u
		if contractorID != nil {
			k.ID, k.CreatedAt = *contractorID, *contractorCreated
			c.Contractor = &k
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// Commission returns one commission, or ErrNotFound.
func (s *Store) Commission(ctx context.Context, q Queryer, id int64) (*Commission, error) {
	list, err := s.commissions(ctx, q, `WHERE c.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// TaskCommissions returns the commissions of a task by position.
func (s *Store) TaskCommissions(ctx context.Context, q Queryer, taskID int64) ([]Commission, error) {
	return s.commissions(ctx, q, `WHERE c.task_id = ? ORDER BY c.position, c.id`, taskID)
}

// TaskAndSubtaskCommissions returns the commissions of a task, then those of its subtasks in their order.
func (s *Store) TaskAndSubtaskCommissions(ctx context.Context, q Queryer, taskID int64) ([]Commission, error) {
	return s.commissions(ctx, q, `
		WHERE c.task_id = ?1 OR t.parent_id = ?1
		ORDER BY c.task_id <> ?1, t.position, t.id, c.position, c.id`, taskID)
}

// CreateCommission appends a commission to the task, with its activity row and events.
func (s *Store) CreateCommission(ctx context.Context, actorID, taskID int64, f CommissionFields) (*Commission, error) {
	var c *Commission
	err := s.Tx(ctx, func(tx *Tx) error {
		projectID, err := s.TaskProjectID(ctx, tx, taskID)
		if err != nil {
			return err
		}
		contractor, err := s.contractorName(ctx, tx, f.ContractorID)
		if err != nil {
			return err
		}
		now := Now()
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO commissions (id, task_id, contractor_id, title, state, state_since, quote_cents, final_cents,
			                         appointment_start, appointment_end, appointment_start_time, appointment_end_time, note, position, created_by, created_at, updated_at)
			VALUES (`+newID("commissions")+`, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			        (SELECT coalesce(max(position), 0) + 1024 FROM commissions WHERE task_id = ?), ?, ?, ?)
			RETURNING id`,
			taskID, f.ContractorID, f.Title, f.State, now, f.QuoteCents, f.FinalCents,
			f.AppointmentStart, f.AppointmentEnd, f.AppointmentStartTime, f.AppointmentEndTime, f.Note, taskID, actorID, now, now).Scan(&id); err != nil {
			return err
		}
		if f.Paid != nil && *f.Paid {
			p := Payment{Date: today(), CreatedAt: now}
			if price := price(f.FinalCents, f.QuoteCents); price != nil {
				p.AmountCents = *price
			}
			if err := insertPayment(ctx, tx, id, &p); err != nil {
				return err
			}
		}
		if err := s.AddActivity(ctx, tx, taskID, actorID, ActCommissionAdded,
			map[string]any{"title": f.Title, "contractor": contractor}); err != nil {
			return err
		}
		s.commissionsChanged(ctx, tx, projectID, actorID, taskID)
		c, err = s.Commission(ctx, tx, id)
		return err
	})
	return c, err
}

// UpdateCommission lets change edit the commission's current fields in the transaction and
// saves the result. With another TaskID it moves to the end of that task, with everything that
// belongs to it. An error of change aborts and is returned. If nothing changed, nothing is
// written, logged or published.
func (s *Store) UpdateCommission(ctx context.Context, actorID, id int64, change func(*CommissionFields) error) (*Commission, error) {
	var c *Commission
	err := s.Tx(ctx, func(tx *Tx) error {
		var err error
		if c, err = s.Commission(ctx, tx, id); err != nil {
			return err
		}
		before := c.fields()
		after := before
		if err := change(&after); err != nil {
			return err
		}
		var oldContractor *string
		if c.Contractor != nil {
			oldContractor = &c.Contractor.Name
		}
		newContractor, err := s.contractorName(ctx, tx, after.ContractorID)
		if err != nil {
			return err
		}
		now := Now()
		changes := commissionChanges(before, after, oldContractor, newContractor)
		paid, added, err := followPayments(ctx, tx, c, after, now)
		if err != nil {
			return err
		}
		changes = append(changes, paid...)
		if after.TaskID != before.TaskID {
			if err := s.moveCommission(ctx, tx, actorID, c, after, newContractor, now); err != nil {
				return err
			}
			if len(changes) == 0 {
				c, err = s.Commission(ctx, tx, id)
				return err
			}
		}
		if len(changes) == 0 {
			return nil
		}
		stateSince := c.StateSince
		if after.State != before.State {
			stateSince = now
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE commissions SET contractor_id = ?, title = ?, state = ?, state_since = ?, quote_cents = ?, final_cents = ?,
			       appointment_start = ?, appointment_end = ?, appointment_start_time = ?, appointment_end_time = ?, note = ?, updated_at = ? WHERE id = ?`,
			after.ContractorID, after.Title, after.State, stateSince, after.QuoteCents, after.FinalCents,
			after.AppointmentStart, after.AppointmentEnd, after.AppointmentStartTime, after.AppointmentEndTime, after.Note, now, id); err != nil {
			return err
		}
		if c, err = s.commissionChanged(ctx, tx, actorID, id, changes); err == nil {
			c.AddedPaymentID = added
		}
		return err
	})
	return c, err
}

// moveCommission puts a commission at the end of another task of the project and tells both tasks.
func (s *Store) moveCommission(ctx context.Context, tx *Tx, actorID int64, c *Commission, to CommissionFields, contractor *string, now Time) error {
	from, err := s.taskRow(ctx, tx, c.TaskID)
	if err != nil {
		return err
	}
	target, err := s.taskRow(ctx, tx, to.TaskID)
	if errors.Is(err, ErrNotFound) || err == nil && target.ProjectID != from.ProjectID {
		return ErrCommissionTask
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE commissions SET task_id = ?1, updated_at = ?2,
		       position = (SELECT coalesce(max(position), 0) + 1024 FROM commissions WHERE task_id = ?1)
		WHERE id = ?3`, target.ID, now, c.ID); err != nil {
		return err
	}
	for _, side := range []struct {
		task              int64
		title, key, other string
	}{{from.ID, c.Title, "to", target.ref()}, {target.ID, to.Title, "from", from.ref()}} {
		if err := s.AddActivity(ctx, tx, side.task, actorID, ActCommissionMoved,
			map[string]any{"title": side.title, "contractor": contractor, side.key: side.other}); err != nil {
			return err
		}
		s.commissionsChanged(ctx, tx, from.ProjectID, actorID, side.task)
	}
	return nil
}

// commissionChanged logs and publishes a change that is already written, and returns the result.
func (s *Store) commissionChanged(ctx context.Context, tx *Tx, actorID, id int64, changes []fieldChange) (*Commission, error) {
	c, err := s.Commission(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	projectID, err := s.TaskProjectID(ctx, tx, c.TaskID)
	if err != nil {
		return nil, err
	}
	var contractor *string
	if c.Contractor != nil {
		contractor = &c.Contractor.Name
	}
	if err := s.AddActivity(ctx, tx, c.TaskID, actorID, ActCommissionChanged,
		map[string]any{"title": c.Title, "contractor": contractor, "changes": changes}); err != nil {
		return nil, err
	}
	s.commissionsChanged(ctx, tx, projectID, actorID, c.TaskID)
	return c, nil
}

// contractorName looks up the name for the activity log and checks that the contractor exists.
func (s *Store) contractorName(ctx context.Context, q Queryer, id *int64) (*string, error) {
	if id == nil {
		return nil, nil
	}
	c, err := s.Contractor(ctx, q, *id)
	if errors.Is(err, ErrNotFound) {
		return nil, ErrUnknownContractor
	}
	if err != nil {
		return nil, err
	}
	return &c.Name, nil
}

func commissionChanges(a, b CommissionFields, oldContractor, newContractor *string) []fieldChange {
	var out []fieldChange
	add := func(changed bool, field string, from, to any) {
		if changed {
			out = append(out, fieldChange{field, Change{from, to}})
		}
	}
	add(a.Title != b.Title, "title", a.Title, b.Title)
	add(a.State != b.State, "state", a.State, b.State)
	add(!equalPtr(a.ContractorID, b.ContractorID), "contractor", oldContractor, newContractor)
	add(!equalPtr(a.QuoteCents, b.QuoteCents), "quote_cents", a.QuoteCents, b.QuoteCents)
	add(!equalPtr(a.FinalCents, b.FinalCents), "final_cents", a.FinalCents, b.FinalCents)
	add(!equalPtr(a.AppointmentStart, b.AppointmentStart), "appointment_start", a.AppointmentStart, b.AppointmentStart)
	add(!equalPtr(a.AppointmentEnd, b.AppointmentEnd), "appointment_end", a.AppointmentEnd, b.AppointmentEnd)
	add(!equalPtr(a.AppointmentStartTime, b.AppointmentStartTime), "appointment_start_time", a.AppointmentStartTime, b.AppointmentStartTime)
	add(!equalPtr(a.AppointmentEndTime, b.AppointmentEndTime), "appointment_end_time", a.AppointmentEndTime, b.AppointmentEndTime)
	add(!equalPtr(a.Note, b.Note), "note", nil, nil) // the text is too long for the log
	return out
}

// DeleteCommission removes a commission, with its activity row and events.
func (s *Store) DeleteCommission(ctx context.Context, actorID, id int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		c, err := s.Commission(ctx, tx, id)
		if err != nil {
			return err
		}
		projectID, err := s.TaskProjectID(ctx, tx, c.TaskID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM commissions WHERE id = ?`, id); err != nil {
			return err
		}
		var contractor *string
		if c.Contractor != nil {
			contractor = &c.Contractor.Name
		}
		if err := s.AddActivity(ctx, tx, c.TaskID, actorID, ActCommissionRemoved,
			map[string]any{"title": c.Title, "contractor": contractor}); err != nil {
			return err
		}
		s.commissionsChanged(ctx, tx, projectID, actorID, c.TaskID)
		return nil
	})
}

// commissionsChanged publishes the events of a change to a task's commissions after the commit.
func (s *Store) commissionsChanged(ctx context.Context, tx *Tx, projectID, actorID, taskID int64) {
	tx.AfterCommit(func() {
		s.PublishTaskDetailChanged(projectID, actorID, taskID)
		s.PublishTaskUpdated(ctx, actorID, taskID)
	})
}

// ProjectCommissions is the raw material of the commissions overview.
type ProjectCommissions struct {
	Currency    string
	Commissions []Commission           // all of the project, by task and position
	Tasks       map[int64]*TaskSummary // the tasks with commissions, and their parents
}

// ProjectCommissions loads all commissions of a project with their tasks and those' parents.
func (s *Store) ProjectCommissions(ctx context.Context, q Queryer, projectID int64) (*ProjectCommissions, error) {
	out := &ProjectCommissions{Tasks: map[int64]*TaskSummary{}}
	var err error
	if out.Currency, err = s.projectCurrency(ctx, q, projectID); err != nil {
		return nil, err
	}
	if out.Commissions, err = s.projectCommissions(ctx, q, projectID); err != nil {
		return nil, err
	}
	tasks, err := s.TaskSummaries(ctx, q, `
		WHERE t.project_id = ? AND (
		      EXISTS (SELECT 1 FROM commissions c WHERE c.task_id = t.id)
		   OR EXISTS (SELECT 1 FROM tasks sub JOIN commissions c ON c.task_id = sub.id WHERE sub.parent_id = t.id))`, projectID)
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		out.Tasks[tasks[i].ID] = &tasks[i]
	}
	return out, nil
}

func (s *Store) projectCommissions(ctx context.Context, q Queryer, projectIDs ...int64) ([]Commission, error) {
	in, args := In(projectIDs)
	return s.commissions(ctx, q, `WHERE t.project_id IN (`+in+`) ORDER BY c.task_id, c.position, c.id`, args...)
}

// ContractorCommissions returns the commissions of a contractor in the projects the viewer is a
// member of, newest first, and their tasks by id.
func (s *Store) ContractorCommissions(ctx context.Context, q Queryer, contractorID, viewerID int64) ([]Commission, map[int64]*TaskSummary, error) {
	list, err := s.commissions(ctx, q, `
		WHERE c.contractor_id = ? AND t.project_id IN (SELECT project_id FROM project_members WHERE user_id = ?)
		ORDER BY c.created_at DESC, c.id DESC`, contractorID, viewerID)
	if err != nil {
		return nil, nil, err
	}
	var ids []int64
	for _, c := range list {
		ids = append(ids, c.TaskID)
	}
	tasks, err := s.TaskSummariesByID(ctx, q, ids)
	return list, tasks, err
}
