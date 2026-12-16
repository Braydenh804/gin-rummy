package game

const (
	// KeyHouseRummy is two-player house rummy.
	KeyHouseRummy = "house_rummy"
	// KeyFiveCrowns is two-player Five Crowns.
	KeyFiveCrowns = "five_crowns"
	// KeyPhase10 is two-player Phase 10.
	KeyPhase10 = "phase_10"
)

// Spec is one game the lobby can offer.
// Seats is how many players that game needs before it can deal.
type Spec struct {
	Key   string
	Name  string
	Blurb string
	Seats int
}

// Catalog is the game list, in the order the lobby shows them.
func Catalog() []Spec {
	return []Spec{
		{
			Key:   KeyHouseRummy,
			Name:  "House Rummy",
			Blurb: "Two players and one deck. You go out by discarding your last card. Whoever deals, the other player goes first.",
			Seats: 2,
		},
		{
			Key:   KeyFiveCrowns,
			Name:  "Five Crowns",
			Blurb: "Two players and two decks. Eleven rounds of books and runs. The lower score wins.",
			Seats: 2,
		},
		{
			Key:   KeyPhase10,
			Name:  "Phase 10",
			Blurb: "Two players, ten phases, wilds, and skips. The first to finish phase 10 wins.",
			Seats: 2,
		},
	}
}

// Lookup returns the game for key.
func Lookup(key string) (Spec, bool) {
	for _, spec := range Catalog() {
		if spec.Key == key {
			return spec, true
		}
	}
	return Spec{}, false
}
