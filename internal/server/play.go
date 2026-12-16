package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/fivecrowns"
	"github.com/Braydenh804/gin-rummy/internal/game"
	"github.com/Braydenh804/gin-rummy/internal/phase10"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

type choice struct {
	Value string
	Label string
}

type faceCard struct {
	ID     string
	Label  string
	Symbol string
	Red    bool
	Wild   bool
	Color  string
	Top    bool
}

type faceMeld struct {
	Title  string
	Cards  []faceCard
	Owner  int
	Index  int
	CanHit bool
}

type crownPage struct {
	YouName       string
	ThemName      string
	Admin         bool
	Error         string
	Act           bool
	Phase         string
	Closing       bool
	Round         int
	WildLabel     string
	Prompt        string
	OpponentCount int
	StockCount    int
	Discard       []faceCard
	Hand          []faceCard
	Wilds         []faceCard
	YourMelds     []faceMeld
	TheirMelds    []faceMeld
	YourTotal     int
	TheirTotal    int
	RankChoices   []choice
	SuitChoices   []choice
}

type phasePage struct {
	YouName       string
	ThemName      string
	Admin         bool
	Error         string
	Act           bool
	Phase         string
	Prompt        string
	YouPhase      string
	ThemPhase     string
	YouLaid       bool
	ThemLaid      bool
	TopSkip       bool
	OpponentCount int
	StockCount    int
	Discard       []faceCard
	Hand          []faceCard
	Wilds         []faceCard
	YourGroups    []faceMeld
	TheirGroups   []faceMeld
	Draft         []faceMeld
	YourTotal     int
	TheirTotal    int
	Numbers       []choice
	Colors        []choice
}

func (s *Server) playDraw(w http.ResponseWriter, r *http.Request) {
	s.withPlay(w, r, func(key string, raw []byte) (string, bool, error) {
		if err := r.ParseForm(); err != nil {
			return "", false, err
		}
		from := r.PostForm.Get("from")
		switch key {
		case game.KeyFiveCrowns:
			var snap fivecrowns.Snapshot
			if err := json.Unmarshal(raw, &snap); err != nil {
				return "", false, err
			}
			var err error
			switch from {
			case "stock":
				err = fivecrowns.DrawStock(&snap)
			case "discard":
				err = fivecrowns.DrawDiscard(&snap)
			default:
				err = fmt.Errorf("Draw from the stock or the top discard.")
			}
			if err != nil {
				return "", false, err
			}
			body, err := json.Marshal(snap)
			return string(body), false, err
		case game.KeyPhase10:
			var snap phase10.Snapshot
			if err := json.Unmarshal(raw, &snap); err != nil {
				return "", false, err
			}
			var err error
			switch from {
			case "stock":
				err = phase10.DrawStock(&snap)
			case "discard":
				err = phase10.DrawDiscard(&snap)
			default:
				err = fmt.Errorf("Draw from the stock or the top discard.")
			}
			if err != nil {
				return "", false, err
			}
			body, err := json.Marshal(snap)
			return string(body), false, err
		default:
			return "", false, fmt.Errorf("That move isn't legal.")
		}
	})
}

func (s *Server) playLay(w http.ResponseWriter, r *http.Request) {
	s.withPlay(w, r, func(key string, raw []byte) (string, bool, error) {
		if err := r.ParseForm(); err != nil {
			return "", false, err
		}
		kind := r.PostForm.Get("kind")
		named := parseNamed(r.PostForm["as"])
		switch key {
		case game.KeyFiveCrowns:
			var snap fivecrowns.Snapshot
			if err := json.Unmarshal(raw, &snap); err != nil {
				return "", false, err
			}
			var err error
			if kind == "clear" {
				err = fivecrowns.Clear(&snap)
			} else {
				cards, parseErr := crownCards(r.PostForm["card"], named)
				if parseErr != nil {
					return "", false, parseErr
				}
				err = fivecrowns.Lay(&snap, kind, cards)
			}
			if err != nil {
				return "", false, err
			}
			body, err := json.Marshal(snap)
			return string(body), false, err
		case game.KeyPhase10:
			var snap phase10.Snapshot
			if err := json.Unmarshal(raw, &snap); err != nil {
				return "", false, err
			}
			var err error
			switch kind {
			case "clear":
				err = phase10.Clear(&snap)
			case "commit":
				err = phase10.Commit(&snap)
			default:
				cards, parseErr := phaseCards(r.PostForm["card"], named)
				if parseErr != nil {
					return "", false, parseErr
				}
				err = phase10.AddGroup(&snap, kind, cards)
			}
			if err != nil {
				return "", false, err
			}
			body, err := json.Marshal(snap)
			return string(body), false, err
		default:
			return "", false, fmt.Errorf("That move isn't legal.")
		}
	})
}

func (s *Server) playHit(w http.ResponseWriter, r *http.Request) {
	s.withPlay(w, r, func(key string, raw []byte) (string, bool, error) {
		if key != game.KeyPhase10 {
			return "", false, fmt.Errorf("That move isn't legal.")
		}
		if err := r.ParseForm(); err != nil {
			return "", false, err
		}
		var snap phase10.Snapshot
		if err := json.Unmarshal(raw, &snap); err != nil {
			return "", false, err
		}
		owner, err := strconv.Atoi(r.PostForm.Get("owner"))
		if err != nil {
			return "", false, fmt.Errorf("That group is not on the table.")
		}
		index, err := strconv.Atoi(r.PostForm.Get("index"))
		if err != nil {
			return "", false, fmt.Errorf("That group is not on the table.")
		}
		cards, err := phaseCards(r.PostForm["card"], parseNamed(r.PostForm["as"]))
		if err != nil {
			return "", false, err
		}
		if err := phase10.Hit(&snap, owner, index, cards); err != nil {
			return "", false, err
		}
		body, err := json.Marshal(snap)
		return string(body), false, err
	})
}

func (s *Server) playDiscard(w http.ResponseWriter, r *http.Request) {
	s.withPlay(w, r, func(key string, raw []byte) (string, bool, error) {
		if err := r.ParseForm(); err != nil {
			return "", false, err
		}
		ids := r.PostForm["card"]
		if len(ids) != 1 {
			return "", false, fmt.Errorf("Discard one card.")
		}
		switch key {
		case game.KeyFiveCrowns:
			var snap fivecrowns.Snapshot
			if err := json.Unmarshal(raw, &snap); err != nil {
				return "", false, err
			}
			card, err := fivecrowns.ParseID(ids[0])
			if err != nil {
				return "", false, fmt.Errorf("Discard one card.")
			}
			result, err := fivecrowns.Discard(&snap, card)
			if err != nil {
				return "", false, err
			}
			if result != nil {
				if err := s.endFive(snap, *result); err != nil {
					return "", false, err
				}
				return "", true, nil
			}
			body, err := json.Marshal(snap)
			return string(body), false, err
		case game.KeyPhase10:
			var snap phase10.Snapshot
			if err := json.Unmarshal(raw, &snap); err != nil {
				return "", false, err
			}
			card, err := phase10.ParseID(ids[0])
			if err != nil {
				return "", false, fmt.Errorf("Discard one card.")
			}
			result, err := phase10.Discard(&snap, card)
			if err != nil {
				return "", false, err
			}
			if result != nil {
				if err := s.endPhase(snap, *result); err != nil {
					return "", false, err
				}
				return "", true, nil
			}
			body, err := json.Marshal(snap)
			return string(body), false, err
		default:
			return "", false, fmt.Errorf("That move isn't legal.")
		}
	})
}

func (s *Server) withPlay(w http.ResponseWriter, r *http.Request, fn func(key string, raw []byte) (string, bool, error)) {
	player, ok := s.require(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	sitting, key, raw, ok := s.liveRaw(w)
	if !ok {
		return
	}
	if key != game.KeyFiveCrowns && key != game.KeyPhase10 {
		http.Error(w, "That move isn't legal.", http.StatusUnprocessableEntity)
		return
	}
	seat, seated := seatOf(sitting, player.ID)
	if !seated {
		http.Error(w, "Log in.", http.StatusForbidden)
		return
	}
	if !turnIs(key, raw, int(seat)) {
		s.renderLive(w, http.StatusForbidden, player, sitting, key, raw, "It is not your turn.")
		return
	}
	next, ended, err := fn(key, []byte(raw))
	if err != nil {
		s.renderLive(w, http.StatusUnprocessableEntity, player, sitting, key, raw, err.Error())
		return
	}
	if ended {
		s.broadcastRefresh()
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := store.SaveLiveGame(s.db, sitting.ID, key, next); err != nil {
		s.fail(w, err)
		return
	}
	s.broadcastRefresh()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func turnIs(key, raw string, seat int) bool {
	switch key {
	case game.KeyFiveCrowns:
		var snap fivecrowns.Snapshot
		if json.Unmarshal([]byte(raw), &snap) != nil {
			return false
		}
		return snap.Turn == seat
	case game.KeyPhase10:
		var snap phase10.Snapshot
		if json.Unmarshal([]byte(raw), &snap) != nil {
			return false
		}
		return snap.Turn == seat
	default:
		return false
	}
}

func (s *Server) liveRaw(w http.ResponseWriter) (store.Sitting, string, string, bool) {
	sitting, exists, err := store.OpenSitting(s.db)
	if err != nil {
		s.fail(w, err)
		return store.Sitting{}, "", "", false
	}
	key, live, err := store.LiveGame(s.db)
	if err != nil {
		s.fail(w, err)
		return store.Sitting{}, "", "", false
	}
	_, raw, ok, err := store.LoadLive(s.db)
	if err != nil {
		s.fail(w, err)
		return store.Sitting{}, "", "", false
	}
	if !exists || !live || !ok {
		http.Error(w, "No hand is in progress.", http.StatusConflict)
		return store.Sitting{}, "", "", false
	}
	return sitting, key, raw, true
}

func (s *Server) renderLive(w http.ResponseWriter, status int, player auth.Player, sitting store.Sitting, key, raw, msg string) {
	switch key {
	case game.KeyFiveCrowns:
		var snap fivecrowns.Snapshot
		if err := json.Unmarshal([]byte(raw), &snap); err != nil {
			s.fail(w, err)
			return
		}
		s.writeFive(w, status, player, sitting, snap, msg)
	case game.KeyPhase10:
		var snap phase10.Snapshot
		if err := json.Unmarshal([]byte(raw), &snap); err != nil {
			s.fail(w, err)
			return
		}
		s.writePhase(w, status, player, sitting, snap, msg)
	default:
		var snap game.Snapshot
		if err := json.Unmarshal([]byte(raw), &snap); err != nil {
			s.fail(w, err)
			return
		}
		s.writeTable(w, status, player, sitting, snap, msg)
	}
}

func (s *Server) dealFive(sitting store.Sitting, table store.GameTable, dealer game.Seat) error {
	state, err := store.LoadState(s.db, sitting.ID)
	if err != nil {
		return err
	}
	if state.Done {
		return fmt.Errorf("this game is over")
	}
	round := state.Round
	if round == 0 {
		round = 1
	}
	if round > 11 {
		return fmt.Errorf("this game is over")
	}
	order, err := fivecrowns.ShuffledDeck()
	if err != nil {
		return err
	}
	snap, err := fivecrowns.StartRound(int(dealer), round, order)
	if err != nil {
		return err
	}
	body, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if err := store.SaveLiveGame(s.db, sitting.ID, game.KeyFiveCrowns, string(body)); err != nil {
		return err
	}
	if err := store.MarkPlaying(s.db, table.ID, sitting.ID); err != nil {
		_ = store.ClearLive(s.db)
		return err
	}
	return nil
}

func (s *Server) dealPhase(sitting store.Sitting, table store.GameTable, dealer game.Seat) error {
	state, err := store.LoadState(s.db, sitting.ID)
	if err != nil {
		return err
	}
	if state.Done {
		return fmt.Errorf("this game is over")
	}
	phases := state.Phase
	if phases[0] == 0 {
		phases[0] = 1
	}
	if phases[1] == 0 {
		phases[1] = 1
	}
	order, err := phase10.ShuffledDeck()
	if err != nil {
		return err
	}
	snap, err := phase10.StartHand(int(dealer), phases, order)
	if err != nil {
		return err
	}
	body, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if err := store.SaveLiveGame(s.db, sitting.ID, game.KeyPhase10, string(body)); err != nil {
		return err
	}
	if err := store.MarkPlaying(s.db, table.ID, sitting.ID); err != nil {
		_ = store.ClearLive(s.db)
		return err
	}
	return nil
}

func (s *Server) endFive(snap fivecrowns.Snapshot, result fivecrowns.RoundResult) error {
	sitting, ok, err := store.OpenSitting(s.db)
	if err != nil || !ok {
		if err == nil {
			err = fmt.Errorf("no sitting")
		}
		return err
	}
	went := playerID(sitting, game.Seat(result.WentOut))
	scores := [2]store.RoundScore{
		{PlayerID: sitting.Seat0, Points: result.Scores[0]},
		{PlayerID: sitting.Seat1, Points: result.Scores[1]},
	}
	if err := store.RecordRound(s.db, sitting.ID, playerID(sitting, game.Seat(snap.Dealer)), snap.Round, &went, scores); err != nil {
		return err
	}
	totals, err := store.RoundTotals(s.db, sitting.ID)
	if err != nil {
		return err
	}
	state := store.MatchState{Round: snap.Round + 1}
	if result.GameOver {
		state.Done = true
		switch {
		case totals[sitting.Seat0] < totals[sitting.Seat1]:
			seat := 0
			state.Winner = &seat
		case totals[sitting.Seat1] < totals[sitting.Seat0]:
			seat := 1
			state.Winner = &seat
		default:
			state.Tie = true
		}
	}
	if err := store.SaveState(s.db, sitting.ID, state); err != nil {
		return err
	}
	table, found, err := store.TableBySession(s.db, sitting.ID)
	if err != nil || !found {
		if err == nil {
			err = fmt.Errorf("no table")
		}
		return err
	}
	return store.MarkBetween(s.db, table.ID)
}

func (s *Server) endPhase(snap phase10.Snapshot, result phase10.RoundResult) error {
	sitting, ok, err := store.OpenSitting(s.db)
	if err != nil || !ok {
		if err == nil {
			err = fmt.Errorf("no sitting")
		}
		return err
	}
	state, err := store.LoadState(s.db, sitting.ID)
	if err != nil {
		return err
	}
	roundNo := 1
	if prev, found, err := store.LatestRound(s.db, sitting.ID); err != nil {
		return err
	} else if found {
		roundNo = prev.RoundNo + 1
	}
	went := playerID(sitting, game.Seat(result.WentOut))
	scores := [2]store.RoundScore{
		{PlayerID: sitting.Seat0, Points: result.Scores[0]},
		{PlayerID: sitting.Seat1, Points: result.Scores[1]},
	}
	if err := store.RecordRound(s.db, sitting.ID, playerID(sitting, game.Seat(snap.Dealer)), roundNo, &went, scores); err != nil {
		return err
	}
	totals, err := store.RoundTotals(s.db, sitting.ID)
	if err != nil {
		return err
	}
	next := store.MatchState{Phase: result.PhaseNo}
	for seat := 0; seat < 2; seat++ {
		if result.Completed[seat] && next.Phase[seat] < 10 {
			next.Phase[seat]++
		}
	}
	pair := [2]int{totals[sitting.Seat0], totals[sitting.Seat1]}
	over, winner, again := phase10.Decide(result.PhaseNo, result.Completed, pair, result.WentOut, state.Replay)
	if again {
		next.Replay = true
		next.Phase = [2]int{10, 10}
	}
	if over {
		next.Done = true
		next.Winner = winner
	}
	if err := store.SaveState(s.db, sitting.ID, next); err != nil {
		return err
	}
	table, found, err := store.TableBySession(s.db, sitting.ID)
	if err != nil || !found {
		if err == nil {
			err = fmt.Errorf("no table")
		}
		return err
	}
	return store.MarkBetween(s.db, table.ID)
}

func (s *Server) writeFive(w http.ResponseWriter, status int, player auth.Player, sitting store.Sitting, snap fivecrowns.Snapshot, msg string) {
	seat, _ := seatOf(sitting, player.ID)
	totals, err := store.RoundTotals(s.db, sitting.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	view := snap.Public(int(seat), [2]int{totals[sitting.Seat0], totals[sitting.Seat1]})
	you, them := sitting.Seat0Name, sitting.Seat1Name
	if seat == game.Seat1 {
		you, them = them, you
	}
	wild := view.Wild
	page := crownPage{
		YouName:       you,
		ThemName:      them,
		Admin:         isAdmin(player),
		Error:         msg,
		Act:           view.Turn == view.You,
		Phase:         view.Phase,
		Closing:       view.Closing && view.Turn == view.You,
		Round:         view.Round,
		WildLabel:     wildWord(wild),
		Prompt:        crownPrompt(view),
		OpponentCount: view.OpponentCount,
		StockCount:    view.StockCount,
		Discard:       markTop(crownFaces(view.Discard, wild)),
		Hand:          crownFaces(view.YourHand, wild),
		YourMelds:     crownMelds(view.YourMelds),
		TheirMelds:    crownMelds(view.TheirMelds),
		YourTotal:     view.YourTotal,
		TheirTotal:    view.TheirTotal,
		RankChoices:   crownRanks(),
		SuitChoices:   crownSuits(),
	}
	for _, card := range page.Hand {
		if card.Wild {
			page.Wilds = append(page.Wilds, card)
		}
	}
	s.render(w, status, s.five, page)
}

func (s *Server) writePhase(w http.ResponseWriter, status int, player auth.Player, sitting store.Sitting, snap phase10.Snapshot, msg string) {
	seat, _ := seatOf(sitting, player.ID)
	totals, err := store.RoundTotals(s.db, sitting.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	view := snap.Public(int(seat), [2]int{totals[sitting.Seat0], totals[sitting.Seat1]})
	you, them := sitting.Seat0Name, sitting.Seat1Name
	if seat == game.Seat1 {
		you, them = them, you
	}
	page := phasePage{
		YouName:       you,
		ThemName:      them,
		Admin:         isAdmin(player),
		Error:         msg,
		Act:           view.Turn == view.You,
		Phase:         view.Phase,
		Prompt:        phasePrompt(view),
		YouPhase:      phase10.PhaseLabel(view.YouPhase),
		ThemPhase:     phase10.PhaseLabel(view.ThemPhase),
		YouLaid:       view.YouLaid,
		ThemLaid:      view.ThemLaid,
		TopSkip:       view.TopSkip,
		OpponentCount: view.OpponentCount,
		StockCount:    view.StockCount,
		Discard:       markTop(phaseFaces(view.Discard)),
		Hand:          phaseFaces(view.YourHand),
		YourGroups:    phaseGroups(view.YourGroups, view.You, view.YouLaid && view.Turn == view.You && view.Phase == phase10.PhasePlay),
		TheirGroups:   phaseGroups(view.TheirGroups, 1-view.You, view.YouLaid && view.Turn == view.You && view.Phase == phase10.PhasePlay),
		Draft:         phaseGroups(view.Draft, view.You, false),
		YourTotal:     view.YourTotal,
		TheirTotal:    view.TheirTotal,
		Numbers:       phaseNumbers(),
		Colors:        phaseColors(),
	}
	for _, card := range page.Hand {
		if card.Color == "" && card.Label == "Wild" {
			page.Wilds = append(page.Wilds, card)
		}
	}
	s.render(w, status, s.phase, page)
}

func (s *Server) fillMatchSummary(page *summaryPage, sitting store.Sitting, gameKey string) {
	totals, err := store.RoundTotals(s.db, sitting.ID)
	if err != nil {
		page.Error = "The score could not be read."
		return
	}
	state, err := store.LoadState(s.db, sitting.ID)
	if err != nil {
		page.Error = "The score could not be read."
		return
	}
	page.Penalty = true
	page.GameOver = state.Done
	page.Tie = state.Tie
	page.YourSession = totals[playerOnPage(sitting, page.YouName)]
	page.TheirSession = totals[playerOnPage(sitting, page.ThemName)]
	if gameKey == game.KeyFiveCrowns {
		page.GameName = "Five Crowns"
	} else {
		page.GameName = "Phase 10"
	}
	round, found, err := store.LatestRound(s.db, sitting.ID)
	if err != nil || !found {
		return
	}
	page.PenaltyLines = []penaltyLine{
		{Username: sitting.Seat0Name, Points: round.Scores[0].Points},
		{Username: sitting.Seat1Name, Points: round.Scores[1].Points},
	}
	if round.WentOutName != "" {
		page.RoundNote = round.WentOutName + " went out."
	}
	page.DealerName, page.LeaderName = nextDeal(sitting, round.DealerID)
	if state.Done {
		page.WinnerName = winnerName(sitting, state)
		return
	}
	if gameKey == game.KeyFiveCrowns {
		next := state.Round
		if next == 0 {
			next = round.RoundNo + 1
		}
		page.RoundNote = fmt.Sprintf("Round %d is next. %s are wild. %s", next, wildWord(fivecrowns.WildRank(next)), page.RoundNote)
		return
	}
	if state.Replay {
		page.RoundNote = "Replay phase 10. The first to go out wins. " + page.RoundNote
		return
	}
	page.RoundNote = fmt.Sprintf("Next: %s plays %s. %s plays %s. %s",
		sitting.Seat0Name, phase10.PhaseLabel(stateOrOne(state.Phase[0])),
		sitting.Seat1Name, phase10.PhaseLabel(stateOrOne(state.Phase[1])),
		page.RoundNote,
	)
}

func playerOnPage(sitting store.Sitting, name string) int64 {
	if name == sitting.Seat1Name {
		return sitting.Seat1
	}
	return sitting.Seat0
}

func winnerName(sitting store.Sitting, state store.MatchState) string {
	if state.Tie || state.Winner == nil {
		return ""
	}
	if *state.Winner == 1 {
		return sitting.Seat1Name
	}
	return sitting.Seat0Name
}

func stateOrOne(n int) int {
	if n == 0 {
		return 1
	}
	return n
}

func crownPrompt(view fivecrowns.View) string {
	if view.Turn != view.You {
		if view.Closing {
			return "They have one last turn."
		}
		return "Their turn."
	}
	if view.Phase == fivecrowns.PhaseDraw {
		return "Draw a card."
	}
	if view.Closing {
		return "Last turn. Lay any books and runs you want, then discard."
	}
	return "Discard a card. To go out, lay every card but one, then discard that card."
}

func phasePrompt(view phase10.View) string {
	if view.Turn != view.You {
		return "Their turn."
	}
	if view.Phase == phase10.PhaseDraw {
		if view.TopSkip {
			return "The top card is a skip. Draw from the stock."
		}
		return "Draw a card."
	}
	if !view.YouLaid {
		return "Lay your whole phase, or discard a card."
	}
	return "Hit on a group, or discard. The last card goes out."
}

func wildWord(rank fivecrowns.Rank) string {
	switch rank {
	case fivecrowns.Jack:
		return "jacks"
	case fivecrowns.Queen:
		return "queens"
	case fivecrowns.King:
		return "kings"
	default:
		return string(rank) + "s"
	}
}

func markTop(cards []faceCard) []faceCard {
	if len(cards) > 0 {
		cards[len(cards)-1].Top = true
	}
	return cards
}

func crownFaces(cards []fivecrowns.Card, wild fivecrowns.Rank) []faceCard {
	out := make([]faceCard, 0, len(cards))
	for _, card := range cards {
		out = append(out, faceCard{
			ID:     card.ID(),
			Label:  card.Label(),
			Symbol: card.Symbol(),
			Red:    card.Red(),
			Wild:   card.Wild(wild),
		})
	}
	return out
}

func crownMelds(melds []fivecrowns.Meld) []faceMeld {
	out := make([]faceMeld, 0, len(melds))
	for _, meld := range melds {
		title := "Book"
		if meld.Kind == "run" {
			title = "Run"
		}
		item := faceMeld{Title: title}
		for _, laid := range meld.Cards {
			card := faceCard{
				ID:     laid.Card.ID(),
				Label:  laid.Card.Label(),
				Symbol: laid.Card.Symbol(),
				Red:    laid.Card.Red(),
				Wild:   laid.As != nil,
			}
			if laid.As != nil {
				card.Label = string(laid.As.Rank)
				if laid.As.Suit != "" {
					shown := fivecrowns.Card{Suit: laid.As.Suit, Rank: laid.As.Rank}
					card.Symbol = shown.Symbol()
					card.Red = shown.Red()
				}
			}
			item.Cards = append(item.Cards, card)
		}
		out = append(out, item)
	}
	return out
}

func phaseFaces(cards []phase10.Card) []faceCard {
	out := make([]faceCard, 0, len(cards))
	for _, card := range cards {
		out = append(out, phaseFace(card))
	}
	return out
}

func phaseFace(card phase10.Card) faceCard {
	return faceCard{
		ID:     card.ID(),
		Label:  card.Label(),
		Symbol: card.Color,
		Color:  card.Color,
		Wild:   card.Kind == phase10.KindWild,
	}
}

func phaseGroups(groups []phase10.Group, owner int, canHit bool) []faceMeld {
	out := make([]faceMeld, 0, len(groups))
	for i, group := range groups {
		item := faceMeld{Title: groupTitle(group), Owner: owner, Index: i, CanHit: canHit}
		for _, laid := range group.Cards {
			card := phaseFace(laid.Card)
			if laid.Card.Kind == phase10.KindWild {
				if laid.As > 0 {
					card.Label = strconv.Itoa(laid.As)
				}
				if laid.AsColor != "" {
					card.Symbol = laid.AsColor
					card.Color = laid.AsColor
				}
			}
			item.Cards = append(item.Cards, card)
		}
		out = append(out, item)
	}
	return out
}

func groupTitle(group phase10.Group) string {
	switch group.Kind {
	case "set":
		return "Set of " + strconv.Itoa(group.Number)
	case "run":
		return "Run from " + strconv.Itoa(group.Low)
	case "color":
		return group.Color
	default:
		return "Group"
	}
}

func crownRanks() []choice {
	ranks := []fivecrowns.Rank{fivecrowns.Three, fivecrowns.Four, fivecrowns.Five, fivecrowns.Six, fivecrowns.Seven, fivecrowns.Eight, fivecrowns.Nine, fivecrowns.Ten, fivecrowns.Jack, fivecrowns.Queen, fivecrowns.King}
	out := make([]choice, len(ranks))
	for i, rank := range ranks {
		out[i] = choice{Value: string(rank), Label: string(rank)}
	}
	return out
}

func crownSuits() []choice {
	return []choice{
		{Value: "stars", Label: "stars"},
		{Value: "hearts", Label: "hearts"},
		{Value: "clubs", Label: "clubs"},
		{Value: "spades", Label: "spades"},
		{Value: "diamonds", Label: "diamonds"},
	}
}

func phaseNumbers() []choice {
	out := make([]choice, 12)
	for n := 1; n <= 12; n++ {
		out[n-1] = choice{Value: strconv.Itoa(n), Label: strconv.Itoa(n)}
	}
	return out
}

func phaseColors() []choice {
	return []choice{
		{Value: "red", Label: "red"},
		{Value: "yellow", Label: "yellow"},
		{Value: "green", Label: "green"},
		{Value: "blue", Label: "blue"},
	}
}

func crownCards(ids []string, named map[string][3]string) ([]fivecrowns.LaidCard, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("Choose cards.")
	}
	out := make([]fivecrowns.LaidCard, 0, len(ids))
	for _, id := range ids {
		card, err := fivecrowns.ParseID(id)
		if err != nil {
			return nil, fmt.Errorf("Choose cards from your hand.")
		}
		laid := fivecrowns.LaidCard{Card: card}
		if spec, ok := named[id]; ok && (spec[0] != "" || spec[1] != "") {
			laid.As = &fivecrowns.As{Rank: fivecrowns.Rank(spec[0]), Suit: fivecrowns.Suit(spec[1])}
		}
		out = append(out, laid)
	}
	return out, nil
}

func phaseCards(ids []string, named map[string][3]string) ([]phase10.Laid, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("Choose cards.")
	}
	out := make([]phase10.Laid, 0, len(ids))
	for _, id := range ids {
		card, err := phase10.ParseID(id)
		if err != nil {
			return nil, fmt.Errorf("Choose cards from your hand.")
		}
		laid := phase10.Laid{Card: card}
		if spec, ok := named[id]; ok {
			if spec[0] != "" {
				n, err := strconv.Atoi(spec[0])
				if err != nil {
					return nil, fmt.Errorf("Name what each wild card stands for.")
				}
				laid.As = n
			}
			laid.AsColor = spec[2]
		}
		out = append(out, laid)
	}
	return out, nil
}

func parseNamed(values []string) map[string][3]string {
	out := map[string][3]string{}
	for _, value := range values {
		id, spec, ok := strings.Cut(value, "=")
		if !ok {
			continue
		}
		parts := strings.Split(spec, ":")
		var rank, suit, color string
		if len(parts) > 0 {
			rank = parts[0]
		}
		if len(parts) > 1 {
			suit = parts[1]
		}
		if len(parts) > 2 {
			color = parts[2]
		}
		out[id] = [3]string{rank, suit, color}
	}
	return out
}
