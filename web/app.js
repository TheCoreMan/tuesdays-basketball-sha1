'use strict';

const icons = {
  court: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M12 5v14M3 9h4v6H3m18-6h-4v6h4"/><circle cx="12" cy="12" r="2.5"/>',
  users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2m20 0v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8"/><circle cx="9" cy="7" r="4"/>',
  clip: '<rect x="8" y="3" width="8" height="4" rx="1"/><path d="M8 5H6a2 2 0 0 0-2 2v13a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1V7a2 2 0 0 0-2-2h-2m-8 7h8m-8 4h5"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-8h.01"/>',
  bolt: '<path d="m13 2-9 12h7l-1 8 10-12h-7l1-8Z"/>',
  arrow: '<path d="M4 12h15m-6-6 6 6-6 6"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  edit: '<path d="m14 5 5 5M4 20l4-.8L20 7a1.5 1.5 0 0 0 0-2l-1-1a1.5 1.5 0 0 0-2 0L4.8 16 4 20Z"/>',
  trash: '<path d="M3 6h18m-2 0-1 14H6L5 6m4 0V3h6v3m-5 4v6m4-6v6"/>',
};
const icon = name => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${icons[name]}</svg>`;
const byId = id => document.getElementById(id);
const text = (id, value) => { byId(id).textContent = value; };
const escapeHTML = value => String(value ?? '').replace(/[&<>"']/g, char => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]));
const power = rank => `<span class="power"><span class="sr-only">Power ranking: </span>${escapeHTML(rank)}</span>`;
// The atlas contains four rows of 16 portraits, then two more.
function shufflePortraits() {
  const deck = Array.from({ length: 66 }, (_, i) => i);
  for (let i = deck.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [deck[i], deck[j]] = [deck[j], deck[i]];
  }
  return deck;
}
const poolDeck = shufflePortraits();
const poolPortraits = new Map();
function poolAvatar(key) {
  if (!poolPortraits.has(key)) poolPortraits.set(key, poolDeck[poolPortraits.size % poolDeck.length]);
  return avatar(poolPortraits.get(key));
}
function avatar(sprite) {
  if (sprite == null) return `<span class="avatar" aria-hidden="true">${icon('users')}</span>`;
  const x = (sprite % 16) * 49;
  const y = Math.floor(sprite / 16) * 53;
  return `<span class="avatar" data-sprite="${sprite}" aria-hidden="true"><svg viewBox="${x} ${y + 2} 48 48" focusable="false"><image href="/portraits.png" width="783" height="265"/></svg></span>`;
}
function assignLineupPortraits(result) {
  const deck = shufflePortraits();
  // Deal to starters first, then the queue and bench.
  const players = [...result.teams, ...result.queue].flatMap(team => team.players).concat(result.bench);
  players.forEach((player, index) => { player.sprite = deck[index]; });
}
const sizeLabel = size => `${size}×${size}`;
const courtLabel = court => court === 'half' ? 'Half court' : 'Full court';
const rankBand = rank => Number.isInteger(rank) && rank >= 1 && rank <= 10 ? rank : '';
const maxPlayers = 20;
const attendance = () => state.selected.length + state.guests.length;
const ann = message => text('announcement', message);
const errorAt = (id, message = '') => { byId(id).textContent = message; byId(id).hidden = !message; };

document.querySelectorAll('[data-icon]').forEach(node => { node.innerHTML = icon(node.dataset.icon); });

const state = {
  players: [], selected: [], guests: [], nextGuestId: 1,
  rosterStatus: 'loading', rosterError: '', canManageRoster: false,
  revision: 0, generating: false, result: null, swap: null,
  editor: null, deleting: null,
};

async function request(url, method = 'GET', data) {
  let response;
  try {
    response = await fetch(url, { method, headers: data ? { 'Content-Type': 'application/json' } : undefined,
      body: data ? JSON.stringify(data) : undefined });
  } catch {
    throw new Error('Could not reach the server. Check your connection and try again.');
  }
  if (response.status === 204) return null;
  const payload = await response.json().catch(() => null);
  if (!response.ok) throw new Error(payload?.error || `Request failed (${response.status}). Please try again.`);
  return payload;
}

function showRoute(focus = false) {
  const route = state.canManageRoster && location.hash === '#roster' ? 'roster' : 'create';
  byId('nav-roster').hidden = !state.canManageRoster;
  for (const name of ['create', 'roster']) {
    byId(`${name}-view`).hidden = name !== route;
    if (name === route) byId(`nav-${name}`).setAttribute('aria-current', 'page');
    else byId(`nav-${name}`).removeAttribute('aria-current');
  }
  if (focus) byId(`${route}-title`).focus({ preventScroll: true });
}
window.addEventListener('hashchange', event => {
  if (new URL(event.newURL).hash !== '#main') {
    showRoute(true);
    window.scrollTo(0, 0);
  }
});
showRoute();

function emptyState(iconName, title, copy, action = '') {
  return `<div class="empty"><span class="empty-icon">${icon(iconName)}</span><h3>${title}</h3><p>${copy}</p>${action}</div>`;
}

function renderRoster() {
  const pool = byId('pool-roster');
  const roster = byId('roster-list');
  const count = state.players.length;
  text('roster-count', state.rosterStatus !== 'ready' ? 'PLAYER DIRECTORY' : `${count} ${count === 1 ? 'PLAYER' : 'PLAYERS'}`);
  byId('add-player').disabled = state.rosterStatus !== 'ready';
  if (state.rosterStatus !== 'ready') {
    const loading = state.rosterStatus === 'loading';
    pool.innerHTML = roster.innerHTML = loading
      ? emptyState('users', 'Loading your roster…', 'Getting your saved players.')
      : emptyState('info', 'Roster unavailable', escapeHTML(state.rosterError), '<button class="text-link" type="button" data-retry>Try again</button>');
    return;
  }
  if (!count) {
    pool.innerHTML = state.canManageRoster
      ? emptyState('users', 'No roster players yet', 'Add regulars to your roster, or bring in a one-time guest.', `<a class="text-link" href="#roster">Go to roster ${icon('arrow')}</a>`)
      : emptyState('users', 'No roster players yet', 'Ask an organizer to add regulars, or bring in a one-time guest.');
    roster.innerHTML = emptyState('users', 'Your roster is empty', 'Add your first player to start building a lineup.');
    return;
  }
  pool.innerHTML = `<ul class="player-list">${state.players.map(p => `<li><label class="pick" data-rank="${rankBand(p.rank)}">
    <input type="checkbox" value="${p.id}" ${state.selected.includes(p.id) ? 'checked' : ''}>
    ${poolAvatar(`player:${p.id}`)}<span class="player-name">${escapeHTML(p.name)}</span><span aria-hidden="true" class="order"></span>${power(p.rank)}
  </label></li>`).join('')}</ul>`;
  roster.innerHTML = state.canManageRoster ? `<ul class="roster-list">${state.players.map(p => `<li data-rank="${rankBand(p.rank)}">
    ${poolAvatar(`player:${p.id}`)}<div class="roster-person"><p class="player-name">${escapeHTML(p.name)}</p><p>${escapeHTML(p.phone) || 'No phone number'}</p></div>
    ${power(p.rank)}<div class="row-actions">
    <button type="button" class="icon-button" data-edit="${p.id}" aria-label="Edit ${escapeHTML(p.name)}" title="Edit player">${icon('edit')}</button>
    <button type="button" class="icon-button remove" data-delete="${p.id}" aria-label="Delete ${escapeHTML(p.name)}" title="Delete player">${icon('trash')}</button>
    </div></li>`).join('')}</ul>` : '';
  renderOrder();
}

function renderOrder() {
  const order = new Map(state.selected.map((id, index) => [id, index + 1]));
  byId('pool-roster').querySelectorAll('input').forEach(input => {
    const position = order.get(Number(input.value));
    input.checked = Boolean(position);
    input.disabled = !position && attendance() >= maxPlayers;
    input.parentElement.querySelector('.order').textContent = position ? `#${position}` : '';
  });
}

async function loadRoster() {
  if (state.rosterStatus !== 'loading') {
    state.rosterStatus = 'loading';
    renderRoster();
  }
  try {
    const pool = await request('/api/team-pool');
    state.players = pool.canManageRoster ? await request('/api/players') : pool.players;
    state.canManageRoster = pool.canManageRoster;
    state.rosterStatus = 'ready';
  } catch (error) {
    state.rosterStatus = 'error';
    state.rosterError = error.message;
  }
  showRoute();
  renderRoster();
}

function renderGuests() {
  const list = byId('guest-list');
  list.hidden = !state.guests.length;
  list.innerHTML = state.guests.map(g => `<li data-rank="${rankBand(g.rank)}">${poolAvatar(`guest:${g.key}`)}<span class="player-name">${escapeHTML(g.name)}</span>${power(g.rank)}
    <button type="button" class="icon-button remove" data-guest="${g.key}" aria-label="Remove guest ${escapeHTML(g.name)}" title="Remove guest">${icon('close')}</button>
  </li>`).join('');
}

function renderSummary() {
  const players = attendance();
  const eligible = players >= 4 && players <= maxPlayers;
  const teamSize = Math.min(Math.floor(players / 2), 5);
  const bench = eligible ? players - 2 * teamSize : 0;
  text('pool-count', `${state.selected.length} selected`);
  const queued = Math.floor(bench / 5);
  const waiting = bench % 5;
  text('stat-players', players);
  text('stat-teams', eligible ? 2 + queued : 0);
  text('stat-bench', waiting);
  byId('add-guest').disabled = players >= maxPlayers;
  byId('lineup-format').hidden = !eligible;
  if (eligible) {
    text('lineup-size', sizeLabel(teamSize));
    text('lineup-court', courtLabel(teamSize < 4 ? 'half' : 'full'));
  }
  text('lineup-note', players > maxPlayers ? 'Remove players to get back to the 20-player limit.'
    : !eligible ? 'At least 4 players are needed to generate teams.'
    : queued ? `${queued === 1 ? 'One team has' : 'Two teams have'} next.${waiting ? ` ${waiting} ${waiting === 1 ? 'player is' : 'players are'} on the bench.` : ''}${players === maxPlayers ? ' Evening limit reached.' : ''}`
    : bench > 0 ? `${bench} ${bench === 1 ? 'player starts' : 'players start'} on the bench. You can swap after generating.`
    : 'Everyone fits on a team. You can swap after generating.');
  byId('generate').disabled = !eligible || state.generating;
  text('generate-label', state.generating ? 'Generating…' : state.result ? 'Regenerate teams' : 'Generate teams');
}

function draftChanged() {
  const hadResult = Boolean(state.result);
  state.revision += 1;
  state.result = null;
  state.swap = null;
  byId('results').hidden = true;
  errorAt('generate-error');
  renderOrder();
  renderSummary();
  if (hadResult) ann('Player pool changed. Generate teams again to see the new lineup.');
}

byId('pool-roster').addEventListener('change', event => {
  if (!event.target.matches('input[type=checkbox]')) return;
  const id = Number(event.target.value);
  if (event.target.checked && attendance() >= maxPlayers) {
    event.target.checked = false;
    return;
  }
  if (event.target.checked) state.selected.push(id);
  else state.selected = state.selected.filter(selected => selected !== id);
  draftChanged();
});
for (const id of ['pool-roster', 'roster-list']) {
  byId(id).addEventListener('click', event => { if (event.target.closest('[data-retry]')) loadRoster(); });
}
byId('guest-list').addEventListener('click', event => {
  const button = event.target.closest('[data-guest]');
  if (!button) return;
  const index = state.guests.findIndex(g => g.key === Number(button.dataset.guest));
  const [guest] = state.guests.splice(index, 1);
  renderGuests();
  draftChanged();
  (byId('guest-list').querySelectorAll('button')[index] || byId('add-guest')).focus();
  ann(`${guest.name} removed from tonight’s players.${state.selected.length + state.guests.length ? ' Generate teams to update the lineup.' : ''}`);
});

const editor = byId('editor');
const editorForm = byId('editor-form');
const nameInput = byId('player-name');
const phoneInput = byId('player-phone');
function openEditor(mode, player) {
  const guest = mode === 'guest';
  const edit = mode === 'edit';
  state.editor = { mode, player, pending: false };
  editorForm.reset();
  errorAt('editor-error');
  nameInput.setCustomValidity('');
  phoneInput.setCustomValidity('');
  text('editor-kicker', guest ? 'TONIGHT’S PLAYER POOL' : 'PLAYER DIRECTORY');
  text('editor-title', guest ? 'Add a guest' : edit ? 'Edit player' : 'Add a player');
  text('editor-description', guest ? 'This player is only added to tonight’s lineup.' : 'Save a regular to your roster so they’re ready for the next game.');
  text('editor-submit', guest ? 'Add guest' : edit ? 'Save changes' : 'Add player');
  byId('phone-field').hidden = guest;
  phoneInput.required = !guest;
  if (edit) {
    nameInput.value = player.name;
    phoneInput.value = player.phone;
    byId('player-rank').value = player.rank;
  }
  editor.showModal();
}
function editorPending(pending) {
  state.editor.pending = pending;
  for (const field of editorForm.elements) field.disabled = pending;
  text('editor-submit', pending ? 'Saving…' : state.editor.mode === 'edit' ? 'Save changes' : 'Add player');
}
nameInput.addEventListener('input', () => nameInput.setCustomValidity(''));
phoneInput.addEventListener('input', () => phoneInput.setCustomValidity(''));
byId('add-guest').addEventListener('click', () => openEditor('guest'));
byId('add-player').addEventListener('click', () => openEditor('add'));
for (const id of ['editor-close', 'editor-cancel']) byId(id).addEventListener('click', () => editor.close());
editor.addEventListener('cancel', event => { if (state.editor?.pending) event.preventDefault(); });
editorForm.addEventListener('submit', async event => {
  event.preventDefault();
  if (state.editor.pending) return;
  const { mode, player } = state.editor;
  const name = nameInput.value.trim();
  if (!name || Array.from(name).length > 80 || /\p{Cc}/u.test(name)) {
    nameInput.setCustomValidity('Enter a name between 1 and 80 characters.');
    nameInput.reportValidity();
    return;
  }
  const rank = byId('player-rank').valueAsNumber;
  if (mode === 'guest') {
    if (attendance() >= maxPlayers) {
      errorAt('editor-error', 'You can select up to 20 players and guests.');
      return;
    }
    state.guests.push({ key: state.nextGuestId++, name, rank });
    renderGuests();
    draftChanged();
    editor.close();
    ann(`${name} added to tonight’s players.`);
    return;
  }
  const phone = phoneInput.value.trim();
  if ((phone.match(/[0-9]/g) || []).length < 7 || Array.from(phone).length > 40 || /\p{Cc}/u.test(phone)) {
    phoneInput.setCustomValidity('Enter a phone number with at least 7 digits and no more than 40 characters.');
    phoneInput.reportValidity();
    return;
  }
  errorAt('editor-error');
  editorPending(true);
  try {
    const edit = mode === 'edit';
    const saved = await request(edit ? `/api/players/${player.id}` : '/api/players', edit ? 'PUT' : 'POST', { name, phone, rank });
    if (edit) state.players = state.players.map(existing => existing.id === player.id ? saved : existing);
    else state.players.push(saved);
    renderRoster();
    const lineupChanged = edit && state.selected.includes(player.id) && (player.name !== saved.name || player.rank !== saved.rank);
    if (lineupChanged) draftChanged();
    editorPending(false);
    editor.close();
    (edit ? byId('roster-list').querySelector(`[data-edit="${saved.id}"]`) : byId('add-player'))?.focus();
    ann(`${saved.name} ${edit ? 'updated' : 'added to the roster'}.${lineupChanged ? ' Generate teams again to update the lineup.' : ''}`);
  } catch (error) {
    editorPending(false);
    errorAt('editor-error', error.message);
    byId('editor-submit').focus();
  }
});

const deleteDialog = byId('delete-dialog');
function deletePending(pending) {
  for (const id of ['delete-confirm', 'delete-cancel', 'delete-close']) byId(id).disabled = pending;
  text('delete-confirm', pending ? 'Deleting…' : 'Delete player');
}
byId('roster-list').addEventListener('click', event => {
  const action = event.target.closest('[data-edit], [data-delete]');
  if (!action) return;
  const player = state.players.find(p => p.id === Number(action.dataset.edit ?? action.dataset.delete));
  if (!player) return;
  if ('edit' in action.dataset) openEditor('edit', player);
  else {
    state.deleting = player;
    errorAt('delete-error');
    text('delete-copy', `Remove ${player.name} from the roster? This can’t be undone.`);
    deleteDialog.showModal();
  }
});
for (const id of ['delete-close', 'delete-cancel']) byId(id).addEventListener('click', () => deleteDialog.close());
deleteDialog.addEventListener('cancel', event => { if (byId('delete-confirm').disabled) event.preventDefault(); });
byId('delete-confirm').addEventListener('click', async () => {
  const player = state.deleting;
  errorAt('delete-error');
  deletePending(true);
  try {
    await request(`/api/players/${player.id}`, 'DELETE');
    const index = state.players.indexOf(player);
    state.players = state.players.filter(p => p.id !== player.id);
    const wasSelected = state.selected.includes(player.id);
    state.selected = state.selected.filter(id => id !== player.id);
    renderRoster();
    if (wasSelected) draftChanged();
    deletePending(false);
    deleteDialog.close();
    (byId('roster-list').querySelectorAll('[data-delete]')[index] || byId('add-player')).focus();
    ann(`${player.name} deleted from the roster.${wasSelected ? ' Also removed from tonight’s players.' : ''}`);
  } catch (error) {
    deletePending(false);
    errorAt('delete-error', error.message);
    byId('delete-confirm').focus();
  }
});

const teamName = index => index === -1 ? 'Bench' : index === 2 ? 'Up next' : index === 3 ? 'On deck' : `Team ${index + 1}`;
const resultTeam = index => index < 2 ? state.result.teams[index] : state.result.queue[index - 2];
const group = index => index === -1 ? state.result.bench : resultTeam(index).players;
const sameSlot = (a, b) => a?.team === b?.team && a?.position === b?.position;

// The same basket end is reflected for the opposite end of the full court.
const basketEnd = end => `<svg class="basket-end basket-${end}" viewBox="0 0 400 190" aria-hidden="true" focusable="false">
  <g class="court-lines">
    <path class="court-key" d="M151 0v103h98V0Z"/>
    <path d="M151 103a49 49 0 0 0 98 0"/>
    <path d="M151 103a49 49 0 0 1 98 0" stroke-dasharray="4 6"/>
    <path d="M49 0v33a151 137 0 0 0 302 0V0"/>
    <path d="M179 33a21 21 0 0 0 42 0"/>
    <path class="backboard" d="M181 20h38"/>
    <path class="court-rim" d="M200 20v4"/><circle class="court-rim" cx="200" cy="32" r="8"/>
  </g>
</svg>`;

function renderResults(focusSlot) {
  const { teams, queue, bench, teamSize, court } = state.result;
  const half = court === 'half';
  text('swap-help', 'To swap, select a player, then a player in a different group.');
  byId('swap-bar').hidden = !state.swap;
  if (state.swap) text('swap-status', `Selected: ${group(state.swap.team)[state.swap.position].name} · ${teamName(state.swap.team)}. Choose a player in another group.`);
  const card = (players, index, total) => `<article class="result-card ${index === -1 ? 'bench-card' : index >= 2 ? 'queue-card' : `court-team court-team-${index + 1}`}" aria-labelledby="group-${index}">
    <header><h3 id="group-${index}">${teamName(index)}</h3><span class="pill">${index === -1 ? `${players.length} ${players.length === 1 ? 'player' : 'players'}` : `${total} total power`}</span></header>
    ${players.length ? `<ul>${players.map((p, position) => `<li><button type="button" class="result-player" data-rank="${rankBand(p.rank)}" data-team="${index}" data-position="${position}" aria-pressed="${sameSlot(state.swap, { team: index, position })}" aria-describedby="swap-help">
      ${avatar(p.sprite)}<span class="result-person"><span class="player-name">${escapeHTML(p.name)}</span>${p.guest ? '<span class="guest-badge">Guest</span>' : ''}</span>${power(p.rank)}<span class="sr-only">, ${teamName(index)}</span>
    </button></li>`).join('')}</ul>` : '<p class="empty-bench">No players on the bench.</p>'}
  </article>`;
  byId('result-cards').innerHTML = `<section class="court-board" aria-labelledby="game-format">
    <h3 class="format-bar court-marquee" id="game-format"><span>${icon('court')}</span><strong>${sizeLabel(teamSize)}</strong><span>${courtLabel(court)}</span></h3>
    <div class="court-floor ${half ? 'court-half' : 'court-full'}">
      <div class="court-markings" aria-hidden="true"><span class="court-center"></span>${basketEnd('start')}${half ? '' : basketEnd('finish')}</div>
      ${teams.map((team, index) => card(team.players, index, team.total)).join('')}
    </div>
  </section>${queue.map((team, i) => card(team.players, i + 2, team.total)).join('')}${card(bench, -1)}`;
  byId('results').hidden = false;
  if (focusSlot) byId('result-cards').querySelector(`[data-team="${focusSlot.team}"][data-position="${focusSlot.position}"]`)?.focus();
}

byId('generate').addEventListener('click', async () => {
  if (state.generating || attendance() < 4 || attendance() > maxPlayers) return;
  const revision = state.revision;
  state.generating = true;
  errorAt('generate-error');
  renderSummary();
  try {
    const result = await request('/api/teams', 'POST', {
      playerIds: state.selected.slice(), guests: state.guests.map(({ name, rank }) => ({ name, rank })),
    });
    if (revision !== state.revision) return;
    assignLineupPortraits(result);
    state.result = result;
    state.swap = null;
    renderResults();
    if (!byId('create-view').hidden && [document.body, byId('generate')].includes(document.activeElement)) byId('results-title').focus();
    ann(`${sizeLabel(result.teamSize)} ${courtLabel(result.court).toLowerCase()} teams generated. ${result.queue.length} waiting teams and ${result.bench.length} on the bench.`);
  } catch (error) {
    if (revision === state.revision) errorAt('generate-error', error.message);
  } finally {
    state.generating = false;
    renderSummary();
  }
});

byId('result-cards').addEventListener('click', event => {
  const button = event.target.closest('[data-team]');
  if (!button || button.disabled) return;
  const slot = { team: Number(button.dataset.team), position: Number(button.dataset.position) };
  const from = state.swap;
  if (!from || sameSlot(from, slot)) {
    state.swap = from ? null : slot;
    renderResults(slot);
    ann(state.swap ? `${group(slot.team)[slot.position].name} selected. Choose a player from another group.` : 'Swap canceled.');
  } else if (from.team === slot.team) {
    text('swap-status', `Choose a player outside ${teamName(from.team)} to swap with ${group(from.team)[from.position].name}.`);
  } else {
    const origin = group(from.team);
    const target = group(slot.team);
    const first = origin[from.position];
    const second = target[slot.position];
    [origin[from.position], target[slot.position]] = [second, first];
    for (const index of [from.team, slot.team]) {
      if (index !== -1) {
        const team = resultTeam(index);
        team.total = team.players.reduce((total, p) => total + p.rank, 0);
      }
    }
    state.swap = null;
    renderResults(slot);
    const totals = [from.team, slot.team].filter(index => index !== -1).map(index => `${teamName(index)}: ${resultTeam(index).total} total power.`).join(' ');
    ann(`Swapped ${first.name} and ${second.name}. ${totals}`);
  }
});
function cancelSwap() {
  if (!state.swap) return;
  const slot = state.swap;
  state.swap = null;
  renderResults(slot);
  ann('Swap canceled.');
}
byId('cancel-swap').addEventListener('click', cancelSwap);
byId('results').addEventListener('keydown', event => { if (event.key === 'Escape') cancelSwap(); });

renderSummary();
renderRoster();
loadRoster();
