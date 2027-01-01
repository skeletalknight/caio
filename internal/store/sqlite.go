// Package store opens the SQLite files that belong to the vendor CLIs. It never writes to them.
package store

import (
	"database/sql"
	"net/url"

	_ "modernc.org/sqlite" // pure Go driver, so the binary stays static
)

// OpenReadOnly opens a vendor database without creating, locking or upgrading anything.
func OpenReadOnly(path string) (*sql.DB, error) {
	var err error
	// A WAL database whose last writer has exited has no -shm file, and SQLite refuses to open it read-only.
	// Nobody writes in that situation, so treating the file as immutable is safe.
	for _, mode := range []string{"mode=ro&_pragma=busy_timeout(500)&_pragma=query_only(1)", "immutable=1"} {
		var db *sql.DB
		db, err = sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+mode)
		if err != nil {
			continue
		}
		db.SetMaxOpenConns(1)
		var n int
		if err = db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&n); err == nil {
			return db, nil
		}
		db.Close()
	}
	return nil, err
}

// Columns returns the column names of a table, so a reader can tolerate schema changes between CLI versions.
func Columns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

// Pick returns the column if the table has it, otherwise the SQL literal to use instead.
func Pick(cols map[string]bool, name, fallback string) string {
	if cols[name] {
		return name
	}
	return fallback
}
