package phase10

import "testing"

func TestDeckIs108(t *testing.T) {
	deck := NewDeck()
	if len(deck) != 108 {
		t.Fatalf("deck %d", len(deck))
	}
	seen := map[Card]int{}
	wilds, skips := 0, 0
	for _, card := range deck {
		if !card.Valid() {
			t.Fatalf("invalid %+v", card)
		}
		seen[card]++
		switch card.Kind {
		case KindWild:
			wilds++
		case KindSkip:
			skips++
		}
	}
	if len(seen) != 108 || wilds != 8 || skips != 4 {
		t.Fatalf("unique %d wilds %d skips %d", len(seen), wilds, skips)
	}
}

func TestOpeningSkipSkipsTheLeader(t *testing.T) {
	order := NewDeck()
	// Leader is seat 1 when dealer is 0. The upcard is order[20].
	order[20] = Card{Kind: KindSkip, Copy: 0}
	order[0] = Card{Kind: KindNumber, Color: Red, Number: 1, Copy: 0}
	snap, err := StartHand(0, [2]int{1, 1}, repair(order))
	if err != nil {
		t.Fatal(err)
	}
	if snap.Turn != 0 || snap.SkipLock == nil || *snap.SkipLock != 1 {
		t.Fatalf("turn %d lock %v", snap.Turn, snap.SkipLock)
	}
	if len(snap.Hands[0]) != 10 || len(snap.Hands[1]) != 10 {
		t.Fatal("deal count")
	}
}

func TestCannotDrawASkipOrHitEarly(t *testing.T) {
	snap := Snapshot{
		Turn:    0,
		Phase:   PhaseDraw,
		PhaseNo: [2]int{1, 1},
		Discard: []Card{{Kind: KindSkip, Copy: 0}},
		Stock:   []Card{{Kind: KindNumber, Color: Red, Number: 1, Copy: 0}},
		Hands:   [2][]Card{{}, {}},
	}
	if err := DrawDiscard(&snap); err == nil {
		t.Fatal("picked up a skip")
	}
	if err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	snap.Groups[1] = []Group{{Kind: "set", Number: 4, Cards: []Laid{
		{Card: Card{Kind: KindNumber, Color: Red, Number: 4, Copy: 0}},
		{Card: Card{Kind: KindNumber, Color: Blue, Number: 4, Copy: 0}},
		{Card: Card{Kind: KindNumber, Color: Green, Number: 4, Copy: 0}},
	}}}
	snap.Hands[0] = append(snap.Hands[0], Card{Kind: KindNumber, Color: Yellow, Number: 4, Copy: 0}, Card{Kind: KindNumber, Color: Red, Number: 9, Copy: 0})
	if err := Hit(&snap, 1, 0, []Laid{{Card: snap.Hands[0][0]}}); err == nil {
		t.Fatal("hit before the phase was laid")
	}
}

func TestPhaseAdvancesOnlyWhenLaid(t *testing.T) {
	snap := playablePhase1()
	if err := AddGroup(&snap, "set", []Laid{
		{Card: num(Red, 5, 0)},
		{Card: num(Blue, 5, 0)},
		{Card: num(Green, 5, 0)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := Commit(&snap); err == nil {
		t.Fatal("half a phase was committed")
	}
	if err := AddGroup(&snap, "set", []Laid{
		{Card: num(Red, 5, 1)},
		{Card: num(Blue, 5, 1)},
		{Card: num(Green, 5, 1)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := Commit(&snap); err != nil {
		t.Fatal(err)
	}
	if !snap.Laid[0] {
		t.Fatal("phase was not down")
	}
	result, err := Discard(&snap, num(Yellow, 9, 0))
	if err != nil || result != nil {
		t.Fatalf("discard ended the round: %v %v", result, err)
	}
	if snap.Laid[0] != true {
		t.Fatal("laying did not stick")
	}
	other := Snapshot{
		Turn: 1, Phase: PhasePlay, PhaseNo: [2]int{1, 2},
		Laid:  [2]bool{false, true},
		Hands: [2][]Card{{num(Red, 8, 0)}, {num(Blue, 1, 0)}},
	}
	ended, err := Discard(&other, num(Blue, 1, 0))
	if err != nil || ended == nil {
		t.Fatal(err)
	}
	if ended.Completed[0] || !ended.Completed[1] {
		t.Fatalf("completed %+v", ended.Completed)
	}
}

func TestSkipLockAndGoingOut(t *testing.T) {
	snap := Snapshot{
		Turn: 0, Phase: PhasePlay, PhaseNo: [2]int{1, 1},
		Laid: [2]bool{true, false},
		Hands: [2][]Card{{
			{Kind: KindSkip, Copy: 0},
			{Kind: KindSkip, Copy: 1},
			num(Red, 2, 0),
		}, {num(Blue, 3, 0)}},
		Stock: []Card{num(Green, 4, 0), num(Yellow, 5, 0)},
	}
	if _, err := Discard(&snap, Card{Kind: KindSkip, Copy: 0}); err != nil {
		t.Fatal(err)
	}
	if snap.Turn != 0 || snap.Phase != PhaseDraw || snap.SkipLock == nil || *snap.SkipLock != 1 {
		t.Fatalf("after skip turn %d phase %s lock %v", snap.Turn, snap.Phase, snap.SkipLock)
	}
	if err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if _, err := Discard(&snap, Card{Kind: KindSkip, Copy: 1}); err == nil {
		t.Fatal("skipped the same player twice")
	}
	snap.Hands[0] = []Card{{Kind: KindSkip, Copy: 1}}
	result, err := Discard(&snap, Card{Kind: KindSkip, Copy: 1})
	if err != nil || result == nil {
		t.Fatal(err)
	}
	if result.Scores[0] != 0 || result.WentOut != 0 || !result.Completed[0] {
		t.Fatalf("result %+v", result)
	}
	bare := Snapshot{
		Turn: 0, Phase: PhasePlay, PhaseNo: [2]int{1, 1},
		Hands: [2][]Card{{num(Red, 1, 0)}},
	}
	if _, err := Discard(&bare, num(Red, 1, 0)); err == nil {
		t.Fatal("went out before the phase")
	}
}

func TestSameNumberSetsAndNoWrap(t *testing.T) {
	groups := []Group{
		{Kind: "set", Number: 10, Cards: []Laid{laid(10), laid(10), laid(10)}},
		{Kind: "set", Number: 10, Cards: []Laid{laid(10), laid(10), laid(10)}},
	}
	if !matches(1, groups) {
		t.Fatal("two sets of the same number were rejected")
	}
	if _, _, ok, err := sequence([]Laid{
		{Card: num(Red, 12, 0)},
		{Card: num(Blue, 1, 0)},
		{Card: num(Green, 2, 0)},
		{Card: num(Yellow, 3, 0)},
	}); err != nil || ok {
		t.Fatal("12-1-2-3 was a run")
	}
}

func TestAllWildPhaseNeedsANumber(t *testing.T) {
	snap := Snapshot{
		Turn: 0, Phase: PhasePlay, PhaseNo: [2]int{8, 1},
		Hands: [2][]Card{{
			{Kind: KindWild, Copy: 0},
			{Kind: KindWild, Copy: 1},
			{Kind: KindWild, Copy: 2},
			{Kind: KindWild, Copy: 3},
			{Kind: KindWild, Copy: 4},
			{Kind: KindWild, Copy: 5},
			{Kind: KindWild, Copy: 6},
			num(Red, 1, 0),
		}},
	}
	var cards []Laid
	for i := 0; i < 7; i++ {
		cards = append(cards, Laid{Card: Card{Kind: KindWild, Copy: i}, AsColor: Red})
	}
	if err := AddGroup(&snap, "color", cards); err != nil {
		t.Fatal(err)
	}
	if err := Commit(&snap); err == nil {
		t.Fatal("an all-wild phase was accepted")
	}
}

func TestHitLeavesADiscardAndFitsARun(t *testing.T) {
	snap := Snapshot{
		Turn: 0, Phase: PhasePlay, PhaseNo: [2]int{4, 1},
		Laid: [2]bool{true, false},
		Groups: [2][]Group{{
			{Kind: "run", Low: 3, Cards: []Laid{
				{Card: num(Red, 3, 0)},
				{Card: num(Blue, 4, 0)},
				{Card: num(Green, 5, 0)},
				{Card: num(Yellow, 6, 0)},
				{Card: num(Red, 7, 0)},
				{Card: num(Blue, 8, 0)},
				{Card: num(Green, 9, 0)},
			}},
		}},
		Hands: [2][]Card{{
			num(Yellow, 10, 0),
			num(Red, 11, 0),
		}},
	}
	if err := Hit(&snap, 0, 0, []Laid{{Card: num(Yellow, 10, 0)}, {Card: num(Red, 11, 0)}}); err == nil {
		t.Fatal("a hit emptied the hand")
	}
	snap.Hands[0] = append(snap.Hands[0], num(Blue, 2, 0))
	if err := Hit(&snap, 0, 0, []Laid{{Card: num(Red, 11, 0)}, {Card: num(Yellow, 10, 0)}}); err != nil {
		t.Fatal(err)
	}
	group := snap.Groups[0][0]
	if group.Low != 3 || len(group.Cards) != 9 {
		t.Fatalf("run low %d len %d", group.Low, len(group.Cards))
	}
}

func TestDecidePhaseTen(t *testing.T) {
	over, winner, again := Decide([2]int{10, 6}, [2]bool{true, true}, [2]int{80, 10}, 1, false)
	if !over || again || winner == nil || *winner != 0 {
		t.Fatalf("single finish over %v winner %v again %v", over, winner, again)
	}
	over, winner, again = Decide([2]int{10, 10}, [2]bool{true, true}, [2]int{40, 40}, 0, false)
	if over || winner != nil || !again {
		t.Fatal("equal phase 10 totals should replay")
	}
	over, winner, again = Decide([2]int{10, 10}, [2]bool{true, false}, [2]int{90, 5}, 1, true)
	if !over || again || winner == nil || *winner != 1 {
		t.Fatal("replay should be won by the player who goes out")
	}
}

func TestEmptyDrawPileKeepsTheTopDiscard(t *testing.T) {
	snap := Snapshot{
		Turn: 0, Phase: PhaseDraw,
		Discard: []Card{num(Red, 1, 0), num(Blue, 2, 0), {Kind: KindSkip, Copy: 0}},
		Hands:   [2][]Card{{}, {}},
	}
	if err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Stock) != 1 || len(snap.Discard) != 1 || snap.Discard[0].Kind != KindSkip {
		t.Fatalf("stock %d discard %+v", len(snap.Stock), snap.Discard)
	}
}

func playablePhase1() Snapshot {
	return Snapshot{
		Turn: 0, Phase: PhasePlay, PhaseNo: [2]int{1, 1},
		Hands: [2][]Card{{
			num(Red, 5, 0), num(Blue, 5, 0), num(Green, 5, 0),
			num(Red, 5, 1), num(Blue, 5, 1), num(Green, 5, 1),
			num(Yellow, 9, 0), num(Yellow, 8, 0),
		}},
	}
}

func num(color string, number, copy int) Card {
	return Card{Kind: KindNumber, Color: color, Number: number, Copy: copy}
}

func laid(number int) Laid {
	return Laid{Card: num(Red, number, 0)}
}

func repair(order []Card) []Card {
	seen := map[Card]int{}
	for _, card := range order {
		seen[card]++
	}
	var missing []Card
	for _, card := range NewDeck() {
		if seen[card] == 0 {
			missing = append(missing, card)
		}
		if seen[card] > 1 {
			seen[card]--
		}
	}
	// Replace later duplicates with missing cards. The scripted prefix stays.
	out := append([]Card(nil), order...)
	mi := 0
	seen = map[Card]int{}
	for i, card := range out {
		seen[card]++
		if seen[card] > 1 && mi < len(missing) {
			out[i] = missing[mi]
			mi++
			seen[card]--
		}
	}
	return out
}
