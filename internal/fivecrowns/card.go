package fivecrowns

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Suit is one of the five suits.
type Suit string

const (
	Stars    Suit = "stars"
	Hearts   Suit = "hearts"
	Clubs    Suit = "clubs"
	Spades   Suit = "spades"
	Diamonds Suit = "diamonds"
)

// Rank is a rank, or a joker.
type Rank string

const (
	Joker Rank = "joker"
	Three Rank = "3"
	Four  Rank = "4"
	Five  Rank = "5"
	Six   Rank = "6"
	Seven Rank = "7"
	Eight Rank = "8"
	Nine  Rank = "9"
	Ten   Rank = "10"
	Jack  Rank = "J"
	Queen Rank = "Q"
	King  Rank = "K"
)

// ranks is 3 through king, which is also round 1 through round 11.
var ranks = []Rank{Three, Four, Five, Six, Seven, Eight, Nine, Ten, Jack, Queen, King}

var suits = []Suit{Stars, Hearts, Clubs, Spades, Diamonds}

// Card is one card in the 116-card deck.
// Copy separates the two copies of a suited card, or the six jokers.
type Card struct {
	Suit Suit `json:"suit,omitempty"`
	Rank Rank `json:"rank"`
	Copy int  `json:"copy"`
}

// ID is the form value for this card.
func (c Card) ID() string {
	if c.Rank == Joker {
		return "joker:" + strconv.Itoa(c.Copy)
	}
	return string(c.Suit) + ":" + string(c.Rank) + ":" + strconv.Itoa(c.Copy)
}

// ParseID reads a card id.
func ParseID(raw string) (Card, error) {
	parts := strings.Split(raw, ":")
	if len(parts) == 2 && parts[0] == "joker" {
		n, err := strconv.Atoi(parts[1])
		if err != nil || n < 0 || n > 5 {
			return Card{}, fmt.Errorf("card")
		}
		return Card{Rank: Joker, Copy: n}, nil
	}
	if len(parts) != 3 {
		return Card{}, fmt.Errorf("card")
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil {
		return Card{}, fmt.Errorf("card")
	}
	card := Card{Suit: Suit(parts[0]), Rank: Rank(parts[1]), Copy: n}
	if !card.Valid() {
		return Card{}, fmt.Errorf("card")
	}
	return card, nil
}

// Valid reports whether the card belongs in the deck.
func (c Card) Valid() bool {
	if c.Rank == Joker {
		return c.Suit == "" && c.Copy >= 0 && c.Copy <= 5
	}
	if c.Copy != 0 && c.Copy != 1 {
		return false
	}
	return suitOK(c.Suit) && rankOK(c.Rank)
}

func suitOK(s Suit) bool {
	for _, suit := range suits {
		if s == suit {
			return true
		}
	}
	return false
}

func rankOK(r Rank) bool {
	_, ok := rankIndex(r)
	return ok
}

func rankIndex(r Rank) (int, bool) {
	for i, rank := range ranks {
		if r == rank {
			return i, true
		}
	}
	return 0, false
}

// Wild reports whether the card is wild in a round whose wild rank is wild.
func (c Card) Wild(wild Rank) bool {
	return c.Rank == Joker || c.Rank == wild
}

// Points is the penalty for a card left in hand.
func Points(c Card, wild Rank) int {
	if c.Rank == Joker {
		return 50
	}
	if c.Rank == wild {
		return 20
	}
	switch c.Rank {
	case Three:
		return 3
	case Four:
		return 4
	case Five:
		return 5
	case Six:
		return 6
	case Seven:
		return 7
	case Eight:
		return 8
	case Nine:
		return 9
	case Ten:
		return 10
	case Jack:
		return 11
	case Queen:
		return 12
	case King:
		return 13
	default:
		return 0
	}
}

// Label is the rank as a player reads it.
func (c Card) Label() string {
	switch c.Rank {
	case Joker:
		return "Joker"
	case Jack:
		return "J"
	case Queen:
		return "Q"
	case King:
		return "K"
	default:
		return string(c.Rank)
	}
}

// Symbol is the suit mark.
func (c Card) Symbol() string {
	switch c.Suit {
	case Hearts:
		return "♥"
	case Diamonds:
		return "♦"
	case Clubs:
		return "♣"
	case Spades:
		return "♠"
	case Stars:
		return "★"
	default:
		return ""
	}
}

// Red reports whether the card is drawn in red.
func (c Card) Red() bool {
	return c.Suit == Hearts || c.Suit == Diamonds
}

// NewDeck returns both decks in a fixed order.
func NewDeck() []Card {
	deck := make([]Card, 0, 116)
	for copy := 0; copy < 2; copy++ {
		for _, suit := range suits {
			for _, rank := range ranks {
				deck = append(deck, Card{Suit: suit, Rank: rank, Copy: copy})
			}
		}
	}
	for copy := 0; copy < 6; copy++ {
		deck = append(deck, Card{Rank: Joker, Copy: copy})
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

// ShuffledDeck returns one shuffled 116-card deck.
func ShuffledDeck() ([]Card, error) {
	deck := NewDeck()
	if err := Shuffle(deck); err != nil {
		return nil, err
	}
	return deck, nil
}

// DealtCount is how many cards each player is dealt in round, which is 1 through 11.
func DealtCount(round int) int {
	return round + 2
}

// WildRank is the wild rank for round 1 through 11.
func WildRank(round int) Rank {
	if round < 1 || round > 11 {
		return ""
	}
	return ranks[round-1]
}

func deckOK(order []Card) error {
	if len(order) != 116 {
		return fmt.Errorf("deal: need 116 cards")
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
