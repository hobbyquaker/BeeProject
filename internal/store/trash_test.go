package store

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
)

// The trash has to know everything that goes when a task is deleted: every table whose rows a cascade from
// tasks takes along is in trashTables or trashLinks, with the columns that lead there.
func TestTrashKnowsTheSchema(t *testing.T) {
	d := dbtest.Open(t)
	type ref struct{ table, column, parent, action string }
	rows, err := d.Query(`SELECT m.name, f."from", f."table", f.on_delete FROM sqlite_schema m JOIN pragma_foreign_key_list(m.name) f WHERE m.type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var refs []ref
	for rows.Next() {
		var r ref
		if err := rows.Scan(&r.table, &r.column, &r.parent, &r.action); err != nil {
			t.Fatal(err)
		}
		refs = append(refs, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	known := map[ref]bool{ // what restoring sees to by hand
		{"tasks", "parent_id", "tasks", "CASCADE"}: true,
	}
	owned := map[string]bool{}
	outside := map[ref]bool{}
	for _, x := range trashTables {
		owned[x.name] = true
		if x.parent != "" {
			known[ref{x.name, x.column, x.parent, "CASCADE"}] = true
		}
		for _, r := range x.refs {
			outside[ref{table: x.name, column: r.column, parent: r.table}] = true
		}
		if x.members != "" {
			outside[ref{table: x.name, column: x.members, parent: "users"}] = true
		}
	}
	for _, l := range trashLinks {
		if l.name == linkRepeats {
			known[ref{"tasks", "repeat_of", "tasks", "SET NULL"}] = true
			continue
		}
		known[ref{l.name, "task_id", "tasks", "CASCADE"}] = true
		known[ref{l.name, l.other, l.otherT, "CASCADE"}] = true
	}
	for _, r := range refs {
		switch {
		case owned[r.parent] && !known[r]:
			if r.action == "SET NULL" && owned[r.table] {
				continue // both ends go together: the choice of a decision, what a notification is about
			}
			t.Errorf("%s.%s names a row of %s (%s): a deleted task would lose it. Add it to trashTables or trashLinks.", r.table, r.column, r.parent, r.action)
		case owned[r.table] && !owned[r.parent] && r.action != "NO ACTION" && r.parent != "projects" && !outside[ref{table: r.table, column: r.column, parent: r.parent}]:
			t.Errorf("%s.%s names a row of %s that may be gone when the task is restored: add it to the refs in trashTables", r.table, r.column, r.parent)
		}
	}

	for _, x := range trashTables {
		// JSON has no blobs, and the ids have to be ones that are never given away twice.
		if n := dbtest.Count(t, d, `SELECT count(*) FROM pragma_table_info(?) WHERE type NOT IN ('INTEGER', 'TEXT', 'REAL')`, x.name); n != 0 {
			t.Errorf("%s has columns the trash cannot keep", x.name)
		}
		if dbtest.Count(t, d, `SELECT count(*) FROM pragma_table_info(?) WHERE name = 'id'`, x.name) == 1 && x.name != "attachments" &&
			dbtest.Count(t, d, `SELECT count(*) FROM last_ids WHERE name = ?`, x.name)+
				dbtest.Count(t, d, `SELECT count(*) FROM sqlite_schema WHERE type = 'trigger' AND name = ?`, x.name+"_last_id") != 2 {
			t.Errorf("%s: the ids of deleted rows are not remembered (last_ids and its trigger)", x.name)
		}
	}
}

// Every INSERT into a table whose rows can come back takes its id from newID.
func TestNewRowsTakeNewIDs(t *testing.T) {
	d := dbtest.Open(t)
	rows, err := d.Query(`SELECT name FROM last_ids`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	insert := regexp.MustCompile(`INSERT (?:OR \w+ )?INTO (\w+) ?\((\w+)`)
	found := 0
	for _, dir := range []string{".", "../api", "../mail", "../seed", "../assistant", "../wiki", "../auth"} {
		files, _ := filepath.Glob(dir + "/*.go")
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, at := range insert.FindAllSubmatchIndex(src, -1) {
				table, first := string(src[at[2]:at[3]]), string(src[at[4]:at[5]])
				if !slices.Contains(tables, table) {
					continue
				}
				found++
				if rest := string(src[at[1]:min(len(src), at[1]+600)]); first != "id" || !strings.Contains(rest, `newID("`+table+`")`) {
					t.Errorf("%s: an INSERT INTO %s without newID", file, table)
				}
			}
		}
	}
	if found < 15 {
		t.Errorf("only %d inserts found: does the pattern still fit?", found)
	}
}
