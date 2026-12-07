package migrations

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestDefaultThemeMigrationPreservesExistingUsers(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "stash.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	initialSchema, err := files.ReadFile("001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(initialSchema)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (id, email, name) VALUES ('1', 'owner@example.org', 'Morgan');
		PRAGMA user_version = 1;`); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := Apply(t.Context(), db); err != nil {
			t.Fatal(err)
		}
	}
	var name, theme string
	if err := db.QueryRow(`SELECT name, default_theme FROM users WHERE id = '1'`).Scan(&name, &theme); err != nil {
		t.Fatal(err)
	}
	if name != "Morgan" || theme != "system" {
		t.Fatal("existing users should retain their profile and get the system default")
	}
}
