package sqlitex

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const dsnOptions = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

// Open открывает SQLite с включёнными WAL и busy_timeout.
func Open(path string) (*sql.DB, error) {
	dsn := "file:" + filepath.ToSlash(path) + dsnOptions
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}

	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping sqlite %q: %w", path, errors.Join(err, db.Close()))
	}

	return db, nil
}
