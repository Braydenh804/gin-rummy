package store

import (
	"errors"
	"testing"
	"time"
)

func TestHistoryResetAndLastHand(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	ada := insertPlayer(t, db, "ada")
	bea := insertPlayer(t, db, "bea")
	first, err := CreateSitting(db, Player{ID: ada, Username: "ada"}, Player{ID: bea, Username: "bea"})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveLive(db, first.ID, `{"secret":"SECRET-CARD-TOKEN"}`); err != nil {
		t.Fatal(err)
	}
	if err := ClearLive(db); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := LoadLive(db); err != nil || ok {
		t.Fatalf("live after clear: ok %v err %v", ok, err)
	}
	if err := ClearLive(db); err != nil {
		t.Fatal(err)
	}
	live, err := LiveExists(db)
	if err != nil || live {
		t.Fatalf("live exists %v %v", live, err)
	}

	went := ada
	if err := RecordResult(db, first.ID, ada, "went_out", &went, [2]ScoreRow{
		{PlayerID: ada, Laid: 10, Deadwood: 0, Net: 10},
		{PlayerID: bea, Laid: 0, Deadwood: 5, Net: -5},
	}); err != nil {
		t.Fatal(err)
	}
	if err := EndSitting(db, first.ID); err != nil {
		t.Fatal(err)
	}
	second, err := CreateSitting(db, Player{ID: ada, Username: "ada"}, Player{ID: bea, Username: "bea"})
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordResult(db, second.ID, bea, "stalemate", nil, [2]ScoreRow{
		{PlayerID: ada, Laid: 15, Deadwood: 0, Net: 15},
		{PlayerID: bea, Laid: 0, Deadwood: 10, Net: -10},
	}); err != nil {
		t.Fatal(err)
	}

	hist, err := History(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 || hist[0].ID != second.ID || hist[1].ID != first.ID {
		t.Fatalf("sitting order %+v", hist)
	}
	if !hist[0].Open || hist[1].Open {
		t.Fatalf("open flags first %v second %v", hist[1].Open, hist[0].Open)
	}
	if hist[0].Seat0Total != 15 || hist[0].Seat1Total != -10 {
		t.Fatalf("second sitting totals %d %d", hist[0].Seat0Total, hist[0].Seat1Total)
	}
	if len(hist[0].Hands) != 1 || hist[0].Hands[0].Ended != "stalemate" || hist[0].Hands[0].WentOutName != "" {
		t.Fatalf("latest hand %+v", hist[0].Hands[0])
	}
	if hist[0].Hands[0].DealerName != "bea" {
		t.Fatalf("dealer %q", hist[0].Hands[0].DealerName)
	}
	if len(hist[1].Hands) != 1 || hist[1].Hands[0].WentOutName != "ada" || hist[1].Hands[0].Scores[0].Net != 10 {
		t.Fatalf("first hand %+v", hist[1].Hands[0])
	}
	if hist[1].Seat0Total != 10 || hist[1].Seat1Total != -5 {
		t.Fatalf("first sitting totals %d %d", hist[1].Seat0Total, hist[1].Seat1Total)
	}

	latest, ok, err := LatestHand(db)
	if err != nil || !ok || latest.ID != hist[0].Hands[0].ID {
		t.Fatalf("latest %+v ok %v err %v", latest, ok, err)
	}
	if err := UpdateLatestScores(db, hist[1].Hands[0].ID, [2]ScoreRow{
		{PlayerID: ada, Laid: 40, Deadwood: 0, Net: 40},
		{PlayerID: bea, Laid: 0, Deadwood: 10, Net: -10},
	}); !errors.Is(err, ErrStaleHand) {
		t.Fatalf("stale hand: %v", err)
	}
	if err := UpdateLatestScores(db, latest.ID, [2]ScoreRow{
		{PlayerID: ada, Laid: -1, Deadwood: 0, Net: -1},
		{PlayerID: bea, Laid: 0, Deadwood: 10, Net: -10},
	}); !errors.Is(err, ErrScore) {
		t.Fatalf("negative score: %v", err)
	}
	session, lifetime, err := Nets(db, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if session[ada] != 15 || lifetime[ada] != 25 || lifetime[bea] != -15 {
		t.Fatalf("unchanged nets session %d lifetime %d %d", session[ada], lifetime[ada], lifetime[bea])
	}

	if err := UpdateLatestScores(db, latest.ID, [2]ScoreRow{
		{PlayerID: ada, Laid: 40, Deadwood: 0, Net: 0},
		{PlayerID: bea, Laid: 0, Deadwood: 10, Net: 0},
	}); err != nil {
		t.Fatal(err)
	}
	session, lifetime, err = Nets(db, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if session[ada] != 40 || session[bea] != -10 || lifetime[ada] != 50 || lifetime[bea] != -15 {
		t.Fatalf("updated nets session %d %d lifetime %d %d", session[ada], session[bea], lifetime[ada], lifetime[bea])
	}
	if _, err := db.Exec(`UPDATE players SET opening_total = 4825 WHERE id = ?`, ada); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE players SET opening_total = 3775 WHERE id = ?`, bea); err != nil {
		t.Fatal(err)
	}
	session, lifetime, err = Nets(db, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if session[ada] != 40 || session[bea] != -10 || lifetime[ada] != 4875 || lifetime[bea] != 3760 {
		t.Fatalf("opening nets session %d %d lifetime %d %d", session[ada], session[bea], lifetime[ada], lifetime[bea])
	}
	hist, err = History(db)
	if err != nil {
		t.Fatal(err)
	}
	if hist[0].Seat0Total != 40 || hist[0].Seat1Total != -10 {
		t.Fatalf("opening changed the sitting totals %d %d", hist[0].Seat0Total, hist[0].Seat1Total)
	}
	latest, ok, err = LatestHand(db)
	if err != nil || !ok || latest.Scores[0].Laid != 40 || latest.Scores[0].Net != 40 || latest.Scores[1].Deadwood != 10 {
		t.Fatalf("saved hand %+v ok %v err %v", latest, ok, err)
	}
}

func TestImportInPersonOrdersLifetimeAndRemove(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	ada := insertPlayer(t, db, "ada")
	bea := insertPlayer(t, db, "bea")
	table, err := CreateSitting(db, Player{ID: ada, Username: "ada"}, Player{ID: bea, Username: "bea"})
	if err != nil {
		t.Fatal(err)
	}
	went := ada
	if err := RecordResult(db, table.ID, ada, "went_out", &went, [2]ScoreRow{
		{PlayerID: ada, Laid: 10, Deadwood: 0, Net: 10},
		{PlayerID: bea, Laid: 0, Deadwood: 5, Net: -5},
	}); err != nil {
		t.Fatal(err)
	}

	early := time.Date(2001, 6, 15, 17, 0, 0, 0, time.UTC)
	late := time.Date(2099, 3, 1, 18, 0, 0, 0, time.UTC)
	oldID, err := ImportInPerson(db, ada, bea, early, [][2]int{{20, -5}, {4, 1}})
	if err != nil {
		t.Fatal(err)
	}
	newID, err := ImportInPerson(db, ada, bea, late, [][2]int{{3, 8}})
	if err != nil {
		t.Fatal(err)
	}

	hist, err := History(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 3 || hist[0].ID != newID || !hist[0].InPerson || hist[0].Open {
		t.Fatalf("newest %+v", hist[0])
	}
	if hist[1].ID != table.ID || hist[1].InPerson || !hist[1].Open {
		t.Fatalf("table sitting %+v", hist[1])
	}
	if hist[2].ID != oldID || !hist[2].InPerson || hist[2].Seat0Total != 24 || hist[2].Seat1Total != -4 {
		t.Fatalf("older sitting %+v", hist[2])
	}
	if len(hist[2].Hands) != 2 {
		t.Fatalf("hands %d", len(hist[2].Hands))
	}
	firstPlayed := hist[2].Hands[1]
	lastPlayed := hist[2].Hands[0]
	if firstPlayed.Scores[0].Net != 20 || firstPlayed.Scores[0].Laid != 20 || firstPlayed.Scores[0].Deadwood != 0 {
		t.Fatalf("first hand seat0 %+v", firstPlayed.Scores[0])
	}
	if firstPlayed.Scores[1].Net != -5 || firstPlayed.Scores[1].Laid != 0 || firstPlayed.Scores[1].Deadwood != 5 {
		t.Fatalf("first hand seat1 %+v", firstPlayed.Scores[1])
	}
	if lastPlayed.Scores[0].Net != 4 || lastPlayed.Scores[1].Net != 1 {
		t.Fatalf("last hand %+v %+v", lastPlayed.Scores[0], lastPlayed.Scores[1])
	}
	if firstPlayed.Scores[0].StockDraws != 0 || firstPlayed.Scores[0].Turns != 0 {
		t.Fatalf("stats %+v", firstPlayed.Scores[0])
	}

	var opening int
	if err := db.QueryRow(`SELECT opening_total FROM players WHERE id = ?`, ada).Scan(&opening); err != nil {
		t.Fatal(err)
	}
	if opening != 0 {
		t.Fatalf("opening %d", opening)
	}
	_, lifetime, err := Nets(db, table.ID)
	if err != nil {
		t.Fatal(err)
	}
	if lifetime[ada] != 37 || lifetime[bea] != -1 {
		t.Fatalf("lifetime %d %d", lifetime[ada], lifetime[bea])
	}
	latest, ok, err := LatestHand(db)
	if err != nil || !ok || latest.Scores[0].Net != 10 || latest.ID == hist[0].Hands[0].ID {
		t.Fatalf("latest table hand %+v ok %v err %v", latest, ok, err)
	}
	if err := UpdateLatestScores(db, latest.ID, [2]ScoreRow{
		{PlayerID: ada, Laid: 12, Deadwood: 0, Net: 0},
		{PlayerID: bea, Laid: 0, Deadwood: 5, Net: 0},
	}); err != nil {
		t.Fatal(err)
	}

	if err := RemoveInPerson(db, table.ID); !errors.Is(err, ErrNotInPerson) {
		t.Fatalf("removed a table sitting: %v", err)
	}
	if err := RemoveInPerson(db, newID); err != nil {
		t.Fatal(err)
	}
	_, lifetime, err = Nets(db, table.ID)
	if err != nil {
		t.Fatal(err)
	}
	if lifetime[ada] != 36 || lifetime[bea] != -9 {
		t.Fatalf("after remove %d %d", lifetime[ada], lifetime[bea])
	}
	hist, err = History(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 || hist[0].ID != table.ID || hist[1].ID != oldID {
		t.Fatalf("remaining %+v", hist)
	}
	live, err := LiveExists(db)
	if err != nil || live {
		t.Fatalf("live %v %v", live, err)
	}
}
