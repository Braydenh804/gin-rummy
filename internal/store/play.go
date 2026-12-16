package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNoFinishedHand means there is no completed hand to edit.
	ErrNoFinishedHand = errors.New("no finished hand")
	// ErrStaleHand means the form names a hand that is no longer the latest.
	ErrStaleHand = errors.New("that hand is no longer the latest")
	// ErrScore means laid points or deadwood is missing or negative.
	ErrScore = errors.New("laid points and deadwood must be zero or more")
	// ErrHandPlayers means the scores are not for the two players in that hand.
	ErrHandPlayers = errors.New("those players are not in that hand")
	// ErrNotInPerson means the sitting was not entered from the history page.
	ErrNotInPerson = errors.New("not an in-person sitting")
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
	GameKey   string
}

// ScoreRow is one player's result for a finished hand.
// Net is laid points minus deadwood and may be negative.
type ScoreRow struct {
	PlayerID         int64
	Laid             int
	Deadwood         int
	Net              int
	StockDraws       int
	DiscardDraws     int
	DiscardCards     int
	PlayableDiscards int
	Turns            int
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
		SELECT p.id, p.seat0_player_id, p.seat1_player_id, a.username, b.username, p.game_key
		FROM play_sessions p
		JOIN players a ON a.id = p.seat0_player_id
		JOIN players b ON b.id = p.seat1_player_id
		WHERE p.ended_at IS NULL`).Scan(&s.ID, &s.Seat0, &s.Seat1, &s.Seat0Name, &s.Seat1Name, &s.GameKey)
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
		GameKey: "house_rummy",
	}, nil
}

// CreateSittingGame opens a sitting for one game.
// gameKey is house_rummy, five_crowns, or phase_10.
func CreateSittingGame(db *sql.DB, seat0, seat1 Player, gameKey string) (Sitting, error) {
	if gameKey == "" {
		gameKey = "house_rummy"
	}
	res, err := db.Exec(
		`INSERT INTO play_sessions (started_at, seat0_player_id, seat1_player_id, game_key) VALUES (?, ?, ?, ?)`,
		timestamp(), seat0.ID, seat1.ID, gameKey,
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
		GameKey: gameKey,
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
	return SaveLiveGame(db, sessionID, "house_rummy", snapshot)
}

// SaveLiveGame stores the private snapshot for one game.
// Callers must not send that JSON to a browser.
func SaveLiveGame(db *sql.DB, sessionID int64, gameKey, snapshot string) error {
	if gameKey == "" {
		gameKey = "house_rummy"
	}
	_, err := db.Exec(`
		INSERT INTO live_hand (id, play_session_id, game_key, snapshot) VALUES (1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			play_session_id = excluded.play_session_id,
			game_key = excluded.game_key,
			snapshot = excluded.snapshot`,
		sessionID, gameKey, snapshot,
	)
	return err
}

// LiveGame returns the game key for the hand in progress.
func LiveGame(db *sql.DB) (string, bool, error) {
	var key string
	err := db.QueryRow(`SELECT game_key FROM live_hand WHERE id = 1`).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if key == "" {
		key = "house_rummy"
	}
	return key, true, nil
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
			INSERT INTO hand_scores (
				hand_id, player_id, laid_points, deadwood, net,
				stock_draws, discard_draws, discard_cards, playable_discards, turns)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			handID, score.PlayerID, score.Laid, score.Deadwood, score.Net,
			score.StockDraws, score.DiscardDraws, score.DiscardCards, score.PlayableDiscards, score.Turns,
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
// Lifetime is the opening balance plus the sum of every hand net.
// The opening balance is prior in-person play. Hands do not change it.
func Nets(db *sql.DB, sessionID int64) (session, lifetime map[int64]int, err error) {
	lifetime, err = sumNets(db, `
		SELECT p.id, p.opening_total + COALESCE((
			SELECT SUM(hs.net)
			FROM hand_scores hs
			JOIN hands h ON h.id = hs.hand_id
			JOIN play_sessions ps ON ps.id = h.play_session_id
			WHERE hs.player_id = p.id AND ps.game_key = 'house_rummy'
		), 0)
		FROM players p`)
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
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	err = db.QueryRow(
		`SELECT dealer_player_id FROM rounds WHERE play_session_id = ? ORDER BY id DESC LIMIT 1`,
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

// ScoreEdit is one player's laid points, deadwood, and net on a finished hand.
type ScoreEdit struct {
	PlayerID         int64
	Username         string
	Laid             int
	Deadwood         int
	Net              int
	StockDraws       int
	DiscardDraws     int
	DiscardCards     int
	PlayableDiscards int
	Turns            int
}

// FinishedHand is one completed hand. Scores are in seat order: seat 0, then seat 1.
type FinishedHand struct {
	ID          int64
	SessionID   int64
	Ended       string
	WentOutID   int64
	WentOutName string
	DealerID    int64
	DealerName  string
	FinishedAt  string
	Scores      [2]ScoreEdit
}

// SittingHistory is one play session and the hands finished in it, newest hand first.
type SittingHistory struct {
	ID         int64
	StartedAt  string
	EndedAt    string
	Open       bool
	Seat0      int64
	Seat1      int64
	Seat0Name  string
	Seat1Name  string
	Seat0Total int
	Seat1Total int
	InPerson   bool
	Hands      []FinishedHand
}

// ClearLive deletes the hand in progress and writes no score.
func ClearLive(db *sql.DB) error {
	_, err := db.Exec(`DELETE FROM live_hand WHERE id = 1`)
	return err
}

// LiveExists reports whether a hand is on the table.
// It does not read the snapshot.
func LiveExists(db *sql.DB) (bool, error) {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM live_hand WHERE id = 1`).Scan(&n); err != nil {
		return false, err
	}
	return n == 1, nil
}

// History returns every sitting that has a finished hand, latest start first.
// It does not read the live snapshot.
func History(db *sql.DB) ([]SittingHistory, error) {
	sittings, err := loadHistorySittings(db)
	if err != nil {
		return nil, err
	}
	hands, err := loadHistoryHands(db)
	if err != nil {
		return nil, err
	}
	scores, err := loadHistoryScores(db)
	if err != nil {
		return nil, err
	}
	bySession := map[int64]*SittingHistory{}
	for i := range sittings {
		bySession[sittings[i].ID] = &sittings[i]
	}
	for _, hand := range hands {
		sitting := bySession[hand.SessionID]
		if sitting == nil {
			return nil, fmt.Errorf("hand %d has no sitting", hand.ID)
		}
		pair, err := orderedScores(sitting.Seat0, sitting.Seat1, scores[hand.ID])
		if err != nil {
			return nil, err
		}
		hand.Scores = pair
		sitting.Seat0Total += pair[0].Net
		sitting.Seat1Total += pair[1].Net
		sitting.Hands = append(sitting.Hands, hand)
	}
	return sittings, nil
}

// LatestHand returns the newest completed hand from a sitting played at the table.
// A sitting entered on the history page is not that hand.
func LatestHand(db *sql.DB) (FinishedHand, bool, error) {
	sittings, err := History(db)
	if err != nil {
		return FinishedHand{}, false, err
	}
	for _, sitting := range sittings {
		if sitting.InPerson || len(sitting.Hands) == 0 {
			continue
		}
		return sitting.Hands[0], true, nil
	}
	return FinishedHand{}, false, nil
}

// ImportInPerson stores a closed sitting from in-person play.
// when is the sitting's date. nets are seat 0 then seat 1 for each hand, in play order.
// The nets are hand scores. They do not change either player's opening balance.
func ImportInPerson(db *sql.DB, seat0, seat1 int64, when time.Time, nets [][2]int) (int64, error) {
	if seat0 == 0 || seat1 == 0 || seat0 == seat1 || when.IsZero() || len(nets) == 0 {
		return 0, fmt.Errorf("import")
	}
	stamp := when.UTC().Format(time.RFC3339)
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`
		INSERT INTO play_sessions (started_at, ended_at, seat0_player_id, seat1_player_id, in_person)
		VALUES (?, ?, ?, ?, 1)`,
		stamp, stamp, seat0, seat1,
	)
	if err != nil {
		return 0, err
	}
	sessionID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, pair := range nets {
		hand, err := tx.Exec(`
			INSERT INTO hands (play_session_id, ended, went_out_player_id, dealer_player_id, finished_at)
			VALUES (?, 'stalemate', NULL, ?, ?)`,
			sessionID, seat0, stamp,
		)
		if err != nil {
			return 0, err
		}
		handID, err := hand.LastInsertId()
		if err != nil {
			return 0, err
		}
		scores := [2]struct {
			player int64
			net    int
		}{
			{seat0, pair[0]},
			{seat1, pair[1]},
		}
		for _, score := range scores {
			laid, deadwood := splitNet(score.net)
			if _, err := tx.Exec(`
				INSERT INTO hand_scores (
					hand_id, player_id, laid_points, deadwood, net,
					stock_draws, discard_draws, discard_cards, playable_discards, turns)
				VALUES (?, ?, ?, ?, ?, 0, 0, 0, 0, 0)`,
				handID, score.player, laid, deadwood, score.net,
			); err != nil {
				return 0, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return sessionID, nil
}

// RemoveInPerson deletes a sitting that was entered on the history page.
// A sitting played at the table is left as it is.
func RemoveInPerson(db *sql.DB, sessionID int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var inPerson int
	err = tx.QueryRow(`SELECT in_person FROM play_sessions WHERE id = ?`, sessionID).Scan(&inPerson)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && inPerson == 0) {
		return ErrNotInPerson
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`
		DELETE FROM hand_scores
		WHERE hand_id IN (SELECT id FROM hands WHERE play_session_id = ?)`, sessionID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM hands WHERE play_session_id = ?`, sessionID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM play_sessions WHERE id = ? AND in_person = 1`, sessionID); err != nil {
		return err
	}
	return tx.Commit()
}

func splitNet(net int) (laid, deadwood int) {
	if net >= 0 {
		return net, 0
	}
	return 0, -net
}

// LatestInSession returns the newest completed hand in one sitting.
func LatestInSession(db *sql.DB, sessionID int64) (FinishedHand, bool, error) {
	sittings, err := History(db)
	if err != nil {
		return FinishedHand{}, false, err
	}
	for _, sitting := range sittings {
		if sitting.ID == sessionID && len(sitting.Hands) > 0 {
			return sitting.Hands[0], true, nil
		}
	}
	return FinishedHand{}, false, nil
}

// UpdateLatestScores rewrites laid points and deadwood on the newest completed hand.
// Net is stored as laid minus deadwood. An older hand id is refused.
func UpdateLatestScores(db *sql.DB, handID int64, scores [2]ScoreRow) error {
	for _, score := range scores {
		if score.Laid < 0 || score.Deadwood < 0 {
			return ErrScore
		}
	}
	if scores[0].PlayerID == 0 || scores[0].PlayerID == scores[1].PlayerID {
		return ErrHandPlayers
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var latest int64
	if err := tx.QueryRow(`
		SELECT COALESCE(MAX(h.id), 0)
		FROM hands h
		JOIN play_sessions p ON p.id = h.play_session_id
		WHERE p.in_person = 0`).Scan(&latest); err != nil {
		return err
	}
	if latest == 0 {
		return ErrNoFinishedHand
	}
	if latest != handID {
		return ErrStaleHand
	}

	rows, err := tx.Query(`SELECT player_id FROM hand_scores WHERE hand_id = ?`, handID)
	if err != nil {
		return err
	}
	have := map[int64]struct{}{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		have[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(have) != 2 {
		return fmt.Errorf("hand scores")
	}
	for _, score := range scores {
		if _, ok := have[score.PlayerID]; !ok {
			return ErrHandPlayers
		}
		res, err := tx.Exec(`
			UPDATE hand_scores
			SET laid_points = ?, deadwood = ?, net = ?
			WHERE hand_id = ? AND player_id = ?`,
			score.Laid, score.Deadwood, score.Laid-score.Deadwood, handID, score.PlayerID,
		)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("hand score")
		}
	}
	return tx.Commit()
}

func loadHistorySittings(db *sql.DB) ([]SittingHistory, error) {
	rows, err := db.Query(`
		SELECT p.id, p.started_at, p.ended_at, p.seat0_player_id, p.seat1_player_id, p.in_person, a.username, b.username
		FROM play_sessions p
		JOIN players a ON a.id = p.seat0_player_id
		JOIN players b ON b.id = p.seat1_player_id
		WHERE p.game_key = 'house_rummy'
		AND EXISTS (SELECT 1 FROM hands h WHERE h.play_session_id = p.id)
		ORDER BY p.started_at DESC, p.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SittingHistory
	for rows.Next() {
		var sitting SittingHistory
		var ended sql.NullString
		var inPerson int
		if err := rows.Scan(
			&sitting.ID, &sitting.StartedAt, &ended,
			&sitting.Seat0, &sitting.Seat1, &inPerson, &sitting.Seat0Name, &sitting.Seat1Name,
		); err != nil {
			return nil, err
		}
		sitting.InPerson = inPerson == 1
		if ended.Valid {
			sitting.EndedAt = ended.String
		} else {
			sitting.Open = true
		}
		out = append(out, sitting)
	}
	return out, rows.Err()
}

func loadHistoryHands(db *sql.DB) ([]FinishedHand, error) {
	rows, err := db.Query(`
		SELECT h.id, h.play_session_id, h.ended, h.went_out_player_id, h.dealer_player_id, h.finished_at,
			d.username, w.username
		FROM hands h
		JOIN players d ON d.id = h.dealer_player_id
		LEFT JOIN players w ON w.id = h.went_out_player_id
		ORDER BY h.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FinishedHand
	for rows.Next() {
		var hand FinishedHand
		var wentID sql.NullInt64
		var wentName sql.NullString
		if err := rows.Scan(
			&hand.ID, &hand.SessionID, &hand.Ended, &wentID, &hand.DealerID, &hand.FinishedAt,
			&hand.DealerName, &wentName,
		); err != nil {
			return nil, err
		}
		if wentID.Valid {
			hand.WentOutID = wentID.Int64
		}
		if wentName.Valid {
			hand.WentOutName = wentName.String
		}
		out = append(out, hand)
	}
	return out, rows.Err()
}

func loadHistoryScores(db *sql.DB) (map[int64][]ScoreEdit, error) {
	rows, err := db.Query(`
		SELECT hs.hand_id, hs.player_id, p.username, hs.laid_points, hs.deadwood, hs.net,
			hs.stock_draws, hs.discard_draws, hs.discard_cards, hs.playable_discards, hs.turns
		FROM hand_scores hs
		JOIN players p ON p.id = hs.player_id
		ORDER BY hs.hand_id, hs.player_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]ScoreEdit{}
	for rows.Next() {
		var handID int64
		var score ScoreEdit
		if err := rows.Scan(
			&handID, &score.PlayerID, &score.Username, &score.Laid, &score.Deadwood, &score.Net,
			&score.StockDraws, &score.DiscardDraws, &score.DiscardCards, &score.PlayableDiscards, &score.Turns,
		); err != nil {
			return nil, err
		}
		out[handID] = append(out[handID], score)
	}
	return out, rows.Err()
}

func orderedScores(seat0, seat1 int64, rows []ScoreEdit) ([2]ScoreEdit, error) {
	var out [2]ScoreEdit
	var n int
	for _, row := range rows {
		switch row.PlayerID {
		case seat0:
			out[0] = row
			n++
		case seat1:
			out[1] = row
			n++
		}
	}
	if n != 2 || out[0].PlayerID == 0 || out[1].PlayerID == 0 {
		return out, fmt.Errorf("hand scores")
	}
	return out, nil
}
