package server

// hub fans a public view out to the browsers that are listening.
// Each player receives only the view built for that player.
type hub struct {
	addCh    chan subscription
	removeCh chan chan []byte
	sendCh   chan delivery
	allCh    chan []byte
}

type subscription struct {
	playerID int64
	ch       chan []byte
}

type delivery struct {
	playerID int64
	payload  []byte
}

func newHub() *hub {
	h := &hub{
		addCh:    make(chan subscription),
		removeCh: make(chan chan []byte),
		sendCh:   make(chan delivery),
		allCh:    make(chan []byte),
	}
	go h.loop()
	return h
}

func (h *hub) add(playerID int64) chan []byte {
	ch := make(chan []byte, 4)
	h.addCh <- subscription{playerID: playerID, ch: ch}
	return ch
}

func (h *hub) remove(ch chan []byte) {
	h.removeCh <- ch
}

func (h *hub) send(playerID int64, payload []byte) {
	h.sendCh <- delivery{playerID: playerID, payload: payload}
}

func (h *hub) sendAll(payload []byte) {
	h.allCh <- payload
}

func (h *hub) loop() {
	subs := map[chan []byte]int64{}
	for {
		select {
		case sub := <-h.addCh:
			subs[sub.ch] = sub.playerID
		case ch := <-h.removeCh:
			delete(subs, ch)
		case msg := <-h.sendCh:
			deliver(subs, msg.playerID, msg.payload, false)
		case payload := <-h.allCh:
			deliver(subs, 0, payload, true)
		}
	}
}

func deliver(subs map[chan []byte]int64, playerID int64, payload []byte, all bool) {
	for ch, id := range subs {
		if !all && id != playerID {
			continue
		}
		select {
		case ch <- payload:
		default:
		}
	}
}
