import { useSyncExternalStore } from 'react';

const KEY_TOKEN = 'spotywoop.auth.token';
const KEY_USER = 'spotywoop.auth.user';
const KEY_LIB = 'spotywoop.library.v1';

const listeners = new Set();
let snapshot = loadInitial();

function loadInitial() {
  try {
    const token = localStorage.getItem(KEY_TOKEN) || '';
    const user = JSON.parse(localStorage.getItem(KEY_USER) || 'null');
    return { token, user };
  } catch {
    return { token: '', user: null };
  }
}

function emit() {
  for (const fn of listeners) fn();
}

function setAuth(token, user) {
  snapshot = { token, user };
  if (token && user) {
    localStorage.setItem(KEY_TOKEN, token);
    localStorage.setItem(KEY_USER, JSON.stringify(user));
  } else {
    localStorage.removeItem(KEY_TOKEN);
    localStorage.removeItem(KEY_USER);
  }
  emit();
}

export function useAuth() {
  return useSyncExternalStore(
    (cb) => { listeners.add(cb); return () => listeners.delete(cb); },
    () => snapshot,
  );
}

export function getAuth() {
  return snapshot;
}

async function authFetch(path, opts = {}) {
  const headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) };
  if (snapshot.token) headers.Authorization = `Bearer ${snapshot.token}`;
  const res = await fetch(path, { ...opts, headers });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `Erreur HTTP ${res.status}`);
  return data;
}

export async function registerAccount(username, password, displayName) {
  const data = await authFetch('/api/auth/register', {
    method: 'POST',
    body: JSON.stringify({ username, password, displayName }),
  });
  setAuth(data.token, data.user);
  await syncPush().catch(() => {});
  return data.user;
}

export async function loginAccount(username, password) {
  const data = await authFetch('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  });
  setAuth(data.token, data.user);
  await syncPullAndMerge().catch(() => {});
  return data.user;
}

export function logoutAccount() {
  setAuth('', null);
}

export async function syncPush() {
  if (!snapshot.token) return null;
  let lib = {};
  try {
    lib = JSON.parse(localStorage.getItem(KEY_LIB) || '{}');
  } catch {
    lib = {};
  }
  return authFetch('/api/sync', {
    method: 'PUT',
    body: JSON.stringify({ data: lib }),
  });
}

export async function syncPullAndMerge() {
  if (!snapshot.token) return null;
  const remote = await authFetch('/api/sync');
  if (!remote?.data || typeof remote.data !== 'object') return remote;
  let local = {};
  try {
    local = JSON.parse(localStorage.getItem(KEY_LIB) || '{}');
  } catch {
    local = {};
  }
  const mergeById = (a = [], b = []) => {
    const map = new Map();
    for (const item of [...a, ...b]) {
      if (item && item.id) map.set(item.id, item);
    }
    return Array.from(map.values());
  };
  const merged = {
    ...remote.data,
    ...local,
    liked: mergeById(remote.data.liked, local.liked),
    recent: mergeById(remote.data.recent, local.recent).slice(0, 60),
    playlists: mergeById(remote.data.playlists, local.playlists),
  };
  localStorage.setItem(KEY_LIB, JSON.stringify(merged));
  await authFetch('/api/sync', {
    method: 'PUT',
    body: JSON.stringify({ data: merged }),
  }).catch(() => {});
  return merged;
}
