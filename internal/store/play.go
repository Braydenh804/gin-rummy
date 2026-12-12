package store

import (
	"database/sql"
	"errors"
	"time"
)

// Player is an account row. The lower id sits in seat 0 for a sitting.
type Player struct {
	ID       int64
	Username string
}

// Sitting is the open play session, which is one sitting of many hands.
type Sitting struct {
	ID        int64
	Seat0     int64
	Seat1     int64
	Seat0Name string
	Seat1Name string
}

// ScoreRow is one player's result for a finished hand.
// Net is laid points minus deadwood and may be negative.
type ScoreRow struct {
	PlayerID int64
	Laid     int
	Deadwood int
	Net      int
}

// Players returns the accounts in id order.
func Players(db *sql.DB) ([]Player, error) {
	rows, err := db.Query(`SELECT id, username FROM players ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Player
	for rows.Next() {
		var p Player
		if err := rows.Scan(&p.ID, &p.Username); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// OpenSitting returns the one sitting that has not ended.
func OpenSitting(db *sql.DB) (Sitting, bool, error) {
	var s Sitting
	err := db.QueryRow(`
		SELECT p.id, p.seat0_player_id, p.seat1_player_id, a.username, b.username
		FROM play_sessions p
		JOIN players a ON a.id = p.seat0_player_id
		JOIN players b ON b.id = p.seat1_player_id
		WHERE p.ended_at IS NULL`).Scan(&s.ID, &s.Seat0, &s.Seat1, &s.Seat0Name, &s.Seat1Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Sitting{}, false, nil
	}
	if err != nil {
		return Sitting{}, false, err
	}
	return s, true, nil
}

// CreateSitting opens a sitting for the two seats.
func CreateSitting(db *sql.DB, seat0, seat1 Player) (Sitting, error) {
	res, err := db.Exec(
		`INSERT INTO play_sessions (started_at, seat0_player_id, seat1_player_id) VALUES (?, ?, ?)`,
		timestamp(), seat0.ID, seat1.ID,
	)
	if err != nil {
		return Sitting{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Sitting{}, err
	}
	return Sitting{
		ID: id, Seat0: seat0.ID, Seat1: seat1.ID,
		Seat0Name: seat0.Username, Seat1Name: seat1.Username,
	}, nil
}

// EndSitting marks the sitting finished.
func EndSitting(db *sql.DB, id int64) error {
	_, err := db.Exec(`UPDATE play_sessions SET ended_at = ? WHERE id = ? AND ended_at IS NULL`, timestamp(), id)
	return err
}

// LoadLive returns the private snapshot JSON for the hand in progress.
func LoadLive(db *sql.DB) (sessionID int64, snapshot string, ok bool, err error) {
	err = db.QueryRow(`SELECT play_session_id, snapshot FROM live_hand WHERE id = 1`).Scan(&sessionID, &snapshot)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	return sessionID, snapshot, true, nil
}

// SaveLive stores the private snapshot JSON. Callers must not send that JSON to a browser.
func SaveLive(db *sql.DB, sessionID int64, snapshot string) error {
	_, err := db.Exec(`
		INSERT INTO live_hand (id, play_session_id, snapshot) VALUES (1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			play_session_id = excluded.play_session_id,
			snapshot = excluded.snapshot`,
		sessionID, snapshot,
	)
	return err
}

// RecordResult writes the finished hand and removes the live snapshot.
func RecordResult(db *sql.DB, sessionID, dealerID int64, end string, wentOut *int64, scores [2]ScoreRow) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		INSERT INTO hands (play_session_id, ended, went_out_player_id, dealer_player_id, finished_at)
		VALUES (?, ?, ?, ?, ?)`,
		sessionID, end, wentOut, dealerID, timestamp(),
	)
	if err != nil {
		return err
	}
	handID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, score := range scores {
		if _, err := tx.Exec(`
			INSERT INTO hand_scores (hand_id, player_id, laid_points, deadwood, net)
			VALUES (?, ?, ?, ?, ?)`,
			handID, score.PlayerID, score.Laid, score.Deadwood, score.Net,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM live_hand WHERE id = 1`); err != nil {
		return err
	}
	return tx.Commit()
}

// Nets returns sitting totals and lifetime totals keyed by player id.
// Lifetime is the sum of every hand net. There is no separate counter.
func Nets(db *sql.DB, sessionID int64) (session, lifetime map[int64]int, err error) {
	lifetime, err = sumNets(db, `
		SELECT player_id, COALESCE(SUM(net), 0)
		FROM hand_scores
		GROUP BY player_id`)
	if err != nil {
		return nil, nil, err
	}
	session, err = sumNets(db, `
		SELECT hs.player_id, COALESCE(SUM(hs.net), 0)
		FROM hand_scores hs
		JOIN hands h ON h.id = hs.hand_id
		WHERE h.play_session_id = ?
		GROUP BY hs.player_id`, sessionID)
	if err != nil {
		return nil, nil, err
	}
	return session, lifetime, nil
}

// LastDealer returns the player who dealt the most recent hand in the sitting.
func LastDealer(db *sql.DB, sessionID int64) (int64, bool, error) {
	var id int64
	err := db.QueryRow(
		`SELECT dealer_player_id FROM hands WHERE play_session_id = ? ORDER BY id DESC LIMIT 1`,
		sessionID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// LastHand returns how the most recent hand in the sitting ended.
// wentOut is 0 when the hand was a stalemate.
func LastHand(db *sql.DB, sessionID int64) (end string, wentOut int64, ok bool, err error) {
	var went sql.NullInt64
	err = db.QueryRow(
		`SELECT ended, went_out_player_id FROM hands WHERE play_session_id = ? ORDER BY id DESC LIMIT 1`,
		sessionID,
	).Scan(&end, &went)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	if went.Valid {
		wentOut = went.Int64
	}
	return end, wentOut, true, nil
}

func sumNets(db *sql.DB, query string, args ...any) (map[int64]int, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var net int
		if err := rows.Scan(&id, &net); err != nil {
			return nil, err
		}
		out[id] = net
	}
	return out, rows.Err()
}

func timestamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}
