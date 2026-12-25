package db

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// testdata/deployed holds the migrations as they were deployed, byte for byte. They are frozen: an
// instance that has applied one never looks at it again, so an edit would reach new databases only.
//
// The folder and deployedRows move forward together. After a deploy, copy the migrations it brought
// into the folder and, in the same change, rewrite deployedRows to the schema they leave behind
// (rows for new tables and columns, none for dropped ones); the assertions about what one of the
// copied migrations converted go, because it no longer runs here. The test then covers the
// migrations that are not deployed yet. Currently deployed: 0001 to 0010 (build v1.2.0-dev.12).
// Waiting for the next deploy: 0011 (a new table; nothing to convert), 0012 (new columns; asserted below),
// 0013 (another new table), 0014 (new tables and columns; asserted below).
const deployedDir = "testdata/deployed"

// deployedRows is data for the deployed schema, in plain SQL: the fixtures of dbtest follow the
// newest schema, these rows must fit the deployed one.
const deployedRows = `
INSERT INTO users (id, issuer, subject, name, email, created_at, last_login_at) VALUES
	(1, 'dev', 'olga', 'Olga', 'olga@example.org', '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z');
INSERT INTO users (id, issuer, subject, name, email, avatar_url, picture_url, created_at) VALUES
	(2, 'https://idp.example', 'pia', 'Pia', 'pia@example.org', 'https://idp.example/pia.png', 'https://idp.example/pia.png', '2026-12-22T12:00:00.000Z'),
	(3, 'https://idp.example', 'max', 'Max', 'max@example.org', '/api/v1/avatars/k3y', 'https://idp.example/max.png', '2026-12-22T12:00:00.000Z');
INSERT INTO user_avatars (user_id, key, image, created_at) VALUES (3, 'k3y', x'ffd8ffd9', '2026-12-22T12:30:00.000Z');
INSERT INTO projects (id, key, name, next_task_number, created_by, created_at, updated_at) VALUES
	(1, 'BEE', 'Bienenhaus', 3, 1, '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z'); -- the defaults
INSERT INTO projects (id, key, name, next_task_number, multiple_assignees, color, created_by, created_at, updated_at) VALUES
	(2, 'GAR', 'Garten', 1, 0, 'sage', 1, '2026-12-24T12:00:00.000Z', '2026-12-24T12:00:00.000Z');
INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (1, 1, 'owner', '2026-12-22T12:00:00.000Z');
INSERT INTO statuses (id, project_id, name, category, position) VALUES (1, 1, 'Offen', 'ready', 1024);
INSERT INTO tasks (id, project_id, number, title, parent_id, status_id, position, created_by, created_at, updated_at) VALUES
	(1, 1, 1, 'Fußboden', NULL, 1, 1024, 1, '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z'),
	(2, 1, 2, 'Estrich', 1, 1, 2048, 1, '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z');
INSERT INTO comments (task_id, author_id, body, created_at, updated_at) VALUES
	(2, 1, 'trocknet', '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z');
INSERT INTO contractors (id, name, created_at, updated_at) VALUES (1, 'Weingut Rebental', '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z');
INSERT INTO commissions (id, task_id, contractor_id, title, state, quote_cents, final_cents, note, position, created_by, created_at, updated_at, state_since) VALUES
	(1, 2, 1, 'Scheune', 'commissioned', 190000, NULL, 'mit Hof', 1024, 1, '2026-12-01T12:00:00.000Z', '2026-12-21T12:00:00.000Z', '2026-12-10T12:00:00.000Z'),
	(2, 2, 1, 'Fotos', 'done', 120000, 135000, NULL, 2048, 1, '2026-12-01T12:00:00.000Z', '2026-12-19T09:30:00.000Z', '2026-12-19T09:30:00.000Z'),
	(3, 1, NULL, 'Hilfe', 'done', NULL, NULL, NULL, 1024, 1, '2026-12-01T12:00:00.000Z', '2026-12-18T09:30:00.000Z', '2026-12-18T09:30:00.000Z'),
	(4, 1, NULL, 'Musik', 'requested', 80000, NULL, NULL, 3072, 1, '2026-12-01T12:00:00.000Z', '2026-12-02T12:00:00.000Z', '2026-12-02T12:00:00.000Z');
INSERT INTO commission_payments (id, commission_id, amount_cents, date, note, created_at) VALUES
	(1, 1, 50000, '2026-12-11', 'Anzahlung', '2026-12-11T09:30:00.000Z'),
	(2, 2, 135000, '2026-12-19', NULL, '2026-12-19T09:30:00.000Z'),
	(3, 3, 0, '2026-12-18', NULL, '2026-12-18T09:30:00.000Z');
INSERT INTO decisions (id, task_id, question, created_by, created_at, updated_at) VALUES
	(1, 1, 'Fliesen oder Vinyl?', 1, '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z');
INSERT INTO decision_options (id, decision_id, title, description, price_cents, position) VALUES
	(1, 1, 'Fliesen', '45 €/m²', 180000, 1024), (2, 1, 'Vinyl', NULL, NULL, 2048);
UPDATE decisions SET state = 'decided', chosen_option_id = 2, decided_by = 1, decided_at = '2026-12-22T12:00:00.000Z' WHERE id = 1;
INSERT INTO task_option_dependencies (task_id, option_id, created_by, created_at) VALUES
	(2, 1, 1, '2026-12-25T12:00:00.000Z'), -- not chosen
	(2, 2, NULL, '2026-12-25T12:01:00.000Z'); -- who added it is gone
INSERT INTO task_decision_dependencies (task_id, decision_id, created_by, created_at) VALUES
	(1, 1, 1, '2026-12-25T18:00:00.000Z'), -- the decision is on the task itself
	(2, 1, NULL, '2026-12-25T18:01:00.000Z'); -- who added it is gone
INSERT INTO project_members (project_id, user_id, role, created_at) VALUES (1, 2, 'member', '2026-12-22T12:00:00.000Z');
INSERT INTO task_assignees (task_id, user_id, position) VALUES
	(1, 3, 0), -- Max is not in the project
	(2, 2, 0), (2, 1, 1);
INSERT INTO comments (task_id, author_id, body, created_at, updated_at) VALUES
	(1, 2, 'gern', '2026-12-22T13:00:00.000Z', '2026-12-22T13:00:00.000Z');
INSERT INTO activity (id, task_id, actor_id, kind, data, created_at) VALUES
	(1, 2, 1, 'status_changed', '{"from":"Idee","to":"Offen"}', '2026-12-23T09:00:00.000Z'),
	(2, 1, 1, 'assignee_changed', '{"from":[],"to":["Max"]}', '2026-12-23T09:01:00.000Z'),
	(3, 1, 1, 'assignee_changed', '{"from":["Max"],"to":["Pia","Olga"],"via":"assistant"}', '2026-12-23T09:02:00.000Z'),
	(4, 1, 1, 'assignee_changed', '{"from":["Pia","Olga"],"to":[]}', '2026-12-23T09:03:00.000Z');
INSERT INTO task_watches (task_id, user_id, watching, reason, created_at, updated_at) VALUES
	(1, 1, 1, 'created', '2026-12-22T12:00:00.000Z', '2026-12-22T12:00:00.000Z'),
	(1, 2, 0, 'commented', '2026-12-22T13:00:00.000Z', '2026-12-23T08:00:00.000Z'), -- ended by hand
	(2, 2, 1, 'assigned', '2026-12-22T12:10:00.000Z', '2026-12-22T12:10:00.000Z');
INSERT INTO project_watches (project_id, user_id, created_at) VALUES (1, 1, '2026-12-23T08:00:00.000Z');
INSERT INTO user_settings (user_id, locale, timezone, email_enabled, email_changed, email_delay_minutes, digest, digest_time, digest_weekday, digest_since, updated_at) VALUES
	(1, 'de', 'Europe/Berlin', 1, 0, 60, 'weekly', '18:30', 5, '2026-12-23T08:00:00.000Z', '2026-12-23T08:00:00.000Z');
INSERT INTO user_settings (user_id, updated_at) VALUES (2, '2026-12-23T08:00:00.000Z'); -- the defaults
INSERT INTO mail_outbox (id, user_id, kind, period, state, recipient, subject, message, attempts, next_attempt_at, last_error, created_at, sent_at) VALUES
	(1, 2, 'bundle', 'n3', 'sent', 'pia@example.org', 'Estrich', NULL, 1, NULL, NULL, '2026-12-22T14:15:00.000Z', '2026-12-22T14:15:01.000Z'),
	(2, 1, 'digest', '2026-12-23', 'queued', 'olga@example.org', 'Diese Woche', x'46726f6d', 2, '2026-12-23T18:00:00.000Z', 'connection refused', '2026-12-23T17:30:00.000Z', NULL);
INSERT INTO notifications (id, user_id, kind, task_id, actor_id, read_at, created_at, activity_id, comment_id, mail_at, mail_id) VALUES
	(1, 2, 'assigned', 2, 1, NULL, '2026-12-22T12:10:00.000Z', NULL, NULL, '2026-12-22T12:10:00.000Z', NULL),
	(2, 1, 'commented', 1, 2, '2026-12-22T13:05:00.000Z', '2026-12-22T13:00:00.000Z', NULL, 2, '2026-12-22T13:15:00.000Z', NULL),
	(3, 2, 'unblocked', 2, NULL, NULL, '2026-12-22T14:00:00.000Z', NULL, NULL, '2026-12-22T14:15:00.000Z', 1),
	(4, 2, 'changed', 2, 1, NULL, '2026-12-23T09:00:00.000Z', 1, NULL, NULL, NULL); -- waits for its window to close
INSERT INTO wiki_index (id, head) VALUES (1, 'abc');
INSERT INTO wiki_pages (id, path, title) VALUES (1, 'start', 'Start');
INSERT INTO assistant_conversations (id, user_id, title, lang, provider_id, provider_label, provider_kind, model, seq, running, state, transcript, created_at, updated_at) VALUES
	('c1', 2, 'Estrich planen', 'de', 'p1', 'Anthropic', 'anthropic', 'claude-opus-5-6', 3, 0, '{"usage":{"input":1200,"output":40}}', x'5b7b7d5d', '2026-12-23T12:00:00.000Z', '2026-12-23T12:01:00.000Z');
INSERT INTO assistant_conversations (id, user_id, created_at, updated_at) VALUES ('c2', 1, '2026-12-23T12:00:00.000Z', '2026-12-23T12:00:00.000Z'); -- the defaults
INSERT INTO assistant_events (conversation_id, seq, type, data, created_at) VALUES
	('c1', 1, 'user', '{"text":"Plane den Estrich"}', '2026-12-23T12:00:00.000Z'),
	('c1', 2, 'text', '{"text":"Ich schlage vor:"}', '2026-12-23T12:00:30.000Z'),
	('c1', 3, 'proposal', '{"proposal":{"id":"p1","state":"proposed"}}', '2026-12-23T12:01:00.000Z');
INSERT INTO assistant_proposals (conversation_id, id, state, data, plan, updated_at) VALUES
	('c1', 'p1', 'applied', '{"id":"p1","summary":"Estrich"}', '{"undo":[]}', '2026-12-23T12:02:00.000Z');
INSERT INTO assistant_notes (id, scope, user_id, author_id, content, by, after_data, created_at, updated_at) VALUES
	(1, 'personal', 2, 2, 'mag kurze Antworten', 'person', 0, '2026-12-23T12:00:00.000Z', '2026-12-23T12:00:00.000Z'),
	(2, 'shared', NULL, 1, 'Die Heizung wird im Oktober gewartet', 'assistant', 1, '2026-12-23T12:00:00.000Z', '2026-12-23T12:03:00.000Z'),
	(3, 'shared', NULL, NULL, 'Der Schlüssel hängt im Flur', 'person', 0, '2026-12-23T12:00:00.000Z', '2026-12-23T12:00:00.000Z'); -- its author is gone
INSERT INTO assistant_user_settings (user_id, instructions, keep_notes, updated_at) VALUES (2, 'Antworte kurz.', 0, '2026-12-23T12:00:00.000Z');
`

func TestDeployedMigrationsAreFrozen(t *testing.T) {
	deployed, err := loadMigrations(os.DirFS(deployedDir))
	if err != nil || len(deployed) == 0 {
		t.Fatalf("%d deployed migrations, %v", len(deployed), err)
	}
	for _, m := range deployed {
		now, err := migrationFiles.ReadFile("migrations/" + m.name)
		if err != nil {
			t.Errorf("a deployed migration is gone: %v", err)
		} else if !bytes.Equal(now, []byte(m.sql)) {
			t.Errorf("%s differs from what is deployed: undo the edit and add a new migration", m.name)
		}
	}
}

// A database upgraded from the deployed schema has the schema of a fresh one and keeps its rows.
func TestUpgradeFromDeployed(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := migrate(ctx, old, os.DirFS(deployedDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(deployedRows); err != nil {
		t.Fatal(err)
	}
	before := tableCounts(t, old)
	tasks := queryRows(t, old, `SELECT id, project_id, number, title, parent_id, status_id, created_by FROM tasks ORDER BY id`)
	// Rows whose content must come through unchanged, column by column.
	kept := map[string][]string{}
	for _, query := range []string{
		`SELECT id, task_id, contractor_id, title, state, quote_cents, final_cents, note, position, created_at, updated_at, state_since FROM commissions ORDER BY id`,
		`SELECT id, commission_id, amount_cents, date, note, created_at FROM commission_payments ORDER BY id`,
		`SELECT id, issuer, subject, name, email, avatar_url, picture_url, created_at, last_login_at FROM users ORDER BY id`,
		`SELECT user_id, key, hex(image), created_at FROM user_avatars ORDER BY user_id`,
		`SELECT id, key, name, multiple_assignees, color, updated_at FROM projects ORDER BY id`,
		`SELECT task_id, user_id, position FROM task_assignees ORDER BY task_id, position`,
		`SELECT id, task_id, actor_id, kind, data, created_at FROM activity ORDER BY id`,
		`SELECT o.id, o.title, o.description, o.price_cents, o.position, d.chosen_option_id
			FROM decision_options o JOIN decisions d ON d.id = o.decision_id ORDER BY o.id`,
		`SELECT task_id, option_id, created_by, created_at FROM task_option_dependencies ORDER BY task_id, option_id`,
		`SELECT task_id, decision_id, created_by, created_at FROM task_decision_dependencies ORDER BY task_id, decision_id`,
		`SELECT id, user_id, kind, task_id, actor_id, read_at, created_at, activity_id, comment_id, mail_at, mail_id FROM notifications ORDER BY id`,
		`SELECT task_id, user_id, watching, reason, created_at, updated_at FROM task_watches ORDER BY task_id, user_id`,
		`SELECT project_id, user_id, created_at FROM project_watches ORDER BY project_id, user_id`,
		`SELECT user_id, locale, timezone, email_enabled, email_assigned, email_mentioned, email_commented, email_unblocked, email_changed,
			email_delay_minutes, digest, digest_time, digest_weekday, digest_since, updated_at FROM user_settings ORDER BY user_id`,
		`SELECT id, user_id, kind, period, state, recipient, subject, hex(message), attempts, next_attempt_at, last_error, created_at, sent_at
			FROM mail_outbox ORDER BY id`,
		`SELECT name, hex(value) FROM instance_secrets ORDER BY name`, // a new key would break the unsubscribe links in sent mails
		`SELECT id, user_id, title, lang, provider_id, provider_label, provider_kind, model, seq, running, state, hex(transcript), created_at, updated_at
			FROM assistant_conversations ORDER BY id`,
		`SELECT conversation_id, seq, type, data, created_at FROM assistant_events ORDER BY conversation_id, seq`,
		`SELECT conversation_id, id, state, data, plan, updated_at FROM assistant_proposals ORDER BY conversation_id, id`,
		`SELECT id, scope, user_id, author_id, content, by, after_data, created_at, updated_at FROM assistant_notes ORDER BY id`,
		`SELECT user_id, instructions, keep_notes, updated_at FROM assistant_user_settings ORDER BY user_id`,
	} {
		kept[query] = queryRows(t, old, query)
	}
	old.Close()

	upgraded, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer upgraded.Close()
	fresh, err := Open(ctx, filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()

	want, got := schemaOf(t, fresh), schemaOf(t, upgraded)
	for name, def := range want {
		if got[name] != def {
			t.Errorf("%s\n upgraded: %s\n fresh:    %s", name, got[name], def)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s exists only in the upgraded database", name)
		}
	}
	after := tableCounts(t, upgraded)
	for table, n := range before {
		if table != "schema_migrations" && after[table] != n {
			t.Errorf("%s has %d rows after the upgrade, had %d", table, after[table], n)
		}
	}
	// 0011: the table is there and empty, and takes an attachment of a conversation from before it.
	if n, ok := after["assistant_attachments"]; !ok || n != 0 {
		t.Errorf("assistant_attachments: there %v, %d rows", ok, n)
	}
	if _, err := upgraded.Exec(`INSERT INTO assistant_attachments (id, user_id, conversation_id, number, kind, filename, content_type, size, stored_name, model_name, model_size, created_at)
		VALUES ('a1', 2, 'c1', 1, 'pdf', 'Angebot.pdf', 'application/pdf', 10, 'f1', 'f1', 10, '2026-12-25T20:00:00.000Z')`); err != nil {
		t.Errorf("an attachment of an old conversation: %v", err)
	}
	if now := queryRows(t, upgraded, `SELECT id, project_id, number, title, parent_id, status_id, created_by FROM tasks ORDER BY id`); !reflect.DeepEqual(now, tasks) {
		t.Errorf("tasks = %v, were %v", now, tasks)
	}
	// 0012: tasks can repeat, and none of the old ones does.
	if rows := queryRows(t, upgraded, `SELECT id FROM tasks WHERE coalesce(repeat_every, repeat_day, repeat_of) IS NOT NULL`); len(rows) != 0 {
		t.Errorf("tasks that repeat after the upgrade: %v", rows)
	}
	if _, err := upgraded.Exec(`UPDATE tasks SET repeat_every = 'month', repeat_day = 31, repeat_of = 2 WHERE id = 1`); err != nil {
		t.Errorf("an old task cannot repeat: %v", err)
	}
	// 0014: nobody has a device, every kind is wanted, and nothing that happened before is pushed, also not what still waits for its mail.
	if n := after["push_subscriptions"] + after["push_outbox"]; n != 0 {
		t.Errorf("%d push rows after the upgrade", n)
	}
	if rows := queryRows(t, upgraded, `SELECT id FROM notifications WHERE push_at IS NOT created_at`); len(rows) != 0 {
		t.Errorf("old notifications that would be pushed: %v", rows)
	}
	if rows := queryRows(t, upgraded, `SELECT user_id FROM user_settings WHERE push_assigned + push_mentioned + push_commented + push_unblocked + push_changed <> 5`); len(rows) != 0 {
		t.Errorf("settings without every kind of push: %v", rows)
	}
	if _, err := upgraded.Exec(`INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, name, session_hash, created_at, seen_at)
		VALUES (2, 'https://push.example.org/1', x'04', x'00', 'iPhone', 'h', '2026-12-25T20:00:00.000Z', '2026-12-25T20:00:00.000Z')`); err != nil {
		t.Errorf("a device of an old user: %v", err)
	}
	for query, were := range kept {
		if len(were) == 0 {
			t.Errorf("no rows to compare: %s", query)
		}
		if now := queryRows(t, upgraded, query); !reflect.DeepEqual(now, were) {
			t.Errorf("%s\n now:  %v\n were: %v", query, now, were)
		}
	}
	// 0013: the calendar links (item 99). Nobody has one after the upgrade, and a new one shows the defaults.
	if n := after["calendar_feeds"]; n != 0 {
		t.Errorf("calendar_feeds has %d rows after the upgrade", n)
	}
	if _, err := upgraded.Exec(`INSERT INTO calendar_feeds (user_id, token_hash, created_at) VALUES (2, 'abc', '2026-12-26T12:00:00.000Z')`); err != nil {
		t.Error(err)
	}
	if feeds := queryRows(t, upgraded, `SELECT user_id, token_hash, all_tasks, appointments, target_dates, last_used_at FROM calendar_feeds`); len(feeds) != 1 || feeds[0] != "[2 abc 0 1 1 <nil>]" {
		t.Errorf("calendar_feeds: %v", feeds)
	}
	if bad := queryRows(t, upgraded, `PRAGMA foreign_key_check`); len(bad) != 0 {
		t.Errorf("foreign_key_check: %v", bad)
	}
	if ok := queryRows(t, upgraded, `PRAGMA integrity_check`); len(ok) != 1 || ok[0] != "[ok]" {
		t.Errorf("integrity_check: %v", ok)
	}
}

// schemaOf maps "type name" to the definition, white space folded.
func schemaOf(t *testing.T, d *sql.DB) map[string]string {
	t.Helper()
	schema := map[string]string{}
	rows, err := d.Query(`SELECT type || ' ' || name, tbl_name || ': ' || coalesce(sql, '') FROM sqlite_master`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, def string
		if err := rows.Scan(&name, &def); err != nil {
			t.Fatal(err)
		}
		schema[name] = strings.Join(strings.Fields(def), " ")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return schema
}

func tableCounts(t *testing.T, d *sql.DB) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for entry := range schemaOf(t, d) {
		table, ok := strings.CutPrefix(entry, "table ")
		if !ok {
			continue
		}
		var n int
		if err := d.QueryRow(`SELECT count(*) FROM "` + table + `"`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		counts[table] = n
	}
	return counts
}

func queryRows(t *testing.T, d *sql.DB, query string) []string {
	t.Helper()
	rows, err := d.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for rows.Next() {
		values, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		list = append(list, fmt.Sprint(values))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return list
}
