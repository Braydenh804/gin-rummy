package game

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestStartHand(t *testing.T) {
	order := NewDeck()
	snap, err := StartHand(Seat1, order)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Dealer != Seat1 || snap.Turn != Seat0 {
		t.Fatalf("dealer %d turn %d", snap.Dealer, snap.Turn)
	}
	if len(snap.Hands[0]) != 10 || len(snap.Hands[1]) != 10 {
		t.Fatalf("hands %d %d", len(snap.Hands[0]), len(snap.Hands[1]))
	}
	if !sameOrder(snap.Hands[0], order[:10]) || !sameOrder(snap.Hands[1], order[10:20]) {
		t.Fatal("lead hand was not dealt to the non-dealer")
	}
	if len(snap.Discard) != 1 || snap.Discard[0] != order[20] {
		t.Fatalf("opening discard %v", snap.Discard)
	}
	if len(snap.Stock) != 31 || !sameOrder(snap.Stock, order[21:]) {
		t.Fatalf("stock %d", len(snap.Stock))
	}
	if snap.Phase != PhaseDraw || snap.PrevPass || snap.Obligation != nil || snap.DrawSource != SourceNone || len(snap.Drawn) != 0 {
		t.Fatalf("opening state %+v", snap)
	}
	if snap.Melds == nil || len(snap.Melds) != 0 {
		t.Fatalf("melds %#v", snap.Melds)
	}
	if err := snap.Validate(); err != nil {
		t.Fatal(err)
	}

	other, err := StartHand(Seat0, order)
	if err != nil {
		t.Fatal(err)
	}
	if other.Turn != Seat1 || !sameOrder(other.Hands[1], order[:10]) || !sameOrder(other.Hands[0], order[10:20]) {
		t.Fatal("dealer seat 0 should give the lead to seat 1")
	}
	saved := order[0]
	other.Hands[1][0] = C(Spades, King)
	if order[0] != saved {
		t.Fatal("hand aliases the deal order")
	}

	if _, err := StartHand(Seat(2), order); err == nil {
		t.Fatal("accepted an invalid dealer")
	}
	if _, err := StartHand(Seat(-1), order); err == nil {
		t.Fatal("accepted a negative dealer")
	}
	if _, err := StartHand(Seat0, order[:51]); err == nil {
		t.Fatal("accepted a short deck")
	}
	dup := append([]Card(nil), order...)
	dup[1] = dup[0]
	if _, err := StartHand(Seat0, dup); err == nil {
		t.Fatal("accepted a duplicate card")
	}
}

func TestLayCannotEmptyTheHand(t *testing.T) {
	t.Run("new meld", func(t *testing.T) {
		snap := playHand(t, C(Hearts, Ace), C(Hearts, Two), C(Hearts, Three))
		before := cloneSnapshot(snap)
		_, err := LayNew(&snap, []Card{C(Hearts, Three), C(Hearts, Ace), C(Hearts, Two)})
		if err == nil {
			t.Fatal("lay emptied the hand")
		}
		unchanged(t, before, &snap)
		if snap.Opened[0] || snap.LaidPoints[0] != 0 {
			t.Fatal("rejected lay opened or scored")
		}
	})

	t.Run("set of four", func(t *testing.T) {
		kings := []Card{C(Clubs, King), C(Diamonds, King), C(Hearts, King), C(Spades, King)}
		snap := playHand(t, kings[0], kings[1], kings[2], kings[3])
		before := cloneSnapshot(snap)
		if _, err := LayNew(&snap, kings); err == nil {
			t.Fatal("lay emptied the hand")
		}
		unchanged(t, before, &snap)
		if snap.Opened[0] {
			t.Fatal("rejected set of four opened")
		}
	})

	t.Run("layoff then discard last card", func(t *testing.T) {
		snap := mustPosition(t, Snapshot{
			Hands: [2][]Card{
				{C(Hearts, Eight)},
				{C(Hearts, Ace)},
			},
			Melds:  []Meld{runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
			Dealer: Seat1, Turn: Seat0, Phase: PhasePlay,
			Opened:     [2]bool{true, true},
			DrawSource: SourceStock,
			Drawn:      []Card{C(Hearts, Eight)},
		}, restStock, [2]int{})
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Eight)}); err == nil {
			t.Fatal("layoff emptied the hand")
		}
		unchanged(t, before, &snap)

		result, err := Discard(&snap, C(Hearts, Eight))
		if err != nil {
			t.Fatal(err)
		}
		if result == nil || result.End != "went_out" || result.WentOut == nil || *result.WentOut != Seat0 {
			t.Fatalf("result %+v", result)
		}
		if snap.Turn != Seat0 {
			t.Fatal("going out passed the turn")
		}
		if len(snap.Hands[0]) != 0 {
			t.Fatalf("hand %v", snap.Hands[0])
		}
		// The eight scores nothing: not laid, and no longer deadwood.
		if result.Scores[0] != (HandScore{}) {
			t.Fatalf("goer %+v", result.Scores[0])
		}
		if result.Scores[1] != (HandScore{Deadwood: 15, Net: -15}) {
			t.Fatalf("other %+v", result.Scores[1])
		}
	})
}

func TestRunAces(t *testing.T) {
	t.Run("A-2-3", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Hearts, Three), C(Hearts, Ace), C(Hearts, Two))
		if _, err := LayNew(&snap, []Card{C(Hearts, Three), C(Hearts, Ace), C(Hearts, Two)}); err != nil {
			t.Fatal(err)
		}
		want := []Card{C(Hearts, Ace), C(Hearts, Two), C(Hearts, Three)}
		assertRun(t, snap.Melds[0], want)
		mustValid(t, snap)
	})

	t.Run("Q-K-A", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Hearts, Ace), C(Hearts, Queen), C(Hearts, King))
		if _, err := LayNew(&snap, []Card{C(Hearts, Ace), C(Hearts, Queen), C(Hearts, King)}); err != nil {
			t.Fatal(err)
		}
		assertRun(t, snap.Melds[0], []Card{C(Hearts, Queen), C(Hearts, King), C(Hearts, Ace)})
	})

	t.Run("K-A-2", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Hearts, King), C(Hearts, Ace), C(Hearts, Two))
		before := cloneSnapshot(snap)
		if _, err := LayNew(&snap, []Card{C(Hearts, King), C(Hearts, Ace), C(Hearts, Two)}); err == nil {
			t.Fatal("accepted K-A-2")
		}
		unchanged(t, before, &snap)
	})

	t.Run("2-A-K", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Spades, Two), C(Spades, Ace), C(Spades, King))
		before := cloneSnapshot(snap)
		if _, err := LayNew(&snap, []Card{C(Spades, Two), C(Spades, Ace), C(Spades, King)}); err == nil {
			t.Fatal("accepted 2-A-K")
		}
		unchanged(t, before, &snap)
	})

	t.Run("two onto a high ace", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Hearts, Queen), C(Hearts, King), C(Hearts, Ace), C(Hearts, Two))
		if _, err := LayNew(&snap, []Card{C(Hearts, Queen), C(Hearts, King), C(Hearts, Ace)}); err != nil {
			t.Fatal(err)
		}
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Two)}); err == nil {
			t.Fatal("added a two onto a high ace")
		}
		unchanged(t, before, &snap)
	})

	t.Run("king onto a low ace", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Hearts, Ace), C(Hearts, Two), C(Hearts, Three), C(Hearts, King))
		if _, err := LayNew(&snap, []Card{C(Hearts, Ace), C(Hearts, Two), C(Hearts, Three)}); err != nil {
			t.Fatal(err)
		}
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, King)}); err == nil {
			t.Fatal("added a king onto a low ace")
		}
		unchanged(t, before, &snap)
	})

	t.Run("ace beside a two", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Hearts, Two), C(Hearts, Three), C(Hearts, Four), C(Hearts, Ace))
		if _, err := LayNew(&snap, []Card{C(Hearts, Four), C(Hearts, Two), C(Hearts, Three)}); err != nil {
			t.Fatal(err)
		}
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Ace)}); err != nil {
			t.Fatal(err)
		}
		assertRun(t, snap.Melds[0], []Card{C(Hearts, Ace), C(Hearts, Two), C(Hearts, Three), C(Hearts, Four)})
		mustValid(t, snap)
	})

	t.Run("ace beside a king", func(t *testing.T) {
		snap := playHand(t, C(Clubs, Five), C(Hearts, Jack), C(Hearts, Queen), C(Hearts, King), C(Hearts, Ace))
		if _, err := LayNew(&snap, []Card{C(Hearts, King), C(Hearts, Jack), C(Hearts, Queen)}); err != nil {
			t.Fatal(err)
		}
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Ace)}); err != nil {
			t.Fatal(err)
		}
		assertRun(t, snap.Melds[0], []Card{C(Hearts, Jack), C(Hearts, Queen), C(Hearts, King), C(Hearts, Ace)})
		mustValid(t, snap)
	})

	t.Run("full suit prefers the low ace", func(t *testing.T) {
		hearts := make([]Card, 0, 13)
		for _, rank := range Ranks() {
			hearts = append(hearts, C(Hearts, rank))
		}
		snap := playHand(t, C(Clubs, Five), hearts...)
		if _, err := LayNew(&snap, reverseCards(hearts)); err != nil {
			t.Fatal(err)
		}
		assertRun(t, snap.Melds[0], hearts)
	})
}

func TestDeepDrawRejectsUnlayableObligation(t *testing.T) {
	t.Run("no lay leaves a discard", func(t *testing.T) {
		hand := []Card{
			C(Hearts, Ace), C(Diamonds, Three), C(Clubs, Five), C(Spades, Seven),
			C(Hearts, Nine), C(Diamonds, Jack), C(Clubs, King), C(Spades, Two),
			C(Hearts, Four), C(Diamonds, Six),
		}
		snap := mustPosition(t, Snapshot{
			Hands:   [2][]Card{hand, nil},
			Discard: []Card{C(Clubs, Eight), C(Spades, Ace)},
			Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
		}, restStock, [2]int{0, 10})
		before := cloneSnapshot(snap)
		result, err := DrawDeep(&snap, 0)
		if err == nil || result != nil {
			t.Fatalf("result %v err %v", result, err)
		}
		unchanged(t, before, &snap)
		if _, err := DrawDeep(&snap, 1); err == nil {
			t.Fatal("accepted the top as a deeper card")
		}
		unchanged(t, before, &snap)
	})

	t.Run("meld would take every card", func(t *testing.T) {
		snap := mustPosition(t, Snapshot{
			Hands:   [2][]Card{{C(Hearts, Seven)}, nil},
			Discard: []Card{C(Diamonds, Seven), C(Clubs, Seven)},
			Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
		}, restStock, [2]int{0, 10})
		before := cloneSnapshot(snap)
		result, err := DrawDeep(&snap, 0)
		if err == nil || result != nil {
			t.Fatalf("result %v err %v", result, err)
		}
		unchanged(t, before, &snap)
	})

	t.Run("fits only the table and the hand has no meld", func(t *testing.T) {
		snap := runExtension(t, false)
		before := cloneSnapshot(snap)
		result, err := DrawDeep(&snap, 0)
		if err == nil || result != nil {
			t.Fatalf("result %v err %v", result, err)
		}
		unchanged(t, before, &snap)
	})
}

func TestUnopenedDeepDrawThenLayoff(t *testing.T) {
	t.Run("fourth king", func(t *testing.T) {
		hand := []Card{
			C(Clubs, Two), C(Clubs, Three), C(Clubs, Four),
			C(Hearts, Ace), C(Diamonds, Five), C(Diamonds, Nine),
			C(Hearts, Jack), C(Diamonds, Queen), C(Spades, Six), C(Diamonds, Eight),
		}
		other := []Card{
			C(Clubs, Ace), C(Clubs, Five), C(Clubs, Six), C(Clubs, Seven), C(Clubs, Eight),
			C(Clubs, Nine), C(Clubs, Ten), C(Clubs, Jack), C(Clubs, Queen), C(Diamonds, Ace),
		}
		snap := mustPosition(t, Snapshot{
			Hands:   [2][]Card{hand, other},
			Discard: []Card{C(Spades, King), C(Spades, Seven), C(Spades, Eight), C(Spades, Nine)},
			Melds:   []Meld{setOf(Seat1, C(Clubs, King), C(Diamonds, King), C(Hearts, King))},
			Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
		}, restStock, [2]int{})
		if _, err := DrawDeep(&snap, 0); err != nil {
			t.Fatal(err)
		}
		mustValid(t, snap)
		if snap.Obligation == nil || *snap.Obligation != C(Spades, King) {
			t.Fatalf("obligation %v", snap.Obligation)
		}
		if !sameOrder(snap.Drawn, []Card{C(Spades, Nine), C(Spades, Eight), C(Spades, Seven), C(Spades, King)}) {
			t.Fatalf("drawn %v", snap.Drawn)
		}
		if len(snap.Discard) != 0 {
			t.Fatalf("discard %v", snap.Discard)
		}
		before := cloneSnapshot(snap)
		if _, err := Discard(&snap, C(Spades, Nine)); err == nil {
			t.Fatal("discarded under an obligation")
		}
		unchanged(t, before, &snap)
		if _, err := LayOn(&snap, 0, []Card{C(Spades, King)}); err == nil {
			t.Fatal("laid the obligation off before opening")
		}
		unchanged(t, before, &snap)
		if _, err := LayNew(&snap, []Card{C(Spades, Seven), C(Spades, Eight), C(Spades, Nine)}); err == nil {
			t.Fatal("opened from the drawn slice")
		}
		unchanged(t, before, &snap)
		if _, err := LayNew(&snap, []Card{C(Spades, Six), C(Spades, Seven), C(Spades, Eight)}); err == nil {
			t.Fatal("opening meld used a drawn card")
		}
		unchanged(t, before, &snap)
		if snap.Opened[0] {
			t.Fatal("rejected lays opened")
		}

		if _, err := LayNew(&snap, []Card{C(Clubs, Four), C(Clubs, Two), C(Clubs, Three)}); err != nil {
			t.Fatal(err)
		}
		if !snap.Opened[0] || snap.Obligation == nil || snap.LaidPoints[0] != 15 {
			t.Fatalf("after opening opened %v obl %v points %d", snap.Opened[0], snap.Obligation, snap.LaidPoints[0])
		}
		mustValid(t, snap)
		if _, err := LayOn(&snap, 0, []Card{C(Spades, King)}); err != nil {
			t.Fatal(err)
		}
		if snap.Obligation != nil || snap.LaidPoints[0] != 25 {
			t.Fatalf("obl %v points %d", snap.Obligation, snap.LaidPoints[0])
		}
		last := snap.Melds[0].Cards[len(snap.Melds[0].Cards)-1]
		if last.Card != C(Spades, King) || last.By != Seat0 {
			t.Fatalf("laid king %+v", last)
		}
		mustValid(t, snap)
		result, err := Discard(&snap, C(Spades, Nine))
		if err != nil || result != nil {
			t.Fatalf("result %v err %v", result, err)
		}
		if snap.PrevPass || snap.Phase != PhaseDraw || snap.Turn != Seat1 || len(snap.Drawn) != 0 {
			t.Fatalf("after discard %+v", snap)
		}
		mustValid(t, snap)
	})

	t.Run("one card run extension", func(t *testing.T) {
		hand := []Card{
			C(Clubs, Two), C(Clubs, Three), C(Clubs, Four),
			C(Diamonds, Ace), C(Diamonds, Five), C(Clubs, Nine),
			C(Clubs, Jack), C(Diamonds, Queen), C(Spades, Six), C(Clubs, King),
		}
		snap := mustPosition(t, Snapshot{
			Hands:   [2][]Card{hand, nil},
			Discard: []Card{C(Hearts, Eight), C(Spades, Ace)},
			Melds:   []Meld{runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
			Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
		}, restStock, [2]int{0, 10})
		if _, err := DrawDeep(&snap, 0); err != nil {
			t.Fatal(err)
		}
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Eight)}); err == nil {
			t.Fatal("laid off before opening")
		}
		unchanged(t, before, &snap)
		if _, err := LayNew(&snap, []Card{C(Clubs, Two), C(Clubs, Three), C(Clubs, Four)}); err != nil {
			t.Fatal(err)
		}
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Eight)}); err != nil {
			t.Fatal(err)
		}
		assertRun(t, snap.Melds[0], []Card{C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven), C(Hearts, Eight)})
		if snap.Melds[0].Cards[3].By != Seat0 || snap.Obligation != nil {
			t.Fatal("extension was not laid by the turn player")
		}
		mustValid(t, snap)
	})

	t.Run("connector after the opening meld", func(t *testing.T) {
		hand := []Card{
			C(Clubs, Two), C(Clubs, Three), C(Clubs, Four), C(Hearts, Eight),
			C(Diamonds, Ace), C(Diamonds, Five), C(Clubs, Nine), C(Clubs, Jack),
			C(Diamonds, Queen), C(Spades, Six),
		}
		snap := mustPosition(t, Snapshot{
			Hands:   [2][]Card{hand, nil},
			Discard: []Card{C(Hearts, Nine), C(Spades, Two)},
			Melds:   []Meld{runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
			Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
		}, restStock, [2]int{0, 10})
		if _, err := DrawDeep(&snap, 0); err != nil {
			t.Fatal(err)
		}
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Nine)}); err == nil {
			t.Fatal("laid the obligation on before opening")
		}
		unchanged(t, before, &snap)
		if _, err := LayNew(&snap, []Card{C(Clubs, Two), C(Clubs, Three), C(Clubs, Four)}); err != nil {
			t.Fatal(err)
		}
		opened := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Nine)}); err == nil {
			t.Fatal("skipped the connector")
		}
		unchanged(t, opened, &snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Eight)}); err != nil {
			t.Fatal(err)
		}
		if snap.Obligation == nil {
			t.Fatal("connector cleared the obligation")
		}
		mustValid(t, snap)
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Nine)}); err != nil {
			t.Fatal(err)
		}
		if snap.Obligation != nil {
			t.Fatal("obligation stayed after it was laid")
		}
		assertRun(t, snap.Melds[0], []Card{
			C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven), C(Hearts, Eight), C(Hearts, Nine),
		})
		mustValid(t, snap)
	})
}

func TestOpenPlayerLaysOffADeepCard(t *testing.T) {
	snap := runExtension(t, true)
	if _, err := DrawDeep(&snap, 0); err != nil {
		t.Fatal(err)
	}
	if snap.Obligation == nil || *snap.Obligation != C(Hearts, Eight) {
		t.Fatalf("obligation %v", snap.Obligation)
	}
	if _, err := LayOn(&snap, 0, []Card{C(Hearts, Eight)}); err != nil {
		t.Fatal(err)
	}
	if len(snap.Melds) != 1 || snap.Obligation != nil || !snap.Opened[0] {
		t.Fatalf("melds %d obl %v opened %v", len(snap.Melds), snap.Obligation, snap.Opened)
	}
	assertRun(t, snap.Melds[0], []Card{C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven), C(Hearts, Eight)})
	if snap.LaidPoints[0] != 5 {
		t.Fatalf("points %d", snap.LaidPoints[0])
	}
	mustValid(t, snap)
}

func TestLayThatStrandsTheObligation(t *testing.T) {
	hand := []Card{
		C(Hearts, Eight), C(Clubs, Four), C(Diamonds, Six), C(Clubs, King),
		C(Spades, Ace), C(Diamonds, Three), C(Spades, Two), C(Clubs, Five),
		C(Clubs, Nine), C(Diamonds, Jack),
	}
	snap := mustPosition(t, Snapshot{
		Hands:   [2][]Card{hand, nil},
		Discard: []Card{C(Hearts, Nine), C(Diamonds, Two)},
		Melds: []Meld{
			runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
			setOf(Seat1, C(Clubs, Eight), C(Diamonds, Eight), C(Spades, Eight)),
		},
		Opened: [2]bool{true, true},
		Dealer: Seat1, Turn: Seat0, Phase: PhaseDraw,
	}, restStock, [2]int{0, 10})
	if _, err := DrawDeep(&snap, 0); err != nil {
		t.Fatal(err)
	}
	mustValid(t, snap)
	before := cloneSnapshot(snap)
	if _, err := LayOn(&snap, 1, []Card{C(Hearts, Eight)}); err == nil {
		t.Fatal("lay used the only connector")
	}
	unchanged(t, before, &snap)
	if _, err := LayOn(&snap, 0, []Card{C(Hearts, Nine)}); err == nil {
		t.Fatal("added the nine across a gap")
	}
	unchanged(t, before, &snap)
	if _, err := LayOn(&snap, 0, []Card{C(Hearts, Eight), C(Hearts, Nine)}); err != nil {
		t.Fatal(err)
	}
	if snap.Obligation != nil {
		t.Fatal("obligation remained")
	}
	assertRun(t, snap.Melds[0], []Card{
		C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven), C(Hearts, Eight), C(Hearts, Nine),
	})
	if len(snap.Melds[1].Cards) != 3 {
		t.Fatal("set changed")
	}
	mustValid(t, snap)
}

func TestLayOnAcceptsReversedRunOrder(t *testing.T) {
	t.Run("obligation is the further card", func(t *testing.T) {
		hand := []Card{
			C(Hearts, Eight), C(Clubs, Four), C(Diamonds, Six), C(Clubs, King),
			C(Spades, Ace), C(Diamonds, Three), C(Spades, Two), C(Clubs, Five),
			C(Clubs, Nine), C(Diamonds, Jack),
		}
		snap := mustPosition(t, Snapshot{
			Hands:   [2][]Card{hand, nil},
			Discard: []Card{C(Hearts, Nine), C(Diamonds, Two)},
			Melds: []Meld{
				runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
			},
			Opened: [2]bool{true, true},
			Dealer: Seat1, Turn: Seat0, Phase: PhaseDraw,
		}, restStock, [2]int{0, 10})
		if _, err := DrawDeep(&snap, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Nine)}); err == nil {
			t.Fatal("added the nine across a gap")
		}
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Nine), C(Hearts, Eight)}); err != nil {
			t.Fatal(err)
		}
		if snap.Obligation != nil {
			t.Fatal("obligation remained")
		}
		assertRun(t, snap.Melds[0], []Card{
			C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven), C(Hearts, Eight), C(Hearts, Nine),
		})
		mustValid(t, snap)
	})

	t.Run("obligation is the connector", func(t *testing.T) {
		hand := []Card{
			C(Hearts, Nine), C(Clubs, Four), C(Diamonds, Six), C(Clubs, King),
			C(Spades, Ace), C(Diamonds, Three), C(Spades, Two), C(Clubs, Five),
			C(Clubs, Nine), C(Diamonds, Jack),
		}
		snap := mustPosition(t, Snapshot{
			Hands:   [2][]Card{hand, nil},
			Discard: []Card{C(Hearts, Eight), C(Diamonds, Two)},
			Melds: []Meld{
				runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
			},
			Opened: [2]bool{true, true},
			Dealer: Seat1, Turn: Seat0, Phase: PhaseDraw,
		}, restStock, [2]int{0, 10})
		if _, err := DrawDeep(&snap, 0); err != nil {
			t.Fatal(err)
		}
		if snap.Obligation == nil || *snap.Obligation != C(Hearts, Eight) {
			t.Fatalf("obligation %v", snap.Obligation)
		}
		if _, err := LayOn(&snap, 0, []Card{C(Hearts, Nine), C(Hearts, Eight)}); err != nil {
			t.Fatal(err)
		}
		if snap.Obligation != nil {
			t.Fatal("obligation remained")
		}
		assertRun(t, snap.Melds[0], []Card{
			C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven), C(Hearts, Eight), C(Hearts, Nine),
		})
		mustValid(t, snap)
	})
}

func TestPassesAndStalemate(t *testing.T) {
	t.Run("same card while the stock has cards", func(t *testing.T) {
		snap, err := StartHand(Seat0, NewDeck())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DrawTop(&snap); err != nil {
			t.Fatal(err)
		}
		if snap.Obligation != nil || len(snap.Drawn) != 1 {
			t.Fatalf("top draw %+v", snap.Drawn)
		}
		drawn := snap.Drawn[0]
		result, err := Discard(&snap, drawn)
		if err != nil || result != nil {
			t.Fatalf("result %v err %v", result, err)
		}
		if snap.PrevPass || snap.Turn != Seat0 || snap.Phase != PhaseDraw {
			t.Fatalf("prev %v turn %d phase %s", snap.PrevPass, snap.Turn, snap.Phase)
		}
		if len(snap.Hands[Seat1]) != 10 || snap.Discard[len(snap.Discard)-1] != drawn {
			t.Fatalf("hand %v top %v", snap.Hands[Seat1], snap.Discard[len(snap.Discard)-1])
		}
		if len(snap.Stock) == 0 {
			t.Fatal("stock was empty")
		}
		mustValid(t, snap)
	})

	t.Run("consecutive passes", func(t *testing.T) {
		pass := C(Diamonds, Two)
		snap := mustPosition(t, Snapshot{
			Hands: [2][]Card{
				{C(Clubs, Five), pass},
				{C(Hearts, Ace)},
			},
			Dealer: Seat1, Turn: Seat0, Phase: PhasePlay,
			DrawSource: SourceDiscard,
			Drawn:      []Card{pass},
		}, restDiscard, [2]int{})
		if len(snap.Stock) != 0 {
			t.Fatal("stock was not empty")
		}
		result, err := Discard(&snap, pass)
		if err != nil || result != nil {
			t.Fatalf("first pass result %v err %v", result, err)
		}
		if !snap.PrevPass || snap.Turn != Seat1 || snap.Phase != PhaseDraw {
			t.Fatalf("after one pass prev %v turn %d phase %s", snap.PrevPass, snap.Turn, snap.Phase)
		}
		if len(snap.Hands[0]) != 1 || snap.Hands[0][0] != C(Clubs, Five) {
			t.Fatalf("hand0 %v", snap.Hands[0])
		}
		mustValid(t, snap)

		if _, err := DrawTop(&snap); err != nil {
			t.Fatal(err)
		}
		result, err = Discard(&snap, C(Hearts, Ace))
		if err != nil || result != nil {
			t.Fatalf("non-pass result %v err %v", result, err)
		}
		if snap.PrevPass {
			t.Fatal("non-pass left PrevPass set")
		}
		if snap.Turn != Seat0 || snap.Phase != PhaseDraw {
			t.Fatalf("turn %d phase %s", snap.Turn, snap.Phase)
		}
		mustValid(t, snap)

		if _, err := DrawTop(&snap); err != nil {
			t.Fatal(err)
		}
		result, err = Discard(&snap, C(Hearts, Ace))
		if err != nil || result != nil {
			t.Fatalf("second single pass result %v err %v", result, err)
		}
		if !snap.PrevPass || result != nil {
			t.Fatal("one pass ended the hand")
		}

		if _, err := DrawTop(&snap); err != nil {
			t.Fatal(err)
		}
		result, err = Discard(&snap, C(Hearts, Ace))
		if err != nil {
			t.Fatal(err)
		}
		if result == nil || result.End != "stalemate" || result.WentOut != nil {
			t.Fatalf("result %+v", result)
		}
		if result.Scores[0] != (HandScore{Deadwood: 5, Net: -5}) || result.Scores[1] != (HandScore{Deadwood: 5, Net: -5}) {
			t.Fatalf("scores %+v", result.Scores)
		}
		if len(snap.Hands[0]) != 1 || len(snap.Hands[1]) != 1 {
			t.Fatalf("hands %v %v", snap.Hands[0], snap.Hands[1])
		}
	})
}

func TestGoingOutExample(t *testing.T) {
	eight := C(Hearts, Eight)
	snap := mustPosition(t, Snapshot{
		Hands: [2][]Card{
			{C(Spades, King)},
			{C(Spades, Ace), C(Hearts, Two)},
		},
		Melds: []Meld{
			setOf(Seat0, C(Hearts, Seven), C(Diamonds, Seven), C(Clubs, Seven)),
			{Kind: MeldRun, Cards: []LaidCard{
				{Card: eight, By: Seat0},
				{Card: C(Hearts, Nine), By: Seat1},
				{Card: C(Hearts, Ten), By: Seat1},
			}},
		},
		Dealer: Seat1, Turn: Seat0, Phase: PhasePlay,
		Opened:     [2]bool{true, true},
		LaidPoints: [2]int{20, 20},
		DrawSource: SourceStock,
		Drawn:      []Card{eight},
	}, restStock, [2]int{})

	result, err := Discard(&snap, C(Spades, King))
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.End != "went_out" || result.WentOut == nil || *result.WentOut != Seat0 {
		t.Fatalf("result %+v", result)
	}
	if snap.Turn != Seat0 || len(snap.Hands[0]) != 0 {
		t.Fatalf("turn %d hand %v", snap.Turn, snap.Hands[0])
	}
	if result.Scores[0] != (HandScore{Laid: 20, Deadwood: 0, Net: 20}) {
		t.Fatalf("A %+v", result.Scores[0])
	}
	if result.Scores[1] != (HandScore{Laid: 20, Deadwood: 20, Net: 0}) {
		t.Fatalf("B %+v", result.Scores[1])
	}
	if snap.Discard[len(snap.Discard)-1] != C(Spades, King) {
		t.Fatal("king was not the discard")
	}
}

func TestStalemateExample(t *testing.T) {
	pass := C(Clubs, Two)
	snap := mustPosition(t, Snapshot{
		Hands: [2][]Card{
			{C(Hearts, Ace), pass},
			{C(Diamonds, Ace), C(Spades, King)},
		},
		Melds: []Meld{
			setOf(Seat0, C(Clubs, King), C(Diamonds, King), C(Hearts, King)),
			runOf(Seat1, C(Clubs, Eight), C(Clubs, Nine), C(Clubs, Ten)),
		},
		Dealer: Seat0, Turn: Seat0, Phase: PhasePlay,
		Opened:     [2]bool{true, true},
		LaidPoints: [2]int{30, 20},
		DrawSource: SourceDiscard,
		Drawn:      []Card{pass},
	}, restDiscard, [2]int{})
	if len(snap.Stock) != 0 {
		t.Fatalf("stock %d", len(snap.Stock))
	}

	result, err := Discard(&snap, pass)
	if err != nil || result != nil {
		t.Fatalf("first pass result %v err %v", result, err)
	}
	if !snap.PrevPass {
		t.Fatal("first pass did not stick")
	}
	if _, err := DrawTop(&snap); err != nil {
		t.Fatal(err)
	}
	result, err = Discard(&snap, pass)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.End != "stalemate" || result.WentOut != nil {
		t.Fatalf("result %+v", result)
	}
	if result.Scores[0] != (HandScore{Laid: 30, Deadwood: 15, Net: 15}) {
		t.Fatalf("A %+v", result.Scores[0])
	}
	if result.Scores[1] != (HandScore{Laid: 20, Deadwood: 25, Net: -5}) {
		t.Fatalf("B %+v", result.Scores[1])
	}
	if snap.Turn != Seat1 {
		t.Fatal("stalemate passed the turn")
	}
}

func TestPublicOmitsSecretsAfterDrawAndLay(t *testing.T) {
	snap, err := StartHand(Seat1, NewDeck())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.Obligation != nil || snap.DrawSource != SourceStock || snap.Drawn[0] != C(Diamonds, Nine) {
		t.Fatalf("stock draw source %q drawn %v obl %v", snap.DrawSource, snap.Drawn, snap.Obligation)
	}
	if _, err := LayNew(&snap, []Card{C(Clubs, Three), C(Clubs, Ace), C(Clubs, Two)}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, snap.Melds[0], []Card{C(Clubs, Ace), C(Clubs, Two), C(Clubs, Three)})
	mustValid(t, snap)

	for _, viewer := range []Seat{Seat0, Seat1} {
		view := snap.Public(viewer, [2]int{}, [2]int{})
		if view.StockCount != 30 || view.OpponentCount != len(snap.Hands[viewer.Other()]) {
			t.Fatalf("viewer %d count %d stock %d", viewer, view.OpponentCount, view.StockCount)
		}
		body, err := json.Marshal(view)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		for _, secret := range snap.Hands[viewer.Other()] {
			if strings.Contains(text, secret.string()) {
				t.Fatalf("viewer %d leaked opponent %v in %s", viewer, secret, text)
			}
		}
		for _, secret := range snap.Stock {
			if strings.Contains(text, secret.string()) {
				t.Fatalf("viewer %d leaked stock %v in %s", viewer, secret, text)
			}
		}
	}
	own := snap.Public(Seat0, [2]int{}, [2]int{})
	if !containsCard(own.YourHand, C(Diamonds, Nine)) || !containsCard(own.YourHand, C(Clubs, Four)) {
		t.Fatalf("own hand %v", own.YourHand)
	}
}

func TestSetOfFourOpensAndLayoffDoesNot(t *testing.T) {
	t.Run("set of four opens", func(t *testing.T) {
		kings := []Card{C(Clubs, King), C(Diamonds, King), C(Hearts, King), C(Spades, King)}
		snap := playHand(t, C(Clubs, Five), kings...)
		if _, err := LayNew(&snap, []Card{kings[2], kings[0], kings[3], kings[1]}); err != nil {
			t.Fatal(err)
		}
		if !snap.Opened[0] || snap.LaidPoints[0] != 40 || len(snap.Melds[0].Cards) != 4 {
			t.Fatalf("opened %v points %d meld %d", snap.Opened[0], snap.LaidPoints[0], len(snap.Melds[0].Cards))
		}
		if snap.Melds[0].Kind != MeldSet {
			t.Fatal(snap.Melds[0].Kind)
		}
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Clubs, Five)}); err == nil {
			t.Fatal("added a fifth card")
		}
		unchanged(t, before, &snap)
		mustValid(t, snap)
	})

	t.Run("layoff while closed", func(t *testing.T) {
		snap := mustPosition(t, Snapshot{
			Hands: [2][]Card{
				{C(Spades, Ace), C(Clubs, Five)},
				nil,
			},
			Melds:  []Meld{setOf(Seat1, C(Clubs, Ace), C(Diamonds, Ace), C(Hearts, Ace))},
			Dealer: Seat1, Turn: Seat0, Phase: PhasePlay,
			DrawSource: SourceStock,
			Drawn:      []Card{C(Clubs, Five)},
		}, restStock, [2]int{0, 10})
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Spades, Ace)}); err == nil {
			t.Fatal("layoff opened a closed player")
		}
		unchanged(t, before, &snap)
		if snap.Opened[0] {
			t.Fatal("opened flag changed")
		}
	})

	t.Run("fourth card then a fifth", func(t *testing.T) {
		snap := mustPosition(t, Snapshot{
			Hands: [2][]Card{
				{C(Hearts, Queen), C(Diamonds, Queen), C(Clubs, Queen), C(Spades, King), C(Clubs, Five)},
				nil,
			},
			Melds:  []Meld{setOf(Seat1, C(Clubs, King), C(Diamonds, King), C(Hearts, King))},
			Dealer: Seat1, Turn: Seat0, Phase: PhasePlay,
			DrawSource: SourceStock,
			Drawn:      []Card{C(Clubs, Five)},
		}, restStock, [2]int{0, 10})
		if _, err := LayNew(&snap, []Card{C(Clubs, Queen), C(Diamonds, Queen), C(Hearts, Queen)}); err != nil {
			t.Fatal(err)
		}
		if !snap.Opened[0] || snap.Opened[1] {
			t.Fatalf("opened %v", snap.Opened)
		}
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Spades, King), C(Clubs, Five)}); err == nil {
			t.Fatal("fifth card was added with the fourth")
		}
		unchanged(t, before, &snap)
		if len(snap.Melds[0].Cards) != 3 {
			t.Fatal("partial layoff stuck")
		}
		if _, err := LayOn(&snap, 0, []Card{C(Spades, King)}); err != nil {
			t.Fatal(err)
		}
		if snap.LaidPoints[0] != 30+10 || snap.Melds[0].Cards[3].By != Seat0 {
			t.Fatalf("points %d last %+v", snap.LaidPoints[0], snap.Melds[0].Cards[3])
		}
		if !snap.Opened[0] || snap.Opened[1] {
			t.Fatal("layoff changed who has opened")
		}
		held := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{C(Clubs, Five)}); err == nil {
			t.Fatal("added a fifth card")
		}
		unchanged(t, held, &snap)
		mustValid(t, snap)
	})
}

func TestDrawHasNoObligationUntilDeepLay(t *testing.T) {
	snap, err := StartHand(Seat1, NewDeck())
	if err != nil {
		t.Fatal(err)
	}
	stockTop := snap.Stock[0]
	if _, err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.Obligation != nil || snap.Drawn[0] != stockTop || snap.DrawSource != SourceStock {
		t.Fatal("stock draw created an obligation")
	}
	if _, err := Discard(&snap, snap.Hands[0][0]); err != nil {
		t.Fatal(err)
	}
	if _, err := DrawTop(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.Obligation != nil || snap.DrawSource != SourceDiscard || len(snap.Drawn) != 1 {
		t.Fatal("top discard created an obligation")
	}
	// Discard a card that was already in the hand, not the one just taken.
	var other Card
	for _, card := range snap.Hands[snap.Turn] {
		if card != snap.Drawn[0] {
			other = card
			break
		}
	}
	if _, err := Discard(&snap, other); err != nil {
		t.Fatal(err)
	}

	hand := []Card{
		C(Hearts, Seven), C(Diamonds, Seven), C(Hearts, Ace), C(Clubs, Two),
		C(Diamonds, Three), C(Spades, Four), C(Hearts, Five), C(Clubs, Six),
		C(Diamonds, Eight), C(Clubs, Nine),
	}
	deep := mustPosition(t, Snapshot{
		Hands:   [2][]Card{hand, nil},
		Discard: []Card{C(Clubs, Seven), C(Spades, Nine)},
		Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
	}, restStock, [2]int{0, 10})
	if _, err := DrawDeep(&deep, 0); err != nil {
		t.Fatal(err)
	}
	if deep.Obligation == nil || *deep.Obligation != C(Clubs, Seven) {
		t.Fatalf("obligation %v drawn %v", deep.Obligation, deep.Drawn)
	}
	before := cloneSnapshot(deep)
	if _, err := Discard(&deep, C(Hearts, Ace)); err == nil {
		t.Fatal("discarded before the obligation was laid")
	}
	unchanged(t, before, &deep)
	if _, err := Discard(&deep, C(Clubs, Seven)); err == nil {
		t.Fatal("discarded the obligation")
	}
	unchanged(t, before, &deep)
	if _, err := LayNew(&deep, []Card{C(Clubs, Seven), C(Hearts, Seven), C(Diamonds, Seven)}); err != nil {
		t.Fatal(err)
	}
	if deep.Obligation != nil || !deep.Opened[0] || deep.LaidPoints[0] != 15 {
		t.Fatalf("obl %v opened %v points %d", deep.Obligation, deep.Opened[0], deep.LaidPoints[0])
	}
	mustValid(t, deep)
	result, err := Discard(&deep, C(Hearts, Ace))
	if err != nil || result != nil {
		t.Fatalf("result %v err %v", result, err)
	}
	mustValid(t, deep)
}

func TestEmptyPilesAreAStalemate(t *testing.T) {
	base := func(t *testing.T, phase Phase) Snapshot {
		t.Helper()
		meld := setOf(Seat0, C(Clubs, Ace), C(Diamonds, Ace), C(Hearts, Ace))
		var rest []Card
		used := map[Card]bool{
			C(Clubs, Ace): true, C(Diamonds, Ace): true, C(Hearts, Ace): true,
		}
		for _, card := range NewDeck() {
			if !used[card] {
				rest = append(rest, card)
			}
		}
		snap := Snapshot{
			Hands:  [2][]Card{rest[:26], rest[26:]},
			Melds:  []Meld{meld},
			Dealer: Seat0, Turn: Seat1, Phase: phase,
		}
		if phase == PhasePlay {
			snap.DrawSource = SourceStock
			snap.Drawn = []Card{rest[26]}
		}
		if err := snap.Validate(); err != nil {
			t.Fatal(err)
		}
		return snap
	}

	t.Run("draw phase", func(t *testing.T) {
		snap := base(t, PhaseDraw)
		before := cloneSnapshot(snap)
		for _, call := range []func(*Snapshot) (*HandResult, error){
			DrawStock,
			DrawTop,
			func(s *Snapshot) (*HandResult, error) { return DrawDeep(s, 0) },
			func(s *Snapshot) (*HandResult, error) { return DrawDeep(s, -1) },
		} {
			fresh := cloneSnapshot(before)
			result, err := call(&fresh)
			if err != nil || result == nil || result.End != "stalemate" || result.WentOut != nil {
				t.Fatalf("result %+v err %v", result, err)
			}
			unchanged(t, before, &fresh)
			for seat := 0; seat < 2; seat++ {
				dead := 0
				for _, card := range fresh.Hands[seat] {
					dead += card.Points()
				}
				want := HandScore{Laid: fresh.LaidPoints[seat], Deadwood: dead, Net: fresh.LaidPoints[seat] - dead}
				if result.Scores[seat] != want || want.Net >= 0 {
					t.Fatalf("seat %d got %+v want %+v", seat, result.Scores[seat], want)
				}
			}
		}
	})

	t.Run("play phase is not a draw", func(t *testing.T) {
		snap := base(t, PhasePlay)
		before := cloneSnapshot(snap)
		result, err := DrawStock(&snap)
		if err == nil || result != nil {
			t.Fatalf("result %v err %v", result, err)
		}
		unchanged(t, before, &snap)
	})
}

func TestMissingPileIsNotAStalemate(t *testing.T) {
	snap := mustPosition(t, Snapshot{
		Hands:   [2][]Card{nil, nil},
		Discard: []Card{C(Clubs, Ace)},
		Dealer:  Seat0, Turn: Seat1, Phase: PhaseDraw,
	}, restStock, [2]int{10, 10})
	// Move every stock card into the hand so the stock is the only empty pile.
	snap.Hands[0] = append(snap.Hands[0], snap.Stock...)
	snap.Stock = nil
	if err := snap.Validate(); err != nil {
		t.Fatal(err)
	}
	before := cloneSnapshot(snap)
	result, err := DrawStock(&snap)
	if err == nil || result != nil {
		t.Fatalf("stock result %v err %v", result, err)
	}
	unchanged(t, before, &snap)

	emptyDiscard := mustPosition(t, Snapshot{
		Hands:  [2][]Card{nil, nil},
		Dealer: Seat0, Turn: Seat0, Phase: PhaseDraw,
	}, restStock, [2]int{10, 10})
	before = cloneSnapshot(emptyDiscard)
	result, err = DrawTop(&emptyDiscard)
	if err == nil || result != nil {
		t.Fatalf("top result %v err %v", result, err)
	}
	unchanged(t, before, &emptyDiscard)
	result, err = DrawDeep(&emptyDiscard, 0)
	if err == nil || result != nil {
		t.Fatalf("deep result %v err %v", result, err)
	}
	unchanged(t, before, &emptyDiscard)
}

func TestWrongPhase(t *testing.T) {
	snap, err := StartHand(Seat1, NewDeck())
	if err != nil {
		t.Fatal(err)
	}
	before := cloneSnapshot(snap)
	if _, err := LayNew(&snap, []Card{C(Clubs, Ace), C(Clubs, Two), C(Clubs, Three)}); err == nil {
		t.Fatal("lay during draw")
	}
	unchanged(t, before, &snap)
	if _, err := Discard(&snap, snap.Hands[0][0]); err == nil {
		t.Fatal("discard during draw")
	}
	unchanged(t, before, &snap)
	if _, err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	drawn := cloneSnapshot(snap)
	if _, err := DrawTop(&snap); err == nil {
		t.Fatal("second draw")
	}
	unchanged(t, drawn, &snap)
	if _, err := DrawDeep(&snap, 0); err == nil {
		t.Fatal("deep draw during play")
	}
	unchanged(t, drawn, &snap)
}

func C(suit Suit, rank Rank) Card {
	return Card{Suit: suit, Rank: rank}
}

func runOf(by Seat, cards ...Card) Meld {
	return Meld{Kind: MeldRun, Cards: laidCards(cards, by)}
}

func setOf(by Seat, cards ...Card) Meld {
	ordered, ok := orderSet(cards)
	if !ok {
		ordered = cards
	}
	return Meld{Kind: MeldSet, Cards: laidCards(ordered, by)}
}

func assertRun(t *testing.T, meld Meld, cards []Card) {
	t.Helper()
	if meld.Kind != MeldRun || len(meld.Cards) != len(cards) {
		t.Fatalf("meld %+v", meld)
	}
	for i, card := range cards {
		if meld.Cards[i].Card != card {
			t.Fatalf("card %d got %v want %v", i, meld.Cards[i].Card, card)
		}
	}
}

type restWhere int

const (
	restStock restWhere = iota
	restDiscard
)

func mustPosition(t *testing.T, s Snapshot, rest restWhere, fill [2]int) Snapshot {
	t.Helper()
	s.Hands[0] = append([]Card(nil), s.Hands[0]...)
	s.Hands[1] = append([]Card(nil), s.Hands[1]...)
	s.Discard = append([]Card(nil), s.Discard...)
	s.Stock = append([]Card(nil), s.Stock...)
	s.Drawn = append([]Card(nil), s.Drawn...)
	if s.Melds != nil {
		melds := make([]Meld, len(s.Melds))
		for i, meld := range s.Melds {
			melds[i] = Meld{Kind: meld.Kind, Cards: append([]LaidCard(nil), meld.Cards...)}
		}
		s.Melds = melds
	}
	if s.Obligation != nil {
		card := *s.Obligation
		s.Obligation = &card
	}
	used := map[Card]bool{}
	mark := func(cards []Card) {
		t.Helper()
		for _, card := range cards {
			if !card.Valid() {
				t.Fatalf("invalid %+v", card)
			}
			if used[card] {
				t.Fatalf("duplicate %s %s", card.Rank, card.Suit)
			}
			used[card] = true
		}
	}
	mark(s.Hands[0])
	mark(s.Hands[1])
	mark(s.Discard)
	mark(s.Stock)
	for _, meld := range s.Melds {
		for _, laid := range meld.Cards {
			if !laid.By.Valid() {
				t.Fatal("laid seat")
			}
			mark([]Card{laid.Card})
		}
	}
	var unused []Card
	for _, card := range NewDeck() {
		if !used[card] {
			unused = append(unused, card)
		}
	}
	take := func(n int) []Card {
		t.Helper()
		if n > len(unused) {
			t.Fatalf("need %d unused, have %d", n, len(unused))
		}
		out := append([]Card(nil), unused[:n]...)
		unused = unused[n:]
		return out
	}
	for i := 0; i < 2; i++ {
		if fill[i] == 0 {
			continue
		}
		s.Hands[i] = append(s.Hands[i], take(fill[i])...)
	}
	switch rest {
	case restStock:
		s.Stock = append(s.Stock, unused...)
	case restDiscard:
		s.Discard = append(s.Discard, unused...)
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	return s
}

func playHand(t *testing.T, keeper Card, cards ...Card) Snapshot {
	t.Helper()
	hand := append([]Card(nil), cards...)
	hand = append(hand, keeper)
	return mustPosition(t, Snapshot{
		Hands:      [2][]Card{hand, nil},
		Melds:      []Meld{},
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		DrawSource: SourceStock,
		Drawn:      []Card{keeper},
	}, restStock, [2]int{0, 10})
}

func runExtension(t *testing.T, opened bool) Snapshot {
	t.Helper()
	hand := []Card{
		C(Clubs, Four), C(Diamonds, Six), C(Clubs, Nine), C(Clubs, Jack),
		C(Diamonds, Queen), C(Spades, Two), C(Diamonds, Three), C(Clubs, King),
		C(Diamonds, Ace), C(Clubs, Five),
	}
	return mustPosition(t, Snapshot{
		Hands:   [2][]Card{hand, nil},
		Discard: []Card{C(Hearts, Eight), C(Spades, Ace)},
		Melds:   []Meld{runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
		Opened:  [2]bool{opened, false},
		Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
	}, restStock, [2]int{0, 10})
}

func mustValid(t *testing.T, snap Snapshot) {
	t.Helper()
	if err := snap.Validate(); err != nil {
		t.Fatal(err)
	}
}

func unchanged(t *testing.T, before Snapshot, snap *Snapshot) {
	t.Helper()
	if reflect.DeepEqual(before, *snap) {
		return
	}
	t.Fatalf("snapshot changed\nbefore: %s\nafter: %s", snapText(before), snapText(*snap))
}

func snapText(s Snapshot) string {
	obl := "nil"
	if s.Obligation != nil {
		obl = string(s.Obligation.Rank) + " " + string(s.Obligation.Suit)
	}
	return fmt.Sprintf("turn=%d phase=%s prev=%v obl=%s src=%q drawn=%v opened=%v laid=%v\nhand0=%v\nhand1=%v\ndiscard=%v\nstockN=%d\nmelds=%d",
		s.Turn, s.Phase, s.PrevPass, obl, s.DrawSource, s.Drawn, s.Opened, s.LaidPoints,
		s.Hands[0], s.Hands[1], s.Discard, len(s.Stock), len(s.Melds))
}

func TestSetChoiceBlocksTheNextRunCard(t *testing.T) {
	eight := C(Hearts, Eight)
	nine := C(Hearts, Nine)
	four := C(Hearts, Four)
	keeper := C(Spades, King)
	snap := layChoice(t, []Card{eight, nine, four, keeper}, []Meld{
		runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
		setOf(Seat1, C(Clubs, Eight), C(Diamonds, Eight), C(Spades, Eight)),
	})
	if _, err := LayOn(&snap, 1, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	if len(snap.RunBlocks) != 1 || snap.RunBlocks[0].Meld != 0 || snap.RunBlocks[0].Card != nine {
		t.Fatalf("blocks %+v", snap.RunBlocks)
	}
	before := cloneSnapshot(snap)
	if _, err := LayOn(&snap, 0, []Card{nine}); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("blocked lay err %v", err)
	}
	unchanged(t, before, &snap)
	if _, err := LayOn(&snap, 0, []Card{four}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, snap.Melds[0], []Card{four, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)})
}

func TestOtherPlayerIsBoundByTheRunBlock(t *testing.T) {
	eight := C(Hearts, Eight)
	nine := C(Hearts, Nine)
	spare := C(Clubs, Two)
	keeper := C(Spades, King)
	snap := mustPosition(t, Snapshot{
		Hands: [2][]Card{{eight, keeper}, {nine, spare}},
		Melds: []Meld{
			runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
			setOf(Seat1, C(Clubs, Eight), C(Diamonds, Eight), C(Spades, Eight)),
		},
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		Opened:     [2]bool{true, true},
		DrawSource: SourceStock,
		Drawn:      []Card{keeper},
	}, restStock, [2]int{0, 0})
	if _, err := LayOn(&snap, 1, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	snap.Turn = Seat1
	snap.Drawn = []Card{spare}
	mustValid(t, snap)
	before := cloneSnapshot(snap)
	if _, err := LayOn(&snap, 0, []Card{nine}); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("other player err %v", err)
	}
	unchanged(t, before, &snap)
}

func TestLowEndChoiceBlocksTheNextLowerCard(t *testing.T) {
	seven := C(Hearts, Seven)
	six := C(Hearts, Six)
	jack := C(Hearts, Jack)
	keeper := C(Spades, King)
	snap := layChoice(t, []Card{seven, six, jack, keeper}, []Meld{
		runOf(Seat1, C(Hearts, Eight), C(Hearts, Nine), C(Hearts, Ten)),
		setOf(Seat1, C(Clubs, Seven), C(Diamonds, Seven), C(Spades, Seven)),
	})
	if _, err := LayOn(&snap, 1, []Card{seven}); err != nil {
		t.Fatal(err)
	}
	if len(snap.RunBlocks) != 1 || snap.RunBlocks[0].Meld != 0 || snap.RunBlocks[0].Card != six {
		t.Fatalf("blocks %+v", snap.RunBlocks)
	}
	before := cloneSnapshot(snap)
	if _, err := LayOn(&snap, 0, []Card{six}); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("blocked lay err %v", err)
	}
	unchanged(t, before, &snap)
	if _, err := LayOn(&snap, 0, []Card{jack}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, snap.Melds[0], []Card{C(Hearts, Eight), C(Hearts, Nine), C(Hearts, Ten), jack})
}

func TestChoosingTheRunLeavesTheNextCardOpen(t *testing.T) {
	eight := C(Hearts, Eight)
	nine := C(Hearts, Nine)
	keeper := C(Spades, King)
	snap := layChoice(t, []Card{eight, nine, keeper}, []Meld{
		runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
		setOf(Seat1, C(Clubs, Eight), C(Diamonds, Eight), C(Spades, Eight)),
	})
	if _, err := LayOn(&snap, 0, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	if len(snap.RunBlocks) != 0 {
		t.Fatalf("run choice stored %+v", snap.RunBlocks)
	}
	if _, err := LayOn(&snap, 0, []Card{nine}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, snap.Melds[0], []Card{C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven), eight, nine})
}

func TestOneFitLayDoesNotBlock(t *testing.T) {
	eight := C(Hearts, Eight)
	five := C(Hearts, Five)
	keeper := C(Spades, King)
	snap := layChoice(t, []Card{eight, five, keeper}, []Meld{
		runOf(Seat1, C(Hearts, Two), C(Hearts, Three), C(Hearts, Four)),
		setOf(Seat1, C(Clubs, Eight), C(Diamonds, Eight), C(Spades, Eight)),
	})
	if _, err := LayOn(&snap, 1, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	if len(snap.RunBlocks) != 0 {
		t.Fatalf("single fit stored %+v", snap.RunBlocks)
	}
	if _, err := LayOn(&snap, 0, []Card{five}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, snap.Melds[0], []Card{C(Hearts, Two), C(Hearts, Three), C(Hearts, Four), five})
}

func TestRunBlockStaysOnThatRun(t *testing.T) {
	eight := C(Hearts, Eight)
	nine := C(Hearts, Nine)
	keeper := C(Spades, King)
	snap := layChoice(t, []Card{eight, nine, keeper}, []Meld{
		runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
		setOf(Seat1, C(Clubs, Eight), C(Diamonds, Eight), C(Spades, Eight)),
		runOf(Seat1, C(Hearts, Ten), C(Hearts, Jack), C(Hearts, Queen)),
	})
	if _, err := LayOn(&snap, 1, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	before := cloneSnapshot(snap)
	if _, err := LayOn(&snap, 0, []Card{nine}); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("same run err %v", err)
	}
	unchanged(t, before, &snap)
	if _, err := LayOn(&snap, 2, []Card{nine}); err != nil {
		t.Fatal(err)
	}
	assertRun(t, snap.Melds[2], []Card{nine, C(Hearts, Ten), C(Hearts, Jack), C(Hearts, Queen)})
}

func TestAceChoiceDoesNotWrap(t *testing.T) {
	keeper := C(Spades, King)
	t.Run("high ace", func(t *testing.T) {
		ace := C(Hearts, Ace)
		snap := layChoice(t, []Card{ace, keeper}, []Meld{
			runOf(Seat1, C(Hearts, Jack), C(Hearts, Queen), C(Hearts, King)),
			setOf(Seat1, C(Clubs, Ace), C(Diamonds, Ace), C(Spades, Ace)),
		})
		if _, err := LayOn(&snap, 1, []Card{ace}); err != nil {
			t.Fatal(err)
		}
		if len(snap.RunBlocks) != 0 {
			t.Fatalf("high ace stored %+v", snap.RunBlocks)
		}
	})
	t.Run("low ace", func(t *testing.T) {
		ace := C(Hearts, Ace)
		snap := layChoice(t, []Card{ace, keeper}, []Meld{
			runOf(Seat1, C(Hearts, Two), C(Hearts, Three), C(Hearts, Four)),
			setOf(Seat1, C(Clubs, Ace), C(Diamonds, Ace), C(Spades, Ace)),
		})
		if _, err := LayOn(&snap, 1, []Card{ace}); err != nil {
			t.Fatal(err)
		}
		if len(snap.RunBlocks) != 0 {
			t.Fatalf("low ace stored %+v", snap.RunBlocks)
		}
	})
	t.Run("king blocks the high ace", func(t *testing.T) {
		king := C(Hearts, King)
		ace := C(Hearts, Ace)
		snap := layChoice(t, []Card{king, ace, C(Clubs, Two)}, []Meld{
			runOf(Seat1, C(Hearts, Ten), C(Hearts, Jack), C(Hearts, Queen)),
			setOf(Seat1, C(Clubs, King), C(Diamonds, King), C(Spades, King)),
		})
		if _, err := LayOn(&snap, 1, []Card{king}); err != nil {
			t.Fatal(err)
		}
		if len(snap.RunBlocks) != 1 || snap.RunBlocks[0].Card != ace || snap.RunBlocks[0].Meld != 0 {
			t.Fatalf("blocks %+v", snap.RunBlocks)
		}
		before := cloneSnapshot(snap)
		if _, err := LayOn(&snap, 0, []Card{ace}); err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("ace err %v", err)
		}
		unchanged(t, before, &snap)
	})
}

func layChoice(t *testing.T, hand []Card, melds []Meld) Snapshot {
	t.Helper()
	keeper := hand[len(hand)-1]
	return mustPosition(t, Snapshot{
		Hands:      [2][]Card{append([]Card(nil), hand...), nil},
		Melds:      melds,
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		Opened:     [2]bool{true, true},
		DrawSource: SourceStock,
		Drawn:      []Card{keeper},
	}, restStock, [2]int{0, 1})
}

func TestUndoLayThenDiscardUntilTheNextDraw(t *testing.T) {
	sevenH := C(Hearts, Seven)
	sevenD := C(Diamonds, Seven)
	sevenC := C(Clubs, Seven)
	king := C(Spades, King)
	spare := C(Clubs, Two)
	snap := mustPosition(t, Snapshot{
		Hands:      [2][]Card{{sevenH, sevenD, sevenC, king, spare}, {C(Hearts, Ace)}},
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		DrawSource: SourceStock,
		Drawn:      []Card{spare},
	}, restStock, [2]int{0, 8})

	if _, err := LayNew(&snap, []Card{sevenH, sevenD, sevenC}); err != nil {
		t.Fatal(err)
	}
	if !snap.Opened[0] || snap.LaidPoints[0] != 15 || snap.UndoOffer(Seat0) != "lay" || snap.UndoOffer(Seat1) != "" {
		t.Fatalf("after lay opened %v points %d offer %q", snap.Opened[0], snap.LaidPoints[0], snap.UndoOffer(Seat0))
	}
	if err := Undo(&snap, Seat1); err == nil {
		t.Fatal("the other seat undid the lay")
	}
	if err := Undo(&snap, Seat0); err != nil {
		t.Fatal(err)
	}
	if snap.Opened[0] || snap.LaidPoints[0] != 0 || len(snap.Melds) != 0 || !containsCard(snap.Hands[0], sevenH) {
		t.Fatalf("undo lay opened %v points %d melds %d", snap.Opened[0], snap.LaidPoints[0], len(snap.Melds))
	}
	mustValid(t, snap)

	if _, err := LayNew(&snap, []Card{sevenH, sevenD, sevenC}); err != nil {
		t.Fatal(err)
	}
	result, err := Discard(&snap, king)
	if err != nil || result != nil {
		t.Fatalf("discard result %v err %v", result, err)
	}
	if snap.Stats[0].Turns != 1 || snap.Stats[0].PlayableDiscards != 0 {
		t.Fatalf("dead discard stats %+v", snap.Stats[0])
	}
	if snap.Phase != PhaseDraw || snap.Turn != Seat1 || snap.UndoOffer(Seat0) != "discard" {
		t.Fatalf("after discard turn %d phase %s offer %q", snap.Turn, snap.Phase, snap.UndoOffer(Seat0))
	}
	if err := Undo(&snap, Seat0); err != nil {
		t.Fatal(err)
	}
	if snap.Turn != Seat0 || snap.Phase != PhasePlay || !containsCard(snap.Hands[0], king) || snap.Stats[0].Turns != 0 {
		t.Fatalf("undo discard turn %d phase %s stats %+v", snap.Turn, snap.Phase, snap.Stats[0])
	}
	mustValid(t, snap)

	if _, err := Discard(&snap, king); err != nil {
		t.Fatal(err)
	}
	if _, err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.Stats[1].StockDraws != 1 || len(snap.Undo) != 0 {
		t.Fatalf("draw stats %+v undo %d", snap.Stats[1], len(snap.Undo))
	}
	if err := Undo(&snap, Seat0); err == nil {
		t.Fatal("undo survived the next draw")
	}
}

func TestUndoOneLayAtATimeAndARunBlock(t *testing.T) {
	eight := C(Hearts, Eight)
	nine := C(Hearts, Nine)
	king := C(Spades, King)
	snap := mustPosition(t, Snapshot{
		Hands:      [2][]Card{{eight, nine, king}, nil},
		Melds:      []Meld{runOf(Seat0, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		Opened:     [2]bool{true, false},
		DrawSource: SourceStock,
		Drawn:      []Card{king},
	}, restStock, [2]int{0, 10})
	if _, err := LayOn(&snap, 0, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	if _, err := LayOn(&snap, 0, []Card{nine}); err != nil {
		t.Fatal(err)
	}
	if err := Undo(&snap, Seat0); err != nil {
		t.Fatal(err)
	}
	if !containsCard(snap.Hands[0], nine) || containsCard(snap.Hands[0], eight) || len(snap.Melds[0].Cards) != 4 {
		t.Fatalf("first undo hand %v meld %d", snap.Hands[0], len(snap.Melds[0].Cards))
	}
	if err := Undo(&snap, Seat0); err != nil {
		t.Fatal(err)
	}
	if !containsCard(snap.Hands[0], eight) || len(snap.Melds[0].Cards) != 3 || snap.LaidPoints[0] != 0 {
		t.Fatalf("second undo hand %v points %d", snap.Hands[0], snap.LaidPoints[0])
	}
	if err := Undo(&snap, Seat0); err == nil {
		t.Fatal("undo with nothing to reverse")
	}
	mustValid(t, snap)

	blocked := layChoice(t, []Card{eight, nine, C(Hearts, Four), king}, []Meld{
		runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven)),
		setOf(Seat1, C(Clubs, Eight), C(Diamonds, Eight), C(Spades, Eight)),
	})
	if _, err := LayOn(&blocked, 1, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	if len(blocked.RunBlocks) != 1 {
		t.Fatalf("blocks %+v", blocked.RunBlocks)
	}
	if err := Undo(&blocked, Seat0); err != nil {
		t.Fatal(err)
	}
	if len(blocked.RunBlocks) != 0 || !containsCard(blocked.Hands[0], eight) || len(blocked.Melds[1].Cards) != 3 {
		t.Fatalf("block undo blocks %d hand %v", len(blocked.RunBlocks), blocked.Hands[0])
	}
	mustValid(t, blocked)
}

func TestUndoRestoresAnObligation(t *testing.T) {
	hand := []Card{
		C(Hearts, Seven), C(Diamonds, Seven), C(Hearts, Ace), C(Clubs, Two),
		C(Diamonds, Three), C(Spades, Four), C(Hearts, Five), C(Clubs, Six),
		C(Diamonds, Eight), C(Clubs, Nine),
	}
	snap := mustPosition(t, Snapshot{
		Hands:   [2][]Card{hand, nil},
		Discard: []Card{C(Clubs, Seven), C(Spades, Nine)},
		Dealer:  Seat1, Turn: Seat0, Phase: PhaseDraw,
	}, restStock, [2]int{0, 10})
	if _, err := DrawDeep(&snap, 0); err != nil {
		t.Fatal(err)
	}
	if snap.Stats[0].DiscardDraws != 1 || snap.Stats[0].DiscardCards != 2 || snap.UndoOffer(Seat0) != "draw" {
		t.Fatalf("deep stats %+v undo %q", snap.Stats[0], snap.UndoOffer(Seat0))
	}
	if _, err := LayNew(&snap, []Card{C(Clubs, Seven), C(Hearts, Seven), C(Diamonds, Seven)}); err != nil {
		t.Fatal(err)
	}
	if snap.Obligation != nil {
		t.Fatal("obligation stayed after the lay")
	}
	if err := Undo(&snap, Seat0); err != nil {
		t.Fatal(err)
	}
	if snap.Obligation == nil || *snap.Obligation != C(Clubs, Seven) || snap.Opened[0] || len(snap.Melds) != 0 {
		t.Fatalf("restored obl %v opened %v melds %d", snap.Obligation, snap.Opened[0], len(snap.Melds))
	}
	if snap.UndoOffer(Seat0) != "draw" {
		t.Fatalf("draw undo %q", snap.UndoOffer(Seat0))
	}
	mustValid(t, snap)
}

func TestUndoDiscardPileDraw(t *testing.T) {
	king := C(Spades, King)
	two := C(Diamonds, Two)
	eight := C(Hearts, Eight)
	snap := mustPosition(t, Snapshot{
		Hands:   [2][]Card{{king, C(Clubs, Five)}, {eight, C(Hearts, Ace)}},
		Discard: []Card{two},
		Melds:   []Meld{runOf(Seat1, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
		Opened:  [2]bool{false, true},
		Dealer:  Seat1, Turn: Seat0, Phase: PhasePlay,
		DrawSource: SourceStock,
		Drawn:      []Card{king},
	}, restStock, [2]int{0, 7})

	if _, err := Discard(&snap, king); err != nil {
		t.Fatal(err)
	}
	if snap.UndoOffer(Seat0) != "discard" {
		t.Fatalf("discard offer %q", snap.UndoOffer(Seat0))
	}
	if _, err := DrawTop(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.UndoOffer(Seat1) != "draw" || snap.UndoOffer(Seat0) != "" {
		t.Fatalf("offers %q %q", snap.UndoOffer(Seat1), snap.UndoOffer(Seat0))
	}
	if containsCard(snap.Discard, king) || !containsCard(snap.Hands[1], king) {
		t.Fatal("top draw did not take the king")
	}
	if err := Undo(&snap, Seat1); err != nil {
		t.Fatal(err)
	}
	if snap.Phase != PhaseDraw || snap.Turn != Seat1 || snap.UndoOffer(Seat0) != "discard" {
		t.Fatalf("restored turn %d phase %s offer %q", snap.Turn, snap.Phase, snap.UndoOffer(Seat0))
	}
	if !containsCard(snap.Discard, king) || containsCard(snap.Hands[1], king) || snap.Stats[1].DiscardDraws != 0 {
		t.Fatalf("pile %v hand %v stats %+v", snap.Discard, snap.Hands[1], snap.Stats[1])
	}
	mustValid(t, snap)

	if _, err := DrawTop(&snap); err != nil {
		t.Fatal(err)
	}
	if _, err := LayOn(&snap, 0, []Card{eight}); err != nil {
		t.Fatal(err)
	}
	if snap.UndoOffer(Seat1) != "lay" {
		t.Fatalf("after lay %q", snap.UndoOffer(Seat1))
	}
	if err := Undo(&snap, Seat1); err != nil {
		t.Fatal(err)
	}
	if snap.UndoOffer(Seat1) != "draw" || !containsCard(snap.Hands[1], eight) {
		t.Fatalf("after undoing the lay %q hand %v", snap.UndoOffer(Seat1), snap.Hands[1])
	}
	if err := Undo(&snap, Seat1); err != nil {
		t.Fatal(err)
	}

	if _, err := DrawStock(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Undo) != 0 || snap.UndoOffer(Seat1) != "" || snap.UndoOffer(Seat0) != "" {
		t.Fatalf("stock draw undo %d offers %q %q", len(snap.Undo), snap.UndoOffer(Seat1), snap.UndoOffer(Seat0))
	}
	if err := Undo(&snap, Seat1); err == nil {
		t.Fatal("undid a stock draw")
	}

	deep := mustPosition(t, Snapshot{
		Hands:   [2][]Card{nil, {C(Hearts, Nine), C(Clubs, Four)}},
		Discard: []Card{eight, two},
		Melds:   []Meld{runOf(Seat0, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
		Opened:  [2]bool{true, true},
		Dealer:  Seat0, Turn: Seat1, Phase: PhaseDraw,
	}, restStock, [2]int{10, 6})
	if _, err := DrawDeep(&deep, 0); err != nil {
		t.Fatal(err)
	}
	if deep.UndoOffer(Seat1) != "draw" || deep.Obligation == nil || len(deep.Discard) != 0 {
		t.Fatalf("deep offer %q obl %v pile %d", deep.UndoOffer(Seat1), deep.Obligation, len(deep.Discard))
	}
	if err := Undo(&deep, Seat1); err != nil {
		t.Fatal(err)
	}
	if deep.Phase != PhaseDraw || deep.Obligation != nil || deep.Stats[1].DiscardDraws != 0 || deep.Stats[1].DiscardCards != 0 {
		t.Fatalf("phase %s obl %v stats %+v", deep.Phase, deep.Obligation, deep.Stats[1])
	}
	if len(deep.Discard) < 2 || deep.Discard[len(deep.Discard)-2] != eight || deep.Discard[len(deep.Discard)-1] != two {
		t.Fatalf("pile %v", deep.Discard)
	}
	if containsCard(deep.Hands[1], eight) || containsCard(deep.Hands[1], two) {
		t.Fatalf("hand %v", deep.Hands[1])
	}
	mustValid(t, deep)
}

func TestPlayableDiscardIsCounted(t *testing.T) {
	sevenH := C(Hearts, Seven)
	king := C(Spades, King)
	snap := mustPosition(t, Snapshot{
		Hands:      [2][]Card{{sevenH, C(Diamonds, Seven), C(Clubs, Seven), king}, nil},
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		DrawSource: SourceStock,
		Drawn:      []Card{king},
	}, restStock, [2]int{0, 10})
	if _, err := Discard(&snap, sevenH); err != nil {
		t.Fatal(err)
	}
	if snap.Stats[0].PlayableDiscards != 1 || snap.Stats[0].Turns != 1 {
		t.Fatalf("meld discard %+v", snap.Stats[0])
	}

	eight := C(Hearts, Eight)
	layoff := mustPosition(t, Snapshot{
		Hands:      [2][]Card{{eight, king}, nil},
		Melds:      []Meld{runOf(Seat0, C(Hearts, Five), C(Hearts, Six), C(Hearts, Seven))},
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		Opened:     [2]bool{true, false},
		DrawSource: SourceStock,
		Drawn:      []Card{king},
	}, restStock, [2]int{0, 10})
	if _, err := Discard(&layoff, eight); err != nil {
		t.Fatal(err)
	}
	if layoff.Stats[0].PlayableDiscards != 1 {
		t.Fatalf("layoff discard %+v", layoff.Stats[0])
	}
}

func TestGoingOutCannotBeUndone(t *testing.T) {
	only := C(Spades, King)
	snap := mustPosition(t, Snapshot{
		Hands:      [2][]Card{{only}, nil},
		Dealer:     Seat1,
		Turn:       Seat0,
		Phase:      PhasePlay,
		Opened:     [2]bool{true, false},
		DrawSource: SourceStock,
		Drawn:      []Card{only},
	}, restStock, [2]int{0, 10})
	result, err := Discard(&snap, only)
	if err != nil || result == nil || result.End != "went_out" {
		t.Fatalf("result %+v err %v", result, err)
	}
	if snap.Stats[0].Turns != 1 || snap.Stats[0].PlayableDiscards != 0 {
		t.Fatalf("going out stats %+v", snap.Stats[0])
	}
	if err := Undo(&snap, Seat0); err == nil {
		t.Fatal("undid going out")
	}
}

func TestEmptyStockLayMayUseTheWholeHand(t *testing.T) {
	threeH := C(Hearts, Three)
	threeD := C(Diamonds, Three)
	threeC := C(Clubs, Three)
	threes := []Card{threeH, threeD, threeC}

	t.Run("cards remain to draw", func(t *testing.T) {
		snap := mustPosition(t, Snapshot{
			Hands:      [2][]Card{threes, nil},
			Discard:    []Card{C(Spades, King)},
			Dealer:     Seat1,
			Turn:       Seat0,
			Phase:      PhasePlay,
			DrawSource: SourceDiscard,
			Drawn:      []Card{threeC},
		}, restDiscard, [2]int{0, 10})
		snap.Stock = nil
		if err := snap.Validate(); err != nil {
			t.Fatal(err)
		}
		result, err := LayNew(&snap, threes)
		if err != nil || result != nil {
			t.Fatalf("result %v err %v", result, err)
		}
		if len(snap.Hands[0]) != 0 || snap.Turn != Seat1 || snap.Phase != PhaseDraw || snap.Opened[0] == false {
			t.Fatalf("turn %d phase %s hand %v opened %v", snap.Turn, snap.Phase, snap.Hands[0], snap.Opened[0])
		}
		if snap.Stats[0].Turns != 1 || snap.UndoOffer(Seat0) != "lay" {
			t.Fatalf("stats %+v offer %q", snap.Stats[0], snap.UndoOffer(Seat0))
		}
		mustValid(t, snap)
		if err := Undo(&snap, Seat0); err != nil {
			t.Fatal(err)
		}
		if snap.Turn != Seat0 || snap.Phase != PhasePlay || len(snap.Hands[0]) != 3 {
			t.Fatalf("undo turn %d phase %s hand %d", snap.Turn, snap.Phase, len(snap.Hands[0]))
		}
	})

	t.Run("nothing left to draw ends the hand", func(t *testing.T) {
		snap := mustPosition(t, Snapshot{
			Hands:      [2][]Card{append([]Card(nil), threes...), nil},
			Dealer:     Seat1,
			Turn:       Seat0,
			Phase:      PhasePlay,
			DrawSource: SourceDiscard,
			Drawn:      []Card{threeC},
		}, restStock, [2]int{0, 49})
		if len(snap.Stock) != 0 || len(snap.Discard) != 0 {
			t.Fatalf("stock %d discard %d", len(snap.Stock), len(snap.Discard))
		}
		result, err := LayNew(&snap, threes)
		if err != nil || result == nil || result.End != "stalemate" || result.WentOut != nil {
			t.Fatalf("result %+v err %v", result, err)
		}
		if result.Scores[0].Laid != 15 || result.Scores[0].Deadwood != 0 || result.Scores[0].Net != 15 {
			t.Fatalf("score %+v", result.Scores[0])
		}
		if result.Scores[1].Deadwood <= 0 {
			t.Fatalf("other deadwood %+v", result.Scores[1])
		}
	})
}
