package websocket

import (
    "encoding/json"
    "log"
    "net/http"
    "sync"
    "time"

    "github.com/gorilla/websocket"
)

const (
    // Time allowed to write a message to the peer.
    writeWait = 10 * time.Second

    // Time allowed to read the next pong message from the peer.
    pongWait = 60 * time.Second

    // Send pings to peer with this period. Must be less than pongWait.
    pingPeriod = (pongWait * 9) / 10

    // Maximum message size allowed from peer.
    maxMessageSize = 1024
)

var upgrader = websocket.Upgrader{
    ReadBufferSize:  1024,
    WriteBufferSize: 1024,
    CheckOrigin: func(r *http.Request) bool {
        origin := r.Header.Get("Origin")
        return origin == "" || origin == "http://localhost:3000" || origin == "http://127.0.0.1:3000"
    },
}

// Client represents a connected dashboard client.
type Client struct {
    hub  *Hub
    conn *websocket.Conn
    send chan []byte
}

func (c *Client) readPump() {
    defer func() {
        c.hub.unregister <- c
        c.conn.Close()
    }()
    c.conn.SetReadLimit(maxMessageSize)
    _ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
    c.conn.SetPongHandler(func(string) error {
        _ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
        return nil
    })
    for {
        _, _, err := c.conn.ReadMessage()
        if err != nil {
            break
        }
    }
}

func (c *Client) writePump() {
    ticker := time.NewTicker(pingPeriod)
    defer func() {
        ticker.Stop()
        c.conn.Close()
    }()
    for {
        select {
        case message, ok := <-c.send:
            _ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
            if !ok {
                _ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
                return
            }
            if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
                return
            }
        case <-ticker.C:
            _ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
            if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
                return
            }
        case <-c.hub.done:
            return
        }
    }
}

// Hub manages connected dashboard clients.
type Hub struct {
    mu         sync.RWMutex
    clients    map[*Client]bool
    broadcast  chan []byte
    register   chan *Client
    unregister chan *Client
    done       chan struct{}
}

func NewHub() *Hub {
    h := &Hub{
        clients:    make(map[*Client]bool),
        broadcast:  make(chan []byte, 256),
        register:   make(chan *Client, 256),
        unregister: make(chan *Client, 256),
        done:       make(chan struct{}),
    }
    go h.run()
    return h
}

func (h *Hub) run() {
    for {
        select {
        case <-h.done:
            return
        case client := <-h.register:
            h.mu.Lock()
            h.clients[client] = true
            h.mu.Unlock()
        case client := <-h.unregister:
            h.mu.Lock()
            if _, ok := h.clients[client]; ok {
                delete(h.clients, client)
                close(client.send)
            }
            h.mu.Unlock()
        case message := <-h.broadcast:
            h.mu.RLock()
            for client := range h.clients {
                select {
                case client.send <- message:
                default:
                    // Buffer is full. Close client.
                    go func(c *Client) {
                        select {
                        case h.unregister <- c:
                        case <-h.done:
                        }
					}(client)
                }
            }
            h.mu.RUnlock()
        }
    }
}

func (h *Hub) Handler() http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        conn, err := upgrader.Upgrade(w, r, nil)
        if err != nil {
            log.Printf("websocket upgrade error: %v", err)
            return
        }

        client := &Client{
            hub:  h,
            conn: conn,
            send: make(chan []byte, 256),
        }

        select {
        case h.register <- client:
        case <-h.done:
            conn.Close()
            return
        }

        go client.writePump()
        go client.readPump()
    })
}

func (h *Hub) Broadcast(payload any) {
    data, err := json.Marshal(payload)
    if err != nil {
        log.Printf("websocket marshal error: %v", err)
        return
    }
    select {
    case h.broadcast <- data:
    case <-h.done:
    default:
        // Broadcast channel full, drop message
    }
}

func (h *Hub) Close() {
    close(h.done)
    h.mu.Lock()
    defer h.mu.Unlock()
    for client := range h.clients {
        client.conn.Close()
        delete(h.clients, client)
    }
}

