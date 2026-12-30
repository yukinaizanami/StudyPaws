package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

type wsClient struct {
	conn     net.Conn
	br       *bufio.Reader
	mu       sync.Mutex
	room     string
	name     string
	email    string
	avatar   string
	status   string
	minutes  int
	closed   bool
	joinedAt int64
}

func (c *wsClient) writeFrame(opcode byte, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return io.ErrClosedPipe
	}
	header := []byte{0x80 | opcode}
	l := len(payload)
	if l < 126 {
		header = append(header, byte(l))
	} else if l <= 65535 {
		header = append(header, 126, byte(l>>8), byte(l))
	} else {
		header = append(header, 127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(l))
		header = append(header, b[:]...)
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	if l > 0 {
		if _, err := c.conn.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func (c *wsClient) sendJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.writeFrame(0x1, b)
}

func (c *wsClient) readFrame() (byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
		return 0, nil, err
	}
	opcode := hdr[0] & 0x0F
	masked := (hdr[1] & 0x80) != 0
	length := uint64(hdr[1] & 0x7F)
	if length == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	} else if length == 127 {
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	// Safety cap: 2 MB max per frame
	if length > 2*1024*1024 {
		return 0, nil, fmt.Errorf("frame too large: %d", length)
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return 0, nil, err
		}
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return opcode, payload, nil
}

func (c *wsClient) close() {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		_ = c.conn.Close()
	}
	c.mu.Unlock()
}

type roomHistory struct {
	messages  []map[string]any
	materials []map[string]any
}

type relayHub struct {
	mu      sync.Mutex
	clients map[*wsClient]bool
	rooms   map[string]*roomHistory
	srv     *http.Server
	ln      net.Listener
	running bool
	port    int
}

func newRelayHub() *relayHub {
	return &relayHub{
		clients: make(map[*wsClient]bool),
		rooms:   make(map[string]*roomHistory),
	}
}

func (h *relayHub) getRoomLocked(code string) *roomHistory {
	r, ok := h.rooms[code]
	if !ok {
		r = &roomHistory{
			messages:  []map[string]any{},
			materials: []map[string]any{},
		}
		h.rooms[code] = r
	}
	return r
}

func (h *relayHub) roomMembersLocked(code string) []map[string]any {
	out := []map[string]any{}
	for c := range h.clients {
		if c.room == code {
			out = append(out, map[string]any{
				"name":    c.name,
				"email":   c.email,
				"emoji":   c.avatar,
				"status":  c.status,
				"min":     c.minutes,
				"online":  true,
			})
		}
	}
	return out
}

func (h *relayHub) broadcastRoom(code string, msg map[string]any, exclude *wsClient) {
	h.mu.Lock()
	targets := []*wsClient{}
	for c := range h.clients {
		if c.room == code && c != exclude {
			targets = append(targets, c)
		}
	}
	h.mu.Unlock()
	for _, c := range targets {
		if err := c.sendJSON(msg); err != nil {
			h.removeClient(c)
		}
	}
}

func (h *relayHub) broadcastPresence(code string) {
	if code == "" {
		return
	}
	h.mu.Lock()
	members := h.roomMembersLocked(code)
	h.mu.Unlock()
	h.broadcastRoom(code, map[string]any{
		"type":    "presence",
		"room":    code,
		"members": members,
	}, nil)
}

func (h *relayHub) removeClient(c *wsClient) {
	h.mu.Lock()
	if !h.clients[c] {
		h.mu.Unlock()
		return
	}
	delete(h.clients, c)
	room := c.room
	h.mu.Unlock()
	c.close()
	if room != "" {
		h.broadcastPresence(room)
	}
}

func (h *relayHub) handleWS(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "Expected WebSocket Upgrade", http.StatusUpgradeRequired)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "Missing Sec-WebSocket-Key", http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Hijacking not supported", http.StatusInternalServerError)
		return
	}
	conn, buf, err := hj.Hijack()
	if err != nil {
		return
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := conn.Write([]byte(resp)); err != nil {
		_ = conn.Close()
		return
	}

	client := &wsClient{
		conn:     conn,
		br:       buf.Reader,
		avatar:   "🎓",
		status:   "focus",
		joinedAt: time.Now().UnixMilli(),
	}
	h.mu.Lock()
	h.clients[client] = true
	h.mu.Unlock()
	defer h.removeClient(client)

	// Heartbeat ping goroutine to detect dead Wi-Fi / sleeping mobile sockets
	stopPing := make(chan struct{})
	defer close(stopPing)
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopPing:
				return
			case <-ticker.C:
				if err := client.writeFrame(0x9, []byte("sp")); err != nil {
					h.removeClient(client)
					return
				}
			}
		}
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(75 * time.Second))
		opcode, payload, err := client.readFrame()
		if err != nil {
			return
		}
		switch opcode {
		case 0x8: // close
			_ = client.writeFrame(0x8, nil)
			return
		case 0x9: // ping
			_ = client.writeFrame(0xA, payload)
		case 0xA: // pong — deadline refreshed at top of loop
		case 0x1: // text
			var msg map[string]any
			if err := json.Unmarshal(payload, &msg); err != nil {
				continue
			}
			mtype, _ := msg["type"].(string)
			switch mtype {
			case "ping":
				_ = client.sendJSON(map[string]any{"type": "pong", "ts": time.Now().UnixMilli()})

			case "join":
				roomCode, _ := msg["room"].(string)
				roomCode = strings.ToUpper(strings.TrimSpace(roomCode))
				if roomCode == "" {
					roomCode = "LOFI-305"
				}
				oldRoom := client.room
				name, _ := msg["name"].(string)
				email, _ := msg["email"].(string)
				avatar, _ := msg["avatar"].(string)
				status, _ := msg["status"].(string)
				minF, _ := msg["min"].(float64)
				name = strings.TrimSpace(name)
				if name == "" {
					name = "Scholar"
				}
				if len(name) > 28 {
					name = name[:28]
				}
				if avatar == "" {
					avatar = "🎓"
				}
				if status != "break" {
					status = "focus"
				}
				h.mu.Lock()
				client.room = roomCode
				client.name = name
				client.email = strings.TrimSpace(email)
				client.avatar = avatar
				client.status = status
				client.minutes = int(minF)
				hist := h.getRoomLocked(roomCode)
				msgsCopy := append([]map[string]any{}, hist.messages...)
				matsCopy := append([]map[string]any{}, hist.materials...)
				members := h.roomMembersLocked(roomCode)
				h.mu.Unlock()

				if oldRoom != "" && oldRoom != roomCode {
					h.broadcastPresence(oldRoom)
				}
				_ = client.sendJSON(map[string]any{
					"type":      "room_state",
					"room":      roomCode,
					"members":   members,
					"messages":  msgsCopy,
					"materials": matsCopy,
				})
				h.broadcastPresence(roomCode)

			case "presence":
				status, _ := msg["status"].(string)
				minF, _ := msg["min"].(float64)
				name, _ := msg["name"].(string)
				email, _ := msg["email"].(string)
				avatar, _ := msg["avatar"].(string)
				h.mu.Lock()
				if status == "break" || status == "focus" {
					client.status = status
				}
				if n := strings.TrimSpace(name); n != "" {
					client.name = n
				}
				if em := strings.TrimSpace(email); em != "" {
					client.email = em
				}
				if avatar != "" {
					client.avatar = avatar
				}
				client.minutes = int(minF)
				room := client.room
				h.mu.Unlock()
				h.broadcastPresence(room)

			case "typing":
				room := client.room
				if room == "" {
					continue
				}
				active, _ := msg["active"].(bool)
				h.broadcastRoom(room, map[string]any{
					"type":   "typing",
					"room":   room,
					"name":   client.name,
					"email":  client.email,
					"active": active,
				}, client)

			case "chat":
				room := client.room
				if room == "" {
					if rc, ok := msg["room"].(string); ok {
						room = strings.ToUpper(strings.TrimSpace(rc))
					}
				}
				text, _ := msg["text"].(string)
				text = strings.TrimSpace(text)
				if room == "" || text == "" {
					continue
				}
				if len(text) > 500 {
					text = text[:500]
				}
				id, _ := msg["id"].(string)
				if id == "" {
					id = fmt.Sprintf("srv-%d", time.Now().UnixNano())
				}
				msg["id"] = id
				msg["room"] = room
				msg["text"] = text
				msg["sender"] = client.name
				msg["email"] = client.email
				msg["me"] = false
				if _, ok := msg["reactions"]; !ok {
					msg["reactions"] = map[string]any{}
				}
				h.mu.Lock()
				hist := h.getRoomLocked(room)
				dup := false
				for _, em := range hist.messages {
					if em["id"] == id {
						dup = true
						break
					}
				}
				if !dup {
					hist.messages = append(hist.messages, msg)
					if len(hist.messages) > 120 {
						hist.messages = hist.messages[len(hist.messages)-120:]
					}
				}
				h.mu.Unlock()
				_ = client.sendJSON(map[string]any{"type": "ack", "id": id, "room": room, "kind": "chat"})
				if !dup {
					h.broadcastRoom(room, msg, client)
				}

			case "react":
				room := client.room
				msgID, _ := msg["msgId"].(string)
				emoji, _ := msg["emoji"].(string)
				if room == "" || msgID == "" || emoji == "" || len(emoji) > 16 {
					continue
				}
				var updatedReactions map[string]any
				h.mu.Lock()
				hist := h.getRoomLocked(room)
				for _, em := range hist.messages {
					if em["id"] == msgID {
						rm, ok := em["reactions"].(map[string]any)
						if !ok {
							rm = map[string]any{}
						}
						var users []string
						if cur, ok := rm[emoji].([]any); ok {
							for _, u := range cur {
								if s, ok := u.(string); ok {
									users = append(users, s)
								}
							}
						} else if curStr, ok := rm[emoji].([]string); ok {
							users = append(users, curStr...)
						}
						actor := client.name
						if client.email != "" {
							actor = client.email
						}
						foundIdx := -1
						for i, u := range users {
							if u == actor {
								foundIdx = i
								break
							}
						}
						if foundIdx >= 0 {
							users = append(users[:foundIdx], users[foundIdx+1:]...)
						} else {
							users = append(users, actor)
						}
						if len(users) == 0 {
							delete(rm, emoji)
						} else {
							rm[emoji] = users
						}
						em["reactions"] = rm
						updatedReactions = rm
						break
					}
				}
				h.mu.Unlock()
				if updatedReactions != nil {
					h.broadcastRoom(room, map[string]any{
						"type":      "react",
						"room":      room,
						"msgId":     msgID,
						"reactions": updatedReactions,
					}, nil)
				}

			case "delete_msg":
				room := client.room
				msgID, _ := msg["msgId"].(string)
				if room == "" || msgID == "" {
					continue
				}
				deleted := false
				h.mu.Lock()
				hist := h.getRoomLocked(room)
				for i, em := range hist.messages {
					if em["id"] == msgID {
						ownerEmail, _ := em["email"].(string)
						ownerName, _ := em["sender"].(string)
						if (client.email != "" && ownerEmail == client.email) || (ownerEmail == "" && ownerName == client.name) {
							hist.messages = append(hist.messages[:i], hist.messages[i+1:]...)
							deleted = true
						}
						break
					}
				}
				h.mu.Unlock()
				if deleted {
					h.broadcastRoom(room, map[string]any{
						"type":  "delete_msg",
						"room":  room,
						"msgId": msgID,
					}, nil)
				}

			case "material":
				room := client.room
				if room == "" {
					if rc, ok := msg["room"].(string); ok {
						room = strings.ToUpper(strings.TrimSpace(rc))
					}
				}
				title, _ := msg["title"].(string)
				title = strings.TrimSpace(title)
				if room == "" || title == "" {
					continue
				}
				id, _ := msg["id"].(string)
				if id == "" {
					id = fmt.Sprintf("mat-%d", time.Now().UnixNano())
				}
				msg["id"] = id
				msg["room"] = room
				msg["title"] = title
				msg["sender"] = client.name
				msg["email"] = client.email
				msg["me"] = false
				h.mu.Lock()
				hist := h.getRoomLocked(room)
				dup := false
				for _, em := range hist.materials {
					if em["id"] == id {
						dup = true
						break
					}
				}
				if !dup {
					hist.materials = append([]map[string]any{msg}, hist.materials...)
					if len(hist.materials) > 40 {
						hist.materials = hist.materials[:40]
					}
				}
				h.mu.Unlock()
				_ = client.sendJSON(map[string]any{"type": "ack", "id": id, "room": room, "kind": "material"})
				if !dup {
					h.broadcastRoom(room, msg, client)
				}
			}
		}
	}
}

func getLocalIPs() []string {
	ips := []string{}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP != nil {
				if v4 := ipnet.IP.To4(); v4 != nil {
					ips = append(ips, v4.String())
				}
			}
		}
	}
	return ips
}

func (h *relayHub) start(port int) (int, []string, error) {
	h.mu.Lock()
	if h.running {
		p := h.port
		h.mu.Unlock()
		urls := []string{fmt.Sprintf("ws://127.0.0.1:%d/ws", p)}
		for _, ip := range getLocalIPs() {
			urls = append(urls, fmt.Sprintf("ws://%s:%d/ws", ip, p))
		}
		return p, urls, nil
	}
	if port <= 0 {
		port = 8787
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		ln, err = net.Listen("tcp", "0.0.0.0:0")
		if err != nil {
			h.mu.Unlock()
			return 0, nil, err
		}
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.handleWS)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"StudyPaws Room Relay","ws":"/ws"}`))
	})
	srv := &http.Server{Handler: mux}
	h.ln = ln
	h.srv = srv
	h.port = actualPort
	h.running = true
	h.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
	}()

	urls := []string{}
	for _, ip := range getLocalIPs() {
		urls = append(urls, fmt.Sprintf("ws://%s:%d/ws", ip, actualPort))
	}
	urls = append(urls, fmt.Sprintf("ws://127.0.0.1:%d/ws", actualPort))
	return actualPort, urls, nil
}

func (h *relayHub) stop() {
	h.mu.Lock()
	if !h.running {
		h.mu.Unlock()
		return
	}
	srv := h.srv
	h.running = false
	h.srv = nil
	h.ln = nil
	clients := make([]*wsClient, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.clients = make(map[*wsClient]bool)
	h.mu.Unlock()
	for _, c := range clients {
		c.close()
	}
	if srv != nil {
		_ = srv.Close()
	}
}

func (h *relayHub) status() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	urls := []string{}
	if h.running {
		for _, ip := range getLocalIPs() {
			urls = append(urls, fmt.Sprintf("ws://%s:%d/ws", ip, h.port))
		}
		urls = append(urls, fmt.Sprintf("ws://127.0.0.1:%d/ws", h.port))
	}
	return map[string]any{
		"running": h.running,
		"port":    h.port,
		"urls":    urls,
		"clients": len(h.clients),
	}
}
