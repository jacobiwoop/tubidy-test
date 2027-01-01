package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// User représente un compte utilisateur Spotywoop.
type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"displayName"`
	PasswordHash string `json:"passwordHash,omitempty"`
	CreatedAt    int64  `json:"createdAt"`
}

// PublicUser est la vue sans hash de mot de passe renvoyée aux clients.
type PublicUser struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	CreatedAt   int64  `json:"createdAt"`
}

// SyncPayload représente la bibliothèque synchronisée d'un utilisateur (Android <-> Web).
type SyncPayload struct {
	Data      json.RawMessage `json:"data"`
	UpdatedAt int64           `json:"updatedAt"`
}

var usernameRE = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,24}$`)

type AuthStore struct {
	mu      sync.RWMutex
	dir     string
	secret  []byte
	byID    map[string]*User
	byLogin map[string]*User // username lowercase -> User
}

func NewAuthStore(dataDir, secret string) *AuthStore {
	if dataDir == "" {
		dataDir = "/tmp/spotiwoop-data"
	}
	if secret == "" {
		secret = "spotiwoop-dev-secret-change-in-prod"
	}
	_ = os.MkdirAll(filepath.Join(dataDir, "sync"), 0o755)
	s := &AuthStore{
		dir:     dataDir,
		secret:  []byte(secret),
		byID:    map[string]*User{},
		byLogin: map[string]*User{},
	}
	s.loadUsers()
	return s
}

func (s *AuthStore) usersPath() string { return filepath.Join(s.dir, "users.json") }
func (s *AuthStore) syncPath(uid string) string {
	return filepath.Join(s.dir, "sync", uid+".json")
}

func (s *AuthStore) loadUsers() {
	raw, err := os.ReadFile(s.usersPath())
	if err != nil {
		return
	}
	var list []*User
	if json.Unmarshal(raw, &list) != nil {
		return
	}
	for _, u := range list {
		if u.ID != "" && u.Username != "" {
			s.byID[u.ID] = u
			s.byLogin[strings.ToLower(u.Username)] = u
		}
	}
}

func (s *AuthStore) saveUsersLocked() error {
	list := make([]*User, 0, len(s.byID))
	for _, u := range s.byID {
		list = append(list, u)
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.usersPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.usersPath())
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type jwtClaims struct {
	Sub string `json:"sub"`
	Usr string `json:"usr"`
	Exp int64  `json:"exp"`
}

func (s *AuthStore) signToken(u *User) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claimsB, _ := json.Marshal(jwtClaims{
		Sub: u.ID,
		Usr: u.Username,
		Exp: time.Now().Add(30 * 24 * time.Hour).Unix(),
	})
	payload := base64.RawURLEncoding.EncodeToString(claimsB)
	signing := header + "." + payload
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signing))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signing + "." + sig
}

func (s *AuthStore) verifyToken(token string) (*User, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, false
	}
	signing := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signing))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[2]), []byte(expected)) {
		return nil, false
	}
	rawClaims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, false
	}
	var c jwtClaims
	if json.Unmarshal(rawClaims, &c) != nil || time.Now().Unix() > c.Exp {
		return nil, false
	}
	s.mu.RLock()
	u := s.byID[c.Sub]
	s.mu.RUnlock()
	if u == nil {
		return nil, false
	}
	return u, true
}

func bearerUser(store *AuthStore, r *http.Request) (*User, bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return nil, false
	}
	return store.verifyToken(strings.TrimSpace(h[7:]))
}

func setAuthCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Api-Key")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
}

func (s *AuthStore) RegisterHandler(w http.ResponseWriter, r *http.Request) {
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
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corps JSON invalide")
		return
	}
	username := strings.TrimSpace(body.Username)
	if !usernameRE.MatchString(username) {
		writeError(w, http.StatusBadRequest, "pseudo invalide (3 à 24 caractères : lettres, chiffres, _, ., -)")
		return
	}
	if len(body.Password) < 6 {
		writeError(w, http.StatusBadRequest, "mot de passe trop court (6 caractères minimum)")
		return
	}
	display := strings.TrimSpace(body.DisplayName)
	if display == "" {
		display = username
	}
	if len(display) > 40 {
		display = display[:40]
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "erreur de chiffrement")
		return
	}

	key := strings.ToLower(username)
	s.mu.Lock()
	if _, exists := s.byLogin[key]; exists {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "ce pseudo est déjà pris")
		return
	}
	u := &User{
		ID:           "usr_" + randomHex(8),
		Username:     username,
		DisplayName:  display,
		PasswordHash: string(hash),
		CreatedAt:    time.Now().UnixMilli(),
	}
	s.byID[u.ID] = u
	s.byLogin[key] = u
	err = s.saveUsersLocked()
	s.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "impossible d'enregistrer le compte")
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{
		"token": s.signToken(u),
		"user":  PublicUser{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt},
	})
}

func (s *AuthStore) LoginHandler(w http.ResponseWriter, r *http.Request) {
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
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corps JSON invalide")
		return
	}
	key := strings.ToLower(strings.TrimSpace(body.Username))
	s.mu.RLock()
	u := s.byLogin[key]
	s.mu.RUnlock()
	if u == nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(body.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "pseudo ou mot de passe incorrect")
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"token": s.signToken(u),
		"user":  PublicUser{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt},
	})
}

func (s *AuthStore) MeHandler(w http.ResponseWriter, r *http.Request) {
	setAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	u, ok := bearerUser(s, r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "non connecté")
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"user": PublicUser{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt},
	})
}

func (s *AuthStore) SyncHandler(w http.ResponseWriter, r *http.Request) {
	setAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	u, ok := bearerUser(s, r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "connexion requise pour synchroniser")
		return
	}
	path := s.syncPath(u.ID)
	switch r.Method {
	case http.MethodGet:
		raw, err := os.ReadFile(path)
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "updatedAt": int64(0), "data": map[string]any{},
				"liked": []any{}, "playlists": []any{}, "recent": []any{},
			})
			return
		}
		var saved SyncPayload
		if json.Unmarshal(raw, &saved) != nil {
			w.Write(raw)
			return
		}
		writeSyncResponse(w, saved)
	case http.MethodPut, http.MethodPost:
		rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, "données de synchronisation invalides")
			return
		}
		var top map[string]json.RawMessage
		if err := json.Unmarshal(rawBody, &top); err != nil {
			writeError(w, http.StatusBadRequest, "données de synchronisation invalides")
			return
		}
		dataRaw := json.RawMessage(rawBody)
		if inner, ok := top["data"]; ok && len(inner) > 0 && string(inner) != "null" {
			dataRaw = inner
		}
		if len(dataRaw) == 0 {
			dataRaw = json.RawMessage(`{}`)
		}
		payload := SyncPayload{Data: dataRaw, UpdatedAt: time.Now().UnixMilli()}
		b, _ := json.Marshal(payload)
		s.mu.Lock()
		tmp := path + ".tmp"
		err = os.WriteFile(tmp, b, 0o600)
		if err == nil {
			err = os.Rename(tmp, path)
		}
		s.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "échec de sauvegarde")
			return
		}
		writeSyncResponse(w, payload)
	default:
		writeError(w, http.StatusMethodNotAllowed, "méthode GET ou PUT attendue")
	}
}

func writeSyncResponse(w http.ResponseWriter, saved SyncPayload) {
	out := map[string]any{
		"ok":        true,
		"updatedAt": saved.UpdatedAt,
		"data":      saved.Data,
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(saved.Data, &fields) == nil {
		for _, k := range []string{"liked", "playlists", "recent"} {
			if v, ok := fields[k]; ok {
				out[k] = v
			}
		}
	}
	json.NewEncoder(w).Encode(out)
}
