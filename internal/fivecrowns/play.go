package fivecrowns

import "fmt"

const (
	PhaseDraw = "draw"
	PhasePlay = "play"
)

// As is what a wild card stands for.
type As struct {
	Rank Rank `json:"rank"`
	Suit Suit `json:"suit,omitempty"`
}

// LaidCard is one card in a book or run, with the wild's name when it is wild.
type LaidCard struct {
	Card Card `json:"card"`
	As   *As  `json:"as,omitempty"`
}

// Meld is a book or a run.
type Meld struct {
	Kind  string     `json:"kind"`
	Cards []LaidCard `json:"cards"`
}

// Snapshot is the server-only state of the round.
// Stock index 0 is the next draw. The last discard is the top.
type Snapshot struct {
	Round   int       `json:"round"`
	Hands   [2][]Card `json:"hands"`
	Stock   []Card    `json:"stock"`
	Discard []Card    `json:"discard"`
	Melds   [2][]Meld `json:"melds"`
	Dealer  int       `json:"dealer"`
	Turn    int       `json:"turn"`
	Phase   string    `json:"phase"`
	Closing bool      `json:"closing"`
	WentOut *int      `json:"wentOut,omitempty"`
}

// RoundResult is a round that just ended.
type RoundResult struct {
	WentOut  int
	Scores   [2]int
	GameOver bool
}

// View is what one player is allowed to see.
type View struct {
	You           int
	YourHand      []Card
	OpponentCount int
	Discard       []Card
	YourMelds     []Meld
	TheirMelds    []Meld
	StockCount    int
	Turn          int
	Phase         string
	Closing       bool
	WentOut       *int
	Round         int
	Dealt         int
	Wild          Rank
	YourTotal     int
	TheirTotal    int
}

// StartRound deals round 1 through 11 from one shuffled order.
// The player who is not the dealer is dealt first and leads.
func StartRound(dealer, round int, order []Card) (Snapshot, error) {
	if dealer != 0 && dealer != 1 {
		return Snapshot{}, fmt.Errorf("deal: dealer")
	}
	if round < 1 || round > 11 {
		return Snapshot{}, fmt.Errorf("deal: round")
	}
	if err := deckOK(order); err != nil {
		return Snapshot{}, err
	}
	n := DealtCount(round)
	leader := 1 - dealer
	var hands [2][]Card
	i := 0
	for c := 0; c < n; c++ {
		hands[leader] = append(hands[leader], order[i])
		i++
		hands[dealer] = append(hands[dealer], order[i])
		i++
	}
	opening := order[i]
	i++
	stock := append([]Card(nil), order[i:]...)
	return Snapshot{
		Round:   round,
		Hands:   hands,
		Stock:   stock,
		Discard: []Card{opening},
		Dealer:  dealer,
		Turn:    leader,
		Phase:   PhaseDraw,
	}, nil
}

// Public returns the round as one seat may see it.
func (s Snapshot) Public(seat int, totals [2]int) View {
	other := 1 - seat
	return View{
		You:           seat,
		YourHand:      append([]Card(nil), s.Hands[seat]...),
		OpponentCount: len(s.Hands[other]),
		Discard:       append([]Card(nil), s.Discard...),
		YourMelds:     cloneMelds(s.Melds[seat]),
		TheirMelds:    cloneMelds(s.Melds[other]),
		StockCount:    len(s.Stock),
		Turn:          s.Turn,
		Phase:         s.Phase,
		Closing:       s.Closing,
		WentOut:       s.WentOut,
		Round:         s.Round,
		Dealt:         DealtCount(s.Round),
		Wild:          WildRank(s.Round),
		YourTotal:     totals[seat],
		TheirTotal:    totals[other],
	}
}

// DrawStock takes the next draw-pile card.
// An empty draw pile is refilled by shuffling the discard pile.
func DrawStock(snap *Snapshot) error {
	return commit(snap, func(s *Snapshot) error {
		if err := requireDraw(s); err != nil {
			return err
		}
		if len(s.Stock) == 0 {
			if len(s.Discard) == 0 {
				return fmt.Errorf("The draw pile and the discard pile are both empty.")
			}
			if err := Shuffle(s.Discard); err != nil {
				return err
			}
			s.Stock = append([]Card(nil), s.Discard...)
			s.Discard = nil
		}
		card := s.Stock[0]
		s.Stock = append([]Card(nil), s.Stock[1:]...)
		s.Hands[s.Turn] = append(s.Hands[s.Turn], card)
		s.Phase = PhasePlay
		return nil
	})
}

// DrawDiscard takes only the top discard.
func DrawDiscard(snap *Snapshot) error {
	return commit(snap, func(s *Snapshot) error {
		if err := requireDraw(s); err != nil {
			return err
		}
		if len(s.Discard) == 0 {
			return fmt.Errorf("The discard pile is empty.")
		}
		top := s.Discard[len(s.Discard)-1]
		s.Discard = append([]Card(nil), s.Discard[:len(s.Discard)-1]...)
		s.Hands[s.Turn] = append(s.Hands[s.Turn], top)
		s.Phase = PhasePlay
		return nil
	})
}

// Lay adds one book or run from the current hand.
// The cards leave the hand. At least one card has to stay for the discard.
func Lay(snap *Snapshot, kind string, cards []LaidCard) error {
	return commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		if kind != "book" && kind != "run" {
			return fmt.Errorf("Choose a book or a run.")
		}
		if len(cards) >= len(s.Hands[s.Turn]) {
			return fmt.Errorf("Leave a card to discard.")
		}
		hand := append([]Card(nil), s.Hands[s.Turn]...)
		for _, laid := range cards {
			next, ok := take(hand, laid.Card)
			if !ok {
				return fmt.Errorf("That card is not in your hand.")
			}
			hand = next
		}
		wild := WildRank(s.Round)
		var meld Meld
		var ok bool
		if kind == "book" {
			meld, ok = book(cards, wild)
		} else {
			meld, ok = run(cards, wild)
		}
		if !ok {
			if kind == "book" {
				return fmt.Errorf("That is not a book.")
			}
			return fmt.Errorf("That is not a run.")
		}
		s.Hands[s.Turn] = hand
		s.Melds[s.Turn] = append(s.Melds[s.Turn], meld)
		return nil
	})
}

// Clear returns the current player's lays to their hand.
func Clear(snap *Snapshot) error {
	return commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		for _, meld := range s.Melds[s.Turn] {
			for _, laid := range meld.Cards {
				s.Hands[s.Turn] = append(s.Hands[s.Turn], laid.Card)
			}
		}
		s.Melds[s.Turn] = nil
		return nil
	})
}

// Discard ends the turn.
// A complete lay goes out. On the last turn the round ends.
func Discard(snap *Snapshot, card Card) (*RoundResult, error) {
	var result *RoundResult
	err := commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		hand, ok := take(s.Hands[s.Turn], card)
		if !ok {
			return fmt.Errorf("That card is not in your hand.")
		}
		if !s.Closing && len(s.Melds[s.Turn]) > 0 {
			laid := countLaid(s.Melds[s.Turn])
			if len(hand) != 0 || laid != DealtCount(s.Round) {
				return fmt.Errorf("Lay the rest of the hand, or take the lays back, before you discard.")
			}
			s.Hands[s.Turn] = hand
			s.Discard = append(s.Discard, card)
			seat := s.Turn
			s.WentOut = &seat
			s.Closing = true
			s.Turn = 1 - seat
			s.Phase = PhaseDraw
			return nil
		}
		s.Hands[s.Turn] = hand
		s.Discard = append(s.Discard, card)
		if s.Closing {
			scored := s.finish()
			result = &scored
			return nil
		}
		s.Turn = 1 - s.Turn
		s.Phase = PhaseDraw
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s Snapshot) finish() RoundResult {
	wild := WildRank(s.Round)
	var scores [2]int
	for seat := 0; seat < 2; seat++ {
		if s.WentOut != nil && *s.WentOut == seat {
			continue
		}
		for _, card := range s.Hands[seat] {
			scores[seat] += Points(card, wild)
		}
	}
	went := 0
	if s.WentOut != nil {
		went = *s.WentOut
	}
	return RoundResult{WentOut: went, Scores: scores, GameOver: s.Round == 11}
}

func requireDraw(s *Snapshot) error {
	if s.Phase != PhaseDraw {
		return fmt.Errorf("Discard a card to end the turn.")
	}
	return nil
}

func countLaid(melds []Meld) int {
	n := 0
	for _, meld := range melds {
		n += len(meld.Cards)
	}
	return n
}

func book(cards []LaidCard, wild Rank) (Meld, bool) {
	if len(cards) < 3 {
		return Meld{}, false
	}
	var natural Rank
	for _, laid := range cards {
		if !laid.Card.Valid() {
			return Meld{}, false
		}
		if laid.Card.Wild(wild) {
			continue
		}
		if natural == "" {
			natural = laid.Card.Rank
			continue
		}
		if laid.Card.Rank != natural {
			return Meld{}, false
		}
	}
	if natural == "" {
		if cards[0].As == nil || !rankOK(cards[0].As.Rank) {
			return Meld{}, false
		}
		natural = cards[0].As.Rank
	}
	out := make([]LaidCard, len(cards))
	for i, laid := range cards {
		out[i] = laid
		if !laid.Card.Wild(wild) {
			out[i].As = nil
			continue
		}
		if laid.As == nil || laid.As.Rank != natural {
			return Meld{}, false
		}
		out[i].As = &As{Rank: natural}
	}
	return Meld{Kind: "book", Cards: out}, true
}

func run(cards []LaidCard, wild Rank) (Meld, bool) {
	if len(cards) < 3 {
		return Meld{}, false
	}
	var suit Suit
	indexes := make([]int, len(cards))
	for i, laid := range cards {
		if !laid.Card.Valid() {
			return Meld{}, false
		}
		if laid.Card.Wild(wild) {
			if laid.As == nil || !rankOK(laid.As.Rank) || !suitOK(laid.As.Suit) {
				return Meld{}, false
			}
			if suit == "" {
				suit = laid.As.Suit
			} else if laid.As.Suit != suit {
				return Meld{}, false
			}
			indexes[i], _ = rankIndex(laid.As.Rank)
			continue
		}
		if suit == "" {
			suit = laid.Card.Suit
		} else if laid.Card.Suit != suit {
			return Meld{}, false
		}
		indexes[i], _ = rankIndex(laid.Card.Rank)
	}
	if suit == "" {
		return Meld{}, false
	}
	low, high := indexes[0], indexes[0]
	seen := map[int]bool{}
	for _, index := range indexes {
		if seen[index] {
			return Meld{}, false
		}
		seen[index] = true
		if index < low {
			low = index
		}
		if index > high {
			high = index
		}
	}
	if high-low+1 != len(cards) {
		return Meld{}, false
	}
	ordered := make([]LaidCard, len(cards))
	for i, laid := range cards {
		ordered[indexes[i]-low] = laid
		if laid.Card.Wild(wild) {
			ordered[indexes[i]-low].As = &As{Rank: laid.As.Rank, Suit: suit}
		} else {
			ordered[indexes[i]-low].As = nil
		}
	}
	return Meld{Kind: "run", Cards: ordered}, true
}

func take(hand []Card, card Card) ([]Card, bool) {
	for i, held := range hand {
		if held == card {
			return append(append([]Card(nil), hand[:i]...), hand[i+1:]...), true
		}
	}
	return hand, false
}

func commit(snap *Snapshot, fn func(*Snapshot) error) error {
	next := snap.clone()
	if err := fn(&next); err != nil {
		return err
	}
	*snap = next
	return nil
}

func (s Snapshot) clone() Snapshot {
	out := s
	out.Hands[0] = append([]Card(nil), s.Hands[0]...)
	out.Hands[1] = append([]Card(nil), s.Hands[1]...)
	out.Stock = append([]Card(nil), s.Stock...)
	out.Discard = append([]Card(nil), s.Discard...)
	out.Melds[0] = cloneMelds(s.Melds[0])
	out.Melds[1] = cloneMelds(s.Melds[1])
	if s.WentOut != nil {
		seat := *s.WentOut
		out.WentOut = &seat
	}
	return out
}

func cloneMelds(melds []Meld) []Meld {
	if melds == nil {
		return nil
	}
	out := make([]Meld, len(melds))
	for i, meld := range melds {
		out[i] = meld
		out[i].Cards = append([]LaidCard(nil), meld.Cards...)
	}
	return out
}
