// Shared RPC + helper layer for every page. Only runtime dependency
// is Adena (injected by its browser extension on the window); all
// data fetches go through the Tendermint JSON-RPC abci_query endpoint.
import { RPC_ENDPOINT, RPC_FALLBACKS, REALM, CHAIN_ID } from './config.js';

let reqId = 0;
// Endpoints are tried in order; a working mirror stays sticky for the
// rest of the session so we don't ping a dead primary on every request.
const ENDPOINTS = [RPC_ENDPOINT, ...(RPC_FALLBACKS || [])];
let activeIdx = 0;

// rpc posts a JSON-RPC 2.0 request to the Tendermint endpoint. On any
// network / HTTP failure it walks RPC_FALLBACKS before giving up.
async function rpc(method, params) {
  reqId += 1;
  const body = JSON.stringify({ jsonrpc: '2.0', id: reqId, method, params });
  let lastErr;
  for (let hop = 0; hop < ENDPOINTS.length; hop++) {
    const idx = (activeIdx + hop) % ENDPOINTS.length;
    try {
      const r = await fetch(ENDPOINTS[idx], {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body,
      });
      if (!r.ok) throw new Error(`rpc http ${r.status}`);
      const parsed = await r.json();
      if (parsed.error) throw new Error(`rpc: ${parsed.error.message || parsed.error.code}`);
      activeIdx = idx;
      return parsed.result;
    } catch (e) {
      lastErr = e;
    }
  }
  throw lastErr || new Error('rpc: all endpoints failed');
}

// abciQuery wraps rpc('abci_query', ...) for the vm/* reads.
async function abciQuery(path, data) {
  const b64 = base64encode(new TextEncoder().encode(data));
  const r = await rpc('abci_query', { path, data: b64, height: '0', prove: false });
  const resp = (r.response && r.response.ResponseBase) || {};
  if (resp.Error) throw new Error(`abci: ${resp.Log || 'error'}`);
  if (!resp.Data) return '';
  return new TextDecoder().decode(base64decode(resp.Data));
}

// qEval returns the raw qeval envelope string; qEvalJSON parses it as
// the JSON the Ariadne realm always emits.
export async function qEval(expr) {
  return abciQuery('vm/qeval', `${REALM}.${expr}`);
}
export async function qEvalJSON(expr) {
  const raw = await qEval(expr);
  return parseQEvalJSON(raw);
}

// qeval returns strings as the Go-literal envelope `("..." string)`.
// Unwrap it and JSON-parse; if the inner body is "null" we return null.
export function parseQEvalJSON(raw) {
  if (!raw) return null;
  let s = raw.trim();
  s = s.replace(/^\(/, '').replace(/\s*string\)$/, '').trim();
  if (s === 'null' || s === '"null"') return null;
  // Now s is a Go-quoted string: "..." where inner JSON is escaped.
  // JSON.parse handles the same escapes.
  const inner = JSON.parse(s);
  return JSON.parse(inner);
}

function base64encode(bytes) {
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin);
}
function base64decode(s) {
  const bin = atob(s);
  const u = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) u[i] = bin.charCodeAt(i);
  return u;
}

// --- Adena wallet ---------------------------------------------------------

export function hasAdena() {
  return typeof window !== 'undefined' && !!window.adena;
}

export async function connectAdena() {
  if (!hasAdena()) throw new Error('Adena wallet not detected');
  const r = await window.adena.AddEstablish('Ariadne');
  if (r.status !== 'success' && r.status !== 'already_connected') {
    throw new Error(`Adena: ${r.message || r.status}`);
  }
  const acc = await window.adena.GetAccount();
  if (acc.status !== 'success') throw new Error('Adena: no account');
  return acc.data;
}

export async function callFunc(funcName, args) {
  if (!hasAdena()) throw new Error('Adena wallet not detected');
  const payload = {
    messages: [{
      type: '/vm.m_call',
      value: {
        caller: '',
        send: '',
        pkg_path: REALM,
        func: funcName,
        args,
      },
    }],
    gasFee: 1000000,
    gasWanted: 5000000,
  };
  const r = await window.adena.DoContract(payload);
  if (r.status !== 'success') throw new Error(`Adena: ${r.message || r.status}`);
  return r;
}

// --- misc helpers ---------------------------------------------------------

export function shortAddr(a) {
  if (!a) return '';
  return a.length > 14 ? `${a.slice(0, 6)}…${a.slice(-4)}` : a;
}

export function fmtNumber(n) {
  return new Intl.NumberFormat('en-US').format(n);
}

export function esc(s) {
  return String(s ?? '').replace(/[&<>"]/g, c => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;',
  }[c]));
}

// isStdlib mirrors realm/ariadne/versions.gno: stdlib imports have no
// dot in their first path segment ("strings", "chain" are stdlib;
// "gno.land/..." is not).
export function isStdlib(imp) {
  if (!imp) return false;
  const i = imp.indexOf('/');
  const first = i < 0 ? imp : imp.slice(0, i);
  return !first.includes('.');
}

// fetchSuggestionIndex pulls a de-duplicated list of indexed package
// paths from the realm. There is no AllPackages() so we union two cheap
// reads: MostImported (everything someone imports) and NewVersions
// (each family's latest member). Covers virtually every indexed path.
// Cached in memory for the life of the page.
let _suggestionIndex = null;
let _suggestionInFlight = null;
export async function fetchSuggestionIndex() {
  if (_suggestionIndex) return _suggestionIndex;
  if (_suggestionInFlight) return _suggestionInFlight;
  _suggestionInFlight = (async () => {
    const [mi, nv] = await Promise.all([
      qEvalJSON('MostImported(500)').catch(() => []),
      qEvalJSON('NewVersions(500)').catch(() => []),
    ]);
    const set = new Set();
    for (const r of (mi || [])) {
      if (r?.path && !isStdlib(r.path)) set.add(r.path);
    }
    for (const r of (nv || [])) {
      // NewVersions rows carry {family, to}: the latest member path is
      // family + "/v" + to.
      if (r?.family) set.add(`${r.family}/v${r.to ?? 0}`);
    }
    _suggestionIndex = [...set].sort();
    return _suggestionIndex;
  })();
  return _suggestionInFlight;
}

// filterSuggestions returns up to `limit` paths that contain `q`
// (case-insensitive). Exact-prefix matches rank above substring hits.
export function filterSuggestions(paths, q, limit = 8) {
  const needle = (q || '').trim().toLowerCase();
  if (!needle) return [];
  const prefix = [];
  const sub = [];
  for (const p of paths) {
    const lc = p.toLowerCase();
    if (lc.startsWith(needle)) prefix.push(p);
    else if (lc.includes(needle)) sub.push(p);
    if (prefix.length + sub.length >= limit * 3) break;
  }
  return [...prefix, ...sub].slice(0, limit);
}

export function getQueryParam(name) {
  return new URLSearchParams(window.location.search).get(name);
}

export function renderHeader(active) {
  const nav = [
    ['Explore', 'index.html'],
    ['Graph', 'graph.html'],
    ['Watchlist', 'watchlist.html'],
    ['CLI', 'index.html#cli'],
  ];
  const links = nav.map(([label, href]) =>
    `<a href="${href}"${active === label ? ' class="active"' : ''}>${label}</a>`).join('');
  const el = document.querySelector('header.site-header');
  if (!el) return;
  el.innerHTML = `
    <div class="container">
      <a class="brand" href="index.html">
        <img src="assets/mark.svg" alt=""/>
        Ariadne
      </a>
      <nav class="nav">${links}</nav>
      <div class="header-right">
        <span class="pill"><span class="dot"></span>${esc(CHAIN_ID)}</span>
        <span id="wallet"><button class="btn secondary small" id="connect">Connect wallet</button></span>
      </div>
    </div>`;
  const btn = document.getElementById('connect');
  btn?.addEventListener('click', async () => {
    try {
      const acc = await connectAdena();
      const w = document.getElementById('wallet');
      w.innerHTML = `<span class="mono muted">${esc(shortAddr(acc.address))}</span>`;
    } catch (e) {
      alert(String(e.message || e));
    }
  });
}
