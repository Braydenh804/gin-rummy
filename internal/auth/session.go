package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"time"
)

// CreateSession stores HMAC-SHA256(SESSION_SECRET, rawToken) and returns the raw token.
// The raw token is the cookie value. It is not written to the database.
func CreateSession(db *sql.DB, playerID int64) (string, error) {
	sum, rawToken, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	_, err = db.Exec(
		`INSERT INTO login_sessions (player_id, token_hash, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		playerID,
		sum,
		now.Format(time.RFC3339),
		now.Add(sessionMaxAge*time.Second).Format(time.RFC3339),
	)
	if err != nil {
		return "", err
	}
	return rawToken, nil
}

// PlayerFromToken returns the player for a login session token.
// An unknown token and an expired token are errors.
func PlayerFromToken(db *sql.DB, rawToken string) (Player, error) {
	sum, err := hashToken(rawToken)
	if err != nil {
		return Player{}, err
	}
	var player Player
	var expiresAt string
	err = db.QueryRow(`
		SELECT players.id, players.username, login_sessions.expires_at
		FROM login_sessions
		JOIN players ON players.id = login_sessions.player_id
		WHERE login_sessions.token_hash = ?`, sum,
	).Scan(&player.ID, &player.Username, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, errUnknownSession
	}
	if err != nil {
		return Player{}, err
	}
	expires, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return Player{}, err
	}
	if !time.Now().Before(expires) {
		return Player{}, errSessionExpired
	}
	return player, nil
}

// PlayerFromRequest reads the login session cookie and resolves that player.
func PlayerFromRequest(r *http.Request, db *sql.DB) (Player, error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return Player{}, err
	}
	return PlayerFromToken(db, cookie.Value)
}

// Revoke deletes the login session for the raw token.
func Revoke(db *sql.DB, rawToken string) error {
	sum, err := hashToken(rawToken)
	if err != nil {
		return err
	}
	_, err = db.Exec(`DELETE FROM login_sessions WHERE token_hash = ?`, sum)
	return err
}

// RevokePlayer deletes every login session for that account.
func RevokePlayer(db *sql.DB, playerID int64) error {
	_, err := db.Exec(`DELETE FROM login_sessions WHERE player_id = ?`, playerID)
	return err
}

// SessionCookie is the login session cookie for the raw token.
func SessionCookie(rawToken string) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    rawToken,
		Path:     "/",
		MaxAge:   sessionMaxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// ClearCookie removes the login session cookie.
func ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

func newToken() (sum, rawToken string, err error) {
	if os.Getenv("SESSION_SECRET") == "" {
		return "", "", errSecretMissing
	}
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	sum, err = hashToken(rawToken)
	if err != nil {
		return "", "", err
	}
	return sum, rawToken, nil
}

func hashToken(rawToken string) (string, error) {
	secret := os.Getenv("SESSION_SECRET")
	if secret == "" {
		return "", errSecretMissing
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(rawToken))
	return hex.EncodeToString(mac.Sum(nil)), nil
}
