package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMigrateRules(t *testing.T) {
	ctx := context.Background()
	open := func(t *testing.T) *sql.DB {
		d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "m.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	t.Run("in order, each once", func(t *testing.T) {
		d := open(t)
		fsys := fstest.MapFS{
			"0002_b.sql": file(`ALTER TABLE a ADD COLUMN y TEXT;`),
			"0001_a.sql": file(`CREATE TABLE a (x TEXT);`),
		}
		for i := 0; i < 2; i++ {
			if err := migrate(ctx, d, fsys); err != nil {
				t.Fatalf("run %d: %v", i, err)
			}
		}
		if v, _ := Version(ctx, d); v != 2 {
			t.Errorf("version = %d", v)
		}
	})
	t.Run("a failing migration leaves nothing behind", func(t *testing.T) {
		d := open(t)
		err := migrate(ctx, d, fstest.MapFS{"0001_a.sql": file(`CREATE TABLE a (x TEXT); CREATE TABLE a (x TEXT);`)})
		if err == nil || !strings.Contains(err.Error(), "0001_a.sql") {
			t.Fatalf("err = %v", err)
		}
		var n int
		d.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'a'`).Scan(&n)
		if n != 0 {
			t.Error("table a exists after the failed migration")
		}
	})
	t.Run("duplicate version", func(t *testing.T) {
		err := migrate(ctx, open(t), fstest.MapFS{"0001_a.sql": file(`SELECT 1;`), "0001_b.sql": file(`SELECT 1;`)})
		if err == nil || !strings.Contains(err.Error(), "same version") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("bad name", func(t *testing.T) {
		err := migrate(ctx, open(t), fstest.MapFS{"schema.sql": file(`SELECT 1;`)})
		if err == nil || !strings.Contains(err.Error(), "must look like") {
			t.Fatalf("err = %v", err)
		}
	})
}
