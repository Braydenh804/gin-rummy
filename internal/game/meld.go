package game

import "sort"

// shape is a legal new meld: cards stored in table order.
// A set is suit order. A run is low end to high end, preferring a low ace
// when both ace placements describe the same cards.
type shape struct {
	kind  MeldKind
	cards []Card
}

func suitOrder(s Suit) int {
	switch s {
	case Clubs:
		return 0
	case Diamonds:
		return 1
	case Hearts:
		return 2
	case Spades:
		return 3
	default:
		return 4
	}
}

// shapeOf accepts a set or run in any card order.
func shapeOf(cards []Card) (shape, bool) {
	if len(cards) < 3 || !distinctCards(cards) {
		return shape{}, false
	}
	if ordered, ok := orderSet(cards); ok {
		return shape{kind: MeldSet, cards: ordered}, true
	}
	if ordered, ok := orderRun(cards); ok {
		return shape{kind: MeldRun, cards: ordered}, true
	}
	return shape{}, false
}

func orderSet(cards []Card) ([]Card, bool) {
	if len(cards) != 3 && len(cards) != 4 {
		return nil, false
	}
	rank := cards[0].Rank
	if _, ok := rank.Index(); !ok {
		return nil, false
	}
	seen := make(map[Suit]bool, len(cards))
	for _, c := range cards {
		if c.Rank != rank || !c.Suit.Valid() || seen[c.Suit] {
			return nil, false
		}
		seen[c.Suit] = true
	}
	out := append([]Card(nil), cards...)
	sort.Slice(out, func(i, j int) bool {
		return suitOrder(out[i].Suit) < suitOrder(out[j].Suit)
	})
	return out, true
}

// orderRun returns the cards from the low end to the high end.
// Ace-low is tried before ace-high, so a run that can be read either way
// (the whole suit) is stored with the ace at the low end.
func orderRun(cards []Card) ([]Card, bool) {
	if len(cards) < 3 {
		return nil, false
	}
	suit := cards[0].Suit
	if !suit.Valid() {
		return nil, false
	}
	for _, c := range cards[1:] {
		if c.Suit != suit {
			return nil, false
		}
	}
	if ordered, ok := orderRunAce(cards, false); ok {
		return ordered, true
	}
	return orderRunAce(cards, true)
}

func orderRunAce(cards []Card, aceHigh bool) ([]Card, bool) {
	type placed struct {
		card Card
		pos  int
	}
	items := make([]placed, 0, len(cards))
	seen := make(map[int]bool, len(cards))
	for _, c := range cards {
		pos, ok := runPos(c.Rank, aceHigh)
		if !ok || seen[pos] {
			return nil, false
		}
		seen[pos] = true
		items = append(items, placed{card: c, pos: pos})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].pos < items[j].pos
	})
	for i := 1; i < len(items); i++ {
		if items[i].pos != items[i-1].pos+1 {
			return nil, false
		}
	}
	out := make([]Card, len(items))
	for i, item := range items {
		out[i] = item.card
	}
	return out, true
}

// runPos maps a rank onto the line 0..13. Ace is 0, or 13 when aceHigh.
func runPos(rank Rank, aceHigh bool) (int, bool) {
	if rank == Ace {
		if aceHigh {
			return 13, true
		}
		return 0, true
	}
	return rank.Index()
}

// runBounds returns the inclusive ends of a run on the 0..13 line.
// A low ace occupies 0. A high ace occupies 13.
func runBounds(m Meld) (low, high int, ok bool) {
	if m.Kind != MeldRun || len(m.Cards) < 3 {
		return 0, 0, false
	}
	first := m.Cards[0].Card
	last := m.Cards[len(m.Cards)-1].Card
	if first.Suit != last.Suit {
		return 0, 0, false
	}
	if first.Rank == Ace {
		hi, valid := last.Rank.Index()
		if !valid || last.Rank == Ace {
			return 0, 0, false
		}
		return 0, hi, true
	}
	if last.Rank == Ace {
		lo, valid := first.Rank.Index()
		if !valid {
			return 0, 0, false
		}
		return lo, 13, true
	}
	lo, okLo := first.Rank.Index()
	hi, okHi := last.Rank.Index()
	if !okLo || !okHi || hi < lo {
		return 0, 0, false
	}
	return lo, hi, true
}

func cardForPos(suit Suit, pos int) (Card, bool) {
	switch {
	case pos == 0 || pos == 13:
		return Card{Suit: suit, Rank: Ace}, true
	case pos >= 1 && pos <= 12:
		return Card{Suit: suit, Rank: Ranks()[pos]}, true
	default:
		return Card{}, false
	}
}

// addCardToMeld appends or prepends one card that extends the meld by one
// legal step. A set grows only while it has fewer than 4 cards. A run
// grows by exactly one rank at one end. An ace joins a 2 or a king, and
// a run keeps at most one ace. When both ends would take the same ace,
// the low end is used.
func addCardToMeld(m *Meld, card Card, by Seat) error {
	if len(m.Cards) == 0 {
		return errMeld
	}
	switch m.Kind {
	case MeldSet:
		if len(m.Cards) >= 4 {
			return errMeld
		}
		if card.Rank != m.Cards[0].Card.Rank {
			return errMeld
		}
		for _, laid := range m.Cards {
			if laid.Card == card {
				return errMeld
			}
		}
		m.Cards = append(m.Cards, LaidCard{Card: card, By: by})
		return nil
	case MeldRun:
		if card.Suit != m.Cards[0].Card.Suit {
			return errMeld
		}
		low, high, ok := runBounds(*m)
		if !ok {
			return errMeld
		}
		if card.Rank == Ace {
			if low == 0 || high == 13 {
				return errMeld
			}
			if low == 1 {
				m.Cards = append([]LaidCard{{Card: card, By: by}}, m.Cards...)
				return nil
			}
			if high == 12 {
				m.Cards = append(m.Cards, LaidCard{Card: card, By: by})
				return nil
			}
			return errMeld
		}
		idx, valid := card.Rank.Index()
		if !valid {
			return errMeld
		}
		if idx == low-1 {
			m.Cards = append([]LaidCard{{Card: card, By: by}}, m.Cards...)
			return nil
		}
		if idx == high+1 {
			m.Cards = append(m.Cards, LaidCard{Card: card, By: by})
			return nil
		}
		return errMeld
	default:
		return errMeld
	}
}

// obligationCanBeLaid reports whether some legal sequence puts obligation
// on the table and still leaves a card to discard.
// preDraw is the hand before the current draw's cards were added.
// post is the hand those lays would be chosen from.
func obligationCanBeLaid(melds []Meld, opened bool, preDraw, post []Card, obligation Card) bool {
	if !containsCard(post, obligation) {
		return false
	}
	if hasNewMeldIncluding(post, obligation) {
		return true
	}
	if opened {
		return canAttach(melds, post, obligation)
	}
	return hasOpeningThenAdd(melds, preDraw, post, obligation)
}

// hasNewMeldIncluding reports whether post contains a set or run of at
// least 3 that includes obligation and is smaller than the hand, so one
// card remains to discard. Any longer meld can be shrunk to 3.
func hasNewMeldIncluding(hand []Card, obligation Card) bool {
	if len(hand) <= 3 || !containsCard(hand, obligation) {
		return false
	}
	if countRank(hand, obligation.Rank) >= 3 {
		return true
	}
	return runSegment(hand, obligation) >= 3
}

func countRank(hand []Card, rank Rank) int {
	n := 0
	for _, c := range hand {
		if c.Rank == rank {
			n++
		}
	}
	return n
}

// runSegment is the length of the same-suit run around obligation.
// Ace-low and ace-high are separate placements. Positions are 0..13.
func runSegment(hand []Card, obligation Card) int {
	suit := obligation.Suit
	hasAce := false
	for _, c := range hand {
		if c.Suit == suit && c.Rank == Ace {
			hasAce = true
			break
		}
	}
	if obligation.Rank == Ace {
		if !hasAce {
			return 0
		}
		low := segmentLen(hand, suit, 0, 0)
		high := segmentLen(hand, suit, 13, 13)
		if low > high {
			return low
		}
		return high
	}
	idx, ok := obligation.Rank.Index()
	if !ok {
		return 0
	}
	best := segmentLen(hand, suit, idx, -1)
	if hasAce {
		if n := segmentLen(hand, suit, idx, 0); n > best {
			best = n
		}
		if n := segmentLen(hand, suit, idx, 13); n > best {
			best = n
		}
	}
	return best
}

// segmentLen counts the filled run around target. aceAt is 0, 13, or -1
// when the ace in hand is not placed. The ace is placed only if that card
// is actually in the hand.
func segmentLen(hand []Card, suit Suit, target, aceAt int) int {
	pos := make(map[int]bool)
	for _, c := range hand {
		if c.Suit != suit {
			continue
		}
		if c.Rank == Ace {
			if aceAt == 0 || aceAt == 13 {
				pos[aceAt] = true
			}
			continue
		}
		idx, ok := c.Rank.Index()
		if ok {
			pos[idx] = true
		}
	}
	if !pos[target] {
		return 0
	}
	left, right := target, target
	for left > 0 && pos[left-1] {
		left--
	}
	for right < 13 && pos[right+1] {
		right++
	}
	return right - left + 1
}

// canAttach reports whether obligation can be added to a meld already on
// the table, filling the exact ranks between a run end and the card, with
// one card left afterward.
func canAttach(melds []Meld, hand []Card, obligation Card) bool {
	if !containsCard(hand, obligation) {
		return false
	}
	for _, meld := range melds {
		connectors, ok := attachmentConnectors(meld, obligation, hand)
		if !ok {
			continue
		}
		if len(hand) > len(connectors)+1 {
			return true
		}
	}
	return false
}

func attachmentConnectors(meld Meld, obligation Card, hand []Card) ([]Card, bool) {
	switch meld.Kind {
	case MeldSet:
		if len(meld.Cards) == 0 || len(meld.Cards) >= 4 {
			return nil, false
		}
		if meld.Cards[0].Card.Rank != obligation.Rank {
			return nil, false
		}
		return nil, true
	case MeldRun:
		if len(meld.Cards) == 0 || obligation.Suit != meld.Cards[0].Card.Suit {
			return nil, false
		}
		low, high, ok := runBounds(meld)
		if !ok {
			return nil, false
		}
		for _, target := range aceTargets(obligation, low, high) {
			if cards, fit := fillGap(obligation.Suit, low, high, target, hand); fit {
				return cards, true
			}
		}
		return nil, false
	default:
		return nil, false
	}
}

func aceTargets(obligation Card, low, high int) []int {
	if obligation.Rank != Ace {
		idx, ok := obligation.Rank.Index()
		if !ok {
			return nil
		}
		return []int{idx}
	}
	// A run already holding an ace cannot take another, and it cannot wrap.
	if low == 0 || high == 13 {
		return nil
	}
	return []int{0, 13}
}

// fillGap returns the cards strictly between a run end and target.
// An empty slice with ok means the card extends an end by one rank.
func fillGap(suit Suit, low, high, target int, hand []Card) ([]Card, bool) {
	if target >= low && target <= high {
		return nil, false
	}
	if target == 13 && low == 0 {
		return nil, false
	}
	if target == 0 && high == 13 {
		return nil, false
	}
	var positions []int
	if target < low {
		for p := target + 1; p < low; p++ {
			positions = append(positions, p)
		}
	} else {
		for p := high + 1; p < target; p++ {
			positions = append(positions, p)
		}
	}
	cards := make([]Card, 0, len(positions))
	for _, p := range positions {
		card, ok := cardForPos(suit, p)
		if !ok || !containsCard(hand, card) || card == (Card{}) {
			return nil, false
		}
		cards = append(cards, card)
	}
	return cards, true
}

// hasOpeningThenAdd is the unopened path: lay a meld made only from
// preDraw, then add the obligation to a meld then on the table.
func hasOpeningThenAdd(melds []Meld, preDraw, post []Card, obligation Card) bool {
	for _, opening := range enumerateOpenings(preDraw) {
		if containsCard(opening, obligation) {
			continue
		}
		formed, ok := shapeOf(opening)
		if !ok {
			continue
		}
		remaining := subtract(post, opening)
		if !containsCard(remaining, obligation) {
			continue
		}
		added := Meld{Kind: formed.kind, Cards: laidCards(formed.cards, Seat0)}
		trial := append(append([]Meld{}, melds...), added)
		if canAttach(trial, remaining, obligation) {
			return true
		}
	}
	return false
}

func laidCards(cards []Card, by Seat) []LaidCard {
	out := make([]LaidCard, len(cards))
	for i, card := range cards {
		out[i] = LaidCard{Card: card, By: by}
	}
	return out
}

// enumerateOpenings lists sets and same-suit runs of at least 3.
// Same-suit subsets stay within one suit, so the search is not 2^n over
// the whole hand.
func enumerateOpenings(cards []Card) [][]Card {
	byRank := make(map[Rank][]Card)
	bySuit := make(map[Suit][]Card)
	for _, card := range cards {
		byRank[card.Rank] = append(byRank[card.Rank], card)
		bySuit[card.Suit] = append(bySuit[card.Suit], card)
	}
	var out [][]Card
	for _, group := range byRank {
		if len(group) >= 3 {
			out = append(out, combinations(group, 3)...)
		}
		if len(group) >= 4 {
			out = append(out, append([]Card(nil), group...))
		}
	}
	for _, group := range bySuit {
		n := len(group)
		if n < 3 {
			continue
		}
		for mask := 1; mask < (1 << n); mask++ {
			sub := make([]Card, 0, n)
			for i := 0; i < n; i++ {
				if mask&(1<<uint(i)) != 0 {
					sub = append(sub, group[i])
				}
			}
			if len(sub) < 3 {
				continue
			}
			if _, ok := orderRun(sub); ok {
				out = append(out, sub)
			}
		}
	}
	return out
}

func combinations(cards []Card, k int) [][]Card {
	if k <= 0 || k > len(cards) {
		return nil
	}
	var out [][]Card
	cur := make([]Card, k)
	var rec func(start, n int)
	rec = func(start, n int) {
		if n == k {
			out = append(out, append([]Card(nil), cur...))
			return
		}
		for i := start; i <= len(cards)-(k-n); i++ {
			cur[n] = cards[i]
			rec(i+1, n+1)
		}
	}
	rec(0, 0)
	return out
}

func distinctCards(cards []Card) bool {
	seen := make(map[Card]struct{}, len(cards))
	for _, card := range cards {
		if _, ok := seen[card]; ok {
			return false
		}
		seen[card] = struct{}{}
	}
	return true
}

func subtract(hand, remove []Card) []Card {
	drop := make(map[Card]int, len(remove))
	for _, card := range remove {
		drop[card]++
	}
	out := make([]Card, 0, len(hand))
	for _, card := range hand {
		if drop[card] > 0 {
			drop[card]--
			continue
		}
		out = append(out, card)
	}
	return out
}

func usesDrawnCard(cards, drawn []Card) bool {
	for _, card := range cards {
		if containsCard(drawn, card) {
			return true
		}
	}
	return false
}
