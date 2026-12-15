package store

import (
	"database/sql"
	"encoding/json"
	"strings"
)

// Prefs is one player's table display. It does not change the rules.
// AutoSort is empty when new cards stay where the deal or the draw left them,
// or one of runs-high, runs-low, suits-high, and suits-low.
type Prefs struct {
	AceHigh       bool   `json:"aceHigh"`
	ShowAceButton bool   `json:"showAceButton"`
	ShowRunsHigh  bool   `json:"showRunsHigh"`
	ShowRunsLow   bool   `json:"showRunsLow"`
	ShowSuitsHigh bool   `json:"showSuitsHigh"`
	ShowSuitsLow  bool   `json:"showSuitsLow"`
	AutoSort      string `json:"autoSort"`
	RunsHighLeft  bool   `json:"runsHighLeft"`
	Sounds        bool   `json:"sounds"`
}

// DefaultPrefs is the table before a player saves settings.
// Every sort button is shown, aces stay low, and the aces button is hidden.
func DefaultPrefs() Prefs {
	return Prefs{
		ShowRunsHigh:  true,
		ShowRunsLow:   true,
		ShowSuitsHigh: true,
		ShowSuitsLow:  true,
		Sounds:        true,
	}
}

// LoadPrefs reads the player's saved settings. An empty value is the default.
func LoadPrefs(db *sql.DB, playerID int64) (Prefs, error) {
	var raw string
	if err := db.QueryRow(`SELECT prefs FROM players WHERE id = ?`, playerID).Scan(&raw); err != nil {
		return Prefs{}, err
	}
	if strings.TrimSpace(raw) == "" {
		return DefaultPrefs(), nil
	}
	prefs := DefaultPrefs()
	if err := json.Unmarshal([]byte(raw), &prefs); err != nil {
		return DefaultPrefs(), nil
	}
	return prefs, nil
}

// SavePrefs stores the player's settings.
func SavePrefs(db *sql.DB, playerID int64, prefs Prefs) error {
	body, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE players SET prefs = ? WHERE id = ?`, string(body), playerID)
	return err
}
