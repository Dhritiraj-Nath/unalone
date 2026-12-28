package chat

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/gorilla/websocket"
)

const (
	defaultSendBufferSize = 64
	defaultWriteTimeout   = 10 * time.Second
	defaultPongWait       = 60 * time.Second
	defaultPingPeriod     = 54 * time.Second
	defaultMaxMessageSize = 8192
)

// RoomChannel returns the transient Redis Pub/Sub channel name for a meetup room.
func RoomChannel(meetupID string) string {
	return "meetup:" + meetupID
}

// Client represents a single subscribed WebSocket (or in-memory test) listener in a meetup room.
type Client struct {
	MeetupID string
	UserID   string

	conn      *websocket.Conn
	send      chan []byte
	closeOnce sync.Once
	closed    bool
	mu        sync.Mutex
}

func newClient(meetupID, userID string, conn *websocket.Conn, bufferSize int) *Client {
	if bufferSize <= 0 {
		bufferSize = defaultSendBufferSize
	}
	return &Client{
		MeetupID: meetupID,
		UserID:   userID,
		conn:     conn,
		send:     make(chan []byte, bufferSize),
	}
}

// Messages exposes the outbound message channel for tests and write pumps.
func (c *Client) Messages() <-chan []byte {
	return c.send
}

// enqueue delivers payload without blocking the room broadcast loop.
func (c *Client) enqueue(payload []byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- payload:
		return true
	default:
		// Drop rather than stall the room; clients recover missed messages via GET /messages.
		return false
	}
}

func (c *Client) close() {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		close(c.send)
		conn := c.conn
		c.mu.Unlock()

		if conn != nil {
			_ = conn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseGoingAway, "disconnected"),
				time.Now().Add(time.Second),
			)
			_ = conn.Close()
		}
	})
}

// WritePump forwards queued outbound events and periodic keep-alive pings to the WebSocket.
func (c *Client) WritePump(writeTimeout, pingPeriod time.Duration) {
	if c.conn == nil {
		return
	}
	if writeTimeout <= 0 {
		writeTimeout = defaultWriteTimeout
	}
	if pingPeriod <= 0 {
		pingPeriod = defaultPingPeriod
	}

	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// ReadPump reads inbound WebSocket frames until disconnect and calls onMessage for each text frame.
// Disconnecting a client (including the meetup creator) NEVER closes the meetup.
func (c *Client) ReadPump(hub *Hub, onMessage func([]byte), maxMessageSize int64, pongWait time.Duration) {
	if c.conn == nil {
		return
	}
	if maxMessageSize <= 0 {
		maxMessageSize = defaultMaxMessageSize
	}
	if pongWait <= 0 {
		pongWait = defaultPongWait
	}

	defer func() {
		if hub != nil {
			hub.Unsubscribe(c)
		}
		c.close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		msgType, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		if msgType == websocket.TextMessage && onMessage != nil {
			onMessage(data)
		}
	}
}

// Hub manages WebSocket room subscriptions keyed by meetup_id.
// It is safe for concurrent use and only handles transient real-time distribution.
type Hub struct {
	mu        sync.RWMutex
	rooms     map[string]map[*Client]struct{}
	closed    bool
	publisher domain.EventPublisher
	logger    *slog.Logger
}

// NewHub constructs a Hub with an optional transient EventPublisher (e.g., Redis Pub/Sub).
func NewHub(publisher domain.EventPublisher) *Hub {
	return &Hub{
		rooms:     make(map[string]map[*Client]struct{}),
		publisher: publisher,
		logger:    slog.Default(),
	}
}

// SetLogger overrides the logger used for non-sensitive operational diagnostics.
func (h *Hub) SetLogger(logger *slog.Logger) {
	if logger == nil {
		return
	}
	h.mu.Lock()
	h.logger = logger
	h.mu.Unlock()
}

// Subscribe adds a new client to the meetup room. Returns nil if the hub is already closed.
func (h *Hub) Subscribe(meetupID, userID string, conn *websocket.Conn) *Client {
	client := newClient(meetupID, userID, conn, defaultSendBufferSize)

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		client.close()
		return nil
	}
	room, ok := h.rooms[meetupID]
	if !ok {
		room = make(map[*Client]struct{})
		h.rooms[meetupID] = room
	}
	room[client] = struct{}{}
	return client
}

// Unsubscribe removes a client from its meetup room and closes its outbound channel.
// It never modifies or closes the underlying meetup.
func (h *Hub) Unsubscribe(client *Client) {
	if client == nil {
		return
	}

	h.mu.Lock()
	if room, ok := h.rooms[client.MeetupID]; ok {
		delete(room, client)
		if len(room) == 0 {
			delete(h.rooms, client.MeetupID)
		}
	}
	h.mu.Unlock()

	client.close()
}

// ClientCount returns the number of active subscribers in a meetup room.
func (h *Hub) ClientCount(meetupID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[meetupID])
}

// Broadcast delivers an event transiently to all locally subscribed clients in event.MeetupID.
func (h *Hub) Broadcast(event domain.Event) (int, error) {
	return h.BroadcastFiltered(event, nil)
}

// BroadcastFiltered delivers an event to subscribed clients in event.MeetupID
// for whom shouldDeliver returns true (or all clients if shouldDeliver is nil).
func (h *Hub) BroadcastFiltered(event domain.Event, shouldDeliver func(userID string) bool) (int, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return 0, err
	}

	h.mu.RLock()
	room := h.rooms[event.MeetupID]
	if len(room) == 0 {
		h.mu.RUnlock()
		return 0, nil
	}
	clients := make([]*Client, 0, len(room))
	for client := range room {
		clients = append(clients, client)
	}
	logger := h.logger
	h.mu.RUnlock()

	delivered := 0
	for _, client := range clients {
		if shouldDeliver != nil && !shouldDeliver(client.UserID) {
			continue
		}
		if client.enqueue(payload) {
			delivered++
		} else if logger != nil {
			logger.Warn("dropped websocket event for slow or closed client",
				"meetup_id", event.MeetupID,
				"event_type", event.Type,
			)
		}
	}
	return delivered, nil
}

// Publish emits an event via the hub's configured transient EventPublisher, if any.
func (h *Hub) Publish(ctx context.Context, event domain.Event) error {
	h.mu.RLock()
	pub := h.publisher
	h.mu.RUnlock()
	if pub == nil {
		return nil
	}
	return pub.Publish(ctx, RoomChannel(event.MeetupID), event)
}

// BroadcastAndPublish fans out locally and publishes transiently via EventPublisher.
func (h *Hub) BroadcastAndPublish(ctx context.Context, event domain.Event) error {
	if _, err := h.Broadcast(event); err != nil {
		return err
	}
	return h.Publish(ctx, event)
}

// Close gracefully disconnects all subscribed clients and prevents new subscriptions.
// Safe to call multiple times.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	var toClose []*Client
	for meetupID, room := range h.rooms {
		for client := range room {
			toClose = append(toClose, client)
		}
		delete(h.rooms, meetupID)
	}
	h.mu.Unlock()

	for _, client := range toClose {
		client.close()
	}
}
