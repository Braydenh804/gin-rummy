package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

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
	Admin     bool
}

type historyTotal struct {
	Username string
	Total    int
}

type historySitting struct {
	Started    string
	Ended      string
	Open       bool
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
	s.writeHistory(w, player)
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

func (s *Server) writeHistory(w http.ResponseWriter, player auth.Player) {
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
	page := historyPage{YouName: player.Username, Admin: isAdmin(player)}
	for _, p := range players {
		page.Lifetimes = append(page.Lifetimes, historyTotal{Username: p.Username, Total: lifetime[p.ID]})
	}
	for _, sitting := range sittings {
		view := historySitting{
			Started:    formatWhen(sitting.StartedAt),
			Ended:      formatWhen(sitting.EndedAt),
			Open:       sitting.Open,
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
	s.render(w, http.StatusOK, s.history, page)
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
	case "reset":
		return "The hand on the table was thrown away."
	case "scores":
		return "The last hand's scores were saved."
	default:
		return ""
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
	if raw == "" {
		return ""
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return parsed.UTC().Format("2 Jan 2006, 15:04 UTC")
}
