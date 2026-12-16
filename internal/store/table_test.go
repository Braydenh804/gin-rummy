package store

import (
	"errors"
	"testing"
)

func TestTableStartJoinReadyAndLeave(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	ada := Player{ID: insertPlayer(t, db, "ada"), Username: "ada"}
	bea := Player{ID: insertPlayer(t, db, "bea"), Username: "bea"}

	table, err := StartTable(db, ada, "house_rummy")
	if err != nil {
		t.Fatal(err)
	}
	if table.Status != StatusOpen || table.PlaySessionID != 0 || table.DealerID != 0 || len(table.Seats) != 1 || table.Seats[0].Index != 0 {
		t.Fatalf("started %+v", table)
	}
	if _, err := StartTable(db, bea, "house_rummy"); !errors.Is(err, ErrTableOpen) {
		t.Fatalf("second start %v", err)
	}
	if _, err := SetDealer(db, ada.ID, ada.ID); !errors.Is(err, ErrWrongPhase) {
		t.Fatalf("dealer before join %v", err)
	}

	table, err = JoinTable(db, bea, 2)
	if err != nil {
		t.Fatal(err)
	}
	if table.Status != StatusSeating || len(table.Seats) != 2 || table.Seats[1].PlayerID != bea.ID {
		t.Fatalf("joined %+v", table)
	}
	if _, err := JoinTable(db, ada, 2); !errors.Is(err, ErrAlreadySeated) {
		t.Fatalf("host join %v", err)
	}
	if _, err := SetReady(db, ada.ID, true); !errors.Is(err, ErrDealerUnset) {
		t.Fatalf("ready before dealer %v", err)
	}

	table, err = SetDealer(db, bea.ID, ada.ID)
	if err != nil {
		t.Fatal(err)
	}
	if table.DealerID != ada.ID || table.DealerName != "ada" {
		t.Fatalf("dealer %+v", table)
	}
	if _, err := SetReady(db, ada.ID, true); err != nil {
		t.Fatal(err)
	}
	table, err = SetReady(db, bea.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !table.BothReady() {
		t.Fatal("both ready flags were not set")
	}
	if _, ok, err := OpenSitting(db); err != nil || ok {
		t.Fatalf("ready opened a sitting: %v ok %v", err, ok)
	}

	table, err = SetDealer(db, ada.ID, bea.ID)
	if err != nil {
		t.Fatal(err)
	}
	if table.DealerID != bea.ID || table.BothReady() {
		t.Fatalf("dealer change did not clear ready: %+v", table)
	}
	table, err = SetReady(db, ada.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if table.BothReady() {
		t.Fatal("one ready flag counted as both")
	}

	if err := LeaveTable(db, bea.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := OpenTable(db); err != nil || ok {
		t.Fatalf("leave left a table: %v ok %v", err, ok)
	}
	if _, ok, err := OpenSitting(db); err != nil || ok {
		t.Fatalf("leave opened a sitting: %v ok %v", err, ok)
	}

	again, err := StartTable(db, ada, "house_rummy")
	if err != nil {
		t.Fatal(err)
	}
	if err := CloseTable(db, again.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := OpenTable(db); err != nil || ok {
		t.Fatal("closed table still open")
	}
	if _, err := StartTable(db, bea, "house_rummy"); err != nil {
		t.Fatal(err)
	}
}
