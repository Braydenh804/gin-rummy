// Package auth creates the two player accounts and their login sessions.
// A login session is the cookie that proves which player a browser is.
// A play session is a sitting of hands and is not created here.
package auth

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	// CookieName is the login session cookie.
	CookieName = "session"

	// sessionMaxAge is how long a login session stays valid.
	sessionMaxAge = 30 * 24 * 60 * 60
)

var (
	errUsernameEmpty  = errors.New("username is empty")
	errUsernameLong   = errors.New("username is longer than 32 bytes")
	errPasswordShort  = errors.New("password is shorter than 8 bytes")
	errUsernameTaken  = errors.New("username is already taken")
	errSetupClosed    = errors.New("setup is closed")
	errAuthFailed     = errors.New("invalid username or password")
	errSecretMissing  = errors.New("SESSION_SECRET is empty")
	errUnknownSession = errors.New("unknown session")
	errSessionExpired = errors.New("session expired")
)

// Player is one of the two accounts created during first-run setup.
type Player struct {
	ID       int64
	Username string
}

// SetupOpen reports whether first-run setup can still create a player.
// It is true while fewer than two players exist.
func SetupOpen(db *sql.DB) (bool, error) {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM players`).Scan(&n); err != nil {
		return false, err
	}
	return n < 2, nil
}

// CreatePlayer trims the username, stores an argon2id hash, and inserts the account.
// The third player is refused. Passwords shorter than 8 bytes are refused.
func CreatePlayer(db *sql.DB, username, password string) (Player, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return Player{}, errUsernameEmpty
	}
	if len(username) > 32 {
		return Player{}, errUsernameLong
	}
	if len(password) < 8 {
		return Player{}, errPasswordShort
	}

	open, err := SetupOpen(db)
	if err != nil {
		return Player{}, err
	}
	if !open {
		return Player{}, errSetupClosed
	}

	hash, err := hashPassword(password)
	if err != nil {
		return Player{}, err
	}
	res, err := db.Exec(
		`INSERT INTO players (username, password_hash, created_at) VALUES (?, ?, ?)`,
		username, hash, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		if strings.Contains(err.Error(), "only two players") {
			return Player{}, errSetupClosed
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return Player{}, errUsernameTaken
		}
		return Player{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Player{}, err
	}
	return Player{ID: id, Username: username}, nil
}

// Authenticate checks the username and password.
// A missing account and a wrong password return the same error.
func Authenticate(db *sql.DB, username, password string) (Player, error) {
	username = strings.TrimSpace(username)
	var player Player
	var hash string
	err := db.QueryRow(
		`SELECT id, username, password_hash FROM players WHERE username = ?`,
		username,
	).Scan(&player.ID, &player.Username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, errAuthFailed
	}
	if err != nil {
		return Player{}, err
	}
	if err := verifyPassword(password, hash); err != nil {
		return Player{}, errAuthFailed
	}
	return player, nil
}

// RenamePlayers sets each account's username. Passwords stay as they are.
// Names are trimmed. An empty name, a name longer than 32 bytes, and a duplicate are refused.
func RenamePlayers(db *sql.DB, names map[int64]string) error {
	if len(names) == 0 {
		return errUsernameEmpty
	}
	cleaned := make(map[int64]string, len(names))
	used := make(map[string]struct{}, len(names))
	for id, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			return errUsernameEmpty
		}
		if len(name) > 32 {
			return errUsernameLong
		}
		if _, ok := used[name]; ok {
			return errUsernameTaken
		}
		used[name] = struct{}{}
		cleaned[id] = name
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for id := range cleaned {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM players WHERE id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("player")
		}
		// A temporary name lets two accounts trade usernames in one transaction.
		if _, err := tx.Exec(
			`UPDATE players SET username = ? WHERE id = ?`,
			"\x00"+strconv.FormatInt(id, 10), id,
		); err != nil {
			return err
		}
	}
	for id, name := range cleaned {
		if _, err := tx.Exec(`UPDATE players SET username = ? WHERE id = ?`, name, id); err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return errUsernameTaken
			}
			return err
		}
	}
	return tx.Commit()
}
