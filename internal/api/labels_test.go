package api

import (
	"fmt"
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
