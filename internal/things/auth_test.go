package things

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func settingsDB(t *testing.T, schema string, rows ...string) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.sqlite")
	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range append([]string{schema}, rows...) {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	db, err := OpenDBAt(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestDBAuthToken(t *testing.T) {
	const schema = `CREATE TABLE TMSettings (uuid TEXT, uriSchemeAuthenticationToken TEXT)`
	cases := []struct {
		name string
		db   *DB
		want string
	}{
		{"set", settingsDB(t, schema, `INSERT INTO TMSettings VALUES ('s', ' abc123 ')`), "abc123"},
		{"null", settingsDB(t, schema, `INSERT INTO TMSettings VALUES ('s', NULL)`), ""},
		{"no row", settingsDB(t, schema), ""},
		{"no column", settingsDB(t, `CREATE TABLE TMSettings (uuid TEXT)`, `INSERT INTO TMSettings VALUES ('s')`), ""},
	}
	for _, c := range cases {
		got, err := c.db.AuthToken()
		if err != nil || got != c.want {
			t.Errorf("%s: AuthToken() = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}
