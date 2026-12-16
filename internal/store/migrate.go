package store

import (
	"database/sql"
	_ "embed"
	"fmt"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

// Open opens the SQLite database at path with foreign keys on.
// The pool is one connection, which matches a single-writer game file.
// The caller chooses the path. The SQLite file stays out of git.
func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Migrate creates the tables if they are missing.
// It is safe to call on every process start.
func Migrate(db *sql.DB) error {
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('players') WHERE name = 'opening_total'`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		if _, err := db.Exec(`ALTER TABLE players ADD COLUMN opening_total INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	if err := addColumn(db, "players", "prefs", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := addColumn(db, "play_sessions", "in_person", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := addColumn(db, "play_sessions", "game_key", "TEXT NOT NULL DEFAULT 'house_rummy'"); err != nil {
		return err
	}
	if err := addColumn(db, "play_sessions", "state", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := addColumn(db, "live_hand", "game_key", "TEXT NOT NULL DEFAULT 'house_rummy'"); err != nil {
		return err
	}
	stats := []struct{ name, def string }{
		{"stock_draws", "INTEGER NOT NULL DEFAULT 0"},
		{"discard_draws", "INTEGER NOT NULL DEFAULT 0"},
		{"discard_cards", "INTEGER NOT NULL DEFAULT 0"},
		{"playable_discards", "INTEGER NOT NULL DEFAULT 0"},
		{"turns", "INTEGER NOT NULL DEFAULT 0"},
	}
	for _, col := range stats {
		if err := addColumn(db, "hand_scores", col.name, col.def); err != nil {
			return err
		}
	}
	// Older databases stopped at two accounts. The admin creates later ones.
	if _, err := db.Exec(`DROP TRIGGER IF EXISTS players_max_two`); err != nil {
		return err
	}
	return nil
}

func addColumn(db *sql.DB, table, column, definition string) error {
	var n int
	query := fmt.Sprintf(`SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = ?`, table)
	if err := db.QueryRow(query, column).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, definition))
	return err
}
