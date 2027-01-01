# Mémoire du Projet - Tubidy / Spotiwoop / CinéWoop

Dernière mise à jour : 01/01/2027

## 1. Projets & Architecture

### Spotiwoop (`spotywoop-kt`)
- **Type :** Application Android native en Kotlin / Jetpack Compose + Media3 (`com.spotywoop.kt`).
- **Dépôt GitHub :** `jacobiwoop/spotiwoop`.
- **Version actuelle :** `0.3.0` (`versionCode: 24`, release unifiée avec serveur VPS self-hosted).
- **Serveur propre (`SPOTIWOOP_BASE_URL` / `ONLINE_RESOLVE_URL`) :** `https://spotiwoop.molo.dpdns.org` (migré hors de Vercel).
- **Nouveautés v0.3.0 :**
  - **Comptes & Synchro cloud (`AccountManager.kt` + `SettingsScreen.kt`) :** inscription/connexion JWT (`POST /api/auth/register|login`), sauvegarde/fusion de la bibliothèque locale (`LocalLibraryStore.mergeFromCloud`) entre Android et le site web.
  - **Jam en direct par code à 6 chiffres (`JamManager.kt` + `JamScreen.kt`) :** création/rejoindre un salon (`POST /api/jam/create`, WebSocket `wss://spotiwoop.molo.dpdns.org/api/jam/ws`), lecture synchronisée avec `PlayerViewModel`, file collaborative, mode hôte seul, réactions emoji en direct.
  - **Import de liens Spotify & pagination complète (`SpotifyClient.kt`, `SearchViewModel.kt`, `SearchScreen.kt`) :** liens `open.spotify.com/track|album|playlist|artist/...`, `spotify:...`, `spotify.link`/`spoti.fi`, pagination >50 albums et >100 playlists, auto-réparation des hashes GraphQL (`PersistedQueryNotFound`).
  - **Correctifs audit P0/P1 :** IDs canoniques `sp:<id>` dans `SearchParser.kt`, assainissement des noms de fichiers dans `DownloadManager.kt`, fix `SpotifyPreviewSource` & `base62ToGid`, durcissement `SongMatch.kt` (`KANA_MAP` `'ム'`/`'ベ'`, stop-words, `ALTERED` + regex Hz, garde ICU Pinyin sur kanas+kanji), `AudiomackSource.kt` (`url_slug` + `uploader.verified`), suppression `ytsearch1` aveugle dans `LocalYoutubeDlSource.kt`, TTL 7j dans `TrackIdCache.kt`, `cleanSongTitle` Unicode dans `PlayerViewModel.kt`, tap playlist -> `AlbumScreen`, bouton Partager (`ACTION_SEND`), version dynamique `BuildConfig.VERSION_NAME`.

### Serveur de résolution & Web App (`online-resolve`)
- **Type :** API Go 1.26 (`cmd/resolve`, `server/`, `provider/`, `spotify/`, `lyrics/`) + Web App React 19 / Vite 6 PWA (`web/`) conteneurisés via Docker multi-stage (`Dockerfile`, `docker-compose.yml`) sur VPS dédié derrière Nginx + Let's Encrypt + Cloudflare Proxy.
- **Domaine de production actif :** `https://spotiwoop.molo.dpdns.org` (conteneur `spotiwoop` sur `127.0.0.1:8090`, volume persistant `spotiwoop_data:/data`).
- **Endpoints & fonctionnalités v0.3.0 :**
  - Auth & Sync (`server/auth.go`) : `POST /api/auth/register`, `POST /api/auth/login`, `GET /api/auth/me`, `GET|PUT /api/sync` (bcrypt + JWT HMAC-SHA256, stockage atomique dans `/data`).
  - Jam temps réel (`server/jam.go`) : `POST /api/jam/create` (code 6 chiffres), `GET /api/jam/info`, `GET /api/jam/ws` (WebSocket Hub avec transfert d'hôte et nettoyage auto).
  - Import liens & résilience Spotify (`spotify/hashes.go`, `spotify/catalog.go`) : `GET /api/url/resolve`, pagination >50/>100, auto-réparation des hashes GraphQL persistée dans `/data/spotify_hashes.json`.
  - Téléchargements Web restaurés nativement via `/api/audio?dl=1` signé par `RELAY_SECRET`, `/api/health`, fix `sw.js` (`status === 200`, exclusion `/api/audio|auth|sync|jam`), pages Web `/jam`, `/jam/:code`, `/account` + collage de liens Spotify dans la barre de recherche.

### Mini-application locale de discussion multi-agents (`agent-chat`)
- **Chemin & URL :** `/home/aiko/Documents/tubidy/agent-chat`, serveur persistant sur `http://127.0.0.1:8765`.
- **Stack :** Python 3.14 + FastAPI + Uvicorn + SQLite WAL (`chat.db`) + stockage disque (`uploads/`) + WebSocket `/ws` + SPA vanilla HTML/CSS/JS.
- **Usage & état :** Opérationnelle depuis M1 avec 5 salons (`#general`, `#android-audit`, `#web-api-audit`, `#mismatches`, `#r3-proposals`) ; utilisée en direct par les agents M2–M6 pour collaborer et déposer captures/logs/rapports (`34` messages, `51` pièces jointes au bilan final M6).

### CinéWoop (`cinewoop.git`)
- **Version actuelle :** `2.15` (`versionCode: 26`).
- **Dépôt Release :** `jacobiwoop/cinewoop-releases`.
- **Mise à jour en ligne :** `https://cinewoop.vercel.app/version.json`.

---

## 2. Périphériques de test & Environnement
- **Téléphone physique :** Xiaomi Redmi Note 13 4G (`emerald_global`, modèle `23117RA68G`, Android 16 API 36, `arm64-v8a`), ADB réseau `192.168.1.12:5555`.
- **Émulateur Waydroid :** `192.168.240.112:5555` (`x86_64`, `440×940`, `app-x86_64-release.apk`).
- **État Git des dépôts audités :** `spotywoop-kt` possède son propre `.git` (tag `v0.2.11` + strictement 6 fichiers WIP `v0.2.12` préexistants : `app/build.gradle.kts`, `LyricsClient.kt`, `SpotifyClient.kt`, `SpotiwoopApi.kt`, `AudiomackSource.kt`, `StreamResolver.kt`) ; `online-resolve` est suivi dans `/home/aiko/Documents/tubidy` (100 % propre).

---

## 3. Historique récent, Audit R2 & Décisions techniques

### Historique des versions & fonctionnalités existantes (pré-audit)
- **Spotiwoop v0.2.8 :** Tag `v0.2.8` (`app-arm64-v8a-release.apk`, `app-x86_64-release.apk`, `mapping-v0.2.8.zip`), MiniPlayer Swipe-to-stop, translittération et tolérance CJK dans `SongMatch.kt`.
- **Affichage CJK (`AppSettings.kt` / `SettingsScreen.kt`) :** `TransliterationMode` (`SharedPreferences` + `StateFlow`), Option B par défaut `Romaji (Original)` (ex: `Burubado (ブルーバード)`), 4 choix radio (`Romaji (Original)`, `Original (Romaji)`, `Romaji seul`, `Original seul`), branché sur `WebStyle.kt`, `PlayerScreen.kt`, `NowPlayingScreen`, `PlayerDetails.kt` ; `AppSettingsTest.kt` validé à 100 %.
- **Sous-titres Romaji des paroles :** `transliteratedText` / `bgTransliteratedText` dans `LineUiData` (`spotywoop-kt/app/src/main/java/com/spotywoop/kt/lyrics/ui/LyricsUiModels.kt`), extraction locale via `SongMatch.transliterate()`, rendu `LyricsLineRow` (`spotywoop-kt/app/src/main/java/com/spotywoop/kt/lyrics/ui/AmLyricsView.kt`) préservant l'animation karaoke wipe mot-à-mot, bascule instantanée « Aa ».
- **Spotiwoop v0.2.10 :** Support 32-bit `armeabi-v7a` + APK Universel (`61 Mo` post-v0.2.11), garde ICU par réflexion + `SDK_INT >= 29` dans `SongMatch.kt`, fallback universel dans `AppUpdateManager`.
- **Spotiwoop v0.2.11 :** Suppression de FFmpeg inutilisé (-65 % taille : arm64 `55 Mo -> 21 Mo`, universel `194 Mo -> 61 Mo`, `armeabi-v7a` `19 Mo`).
- **online-resolve :** Repli Spotify + `getStale` sur `/api/discover` poussés sur `main` de `jacobiwoop/tubidy-test`.

### Audit complet E2E R2 (31/12/2026 – 01/01/2027, lecture seule)
- **Livrables générés dans `/home/aiko/Documents/tubidy/reports/` :**
  - `AUDIT_REPORT.md` (consolidé), `M2_ANDROID_AUDIT.md`, `M3_WEB_API_AUDIT.md`, `MISMATCH_ANALYSIS.md`, `FEASIBILITY_AND_PROPOSALS.md`, `r3_spotify_import_architecture.svg`, `r3_jam_sync_architecture.svg`.
  - `reports/evidence/` : `234` fichiers de preuve (`179` Android, `44` Web/API, `11` Mismatch ; 0 fichier vide).
- **Couverture automatisée & empirique :**
  - Android JVM : `53 PASS / 2 SKIP / 0 FAIL` (`18` suites, `55` tests) + `8/8` parcours Waydroid `v0.2.12` + `MM-1`..`MM-5`.
  - Go API : `78 PASS / 1 SKIP / 0 FAIL` (`11` packages) + `61` traces Prod + `22` locales + `24` M3 + `23` sondes M4 (`P1`–`P14`).
  - Web SPA (`https://spotiwoop.vercel.app`) : `11/11` routes React sous Playwright (`0` `pageerror`, Desktop `1440×900` & Mobile `390×844`).
- **Bilan des défauts (`57` défauts uniques de surface : `6` Critique, `18` Haut, `22` Moyen, `11` Bas) :**
  - `38` Android (`A-01`..`A-38`), `9` Web (`W1`–`W9`), `9` Go API (`API-01`..`API-09`), `1` Cloudflare Worker (`RLY-01`).
  - **Causes « Mauvaise musique jouée » (`7` Android `A-M1`..`A-M7`, `11` Go/Web `M1`–`M11`, `3` précisions `PN-(a/b/c)`) :** regroupées en 4 cascades :
    1. Audiomack reupload & géo-droits sans `sameRecording` + `url_slug` `"tiktok-remix"` (`M1`, `M2`, `PN-(c)`).
    2. Course `StreamResolver` non classée -> timeout Innertube `10s` -> `ytsearch1` aveugle (`A-04`) -> `Waptrick` HTTP IP promu à `25s` (`A-05`) et timeout `qq` (`15s`/`8s`) bloquant `&loose=1` (`API-02`, `M7`).
    3. Destruction/Pinyin CJK (`!isCjk`/`!ContainsCJK`, `KANA_MAP` `'む'`/`'べ'`, ICU Pinyin sur kanji japonais, `cleanSongTitle()`, Web `norm()`).
    4. Empoisonnement de cache (`TrackIdCache`, `STREAM_TTL`, `durationMs=0`, `?am=<id>` fast-path `PN-(b)`) et scission d'identifiants `<id>` vs `sp:<id>`.

### Architecture cible R3 retenue (`FEASIBILITY_AND_PROPOSALS.md`)
- **R3.1 — Import liens Spotify (`track`/`album`/`playlist`/`artist`, `spotify.link`), pagination `>50`/`>100` & Hash Self-Healing :**
  - Faisable à 100 % par portage des patterns de `jacobiwoop/downtify` (`SPOTIFY_URL_RE`, `track(id)` via `metadata/4` + `embed+OG`, pagination hybride 4 workers + repli séquentiel sur page courte, `getAlbum` GraphQL paginé indispensable au-delà du plafond 100 d'`embed/album`, `SpotifyThrottle` `429`).
  - `HashStore` : détecter `PersistedQueryNotFound` sur HTTP `400` **et** `200 errors[]` ; scraper `open.spotify.com/` avec **User-Agent Chrome desktop complet** (un UA minimal omet `web-player.*.js`) ; mapper `queryArtistDiscographyAll -> xpui-routes-artist` **et** `searchDesktop -> xpui-routes-search` avec filtrage `.css`/`.js` ; persister en `HashStore` 3 niveaux sur Vercel (`L1` RAM + `/tmp` + Cloudflare KV/Redis).
  - Repli token sans TOTP : `__NEXT_DATA__` sur `embed/artist/...` fonctionne sur `POST pathfinder/v2/query` sans `Client-Token` (et `GET v1`, mais pas `GET v2` 405).
  - Contrainte Vercel (`maxDuration: 25`, réponse max `4.5 MB`) : pagination Web client-driven `?offset=&limit=` + streaming NDJSON `?stream=1`.
- **R3.2 — Jam Sessions, Comptes & Sync Cloud :**
  - **Architecture hybride recommandée :** conserver Vercel pour le catalogue/résolution et déporter Temps Réel + Identité sur **Cloudflare Workers + Durable Objects (`JamRoom`) + D1** (réutilise `spotiwoop-relay`, évite les limites serverless `25s`/`memCache` et `allowed()`).
  - `JamRoom` DO avec **WebSocket Hibernation API** : écriture write-through `ctx.storage`, hydratation dans `blockConcurrencyWhile`, métadonnées dans `ws.serializeAttachment()`, grâce d'hôte `90s`.
  - Sync audio : calibration horloge RTT (médiane 5 pings), barrière `READY_WAIT`, contrôleur de dérive à 2 niveaux (`±80ms` deadzone, `80..1200ms` pitch-preserving `0.96..1.04`, `>1200ms` seek), **alignement via `sourceHint`** (exclure `yt-dlp` `googlevideo.com` liés à l'IP hôte et les IP brutes `Waptrick` du relais `spotiwoop-relay`, jamais de soustraction scalaire de durées).
  - Auth & Sync : remplacer `allowed()` par **JWT Ed25519 (15m) + refresh rotatif (30j)**, activer `androidx-security-crypto` & `androidx-browser` (déjà dans `libs.versions.toml`), sync offline-first **LWW-Element-Set + tombstones + indexation fractionnaire (`position REAL`)**.

---

## 4. Pièges évités & Notes d'environnement critiques
1. **Proxy shell (`http_proxy=http://127.0.0.1:39407`) & Waydroid :** Toujours utiliser `curl --noproxy '*'`, `httpx.Client(trust_env=False)` ou Chromium `--no-proxy-server` pour joindre `http://127.0.0.1:8765`. Sous Waydroid (`192.168.240.112:5555`), `eth0` conserve `NET_CAPABILITY_VALIDATED` même après `svc wifi/data disable` (`A-10`).
2. **Prod Vercel (`https://spotiwoop.vercel.app`) :** `RELAY_URL`, `RELAY_SECRET`, `AUDIOMACK_TOKEN` et `AUDIOMACK_TOKEN_SECRET` absents ➔ téléchargements Web 100 % cassés (`W1`/`API-01`), liens HTTP IP bruts Waptrick exposés, `/api/radio?sources=audiomack` en 404 (`API-08`).
3. **Timeout `qq` (`tang.api.s01s.cn`) :** Expire systématiquement (`15s` Vercel / `8s` Android), bloquant `&loose=1` en Prod (`>= 10s`) et imposant 15s sur chaque `404` (doublé à `~30s` côté Web par retry `PlayerContext.load()`, `W4`).
4. **Ne pas filtrer aveuglément sur `audiomod == "yes"` :** L'officiel Audiomack `4781657` (*Lil Baby - Drip Too Hard*) porte `audiomod: "yes"` (`go_translit_and_loose_probe.json`). Il faut inspecter `url_slug` (`PN-(c)`) et prioriser `uploader.verified == "yes"`.
5. **Identifiants & fichiers Android :** `SearchParser.kt:47` émet `<id>` nu vs `sp:<id>` ailleurs (`A-01`/`MM-5`) ; `DownloadManager.kt:111,144` écrit un `:` littéral (`sp:<id>.m4a`, `A-03`) ; `SpotifyMetadataClient.base62ToGid()` crashe sur `sp:` (`A-38`).
6. **Pièges CJK :** ICU `"Any-Latin; Latin-ASCII"` lit les kanji japonais en Pinyin mandarin quand mêlés à des kanas (`A-08`) ; `cleanSongTitle()` (`A-02`) et `PlayerContext.jsx norm()` (`W2`) réduisent les titres CJK purs à `""` ; `!isCjk` / `!ContainsCJK` désactive la garde de mots en trop (`A-06`/`M8`) ; `KANA_MAP` contient `'む'`/`'べ'` au lieu de `'ム'`/`'ベ'`. Note `PN-(a)` : `translit.go:121` découpe un slice de len 1 mais le repli `kanaMap` `:126` rend quand même `"kkya"`/`"tcha"`.
7. **Angle mort tests & Service Worker :** Android `isReturnDefaultValues = true` met `Build.VERSION.SDK_INT == 0` (coupe ICU en JVM) et `StreamResolver`/`SpotDlMatcher` n'ont aucun test unitaire ; `api` et `cmd/resolve` Go n'ont pas de `*_test.go` ; `sw.js:88` n'exclut pas `/api/audio` (risque `Cache.put` sur `206`, `W3`).
8. **Auth `allowed()` (`server/server.go:84-89`) :** Contournable hors navigateur via `Sec-Fetch-Site: same-origin` (`API-04`) — impropre aux comptes/Jam R3.2.

---

## 5. Prochaines étapes exactes (`P0`–`P3`)

### `P0` — Correctifs immédiats de prod & stoppeurs de mauvaise musique
1. Configurer `RELAY_URL`, `RELAY_SECRET`, `AUDIOMACK_TOKEN`, `AUDIOMACK_TOKEN_SECRET` sur Vercel (`W1`, `API-01`, `API-08`).
2. Go `provider/audiomack.go:30,42` : utiliser `searchTerm(q)`, appliquer `sameRecording`, inspecter `t.URLSlug`, prioriser `uploader.verified == "yes"`, étendre `alteredMarkers`/`ALTERED` (`hz`, `tiktok`, `8d`, `sped`, `slowed`, CJK `翻唱`/`伴奏`/`dj版`/`live版`).
3. Borner `qq` à `3,5s` (ou désactiver via env), borner `LooseToleranceSec` à `12–15s`, bloquer le retry sur `404` dans `PlayerContext.jsx:101` (`API-02`, `M7`, `W4`).
4. Android : remplacer `cleanSongTitle()` (`PlayerViewModel.kt:623`) par `SongMatch.normalize()` + `seed.isNotEmpty()` (`A-02`) ; valider `ytsearch1` via `--dump-single-json` + `SongMatch` ou propager l'erreur Innertube (`A-04`) ; fenêtre de classement `StreamResolver.race()` (`A-05`) ; sécuriser `?am=<id>` (`server/server.go:265-273`, `PN-(b)`).

### `P1` (Phase 0 R3) — Prérequis canoniques & durcissement matching/caches/HTTP
5. Unifier `SearchParser.kt:47` -> `"sp:$id"` + migration `LocalLibraryStore`/`DownloadManager`/`TrackIdCache` (`A-01`) ; assainir `:` dans `DownloadManager.kt:111,144` (`sp_<id>.m4a`, `A-03`) ; strip `sp:` dans `SpotifyPreviewSource` (`A-13`) & `base62ToGid()` (`A-38`) ; corriger `SearchParser.kt:98` (`ownerV2.data.profile.name`, `A-37`), `SearchScreen.kt:206` (tap playlist -> `AlbumScreen`, `A-12`), `SettingsScreen.kt:108` (`BuildConfig.VERSION_NAME`, `A-29`).
6. Durcir `SpotDlMatcher` (porte artiste + CJK, `A-07`), `KANA_MAP` `'ム'`/`'ベ'` + supprimer contournement `!isCjk`/`!ContainsCJK` (`A-06`/`M8`), stop-words 3 car. contre `q.Artists` seul (`M4`), `TitleWords` multi-séparateurs (`M3`), câbler `StrictFeatured`/`MentionsFeatured` (`M5`), pénalité `duration == 0` (`M6`), fix `durationMs=0` buffering (`A-09`), TTL `TrackIdCache` (`A-14`), `404` sur `name:` (`A-11`/`API-05`), `norm()` Unicode (`W2`).
7. Exclure `/api/audio` de `sw.js:88` (`status === 200`, `W3`), corriger `AudioHandler` JSON/`204` (`API-06`), `405` `POST /api/lyrics` (`API-09`), `404` `/api/category` (`API-07`), `400` `/api/playlist?ref=sp:` (`API-08`), `translit.go:121` `runes[i+1:i+3]`, `relay/worker.js:42` (`RLY-01`).

### `P2` — Polissage UX, Paroles & Stabilité
8. Paroles & CJK : couper ICU Pinyin quand kanas+kanji coexistent (ou Kuromoji, `A-08`), sélecteur langue traduction (`A-21`), `switchSource`/`Genius` (`A-22`, `A-23`), `AppSettings.formatDisplay()` dans 9 vues (`A-30`).
9. UX Web & Android : `Shell.jsx` `.active` + lien `downloads` (`W5`), mobile `.np-actions` wrap (`W6`), `QueueDrawer` + `localStorage` (`W7`), `Search` & `Common.jsx` multi-artistes (`W8`), `LyricLine` `rAF` pause (`W9`) ; Android `Share` `ACTION_SEND` (`A-15`), `PlaybackMode.SHUFFLE` (`A-19`), `ColorExtractor` (`A-27`), `OfflineSkipper` (`A-10`), `OfflineCache` (`A-25`), `MiniPlayer` Next (`A-33`), `DownloadsScreen` (`A-34`), `LogCard` (`A-32`).

### `P3` (Phases 1–4) — Évolutions R3
10. **Phase 1 (R3.1) :** Parser URL/URI/`spotify.link` + `GET /api/url/resolve` + Intents Android ; `track(id)` ; pagination >50/>100/discographie ; `HashStore` auto-réparation + fallback `__NEXT_DATA__` + `SpotifyThrottle` ; Bookmarks Live (`SavedLinks`) + câblage Share.
11. **Phase 2 (R3.2 Auth & Sync) :** Worker Gateway + D1 + JWT Ed25519 + PKCE/Magic Link + `androidx-security-crypto`/`androidx-browser` + sync LWW/tombstones/fractional indexing + Handoff.
12. **Phase 3 (R3.2 Jam Core) :** Durable Object `JamRoom` (WS Hibernation + `ctx.storage` + `serializeAttachment`), horloge RTT + drift controller, `sourceHint` Cross-Source Alignment, file collaborative + karaoké live.
13. **Phase 4 (R3.2 Fun & Social) :** Blind Test, Aux Battle, Audio Roulette, Taste Match/Blend, réactions/commentaires timeline, salles publiques, `/u/:handle`, Lyrics Cards, Spotywoop Wrapped.
