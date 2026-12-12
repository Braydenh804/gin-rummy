package game

// Suit is one of the four suits in a standard 52-card deck.
type Suit string

const (
	Clubs    Suit = "clubs"
	Diamonds Suit = "diamonds"
	Hearts   Suit = "hearts"
	Spades   Suit = "spades"
)

// Suits returns the four suits in a stable order.
func Suits() []Suit {
	return []Suit{Clubs, Diamonds, Hearts, Spades}
}

// Valid reports whether s is one of the four suits.
func (s Suit) Valid() bool {
	switch s {
	case Clubs, Diamonds, Hearts, Spades:
		return true
	default:
		return false
	}
}

// Rank is a rank in a standard deck. There are no jokers.
// Ace is "A". The order used by runs is ace, 2 … 10, jack, queen, king.
type Rank string

const (
	Ace   Rank = "A"
	Two   Rank = "2"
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

// Ranks returns every rank from ace through king.
func Ranks() []Rank {
	return []Rank{Ace, Two, Three, Four, Five, Six, Seven, Eight, Nine, Ten, Jack, Queen, King}
}

// Index is the low-ace position of r: ace is 0 and king is 12.
// A high ace, beside a king, is a run rule and not a second index.
func (r Rank) Index() (int, bool) {
	switch r {
	case Ace:
		return 0, true
	case Two:
		return 1, true
	case Three:
		return 2, true
	case Four:
		return 3, true
	case Five:
		return 4, true
	case Six:
		return 5, true
	case Seven:
		return 6, true
	case Eight:
		return 7, true
	case Nine:
		return 8, true
	case Ten:
		return 9, true
	case Jack:
		return 10, true
	case Queen:
		return 11, true
	case King:
		return 12, true
	default:
		return 0, false
	}
}

// Card is one card in the standard deck.
type Card struct {
	Suit Suit `json:"suit"`
	Rank Rank `json:"rank"`
}

// Valid reports whether the suit and rank exist in a standard deck.
func (c Card) Valid() bool {
	_, ok := c.Rank.Index()
	return ok && c.Suit.Valid()
}

// Points is the house value of the card: 2–9 score 5, 10 and face cards
// score 10, and an ace scores 15. An invalid card scores 0.
func (c Card) Points() int {
	switch c.Rank {
	case Ace:
		return 15
	case Ten, Jack, Queen, King:
		return 10
	case Two, Three, Four, Five, Six, Seven, Eight, Nine:
		return 5
	default:
		return 0
	}
}
