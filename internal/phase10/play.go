package phase10

import (
	"fmt"
	"sort"
)

const (
	PhaseDraw = "draw"
	PhasePlay = "play"
)

type need struct {
	kind  string
	count int
}

var phaseNeeds = [][]need{
	1:  {{"set", 3}, {"set", 3}},
	2:  {{"set", 3}, {"run", 4}},
	3:  {{"set", 4}, {"run", 4}},
	4:  {{"run", 7}},
	5:  {{"run", 8}},
	6:  {{"run", 9}},
	7:  {{"set", 4}, {"set", 4}},
	8:  {{"color", 7}},
	9:  {{"set", 5}, {"set", 2}},
	10: {{"set", 5}, {"set", 3}},
}

// Laid is one card in a group. As is the number a wild stands for.
// AsColor is the color a wild stands for in a color group.
type Laid struct {
	Card    Card   `json:"card"`
	As      int    `json:"as,omitempty"`
	AsColor string `json:"asColor,omitempty"`
}

// Group is one set, run, or color group on the table or in the draft.
type Group struct {
	Kind   string `json:"kind"`
	Number int    `json:"number,omitempty"`
	Color  string `json:"color,omitempty"`
	Low    int    `json:"low,omitempty"`
	Cards  []Laid `json:"cards"`
}

// Snapshot is the server-only state of the round.
type Snapshot struct {
	Hands    [2][]Card  `json:"hands"`
	Stock    []Card     `json:"stock"`
	Discard  []Card     `json:"discard"`
	Groups   [2][]Group `json:"groups"`
	Draft    []Group    `json:"draft,omitempty"`
	PhaseNo  [2]int     `json:"phaseNo"`
	Laid     [2]bool    `json:"laid"`
	Dealer   int        `json:"dealer"`
	Turn     int        `json:"turn"`
	Phase    string     `json:"phase"`
	SkipLock *int       `json:"skipLock,omitempty"`
}

// RoundResult is a round that just ended.
type RoundResult struct {
	WentOut   int
	Scores    [2]int
	Completed [2]bool
	PhaseNo   [2]int
}

// View is what one player is allowed to see.
type View struct {
	You           int
	YourHand      []Card
	OpponentCount int
	Discard       []Card
	YourGroups    []Group
	TheirGroups   []Group
	Draft         []Group
	StockCount    int
	Turn          int
	Phase         string
	YouPhase      int
	ThemPhase     int
	YouLaid       bool
	ThemLaid      bool
	TopSkip       bool
	YourTotal     int
	TheirTotal    int
}

// StartHand deals 10 cards to each player.
// phases is the phase each seat is trying to complete, from 1 to 10.
// If the upcard is a skip, the dealer leads and the other player is skip-locked.
func StartHand(dealer int, phases [2]int, order []Card) (Snapshot, error) {
	if dealer != 0 && dealer != 1 {
		return Snapshot{}, fmt.Errorf("deal: dealer")
	}
	for _, phase := range phases {
		if phase < 1 || phase > 10 {
			return Snapshot{}, fmt.Errorf("deal: phase")
		}
	}
	if err := deckOK(order); err != nil {
		return Snapshot{}, err
	}
	leader := 1 - dealer
	var hands [2][]Card
	i := 0
	for c := 0; c < 10; c++ {
		hands[leader] = append(hands[leader], order[i])
		i++
		hands[dealer] = append(hands[dealer], order[i])
		i++
	}
	opening := order[i]
	i++
	snap := Snapshot{
		Hands:   hands,
		Stock:   append([]Card(nil), order[i:]...),
		Discard: []Card{opening},
		PhaseNo: phases,
		Dealer:  dealer,
		Turn:    leader,
		Phase:   PhaseDraw,
	}
	if opening.Kind == KindSkip {
		snap.Turn = dealer
		locked := leader
		snap.SkipLock = &locked
	}
	return snap, nil
}

// Public returns the round as one seat may see it.
func (s Snapshot) Public(seat int, totals [2]int) View {
	other := 1 - seat
	topSkip := len(s.Discard) > 0 && s.Discard[len(s.Discard)-1].Kind == KindSkip
	var draft []Group
	if s.Turn == seat {
		draft = cloneGroups(s.Draft)
	}
	return View{
		You:           seat,
		YourHand:      append([]Card(nil), s.Hands[seat]...),
		OpponentCount: len(s.Hands[other]),
		Discard:       append([]Card(nil), s.Discard...),
		YourGroups:    cloneGroups(s.Groups[seat]),
		TheirGroups:   cloneGroups(s.Groups[other]),
		Draft:         draft,
		StockCount:    len(s.Stock),
		Turn:          s.Turn,
		Phase:         s.Phase,
		YouPhase:      s.PhaseNo[seat],
		ThemPhase:     s.PhaseNo[other],
		YouLaid:       s.Laid[seat],
		ThemLaid:      s.Laid[other],
		TopSkip:       topSkip,
		YourTotal:     totals[seat],
		TheirTotal:    totals[other],
	}
}

// DrawStock takes the next draw-pile card.
func DrawStock(snap *Snapshot) error {
	return commit(snap, func(s *Snapshot) error {
		if err := requireDraw(s); err != nil {
			return err
		}
		if len(s.Stock) == 0 {
			if err := refill(s); err != nil {
				return err
			}
		}
		card := s.Stock[0]
		s.Stock = append([]Card(nil), s.Stock[1:]...)
		s.Hands[s.Turn] = append(s.Hands[s.Turn], card)
		s.Phase = PhasePlay
		return nil
	})
}

// DrawDiscard takes the top discard. A skip cannot be taken.
func DrawDiscard(snap *Snapshot) error {
	return commit(snap, func(s *Snapshot) error {
		if err := requireDraw(s); err != nil {
			return err
		}
		if len(s.Discard) == 0 {
			return fmt.Errorf("The discard pile is empty.")
		}
		top := s.Discard[len(s.Discard)-1]
		if top.Kind == KindSkip {
			return fmt.Errorf("A skip cannot be picked up.")
		}
		s.Discard = append([]Card(nil), s.Discard[:len(s.Discard)-1]...)
		s.Hands[s.Turn] = append(s.Hands[s.Turn], top)
		s.Phase = PhasePlay
		return nil
	})
}

// AddGroup moves the selected cards into the phase draft.
func AddGroup(snap *Snapshot, kind string, cards []Laid) error {
	return commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		if s.Laid[s.Turn] {
			return fmt.Errorf("Your phase is already down.")
		}
		group, err := normalize(kind, cards)
		if err != nil {
			return err
		}
		hand := append([]Card(nil), s.Hands[s.Turn]...)
		for _, laid := range group.Cards {
			next, ok := take(hand, laid.Card)
			if !ok {
				return fmt.Errorf("That card is not in your hand.")
			}
			hand = next
		}
		if len(hand) == 0 {
			return fmt.Errorf("Leave a card to discard.")
		}
		s.Hands[s.Turn] = hand
		s.Draft = append(s.Draft, group)
		return nil
	})
}

// Commit lays the draft if it is the player's current phase.
func Commit(snap *Snapshot) error {
	return commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		if s.Laid[s.Turn] {
			return fmt.Errorf("Your phase is already down.")
		}
		if !matches(s.PhaseNo[s.Turn], s.Draft) {
			return fmt.Errorf("That does not finish your phase.")
		}
		if !hasNumber(s.Draft) {
			return fmt.Errorf("A phase needs a numbered card.")
		}
		if len(s.Hands[s.Turn]) == 0 {
			return fmt.Errorf("Leave a card to discard.")
		}
		s.Groups[s.Turn] = append([]Group(nil), s.Draft...)
		s.Draft = nil
		s.Laid[s.Turn] = true
		return nil
	})
}

// Clear returns the draft to the hand.
func Clear(snap *Snapshot) error {
	return commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		for _, group := range s.Draft {
			for _, laid := range group.Cards {
				s.Hands[s.Turn] = append(s.Hands[s.Turn], laid.Card)
			}
		}
		s.Draft = nil
		return nil
	})
}

// Hit adds cards to a group that is already on the table.
func Hit(snap *Snapshot, owner, index int, cards []Laid) error {
	return commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		if !s.Laid[s.Turn] {
			return fmt.Errorf("Lay your phase before you hit.")
		}
		if len(s.Draft) > 0 {
			return fmt.Errorf("Lay your phase or take it back first.")
		}
		if owner != 0 && owner != 1 || index < 0 || index >= len(s.Groups[owner]) {
			return fmt.Errorf("That group is not on the table.")
		}
		if len(cards) == 0 || len(cards) >= len(s.Hands[s.Turn]) {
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
		group := s.Groups[owner][index]
		if err := extend(&group, cards); err != nil {
			return err
		}
		s.Groups[owner][index] = group
		s.Hands[s.Turn] = hand
		return nil
	})
}

// Discard ends the turn. The last card goes out after the phase is down.
// A skip gives the other player no turn, unless that would skip them twice in a row.
func Discard(snap *Snapshot, card Card) (*RoundResult, error) {
	var result *RoundResult
	err := commit(snap, func(s *Snapshot) error {
		if s.Phase != PhasePlay {
			return fmt.Errorf("Draw a card first.")
		}
		if len(s.Draft) > 0 {
			return fmt.Errorf("Lay your phase or take it back before you discard.")
		}
		hand, ok := take(s.Hands[s.Turn], card)
		if !ok {
			return fmt.Errorf("That card is not in your hand.")
		}
		if len(hand) == 0 && !s.Laid[s.Turn] {
			return fmt.Errorf("Lay your phase before you go out.")
		}
		if card.Kind == KindSkip && len(hand) > 0 {
			other := 1 - s.Turn
			if s.SkipLock != nil && *s.SkipLock == other {
				return fmt.Errorf("You cannot skip that player again yet.")
			}
			s.Hands[s.Turn] = hand
			s.Discard = append(s.Discard, card)
			locked := other
			s.SkipLock = &locked
			s.Phase = PhaseDraw
			return nil
		}
		s.Hands[s.Turn] = hand
		s.Discard = append(s.Discard, card)
		if len(hand) == 0 {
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
	var scores [2]int
	for seat := 0; seat < 2; seat++ {
		for _, card := range s.Hands[seat] {
			scores[seat] += Points(card)
		}
	}
	return RoundResult{
		WentOut:   s.Turn,
		Scores:    scores,
		Completed: s.Laid,
		PhaseNo:   s.PhaseNo,
	}
}

// Decide says whether the game is over after a round.
// again means both players finished phase 10 with the same total, so they replay it.
func Decide(phase [2]int, completed [2]bool, totals [2]int, wentOut int, replay bool) (over bool, winner *int, again bool) {
	if replay {
		seat := wentOut
		return true, &seat, false
	}
	var finished []int
	for seat := 0; seat < 2; seat++ {
		if completed[seat] && phase[seat] == 10 {
			finished = append(finished, seat)
		}
	}
	switch len(finished) {
	case 0:
		return false, nil, false
	case 1:
		seat := finished[0]
		return true, &seat, false
	default:
		if totals[0] < totals[1] {
			seat := 0
			return true, &seat, false
		}
		if totals[1] < totals[0] {
			seat := 1
			return true, &seat, false
		}
		return false, nil, true
	}
}

func requireDraw(s *Snapshot) error {
	if s.Phase != PhaseDraw {
		return fmt.Errorf("Discard a card to end the turn.")
	}
	if s.SkipLock != nil && *s.SkipLock == s.Turn {
		s.SkipLock = nil
	}
	return nil
}

func refill(s *Snapshot) error {
	if len(s.Discard) < 2 {
		return fmt.Errorf("The draw pile is empty.")
	}
	top := s.Discard[len(s.Discard)-1]
	body := append([]Card(nil), s.Discard[:len(s.Discard)-1]...)
	if err := Shuffle(body); err != nil {
		return err
	}
	s.Stock = body
	s.Discard = []Card{top}
	return nil
}

func normalize(kind string, cards []Laid) (Group, error) {
	switch kind {
	case "set":
		return normalizeSet(cards)
	case "run":
		return normalizeRun(cards)
	case "color":
		return normalizeColor(cards)
	default:
		return Group{}, fmt.Errorf("Choose a set, a run, or one color.")
	}
}

func normalizeSet(cards []Laid) (Group, error) {
	if len(cards) < 2 {
		return Group{}, fmt.Errorf("A set needs at least two cards.")
	}
	number, ok, err := sameNumber(cards)
	if err != nil {
		return Group{}, err
	}
	if !ok {
		return Group{}, fmt.Errorf("That is not a set.")
	}
	return Group{Kind: "set", Number: number, Cards: append([]Laid(nil), cards...)}, nil
}

func normalizeRun(cards []Laid) (Group, error) {
	if len(cards) < 4 {
		return Group{}, fmt.Errorf("A run needs at least four cards.")
	}
	ordered, low, ok, err := sequence(cards)
	if err != nil {
		return Group{}, err
	}
	if !ok {
		return Group{}, fmt.Errorf("That is not a run.")
	}
	return Group{Kind: "run", Low: low, Cards: ordered}, nil
}

func normalizeColor(cards []Laid) (Group, error) {
	if len(cards) < 7 {
		return Group{}, fmt.Errorf("That color group needs at least seven cards.")
	}
	color, ok, err := sameColor(cards)
	if err != nil {
		return Group{}, err
	}
	if !ok {
		return Group{}, fmt.Errorf("Those cards are not one color.")
	}
	return Group{Kind: "color", Color: color, Cards: append([]Laid(nil), cards...)}, nil
}

func sameNumber(cards []Laid) (int, bool, error) {
	number := 0
	have := false
	for _, laid := range cards {
		if laid.Card.Kind == KindSkip || !laid.Card.Valid() {
			return 0, false, fmt.Errorf("A skip cannot be laid.")
		}
		if laid.Card.Kind == KindNumber {
			if !have {
				number = laid.Card.Number
				have = true
			} else if laid.Card.Number != number {
				return 0, false, nil
			}
			continue
		}
		if laid.As < 1 || laid.As > 12 {
			return 0, false, fmt.Errorf("Name what each wild card stands for.")
		}
	}
	if !have {
		number = cards[0].As
	}
	for _, laid := range cards {
		if laid.Card.Kind == KindWild && laid.As != number {
			return 0, false, nil
		}
	}
	return number, true, nil
}

func sequence(cards []Laid) ([]Laid, int, bool, error) {
	type item struct {
		n    int
		laid Laid
	}
	items := make([]item, 0, len(cards))
	for _, laid := range cards {
		if laid.Card.Kind == KindSkip || !laid.Card.Valid() {
			return nil, 0, false, fmt.Errorf("A skip cannot be laid.")
		}
		n := laid.Card.Number
		if laid.Card.Kind == KindWild {
			if laid.As < 1 || laid.As > 12 {
				return nil, 0, false, fmt.Errorf("Name what each wild card stands for.")
			}
			n = laid.As
		}
		items = append(items, item{n: n, laid: laid})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].n < items[j].n })
	for i := 1; i < len(items); i++ {
		if items[i].n != items[i-1].n+1 {
			return nil, 0, false, nil
		}
	}
	out := make([]Laid, len(items))
	for i, item := range items {
		out[i] = item.laid
		if item.laid.Card.Kind == KindWild {
			out[i].As = item.n
		}
	}
	return out, items[0].n, true, nil
}

func sameColor(cards []Laid) (string, bool, error) {
	color := ""
	for _, laid := range cards {
		if laid.Card.Kind == KindSkip || !laid.Card.Valid() {
			return "", false, fmt.Errorf("A skip cannot be laid.")
		}
		if laid.Card.Kind == KindNumber {
			if color == "" {
				color = laid.Card.Color
			} else if laid.Card.Color != color {
				return "", false, nil
			}
			continue
		}
		if !colorOK(laid.AsColor) {
			return "", false, fmt.Errorf("Name the color each wild card stands for.")
		}
	}
	if color == "" {
		color = cards[0].AsColor
	}
	for _, laid := range cards {
		if laid.Card.Kind == KindWild && laid.AsColor != color {
			return "", false, nil
		}
	}
	return color, true, nil
}

func matches(phase int, groups []Group) bool {
	if phase < 1 || phase > 10 {
		return false
	}
	needs := append([]need(nil), phaseNeeds[phase]...)
	if len(groups) != len(needs) {
		return false
	}
	sort.Slice(needs, func(i, j int) bool { return needs[i].count > needs[j].count })
	used := make([]bool, len(groups))
	for _, item := range needs {
		found := false
		for i, group := range groups {
			if used[i] || group.Kind != item.kind || len(group.Cards) < item.count {
				continue
			}
			used[i] = true
			found = true
			break
		}
		if !found {
			return false
		}
	}
	return true
}

func hasNumber(groups []Group) bool {
	for _, group := range groups {
		for _, laid := range group.Cards {
			if laid.Card.Kind == KindNumber {
				return true
			}
		}
	}
	return false
}

func extend(group *Group, cards []Laid) error {
	switch group.Kind {
	case "set":
		for _, laid := range cards {
			n, err := declaredNumber(laid)
			if err != nil {
				return err
			}
			if n != group.Number {
				return fmt.Errorf("That card does not fit the set.")
			}
			group.Cards = append(group.Cards, laid)
		}
		return nil
	case "color":
		for _, laid := range cards {
			color, err := declaredColor(laid)
			if err != nil {
				return err
			}
			if color != group.Color {
				return fmt.Errorf("That card does not fit the color.")
			}
			group.Cards = append(group.Cards, laid)
		}
		return nil
	case "run":
		left := append([]Laid(nil), cards...)
		for len(left) > 0 {
			placed := false
			for i, laid := range left {
				n, err := declaredNumber(laid)
				if err != nil {
					return err
				}
				high := group.Low + len(group.Cards) - 1
				if n == group.Low-1 && n >= 1 {
					group.Low = n
					group.Cards = append([]Laid{laid}, group.Cards...)
					left = append(left[:i], left[i+1:]...)
					placed = true
					break
				}
				if n == high+1 && n <= 12 {
					group.Cards = append(group.Cards, laid)
					left = append(left[:i], left[i+1:]...)
					placed = true
					break
				}
			}
			if !placed {
				return fmt.Errorf("That card does not fit the run.")
			}
		}
		return nil
	default:
		return fmt.Errorf("That group is not on the table.")
	}
}

func declaredNumber(laid Laid) (int, error) {
	if laid.Card.Kind == KindSkip || !laid.Card.Valid() {
		return 0, fmt.Errorf("A skip cannot be laid.")
	}
	if laid.Card.Kind == KindNumber {
		return laid.Card.Number, nil
	}
	if laid.As < 1 || laid.As > 12 {
		return 0, fmt.Errorf("Name what each wild card stands for.")
	}
	return laid.As, nil
}

func declaredColor(laid Laid) (string, error) {
	if laid.Card.Kind == KindSkip || !laid.Card.Valid() {
		return "", fmt.Errorf("A skip cannot be laid.")
	}
	if laid.Card.Kind == KindNumber {
		return laid.Card.Color, nil
	}
	if !colorOK(laid.AsColor) {
		return "", fmt.Errorf("Name the color each wild card stands for.")
	}
	return laid.AsColor, nil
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
	out.Groups[0] = cloneGroups(s.Groups[0])
	out.Groups[1] = cloneGroups(s.Groups[1])
	out.Draft = cloneGroups(s.Draft)
	out.PhaseNo = s.PhaseNo
	out.Laid = s.Laid
	if s.SkipLock != nil {
		seat := *s.SkipLock
		out.SkipLock = &seat
	}
	return out
}

func cloneGroups(groups []Group) []Group {
	if groups == nil {
		return nil
	}
	out := make([]Group, len(groups))
	for i, group := range groups {
		out[i] = group
		out[i].Cards = append([]Laid(nil), group.Cards...)
	}
	return out
}
