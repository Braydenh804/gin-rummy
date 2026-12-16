package phase10

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

const (
	KindNumber = "number"
	KindWild   = "wild"
	KindSkip   = "skip"
)

// Colors in the deck.
const (
	Red    = "red"
	Yellow = "yellow"
	Green  = "green"
	Blue   = "blue"
)

var colors = []string{Red, Yellow, Green, Blue}

// Card is one card in the 108-card deck.
type Card struct {
	Kind   string `json:"kind"`
	Color  string `json:"color,omitempty"`
	Number int    `json:"number,omitempty"`
	Copy   int    `json:"copy"`
}

// ID is the form value for this card.
func (c Card) ID() string {
	switch c.Kind {
	case KindWild:
		return "wild:" + strconv.Itoa(c.Copy)
	case KindSkip:
		return "skip:" + strconv.Itoa(c.Copy)
	default:
		return "number:" + c.Color + ":" + strconv.Itoa(c.Number) + ":" + strconv.Itoa(c.Copy)
	}
}

// ParseID reads a card id.
func ParseID(raw string) (Card, error) {
	parts := strings.Split(raw, ":")
	if len(parts) == 2 && parts[0] == "wild" {
		n, err := strconv.Atoi(parts[1])
		if err != nil || n < 0 || n > 7 {
			return Card{}, fmt.Errorf("card")
		}
		return Card{Kind: KindWild, Copy: n}, nil
	}
	if len(parts) == 2 && parts[0] == "skip" {
		n, err := strconv.Atoi(parts[1])
		if err != nil || n < 0 || n > 3 {
			return Card{}, fmt.Errorf("card")
		}
		return Card{Kind: KindSkip, Copy: n}, nil
	}
	if len(parts) != 4 || parts[0] != "number" {
		return Card{}, fmt.Errorf("card")
	}
	number, err := strconv.Atoi(parts[2])
	if err != nil {
		return Card{}, fmt.Errorf("card")
	}
	copy, err := strconv.Atoi(parts[3])
	if err != nil {
		return Card{}, fmt.Errorf("card")
	}
	card := Card{Kind: KindNumber, Color: parts[1], Number: number, Copy: copy}
	if !card.Valid() {
		return Card{}, fmt.Errorf("card")
	}
	return card, nil
}

// Valid reports whether the card belongs in the deck.
func (c Card) Valid() bool {
	switch c.Kind {
	case KindWild:
		return c.Color == "" && c.Number == 0 && c.Copy >= 0 && c.Copy <= 7
	case KindSkip:
		return c.Color == "" && c.Number == 0 && c.Copy >= 0 && c.Copy <= 3
	case KindNumber:
		return colorOK(c.Color) && c.Number >= 1 && c.Number <= 12 && (c.Copy == 0 || c.Copy == 1)
	default:
		return false
	}
}

func colorOK(color string) bool {
	for _, item := range colors {
		if color == item {
			return true
		}
	}
	return false
}

// Points is the penalty for a card left in hand.
func Points(c Card) int {
	switch c.Kind {
	case KindSkip:
		return 15
	case KindWild:
		return 25
	case KindNumber:
		if c.Number >= 10 {
			return 10
		}
		if c.Number >= 1 {
			return 5
		}
	}
	return 0
}

// Label is the card as a player reads it.
func (c Card) Label() string {
	switch c.Kind {
	case KindWild:
		return "Wild"
	case KindSkip:
		return "Skip"
	default:
		return strconv.Itoa(c.Number)
	}
}

// NewDeck returns the 108-card deck in a fixed order.
func NewDeck() []Card {
	deck := make([]Card, 0, 108)
	for _, color := range colors {
		for number := 1; number <= 12; number++ {
			for copy := 0; copy < 2; copy++ {
				deck = append(deck, Card{Kind: KindNumber, Color: color, Number: number, Copy: copy})
			}
		}
	}
	for copy := 0; copy < 8; copy++ {
		deck = append(deck, Card{Kind: KindWild, Copy: copy})
	}
	for copy := 0; copy < 4; copy++ {
		deck = append(deck, Card{Kind: KindSkip, Copy: copy})
	}
	return deck
}

// Shuffle reorders cards in place with Fisher-Yates and crypto/rand.
func Shuffle(cards []Card) error {
	for i := len(cards) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		j := int(n.Int64())
		cards[i], cards[j] = cards[j], cards[i]
	}
	return nil
}

// ShuffledDeck returns one shuffled deck.
func ShuffledDeck() ([]Card, error) {
	deck := NewDeck()
	if err := Shuffle(deck); err != nil {
		return nil, err
	}
	return deck, nil
}

func deckOK(order []Card) error {
	if len(order) != 108 {
		return fmt.Errorf("deal: need 108 cards")
	}
	seen := map[Card]int{}
	for _, card := range NewDeck() {
		seen[card]++
	}
	for _, card := range order {
		if !card.Valid() || seen[card] == 0 {
			return fmt.Errorf("deal: card is not in the deck")
		}
		seen[card]--
	}
	for _, n := range seen {
		if n != 0 {
			return fmt.Errorf("deal: deck is not complete")
		}
	}
	return nil
}

// PhaseLabel is the short name of phase 1 through 10.
func PhaseLabel(phase int) string {
	switch phase {
	case 1:
		return "2 sets of 3"
	case 2:
		return "1 set of 3 + 1 run of 4"
	case 3:
		return "1 set of 4 + 1 run of 4"
	case 4:
		return "1 run of 7"
	case 5:
		return "1 run of 8"
	case 6:
		return "1 run of 9"
	case 7:
		return "2 sets of 4"
	case 8:
		return "7 cards of one color"
	case 9:
		return "1 set of 5 + 1 set of 2"
	case 10:
		return "1 set of 5 + 1 set of 3"
	default:
		return ""
	}
}
