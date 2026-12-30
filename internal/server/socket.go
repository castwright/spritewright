package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/castwright/spritewright/internal/wire"
	"github.com/coder/websocket"
)

// clientQueue is how many commands wait for one overlay page before it's
// cut off. A page that can't keep up reconnects and starts from a snapshot,
// which beats drawing a backlog.
const clientQueue = 256

// Hub pushes commands to every connected overlay page over /ws.
type Hub struct {
	Build string // set before serving; see wire.Command

	snapshot func() []wire.Avatar

	mu      sync.Mutex
	clients map[*client]struct{}
}

type client struct {
	out  chan []byte
	gone chan struct{}
	once sync.Once
}

func (c *client) kick() { c.once.Do(func() { close(c.gone) }) }

// NewHub returns a hub. snapshot returns the live avatars for a page that
// has just connected; nil means none.
func NewHub(snapshot func() []wire.Avatar) *Hub {
	if snapshot == nil {
		snapshot = func() []wire.Avatar { return nil }
	}
	return &Hub{snapshot: snapshot, clients: map[*client]struct{}{}}
}

// Broadcast sends cmd to every page. It never blocks: a page whose queue is
// full is disconnected.
func (h *Hub) Broadcast(cmd wire.Command) {
	b, err := json.Marshal(cmd)
	if err != nil {
		return // only for a Command that can't be JSON: a bug, and not one to crash a stream over
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.out <- b:
		default:
			c.kick()
			delete(h.clients, c)
		}
	}
}

// Clients is how many pages are connected.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// ServeHTTP is GET /ws. The default origin check refuses pages from other
// sites; OBS's browser source and the overlay itself are same-origin.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()

	c := &client{out: make(chan []byte, clientQueue), gone: make(chan struct{})}
	// Register and take the snapshot under one lock, so no broadcast lands
	// between them: the page sees the snapshot, then every change after it.
	h.mu.Lock()
	snap, _ := json.Marshal(wire.Command{Type: wire.TypeSnapshot, Avatars: h.snapshot(), Build: h.Build})
	c.out <- snap
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()

	// The page never sends anything that matters; reading notices it going.
	ctx := conn.CloseRead(r.Context())
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.gone:
			conn.Close(websocket.StatusPolicyViolation, "too slow; reconnect for a snapshot")
			return
		case b := <-c.out:
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
