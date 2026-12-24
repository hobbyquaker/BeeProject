package api

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

func contractorPath(id int64) string { return fmt.Sprintf("/contractors/%d", id) }

func addContractor(t *testing.T, c *testClient, in map[string]any) store.Contractor {
	t.Helper()
	var out store.Contractor
	c.post("/contractors", in).ok(t, 201, &out)
	return out
}

func TestContractorLifecycle(t *testing.T) {
	env := newTestEnv(t)
	olga, sam := env.user("Olga"), env.user("Sam")

	if got := strings.TrimSpace(olga.get("/contractors").ok(t, 200, nil).Body.String()); got != "[]" {
		t.Errorf("empty list: %s", got)
	}
	var raw map[string]any
	olga.post("/contractors", map[string]any{"name": " Elektro Müller ", "trade": "  "}).ok(t, 201, &raw)
	id := int64(raw["id"].(float64))
	if raw["created_at"] == nil {
		t.Error("created_at missing")
	}
	delete(raw, "id")
	delete(raw, "created_at")
	if want := map[string]any{"name": "Elektro Müller", "trade": nil, "contact_person": nil, "phone": nil, "email": nil,
		"website": nil, "address": nil, "note": nil}; !reflect.DeepEqual(raw, want) {
		t.Errorf("created: %v", raw)
	}

	// The address book is shared: any signed-in user reads and changes it.
	var got store.Contractor
	sam.patch(contractorPath(id), map[string]any{"trade": "Elektriker", "phone": "+49 711 1", "email": "info@müller.example",
		"website": "https://müller.example", "address": "Hauptstr. 1\nBeispielstadt", "contact_person": "Eva", "note": "*nett*"}).ok(t, 200, &got)
	if got.Name != "Elektro Müller" || *got.Trade != "Elektriker" || *got.Address != "Hauptstr. 1\nBeispielstadt" {
		t.Errorf("patched: %+v", got)
	}
	sam.patch(contractorPath(id), map[string]any{"phone": nil}).ok(t, 200, &got)
	if got.Phone != nil || *got.ContactPerson != "Eva" {
		t.Errorf("cleared: %+v", got)
	}

	addContractor(t, olga, map[string]any{"name": "Zelt & Fest", "trade": "Caterer"})
	addContractor(t, olga, map[string]any{"name": "alte Mühle", "trade": "Location"})
	for q, want := range map[string]string{
		"": "alte Mühle, Elektro Müller, Zelt & Fest", "MÜ": "alte Mühle, Elektro Müller", "cater": "Zelt & Fest",
		"eva elektriker": "Elektro Müller", "eva caterer": "", "%": "",
	} {
		var list []store.Contractor
		olga.request("GET", "/contractors?q="+strings.NewReplacer(" ", "+", "%", "%25", "Ü", "%C3%9C").Replace(q), nil, nil).ok(t, 200, &list)
		names := []string{}
		for _, c := range list {
			names = append(names, c.Name)
		}
		if got := strings.Join(names, ", "); got != want {
			t.Errorf("q=%s: %s, want %s", q, got, want)
		}
	}

	olga.delete(contractorPath(id)).ok(t, 204, nil)
	olga.delete(contractorPath(id)).fail(t, 404, "not_found")
	olga.patch(contractorPath(id), map[string]any{"name": "x"}).fail(t, 404, "not_found")
}

func TestContractorValidation(t *testing.T) {
	env := newTestEnv(t)
	olga := env.user("Olga")
	c := addContractor(t, olga, map[string]any{"name": "x"})
	for _, tc := range []struct {
		field string
		value any
	}{
		{"name", ""}, {"name", nil}, {"name", strings.Repeat("ä", 201)}, {"trade", strings.Repeat("x", 201)},
		{"contact_person", strings.Repeat("x", 201)}, {"phone", strings.Repeat("1", 201)}, {"address", strings.Repeat("x", 1001)},
		{"note", strings.Repeat("x", 20001)}, {"email", "nope"}, {"email", "Eva <eva@example.org>"},
		{"website", "javascript:alert(1)"}, {"website", "example.org"},
	} {
		in := map[string]any{"name": "x", tc.field: tc.value}
		if e := olga.post("/contractors", in).fail(t, 422, "validation"); e.Fields[tc.field] == "" || len(e.Fields) != 1 {
			t.Errorf("create %s: %v", tc.field, e.Fields)
		}
		olga.patch(contractorPath(c.ID), map[string]any{tc.field: tc.value}).fail(t, 422, "validation")
	}
	for _, resp := range []*testResponse{env.anonymous().get("/contractors"), env.anonymous().post("/contractors", map[string]any{"name": "x"}),
		env.anonymous().patch(contractorPath(c.ID), map[string]any{"name": "y"}), env.anonymous().delete(contractorPath(c.ID))} {
		resp.fail(t, 401, "unauthorized")
	}
}

func TestContractorInUse(t *testing.T) {
	env := newTestEnv(t)
	olga, sam := env.user("Olga"), env.user("Sam")
	p := dbtest.Project(t, env.db, "BEE", olga.ID)
	task := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: p.ID})
	c := addContractor(t, olga, map[string]any{"name": "Old"})
	first := addCommission(t, olga, task, map[string]any{"title": "a", "contractor_id": c.ID})
	second := addCommission(t, olga, task, map[string]any{"title": "b", "contractor_id": c.ID})
	tap, outside := olga.listen(), sam.listen()

	// Sam is not in the project, but may correct the address book; the project hears of it once.
	sam.patch(contractorPath(c.ID), map[string]any{"name": "New"}).ok(t, 200, nil)
	if d := tap.expect(t, "task.detail_changed"); d["task_id"] != float64(task) || d["actor_id"] != float64(sam.ID) {
		t.Errorf("event: %v", d)
	}
	tap.expect(t, "task.updated") // the name is part of the summary
	sam.patch(contractorPath(c.ID), map[string]any{"name": "New"}).ok(t, 200, nil)
	tap.none(t)
	outside.none(t)
	var list []store.Commission
	olga.get(fmt.Sprintf("/tasks/%d/commissions", task)).ok(t, 200, &list)
	if len(list) != 2 || list[0].Contractor.Name != "New" {
		t.Errorf("commissions: %+v", list)
	}

	sam.delete(contractorPath(c.ID)).fail(t, 409, "conflict")
	olga.delete(commissionPath(first.ID)).ok(t, 204, nil)
	olga.delete(contractorPath(c.ID)).fail(t, 409, "conflict")
	olga.patch(commissionPath(second.ID), map[string]any{"contractor_id": nil}).ok(t, 200, nil)
	olga.delete(contractorPath(c.ID)).ok(t, 204, nil)
}

func TestContractorCommissions(t *testing.T) {
	env := newTestEnv(t)
	olga, sam, vera := env.user("Olga"), env.user("Sam"), env.user("Vera")
	house := dbtest.Project(t, env.db, "BEE", olga.ID)
	party := dbtest.Project(t, env.db, "FEST", sam.ID)
	dbtest.Member(t, env.db, house.ID, vera.ID, "viewer")
	dbtest.Member(t, env.db, party.ID, vera.ID, "viewer")
	kitchen := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: house.ID, Title: "Kitchen"})
	bath := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: house.ID, Title: "Bath"})
	lights := dbtest.Task(t, env.db, dbtest.TaskSpec{ProjectID: party.ID, Title: "Lights"})
	c := addContractor(t, olga, map[string]any{"name": "Elektro Müller"})
	other := addContractor(t, olga, map[string]any{"name": "Other"})
	path := contractorPath(c.ID) + "/commissions"

	titles := func(who *testClient) string {
		t.Helper()
		var list []struct {
			Commission store.Commission  `json:"commission"`
			Task       store.TaskSummary `json:"task"`
		}
		who.get(path).ok(t, 200, &list)
		out := []string{}
		for _, e := range list {
			if e.Commission.TaskID != e.Task.ID || e.Commission.Contractor == nil || e.Commission.Contractor.ID != c.ID {
				t.Errorf("entry: %+v", e)
			}
			out = append(out, e.Task.Title+"/"+e.Commission.Title)
		}
		return strings.Join(out, ", ")
	}
	empty := func(who *testClient) {
		t.Helper()
		if got := strings.TrimSpace(who.get(path).ok(t, 200, nil).Body.String()); got != "[]" {
			t.Errorf("%s sees %s, want []", who.Name, got)
		}
	}

	empty(olga)
	first := addCommission(t, olga, kitchen, map[string]any{"title": "old", "contractor_id": c.ID, "state": "done"})
	addCommission(t, olga, bath, map[string]any{"title": "rejected", "contractor_id": c.ID, "state": "rejected"})
	addCommission(t, olga, kitchen, map[string]any{"title": "new", "contractor_id": c.ID})
	addCommission(t, olga, kitchen, map[string]any{"title": "someone else", "contractor_id": other.ID})
	addCommission(t, olga, kitchen, map[string]any{"title": "nobody yet"})
	// Sam knows the contractor, but not that Olga's project uses it.
	empty(sam)
	addCommission(t, sam, lights, map[string]any{"title": "party", "contractor_id": c.ID})

	for _, tc := range []struct {
		who  *testClient
		want string
	}{
		{olga, "Kitchen/new, Bath/rejected, Kitchen/old"},
		{sam, "Lights/party"},
		{vera, "Lights/party, Kitchen/new, Bath/rejected, Kitchen/old"},
	} {
		if got := titles(tc.who); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.who.Name, got, tc.want)
		}
	}

	// The creation time decides, not the id; archived projects stay visible, left ones do not.
	dbtest.Exec(t, env.db, `UPDATE commissions SET created_at = '2999-01-01T00:00:00.000Z' WHERE id = ?`, first.ID)
	dbtest.Exec(t, env.db, `UPDATE projects SET archived = 1 WHERE id = ?`, house.ID)
	if got, want := titles(olga), "Kitchen/old, Kitchen/new, Bath/rejected"; got != want {
		t.Errorf("by creation: %s, want %s", got, want)
	}
	dbtest.Exec(t, env.db, `DELETE FROM project_members WHERE project_id = ? AND user_id = ?`, house.ID, vera.ID)
	if got := titles(vera); got != "Lights/party" {
		t.Errorf("after leaving: %s", got)
	}

	olga.get("/contractors/9999/commissions").fail(t, 404, "not_found")
	env.anonymous().get(path).fail(t, 401, "unauthorized")
}
