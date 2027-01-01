package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// HashStore conserve les empreintes SHA-256 GraphQL de Spotify et les répare
// automatiquement depuis open.spotify.com en cas de PersistedQueryNotFound.
type HashStore struct {
	mu       sync.RWMutex
	hashes   map[string]string
	lastTry  map[string]time.Time
	filePath string
}

var defaultHashes = map[string]string{
	"searchDesktop":       searchHash,
	"queryArtistOverview": hashArtistOverview,
	"getAlbum":            hashAlbum,
	"fetchPlaylist":       hashPlaylist,
}

var (
	scriptTagRE    = regexp.MustCompile(`<script[^>]+src="([^"]+/web-player/web-player\.[^"]+\.js)"`)
	chunkMapRE     = regexp.MustCompile(`"([a-z0-9-]+)"\s*:\s*"([0-9a-f]{8,})"`)
	spotifyURLRE   = regexp.MustCompile(`(?i)(?:https?://)?(?:open|play)\.spotify\.com/(?:intl-[a-z]{2}(?:-[a-z]{2})?/)?(track|album|playlist|artist)/([A-Za-z0-9]{22})`)
	spotifyURIRE   = regexp.MustCompile(`(?i)^spotify:(track|album|playlist|artist):([A-Za-z0-9]{22})$`)
	spotifyShortRE = regexp.MustCompile(`(?i)^https?://(?:spotify\.link|spoti\.fi)/[A-Za-z0-9_-]+`)
	nextDataRE     = regexp.MustCompile(`<script[^>]*id="__NEXT_DATA__"[^>]*>(.*?)</script>`)
)

func newHashStore(path string) *HashStore {
	hs := &HashStore{
		hashes:   make(map[string]string, len(defaultHashes)),
		lastTry:  map[string]time.Time{},
		filePath: path,
	}
	for k, v := range defaultHashes {
		hs.hashes[k] = v
	}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			var saved map[string]string
			if json.Unmarshal(raw, &saved) == nil {
				for k, v := range saved {
					if len(v) == 64 {
						hs.hashes[k] = v
					}
				}
			}
		}
	}
	return hs
}

func (hs *HashStore) Get(op string) string {
	hs.mu.RLock()
	defer hs.mu.RUnlock()
	return hs.hashes[op]
}

func (hs *HashStore) Set(op, hash string) {
	hs.mu.Lock()
	hs.hashes[op] = hash
	path := hs.filePath
	snapshot := make(map[string]string, len(hs.hashes))
	for k, v := range hs.hashes {
		snapshot[k] = v
	}
	hs.mu.Unlock()
	if path != "" {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if b, err := json.MarshalIndent(snapshot, "", "  "); err == nil {
			_ = os.WriteFile(path+".tmp", b, 0o644)
			_ = os.Rename(path+".tmp", path)
		}
	}
}

func (hs *HashStore) canRepair(op string) bool {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	if t, ok := hs.lastTry[op]; ok && time.Since(t) < 10*time.Minute {
		return false
	}
	hs.lastTry[op] = time.Now()
	return true
}

func isStaleHashBody(body []byte) bool {
	return strings.Contains(string(body), "PersistedQueryNotFound")
}

// RepairHash récupère la nouvelle empreinte SHA-256 de l'opération depuis les scripts de open.spotify.com.
func (c *Client) RepairHash(ctx context.Context, op string) (string, error) {
	if !c.hashes.canRepair(op) {
		return "", fmt.Errorf("spotify: hash repair throttled for %s", op)
	}
	html, err := c.fetchText(ctx, c.openSpotify+"/")
	if err != nil {
		return "", err
	}
	m := scriptTagRE.FindStringSubmatch(html)
	if len(m) < 2 {
		return "", fmt.Errorf("spotify: web-player script not found")
	}
	scriptURL := m[1]
	if strings.HasPrefix(scriptURL, "/") {
		scriptURL = c.openSpotify + scriptURL
	}
	js, err := c.fetchText(ctx, scriptURL)
	if err != nil {
		return "", err
	}
	opRE := regexp.MustCompile(`"` + regexp.QuoteMeta(op) + `"\s*,\s*"query"\s*,\s*"([0-9a-f]{64})"`)
	if hm := opRE.FindStringSubmatch(js); len(hm) == 2 {
		c.hashes.Set(op, hm[1])
		return hm[1], nil
	}
	// Chercher dans les chunks lazy connus (xpui-routes-search, xpui-routes-artist)
	baseURL := scriptURL[:strings.LastIndex(scriptURL, "/")+1]
	chunkHints := map[string]string{
		"searchDesktop":       "xpui-routes-search",
		"queryArtistOverview": "xpui-routes-artist",
	}
	if hint, ok := chunkHints[op]; ok {
		for _, cm := range chunkMapRE.FindAllStringSubmatch(js, -1) {
			if strings.Contains(cm[1], hint) {
				chunkURL := baseURL + cm[1] + "." + cm[2] + ".js"
				if cjs, err := c.fetchText(ctx, chunkURL); err == nil {
					if hm := opRE.FindStringSubmatch(cjs); len(hm) == 2 {
						c.hashes.Set(op, hm[1])
						return hm[1], nil
					}
				}
			}
		}
	}
	return "", fmt.Errorf("spotify: hash not found for %s", op)
}

func (c *Client) fetchText(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d on %s", resp.StatusCode, rawURL)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return string(b), err
}

// ParsedLink représente un lien Spotify reconnu.
type ParsedLink struct {
	Kind string `json:"kind"` // track | album | playlist | artist
	ID   string `json:"id"`
	Ref  string `json:"ref"` // sp:<id>
}

// ParseLink reconnaît une URL/URI Spotify standard (sans réseau).
func ParseLink(raw string) (ParsedLink, bool) {
	s := strings.TrimSpace(raw)
	if m := spotifyURIRE.FindStringSubmatch(s); len(m) == 3 {
		k := strings.ToLower(m[1])
		return ParsedLink{Kind: k, ID: m[2], Ref: "sp:" + m[2]}, true
	}
	if m := spotifyURLRE.FindStringSubmatch(s); len(m) == 3 {
		k := strings.ToLower(m[1])
		return ParsedLink{Kind: k, ID: m[2], Ref: "sp:" + m[2]}, true
	}
	return ParsedLink{}, false
}

// ResolveLink résout aussi les liens courts spotify.link / spoti.fi (max 5 redirections).
func (c *Client) ResolveLink(ctx context.Context, raw string) (ParsedLink, error) {
	s := strings.TrimSpace(raw)
	if p, ok := ParseLink(s); ok {
		return p, nil
	}
	if !spotifyShortRE.MatchString(s) {
		return ParsedLink{}, fmt.Errorf("lien Spotify non reconnu")
	}
	cur := s
	noRedirect := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for i := 0; i < 5; i++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cur, nil)
		if err != nil {
			return ParsedLink{}, err
		}
		req.Header.Set("User-Agent", c.userAgent)
		resp, err := noRedirect.Do(req)
		if err != nil {
			return ParsedLink{}, err
		}
		loc := resp.Header.Get("Location")
		resp.Body.Close()
		if loc == "" {
			break
		}
		if u, err := url.Parse(loc); err == nil && !u.IsAbs() {
			if base, err := url.Parse(cur); err == nil {
				loc = base.ResolveReference(u).String()
			}
		}
		if p, ok := ParseLink(loc); ok {
			return p, nil
		}
		cur = loc
	}
	return ParsedLink{}, fmt.Errorf("impossible de résoudre le lien court Spotify")
}

// Track résout un titre Spotify isolé par son ID via la page embed publique (zéro auth).
func (c *Client) Track(ctx context.Context, id string) (CatalogTrack, error) {
	if id == "" {
		return CatalogTrack{}, fmt.Errorf("spotify: identifiant de titre vide")
	}
	html, err := c.fetchText(ctx, c.openSpotify+"/embed/track/"+url.PathEscape(id))
	if err != nil {
		return CatalogTrack{}, err
	}
	m := nextDataRE.FindStringSubmatch(html)
	if len(m) < 2 {
		return CatalogTrack{}, fmt.Errorf("spotify: données embed introuvables pour %s", id)
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(m[1]), &root); err != nil {
		return CatalogTrack{}, err
	}
	ent := obj(obj(obj(obj(root, "props"), "pageProps"), "state"), "data")
	ent = obj(ent, "entity")
	name := str(ent, "name")
	if name == "" {
		name = str(ent, "title")
	}
	if name == "" {
		return CatalogTrack{}, fmt.Errorf("spotify: titre %s introuvable", id)
	}
	var artistParts []string
	for _, it := range arr(ent, "artists") {
		if am, ok := it.(map[string]any); ok {
			if n := str(am, "name"); n != "" {
				artistParts = append(artistParts, n)
			}
		}
	}
	artists := strings.Join(artistParts, ", ")
	if artists == "" {
		artists = str(ent, "subtitle")
	}
	cover := largest(obj(ent, "visualIdentity"))
	if cover == "" {
		if imgs := arr(obj(ent, "visualIdentity"), "image"); len(imgs) > 0 {
			if im, ok := imgs[0].(map[string]any); ok {
				cover = str(im, "url")
			}
		}
	}
	if cover == "" {
		cover = largest(obj(ent, "coverArt"))
	}
	return CatalogTrack{
		ID:         id,
		Name:       name,
		Artists:    artists,
		DurationMS: int64(num(ent, "duration")),
		Cover:      cover,
		Explicit:   boolVal(ent, "isExplicit"),
	}, nil
}

func boolVal(m map[string]any, key string) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return false
}
