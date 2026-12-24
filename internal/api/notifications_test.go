package api

import (
	"fmt"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
)

func TestNotifications(t *testing.T) {
	tm := newTeam(t)
	other := dbtest.Project(t, tm.db, "OTH", tm.owner.ID)
	dbtest.Member(t, tm.db, other.ID, tm.member.ID, "viewer")
	a := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: tm.p.ID})
	b := dbtest.Task(t, tm.db, dbtest.TaskSpec{ProjectID: other.ID})
	add := func(user *testClient, task int64) int64 {
		return dbtest.Exec(t, tm.db, `INSERT INTO notifications (user_id, kind, task_id, actor_id, created_at) VALUES (?, 'assigned', ?, ?, ?)`,
			user.ID, task, tm.owner.ID, dbtest.Now())
	}
	n1, n2, n3 := add(tm.member, a), add(tm.member, b), add(tm.member, a)
	theirs := add(tm.viewer, a)

	check := func(query string, unread int, ids ...int64) {
		t.Helper()
		var list notificationList
		tm.member.get("/notifications"+query).ok(t, 200, &list)
		got := []int64{}
		for _, n := range list.Items {
			got = append(got, n.ID)
		}
		if fmt.Sprint(got) != fmt.Sprint(ids) || list.UnreadCount != unread {
			t.Errorf("%q: %v, %d unread; want %v, %d", query, got, list.UnreadCount, ids, unread)
		}
	}
	check("", 3, n3, n2, n1)
	check("?limit=1", 3, n3)
	check("?limit=0", 3, n3) // clamped
	tm.member.get("/notifications?limit=x").fail(t, 400, "bad_request")
	tm.member.get("/notifications?unread=x").fail(t, 400, "bad_request")

	// Two open tabs of the reader hear of what is read in one of them, nobody else does.
	tabs, bystander := []*eventTap{tm.member.listen(), tm.member.listen()}, tm.owner.listen()
	heard := func(ids ...int64) {
		t.Helper()
		for _, tab := range tabs {
			if ev := tab.expect(t, "notification.read"); fmt.Sprint(ev["ids"]) != fmt.Sprint(ids) || ev["actor_id"] != float64(tm.member.ID) {
				t.Errorf("event %v, want ids %v", ev, ids)
			}
			tab.none(t)
		}
		bystander.none(t)
	}

	read := func(id int64) string { return fmt.Sprintf("/notifications/%d/read", id) }
	tm.member.post(read(n3), nil).ok(t, 204, nil)
	heard(n3)
	tm.member.post(read(n3), nil).ok(t, 204, nil) // again: nothing changes, nothing to tell
	tabs[0].none(t)
	check("", 2, n3, n2, n1)
	check("?unread=true", 2, n2, n1)

	// Personal: the notification of someone else does not exist.
	tm.member.post(read(theirs), nil).fail(t, 404, "not_found")
	tm.member.post(read(999), nil).fail(t, 404, "not_found")
	tabs[0].none(t)

	// Out of the project: its tasks are no longer shown, nor counted.
	dbtest.Exec(t, tm.db, `DELETE FROM project_members WHERE project_id = ? AND user_id = ?`, other.ID, tm.member.ID)
	check("", 1, n3, n1)

	tm.member.post("/notifications/read-all", nil).ok(t, 204, nil)
	heard(n1, n2)
	tm.member.post("/notifications/read-all", nil).ok(t, 204, nil)
	tabs[0].none(t)
	check("", 0, n3, n1)
	check("?unread=true", 0)
	if n := dbtest.Count(t, tm.db, `SELECT count(*) FROM notifications WHERE id = ? AND read_at IS NULL`, theirs); n != 1 {
		t.Error("read-all touched another user's notifications")
	}
	tm.anonymous().get("/notifications").fail(t, 401, "unauthorized")
}
