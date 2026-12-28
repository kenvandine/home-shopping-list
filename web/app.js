import * as list from './list.js';

const $ = (id) => document.getElementById(id);

// h builds an element. Text goes in as text, never as markup.
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'checked') el.checked = v;
    else el.setAttribute(k, v);
  }
  el.append(...kids.filter(Boolean));
  return el;
}

function row(item) {
  return h('li', {},
    h('label', {},
      h('input', { type: 'checkbox', id: `got-${item.id}`, checked: item.checked, onchange: () => check(item) }),
      h('span', { class: 'what' }, item.name),
      item.quantity && h('span', { class: 'much' }, item.quantity)),
    h('button', { type: 'button', class: 'more', id: `more-${item.id}`, 'aria-label': `Edit ${item.name}`, onclick: () => edit(item) }, h('i', {})));
}

function draw() {
  const focused = document.activeElement?.id;
  const { saved, waiting, online, loaded } = list.state;
  const all = list.items();
  const want = all.filter((i) => !i.checked);
  const got = all.filter((i) => i.checked).reverse();
  if (saved.name) {
    $('name').textContent = saved.name;
    document.title = saved.name;
  }
  $('count').textContent = want.length ? `${want.length} to get` : '';

  // An item added offline has no section until the server picks one.
  const groups = [{ id: '', name: 'Just added' }, ...saved.sections]
    .map((s) => ({ ...s, items: want.filter((i) => i.section === s.id) }))
    .filter((s) => s.items.length);
  $('list').replaceChildren(...groups.map((s) => h('section', {}, h('h2', {}, s.name), h('ul', {}, ...s.items.map(row)))));
  $('got').replaceChildren(...got.map(row));
  $('basket').hidden = !got.length;
  $('empty').hidden = want.length > 0 || !(loaded || saved.name);

  $('offline').hidden = online;
  const n = waiting.length;
  $('offline').textContent = `Can't reach the list right now. ${n ? `${n} ${n === 1 ? 'change' : 'changes'} will be sent later.` : 'You can still use it here.'}`;
  if (focused && document.activeElement?.id !== focused) $(focused)?.focus({ preventScroll: true });
}

let undoing;
let hide;
function say(text, undo) {
  $('said').textContent = text;
  $('undo').hidden = !undo;
  undoing = undo;
  $('toast').hidden = false;
  clearTimeout(hide);
  hide = setTimeout(() => { $('toast').hidden = true; }, 6000);
}
$('undo').addEventListener('click', () => { $('toast').hidden = true; undoing?.(); });

function check(item) {
  list.change(item.id, { checked: !item.checked });
  if (!item.checked) say(`In the basket: ${item.name}`, () => list.change(item.id, { checked: false }));
}

// "2 lemons" and "500 g flour" start with a quantity.
const amount = /^(\d+(?:[.,/]\d+)?(?:\s?(?:x|kg|g|mg|lbs?|oz|l|ml|dozen|packs?|bags?|cans?|tins?|bottles?|boxes|box|jars?|cartons?|bunch|bunches))?)\s+(?:of\s+)?(\S.*)$/i;

function put(name, quantity = '') {
  const have = list.find(name);
  if (!have) { list.add(name, quantity); return; }
  const fields = {};
  if (have.checked) fields.checked = false;
  if (quantity && quantity !== have.quantity) fields.quantity = quantity;
  if (Object.keys(fields).length) list.change(have.id, fields);
  else say(`Already on the list: ${have.name}`);
}

$('add').addEventListener('submit', (e) => {
  e.preventDefault();
  const text = $('what').value.trim().replace(/\s+/g, ' ');
  if (!text) return;
  const m = amount.exec(text);
  if (m) put(m[2][0].toUpperCase() + m[2].slice(1), m[1]); else put(text);
  $('what').value = '';
  suggest();
});

function suggest() {
  const typed = $('what').value.trim().toLowerCase();
  const m = amount.exec(typed);
  const words = (m ? m[2] : typed).split(' ').filter(Boolean);
  const listed = new Set(list.items().filter((i) => !i.checked).map((i) => i.name.toLowerCase()));
  const found = words.length ? list.state.saved.suggestions.filter((s) => {
    const name = s.name.toLowerCase();
    return !listed.has(name) && words.every((w) => name.split(' ').some((n) => n.startsWith(w)));
  }).slice(0, 8) : [];
  $('ideas').hidden = !found.length;
  $('ideas').replaceChildren(...found.map((s) => h('button', {
    type: 'button',
    onclick: () => {
      put(s.name, m ? m[1] : '');
      $('what').value = '';
      $('what').focus();
      suggest();
    },
  }, s.name)));
}
$('what').addEventListener('input', suggest);

$('clear').addEventListener('click', () => {
  const got = list.items().filter((i) => i.checked);
  list.remove(got);
  say(got.length === 1 ? 'Cleared 1 item' : `Cleared ${got.length} items`, () => list.restore(got));
});

let editing;
function edit(item) {
  editing = item;
  $('edit-name').value = item.name;
  $('edit-quantity').value = item.quantity;
  const sections = [...list.state.saved.sections];
  if (!item.section) sections.unshift({ id: '', name: 'Choose for me' });
  $('edit-section').replaceChildren(...sections.map((s) => h('option', { value: s.id }, s.name)));
  $('edit-section').value = item.section;
  $('edit').showModal();
}
$('edit-form').addEventListener('submit', () => {
  const now = {
    name: $('edit-name').value.trim().replace(/\s+/g, ' '),
    quantity: $('edit-quantity').value.trim(),
    section: $('edit-section').value,
  };
  const fields = Object.fromEntries(Object.entries(now).filter(([k, v]) => v !== editing[k]));
  if (!fields.name) delete fields.name;
  if (Object.keys(fields).length) list.change(editing.id, fields);
});
$('cancel').addEventListener('click', () => $('edit').close());
$('edit').addEventListener('click', (e) => { if (e.target === $('edit')) $('edit').close(); });
$('remove').addEventListener('click', () => {
  const item = editing;
  $('edit').close();
  list.remove([item]);
  say(`Removed ${item.name}`, () => list.restore([item]));
});

list.onChange(draw);
list.onNews((text) => say(text));
draw();
list.begin();

// Chrome and Edge say when the page can be installed. Safari on iPhone and iPad
// never does, so people there are told where to look.
let installer;
addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault();
  installer = e;
  $('install').hidden = false;
});
addEventListener('appinstalled', () => { $('install').hidden = true; });
$('install-now').addEventListener('click', async () => {
  $('install').hidden = true;
  await installer.prompt(); // it can be used only once; the browser offers it again later
});
if ('standalone' in navigator && !navigator.standalone && isSecureContext) {
  $('how').textContent = 'To keep the list on your home screen, tap Share, then Add to Home Screen.';
  $('install-now').hidden = true;
  $('install').hidden = false;
}

// Browsers allow this only over HTTPS, or on the machine itself.
navigator.serviceWorker?.register('sw.js').catch(() => {});
