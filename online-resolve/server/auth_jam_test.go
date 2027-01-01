package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestAuthAndSyncFlow(t *testing.T) {
	cfg := Config{DataDir: t.TempDir(), AuthSecret: "test-secret"}
	srv := httptest.NewServer(Mux(cfg))
	defer srv.Close()

	// 1. Register
	res, err := http.Post(srv.URL+"/api/auth/register", "application/json",
		bytes.NewBufferString(`{"username":"aiko_test","password":"secret123","displayName":"Aiko"}`))
	if err != nil || res.StatusCode != http.StatusCreated {
		t.Fatalf("register: err=%v status=%v", err, res)
	}
	var reg struct {
		Token string     `json:"token"`
		User  PublicUser `json:"user"`
	}
	json.NewDecoder(res.Body).Decode(&reg)
	res.Body.Close()
	if reg.Token == "" || reg.User.Username != "aiko_test" {
		t.Fatalf("unexpected register response: %+v", reg)
	}

	// 2. PUT /api/sync
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/sync",
		bytes.NewBufferString(`{"data":{"liked":[{"id":"sp:abc","title":"Blue Bird"}]}}`))
	req.Header.Set("Authorization", "Bearer "+reg.Token)
	req.Header.Set("Content-Type", "application/json")
	res2, err := http.DefaultClient.Do(req)
	if err != nil || res2.StatusCode != http.StatusOK {
		t.Fatalf("sync put: err=%v status=%v", err, res2)
	}
	res2.Body.Close()

	// 3. GET /api/sync
	req3, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/sync", nil)
	req3.Header.Set("Authorization", "Bearer "+reg.Token)
	res3, err := http.DefaultClient.Do(req3)
	if err != nil || res3.StatusCode != http.StatusOK {
		t.Fatalf("sync get: err=%v status=%v", err, res3)
	}
	var sp SyncPayload
	json.NewDecoder(res3.Body).Decode(&sp)
	res3.Body.Close()
	if !strings.Contains(string(sp.Data), "Blue Bird") {
		t.Fatalf("sync data mismatch: %s", string(sp.Data))
	}
}

func TestJamSixDigitCodeAndWebSocket(t *testing.T) {
	cfg := Config{DataDir: t.TempDir(), AuthSecret: "test-secret"}
	srv := httptest.NewServer(Mux(cfg))
	defer srv.Close()

	res, err := http.Post(srv.URL+"/api/jam/create", "application/json", bytes.NewBufferString(`{}`))
	if err != nil || res.StatusCode != http.StatusCreated {
		t.Fatalf("jam create: err=%v status=%v", err, res)
	}
	var created struct {
		Code   string `json:"code"`
		HostID string `json:"hostId"`
	}
	json.NewDecoder(res.Body).Decode(&created)
	res.Body.Close()
	if !regexp.MustCompile(`^\d{6}$`).MatchString(created.Code) {
		t.Fatalf("expected 6-digit code, got %q", created.Code)
	}

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/jam/ws?code=" + created.Code + "&name=Aiko&clientId=" + created.HostID
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.Close()

	// Read initial state + welcome
	var m1, m2 map[string]any
	if err := conn.ReadJSON(&m1); err != nil {
		t.Fatalf("read1: %v", err)
	}
	if err := conn.ReadJSON(&m2); err != nil {
		t.Fatalf("read2: %v", err)
	}
	// Send set_track
	if err := conn.WriteJSON(map[string]any{
		"type":  "set_track",
		"track": map[string]any{"id": "sp:123", "title": "Essence", "artist": "Wizkid", "durationMs": 248000},
	}); err != nil {
		t.Fatalf("write set_track: %v", err)
	}
	var m3 map[string]any
	if err := conn.ReadJSON(&m3); err != nil {
		t.Fatalf("read3: %v", err)
	}
	if m3["type"] != "state" {
		t.Fatalf("expected state broadcast, got %v", m3)
	}
}
