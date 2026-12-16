package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "time/tzdata"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

var centralTime = loadCentral()

func loadCentral() *time.Location {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		panic(err)
	}
	return loc
}

type adminPage struct {
	YouName string
	Players []store.Player
	Live    bool
	Last    *adminHand
	Error   string
	Note    string
}

type adminHand struct {
	ID          int64
	Finished    string
	Stalemate   bool
	WentOutName string
	DealerName  string
	Scores      []adminScore
}

type adminScore struct {
	PlayerID int64
	Username string
	Laid     int
	Deadwood int
	Net      int
}

type historyPage struct {
	YouName   string
	Lifetimes []historyTotal
	Sittings  []historySitting
	Matches   []historyMatch
	Admin     bool
	Seat0Name string
	Seat1Name string
	Error     string
}

type historyMatch struct {
	Name       string
	Started    string
	Ended      string
	Open       bool
	Note       string
	Seat0Name  string
	Seat1Name  string
	Seat0Total int
	Seat1Total int
	Rounds     []historyMatchRound
}

type historyMatchRound struct {
	Label       string
	WentOut     string
	Seat0Points int
	Seat1Points int
}

type historyTotal struct {
	Username string
	Total    int
}

type historySitting struct {
	ID         int64
	Started    string
	Ended      string
	Open       bool
	InPerson   bool
	Seat0Name  string
	Seat1Name  string
	Seat0Total int
	Seat1Total int
	Hands      []historyHand
}

type historyHand struct {
	Finished    string
	Stalemate   bool
	WentOutName string
	DealerName  string
	Scores      []historyScore
}

type historyScore struct {
	Username         string
	Laid             int
	Deadwood         int
	Net              int
	StockDraws       int
	DiscardDraws     int
	DiscardCards     int
	PlayableDiscards int
	Turns            int
	Crown            bool
}

func (s *Server) showAdmin(w http.ResponseWriter, r *http.Request) {
	player, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	s.writeAdmin(w, http.StatusOK, player, "", adminNote(r.URL.Query().Get("note")))
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	player, ok := s.requireAdmin(w, r)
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
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "Those passwords do not match.", "")
		return
	}
	unlock := s.lock()
	defer unlock()
	if _, err := auth.AddPlayer(s.db, r.PostForm.Get("username"), password); err != nil {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, setupMessage(err), "")
		return
	}
	http.Redirect(w, r, "/admin?note=created", http.StatusSeeOther)
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	player, ok := s.requireAdmin(w, r)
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
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "Those passwords do not match.", "")
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("player")), 10, 64)
	if err != nil || id <= 0 {
		unlock := s.lock()
		defer unlock()
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "That account was not found.", "")
		return
	}
	unlock := s.lock()
	defer unlock()
	if err := auth.SetPassword(s.db, id, password); err != nil {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, accountMessage(err), "")
		return
	}
	if err := auth.RevokePlayer(s.db, id); err != nil {
		s.fail(w, err)
		return
	}
	if id == player.ID {
		if err := s.startSession(w, player.ID); err != nil {
			s.fail(w, err)
			return
		}
	} else {
		s.hub.send(id, []byte(`{"refresh":true}`))
	}
	http.Redirect(w, r, "/admin?note=password", http.StatusSeeOther)
}

func (s *Server) renamePlayers(w http.ResponseWriter, r *http.Request) {
	player, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	unlock := s.lock()
	defer unlock()
	players, err := store.Players(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	names := make(map[int64]string, len(players))
	for _, p := range players {
		names[p.ID] = r.PostForm.Get(fmt.Sprintf("name-%d", p.ID))
	}
	if err := auth.RenamePlayers(s.db, names); err != nil {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, renameMessage(err), "")
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/admin?note=names", http.StatusSeeOther)
}

func (s *Server) resetHand(w http.ResponseWriter, r *http.Request) {
	player, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	unlock := s.lock()
	defer unlock()
	live, err := store.LiveExists(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !live {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "No hand is on the table.", "")
		return
	}
	if r.PostForm.Get("confirm") != "yes" {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "Check the box to throw this hand away.", "")
		return
	}
	if err := store.ClearLive(s.db); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.reconcileTable(); err != nil {
		s.fail(w, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/admin?note=reset", http.StatusSeeOther)
}

func (s *Server) saveLastHand(w http.ResponseWriter, r *http.Request) {
	player, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	unlock := s.lock()
	defer unlock()
	handID, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("hand")), 10, 64)
	if err != nil {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "Those scores were not saved.", "")
		return
	}
	latest, found, err := store.LatestHand(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !found {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "No finished hand to edit.", "")
		return
	}
	if latest.ID != handID {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, "That hand is no longer the latest.", "")
		return
	}
	var scores [2]store.ScoreRow
	for i, score := range latest.Scores {
		laid, err := parsePoints(r.PostForm.Get(fmt.Sprintf("laid-%d", score.PlayerID)))
		if err != nil {
			s.writeAdmin(w, http.StatusUnprocessableEntity, player, scoreRejected, "")
			return
		}
		dead, err := parsePoints(r.PostForm.Get(fmt.Sprintf("dead-%d", score.PlayerID)))
		if err != nil {
			s.writeAdmin(w, http.StatusUnprocessableEntity, player, scoreRejected, "")
			return
		}
		scores[i] = store.ScoreRow{
			PlayerID: score.PlayerID,
			Laid:     laid,
			Deadwood: dead,
			Net:      laid - dead,
		}
	}
	if err := store.UpdateLatestScores(s.db, handID, scores); err != nil {
		s.writeAdmin(w, http.StatusUnprocessableEntity, player, scoreMessage(err), "")
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/admin?note=scores", http.StatusSeeOther)
}

func (s *Server) showHistory(w http.ResponseWriter, r *http.Request) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	s.writeHistory(w, http.StatusOK, player, "")
}

func (s *Server) importHistory(w http.ResponseWriter, r *http.Request) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	unlock := s.lock()
	defer unlock()
	when, nets, msg := readInPersonForm(r)
	if msg != "" {
		s.writeHistory(w, http.StatusUnprocessableEntity, player, msg)
		return
	}
	players, err := store.Players(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	// In-person House Rummy stays with the two accounts created at setup.
	if len(players) < 2 {
		s.writeHistory(w, http.StatusUnprocessableEntity, player, "That sitting was not saved.")
		return
	}
	if _, err := store.ImportInPerson(s.db, players[0].ID, players[1].ID, when, nets); err != nil {
		s.writeHistory(w, http.StatusUnprocessableEntity, player, "That sitting was not saved.")
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/history", http.StatusSeeOther)
}

func (s *Server) removeHistory(w http.ResponseWriter, r *http.Request) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	unlock := s.lock()
	defer unlock()
	id, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("sitting")), 10, 64)
	if err != nil {
		s.writeHistory(w, http.StatusUnprocessableEntity, player, "That sitting could not be removed.")
		return
	}
	if err := store.RemoveInPerson(s.db, id); err != nil {
		s.writeHistory(w, http.StatusUnprocessableEntity, player, "That sitting could not be removed.")
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/history", http.StatusSeeOther)
}

func readInPersonForm(r *http.Request) (time.Time, [][2]int, string) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(r.PostForm.Get("date")))
	if err != nil {
		return time.Time{}, nil, "Enter a date."
	}
	when := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 12, 0, 0, 0, centralTime)
	left := r.PostForm["score0"]
	right := r.PostForm["score1"]
	if len(left) == 0 || len(right) == 0 {
		return time.Time{}, nil, "Add at least one hand."
	}
	if len(left) != len(right) {
		return time.Time{}, nil, "Enter a score for each player on every hand."
	}
	nets := make([][2]int, len(left))
	for i := range left {
		a, err := strconv.Atoi(strings.TrimSpace(left[i]))
		if err != nil {
			return time.Time{}, nil, "Enter a score for each player on every hand."
		}
		b, err := strconv.Atoi(strings.TrimSpace(right[i]))
		if err != nil {
			return time.Time{}, nil, "Enter a score for each player on every hand."
		}
		nets[i] = [2]int{a, b}
	}
	return when, nets, ""
}

func (s *Server) writeAdmin(w http.ResponseWriter, status int, player auth.Player, errMsg, note string) {
	players, err := store.Players(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	live, err := store.LiveExists(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	page := adminPage{
		YouName: player.Username,
		Players: players,
		Live:    live,
		Error:   errMsg,
		Note:    note,
	}
	latest, found, err := store.LatestHand(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if found {
		hand := adminHand{
			ID:          latest.ID,
			Finished:    formatWhen(latest.FinishedAt),
			Stalemate:   latest.Ended == "stalemate",
			WentOutName: latest.WentOutName,
			DealerName:  latest.DealerName,
		}
		for _, score := range latest.Scores {
			hand.Scores = append(hand.Scores, adminScore{
				PlayerID: score.PlayerID,
				Username: score.Username,
				Laid:     score.Laid,
				Deadwood: score.Deadwood,
				Net:      score.Net,
			})
		}
		page.Last = &hand
	}
	s.render(w, status, s.admin, page)
}

func (s *Server) writeHistory(w http.ResponseWriter, status int, player auth.Player, errMsg string) {
	players, err := store.Players(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	_, lifetime, err := store.Nets(s.db, 0)
	if err != nil {
		s.fail(w, err)
		return
	}
	sittings, err := store.History(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	matches, err := store.RoundHistory(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	page := historyPage{YouName: player.Username, Admin: isAdmin(player), Error: errMsg}
	if len(players) >= 2 {
		page.Seat0Name = players[0].Username
		page.Seat1Name = players[1].Username
	}
	for _, p := range players {
		page.Lifetimes = append(page.Lifetimes, historyTotal{Username: p.Username, Total: lifetime[p.ID]})
	}
	for _, sitting := range sittings {
		started := formatWhen(sitting.StartedAt)
		if sitting.InPerson {
			started = formatDay(sitting.StartedAt)
		}
		view := historySitting{
			ID:         sitting.ID,
			Started:    started,
			Ended:      formatWhen(sitting.EndedAt),
			Open:       sitting.Open,
			InPerson:   sitting.InPerson,
			Seat0Name:  sitting.Seat0Name,
			Seat1Name:  sitting.Seat1Name,
			Seat0Total: sitting.Seat0Total,
			Seat1Total: sitting.Seat1Total,
		}
		for _, hand := range sitting.Hands {
			item := historyHand{
				Finished:    formatWhen(hand.FinishedAt),
				Stalemate:   hand.Ended == "stalemate",
				WentOutName: hand.WentOutName,
				DealerName:  hand.DealerName,
			}
			for _, score := range hand.Scores {
				item.Scores = append(item.Scores, historyScore{
					Username:         score.Username,
					Laid:             score.Laid,
					Deadwood:         score.Deadwood,
					Net:              score.Net,
					StockDraws:       score.StockDraws,
					DiscardDraws:     score.DiscardDraws,
					DiscardCards:     score.DiscardCards,
					PlayableDiscards: score.PlayableDiscards,
					Turns:            score.Turns,
				})
			}
			if len(item.Scores) == 2 {
				if item.Scores[0].Net > item.Scores[1].Net {
					item.Scores[0].Crown = true
				} else if item.Scores[1].Net > item.Scores[0].Net {
					item.Scores[1].Crown = true
				}
			}
			view.Hands = append(view.Hands, item)
		}
		page.Sittings = append(page.Sittings, view)
	}
	for _, match := range matches {
		item := historyMatch{
			Name:       matchTitle(match.GameKey),
			Started:    formatWhen(match.StartedAt),
			Ended:      formatWhen(match.EndedAt),
			Open:       match.Open,
			Note:       matchNote(match),
			Seat0Name:  match.Seat0Name,
			Seat1Name:  match.Seat1Name,
			Seat0Total: match.Seat0Total,
			Seat1Total: match.Seat1Total,
		}
		for _, round := range match.Rounds {
			label := "Round " + strconv.Itoa(round.RoundNo)
			item.Rounds = append(item.Rounds, historyMatchRound{
				Label:       label,
				WentOut:     round.WentOutName,
				Seat0Points: round.Scores[0].Points,
				Seat1Points: round.Scores[1].Points,
			})
		}
		page.Matches = append(page.Matches, item)
	}
	s.render(w, status, s.history, page)
}

func matchTitle(key string) string {
	switch key {
	case "five_crowns":
		return "Five Crowns"
	case "phase_10":
		return "Phase 10"
	default:
		return key
	}
}

func matchNote(match store.MatchHistory) string {
	if !match.State.Done {
		if match.State.Replay {
			return "Replaying phase 10."
		}
		return ""
	}
	if match.State.Tie || match.State.Winner == nil {
		return "Tie."
	}
	if *match.State.Winner == 1 {
		return match.Seat1Name + " won."
	}
	return match.Seat0Name + " won."
}

// adminUsername is the only account that can open Admin.
// History stays available to both players.
const adminUsername = "Brayden"

func isAdmin(player auth.Player) bool {
	return player.Username == adminUsername
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (auth.Player, bool) {
	player, ok := s.signedIn(w, r)
	if !ok {
		return auth.Player{}, false
	}
	if !isAdmin(player) {
		http.Error(w, "That page is not available.", http.StatusForbidden)
		return auth.Player{}, false
	}
	return player, true
}

func (s *Server) signedIn(w http.ResponseWriter, r *http.Request) (auth.Player, bool) {
	player, err := auth.PlayerFromRequest(r, s.db)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return auth.Player{}, false
	}
	open, err := auth.SetupOpen(s.db)
	if err != nil {
		s.fail(w, err)
		return auth.Player{}, false
	}
	if open {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return auth.Player{}, false
	}
	return player, true
}

func adminNote(code string) string {
	switch code {
	case "names":
		return "Usernames saved."
	case "created":
		return "Account created. They can log in with that username and password."
	case "password":
		return "Password reset. Other sign-ins for that account were ended."
	case "reset":
		return "The hand on the table was thrown away."
	case "scores":
		return "The last hand's scores were saved."
	default:
		return ""
	}
}

func accountMessage(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	switch {
	case strings.Contains(text, "password"), strings.Contains(text, "username"), strings.Contains(text, "account"):
		return text
	default:
		return "That password was not saved."
	}
}

func renameMessage(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	if strings.Contains(text, "username") {
		return text
	}
	return "Could not save those usernames."
}

const scoreRejected = "Laid points and deadwood must be zero or more."

func scoreMessage(err error) string {
	switch {
	case errors.Is(err, store.ErrStaleHand):
		return "That hand is no longer the latest."
	case errors.Is(err, store.ErrScore):
		return scoreRejected
	case errors.Is(err, store.ErrNoFinishedHand):
		return "No finished hand to edit."
	default:
		return "Those scores were not saved."
	}
}

func parsePoints(raw string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return 0, store.ErrScore
	}
	return n, nil
}

func formatWhen(raw string) string {
	parsed, ok := parseStoredTime(raw)
	if !ok {
		return raw
	}
	return parsed.In(centralTime).Format("2 Jan 2006, 3:04 PM MST")
}

func formatDay(raw string) string {
	parsed, ok := parseStoredTime(raw)
	if !ok {
		return raw
	}
	return parsed.In(centralTime).Format("2 Jan 2006")
}

func parseStoredTime(raw string) (time.Time, bool) {
	if raw == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}
