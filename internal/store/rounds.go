package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// MatchState is the progress of a Five Crowns or Phase 10 sitting.
// Winner is set when the game is over and it is not a tie.
// Seat 0 is a real winner, so Winner is a pointer.
type MatchState struct {
	Round  int    `json:"round,omitempty"`
	Phase  [2]int `json:"phase,omitempty"`
	Replay bool   `json:"replay,omitempty"`
	Done   bool   `json:"done,omitempty"`
	Tie    bool   `json:"tie,omitempty"`
	Winner *int   `json:"winner,omitempty"`
}

// RoundScore is one player's penalty points for a finished round.
type RoundScore struct {
	PlayerID int64
	Points   int
}

// StoredRound is one finished Five Crowns or Phase 10 round.
type StoredRound struct {
	ID          int64
	SessionID   int64
	RoundNo     int
	DealerID    int64
	WentOutID   int64
	WentOutName string
	Scores      [2]RoundScore
}

// MatchHistory is one finished or open Five Crowns or Phase 10 game.
type MatchHistory struct {
	ID         int64
	GameKey    string
	StartedAt  string
	EndedAt    string
	Open       bool
	Seat0      int64
	Seat1      int64
	Seat0Name  string
	Seat1Name  string
	Seat0Total int
	Seat1Total int
	State      MatchState
	Rounds     []StoredRound
}

// LoadState reads the sitting's progress. An empty state is the zero value.
func LoadState(db *sql.DB, sessionID int64) (MatchState, error) {
	var raw string
	err := db.QueryRow(`SELECT state FROM play_sessions WHERE id = ?`, sessionID).Scan(&raw)
	if err != nil {
		return MatchState{}, err
	}
	if raw == "" {
		return MatchState{}, nil
	}
	var state MatchState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return MatchState{}, err
	}
	return state, nil
}

// SaveState stores the sitting's progress.
func SaveState(db *sql.DB, sessionID int64, state MatchState) error {
	body, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE play_sessions SET state = ? WHERE id = ?`, string(body), sessionID)
	return err
}

// RecordRound writes one Five Crowns or Phase 10 round and clears the live hand.
func RecordRound(db *sql.DB, sessionID, dealerID int64, roundNo int, wentOut *int64, scores [2]RoundScore) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`
		INSERT INTO rounds (play_session_id, round_no, dealer_player_id, went_out_player_id, finished_at)
		VALUES (?, ?, ?, ?, ?)`,
		sessionID, roundNo, dealerID, wentOut, timestamp(),
	)
	if err != nil {
		return err
	}
	roundID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, score := range scores {
		if score.Points < 0 {
			return fmtError("round points")
		}
		if _, err := tx.Exec(`
			INSERT INTO round_scores (round_id, player_id, points) VALUES (?, ?, ?)`,
			roundID, score.PlayerID, score.Points,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM live_hand WHERE id = 1`); err != nil {
		return err
	}
	return tx.Commit()
}

func fmtError(msg string) error {
	return errors.New(msg)
}

// RoundTotals is the sum of penalty points in one sitting, keyed by player id.
func RoundTotals(db *sql.DB, sessionID int64) (map[int64]int, error) {
	rows, err := db.Query(`
		SELECT rs.player_id, COALESCE(SUM(rs.points), 0)
		FROM round_scores rs
		JOIN rounds r ON r.id = rs.round_id
		WHERE r.play_session_id = ?
		GROUP BY rs.player_id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var points int
		if err := rows.Scan(&id, &points); err != nil {
			return nil, err
		}
		out[id] = points
	}
	return out, rows.Err()
}

// LatestRound returns the newest round in one sitting.
func LatestRound(db *sql.DB, sessionID int64) (StoredRound, bool, error) {
	var round StoredRound
	var went sql.NullInt64
	err := db.QueryRow(`
		SELECT r.id, r.play_session_id, r.round_no, r.dealer_player_id, r.went_out_player_id, COALESCE(w.username, '')
		FROM rounds r
		LEFT JOIN players w ON w.id = r.went_out_player_id
		WHERE r.play_session_id = ?
		ORDER BY r.id DESC LIMIT 1`, sessionID).Scan(
		&round.ID, &round.SessionID, &round.RoundNo, &round.DealerID, &went, &round.WentOutName,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return StoredRound{}, false, nil
	}
	if err != nil {
		return StoredRound{}, false, err
	}
	if went.Valid {
		round.WentOutID = went.Int64
	}
	scores, err := roundScorePair(db, round.ID, sessionID)
	if err != nil {
		return StoredRound{}, false, err
	}
	round.Scores = scores
	return round, true, nil
}

func roundScorePair(db *sql.DB, roundID, sessionID int64) ([2]RoundScore, error) {
	var seat0, seat1 int64
	if err := db.QueryRow(`SELECT seat0_player_id, seat1_player_id FROM play_sessions WHERE id = ?`, sessionID).Scan(&seat0, &seat1); err != nil {
		return [2]RoundScore{}, err
	}
	rows, err := db.Query(`SELECT player_id, points FROM round_scores WHERE round_id = ?`, roundID)
	if err != nil {
		return [2]RoundScore{}, err
	}
	defer rows.Close()
	var out [2]RoundScore
	var n int
	for rows.Next() {
		var score RoundScore
		if err := rows.Scan(&score.PlayerID, &score.Points); err != nil {
			return out, err
		}
		switch score.PlayerID {
		case seat0:
			out[0] = score
			n++
		case seat1:
			out[1] = score
			n++
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if n != 2 {
		return out, errors.New("round scores")
	}
	return out, nil
}

// RoundHistory returns Five Crowns and Phase 10 sittings that have a finished round.
func RoundHistory(db *sql.DB) ([]MatchHistory, error) {
	rows, err := db.Query(`
		SELECT p.id, p.game_key, p.started_at, p.ended_at, p.seat0_player_id, p.seat1_player_id,
			a.username, b.username, p.state
		FROM play_sessions p
		JOIN players a ON a.id = p.seat0_player_id
		JOIN players b ON b.id = p.seat1_player_id
		WHERE p.game_key IN ('five_crowns', 'phase_10')
		AND EXISTS (SELECT 1 FROM rounds r WHERE r.play_session_id = p.id)
		ORDER BY p.started_at DESC, p.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MatchHistory
	for rows.Next() {
		var match MatchHistory
		var ended sql.NullString
		var raw string
		if err := rows.Scan(
			&match.ID, &match.GameKey, &match.StartedAt, &ended,
			&match.Seat0, &match.Seat1, &match.Seat0Name, &match.Seat1Name, &raw,
		); err != nil {
			return nil, err
		}
		if ended.Valid && ended.String != "" {
			match.EndedAt = ended.String
		} else {
			match.Open = true
		}
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &match.State); err != nil {
				return nil, err
			}
		}
		out = append(out, match)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		rounds, err := loadMatchRounds(db, out[i].ID, out[i].Seat0, out[i].Seat1)
		if err != nil {
			return nil, err
		}
		out[i].Rounds = rounds
		for _, round := range rounds {
			out[i].Seat0Total += round.Scores[0].Points
			out[i].Seat1Total += round.Scores[1].Points
		}
	}
	return out, nil
}

func loadMatchRounds(db *sql.DB, sessionID, seat0, seat1 int64) ([]StoredRound, error) {
	rows, err := db.Query(`
		SELECT r.id, r.round_no, r.dealer_player_id, r.went_out_player_id, COALESCE(w.username, '')
		FROM rounds r
		LEFT JOIN players w ON w.id = r.went_out_player_id
		WHERE r.play_session_id = ?
		ORDER BY r.id DESC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredRound
	for rows.Next() {
		var round StoredRound
		var went sql.NullInt64
		if err := rows.Scan(&round.ID, &round.RoundNo, &round.DealerID, &went, &round.WentOutName); err != nil {
			return nil, err
		}
		round.SessionID = sessionID
		if went.Valid {
			round.WentOutID = went.Int64
		}
		out = append(out, round)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		scores, err := scoresForSeats(db, out[i].ID, seat0, seat1)
		if err != nil {
			return nil, err
		}
		out[i].Scores = scores
	}
	return out, nil
}

func scoresForSeats(db *sql.DB, roundID, seat0, seat1 int64) ([2]RoundScore, error) {
	rows, err := db.Query(`SELECT player_id, points FROM round_scores WHERE round_id = ?`, roundID)
	if err != nil {
		return [2]RoundScore{}, err
	}
	defer rows.Close()
	var out [2]RoundScore
	var n int
	for rows.Next() {
		var score RoundScore
		if err := rows.Scan(&score.PlayerID, &score.Points); err != nil {
			return out, err
		}
		switch score.PlayerID {
		case seat0:
			out[0] = score
			n++
		case seat1:
			out[1] = score
			n++
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if n != 2 {
		return out, errors.New("round scores")
	}
	return out, nil
}
