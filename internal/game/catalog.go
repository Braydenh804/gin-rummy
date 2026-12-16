package game

// KeyHouseRummy is the only game the table can start today.
const KeyHouseRummy = "house_rummy"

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
	return []Spec{{
		Key:   KeyHouseRummy,
		Name:  "House Rummy",
		Blurb: "Two players and one deck. You go out by discarding your last card. Whoever deals, the other player goes first.",
		Seats: 2,
	}}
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
