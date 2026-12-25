package store

import (
	"context"
	"strings"
)

// CommissionTotals are the sums over a project's commissions. No cent counts in two of them; see
// SumCommissions for the rules.
type CommissionTotals struct {
	QuotedCents       int64 `json:"quoted_cents"`
	CommissionedCents int64 `json:"commissioned_cents"`
	DoneUnpaidCents   int64 `json:"done_unpaid_cents"`
	PaidCents         int64 `json:"paid_cents"`
}

// SumCommissions sums up commissions by the rules of docs/api.md:
//
//   - Every payment counts as paid, whatever became of the commission.
//   - What is still open of an ordered commission counts as commissioned or done_unpaid.
//   - Commissions of a task with the same title, or without one, compete for one job. Until one of them is ordered,
//     the cheapest quote among those in state requested or quoted counts as quoted (less what was
//     already paid for it): only one of the offers will be taken.
//   - Planned and rejected commissions add nothing but their payments.
func SumCommissions(list []Commission) CommissionTotals {
	type job struct {
		taskID int64
		title  string
	}
	var sum CommissionTotals
	cheapest := map[job]*Commission{}
	ordered := map[job]bool{}
	for i := range list {
		c := &list[i]
		sum.PaidCents += c.PaidCents
		job := job{c.TaskID, strings.ToLower(strings.TrimSpace(c.Title))}
		switch c.State {
		case CommissionRequested, CommissionQuoted:
			if c.TaskNotNeeded {
				continue // nobody will order it
			}
			if best := cheapest[job]; c.QuoteCents != nil && (best == nil || *c.QuoteCents < *best.QuoteCents) {
				cheapest[job] = c
			}
		case CommissionCommissioned, CommissionDone:
			ordered[job] = true
			if c.OpenCents == nil {
				continue // nobody knows the price
			}
			if c.State == CommissionDone {
				sum.DoneUnpaidCents += *c.OpenCents
			} else {
				sum.CommissionedCents += *c.OpenCents
			}
		}
	}
	for job, c := range cheapest {
		if !ordered[job] {
			sum.QuotedCents += max(0, *c.QuoteCents-c.PaidCents)
		}
	}
	return sum
}

// MaterialTotals are the sums over a project's shopping items, by state.
type MaterialTotals struct {
	OpenCents    int64 `json:"open_cents"`
	OrderedCents int64 `json:"ordered_cents"`
	BoughtCents  int64 `json:"bought_cents"`
}

// ProjectCosts is the cost summary of a project (docs/api.md, GET /projects/{id}/costs).
type ProjectCosts struct {
	Currency       string           `json:"currency"`
	Materials      MaterialTotals   `json:"materials"`
	Contractors    CommissionTotals `json:"contractors"`
	SpentCents     int64            `json:"spent_cents"`
	CommittedCents int64            `json:"committed_cents"`
	PlannedCents   int64            `json:"planned_cents"`
}

// ProjectCosts sums up the shopping items and commissions of a project.
func (s *Store) ProjectCosts(ctx context.Context, q Queryer, projectID int64) (*ProjectCosts, error) {
	var (
		out ProjectCosts
		err error
	)
	if out.Currency, err = s.projectCurrency(ctx, q, projectID); err != nil {
		return nil, err
	}
	m := &out.Materials
	if err := q.QueryRowContext(ctx, `
		SELECT coalesce(sum(CASE WHEN i.state = 'open' AND (s.category = 'done' OR t.id NOT IN `+notNeededSQL+`) THEN i.quantity * i.unit_price_cents END), 0),
		       coalesce(sum(CASE WHEN i.state = 'ordered' THEN i.quantity * i.unit_price_cents END), 0),
		       coalesce(sum(CASE WHEN i.state = 'bought' THEN i.quantity * i.unit_price_cents END), 0)
		FROM shopping_items i JOIN tasks t ON t.id = i.task_id JOIN statuses s ON s.id = t.status_id
		WHERE t.project_id = ?`, projectID).Scan(&m.OpenCents, &m.OrderedCents, &m.BoughtCents); err != nil {
		return nil, err
	}
	commissions, err := s.projectCommissions(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	out.Contractors = SumCommissions(commissions)
	c := &out.Contractors
	out.SpentCents = m.BoughtCents + c.PaidCents
	out.CommittedCents = m.OrderedCents + c.CommissionedCents + c.DoneUnpaidCents
	out.PlannedCents = m.OpenCents + c.QuotedCents
	return &out, nil
}

func (s *Store) projectCurrency(ctx context.Context, q Queryer, projectID int64) (string, error) {
	var currency string
	err := q.QueryRowContext(ctx, `SELECT currency FROM projects WHERE id = ?`, projectID).Scan(&currency)
	return currency, notFound(err)
}
