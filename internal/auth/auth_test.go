package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Braydenh804/gin-rummy/internal/store"
)

func TestAccounts(t *testing.T) {
	t.Setenv("SESSION_SECRET", "test-session-secret")
	db := openAuthDB(t)

	t.Run("rejects empty long and short credentials", func(t *testing.T) {
		assertCreateErr(t, db, "", "long-enough", "username is empty")
		assertCreateErr(t, db, " \t ", "long-enough", "username is empty")
		assertCreateErr(t, db, strings.Repeat("x", 33), "long-enough", "longer than 32")
		assertCreateErr(t, db, "ada", "1234567", "shorter than 8")
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM players`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("players %d", n)
		}
	})

	var ada, bea Player
	t.Run("setup closes after two players", func(t *testing.T) {
		open, err := SetupOpen(db)
		if err != nil || !open {
			t.Fatalf("setup open %v %v", open, err)
		}
		ada, err = CreatePlayer(db, "  "+strings.Repeat("a", 32)+"  ", "ada-password")
		if err != nil {
			t.Fatal(err)
		}
		if ada.Username != strings.Repeat("a", 32) {
			t.Fatalf("username %q", ada.Username)
		}
		open, err = SetupOpen(db)
		if err != nil || !open {
			t.Fatalf("setup still open after one player: %v %v", open, err)
		}
		bea, err = CreatePlayer(db, "bea", "12345678")
		if err != nil {
			t.Fatal(err)
		}
		open, err = SetupOpen(db)
		if err != nil || open {
			t.Fatalf("setup closed %v %v", open, err)
		}
		_, err = CreatePlayer(db, "cy", "long-enough-password")
		if err == nil || !strings.Contains(err.Error(), "setup is closed") {
			t.Fatalf("third player: %v", err)
		}
		cy, err := AddPlayer(db, "  cy  ", "long-enough-password")
		if err != nil || cy.Username != "cy" {
			t.Fatalf("add player %+v %v", cy, err)
		}
		if _, err := AddPlayer(db, "cy", "another-password"); err == nil || !strings.Contains(err.Error(), "already taken") {
			t.Fatalf("duplicate add: %v", err)
		}
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM players`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 3 {
			t.Fatalf("players %d", n)
		}
	})
	if ada.ID == 0 || bea.ID == 0 {
		t.Fatal("players were not created")
	}

	t.Run("passwords are argon2id", func(t *testing.T) {
		var hash string
		if err := db.QueryRow(`SELECT password_hash FROM players WHERE id = ?`, ada.ID).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=1,p=1$") {
			t.Fatalf("password hash %q", hash)
		}
		if strings.Contains(hash, "ada-password") {
			t.Fatal("password stored in the hash")
		}
		got, err := Authenticate(db, "  "+ada.Username+"  ", "ada-password")
		if err != nil || got.ID != ada.ID || got.Username != ada.Username {
			t.Fatalf("authenticate %+v %v", got, err)
		}
		got, err = Authenticate(db, "bea", "12345678")
		if err != nil || got.ID != bea.ID {
			t.Fatalf("authenticate %+v %v", got, err)
		}
	})

	t.Run("wrong password fails", func(t *testing.T) {
		got, wrongPass := Authenticate(db, ada.Username, "not-the-password")
		if wrongPass == nil || got.ID != 0 || got.Username != "" {
			t.Fatal("wrong password returned a player")
		}
		got, wrongUser := Authenticate(db, "nobody", "not-the-password")
		if wrongUser == nil || got.ID != 0 {
			t.Fatal("missing player returned a player")
		}
		if wrongPass.Error() != wrongUser.Error() {
			t.Fatalf("errors differ: %v vs %v", wrongPass, wrongUser)
		}
		_, err := Authenticate(db, ada.Username, "short")
		if err == nil || err.Error() != wrongPass.Error() {
			t.Fatalf("short password: %v", err)
		}
		_, err = Authenticate(db, ada.Username, "12345678")
		if err == nil || err.Error() != wrongPass.Error() {
			t.Fatal("other player's password was accepted")
		}
	})

	var tokenA, tokenB string
	t.Run("raw token is not stored", func(t *testing.T) {
		var err error
		tokenA, err = CreateSession(db, ada.ID)
		if err != nil {
			t.Fatal(err)
		}
		tokenB, err = CreateSession(db, bea.ID)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := base64.RawURLEncoding.DecodeString(tokenA)
		if err != nil || len(raw) != 32 {
			t.Fatal("token is not 32 bytes of raw url base64")
		}
		assertTokenStoredAsHMAC(t, db, tokenA)
		assertTokenStoredAsHMAC(t, db, tokenB)
	})
	if tokenA == "" || tokenB == "" {
		t.Fatal("sessions were not created")
	}

	t.Run("token resolves only to that player", func(t *testing.T) {
		got, err := PlayerFromToken(db, tokenA)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != ada.ID || got.Username != ada.Username || got.ID == bea.ID {
			t.Fatalf("token A resolved to %+v", got)
		}
		got, err = PlayerFromToken(db, tokenB)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != bea.ID || got.Username != bea.Username || got.ID == ada.ID {
			t.Fatalf("token B resolved to %+v", got)
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(SessionCookie(tokenA))
		got, err = PlayerFromRequest(req, db)
		if err != nil || got.ID != ada.ID || got.Username != ada.Username {
			t.Fatalf("request %+v %v", got, err)
		}
		missing := httptest.NewRequest(http.MethodGet, "/", nil)
		if _, err := PlayerFromRequest(missing, db); err == nil {
			t.Fatal("missing cookie was accepted")
		}
	})

	t.Run("revoke makes the token unusable", func(t *testing.T) {
		if err := Revoke(db, tokenA); err != nil {
			t.Fatal(err)
		}
		if _, err := PlayerFromToken(db, tokenA); err == nil {
			t.Fatal("revoked token was accepted")
		}
		got, err := PlayerFromToken(db, tokenB)
		if err != nil || got.ID != bea.ID {
			t.Fatalf("other token %+v %v", got, err)
		}
	})

	t.Run("expired token is rejected", func(t *testing.T) {
		past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
		res, err := db.Exec(
			`UPDATE login_sessions SET expires_at = ? WHERE token_hash = ?`,
			past, hmacHex(t, tokenB),
		)
		if err != nil {
			t.Fatal(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("updated %d", n)
		}
		_, err = PlayerFromToken(db, tokenB)
		if err == nil || !strings.Contains(err.Error(), "expired") {
			t.Fatalf("expired token: %v", err)
		}
	})

	t.Run("unknown token is rejected", func(t *testing.T) {
		if _, err := PlayerFromToken(db, "not-a-real-token"); err == nil {
			t.Fatal("unknown token was accepted")
		}
	})
}

func TestPasswords(t *testing.T) {
	t.Setenv("SESSION_SECRET", "test-session-secret")
	db := openAuthDB(t)
	ada, err := CreatePlayer(db, "ada", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreatePlayer(db, "bea", "password2"); err != nil {
		t.Fatal(err)
	}
	cy, err := AddPlayer(db, "cy", "password3x")
	if err != nil {
		t.Fatal(err)
	}

	if err := SetPassword(db, cy.ID, "short"); err == nil || !strings.Contains(err.Error(), "shorter than 8") {
		t.Fatalf("short reset: %v", err)
	}
	if err := SetPassword(db, 999, "long-enough"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing account: %v", err)
	}
	if _, err := Authenticate(db, "cy", "password3x"); err != nil {
		t.Fatal(err)
	}
	if err := SetPassword(db, cy.ID, "reset-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := Authenticate(db, "cy", "password3x"); err == nil {
		t.Fatal("old password still worked")
	}
	if got, err := Authenticate(db, "cy", "reset-password"); err != nil || got.ID != cy.ID {
		t.Fatalf("reset login %+v %v", got, err)
	}

	token, err := CreateSession(db, cy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := RevokePlayer(db, cy.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := PlayerFromToken(db, token); err == nil {
		t.Fatal("revoked account session was accepted")
	}

	if err := ChangePassword(db, ada.ID, "wrong-pass", "brand-new-password"); err == nil || !strings.Contains(err.Error(), "current password") {
		t.Fatalf("wrong current: %v", err)
	}
	if _, err := Authenticate(db, "ada", "password1"); err != nil {
		t.Fatal("rejected change replaced the password")
	}
	if err := ChangePassword(db, ada.ID, "password1", "short"); err == nil || !strings.Contains(err.Error(), "shorter than 8") {
		t.Fatalf("short change: %v", err)
	}
	if err := ChangePassword(db, ada.ID, "password1", "brand-new-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := Authenticate(db, "ada", "password1"); err == nil {
		t.Fatal("old password still worked after a change")
	}
	if got, err := Authenticate(db, "ada", "brand-new-password"); err != nil || got.ID != ada.ID {
		t.Fatalf("changed login %+v %v", got, err)
	}
}

func TestRenamePlayers(t *testing.T) {
	t.Setenv("SESSION_SECRET", "test-session-secret")
	db := openAuthDB(t)
	ada, err := CreatePlayer(db, "ada", "password1")
	if err != nil {
		t.Fatal(err)
	}
	bea, err := CreatePlayer(db, "bea", "password2")
	if err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := db.QueryRow(`SELECT password_hash FROM players WHERE id = ?`, ada.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}

	if err := RenamePlayers(db, map[int64]string{}); err == nil || !strings.Contains(err.Error(), "username is empty") {
		t.Fatalf("empty map: %v", err)
	}
	if err := RenamePlayers(db, map[int64]string{ada.ID: "  ", bea.ID: "bea"}); err == nil || !strings.Contains(err.Error(), "username is empty") {
		t.Fatalf("blank name: %v", err)
	}
	if err := RenamePlayers(db, map[int64]string{ada.ID: strings.Repeat("n", 33), bea.ID: "bea"}); err == nil || !strings.Contains(err.Error(), "longer than 32") {
		t.Fatalf("long name: %v", err)
	}
	if err := RenamePlayers(db, map[int64]string{ada.ID: "bea", bea.ID: "bea"}); err == nil || !strings.Contains(err.Error(), "already taken") {
		t.Fatalf("duplicate: %v", err)
	}
	var unchanged string
	if err := db.QueryRow(`SELECT username FROM players WHERE id = ?`, ada.ID).Scan(&unchanged); err != nil {
		t.Fatal(err)
	}
	if unchanged != "ada" {
		t.Fatalf("rejected rename changed the name to %q", unchanged)
	}

	if err := RenamePlayers(db, map[int64]string{ada.ID: "bea", bea.ID: "ada"}); err != nil {
		t.Fatal(err)
	}
	var adaName, beaName, hashAfter string
	if err := db.QueryRow(`SELECT username, password_hash FROM players WHERE id = ?`, ada.ID).Scan(&adaName, &hashAfter); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT username FROM players WHERE id = ?`, bea.ID).Scan(&beaName); err != nil {
		t.Fatal(err)
	}
	if adaName != "bea" || beaName != "ada" {
		t.Fatalf("swap ada=%q bea=%q", adaName, beaName)
	}
	if hashAfter != hash {
		t.Fatal("rename changed the password hash")
	}
	player, err := Authenticate(db, "bea", "password1")
	if err != nil || player.ID != ada.ID {
		t.Fatalf("login after rename: %+v %v", player, err)
	}
}

func TestMissingSessionSecret(t *testing.T) {
	t.Setenv("SESSION_SECRET", "")
	db := openAuthDB(t)
	if _, err := CreateSession(db, 1); err == nil || !strings.Contains(err.Error(), "SESSION_SECRET") {
		t.Fatalf("CreateSession: %v", err)
	}
	if _, err := PlayerFromToken(db, "token"); err == nil || !strings.Contains(err.Error(), "SESSION_SECRET") {
		t.Fatalf("PlayerFromToken: %v", err)
	}
	if err := Revoke(db, "token"); err == nil || !strings.Contains(err.Error(), "SESSION_SECRET") {
		t.Fatalf("Revoke: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM login_sessions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("sessions %d", n)
	}
}

func TestSessionCookieFlags(t *testing.T) {
	cookie := SessionCookie("raw-token")
	if cookie.Name != CookieName || cookie.Value != "raw-token" || cookie.Path != "/" {
		t.Fatalf("cookie name=%s path=%s", cookie.Name, cookie.Path)
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("httpOnly=%v secure=%v sameSite=%v", cookie.HttpOnly, cookie.Secure, cookie.SameSite)
	}
	if cookie.MaxAge != 30*24*60*60 {
		t.Fatalf("maxAge %d", cookie.MaxAge)
	}

	cleared := ClearCookie()
	if cleared.Name != CookieName || cleared.Value != "" || cleared.Path != "/" || cleared.MaxAge != -1 {
		t.Fatalf("clear name=%s maxAge=%d", cleared.Name, cleared.MaxAge)
	}
	if !cleared.HttpOnly || !cleared.Secure || cleared.SameSite != http.SameSiteLaxMode {
		t.Fatalf("clear httpOnly=%v secure=%v sameSite=%v", cleared.HttpOnly, cleared.Secure, cleared.SameSite)
	}
}

func assertCreateErr(t *testing.T, db *sql.DB, username, password, want string) {
	t.Helper()
	_, err := CreatePlayer(db, username, password)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("username %q: %v", username, err)
	}
}

func assertTokenStoredAsHMAC(t *testing.T, db *sql.DB, rawToken string) {
	t.Helper()
	want := hmacHex(t, rawToken)
	var hash, createdAt, expiresAt string
	err := db.QueryRow(
		`SELECT token_hash, created_at, expires_at FROM login_sessions WHERE token_hash = ?`,
		want,
	).Scan(&hash, &createdAt, &expiresAt)
	if err != nil {
		t.Fatal("stored hash is not HMAC-SHA256 of the token")
	}
	if hash == rawToken || strings.Contains(hash, rawToken) || strings.Contains(createdAt, rawToken) || strings.Contains(expiresAt, rawToken) {
		t.Fatal("raw token is present in login_sessions")
	}
	created, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	expires, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(createdAt, "Z") || !strings.HasSuffix(expiresAt, "Z") {
		t.Fatal("timestamps are not UTC")
	}
	if expires.Sub(created) != 30*24*time.Hour {
		t.Fatalf("session lifetime %s", expires.Sub(created))
	}
	rows, err := db.Query(`SELECT token_hash, created_at, expires_at FROM login_sessions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var colHash, colCreated, colExpires string
		if err := rows.Scan(&colHash, &colCreated, &colExpires); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(colHash, rawToken) || strings.Contains(colCreated, rawToken) || strings.Contains(colExpires, rawToken) {
			t.Fatal("raw token is present in login_sessions")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func hmacHex(t *testing.T, rawToken string) string {
	t.Helper()
	mac := hmac.New(sha256.New, []byte(os.Getenv("SESSION_SECRET")))
	mac.Write([]byte(rawToken))
	return hex.EncodeToString(mac.Sum(nil))
}

func openAuthDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "game.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}
