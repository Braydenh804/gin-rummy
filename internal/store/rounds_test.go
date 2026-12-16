package store

import "testing"

func TestRoundPointsStayOutOfTheLifetime(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	ada := insertPlayer(t, db, "ada")
	bea := insertPlayer(t, db, "bea")
	rummy, err := CreateSitting(db, Player{ID: ada, Username: "ada"}, Player{ID: bea, Username: "bea"})
	if err != nil {
		t.Fatal(err)
	}
	went := ada
	if err := RecordResult(db, rummy.ID, ada, "went_out", &went, [2]ScoreRow{
		{PlayerID: ada, Laid: 10, Deadwood: 0, Net: 10},
		{PlayerID: bea, Laid: 0, Deadwood: 5, Net: -5},
	}); err != nil {
		t.Fatal(err)
	}
	if err := EndSitting(db, rummy.ID); err != nil {
		t.Fatal(err)
	}
	crowns, err := CreateSittingGame(db, Player{ID: ada, Username: "ada"}, Player{ID: bea, Username: "bea"}, "five_crowns")
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordRound(db, crowns.ID, ada, 1, &went, [2]RoundScore{
		{PlayerID: ada, Points: 40},
		{PlayerID: bea, Points: 15},
	}); err != nil {
		t.Fatal(err)
	}
	_, lifetime, err := Nets(db, crowns.ID)
	if err != nil {
		t.Fatal(err)
	}
	if lifetime[ada] != 10 || lifetime[bea] != -5 {
		t.Fatalf("lifetime ada %d bea %d", lifetime[ada], lifetime[bea])
	}
	totals, err := RoundTotals(db, crowns.ID)
	if err != nil {
		t.Fatal(err)
	}
	if totals[ada] != 40 || totals[bea] != 15 {
		t.Fatalf("round totals %+v", totals)
	}
	history, err := History(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ID != rummy.ID {
		t.Fatalf("house history %+v", history)
	}
	matches, err := RoundHistory(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].GameKey != "five_crowns" || matches[0].Seat0Total != 40 {
		t.Fatalf("match history %+v", matches)
	}
}
