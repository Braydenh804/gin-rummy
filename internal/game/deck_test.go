package game

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewDeckUnique(t *testing.T) {
	deck := NewDeck()
	if len(deck) != 52 {
		t.Fatalf("len %d", len(deck))
	}
	if !sameSet(deck, NewDeck()) {
		t.Fatal("deck is not the standard 52")
	}
}

func TestShuffleKeepsTheDeck(t *testing.T) {
	original := NewDeck()
	shuffled := append([]Card(nil), original...)
	if err := Shuffle(shuffled); err != nil {
		t.Fatal(err)
	}
	if len(shuffled) != 52 {
		t.Fatalf("len %d", len(shuffled))
	}
	if !sameSet(shuffled, original) {
		t.Fatal("shuffle dropped or duplicated a card")
	}
	again := append([]Card(nil), original...)
	if err := Shuffle(again); err != nil {
		t.Fatal(err)
	}
	if sameOrder(shuffled, original) {
		t.Fatal("shuffle left the deck in its original order")
	}
}

func TestDealFromOneOrder(t *testing.T) {
	order := NewDeck()
	if err := Shuffle(order); err != nil {
		t.Fatal(err)
	}
	lead, dealer, opening, stock, err := Deal(order)
	if err != nil {
		t.Fatal(err)
	}
	if len(lead) != 10 || len(dealer) != 10 || len(stock) != 31 {
		t.Fatalf("split %d %d %d", len(lead), len(dealer), len(stock))
	}
	var got []Card
	got = append(got, lead...)
	got = append(got, dealer...)
	got = append(got, opening)
	got = append(got, stock...)
	if !sameOrder(got, order) {
		t.Fatal("deal did not follow the shuffled order")
	}
	saved := order[0]
	replacement := Card{Suit: Hearts, Rank: Ace}
	if saved == replacement {
		replacement = Card{Suit: Clubs, Rank: Two}
	}
	lead[0] = replacement
	if order[0] != saved {
		t.Fatal("lead hand aliases the order")
	}
}

func TestDealRejectsAShortDeck(t *testing.T) {
	if _, _, _, _, err := Deal(NewDeck()[:51]); err == nil {
		t.Fatal("accepted a short deck")
	}
}

func TestPoints(t *testing.T) {
	cases := []struct {
		card Card
		want int
	}{
		{Card{Hearts, Seven}, 5},
		{Card{Clubs, Two}, 5},
		{Card{Spades, Nine}, 5},
		{Card{Diamonds, Ten}, 10},
		{Card{Hearts, Jack}, 10},
		{Card{Clubs, Queen}, 10},
		{Card{Spades, King}, 10},
		{Card{Diamonds, Ace}, 15},
		{Card{Suit: "stars", Rank: "1"}, 0},
	}
	for _, tc := range cases {
		if got := tc.card.Points(); got != tc.want {
			t.Errorf("%+v points %d, want %d", tc.card, got, tc.want)
		}
	}
}

func TestNoMathRand(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && (info.Name() == ".git" || info.Name() == "vendor") {
			return filepath.SkipDir
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(body, []byte("math/rand")) {
			t.Errorf("%s uses math/rand", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func sameSet(a, b []Card) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[Card]int, len(a))
	for _, c := range a {
		counts[c]++
	}
	for _, c := range b {
		counts[c]--
		if counts[c] < 0 {
			return false
		}
	}
	for _, n := range counts {
		if n != 0 {
			return false
		}
	}
	return true
}

func sameOrder(a, b []Card) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
