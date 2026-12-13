package server

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/game"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

func TestHealth(t *testing.T) {
	ts, _ := newTestServer(t)
	res, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ok" {
		t.Fatalf("health %d %s", res.StatusCode, body)
	}
}

func TestTwoBrowsersHideSecretCards(t *testing.T) {
	ts, db := newTestServer(t)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ada := signup(t, client, ts.URL, "ada", "password1")
	bea := signup(t, client, ts.URL, "bea", "password2")
	cookies := [2]*http.Cookie{ada, bea}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(ada)
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	ready := make(chan struct{})
	got := make(chan string, 1)
	go readEvent(stream.Body, ready, got)

	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("event stream did not open")
	}
	if res := post(t, client, ts.URL+"/deal", ada, nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("deal status %d %s", res.StatusCode, readBody(t, res))
	}

	var payload string
	select {
	case payload = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("event stream had no table event")
	}

	sessionID, snap := loadSnap(t, db)
	if snap.Turn != snap.Dealer.Other() {
		t.Fatalf("leader %d dealer %d", snap.Turn, snap.Dealer)
	}
	assertHidden(t, payload, snap.Hands[game.Seat1])
	assertHidden(t, payload, snap.Stock)
	if strings.Contains(payload, `"hands"`) || strings.Contains(payload, `"drawSource"`) || strings.Contains(payload, `"drawn"`) {
		t.Fatalf("event leaked private fields: %s", payload)
	}
	if !strings.Contains(payload, cardJSON(snap.Hands[game.Seat0][0])) {
		t.Fatal("event omitted the viewer's own card")
	}

	leaderPage := get(t, client, ts.URL+"/", cookies[snap.Turn])
	otherPage := get(t, client, ts.URL+"/", cookies[snap.Turn.Other()])
	assertHidden(t, leaderPage, snap.Hands[snap.Turn.Other()])
	assertHidden(t, leaderPage, snap.Stock)
	assertHidden(t, otherPage, snap.Hands[snap.Turn])
	assertHidden(t, otherPage, snap.Stock)
	if !strings.Contains(leaderPage, "It is your turn.") || !strings.Contains(leaderPage, `aria-label="Draw from the stock"`) {
		t.Fatal("leader page did not offer a draw")
	}
	if strings.Contains(otherPage, `aria-label="Draw from the stock"`) || strings.Contains(otherPage, "It is your turn.") {
		t.Fatal("the other page offered the leader's move")
	}
	if strings.Contains(leaderPage, "Draw from the stock</button>") || strings.Contains(leaderPage, "playable") {
		t.Fatal("leader page kept a draw button or a server-marked playable card")
	}

	res := post(t, client, ts.URL+"/draw", cookies[snap.Turn], url.Values{"from": {"deep"}, "index": {"0"}})
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("deep draw status %d", res.StatusCode)
	}
	assertHidden(t, readBody(t, res), snap.Hands[snap.Turn.Other()])
	_, afterDeep := loadSnap(t, db)
	if len(afterDeep.Discard) != 1 || len(afterDeep.Stock) != 31 {
		t.Fatalf("rejected draw changed the piles: discard %d stock %d", len(afterDeep.Discard), len(afterDeep.Stock))
	}

	res = post(t, client, ts.URL+"/draw", cookies[snap.Turn.Other()], url.Values{"from": {"stock"}})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("other player draw status %d", res.StatusCode)
	}
	_, afterWrong := loadSnap(t, db)
	if len(afterWrong.Stock) != 31 {
		t.Fatal("the other player drew")
	}

	keep := snap.Hands[0][0]
	otherHand := append([]game.Card(nil), snap.Hands[1]...)
	snap.Discard = append(append([]game.Card(nil), snap.Discard...), snap.Hands[0][1:]...)
	snap.Hands[0] = []game.Card{keep}
	snap.Turn = game.Seat0
	snap.Phase = game.PhasePlay
	snap.DrawSource = game.SourceStock
	snap.Drawn = []game.Card{keep}
	snap.Obligation = nil
	snap.PrevPass = false
	if err := snap.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLive(db, sessionID, string(raw)); err != nil {
		t.Fatal(err)
	}
	firstDealer := snap.Dealer

	res = post(t, client, ts.URL+"/discard", ada, url.Values{
		"card": {string(keep.Suit) + ":" + string(keep.Rank)},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("discard status %d body %s", res.StatusCode, readBody(t, res))
	}
	if _, _, live, err := store.LoadLive(db); err != nil || live {
		t.Fatalf("live hand remained: %v", err)
	}
	if net := netFor(t, db, "ada"); net != 0 {
		t.Fatalf("ada net %d", net)
	}
	dead := 0
	for _, card := range otherHand {
		dead += card.Points()
	}
	beaNet := netFor(t, db, "bea")
	if beaNet != -dead {
		t.Fatalf("bea net %d want %d", beaNet, -dead)
	}
	lobby := get(t, client, ts.URL+"/", bea)
	if !strings.Contains(lobby, "ada went out.") {
		t.Fatalf("lobby missing the result: %s", lobby)
	}
	if !strings.Contains(lobby, ">"+strconv.Itoa(beaNet)+"<") {
		t.Fatalf("lobby missing bea's net %d", beaNet)
	}

	if res = post(t, client, ts.URL+"/deal", bea, nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("second deal %d %s", res.StatusCode, readBody(t, res))
	}
	_, next := loadSnap(t, db)
	if next.Dealer == firstDealer {
		t.Fatal("dealer did not alternate")
	}
	if next.Turn != next.Dealer.Other() {
		t.Fatal("the non-dealer did not lead")
	}
}

func TestArrangeOrdersHandWithoutBroadcast(t *testing.T) {
	ts, db := newTestServer(t)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ada := signup(t, client, ts.URL, "ada", "password1")
	bea := signup(t, client, ts.URL, "bea", "password2")
	if res := post(t, client, ts.URL+"/deal", ada, nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("deal status %d %s", res.StatusCode, readBody(t, res))
	} else {
		res.Body.Close()
	}

	_, snap := loadSnap(t, db)
	cookies := [2]*http.Cookie{ada, bea}
	seat := snap.Turn.Other()
	hand := append([]game.Card(nil), snap.Hands[seat]...)
	otherHand := append([]game.Card(nil), snap.Hands[seat.Other()]...)
	stock := append([]game.Card(nil), snap.Stock...)
	discard := append([]game.Card(nil), snap.Discard...)
	turn, phase := snap.Turn, snap.Phase

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookies[turn])
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	ready := make(chan struct{})
	got := make(chan string, 1)
	go readEvent(stream.Body, ready, got)
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("event stream did not open")
	}

	reversed := make([]game.Card, len(hand))
	form := url.Values{}
	for i, card := range hand {
		reversed[len(hand)-1-i] = card
	}
	for _, card := range reversed {
		form.Add("card", string(card.Suit)+":"+string(card.Rank))
	}
	res := post(t, client, ts.URL+"/arrange", cookies[seat], form)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("arrange status %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()

	select {
	case payload := <-got:
		t.Fatalf("arrange broadcast: %s", payload)
	case <-time.After(150 * time.Millisecond):
	}

	_, after := loadSnap(t, db)
	if after.Turn != turn || after.Phase != phase {
		t.Fatalf("turn %d phase %s", after.Turn, after.Phase)
	}
	if !cardsEqual(after.Hands[seat], reversed) {
		t.Fatalf("hand order %v", after.Hands[seat])
	}
	if !cardsEqual(after.Hands[seat.Other()], otherHand) || !cardsEqual(after.Stock, stock) || !cardsEqual(after.Discard, discard) {
		t.Fatal("arrange changed another pile")
	}

	page := get(t, client, ts.URL+"/", cookies[seat])
	assertHidden(t, page, otherHand)
	assertHidden(t, page, stock)
	assertHandOrder(t, page, reversed)
	otherPage := get(t, client, ts.URL+"/", cookies[turn])
	assertHidden(t, otherPage, after.Hands[seat])
	assertHidden(t, otherPage, stock)

	res = post(t, client, ts.URL+"/arrange", cookies[seat], url.Values{
		"card": {string(hand[0].Suit) + ":" + string(hand[0].Rank)},
	})
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("bad arrange status %d", res.StatusCode)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "That move isn&#39;t legal.") {
		t.Fatalf("missing refusal: %s", body)
	}
	assertHidden(t, body, otherHand)
	assertHidden(t, body, stock)
	_, still := loadSnap(t, db)
	if !cardsEqual(still.Hands[seat], reversed) {
		t.Fatal("rejected arrange changed the hand")
	}

	res = post(t, client, ts.URL+"/arrange", cookies[seat], url.Values{"mode": {"runs-low"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("sort status %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	_, sorted := loadSnap(t, db)
	if !cardsEqual(sorted.Hands[seat], game.SortRuns(reversed, false, false)) {
		t.Fatalf("runs sort %v", sorted.Hands[seat])
	}
	if sorted.Turn != turn || sorted.Phase != phase || !cardsEqual(sorted.Hands[seat.Other()], otherHand) || !cardsEqual(sorted.Stock, stock) {
		t.Fatal("sort changed the table")
	}
	sortedPage := get(t, client, ts.URL+"/", cookies[seat])
	assertHidden(t, sortedPage, otherHand)
	assertHidden(t, sortedPage, stock)
	assertHandOrder(t, sortedPage, sorted.Hands[seat])

	frameReq, err := http.NewRequest(http.MethodPost, ts.URL+"/arrange", strings.NewReader(url.Values{
		"mode": {"runs-high"},
	}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	frameReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	frameReq.Header.Set("Sec-Fetch-Dest", "iframe")
	frameReq.AddCookie(cookies[seat])
	res, err = client.Do(frameReq)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("iframe arrange status %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	_, framed := loadSnap(t, db)
	if !cardsEqual(framed.Hands[seat], game.SortRuns(reversed, true, false)) {
		t.Fatal("iframe arrange did not save the order")
	}
}

func newTestServer(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()
	t.Setenv("SESSION_SECRET", "test-secret")
	db, err := store.Open(filepath.Join(t.TempDir(), "game.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	srv, err := New(db, filepath.Join("..", "..", "web"))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, db
}

func signup(t *testing.T, client *http.Client, base, username, password string) *http.Cookie {
	t.Helper()
	res := post(t, client, base+"/setup", nil, url.Values{
		"username": {username},
		"password": {password},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("setup %s: %d %s", username, res.StatusCode, readBody(t, res))
	}
	for _, cookie := range res.Cookies() {
		if cookie.Name == auth.CookieName {
			res.Body.Close()
			return cookie
		}
	}
	t.Fatalf("setup %s did not set a session", username)
	return nil
}

func post(t *testing.T, client *http.Client, rawURL string, cookie *http.Cookie, form url.Values) *http.Response {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(http.MethodPost, rawURL, body)
	if err != nil {
		t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func get(t *testing.T, client *http.Client, rawURL string, cookie *http.Cookie) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status %d", rawURL, res.StatusCode)
	}
	return readBody(t, res)
}

func readBody(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func readEvent(body io.Reader, ready chan struct{}, got chan string) {
	reader := bufio.NewReader(body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		if strings.HasPrefix(line, ": ok") {
			close(ready)
		}
		if strings.HasPrefix(line, "data: ") {
			got <- strings.TrimSpace(strings.TrimPrefix(line, "data: "))
			return
		}
	}
}

func loadSnap(t *testing.T, db *sql.DB) (int64, game.Snapshot) {
	t.Helper()
	sessionID, raw, ok, err := store.LoadLive(db)
	if err != nil || !ok {
		t.Fatalf("live hand: %v ok %v", err, ok)
	}
	var snap game.Snapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		t.Fatal(err)
	}
	return sessionID, snap
}

func netFor(t *testing.T, db *sql.DB, username string) int {
	t.Helper()
	var net int
	err := db.QueryRow(`
		SELECT COALESCE(SUM(hs.net), 0)
		FROM hand_scores hs
		JOIN players p ON p.id = hs.player_id
		WHERE p.username = ?`, username).Scan(&net)
	if err != nil {
		t.Fatal(err)
	}
	return net
}

func assertHidden(t *testing.T, body string, cards []game.Card) {
	t.Helper()
	for _, card := range cards {
		if strings.Contains(body, cardHTML(card)) || strings.Contains(body, cardJSON(card)) {
			t.Fatalf("secret card %s %s leaked", card.Rank, card.Suit)
		}
	}
}

func cardHTML(card game.Card) string {
	return fmt.Sprintf(`data-suit="%s" data-rank="%s"`, card.Suit, card.Rank)
}

func cardJSON(card game.Card) string {
	return fmt.Sprintf(`"suit":"%s","rank":"%s"`, card.Suit, card.Rank)
}

func cardsEqual(a, b []game.Card) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func assertHandOrder(t *testing.T, body string, cards []game.Card) {
	t.Helper()
	prev := -1
	for _, card := range cards {
		pos := strings.Index(body, cardHTML(card))
		if pos < 0 || pos < prev {
			t.Fatalf("page order missing %s %s", card.Rank, card.Suit)
		}
		prev = pos
	}
}
