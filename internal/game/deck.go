package game

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// NewDeck returns the 52-card deck in a fixed order: clubs, diamonds,
// hearts, then spades, and ace through king within each suit.
// Shuffle it before a hand. Do not build a second deck.
func NewDeck() []Card {
	deck := make([]Card, 0, 52)
	for _, suit := range Suits() {
		for _, rank := range Ranks() {
			deck = append(deck, Card{Suit: suit, Rank: rank})
		}
	}
	return deck
}

// Shuffle reorders cards in place with Fisher-Yates and crypto/rand.
// One call shuffles the deck for one hand.
func Shuffle(cards []Card) error {
	for i := len(cards) - 1; i > 0; i-- {
		j, err := cryptoInt(i + 1)
		if err != nil {
			return err
		}
		cards[i], cards[j] = cards[j], cards[i]
	}
	return nil
}

// ShuffledDeck returns a new deck shuffled once.
func ShuffledDeck() ([]Card, error) {
	deck := NewDeck()
	if err := Shuffle(deck); err != nil {
		return nil, err
	}
	return deck, nil
}

// Deal splits one 52-card order into the hand that leads, the dealer's
// hand, the opening discard, and the stock.
//
// The first ten cards are the leader's hand (the player who is not the
// dealer). The next ten are the dealer's hand. The next card is the
// opening discard. The remainder is the stock, and stock index 0 is the
// next card drawn. Both hands come from this single order.
func Deal(order []Card) (lead, dealer []Card, opening Card, stock []Card, err error) {
	if len(order) != 52 {
		return nil, nil, Card{}, nil, fmt.Errorf("deal: need 52 cards")
	}
	seen := make(map[Card]struct{}, 52)
	for _, c := range order {
		if !c.Valid() {
			return nil, nil, Card{}, nil, fmt.Errorf("deal: invalid card")
		}
		if _, ok := seen[c]; ok {
			return nil, nil, Card{}, nil, fmt.Errorf("deal: duplicate card")
		}
		seen[c] = struct{}{}
	}
	lead = append([]Card(nil), order[0:10]...)
	dealer = append([]Card(nil), order[10:20]...)
	opening = order[20]
	stock = append([]Card(nil), order[21:]...)
	return lead, dealer, opening, stock, nil
}

func cryptoInt(n int) (int, error) {
	if n <= 0 {
		return 0, fmt.Errorf("cryptoInt: n must be positive")
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}
