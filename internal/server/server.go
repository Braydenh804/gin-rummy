package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/game"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

// Server is the game process: login, the table, and the moves.
type Server struct {
	db       *sql.DB
	web      string
	mux      *http.ServeMux
	mu       chan struct{}
	hub      *hub
	table    *template.Template
	login    *template.Template
	setup    *template.Template
	lobby    *template.Template
	wait     *template.Template
	admin    *template.Template
	history  *template.Template
	settings *template.Template
}

type tablePage struct {
	game.PublicView
	game.HandMarks
	store.Prefs
	Act      bool
	Error    string
	YouName  string
	ThemName string
	Admin    bool
	UndoKind string
}

type lobbyPage struct {
	YouName       string
	ThemName      string
	YourSession   int
	TheirSession  int
	YourLifetime  int
	TheirLifetime int
	HasSitting    bool
	Note          string
	Error         string
	Admin         bool
	Last          *roundHand
}

type roundHand struct {
	Stalemate   bool
	WentOutName string
	Scores      []roundScore
}

type roundScore struct {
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

type messagePage struct {
	YouName string
	Error   string
	Open    bool
}

// New loads the templates and the routes. webRoot holds the HTML, CSS, and JS.
func New(db *sql.DB, webRoot string) (*Server, error) {
	if os.Getenv("SESSION_SECRET") == "" {
		return nil, fmt.Errorf("SESSION_SECRET is required")
	}
	s := &Server{
		db:  db,
		web: webRoot,
		mux: http.NewServeMux(),
		mu:  make(chan struct{}, 1),
	}
	s.mu <- struct{}{}
	var err error
	if s.table, err = template.ParseFiles(filepath.Join(webRoot, "table.html")); err != nil {
		return nil, err
	}
	if s.login, err = template.ParseFiles(filepath.Join(webRoot, "login.html")); err != nil {
		return nil, err
	}
	if s.setup, err = template.ParseFiles(filepath.Join(webRoot, "setup.html")); err != nil {
		return nil, err
	}
	if s.lobby, err = template.ParseFiles(filepath.Join(webRoot, "lobby.html")); err != nil {
		return nil, err
	}
	if s.wait, err = template.ParseFiles(filepath.Join(webRoot, "waiting.html")); err != nil {
		return nil, err
	}
	if s.admin, err = template.ParseFiles(filepath.Join(webRoot, "admin.html")); err != nil {
		return nil, err
	}
	if s.history, err = template.ParseFiles(filepath.Join(webRoot, "history.html")); err != nil {
		return nil, err
	}
	if s.settings, err = template.ParseFiles(filepath.Join(webRoot, "settings.html")); err != nil {
		return nil, err
	}
	s.hub = newHub()
	s.routes()
	return s, nil
}

// Handler is the HTTP handler for the game.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	s.mux.HandleFunc("GET /{$}", s.home)
	s.mux.HandleFunc("GET /setup", s.showSetup)
	s.mux.HandleFunc("POST /setup", s.createPlayer)
	s.mux.HandleFunc("GET /login", s.showLogin)
	s.mux.HandleFunc("POST /login", s.loginPlayer)
	s.mux.HandleFunc("POST /logout", s.logout)
	s.mux.HandleFunc("POST /deal", s.deal)
	s.mux.HandleFunc("POST /sit/end", s.endSitting)
	s.mux.HandleFunc("GET /admin", s.showAdmin)
	s.mux.HandleFunc("POST /admin/usernames", s.renamePlayers)
	s.mux.HandleFunc("POST /admin/reset", s.resetHand)
	s.mux.HandleFunc("POST /admin/last-hand", s.saveLastHand)
	s.mux.HandleFunc("GET /history", s.showHistory)
	s.mux.HandleFunc("GET /settings", s.showSettings)
	s.mux.HandleFunc("POST /settings", s.saveSettings)
	s.mux.HandleFunc("POST /settings/ace", s.toggleAce)
	s.mux.HandleFunc("POST /draw", s.draw)
	s.mux.HandleFunc("POST /lay", s.lay)
	s.mux.HandleFunc("POST /discard", s.discard)
	s.mux.HandleFunc("POST /undo", s.undo)
	s.mux.HandleFunc("POST /arrange", s.arrange)
	s.mux.HandleFunc("GET /events", s.events)
	s.mux.HandleFunc("GET /table.css", s.asset("table.css"))
	s.mux.HandleFunc("GET /table.js", s.asset("table.js"))
	s.mux.HandleFunc("GET /refresh.js", s.asset("refresh.js"))
}

func (s *Server) asset(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, filepath.Join(s.web, name))
	}
}

func (s *Server) lock() func() {
	<-s.mu
	return func() { s.mu <- struct{}{} }
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	open, err := auth.SetupOpen(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	player, err := auth.PlayerFromRequest(r, s.db)
	if err != nil {
		if open {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if open {
		s.render(w, http.StatusOK, s.wait, messagePage{YouName: player.Username})
		return
	}
	unlock := s.lock()
	defer unlock()
	s.writeHome(w, player, "")
}

func (s *Server) writeHome(w http.ResponseWriter, player auth.Player, msg string) {
	sitting, ok, err := store.OpenSitting(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	_, raw, live, err := store.LoadLive(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if ok && live {
		var snap game.Snapshot
		if err := json.Unmarshal([]byte(raw), &snap); err != nil {
			s.fail(w, err)
			return
		}
		s.writeTable(w, http.StatusOK, player, sitting, snap, msg)
		return
	}
	s.writeLobby(w, http.StatusOK, player, sitting, ok, msg)
}

func (s *Server) showSetup(w http.ResponseWriter, r *http.Request) {
	open, err := auth.SetupOpen(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if player, err := auth.PlayerFromRequest(r, s.db); err == nil && open {
		s.render(w, http.StatusOK, s.wait, messagePage{YouName: player.Username})
		return
	}
	s.render(w, http.StatusOK, s.setup, messagePage{Open: open})
}

func (s *Server) createPlayer(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	player, err := auth.CreatePlayer(s.db, r.PostForm.Get("username"), r.PostForm.Get("password"))
	if err != nil {
		open, openErr := auth.SetupOpen(s.db)
		if openErr != nil {
			s.fail(w, openErr)
			return
		}
		s.render(w, http.StatusUnprocessableEntity, s.setup, messagePage{Open: open, Error: setupMessage(err)})
		return
	}
	if err := s.startSession(w, player.ID); err != nil {
		s.fail(w, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) showLogin(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, s.login, messagePage{})
}

func (s *Server) loginPlayer(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	player, err := auth.Authenticate(s.db, r.PostForm.Get("username"), r.PostForm.Get("password"))
	if err != nil {
		s.render(w, http.StatusUnauthorized, s.login, messagePage{Error: "Those credentials don't match."})
		return
	}
	if err := s.startSession(w, player.ID); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(auth.CookieName); err == nil {
		_ = auth.Revoke(s.db, cookie.Value)
	}
	http.SetCookie(w, auth.ClearCookie())
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) startSession(w http.ResponseWriter, playerID int64) error {
	token, err := auth.CreateSession(s.db, playerID)
	if err != nil {
		return err
	}
	http.SetCookie(w, auth.SessionCookie(token))
	return nil
}

func (s *Server) deal(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	open, err := auth.SetupOpen(s.db)
	if err != nil || open {
		s.writeLobby(w, http.StatusUnprocessableEntity, player, store.Sitting{}, false, "Both players need accounts before a hand can be dealt.")
		return
	}
	sitting, exists, err := store.OpenSitting(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !exists {
		players, err := store.Players(s.db)
		if err != nil || len(players) != 2 {
			s.fail(w, err)
			return
		}
		sitting, err = store.CreateSitting(s.db, players[0], players[1])
		if err != nil {
			s.fail(w, err)
			return
		}
	}
	if _, _, live, err := store.LoadLive(s.db); err != nil {
		s.fail(w, err)
		return
	} else if live {
		s.writeLobby(w, http.StatusConflict, player, sitting, true, "A hand is already on the table.")
		return
	}
	dealer, err := chooseDealer(s.db, sitting)
	if err != nil {
		s.fail(w, err)
		return
	}
	order, err := game.ShuffledDeck()
	if err != nil {
		s.fail(w, err)
		return
	}
	snap, err := game.StartHand(dealer, order)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.sortSeats(&snap, sitting); err != nil {
		s.fail(w, err)
		return
	}
	if err := saveSnap(s.db, sitting.ID, snap); err != nil {
		s.fail(w, err)
		return
	}
	log.Printf("dealt hand sitting=%d", sitting.ID)
	s.broadcast(sitting)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) endSitting(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	sitting, exists, err := store.OpenSitting(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !exists {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if _, _, live, err := store.LoadLive(s.db); err != nil {
		s.fail(w, err)
		return
	} else if live {
		s.writeLobby(w, http.StatusConflict, player, sitting, true, "Finish the hand before ending the sitting.")
		return
	}
	if err := store.EndSitting(s.db, sitting.ID); err != nil {
		s.fail(w, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) draw(w http.ResponseWriter, r *http.Request) {
	s.move(w, r, func(snap *game.Snapshot) (*game.HandResult, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		var (
			result *game.HandResult
			err    error
		)
		switch r.PostForm.Get("from") {
		case "stock":
			result, err = game.DrawStock(snap)
		case "top":
			result, err = game.DrawTop(snap)
		case "deep":
			var index int
			index, err = strconv.Atoi(r.PostForm.Get("index"))
			if err != nil {
				return nil, err
			}
			result, err = game.DrawDeep(snap, index)
		default:
			return nil, fmt.Errorf("draw")
		}
		if err != nil || result != nil {
			return result, err
		}
		if err := s.sortTurn(snap); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

func (s *Server) lay(w http.ResponseWriter, r *http.Request) {
	s.move(w, r, func(snap *game.Snapshot) (*game.HandResult, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		cards, err := parseCards(r.PostForm["card"])
		if err != nil {
			return nil, err
		}
		switch r.PostForm.Get("mode") {
		case "new":
			return game.LayNew(snap, cards)
		case "on":
			index, err := strconv.Atoi(r.PostForm.Get("meld"))
			if err != nil {
				return nil, err
			}
			return game.LayOn(snap, index, cards)
		default:
			return nil, fmt.Errorf("lay")
		}
	})
}

func (s *Server) discard(w http.ResponseWriter, r *http.Request) {
	s.move(w, r, func(snap *game.Snapshot) (*game.HandResult, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		cards, err := parseCards(r.PostForm["card"])
		if err != nil || len(cards) != 1 {
			return nil, fmt.Errorf("discard")
		}
		return game.Discard(snap, cards[0])
	})
}

func (s *Server) arrange(w http.ResponseWriter, r *http.Request) {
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
	if err := r.ParseForm(); err != nil {
		s.writeTable(w, http.StatusUnprocessableEntity, player, sitting, snap, "That move isn't legal.")
		return
	}
	next, err := arrangedHand(snap.Hands[seat], r)
	if err != nil || game.Arrange(&snap, seat, next) != nil {
		stored, ok := s.reload(w)
		if !ok {
			return
		}
		s.writeTable(w, http.StatusUnprocessableEntity, player, sitting, stored, "That move isn't legal.")
		return
	}
	if err := snap.Validate(); err != nil {
		log.Printf("refused to save an invalid hand sitting=%d", sitting.ID)
		s.fail(w, fmt.Errorf("invalid hand"))
		return
	}
	if err := saveSnap(s.db, sitting.ID, snap); err != nil {
		s.fail(w, err)
		return
	}
	log.Printf("arrange sitting=%d seat=%d", sitting.ID, seat)
	if err := s.rememberSort(player.ID, r.PostForm.Get("mode"), r.PostForm.Get("aces")); err != nil {
		s.fail(w, err)
		return
	}
	// A drag posts into a hidden frame so the table does not jump to the top.
	if r.Header.Get("Sec-Fetch-Dest") == "iframe" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func arrangedHand(hand []game.Card, r *http.Request) ([]game.Card, error) {
	aceHigh := r.PostForm.Get("aces") == "high"
	switch r.PostForm.Get("mode") {
	case "runs-high":
		return game.SortRuns(hand, true, aceHigh), nil
	case "runs-low":
		return game.SortRuns(hand, false, aceHigh), nil
	case "suits-high":
		return game.SortSuits(hand, true, aceHigh), nil
	case "suits-low":
		return game.SortSuits(hand, false, aceHigh), nil
	default:
		return parseCards(r.PostForm["card"])
	}
}

func (s *Server) move(w http.ResponseWriter, r *http.Request, fn func(*game.Snapshot) (*game.HandResult, error)) {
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
	if !seated || snap.Turn != seat {
		s.writeTable(w, http.StatusForbidden, player, sitting, snap, "It is not your turn.")
		return
	}
	result, err := fn(&snap)
	if err != nil {
		stored, ok := s.reload(w)
		if !ok {
			return
		}
		s.writeTable(w, http.StatusUnprocessableEntity, player, sitting, stored, "That move isn't legal.")
		return
	}
	if result != nil {
		if err := record(s.db, sitting, snap, *result); err != nil {
			s.fail(w, err)
			return
		}
		log.Printf("hand ended sitting=%d end=%s", sitting.ID, result.End)
		s.broadcast(sitting)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := snap.Validate(); err != nil {
		log.Printf("refused to save an invalid hand sitting=%d", sitting.ID)
		s.fail(w, fmt.Errorf("invalid hand"))
		return
	}
	if err := saveSnap(s.db, sitting.ID, snap); err != nil {
		s.fail(w, err)
		return
	}
	log.Printf("move sitting=%d seat=%d", sitting.ID, seat)
	s.broadcast(sitting)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) reload(w http.ResponseWriter) (game.Snapshot, bool) {
	_, raw, ok, err := store.LoadLive(s.db)
	if err != nil {
		s.fail(w, err)
		return game.Snapshot{}, false
	}
	if !ok {
		http.Error(w, "No hand is in progress.", http.StatusConflict)
		return game.Snapshot{}, false
	}
	var snap game.Snapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		s.fail(w, err)
		return game.Snapshot{}, false
	}
	return snap, true
}

func (s *Server) live(w http.ResponseWriter) (store.Sitting, game.Snapshot, bool) {
	sitting, exists, err := store.OpenSitting(s.db)
	if err != nil {
		s.fail(w, err)
		return store.Sitting{}, game.Snapshot{}, false
	}
	_, raw, ok, err := store.LoadLive(s.db)
	if err != nil {
		s.fail(w, err)
		return store.Sitting{}, game.Snapshot{}, false
	}
	if !exists || !ok {
		http.Error(w, "No hand is in progress.", http.StatusConflict)
		return store.Sitting{}, game.Snapshot{}, false
	}
	var snap game.Snapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		s.fail(w, err)
		return store.Sitting{}, game.Snapshot{}, false
	}
	return sitting, snap, true
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	if !originAllowed(r) {
		http.Error(w, "Forbidden.", http.StatusForbidden)
		return
	}
	// originAllowed already decided, including a tunnel whose Origin is the public site.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	// CloseRead ends this handler when the browser drops. Moves stay on POST.
	ctx := conn.CloseRead(context.Background())
	ch := s.hub.add(player.ID)
	defer s.hub.remove(ch)
	if err := writeSocket(ctx, conn, []byte(`{"ready":true}`)); err != nil {
		return
	}

	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			if err := pingSocket(ctx, conn); err != nil {
				return
			}
		case payload := <-ch:
			if err := writeSocket(ctx, conn, payload); err != nil {
				return
			}
		}
	}
}

func writeSocket(ctx context.Context, conn *websocket.Conn, payload []byte) error {
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, payload)
}

func pingSocket(ctx context.Context, conn *websocket.Conn) error {
	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return conn.Ping(pctx)
}

// originAllowed reports whether this browser may open the table socket.
// A direct visit has an Origin host that matches the request host.
// A tunnel on this machine dials the loopback listener and keeps the browser's https Origin.
func originAllowed(r *http.Request) bool {
	parsed, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || parsed.Host == "" {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	if strings.EqualFold(parsed.Host, r.Host) {
		return true
	}
	return parsed.Scheme == "https" && loopbackPeer(r.RemoteAddr)
}

func loopbackPeer(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) require(w http.ResponseWriter, r *http.Request) (auth.Player, bool) {
	player, err := auth.PlayerFromRequest(r, s.db)
	if err != nil {
		http.Error(w, "Log in.", http.StatusUnauthorized)
		return auth.Player{}, false
	}
	return player, true
}

func (s *Server) writeTable(w http.ResponseWriter, status int, player auth.Player, sitting store.Sitting, snap game.Snapshot, msg string) {
	seat, _ := seatOf(sitting, player.ID)
	session, lifetime := s.seatTotals(sitting)
	youName, themName := sitting.Seat0Name, sitting.Seat1Name
	if seat == game.Seat1 {
		youName, themName = sitting.Seat1Name, sitting.Seat0Name
	}
	prefs, err := store.LoadPrefs(s.db, player.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	var marks game.HandMarks
	if snap.Turn == seat {
		marks.Drawn = append([]game.Card(nil), snap.Drawn...)
	}
	page := tablePage{
		PublicView: snap.Public(seat, session, lifetime),
		HandMarks:  marks,
		Prefs:      prefs,
		Act:        snap.Turn == seat,
		Error:      msg,
		YouName:    youName,
		ThemName:   themName,
		Admin:      isAdmin(player),
		UndoKind:   snap.UndoOffer(seat),
	}
	s.render(w, status, s.table, page)
}

func (s *Server) writeLobby(w http.ResponseWriter, status int, player auth.Player, sitting store.Sitting, hasSitting bool, msg string) {
	players, err := store.Players(s.db)
	if err != nil || len(players) != 2 {
		s.fail(w, err)
		return
	}
	you, them := players[0], players[1]
	if player.ID == players[1].ID {
		you, them = players[1], players[0]
	}
	sessionID := int64(0)
	if hasSitting {
		sessionID = sitting.ID
	}
	session, lifetime, err := store.Nets(s.db, sessionID)
	if err != nil {
		s.fail(w, err)
		return
	}
	page := lobbyPage{
		YouName:       you.Username,
		ThemName:      them.Username,
		YourSession:   session[you.ID],
		TheirSession:  session[them.ID],
		YourLifetime:  lifetime[you.ID],
		TheirLifetime: lifetime[them.ID],
		HasSitting:    hasSitting,
		Error:         msg,
		Admin:         isAdmin(player),
	}
	if hasSitting {
		hand, found, err := store.LatestInSession(s.db, sitting.ID)
		if err != nil {
			s.fail(w, err)
			return
		}
		if found {
			page.Last = roundFrom(hand)
		}
	}
	s.render(w, status, s.lobby, page)
}

func roundFrom(hand store.FinishedHand) *roundHand {
	view := &roundHand{
		Stalemate:   hand.Ended == "stalemate",
		WentOutName: hand.WentOutName,
	}
	for _, score := range hand.Scores {
		view.Scores = append(view.Scores, roundScore{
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
	if len(view.Scores) == 2 {
		if view.Scores[0].Net > view.Scores[1].Net {
			view.Scores[0].Crown = true
		} else if view.Scores[1].Net > view.Scores[0].Net {
			view.Scores[1].Crown = true
		}
	}
	return view
}

func (s *Server) seatTotals(sitting store.Sitting) (session, lifetime [2]int) {
	sess, life, err := store.Nets(s.db, sitting.ID)
	if err != nil {
		return [2]int{}, [2]int{}
	}
	session[0], session[1] = sess[sitting.Seat0], sess[sitting.Seat1]
	lifetime[0], lifetime[1] = life[sitting.Seat0], life[sitting.Seat1]
	return session, lifetime
}

func (s *Server) broadcast(sitting store.Sitting) {
	_, raw, ok, err := store.LoadLive(s.db)
	if err != nil {
		log.Printf("broadcast skipped")
		return
	}
	if !ok {
		s.hub.send(sitting.Seat0, []byte(`{"refresh":true}`))
		s.hub.send(sitting.Seat1, []byte(`{"refresh":true}`))
		return
	}
	var snap game.Snapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		log.Printf("broadcast skipped")
		return
	}
	session, lifetime := s.seatTotals(sitting)
	for _, seat := range []game.Seat{game.Seat0, game.Seat1} {
		body, err := json.Marshal(snap.Public(seat, session, lifetime))
		if err != nil {
			continue
		}
		s.hub.send(playerID(sitting, seat), body)
	}
}

func (s *Server) broadcastRefresh() {
	s.hub.sendAll([]byte(`{"refresh":true}`))
}

func (s *Server) render(w http.ResponseWriter, status int, tmpl *template.Template, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := tmpl.Execute(w, data); err != nil {
		log.Printf("render failed")
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if err != nil {
		log.Printf("request failed")
	}
	http.Error(w, "Something went wrong.", http.StatusInternalServerError)
}

func chooseDealer(db *sql.DB, sitting store.Sitting) (game.Seat, error) {
	last, ok, err := store.LastDealer(db, sitting.ID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return randomSeat()
	}
	if last == sitting.Seat0 {
		return game.Seat1, nil
	}
	if last == sitting.Seat1 {
		return game.Seat0, nil
	}
	return 0, fmt.Errorf("dealer is not seated")
}

func randomSeat() (game.Seat, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(2))
	if err != nil {
		return 0, err
	}
	return game.Seat(n.Int64()), nil
}

func saveSnap(db *sql.DB, sessionID int64, snap game.Snapshot) error {
	body, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	return store.SaveLive(db, sessionID, string(body))
}

func record(db *sql.DB, sitting store.Sitting, snap game.Snapshot, result game.HandResult) error {
	var went *int64
	if result.WentOut != nil {
		id := playerID(sitting, *result.WentOut)
		went = &id
	}
	var scores [2]store.ScoreRow
	for seat := 0; seat < 2; seat++ {
		scores[seat] = store.ScoreRow{
			PlayerID:         playerID(sitting, game.Seat(seat)),
			Laid:             result.Scores[seat].Laid,
			Deadwood:         result.Scores[seat].Deadwood,
			Net:              result.Scores[seat].Net,
			StockDraws:       snap.Stats[seat].StockDraws,
			DiscardDraws:     snap.Stats[seat].DiscardDraws,
			DiscardCards:     snap.Stats[seat].DiscardCards,
			PlayableDiscards: snap.Stats[seat].PlayableDiscards,
			Turns:            snap.Stats[seat].Turns,
		}
	}
	return store.RecordResult(db, sitting.ID, playerID(sitting, snap.Dealer), result.End, went, scores)
}

func seatOf(sitting store.Sitting, playerID int64) (game.Seat, bool) {
	switch playerID {
	case sitting.Seat0:
		return game.Seat0, true
	case sitting.Seat1:
		return game.Seat1, true
	default:
		return 0, false
	}
}

func playerID(sitting store.Sitting, seat game.Seat) int64 {
	if seat == game.Seat1 {
		return sitting.Seat1
	}
	return sitting.Seat0
}

func parseCards(values []string) ([]game.Card, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("cards")
	}
	out := make([]game.Card, 0, len(values))
	for _, value := range values {
		card, err := parseCard(value)
		if err != nil {
			return nil, err
		}
		out = append(out, card)
	}
	return out, nil
}

func parseCard(value string) (game.Card, error) {
	suit, rank, ok := strings.Cut(value, ":")
	if !ok {
		return game.Card{}, fmt.Errorf("card")
	}
	card := game.Card{Suit: game.Suit(suit), Rank: game.Rank(rank)}
	if !card.Valid() {
		return game.Card{}, fmt.Errorf("card")
	}
	return card, nil
}

func setupMessage(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	switch {
	case strings.Contains(text, "username"), strings.Contains(text, "password"), strings.Contains(text, "setup is closed"):
		return text
	default:
		return "Could not create that player."
	}
}
