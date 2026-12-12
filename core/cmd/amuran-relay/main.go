package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"amuran-monitor/pkg/protocol"
	"amuran-monitor/pkg/ws"
)

type clientConn struct {
	id   string
	role string // "agent" | "master"
	room string
	conn *ws.Conn
}

type hub struct {
	mu    sync.RWMutex
	rooms map[string]*roomState
}

type roomState struct {
	agents  map[string]*clientConn
	masters map[string]*clientConn
}

func newHub() *hub {
	return &hub{rooms: make(map[string]*roomState)}
}

func (h *hub) getRoom(room string) *roomState {
	rs, ok := h.rooms[room]
	if !ok {
		rs = &roomState{
			agents:  make(map[string]*clientConn),
			masters: make(map[string]*clientConn),
		}
		h.rooms[room] = rs
	}
	return rs
}

func (h *hub) add(c *clientConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rs := h.getRoom(c.room)
	if c.role == "agent" {
		if old, ok := rs.agents[c.id]; ok {
			_ = old.conn.Close()
		}
		rs.agents[c.id] = c
	} else {
		if old, ok := rs.masters[c.id]; ok {
			_ = old.conn.Close()
		}
		rs.masters[c.id] = c
	}
}

func (h *hub) remove(c *clientConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rs, ok := h.rooms[c.room]
	if !ok {
		return
	}
	if c.role == "agent" {
		if cur, ok := rs.agents[c.id]; ok && cur == c {
			delete(rs.agents, c.id)
			msg, _ := protocol.MakeEnvelope("agent_offline", c.id, "", c.room, map[string]string{"id": c.id})
			for _, m := range rs.masters {
				_ = m.conn.WriteText(msg)
			}
		}
	} else {
		if cur, ok := rs.masters[c.id]; ok && cur == c {
			delete(rs.masters, c.id)
		}
	}
}

func (h *hub) route(sender *clientConn, raw []byte) {
	var env protocol.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return
	}
	h.mu.RLock()
	rs, ok := h.rooms[sender.room]
	if !ok {
		h.mu.RUnlock()
		return
	}
	var targets []*clientConn
	if sender.role == "agent" {
		if env.To != "" {
			if m, ok := rs.masters[env.To]; ok {
				targets = append(targets, m)
			}
		} else {
			for _, m := range rs.masters {
				targets = append(targets, m)
			}
		}
	} else {
		if env.To != "" && env.To != "*" {
			if a, ok := rs.agents[env.To]; ok {
				targets = append(targets, a)
			}
		} else {
			for _, a := range rs.agents {
				targets = append(targets, a)
			}
		}
	}
	h.mu.RUnlock()

	for _, t := range targets {
		_ = t.conn.WriteText(raw)
	}
}

func main() {
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(48 << 20)
	listen := flag.String("listen", ":8443", "Relay listen address")
	token := flag.String("token", "", "Optional shared access token for relay rooms")
	flag.Parse()

	h := newHub()
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		h.mu.RLock()
		defer h.mu.RUnlock()
		rooms, agents, masters := 0, 0, 0
		for _, rs := range h.rooms {
			rooms++
			agents += len(rs.agents)
			masters += len(rs.masters)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"ok":      true,
			"product": "AMURAN Monitor Relay",
			"rooms":   rooms,
			"agents":  agents,
			"masters": masters,
			"time":    time.Now().UTC().Format(time.RFC3339),
		})
	})

	handleWS := func(role string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if *token != "" && r.URL.Query().Get("token") != *token {
				http.Error(w, "unauthorized relay token", http.StatusUnauthorized)
				return
			}
			room := r.URL.Query().Get("room")
			id := r.URL.Query().Get("id")
			if room == "" {
				room = "default"
			}
			if id == "" {
				id = role + "-" + time.Now().Format("150405.000")
			}
			conn, err := ws.Upgrade(w, r)
			if err != nil {
				log.Printf("[relay] upgrade failed: %v", err)
				return
			}
			c := &clientConn{id: id, role: role, room: room, conn: conn}
			h.add(c)
			log.Printf("[relay] %s connected: id=%s room=%s", role, id, room)

			if role == "master" {
				req, _ := protocol.MakeEnvelope("announce_request", id, "*", room, nil)
				h.route(c, req)
			}

			done := make(chan struct{})
			go func() {
				ticker := time.NewTicker(10 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-done:
						return
					case <-ticker.C:
						if err := conn.WritePing(); err != nil {
							_ = conn.Close()
							return
						}
					}
				}
			}()

			defer func() {
				close(done)
				h.remove(c)
				_ = conn.Close()
				log.Printf("[relay] %s disconnected: id=%s room=%s", role, id, room)
			}()

			for {
				_ = conn.SetReadDeadline(time.Now().Add(35 * time.Second))
				_, msg, err := conn.ReadMessage()
				if err != nil {
					return
				}
				h.route(c, msg)
			}
		}
	}

	mux.HandleFunc("/ws/agent", handleWS("agent"))
	mux.HandleFunc("/ws/master", handleWS("master"))

	log.Printf("[amuran-relay] listening on %s (Developer: BK)", *listen)
	if err := http.ListenAndServe(*listen, mux); err != nil {
		log.Fatal(err)
	}
}
