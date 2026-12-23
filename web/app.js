import { moveIndex, indexAfterRemoval, WheelSelection } from './selection.js';
import { keyAction } from './keys.js';
import { entryActions, sequenceBanner } from './actions.js';
import { ctrlKeys, renderShortcutGroups } from './shortcuts.js';
import { createDemo } from './demo.js';
import { DetailCache, DeferredPreview, PagedList, PAGE_SIZE, ScrollRenderQueue, virtualRange, scrollForIndex, acceptPanel, panelReadError, updateSelection, characterCount, ROW_HEIGHT } from './responsiveness.js';
import { looksLikeMarkdown, renderMarkdown } from './markdown.js';
import { preferencesTabs, preferencesExclusions, preferencesPrivacy } from './preferences.js';
import { imageTextPreview, imageTextSetting } from './image-text.js';
import { entryDialogs } from './entry-dialogs.js';
import { setupSplitPane, setupDemoResize } from './layout.js';

const $ = s => document.querySelector(s);
const $$ = s => [...document.querySelectorAll(s)];
const icon = name => {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  const use = document.createElementNS(svg.namespaceURI, 'use');
  use.setAttribute('href', `#i-${name}`); svg.append(use); return svg;
};
const node = (tag, cls, text) => { const n = document.createElement(tag); if (cls) n.className = cls; if (text !== undefined) n.textContent = text; return n; };
const demo = !window.mygo;
const params = new URLSearchParams(location.search);
let demoVersion = '开发版';
if (demo) {
  try { const info = await fetch('./app-info.json').then(response => response.ok ? response.json() : {}); demoVersion = info.version || demoVersion; } catch {}
}
const api = demo ? createDemo({ version: demoVersion, accessible: !params.has('paste-permission'), legacyStorage: params.has('migration'), large: params.has('large'), clipboardAccess: params.get('clipboard') || 'allowed' }) : { call: (method, ...args) => window.mygo.call(`Desktop.${method}`, ...args), on: (event, fn) => window.mygo.on(event, fn) };
document.body.classList.add(demo ? 'demo' : 'desktop');
let state = { session: 0, total: 0, loading: true, paused: false, accessible: false, platform: '', target: '', shortcut: '⌘ ⇧ V' };
let kind = 'all', view = 'history', draft = null, reordering = false, busy = false, choosing = false, queryVersion = 0, detailVersion = 0, queryTimer, toastTimer, queryPending = false, queryScheduled = false, renderFrame;
const wheel = new WheelSelection();
const details = new DetailCache();
const wheelPreview = new DeferredPreview();
const pages = new PagedList(async (context, offset, limit) => {
  if (context.view === 'history') return call('Page', context.session, context.revision, context.q, context.kind, offset, limit);
  const phrases = await call('Phrases', context.q);
  return { entries: phrases.slice(offset, offset + limit), total: phrases.length, offset };
});
const currentEntry = () => pages.entry(pages.selected);
const context = () => ({ session: state.session, revision: queryVersion, q: $('#search').value, kind, view });
const blocked = () => busy || queryPending || !!pages.error || pages.retrying || (view === 'history' && state.loading);
let rows = Object.create(null), paintedSelection = -1, paintedRange = { start: 0, end: 0, total: 0 };
// A history removal or a reload swaps the snapshot; reselect the same
// position, or where the selected entry moved, once the reloaded list for the
// same search arrives, so ⌘⌫ can be pressed again. `top` keeps that row where
// it was on screen.
let restore = null, imageTextReady = null, menuReturnFocus = null;
// The secret shown in full, as `${session}:${id}`. Selecting another entry or
// closing the panel, which ends the session, masks it again.
let revealed = '';
let demoPasteAction = null;
const listRange = () => {
  const list = $('#list'), total = pages.error ? 0 : pages.total;
  return { ...virtualRange(total, list.scrollTop, list.clientHeight || 280), total };
};
const listScroll = new ScrollRenderQueue({
  requestFrame: callback => requestAnimationFrame(callback),
  measure: listRange,
  paint: range => renderWindow(range)
});
let migrating = false, migrationDismissed = false, migrationError = '', savingRetention = false, retentionDirty = false;
const labels = { text: '文字', link: '链接', code: '代码', image: '图片' };
const call = (method, ...args) => api.call(method, ...args);
const message = err => err?.message || String(err);
function toast(text) { $('#toast').textContent = text; $('#toast').hidden = false; clearTimeout(toastTimer); toastTimer = setTimeout(() => $('#toast').hidden = true, 3200); }
function relativeTime(time) {
  const mins = Math.max(0, Math.floor((Date.now() - time) / 60000));
  if (mins < 1) return '刚刚'; if (mins < 60) return `${mins} 分钟前`;
  if (mins < 1440) return `${Math.floor(mins / 60)} 小时前`;
  return new Date(time).toLocaleDateString('zh-CN', { month: 'short', day: 'numeric' });
}
function header() {
  const access = state.clipboardAccess;
  const recording = access === 'allowed' || access === 'unsupported';
  const statuses = { default: '等待授权', ask: '等待授权', allowed: '正在记录', unsupported: '正在记录', denied: '记录未授权' };
  const status = state.paused ? '已暂停' : statuses[access] || '记录权限未知';
  $('#status').classList.toggle('paused', state.paused || !recording);
  $('#status').replaceChildren(node('i'), document.createTextNode(status));
  $('#pause').replaceChildren(icon(state.paused ? 'play' : 'pause'));
  $('#pause').title = state.paused ? '恢复记录' : '暂停记录'; $('#pause').setAttribute('aria-label', $('#pause').title);
  const pin = state.pinned ? '取消钉住' : '钉住面板', pinTitle = `${pin}（⌘P）`;
  $('#pin').title = ctrlPlatform() ? ctrlKeys(pinTitle).replace(/（ /g, '（') : pinTitle;
  $('#pin').setAttribute('aria-label', pin); $('#pin').setAttribute('aria-pressed', String(!!state.pinned));
  const fs = state.fullscreen ? '还原窗口大小' : '全屏显示', fsTitle = `${fs}（⌘⇧F）`;
  $('#fullscreen').replaceChildren(icon(state.fullscreen ? 'shrink' : 'expand'));
  $('#fullscreen').title = ctrlPlatform() ? ctrlKeys(fsTitle).replace(/（ /g, '（') : fsTitle;
  $('#fullscreen').setAttribute('aria-label', fs); $('#fullscreen').setAttribute('aria-pressed', String(!!state.fullscreen));
  $('#panel').classList.toggle('fullscreen', !!state.fullscreen);
  $('#record-pause').checked = !!state.paused;
  $('#record-pause').disabled = busy;
  $('#destination').textContent = state.target ? `粘贴到 ${state.target}` : '选中后可复制';
  $('#shortcut-label').textContent = state.shortcut;
  $('#phrases-shortcut-label').textContent = state.phrasesShortcut || '未设置';
  if (state.startView) $('#start-view').value = state.startView;
  $('#app-version').textContent = `Clipnest ${state.version || '开发版'}`;
  $('#notice').hidden = !state.notice; $('#notice').textContent = state.notice;
  const banner = sequenceBanner(state.sequence, ctrlPlatform());
  $('#sequence-banner').hidden = !banner; $('#sequence-text').textContent = banner;
  $('#count').textContent = state.total;
  const pastePlatform = state.platform === 'darwin' || state.platform === 'windows';
  $('#permission-status').textContent = demo ? '演示模式，桌面版可粘贴到原应用。' : !pastePlatform ? '此系统使用「仅复制」，自动粘贴支持 macOS 与 Windows。' : state.accessible ? '已允许，选完即可粘贴到原应用。' : '允许辅助功能，选完直接粘贴。';
  clipboardPrompt();
  storagePrompt();
  imageTextPrompt();
}
function imageTextPrompt() {
  const setting = imageTextSetting(state, demo);
  $('#image-text-toggle').checked = setting.checked;
  $('#image-text-toggle').disabled = busy || !setting.available;
  $('#image-text-toggle').hidden = !setting.available;
  $('#image-text-status').textContent = setting.note;
}
async function setImageText() {
  if (busy) return;
  const on = $('#image-text-toggle').checked;
  busy = true; imageTextPrompt(); actionButtons();
  try {
    applyState(await call('SetImageText', on));
    toast(on ? '已开启，图片会在后台逐张识别' : '已关闭，识别的文字已删除');
  } catch (err) {
    try { state.storage = await call('StorageStatus'); } catch {}
    toast(message(err));
  } finally { busy = false; header(); render(); }
}
function clipboardPrompt() {
  const access = state.clipboardAccess;
  const descriptions = {
    unsupported: '此系统不提供单独的剪贴板记录权限。',
    default: '开始记录会尝试读取当前剪贴板，让系统询问授权。请先在其他应用复制普通文字。',
    ask: '系统设为每次询问，后台不会读取。点「开始记录」可读取一次；自动记录需在系统设置中改为「允许」。',
    allowed: '系统允许记录文字与图片，仅保存在这台电脑。',
    denied: '系统已拒绝读取，新的复制不会记录。历史与常用语仍可使用。请在系统设置中改为「允许」。',
  };
  $('#clipboard-permission-row').hidden = !demo && state.platform !== 'darwin';
  $('#clipboard-status').textContent = descriptions[access] || '无法确认记录权限，已停止读取新的复制。';
  $('#clipboard-request').hidden = access !== 'default' && access !== 'ask';
  $('#clipboard-request').disabled = busy || !!state.paused;
  $('#clipboard-settings').hidden = access === 'unsupported' || access === 'default';
  const names = { default: '等待授权', ask: '每次询问', denied: '已拒绝', allowed: '已允许', unsupported: '无需单独授权' };
  $('#clipboard-dialog-status').textContent = names[access] || '无法确认';
  $('#clipboard-dialog-description').textContent = descriptions[access] || '无法确认记录权限，已停止读取新的复制。';
  $('#clipboard-confirm').hidden = access !== 'default' && access !== 'ask';
  $('#clipboard-dialog-settings').hidden = access === 'unsupported' || access === 'default';
}
function storagePrompt() {
  const storage = state.storage;
  const available = !!(storage?.migrationAvailable || storage?.cleanupPending);
  $('#storage-upgrade').hidden = !available || migrationDismissed;
  $('#storage-upgrade').setAttribute('aria-busy', migrating);
  $('#migration-title').textContent = storage?.cleanupPending ? '存储已升级，旧文件待清理' : '升级本地存储';
  $('#migration-description').textContent = storage?.cleanupPending
    ? 'SQLite 已启用，可重试清理旧 JSON 文件。'
    : '减少重复写入。校验后替换旧存储，历史和常用语仍仅保存在本机。';
  $('#storage-description').textContent = storage?.backend === 'sqlite' ? 'SQLite · 已启用' : 'JSON · 可一键升级到 SQLite';
  $('#migrate-settings').hidden = !available;
  for (const button of [$('#migrate-storage'), $('#migrate-settings')]) {
    button.disabled = migrating;
    button.textContent = migrating ? '正在迁移…' : storage?.cleanupPending ? '重试清理' : '一键迁移';
  }
  $('#migration-later').disabled = migrating;
  for (const error of [$('#migration-error'), $('#storage-error')]) {
    error.hidden = !migrationError;
    error.textContent = migrationError;
  }
  const enabled = storage?.backend === 'sqlite';
  $('#retention-fields').disabled = !enabled || busy;
  $('#retention-save').disabled = !enabled || busy;
  $('#retention-save').textContent = savingRetention ? '正在清理…' : '保存并清理';
  $('#retention-legacy').hidden = enabled;
  if (!retentionDirty) {
    $('#retention-size').value = storage?.retention?.maxMiB ?? 512;
    $('#retention-days').value = storage?.retention?.keepDays ?? 0;
    $('#retention-count').value = storage?.retention?.maxEntries ?? 0;
  }
}
async function saveRetention() {
  if (busy || state.storage?.backend !== 'sqlite') return;
  const inputs = [$('#retention-size'), $('#retention-days'), $('#retention-count')];
  const values = inputs.map(input => input.valueAsNumber);
  if (inputs.some(input => !input.checkValidity()) || values.some(value => !Number.isSafeInteger(value) || value < 0)) {
    $('#retention-error').textContent = '请输入 0 或正整数。';
    $('#retention-error').hidden = false; return;
  }
  busy = savingRetention = true; $('#retention-error').hidden = true; storagePrompt(); actionButtons();
  try {
    const next = await call('SaveRetention', { maxMiB: values[0], keepDays: values[1], maxEntries: values[2] });
    retentionDirty = false; applyState(next); toast('已保存并清理历史，常用语不受影响');
  } catch (err) {
    $('#retention-error').textContent = message(err); $('#retention-error').hidden = false;
  } finally { busy = savingRetention = false; storagePrompt(); render(); }
}
async function migrateStorage() {
  if (busy || migrating) return;
  busy = migrating = true;
  migrationError = '';
  const controls = $$('button,input,textarea,select').filter(el => !el.disabled);
  controls.forEach(el => { el.disabled = true; });
  storagePrompt();
  try {
    state.storage = await call('MigrateStorage');
    toast(demo ? '演示：迁移已完成，未修改本地数据' : '存储升级完成');
  } catch (err) {
    migrationError = message(err);
    // A failure after publication (e.g. old-file cleanup) must not be shown
    // as a rollback. Ask the backend which store is now authoritative.
    try { state.storage = await call('StorageStatus'); }
    catch (statusError) { migrationError += `；无法确认存储状态：${message(statusError)}`; }
  } finally {
    busy = migrating = false;
    controls.forEach(el => { el.disabled = false; });
    actionButtons();
    storagePrompt();
    render();
  }
}
function showView() {
  $$('.views button').forEach(b => { b.classList.toggle('active', b.dataset.view === view); b.setAttribute('aria-pressed', b.dataset.view === view); });
  $('#panel').classList.toggle('view-phrases', view === 'phrases');
  $('#search').placeholder = view === 'phrases' ? '搜索常用语…' : '搜索复制过的内容…';
  $('#search').setAttribute('aria-label', view === 'phrases' ? '搜索常用语' : '搜索历史');
  $('#list').setAttribute('aria-label', view === 'phrases' ? '常用语' : '复制历史');
}
// The search text stays, so a query typed on the wrong page carries over.
function switchView(next, { notify = true, openDraft = true } = {}) {
  if (busy || next === view) return;
  view = next;
  showView();
  if (notify && state.session) Promise.resolve(call('SetActiveView', state.session, view)).catch(() => {});
  refresh();
  if (openDraft && view === 'phrases' && draft) openEditor();
}
function invalidateSearch(firstPage) {
  const version = ++queryVersion, next = context();
  wheelPreview.cancel();
  queryPending = true; pages.reset(next, firstPage);
  if (state.loading || panelReadError(state)) return version;
  Promise.resolve(call('Search', next.session, next.revision)).catch(error => {
    if (version === queryVersion && next.session === state.session) toast(message(error));
  });
  return version;
}
// Static hint markup uses macOS glyphs; on Windows and Linux the same
// shortcuts use Ctrl/Alt, so rewrite them once the platform is known.
const ctrlPlatform = () => state.platform === 'windows' || state.platform === 'linux';
let platformHintsApplied = false;
function adaptPlatformHints() {
  if (platformHintsApplied || !ctrlPlatform()) return;
  platformHintsApplied = true;
  document.querySelectorAll('kbd').forEach(el => {
    // The summon hints reflect the shortcut actually registered by the app,
    // which on IME-enabled Windows is Ctrl+Alt+V rather than Ctrl+Shift+V.
    if (el.closest('#reopen')) { el.textContent = state.shortcut; return; }
    el.textContent = ctrlKeys(el.textContent);
  });
  const emptyHint = document.querySelector('#empty p strong');
  if (emptyHint) emptyHint.textContent = state.shortcut;
  // Titles read 「偏好设置（⌘,）」, so keep the bracket tight: 「偏好设置（Ctrl ,）」.
  document.querySelectorAll('[title]').forEach(el => { if (/[⌘⌥⇧]/.test(el.title)) el.title = ctrlKeys(el.title).replace(/（ /g, '（'); });
}
function applyState(next, reopen = false) {
  if (!acceptPanel(state, next)) return;
  const fresh = next.session !== state.session, completed = state.loading && !next.loading;
  const nextView = next.view === 'phrases' ? 'phrases' : 'history';
  const viewRequested = !fresh && !!next.viewRequest && next.viewRequest !== (state.viewRequest || 0);
  // Do not retain a second copy of the first page after it enters the LRU.
  const { entries: firstEntries = [], ...metadata } = next;
  state = metadata; adaptPlatformHints(); header();
  if (reopen && fresh) {
    restore = null;
    $('#search').value = ''; $('#clear-search').hidden = true; kind = 'all'; view = nextView; showView();
    $$('.filters button').forEach(b => { b.classList.toggle('active', b.dataset.kind === kind); b.setAttribute('aria-pressed', b.dataset.kind === kind); });
    document.body.classList.remove('dismissed'); $('#panel').classList.remove('dismissed');
    $$('dialog[open]').forEach(d => d.close());
    requestAnimationFrame(() => $('#list').focus({ preventScroll: true }));
  } else if (viewRequested && !busy) {
    if ($('#action-menu').open) $('#action-menu').close();
    if ($('#app-menu').open) $('#app-menu').close();
    if (nextView !== view) switchView(nextView, { notify: false, openDraft: false });
    if (!$('dialog[open]')) requestAnimationFrame(() => $('#list').focus({ preventScroll: true }));
    return;
  }
  if (fresh || (completed && view === 'history')) {
    const first = !state.loading && view === 'history' && !$('#search').value.trim() && kind === 'all'
      ? { entries: firstEntries, total: state.total, offset: 0 } : undefined;
    refresh(undefined, first);
  }
}
async function refresh(keepId, firstPage) {
  clearTimeout(queryTimer); queryScheduled = false;
  details.clear();
  const version = invalidateSearch(firstPage);
  wheel.reset(); $('#list').scrollTop = 0;
  updatePreview();
  if (state.loading && view === 'history') { render(); return; }
  if (view === 'history' && panelReadError(state)) {
    queryPending = false; pages.error = Error(panelReadError(state)); render(); return;
  }
  try {
    if (view === 'phrases' && keepId) {
      const result = await call('Phrases', $('#search').value);
      if (version !== queryVersion) return;
      const index = Math.max(0, result.findIndex(e => e.id === keepId));
      const offset = Math.floor(index / PAGE_SIZE) * PAGE_SIZE;
      pages.seed({ entries: result.slice(offset, offset + PAGE_SIZE), total: result.length, offset });
      pages.select(index);
    } else if (!firstPage) await pages.ensure(0);
    if (version !== queryVersion) return;
    const restored = view === 'history' && !!restore;
    let restoredTop;
    if (restored) {
      if (restore.q === $('#search').value && restore.kind === kind) { pages.select(restore.index); restoredTop = restore.top; }
      restore = null;
    }
    const scrollTo = () => restoredTop ?? scrollForIndex(Math.max(0, pages.selected), 0, $('#list').clientHeight);
    queryPending = !pages.pages.size && !pages.error;
    $('#list').scrollTop = scrollTo();
    render();
    // The list hides while the panel reloads: it ignored the scroll above and
    // dropped focus. Scroll again now that it shows; the scroll listener repaints.
    if (restored) {
      const list = $('#list');
      list.scrollTop = scrollTo();
      if (document.activeElement === document.body) list.focus({ preventScroll: true });
    }
  } catch (e) {
    if (version !== queryVersion) return;
    queryPending = false; pages.error = e; render();
  }
}
function render() {
  if (pages.pages.size || pages.error) queryPending = false;
  const phrases = view === 'phrases', filtered = !!$('#search').value.trim() || (!phrases && kind !== 'all');
  const error = pages.error;
  $('#list').hidden = !pages.total || !!error;
  $('#empty').hidden = !!pages.total && !error;
  $('#list').setAttribute('aria-busy', queryPending);
  $('#list-label').textContent = filtered ? `${pages.total} 条匹配内容` : phrases ? '全部常用语' : '最近复制';
  $('#list-order').textContent = phrases ? '按你的顺序' : '置顶优先 · 最新在前';
  emptyState(filtered);
  renderWindow();
  if (wheelPreview.pending) actionButtons(); else updatePreview();
  if (queryPending && !queryScheduled && !(view === 'history' && state.loading) && !error) pages.ensure(0);
}
function scheduleRender() {
  if (!renderFrame) renderFrame = requestAnimationFrame(() => { renderFrame = 0; render(); });
}
pages.onSettled = scheduleRender;
function renderWindow(range = listRange()) {
  const list = $('#list'); const fragment = document.createDocumentFragment(); const phrases = view === 'phrases';
  rows = Object.create(null); paintedSelection = -1;
  const spacer = height => { const n = node('div', 'list-spacer'); n.style.height = `${height}px`; n.setAttribute('role', 'presentation'); return n; };
  fragment.append(spacer(range.top));
  const missing = new Set();
  for (let i = range.start; i < range.end; i++) {
    const e = pages.entry(i);
    const button = node('button', `entry${i === pages.selected ? ' selected' : ''}`);
    button.id = `entry-${i}`; button.type = 'button'; button.tabIndex = -1;
    button.setAttribute('role', 'option'); button.setAttribute('aria-selected', i === pages.selected);
    button.setAttribute('aria-posinset', i + 1); button.setAttribute('aria-setsize', pages.total);
    rows[i] = button; fragment.append(button);
    if (!e) {
      button.disabled = true; button.classList.add('entry-loading'); button.textContent = '正在加载…';
      missing.add(Math.floor(i / PAGE_SIZE) * PAGE_SIZE); continue;
    }
    button.setAttribute('aria-label', phrases ? `${i + 1}，${e.excerpt}` : `${i + 1}，${e.title}，${e.secret || labels[e.kind] || '文字'}${e.entryPinned ? '，已置顶' : ''}`);
    const glyph = phrases ? 'text' : e.secret ? 'lock' : e.kind;
    const type = node('span', `entry-icon ${e.secret && !phrases ? 'secret' : glyph}`); type.append(icon(glyph));
    const copy = node('span', 'entry-copy');
    if (phrases) copy.append(node('div', 'entry-excerpt', e.excerpt));
    else {
      copy.append(node('div', 'entry-title', e.title));
      const sub = node('span', 'entry-sub'); sub.append(node('span', 'source', e.source || labels[e.kind]), node('i', 'dot'), node('span', '', relativeTime(e.created)));
      if (e.entryPinned) sub.prepend(node('span', '', '置顶'), node('i', 'dot'));
      copy.append(sub);
    }
    button.append(type, copy, node('kbd', '', i < 9 ? i + 1 : ''));
    button.addEventListener('click', () => { select(i, 'click'); choose(false, { index: i, id: e.id }); });
    // Deliberately no mouseenter handler: pointer hover never steals selection.
  }
  fragment.append(spacer(range.bottom));
  list.replaceChildren(fragment);
  updateSelection(rows, paintedSelection, pages.selected); paintedSelection = pages.selected;
  paintedRange = { start: range.start, end: range.end, total: pages.error ? 0 : pages.total };
  listScroll.markPainted(paintedRange);
  const current = rows[pages.selected];
  if (current) list.setAttribute('aria-activedescendant', current.id);
  else list.removeAttribute('aria-activedescendant');
  if (!blocked()) {
    if (pages.selected >= 0 && !currentEntry()) missing.add(Math.floor(pages.selected / PAGE_SIZE) * PAGE_SIZE);
    for (const offset of missing) pages.ensure(offset);
  }
}
function emptyState(filtered) {
  const [title, text] = pages.error ? [view === 'phrases' ? '常用语文件无法读取' : '历史内容无法读取', message(pages.error)]
    : queryPending ? ['正在加载…', '']
    : view === 'phrases' ? (filtered ? ['没有找到这条常用语', '试试更短的关键词。'] : ['把常用的文字存起来，随时插入', ''])
    : filtered ? ['还没有找到这条内容', '试试更短的关键词，或切换到「全部」。'] : ['复制一下，好内容就留下了', `复制文字或图片后，在这里找回。按 ${state.shortcut} 随时唤起。`];
  $('#empty h2').textContent = title; $('#empty p').textContent = text; $('#empty p').hidden = !text;
  $('#empty-new').hidden = view !== 'phrases' || filtered || !!pages.error || queryPending; $('#new-phrase').disabled = !!pages.error || busy;
  $('#list-retry').hidden = !pages.error;
  $('#list-retry').textContent = view === 'history' && panelReadError(state) ? '关闭后重新唤起' : '重试加载';
}
function select(index, source = 'keyboard') { if (blocked() || index === pages.selected) return; pages.select(index); selectionChanged(source); }
function selectionChanged(source) {
  const list = $('#list');
  const total = pages.error ? 0 : pages.total;
  list.scrollTop = scrollForIndex(pages.selected, list.scrollTop, list.clientHeight);
  const range = virtualRange(total, list.scrollTop, list.clientHeight || 280);
  const current = rows[pages.selected];
  // While the painted window still covers the new selection, move only the
  // active row instead of rebuilding every row and its listeners. Crossing a
  // virtualized edge recycles the window; the scroll listener does the same
  // after programmatic scrolling.
  if (current && range.start === paintedRange.start && range.end === paintedRange.end && total === paintedRange.total) {
    updateSelection(rows, paintedSelection, pages.selected); paintedSelection = pages.selected;
    list.setAttribute('aria-activedescendant', current.id);
    if (!blocked() && pages.selected >= 0 && !currentEntry()) pages.ensure(Math.floor(pages.selected / PAGE_SIZE) * PAGE_SIZE);
  } else {
    renderWindow();
  }
  if (source === 'wheel') {
    ++detailVersion; actionButtons();
    wheelPreview.schedule(updatePreview);
  } else {
    updatePreview();
  }
}
function actionButtons() { $('#paste').disabled = $('#copy-only').disabled = blocked() || !currentEntry() || choosing; }
async function updatePreview() {
  wheelPreview.cancel();
  const version = ++detailVersion;
  const entry = blocked() ? undefined : currentEntry();
  actionButtons();
  $('#preview-meta').replaceChildren();
  if (!entry) {
    $('#type-label').textContent = view === 'phrases' ? '常用语' : '等待灵感';
    const empty = node('div', 'preview-placeholder'); empty.append(icon('copy'), node('span', '', view === 'phrases' ? '存好的常用语会显示在这里。' : '留住刚才复制的好内容。')); $('#preview-body').replaceChildren(empty); return;
  }
  if (view === 'phrases') return phrasePreview(entry, version);
  $('#type-label').textContent = entry.secret || labels[entry.kind] || '文字';
  $('#preview-body').replaceChildren(node('p', 'preview-text', entry.excerpt));
  try {
    const session = state.session;
    const e = await details.get(`history:${session}:${entry.id}`, () => call('Detail', session, entry.id));
    if (version !== detailVersion || !e) return;
    let content, imageText;
    const key = `${session}:${e.id}`;
    if (revealed !== key) revealed = '';
    const masked = !!e.secret && revealed !== key;
    if (masked) {
      content = node('p', 'preview-text', e.masked);
    } else if (e.kind === 'image') {
      const stage = node('div', 'image-stage'); const img = new Image(); img.alt = e.title; img.src = `data:image/png;base64,${e.image}`; stage.append(img);
      if (!demo) img.addEventListener('contextmenu', event => {
        event.preventDefault();
        if (session === state.session && currentEntry()?.id === e.id) toggleMenu();
      });
      imageText = imageTextPreview(document, e, () => copyImageText(session, e.id));
      content = stage;
      if (imageText) {
        // Status-only states (disabled, pending, failed, needsSQLite…) use a
        // compact thumbnail + note row so the explanation never scrolls out
        // of view; the ready state keeps the stacked, larger preview.
        content = node('div', imageText.button
          ? 'image-preview has-image-text'
          : 'image-preview has-image-text is-image-text-status');
        content.append(stage, imageText.section);
      }
    } else if (e.kind === 'link') {
      content = node('div', 'preview-link'); const orb = node('div', 'link-orb'); orb.append(icon('link'));
      let host = '链接'; try { host = new URL(e.text.trim()).hostname; } catch {}
      content.append(orb, node('h2', '', host), node('p', '', e.text));
    } else if (e.kind === 'code') {
      content = node('pre', 'preview-code', e.text);
    } else if (looksLikeMarkdown(e.text)) {
      content = node('div', 'preview-md');
      renderMarkdown(e.text, content);
    } else {
      content = node('p', 'preview-text', e.text);
    }
    $('#preview-body').replaceChildren(content); $('#preview-body').scrollTop = 0;
    const info = node('span', '', e.kind === 'image' ? `${e.width} × ${e.height} · PNG` : `${characterCount(e.text || '')} 个字符 · ${labels[e.kind] === '代码' ? '纯文本代码' : '纯文本'}`);
    const remove = node('button', 'icon-button delete-entry'); remove.title = `移除此条记录（${ctrlPlatform() ? 'Delete' : '⌘⌫'}）`; remove.setAttribute('aria-label', '移除此条记录'); remove.append(icon('trash'));
    remove.onclick = () => { if (session === state.session && currentEntry()?.id === e.id) removeEntry(); };
    imageTextReady = imageText?.button ? e.id : null;
    const actions = node('span', 'meta-actions'); actions.append(...(e.secret ? [revealButton(session, e.id, masked)] : []), ...(imageText?.button ? [imageText.button] : []), remove, moreButton());
    $('#preview-meta').replaceChildren(info, actions);
  } catch (err) { if (version === detailVersion) toast(message(err)); }
}
// Paste and copy always use the original; this only changes what the preview shows.
function revealButton(session, id, masked) {
  const button = node('button', 'reveal-secret', masked ? '显示' : '隐藏'); button.type = 'button';
  button.title = masked ? '显示原文' : '恢复遮罩'; button.setAttribute('aria-pressed', String(!masked));
  button.onclick = async () => {
    if (session !== state.session || currentEntry()?.id !== id) return;
    revealed = masked ? `${session}:${id}` : '';
    await updatePreview();
    $('#preview-meta .reveal-secret')?.focus();
  };
  return button;
}
// Copy-only: the text goes to the clipboard and never becomes a history entry.
async function copyImageText(session, id) {
  if (blocked() || choosing || session !== state.session || currentEntry()?.id !== id) return;
  choosing = true; actionButtons();
  try { toast((await call('CopyImageText', session, id)).message || '已复制图片文字'); }
  catch (err) { toast(message(err)); }
  finally { choosing = false; actionButtons(); }
}
async function phrasePreview(entry, version) {
  $('#type-label').textContent = '常用语';
  $('#preview-body').replaceChildren(node('p', 'preview-text', entry.excerpt));
  try {
    const p = await details.get(`phrase:${entry.id}`, () => call('PhraseDetail', entry.id));
    if (version !== detailVersion || !p) return;
    if (looksLikeMarkdown(p.text)) {
      const md = node('div', 'preview-md');
      renderMarkdown(p.text, md);
      $('#preview-body').replaceChildren(md);
    } else {
      $('#preview-body').replaceChildren(node('p', 'preview-text', p.text));
    }
    $('#preview-body').scrollTop = 0;
    const edit = node('button', 'icon-button edit-phrase'); edit.title = ctrlPlatform() ? '编辑（Ctrl E）' : '编辑（⌘E）'; edit.setAttribute('aria-label', '编辑这条常用语'); edit.append(icon('edit')); edit.onclick = editPhrase;
    const remove = node('button', 'icon-button delete-entry'); remove.title = `删除这条常用语（${ctrlPlatform() ? 'Delete' : '⌘⌫'}）`; remove.setAttribute('aria-label', '删除这条常用语'); remove.append(icon('trash')); remove.onclick = askDeletePhrase;
    const actions = node('span', 'meta-actions'); actions.append(edit, remove, moreButton());
    $('#preview-meta').replaceChildren(node('span', '', `${characterCount(p.text)} 个字符`), actions);
  } catch (err) { if (version === detailVersion) toast(message(err)); }
}
async function choose(copyOnly, pick, textAction) {
  if (blocked() || choosing) return;
  if (pick) {
    if (pick.index < 0 || pick.index >= pages.total || (pick.id && pages.entry(pick.index)?.id !== pick.id)) return;
    select(pick.index);
  }
  choosing = true; actionButtons();
  let dispatching = false;
  try {
    const ticket = await pages.pick();
    if (!pages.isCurrent(ticket) || blocked()) return;
    if (!copyOnly && (demo || state.platform === 'darwin' || state.platform === 'windows') && !state.accessible) {
      const accessible = await call('Permission');
      if (!pages.isCurrent(ticket) || blocked()) return;
      state.accessible = accessible; header();
      if (!accessible) {
        if (demo) { demoPasteAction = { ticket, textAction }; $('#permission-dialog').showModal(); return; }
        const decision = await call('PromptPastePermission', ticket.session);
        if (!pages.isCurrent(ticket) || blocked()) return;
        if (decision === 'settings') { await call('OpenPermission'); return; }
        if (decision !== 'copy') return;
        copyOnly = true;
      }
    }
    if (!pages.isCurrent(ticket) || blocked()) return;
    busy = dispatching = true; actionButtons();
    let result;
    if (textAction?.ids) result = await call('MergeText', ticket.session, textAction.ids, textAction.separator, copyOnly);
    else if (textAction?.mode) result = await call('ConvertCase', ticket.session, ticket.id, textAction.mode, copyOnly);
    else result = await call(ticket.view === 'phrases' ? 'InsertPhrase' : 'Choose', ticket.session, ticket.id, copyOnly);
    if (demo && !copyOnly && !state.pinned) $('#panel').classList.add('dismissed');
    toast(result.message);
  } catch (err) { toast(message(err)); }
  finally { choosing = false; if (dispatching) busy = false; render(); }
}
// The draft outlives the dialog: hiding the panel closes the editor but keeps
// the text, and returning to the phrases page reopens it.
function openEditor(next = draft) {
  draft = next;
  $('#phrase-editor-title').textContent = draft.id ? '编辑常用语' : draft.saveAs ? '存为常用语' : '新建常用语';
  $('#phrase-text').value = draft.text; $('#phrase-error').hidden = true; editorChanged();
  if (!$('#phrase-editor').open) $('#phrase-editor').showModal();
  $('#phrase-text').focus();
}
function editorChanged() { draft.text = $('#phrase-text').value; $('#phrase-save').disabled = !draft.text.trim(); }
function newPhrase() { if (!busy && !pages.error) openEditor(draft || { id: '', text: '', original: '' }); }
async function editPhrase() {
  if (blocked()) return;
  if (draft) return openEditor();
  const entry = currentEntry(), version = queryVersion; if (!entry) return;
  try { const p = await call('PhraseDetail', entry.id); if (version === queryVersion && currentEntry()?.id === p.id) openEditor({ id: p.id, text: p.text, original: p.text }); }
  catch (err) { toast(message(err)); refresh(entry.id); }
}
async function savePhrase() {
  if (!draft || $('#phrase-save').disabled) return;
  $('#phrase-save').disabled = true;
  try {
    const saved = await call('SavePhrase', draft.id, draft.text), saveAs = draft.saveAs;
    draft = null; $('#phrase-editor').close();
    // Saving from the history page keeps the user where they were.
    if (view !== 'phrases') { $('#list').focus({ preventScroll: true }); toast(saveAs ? '已存为常用语' : '常用语已保存'); return; }
    await refresh(saved.id);
    if (currentEntry()?.id !== saved.id) { $('#search').value = ''; $('#clear-search').hidden = true; await refresh(saved.id); }
    $('#list').focus({ preventScroll: true });
    toast('常用语已保存');
  } catch (err) { $('#phrase-error').textContent = message(err); $('#phrase-error').hidden = false; editorChanged(); }
}
function cancelEditor() {
  if (draft && draft.text !== draft.original) { if (!$('#confirm-discard').open) $('#confirm-discard').showModal(); return; }
  draft = null; $('#phrase-editor').close();
}
function askDeletePhrase() { if (!blocked() && currentEntry()) $('#confirm-phrase-delete').showModal(); }
async function removeEntry() {
  const entry = currentEntry(), session = state.session;
  if (blocked() || choosing || !entry) return;
  busy = true; actionButtons();
  try {
    restore = { index: indexAfterRemoval(pages.selected, pages.total), q: $('#search').value, kind };
    applyState(await call('Delete', session, entry.id)); toast('已移除这条记录');
  } catch (err) { restore = null; toast(message(err)); }
  finally { busy = false; render(); }
}
async function toggleEntryPin() {
  const entry = currentEntry(), session = state.session, q = $('#search').value, filter = kind;
  if (view !== 'history' || blocked() || choosing || !entry) return;
  busy = true; actionButtons();
  try {
    const { state: next, index } = await call('SetEntryPinned', session, q, filter, entry.id, !entry.entryPinned);
    if (session === state.session && next.session === session) {
      clearTimeout(reloadTimer);
      reloadTimer = setTimeout(reloadHistory, 0);
      toast('已保存置顶设置，正在刷新列表');
      return;
    }
    if (session === state.session && next.session !== session && index >= 0) restore = { index, q, kind: filter };
    applyState(next);
    toast(entry.entryPinned ? '已取消置顶' : '已置顶这条记录');
  } catch (err) { toast(message(err)); }
  finally { busy = false; render(); }
}
// Phrases hold text only, at most 64 KB; the editor opens prefilled so the
// text can be trimmed before it is kept.
const MAX_PHRASE_BYTES = 64 << 10;
async function saveAsPhrase() {
  if (blocked()) return;
  if (draft) return openEditor();
  const entry = currentEntry(), session = state.session; if (!entry) return;
  if (entry.kind === 'image') { toast('图片不能存为常用语'); return; }
  if (entry.secret) { toast('含密钥的内容不能存为常用语'); return; }
  try {
    const e = await details.get(`history:${session}:${entry.id}`, () => call('Detail', session, entry.id));
    if (!e || session !== state.session || currentEntry()?.id !== entry.id || draft) return;
    if (new TextEncoder().encode(e.text).length > MAX_PHRASE_BYTES) { toast('超过 64 KB，不能存为常用语'); return; }
    openEditor({ id: '', text: e.text, original: e.text, saveAs: true });
  } catch (err) { toast(message(err)); }
}
async function openLink() {
  const entry = currentEntry(), session = state.session;
  if (blocked() || choosing || !entry) return;
  if (entry.kind !== 'link') { toast('只有链接可以打开'); return; }
  try {
    if (!demo) { await call('OpenLink', session, entry.id); return; }
    const e = await details.get(`history:${session}:${entry.id}`, () => call('Detail', session, entry.id));
    const url = e?.text.trim() || '';
    if (/^https?:\/\//i.test(url)) window.open(url, '_blank', 'noopener,noreferrer'); else toast('只有链接可以打开');
  } catch (err) { toast(message(err)); }
}
async function saveImage() {
  const entry = currentEntry();
  if (blocked() || choosing || view !== 'history' || entry?.kind !== 'image') return;
  const session = state.session;
  choosing = true; actionButtons();
  try {
    if (demo) {
      const image = await details.get(`history:${session}:${entry.id}`, () => call('Detail', session, entry.id));
      if (!image?.image) throw new Error('图片无法读取');
      if (session !== state.session || currentEntry()?.id !== entry.id) return;
      const link = node('a'); link.href = `data:image/png;base64,${image.image}`; link.download = 'Clipnest.png'; link.click();
    } else if (await call('SaveImage', session, entry.id)) {
      toast('图片已保存');
    }
  } catch (err) { toast(message(err)); }
  finally { choosing = false; actionButtons(); }
}
// The selected entry and every one above it wait for ⌘V once the panel hides.
async function startSequence() {
  if (blocked() || choosing) return;
  choosing = true; actionButtons();
  try {
    const ticket = await pages.pick();
    if (!pages.isCurrent(ticket) || blocked() || ticket.view !== 'history') return;
    await call('StartSequence', ticket.session, ticket.q, ticket.kind, ticket.index, ticket.id);
    if (demo) toast('演示：已开始顺序粘贴，桌面版每次 ⌘V 粘贴下一条');
  } catch (err) { toast(message(err)); }
  finally { choosing = false; actionButtons(); }
}
async function stopSequence() {
  try { applyState(await call('StopSequence')); toast('已停止顺序粘贴'); } catch (err) { toast(message(err)); }
}
$('#sequence-stop').onclick = stopSequence;
const dialogs = entryDialogs({ call, context, currentEntry, blocked, choose, toast, message, selected: () => pages.selected });
// Menu items and shortcuts share one dispatcher, so both behave the same.
function perform(action) {
  switch (action.type) {
    case 'choose': choose(false); break;
    case 'copy': choose(true); break;
    case 'edit': editPhrase(); break;
    case 'phrase-shortcut': dialogs.editShortcut(); break;
    case 'reorder': reorder(action.delta); break;
    case 'sequence': startSequence(); break;
    case 'pin-entry': toggleEntryPin(); break;
    case 'convert-case': choose(false, undefined, { mode: action.mode }); break;
    case 'merge-text': dialogs.openMerge(); break;
    case 'save-phrase': saveAsPhrase(); break;
    case 'save-image': saveImage(); break;
    case 'open-link': openLink(); break;
    case 'image-text': { const e = currentEntry(); if (e && imageTextReady === e.id) copyImageText(state.session, e.id); break; }
    case 'delete': if (view === 'phrases') askDeletePhrase(); else removeEntry(); break;
  }
}
function moreButton() {
  const more = node('button', 'icon-button more-actions'); more.type = 'button';
  more.title = `更多操作（${ctrlPlatform() ? 'Ctrl /' : '⌘/'}）`; more.setAttribute('aria-label', '更多操作'); more.setAttribute('aria-haspopup', 'menu');
  more.append(icon('more')); more.onclick = toggleMenu;
  return more;
}
function toggleMenu() {
  const menu = $('#action-menu');
  if (menu.open) { menu.close(); return; }
  if ($('#app-menu').open) { $('#app-menu').close(); return; }
  const entry = currentEntry(); if (!entry || blocked() || choosing) return;
  const requested = context();
  const desktopPaste = demo || state.platform === 'darwin' || state.platform === 'windows';
  const items = $('#action-menu-items'); items.replaceChildren();
  const makeMenuItem = action => {
    const item = node('button', `menu-item${action.danger ? ' menu-danger' : ''}`); item.type = 'button'; item.setAttribute('role', 'menuitem');
    item.append(node('span', '', action.label)); if (action.shortcut) item.append(node('kbd', '', action.shortcut));
    item.onclick = () => { menu.close(); perform(action); };
    // Like a native menu, one highlight follows both the pointer and the arrows.
    item.addEventListener('pointermove', () => { if (document.activeElement !== item) item.focus({ preventScroll: true }); });
    return item;
  };
  const actionContext = { view, kind: entry.kind, secret: !!entry.secret, entryPinned: entry.entryPinned, imageText: imageTextReady === entry.id, index: pages.selected, total: pages.total, hasQuery: !!$('#search').value, ctrl: ctrlPlatform(), phraseShortcuts: desktopPaste };
  for (const action of entryActions(actionContext)) {
    if (action.danger) { const line = node('div', 'menu-separator'); line.setAttribute('role', 'separator'); items.append(line); }
    items.append(makeMenuItem(action));
  }
  // Open above the ⋯ button, or above the preview row before it renders.
  const anchor = ($('#preview-meta .more-actions') || $('#preview-meta')).getBoundingClientRect();
  menu.style.right = `${Math.max(8, innerWidth - anchor.right)}px`; menu.style.bottom = `${Math.max(8, innerHeight - anchor.top + 6)}px`;
  menuReturnFocus = document.activeElement;
  menu.showModal(); items.querySelector('.menu-item')?.focus();
  if (desktopPaste && view === 'history' && pages.total > 1) {
    const copyItem = items.children[1];
    call('SequenceCount', requested.session, requested.revision, requested.q, requested.kind, entry.id).then(count => {
      if (!menu.open || !copyItem.isConnected || requested.session !== state.session || requested.revision !== queryVersion) return;
      const action = entryActions({ ...actionContext, sequence: count }).find(item => item.type === 'sequence');
      if (action) copyItem.after(makeMenuItem(action));
    }).catch(() => {});
  }
}
function moveMenuFocus(delta) {
  const open = $('#app-menu').open ? '#app-menu' : '#action-menu';
  const items = $$(`${open} .menu-item`), current = items.indexOf(document.activeElement);
  items[current < 0 ? 0 : Math.max(0, Math.min(items.length - 1, current + delta))]?.focus();
}
// An action that opens its own dialog (editor, delete confirmation) keeps focus.
$('#action-menu').addEventListener('close', () => {
  if (!$('dialog[open]') && menuReturnFocus?.isConnected) menuReturnFocus.focus({ preventScroll: true });
  menuReturnFocus = null;
});
async function checkForUpdates() {
  if (busy) return;
  if (demo) { toast('演示：桌面版会检查更新'); return; }
  try { await call('CheckForUpdates'); } catch (e) { toast(message(e)); }
}
async function openFeedback() {
  if (busy) return;
  if (demo) { globalThis.open?.('https://github.com/echoVic/clipnest/issues/new', '_blank', 'noopener,noreferrer'); return; }
  try { await call('OpenFeedback'); } catch (e) { toast(message(e)); }
}
async function quitApp() {
  if (busy) return;
  if (demo) { $('#panel').classList.add('dismissed'); toast('演示：桌面版会退出 Clipnest'); return; }
  try { await call('Quit'); } catch (e) { toast(message(e)); }
}
function toggleAppMenu() {
  const menu = $('#app-menu');
  if (menu.open) { menu.close(); return; }
  if (busy) return;
  if ($('#action-menu').open) $('#action-menu').close();
  const items = $('#app-menu-items'); items.replaceChildren();
  const ctrl = ctrlPlatform();
  const addItem = ({ label, shortcut, danger, run }) => {
    const item = node('button', `menu-item${danger ? ' menu-danger' : ''}`); item.type = 'button'; item.setAttribute('role', 'menuitem');
    item.append(node('span', '', label)); if (shortcut) item.append(node('kbd', '', shortcut));
    item.onclick = () => { menu.close(); run(); };
    item.addEventListener('pointermove', () => { if (document.activeElement !== item) item.focus({ preventScroll: true }); });
    items.append(item);
  };
  addItem({ label: '偏好设置…', shortcut: ctrl ? 'Ctrl ,' : '⌘ ,', run: openSettings });
  addItem({ label: '检查更新…', run: checkForUpdates });
  addItem({ label: '问题反馈…', run: openFeedback });
  const sep = node('div', 'menu-separator'); sep.setAttribute('role', 'separator'); items.append(sep);
  addItem({ label: '退出 Clipnest', shortcut: ctrl ? 'Ctrl Q' : '⌘ Q', danger: true, run: quitApp });
  const anchor = $('#app-menu-button').getBoundingClientRect?.();
  if (anchor) {
    menu.style.right = `${Math.max(8, (globalThis.innerWidth || 0) - anchor.right)}px`;
    menu.style.top = `${Math.max(8, anchor.bottom + 6)}px`;
    menu.style.bottom = 'auto';
  }
  menuReturnFocus = document.activeElement;
  $('#app-menu-button').setAttribute('aria-expanded', 'true');
  menu.showModal();
  [...(items.children || [])].find(el => el.className?.includes('menu-item'))?.focus?.();
}
$('#app-menu-button').onclick = toggleAppMenu;
$('#app-menu').addEventListener('close', () => {
  $('#app-menu-button').setAttribute('aria-expanded', 'false');
  if (!$('dialog[open]') && menuReturnFocus?.isConnected) menuReturnFocus.focus({ preventScroll: true });
  menuReturnFocus = null;
});
async function deletePhrase() {
  $('#confirm-phrase-delete').close();
  const index = pages.selected, entry = currentEntry(); if (!entry) return;
  const neighbor = pages.entry(index + 1)?.id ?? pages.entry(index - 1)?.id;
  try { await call('DeletePhrase', entry.id); await refresh(neighbor); toast('已删除这条常用语'); }
  catch (err) { toast(message(err)); refresh(entry.id); }
}
async function reorder(delta) {
  const entry = currentEntry(); if (!entry || reordering || blocked()) return;
  reordering = true;
  try { await call('MovePhrase', entry.id, delta); await refresh(entry.id); } catch (err) { toast(message(err)); refresh(entry.id); } finally { reordering = false; }
}
async function togglePin() {
  if (busy) return;
  try { applyState(await call('SetPinned', state.session, !state.pinned)); } catch (err) { toast(message(err)); }
}
$('#pin').onclick = togglePin;
async function toggleFullscreen() {
  if (busy) return;
  try { applyState(await call('SetFullscreen', state.session, !state.fullscreen)); } catch (err) { toast(message(err)); }
}
$('#fullscreen').onclick = toggleFullscreen;
async function dismiss() {
  if (busy) return;
  invalidateSearch(); ++detailVersion; clearTimeout(queryTimer); queryScheduled = true;
  await call('Dismiss'); if (demo) $('#panel').classList.add('dismissed');
}

$('#search').addEventListener('input', () => {
  invalidateSearch(); queryScheduled = true; details.clear();
  $('#clear-search').hidden = !$('#search').value; clearTimeout(queryTimer); queryTimer = setTimeout(refresh, 60); render();
});
$('#list-retry').onclick = async () => {
  if (view === 'history' && panelReadError(state)) { await dismiss(); return; }
  queryPending = true; actionButtons(); await pages.retry(); queryPending = !pages.pages.size && !pages.error; render();
};
$('#clear-search').onclick = () => { $('#search').value = ''; $('#clear-search').hidden = true; refresh(); $('#search').focus(); };
$$('.filters button').forEach(b => b.onclick = () => { if (busy) return; kind = b.dataset.kind; $$('.filters button').forEach(x => { x.classList.toggle('active', x === b); x.setAttribute('aria-pressed', x === b); }); refresh(); });
$$('.views button').forEach(b => b.onclick = () => switchView(b.dataset.view));
$('#paste').onclick = () => choose(false); $('#copy-only').onclick = () => choose(true); $('#dismiss').onclick = dismiss;
const pauseRecording = async () => {
  if (busy) return;
  busy = true; header(); actionButtons();
  try { const next = await call('Pause', !state.paused); state.paused = next.paused; state.clipboardAccess = next.clipboardAccess; toast(state.paused ? '已暂停，新的复制不会保存' : '已恢复记录'); }
  catch (e) { toast(message(e)); }
  finally { busy = false; header(); actionButtons(); }
};
$('#pause').onclick = $('#record-pause').onchange = pauseRecording;
preferencesTabs($('#preferences'));
const exclusions = preferencesExclusions(document, { call, demo });
const privacySettings = preferencesPrivacy(document, { call });
// The demo lists the same keys as the native preferences window.
let shortcutsShown = false;
async function showShortcuts() {
  if (shortcutsShown) return;
  shortcutsShown = true;
  try {
    const response = await fetch(new URL('shortcuts.json', import.meta.url));
    if (!response.ok) throw Error(`HTTP ${response.status}`);
    renderShortcutGroups($('#shortcut-groups'), await response.json(), ctrlPlatform());
  } catch {
    shortcutsShown = false;
    $('#shortcut-groups').textContent = '快捷键列表加载失败，重新打开偏好设置再试。';
  }
}
async function openSettings() {
  if (busy) return;
  if (!demo) {
    try { await call('OpenPreferences'); } catch (e) { toast(message(e)); }
    return;
  }
  $('#preferences').showModal();
  showShortcuts();
  await exclusions.refresh();
  await privacySettings.refresh();
  try { state.accessible = await call('Permission'); state.clipboardAccess = await call('ClipboardPermission'); header(); }
  catch (e) { toast(message(e)); }
}
$('#settings').onclick = openSettings;
$('#clipboard-settings').onclick = async () => {
  if (demo) { $('#clipboard-dialog').showModal(); return; }
  try { await call('OpenClipboardPermission'); } catch (e) { toast(message(e)); }
};
async function requestClipboard() {
  if (busy || state.paused) return;
  busy = true; clipboardPrompt(); actionButtons();
  try {
    applyState(await call(demo ? 'RequestClipboardPermission' : 'ConfirmClipboardPermission'));
    toast(demo ? '演示：未读取系统剪贴板' : state.clipboardAccess === 'allowed' ? '已允许自动记录' : '已读取当前内容；自动记录需在系统设置中改为「允许」');
  } catch (e) {
    try { state.clipboardAccess = await call('ClipboardPermission'); } catch { state.clipboardAccess = 'unknown'; }
    toast(message(e));
  } finally { busy = false; header(); render(); }
}
$('#clipboard-request').onclick = () => {
  if (busy || state.paused) return;
  if (demo) { $('#clipboard-dialog').showModal(); return; }
  return requestClipboard();
};
$('#clipboard-confirm').onclick = () => { $('#clipboard-dialog').close(); return requestClipboard(); };
$('#clipboard-dialog-settings').onclick = async () => {
  try { await call('OpenClipboardPermission'); if (demo) toast('演示：桌面版会打开系统设置'); } catch (e) { toast(message(e)); }
};
$('#migrate-storage').onclick = $('#migrate-settings').onclick = migrateStorage;
$('#image-text-toggle').onchange = setImageText;
$('#retention-save').onclick = saveRetention;
for (const input of [$('#retention-size'), $('#retention-days'), $('#retention-count')]) input.oninput = () => { retentionDirty = true; $('#retention-error').hidden = true; };
$('#migration-later').onclick = () => { migrationDismissed = true; storagePrompt(); $('#list').focus({ preventScroll: true }); };
$$('.close-dialog').forEach(b => b.onclick = () => b.closest('dialog').close());
$$('dialog').forEach(d => d.addEventListener('click', e => { const r = d.getBoundingClientRect(); if (e.target === d && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom)) d === $('#phrase-editor') ? cancelEditor() : d.close(); }));
$('#new-phrase').onclick = $('#empty-new').onclick = newPhrase;
$('#phrase-text').addEventListener('input', () => { $('#phrase-error').hidden = true; editorChanged(); });
$('#phrase-text').addEventListener('keydown', e => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.isComposing) { e.preventDefault(); savePhrase(); } });
$('#phrase-save').onclick = savePhrase; $('#phrase-cancel').onclick = cancelEditor;
$('#phrase-editor').addEventListener('cancel', e => { e.preventDefault(); cancelEditor(); });
$('#keep-editing').onclick = () => { $('#confirm-discard').close(); $('#phrase-text').focus(); };
$('#discard-phrase').onclick = () => { draft = null; $('#confirm-discard').close(); $('#phrase-editor').close(); };
$('#confirm-phrase-delete-button').onclick = deletePhrase;
$('#clear-history').onclick = () => { $('#preferences').close(); $('#confirm-clear').showModal(); };
$('#confirm-delete').onclick = async () => {
  if (busy) return;
  busy = true; actionButtons();
  try { applyState(await call('Clear')); $('#confirm-clear').close(); toast('所有历史已清空'); }
  catch (e) { toast(message(e)); }
  finally { busy = false; render(); }
};
$('#permission-open').onclick = async () => { try { await call('OpenPermission'); } catch (e) { toast(message(e)); } };
// Only the demo shows this dialog; the desktop checks for updates from the
// native preferences window. The entry stays visible but disabled.
$('#check-update').disabled = demo;
$('#check-update').title = demo ? '浏览器演示；桌面版可检查更新' : '检查新版本';
$('#permission-copy').onclick = () => {
  const action = demoPasteAction;
  $('#permission-dialog').close();
  if (action && pages.isCurrent(action.ticket)) choose(true, undefined, action.textAction);
};
$('#permission-dialog').addEventListener('close', () => { if (!$('#permission-dialog').open) demoPasteAction = null; });
$('#reopen').onclick = async () => {
  invalidateSearch(); ++detailVersion; clearTimeout(queryTimer); queryScheduled = true;
  applyState(await call('State'), true);
};
$('#list').addEventListener('scroll', () => { listScroll.schedule(); }, { passive: true });
new ResizeObserver(scheduleRender).observe($('#list'));
setupSplitPane({ workspace: $('#workspace'), splitter: $('#splitter'), storage: localStorage, body: document.body, onResize: scheduleRender });
if (demo) setupDemoResize({ panel: $('#panel'), handles: $$('.resize-handle'), body: document.body, onResize: scheduleRender });
$('#list').addEventListener('wheel', event => {
  if (busy || event.ctrlKey || Math.abs(event.deltaX) > Math.abs(event.deltaY)) return;
  event.preventDefault(); const step = wheel.consume(event.deltaY, event.deltaMode, performance.now());
  if (step) { select(moveIndex(pages.selected, step, pages.total), 'wheel'); $('#list').focus({ preventScroll: true }); }
  if (wheelPreview.pending) wheelPreview.schedule(updatePreview);
}, { passive: false });

document.addEventListener('keydown', event => {
  if (migrating) { event.preventDefault(); return; }
  // The native panel also handles unclaimed Escape. Claim it even when an
  // IME uses the legacy 229 key code, without closing its composition.
  if (event.key === 'Escape' && (event.isComposing || event.keyCode === 229)) { event.preventDefault(); return; }
  const typing = event.target.matches('input,textarea,select,[contenteditable=true]');
  const action = keyAction(event, { demo, dialogOpen: !!$('dialog[open]'), busy, typing, atList: event.target === document.body || event.target === $('#list'), view, hasQuery: !!$('#search').value, hasSelection: pages.selected >= 0, menuOpen: $('#action-menu').open || $('#app-menu').open, count: pages.total });
  if (!action) return;
  event.preventDefault();
  switch (action.type) {
    case 'cancel-dialog': {
      const dialog = event.target.closest('dialog[open]') || $$('dialog[open]').at(-1);
      if (dialog === $('#phrase-editor')) cancelEditor(); else dialog?.close();
      break;
    }
    case 'reopen': $('#reopen').click(); break;
    case 'clear-search': $('#search').value = ''; $('#clear-search').hidden = true; refresh(); $('#list').focus(); break;
    case 'dismiss': dismiss(); break;
    case 'search': $('#search').focus(); break;
    case 'settings': openSettings(); break;
    case 'pin': togglePin(); break;
    case 'fullscreen': toggleFullscreen(); break;
    case 'quit': quitApp(); break;
    case 'menu': toggleMenu(); break;
    case 'menu-move': moveMenuFocus(action.delta); break;
    case 'select': select(moveIndex(pages.selected, action.delta, pages.total)); if (!typing) $('#list').focus({ preventScroll: true }); break;
    case 'view': switchView(action.view); break;
    case 'number': choose(false, { index: action.index }); break;
    case 'new': newPhrase(); break;
    default: perform(action);
  }
});
const mq = matchMedia('(prefers-color-scheme:dark)');
function applyTheme() { const theme = $('#theme').value; document.documentElement.dataset.theme = theme === 'system' ? (mq.matches ? 'dark' : 'light') : theme; }
let appearanceRevision = 0;
function syncTheme(source) {
  if (!['system', 'light', 'dark'].includes(source)) return;
  appearanceRevision++;
  $('#theme').value = source;
  try { localStorage.setItem('clipnest-theme', source); } catch {}
  applyTheme();
}
let savedTheme = 'system';
try { savedTheme = localStorage.getItem('clipnest-theme') || 'system'; } catch {}
syncTheme(['system', 'light', 'dark'].includes(savedTheme) ? savedTheme : 'system');
$('#theme').onchange = async () => {
  const source = $('#theme').value;
  if (demo) { syncTheme(source); return; }
  try { await call('SetAppearance', source); } catch (e) { toast(message(e)); }
};
$('#start-view').onchange = async () => {
  const mode = $('#start-view').value;
  if (!demo) return;
  try { applyState(await call('SetStartView', mode)); toast('默认显示已更新'); }
  catch (e) { toast(message(e)); }
};
mq.addEventListener('change', applyTheme);
api.on('clipnest:appearance', syncTheme);
if (!demo) {
  const revision = appearanceRevision;
  call('RestoreAppearance', $('#theme').value).then(source => {
    if (revision === appearanceRevision) syncTheme(source);
  }).catch(e => toast(message(e)));
}
// A copy while the panel shows. Swap in the new snapshot only while nothing
// holds the old one: on the history page, no dialog or menu, no paste or load.
let reloading = false, reloadTimer = 0, heldPanel = null;
const reloadable = () => view === 'history' && !busy && !choosing && !migrating && !state.loading && !queryPending && !$('dialog[open]');
async function reloadHistory() {
  clearTimeout(reloadTimer); reloadTimer = 0;
  if (reloading) return;
  if (!reloadable()) { reloadTimer = setTimeout(reloadHistory, 300); return; }
  reloading = true;
  const session = state.session, list = $('#list'), index = pages.selected, q = $('#search').value;
  // At the top, follow the newest copy; anywhere else, keep the entry.
  const follow = index <= 0 && list.scrollTop === 0, offset = index * ROW_HEIGHT - list.scrollTop;
  try {
    const { state: next, index: found } = await call('Reload', session, q, kind, follow ? '' : currentEntry()?.id ?? '');
    if (next.session !== session && session === state.session) {
      restore = follow ? { index: 0, q, kind } : found >= 0 ? { index: found, q, kind, top: Math.max(0, found * ROW_HEIGHT - offset) } : { index, q, kind };
    }
    applyState(next);
  } catch (err) { toast(message(err)); }
  finally {
    reloading = false;
    const held = heldPanel; heldPanel = null;
    if (held) applyState(held);
  }
}
api.on('clipnest:history-changed', session => { if (session === state.session) reloadHistory(); });
// A reload's own reply carries its new session; a broadcast that races it
// waits, so it is not taken for the panel reopening.
api.on('clipnest:panel', data => {
  if (reloading && data.session !== state.session) { heldPanel = data; return; }
  applyState(data, !busy && data.session !== state.session);
});
if (!demo) {
  const applyPreferences = preferences => {
    const root = document.documentElement;
    root.classList.toggle('reduce-motion', !!preferences.reduceMotion);
    root.classList.toggle('reduce-transparency', !!preferences.reduceTransparency);
    root.classList.toggle('high-contrast', !!preferences.highContrast);
  };
  applyPreferences(window.mygo.preferences);
  window.mygo.on('mygo:preferences', applyPreferences);
}
try { applyState(await call('State'), true); } catch (e) { $('#notice').hidden = false; $('#notice').textContent = `无法加载历史：${message(e)}`; }
