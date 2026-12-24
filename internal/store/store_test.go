package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return New(dbtest.Open(t), events.NewHub())
}

var ctx = context.Background()

func next(t *testing.T, sub *events.Subscription) (string, map[string]any) {
	t.Helper()
	select {
	case m, ok := <-sub.C():
		if !ok {
			t.Fatal("subscription closed")
		}
		var data map[string]any
		if err := json.Unmarshal(m.Data, &data); err != nil {
			t.Fatal(err)
		}
		return m.Type, data
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
	return "", nil
}

func silent(t *testing.T, sub *events.Subscription) {
	t.Helper()
	select {
	case m := <-sub.C():
		t.Fatalf("unexpected event %s %s", m.Type, m.Data)
	default:
	}
}

func TestTimeAndPriority(t *testing.T) {
	s := newTestStore(t)
	now := Now()
	if got := now.String(); len(got) != len(TimeFormat) || !strings.HasSuffix(got, "Z") {
		t.Errorf("stored form %q", got)
	}
	var back Time
	var null *Time
	var prio Priority
	if err := s.db.QueryRow(`SELECT ?, NULL, ?`, now, PriorityUrgent).Scan(&back, &null, &prio); err != nil {
		t.Fatal(err)
	}
	if !back.Equal(now.Time) || null != nil || prio != PriorityUrgent {
		t.Errorf("round trip: %v %v %v", back, null, prio)
	}
	var raw int
	s.db.QueryRow(`SELECT ?`, PriorityHigh).Scan(&raw)
	if raw != 2 {
		t.Errorf("high is stored as %d", raw)
	}
	out, _ := json.Marshal(map[string]any{"t": TimeOf(time.Date(2027, 1, 2, 3, 4, 5, 678_900_000, time.FixedZone("x", 3600))), "p": PriorityHigh})
	if string(out) != `{"p":"high","t":"2027-01-02T02:04:05.678Z"}` {
		t.Errorf("json: %s", out)
	}
	var in struct {
		P Priority `json:"p"`
		T Time     `json:"t"`
	}
	if err := json.Unmarshal(out, &in); err != nil || in.P != PriorityHigh || in.T.Year() != 2027 {
		t.Errorf("unmarshal: %+v %v", in, err)
	}
	if err := json.Unmarshal([]byte(`{"p":"asap"}`), &in); err == nil {
		t.Error("unknown priority accepted")
	}
	for name, want := range map[string]Priority{"low": 0, "medium": 1, "high": 2, "urgent": 3} {
		if p, ok := ParsePriority(name); !ok || p != want || p.String() != name {
			t.Errorf("priority %s: %d %v", name, p, ok)
		}
	}
	if !ValidDate("2027-02-28") || ValidDate("2027-02-30") || ValidDate("27-1-1") {
		t.Error("ValidDate")
	}
	if !RoleOwner.AtLeast(RoleMember) || RoleViewer.AtLeast(RoleMember) || !RoleMember.AtLeast(RoleMember) || Role("x").AtLeast(RoleViewer) || Role("x").Valid() {
		t.Error("role order")
	}
	if !ValidCategory("active") || ValidCategory("later") || len(DefaultStatuses) != 5 {
		t.Error("categories")
	}
}

func TestUsersAndSessions(t *testing.T) {
	s := newTestStore(t)
	u, err := s.UpsertUser(ctx, s.DB(), Identity{Issuer: "iss", Subject: "sub-1", Name: " Ada ", Email: "ada@example.test", AvatarURL: "https://img/a.png"})
	if err != nil {
		t.Fatal(err)
	}
	if u.Name != "Ada" || u.AvatarURL == nil || *u.AvatarURL != "https://img/a.png" {
		t.Errorf("user: %+v", u)
	}
	again, err := s.UpsertUser(ctx, s.DB(), Identity{Issuer: "iss", Subject: "sub-1", Name: "Ada L.", Email: "ada@example.test"})
	if err != nil || again.ID != u.ID || again.Name != "Ada L." || again.AvatarURL != nil {
		t.Errorf("second login: %+v, %v", again, err)
	}
	other, _ := s.UpsertUser(ctx, s.DB(), Identity{Issuer: "other", Subject: "sub-1", Name: "aaron"})
	if other.ID == u.ID {
		t.Error("the same subject of another issuer is the same user")
	}
	list, err := s.Users(ctx, s.DB())
	if err != nil || len(list) != 2 || list[0].Name != "aaron" {
		t.Errorf("users: %+v, %v", list, err)
	}
	byID, err := s.UsersByID(ctx, s.DB(), []int64{u.ID, 999})
	if err != nil || len(byID) != 1 || byID[u.ID].Name != "Ada L." {
		t.Errorf("by id: %+v, %v", byID, err)
	}
	if _, err := s.User(ctx, s.DB(), 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}

	token, err := s.CreateSession(ctx, u.ID, time.Hour)
	if err != nil || len(token) < 40 {
		t.Fatalf("token %q, %v", token, err)
	}
	if n := dbtest.Count(t, s.db, `SELECT count(*) FROM sessions WHERE token_hash = ?`, token); n != 0 {
		t.Error("the token is stored in the clear")
	}
	got, err := s.SessionUser(ctx, token)
	if err != nil || got.ID != u.ID {
		t.Fatalf("session: %+v, %v", got, err)
	}
	for _, bad := range []string{"", "nope", token + "x"} {
		if _, err := s.SessionUser(ctx, bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("token %q: %v", bad, err)
		}
	}

	// Expired sessions are invalid and get purged.
	dbtest.Exec(t, s.db, `UPDATE sessions SET expires_at = ?`, TimeOf(time.Now().Add(-time.Second)))
	if _, err := s.SessionUser(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session: %v", err)
	}
	if n, err := s.DeleteExpiredSessions(ctx); err != nil || n != 1 {
		t.Errorf("purge: %d, %v", n, err)
	}
	token2, _ := s.CreateSession(ctx, u.ID, time.Hour)
	if err := s.DeleteSession(ctx, token2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, token2); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted session: %v", err)
	}
}

// A session ends 30 days after it was created, whatever its use (B-2, D-28).
func TestSessionLifetime(t *testing.T) {
	s := newTestStore(t)
	start := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	now := start
	s.SetSessionClock(func() time.Time { return now })
	u, err := s.UpsertUser(ctx, s.DB(), Identity{Issuer: "i", Subject: "a", Name: "A"})
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateSession(ctx, u.ID, SessionLifetime)
	if err != nil {
		t.Fatal(err)
	}
	// A session as an earlier version left it: used yesterday, so its expiry slid far ahead.
	slid, err := s.CreateSession(ctx, u.ID, SessionLifetime)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, s.db, `UPDATE sessions SET expires_at = ? WHERE token_hash = ?`, TimeOf(start.Add(59*24*time.Hour)), hashToken(slid))

	// Used every day, it still ends.
	for day := range 30 {
		now = start.Add(time.Duration(day) * 24 * time.Hour)
		for name, tok := range map[string]string{"new": token, "slid": slid} {
			if _, err := s.SessionUser(ctx, tok); err != nil {
				t.Fatalf("day %d, %s session: %v", day, name, err)
			}
		}
	}
	if n := dbtest.Count(t, s.db, `SELECT count(*) FROM sessions WHERE last_seen_at = ?`, TimeOf(now)); n != 2 {
		t.Errorf("last_seen_at follows the use in %d of 2 sessions", n)
	}
	now = start.Add(SessionLifetime - time.Millisecond)
	if n, err := s.DeleteExpiredSessions(ctx); err != nil || n != 0 {
		t.Errorf("purge just before the end: %d, %v", n, err)
	}
	if _, err := s.SessionUser(ctx, token); err != nil {
		t.Errorf("just before the end: %v", err)
	}
	now = start.Add(SessionLifetime)
	for name, tok := range map[string]string{"new": token, "slid": slid} {
		if _, err := s.SessionUser(ctx, tok); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s session after 30 days: %v", name, err)
		}
	}
	if n, err := s.DeleteExpiredSessions(ctx); err != nil || n != 2 {
		t.Errorf("purge after 30 days: %d, %v", n, err)
	}
}

func TestTx(t *testing.T) {
	s := newTestStore(t)
	var ran []string
	err := s.Tx(ctx, func(tx *Tx) error {
		if _, err := s.UpsertUser(ctx, tx, Identity{Issuer: "i", Subject: "a", Name: "A"}); err != nil {
			return err
		}
		tx.AfterCommit(func() { ran = append(ran, "first") })
		tx.AfterCommit(func() {
			// committed data is visible to other connections now
			if n := dbtest.Count(t, s.db, `SELECT count(*) FROM users`); n == 1 {
				ran = append(ran, "second")
			}
		})
		return nil
	})
	if err != nil || strings.Join(ran, ",") != "first,second" {
		t.Fatalf("commit: %v, ran %v", err, ran)
	}

	boom := errors.New("boom")
	ran = nil
	err = s.Tx(ctx, func(tx *Tx) error {
		s.UpsertUser(ctx, tx, Identity{Issuer: "i", Subject: "b", Name: "B"})
		tx.AfterCommit(func() { ran = append(ran, "never") })
		return boom
	})
	if !errors.Is(err, boom) || len(ran) != 0 || dbtest.Count(t, s.db, `SELECT count(*) FROM users`) != 1 {
		t.Errorf("rollback: %v, ran %v", err, ran)
	}

	func() {
		defer func() { recover() }()
		s.Tx(ctx, func(tx *Tx) error {
			s.UpsertUser(ctx, tx, Identity{Issuer: "i", Subject: "c", Name: "C"})
			panic("oops")
		})
	}()
	if dbtest.Count(t, s.db, `SELECT count(*) FROM users`) != 1 {
		t.Error("a panic did not roll back")
	}
	// and the writer lock is free again
	if err := s.Tx(ctx, func(tx *Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}

	_, err = s.db.Exec(`INSERT INTO users (issuer, subject, created_at) VALUES ('i', 'a', '')`)
	if !IsUniqueViolation(err) || IsForeignKeyViolation(err) {
		t.Errorf("unique violation not recognised: %v", err)
	}
	_, err = s.db.Exec(`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES ('x', 999, '', '', '')`)
	if !IsForeignKeyViolation(err) || IsUniqueViolation(err) {
		t.Errorf("foreign key violation not recognised: %v", err)
	}
	if IsUniqueViolation(nil) || IsUniqueViolation(boom) {
		t.Error("false positive")
	}
	if ph, args := In([]int64{4, 5, 6}); ph != "?,?,?" || len(args) != 3 {
		t.Errorf("In: %q %v", ph, args)
	}
	if ph, args := In(nil); ph != "NULL" || args != nil {
		t.Errorf("In(nil): %q %v", ph, args)
	}
}

func TestAccess(t *testing.T) {
	s := newTestStore(t)
	d := s.DB()
	owner, member, viewer, stranger := dbtest.User(t, d, "Olga"), dbtest.User(t, d, "Max"), dbtest.User(t, d, "Vera"), dbtest.User(t, d, "Sam")
	p := dbtest.Project(t, d, "BEE", owner)
	dbtest.Member(t, d, p.ID, member, "member")
	dbtest.Member(t, d, p.ID, viewer, "viewer")
	other := dbtest.Project(t, d, "OPS", stranger)
	task := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: p.ID})

	for user, want := range map[int64]Role{owner: RoleOwner, member: RoleMember, viewer: RoleViewer} {
		if role, err := s.ProjectRole(ctx, d, p.ID, user); err != nil || role != want {
			t.Errorf("user %d: %q, %v", user, role, err)
		}
		if pid, role, err := s.TaskRole(ctx, d, task, user); err != nil || role != want || pid != p.ID {
			t.Errorf("task role of %d: %d %q %v", user, pid, role, err)
		}
	}
	if _, err := s.ProjectRole(ctx, d, p.ID, stranger); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger: %v", err)
	}
	if _, err := s.ProjectRole(ctx, d, 999, owner); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown project: %v", err)
	}
	if _, _, err := s.TaskRole(ctx, d, task, stranger); !errors.Is(err, ErrNotFound) {
		t.Errorf("task role of a stranger: %v", err)
	}
	if _, _, err := s.TaskRole(ctx, d, 999, owner); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown task: %v", err)
	}
	if pid, err := s.TaskProjectID(ctx, d, task); err != nil || pid != p.ID {
		t.Errorf("task project: %d, %v", pid, err)
	}
	if _, err := s.TaskProjectID(ctx, d, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown task: %v", err)
	}
	if ids, err := s.ProjectMemberIDs(ctx, d, p.ID); err != nil || len(ids) != 3 {
		t.Errorf("members: %v, %v", ids, err)
	}
	if ids, err := s.MemberProjectIDs(ctx, d, stranger); err != nil || len(ids) != 1 || ids[0] != other.ID {
		t.Errorf("projects of the stranger: %v, %v", ids, err)
	}
	if ids, _ := s.MemberProjectIDs(ctx, d, 999); ids == nil || len(ids) != 0 {
		t.Errorf("want an empty, non-nil list: %v", ids)
	}

	// Task numbers: consecutive, per project.
	var got []int64
	err := s.Tx(ctx, func(tx *Tx) error {
		for i := 0; i < 2; i++ {
			n, err := s.NextTaskNumber(ctx, tx, p.ID)
			if err != nil {
				return err
			}
			got = append(got, n)
		}
		n, err := s.NextTaskNumber(ctx, tx, other.ID)
		got = append(got, n)
		if err != nil {
			return err
		}
		_, err = s.NextTaskNumber(ctx, tx, 999)
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("number in an unknown project: %v", err)
		}
		return nil
	})
	if err != nil || got[0] != 2 || got[1] != 3 || got[2] != 1 {
		t.Errorf("numbers: %v, %v", got, err)
	}
}

// A kind of activity that is added must be put on the list of what watchers hear of, with a
// decision: the map has every kind of the contract, true or false.
func TestEveryActivityKindIsClassified(t *testing.T) {
	src, err := os.ReadFile("activitylog.go")
	if err != nil {
		t.Fatal(err)
	}
	kinds := regexp.MustCompile(`(?m)^\s+Act\w+\s+= "(\w+)"`).FindAllStringSubmatch(string(src), -1)
	if len(kinds) < 28 {
		t.Fatalf("found only %d activity kinds in activitylog.go", len(kinds))
	}
	for _, m := range kinds {
		if _, ok := toldToWatchers[m[1]]; !ok {
			t.Errorf("activity kind %q is not in toldToWatchers (watch.go): say whether watchers hear of it", m[1])
		}
	}
	if len(toldToWatchers) != len(kinds) {
		t.Errorf("toldToWatchers has %d kinds, the contract %d", len(toldToWatchers), len(kinds))
	}
}
