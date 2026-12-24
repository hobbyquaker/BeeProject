package store

import "testing"

func TestSumCommissions(t *testing.T) {
	cents := func(n int64) *int64 { return &n }
	paid := func(amounts ...int64) (list []Payment) {
		for _, n := range amounts {
			list = append(list, Payment{AmountCents: n})
		}
		return list
	}
	type list = []Commission
	for _, c := range []struct {
		name string
		in   list
		want CommissionTotals
	}{
		{"nothing", nil, CommissionTotals{}},
		{"cheapest open quote", list{
			{TaskID: 1, State: "quoted", QuoteCents: cents(300)}, {TaskID: 1, State: "requested", QuoteCents: cents(200)},
			{TaskID: 1, State: "quoted", QuoteCents: cents(250)}}, CommissionTotals{QuotedCents: 200}},
		{"per task", list{
			{TaskID: 1, State: "quoted", QuoteCents: cents(300)}, {TaskID: 2, State: "quoted", QuoteCents: cents(50)}},
			CommissionTotals{QuotedCents: 350}},
		{"a quote of zero is a quote", list{
			{TaskID: 1, State: "quoted", QuoteCents: cents(300)}, {TaskID: 1, State: "quoted", QuoteCents: cents(0)}}, CommissionTotals{}},
		{"without a quote, planned and rejected do not count", list{
			{TaskID: 1, State: "requested"}, {TaskID: 1, State: "planned", QuoteCents: cents(10)},
			{TaskID: 1, State: "rejected", QuoteCents: cents(20), FinalCents: cents(5)},
			{TaskID: 1, State: "quoted", QuoteCents: cents(300)}}, CommissionTotals{QuotedCents: 300}},
		{"commissioned ends the choice", list{
			{TaskID: 1, State: "quoted", QuoteCents: cents(100)}, {TaskID: 1, State: "commissioned", QuoteCents: cents(200)}},
			CommissionTotals{CommissionedCents: 200}},
		{"so does done, and one without an amount", list{
			{TaskID: 1, State: "quoted", QuoteCents: cents(100)}, {TaskID: 1, State: "done", FinalCents: cents(210), Payments: paid(210)},
			{TaskID: 2, State: "quoted", QuoteCents: cents(100)}, {TaskID: 2, State: "commissioned"}},
			CommissionTotals{PaidCents: 210}},
		{"the final amount wins, paid in advance is paid", list{
			{TaskID: 1, State: "commissioned", QuoteCents: cents(100), FinalCents: cents(110)},
			{TaskID: 1, State: "commissioned", QuoteCents: cents(1000), Payments: paid(1000)},
			{TaskID: 1, State: "done", QuoteCents: cents(5), FinalCents: cents(0)},
			{TaskID: 1, State: "done", QuoteCents: cents(7)}},
			CommissionTotals{CommissionedCents: 110, PaidCents: 1000, DoneUnpaidCents: 7}},
		{"a deposit: the rest stays committed or to be paid", list{
			{TaskID: 1, State: "commissioned", QuoteCents: cents(1900), Payments: paid(500)},
			{TaskID: 1, State: "done", QuoteCents: cents(100), FinalCents: cents(130), Payments: paid(20, 30)}},
			CommissionTotals{CommissionedCents: 1400, DoneUnpaidCents: 80, PaidCents: 550}},
		{"what was paid too much is spent, and lowers nothing else", list{
			{TaskID: 1, State: "done", QuoteCents: cents(100), Payments: paid(120)},
			{TaskID: 1, State: "done", QuoteCents: cents(100)}},
			CommissionTotals{DoneUnpaidCents: 100, PaidCents: 120}},
		{"a deposit without a price, and one that is lost", list{
			{TaskID: 1, State: "commissioned", Payments: paid(50)},
			{TaskID: 1, State: "rejected", QuoteCents: cents(900), Payments: paid(70)}}, CommissionTotals{PaidCents: 120}},
		{"what is paid for an offer is not expected again", list{
			{TaskID: 1, State: "quoted", QuoteCents: cents(300), Payments: paid(40)}}, CommissionTotals{QuotedCents: 260, PaidCents: 40}},
		{"per title: trimmed, in any case", list{
			{TaskID: 1, Title: "Elektrik", State: "quoted", QuoteCents: cents(300)},
			{TaskID: 1, Title: " ELEKTRIK ", State: "requested", QuoteCents: cents(280)},
			{TaskID: 1, Title: "Wände", State: "quoted", QuoteCents: cents(90)},
			{TaskID: 1, Title: "WÄNDE", State: "quoted", QuoteCents: cents(95)}}, CommissionTotals{QuotedCents: 370}},
		{"an order ends the choice for its title and task only", list{
			{TaskID: 1, Title: "Elektrik", State: "quoted", QuoteCents: cents(300)},
			{TaskID: 1, Title: "elektrik", State: "done", QuoteCents: cents(280), Payments: paid(280)},
			{TaskID: 1, Title: "Malen", State: "quoted", QuoteCents: cents(90)},
			{TaskID: 2, Title: "Elektrik", State: "quoted", QuoteCents: cents(5)}}, CommissionTotals{QuotedCents: 95, PaidCents: 280}},
	} {
		for i := range c.in {
			c.in[i].derive()
		}
		if got := SumCommissions(c.in); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
