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
		"stats",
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

func TestZoneKeepsALayoffAsOneCard(t *testing.T) {
	view := PublicView{
		You: Seat0,
		Melds: []Meld{
			{
				Kind: MeldSet,
				Cards: []LaidCard{
					{Card: Card{Suit: Clubs, Rank: Four}, By: Seat0},
					{Card: Card{Suit: Hearts, Rank: Four}, By: Seat0},
					{Card: Card{Suit: Spades, Rank: Four}, By: Seat0},
					{Card: Card{Suit: Diamonds, Rank: Four}, By: Seat1},
				},
			},
			{
				Kind: MeldRun,
				Cards: []LaidCard{
					{Card: Card{Suit: Clubs, Rank: Seven}, By: Seat0},
					{Card: Card{Suit: Clubs, Rank: Eight}, By: Seat1},
					{Card: Card{Suit: Clubs, Rank: Nine}, By: Seat1},
					{Card: Card{Suit: Clubs, Rank: Ten}, By: Seat1},
				},
			},
		},
	}
	if view.Melds[0].Owner() != Seat0 || view.Melds[1].Owner() != Seat1 {
		t.Fatalf("owners %d %d", view.Melds[0].Owner(), view.Melds[1].Owner())
	}
	yours := view.Zone(Seat0)
	theirs := view.Zone(Seat1)
	if len(yours.Groups) != 1 || yours.Groups[0].Kind != MeldSet || len(yours.Groups[0].OwnCards()) != 3 {
		t.Fatalf("your groups %+v", yours.Groups)
	}
	if len(yours.Singles) != 1 || len(yours.Singles[0].Cards) != 1 || yours.Singles[0].Cards[0].Card.Rank != Seven || yours.Singles[0].Kind != MeldRun || yours.Singles[0].Index != 1 {
		t.Fatalf("your singles %+v", yours.Singles)
	}
	if len(theirs.Groups) != 1 || len(theirs.Groups[0].OwnCards()) != 3 || len(theirs.Singles) != 1 || theirs.Groups[0].Index != 1 {
		t.Fatalf("their zone %+v", theirs)
	}
	if theirs.Singles[0].Cards[0].Card.Suit != Diamonds || theirs.Singles[0].Index != 0 || theirs.Groups[0].CardList() != "clubs:7 clubs:8 clubs:9 clubs:10" {
		t.Fatal("layoff was folded into a second meld")
	}
	high := view.DrawnZone(Seat1, true)
	faces := high.Faces(high.Groups[0])
	if len(faces) != 3 || faces[0].Card.Rank != Ten || faces[2].Card.Rank != Eight {
		t.Fatalf("high-left faces %+v", faces)
	}
	if high.Groups[0].CardList() != "clubs:7 clubs:8 clubs:9 clubs:10" {
		t.Fatal("high-left changed the stored run")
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
