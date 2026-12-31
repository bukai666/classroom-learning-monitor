package discuss

import "sync"

type Hub struct {
	mu    sync.RWMutex
	rooms map[int64]map[chan []byte]struct{}
}

func NewHub() *Hub {
	return &Hub{rooms: map[int64]map[chan []byte]struct{}{}}
}

func (h *Hub) Join(sessionID int64) chan []byte {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[sessionID] == nil {
		h.rooms[sessionID] = map[chan []byte]struct{}{}
	}
	h.rooms[sessionID][ch] = struct{}{}
	return ch
}

func (h *Hub) Leave(sessionID int64, ch chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room, ok := h.rooms[sessionID]; ok {
		delete(room, ch)
		if len(room) == 0 {
			delete(h.rooms, sessionID)
		}
	}
	close(ch)
}

func (h *Hub) Publish(sessionID int64, payload []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.rooms[sessionID] {
		select {
		case ch <- payload:
		default:
		}
	}
}
