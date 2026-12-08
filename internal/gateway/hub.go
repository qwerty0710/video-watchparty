package gateway

import "sync"

// hub is a bounded, single-gateway delivery adapter. Authority remains in core.
type hub struct {
	mu    sync.RWMutex
	rooms map[string]map[chan []byte]struct{}
}

func newHub() *hub { return &hub{rooms: map[string]map[chan []byte]struct{}{}} }
func (h *hub) subscribe(room string) (chan []byte, func()) {
	ch := make(chan []byte, 32)
	h.mu.Lock()
	if h.rooms[room] == nil {
		h.rooms[room] = map[chan []byte]struct{}{}
	}
	h.rooms[room][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.rooms[room], ch)
		if len(h.rooms[room]) == 0 {
			delete(h.rooms, room)
		}
		h.mu.Unlock()
	}
}
func (h *hub) publish(room string, body []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.rooms[room] {
		select {
		case ch <- body:
		default:
		}
	}
}
