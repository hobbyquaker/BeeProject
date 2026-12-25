package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

func assigneesOf(task tk) []string {
	out := []string{}
	for _, u := range task.Assignees {
		out = append(out, u.Name)
	}
	return out
}

// Several people on one task (item 79, D-39): the list is kept in order, everybody new on it is
// told and watches, and each change is one row of the log.
func TestSeveralAssignees(t *testing.T) {
	tm := newTeam(t)
	nora := tm.user("Nora")
	dbtest.Member(t, tm.db, tm.p.ID, nora.ID, "member")
	step := func(in body, want ...string) tk {
		t.Helper()
		var got tk
		tm.owner.patch(taskPath(1), in).ok(t, 200, &got)
		if !slices.Equal(assigneesOf(got), append([]string{}, want...)) {
			t.Fatalf("%v: %v, want %v", in, assigneesOf(got), want)
		}
		return got
	}
	created := tm.newTask(t, body{"title": "Paint", "assignee_ids": []int64{nora.ID, tm.owner.ID, nora.ID}})
	if created.ID != 1 || !slices.Equal(assigneesOf(created), []string{"Nora", "Olga Meier"}) {
		t.Fatalf("created: %+v", created)
	}
	if n, o := nora.kinds(t), tm.owner.kinds(t); !slices.Equal(n, []string{"assigned"}) || !slices.Equal(o, []string{"assigned"}) {
		t.Errorf("told: Nora %v, Olga %v", n, o)
	}

	step(body{"assignee_ids": []int64{nora.ID, tm.owner.ID, tm.member.ID}}, "Nora", "Olga Meier", "Max")
	if n := len(nora.kinds(t)); n != 2 { // assigned, and "changed" as a watcher
		t.Errorf("Nora has %d notifications", n)
	}
	if got := tm.member.kinds(t); !slices.Equal(got, []string{"assigned"}) {
		t.Errorf("Max: %v", got)
	}
	// Another order is kept, but is no news.
	log := activityOf(t, tm.owner, 1)
	step(body{"assignee_ids": []int64{tm.member.ID, nora.ID, tm.owner.ID}}, "Max", "Nora", "Olga Meier")
	if now := activityOf(t, tm.owner, 1); !slices.Equal(now, log) {
		t.Errorf("reordering was logged: %v", now)
	}
	step(body{"assignee_ids": []int64{tm.member.ID, nora.ID}}, "Max", "Nora")
	step(body{"assignee_id": tm.owner.ID}, "Olga Meier")
	step(body{"assignee_ids": nil})
	want := []string{
		`task_created {"title":"Paint"}`,
		`assignee_changed {"from":["Nora","Olga Meier"],"to":["Nora","Olga Meier","Max"]}`,
		`assignee_changed {"from":["Max","Nora","Olga Meier"],"to":["Max","Nora"]}`,
		`assignee_changed {"from":["Max","Nora"],"to":["Olga Meier"]}`,
		`assignee_changed {"from":["Olga Meier"],"to":[]}`,
	}
	if got := activityOf(t, tm.owner, 1); !slices.Equal(got, want) {
		t.Errorf("activity:\n got %q\nwant %q", got, want)
	}
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM task_watches WHERE task_id = 1 AND reason = 'assigned'`); n != 0 {
		t.Errorf("%d people still watch because they were assigned", n)
	}

	// Everybody assigned hears of a comment, and that the task is free.
	step(body{"assignee_ids": []int64{nora.ID, tm.member.ID}}, "Nora", "Max")
	blocker := tm.newTask(t, body{"title": "Sand"})
	tm.owner.post(taskPath(1)+"/dependencies", body{"blocked_by_id": blocker.ID}).ok(t, 200, nil)
	tm.owner.post(taskPath(1)+"/comments", body{"body": "soon"}).ok(t, 201, nil)
	tm.owner.patch(taskPath(blocker.ID), body{"status_id": tm.p.Done}).ok(t, 200, nil)
	for _, c := range []*testClient{nora, tm.member} {
		if got := c.kinds(t); !slices.Contains(got, "commented") || !slices.Contains(got, "unblocked") {
			t.Errorf("%d: %v", c.ID, got)
		}
	}
}

// The limit to one person per task stops new assignments and takes nobody off a task.
func TestOneAssigneePerTask(t *testing.T) {
	tm := newTeam(t)
	project := fmt.Sprintf("/projects/%d", tm.p.ID)
	three := []int64{tm.owner.ID, tm.member.ID, tm.viewer.ID}
	shared := tm.newTask(t, body{"title": "Paint", "assignee_ids": three})
	tm.newTask(t, body{"title": "Over", "assignee_ids": three, "status_id": tm.p.Done})
	single := tm.newTask(t, body{"title": "Sand", "assignee_id": tm.member.ID})

	tm.member.patch(project, body{"multiple_assignees": false}).fail(t, 403, "forbidden")
	tm.owner.patch(project, body{"multiple_assignees": nil}).fail(t, 422, "validation")
	var p store.Project
	tm.owner.get(project).ok(t, 200, &p)
	if !p.MultipleAssignees || p.SharedTaskCount != 1 || p.Color != nil {
		t.Errorf("before: %+v", p)
	}
	tm.owner.patch(project, body{"multiple_assignees": false}).ok(t, 200, &p)
	if p.MultipleAssignees || p.SharedTaskCount != 1 {
		t.Errorf("limited: %+v", p)
	}
	if got := tm.task(t, shared.ID); len(got.Assignees) != 3 {
		t.Errorf("the limit unassigned somebody: %v", assigneesOf(got))
	}

	refused := func(r *testResponse) {
		t.Helper()
		if e := r.fail(t, 422, store.CodeOneAssignee); e.Fields["assignee_ids"] == "" {
			t.Errorf("fields: %v", e.Fields)
		}
	}
	refused(tm.member.patch(taskPath(single.ID), body{"assignee_ids": []int64{tm.member.ID, tm.owner.ID}}))
	refused(tm.member.post(project+"/tasks", body{"title": "x", "assignee_ids": three}))
	// One for another is fine, and so is taking people off a shared task one by one.
	tm.member.patch(taskPath(single.ID), body{"assignee_ids": []int64{tm.owner.ID}}).ok(t, 200, nil)
	var got tk
	tm.member.patch(taskPath(shared.ID), body{"assignee_ids": three[:2]}).ok(t, 200, &got)
	if len(got.Assignees) != 2 {
		t.Errorf("after taking one off: %v", assigneesOf(got))
	}
	refused(tm.member.patch(taskPath(shared.ID), body{"assignee_ids": three}))
	tm.member.patch(taskPath(shared.ID), body{"title": "Paint it"}).ok(t, 200, nil)

	tm.owner.patch(project, body{"multiple_assignees": true}).ok(t, 200, nil)
	tm.member.patch(taskPath(single.ID), body{"assignee_ids": three}).ok(t, 200, nil)
}

// Who left the project stays on the task while others come and go.
func TestFormerMemberStaysAssigned(t *testing.T) {
	tm := newTeam(t)
	task := tm.newTask(t, body{"title": "Paint", "assignee_ids": []int64{tm.viewer.ID}})
	tm.owner.delete(fmt.Sprintf("/projects/%d/members/%d", tm.p.ID, tm.viewer.ID)).ok(t, 204, nil)
	var got tk
	tm.owner.patch(taskPath(task.ID), body{"assignee_ids": []int64{tm.viewer.ID, tm.member.ID}}).ok(t, 200, &got)
	if len(got.Assignees) != 2 {
		t.Errorf("%v", assigneesOf(got))
	}
	tm.owner.patch(taskPath(task.ID), body{"assignee_ids": []int64{tm.member.ID}}).ok(t, 200, nil)
	tm.owner.patch(taskPath(task.ID), body{"assignee_ids": []int64{tm.viewer.ID}}).fail(t, 422, "validation")
}

func TestProjectColor(t *testing.T) {
	tm := newTeam(t)
	project := fmt.Sprintf("/projects/%d", tm.p.ID)
	var p store.Project
	tm.owner.patch(project, body{"color": "sage"}).ok(t, 200, &p)
	if p.Color == nil || *p.Color != "sage" {
		t.Errorf("%+v", p)
	}
	for _, bad := range []string{"#a1b2c3", "", "Sage", "url(x)", "orange"} {
		if e := tm.owner.patch(project, body{"color": bad}).fail(t, 422, "validation"); e.Fields["color"] == "" {
			t.Errorf("%q: %v", bad, e.Fields)
		}
	}
	p = store.Project{}
	tm.owner.patch(project, body{"color": nil}).ok(t, 200, &p)
	if p.Color != nil {
		t.Errorf("not cleared: %+v", p)
	}
}

// The assistant puts several people on a task, takes it back in the same order, and is told of a
// project's limit before there is a card.
func TestAssistantAssignees(t *testing.T) {
	r := newAssistantRig(t)
	h := newHousehold(t, r)
	conv := h.olga.conversation(t)
	who := func() []string {
		var got tk
		h.olga.get(taskPath(h.fliesen)).ok(t, 200, &got)
		return assigneesOf(got)
	}
	r.propose(t, h.olga, conv, "Zu zweit", `{"op":"update_task","task":"BAD-2","assignees":["Pia","me"]}`)
	if p := h.olga.proposalAction(t, conv, "p1", "apply", 200); !hasField(p.Items[0], "assignee", []string{"Pia"}, []string{"Pia", "Olga"}) {
		t.Errorf("%+v", p.Items[0])
	}
	if got := who(); !slices.Equal(got, []string{"Pia", "Olga"}) {
		t.Fatalf("applied: %v", got)
	}
	h.olga.proposalAction(t, conv, "p1", "undo", 200)
	if got := who(); !slices.Equal(got, []string{"Pia"}) {
		t.Fatalf("undone: %v", got)
	}

	h.olga.patch(fmt.Sprintf("/projects/%d", h.p.ID), body{"multiple_assignees": false}).ok(t, 200, nil)
	evs := r.propose(t, h.olga, conv, "Zu zweit", `{"op":"update_task","task":"BAD-2","assignees":["Pia","Olga"]}`)
	if e := toolEvent(evs, "propose_changes"); !e.Failed || !strings.Contains(e.Error, "BAD allows one person per task") {
		t.Errorf("with the limit: %+v", e)
	}
	// The single name of before still works.
	r.propose(t, h.olga, conv, "Tauschen", `{"op":"update_task","task":"BAD-2","assignee":"me"}`)
	h.olga.proposalAction(t, conv, "p2", "apply", 200)
	if got := who(); !slices.Equal(got, []string{"Olga"}) {
		t.Errorf("handed over: %v", got)
	}
}
