package game

import (
	"fmt"
	"strings"
)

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

// RunBlock is one card that cannot be added to one run for the rest of the hand.
// Meld is the index of that run in Snapshot.Melds.
type RunBlock struct {
	Meld int  `json:"meld"`
	Card Card `json:"card"`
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
// running total of cards that seat has laid in this hand. RunBlocks are
// cards that cannot be added to one run for the rest of the hand, after
// a player laid the previous rank on a set instead of that run.
// Stats count draws, playable discards, and completed turns for the hand.
// Undo is the lays, the discard, and a discard-pile draw that can still
// be reversed. Each frame holds the snapshot from before that action,
// without its own undo stack.
//
// This shape is the foundation contract. Add a field only on
// cursor/game-foundation, and only when rules.md requires it.
type Snapshot struct {
	Hands      [2][]Card    `json:"hands"`
	Stock      []Card       `json:"stock"`
	Discard    []Card       `json:"discard"`
	Melds      []Meld       `json:"melds"`
	Dealer     Seat         `json:"dealer"`
	Turn       Seat         `json:"turn"`
	Phase      Phase        `json:"phase"`
	Opened     [2]bool      `json:"opened"`
	LaidPoints [2]int       `json:"laidPoints"`
	PrevPass   bool         `json:"prevPass"`
	Obligation *Card        `json:"obligation"`
	DrawSource Source       `json:"drawSource"`
	Drawn      []Card       `json:"drawn"`
	RunBlocks  []RunBlock   `json:"runBlocks,omitempty"`
	Stats      [2]SeatStats `json:"stats"`
	Undo       []UndoFrame  `json:"undo,omitempty"`
}

// SeatStats is one player's count for the hand in progress.
// StockDraws and DiscardDraws count draw actions. A deeper draw is one
// DiscardDraws and several DiscardCards. PlayableDiscards counts discards
// that could still have been laid. Turns counts completed turns, including
// the discard that goes out.
type SeatStats struct {
	StockDraws       int `json:"stockDraws"`
	DiscardDraws     int `json:"discardDraws"`
	DiscardCards     int `json:"discardCards"`
	PlayableDiscards int `json:"playableDiscards"`
	Turns            int `json:"turns"`
}

// UndoFrame is one lay, discard, or discard-pile draw that can still be reversed.
// Kind is "lay", "discard", or "draw". Before is the table before that action.
type UndoFrame struct {
	By     Seat     `json:"by"`
	Kind   string   `json:"kind"`
	Before Snapshot `json:"before"`
}

// HandMarks names the cards just drawn, so the table can point at them.
// It is display data for the player who drew. It is not part of the public JSON.
type HandMarks struct {
	Drawn []Card
}

// DrawMark is 1-based when card was taken on this turn, in draw order.
// The last mark of a deeper draw is the obligation card. Zero means the
// card was already in the hand.
func (h HandMarks) DrawMark(card Card) int {
	for i, drawn := range h.Drawn {
		if drawn == card {
			return i + 1
		}
	}
	return 0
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
	for _, stats := range s.Stats {
		if stats.StockDraws < 0 || stats.DiscardDraws < 0 || stats.DiscardCards < 0 || stats.PlayableDiscards < 0 || stats.Turns < 0 {
			return fmt.Errorf("snapshot: stats")
		}
	}
	for _, frame := range s.Undo {
		if !frame.By.Valid() || (frame.Kind != "lay" && frame.Kind != "discard" && frame.Kind != "draw") {
			return fmt.Errorf("snapshot: undo")
		}
	}
	if err := validateMelds(s.Melds); err != nil {
		return err
	}
	for _, block := range s.RunBlocks {
		if block.Meld < 0 || block.Meld >= len(s.Melds) || s.Melds[block.Meld].Kind != MeldRun || !block.Card.Valid() {
			return fmt.Errorf("snapshot: run block")
		}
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

// PlayZone is one seat's melds as the table draws them.
// Groups are melds that seat started. Singles are cards that seat
// laid onto a meld the other seat started. This is display only.
// Index on each piece is the meld's place in PublicView.Melds.
type PlayZone struct {
	Groups  []ShownMeld
	Singles []SingleLay
}

// ShownMeld is a meld a seat started, plus its public index.
type ShownMeld struct {
	Meld
	Index int
}

// SingleLay is the cards one seat laid onto one meld they did not start.
// Cards from the same meld stay together. Index is that meld's public index.
type SingleLay struct {
	Index int
	Kind  MeldKind
	Cards []LaidCard
}

// Zone groups the public melds for the seat that should see them.
// A meld stays with the seat that started it. A card laid onto the
// other seat's meld is returned alone, not as another copy of that meld.
func (v PublicView) Zone(seat Seat) PlayZone {
	var zone PlayZone
	for i, meld := range v.Melds {
		if meld.Owner() == seat {
			zone.Groups = append(zone.Groups, ShownMeld{Meld: meld, Index: i})
			continue
		}
		var cards []LaidCard
		for _, laid := range meld.OtherCards() {
			if laid.By == seat {
				cards = append(cards, laid)
			}
		}
		if len(cards) > 0 {
			zone.Singles = append(zone.Singles, SingleLay{Index: i, Kind: meld.Kind, Cards: cards})
		}
	}
	if zone.Groups == nil {
		zone.Groups = []ShownMeld{}
	}
	if zone.Singles == nil {
		zone.Singles = []SingleLay{}
	}
	return zone
}

// ZoneDraw is one seat's melds plus that viewer's run direction.
// HighLeft shows a run with its highest card on the left. The stored
// meld stays low-to-high.
type ZoneDraw struct {
	PlayZone
	HighLeft bool
}

// DrawnZone groups melds for seat and remembers the viewer's run direction.
func (v PublicView) DrawnZone(seat Seat, highLeft bool) ZoneDraw {
	return ZoneDraw{PlayZone: v.Zone(seat), HighLeft: highLeft}
}

// Faces is the starter's cards in the order this viewer should see.
// A run may be reversed. A set stays in stored order. CardList is unchanged.
func (z ZoneDraw) Faces(m ShownMeld) []LaidCard {
	cards := m.OwnCards()
	if !z.HighLeft || m.Kind != MeldRun {
		return cards
	}
	out := make([]LaidCard, len(cards))
	for i := range cards {
		out[len(cards)-1-i] = cards[i]
	}
	return out
}

// Owner is the seat that started this meld.
// The opening lay is one contiguous block. Later cards are added at
// the ends, so the starter is the longest same-seat block. An equal
// length prefers the block nearer the middle, then the earlier block.
func (m Meld) Owner() Seat {
	if len(m.Cards) == 0 {
		return Seat0
	}
	bestStart, bestN := 0, 1
	bestSeat := m.Cards[0].By
	for i := 0; i < len(m.Cards); {
		j := i + 1
		for j < len(m.Cards) && m.Cards[j].By == m.Cards[i].By {
			j++
		}
		n := j - i
		if betterOwnerBlock(i, n, bestStart, bestN, len(m.Cards)) {
			bestStart, bestN, bestSeat = i, n, m.Cards[i].By
		}
		i = j
	}
	return bestSeat
}

func betterOwnerBlock(start, n, bestStart, bestN, length int) bool {
	if n != bestN {
		return n > bestN
	}
	center := length - 1
	dist := absInt(2*start + n - 1 - center)
	bestDist := absInt(2*bestStart + bestN - 1 - center)
	if dist != bestDist {
		return dist < bestDist
	}
	return start < bestStart
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// OwnCards returns the cards laid by the seat that started the meld,
// in meld order.
func (m Meld) OwnCards() []LaidCard {
	owner := m.Owner()
	out := make([]LaidCard, 0, len(m.Cards))
	for _, laid := range m.Cards {
		if laid.By == owner {
			out = append(out, laid)
		}
	}
	return out
}

// OtherCards returns cards the other seat laid onto this meld, in meld order.
func (m Meld) OtherCards() []LaidCard {
	owner := m.Owner()
	out := make([]LaidCard, 0, len(m.Cards))
	for _, laid := range m.Cards {
		if laid.By != owner {
			out = append(out, laid)
		}
	}
	return out
}

// CardList is the full meld, in order, for the browser's layoff check.
// Splitting the visible cards must not drop a card from that check.
func (m Meld) CardList() string {
	parts := make([]string, len(m.Cards))
	for i, laid := range m.Cards {
		parts[i] = string(laid.Card.Suit) + ":" + string(laid.Card.Rank)
	}
	return strings.Join(parts, " ")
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
