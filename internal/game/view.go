package game

import "fmt"

// Seat is a place at the table. Seat 0 and seat 1 are the only seats.
// Play-session totals and lifetime totals are indexed by seat.
type Seat int

const (
	Seat0 Seat = 0
	Seat1 Seat = 1
)

// Valid reports whether s is a seat at this table.
func (s Seat) Valid() bool {
	return s == Seat0 || s == Seat1
}

// Other returns the opposite seat.
func (s Seat) Other() Seat {
	return s ^ 1
}

// Phase is the step of the current turn.
// PhaseDraw means the player must draw.
// PhasePlay means the player has drawn and may lay, then must discard.
type Phase string

const (
	PhaseDraw Phase = "draw"
	PhasePlay Phase = "play"
)

// Source is where the current turn's draw came from.
// It is empty during PhaseDraw.
type Source string

const (
	SourceNone    Source = ""
	SourceStock   Source = "stock"
	SourceDiscard Source = "discard"
)

// MeldKind is a set or a run.
type MeldKind string

const (
	MeldSet MeldKind = "set"
	MeldRun MeldKind = "run"
)

// LaidCard is one card on the table and the seat that laid it.
// The player who lays a card is the player who scores it.
type LaidCard struct {
	Card Card `json:"card"`
	By   Seat `json:"by"`
}

// Meld is a set or a run on the table.
// Run cards are stored from the low end to the high end. A low ace is
// the first card. A high ace is the last card.
type Meld struct {
	Kind  MeldKind   `json:"kind"`
	Cards []LaidCard `json:"cards"`
}

// PublicView is the table as one player is allowed to see it.
// It is safe to send to that player's browser.
//
// Discard is ordered oldest first. The last element is the top card.
// Melds are in the order they were started. SessionTotals and
// LifetimeTotals are indexed by seat. Obligation is nil when this turn
// has no obligation card.
//
// This shape is the foundation contract. Add a field only on
// cursor/game-foundation, and only when rules.md requires it.
type PublicView struct {
	You            Seat    `json:"you"`
	YourHand       []Card  `json:"yourHand"`
	OpponentCount  int     `json:"opponentCount"`
	Discard        []Card  `json:"discard"`
	Melds          []Meld  `json:"melds"`
	StockCount     int     `json:"stockCount"`
	Turn           Seat    `json:"turn"`
	Phase          Phase   `json:"phase"`
	Opened         [2]bool `json:"opened"`
	Obligation     *Card   `json:"obligation"`
	SessionTotals  [2]int  `json:"sessionTotals"`
	LifetimeTotals [2]int  `json:"lifetimeTotals"`
}

// Snapshot is the server-only state of the hand in progress.
// It holds both hands and the stock order. It is never sent to a browser.
//
// Stock index 0 is the next card drawn. Discard index 0 is the oldest
// card and the last element is the top. Drawn is the cards taken by the
// current draw, top first, and the last element of a deeper draw is the
// obligation card. Drawn is empty during PhaseDraw. DrawSource is empty
// during PhaseDraw.
//
// PrevPass is true when the previous turn was a pass. LaidPoints is the
// running total of cards that seat has laid in this hand.
//
// This shape is the foundation contract. Add a field only on
// cursor/game-foundation, and only when rules.md requires it.
type Snapshot struct {
	Hands      [2][]Card `json:"hands"`
	Stock      []Card    `json:"stock"`
	Discard    []Card    `json:"discard"`
	Melds      []Meld    `json:"melds"`
	Dealer     Seat      `json:"dealer"`
	Turn       Seat      `json:"turn"`
	Phase      Phase     `json:"phase"`
	Opened     [2]bool   `json:"opened"`
	LaidPoints [2]int    `json:"laidPoints"`
	PrevPass   bool      `json:"prevPass"`
	Obligation *Card     `json:"obligation"`
	DrawSource Source    `json:"drawSource"`
	Drawn      []Card    `json:"drawn"`
}

// Public projects the snapshot for one viewer.
// The result omits the other hand and the stock order.
// sessionTotals and lifetimeTotals are indexed by seat.
func (s Snapshot) Public(viewer Seat, sessionTotals, lifetimeTotals [2]int) PublicView {
	opponent := viewer.Other()
	var obligation *Card
	if s.Obligation != nil {
		card := *s.Obligation
		obligation = &card
	}
	return PublicView{
		You:            viewer,
		YourHand:       cloneCards(s.Hands[viewer]),
		OpponentCount:  len(s.Hands[opponent]),
		Discard:        cloneCards(s.Discard),
		Melds:          cloneMelds(s.Melds),
		StockCount:     len(s.Stock),
		Turn:           s.Turn,
		Phase:          s.Phase,
		Opened:         s.Opened,
		Obligation:     obligation,
		SessionTotals:  sessionTotals,
		LifetimeTotals: lifetimeTotals,
	}
}

// Validate checks the structural invariants of a hand in progress.
// It does not judge whether a meld is legal. The rules engine does that.
func (s Snapshot) Validate() error {
	if !s.Dealer.Valid() {
		return fmt.Errorf("snapshot: dealer")
	}
	if !s.Turn.Valid() {
		return fmt.Errorf("snapshot: turn")
	}
	if s.Phase != PhaseDraw && s.Phase != PhasePlay {
		return fmt.Errorf("snapshot: phase")
	}
	for seat, points := range s.LaidPoints {
		if points < 0 {
			return fmt.Errorf("snapshot: laid points for seat %d", seat)
		}
	}
	if err := validateMelds(s.Melds); err != nil {
		return err
	}

	counts := make(map[Card]int, 52)
	add := func(cards []Card) error {
		for _, c := range cards {
			if !c.Valid() {
				return fmt.Errorf("snapshot: invalid card")
			}
			counts[c]++
		}
		return nil
	}
	for _, hand := range s.Hands {
		if err := add(hand); err != nil {
			return err
		}
	}
	if err := add(s.Stock); err != nil {
		return err
	}
	if err := add(s.Discard); err != nil {
		return err
	}
	for _, meld := range s.Melds {
		for _, laid := range meld.Cards {
			if err := add([]Card{laid.Card}); err != nil {
				return err
			}
		}
	}
	for _, c := range NewDeck() {
		if counts[c] != 1 {
			return fmt.Errorf("snapshot: card %s %s appears %d times", c.Rank, c.Suit, counts[c])
		}
		delete(counts, c)
	}
	if len(counts) != 0 {
		return fmt.Errorf("snapshot: unknown cards")
	}

	switch s.Phase {
	case PhaseDraw:
		if s.Obligation != nil || s.DrawSource != SourceNone || len(s.Drawn) != 0 {
			return fmt.Errorf("snapshot: draw phase still has a draw")
		}
	case PhasePlay:
		if err := validatePlayDraw(s); err != nil {
			return err
		}
	}
	return nil
}

func validatePlayDraw(s Snapshot) error {
	if len(s.Drawn) == 0 {
		return fmt.Errorf("snapshot: play phase has no drawn cards")
	}
	hand := s.Hands[s.Turn]
	for _, drawn := range s.Drawn {
		if !cardWithPlayer(s, drawn) {
			return fmt.Errorf("snapshot: drawn card left the turn")
		}
	}
	switch s.DrawSource {
	case SourceStock:
		if s.Obligation != nil || len(s.Drawn) != 1 {
			return fmt.Errorf("snapshot: stock draw")
		}
	case SourceDiscard:
		if len(s.Drawn) == 1 {
			if s.Obligation != nil {
				return fmt.Errorf("snapshot: top discard has an obligation")
			}
			return nil
		}
		if s.Obligation != nil {
			if s.Drawn[len(s.Drawn)-1] != *s.Obligation {
				return fmt.Errorf("snapshot: obligation is not the deepest card")
			}
			if !containsCard(hand, *s.Obligation) {
				return fmt.Errorf("snapshot: obligation is not in the turn hand")
			}
		}
	default:
		return fmt.Errorf("snapshot: draw source")
	}
	return nil
}

func validateMelds(melds []Meld) error {
	for _, meld := range melds {
		if meld.Kind != MeldSet && meld.Kind != MeldRun {
			return fmt.Errorf("snapshot: meld kind")
		}
		if len(meld.Cards) < 3 {
			return fmt.Errorf("snapshot: meld is shorter than 3")
		}
		for _, laid := range meld.Cards {
			if !laid.By.Valid() || !laid.Card.Valid() {
				return fmt.Errorf("snapshot: laid card")
			}
		}
	}
	return nil
}

func containsCard(cards []Card, want Card) bool {
	for _, c := range cards {
		if c == want {
			return true
		}
	}
	return false
}

// cardWithPlayer reports whether card is still in the turn hand or has
// been laid by that player during the turn. A drawn card may leave the
// hand when it is laid, and the snapshot keeps it in Drawn until discard.
func cardWithPlayer(s Snapshot, card Card) bool {
	if containsCard(s.Hands[s.Turn], card) {
		return true
	}
	for _, meld := range s.Melds {
		for _, laid := range meld.Cards {
			if laid.Card == card && laid.By == s.Turn {
				return true
			}
		}
	}
	return false
}

func cloneCards(cards []Card) []Card {
	if cards == nil {
		return []Card{}
	}
	return append([]Card(nil), cards...)
}

func cloneMelds(melds []Meld) []Meld {
	if melds == nil {
		return []Meld{}
	}
	out := make([]Meld, len(melds))
	for i, meld := range melds {
		out[i] = Meld{
			Kind:  meld.Kind,
			Cards: append([]LaidCard(nil), meld.Cards...),
		}
	}
	return out
}
