package server

import (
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

	"github.com/coder/websocket"

	"github.com/Braydenh804/gin-rummy/internal/auth"
	"github.com/Braydenh804/gin-rummy/internal/fivecrowns"
	"github.com/Braydenh804/gin-rummy/internal/game"
	"github.com/Braydenh804/gin-rummy/internal/phase10"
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

	seatTable(t, client, db, ts.URL, ada, bea, "ada")
	conn := openEvents(t, ts.URL, ada)
	readyUp(t, client, ts.URL, ada, bea)

	payload := readTableEvent(t, conn, 5*time.Second)

	sessionID, snap := loadSnap(t, db)
	secretStock := append([]game.Card(nil), snap.Stock...)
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
	if !strings.Contains(leaderPage, "Draw a card.") || !strings.Contains(leaderPage, `aria-label="Draw from the stock"`) {
		t.Fatal("leader page did not offer a draw")
	}
	if strings.Contains(otherPage, `aria-label="Draw from the stock"`) || strings.Contains(otherPage, "Draw a card.") {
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
	for _, cookie := range cookies {
		summary := get(t, client, ts.URL+"/", cookie)
		if !strings.Contains(summary, "ada went out.") {
			t.Fatalf("summary missing the result: %s", summary)
		}
		if !strings.Contains(summary, ">"+strconv.Itoa(beaNet)+"<") {
			t.Fatalf("summary missing bea's net %d", beaNet)
		}
		if !strings.Contains(summary, "deals.") || !strings.Contains(summary, "goes first.") || !strings.Contains(summary, "Ready for the next hand") {
			t.Fatalf("summary missing the next deal: %s", summary)
		}
		if strings.Contains(summary, `action="/deal"`) || strings.Contains(summary, "Deal a hand") || strings.Contains(summary, "Deal the next hand") {
			t.Fatalf("summary offered an immediate deal: %s", summary)
		}
		assertHidden(t, summary, otherHand)
		assertHidden(t, summary, secretStock)
		assertHidden(t, summary, []game.Card{keep})
	}

	if res = post(t, client, ts.URL+"/table/ready", ada, nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("one ready %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	if _, _, live, err := store.LoadLive(db); err != nil || live {
		t.Fatal("one ready dealt the next hand")
	}
	readyUp(t, client, ts.URL, bea)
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
	beginHand(t, client, db, ts.URL, ada, bea, "ada")

	_, snap := loadSnap(t, db)
	cookies := [2]*http.Cookie{ada, bea}
	seat := snap.Turn.Other()
	hand := append([]game.Card(nil), snap.Hands[seat]...)
	otherHand := append([]game.Card(nil), snap.Hands[seat.Other()]...)
	stock := append([]game.Card(nil), snap.Stock...)
	discard := append([]game.Card(nil), snap.Discard...)
	turn, phase := snap.Turn, snap.Phase

	conn := openEvents(t, ts.URL, cookies[turn])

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

	if payload, ok := readSocket(t, conn, 150*time.Millisecond); ok {
		t.Fatalf("arrange broadcast: %s", payload)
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

func TestAdminAndHistory(t *testing.T) {
	ts, db := newTestServer(t)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ada := signup(t, client, ts.URL, "Brayden", "password1")
	bea := signup(t, client, ts.URL, "Natalie", "password2")

	for _, path := range []string{"/admin", "/history"} {
		res := getStatus(t, client, ts.URL+path, nil)
		assertLoginRedirect(t, res)
	}

	beginHand(t, client, db, ts.URL, ada, bea, "Brayden")
	_, snap := loadSnap(t, db)
	adminPage := get(t, client, ts.URL+"/admin", ada)
	if !strings.Contains(adminPage, "Throw this hand away") || !strings.Contains(adminPage, `href="/history"`) {
		t.Fatal("admin page did not offer reset and history")
	}
	assertHidden(t, adminPage, snap.Hands[game.Seat0])
	assertHidden(t, adminPage, snap.Hands[game.Seat1])
	assertHidden(t, adminPage, snap.Stock)
	denied := getStatus(t, client, ts.URL+"/admin", bea)
	deniedBody := readBody(t, denied)
	if denied.StatusCode != http.StatusForbidden || strings.Contains(deniedBody, "Throw this hand away") {
		t.Fatalf("natalie admin %d %s", denied.StatusCode, deniedBody)
	}
	natalieTable := get(t, client, ts.URL+"/", bea)
	if !strings.Contains(natalieTable, `href="/history"`) || strings.Contains(natalieTable, `href="/admin"`) {
		t.Fatal("natalie table showed admin or hid history")
	}
	braydenTable := get(t, client, ts.URL+"/", ada)
	if !strings.Contains(braydenTable, `href="/history"`) || !strings.Contains(braydenTable, `href="/admin"`) {
		t.Fatal("brayden table hid admin or history")
	}
	historyPage := get(t, client, ts.URL+"/history", bea)
	if !strings.Contains(historyPage, "No finished hands yet.") || strings.Contains(historyPage, `href="/admin"`) {
		t.Fatal("history showed a hand before one was finished, or showed admin")
	}
	assertHidden(t, historyPage, snap.Hands[game.Seat0])
	assertHidden(t, historyPage, snap.Stock)

	res := post(t, client, ts.URL+"/admin/reset", nil, url.Values{"confirm": {"yes"}})
	assertLoginRedirect(t, res)
	if _, _, live, err := store.LoadLive(db); err != nil || !live {
		t.Fatal("logged-out reset cleared the hand")
	}

	res = post(t, client, ts.URL+"/admin/reset", ada, nil)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("reset without confirmation %d", res.StatusCode)
	}
	body := readBody(t, res)
	if !strings.Contains(body, "Check the box to throw this hand away.") {
		t.Fatalf("confirmation error: %s", body)
	}
	assertHidden(t, body, snap.Hands[game.Seat0])
	assertHidden(t, body, snap.Stock)
	if _, _, live, err := store.LoadLive(db); err != nil || !live {
		t.Fatal("unconfirmed reset cleared the hand")
	}

	sitting, ok, err := store.OpenSitting(db)
	if err != nil || !ok {
		t.Fatal(err)
	}
	went := sitting.Seat0
	if err := store.RecordResult(db, sitting.ID, sitting.Seat0, "went_out", &went, [2]store.ScoreRow{
		{PlayerID: sitting.Seat0, Laid: 10, Deadwood: 0, Net: 10},
		{PlayerID: sitting.Seat1, Laid: 0, Deadwood: 5, Net: -5},
	}); err != nil {
		t.Fatal(err)
	}
	if netFor(t, db, "Brayden") != 10 || netFor(t, db, "Natalie") != -5 {
		t.Fatalf("nets brayden %d natalie %d", netFor(t, db, "Brayden"), netFor(t, db, "Natalie"))
	}

	res = post(t, client, ts.URL+"/admin/reset", ada, url.Values{"confirm": {"yes"}})
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("reset with no hand %d %s", res.StatusCode, readBody(t, res))
	}
	body = readBody(t, res)
	if !strings.Contains(body, "No hand is on the table.") {
		t.Fatalf("empty reset: %s", body)
	}
	if _, _, live, err := store.LoadLive(db); err != nil || live {
		t.Fatal("empty reset created a hand")
	}
	if hands := handCount(t, db); hands != 1 {
		t.Fatalf("hands %d", hands)
	}

	readyUp(t, client, ts.URL, ada, bea)
	_, discarded := loadSnap(t, db)
	res = post(t, client, ts.URL+"/admin/reset", bea, url.Values{"confirm": {"yes"}})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("natalie reset %d", res.StatusCode)
	}
	res.Body.Close()
	if _, _, live, err := store.LoadLive(db); err != nil || !live {
		t.Fatal("natalie reset cleared the hand")
	}
	res = post(t, client, ts.URL+"/admin/reset", ada, url.Values{"confirm": {"yes"}})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/admin?note=reset" {
		t.Fatalf("reset %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res.Body.Close()
	if _, _, live, err := store.LoadLive(db); err != nil || live {
		t.Fatal("confirmed reset left the hand")
	}
	if _, ok, err := store.OpenSitting(db); err != nil || !ok {
		t.Fatal("reset ended the sitting")
	}
	if netFor(t, db, "Brayden") != 10 || netFor(t, db, "Natalie") != -5 {
		t.Fatal("reset changed the recorded nets")
	}
	if hands := handCount(t, db); hands != 1 {
		t.Fatalf("reset wrote a hand, count %d", hands)
	}
	lobby := get(t, client, ts.URL+"/", ada)
	if strings.Contains(lobby, "It is your turn.") || !strings.Contains(lobby, `href="/admin"`) || !strings.Contains(lobby, `href="/history"`) {
		t.Fatal("reset did not return to the lobby")
	}
	natalieLobby := get(t, client, ts.URL+"/", bea)
	if strings.Contains(natalieLobby, `href="/admin"`) || !strings.Contains(natalieLobby, `href="/history"`) {
		t.Fatal("natalie lobby showed admin or hid history")
	}
	assertHidden(t, lobby, discarded.Hands[game.Seat0])
	assertHidden(t, lobby, discarded.Hands[game.Seat1])
	assertHidden(t, lobby, discarded.Stock)
	adminPage = get(t, client, ts.URL+"/admin?note=reset", ada)
	if !strings.Contains(adminPage, "The hand on the table was thrown away.") || !strings.Contains(adminPage, "No hand is on the table.") {
		t.Fatal("admin page did not confirm the reset")
	}
	assertHidden(t, adminPage, discarded.Stock)

	historyPage = get(t, client, ts.URL+"/history", bea)
	if !strings.Contains(historyPage, "Brayden went out.") || !strings.Contains(historyPage, "Dealt by Brayden.") || strings.Contains(historyPage, `href="/admin"`) {
		t.Fatalf("history result: %s", historyPage)
	}
	if !strings.Contains(historyPage, "laid 10, deadwood 0, score <strong>10</strong>") || !strings.Contains(historyPage, "laid 0, deadwood 5, score <strong>-5</strong>") {
		t.Fatalf("history scores: %s", historyPage)
	}
	if !strings.Contains(historyPage, `class="lifetime-total">10<`) || !strings.Contains(historyPage, `class="lifetime-total">-5<`) {
		t.Fatal("history lifetime did not match the hand")
	}
	assertHidden(t, historyPage, discarded.Stock)
	for _, path := range []string{"/admin", "/history"} {
		res = getStatus(t, client, ts.URL+path, nil)
		body = readBody(t, res)
		if res.StatusCode != http.StatusSeeOther || strings.Contains(body, "Brayden") || strings.Contains(body, "laid 10") {
			t.Fatalf("logged-out %s %d %s", path, res.StatusCode, body)
		}
	}

	latest, found, err := store.LatestHand(db)
	if err != nil || !found {
		t.Fatal(err)
	}
	bad := url.Values{"hand": {strconv.FormatInt(latest.ID, 10)}}
	for _, score := range latest.Scores {
		bad.Set(fmt.Sprintf("laid-%d", score.PlayerID), "0")
		bad.Set(fmt.Sprintf("dead-%d", score.PlayerID), "0")
	}
	bad.Set(fmt.Sprintf("laid-%d", sitting.Seat0), "-1")
	res = post(t, client, ts.URL+"/admin/last-hand", ada, bad)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("bad score %d", res.StatusCode)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "Laid points and deadwood must be zero or more.") {
		t.Fatalf("bad score body: %s", body)
	}
	if netFor(t, db, "Brayden") != 10 {
		t.Fatal("rejected score was saved")
	}

	good := url.Values{"hand": {strconv.FormatInt(latest.ID, 10)}}
	good.Set(fmt.Sprintf("laid-%d", sitting.Seat0), "40")
	good.Set(fmt.Sprintf("dead-%d", sitting.Seat0), "0")
	good.Set(fmt.Sprintf("laid-%d", sitting.Seat1), "0")
	good.Set(fmt.Sprintf("dead-%d", sitting.Seat1), "5")
	res = post(t, client, ts.URL+"/admin/last-hand", bea, good)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("natalie score edit %d", res.StatusCode)
	}
	res.Body.Close()
	if netFor(t, db, "Brayden") != 10 || netFor(t, db, "Natalie") != -5 {
		t.Fatal("natalie score edit was saved")
	}
	res = post(t, client, ts.URL+"/admin/last-hand", ada, good)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/admin?note=scores" {
		t.Fatalf("save scores %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res.Body.Close()
	if netFor(t, db, "Brayden") != 40 || netFor(t, db, "Natalie") != -5 {
		t.Fatalf("nets after edit brayden %d natalie %d", netFor(t, db, "Brayden"), netFor(t, db, "Natalie"))
	}
	historyPage = get(t, client, ts.URL+"/history", ada)
	if !strings.Contains(historyPage, "laid 40, deadwood 0, score <strong>40</strong>") || !strings.Contains(historyPage, `class="lifetime-total">40<`) {
		t.Fatalf("history did not follow the edit: %s", historyPage)
	}
	lobby = get(t, client, ts.URL+"/", ada)
	if !strings.Contains(lobby, `class="lifetime-total">40<`) {
		t.Fatal("lobby lifetime did not follow the edit")
	}

	firstID := latest.ID
	if err := store.RecordResult(db, sitting.ID, sitting.Seat1, "stalemate", nil, [2]store.ScoreRow{
		{PlayerID: sitting.Seat0, Laid: 7, Deadwood: 0, Net: 7},
		{PlayerID: sitting.Seat1, Laid: 2, Deadwood: 0, Net: 2},
	}); err != nil {
		t.Fatal(err)
	}
	stale := url.Values{"hand": {strconv.FormatInt(firstID, 10)}}
	stale.Set(fmt.Sprintf("laid-%d", sitting.Seat0), "1")
	stale.Set(fmt.Sprintf("dead-%d", sitting.Seat0), "0")
	stale.Set(fmt.Sprintf("laid-%d", sitting.Seat1), "1")
	stale.Set(fmt.Sprintf("dead-%d", sitting.Seat1), "0")
	res = post(t, client, ts.URL+"/admin/last-hand", ada, stale)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("stale hand %d", res.StatusCode)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "That hand is no longer the latest.") {
		t.Fatalf("stale body: %s", body)
	}
	if netFor(t, db, "Brayden") != 47 || netFor(t, db, "Natalie") != -3 {
		t.Fatalf("stale edit changed nets brayden %d natalie %d", netFor(t, db, "Brayden"), netFor(t, db, "Natalie"))
	}
	historyPage = get(t, client, ts.URL+"/history", bea)
	stalemateAt := strings.Index(historyPage, "Stalemate.")
	editedAt := strings.Index(historyPage, "score <strong>40</strong>")
	if stalemateAt < 0 || editedAt < 0 || stalemateAt > editedAt {
		t.Fatal("history did not list the newest hand first")
	}

	adaID := playerIDByName(t, db, "Brayden")
	beaID := playerIDByName(t, db, "Natalie")
	res = post(t, client, ts.URL+"/admin/usernames", bea, url.Values{
		fmt.Sprintf("name-%d", adaID): {"Natalie"},
		fmt.Sprintf("name-%d", beaID): {"Natalie"},
	})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("natalie rename %d", res.StatusCode)
	}
	res.Body.Close()
	res = post(t, client, ts.URL+"/admin/usernames", ada, url.Values{
		fmt.Sprintf("name-%d", adaID): {"Natalie"},
		fmt.Sprintf("name-%d", beaID): {"Natalie"},
	})
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("taken username %d", res.StatusCode)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "username is already taken") {
		t.Fatalf("taken username body: %s", body)
	}
	if netFor(t, db, "Brayden") != 47 {
		t.Fatal("rejected rename changed the account")
	}
	res = post(t, client, ts.URL+"/admin/usernames", ada, url.Values{
		fmt.Sprintf("name-%d", adaID): {strings.Repeat("n", 33)},
		fmt.Sprintf("name-%d", beaID): {"Natalie"},
	})
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("long username %d", res.StatusCode)
	}
	body = readBody(t, res)
	if !strings.Contains(body, "longer than 32") {
		t.Fatalf("long username body: %s", body)
	}

	res = post(t, client, ts.URL+"/admin/usernames", ada, url.Values{
		fmt.Sprintf("name-%d", adaID): {"ada-new"},
		fmt.Sprintf("name-%d", beaID): {"Natalie"},
	})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/admin?note=names" {
		t.Fatalf("rename %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res.Body.Close()
	renamed := getStatus(t, client, ts.URL+"/admin?note=names", ada)
	renamedBody := readBody(t, renamed)
	if renamed.StatusCode != http.StatusForbidden || strings.Contains(renamedBody, "Save usernames") {
		t.Fatalf("renamed account kept admin %d %s", renamed.StatusCode, renamedBody)
	}
	historyPage = get(t, client, ts.URL+"/history", bea)
	if !strings.Contains(historyPage, "ada-new went out.") || strings.Contains(historyPage, ">ada<") {
		t.Fatalf("history kept the old name: %s", historyPage)
	}
	res = post(t, client, ts.URL+"/login", nil, url.Values{"username": {"ada-new"}, "password": {"password1"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("login with the new name %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	res = post(t, client, ts.URL+"/login", nil, url.Values{"username": {"Brayden"}, "password": {"password1"}})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old username still logged in: %d", res.StatusCode)
	}
	res.Body.Close()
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

func TestChooseDealerAndSharedStart(t *testing.T) {
	ts, db := newTestServer(t)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ada := signup(t, client, ts.URL, "ada", "password1")
	bea := signup(t, client, ts.URL, "bea", "password2")

	picker := get(t, client, ts.URL+"/", ada)
	if !strings.Contains(picker, "Start a table") || !strings.Contains(picker, "House Rummy") || strings.Contains(picker, "Deal a hand") {
		t.Fatalf("picker: %s", picker)
	}
	res := post(t, client, ts.URL+"/table/start", ada, url.Values{"game": {"gin"}})
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(t, res), "That game is not available.") {
		t.Fatalf("unknown game %d", res.StatusCode)
	}
	if _, ok, err := store.OpenTable(db); err != nil || ok {
		t.Fatal("unknown game opened a table")
	}

	res = post(t, client, ts.URL+"/table/start", ada, url.Values{"game": {"house_rummy"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("start %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	waiting := get(t, client, ts.URL+"/", bea)
	if !strings.Contains(waiting, "ada is waiting.") || !strings.Contains(waiting, ">Join<") {
		t.Fatalf("join page: %s", waiting)
	}
	host := get(t, client, ts.URL+"/", ada)
	if !strings.Contains(host, "Waiting for someone to join.") {
		t.Fatalf("host page: %s", host)
	}
	res = post(t, client, ts.URL+"/table/leave", ada, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("leave %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	if _, ok, err := store.OpenTable(db); err != nil || ok {
		t.Fatal("leave left the table open")
	}
	if left := get(t, client, ts.URL+"/", bea); !strings.Contains(left, "Start a table") || strings.Contains(left, "ada is waiting.") {
		t.Fatalf("after leave: %s", left)
	}

	res = post(t, client, ts.URL+"/table/start", ada, url.Values{"game": {"house_rummy"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("start again %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	res = post(t, client, ts.URL+"/table/join", bea, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("join %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	seated := get(t, client, ts.URL+"/", ada)
	if !strings.Contains(seated, "ada deals. bea goes first.") || !strings.Contains(seated, "bea deals. ada goes first.") {
		t.Fatalf("dealer choices: %s", seated)
	}
	res = post(t, client, ts.URL+"/table/ready", ada, nil)
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(t, res), "Choose who deals before you ready up.") {
		t.Fatalf("ready before dealer %d", res.StatusCode)
	}
	if _, _, live, err := store.LoadLive(db); err != nil || live {
		t.Fatal("early ready dealt")
	}

	adaID := playerIDByName(t, db, "ada")
	beaID := playerIDByName(t, db, "bea")
	res = post(t, client, ts.URL+"/table/dealer", ada, url.Values{"dealer": {strconv.FormatInt(adaID, 10)}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("dealer %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	res = post(t, client, ts.URL+"/table/ready", ada, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("ready %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	readyPage := get(t, client, ts.URL+"/", ada)
	if !strings.Contains(readyPage, "Not ready") || !strings.Contains(readyPage, "You are ready.") {
		t.Fatalf("ready page: %s", readyPage)
	}
	res = post(t, client, ts.URL+"/table/dealer", bea, url.Values{"dealer": {strconv.FormatInt(beaID, 10)}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("change dealer %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	cleared := get(t, client, ts.URL+"/", ada)
	if strings.Contains(cleared, "Not ready") || strings.Contains(cleared, "You are ready.") {
		t.Fatalf("dealer change left ada ready: %s", cleared)
	}
	if !strings.Contains(cleared, "bea deals. ada goes first.") {
		t.Fatalf("chosen dealer: %s", cleared)
	}
	res = post(t, client, ts.URL+"/table/ready", bea, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("bea ready %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	if _, _, live, err := store.LoadLive(db); err != nil || live {
		t.Fatal("one ready dealt")
	}
	res = post(t, client, ts.URL+"/table/ready", ada, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("second ready %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	sitting, ok, err := store.OpenSitting(db)
	if err != nil || !ok {
		t.Fatal(err)
	}
	_, snap := loadSnap(t, db)
	if playerID(sitting, snap.Dealer) != beaID {
		t.Fatalf("dealer seat %d", snap.Dealer)
	}
	if snap.Turn != snap.Dealer.Other() {
		t.Fatal("the dealer took the first turn")
	}
}

func TestInviteAccounts(t *testing.T) {
	ts, db := newTestServer(t)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	admin := signup(t, client, ts.URL, "Brayden", "password1")
	other := signup(t, client, ts.URL, "Natalie", "password2")

	loginPage := get(t, client, ts.URL+"/login", admin)
	if strings.Contains(loginPage, `action="/setup"`) || strings.Contains(strings.ToLower(loginPage), "sign up") {
		t.Fatal("login page offered registration")
	}
	closed := get(t, client, ts.URL+"/setup", admin)
	if !strings.Contains(closed, "Setup is closed.") || strings.Contains(closed, "<form") {
		t.Fatal("setup stayed open")
	}
	res := post(t, client, ts.URL+"/setup", nil, url.Values{
		"username": {"Casey"},
		"password": {"password3"},
	})
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(t, res), "setup is closed") {
		t.Fatalf("public signup %d", res.StatusCode)
	}
	var createdEarly int
	if err := db.QueryRow(`SELECT COUNT(*) FROM players WHERE username = ?`, "Casey").Scan(&createdEarly); err != nil {
		t.Fatal(err)
	}
	if createdEarly != 0 {
		t.Fatal("public signup created an account")
	}

	page := get(t, client, ts.URL+"/admin", admin)
	if !strings.Contains(page, "Create account") || !strings.Contains(page, "Reset password") || !strings.Contains(page, `action="/admin/accounts"`) {
		t.Fatal("admin page did not offer accounts")
	}
	denied := getStatus(t, client, ts.URL+"/admin", other)
	if denied.StatusCode != http.StatusForbidden {
		t.Fatalf("natalie admin %d", denied.StatusCode)
	}
	denied.Body.Close()

	res = post(t, client, ts.URL+"/admin/accounts", other, url.Values{
		"username": {"Casey"},
		"password": {"password3"},
		"confirm":  {"password3"},
	})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("natalie create %d", res.StatusCode)
	}
	res.Body.Close()
	res = post(t, client, ts.URL+"/admin/accounts", admin, url.Values{
		"username": {"Casey"},
		"password": {"password3"},
		"confirm":  {"nope-nope"},
	})
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(t, res), "do not match") {
		t.Fatalf("mismatch %d", res.StatusCode)
	}
	res = post(t, client, ts.URL+"/admin/accounts", admin, url.Values{
		"username": {"Casey"},
		"password": {"short"},
		"confirm":  {"short"},
	})
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(t, res), "shorter than 8") {
		t.Fatalf("short password %d", res.StatusCode)
	}
	const starter = "river-lamp-42"
	res = post(t, client, ts.URL+"/admin/accounts", admin, url.Values{
		"username": {"Casey"},
		"password": {starter},
		"confirm":  {starter},
	})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/admin?note=created" {
		t.Fatalf("create %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res.Body.Close()
	created := get(t, client, ts.URL+"/admin?note=created", admin)
	if !strings.Contains(created, "Account created.") || strings.Contains(created, starter) {
		t.Fatal("admin page leaked the password or skipped the note")
	}
	caseyID := playerIDByName(t, db, "Casey")
	if caseyID == 0 {
		t.Fatal("account was not stored")
	}

	guest := loginAs(t, client, ts.URL, "Casey", starter)
	settings := get(t, client, ts.URL+"/settings", guest)
	if !strings.Contains(settings, `action="/settings/password"`) || strings.Contains(settings, `href="/admin"`) {
		t.Fatal("settings hid the password form or showed admin")
	}
	res = post(t, client, ts.URL+"/settings/password", guest, url.Values{
		"current":  {starter},
		"password": {"different-password"},
		"confirm":  {"not-the-same"},
	})
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(t, res), "do not match") {
		t.Fatalf("change mismatch %d", res.StatusCode)
	}
	res = post(t, client, ts.URL+"/settings/password", guest, url.Values{
		"current":  {"wrong-password"},
		"password": {"different-password"},
		"confirm":  {"different-password"},
	})
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(readBody(t, res), "current password is wrong") {
		t.Fatalf("wrong current %d", res.StatusCode)
	}
	still := loginAs(t, client, ts.URL, "Casey", starter)
	res = post(t, client, ts.URL+"/settings/password", still, url.Values{
		"current":  {starter},
		"password": {"different-password"},
		"confirm":  {"different-password"},
	})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/settings?note=password" {
		t.Fatalf("change %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	var next *http.Cookie
	for _, cookie := range res.Cookies() {
		if cookie.Name == auth.CookieName {
			next = cookie
		}
	}
	res.Body.Close()
	if next == nil {
		t.Fatal("password change did not keep this browser logged in")
	}
	changed := get(t, client, ts.URL+"/settings?note=password", next)
	if !strings.Contains(changed, "Password changed.") {
		t.Fatal("settings did not confirm the new password")
	}
	assertLoginRedirect(t, getStatus(t, client, ts.URL+"/settings", still))
	res = post(t, client, ts.URL+"/login", nil, url.Values{"username": {"Casey"}, "password": {starter}})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password logged in %d", res.StatusCode)
	}
	res.Body.Close()

	guest = loginAs(t, client, ts.URL, "Casey", "different-password")
	res = post(t, client, ts.URL+"/admin/password", other, url.Values{
		"player":   {fmt.Sprintf("%d", caseyID)},
		"password": {"fresh-password"},
		"confirm":  {"fresh-password"},
	})
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("natalie reset %d", res.StatusCode)
	}
	res.Body.Close()
	res = post(t, client, ts.URL+"/admin/password", admin, url.Values{
		"player":   {fmt.Sprintf("%d", caseyID)},
		"password": {"fresh-password"},
		"confirm":  {"fresh-password"},
	})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/admin?note=password" {
		t.Fatalf("reset %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res.Body.Close()
	resetPage := get(t, client, ts.URL+"/admin?note=password", admin)
	if !strings.Contains(resetPage, "Password reset.") || strings.Contains(resetPage, "fresh-password") {
		t.Fatal("admin page leaked the reset password or skipped the note")
	}
	assertLoginRedirect(t, getStatus(t, client, ts.URL+"/", guest))
	res = post(t, client, ts.URL+"/login", nil, url.Values{"username": {"Casey"}, "password": {"different-password"}})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("password from before the reset logged in %d", res.StatusCode)
	}
	res.Body.Close()
	guest = loginAs(t, client, ts.URL, "Casey", "fresh-password")
	if !strings.Contains(get(t, client, ts.URL+"/history", guest), "Lifetime") {
		t.Fatal("reset account could not open history")
	}
	history := get(t, client, ts.URL+"/history", admin)
	if !strings.Contains(history, "Brayden") || !strings.Contains(history, "Natalie") {
		t.Fatal("adding an account hid the original players")
	}
}

func loginAs(t *testing.T, client *http.Client, base, username, password string) *http.Cookie {
	t.Helper()
	res := post(t, client, base+"/login", nil, url.Values{
		"username": {username},
		"password": {password},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("login %s: %d %s", username, res.StatusCode, readBody(t, res))
	}
	for _, cookie := range res.Cookies() {
		if cookie.Name == auth.CookieName {
			res.Body.Close()
			return cookie
		}
	}
	t.Fatalf("login %s did not set a session", username)
	return nil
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

func seatTable(t *testing.T, client *http.Client, db *sql.DB, base string, host, guest *http.Cookie, dealerName string) {
	t.Helper()
	res := post(t, client, base+"/table/start", host, url.Values{"game": {"house_rummy"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("start %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	res = post(t, client, base+"/table/join", guest, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("join %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	dealerID := playerIDByName(t, db, dealerName)
	res = post(t, client, base+"/table/dealer", host, url.Values{"dealer": {strconv.FormatInt(dealerID, 10)}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("dealer %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
}

func readyUp(t *testing.T, client *http.Client, base string, cookies ...*http.Cookie) {
	t.Helper()
	for _, cookie := range cookies {
		res := post(t, client, base+"/table/ready", cookie, nil)
		if res.StatusCode != http.StatusSeeOther {
			t.Fatalf("ready %d %s", res.StatusCode, readBody(t, res))
		}
		res.Body.Close()
	}
}

func beginHand(t *testing.T, client *http.Client, db *sql.DB, base string, host, guest *http.Cookie, dealerName string) {
	t.Helper()
	seatTable(t, client, db, base, host, guest, dealerName)
	readyUp(t, client, base, host, guest)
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

func TestOriginAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/events", nil)
	req.Host = "127.0.0.1:8080"
	req.RemoteAddr = "127.0.0.1:40000"
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	if !originAllowed(req) {
		t.Fatal("direct visit")
	}
	req.Header.Set("Origin", "http://127.0.0.1:9999")
	if originAllowed(req) {
		t.Fatal("other port")
	}
	req.Header.Set("Origin", "https://table.example")
	if !originAllowed(req) {
		t.Fatal("tunnel")
	}
	req.RemoteAddr = "203.0.113.5:40000"
	if originAllowed(req) {
		t.Fatal("remote https origin")
	}
	req.Header.Set("Origin", "")
	if originAllowed(req) {
		t.Fatal("missing origin")
	}
}

func TestEventsSocket(t *testing.T) {
	ts, _ := newTestServer(t)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ada := signup(t, client, ts.URL, "ada", "password1")
	page, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	same := page.Scheme + "://" + page.Host

	assertDialStatus(t, ts.URL, same, nil, http.StatusUnauthorized)
	assertDialStatus(t, ts.URL, "http://evil.example", ada, http.StatusForbidden)

	openEvents(t, ts.URL, ada)
	tunnel, resp, err := websocket.Dial(context.Background(), eventsURL(ts.URL), &websocket.DialOptions{
		HTTPHeader: socketHeader(ada, "https://table.example"),
	})
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tunnel.Close(websocket.StatusNormalClosure, "") })
	msg, ok := readSocket(t, tunnel, 5*time.Second)
	if !ok || msg != `{"ready":true}` {
		t.Fatalf("tunnel socket ready: %s", msg)
	}
}

func assertDialStatus(t *testing.T, base, origin string, cookie *http.Cookie, status int) {
	t.Helper()
	conn, resp, err := dialEvents(base, origin, cookie)
	if conn != nil {
		conn.Close(websocket.StatusNormalClosure, "")
	}
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	got := 0
	if resp != nil {
		got = resp.StatusCode
	}
	if err == nil || got != status {
		t.Fatalf("dial status %d want %d: %v", got, status, err)
	}
}

func openEvents(t *testing.T, base string, cookie *http.Cookie) *websocket.Conn {
	t.Helper()
	page, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	conn, resp, err := dialEvents(base, page.Scheme+"://"+page.Host, cookie)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		t.Fatal(err)
	}
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	t.Cleanup(func() { conn.Close(websocket.StatusNormalClosure, "") })
	msg, ok := readSocket(t, conn, 5*time.Second)
	if !ok || msg != `{"ready":true}` {
		t.Fatalf("socket ready: %s", msg)
	}
	return conn
}

func dialEvents(base, origin string, cookie *http.Cookie) (*websocket.Conn, *http.Response, error) {
	return websocket.Dial(context.Background(), eventsURL(base), &websocket.DialOptions{
		HTTPHeader: socketHeader(cookie, origin),
	})
}

func socketHeader(cookie *http.Cookie, origin string) http.Header {
	header := http.Header{}
	header.Set("Origin", origin)
	if cookie != nil {
		header.Set("Cookie", cookie.Name+"="+cookie.Value)
	}
	return header
}

func eventsURL(httpBase string) string {
	return "ws" + strings.TrimPrefix(httpBase, "http") + "/events"
}

func readTableEvent(t *testing.T, conn *websocket.Conn, wait time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(wait)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			t.Fatal("socket had no table message")
		}
		payload, ok := readSocket(t, conn, remain)
		if !ok {
			t.Fatal("socket had no table message")
		}
		if strings.Contains(payload, `"yourHand"`) {
			return payload
		}
	}
}

func readSocket(t *testing.T, conn *websocket.Conn, wait time.Duration) (string, bool) {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		got <- string(data)
	}()
	select {
	case msg := <-got:
		return msg, true
	case <-time.After(wait):
		return "", false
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

func getStatus(t *testing.T, client *http.Client, rawURL string, cookie *http.Cookie) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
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

func assertLoginRedirect(t *testing.T, res *http.Response) {
	t.Helper()
	body := readBody(t, res)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/login" {
		t.Fatalf("login redirect %d %s %s", res.StatusCode, res.Header.Get("Location"), body)
	}
	if strings.Contains(body, "ada") || strings.Contains(body, "Throw this hand away") || strings.Contains(body, "Lifetime") {
		t.Fatalf("logged-out body leaked: %s", body)
	}
}

func handCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM hands`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func playerIDByName(t *testing.T, db *sql.DB, username string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM players WHERE username = ?`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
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

func TestOtherGamesHideTheOtherHand(t *testing.T) {
	for _, key := range []string{game.KeyFiveCrowns, game.KeyPhase10} {
		t.Run(key, func(t *testing.T) {
			ts, db := newTestServer(t)
			client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			}}
			ada := signup(t, client, ts.URL, "ada", "password1")
			bea := signup(t, client, ts.URL, "bea", "password2")
			lobby := get(t, client, ts.URL+"/", ada)
			if !strings.Contains(lobby, "Five Crowns") || !strings.Contains(lobby, "Phase 10") || !strings.Contains(lobby, "House Rummy") {
				t.Fatal("lobby did not list the three games")
			}
			startSeated(t, client, db, ts.URL, ada, bea, "ada", key)
			readyUp(t, client, ts.URL, ada, bea)
			_, raw, ok, err := store.LoadLive(db)
			if err != nil || !ok {
				t.Fatal(err)
			}
			liveKey, _, err := store.LiveGame(db)
			if err != nil || liveKey != key {
				t.Fatalf("live game %s", liveKey)
			}
			adaPage := get(t, client, ts.URL+"/", ada)
			beaPage := get(t, client, ts.URL+"/", bea)
			var own, other, stock []string
			turn := 1
			if key == game.KeyFiveCrowns {
				var snap fivecrowns.Snapshot
				if err := json.Unmarshal([]byte(raw), &snap); err != nil {
					t.Fatal(err)
				}
				if snap.Turn != 1 {
					t.Fatal("the dealer led")
				}
				turn = snap.Turn
				own, other, stock = idsOf(snap.Hands[0]), idsOf(snap.Hands[1]), idsOf(snap.Stock)
			} else {
				var snap phase10.Snapshot
				if err := json.Unmarshal([]byte(raw), &snap); err != nil {
					t.Fatal(err)
				}
				if snap.Turn != 1 && !(snap.SkipLock != nil && snap.Turn == 0) {
					t.Fatal("the dealer led without an opening skip")
				}
				turn = snap.Turn
				own, other, stock = phaseIDs(snap.Hands[0]), phaseIDs(snap.Hands[1]), phaseIDs(snap.Stock)
			}
			leader := bea
			if turn == 0 {
				leader = ada
			}
			assertIDsHidden(t, adaPage, append(append([]string{}, other...), stock...))
			assertIDsHidden(t, beaPage, append(append([]string{}, own...), stock...))
			if len(own) == 0 || !strings.Contains(adaPage, `data-id="`+own[0]+`"`) {
				t.Fatal("ada's page hid her own card")
			}
			if turn == 1 && strings.Contains(adaPage, `data-id="`+own[0]+`"`) && strings.Contains(beaPage, `data-id="`+own[0]+`"`) {
				t.Fatal("bea's page showed ada's card")
			}
			res := post(t, client, ts.URL+"/draw", leader, url.Values{"from": {"stock"}})
			if res.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("house rummy draw status %d", res.StatusCode)
			}
			res.Body.Close()
			res = post(t, client, ts.URL+"/play/draw", leader, url.Values{"from": {"stock"}})
			if res.StatusCode != http.StatusSeeOther {
				t.Fatalf("draw status %d %s", res.StatusCode, readBody(t, res))
			}
			res.Body.Close()
			if netFor(t, db, "ada") != 0 || netFor(t, db, "bea") != 0 {
				t.Fatal("the other game changed a house rummy total")
			}
		})
	}
}

func startSeated(t *testing.T, client *http.Client, db *sql.DB, base string, host, guest *http.Cookie, dealerName, gameKey string) {
	t.Helper()
	res := post(t, client, base+"/table/start", host, url.Values{"game": {gameKey}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("start %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	res = post(t, client, base+"/table/join", guest, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("join %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
	dealerID := playerIDByName(t, db, dealerName)
	res = post(t, client, base+"/table/dealer", host, url.Values{"dealer": {strconv.FormatInt(dealerID, 10)}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("dealer %d %s", res.StatusCode, readBody(t, res))
	}
	res.Body.Close()
}

func idsOf(cards []fivecrowns.Card) []string {
	out := make([]string, len(cards))
	for i, card := range cards {
		out[i] = card.ID()
	}
	return out
}

func phaseIDs(cards []phase10.Card) []string {
	out := make([]string, len(cards))
	for i, card := range cards {
		out[i] = card.ID()
	}
	return out
}

func assertIDsHidden(t *testing.T, body string, ids []string) {
	t.Helper()
	for _, id := range ids {
		if strings.Contains(body, `data-id="`+id+`"`) {
			t.Fatalf("secret card %s leaked", id)
		}
	}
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
