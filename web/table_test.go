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
	game.HandMarks
	Act           bool
	Error         string
	YouName       string
	ThemName      string
	Admin         bool
	RunsHighLeft  bool
	ShowRunsHigh  bool
	ShowRunsLow   bool
	ShowSuitsHigh bool
	ShowSuitsLow  bool
	ShowAceButton bool
	AceHigh       bool
	Sounds        bool
	UndoKind      string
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
	css, err := os.ReadFile("table.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".meld-row {\n  gap: 2px;\n}") && !strings.Contains(string(css), ".meld-row {\r\n  gap: 2px;\r\n}") {
		t.Fatal("cards in one meld are not 2px apart")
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
		Melds: []game.Meld{
			{
				Kind: game.MeldSet,
				Cards: []game.LaidCard{
					{Card: game.Card{Suit: game.Clubs, Rank: game.Four}, By: game.Seat0},
					{Card: game.Card{Suit: game.Hearts, Rank: game.Four}, By: game.Seat0},
					{Card: game.Card{Suit: game.Spades, Rank: game.Four}, By: game.Seat0},
					{Card: game.Card{Suit: game.Diamonds, Rank: game.Four}, By: game.Seat1},
				},
			},
			{
				Kind: game.MeldRun,
				Cards: []game.LaidCard{
					{Card: game.Card{Suit: game.Clubs, Rank: game.Seven}, By: game.Seat0},
					{Card: game.Card{Suit: game.Clubs, Rank: game.Eight}, By: game.Seat1},
					{Card: game.Card{Suit: game.Clubs, Rank: game.Nine}, By: game.Seat1},
					{Card: game.Card{Suit: game.Clubs, Rank: game.Ten}, By: game.Seat1},
				},
			},
		},
		StockCount:     21,
		Turn:           game.Seat0,
		Phase:          game.PhasePlay,
		Opened:         [2]bool{true, false},
		Obligation:     &obligation,
		SessionTotals:  [2]int{24, 0},
		LifetimeTotals: [2]int{40, -5},
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, shellPage{
		PublicView: view, Act: true, YouName: "Ada", ThemName: "Bea",
		ShowRunsHigh: true, ShowRunsLow: true, ShowSuitsHigh: true, ShowSuitsLow: true,
		ShowAceButton: true,
	}); err != nil {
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
		`class="card meld-card" data-suit="clubs" data-rank="4" data-meld="0"`,
		`class="card meld-card" data-suit="clubs" data-rank="8" data-meld="1"`,
		`class="card laid-single" data-suit="clubs" data-rank="7" data-meld="1"`,
		`class="card laid-single red" data-suit="diamonds" data-rank="4" data-meld="0"`,
		"Lay selected cards",
		`data-cards="clubs:4 hearts:4 spades:4 diamonds:4"`,
		`data-cards="clubs:7 clubs:8 clubs:9 clubs:10"`,
		"Added to a set",
		"Added to a run",
		`class="heart" aria-hidden="true">❤️</span>`,
		`class="session-total">24<`,
		`class="session-total">0<`,
		`class="lifetime-total">40<`,
		`class="lifetime-total">-5<`,
		`class="card obligation red" data-suit="diamonds" data-rank="5"`,
		"This card has to be laid before the discard.",
		`class="opponent-count">10<`,
		`class="your-count">3<`,
		`class="stock-count">21<`,
		"Discard a card.",
		`class="who">Ada</h2>`,
		"Aces low",
		"♥",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q\n%s", want, body)
		}
	}
	if strings.Contains(body, "Opened") || strings.Contains(body, "Not opened") || strings.Contains(body, "It is your turn.") {
		t.Fatal("table still shows the old turn or opened labels")
	}
	theirAt := strings.Index(body, `class="plays theirs"`)
	midAt := strings.Index(body, `class="middle"`)
	yourAt := strings.Index(body, `class="plays yours"`)
	obligationAt := strings.Index(body, `class="obligation"`)
	if theirAt < 0 || midAt < theirAt || yourAt < midAt || obligationAt < yourAt {
		t.Fatal("melds are not split around the deck")
	}
	theirs := body[theirAt:midAt]
	yours := body[yourAt:obligationAt]
	if !strings.Contains(theirs, `data-kind="run"`) || strings.Contains(theirs, `data-kind="set"`) {
		t.Fatal("the other player's area should hold the run they started")
	}
	if !strings.Contains(yours, `data-kind="set"`) || strings.Contains(yours, `data-kind="run"`) {
		t.Fatal("your area should hold the set you started")
	}
	if strings.Contains(theirs, `data-suit="clubs" data-rank="7"`) || !strings.Contains(yours, `data-suit="clubs" data-rank="7"`) {
		t.Fatal("a card laid on the other player's run should be a single card in your area")
	}
	if strings.Contains(yours, `data-suit="diamonds" data-rank="4"`) || !strings.Contains(theirs, `data-suit="diamonds" data-rank="4"`) {
		t.Fatal("a card laid on your set should be a single card in their area")
	}
	if strings.Count(body, `data-suit="clubs" data-rank="8"`) != 1 || strings.Count(body, `data-suit="diamonds" data-rank="4"`) != 1 {
		t.Fatal("a layoff was copied with the whole meld")
	}
	if !strings.Contains(theirs, "❤️") || !strings.Contains(theirs, "Bea") {
		t.Fatal("heart is not next to the other player's name")
	}
	if strings.Contains(yours, "❤️") {
		t.Fatal("heart is on your melds")
	}
	if strings.Contains(body, "Lay selected on this meld") || strings.Contains(body, `name="meld"`) {
		t.Fatal("per-meld lay buttons are still on the page")
	}
	if strings.Count(body, "Lay selected cards") != 1 {
		t.Fatal("the table should have one lay button")
	}
	if strings.Contains(body, "You are") {
		t.Fatal("table still says who you are")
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
		"No played cards on the table yet.",
		"Their turn.",
		`class="opponent-count">0<`,
		`class="stock-count">0<`,
		`class="lifetime-total">0<`,
	} {
		if !strings.Contains(emptyBody, want) {
			t.Fatalf("empty table missing %q\n%s", want, emptyBody)
		}
	}
	if strings.Contains(emptyBody, "stock-back") || strings.Contains(emptyBody, "Draw a card.") || strings.Contains(emptyBody, "Opened") {
		t.Fatal("empty stock still shows a card back, a draw prompt, or an opened label")
	}
	if strings.Contains(emptyBody, "No melds on the table yet.") {
		t.Fatal("empty table still says no melds")
	}
	if strings.Count(emptyBody, "No played cards on the table yet.") != 2 {
		t.Fatal("both empty meld areas should use the new sentence")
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
