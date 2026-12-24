package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// crew is a project with one user per role and one who is not a member.
type crew struct {
	env                             *testEnv
	owner, member, viewer, stranger *testClient
	p                               dbtest.ProjectFixture
}

func newCrew(t *testing.T) crew {
	t.Helper()
	env := newTestEnv(t)
	c := crew{env: env, owner: env.user("Olga"), member: env.user("Max"), viewer: env.user("Vera"), stranger: env.user("Sam")}
	c.p = dbtest.Project(t, env.db, "BEE", c.owner.ID)
	dbtest.Member(t, env.db, c.p.ID, c.member.ID, "member")
	dbtest.Member(t, env.db, c.p.ID, c.viewer.ID, "viewer")
	return c
}

func (c crew) path(format string, args ...any) string {
	return fmt.Sprintf("/projects/%d", c.p.ID) + fmt.Sprintf(format, args...)
}

// denied checks who may not do a request: strangers get 404, the others 403. The body need not
// be valid, as roles are checked first.
func (c crew) denied(t *testing.T, method, path string, min store.Role) {
	t.Helper()
	c.stranger.request(method, path, map[string]any{}, nil).fail(t, 404, "not_found")
	if min.AtLeast(store.RoleMember) {
		c.viewer.request(method, path, map[string]any{}, nil).fail(t, 403, "forbidden")
	}
	if min.AtLeast(store.RoleOwner) {
		c.member.request(method, path, map[string]any{}, nil).fail(t, 403, "forbidden")
	}
}

func TestSettingsPermissions(t *testing.T) {
	c := newCrew(t)
	label := dbtest.Exec(t, c.env.db, `INSERT INTO labels (project_id, name, color) VALUES (?, 'garden', '#00ff00')`, c.p.ID)
	tap := c.owner.listen()
	for _, e := range []struct {
		method, path string
		min          store.Role
	}{
		{"GET", c.path(""), store.RoleViewer},
		{"PATCH", c.path(""), store.RoleOwner},
		{"DELETE", c.path(""), store.RoleOwner},
		{"PUT", c.path("/members/%d", c.member.ID), store.RoleOwner},
		{"DELETE", c.path("/members/%d", c.owner.ID), store.RoleOwner}, // someone else; oneself: TestMembers
		{"POST", c.path("/statuses"), store.RoleOwner},
		{"PUT", c.path("/statuses/order"), store.RoleOwner},
		{"PATCH", fmt.Sprintf("/statuses/%d", c.p.Idea), store.RoleOwner},
		{"DELETE", fmt.Sprintf("/statuses/%d", c.p.Idea), store.RoleOwner},
		{"POST", c.path("/labels"), store.RoleMember},
		{"PATCH", fmt.Sprintf("/labels/%d", label), store.RoleMember},
		{"DELETE", fmt.Sprintf("/labels/%d", label), store.RoleMember},
	} {
		t.Run(e.method+" "+e.path, func(t *testing.T) { c.denied(t, e.method, e.path, e.min) })
	}
	tap.none(t)
	for _, u := range []*testClient{c.owner, c.member, c.viewer} {
		u.get(c.path("")).ok(t, 200, nil)
	}
	// A hidden status answers exactly like one that does not exist.
	hidden := c.stranger.patch(fmt.Sprintf("/statuses/%d", c.p.Idea), `{}`).fail(t, 404, "not_found")
	missing := c.stranger.patch("/statuses/9999", `{}`).fail(t, 404, "not_found")
	if hidden.Message != missing.Message {
		t.Errorf("%q differs from %q", hidden.Message, missing.Message)
	}
	c.owner.patch("/labels/9999", `{}`).fail(t, 404, "not_found")
	c.owner.delete("/statuses/9999").fail(t, 404, "not_found")
	c.owner.delete("/projects/9999").fail(t, 404, "not_found")
}

func TestCreateProject(t *testing.T) {
	env := newTestEnv(t)
	olga, max := env.user("Olga"), env.user("Max")

	var p store.Project
	tap := olga.listen()
	olga.post("/projects", `{"key":"bee","name":" House "}`).ok(t, 201, &p)
	if p.Key != "BEE" || p.Name != "House" || p.Role != "owner" || p.Currency != "EUR" || p.TargetDate != nil || p.Archived || p.OpenTaskCount != 0 {
		t.Errorf("defaults: %+v", p)
	}
	tap.expect(t, "project.updated")

	var d projectDetail
	olga.get(fmt.Sprintf("/projects/%d", p.ID)).ok(t, 200, &d)
	if len(d.Statuses) != len(store.DefaultStatuses) {
		t.Fatalf("statuses: %+v", d.Statuses)
	}
	for i, want := range store.DefaultStatuses {
		if got := d.Statuses[i]; got.Name != want.Name || got.Category != want.Category || got.Color != want.Color || got.Position != i || got.ProjectID != p.ID {
			t.Errorf("status %d: %+v", i, got)
		}
	}
	if len(d.Members) != 1 || d.Members[0].User.ID != olga.ID || d.Members[0].Role != "owner" || d.Labels == nil || d.ID != p.ID {
		t.Errorf("detail: %+v", d)
	}

	max.post("/projects", `{"key":"WED26","name":"Wedding","description":"**big**","currency":"chf","target_date":"2027-06-12"}`).ok(t, 201, &p)
	if p.Currency != "CHF" || p.TargetDate == nil || *p.TargetDate != "2027-06-12" || p.Description != "**big**" {
		t.Errorf("all fields: %+v", p)
	}
	max.post("/projects", `{"key":"BEE","name":"Other"}`).fail(t, 409, "conflict")

	// The default columns in the creator's language (D-25); the categories and colours are the same.
	for locale, want := range map[string][]string{
		"de": {"Idee", "Zu klären", "Bereit", "In Arbeit", "Erledigt"},
		"en": {"Idea", "To be refined", "Ready", "In Progress", "Done"},
	} {
		max.post("/projects", fmt.Sprintf(`{"key":"L%s","name":"x","locale":%q}`, locale, locale)).ok(t, 201, &p)
		max.get(fmt.Sprintf("/projects/%d", p.ID)).ok(t, 200, &d)
		for i, def := range store.DefaultStatuses {
			if got := d.Statuses[i]; len(d.Statuses) != 5 || got.Name != want[i] || got.Category != def.Category || got.Color != def.Color {
				t.Errorf("%s, status %d: %+v", locale, i, got)
			}
		}
	}

	for body, field := range map[string]string{
		`{"key":"B","name":"x"}`:                               "key",
		`{"key":"1BEE","name":"x"}`:                            "key",
		`{"key":"TOOLONG","name":"x"}`:                         "key",
		`{"key":"B-E","name":"x"}`:                             "key",
		`{"key":"XX","name":"  "}`:                             "name",
		`{"key":"XX","name":"x","currency":"Euro"}`:            "currency",
		`{"key":"XX","name":"x","currency":""}`:                "currency",
		`{"key":"XX","name":"x","target_date":"2027-02-30"}`:   "target_date",
		`{"key":"XX","name":"x","target_date":"12.06.2027"}`:   "target_date",
		`{"key":"XX","name":"x","target_date":"2027-06-12T0"}`: "target_date",
		`{"key":"XX","name":"x","locale":"fr"}`:                "locale",
		`{"key":"XX","name":"x","locale":""}`:                  "locale",
	} {
		if e := max.post("/projects", body).fail(t, 422, "validation"); len(e.Fields) != 1 || e.Fields[field] == "" {
			t.Errorf("%s: %v", body, e.Fields)
		}
	}
	if n := dbtest.Count(t, env.db, `SELECT count(*) FROM projects`); n != 4 {
		t.Errorf("%d projects", n)
	}
}

func TestListProjects(t *testing.T) {
	c := newCrew(t)
	parent := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID})
	dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, ParentID: parent})
	dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, StatusID: c.p.InProgress})
	dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, StatusID: c.p.Done})
	attic := dbtest.Project(t, c.env.db, "ATTIC", c.owner.ID)

	list := func(u *testClient, query string) (out []store.Project) {
		t.Helper()
		u.get("/projects"+query).ok(t, 200, &out)
		return out
	}
	got := list(c.owner, "")
	if len(got) != 2 || got[0].Key != "ATTIC" || got[1].Key != "BEE" || got[1].OpenTaskCount != 2 {
		t.Errorf("owner: %+v", got)
	}
	// The members come with the list (item 35): each project its own, by name, the same for everyone.
	names := func(p store.Project) string {
		out := []string{}
		for _, m := range p.Members {
			out = append(out, m.User.Name+"="+string(m.Role))
		}
		return strings.Join(out, " ")
	}
	if names(got[0]) != c.owner.Name+"=owner" || len(got[1].Members) != 3 || !strings.Contains(names(got[1]), c.viewer.Name+"=viewer") ||
		!slices.IsSortedFunc(got[1].Members, func(a, b store.Member) int { return strings.Compare(a.User.Name, b.User.Name) }) {
		t.Errorf("members: %q and %q", names(got[0]), names(got[1]))
	}
	if viewers := list(c.viewer, ""); len(viewers) != 1 || names(viewers[0]) != names(got[1]) {
		t.Errorf("members for the viewer: %+v", viewers)
	}
	if got = list(c.viewer, ""); len(got) != 1 || got[0].Role != "viewer" {
		t.Errorf("viewer: %+v", got)
	}
	if got = list(c.stranger, ""); got == nil || len(got) != 0 {
		t.Errorf("stranger: %+v", got)
	}
	c.owner.patch(fmt.Sprintf("/projects/%d", attic.ID), `{"archived":true}`).ok(t, 200, nil)
	if got = list(c.owner, "?archived=true"); len(got) != 1 || got[0].Key != "ATTIC" || !got[0].Archived {
		t.Errorf("archived: %+v", got)
	}
	if got = list(c.owner, "?archived=false"); len(got) != 1 || got[0].Key != "BEE" {
		t.Errorf("active: %+v", got)
	}
	c.owner.get("/projects?archived=maybe").fail(t, 400, "bad_request")
}

func TestUpdateProject(t *testing.T) {
	c := newCrew(t)
	tap, outside := c.viewer.listen(), c.stranger.listen()
	var p store.Project
	c.owner.patch(c.path(""), `{"name":"Garden","description":"x","currency":"usd","target_date":"2027-06-12"}`).ok(t, 200, &p)
	if p.Name != "Garden" || p.Description != "x" || p.Currency != "USD" || p.TargetDate == nil || *p.TargetDate != "2027-06-12" || p.Role != "owner" {
		t.Errorf("all: %+v", p)
	}
	if ev := tap.expect(t, "project.updated"); ev["project_id"] != float64(c.p.ID) || ev["actor_id"] != float64(c.owner.ID) {
		t.Errorf("event: %v", ev)
	}
	outside.none(t)
	c.owner.patch(c.path(""), `{"archived":true}`).ok(t, 200, &p)
	if !p.Archived || p.Name != "Garden" || p.TargetDate == nil || p.Currency != "USD" {
		t.Errorf("absent keys changed: %+v", p)
	}
	p = store.Project{}
	c.owner.patch(c.path(""), `{"archived":false,"target_date":null,"description":null}`).ok(t, 200, &p)
	if p.Archived || p.TargetDate != nil || p.Description != "" {
		t.Errorf("cleared: %+v", p)
	}
	tap.all()
	c.owner.patch(c.path(""), `{}`).ok(t, 200, nil)
	for body, field := range map[string]string{
		`{"name":""}`:              "name",
		`{"name":null}`:            "name",
		`{"archived":null}`:        "archived",
		`{"currency":null}`:        "currency",
		`{"currency":"E1R"}`:       "currency",
		`{"target_date":""}`:       "target_date",
		`{"target_date":"2027-6"}`: "target_date",
	} {
		if e := c.owner.patch(c.path(""), body).fail(t, 422, "validation"); e.Fields[field] == "" {
			t.Errorf("%s: %v", body, e.Fields)
		}
	}
	tap.none(t)
}

func TestDeleteProject(t *testing.T) {
	c := newCrew(t)
	other := dbtest.Project(t, c.env.db, "OTHER", c.stranger.ID)
	parent := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID})
	dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: c.p.ID, ParentID: parent, StatusID: c.p.Done})
	blocked := dbtest.Task(t, c.env.db, dbtest.TaskSpec{ProjectID: other.ID})
	dbtest.Dependency(t, c.env.db, blocked, parent)

	tap, outside := c.viewer.listen(), c.stranger.listen()
	c.owner.delete(c.path("")).ok(t, 204, nil)
	if ev := tap.expect(t, "project.deleted"); ev["project_id"] != float64(c.p.ID) {
		t.Errorf("event: %v", ev)
	}
	tap.none(t)
	// The task of the other project lost its blocker.
	task := outside.expect(t, "task.updated")["task"].(map[string]any)
	if task["id"] != float64(blocked) || task["blocked"] != false || task["blocked_by_count"] != float64(0) {
		t.Errorf("unblocked task: %v", task)
	}
	outside.expect(t, "task.detail_changed")
	outside.none(t)
	c.owner.get(c.path("")).fail(t, 404, "not_found")
	for _, table := range []string{"tasks", "statuses", "project_members"} {
		if n := dbtest.Count(t, c.env.db, `SELECT count(*) FROM `+table+` WHERE project_id = ?`, c.p.ID); n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}
}

func TestMembers(t *testing.T) {
	c := newCrew(t)
	put := func(id int64, role string) *testResponse {
		return c.owner.put(c.path("/members/%d", id), map[string]any{"role": role})
	}
	roles := func() (out []string) {
		var d projectDetail
		c.owner.get(c.path("")).ok(t, 200, &d)
		for _, m := range d.Members {
			out = append(out, m.User.Name+":"+string(m.Role))
		}
		return out
	}

	tap := c.stranger.listen()
	var m store.Member
	put(c.stranger.ID, "viewer").ok(t, 200, &m)
	if m.User.Name != "Sam" || m.Role != "viewer" {
		t.Errorf("member: %+v", m)
	}
	tap.expect(t, "project.updated")
	c.stranger.get(c.path("")).ok(t, 200, nil)
	if got := roles(); !slices.Equal(got, []string{"Max:member", "Olga:owner", "Sam:viewer", "Vera:viewer"}) {
		t.Errorf("roles: %v", got)
	}

	if e := put(c.member.ID, "boss").fail(t, 422, "validation"); e.Fields["role"] == "" {
		t.Errorf("fields: %v", e.Fields)
	}
	put(9999, "member").fail(t, 404, "not_found")

	// The last owner can be neither demoted nor removed, and may be set to owner again.
	put(c.owner.ID, "member").fail(t, 409, "conflict")
	c.owner.delete(c.path("/members/%d", c.owner.ID)).fail(t, 409, "conflict")
	put(c.owner.ID, "owner").ok(t, 200, nil)
	tap.all()

	// The removed member hears of it once more and then sees nothing.
	c.owner.delete(c.path("/members/%d", c.stranger.ID)).ok(t, 204, nil)
	tap.expect(t, "project.updated")
	c.stranger.get(c.path("")).fail(t, 404, "not_found")
	c.owner.delete(c.path("/members/%d", c.stranger.ID)).fail(t, 404, "not_found")

	// Everyone may leave by themselves (item 37), but only take themselves out.
	c.viewer.delete(c.path("/members/%d", c.member.ID)).fail(t, 403, "forbidden")
	c.member.delete(c.path("/members/%d", c.viewer.ID)).fail(t, 403, "forbidden")
	c.member.delete(c.path("/members/9999")).fail(t, 403, "forbidden")
	c.stranger.delete(c.path("/members/%d", c.stranger.ID)).fail(t, 404, "not_found") // not in it: the project is hidden
	viewerTap, ownerTap := c.viewer.listen(), c.owner.listen()
	c.viewer.delete(c.path("/members/%d", c.viewer.ID)).ok(t, 204, nil)
	viewerTap.expect(t, "project.updated")
	ownerTap.expect(t, "project.updated")
	c.viewer.get(c.path("")).fail(t, 404, "not_found")
	c.viewer.delete(c.path("/members/%d", c.viewer.ID)).fail(t, 404, "not_found")
	put(c.viewer.ID, "member").ok(t, 200, nil)
	c.viewer.delete(c.path("/members/%d", c.viewer.ID)).ok(t, 204, nil)
	if got := roles(); !slices.Equal(got, []string{"Max:member", "Olga:owner"}) {
		t.Errorf("after Vera left: %v", got)
	}

	// With a second owner the first may go.
	put(c.member.ID, "owner").ok(t, 200, nil)
	c.owner.delete(c.path("/members/%d", c.owner.ID)).ok(t, 204, nil)
	c.owner.get(c.path("")).fail(t, 404, "not_found")
	c.member.put(c.path("/members/%d", c.member.ID), `{"role":"viewer"}`).fail(t, 409, "conflict")
}
