package game

import "fmt"

const (
	endWentOut   = "went_out"
	endStalemate = "stalemate"
)

// HandScore is one player's score for a finished hand.
// Net is Laid minus Deadwood and may be negative.
type HandScore struct {
	Laid     int
	Deadwood int
	Net      int
}

// HandResult is a hand that just ended.
// End is "went_out" or "stalemate". WentOut is nil for a stalemate.
// A nil *HandResult from a move means the hand continues.
type HandResult struct {
	End     string
	WentOut *Seat
	Scores  [2]HandScore
}

var errMeld = fmt.Errorf("illegal meld")

// StartHand deals one hand from order. The lead hand goes to the other
// seat, the dealer hand goes to dealer, and that other seat leads.
// Melds is an empty slice. The result passes Validate.
func StartHand(dealer Seat, order []Card) (Snapshot, error) {
	if !dealer.Valid() {
		return Snapshot{}, fmt.Errorf("start hand: invalid dealer")
	}
	lead, dealerHand, opening, stock, err := Deal(order)
	if err != nil {
		return Snapshot{}, err
	}
	leader := dealer.Other()
	snap := Snapshot{
		Stock:      stock,
		Discard:    []Card{opening},
		Melds:      []Meld{},
		Dealer:     dealer,
		Turn:       leader,
		Phase:      PhaseDraw,
		DrawSource: SourceNone,
	}
	snap.Hands[leader] = lead
	snap.Hands[dealer] = dealerHand
	if err := snap.Validate(); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// DrawStock takes the next stock card. An empty stock and an empty
// discard end the hand as a stalemate. An empty stock with cards still
// in the discard is rejected.
func DrawStock(snap *Snapshot) (*HandResult, error) {
	return commit(snap, func(s *Snapshot) (*HandResult, error) {
		if err := requireDraw(s); err != nil {
			return nil, err
		}
		if ended, result := noCardToDraw(s); ended {
			return result, nil
		}
		if len(s.Stock) == 0 {
			return nil, fmt.Errorf("draw stock: stock is empty")
		}
		card := s.Stock[0]
		s.Stock = s.Stock[1:]
		s.Hands[s.Turn] = append(s.Hands[s.Turn], card)
		s.Drawn = []Card{card}
		s.DrawSource = SourceStock
		s.Obligation = nil
		s.Phase = PhasePlay
		s.Stats[s.Turn].StockDraws++
		s.Undo = nil
		return nil, nil
	})
}

// DrawTop takes the current top discard. It creates no obligation.
func DrawTop(snap *Snapshot) (*HandResult, error) {
	return commit(snap, func(s *Snapshot) (*HandResult, error) {
		if err := requireDraw(s); err != nil {
			return nil, err
		}
		if ended, result := noCardToDraw(s); ended {
			return result, nil
		}
		if len(s.Discard) == 0 {
			return nil, fmt.Errorf("draw top: discard is empty")
		}
		remember(s, "draw")
		top := s.Discard[len(s.Discard)-1]
		s.Discard = cloneCardsKeep(s.Discard[:len(s.Discard)-1])
		s.Hands[s.Turn] = append(s.Hands[s.Turn], top)
		s.Drawn = []Card{top}
		s.DrawSource = SourceDiscard
		s.Obligation = nil
		s.Phase = PhasePlay
		s.Stats[s.Turn].DiscardDraws++
		s.Stats[s.Turn].DiscardCards++
		return nil, nil
	})
}

// DrawDeep takes Discard[index] and every card above it. Index 0 is the
// oldest card. The chosen card is strictly under the top, becomes the
// obligation, and is Drawn's last card. Drawn[0] is the old top.
// The pile is left unchanged when the obligation cannot be laid while
// still keeping a card to discard.
func DrawDeep(snap *Snapshot, index int) (*HandResult, error) {
	return commit(snap, func(s *Snapshot) (*HandResult, error) {
		if err := requireDraw(s); err != nil {
			return nil, err
		}
		if ended, result := noCardToDraw(s); ended {
			return result, nil
		}
		if index < 0 || index >= len(s.Discard)-1 {
			return nil, fmt.Errorf("draw deep: index")
		}
		pre := cloneCardsKeep(s.Hands[s.Turn])
		slice := cloneCardsKeep(s.Discard[index:])
		post := make([]Card, 0, len(pre)+len(slice))
		post = append(post, pre...)
		post = append(post, slice...)
		obligation := slice[0]
		if !obligationCanBeLaid(s.Melds, s.Opened[s.Turn], pre, post, obligation) {
			return nil, fmt.Errorf("draw deep: obligation cannot be laid")
		}
		remember(s, "draw")
		drawn := reverseCards(slice)
		s.Discard = cloneCardsKeep(s.Discard[:index])
		s.Hands[s.Turn] = append(append([]Card{}, pre...), drawn...)
		s.Drawn = drawn
		card := obligation
		s.Obligation = &card
		s.DrawSource = SourceDiscard
		s.Phase = PhasePlay
		s.Stats[s.Turn].DiscardDraws++
		s.Stats[s.Turn].DiscardCards += len(slice)
		return nil, nil
	})
}

// LayNew lays a new set or run from the turn hand. The cards may arrive
// in any order. A new meld opens the turn player. A lay that would empty
// the hand is rejected while the stock still has cards. When the stock is
// empty, that lay ends the turn with no discard. While an obligation is
// outstanding and the player has not opened, the meld must include that
// card or use none of the cards drawn this turn.
func LayNew(snap *Snapshot, cards []Card) (*HandResult, error) {
	return commit(snap, func(s *Snapshot) (*HandResult, error) {
		if err := requirePlay(s); err != nil {
			return nil, err
		}
		remember(s, "lay")
		if len(cards) < 3 || !distinctCards(cards) {
			return nil, fmt.Errorf("lay new: cards")
		}
		if !cardsInHand(s.Hands[s.Turn], cards) {
			return nil, fmt.Errorf("lay new: not in hand")
		}
		formed, ok := shapeOf(cards)
		if !ok {
			return nil, fmt.Errorf("lay new: not a set or run")
		}
		if !s.Opened[s.Turn] && s.Obligation != nil {
			includes := containsCard(cards, *s.Obligation)
			if !includes && usesDrawnCard(cards, s.Drawn) {
				return nil, fmt.Errorf("lay new: opening meld must not use the draw")
			}
		}
		empties := len(s.Hands[s.Turn]) == len(cards)
		if empties && len(s.Stock) > 0 {
			return nil, fmt.Errorf("lay new: hand would be empty")
		}
		next, err := removeCards(s.Hands[s.Turn], cards)
		if err != nil {
			return nil, err
		}
		s.Hands[s.Turn] = next
		s.Melds = append(s.Melds, Meld{
			Kind:  formed.kind,
			Cards: laidCards(formed.cards, s.Turn),
		})
		s.LaidPoints[s.Turn] += pointsOf(cards)
		// Opening happens before the obligation is rechecked, so the meld
		// just laid is a legal place to add that card.
		s.Opened[s.Turn] = true
		if err := releaseOrKeepObligation(s, cards); err != nil {
			return nil, err
		}
		if empties {
			return endEmptyLay(s)
		}
		return nil, nil
	})
}

// LayOn adds cards to an existing meld. The request order is kept when
// each card is a legal addition in that order. Otherwise the cards are
// arranged into an order that makes each one legal at the moment it is
// played. A layoff does not open the player. Points go to the player who
// lays the card.
func LayOn(snap *Snapshot, meldIndex int, cards []Card) (*HandResult, error) {
	return commit(snap, func(s *Snapshot) (*HandResult, error) {
		if err := requirePlay(s); err != nil {
			return nil, err
		}
		remember(s, "lay")
		if !s.Opened[s.Turn] {
			return nil, fmt.Errorf("lay on: player has not opened")
		}
		if meldIndex < 0 || meldIndex >= len(s.Melds) {
			return nil, fmt.Errorf("lay on: meld")
		}
		if len(cards) == 0 || !distinctCards(cards) {
			return nil, fmt.Errorf("lay on: cards")
		}
		if !cardsInHand(s.Hands[s.Turn], cards) {
			return nil, fmt.Errorf("lay on: not in hand")
		}
		for _, card := range cards {
			if runBlocked(s, meldIndex, card) {
				return nil, fmt.Errorf("lay on: blocked")
			}
		}
		ordered, ok := layOrder(s.Melds[meldIndex], cards, s.Turn)
		if !ok {
			return nil, fmt.Errorf("lay on: illegal addition")
		}
		cards = ordered
		trial := Meld{
			Kind:  s.Melds[meldIndex].Kind,
			Cards: cloneLaid(s.Melds[meldIndex].Cards),
		}
		for _, card := range cards {
			if err := addCardToMeld(&trial, card, s.Turn); err != nil {
				return nil, fmt.Errorf("lay on: illegal addition")
			}
		}
		empties := len(s.Hands[s.Turn]) == len(cards)
		if empties && len(s.Stock) > 0 {
			return nil, fmt.Errorf("lay on: hand would be empty")
		}
		next, err := removeCards(s.Hands[s.Turn], cards)
		if err != nil {
			return nil, err
		}
		s.Hands[s.Turn] = next
		s.Melds[meldIndex] = trial
		s.LaidPoints[s.Turn] += pointsOf(cards)
		s.RunBlocks = append(s.RunBlocks, blocksFromSetChoice(s, meldIndex, cards)...)
		if err := releaseOrKeepObligation(s, cards); err != nil {
			return nil, err
		}
		if empties {
			return endEmptyLay(s)
		}
		return nil, nil
	})
}

// layOrder returns cards in an order that can be added to meld one at a
// time. The request order is kept when it already fits. Otherwise each
// step takes the first remaining card that extends the meld as it stands.
func layOrder(meld Meld, cards []Card, by Seat) ([]Card, bool) {
	if fitsLayOrder(meld, cards, by) {
		return append([]Card(nil), cards...), true
	}
	remaining := append([]Card(nil), cards...)
	ordered := make([]Card, 0, len(cards))
	trial := Meld{Kind: meld.Kind, Cards: cloneLaid(meld.Cards)}
	for len(remaining) > 0 {
		placed := -1
		for i, card := range remaining {
			next := Meld{Kind: trial.Kind, Cards: cloneLaid(trial.Cards)}
			if addCardToMeld(&next, card, by) != nil {
				continue
			}
			trial = next
			placed = i
			break
		}
		if placed < 0 {
			return nil, false
		}
		ordered = append(ordered, remaining[placed])
		remaining = append(remaining[:placed], remaining[placed+1:]...)
	}
	return ordered, true
}

func fitsLayOrder(meld Meld, cards []Card, by Seat) bool {
	trial := Meld{Kind: meld.Kind, Cards: cloneLaid(meld.Cards)}
	for _, card := range cards {
		if addCardToMeld(&trial, card, by) != nil {
			return false
		}
	}
	return true
}

// endEmptyLay finishes a lay that used the last cards while the stock is empty.
// The player does not discard and has not gone out. If the discard pile is
// also empty, the next player has no card to draw and the hand is a stalemate.
func endEmptyLay(s *Snapshot) (*HandResult, error) {
	if len(s.Stock) > 0 || len(s.Hands[s.Turn]) != 0 {
		return nil, fmt.Errorf("lay: hand would be empty")
	}
	s.Stats[s.Turn].Turns++
	if len(s.Discard) == 0 {
		return &HandResult{End: endStalemate, Scores: scoreSnapshot(s)}, nil
	}
	passTurn(s)
	return nil, nil
}

// Discard discards one card from the turn hand and ends the turn.
// The discard is illegal while an obligation is still in hand.
// Discarding the same card just taken from the top of the discard is a
// pass when the stock is empty. While the stock still has cards, that
// discard is an ordinary turn and clears the consecutive-pass count.
// Discarding the last card goes out. That card scores nothing.
func Discard(snap *Snapshot, card Card) (*HandResult, error) {
	return commit(snap, func(s *Snapshot) (*HandResult, error) {
		if err := requirePlay(s); err != nil {
			return nil, err
		}
		if s.Obligation != nil {
			return nil, fmt.Errorf("discard: obligation is not on the table")
		}
		if !containsCard(s.Hands[s.Turn], card) {
			return nil, fmt.Errorf("discard: card not in hand")
		}
		remember(s, "discard")
		playable := cardCouldBeLaid(s, card)
		sameCard := s.DrawSource == SourceDiscard && len(s.Drawn) == 1 && card == s.Drawn[0]
		pass := sameCard && len(s.Stock) == 0
		next, err := removeCards(s.Hands[s.Turn], []Card{card})
		if err != nil {
			return nil, err
		}
		s.Hands[s.Turn] = next
		s.Discard = append(cloneCardsKeep(s.Discard), card)
		s.Stats[s.Turn].Turns++
		if playable {
			s.Stats[s.Turn].PlayableDiscards++
		}
		if len(next) == 0 {
			seat := s.Turn
			return &HandResult{
				End:     endWentOut,
				WentOut: &seat,
				Scores:  scoreSnapshot(s),
			}, nil
		}
		if pass {
			if s.PrevPass {
				return &HandResult{End: endStalemate, Scores: scoreSnapshot(s)}, nil
			}
			s.PrevPass = true
			passTurn(s)
			return nil, nil
		}
		s.PrevPass = false
		passTurn(s)
		return nil, nil
	})
}

func requireDraw(s *Snapshot) error {
	if !s.Turn.Valid() {
		return fmt.Errorf("draw: turn")
	}
	if s.Phase != PhaseDraw {
		return fmt.Errorf("draw: wrong phase")
	}
	return nil
}

func requirePlay(s *Snapshot) error {
	if !s.Turn.Valid() {
		return fmt.Errorf("play: turn")
	}
	if s.Phase != PhasePlay {
		return fmt.Errorf("play: wrong phase")
	}
	return nil
}

func noCardToDraw(s *Snapshot) (bool, *HandResult) {
	if len(s.Stock) == 0 && len(s.Discard) == 0 {
		return true, &HandResult{End: endStalemate, Scores: scoreSnapshot(s)}
	}
	return false, nil
}

func releaseOrKeepObligation(s *Snapshot, laid []Card) error {
	if s.Obligation == nil {
		return nil
	}
	if containsCard(laid, *s.Obligation) {
		s.Obligation = nil
		return nil
	}
	if !obligationStillPossible(s) {
		return fmt.Errorf("lay: obligation can no longer be laid")
	}
	return nil
}

func obligationStillPossible(s *Snapshot) bool {
	if s.Obligation == nil {
		return true
	}
	hand := s.Hands[s.Turn]
	// Before the first lay, cards that were not drawn are the pre-draw hand.
	// After an opening lay the player is open, and attachment uses the
	// melds now on the table.
	preDraw := subtract(hand, s.Drawn)
	return obligationCanBeLaid(s.Melds, s.Opened[s.Turn], preDraw, hand, *s.Obligation)
}

func passTurn(s *Snapshot) {
	s.Phase = PhaseDraw
	s.Turn = s.Turn.Other()
	s.Obligation = nil
	s.DrawSource = SourceNone
	s.Drawn = nil
}

func scoreSnapshot(s *Snapshot) [2]HandScore {
	var scores [2]HandScore
	for seat := 0; seat < 2; seat++ {
		deadwood := 0
		for _, card := range s.Hands[seat] {
			deadwood += card.Points()
		}
		laid := s.LaidPoints[seat]
		scores[seat] = HandScore{
			Laid:     laid,
			Deadwood: deadwood,
			Net:      laid - deadwood,
		}
	}
	return scores
}

func pointsOf(cards []Card) int {
	total := 0
	for _, card := range cards {
		total += card.Points()
	}
	return total
}

func cardsInHand(hand, cards []Card) bool {
	for _, card := range cards {
		if !containsCard(hand, card) {
			return false
		}
	}
	return true
}

func removeCards(hand, cards []Card) ([]Card, error) {
	next := cloneCardsKeep(hand)
	for _, card := range cards {
		cut, ok := removeOne(next, card)
		if !ok {
			return nil, fmt.Errorf("missing card")
		}
		next = cut
	}
	return next, nil
}

func removeOne(hand []Card, card Card) ([]Card, bool) {
	for i, have := range hand {
		if have != card {
			continue
		}
		out := make([]Card, 0, len(hand)-1)
		out = append(out, hand[:i]...)
		out = append(out, hand[i+1:]...)
		return out, true
	}
	return nil, false
}

func reverseCards(cards []Card) []Card {
	out := make([]Card, len(cards))
	for i, card := range cards {
		out[len(cards)-1-i] = card
	}
	return out
}

func runBlocked(s *Snapshot, meldIndex int, card Card) bool {
	if meldIndex < 0 || meldIndex >= len(s.Melds) || s.Melds[meldIndex].Kind != MeldRun {
		return false
	}
	for _, block := range s.RunBlocks {
		if block.Meld == meldIndex && block.Card == card {
			return true
		}
	}
	return false
}

// blocksFromSetChoice records the next run card when this lay puts a card
// on the other player's set and that card could also have extended one of
// that player's runs. The runs are read as they were before the lay.
func blocksFromSetChoice(s *Snapshot, meldIndex int, cards []Card) []RunBlock {
	if meldIndex < 0 || meldIndex >= len(s.Melds) {
		return nil
	}
	set := s.Melds[meldIndex]
	if set.Kind != MeldSet || set.Owner() != s.Turn.Other() {
		return nil
	}
	var out []RunBlock
	for _, card := range cards {
		for i, meld := range s.Melds {
			if meld.Kind != MeldRun || meld.Owner() != s.Turn.Other() {
				continue
			}
			blocked, ok := nextRunCard(meld, card)
			if !ok || blockListed(s.RunBlocks, i, blocked) || blockListed(out, i, blocked) {
				continue
			}
			out = append(out, RunBlock{Meld: i, Card: blocked})
		}
	}
	return out
}

func blockListed(blocks []RunBlock, meld int, card Card) bool {
	for _, block := range blocks {
		if block.Meld == meld && block.Card == card {
			return true
		}
	}
	return false
}

// nextRunCard is the rank just past card when card would extend run.
// A high ace has no next card. A low ace has no previous card.
func nextRunCard(run Meld, card Card) (Card, bool) {
	if run.Kind != MeldRun || len(run.Cards) == 0 || card.Suit != run.Cards[0].Card.Suit {
		return Card{}, false
	}
	trial := Meld{Kind: run.Kind, Cards: cloneLaid(run.Cards)}
	if addCardToMeld(&trial, card, Seat0) != nil {
		return Card{}, false
	}
	low, high, ok := runBounds(run)
	if !ok || card.Rank == Ace {
		return Card{}, false
	}
	idx, valid := card.Rank.Index()
	if !valid {
		return Card{}, false
	}
	next := -1
	switch {
	case idx == high+1:
		next = idx + 1
	case idx == low-1:
		next = idx - 1
	default:
		return Card{}, false
	}
	return cardForPos(card.Suit, next)
}

// remember keeps the table from before a lay or a discard.
// The copy has no undo stack of its own. The frames already stored stay
// on s, under the new one.
func remember(s *Snapshot, kind string) {
	src := *s
	src.Undo = nil
	s.Undo = append(s.Undo, UndoFrame{By: s.Turn, Kind: kind, Before: cloneSnapshot(src)})
}

// cardCouldBeLaid reports whether card can be part of a legal lay right now
// and still leave a card to discard.
func cardCouldBeLaid(s *Snapshot, card Card) bool {
	hand := s.Hands[s.Turn]
	if len(hand) < 2 || !containsCard(hand, card) {
		return false
	}
	if hasNewMeldIncluding(hand, card) {
		return true
	}
	if !s.Opened[s.Turn] {
		return false
	}
	for i := range s.Melds {
		if runBlocked(s, i, card) {
			continue
		}
		trial := Meld{Kind: s.Melds[i].Kind, Cards: cloneLaid(s.Melds[i].Cards)}
		if addCardToMeld(&trial, card, s.Turn) == nil {
			return true
		}
	}
	return false
}

// Undo reverses the latest lay, discard, or discard-pile draw for seat.
// A lay undoes only during that player's play step. A discard undoes only
// while the other player has not drawn. A discard-pile draw undoes only
// while it is still that player's latest action. A hand that already
// ended is left as it is.
func Undo(snap *Snapshot, seat Seat) error {
	if snap == nil || !seat.Valid() || len(snap.Undo) == 0 {
		return fmt.Errorf("undo")
	}
	top := snap.Undo[len(snap.Undo)-1]
	if top.By != seat || !canUndo(*snap, top) {
		return fmt.Errorf("undo")
	}
	restored := cloneSnapshot(top.Before)
	restored.Undo = cloneUndo(snap.Undo[:len(snap.Undo)-1])
	if err := restored.Validate(); err != nil {
		return err
	}
	*snap = restored
	return nil
}

// UndoOffer is "lay", "discard", or "draw" when seat may undo the latest action.
func (s Snapshot) UndoOffer(seat Seat) string {
	if !seat.Valid() || len(s.Undo) == 0 {
		return ""
	}
	top := s.Undo[len(s.Undo)-1]
	if top.By != seat || !canUndo(s, top) {
		return ""
	}
	return top.Kind
}

func canUndo(s Snapshot, top UndoFrame) bool {
	switch top.Kind {
	case "lay":
		if s.Phase == PhasePlay && s.Turn == top.By {
			return true
		}
		// The lay used the last cards and ended the turn without a discard.
		return s.Phase == PhaseDraw && s.Turn == top.By.Other() && len(s.Hands[top.By]) == 0
	case "discard":
		return s.Phase == PhaseDraw && s.Turn == top.By.Other()
	case "draw":
		return s.Phase == PhasePlay && s.Turn == top.By
	default:
		return false
	}
}

// commit mutates a clone and publishes it only when the move is legal.
func commit(snap *Snapshot, fn func(*Snapshot) (*HandResult, error)) (*HandResult, error) {
	if snap == nil {
		return nil, fmt.Errorf("nil snapshot")
	}
	next := cloneSnapshot(*snap)
	result, err := fn(&next)
	if err != nil {
		return nil, err
	}
	*snap = next
	return result, nil
}

func cloneSnapshot(s Snapshot) Snapshot {
	out := s
	out.Hands[0] = cloneCardsKeep(s.Hands[0])
	out.Hands[1] = cloneCardsKeep(s.Hands[1])
	out.Stock = cloneCardsKeep(s.Stock)
	out.Discard = cloneCardsKeep(s.Discard)
	out.Drawn = cloneCardsKeep(s.Drawn)
	if s.Melds == nil {
		out.Melds = nil
	} else {
		out.Melds = make([]Meld, len(s.Melds))
		for i, meld := range s.Melds {
			out.Melds[i] = Meld{Kind: meld.Kind, Cards: cloneLaid(meld.Cards)}
		}
	}
	if s.Obligation != nil {
		card := *s.Obligation
		out.Obligation = &card
	}
	if s.RunBlocks == nil {
		out.RunBlocks = nil
	} else {
		out.RunBlocks = append([]RunBlock(nil), s.RunBlocks...)
	}
	out.Undo = cloneUndo(s.Undo)
	return out
}

func cloneUndo(frames []UndoFrame) []UndoFrame {
	if len(frames) == 0 {
		return nil
	}
	out := make([]UndoFrame, len(frames))
	for i, frame := range frames {
		src := frame.Before
		src.Undo = nil
		out[i] = UndoFrame{By: frame.By, Kind: frame.Kind, Before: cloneSnapshot(src)}
	}
	return out
}

func cloneCardsKeep(cards []Card) []Card {
	if cards == nil {
		return nil
	}
	out := make([]Card, len(cards))
	copy(out, cards)
	return out
}

func cloneLaid(cards []LaidCard) []LaidCard {
	if cards == nil {
		return nil
	}
	out := make([]LaidCard, len(cards))
	copy(out, cards)
	return out
}
