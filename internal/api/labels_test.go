package api

import (
	"fmt"
	"slices"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

func TestLabels(t *testing.T) {
	c := newCrew(t)
	tap := c.viewer.listen()
	var l, l2 store.Label
	c.member.post(c.path("/labels"), `{"name":" garden ","color":"#00FF00"}`).ok(t, 201, &l)
	if l.ID == 0 || l.Name != "garden" || l.Color != "#00ff00" || l.ProjectID != c.p.ID {
		t.Errorf("created: %+v", l)
	}
	tap.expect(t, "project.updated")
	c.member.post(c.path("/labels"), `{"name":"garden","color":"#000000"}`).fail(t, 409, "conflict")
	c.member.post(c.path("/labels"), `{"name":"Attic","color":"#000000"}`).ok(t, 201, &l2)
	tap.expect(t, "project.updated")
	for body, field := range map[string]string{
		`{"name":"","color":"#000000"}`:  "name",
		`{"name":"x"}`:                   "color",
		`{"name":"x","color":"red"}`:     "color",
		`{"name":"x","color":"#12345g"}`: "color",
	} {
		if e := c.member.post(c.path("/labels"), body).fail(t, 422, "validation"); e.Fields[field] == "" {
			t.Errorf("%s: %v", body, e.Fields)
		}
	}

	path := fmt.Sprintf("/labels/%d", l.ID)
	c.member.patch(path, `{"color":"#112233"}`).ok(t, 200, &l)
	if l.Name != "garden" || l.Color != "#112233" {
		t.Errorf("colour changed: %+v", l)
	}
	c.member.patch(path, `{"name":"yard"}`).ok(t, 200, &l)
	if l.Name != "yard" || l.Color != "#112233" {
		t.Errorf("name changed: %+v", l)
	}
	tap.expect(t, "project.updated")
	tap.expect(t, "project.updated")
	c.member.patch(path, `{}`).ok(t, 200, nil)
	c.member.patch(path, `{"name":"Attic"}`).fail(t, 409, "conflict")
	c.member.patch(path, `{"name":null}`).fail(t, 422, "validation")
	c.member.patch(path, `{"color":null}`).fail(t, 422, "validation")
	tap.none(t)

	var d projectDetail
	c.viewer.get(c.path("")).ok(t, 200, &d)
	if len(d.Labels) != 2 || d.Labels[0].Name != "Attic" || d.Labels[1].Name != "yard" {
		t.Errorf("labels: %+v", d.Labels)
	}

	// Deleting a label takes it off the tasks.
	task := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID})
	dbtest.Exec(t, c.env.db, `INSERT INTO task_labels (task_id, label_id) VALUES (?, ?), (?, ?)`, task, l.ID, task, l2.ID)
	c.member.delete(path).ok(t, 204, nil)
	tap.expect(t, "project.updated")
	got := tap.expect(t, "task.updated")["task"].(map[string]any)
	if ids := got["label_ids"].([]any); len(ids) != 1 || ids[0] != float64(l2.ID) {
		t.Errorf("label_ids: %v", ids)
	}
	tap.none(t)
	c.member.delete(path).fail(t, 404, "not_found")
}

// A subtask has the labels of its task besides its own (item 108): live, and nothing is written into it.
func TestInheritedLabels(t *testing.T) {
	tm := newTeam(t)
	bug := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'bug', '#f00')`, tm.p.ID)
	ui := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'ui', '#0f0')`, tm.p.ID)
	bath := tm.newTask(t, body{"title": "Bath"})
	tiles := tm.newTask(t, body{"title": "Tiles", "parent_id": bath.ID, "label_ids": []int64{ui}})
	other := tm.newTask(t, body{"title": "Garden"})
	check := func(id int64, own, inherited []int64) {
		t.Helper()
		if got := tm.task(t, id); !slices.Equal(got.LabelIDs, own) || !slices.Equal(got.Inherited, inherited) || got.Inherited == nil {
			t.Errorf("%s: own %v, inherited %v; want %v and %v", got.Ref, got.LabelIDs, got.Inherited, own, inherited)
		}
	}
	tap := tm.viewer.listen()
	setLabels := func(id int64, labels ...int64) {
		t.Helper()
		tm.member.patch(taskPath(id), body{"label_ids": append([]int64{}, labels...)}).ok(t, 200, nil)
	}

	setLabels(bath.ID, bug, ui)
	wantEvents(t, tap, "task.updated BEE-1", "task.updated BEE-2")
	check(bath.ID, []int64{bug, ui}, []int64{})
	check(tiles.ID, []int64{ui}, []int64{bug, ui}) // ui is both
	setLabels(bath.ID, bug, ui)                    // nothing new
	setLabels(tiles.ID)
	wantEvents(t, tap, "task.updated BEE-2")
	check(tiles.ID, []int64{}, []int64{bug, ui})
	setLabels(bath.ID, bug)
	check(tiles.ID, []int64{}, []int64{bug})

	// It follows the task it belongs to, and loses them when it becomes a task of its own.
	setLabels(other.ID, ui)
	var got tk
	tm.member.patch(taskPath(tiles.ID), body{"parent_id": other.ID}).ok(t, 200, &got)
	check(tiles.ID, []int64{}, []int64{ui})
	tm.member.patch(taskPath(tiles.ID), body{"parent_id": nil}).ok(t, 200, &got)
	check(tiles.ID, []int64{}, []int64{})
	tm.member.patch(taskPath(tiles.ID), body{"parent_id": bath.ID}).ok(t, 200, &got)
	check(tiles.ID, []int64{}, []int64{bug})

	// Deleting the label tells the subtasks as well.
	tap.events()
	tm.member.delete(fmt.Sprintf("/labels/%d", bug)).ok(t, 204, nil)
	wantEvents(t, tap, "project.updated 0", "task.updated BEE-1", "task.updated BEE-2")
	check(tiles.ID, []int64{}, []int64{})
}
