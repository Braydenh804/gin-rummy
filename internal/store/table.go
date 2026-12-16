package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const (
	// StatusOpen means the host is waiting for someone to join.
	StatusOpen = "open"
	// StatusSeating means every seat is filled and the first dealer is still being chosen.
	StatusSeating = "seating"
	// StatusPlaying means a hand is on the table.
	StatusPlaying = "playing"
	// StatusBetween means the last hand is over and the next hand waits for both players.
	StatusBetween = "between"
	// StatusClosed means the table is finished.
	StatusClosed = "closed"
)

var (
	// ErrTableOpen means a table is already waiting, seating, playing, or between hands.
	ErrTableOpen = errors.New("a table is already open")
	// ErrNoTable means there is no open table.
	ErrNoTable = errors.New("no table is open")
	// ErrNotSeated means the player is not at the table.
	ErrNotSeated = errors.New("you are not at the table")
	// ErrAlreadySeated means the player is already at the table.
	ErrAlreadySeated = errors.New("you are already at the table")
	// ErrTableFull means there is no empty seat.
	ErrTableFull = errors.New("that table is full")
	// ErrWrongPhase means the action does not fit the table's status.
	ErrWrongPhase = errors.New("that action does not fit this table")
	// ErrDealerUnset means a player readied before anyone chose the first dealer.
	ErrDealerUnset = errors.New("choose who deals first")
	// ErrNotAtTable means the chosen dealer is not seated.
	ErrNotAtTable = errors.New("that player is not at the table")
)

// GameTable is one joinable table. Seat 0 is the host.
type GameTable struct {
	ID            int64
	GameKey       string
	Status        string
	HostID        int64
	HostName      string
	DealerID      int64
	DealerName    string
	PlaySessionID int64
	Seats         []TableSeat
}

// TableSeat is one player at a table.
type TableSeat struct {
	PlayerID int64
	Username string
	Index    int
	Ready    bool
}

// Seat returns the player's seat.
func (t GameTable) Seat(playerID int64) (TableSeat, bool) {
	for _, seat := range t.Seats {
		if seat.PlayerID == playerID {
			return seat, true
		}
	}
	return TableSeat{}, false
}

// PlayerAt returns the player in seat index.
func (t GameTable) PlayerAt(index int) (Player, bool) {
	for _, seat := range t.Seats {
		if seat.Index == index {
			return Player{ID: seat.PlayerID, Username: seat.Username}, true
		}
	}
	return Player{}, false
}

// BothReady reports whether every seated player is ready.
// A single occupied seat is not enough.
func (t GameTable) BothReady() bool {
	if len(t.Seats) < 2 {
		return false
	}
	for _, seat := range t.Seats {
		if !seat.Ready {
			return false
		}
	}
	return true
}

type rowQuery interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

// OpenTable returns the one table that is not closed.
func OpenTable(db *sql.DB) (GameTable, bool, error) {
	var id int64
	err := db.QueryRow(`SELECT id FROM game_tables WHERE status != 'closed' LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return GameTable{}, false, nil
	}
	if err != nil {
		return GameTable{}, false, err
	}
	table, err := loadTable(db, id)
	if err != nil {
		return GameTable{}, false, err
	}
	return table, true, nil
}

// TableBySession returns the open table linked to a play session.
func TableBySession(db *sql.DB, sessionID int64) (GameTable, bool, error) {
	var id int64
	err := db.QueryRow(
		`SELECT id FROM game_tables WHERE play_session_id = ? AND status != 'closed'`,
		sessionID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return GameTable{}, false, nil
	}
	if err != nil {
		return GameTable{}, false, err
	}
	table, err := loadTable(db, id)
	if err != nil {
		return GameTable{}, false, err
	}
	return table, true, nil
}

// StartTable opens a table and seats the host at index 0.
func StartTable(db *sql.DB, host Player, gameKey string) (GameTable, error) {
	if strings.TrimSpace(gameKey) == "" || host.ID == 0 {
		return GameTable{}, fmt.Errorf("start table")
	}
	tx, err := db.Begin()
	if err != nil {
		return GameTable{}, err
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM game_tables WHERE status != 'closed'`).Scan(&n); err != nil {
		return GameTable{}, err
	}
	if n > 0 {
		return GameTable{}, ErrTableOpen
	}
	res, err := tx.Exec(
		`INSERT INTO game_tables (game_key, status, host_player_id, created_at) VALUES (?, ?, ?, ?)`,
		gameKey, StatusOpen, host.ID, timestamp(),
	)
	if err != nil {
		if strings.Contains(err.Error(), "game_tables_one_open") {
			return GameTable{}, ErrTableOpen
		}
		return GameTable{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return GameTable{}, err
	}
	if _, err := tx.Exec(
		`INSERT INTO game_table_seats (table_id, player_id, seat_index, ready, joined_at) VALUES (?, ?, 0, 0, ?)`,
		id, host.ID, timestamp(),
	); err != nil {
		return GameTable{}, err
	}
	if err := tx.Commit(); err != nil {
		return GameTable{}, err
	}
	return GameTable{
		ID:       id,
		GameKey:  gameKey,
		Status:   StatusOpen,
		HostID:   host.ID,
		HostName: host.Username,
		Seats: []TableSeat{{
			PlayerID: host.ID,
			Username: host.Username,
			Index:    0,
		}},
	}, nil
}

// JoinTable seats a player in the next free index.
// seats is how many players the game needs. The table moves to seating when that many are sat.
func JoinTable(db *sql.DB, player Player, seats int) (GameTable, error) {
	if seats < 2 || player.ID == 0 {
		return GameTable{}, fmt.Errorf("join table")
	}
	tx, err := db.Begin()
	if err != nil {
		return GameTable{}, err
	}
	defer tx.Rollback()

	table, ok, err := openInTx(tx)
	if err != nil {
		return GameTable{}, err
	}
	if !ok {
		return GameTable{}, ErrNoTable
	}
	if _, seated := table.Seat(player.ID); seated {
		return GameTable{}, ErrAlreadySeated
	}
	if table.Status != StatusOpen || len(table.Seats) >= seats {
		return GameTable{}, ErrTableFull
	}
	index := len(table.Seats)
	if _, err := tx.Exec(
		`INSERT INTO game_table_seats (table_id, player_id, seat_index, ready, joined_at) VALUES (?, ?, ?, 0, ?)`,
		table.ID, player.ID, index, timestamp(),
	); err != nil {
		return GameTable{}, err
	}
	table.Seats = append(table.Seats, TableSeat{
		PlayerID: player.ID,
		Username: player.Username,
		Index:    index,
	})
	if len(table.Seats) >= seats {
		if _, err := tx.Exec(`UPDATE game_tables SET status = ? WHERE id = ?`, StatusSeating, table.ID); err != nil {
			return GameTable{}, err
		}
		table.Status = StatusSeating
	}
	if err := tx.Commit(); err != nil {
		return GameTable{}, err
	}
	return table, nil
}

// LeaveTable deletes a table that has not dealt a hand.
// Either seated player can leave, and the table goes away for both.
func LeaveTable(db *sql.DB, playerID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	table, ok, err := openInTx(tx)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoTable
	}
	if _, seated := table.Seat(playerID); !seated {
		return ErrNotSeated
	}
	if table.PlaySessionID != 0 || table.Status == StatusPlaying || table.Status == StatusBetween {
		return ErrWrongPhase
	}
	if _, err := tx.Exec(`DELETE FROM game_table_seats WHERE table_id = ?`, table.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM game_tables WHERE id = ?`, table.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetDealer chooses the first dealer and clears every ready flag.
func SetDealer(db *sql.DB, actorID, dealerID int64) (GameTable, error) {
	tx, err := db.Begin()
	if err != nil {
		return GameTable{}, err
	}
	defer tx.Rollback()

	table, ok, err := openInTx(tx)
	if err != nil {
		return GameTable{}, err
	}
	if !ok {
		return GameTable{}, ErrNoTable
	}
	if table.Status != StatusSeating {
		return GameTable{}, ErrWrongPhase
	}
	if _, seated := table.Seat(actorID); !seated {
		return GameTable{}, ErrNotSeated
	}
	dealer, seated := table.Seat(dealerID)
	if !seated {
		return GameTable{}, ErrNotAtTable
	}
	if _, err := tx.Exec(`UPDATE game_tables SET dealer_player_id = ? WHERE id = ?`, dealerID, table.ID); err != nil {
		return GameTable{}, err
	}
	if _, err := tx.Exec(`UPDATE game_table_seats SET ready = 0 WHERE table_id = ?`, table.ID); err != nil {
		return GameTable{}, err
	}
	table.DealerID = dealerID
	table.DealerName = dealer.Username
	for i := range table.Seats {
		table.Seats[i].Ready = false
	}
	if err := tx.Commit(); err != nil {
		return GameTable{}, err
	}
	return table, nil
}

// SetReady sets one player's ready flag.
// During seating, ready is refused until a dealer has been chosen.
func SetReady(db *sql.DB, playerID int64, ready bool) (GameTable, error) {
	tx, err := db.Begin()
	if err != nil {
		return GameTable{}, err
	}
	defer tx.Rollback()

	table, ok, err := openInTx(tx)
	if err != nil {
		return GameTable{}, err
	}
	if !ok {
		return GameTable{}, ErrNoTable
	}
	seat, seated := table.Seat(playerID)
	if !seated {
		return GameTable{}, ErrNotSeated
	}
	if table.Status != StatusSeating && table.Status != StatusBetween {
		return GameTable{}, ErrWrongPhase
	}
	if ready && table.Status == StatusSeating && table.DealerID == 0 {
		return GameTable{}, ErrDealerUnset
	}
	flag := 0
	if ready {
		flag = 1
	}
	res, err := tx.Exec(
		`UPDATE game_table_seats SET ready = ? WHERE table_id = ? AND player_id = ?`,
		flag, table.ID, playerID,
	)
	if err != nil {
		return GameTable{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return GameTable{}, err
	}
	if n != 1 {
		return GameTable{}, ErrNotSeated
	}
	for i := range table.Seats {
		if table.Seats[i].PlayerID == seat.PlayerID {
			table.Seats[i].Ready = ready
		}
	}
	if err := tx.Commit(); err != nil {
		return GameTable{}, err
	}
	return table, nil
}

// MarkPlaying stores the play session and clears ready flags.
func MarkPlaying(db *sql.DB, tableID, sessionID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(
		`UPDATE game_tables SET status = ?, play_session_id = ? WHERE id = ? AND status != 'closed'`,
		StatusPlaying, sessionID, tableID,
	)
	if err != nil {
		return err
	}
	if err := oneRow(res); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE game_table_seats SET ready = 0 WHERE table_id = ?`, tableID); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkBetween shows the summary and clears ready flags.
func MarkBetween(db *sql.DB, tableID int64) error {
	return setStatus(db, tableID, StatusBetween)
}

// CloseTable finishes the table so another one can open.
func CloseTable(db *sql.DB, tableID int64) error {
	res, err := db.Exec(
		`UPDATE game_tables SET status = ?, closed_at = ? WHERE id = ? AND status != 'closed'`,
		StatusClosed, timestamp(), tableID,
	)
	if err != nil {
		return err
	}
	return oneRow(res)
}

// RewindTable returns a cleared live hand to the summary, or to seating when no hand was stored.
func RewindTable(db *sql.DB, tableID int64, between bool) error {
	status := StatusSeating
	if between {
		status = StatusBetween
	}
	return setStatus(db, tableID, status)
}

// AdoptSitting opens a table for a sitting that was created before tables existed.
func AdoptSitting(db *sql.DB, sitting Sitting, gameKey, status string, dealerID int64) error {
	switch status {
	case StatusSeating, StatusPlaying, StatusBetween:
	default:
		return fmt.Errorf("adopt sitting")
	}
	if gameKey == "" || sitting.ID == 0 || sitting.Seat0 == 0 || sitting.Seat1 == 0 {
		return fmt.Errorf("adopt sitting")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM game_tables WHERE status != 'closed'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrTableOpen
	}
	var dealer any
	if dealerID != 0 {
		dealer = dealerID
	}
	res, err := tx.Exec(`
		INSERT INTO game_tables (
			game_key, status, host_player_id, dealer_player_id, play_session_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?)`,
		gameKey, status, sitting.Seat0, dealer, sitting.ID, timestamp(),
	)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for index, playerID := range []int64{sitting.Seat0, sitting.Seat1} {
		if _, err := tx.Exec(
			`INSERT INTO game_table_seats (table_id, player_id, seat_index, ready, joined_at) VALUES (?, ?, ?, 0, ?)`,
			id, playerID, index, timestamp(),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func setStatus(db *sql.DB, tableID int64, status string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(
		`UPDATE game_tables SET status = ? WHERE id = ? AND status != 'closed'`,
		status, tableID,
	)
	if err != nil {
		return err
	}
	if err := oneRow(res); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE game_table_seats SET ready = 0 WHERE table_id = ?`, tableID); err != nil {
		return err
	}
	return tx.Commit()
}

func oneRow(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("table was not updated")
	}
	return nil
}

func openInTx(tx *sql.Tx) (GameTable, bool, error) {
	var id int64
	err := tx.QueryRow(`SELECT id FROM game_tables WHERE status != 'closed' LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return GameTable{}, false, nil
	}
	if err != nil {
		return GameTable{}, false, err
	}
	table, err := loadTable(tx, id)
	if err != nil {
		return GameTable{}, false, err
	}
	return table, true, nil
}

func loadTable(q rowQuery, id int64) (GameTable, error) {
	var table GameTable
	var dealerID sql.NullInt64
	var dealerName sql.NullString
	var sessionID sql.NullInt64
	err := q.QueryRow(`
		SELECT t.id, t.game_key, t.status, t.host_player_id, host.username,
			t.dealer_player_id, dealer.username, t.play_session_id
		FROM game_tables t
		JOIN players host ON host.id = t.host_player_id
		LEFT JOIN players dealer ON dealer.id = t.dealer_player_id
		WHERE t.id = ?`, id).Scan(
		&table.ID, &table.GameKey, &table.Status, &table.HostID, &table.HostName,
		&dealerID, &dealerName, &sessionID,
	)
	if err != nil {
		return GameTable{}, err
	}
	if dealerID.Valid {
		table.DealerID = dealerID.Int64
	}
	if dealerName.Valid {
		table.DealerName = dealerName.String
	}
	if sessionID.Valid {
		table.PlaySessionID = sessionID.Int64
	}
	rows, err := q.Query(`
		SELECT s.player_id, p.username, s.seat_index, s.ready
		FROM game_table_seats s
		JOIN players p ON p.id = s.player_id
		WHERE s.table_id = ?
		ORDER BY s.seat_index`, id)
	if err != nil {
		return GameTable{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var seat TableSeat
		var ready int
		if err := rows.Scan(&seat.PlayerID, &seat.Username, &seat.Index, &ready); err != nil {
			return GameTable{}, err
		}
		seat.Ready = ready == 1
		table.Seats = append(table.Seats, seat)
	}
	return table, rows.Err()
}
