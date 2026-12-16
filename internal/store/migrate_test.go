package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestMigrateCreatesTheSchema(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	want := []string{
		"game_table_seats", "game_tables", "hand_scores", "hands",
		"live_hand", "login_sessions", "play_sessions", "players",
		"round_scores", "rounds",
	}
	if stringsJoin(names) != stringsJoin(want) {
		t.Fatalf("tables %v", names)
	}
}

func TestMigrateAddsOpeningTotal(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE players (
		id INTEGER PRIMARY KEY,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES ('ada', 'x', 't')`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var opening int
	if err := db.QueryRow(`SELECT opening_total FROM players WHERE username = 'ada'`).Scan(&opening); err != nil {
		t.Fatal(err)
	}
	if opening != 0 {
		t.Fatalf("opening %d", opening)
	}
}

func TestMigrateAddsInPerson(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE play_sessions (
		id INTEGER PRIMARY KEY,
		started_at TEXT NOT NULL,
		ended_at TEXT,
		seat0_player_id INTEGER NOT NULL,
		seat1_player_id INTEGER NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('play_sessions') WHERE name = 'in_person'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("in_person columns %d", n)
	}
}

func TestPlayersAllowMoreThanTwo(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	insertPlayer(t, db, "ada")
	insertPlayer(t, db, "bea")
	if _, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES ('cy', 'x', ?)`, now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES ('ada', 'x', ?)`, now()); err == nil {
		t.Fatal("inserted a duplicate username")
	}
}

func TestMigrateDropsPlayerCap(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE players (
		id INTEGER PRIMARY KEY,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TRIGGER players_max_two
		BEFORE INSERT ON players
		WHEN (SELECT COUNT(*) FROM players) >= 2
		BEGIN
			SELECT RAISE(ABORT, 'only two players');
		END`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES ('ada', 'x', ?)`, now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES ('bea', 'x', ?)`, now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES ('cy', 'x', ?)`, now()); err == nil {
		t.Fatal("old trigger allowed a third player")
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES ('cy', 'x', ?)`, now()); err != nil {
		t.Fatal(err)
	}
}

func TestOneOpenPlaySession(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	ada := insertPlayer(t, db, "ada")
	bea := insertPlayer(t, db, "bea")
	first := insertPlaySession(t, db, ada, bea)
	if _, err := db.Exec(`INSERT INTO play_sessions (started_at, seat0_player_id, seat1_player_id) VALUES (?, ?, ?)`, now(), ada, bea); err == nil {
		t.Fatal("opened a second play session")
	}
	if _, err := db.Exec(`UPDATE play_sessions SET ended_at = ? WHERE id = ?`, now(), first); err != nil {
		t.Fatal(err)
	}
	insertPlaySession(t, db, ada, bea)
}

func TestHandScoreAllowsANegativeNet(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	ada := insertPlayer(t, db, "ada")
	bea := insertPlayer(t, db, "bea")
	session := insertPlaySession(t, db, ada, bea)

	res, err := db.Exec(`
		INSERT INTO hands (play_session_id, ended, went_out_player_id, dealer_player_id, finished_at)
		VALUES (?, 'stalemate', NULL, ?, ?)`, session, ada, now())
	if err != nil {
		t.Fatal(err)
	}
	handID, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO hand_scores (hand_id, player_id, laid_points, deadwood, net)
		VALUES (?, ?, 20, 25, -5)`, handID, bea); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO hand_scores (hand_id, player_id, laid_points, deadwood, net)
		VALUES (?, ?, 20, 25, -4)`, handID, ada); err == nil {
		t.Fatal("accepted a net that is not laid minus deadwood")
	}

	var lifetime int
	if err := db.QueryRow(`SELECT COALESCE(SUM(net), 0) FROM hand_scores WHERE player_id = ?`, bea).Scan(&lifetime); err != nil {
		t.Fatal(err)
	}
	if lifetime != -5 {
		t.Fatalf("lifetime %d", lifetime)
	}

	if _, err := db.Exec(`
		INSERT INTO hands (play_session_id, ended, went_out_player_id, dealer_player_id, finished_at)
		VALUES (?, 'went_out', NULL, ?, ?)`, session, ada, now()); err == nil {
		t.Fatal("went out without a player")
	}
	if _, err := db.Exec(`INSERT INTO live_hand (id, play_session_id, snapshot) VALUES (2, ?, '{}')`, session); err == nil {
		t.Fatal("inserted a second live hand")
	}
	if _, err := db.Exec(`
		INSERT INTO hands (play_session_id, ended, went_out_player_id, dealer_player_id, finished_at)
		VALUES (999, 'stalemate', NULL, ?, ?)`, ada, now()); err == nil {
		t.Fatal("inserted a hand for a missing play session")
	}
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "game.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func insertPlayer(t *testing.T, db *sql.DB, username string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO players (username, password_hash, created_at) VALUES (?, 'hash', ?)`, username, now())
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func insertPlaySession(t *testing.T, db *sql.DB, seat0, seat1 int64) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO play_sessions (started_at, seat0_player_id, seat1_player_id) VALUES (?, ?, ?)`, now(), seat0, seat1)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func stringsJoin(parts []string) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += ","
		}
		out += part
	}
	return out
}
