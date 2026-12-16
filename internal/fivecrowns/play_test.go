package fivecrowns

import "testing"

func TestDeckHasTwoOfEachAndSixJokers(t *testing.T) {
	deck := NewDeck()
	if len(deck) != 116 {
		t.Fatalf("deck %d", len(deck))
	}
	count := map[Card]int{}
	for _, card := range deck {
		if !card.Valid() {
			t.Fatalf("invalid %v", card)
		}
		count[card]++
	}
	if len(count) != 116 {
		t.Fatalf("unique %d", len(count))
	}
	jokers := 0
	for card := range count {
		if card.Rank == Joker {
			jokers++
		}
	}
	if jokers != 6 {
		t.Fatalf("jokers %d", jokers)
	}
}

func TestRoundDealAndWildRank(t *testing.T) {
	first, err := StartRound(0, 1, NewDeck())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Hands[0]) != 3 || len(first.Hands[1]) != 3 || WildRank(1) != Three {
		t.Fatalf("round 1 hands %d %d wild %s", len(first.Hands[0]), len(first.Hands[1]), WildRank(1))
	}
	if first.Turn != 1 {
		t.Fatal("dealer led")
	}
	last, err := StartRound(1, 11, NewDeck())
	if err != nil {
		t.Fatal(err)
	}
	if len(last.Hands[0]) != 13 || len(last.Hands[1]) != 13 || WildRank(11) != King {
		t.Fatalf("round 11 hands %d %d wild %s", len(last.Hands[0]), len(last.Hands[1]), WildRank(11))
	}
	if last.Turn != 0 {
		t.Fatal("dealer led the last round")
	}
}

func TestGoOutAndOneLastTurn(t *testing.T) {
	order := scripted([]Card{
		{Suit: Hearts, Rank: Seven, Copy: 0},
		{Suit: Stars, Rank: King, Copy: 0},
		{Suit: Clubs, Rank: Seven, Copy: 0},
		{Suit: Hearts, Rank: King, Copy: 0},
		{Suit: Spades, Rank: Seven, Copy: 0},
		{Suit: Clubs, Rank: King, Copy: 0},
		{Suit: Diamonds, Rank: Four, Copy: 0},
		{Suit: Hearts, Rank: Nine, Copy: 0},
		{Suit: Diamonds, Rank: Four, Copy: 1},
	})
	snap, err := StartRound(0, 1, order)
	if err != nil {
		t.Fatal(err)
	}
	if err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if err := DrawDiscard(&snap); err == nil {
		t.Fatal("drew during the play step")
	}
	sevens := []LaidCard{
		{Card: Card{Suit: Hearts, Rank: Seven, Copy: 0}},
		{Card: Card{Suit: Clubs, Rank: Seven, Copy: 0}},
		{Card: Card{Suit: Spades, Rank: Seven, Copy: 0}},
	}
	if err := Lay(&snap, "book", sevens[:2]); err == nil {
		t.Fatal("two cards made a book")
	}
	partial := Snapshot{
		Round: 1, Turn: 0, Phase: PhasePlay,
		Hands: [2][]Card{{
			{Suit: Hearts, Rank: Eight, Copy: 0},
			{Suit: Clubs, Rank: Eight, Copy: 0},
			{Suit: Spades, Rank: Eight, Copy: 0},
			{Suit: Hearts, Rank: Four, Copy: 0},
			{Suit: Clubs, Rank: Five, Copy: 0},
		}},
	}
	if err := Lay(&partial, "book", []LaidCard{
		{Card: partial.Hands[0][0]},
		{Card: partial.Hands[0][1]},
		{Card: partial.Hands[0][2]},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Discard(&partial, partial.Hands[0][0]); err == nil {
		t.Fatal("a partial lay went out")
	}
	if err := Lay(&snap, "book", sevens); err != nil {
		t.Fatal(err)
	}
	result, err := Discard(&snap, Card{Suit: Hearts, Rank: Nine, Copy: 0})
	if err != nil || result != nil {
		t.Fatalf("go out result %v err %v", result, err)
	}
	if !snap.Closing || snap.WentOut == nil || *snap.WentOut != 1 || snap.Turn != 0 {
		t.Fatalf("closing seat %v turn %d", snap.WentOut, snap.Turn)
	}
	if err := Lay(&snap, "book", []LaidCard{{Card: snap.Hands[0][0]}}); err == nil {
		t.Fatal("laid onto the other player's turn from the wrong hand, or a one-card book")
	}
	if err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	kings := []LaidCard{
		{Card: Card{Suit: Stars, Rank: King, Copy: 0}},
		{Card: Card{Suit: Hearts, Rank: King, Copy: 0}},
		{Card: Card{Suit: Clubs, Rank: King, Copy: 0}},
	}
	if err := Lay(&snap, "book", kings); err != nil {
		t.Fatal(err)
	}
	result, err = Discard(&snap, Card{Suit: Diamonds, Rank: Four, Copy: 1})
	if err != nil || result == nil {
		t.Fatal(err)
	}
	if result.WentOut != 1 || result.Scores != [2]int{} || result.GameOver {
		t.Fatalf("result %+v", result)
	}
	view := snap.Public(1, [2]int{4, 9})
	if view.You != 1 || view.OpponentCount != len(snap.Hands[0]) || view.YourTotal != 9 || view.TheirTotal != 4 {
		t.Fatalf("view %+v", view)
	}
	if view.StockCount != len(snap.Stock) || view.Wild != Three {
		t.Fatal("public view did not keep the stock as a count")
	}
}

func TestWildBookAndScores(t *testing.T) {
	if Points(Card{Rank: Joker, Copy: 0}, Three) != 50 {
		t.Fatal("joker")
	}
	if Points(Card{Suit: Hearts, Rank: Three, Copy: 0}, Three) != 20 {
		t.Fatal("wild rank")
	}
	if Points(Card{Suit: Hearts, Rank: King, Copy: 0}, Three) != 13 {
		t.Fatal("king")
	}
	if Points(Card{Suit: Hearts, Rank: Ten, Copy: 0}, Three) != 10 {
		t.Fatal("ten")
	}
	snap := Snapshot{
		Round: 1,
		Turn:  0,
		Phase: PhasePlay,
		Hands: [2][]Card{{
			{Suit: Hearts, Rank: Eight, Copy: 0},
			{Rank: Joker, Copy: 0},
			{Suit: Clubs, Rank: Three, Copy: 0},
			{Suit: Spades, Rank: Four, Copy: 0},
		}},
	}
	err := Lay(&snap, "book", []LaidCard{
		{Card: Card{Suit: Hearts, Rank: Eight, Copy: 0}},
		{Card: Card{Rank: Joker, Copy: 0}, As: &As{Rank: Eight}},
		{Card: Card{Suit: Clubs, Rank: Three, Copy: 0}, As: &As{Rank: Eight}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Discard(&snap, Card{Suit: Spades, Rank: Four, Copy: 0}); err != nil {
		t.Fatal(err)
	}
	if !snap.Closing {
		t.Fatal("wild book did not go out")
	}
}

func TestRunRejectsAWrapAndANaturalWild(t *testing.T) {
	snap := Snapshot{
		Round: 5,
		Turn:  0,
		Phase: PhasePlay,
		Hands: [2][]Card{{
			{Suit: Hearts, Rank: King, Copy: 0},
			{Suit: Hearts, Rank: Three, Copy: 0},
			{Suit: Hearts, Rank: Four, Copy: 0},
			{Suit: Hearts, Rank: Nine, Copy: 0},
		}},
	}
	err := Lay(&snap, "run", []LaidCard{
		{Card: snap.Hands[0][0]},
		{Card: snap.Hands[0][1]},
		{Card: snap.Hands[0][2]},
	})
	if err == nil {
		t.Fatal("king-3-4 was a run")
	}
	wild := Card{Suit: Hearts, Rank: Seven, Copy: 0}
	snap.Hands[0] = []Card{
		{Suit: Hearts, Rank: Six, Copy: 0},
		wild,
		{Suit: Hearts, Rank: Eight, Copy: 0},
		{Suit: Spades, Rank: Four, Copy: 0},
	}
	err = Lay(&snap, "run", []LaidCard{
		{Card: snap.Hands[0][0]},
		{Card: wild},
		{Card: snap.Hands[0][2]},
	})
	if err == nil {
		t.Fatal("a wild 7 stood as a natural 7")
	}
	if err := Lay(&snap, "run", []LaidCard{
		{Card: snap.Hands[0][0]},
		{Card: wild, As: &As{Rank: Seven, Suit: Hearts}},
		{Card: snap.Hands[0][2]},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyDrawPileUsesTheDiscard(t *testing.T) {
	snap := Snapshot{
		Round: 1,
		Turn:  0,
		Phase: PhaseDraw,
		Discard: []Card{
			{Suit: Hearts, Rank: Four, Copy: 0},
			{Suit: Clubs, Rank: Five, Copy: 0},
			{Suit: Spades, Rank: Six, Copy: 0},
		},
		Hands: [2][]Card{{}, {}},
	}
	if err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Hands[0]) != 1 || len(snap.Stock) != 2 || len(snap.Discard) != 0 {
		t.Fatalf("hand %d stock %d discard %d", len(snap.Hands[0]), len(snap.Stock), len(snap.Discard))
	}
}

func scripted(front []Card) []Card {
	used := map[Card]int{}
	for _, card := range front {
		used[card]++
	}
	var rest []Card
	for _, card := range NewDeck() {
		if used[card] > 0 {
			used[card]--
			continue
		}
		rest = append(rest, card)
	}
	return append(append([]Card(nil), front...), rest...)
}
