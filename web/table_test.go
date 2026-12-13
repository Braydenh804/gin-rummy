package web

import (
	"bytes"
	"html/template"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/Braydenh804/gin-rummy/internal/game"
)

var ginTerm = regexp.MustCompile(`(?i)\b(gin|knock(?:ing)?|undercut)\b`)

type shellPage struct {
	game.PublicView
	Act     bool
	Error   string
	YouName string
}

// go test runs with the working directory set to this package, web/.
func TestTableShell(t *testing.T) {
	htmlSrc, err := os.ReadFile("table.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(htmlSrc), `href="table.css"`) {
		t.Fatal(`template does not link table.css`)
	}
	if !strings.Contains(string(htmlSrc), `src="table.js"`) {
		t.Fatal(`template does not link table.js`)
	}

	js, err := os.ReadFile("table.js")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.ToLower(string(js))
	if strings.Contains(script, "fetch") {
		t.Fatal(`table.js contains "fetch"`)
	}
	if strings.Contains(script, "localstorage") {
		t.Fatal(`table.js contains "localStorage"`)
	}

	tmpl, err := template.ParseFiles("table.html")
	if err != nil {
		t.Fatal(err)
	}

	obligation := game.Card{Suit: game.Diamonds, Rank: game.Five}
	view := game.PublicView{
		You: game.Seat0,
		YourHand: []game.Card{
			{Suit: game.Hearts, Rank: game.Queen},
			{Suit: game.Clubs, Rank: game.Seven},
			{Suit: game.Spades, Rank: game.Eight},
		},
		OpponentCount: 10,
		Discard: []game.Card{
			{Suit: game.Spades, Rank: game.Three},
			{Suit: game.Hearts, Rank: game.King},
		},
		Melds: []game.Meld{{
			Kind: game.MeldSet,
			Cards: []game.LaidCard{
				{Card: game.Card{Suit: game.Clubs, Rank: game.Four}, By: game.Seat0},
				{Card: game.Card{Suit: game.Diamonds, Rank: game.Four}, By: game.Seat1},
				{Card: game.Card{Suit: game.Spades, Rank: game.Four}, By: game.Seat0},
			},
		}},
		StockCount:     21,
		Turn:           game.Seat0,
		Phase:          game.PhasePlay,
		Opened:         [2]bool{true, false},
		Obligation:     &obligation,
		SessionTotals:  [2]int{24, 0},
		LifetimeTotals: [2]int{40, -5},
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, shellPage{PublicView: view}); err != nil {
		t.Fatal(err)
	}
	body := buf.String()
	for _, want := range []string{
		"<title>House Rummy</title>",
		"<h1>House Rummy</h1>",
		`href="table.css"`,
		`src="table.js"`,
		`class="card yours red" data-suit="hearts" data-rank="Q"`,
		`class="card yours suit-break" data-suit="spades" data-rank="8"`,
		`name="mode" value="runs-high"`,
		`name="mode" value="runs-low"`,
		`name="mode" value="suits-high"`,
		`name="mode" value="suits-low"`,
		"Ranks, high to low",
		"Ranks, low to high",
		"Suits, high to low",
		"Suits, low to high",
		"Aces low",
		"Tap to choose cards. Drag a card to move it, or use the arrow keys.",
		`class="card pile" data-suit="spades" data-rank="3"`,
		`class="card pile top red" data-suit="hearts" data-rank="K"`,
		`class="card meld-card" data-suit="clubs" data-rank="4"`,
		"Laid by you",
		"Laid by them",
		`class="session-total">24<`,
		`class="session-total">0<`,
		`class="lifetime-total">40<`,
		`class="lifetime-total">-5<`,
		`class="card obligation red" data-suit="diamonds" data-rank="5"`,
		"This card has to be laid before the discard.",
		`class="opponent-count">10<`,
		`class="your-count">3<`,
		`class="stock-count">21<`,
		"It is your turn.",
		"Lay, then discard.",
		"You have opened.",
		"They have not opened.",
		"♥",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q\n%s", want, body)
		}
	}
	if strings.Contains(body, "9S-SECRET") {
		t.Fatal("rendered table contains 9S-SECRET")
	}
	if term := ginTerm.FindString(body); term != "" {
		t.Fatalf("rendered table mentions %q", term)
	}

	empty := game.PublicView{
		You:            game.Seat1,
		YourHand:       []game.Card{},
		OpponentCount:  0,
		Discard:        []game.Card{},
		Melds:          []game.Meld{},
		StockCount:     0,
		Turn:           game.Seat0,
		Phase:          game.PhaseDraw,
		Opened:         [2]bool{false, false},
		Obligation:     nil,
		SessionTotals:  [2]int{0, 0},
		LifetimeTotals: [2]int{0, 0},
	}
	buf.Reset()
	if err := tmpl.Execute(&buf, shellPage{PublicView: empty}); err != nil {
		t.Fatal(err)
	}
	emptyBody := buf.String()
	for _, want := range []string{
		"Your hand is empty.",
		"The discard pile is empty.",
		"No melds on the table yet.",
		"It is their turn.",
		"Draw a card.",
		`class="opponent-count">0<`,
		`class="lifetime-total">0<`,
	} {
		if !strings.Contains(emptyBody, want) {
			t.Fatalf("empty table missing %q\n%s", want, emptyBody)
		}
	}
	if strings.Contains(emptyBody, "-5") {
		t.Fatal("empty table hardcoded a total")
	}
	if strings.Contains(emptyBody, `action="/arrange"`) {
		t.Fatal("empty hand offered a sort")
	}
	if strings.Contains(emptyBody, "9S-SECRET") {
		t.Fatal("empty table contains 9S-SECRET")
	}
	if term := ginTerm.FindString(emptyBody); term != "" {
		t.Fatalf("empty table mentions %q", term)
	}
}
