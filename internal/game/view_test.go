package game

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublicViewHidesTheOtherHandAndTheStock(t *testing.T) {
	order := NewDeck()
	lead, dealer, opening, stock, err := Deal(order)
	if err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{
		Hands:   [2][]Card{lead, dealer},
		Stock:   stock,
		Discard: []Card{opening},
		Dealer:  Seat1,
		Turn:    Seat0,
		Phase:   PhaseDraw,
	}
	if err := snap.Validate(); err != nil {
		t.Fatal(err)
	}

	view := snap.Public(Seat0, [2]int{4, -2}, [2]int{15, -5})
	if view.OpponentCount != 10 {
		t.Fatalf("opponent count %d", view.OpponentCount)
	}
	if view.StockCount != 31 {
		t.Fatalf("stock count %d", view.StockCount)
	}
	if !sameOrder(view.YourHand, lead) {
		t.Fatal("viewer hand")
	}
	if view.SessionTotals != [2]int{4, -2} || view.LifetimeTotals != [2]int{15, -5} {
		t.Fatal("totals")
	}

	body, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, secret := range dealer {
		if strings.Contains(text, secret.string()) {
			t.Fatalf("opponent card %v leaked in %s", secret, text)
		}
	}
	for _, secret := range stock {
		if strings.Contains(text, secret.string()) {
			t.Fatalf("stock card %v leaked in %s", secret, text)
		}
	}
	if strings.Contains(text, "drawSource") || strings.Contains(text, "hands") {
		t.Fatalf("private field leaked in %s", text)
	}
}

func TestPublicJSONKeys(t *testing.T) {
	view := PublicView{
		You:            Seat0,
		YourHand:       []Card{{Hearts, Seven}},
		OpponentCount:  10,
		Discard:        []Card{{Clubs, King}},
		Melds:          []Meld{},
		StockCount:     31,
		Turn:           Seat0,
		Phase:          PhaseDraw,
		Opened:         [2]bool{},
		SessionTotals:  [2]int{},
		LifetimeTotals: [2]int{},
	}
	assertKeys(t, view, []string{
		"you", "yourHand", "opponentCount", "discard", "melds", "stockCount",
		"turn", "phase", "opened", "obligation", "sessionTotals", "lifetimeTotals",
	})
}

func TestSnapshotJSONKeys(t *testing.T) {
	snap := Snapshot{
		Hands:   [2][]Card{{}, {}},
		Stock:   []Card{},
		Discard: []Card{},
		Melds:   []Meld{},
		Dealer:  Seat0,
		Turn:    Seat1,
		Phase:   PhaseDraw,
	}
	assertKeys(t, snap, []string{
		"hands", "stock", "discard", "melds", "dealer", "turn", "phase",
		"opened", "laidPoints", "prevPass", "obligation", "drawSource", "drawn",
	})
}

func TestValidateRejectsABrokenDraw(t *testing.T) {
	order := NewDeck()
	lead, dealer, opening, stock, err := Deal(order)
	if err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{
		Hands:   [2][]Card{lead, dealer},
		Stock:   stock,
		Discard: []Card{opening},
		Dealer:  Seat0,
		Turn:    Seat1,
		Phase:   PhasePlay,
	}
	if err := snap.Validate(); err == nil {
		t.Fatal("play phase without a draw validated")
	}
}

func assertKeys(t *testing.T, value any, want []string) {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != len(want) {
		t.Fatalf("keys %d, body %s", len(raw), body)
	}
	for _, key := range want {
		if _, ok := raw[key]; !ok {
			t.Errorf("missing %s in %s", key, body)
		}
	}
}

func (c Card) string() string {
	return `"suit":"` + string(c.Suit) + `","rank":"` + string(c.Rank) + `"`
}
