package game

import (
	"fmt"
	"sort"
)

// displaySuits is the left-to-right suit order for a hand.
// Hearts takes a shared rank boundary before diamonds, spades, and clubs.
func displaySuits() []Suit {
	return []Suit{Hearts, Diamonds, Spades, Clubs}
}

func displaySuitRank(s Suit) int {
	switch s {
	case Hearts:
		return 0
	case Diamonds:
		return 1
	case Spades:
		return 2
	case Clubs:
		return 3
	default:
		return 4
	}
}

type handGroup struct {
	rank     int
	cards    []Card
	left     Suit
	right    Suit
	hasLeft  bool
	hasRight bool
}

// SortRuns orders cards by rank. Ace is low, beside the two, unless
// aceHigh places it beside the king. highToLow puts the higher rank first.
// Cards of one rank stay together. When two neighboring groups are
// consecutive ranks, one shared suit is pinned to that boundary.
// Hearts wins, then diamonds, spades, and clubs. A suit already pinned
// to the other edge of its group is skipped.
func SortRuns(cards []Card, highToLow, aceHigh bool) []Card {
	groups := groupByRank(cards, aceHigh)
	sort.Slice(groups, func(i, j int) bool {
		if highToLow {
			return groups[i].rank > groups[j].rank
		}
		return groups[i].rank < groups[j].rank
	})
	pinBoundaries(groups)
	out := make([]Card, 0, len(cards))
	for _, group := range groups {
		out = append(out, orderGroup(group)...)
	}
	return out
}

// SortSuits orders cards in suit blocks: hearts, diamonds, spades, clubs.
// Empty suits are omitted. highToLow sorts each block from the high end
// down. aceHigh puts each ace after the king; otherwise the ace is low.
// The suit order stays the same in both directions.
func SortSuits(cards []Card, highToLow, aceHigh bool) []Card {
	blocks := make(map[Suit][]Card, 4)
	for _, card := range cards {
		blocks[card.Suit] = append(blocks[card.Suit], card)
	}
	out := make([]Card, 0, len(cards))
	for _, suit := range displaySuits() {
		out = append(out, rankOrder(blocks[suit], highToLow, aceHigh)...)
		delete(blocks, suit)
	}
	if len(out) == len(cards) {
		return out
	}
	var rest []Card
	for _, group := range blocks {
		rest = append(rest, group...)
	}
	out = append(out, rankOrder(rest, highToLow, aceHigh)...)
	return out
}

// Arrange replaces seat's hand with next when next is a permutation of
// that hand. It does not consult whose turn it is. A rejected list leaves
// the snapshot unchanged.
func Arrange(snap *Snapshot, seat Seat, next []Card) error {
	if snap == nil {
		return fmt.Errorf("arrange")
	}
	if !seat.Valid() {
		return fmt.Errorf("arrange: seat")
	}
	if !sameMultiset(snap.Hands[seat], next) {
		return fmt.Errorf("arrange: not a permutation")
	}
	snap.Hands[seat] = cloneCardsKeep(next)
	return nil
}

// SuitBreaks reports a wider gap before each card that starts a suit block,
// when the hand is at most four contiguous blocks. A hand with more blocks,
// such as a rank sort, has no gaps.
func (v PublicView) SuitBreaks() []bool {
	cards := v.YourHand
	breaks := make([]bool, len(cards))
	if len(cards) == 0 {
		return breaks
	}
	blocks := 1
	for i := 1; i < len(cards); i++ {
		if cards[i].Suit != cards[i-1].Suit {
			blocks++
		}
	}
	if blocks > 4 {
		return breaks
	}
	for i := 1; i < len(cards); i++ {
		breaks[i] = cards[i].Suit != cards[i-1].Suit
	}
	return breaks
}

func groupByRank(cards []Card, aceHigh bool) []handGroup {
	indexOf := make(map[int]int, len(cards))
	groups := make([]handGroup, 0, len(cards))
	for _, card := range cards {
		rank := displayRank(card.Rank, aceHigh)
		i, seen := indexOf[rank]
		if !seen {
			i = len(groups)
			indexOf[rank] = i
			groups = append(groups, handGroup{rank: rank})
		}
		groups[i].cards = append(groups[i].cards, card)
	}
	return groups
}

func pinBoundaries(groups []handGroup) {
	for i := 0; i < len(groups)-1; i++ {
		if rankDistance(groups[i].rank, groups[i+1].rank) != 1 {
			continue
		}
		leftSuits := suitsIn(groups[i].cards)
		rightSuits := suitsIn(groups[i+1].cards)
		for _, suit := range displaySuits() {
			if !leftSuits[suit] || !rightSuits[suit] {
				continue
			}
			if groups[i].hasLeft && groups[i].left == suit {
				continue
			}
			if groups[i+1].hasRight && groups[i+1].right == suit {
				continue
			}
			groups[i].right = suit
			groups[i].hasRight = true
			groups[i+1].left = suit
			groups[i+1].hasLeft = true
			break
		}
	}
}

func orderGroup(group handGroup) []Card {
	var left *Card
	var right *Card
	mid := make([]Card, 0, len(group.cards))
	for _, card := range group.cards {
		if group.hasLeft && card.Suit == group.left {
			picked := card
			left = &picked
			continue
		}
		if group.hasRight && card.Suit == group.right && card.Suit != group.left {
			picked := card
			right = &picked
			continue
		}
		mid = append(mid, card)
	}
	sort.Slice(mid, func(i, j int) bool {
		return displaySuitRank(mid[i].Suit) < displaySuitRank(mid[j].Suit)
	})
	out := make([]Card, 0, len(group.cards))
	if left != nil {
		out = append(out, *left)
	}
	out = append(out, mid...)
	if right != nil {
		out = append(out, *right)
	}
	return out
}

func rankOrder(cards []Card, highToLow, aceHigh bool) []Card {
	out := append([]Card(nil), cards...)
	sort.Slice(out, func(i, j int) bool {
		a := displayRank(out[i].Rank, aceHigh)
		b := displayRank(out[j].Rank, aceHigh)
		if highToLow {
			return a > b
		}
		return a < b
	})
	return out
}

// displayRank is the sort position of a rank. Ace is 0 unless aceHigh
// moves it to 13, one step above the king.
func displayRank(rank Rank, aceHigh bool) int {
	idx, ok := rank.Index()
	if !ok {
		return -1
	}
	if aceHigh && rank == Ace {
		return 13
	}
	return idx
}

func suitsIn(cards []Card) map[Suit]bool {
	out := make(map[Suit]bool, len(cards))
	for _, card := range cards {
		out[card.Suit] = true
	}
	return out
}

func rankDistance(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

func sameMultiset(have, next []Card) bool {
	if len(have) != len(next) {
		return false
	}
	counts := make(map[Card]int, len(have))
	for _, card := range have {
		counts[card]++
	}
	for _, card := range next {
		counts[card]--
		if counts[card] < 0 {
			return false
		}
	}
	return true
}
