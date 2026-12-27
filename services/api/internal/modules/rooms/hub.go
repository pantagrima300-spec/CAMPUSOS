package rooms

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type Event struct {
	Seq      int64           `json:"seq"`
	Type     string          `json:"type"`
	Payload  json.RawMessage `json:"payload,omitempty"`
	At       time.Time       `json:"at"`
	SenderID string          `json:"-"`
}

const (
	sendBuffer     = 64
	maxConnsInRoom = 5
	ticketTTL      = 30 * time.Second
)

type conn struct {
	userID  string
	roomID  string
	out     chan []byte
	blocked map[string]bool
	close   func(code websocket.StatusCode, reason string)
}

type Hub struct {
	mu      sync.Mutex
	rooms   map[string]map[*conn]struct{}
	locks   map[string]*sync.Mutex
	tickets map[string]ticket
	now     func() time.Time
}

type ticket struct {
	userID, roomID string
	expires        time.Time
}

func NewHub() *Hub {
	return &Hub{rooms: map[string]map[*conn]struct{}{}, locks: map[string]*sync.Mutex{}, tickets: map[string]ticket{}, now: time.Now}
}

func (h *Hub) Serialise(roomID string, fn func() (*Event, error)) error {
	h.mu.Lock()
	l, ok := h.locks[roomID]
	if !ok {
		l = &sync.Mutex{}
		h.locks[roomID] = l
	}
	h.mu.Unlock()
	l.Lock()
	defer l.Unlock()
	ev, err := fn()
	if err != nil {
		return err
	}
	if ev != nil {
		h.broadcast(roomID, *ev)
	}
	return nil
}

func (h *Hub) broadcast(roomID string, ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	for c := range h.rooms[roomID] {
		if ev.SenderID != "" && c.blocked[ev.SenderID] {
			continue
		}
		select {
		case c.out <- raw:
		default:

			go c.close(websocket.StatusPolicyViolation, "slow consumer")
		}
	}
}

func (h *Hub) Online(roomID string) map[string]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]bool{}
	for c := range h.rooms[roomID] {
		out[c.userID] = true
	}
	return out
}

func (h *Hub) add(c *conn) bool {
	h.mu.Lock()
	n := 0
	for x := range h.rooms[c.roomID] {
		if x.userID == c.userID {
			n++
		}
	}
	if n >= maxConnsInRoom {
		h.mu.Unlock()
		return false
	}
	if h.rooms[c.roomID] == nil {
		h.rooms[c.roomID] = map[*conn]struct{}{}
	}
	h.rooms[c.roomID][c] = struct{}{}
	h.mu.Unlock()
	return true
}

func (h *Hub) remove(c *conn) {
	h.mu.Lock()
	delete(h.rooms[c.roomID], c)
	if len(h.rooms[c.roomID]) == 0 {
		delete(h.rooms, c.roomID)
	}
	h.mu.Unlock()
}

func (h *Hub) Kick(roomID, userID, reason string) {
	h.mu.Lock()
	var victims []*conn
	for c := range h.rooms[roomID] {
		if c.userID == userID {
			victims = append(victims, c)
		}
	}
	h.mu.Unlock()
	for _, c := range victims {
		c.close(websocket.StatusPolicyViolation, reason)
	}
}

func (h *Hub) SetBlocked(userID, blockedID string, blocked bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.rooms {
		for c := range set {
			if c.userID == userID {
				if blocked {
					c.blocked[blockedID] = true
				} else {
					delete(c.blocked, blockedID)
				}
			}
		}
	}
}

func (h *Hub) IssueTicket(userID, roomID string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	t := base64.RawURLEncoding.EncodeToString(b)
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	for k, v := range h.tickets {
		if now.After(v.expires) {
			delete(h.tickets, k)
		}
	}
	h.tickets[t] = ticket{userID: userID, roomID: roomID, expires: now.Add(ticketTTL)}
	return t
}

func (h *Hub) RedeemTicket(t, roomID string) (userID string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	tk, found := h.tickets[t]
	if !found {
		return "", false
	}
	delete(h.tickets, t)
	if h.now().After(tk.expires) || tk.roomID != roomID {
		return "", false
	}
	return tk.userID, true
}

func (c *conn) pump(ctx context.Context, ws *websocket.Conn) {
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-c.out:
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Write(wctx, websocket.MessageText, m)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (h *Hub) presence(roomID string) {
	h.broadcast(roomID, Event{Type: "presence.changed", At: h.now().UTC()})
}

func writeJSON(ctx context.Context, ws *websocket.Conn, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return ws.Write(wctx, websocket.MessageText, raw)
}
