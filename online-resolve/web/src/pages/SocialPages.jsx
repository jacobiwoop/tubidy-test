import { useEffect, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { loginAccount, logoutAccount, registerAccount, syncPullAndMerge, syncPush, useAuth } from '../auth';
import { usePlayer } from '../player/PlayerContext';

export function AccountPage() {
  const { user } = useAuth();
  const { notify } = usePlayer();
  const [mode, setMode] = useState('login'); // login | register
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const submit = async (e) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      if (mode === 'register') {
        await registerAccount(username, password, displayName || username);
        notify('Compte créé et bibliothèque synchronisée !');
      } else {
        await loginAccount(username, password);
        notify('Connecté ! Bibliothèque fusionnée.');
      }
      setPassword('');
    } catch (err) {
      setError(err.message || 'Erreur de connexion');
    } finally {
      setBusy(false);
    }
  };

  const doSync = async () => {
    setBusy(true);
    try {
      await syncPullAndMerge();
      await syncPush();
      notify('Bibliothèque synchronisée avec le serveur !');
    } catch (err) {
      setError(err.message || 'Échec de synchronisation');
    } finally {
      setBusy(false);
    }
  };

  if (user) {
    return (
      <div className="page" style={{ maxWidth: 520, margin: '24px auto', padding: '0 16px' }}>
        <h1 className="page-title">Mon compte Spotywoop</h1>
        <div style={{ background: '#181818', borderRadius: 14, padding: 20, marginTop: 16 }}>
          <div style={{ fontSize: 20, fontWeight: 700 }}>{user.displayName}</div>
          <div style={{ color: '#999', marginTop: 4 }}>@{user.username}</div>
          <p style={{ color: '#bbb', marginTop: 16, fontSize: 14 }}>
            Tes titres aimés, playlists et historiques sont synchronisés entre ton téléphone Android et le site Web.
          </p>
          {error && <div style={{ color: '#ff6b6b', marginTop: 12 }}>{error}</div>}
          <div style={{ display: 'flex', gap: 12, marginTop: 20, flexWrap: 'wrap' }}>
            <button type="button" className="btn btn-primary" disabled={busy} onClick={doSync}>
              {busy ? 'Synchronisation…' : 'Synchroniser maintenant'}
            </button>
            <button type="button" className="btn btn-ghost" onClick={() => { logoutAccount(); notify('Déconnecté.'); }}>
              Se déconnecter
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="page" style={{ maxWidth: 440, margin: '24px auto', padding: '0 16px' }}>
      <h1 className="page-title">{mode === 'login' ? 'Connexion' : 'Créer un compte'}</h1>
      <div style={{ display: 'flex', gap: 8, margin: '16px 0' }}>
        <button type="button" className={`btn ${mode === 'login' ? 'btn-primary' : 'btn-ghost'}`} onClick={() => { setMode('login'); setError(''); }}>
          Se connecter
        </button>
        <button type="button" className={`btn ${mode === 'register' ? 'btn-primary' : 'btn-ghost'}`} onClick={() => { setMode('register'); setError(''); }}>
          Inscription
        </button>
      </div>
      <form onSubmit={submit} style={{ background: '#181818', borderRadius: 14, padding: 20, display: 'flex', flexDirection: 'column', gap: 14 }}>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, color: '#bbb' }}>Pseudo (3-24 caractères)</span>
          <input value={username} onChange={(e) => setUsername(e.target.value)} required minLength={3} maxLength={24}
            placeholder="ex: aiko_music" style={{ padding: 12, borderRadius: 8, border: '1px solid #333', background: '#101010', color: '#fff' }} />
        </label>
        {mode === 'register' && (
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, color: '#bbb' }}>Nom affiché (Jam & profil)</span>
            <input value={displayName} onChange={(e) => setDisplayName(e.target.value)} maxLength={40}
              placeholder="ex: Aiko" style={{ padding: 12, borderRadius: 8, border: '1px solid #333', background: '#101010', color: '#fff' }} />
          </label>
        )}
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <span style={{ fontSize: 13, color: '#bbb' }}>Mot de passe (6+ caractères)</span>
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={6}
            placeholder="••••••••" style={{ padding: 12, borderRadius: 8, border: '1px solid #333', background: '#101010', color: '#fff' }} />
        </label>
        {error && <div style={{ color: '#ff6b6b', fontSize: 14 }}>{error}</div>}
        <button type="submit" className="btn btn-primary" disabled={busy}>
          {busy ? 'Patiente…' : (mode === 'login' ? 'Se connecter' : 'Créer mon compte')}
        </button>
      </form>
    </div>
  );
}

const REACTIONS = ['🔥', '❤️', '😭', '🕺', '⏭️'];

export function JamPage() {
  const { code: urlCode } = useParams();
  const navigate = useNavigate();
  const { user } = useAuth();
  const { current, status, time, playList, toggle, seek, notify } = usePlayer();

  const [name, setName] = useState(() => user?.displayName || localStorage.getItem('spotywoop.jam.name') || '');
  const [joinCode, setJoinCode] = useState(urlCode || '');
  const [roomCode, setRoomCode] = useState('');
  const [clientId, setClientId] = useState('');
  const [state, setState] = useState(null);
  const [reactions, setReactions] = useState([]);
  const [error, setError] = useState('');
  const [searchQ, setSearchQ] = useState('');
  const [searchHits, setSearchHits] = useState([]);

  const wsRef = useRef(null);
  const lastRemoteTrackId = useRef('');

  useEffect(() => {
    if (user?.displayName && !name) setName(user.displayName);
  }, [user, name]);

  useEffect(() => {
    return () => {
      if (wsRef.current) wsRef.current.close();
    };
  }, []);

  const connect = (code, cid = '') => {
    const cleanCode = code.replace(/\D/g, '').slice(0, 6);
    if (cleanCode.length !== 6) {
      setError('Entre un code à 6 chiffres.');
      return;
    }
    const nick = (name || user?.displayName || 'Invité').trim();
    localStorage.setItem('spotywoop.jam.name', nick);
    setError('');
    if (wsRef.current) wsRef.current.close();

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const qs = new URLSearchParams({ code: cleanCode, name: nick });
    if (cid) qs.set('clientId', cid);
    const ws = new WebSocket(`${proto}//${window.location.host}/api/jam/ws?${qs.toString()}`);
    wsRef.current = ws;

    ws.onopen = () => {
      setRoomCode(cleanCode);
      navigate(`/jam/${cleanCode}`, { replace: true });
    };
    ws.onmessage = (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.type === 'welcome') {
        setClientId(msg.clientId);
      } else if (msg.type === 'state') {
        const st = msg.state;
        setState(st);
        if (st.track && st.track.id && st.track.id !== lastRemoteTrackId.current) {
          lastRemoteTrackId.current = st.track.id;
          playList([{
            id: st.track.id,
            title: st.track.title,
            artist: st.track.artist,
            album: st.track.album || '',
            duration: Math.round((st.track.durationMs || 0) / 1000),
            image: st.track.image || '',
          }], 0, { label: `Jam ${st.code}`, continuous: false });
        }
      } else if (msg.type === 'reaction') {
        const item = { id: `${msg.ts}-${Math.random()}`, emoji: msg.emoji, from: msg.from };
        setReactions((prev) => [...prev.slice(-8), item]);
        setTimeout(() => setReactions((prev) => prev.filter((x) => x.id !== item.id)), 3000);
      }
    };
    ws.onerror = () => setError('Impossible de rejoindre ce Jam (code invalide ou expiré).');
    ws.onclose = () => { wsRef.current = null; };
  };

  const createJam = async () => {
    setError('');
    try {
      const initTrack = current ? {
        id: current.id,
        title: current.title,
        artist: current.artist,
        album: current.album || '',
        durationMs: (current.duration || 0) * 1000,
        image: current.image || '',
        addedBy: name || user?.displayName || 'Hôte',
      } : null;
      const res = await fetch('/api/jam/create', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ track: initTrack }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || 'Création impossible');
      connect(data.code, data.hostId);
    } catch (err) {
      setError(err.message);
    }
  };

  const send = (payload) => {
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify(payload));
    }
  };

  const leave = () => {
    if (wsRef.current) wsRef.current.close();
    setRoomCode('');
    setState(null);
    navigate('/jam', { replace: true });
  };

  const doSearch = async (e) => {
    e.preventDefault();
    if (!searchQ.trim()) return;
    const res = await fetch(`/api/search?q=${encodeURIComponent(searchQ.trim())}`);
    const data = await res.json().catch(() => ({}));
    setSearchHits((data.tracks || []).slice(0, 6));
  };

  if (!roomCode || !state) {
    return (
      <div className="page" style={{ maxWidth: 500, margin: '24px auto', padding: '0 16px' }}>
        <h1 className="page-title">Jam — Écoute synchronisée</h1>
        <p style={{ color: '#aaa', marginTop: 8 }}>
          Écoute la même musique en même temps avec tes amis (Android &amp; Web) grâce à un code à 6 chiffres.
        </p>
        <div style={{ background: '#181818', borderRadius: 14, padding: 20, marginTop: 18, display: 'flex', flexDirection: 'column', gap: 14 }}>
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, color: '#bbb' }}>Ton pseudo dans le Jam</span>
            <input value={name} onChange={(e) => setName(e.target.value)} placeholder="ex: Aiko"
              style={{ padding: 12, borderRadius: 8, border: '1px solid #333', background: '#101010', color: '#fff' }} />
          </label>
          <button type="button" className="btn btn-primary" onClick={createJam}>
            Créer un nouveau Jam (code 6 chiffres)
          </button>
          <div style={{ borderTop: '1px solid #282828', paddingTop: 14, display: 'flex', gap: 8 }}>
            <input value={joinCode} onChange={(e) => setJoinCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
              placeholder="Code à 6 chiffres (ex: 482917)" inputMode="numeric" maxLength={6}
              style={{ flex: 1, padding: 12, borderRadius: 8, border: '1px solid #333', background: '#101010', color: '#fff', letterSpacing: 3, fontWeight: 700 }} />
            <button type="button" className="btn btn-ghost" onClick={() => connect(joinCode)}>Rejoindre</button>
          </div>
          {error && <div style={{ color: '#ff6b6b', fontSize: 14 }}>{error}</div>}
        </div>
      </div>
    );
  }

  const isHost = clientId && state.hostId === clientId;

  return (
    <div className="page" style={{ maxWidth: 680, margin: '24px auto', padding: '0 16px' }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 12 }}>
        <div>
          <div style={{ fontSize: 12, color: '#1ed760', fontWeight: 700, letterSpacing: 1 }}>JAM EN DIRECT</div>
          <h1 className="page-title" style={{ letterSpacing: 4, marginTop: 2 }}>Code : {state.code}</h1>
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <button type="button" className="btn btn-ghost" onClick={() => { navigator.clipboard?.writeText(state.code); notify(`Code ${state.code} copié !`); }}>
            Copier le code
          </button>
          <button type="button" className="btn btn-ghost" onClick={leave}>Quitter</button>
        </div>
      </div>

      {/* Membres + réactions */}
      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginTop: 14 }}>
        {(state.members || []).map((m) => (
          <span key={m.id} style={{ background: '#222', padding: '6px 12px', borderRadius: 999, fontSize: 13 }}>
            {m.isHost ? '👑 ' : '🎧 '}{m.name}
          </span>
        ))}
      </div>

      {reactions.length > 0 && (
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginTop: 12 }}>
          {reactions.map((r) => (
            <span key={r.id} style={{ background: '#1db95422', border: '1px solid #1db95466', padding: '4px 10px', borderRadius: 999, fontSize: 14 }}>
              {r.emoji} {r.from}
            </span>
          ))}
        </div>
      )}

      {/* Morceau en cours & contrôles */}
      <div style={{ background: '#181818', borderRadius: 14, padding: 18, marginTop: 16 }}>
        <div style={{ fontSize: 12, color: '#999', marginBottom: 8 }}>EN LECTURE SYNCHRONISÉE</div>
        {state.track ? (
          <div style={{ display: 'flex', alignItems: 'center', gap: 14 }}>
            {state.track.image && <img src={state.track.image} alt="" style={{ width: 64, height: 64, borderRadius: 8, objectFit: 'cover' }} />}
            <div style={{ flex: 1 }}>
              <div style={{ fontWeight: 700, fontSize: 17 }}>{state.track.title}</div>
              <div style={{ color: '#aaa', fontSize: 14 }}>{state.track.artist}</div>
              {state.track.addedBy && <div style={{ color: '#1ed760', fontSize: 12, marginTop: 2 }}>Ajouté par {state.track.addedBy}</div>}
            </div>
          </div>
        ) : (
          <div style={{ color: '#888' }}>Aucun titre en cours — ajoute un morceau ci-dessous !</div>
        )}

        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginTop: 14, alignItems: 'center' }}>
          <button type="button" className="btn btn-primary" onClick={() => {
            const posMs = Math.round((time || 0) * 1000);
            send({ type: status === 'playing' ? 'pause' : 'play', positionMs: posMs });
            toggle();
          }}>
            {status === 'playing' ? 'Pause (tous)' : 'Lecture (tous)'}
          </button>
          <button type="button" className="btn btn-ghost" onClick={() => send({ type: 'next' })} disabled={!state.queue?.length}>
            Suivant ⏭️
          </button>
          <button type="button" className="btn btn-ghost" onClick={() => {
            if (state.positionMs >= 0) seek(state.positionMs / 1000);
            notify('Position resynchronisée !');
          }}>
            Recaler
          </button>
          {isHost && (
            <button type="button" className="btn btn-ghost" onClick={() => send({ type: 'toggle_host_only', hostOnly: !state.hostOnly })}>
              {state.hostOnly ? '🔒 Hôte seul' : '🔓 Tout le monde DJ'}
            </button>
          )}
        </div>

        <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
          {REACTIONS.map((em) => (
            <button key={em} type="button" className="btn btn-ghost" style={{ padding: '6px 12px', fontSize: 18 }}
              onClick={() => send({ type: 'reaction', emoji: em })}>
              {em}
            </button>
          ))}
        </div>
      </div>

      {/* Ajouter un titre au Jam */}
      <div style={{ background: '#181818', borderRadius: 14, padding: 18, marginTop: 16 }}>
        <div style={{ fontWeight: 700, marginBottom: 10 }}>Ajouter un titre au Jam</div>
        <form onSubmit={doSearch} style={{ display: 'flex', gap: 8 }}>
          <input value={searchQ} onChange={(e) => setSearchQ(e.target.value)} placeholder="Rechercher un titre ou artiste…"
            style={{ flex: 1, padding: 10, borderRadius: 8, border: '1px solid #333', background: '#101010', color: '#fff' }} />
          <button type="submit" className="btn btn-primary">Chercher</button>
        </form>
        {searchHits.length > 0 && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, marginTop: 12 }}>
            {searchHits.map((t) => (
              <div key={t.id} style={{ display: 'flex', alignItems: 'center', gap: 10, background: '#121212', padding: 8, borderRadius: 8 }}>
                {t.image && <img src={t.image} alt="" style={{ width: 40, height: 40, borderRadius: 6 }} />}
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div style={{ fontWeight: 600, fontSize: 14 }}>{t.title}</div>
                  <div style={{ color: '#999', fontSize: 12 }}>{t.artist}</div>
                </div>
                <button type="button" className="btn btn-ghost" onClick={() => {
                  send({ type: 'queue_add', track: { id: t.id, title: t.title, artist: t.artist, album: t.album || '', durationMs: (t.duration || 0) * 1000, image: t.image || '' } });
                  notify(`« ${t.title} » ajouté au Jam !`);
                }}>+ File</button>
                <button type="button" className="btn btn-primary" onClick={() => {
                  send({ type: 'set_track', track: { id: t.id, title: t.title, artist: t.artist, album: t.album || '', durationMs: (t.duration || 0) * 1000, image: t.image || '' } });
                }}>Lire</button>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* File d'attente collaborative */}
      <div style={{ background: '#181818', borderRadius: 14, padding: 18, marginTop: 16 }}>
        <div style={{ fontWeight: 700, marginBottom: 10 }}>File du Jam ({state.queue?.length || 0})</div>
        {(state.queue || []).length === 0 ? (
          <div style={{ color: '#888', fontSize: 14 }}>La file est vide.</div>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            {state.queue.map((t, idx) => (
              <div key={`${t.id}-${idx}`} style={{ display: 'flex', alignItems: 'center', gap: 10, padding: '6px 0', borderBottom: '1px solid #242424' }}>
                <span style={{ color: '#777', width: 20 }}>{idx + 1}</span>
                <div style={{ flex: 1 }}>
                  <div style={{ fontWeight: 600, fontSize: 14 }}>{t.title}</div>
                  <div style={{ color: '#999', fontSize: 12 }}>{t.artist}{t.addedBy ? ` · par ${t.addedBy}` : ''}</div>
                </div>
                <button type="button" className="btn btn-ghost" onClick={() => send({ type: 'queue_remove', index: idx })}>✕</button>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
