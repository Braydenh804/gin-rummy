package server

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/game"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

type lobbyPage struct {
	YouName    string
	Admin      bool
	Error      string
	Mode       string
	GameName   string
	Games      []gameCard
	Choices    []dealerChoice
	DealerName string
	LeaderName string
	YourReady  bool
	TheirReady bool
	ThemName   string
}

type gameCard struct {
	Key         string
	Name        string
	Blurb       string
	Seats       int
	CanStart    bool
	CanJoin     bool
	WaitingName string
}

type dealerChoice struct {
	PlayerID   int64
	DealerName string
	LeaderName string
	Selected   bool
}

type summaryPage struct {
	YouName       string
	ThemName      string
	Admin         bool
	Error         string
	GameName      string
	Penalty       bool
	GameOver      bool
	Tie           bool
	WinnerName    string
	RoundNote     string
	PenaltyLines  []penaltyLine
	YourSession   int
	TheirSession  int
	YourLifetime  int
	TheirLifetime int
	YourReady     bool
	TheirReady    bool
	DealerName    string
	LeaderName    string
	Last          *roundHand
}

type penaltyLine struct {
	Username string
	Points   int
}

func (s *Server) startTable(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	if !s.accountsReady(w, player) {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	spec, found := game.Lookup(r.PostForm.Get("game"))
	if !found {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "That game is not available.")
		return
	}
	if _, err := store.StartTable(s.db, store.Player{ID: player.ID, Username: player.Username}, spec.Key); err != nil {
		s.tableError(w, player, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) joinTable(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	if !s.accountsReady(w, player) {
		return
	}
	table, exists, err := store.OpenTable(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !exists {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "No table is open.")
		return
	}
	spec, found := game.Lookup(table.GameKey)
	if !found {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "That game is not available.")
		return
	}
	if _, err := store.JoinTable(s.db, store.Player{ID: player.ID, Username: player.Username}, spec.Seats); err != nil {
		s.tableError(w, player, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) chooseTableDealer(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	if !s.accountsReady(w, player) {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	dealerID, err := strconv.ParseInt(r.PostForm.Get("dealer"), 10, 64)
	if err != nil || dealerID == 0 {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "Choose who deals.")
		return
	}
	if _, err := store.SetDealer(s.db, player.ID, dealerID); err != nil {
		if errors.Is(err, store.ErrWrongPhase) {
			s.writeGate(w, http.StatusUnprocessableEntity, player, "The dealer for this sitting is already set.")
			return
		}
		s.tableError(w, player, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) readyTable(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	if !s.accountsReady(w, player) {
		return
	}
	if err := s.reconcileTable(); err != nil {
		s.fail(w, err)
		return
	}
	if live, err := store.LiveExists(s.db); err != nil {
		s.fail(w, err)
		return
	} else if live {
		s.writeGate(w, http.StatusConflict, player, "A hand is already on the table.")
		return
	}
	table, exists, err := store.OpenTable(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !exists {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "No table is open.")
		return
	}
	seat, seated := table.Seat(player.ID)
	if !seated {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "Join the table first.")
		return
	}
	table, err = store.SetReady(s.db, player.ID, !seat.Ready)
	if err != nil {
		s.tableError(w, player, err)
		return
	}
	spec, found := game.Lookup(table.GameKey)
	if !found {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "That game is not available.")
		return
	}
	if !seat.Ready && table.BothReady() && len(table.Seats) == spec.Seats {
		if table.PlaySessionID != 0 {
			state, err := store.LoadState(s.db, table.PlaySessionID)
			if err != nil {
				s.fail(w, err)
				return
			}
			if state.Done {
				s.writeGate(w, http.StatusUnprocessableEntity, player, "This game is over.")
				return
			}
		}
		if err := s.dealFrom(table); err != nil {
			s.tableError(w, player, err)
			return
		}
		sitting, sittingOK, err := store.OpenSitting(s.db)
		if err != nil {
			s.fail(w, err)
			return
		}
		if sittingOK {
			s.broadcast(sitting)
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) leaveTable(w http.ResponseWriter, r *http.Request) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	if err := store.LeaveTable(s.db, player.ID); err != nil {
		if errors.Is(err, store.ErrWrongPhase) {
			s.writeGate(w, http.StatusUnprocessableEntity, player, "End the sitting from the summary.")
			return
		}
		s.tableError(w, player, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) accountsReady(w http.ResponseWriter, player auth.Player) bool {
	open, err := auth.SetupOpen(s.db)
	if err != nil {
		s.fail(w, err)
		return false
	}
	if open {
		s.writeGate(w, http.StatusUnprocessableEntity, player, "Both players need accounts before a hand can be dealt.")
		return false
	}
	return true
}

func (s *Server) tableError(w http.ResponseWriter, player auth.Player, err error) {
	if msg := tableMessage(err); msg != "" {
		s.writeGate(w, http.StatusUnprocessableEntity, player, msg)
		return
	}
	s.fail(w, err)
}

func tableMessage(err error) string {
	switch {
	case errors.Is(err, store.ErrTableOpen):
		return "A table is already open."
	case errors.Is(err, store.ErrNoTable):
		return "No table is open."
	case errors.Is(err, store.ErrNotSeated):
		return "Join the table first."
	case errors.Is(err, store.ErrAlreadySeated):
		return "You are already at the table."
	case errors.Is(err, store.ErrTableFull):
		return "That table is full."
	case errors.Is(err, store.ErrWrongPhase):
		return "That action does not fit this table."
	case errors.Is(err, store.ErrDealerUnset):
		return "Choose who deals before you ready up."
	case errors.Is(err, store.ErrNotAtTable):
		return "That player is not at the table."
	default:
		return ""
	}
}

func (s *Server) dealFrom(table store.GameTable) error {
	switch table.Status {
	case store.StatusSeating:
		return s.dealFirst(table)
	case store.StatusBetween:
		return s.dealNext(table)
	default:
		return store.ErrWrongPhase
	}
}

func (s *Server) dealFirst(table store.GameTable) error {
	seat0, ok0 := table.PlayerAt(0)
	seat1, ok1 := table.PlayerAt(1)
	if !ok0 || !ok1 || table.DealerID == 0 {
		return fmt.Errorf("deal: seats")
	}
	sitting, err := store.CreateSittingGame(s.db, seat0, seat1, table.GameKey)
	if err != nil {
		return err
	}
	if err := s.dealChosen(sitting, table); err != nil {
		_ = store.ClearLive(s.db)
		_ = store.EndSitting(s.db, sitting.ID)
		return err
	}
	return nil
}

func (s *Server) dealNext(table store.GameTable) error {
	sitting, ok, err := store.OpenSitting(s.db)
	if err != nil {
		return err
	}
	if !ok || sitting.ID != table.PlaySessionID {
		return fmt.Errorf("deal: no sitting")
	}
	return s.dealChosen(sitting, table)
}

func (s *Server) dealChosen(sitting store.Sitting, table store.GameTable) error {
	dealer, err := s.chooseDealer(sitting, table)
	if err != nil {
		return err
	}
	switch table.GameKey {
	case game.KeyFiveCrowns:
		return s.dealFive(sitting, table, dealer)
	case game.KeyPhase10:
		return s.dealPhase(sitting, table, dealer)
	}
	order, err := game.ShuffledDeck()
	if err != nil {
		return err
	}
	snap, err := game.StartHand(dealer, order)
	if err != nil {
		return err
	}
	if err := s.sortSeats(&snap, sitting); err != nil {
		return err
	}
	if err := saveSnap(s.db, sitting.ID, snap); err != nil {
		return err
	}
	if err := store.MarkPlaying(s.db, table.ID, sitting.ID); err != nil {
		_ = store.ClearLive(s.db)
		return err
	}
	log.Printf("dealt hand sitting=%d", sitting.ID)
	return nil
}

func (s *Server) chooseDealer(sitting store.Sitting, table store.GameTable) (game.Seat, error) {
	last, ok, err := store.LastDealer(s.db, sitting.ID)
	if err != nil {
		return 0, err
	}
	if !ok {
		seat, seated := seatOf(sitting, table.DealerID)
		if !seated || table.DealerID == 0 {
			return 0, fmt.Errorf("dealer is not seated")
		}
		return seat, nil
	}
	if last == sitting.Seat0 {
		return game.Seat1, nil
	}
	if last == sitting.Seat1 {
		return game.Seat0, nil
	}
	return 0, fmt.Errorf("dealer is not seated")
}

func (s *Server) reconcileTable() error {
	sitting, sittingOK, err := store.OpenSitting(s.db)
	if err != nil || !sittingOK {
		return err
	}
	table, tableOK, err := store.OpenTable(s.db)
	if err != nil {
		return err
	}
	live, err := store.LiveExists(s.db)
	if err != nil {
		return err
	}
	_, _, hasHand, err := store.LastHand(s.db, sitting.ID)
	if err != nil {
		return err
	}
	if !tableOK {
		status := store.StatusSeating
		dealer := int64(0)
		if live {
			status = store.StatusPlaying
		} else if hasHand {
			status = store.StatusBetween
			dealer, _, err = store.LastDealer(s.db, sitting.ID)
			if err != nil {
				return err
			}
		}
		key := sitting.GameKey
		if key == "" {
			key = game.KeyHouseRummy
		}
		return store.AdoptSitting(s.db, sitting, key, status, dealer)
	}
	if table.PlaySessionID == sitting.ID && !live && table.Status == store.StatusPlaying {
		return store.RewindTable(s.db, table.ID, hasHand)
	}
	return nil
}

func (s *Server) writeGate(w http.ResponseWriter, status int, player auth.Player, msg string) {
	if err := s.reconcileTable(); err != nil {
		s.fail(w, err)
		return
	}
	sitting, sittingOK, err := store.OpenSitting(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	_, raw, live, err := store.LoadLive(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	key, _, err := store.LiveGame(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if sittingOK && live {
		s.renderLive(w, status, player, sitting, key, raw, msg)
		return
	}
	table, tableOK, err := store.OpenTable(s.db)
	if err != nil {
		s.fail(w, err)
		return
	}
	if tableOK && table.Status == store.StatusBetween && sittingOK {
		if _, seated := table.Seat(player.ID); seated {
			s.writeSummary(w, status, player, table, sitting, msg)
			return
		}
	}
	s.writeLobby(w, status, player, table, tableOK, msg)
}

func (s *Server) writeLobby(w http.ResponseWriter, status int, player auth.Player, table store.GameTable, tableOK bool, msg string) {
	page := lobbyPage{
		YouName: player.Username,
		Admin:   isAdmin(player),
		Error:   msg,
		Mode:    "picker",
		Games:   gameCards(table, tableOK, player.ID),
	}
	if tableOK {
		if spec, ok := game.Lookup(table.GameKey); ok {
			page.GameName = spec.Name
		}
		if _, seated := table.Seat(player.ID); seated {
			switch table.Status {
			case store.StatusOpen:
				page.Mode = "waiting"
			case store.StatusSeating:
				page.Mode = "seating"
				page.Choices = dealerChoices(table)
				page.YourReady, page.TheirReady, page.ThemName = readyFlags(table, player.ID)
				for _, choice := range page.Choices {
					if choice.Selected {
						page.DealerName = choice.DealerName
						page.LeaderName = choice.LeaderName
					}
				}
			}
		} else if table.Status != store.StatusOpen && page.Error == "" {
			page.Error = "A table is already full."
		}
	}
	s.render(w, status, s.lobby, page)
}

func (s *Server) writeSummary(w http.ResponseWriter, status int, player auth.Player, table store.GameTable, sitting store.Sitting, msg string) {
	sessionID := sitting.ID
	session, lifetime, err := store.Nets(s.db, sessionID)
	if err != nil {
		s.fail(w, err)
		return
	}
	youName, themName := sitting.Seat0Name, sitting.Seat1Name
	yourID, theirID := sitting.Seat0, sitting.Seat1
	if player.ID == sitting.Seat1 {
		youName, themName = sitting.Seat1Name, sitting.Seat0Name
		yourID, theirID = sitting.Seat1, sitting.Seat0
	}
	page := summaryPage{
		YouName:       youName,
		ThemName:      themName,
		Admin:         isAdmin(player),
		Error:         msg,
		YourSession:   session[yourID],
		TheirSession:  session[theirID],
		YourLifetime:  lifetime[yourID],
		TheirLifetime: lifetime[theirID],
	}
	page.YourReady, page.TheirReady, _ = readyFlags(table, player.ID)
	if table.GameKey == game.KeyFiveCrowns || table.GameKey == game.KeyPhase10 {
		s.fillMatchSummary(&page, sitting, table.GameKey)
		s.render(w, status, s.summary, page)
		return
	}
	page.GameName = "House Rummy"
	hand, found, err := store.LatestInSession(s.db, sitting.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	if found {
		page.Last = roundFrom(hand)
		page.DealerName, page.LeaderName = nextDeal(sitting, hand.DealerID)
	}
	s.render(w, status, s.summary, page)
}

func gameCards(table store.GameTable, tableOK bool, playerID int64) []gameCard {
	cards := make([]gameCard, 0, len(game.Catalog()))
	for _, spec := range game.Catalog() {
		card := gameCard{
			Key:      spec.Key,
			Name:     spec.Name,
			Blurb:    spec.Blurb,
			Seats:    spec.Seats,
			CanStart: !tableOK,
		}
		if tableOK && table.GameKey == spec.Key && table.Status == store.StatusOpen {
			card.CanStart = false
			if _, seated := table.Seat(playerID); !seated {
				card.CanJoin = true
				card.WaitingName = table.HostName
			}
		}
		if tableOK && table.GameKey != spec.Key {
			card.CanStart = false
		}
		cards = append(cards, card)
	}
	return cards
}

func dealerChoices(table store.GameTable) []dealerChoice {
	var choices []dealerChoice
	for _, seat := range table.Seats {
		leader := ""
		for _, other := range table.Seats {
			if other.PlayerID != seat.PlayerID {
				leader = other.Username
				break
			}
		}
		choices = append(choices, dealerChoice{
			PlayerID:   seat.PlayerID,
			DealerName: seat.Username,
			LeaderName: leader,
			Selected:   table.DealerID == seat.PlayerID,
		})
	}
	return choices
}

func readyFlags(table store.GameTable, playerID int64) (yours bool, theirs bool, them string) {
	theirs = true
	others := 0
	for _, seat := range table.Seats {
		if seat.PlayerID == playerID {
			yours = seat.Ready
			continue
		}
		others++
		if them == "" {
			them = seat.Username
		}
		if !seat.Ready {
			theirs = false
		}
	}
	if others == 0 {
		theirs = false
	}
	return yours, theirs, them
}

func nextDeal(sitting store.Sitting, lastDealer int64) (dealerName, leaderName string) {
	if lastDealer == sitting.Seat0 {
		return sitting.Seat1Name, sitting.Seat0Name
	}
	return sitting.Seat0Name, sitting.Seat1Name
}
