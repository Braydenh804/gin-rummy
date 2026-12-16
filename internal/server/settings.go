package server

import (
	"fmt"
	"net/http"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/game"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

type settingsPage struct {
	YouName string
	Admin   bool
	store.Prefs
	Note  string
	Error string
}

func (s *Server) showSettings(w http.ResponseWriter, r *http.Request) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	s.writeSettings(w, http.StatusOK, player, r.URL.Query().Get("note"), "")
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	prefs, err := prefsFromForm(r)
	if err != nil {
		unlock := s.lock()
		defer unlock()
		s.writeSettings(w, http.StatusUnprocessableEntity, player, "", "Those settings were not saved.")
		return
	}
	unlock := s.lock()
	defer unlock()
	if err := store.SavePrefs(s.db, player.ID, prefs); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/settings?note=saved", http.StatusSeeOther)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	password := r.PostForm.Get("password")
	if password != r.PostForm.Get("confirm") {
		unlock := s.lock()
		defer unlock()
		s.writeSettings(w, http.StatusUnprocessableEntity, player, "", "Those passwords do not match.")
		return
	}
	unlock := s.lock()
	defer unlock()
	if err := auth.ChangePassword(s.db, player.ID, r.PostForm.Get("current"), password); err != nil {
		s.writeSettings(w, http.StatusUnprocessableEntity, player, "", accountMessage(err))
		return
	}
	if err := auth.RevokePlayer(s.db, player.ID); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.startSession(w, player.ID); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/settings?note=password", http.StatusSeeOther)
}

func (s *Server) toggleAce(w http.ResponseWriter, r *http.Request) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	prefs, err := store.LoadPrefs(s.db, player.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	prefs.AceHigh = !prefs.AceHigh
	if err := store.SavePrefs(s.db, player.ID, prefs); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	sitting, snap, ok := s.live(w)
	if !ok {
		return
	}
	seat, seated := seatOf(sitting, player.ID)
	if !seated {
		http.Error(w, "Log in.", http.StatusForbidden)
		return
	}
	if err := game.Undo(&snap, seat); err != nil {
		stored, ok := s.reload(w)
		if !ok {
			return
		}
		s.writeTable(w, http.StatusUnprocessableEntity, player, sitting, stored, "That move isn't legal.")
		return
	}
	if err := s.sortSeat(&snap, player.ID, seat); err != nil {
		s.fail(w, err)
		return
	}
	if err := snap.Validate(); err != nil {
		s.fail(w, err)
		return
	}
	if err := saveSnap(s.db, sitting.ID, snap); err != nil {
		s.fail(w, err)
		return
	}
	s.broadcast(sitting)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) writeSettings(w http.ResponseWriter, status int, player auth.Player, note, errMsg string) {
	prefs, err := store.LoadPrefs(s.db, player.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	switch note {
	case "saved":
		note = "Settings saved."
	case "password":
		note = "Password changed."
	default:
		note = ""
	}
	s.render(w, status, s.settings, settingsPage{
		YouName: player.Username,
		Admin:   isAdmin(player),
		Prefs:   prefs,
		Note:    note,
		Error:   errMsg,
	})
}

func (s *Server) sortSeats(snap *game.Snapshot, sitting store.Sitting) error {
	for _, seat := range []game.Seat{game.Seat0, game.Seat1} {
		if err := s.sortSeat(snap, playerID(sitting, seat), seat); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) sortTurn(snap *game.Snapshot) error {
	sitting, ok, err := store.OpenSitting(s.db)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("sort: no sitting")
	}
	return s.sortSeat(snap, playerID(sitting, snap.Turn), snap.Turn)
}

func (s *Server) sortSeat(snap *game.Snapshot, playerID int64, seat game.Seat) error {
	prefs, err := store.LoadPrefs(s.db, playerID)
	if err != nil || prefs.AutoSort == "" {
		return err
	}
	next, err := sortedHand(snap.Hands[seat], prefs.AutoSort, prefs.AceHigh)
	if err != nil {
		return err
	}
	return game.Arrange(snap, seat, next)
}

func (s *Server) rememberSort(playerID int64, mode, aces string) error {
	switch mode {
	case "runs-high", "runs-low", "suits-high", "suits-low":
	default:
		return nil
	}
	prefs, err := store.LoadPrefs(s.db, playerID)
	if err != nil {
		return err
	}
	prefs.AutoSort = mode
	switch aces {
	case "high":
		prefs.AceHigh = true
	case "low":
		prefs.AceHigh = false
	}
	return store.SavePrefs(s.db, playerID, prefs)
}

func prefsFromForm(r *http.Request) (store.Prefs, error) {
	auto := r.PostForm.Get("auto")
	if auto == "keep" {
		auto = ""
	}
	switch auto {
	case "", "runs-high", "runs-low", "suits-high", "suits-low":
	default:
		return store.Prefs{}, fmt.Errorf("settings")
	}
	ace := r.PostForm.Get("ace")
	if ace != "high" && ace != "low" {
		return store.Prefs{}, fmt.Errorf("settings")
	}
	return store.Prefs{
		AceHigh:       ace == "high",
		ShowAceButton: r.PostForm.Get("show-ace") == "yes",
		ShowRunsHigh:  r.PostForm.Get("show-runs-high") == "yes",
		ShowRunsLow:   r.PostForm.Get("show-runs-low") == "yes",
		ShowSuitsHigh: r.PostForm.Get("show-suits-high") == "yes",
		ShowSuitsLow:  r.PostForm.Get("show-suits-low") == "yes",
		AutoSort:      auto,
		RunsHighLeft:  r.PostForm.Get("runs-high-left") == "yes",
		Sounds:        r.PostForm.Get("sounds") == "yes",
	}, nil
}

func sortedHand(hand []game.Card, mode string, aceHigh bool) ([]game.Card, error) {
	switch mode {
	case "runs-high":
		return game.SortRuns(hand, true, aceHigh), nil
	case "runs-low":
		return game.SortRuns(hand, false, aceHigh), nil
	case "suits-high":
		return game.SortSuits(hand, true, aceHigh), nil
	case "suits-low":
		return game.SortSuits(hand, false, aceHigh), nil
	default:
		return nil, fmt.Errorf("sort")
	}
}
