package api

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

func commissionPath(id int64) string { return fmt.Sprintf("/commissions/%d", id) }

func addCommission(t *testing.T, c *testClient, taskID int64, in map[string]any) store.Commission {
	t.Helper()
	var out store.Commission
	c.post(fmt.Sprintf("/tasks/%d/commissions", taskID), in).ok(t, 201, &out)
	return out
}

// day is a date relative to today.
func day(offset int) string { return time.Now().AddDate(0, 0, offset).Format(store.DateFormat) }

func TestCommissionLifecycle(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	list := fmt.Sprintf("/tasks/%d/commissions", task)

	if got := strings.TrimSpace(olga.get(list).ok(t, 200, nil).Body.String()); got != "[]" {
		t.Errorf("empty list: %s", got)
	}
	var raw map[string]any
	olga.post(list, map[string]any{"title": " Rewire the kitchen ", "state": nil}).ok(t, 201, &raw)
	for key, want := range map[string]any{"task_id": float64(task), "contractor": nil, "title": "Rewire the kitchen", "state": "planned",
		"quote_cents": nil, "final_cents": nil, "paid": false, "paid_cents": 0.0, "open_cents": 0.0, "appointment_start": nil, "appointment_end": nil, "appointment_start_time": nil, "appointment_end_time": nil,
		"note": nil, "position": 1024.0} {
		if got, ok := raw[key]; !ok || got != want {
			t.Errorf("%s = %v (present %v), want %v", key, got, ok, want)
		}
	}
	if raw["created_by"].(map[string]any)["name"] != "Olga" || raw["created_at"] == nil || raw["updated_at"] == nil {
		t.Errorf("created: %v", raw)
	}

	venue := addContractor(t, olga, map[string]any{"name": "Alte Mühle", "trade": "Location"})
	c := addCommission(t, olga, task, map[string]any{"title": "Venue", "contractor_id": venue.ID, "state": "quoted", "quote_cents": 185000,
		"appointment_start": "2027-06-11", "appointment_end": "2027-06-13", "note": "with *garden*"})
	if !reflect.DeepEqual(c.Contractor, &venue) || *c.QuoteCents != 185000 || *c.AppointmentEnd != "2027-06-13" || c.Position != 2048 {
		t.Errorf("created: %+v", c)
	}
	patch := func(in map[string]any) store.Commission {
		t.Helper()
		var got store.Commission
		olga.patch(commissionPath(c.ID), in).ok(t, 200, &got)
		return got
	}

	// Paid in advance, finished, and back.
	if got := patch(map[string]any{"state": "commissioned"}); got.State != "commissioned" || got.Paid || got.Contractor == nil {
		t.Errorf("commissioned: %+v", got)
	}
	paid := patch(map[string]any{"paid": true, "final_cents": 190000})
	if !paid.Paid || len(paid.Payments) != 1 || paid.Payments[0].Date != day(0) || paid.PaidCents != 190000 || *paid.OpenCents != 0 ||
		*paid.AddedPaymentID != paid.Payments[0].ID || *paid.FinalCents != 190000 || *paid.QuoteCents != 185000 {
		t.Fatalf("paid: %+v", paid)
	}
	if got := patch(map[string]any{"state": "done", "paid": true}); !reflect.DeepEqual(got.Payments, paid.Payments) || got.AddedPaymentID != nil {
		t.Errorf("paid twice: %+v", got)
	}
	if got := patch(map[string]any{"paid": false}); got.Paid || len(got.Payments) != 0 || *got.OpenCents != 190000 {
		t.Errorf("unpaid: %+v", got)
	}
	patch(map[string]any{"paid": true})
	if got := patch(map[string]any{"state": "rejected"}); got.Paid || got.PaidCents != 190000 || *got.OpenCents != 0 { // the money is gone all the same
		t.Errorf("rejected: %+v", got)
	}
	if got := patch(map[string]any{"contractor_id": nil, "appointment_start": nil, "appointment_end": nil, "note": " ", "quote_cents": nil,
		"final_cents": nil}); got.Contractor != nil || got.AppointmentStart != nil || got.AppointmentEnd != nil || got.Note != nil ||
		got.QuoteCents != nil || got.FinalCents != nil {
		t.Errorf("cleared: %+v", got)
	}
	if got := addCommission(t, olga, task, map[string]any{"title": "old job", "state": "done", "final_cents": 5, "paid": true}); got.PaidCents != 5 || !got.Paid {
		t.Errorf("created as paid: %+v", got)
	}

	var got []store.Commission
	olga.get(list).ok(t, 200, &got)
	if len(got) != 3 || got[0].Title != "Rewire the kitchen" || got[2].Title != "old job" {
		t.Errorf("list: %+v", got)
	}
	olga.delete(commissionPath(c.ID)).ok(t, 204, nil)
	olga.delete(commissionPath(c.ID)).fail(t, 404, "not_found")
}

func TestCommissionPayments(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	type m = map[string]any
	c := addCommission(t, olga, task, m{"title": "Venue", "state": "commissioned", "quote_cents": 190000})
	pay := func(in m) (out store.Payment) {
		t.Helper()
		olga.post(commissionPath(c.ID)+"/payments", in).ok(t, 201, &out)
		return out
	}
	patch := func(in m) (out store.Commission) {
		t.Helper()
		olga.patch(commissionPath(c.ID), in).ok(t, 200, &out)
		return out
	}
	// check compares the payments and what follows from them; open -1 stands for null.
	check := func(what string, open int64, paid bool, payments ...int64) store.Commission {
		t.Helper()
		var list []store.Commission
		olga.get(fmt.Sprintf("/tasks/%d/commissions", task)).ok(t, 200, &list)
		got := list[0]
		gotOpen := int64(-1)
		if got.OpenCents != nil {
			gotOpen = *got.OpenCents
		}
		var amounts []int64
		var sum int64
		for _, p := range got.Payments {
			amounts, sum = append(amounts, p.AmountCents), sum+p.AmountCents
		}
		if gotOpen != open || got.Paid != paid || got.PaidCents != sum || !reflect.DeepEqual(amounts, payments) {
			t.Errorf("%s: open %d, paid %v, %d = %v; want open %d, paid %v, %v", what, gotOpen, got.Paid, got.PaidCents, amounts, open, paid, payments)
		}
		return got
	}

	check("booked", 190000, false)
	deposit := pay(m{"amount_cents": 50000, "date": "2026-12-01", "note": " Anzahlung "})
	if *deposit.Note != "Anzahlung" || deposit.Date != "2026-12-01" {
		t.Errorf("deposit: %+v", deposit)
	}
	check("deposit", 140000, false, 50000)
	rest := patch(m{"paid": true})
	if rest.AddedPaymentID == nil || *rest.AddedPaymentID == deposit.ID {
		t.Fatalf("added_payment_id: %+v", rest)
	}
	check("the rest", 0, true, 50000, 140000)
	olga.delete(fmt.Sprintf("/commission-payments/%d", *rest.AddedPaymentID)).ok(t, 204, nil) // the exact undo
	check("undone", 140000, false, 50000)
	patch(m{"paid": false}) // nothing to take back: it is not paid
	check("paid: false on a deposit", 140000, false, 50000)

	// The one entered last goes, not the one with the latest date.
	pay(m{"amount_cents": 140000, "date": "2026-11-01"})
	check("by date", 0, true, 140000, 50000)
	patch(m{"paid": false})
	check("taken back", 140000, false, 50000)

	// A higher invoice opens the rest again, a lower one closes it.
	patch(m{"paid": true})
	patch(m{"final_cents": 200000, "state": "done"})
	check("dearer", 10000, false, 50000, 140000)
	patch(m{"final_cents": 180000})
	check("cheaper", 0, true, 50000, 140000)

	// Payments outlive the booking.
	patch(m{"state": "rejected"})
	check("called off", 0, false, 50000, 140000)
	patch(m{"state": "done"})
	check("and back", 0, true, 50000, 140000)

	// Without a price: a deposit does not settle it, "paid" does, and it stays paid once the price is known.
	patch(m{"paid": false, "final_cents": nil, "quote_cents": nil})
	check("no price", -1, false, 50000, 140000)
	patch(m{"paid": true})
	check("no price, settled", 0, true, 50000, 140000, 0)
	patch(m{"final_cents": 200000})
	check("the price came later", 0, true, 50000, 140000, 10000)

	path := fmt.Sprintf("/commission-payments/%d", deposit.ID)
	var got store.Payment
	olga.patch(path, m{"amount_cents": 40000, "note": nil}).ok(t, 200, &got)
	if got.AmountCents != 40000 || got.Note != nil || got.Date != "2026-12-01" {
		t.Errorf("changed: %+v", got)
	}
	before := check("corrected", 10000, false, 40000, 140000, 10000)
	olga.patch(path, m{"amount_cents": 40000}).ok(t, 200, nil)
	if after := check("unchanged", 10000, false, 40000, 140000, 10000); !after.UpdatedAt.Equal(before.UpdatedAt.Time) {
		t.Error("updated_at moved without a change")
	}
	for _, tc := range []struct {
		field string
		value any
	}{{"amount_cents", nil}, {"amount_cents", -1}, {"amount_cents", int64(100_000_000_001)}, {"date", "1.2.2027"}, {"note", strings.Repeat("ä", 301)}} {
		in := m{"amount_cents": 1, tc.field: tc.value}
		if e := olga.post(commissionPath(c.ID)+"/payments", in).fail(t, 422, "validation"); e.Fields[tc.field] == "" {
			t.Errorf("create %s=%v: %v", tc.field, tc.value, e.Fields)
		}
		olga.patch(path, m{tc.field: tc.value}).fail(t, 422, "validation")
	}
	olga.patch(path, m{"date": nil}).fail(t, 422, "validation")
	if got := pay(m{"amount_cents": 0, "date": nil}); got.Date != day(0) {
		t.Errorf("default date: %+v", got)
	}
	olga.delete(path).ok(t, 204, nil)
	olga.delete(path).fail(t, 404, "not_found")
	olga.delete(commissionPath(c.ID)).ok(t, 204, nil)
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM commission_payments`); n != 0 {
		t.Errorf("%d payments left of a deleted commission", n)
	}
}

func TestCommissionStateSince(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	c := addCommission(t, olga, task, map[string]any{"title": "x", "state": "requested"})
	if !c.StateSince.Equal(c.CreatedAt.Time) {
		t.Errorf("new: %v, created %v", c.StateSince, c.CreatedAt)
	}
	const old = "2026-12-01T10:00:00.000Z"
	dbtest.Exec(t, env.db, `UPDATE commissions SET state_since = ?, updated_at = ?`, old, old)
	var got store.Commission
	for _, in := range []map[string]any{{"note": "called them"}, {"state": "requested"}, {"quote_cents": 5}} {
		olga.patch(commissionPath(c.ID), in).ok(t, 200, &got)
		if got.StateSince.String() != old {
			t.Errorf("%v moved state_since to %v", in, got.StateSince)
		}
	}
	olga.post(commissionPath(c.ID)+"/payments", map[string]any{"amount_cents": 1}).ok(t, 201, nil)
	olga.patch(commissionPath(c.ID), map[string]any{"state": "quoted"}).ok(t, 200, &got)
	if got.StateSince.String() == old || !got.StateSince.Equal(got.UpdatedAt.Time) {
		t.Errorf("after the change: %v", got.StateSince)
	}
}

// A wedding, summed up by hand:
//
//	barn      booked for 1900, deposit 500           paid 500   booked 1400
//	photos    quoted 1200, was 1350, deposit 300     paid 300   to pay 1050
//	florist   called off, 50 for the cancellation    paid  50
//	buffet    offers of 4160 and 3890                quoted 3890
//	music     asked, about 800                       quoted 800
//	shopping  bought 10, ordered 20, open 30
//
// Spent 860, committed 2470, planned 4720; together 8050.
func TestCostsWithDeposits(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "FEST", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: p.Ready})
	type m = map[string]any
	add := func(title, state string, more m, payments ...int) {
		t.Helper()
		in := m{"title": title, "state": state}
		for k, v := range more {
			in[k] = v
		}
		c := addCommission(t, olga, task, in)
		for _, cents := range payments {
			olga.post(commissionPath(c.ID)+"/payments", m{"amount_cents": cents}).ok(t, 201, nil)
		}
	}
	add("Barn", "commissioned", m{"quote_cents": 190000, "appointment_start": day(30)}, 50000)
	add("Photos", "done", m{"quote_cents": 120000, "final_cents": 135000}, 30000)
	add("Flowers", "rejected", m{"quote_cents": 40000}, 5000)
	add("Buffet", "quoted", m{"quote_cents": 416000})
	add("buffet ", "quoted", m{"quote_cents": 389000})
	add("Music", "requested", m{"quote_cents": 80000})
	for state, cents := range map[string]int{"bought": 1000, "ordered": 2000, "open": 3000} {
		dbtest.Exec(t, env.db, `INSERT INTO shopping_items (task_id, name, state, quantity, unit_price_cents, position, created_by, created_at, updated_at)
			VALUES (?, 'x', ?, 1, ?, 1, ?, ?, ?)`, task, state, cents, olga.ID, dbtest.Now(), dbtest.Now())
	}
	totals := store.CommissionTotals{QuotedCents: 469000, CommissionedCents: 140000, DoneUnpaidCents: 105000, PaidCents: 85000}
	var costs store.ProjectCosts
	olga.get(fmt.Sprintf("/projects/%d/costs", p.ID)).ok(t, 200, &costs)
	if want := (store.ProjectCosts{Currency: "EUR", Materials: store.MaterialTotals{OpenCents: 3000, OrderedCents: 2000, BoughtCents: 1000},
		Contractors: totals, SpentCents: 86000, CommittedCents: 247000, PlannedCents: 472000}); costs != want {
		t.Errorf("costs %+v\nwant  %+v", costs, want)
	}
	var overview struct {
		Totals      store.CommissionTotals
		NextActions []struct {
			Action     string
			Commission store.Commission
		} `json:"next_actions"`
	}
	olga.get(fmt.Sprintf("/projects/%d/commissions", p.ID)).ok(t, 200, &overview)
	if overview.Totals != totals {
		t.Errorf("totals %+v\nwant   %+v", overview.Totals, totals)
	}
	var actions []string
	for _, a := range overview.NextActions {
		actions = append(actions, a.Commission.Title+" "+a.Action)
	}
	if want := []string{"Barn wait_for_appointment", "Photos pay", "Buffet decide", "buffet decide", "Music wait_for_quote"}; !reflect.DeepEqual(actions, want) {
		t.Errorf("actions %v", actions)
	}
}

func TestCommissionValidation(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	list := fmt.Sprintf("/tasks/%d/commissions", task)
	c := addCommission(t, olga, task, map[string]any{"title": "x"})

	for _, tc := range []struct {
		field string
		value any
	}{
		{"title", strings.Repeat("ä", 301)}, {"note", strings.Repeat("x", 20001)},
		{"state", "lost"}, {"state", ""}, {"contractor_id", 999}, {"contractor_id", 0},
		{"quote_cents", -1}, {"quote_cents", int64(math.MaxInt64)}, {"final_cents", -1}, {"final_cents", int64(100_000_000_001)},
		{"paid", true}, // only planned
		{"appointment_start", "2027-02-30"}, {"appointment_start", ""}, {"appointment_start", "1.2.2027"},
	} {
		in := map[string]any{"title": "x", tc.field: tc.value}
		if e := olga.post(list, in).fail(t, 422, "validation"); e.Fields[tc.field] == "" || len(e.Fields) != 1 {
			t.Errorf("create %s=%v: %v", tc.field, tc.value, e.Fields)
		}
		if e := olga.patch(commissionPath(c.ID), map[string]any{tc.field: tc.value}).fail(t, 422, "validation"); e.Fields[tc.field] == "" {
			t.Errorf("patch %s=%v: %v", tc.field, tc.value, e.Fields)
		}
	}
	for _, field := range []string{"state", "paid"} { // null has no meaning on an existing commission
		olga.patch(commissionPath(c.ID), map[string]any{field: nil}).fail(t, 422, "validation")
	}

	// The period is checked as a whole, also when only one end changes.
	patch := func(in map[string]any) *testResponse { return olga.patch(commissionPath(c.ID), in) }
	if e := patch(map[string]any{"appointment_end": "2027-02-03"}).fail(t, 422, "validation"); e.Fields["appointment_start"] == "" {
		t.Errorf("end without start: %v", e.Fields)
	}
	patch(map[string]any{"appointment_start": "2027-02-01", "appointment_end": "2027-02-01"}).ok(t, 200, nil)
	if e := patch(map[string]any{"appointment_start": "2027-02-02"}).fail(t, 422, "validation"); e.Fields["appointment_end"] == "" {
		t.Errorf("end before start: %v", e.Fields)
	}
	patch(map[string]any{"appointment_start": nil}).fail(t, 422, "validation")
	patch(map[string]any{"appointment_start": nil, "appointment_end": nil}).ok(t, 200, nil)

	for _, raw := range []string{`{"title":"x","quote_cents":1.5}`, `{"title":"x","paid":"yes"}`, ``} {
		olga.post(list, raw).fail(t, 400, "bad_request")
	}
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM commissions`); n != 1 {
		t.Errorf("%d commissions stored, want 1", n)
	}
}

func TestCommissionPermissions(t *testing.T) {
	env := newTestEnv(t)
	owner, member, viewer, stranger := env.user("Olga"), env.user("Max"), env.user("Vera"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", owner.ID)
	dbtest.Member(t, env.db, p.ID, member.ID, "member")
	dbtest.Member(t, env.db, p.ID, viewer.ID, "viewer")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	taskPath := fmt.Sprintf("/tasks/%d/commissions", task)

	for _, m := range []struct {
		who         *testClient
		read, write bool
		code        string
		status      int
	}{
		{owner, true, true, "", 0},
		{member, true, true, "", 0},
		{viewer, true, false, "forbidden", 403},
		{stranger, false, false, "not_found", 404},
		{env.anonymous(), false, false, "unauthorized", 401},
	} {
		path := commissionPath(addCommission(t, owner, task, map[string]any{"title": "x"}).ID)
		check := func(allowed bool, status int, resp *testResponse) {
			t.Helper()
			if allowed {
				resp.ok(t, status, nil)
				return
			}
			e := resp.fail(t, m.status, m.code)
			if m.status == 404 && strings.HasPrefix(resp.path, Prefix+"/commissions/") &&
				e.Message != m.who.patch("/commissions/99999", map[string]any{}).fail(t, 404, "not_found").Message {
				t.Errorf("%s: the message gives away that the commission exists: %s", m.who.Name, e.Message)
			}
		}
		check(m.read, 200, m.who.get(taskPath))
		check(m.read, 200, m.who.get(fmt.Sprintf("/projects/%d/commissions", p.ID)))
		check(m.read, 200, m.who.get(fmt.Sprintf("/projects/%d/costs", p.ID)))
		check(m.write, 201, m.who.post(taskPath, map[string]any{"title": "y"}))
		check(m.write, 200, m.who.patch(path, map[string]any{"title": "y"}))
		var payment store.Payment
		owner.post(path+"/payments", map[string]any{"amount_cents": 5}).ok(t, 201, &payment)
		paymentPath := fmt.Sprintf("/commission-payments/%d", payment.ID)
		check(m.write, 201, m.who.post(path+"/payments", map[string]any{"amount_cents": 1}))
		check(m.write, 200, m.who.patch(paymentPath, map[string]any{"note": "y"}))
		check(m.write, 204, m.who.delete(paymentPath))
		check(m.write, 204, m.who.delete(path))
	}
	for _, path := range []string{"/tasks/999/commissions", "/projects/999/commissions", "/projects/999/costs"} {
		owner.get(path).fail(t, 404, "not_found")
	}
}

func TestCommissionActivityAndEvents(t *testing.T) {
	env := newTestEnv(t)
	olga, vera, sam := env.user("Olga"), env.user("Vera"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, vera.ID, "viewer")
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	mueller := addContractor(t, olga, map[string]any{"name": "Müller"})
	huber := addContractor(t, olga, map[string]any{"name": "Huber"})
	tap, outside := vera.listen(), sam.listen()

	expect := func(open int) {
		t.Helper()
		if d := tap.expect(t, "task.detail_changed"); d["task_id"] != float64(task) || d["actor_id"] != float64(olga.ID) {
			t.Errorf("detail_changed: %v", d)
		}
		if s := tap.expect(t, "task.updated")["task"].(map[string]any); s["commission_open_count"] != float64(open) {
			t.Errorf("commission_open_count %v, want %d", s["commission_open_count"], open)
		}
		tap.none(t)
	}
	c := addCommission(t, olga, task, map[string]any{"title": "Wires", "contractor_id": mueller.ID})
	path := commissionPath(c.ID)
	expect(1)
	olga.patch(path, map[string]any{"state": "done", "contractor_id": huber.ID, "quote_cents": 100, "note": "n", "appointment_start": "2027-01-02"}).ok(t, 200, nil)
	expect(1) // still to be paid
	olga.patch(path, map[string]any{"paid": true}).ok(t, 200, nil)
	expect(0)
	olga.patch(path, map[string]any{"paid": false, "state": "requested"}).ok(t, 200, nil)
	expect(1)

	// Nothing changed or nothing allowed: no event, no activity, updated_at stays.
	var before, after store.Commission
	olga.patch(path, map[string]any{}).ok(t, 200, &before)
	olga.patch(path, map[string]any{"title": "Wires", "contractor_id": huber.ID, "quote_cents": 100, "paid": false}).ok(t, 200, &after)
	if !before.UpdatedAt.Equal(after.UpdatedAt.Time) {
		t.Error("updated_at moved without a change")
	}
	olga.patch(path, map[string]any{"contractor_id": 999}).fail(t, 422, "validation")
	vera.delete(path).fail(t, 403, "forbidden")
	tap.none(t)
	olga.delete(path).ok(t, 204, nil)
	expect(0)
	outside.none(t)

	rows, err := env.db.Query(`SELECT kind, data FROM activity WHERE task_id = ? AND actor_id = ? ORDER BY id`, task, olga.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var kind, data string
		if err := rows.Scan(&kind, &data); err != nil {
			t.Fatal(err)
		}
		got = append(got, kind+" "+data)
	}
	want := []string{
		`commission_added {"contractor":"Müller","title":"Wires"}`,
		`commission_changed {"changes":[{"field":"state","from":"planned","to":"done"},{"field":"contractor","from":"Müller","to":"Huber"},` +
			`{"field":"quote_cents","from":null,"to":100},{"field":"appointment_start","from":null,"to":"2027-01-02"},` +
			`{"field":"note","from":null,"to":null}],"contractor":"Huber","title":"Wires"}`,
		`commission_changed {"changes":[{"field":"payment_cents","from":null,"to":100}],"contractor":"Huber","title":"Wires"}`,
		`commission_changed {"changes":[{"field":"state","from":"done","to":"requested"},{"field":"payment_cents","from":100,"to":null}],"contractor":"Huber","title":"Wires"}`,
		`commission_removed {"contractor":"Huber","title":"Wires"}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("activity:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCommissionMove(t *testing.T) {
	env := newTestEnv(t)
	olga, vera := env.user("Olga"), env.user("Vera")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	dbtest.Member(t, env.db, p.ID, vera.ID, "viewer")
	other := dbtest.Project(t, env.db, "OTH", olga.ID)
	foreign := dbtest.Project(t, env.db, "FOR", vera.ID)
	stairs := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Stairs"})
	walls := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Walls", ParentID: stairs})
	elsewhere := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: other.ID})
	secret := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: foreign.ID})
	painter := addContractor(t, olga, map[string]any{"name": "Müller"})
	addCommission(t, olga, walls, map[string]any{"title": "Scaffold"})
	c := addCommission(t, olga, stairs, map[string]any{"title": "Paint", "contractor_id": painter.ID, "state": "commissioned",
		"quote_cents": 240000, "appointment_start": "2027-01-12", "appointment_end": "2027-01-14"})
	addCommission(t, olga, stairs, map[string]any{"title": "Lamp", "state": "commissioned"})
	path := commissionPath(c.ID)
	olga.post(path+"/payments", map[string]any{"amount_cents": 50000, "date": "2026-12-01"}).ok(t, 201, nil)
	var before []store.Commission
	olga.get(fmt.Sprintf("/tasks/%d/commissions", stairs)).ok(t, 200, &before)
	refs := map[int64]string{}
	for _, id := range []int64{stairs, walls} {
		s, err := env.store.TaskSummary(ctx(), env.db, id)
		if err != nil {
			t.Fatal(err)
		}
		refs[id] = s.Ref
	}

	// Only within the project; what is unknown and what is out of sight look the same.
	var messages []string
	for _, id := range []any{elsewhere, secret, 99999, nil} {
		messages = append(messages, olga.patch(path, map[string]any{"task_id": id}).fail(t, 422, "validation").Fields["task_id"])
	}
	if messages[0] == "" || messages[0] != messages[1] || messages[1] != messages[2] || messages[3] == "" {
		t.Errorf("messages: %q", messages)
	}
	vera.patch(path, map[string]any{"task_id": walls}).fail(t, 403, "forbidden")

	tap := vera.listen()
	olga.patch(path, map[string]any{"task_id": stairs}).ok(t, 200, nil) // it is there already
	tap.none(t)
	var got store.Commission
	olga.patch(path, map[string]any{"task_id": walls}).ok(t, 200, &got)
	want := before[0]
	want.TaskID, want.Position, want.UpdatedAt = walls, 2048, got.UpdatedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("moved:\n%+v\nwant:\n%+v", got, want)
	}
	for _, side := range []struct {
		task      int64
		open      float64
		who, date any
	}{{stairs, 1, nil, nil}, {walls, 2, "Müller", "2027-01-12"}} {
		if d := tap.expect(t, "task.detail_changed"); d["task_id"] != float64(side.task) {
			t.Errorf("detail_changed: %v, want task %d", d, side.task)
		}
		s := tap.expect(t, "task.updated")["task"].(map[string]any)
		booked, _ := s["commissioned"].(map[string]any)
		if s["id"] != float64(side.task) || s["commission_open_count"] != side.open || booked == nil ||
			booked["contractor"] != side.who || booked["appointment_start"] != side.date {
			t.Errorf("task.updated: %v, want %+v", s, side)
		}
	}
	tap.none(t)

	// Together with another change, and what both tasks remember.
	olga.patch(path, map[string]any{"task_id": stairs, "title": "Paint it"}).ok(t, 200, nil)
	for id, want := range map[int64][]string{
		stairs: {`commission_moved {"contractor":"Müller","title":"Paint","to":"` + refs[walls] + `"}`,
			`commission_moved {"contractor":"Müller","from":"` + refs[walls] + `","title":"Paint it"}`,
			`commission_changed {"changes":[{"field":"title","from":"Paint","to":"Paint it"}],"contractor":"Müller","title":"Paint it"}`},
		walls: {`commission_moved {"contractor":"Müller","from":"` + refs[stairs] + `","title":"Paint"}`,
			`commission_moved {"contractor":"Müller","title":"Paint","to":"` + refs[stairs] + `"}`},
	} {
		var all []store.Activity
		olga.get(fmt.Sprintf("/tasks/%d/activity", id)).ok(t, 200, &all)
		var got []string
		for _, a := range all[len(all)-len(want):] {
			got = append(got, a.Kind+" "+string(a.Data))
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("activity of %s:\n%s\nwant:\n%s", refs[id], strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	// The parent can ask for the ones below it too: its own first.
	titles := func(id int64, query string) (out []string) {
		var list []store.Commission
		olga.get(fmt.Sprintf("/tasks/%d/commissions%s", id, query)).ok(t, 200, &list)
		for _, c := range list {
			out = append(out, c.Title)
		}
		return out
	}
	if got := titles(stairs, "?include_subtasks=true"); !reflect.DeepEqual(got, []string{"Lamp", "Paint it", "Scaffold"}) {
		t.Errorf("with subtasks: %v", got)
	}
	if got := titles(stairs, ""); !reflect.DeepEqual(got, []string{"Lamp", "Paint it"}) {
		t.Errorf("without subtasks: %v", got)
	}
	olga.get(fmt.Sprintf("/tasks/%d/commissions?include_subtasks=maybe", stairs)).fail(t, 400, "bad_request")
}

// Without a title a commission stands for its task; several of them are offers for the same job.
func TestCommissionWithoutTitle(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: "Stairs"})
	type m = map[string]any
	for _, in := range []m{{"state": "quoted", "quote_cents": 300}, {"title": nil, "state": "quoted", "quote_cents": 200},
		{"title": " ", "state": "requested"}, {"title": "Lamp", "state": "quoted", "quote_cents": 50}} {
		if c := addCommission(t, olga, task, in); c.Title != "" && c.Title != "Lamp" {
			t.Errorf("%v: title %q", in, c.Title)
		}
	}
	quoted := func(want int64) {
		t.Helper()
		var got struct{ Totals store.CommissionTotals }
		olga.get(fmt.Sprintf("/projects/%d/commissions", p.ID)).ok(t, 200, &got)
		if got.Totals.QuotedCents != want {
			t.Errorf("quoted_cents %d, want %d", got.Totals.QuotedCents, want)
		}
	}
	quoted(250) // the cheaper one of the two, and the lamp
	c := addCommission(t, olga, task, m{"title": "Walls", "state": "commissioned", "quote_cents": 10})
	quoted(250)
	for _, title := range []any{"Walls", nil} { // taking the title away makes it the job of the others
		var got store.Commission
		olga.patch(commissionPath(c.ID), m{"title": title}).ok(t, 200, &got)
		if title == nil && got.Title != "" {
			t.Errorf("title %q", got.Title)
		}
	}
	quoted(50)
}

// The time of day is optional, belongs to a day, and never gets into the way of a client that does not know it.
func TestAppointmentTimes(t *testing.T) {
	type m = map[string]any
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	c := addCommission(t, olga, task, m{"state": "commissioned", "appointment_start": "2027-01-12", "appointment_start_time": "14:00"})
	is := func(what, want string) {
		t.Helper()
		var list []m
		olga.get(taskPath(task, "/commissions")).ok(t, 200, &list)
		if got := fmt.Sprint(list[0]["appointment_start"], " ", list[0]["appointment_end"], " ", list[0]["appointment_start_time"], " ", list[0]["appointment_end_time"]); got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	patch := func(in m) *testResponse { return olga.patch(commissionPath(c.ID), in) }
	is("created", "2027-01-12 <nil> 14:00 <nil>")

	for _, tc := range []struct {
		field string
		in    m
	}{
		{"appointment_start_time", m{"appointment_start_time": "14"}},
		{"appointment_start_time", m{"appointment_start_time": "24:00"}},
		{"appointment_start_time", m{"appointment_start_time": ""}},
		{"appointment_end_time", m{"appointment_end_time": "9:30"}},
		{"appointment_end_time", m{"appointment_end_time": "14:00"}},
		{"appointment_end_time", m{"appointment_start_time": "16:00", "appointment_end_time": "15:00"}},
		{"appointment_start_time", m{"appointment_start_time": nil, "appointment_end_time": "15:00"}},
		{"appointment_start", m{"appointment_start": nil, "appointment_start_time": "15:00"}},
	} {
		if e := patch(tc.in).fail(t, 422, "validation"); e.Fields[tc.field] == "" || len(e.Fields) != 1 {
			t.Errorf("%v: %v", tc.in, e.Fields)
		}
	}
	is("after the refusals", "2027-01-12 <nil> 14:00 <nil>")

	patch(m{"appointment_end_time": "16:30"}).ok(t, 200, nil)
	is("with an end", "2027-01-12 <nil> 14:00 16:30")
	patch(m{"appointment_end": "2027-01-13", "appointment_end_time": "10:00"}).ok(t, 200, nil)
	is("until the next day", "2027-01-12 2027-01-13 14:00 10:00")

	// Somebody who only knows dates moves it, makes it one day, takes it away.
	patch(m{"appointment_start": "2027-02-01", "appointment_end": "2027-02-03"}).ok(t, 200, nil)
	is("moved", "2027-02-01 2027-02-03 14:00 10:00")
	patch(m{"appointment_end": nil}).ok(t, 200, nil)
	is("one day", "2027-02-01 <nil> 14:00 <nil>")
	patch(m{"appointment_start": nil}).ok(t, 200, nil)
	is("no appointment", "<nil> <nil> <nil> <nil>")
	patch(m{"appointment_start": "2027-02-01", "appointment_start_time": "08:00", "appointment_end_time": "09:00"}).ok(t, 200, nil)
	patch(m{"appointment_start_time": nil}).ok(t, 200, nil)
	is("whole day again", "2027-02-01 <nil> <nil> <nil>")

	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM activity WHERE data LIKE '%{"field":"appointment_end_time","from":null,"to":"16:30"}%'`); n != 1 {
		t.Errorf("the change is in the history %d times", n)
	}
}

// Within a day the hours decide, and what has none comes first: in the overview, in the todo view and in the summary.
func TestAppointmentsOfADay(t *testing.T) {
	type m = map[string]any
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	day := time.Now().AddDate(0, 0, 3).Format(store.DateFormat)
	for _, title := range []string{"late 16:00", "early 08:00", "whole"} {
		name, at, timed := strings.Cut(title, " ")
		task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: p.Ready, Title: name})
		in := m{"title": name, "state": "commissioned", "appointment_start": day}
		if timed {
			in["appointment_start_time"] = at
		}
		addCommission(t, olga, task, in)
	}
	several := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: p.Idea, Title: "several"})
	for _, at := range []string{"17:00", "07:00"} {
		addCommission(t, olga, several, m{"title": "at " + at, "state": "commissioned", "appointment_start": day, "appointment_start_time": at, "appointment_end_time": "18:00"})
	}

	var overview struct {
		Appointments []struct{ Commission store.Commission }
	}
	olga.get(fmt.Sprintf("/projects/%d/commissions", p.ID)).ok(t, 200, &overview)
	var got []string
	for _, a := range overview.Appointments {
		got = append(got, a.Commission.Title)
	}
	if want := []string{"whole", "at 07:00", "early", "late", "at 17:00"}; !slices.Equal(got, want) {
		t.Errorf("overview: %q, want %q", got, want)
	}
	var todo struct {
		Waiting []struct{ Task store.TaskSummary } `json:"waiting_for_provider"`
	}
	olga.get(fmt.Sprintf("/projects/%d/todo", p.ID)).ok(t, 200, &todo)
	got = nil
	for _, w := range todo.Waiting {
		got = append(got, w.Task.Title)
	}
	if want := []string{"whole", "early", "late"}; !slices.Equal(got, want) {
		t.Errorf("todo: %q, want %q", got, want)
	}
	var s struct{ Commissioned m }
	olga.get(taskPath(several)).ok(t, 200, &s)
	if s.Commissioned["title"] != "at 07:00" || s.Commissioned["appointment_start_time"] != "07:00" || s.Commissioned["appointment_end_time"] != "18:00" {
		t.Errorf("summary: %v", s.Commissioned)
	}
}

// The summary names who is on a task or will come: the ordered commission with the next appointment.
func TestCommissionedInSummary(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	painter := addContractor(t, olga, map[string]any{"name": "Müller"})
	check := func(what, want string) {
		t.Helper()
		var got map[string]any
		olga.get(fmt.Sprintf("/tasks/%d", task)).ok(t, 200, &got)
		s := "none"
		if c, ok := got["commissioned"].(map[string]any); ok {
			s = fmt.Sprint(c["title"], " ", c["contractor"], " ", c["appointment_start"], " ", c["appointment_end"])
		} else if v, there := got["commissioned"]; !there || v != nil {
			s = fmt.Sprint("wrong: ", v, there)
		}
		if s != want {
			t.Errorf("%s: %s, want %s", what, s, want)
		}
	}
	addCommission(t, olga, task, map[string]any{"title": "Asked", "state": "quoted", "appointment_start": "2027-01-01"})
	addCommission(t, olga, task, map[string]any{"title": "Ready", "state": "done", "appointment_start": "2027-01-01"})
	check("nobody ordered", "none")
	addCommission(t, olga, task, map[string]any{"title": "Some day", "state": "commissioned"})
	check("no date", "Some day <nil> <nil> <nil>")
	c := addCommission(t, olga, task, map[string]any{"title": "Paint", "state": "commissioned", "contractor_id": painter.ID,
		"appointment_start": "2027-01-12", "appointment_end": "2027-01-14"})
	check("the date wins", "Paint Müller 2027-01-12 2027-01-14")

	// A new name reaches the lists, another phone number does not concern them.
	tap := olga.listen()
	olga.patch(fmt.Sprintf("/contractors/%d", painter.ID), map[string]any{"phone": "0456 1"}).ok(t, 200, nil)
	tap.expect(t, "task.detail_changed")
	tap.none(t)
	olga.patch(fmt.Sprintf("/contractors/%d", painter.ID), map[string]any{"name": "Maler Müller"}).ok(t, 200, nil)
	tap.expect(t, "task.detail_changed")
	s := tap.expect(t, "task.updated")["task"].(map[string]any)
	if s["commissioned"].(map[string]any)["contractor"] != "Maler Müller" {
		t.Errorf("renamed: %v", s["commissioned"])
	}
	olga.patch(commissionPath(c.ID), map[string]any{"state": "done"}).ok(t, 200, nil)
	check("done", "Some day <nil> <nil> <nil>")
}

// Nobody is looked for or hired for finished work; what was ordered goes on as usual.
func TestNextActionsOfADoneTask(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, StatusID: p.Ready})
	for i, state := range store.CommissionStates {
		addCommission(t, olga, task, map[string]any{"title": fmt.Sprint(i), "state": state})
	}
	check := func(want ...string) {
		t.Helper()
		var got struct {
			NextActions []struct {
				Action     string
				Commission store.Commission
			} `json:"next_actions"`
		}
		olga.get(fmt.Sprintf("/projects/%d/commissions", p.ID)).ok(t, 200, &got)
		var actions []string
		for _, a := range got.NextActions {
			actions = append(actions, a.Commission.State+" "+a.Action)
		}
		if !reflect.DeepEqual(actions, want) {
			t.Errorf("actions %q\nwant    %q", actions, want)
		}
		// Each that counts as open has one, on a done task as well.
		var detail struct {
			Open int `json:"commission_open_count"`
		}
		olga.get(fmt.Sprintf("/tasks/%d", task)).ok(t, 200, &detail)
		if detail.Open != len(want) {
			t.Errorf("%d open, %d actions", detail.Open, len(want))
		}
	}
	check("planned find", "requested wait_for_quote", "quoted decide", "commissioned wait_for_appointment", "done pay")
	olga.patch(fmt.Sprintf("/tasks/%d", task), map[string]any{"status_id": p.Done}).ok(t, 200, nil)
	check("planned drop", "requested turn_down", "quoted turn_down", "commissioned wait_for_appointment", "done pay")
}

func TestCommissionOverviewAndCosts(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	other := dbtest.Project(t, env.db, "OTH", olga.ID)
	dbtest.Exec(t, env.db, `UPDATE projects SET currency = 'CHF' WHERE id = ?`, p.ID)
	path, costsPath := fmt.Sprintf("/projects/%d/commissions", p.ID), fmt.Sprintf("/projects/%d/costs", p.ID)

	if got := strings.TrimSpace(olga.get(path).ok(t, 200, nil).Body.String()); got != `{"currency":"CHF","totals":{"quoted_cents":0,"commissioned_cents":0,"done_unpaid_cents":0,"paid_cents":0},"next_actions":[],"appointments":[],"groups":[]}` {
		t.Errorf("empty overview: %s", got)
	}

	task := func(title string, status int64, prio int, parent int64) int64 {
		return dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID, Title: title, StatusID: status, Priority: dbtest.Prio(prio), ParentID: parent})
	}
	add := func(taskID int64, title, state string, more map[string]any) {
		in := map[string]any{"title": title, "state": state}
		for k, v := range more {
			in[k] = v
		}
		addCommission(t, olga, taskID, in)
	}
	type m = map[string]any
	done := task("done", p.Done, 3, 0)
	backlog := task("backlog", p.Idea, 2, 0)
	blocked := task("blocked", p.Ready, 3, 0)
	blocker := task("blocker", p.Ready, 0, 0) // inherits urgent
	dbtest.Dependency(t, env.db, blocked, blocker)
	parent := task("parent", p.InProgress, 1, 0)
	child := task("child", p.Ready, 2, parent)
	task("without commissions", p.Ready, 3, 0)

	add(done, "paint", "done", m{"quote_cents": 500, "final_cents": 550})
	add(done, "floor", "done", m{"final_cents": 900, "paid": true})
	add(backlog, "garden", "planned", m{"quote_cents": 77, "appointment_start": day(-3), "appointment_end": day(3)})
	add(blocked, "roof", "commissioned", m{"quote_cents": 4000, "appointment_start": day(5)})
	add(blocked, "roof cheap", "quoted", m{"quote_cents": 1000}) // another job: counts
	add(blocked, " ROOF", "requested", m{"quote_cents": 10})     // the same job as the roof: not in quoted_cents
	add(blocker, "wall", "commissioned", m{"quote_cents": 300, "paid": true, "appointment_start": day(-4), "appointment_end": day(-1)})
	add(blocker, "wall 2", "commissioned", m{"appointment_start": day(0)})
	add(child, "Tiles", "quoted", m{"quote_cents": 2500})
	add(child, "tiles ", "requested", m{"quote_cents": 2000, "appointment_start": day(5), "appointment_end": day(6)})
	add(child, "tiles C", "requested", nil)
	add(child, "tiles D", "rejected", m{"quote_cents": 1, "appointment_start": day(1)})
	elsewhere := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: other.ID, StatusID: other.Ready})
	add(elsewhere, "other", "commissioned", m{"quote_cents": 99999, "appointment_start": day(1)})

	type overview struct {
		Currency    string
		Totals      map[string]int64
		NextActions []struct {
			Action            string
			Commission        store.Commission
			Task              struct{ Title string }
			EffectivePriority string `json:"effective_priority"`
		} `json:"next_actions"`
		Appointments []struct {
			Commission store.Commission
			Task       struct{ Title string }
		}
		Groups []struct {
			Task        struct{ Title string }
			Parent      *struct{ Title string }
			Commissions []store.Commission
		}
	}
	check := func(query string, wantGroups []string) {
		t.Helper()
		var got overview
		olga.get(path+query).ok(t, 200, &got)
		equal := func(what string, got, want []string) {
			t.Helper()
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s%s:\n%s\nwant:\n%s", what, query, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
		if want := map[string]int64{"quoted_cents": 3000, "commissioned_cents": 4000, "done_unpaid_cents": 550, "paid_cents": 1200}; !reflect.DeepEqual(got.Totals, want) {
			t.Errorf("totals%s: %v, want %v", query, got.Totals, want)
		}
		var actions, appointments, groups []string
		for _, a := range got.NextActions {
			actions = append(actions, fmt.Sprintf("%s: %s %s (%s)", a.Task.Title, a.Action, a.Commission.Title, a.EffectivePriority))
		}
		for _, a := range got.Appointments {
			appointments = append(appointments, a.Task.Title+": "+a.Commission.Title)
		}
		for _, g := range got.Groups {
			line := g.Task.Title
			if g.Parent != nil {
				line = g.Parent.Title + "/" + line
			}
			for _, c := range g.Commissions {
				line += ", " + c.Title
			}
			groups = append(groups, line)
		}
		equal("actions", actions, []string{
			"blocker: confirm_done wall (urgent)", "blocker: wait_for_appointment wall 2 (urgent)",
			"child: decide Tiles (high)", "child: wait_for_quote tiles (high)", "child: wait_for_quote tiles C (high)",
			"blocked: wait_for_appointment roof (urgent)", "blocked: decide roof cheap (urgent)", "blocked: wait_for_quote ROOF (urgent)",
			"backlog: find garden (high)", "done: pay paint (urgent)"})
		equal("appointments", appointments, []string{"backlog: garden", "blocker: wall 2", "blocked: roof", "child: tiles"})
		equal("groups", groups, wantGroups)
	}
	check("", []string{"blocker, wall, wall 2", "parent/child, Tiles, tiles, tiles C, tiles D",
		"blocked, roof, roof cheap, ROOF", "backlog, garden", "done, paint, floor"})
	check("?state=quoted,done", []string{"parent/child, Tiles", "blocked, roof cheap", "done, paint, floor"})
	olga.get(path+"?state=lost").fail(t, 400, "bad_request")

	// The todo view cuts the same commissions into what is the user's and what is the provider's.
	var list jsonTodo
	olga.get(fmt.Sprintf("/projects/%d/todo", p.ID)).ok(t, 200, &list)
	if want := "blocker:confirm_done without commissions child:decide |  | blocked"; list.groups() != want {
		t.Errorf("todo: %s, want %s", list.groups(), want)
	}

	// Every commission that counts as open on its task has a next action, and only those.
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM commissions`); n != 13 {
		t.Fatalf("%d commissions", n)
	}
	summaries, err := env.store.TaskSummaries(ctx(), env.db, `WHERE t.project_id = ?`, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	open := 0
	for _, s := range summaries {
		open += s.CommissionOpenCount
	}
	if open != 10 {
		t.Errorf("commission_open_count sums up to %d, want the 10 next actions", open)
	}

	// The costs add the shopping lists.
	buy := func(taskID int64, state string, quantity int, cents any) {
		dbtest.Exec(t, env.db, `INSERT INTO shopping_items (task_id, name, state, quantity, unit_price_cents, position, created_by, created_at, updated_at)
			VALUES (?, 'x', ?, ?, ?, 1, ?, ?, ?)`, taskID, state, quantity, cents, olga.ID, dbtest.Now(), dbtest.Now())
	}
	buy(child, "open", 3, 10)
	buy(child, "open", 2, nil)
	buy(done, "open", 1, 7)
	buy(blocked, "ordered", 2, 100)
	buy(done, "bought", 1, 11)
	buy(elsewhere, "bought", 1, 88888)
	want := `{"currency":"CHF","materials":{"open_cents":37,"ordered_cents":200,"bought_cents":11},` +
		`"contractors":{"quoted_cents":3000,"commissioned_cents":4000,"done_unpaid_cents":550,"paid_cents":1200},` +
		`"spent_cents":1211,"committed_cents":4750,"planned_cents":3037}`
	if got := strings.TrimSpace(olga.get(costsPath).ok(t, 200, nil).Body.String()); got != want {
		t.Errorf("costs: %s\nwant:  %s", got, want)
	}
}
