package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// team is a project with one user per role, and someone outside.
type team struct {
	*testEnv
	owner, member, viewer, stranger *testClient
	p                               dbtest.ProjectFixture
}

func newTeam(t *testing.T) *team {
	env := newTestEnv(t)
	tm := &team{testEnv: env, owner: env.user("Olga Meier"), member: env.user("Max"), viewer: env.user("Vera"), stranger: env.user("Sam")}
	tm.p = dbtest.Project(t, env.db, "BEE", tm.owner.ID)
	dbtest.Member(t, env.db, tm.p.ID, tm.member.ID, "member")
	dbtest.Member(t, env.db, tm.p.ID, tm.viewer.ID, "viewer")
	return tm
}

type notificationList struct {
	Items []struct {
		ID   int64
		Kind string
		Task struct {
			ID  int64
			Ref string
		}
		Actor *store.User
		Read  bool
	}
	UnreadCount int `json:"unread_count"`
}

// kinds returns the kinds of the user's notifications, newest first.
func (c *testClient) kinds(t *testing.T) []string {
	t.Helper()
	var list notificationList
	c.get("/notifications").ok(t, 200, &list)
	kinds := []string{}
	for _, n := range list.Items {
		kinds = append(kinds, n.Kind)
	}
	return kinds
}

func TestComments(t *testing.T) {
	tm := newTeam(t)
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	path := fmt.Sprintf("/tasks/%d/comments", task)

	if body := strings.TrimSpace(tm.viewer.get(path).ok(t, 200, nil).Body.String()); body != "[]" {
		t.Errorf("empty list: %s", body)
	}

	tap := tm.viewer.listen()
	var c store.Comment
	tm.member.post(path, map[string]any{"body": "  **hello**\n\n"}).ok(t, 201, &c)
	if c.Body != "  **hello**" || c.Author.ID != tm.member.ID || c.TaskID != task || c.Edited || c.CreatedAt != c.UpdatedAt {
		t.Errorf("created: %+v", c)
	}
	if data := tap.expect(t, "task.detail_changed"); data["task_id"] != float64(task) || data["actor_id"] != float64(tm.member.ID) {
		t.Errorf("detail_changed: %v", data)
	}
	if data := tap.expect(t, "task.updated"); data["task"].(map[string]any)["comment_count"] != 1.0 {
		t.Errorf("updated: %v", data)
	}
	tap.none(t)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM activity WHERE task_id = ? AND kind = 'comment_added' AND actor_id = ?`, task, tm.member.ID); n != 1 {
		t.Errorf("activity rows: %d", n)
	}

	// Editing: the author only, not even the owner.
	one := fmt.Sprintf("/comments/%d", c.ID)
	tm.member.patch(one, map[string]any{"body": "  **hello**"}).ok(t, 200, &c)
	if c.Edited {
		t.Error("an unchanged text counts as edited")
	}
	tap.none(t)
	tm.owner.patch(one, map[string]any{"body": "x"}).fail(t, 403, "forbidden")
	tm.member.patch(one, map[string]any{"body": "bye"}).ok(t, 200, &c)
	if !c.Edited || c.Body != "bye" {
		t.Errorf("edited: %+v", c)
	}
	tap.expect(t, "task.detail_changed")

	// Validation.
	for _, body := range []string{"", " \n\t", strings.Repeat("ä", maxCommentLength+1)} {
		if e := tm.member.post(path, map[string]any{"body": body}).fail(t, 422, "validation"); e.Fields["body"] == "" {
			t.Errorf("fields: %v", e.Fields)
		}
		tm.member.patch(one, map[string]any{"body": body}).fail(t, 422, "validation")
	}
	tm.member.post(path, map[string]any{"body": strings.Repeat("ä", maxCommentLength)}).ok(t, 201, nil)
	tm.member.post(path, `{"body": 1}`).fail(t, 400, "bad_request")

	// Oldest first.
	tm.owner.post(path, map[string]any{"body": "last"}).ok(t, 201, nil)
	var list []store.Comment
	tm.viewer.get(path).ok(t, 200, &list)
	if len(list) != 3 || list[0].ID != c.ID || list[2].Body != "last" {
		t.Errorf("list: %d", len(list))
	}

	// Deleting: a member not the comments of others, the owner any, the author their own.
	tm.member.delete(fmt.Sprintf("/comments/%d", list[2].ID)).fail(t, 403, "forbidden")
	tap.all()
	tm.owner.delete(one).ok(t, 204, nil)
	tap.expect(t, "task.detail_changed")
	tap.expect(t, "task.updated")
	tm.member.delete(fmt.Sprintf("/comments/%d", list[1].ID)).ok(t, 204, nil)
	tm.owner.delete(one).fail(t, 404, "not_found")
	tm.member.patch(one, map[string]any{"body": "x"}).fail(t, 404, "not_found")
}

func TestCommentPermissions(t *testing.T) {
	tm := newTeam(t)
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	path := fmt.Sprintf("/tasks/%d/comments", task)
	body := map[string]any{"body": "x"}
	for _, m := range []struct {
		who          *testClient
		read, create int
	}{{tm.owner, 200, 201}, {tm.member, 200, 201}, {tm.viewer, 200, 403}, {tm.stranger, 404, 404}, {tm.anonymous(), 401, 401}} {
		m.who.get(path).ok(t, m.read, nil)
		m.who.post(path, body).ok(t, m.create, nil)
	}
	// A comment of someone else, and one's own after losing the role.
	mine := dbtest.Exec(t, tm.db, `INSERT INTO comments (task_id, author_id, body, created_at, updated_at) VALUES (?, ?, 'x', ?, ?)`, task, tm.member.ID, dbtest.Now(), dbtest.Now())
	one := fmt.Sprintf("/comments/%d", mine)
	for who, want := range map[*testClient]int{tm.viewer: 403, tm.stranger: 404} {
		who.patch(one, body).ok(t, want, nil)
		who.delete(one).ok(t, want, nil)
	}
	// Not visible and not existing look the same.
	if a, b := tm.stranger.delete(one).Body.String(), tm.stranger.delete("/comments/999").Body.String(); a != b {
		t.Errorf("a stranger can tell: %s %s", a, b)
	}
	dbtest.Member(t, tm.db, tm.p.ID, tm.member.ID, "viewer")
	tm.member.patch(one, body).fail(t, 403, "forbidden")
	tm.member.delete(one).fail(t, 403, "forbidden")
}

func TestCommentNotifications(t *testing.T) {
	tm := newTeam(t)
	anna := tm.user("Anna")
	dbtest.Member(t, tm.db, tm.p.ID, anna.ID, "member")
	// Created by the owner, assigned to Anna.
	task := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID, AssigneeID: anna.ID})
	path := fmt.Sprintf("/tasks/%d/comments", task)
	expect := func(who *testClient, want ...string) {
		t.Helper()
		if got := who.kinds(t); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", who.Name, got, want)
		}
	}

	tap := tm.owner.listen()
	var c store.Comment
	// A mention replaces the "commented" one; a stranger cannot be mentioned; not oneself.
	tm.member.post(path, map[string]any{"body": "@olga @Sam @Max `@Vera` look"}).ok(t, 201, &c)
	expect(tm.owner, "mentioned")
	expect(anna, "commented")
	expect(tm.member)
	expect(tm.viewer)
	expect(tm.stranger)
	tap.expect(t, "task.detail_changed")
	tap.expect(t, "task.updated")
	n := tap.expect(t, "notification.created")["notification"].(map[string]any)
	if n["kind"] != "mentioned" || n["actor"].(map[string]any)["name"] != "Max" {
		t.Errorf("event: %v", n)
	}

	// Who has commented hears of the next comment.
	anna.post(path, map[string]any{"body": "ok"}).ok(t, 201, nil)
	expect(tm.member, "commented")
	expect(tm.owner, "commented", "mentioned")
	expect(anna, "commented")

	// An edit notifies only those it newly mentions.
	tm.member.patch(fmt.Sprintf("/comments/%d", c.ID), map[string]any{"body": "@olga @vera look"}).ok(t, 200, nil)
	expect(tm.viewer, "mentioned")
	expect(tm.owner, "commented", "mentioned")
	expect(anna, "commented")
}
