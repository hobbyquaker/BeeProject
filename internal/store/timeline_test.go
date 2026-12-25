package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
)

// timelineProject fills a project with n tasks, two in five of them blocked by the one before.
func timelineProject(tb testing.TB, n int) (*Store, int64) {
	tb.Helper()
	d := dbtest.Open(tb)
	p := dbtest.Project(tb, d, "BIG", dbtest.User(tb, d, "Olga"))
	dbtest.Exec(tb, d, `
		WITH RECURSIVE n(i) AS (VALUES (1) UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO tasks (project_id, number, title, description, status_id, priority, position, created_by, created_at, updated_at)
		SELECT p.id, i, 'Task ' || i, '', ?, 1, i, p.created_by, p.created_at, p.created_at FROM n, projects p WHERE p.id = ?`,
		n, p.Ready, p.ID)
	dbtest.Exec(tb, d, `
		INSERT INTO task_dependencies (task_id, blocked_by_id, created_at)
		SELECT a.id, b.id, a.created_at FROM tasks a JOIN tasks b ON b.project_id = a.project_id AND b.number = a.number - 1
		WHERE a.project_id = ? AND a.number % 5 IN (0, 1)`, p.ID)
	return New(d, events.NewHub()), p.ID
}

// planner is a Queryer that notes the query plan of every query it passes on.
type planner struct {
	*sql.DB
	tb    testing.TB
	plans [][]string
}

func (p *planner) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	p.tb.Helper()
	rows, err := p.DB.QueryContext(ctx, "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		p.tb.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var step string
		if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
			p.tb.Fatal(err)
		}
		plan = append(plan, step)
	}
	if err := rows.Err(); err != nil {
		p.tb.Fatal(err)
	}
	p.plans = append(p.plans, plan)
	return p.DB.QueryContext(ctx, query, args...)
}

// The time for the timeline has to grow with the tasks, not with their square (B-5): each of its
// queries may go through a whole project or table once, everything else has to be a lookup from
// there. Checked on the query plans, so it does not depend on how fast the machine is.
func TestTimelineIsLinear(t *testing.T) {
	s, projectID := timelineProject(t, 50)
	q := &planner{DB: s.db, tb: t}
	tasks, edges, err := s.Timeline(ctx, q, []int64{projectID}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 50 || len(edges) != 19 {
		t.Errorf("%d tasks, %d edges", len(tasks), len(edges))
	}
	if len(q.plans) != 2 {
		t.Errorf("%d queries, want one for the tasks and one for the dependencies", len(q.plans))
	}
	for _, plan := range q.plans {
		passes := 0
		once := []string{"SCAN od", "SCAN u", "SCAN unneeded"} // notNeededSQL: worked out once per statement, from the dependencies on options
		for _, step := range plan {
			if slices.Contains(once, step) {
				continue
			}
			if strings.HasPrefix(step, "SCAN ") && !strings.HasPrefix(step, "SCAN (") || strings.Contains(step, "(project_id=?)") {
				passes++
			}
		}
		if passes > 1 {
			t.Errorf("goes through the project %d times, one inside the other:\n%s", passes, strings.Join(plan, "\n"))
		}
	}
}

func BenchmarkTimeline(b *testing.B) {
	for _, n := range []int{400, 2000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			s, projectID := timelineProject(b, n)
			for b.Loop() {
				if _, _, err := s.Timeline(ctx, s.db, []int64{projectID}, true); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
