package api

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// news returns the user's notifications as "kind" or, for the ones about an activity row,
// "kind:activity kind", oldest first, and marks them all as read.
func (c *testClient) news(t *testing.T) []string {
	t.Helper()
	var list struct {
		Items []struct {
			Kind     string
			Read     bool
			Activity *struct{ Kind string }
		}
	}
	c.get("/notifications?unread=true&limit=200").ok(t, 200, &list)
	out := []string{}
	for i := len(list.Items) - 1; i >= 0; i-- {
		n := list.Items[i]
		if n.Activity != nil {
			out = append(out, n.Kind+":"+n.Activity.Kind)
		} else {
			out = append(out, n.Kind)
		}
	}
	c.post("/notifications/read-all", nil).ok(t, 204, nil)
	return out
}

func wantNews(t *testing.T, who *testClient, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := who.news(t); !reflect.DeepEqual(got, want) {
		t.Errorf("%s got %v, want %v", who.Name, got, want)
	}
}

type watchState struct {
	Watching    bool
	WatchReason *string `json:"watch_reason"`
	Watchers    []store.User
}

func (c *testClient) watch(t *testing.T, task int64) (reason string, watchers []string) {
	t.Helper()
	var w watchState
	c.get(fmt.Sprintf("/tasks/%d", task)).ok(t, 200, &w)
	if w.Watching != (w.WatchReason != nil) {
		t.Fatalf("watching %v with reason %v", w.Watching, w.WatchReason)
	}
	if w.WatchReason != nil {
		reason = *w.WatchReason
	}
	watchers = []string{}
	for _, u := range w.Watchers {
		watchers = append(watchers, u.Name)
	}
	return reason, watchers
}

func TestWatching(t *testing.T) {
	tm := newTeam(t)
	olga, max, vera := tm.owner, tm.member, tm.viewer
	sam := tm.stranger
	dbtest.Member(t, tm.db, tm.p.ID, sam.ID, "member")
	tasks := fmt.Sprintf("/projects/%d/tasks", tm.p.ID)

	// Creating makes the creator watch; nobody is told of what they did themselves.
	var task struct{ ID int64 }
	max.post(tasks, map[string]any{"title": "Streichen"}).ok(t, 201, &task)
	path := fmt.Sprintf("/tasks/%d", task.ID)
	if reason, watchers := max.watch(t, task.ID); reason != "created" || !reflect.DeepEqual(watchers, []string{"Max"}) {
		t.Errorf("after creating: %q %v", reason, watchers)
	}
	wantNews(t, max)

	// A change by someone else reaches the watcher as "changed" with the activity row.
	olga.patch(path, map[string]any{"status_id": tm.p.InProgress}).ok(t, 200, nil)
	wantNews(t, max, "changed:status_changed")
	wantNews(t, olga)
	if reason, _ := olga.watch(t, task.ID); reason != "" {
		t.Errorf("changing a status made Olga watch: %q", reason)
	}

	// An assignment: the assignee hears "assigned" and nothing on top, also not for the due date
	// of the same change, and watches from now on. The watcher hears of both fields.
	olga.patch(path, map[string]any{"assignee_id": vera.ID, "due_date": "2027-01-31"}).ok(t, 200, nil)
	wantNews(t, vera, "assigned:assignee_changed")
	wantNews(t, max, "changed:assignee_changed", "changed:due_date_changed")
	if reason, watchers := vera.watch(t, task.ID); reason != "assigned" || !reflect.DeepEqual(watchers, []string{"Max", "Vera"}) {
		t.Errorf("after the assignment: %q %v", reason, watchers)
	}

	// A comment with a mention: one notification each, the specific kind, never "changed" too.
	olga.post(path+"/comments", map[string]any{"body": "Farbe ist da, @Sam hilft"}).ok(t, 201, nil)
	wantNews(t, max, "commented:comment_added")
	wantNews(t, vera, "commented:comment_added")
	wantNews(t, sam, "mentioned:comment_added")
	wantNews(t, olga)
	if reason, _ := olga.watch(t, task.ID); reason != "commented" {
		t.Errorf("Olga after commenting: %q", reason)
	}
	if reason, _ := sam.watch(t, task.ID); reason != "mentioned" {
		t.Errorf("Sam after the mention: %q", reason)
	}

	// Labels are housekeeping: logged, not told.
	label := dbtest.Exec(t, tm.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'innen', '#fff')`, tm.p.ID)
	olga.patch(path, map[string]any{"label_ids": []int64{label}}).ok(t, 200, nil)
	wantNews(t, max)

	// Ending a watch is remembered: no more changes, no more comments; a watch for an automatic
	// reason does not come back by commenting, but a mention and an assignment bring it back.
	var res struct {
		Watching bool
		Reason   *string
	}
	max.delete(path+"/watch").ok(t, 200, &res)
	if res.Watching || res.Reason != nil {
		t.Errorf("DELETE watch: %+v", res)
	}
	olga.patch(path, map[string]any{"priority": "high"}).ok(t, 200, nil)
	olga.post(path+"/comments", map[string]any{"body": "noch ein Wort"}).ok(t, 201, nil)
	wantNews(t, max)
	wantNews(t, vera, "changed:priority_changed", "commented:comment_added")
	wantNews(t, sam, "changed:priority_changed", "changed:comment_added") // a watcher who took no part: "changed"
	max.post(path+"/comments", map[string]any{"body": "ich bin raus"}).ok(t, 201, nil)
	if reason, _ := max.watch(t, task.ID); reason != "" {
		t.Errorf("commenting brought Max's watch back: %q", reason)
	}
	olga.post(path+"/comments", map[string]any{"body": "@Max doch nicht"}).ok(t, 201, nil)
	wantNews(t, max, "mentioned:comment_added")
	if reason, _ := max.watch(t, task.ID); reason != "mentioned" {
		t.Errorf("Max after the mention: %q", reason)
	}
	vera.news(t)
	sam.news(t)
	olga.news(t)

	// By hand.
	max.put(path+"/watch", nil).ok(t, 200, &res)
	if !res.Watching || res.Reason == nil || *res.Reason != "manual" {
		t.Errorf("PUT watch: %+v", res)
	}
	max.put(path+"/watch", nil).ok(t, 200, nil) // again: fine

	// Handing the task over: who watched only as the assignee stops, and hears of it once more.
	olga.patch(path, map[string]any{"assignee_id": sam.ID}).ok(t, 200, nil)
	wantNews(t, vera, "changed:assignee_changed")
	wantNews(t, sam, "assigned:assignee_changed")
	if reason, watchers := vera.watch(t, task.ID); reason != "" || !reflect.DeepEqual(watchers, []string{"Max", "Olga Meier", "Sam"}) {
		t.Errorf("after handing over: %q %v", reason, watchers)
	}
	if reason, _ := sam.watch(t, task.ID); reason != "mentioned" {
		t.Errorf("Sam keeps the reason he had: %q", reason)
	}

	// Outsiders: the task does not exist for them.
	outsider := tm.user("Otto")
	outsider.put(path+"/watch", nil).fail(t, 404, "not_found")
	outsider.delete(path+"/watch").fail(t, 404, "not_found")
	tm.anonymous().put(path+"/watch", nil).fail(t, 401, "unauthorized")

	// Leaving the project ends the watches in it.
	olga.delete(fmt.Sprintf("/projects/%d/members/%d", tm.p.ID, sam.ID)).ok(t, 204, nil)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM task_watches WHERE user_id = ?`, sam.ID); n != 0 {
		t.Errorf("%d watches left after leaving", n)
	}
}

func TestWatchingProject(t *testing.T) {
	tm := newTeam(t)
	olga, max, vera := tm.owner, tm.member, tm.viewer
	project := fmt.Sprintf("/projects/%d", tm.p.ID)
	old := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, Title: "Altbestand"})

	var p struct{ Watching bool }
	vera.get(project).ok(t, 200, &p)
	if p.Watching {
		t.Error("watching before asking for it")
	}
	tap := vera.listen()
	vera.put(project+"/watch", nil).ok(t, 200, &p)
	tap.expect(t, "project.updated")
	vera.get(project).ok(t, 200, &p)
	if !p.Watching {
		t.Error("PUT did not watch")
	}
	if reason, watchers := vera.watch(t, old); reason != "project" || !reflect.DeepEqual(watchers, []string{"Vera"}) {
		t.Errorf("a task of a watched project: %q %v", reason, watchers)
	}

	// Existing and new tasks; a new subtask is one piece of news.
	olga.patch(fmt.Sprintf("/tasks/%d", old), map[string]any{"title": "Bestand"}).ok(t, 200, nil)
	wantNews(t, vera, "changed:title_changed")
	var parent, sub struct{ ID int64 }
	max.post(project+"/tasks", map[string]any{"title": "Gästezimmer"}).ok(t, 201, &parent)
	wantNews(t, vera, "changed:task_created")
	olga.post(project+"/tasks", map[string]any{"title": "Vorhänge", "parent_id": parent.ID}).ok(t, 201, &sub)
	wantNews(t, vera, "changed:task_created")
	wantNews(t, max, "changed:subtask_added") // watches the parent only
	if reason, _ := max.watch(t, sub.ID); reason != "" {
		t.Errorf("watching a parent watches its subtasks: %q", reason)
	}

	// A dependency is logged on both tasks: who watches both hears of it once.
	olga.post(fmt.Sprintf("/tasks/%d/dependencies", parent.ID), map[string]any{"blocked_by_id": old}).ok(t, 200, nil)
	wantNews(t, vera, "changed:dependency_added")
	wantNews(t, max, "changed:dependency_added")

	// One task out of the project's watch, and back with "all".
	vera.delete(fmt.Sprintf("/tasks/%d/watch", old)).ok(t, 200, nil)
	olga.patch(fmt.Sprintf("/tasks/%d", old), map[string]any{"priority": "low"}).ok(t, 200, nil)
	wantNews(t, vera)
	vera.put(project+"/watch", nil).ok(t, 200, nil)
	olga.patch(fmt.Sprintf("/tasks/%d", old), map[string]any{"priority": "high"}).ok(t, 200, nil)
	wantNews(t, vera, "changed:priority_changed")

	// Deleting a column moves all its tasks: a reorganisation, not news about each of them.
	for i := 0; i < 12; i++ {
		dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, StatusID: tm.p.Refine})
	}
	olga.delete(fmt.Sprintf("/statuses/%d?move_to=%d", tm.p.Refine, tm.p.Idea)).ok(t, 204, nil)
	wantNews(t, vera)
	// A small column is told.
	olga.patch(fmt.Sprintf("/tasks/%d", old), map[string]any{"status_id": tm.p.Ready}).ok(t, 200, nil)
	vera.news(t)
	olga.delete(fmt.Sprintf("/statuses/%d?move_to=%d", tm.p.Ready, tm.p.Idea)).ok(t, 204, nil)
	wantNews(t, vera, "changed:status_changed")

	vera.delete(project+"/watch").ok(t, 200, &p)
	if p.Watching {
		t.Error("DELETE did not end the watch")
	}
	olga.patch(fmt.Sprintf("/tasks/%d", parent.ID), map[string]any{"priority": "high"}).ok(t, 200, nil)
	wantNews(t, vera)
	tm.stranger.put(project+"/watch", nil).fail(t, 404, "not_found")
}
