package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
)

// A markdown column that the cleanup does not know would cost users their images. This finds
// new ones by the names the schema uses for markdown. (The wiki_ tables are an index of the wiki's
// repository, which has media of its own; the note of a payment is a few words, not markdown.)
func TestMarkdownColumnsAreComplete(t *testing.T) {
	d := dbtest.Open(t)
	rows, err := d.Query(`SELECT m.name, c.name FROM sqlite_schema m JOIN pragma_table_info(m.name) c
		WHERE m.type = 'table' AND m.name NOT LIKE 'wiki\_%' ESCAPE '\' AND m.name <> 'commission_payments' AND c.name IN ('description', 'body', 'context', 'rationale', 'note', 'notes', 'text', 'comment')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var c [2]string
		if err := rows.Scan(&c[0], &c[1]); err != nil {
			t.Fatal(err)
		}
		found++
		if !slices.Contains(markdownColumns, c) {
			t.Errorf("%s.%s is missing in markdownColumns", c[0], c[1])
		}
	}
	if err := rows.Err(); err != nil || found != len(markdownColumns) {
		t.Errorf("%d columns in the schema, %d in the list (%v)", found, len(markdownColumns), err)
	}
}

func TestDeleteUnreferencedInline(t *testing.T) {
	d := dbtest.Open(t)
	s := New(d, events.NewHub())
	user := dbtest.User(t, d, "Olga")
	p := dbtest.Project(t, d, "BEE", user)
	add := func(name string) int64 {
		return dbtest.Exec(t, d, `INSERT INTO attachments (project_id, filename, stored_name, content_type, size, uploader_id, created_at)
			VALUES (?, 'a.png', ?, 'image/png', 1, ?, '2026-01-01T00:00:00.000Z')`, p.ID, name, user)
	}
	kept, other := add("kept"), add("other")
	for i := range 8 {
		add(fmt.Sprint("filler", i))
	}
	tenth := add("eleventh") // its id starts with the digits of the first
	if kept != 1 || tenth != 11 {
		t.Fatalf("ids %d, %d", kept, tenth)
	}
	dbtest.Exec(t, d, `UPDATE projects SET description = ?`,
		fmt.Sprintf("![](/api/v1/attachments/%d/raw) and attachments/%d/raw, /attachments/%d", kept, other, other))
	files, err := s.DeleteUnreferencedInline(context.Background(), TimeOf(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 10 || slices.Contains(files, "kept") || !slices.Contains(files, "eleventh") {
		t.Errorf("removed: %v", files)
	}
}
