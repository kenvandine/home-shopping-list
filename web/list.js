// The list as this device sees it: the server's last answer plus the changes
// made here that have not reached it yet. Shops have poor signal, so both are
// kept on the device and changes are sent when the server can be reached.

const API = 'api/v1/';
const memory = {}; // used if the browser will not store anything

function load(key, def) {
  try { return JSON.parse(localStorage.getItem(key)) ?? def; } catch { return memory[key] ?? def; }
}
function save(key, value) {
  memory[key] = value;
  try { localStorage.setItem(key, JSON.stringify(value)); } catch { /* memory will do */ }
}

export const state = {
  saved: load('saved', { items: [], sections: [], suggestions: [], name: '' }),
  waiting: load('waiting', []), // changes to send, oldest first
  online: true,
  loaded: false, // whether the server has answered since the page opened
};

const listeners = [];
export const onChange = (f) => listeners.push(f);
let tell = () => {};
export const onNews = (f) => { tell = f; };
const changed = () => listeners.forEach((f) => f());

// apply returns items with one change made.
function apply(items, c) {
  switch (c.do) {
    case 'add': return items.some((i) => i.id === c.item.id) ? items : [...items, c.item];
    case 'change': return items.map((i) => (i.id === c.id ? { ...i, ...c.fields } : i));
    case 'remove': return items.filter((i) => i.id !== c.id);
    default: return items;
  }
}

export const items = () => state.waiting.reduce(apply, state.saved.items);

const same = (a, b) => a.trim().toLowerCase() === b.trim().toLowerCase();
export const find = (name) => items().find((i) => same(i.name, name));

// randomUUID is missing on plain HTTP, which is how a home network is used.
const newID = () => Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, '0')).join('');

function queue(...changes) {
  state.waiting = [...load('waiting', []), ...changes];
  save('waiting', state.waiting);
  changed();
  sync();
}

export function add(name, quantity) {
  const known = state.saved.suggestions.find((s) => same(s.name, name));
  queue({ do: 'add', item: { id: newID(), name, quantity, section: known?.section ?? '', checked: false } });
}
export const change = (id, fields) => queue({ do: 'change', id, fields });
export const remove = (list) => queue(...list.map((i) => ({ do: 'remove', id: i.id })));
export const restore = (list) => queue(...list.map((item) => ({ do: 'add', item })));

class Refused extends Error {}

async function ask(method, path, body) {
  const r = await fetch(API + path, {
    method,
    headers: body && { 'Content-Type': 'application/json' },
    body: body && JSON.stringify(body),
    signal: AbortSignal.timeout(10000),
  });
  if (r.status === 204) return null;
  const json = (r.headers.get('Content-Type') || '').startsWith('application/json');
  // Anything else is a proxy or a sign-in page speaking, not the list.
  if (r.status >= 500 || !json) throw new Error(`no proper answer (${r.status})`);
  const v = await r.json();
  if (!r.ok) throw Object.assign(new Refused(v.error), { status: r.status });
  return v;
}

async function send(c) {
  if (c.do === 'add') {
    const { id, name, quantity, section, checked } = c.item;
    const body = { id, name, checked };
    if (quantity) body.quantity = quantity;
    if (section && c.item.created_at) body.section = section; // put back as it was
    return ask('POST', 'items', body);
  }
  if (c.do === 'change') return ask('PATCH', `items/${encodeURIComponent(c.id)}`, c.fields);
  return ask('DELETE', `items/${encodeURIComponent(c.id)}`);
}

// sendWaiting sends each change in turn. One that fails for want of a server
// stays; one that the server refuses is dropped, since it never will succeed.
async function sendWaiting() {
  for (;;) {
    state.waiting = load('waiting', []);
    const c = state.waiting[0];
    if (!c) return;
    let after = apply(state.saved.items, c);
    let rename;
    try {
      const v = await send(c);
      if (v?.item) {
        after = [...after.filter((i) => i.id !== v.item.id && i.id !== c.item?.id), v.item];
        if (c.do === 'add' && v.item.id !== c.item.id) {
          // The server had it under another id, so later changes mean that one.
          rename = { from: c.item.id, to: v.item.id };
          if (v.result === 'exists') tell(`Already on the list: ${v.item.name}`);
        }
      }
    } catch (e) {
      if (!(e instanceof Refused)) throw e;
      after = state.saved.items;
      if (e.status !== 404) tell(e.message[0].toUpperCase() + e.message.slice(1));
    }
    state.saved = { ...state.saved, items: after };
    save('saved', state.saved);
    state.waiting = load('waiting', []).slice(1)
      .map((w) => (rename && w.id === rename.from ? { ...w, id: rename.to } : w));
    save('waiting', state.waiting);
    changed();
  }
}

async function refresh() {
  const [list, past, sections, about] = await Promise.all([
    ask('GET', 'items'), ask('GET', 'suggestions?limit=500'), ask('GET', 'sections'), ask('GET', 'about'),
  ]);
  state.saved = { items: list.items, suggestions: past.suggestions, sections: sections.sections, name: about.name };
  save('saved', state.saved);
}

// Only one tab at a time may send, or a change could go twice.
const alone = (f) => (navigator.locks ? navigator.locks.request('sync', f) : f());

let running = false;
let again = false;
let retry;

export async function sync() {
  if (running) { again = true; return; }
  running = true;
  clearTimeout(retry);
  do {
    again = false;
    try {
      await alone(async () => { await sendWaiting(); await refresh(); });
      state.online = true;
      state.loaded = true;
    } catch {
      state.online = false;
    }
    changed();
  } while (again && state.online);
  running = false;
  if (!state.online) retry = setTimeout(sync, 8000);
}

let events;
function listen() {
  events?.close();
  events = new EventSource(`${API}events`);
  events.addEventListener('change', sync); // also comes once on connecting
  events.onerror = () => {
    // The browser reconnects by itself unless a proxy answered instead.
    if (events.readyState === EventSource.CLOSED) setTimeout(() => { if (!document.hidden) listen(); }, 8000);
    sync();
  };
}

export function begin() {
  sync();
  listen();
  addEventListener('online', sync);
  addEventListener('storage', (e) => {
    if (e.key !== 'waiting' && e.key !== 'saved') return;
    state.waiting = load('waiting', []);
    state.saved = load('saved', state.saved);
    changed();
  });
  document.addEventListener('visibilitychange', () => {
    // A phone back from a pocket may hold a connection that died quietly.
    if (document.hidden) events?.close(); else { sync(); listen(); }
  });
}
