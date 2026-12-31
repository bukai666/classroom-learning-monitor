// Package notify 维护学生端的全局通知 WebSocket 连接，
// 供"下课提醒"等站内消息按用户推送。
package notify

import "sync"

type Hub struct {
	mu    sync.RWMutex
	conns map[int64]map[chan []byte]struct{}
}

func NewHub() *Hub {
	return &Hub{conns: map[int64]map[chan []byte]struct{}{}}
}

func (h *Hub) Join(userID int64) chan []byte {
	ch := make(chan []byte, 8)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[userID] == nil {
		h.conns[userID] = map[chan []byte]struct{}{}
	}
	h.conns[userID][ch] = struct{}{}
	return ch
}

func (h *Hub) Leave(userID int64, ch chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.conns[userID]; ok {
		delete(set, ch)
		if len(set) == 0 {
			delete(h.conns, userID)
		}
	}
	close(ch)
}

// Send 向单个用户的所有连接推送。
func (h *Hub) Send(userID int64, payload []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.conns[userID] {
		select {
		case ch <- payload:
		default:
		}
	}
}

// SendMany 向一组用户推送（去重由调用方保证亦可）。
func (h *Hub) SendMany(userIDs []int64, payload []byte) {
	seen := map[int64]struct{}{}
	for _, id := range userIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		h.Send(id, payload)
	}
}
