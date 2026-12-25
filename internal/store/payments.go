package store

import (
	"context"
	"slices"
	"time"
)

// Payments of a commission. "Paid" follows from them (see settled), they never follow from the
// state: money that left the account stays paid, also when the booking is called off.

func today() string { return time.Now().Format(DateFormat) }

func insertPayment(ctx context.Context, tx *Tx, commissionID int64, p *Payment) error {
	return tx.QueryRowContext(ctx, `
		INSERT INTO commission_payments (id, commission_id, amount_cents, date, note, created_at) VALUES (`+newID("commission_payments")+`, ?, ?, ?, ?, ?) RETURNING id`,
		commissionID, p.AmountCents, p.Date, p.Note, p.CreatedAt).Scan(&p.ID)
}

// paymentChange is a payment in the activity log: from null when it is new, to null when it is gone.
func paymentChange(from, to *int64) fieldChange {
	return fieldChange{"payment_cents", Change{from, to}}
}

// followPayments adjusts the payments of c, which is about to become after:
//
//   - paid = true adds a payment of the rest, unless there is none; its id is returned.
//   - paid = false on a settled commission removes the payments entered last, until something is open.
//   - One that was settled before anybody knew the price stays so when the price is entered: its
//     payment of 0 gets the amount.
func followPayments(ctx context.Context, tx *Tx, c *Commission, after CommissionFields, now Time) (changes []fieldChange, added *int64, err error) {
	before, cost := price(c.FinalCents, c.QuoteCents), price(after.FinalCents, after.QuoteCents)
	list := slices.Clone(c.Payments)
	done := settled(cost, list)
	pay := after.Paid != nil && *after.Paid
	var rest int64
	if cost != nil {
		rest = max(0, *cost-paidCents(list))
	}
	switch {
	case done && after.Paid != nil && !pay:
		slices.SortFunc(list, func(a, b Payment) int { return int(a.ID - b.ID) })
		for settled(cost, list) {
			last := list[len(list)-1]
			list = list[:len(list)-1]
			if _, err := tx.ExecContext(ctx, `DELETE FROM commission_payments WHERE id = ?`, last.ID); err != nil {
				return nil, nil, err
			}
			changes = append(changes, paymentChange(&last.AmountCents, nil))
		}
	case !done && before == nil && settled(before, list) && (after.Paid == nil || pay):
		for _, p := range list {
			if p.AmountCents == 0 {
				_, err = tx.ExecContext(ctx, `UPDATE commission_payments SET amount_cents = ? WHERE id = ?`, rest, p.ID)
				return []fieldChange{paymentChange(&p.AmountCents, &rest)}, nil, err
			}
		}
	case !done && pay:
		p := Payment{AmountCents: rest, Date: today(), CreatedAt: now}
		if err := insertPayment(ctx, tx, c.ID, &p); err != nil {
			return nil, nil, err
		}
		return []fieldChange{paymentChange(nil, &rest)}, &p.ID, nil
	}
	return changes, nil, nil
}

// touchCommission is the end of every change to a single payment: updated_at, activity, events.
func (s *Store) touchCommission(ctx context.Context, tx *Tx, actorID, id int64, change fieldChange) error {
	if _, err := tx.ExecContext(ctx, `UPDATE commissions SET updated_at = ? WHERE id = ?`, Now(), id); err != nil {
		return err
	}
	_, err := s.commissionChanged(ctx, tx, actorID, id, []fieldChange{change})
	return err
}

// AddPayment records a payment and sets its id and creation time.
func (s *Store) AddPayment(ctx context.Context, actorID, commissionID int64, p *Payment) error {
	return s.Tx(ctx, func(tx *Tx) error {
		if _, err := s.Commission(ctx, tx, commissionID); err != nil {
			return err
		}
		p.CreatedAt = Now()
		if err := insertPayment(ctx, tx, commissionID, p); err != nil {
			return err
		}
		return s.touchCommission(ctx, tx, actorID, commissionID, paymentChange(nil, &p.AmountCents))
	})
}

func payment(ctx context.Context, q Queryer, id int64) (p Payment, commissionID int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT id, commission_id, amount_cents, date, note, created_at FROM commission_payments WHERE id = ?`, id).
		Scan(&p.ID, &commissionID, &p.AmountCents, &p.Date, &p.Note, &p.CreatedAt)
	return p, commissionID, notFound(err)
}

// PaymentTaskID returns the task a payment belongs to, or ErrNotFound.
func (s *Store) PaymentTaskID(ctx context.Context, q Queryer, id int64) (int64, error) {
	var taskID int64
	err := q.QueryRowContext(ctx, `SELECT c.task_id FROM commission_payments p JOIN commissions c ON c.id = p.commission_id WHERE p.id = ?`, id).
		Scan(&taskID)
	return taskID, notFound(err)
}

// UpdatePayment lets change edit a payment. If nothing changed, nothing is written or published.
func (s *Store) UpdatePayment(ctx context.Context, actorID, id int64, change func(*Payment) error) (*Payment, error) {
	var p Payment
	err := s.Tx(ctx, func(tx *Tx) error {
		before, commissionID, err := payment(ctx, tx, id)
		if err != nil {
			return err
		}
		p = before
		if err := change(&p); err != nil {
			return err
		}
		if p.AmountCents == before.AmountCents && p.Date == before.Date && equalPtr(p.Note, before.Note) {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE commission_payments SET amount_cents = ?, date = ?, note = ? WHERE id = ?`,
			p.AmountCents, p.Date, p.Note, id); err != nil {
			return err
		}
		return s.touchCommission(ctx, tx, actorID, commissionID, paymentChange(&before.AmountCents, &p.AmountCents))
	})
	return &p, err
}

// DeletePayment removes a payment.
func (s *Store) DeletePayment(ctx context.Context, actorID, id int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		p, commissionID, err := payment(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM commission_payments WHERE id = ?`, id); err != nil {
			return err
		}
		return s.touchCommission(ctx, tx, actorID, commissionID, paymentChange(&p.AmountCents, nil))
	})
}
