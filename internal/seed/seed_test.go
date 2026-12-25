package seed

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/config"
	"github.com/hobbyquaker/BeeProject/internal/db"
)

func TestRun(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{DataDir: t.TempDir(), BaseURL: "http://bee.test", DevAuth: true, MaxUploadMB: 5}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)

	res, err := Run(ctx, cfg, log, Options{LargeTasks: 40, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if res.Users != 3 || res.Projects != 4 || res.WikiPages < 5 {
		t.Errorf("result = %+v", res)
	}

	d, err := db.Open(ctx, cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for query, min := range map[string]int{
		`SELECT count(*) FROM tasks`: res.Tasks,
		`SELECT count(*) FROM tasks WHERE project_id = (SELECT id FROM projects WHERE key = 'GROSS')`: 40,
		`SELECT count(*) FROM tasks WHERE parent_id IS NOT NULL`:                                      10,
		`SELECT count(*) FROM task_dependencies`:                                                      15,
		`SELECT count(*) FROM task_option_dependencies`:                                               9,
		`SELECT count(*) FROM task_decision_dependencies`:                                             2,
		`SELECT count(*) FROM user_avatars`:                                                           3,
		`SELECT count(*) FROM commission_payments WHERE note = 'Anzahlung'`:                           2,
		`SELECT count(*) FROM commissions WHERE state = 'quoted'`:                                     3,
		`SELECT count(*) FROM decision_options WHERE price_cents IS NOT NULL`:                         10,
		`SELECT count(*) FROM decisions WHERE state = 'decided'`:                                      1,
		`SELECT count(*) FROM shopping_items`:                                                         20,
		`SELECT count(*) FROM comments WHERE body LIKE '%/api/v1/attachments/%'`:                      1,
		`SELECT count(*) FROM projects WHERE target_date IS NOT NULL`:                                 3,
		`SELECT count(*) FROM wiki_pages`:                                                             res.WikiPages,
	} {
		var n int
		if err := d.QueryRow(query).Scan(&n); err != nil {
			t.Errorf("%s: %v", query, err)
		} else if n < min {
			t.Errorf("%s = %d, want at least %d", query, n, min)
		}
	}
	// Backdating keeps the order of things: created, started, completed, and nothing in the future.
	var bad int
	if err := d.QueryRow(`SELECT count(*) FROM tasks WHERE started_at < created_at OR completed_at < started_at
		OR created_at > strftime('%Y-%m-%dT%H:%M:%fZ', 'now') OR completed_at > strftime('%Y-%m-%dT%H:%M:%fZ', 'now')`).Scan(&bad); err != nil || bad != 0 {
		t.Errorf("%d tasks with timestamps out of order, %v", bad, err)
	}
	if bad := rows(t, d, `PRAGMA foreign_key_check`); bad != 0 {
		t.Errorf("foreign_key_check: %d rows", bad)
	}

	// A second run is refused; forcing it fails on the taken keys instead of doubling the data.
	if _, err := Run(ctx, cfg, log, Options{}); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("second run: %v, want ErrNotEmpty", err)
	}
	if _, err := Run(ctx, cfg, log, Options{Force: true}); err == nil || errors.Is(err, ErrNotEmpty) {
		t.Errorf("forced second run: %v, want a conflict on the project key", err)
	}
}

func rows(t *testing.T, d *sql.DB, query string) int {
	t.Helper()
	r, err := d.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	n := 0
	for r.Next() {
		n++
	}
	return n
}
