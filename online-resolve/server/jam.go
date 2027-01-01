package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// JamTrack est le format commun d'un titre synchronisé entre Android et Web.
type JamTrack struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album,omitempty"`
	DurationMs int64  `json:"durationMs"`
	Image      string `json:"image,omitempty"`
	AddedBy    string `json:"addedBy,omitempty"`
}

type JamMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	IsHost bool   `json:"isHost"`
}

type JamState struct {
	Code         string      `json:"code"`
	HostID       string      `json:"hostId"`
	HostOnly     bool        `json:"hostOnly"`
	Track        *JamTrack   `json:"track"`
	IsPlaying    bool        `json:"isPlaying"`
	PositionMs   int64       `json:"positionMs"`
	UpdatedAtMs  int64       `json:"updatedAtMs"`
	ServerTimeMs int64       `json:"serverTimeMs"`
	Queue        []JamTrack  `json:"queue"`
	Members      []JamMember `json:"members"`
}

type jamClient struct {
	id     string
	name   string
	conn   *websocket.Conn
	sendMu sync.Mutex
}

func (c *jamClient) writeJSON(v any) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
	return c.conn.WriteJSON(v)
}

type jamRoom struct {
	mu          sync.Mutex
	code        string
	hostID      string
	hostOnly    bool
	track       *JamTrack
	isPlaying   bool
	positionMs  int64
	updatedAtMs int64
	queue       []JamTrack
	clients     map[string]*jamClient
	lastActive  time.Time
}

func (r *jamRoom) currentPositionMs(now int64) int64 {
	if !r.isPlaying || r.updatedAtMs == 0 {
		return r.positionMs
	}
	pos := r.positionMs + (now - r.updatedAtMs)
	if pos < 0 {
		return 0
	}
	return pos
}

func (r *jamRoom) snapshotLocked() JamState {
	now := time.Now().UnixMilli()
	members := make([]JamMember, 0, len(r.clients))
	for _, c := range r.clients {
		members = append(members, JamMember{
			ID:     c.id,
			Name:   c.name,
			IsHost: c.id == r.hostID,
		})
	}
	qCopy := make([]JamTrack, len(r.queue))
	copy(qCopy, r.queue)
	return JamState{
		Code:         r.code,
		HostID:       r.hostID,
		HostOnly:     r.hostOnly,
		Track:        r.track,
		IsPlaying:    r.isPlaying,
		PositionMs:   r.currentPositionMs(now),
		UpdatedAtMs:  now,
		ServerTimeMs: now,
		Queue:        qCopy,
		Members:      members,
	}
}

func (r *jamRoom) broadcastLocked(msg any) {
	for _, c := range r.clients {
		go func(cl *jamClient) {
			_ = cl.writeJSON(msg)
		}(c)
	}
}

func (r *jamRoom) broadcastStateLocked() {
	r.lastActive = time.Now()
	st := r.snapshotLocked()
	r.broadcastLocked(map[string]any{"type": "state", "state": st})
}

type JamHub struct {
	mu    sync.RWMutex
	rooms map[string]*jamRoom
}

func NewJamHub() *JamHub {
	h := &JamHub{rooms: map[string]*jamRoom{}}
	go h.cleanupLoop()
	return h
}

func (h *JamHub) cleanupLoop() {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for range t.C {
		h.mu.Lock()
		for code, r := range h.rooms {
			r.mu.Lock()
			emptyOld := len(r.clients) == 0 && time.Since(r.lastActive) > 15*time.Minute
			r.mu.Unlock()
			if emptyOld {
				delete(h.rooms, code)
			}
		}
		h.mu.Unlock()
	}
}

func (h *JamHub) genCodeLocked() string {
	for i := 0; i < 30; i++ {
		n, _ := rand.Int(rand.Reader, big.NewInt(900000))
		code := fmt.Sprintf("%06d", 100000+n.Int64())
		if _, exists := h.rooms[code]; !exists {
			return code
		}
	}
	return fmt.Sprintf("%06d", time.Now().UnixNano()%900000+100000)
}

var jamUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true },
}

// CreateHandler crée une nouvelle salle Jam et renvoie son code à 6 chiffres.
func (h *JamHub) CreateHandler(w http.ResponseWriter, r *http.Request) {
	setAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "méthode POST attendue")
		return
	}
	var body struct {
		HostOnly bool      `json:"hostOnly"`
		Track    *JamTrack `json:"track"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body)

	h.mu.Lock()
	code := h.genCodeLocked()
	hostID := "c_" + randomHex(6)
	now := time.Now().UnixMilli()
	room := &jamRoom{
		code:        code,
		hostID:      hostID,
		hostOnly:    body.HostOnly,
		track:       body.Track,
		isPlaying:   body.Track != nil,
		positionMs:  0,
		updatedAtMs: now,
		queue:       []JamTrack{},
		clients:     map[string]*jamClient{},
		lastActive:  time.Now(),
	}
	h.rooms[code] = room
	h.mu.Unlock()

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{
		"code":   code,
		"hostId": hostID,
	})
}

// InfoHandler renvoie les infos d'une salle Jam existante par son code à 6 chiffres.
func (h *JamHub) InfoHandler(w http.ResponseWriter, r *http.Request) {
	setAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	h.mu.RLock()
	room := h.rooms[code]
	h.mu.RUnlock()
	if room == nil {
		writeError(w, http.StatusNotFound, "salle Jam introuvable")
		return
	}
	room.mu.Lock()
	st := room.snapshotLocked()
	room.mu.Unlock()
	json.NewEncoder(w).Encode(st)
}

// WSHandler gère la connexion temps réel d'un participant (Android ou Web) à une salle Jam.
func (h *JamHub) WSHandler(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = "Invité"
	}
	if len(name) > 28 {
		name = name[:28]
	}
	clientID := strings.TrimSpace(r.URL.Query().Get("clientId"))
	if clientID == "" {
		clientID = "c_" + randomHex(6)
	}

	h.mu.RLock()
	room := h.rooms[code]
	h.mu.RUnlock()
	if room == nil {
		setAuthCORS(w)
		writeError(w, http.StatusNotFound, "code Jam invalide ou expiré")
		return
	}

	conn, err := jamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	cl := &jamClient{id: clientID, name: name, conn: conn}

	room.mu.Lock()
	if room.hostID == "" || len(room.clients) == 0 && room.hostID != clientID {
		// Si l'hôte d'origine n'est pas encore là, garder hostID si correspond, sinon premier arrivé devient hôte si vide
		if room.hostID == "" {
			room.hostID = clientID
		}
	}
	room.clients[clientID] = cl
	room.broadcastStateLocked()
	room.mu.Unlock()

	_ = cl.writeJSON(map[string]any{"type": "welcome", "clientId": clientID, "code": code})

	defer func() {
		conn.Close()
		room.mu.Lock()
		delete(room.clients, clientID)
		if room.hostID == clientID && len(room.clients) > 0 {
			for nextID := range room.clients {
				room.hostID = nextID
				break
			}
		}
		room.broadcastStateLocked()
		room.mu.Unlock()
	}()

	for {
		var msg struct {
			Type       string    `json:"type"`
			T          int64     `json:"t"`
			Track      *JamTrack `json:"track"`
			PositionMs int64     `json:"positionMs"`
			IsPlaying  *bool     `json:"isPlaying"`
			Index      int       `json:"index"`
			HostOnly   bool      `json:"hostOnly"`
			Emoji      string    `json:"emoji"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		if msg.Type == "ping" {
			_ = cl.writeJSON(map[string]any{
				"type":         "pong",
				"t":            msg.T,
				"serverTimeMs": time.Now().UnixMilli(),
			})
			continue
		}
		if msg.Type == "reaction" && msg.Emoji != "" {
			room.mu.Lock()
			room.broadcastLocked(map[string]any{
				"type":  "reaction",
				"emoji": msg.Emoji,
				"from":  cl.name,
				"ts":    time.Now().UnixMilli(),
			})
			room.mu.Unlock()
			continue
		}

		room.mu.Lock()
		isHost := cl.id == room.hostID
		canControl := !room.hostOnly || isHost
		now := time.Now().UnixMilli()
		changed := false

		switch msg.Type {
		case "set_track":
			if canControl && msg.Track != nil && msg.Track.Title != "" {
				tr := *msg.Track
				if tr.AddedBy == "" {
					tr.AddedBy = cl.name
				}
				room.track = &tr
				room.positionMs = msg.PositionMs
				if msg.IsPlaying != nil {
					room.isPlaying = *msg.IsPlaying
				} else {
					room.isPlaying = true
				}
				room.updatedAtMs = now
				changed = true
			}
		case "play":
			if canControl {
				room.positionMs = msg.PositionMs
				room.isPlaying = true
				room.updatedAtMs = now
				changed = true
			}
		case "pause":
			if canControl {
				room.positionMs = msg.PositionMs
				room.isPlaying = false
				room.updatedAtMs = now
				changed = true
			}
		case "seek":
			if canControl {
				room.positionMs = msg.PositionMs
				room.updatedAtMs = now
				changed = true
			}
		case "queue_add":
			if msg.Track != nil && msg.Track.Title != "" && len(room.queue) < 200 {
				tr := *msg.Track
				if tr.AddedBy == "" {
					tr.AddedBy = cl.name
				}
				if room.track == nil {
					room.track = &tr
					room.positionMs = 0
					room.isPlaying = true
					room.updatedAtMs = now
				} else {
					room.queue = append(room.queue, tr)
				}
				changed = true
			}
		case "queue_remove":
			if canControl && msg.Index >= 0 && msg.Index < len(room.queue) {
				room.queue = append(room.queue[:msg.Index], room.queue[msg.Index+1:]...)
				changed = true
			}
		case "next":
			if canControl && len(room.queue) > 0 {
				next := room.queue[0]
				room.queue = room.queue[1:]
				room.track = &next
				room.positionMs = 0
				room.isPlaying = true
				room.updatedAtMs = now
				changed = true
			}
		case "toggle_host_only":
			if isHost {
				room.hostOnly = msg.HostOnly
				changed = true
			}
		}
		if changed {
			room.broadcastStateLocked()
		}
		room.mu.Unlock()
	}
}
