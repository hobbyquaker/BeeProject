package store

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// The next actions about a commission (docs/api.md, Contractors and commissions).
const (
	ActionFind               = "find"
	ActionWaitForQuote       = "wait_for_quote"
	ActionDecide             = "decide"
	ActionWaitForAppointment = "wait_for_appointment"
	ActionConfirmDone        = "confirm_done"
	ActionPay                = "pay"
	// Only on a task that is done or not needed.
	ActionTurnDown = "turn_down"
	ActionDrop     = "drop"
)

// ownActions are the actions in which the user has to move, the most pressing first. Waiting for a
// quote joins them once it takes too long (quoteOverdue).
var ownActions = []string{ActionConfirmDone, ActionDecide, ActionWaitForQuote, ActionFind, ActionPay}

// QuoteOverdueDays is after how many days without an answer a requested quote is worth a call. The
// UI does not know the number, it goes by Commission.QuoteOverdue.
const QuoteOverdueDays = 10

// NextAction says what has to happen next about a commission of an open task, "" for nothing. It is "" exactly for
// those that TaskSummary.CommissionOpenCount leaves out. today is a date (DateFormat).
func (c *Commission) NextAction(today string) string {
	switch c.State {
	case CommissionPlanned:
		return ActionFind
	case CommissionRequested:
		return ActionWaitForQuote
	case CommissionQuoted:
		return ActionDecide
	case CommissionCommissioned:
		if last := c.LastDay(); last != "" && last < today {
			return ActionConfirmDone
		}
		return ActionWaitForAppointment
	case CommissionDone:
		if !c.Paid {
			return ActionPay
		}
	}
	return ""
}

// NextActionOn is NextAction with a look at the task. Nobody is looked for or hired for work that is finished, or
// that is not needed: whoever
// was asked is still to be turned down, and what was only planned can go. What was ordered goes on as usual.
func (c *Commission) NextActionOn(taskOver bool, today string) string {
	if taskOver {
		switch c.State {
		case CommissionPlanned:
			return ActionDrop
		case CommissionRequested, CommissionQuoted:
			return ActionTurnDown
		}
	}
	return c.NextAction(today)
}

// ProvidersTurn reports whether the next action is somebody else's: the user can only wait.
func (c *Commission) ProvidersTurn(today string) bool {
	switch c.NextAction(today) {
	case ActionWaitForAppointment:
		return true
	case ActionWaitForQuote:
		return !c.quoteOverdue(today)
	}
	return false
}

func (c *Commission) quoteOverdue(today string) bool {
	return c.State == CommissionRequested && c.StateSince.Local().AddDate(0, 0, QuoteOverdueDays).Format(DateFormat) <= today
}

// CommissionTurn says who has to move next on a task, as far as its commissions tell.
type CommissionTurn struct {
	// Provider is the commission the task waits for: the booked one that TaskSummary.Commissioned
	// describes, else the quote that was requested first. It is nil if there is neither, or if the
	// user has to act on any commission of the task first.
	Provider *Commission

	// Requested is how many requested quotes the task waits for.
	Requested int

	// Own is the commission the user has to act on, and Action how. Both are empty if there is none.
	Own    *Commission
	Action string
}

// TurnOf applies the rule to the commissions of one task, given by position.
func TurnOf(commissions []Commission, today string) CommissionTurn {
	var turn CommissionTurn
	for i := range commissions {
		c := &commissions[i]
		action := c.NextAction(today)
		if action == "" {
			continue
		}
		if !c.ProvidersTurn(today) {
			if turn.Own == nil || slices.Index(ownActions, action) < slices.Index(ownActions, turn.Action) {
				turn.Own, turn.Action = c, action
			}
			continue
		}
		if c.State == CommissionRequested {
			turn.Requested++
		}
		if turn.Provider == nil || CompareWaiting(c, turn.Provider) < 0 {
			turn.Provider = c
		}
	}
	if turn.Own != nil {
		turn.Provider, turn.Requested = nil, 0
	}
	return turn
}

// CompareWaiting orders the commissions one waits for: booked ones by appointment, those without a
// date after them, then requested quotes (their appointment is only an idea), the oldest first.
func CompareWaiting(a, b *Commission) int {
	if a.State != b.State {
		if a.State == CommissionCommissioned {
			return -1
		}
		return 1
	}
	if a.State == CommissionRequested {
		return a.StateSince.Compare(b.StateSince.Time)
	}
	switch x, y := a.AppointmentStart, b.AppointmentStart; {
	case x == nil && y == nil:
		return 0
	case x == nil:
		return 1
	case y == nil:
		return -1
	default:
		return cmp.Compare(*x, *y)
	}
}

// CommissionTurns returns the turn of every task of the projects that has commissions, by task id.
func (s *Store) CommissionTurns(ctx context.Context, q Queryer, projectIDs ...int64) (map[int64]CommissionTurn, error) {
	list, err := s.projectCommissions(ctx, q, projectIDs...) // by task and position
	if err != nil {
		return nil, err
	}
	turns, day := map[int64]CommissionTurn{}, time.Now().Format(DateFormat)
	for len(list) > 0 {
		id := list[0].TaskID
		n := slices.IndexFunc(list, func(c Commission) bool { return c.TaskID != id })
		if n < 0 {
			n = len(list)
		}
		turns[id] = TurnOf(list[:n], day)
		list = list[n:]
	}
	return turns, nil
}
