package game

import "testing"

func TestSortRunsPutsTheMatchingEightBesideTheNine(t *testing.T) {
	got := SortRuns([]Card{
		C(Spades, Eight),
		C(Hearts, Eight),
		C(Hearts, Nine),
	}, false, false)
	want := []Card{
		C(Spades, Eight),
		C(Hearts, Eight),
		C(Hearts, Nine),
	}
	assertCards(t, got, want)
}

func TestSortRunsPrefersHeartsWhenBothPairsMatch(t *testing.T) {
	cards := []Card{
		C(Hearts, Eight),
		C(Diamonds, Eight),
		C(Hearts, Nine),
		C(Diamonds, Nine),
	}
	assertCards(t, SortRuns(cards, false, false), []Card{
		C(Diamonds, Eight),
		C(Hearts, Eight),
		C(Hearts, Nine),
		C(Diamonds, Nine),
	})
	assertCards(t, SortRuns(cards, true, false), []Card{
		C(Diamonds, Nine),
		C(Hearts, Nine),
		C(Hearts, Eight),
		C(Diamonds, Eight),
	})
}

func TestSortRunsSkipsANonConsecutiveRank(t *testing.T) {
	got := SortRuns([]Card{
		C(Clubs, Eight),
		C(Hearts, Eight),
		C(Spades, Ten),
		C(Diamonds, Ten),
	}, false, false)
	want := []Card{
		C(Hearts, Eight),
		C(Clubs, Eight),
		C(Diamonds, Ten),
		C(Spades, Ten),
	}
	assertCards(t, got, want)
}

func TestSortRunsFallsBackWhenOneCardIsClaimedByBothEdges(t *testing.T) {
	got := SortRuns([]Card{
		C(Hearts, Seven),
		C(Hearts, Eight),
		C(Diamonds, Eight),
		C(Hearts, Nine),
		C(Diamonds, Nine),
	}, false, false)
	want := []Card{
		C(Hearts, Seven),
		C(Hearts, Eight),
		C(Diamonds, Eight),
		C(Diamonds, Nine),
		C(Hearts, Nine),
	}
	assertCards(t, got, want)
}

func TestSortSuitsKeepsFourBlocks(t *testing.T) {
	cards := []Card{
		C(Clubs, Ace),
		C(Hearts, Nine),
		C(Spades, King),
		C(Hearts, Ace),
		C(Diamonds, Ten),
	}
	assertCards(t, SortSuits(cards, true, false), []Card{
		C(Hearts, Nine),
		C(Hearts, Ace),
		C(Diamonds, Ten),
		C(Spades, King),
		C(Clubs, Ace),
	})
	assertCards(t, SortSuits(cards, false, false), []Card{
		C(Hearts, Ace),
		C(Hearts, Nine),
		C(Diamonds, Ten),
		C(Spades, King),
		C(Clubs, Ace),
	})
}

func TestSortPutsAcesOnTheChosenSide(t *testing.T) {
	cards := []Card{
		C(Hearts, Ace),
		C(Hearts, Two),
		C(Spades, Two),
		C(Hearts, King),
		C(Spades, King),
		C(Spades, Ace),
	}
	assertCards(t, SortRuns(cards, false, false), []Card{
		C(Spades, Ace),
		C(Hearts, Ace),
		C(Hearts, Two),
		C(Spades, Two),
		C(Hearts, King),
		C(Spades, King),
	})
	assertCards(t, SortRuns(cards, false, true), []Card{
		C(Hearts, Two),
		C(Spades, Two),
		C(Spades, King),
		C(Hearts, King),
		C(Hearts, Ace),
		C(Spades, Ace),
	})
	assertCards(t, SortSuits(cards, false, false), []Card{
		C(Hearts, Ace),
		C(Hearts, Two),
		C(Hearts, King),
		C(Spades, Ace),
		C(Spades, Two),
		C(Spades, King),
	})
	assertCards(t, SortSuits(cards, false, true), []Card{
		C(Hearts, Two),
		C(Hearts, King),
		C(Hearts, Ace),
		C(Spades, Two),
		C(Spades, King),
		C(Spades, Ace),
	})
}

func TestArrangeReordersOnlyThatHandOffTurn(t *testing.T) {
	snap := Snapshot{
		Hands: [2][]Card{
			{C(Hearts, Ace), C(Spades, King)},
			{C(Clubs, Two), C(Diamonds, Three)},
		},
		Stock:   []Card{C(Hearts, Two)},
		Discard: []Card{C(Clubs, Five)},
		Dealer:  Seat0,
		Turn:    Seat1,
		Phase:   PhaseDraw,
	}
	other := append([]Card(nil), snap.Hands[1]...)
	stock := append([]Card(nil), snap.Stock...)
	discard := append([]Card(nil), snap.Discard...)
	next := []Card{C(Spades, King), C(Hearts, Ace)}
	if err := Arrange(&snap, Seat0, next); err != nil {
		t.Fatal(err)
	}
	assertCards(t, snap.Hands[0], next)
	assertCards(t, snap.Hands[1], other)
	assertCards(t, snap.Stock, stock)
	assertCards(t, snap.Discard, discard)
	if snap.Turn != Seat1 || snap.Phase != PhaseDraw || snap.Dealer != Seat0 {
		t.Fatalf("table changed: turn %d phase %s dealer %d", snap.Turn, snap.Phase, snap.Dealer)
	}
}

func TestArrangeRejectsADifferentSet(t *testing.T) {
	snap := Snapshot{
		Hands: [2][]Card{
			{C(Hearts, Ace), C(Spades, King)},
			nil,
		},
		Turn:  Seat1,
		Phase: PhasePlay,
	}
	before := append([]Card(nil), snap.Hands[0]...)
	for _, next := range [][]Card{
		{C(Hearts, Ace)},
		{C(Hearts, Ace), C(Spades, King), C(Clubs, Two)},
		{C(Hearts, Ace), C(Hearts, Ace)},
	} {
		if err := Arrange(&snap, Seat0, next); err == nil {
			t.Fatalf("accepted %v", next)
		}
		assertCards(t, snap.Hands[0], before)
	}
	if err := Arrange(nil, Seat0, before); err == nil {
		t.Fatal("accepted a nil snapshot")
	}
}

func TestSuitBreaksOnlyForFourBlocksOrFewer(t *testing.T) {
	four := PublicView{YourHand: []Card{
		C(Hearts, Ace),
		C(Hearts, Two),
		C(Diamonds, King),
		C(Spades, Five),
		C(Clubs, Ten),
	}}
	assertBreaks(t, four.SuitBreaks(), []bool{false, false, true, true, true})

	five := PublicView{YourHand: []Card{
		C(Hearts, Ace),
		C(Diamonds, Two),
		C(Spades, Three),
		C(Clubs, Four),
		C(Hearts, Five),
	}}
	assertBreaks(t, five.SuitBreaks(), []bool{false, false, false, false, false})
}

func assertCards(t *testing.T, got, want []Card) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len %d want %d\ngot %v\nwant %v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("card %d got %v want %v\nfull %v", i, got[i], want[i], got)
		}
	}
}

func assertBreaks(t *testing.T, got, want []bool) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("breaks %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("breaks %v want %v", got, want)
		}
	}
}
