import test from 'node:test';
import assert from 'node:assert/strict';

const deferred = () => {
  let resolve, reject;
  const promise = new Promise((a, b) => { resolve = a; reject = b; });
  return { promise, resolve, reject };
};
const page = (offset = 0, q = '') => ({
  offset, total: 100,
  entries: Array.from({ length: 50 }, (_, i) => ({
    id: `${q || 'item'}-${offset + i}`, kind: 'text', title: q || 'Item', excerpt: q || 'Item', created: 0,
  })),
});

class Element {
  constructor() {
    this.dataset = {}; this.style = {}; this.attributes = {}; this.listeners = {};
    this.classList = { add() {}, remove() {}, toggle() {} };
    this.value = ''; this.textContent = ''; this.children = []; this.clientHeight = 280; this.scrollTop = 0;
  }
  append(...nodes) { this.children.push(...nodes); }
  replaceChildren(...nodes) { this.children = nodes; }
  setAttribute(key, value) { this.attributes[key] = value; }
  removeAttribute(key) { delete this.attributes[key]; }
  addEventListener(event, fn) { this.listeners[event] = fn; }
  focus() {}
  matches() { return false; }
  getBoundingClientRect() { return { right: 640, top: 360 }; }
  close() { this.open = false; }
  showModal() { this.open = true; }
  querySelector(selector) { return this.children.find(child => child.className?.split(' ').includes(selector.slice(1))); }
  querySelectorAll() { return []; }
}

async function app(t, permissionState = {}, appearance = {}) {
  const elements = new Map(), events = new Map(), calls = [], timers = new Map(), frames = new Map();
  const stored = new Map([['clipnest-theme', appearance.saved ?? null]]);
  let clock = 0, timerID = 0, frameID = 0, session = 1, openDialog = null;
  const documentListeners = new Map();
  const get = selector => {
    if (!elements.has(selector)) elements.set(selector, new Element());
    return elements.get(selector);
  };
  const filters = ['all', 'text', 'link'].map(kind => Object.assign(new Element(), { dataset: { kind } }));
  const views = ['history', 'phrases'].map(view => Object.assign(new Element(), { dataset: { view } }));
  const state = () => ({ session, loading: false, paused: false, total: 100, entries: page().entries, accessible: true, version: '0.1.5', platform: 'demo', clipboardAccess: 'allowed', storage: { backend: 'sqlite', retention: { maxMiB: 512, keepDays: 0, maxEntries: 0 } }, ...permissionState });
  const bridge = {
    preferences: {},
    on: (event, fn) => events.set(event, fn),
    async call(method, ...args) {
      method = method.replace('Desktop.', '');
      calls.push({ method, args });
      if (bridge.handle) {
        const response = bridge.handle(method, args);
        if (response !== undefined) return response;
      }
      switch (method) {
        case 'RestoreAppearance': return appearance.restore ?? args[0];
        case 'State': return state();
        case 'Permission': return state().accessible;
        case 'ClipboardPermission': return state().clipboardAccess;
        case 'RequestClipboardPermission': case 'ConfirmClipboardPermission': return state();
        case 'Pause': return { ...state(), paused: args[0] };
        case 'Page': return page(args.at(-2), args[2]);
        case 'Detail': return { id: args[1], kind: 'text', title: 'Detail', text: 'Full detail' };
        case 'Phrases': return [{ id: 'phrase-exact', excerpt: 'Phrase' }];
        case 'PhraseDetail': return { id: args[0], text: 'Full phrase' };
        case 'Choose': case 'InsertPhrase': return { copied: false, pasted: false, message: 'Mock only' };
        case 'Reload': return { state: state(), index: -1 };
        default: return null;
      }
    },
  };
  const globals = {
    document: {
      body: new Element(), documentElement: new Element(),
      querySelector: selector => selector === 'dialog[open]' ? openDialog : get(selector),
      querySelectorAll: selector => selector === '.filters button' ? filters : selector === '.views button' ? views : [],
      createElement: () => new Element(), createElementNS: () => new Element(),
      createTextNode: text => text, createDocumentFragment: () => new Element(), addEventListener: (event, fn) => documentListeners.set(event, fn),
    },
    window: { mygo: bridge }, location: { search: '' },
    localStorage: { getItem: key => stored.get(key), setItem: (key, value) => stored.set(key, value) },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    Image: Element, innerWidth: 800, innerHeight: 480,
    ResizeObserver: class { observe() {} },
    requestAnimationFrame: fn => { frames.set(++frameID, fn); return frameID; },
    setTimeout: (fn, delay) => { timers.set(++timerID, { fn, at: clock + delay }); return timerID; },
    clearTimeout: id => timers.delete(id),
  };
  const saved = new Map(Object.keys(globals).map(key => [key, Object.getOwnPropertyDescriptor(globalThis, key)]));
  for (const [key, value] of Object.entries(globals)) Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
  t.after(() => {
    for (const [key, descriptor] of saved) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor);
      else delete globalThis[key];
    }
  });
  const settle = async () => {
    for (let i = 0; i < 12; i++) await Promise.resolve();
    const queued = [...frames.values()]; frames.clear(); queued.forEach(fn => fn());
    for (let i = 0; i < 12; i++) await Promise.resolve();
  };
  await import(`./app.js?search-test=${Math.random()}`);
  await settle();
  return {
    get, calls, bridge, filters, views, settle, events, stored, state,
    dialog(open) { openDialog = open ? new Element() : null; },
    async keydown(key, mods = {}) {
      documentListeners.get('keydown')({ key, target: get('#list'), metaKey: false, ctrlKey: false, altKey: false, shiftKey: false, repeat: false, isComposing: false, keyCode: 0, defaultPrevented: false, preventDefault() {}, ...mods });
      await settle();
    },
    async input(q) { get('#search').value = q; get('#search').listeners.input(); },
    async advance(ms) {
      clock += ms;
      for (const [id, timer] of [...timers]) if (timer.at <= clock) { timers.delete(id); timer.fn(); }
      await settle();
    },
    async reopen(loading = false) {
      session++; events.get('clipnest:panel')({ ...state(), loading }); await settle();
    },
    async ready() { events.get('clipnest:panel')(state()); await settle(); },
  };
}

test('right-clicking an image uses the app save action for that history entry', async t => {
  const image = { id: 'image-1', kind: 'image', title: '图片', created: 0, image: 'aW1hZ2U=' };
  const ui = await app(t, { entries: [image], total: 1 });
  ui.bridge.handle = method => {
    if (method === 'Detail') return image;
    if (method === 'SaveImage') return true;
  };
  await ui.reopen();
  const img = ui.get('#preview-body').children[0].children[0];
  let prevented = false;
  img.listeners.contextmenu?.({ clientX: 500, clientY: 250, preventDefault() { prevented = true; } });
  assert.ok(prevented, 'the embedded browser should not handle saving this image');
  const save = ui.get('#action-menu-items').children.find(item => item.children[0]?.textContent === '图片另存为…');
  assert.ok(save);
  save.onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'SaveImage')?.args, [2, image.id]);
  assert.equal(ui.get('#toast').textContent, '图片已保存');

  ui.bridge.handle = method => method === 'SaveImage' ? false : undefined;
  ui.get('#toast').textContent = '';
  img.listeners.contextmenu({ clientX: 500, clientY: 250, preventDefault() {} });
  ui.get('#action-menu-items').children.find(item => item.children[0]?.textContent === '图片另存为…').onclick();
  await ui.settle();
  assert.equal(ui.get('#toast').textContent, '', 'canceling does not report success');

  ui.bridge.handle = method => { if (method === 'SaveImage') throw Error('图片保存失败：目录无法写入'); };
  img.listeners.contextmenu({ preventDefault() {} });
  ui.get('#action-menu-items').children.find(item => item.children[0]?.textContent === '图片另存为…').onclick();
  await ui.settle();
  assert.equal(ui.get('#toast').textContent, '图片保存失败：目录无法写入');
});

test('input invalidates Search before debounce and propagates the latest revision to Page', async t => {
  const ui = await app(t);
  ui.calls.length = 0;
  await ui.input('o'); await ui.input('old'); await ui.input('latest');
  const searches = ui.calls.filter(c => c.method === 'Search');
  assert.equal(searches.length, 3);
  assert.ok(searches.every(c => c.args[0] === 1));
  assert.ok(searches[0].args[1] < searches[1].args[1] && searches[1].args[1] < searches[2].args[1]);
  await ui.advance(59);
  assert.equal(ui.calls.filter(c => c.method === 'Page').length, 0);
  await ui.advance(1);
  const read = ui.calls.find(c => c.method === 'Page');
  assert.deepEqual(read.args, [1, ui.calls.filter(c => c.method === 'Search').at(-1).args[1], 'latest', 'all', 0, 50]);
  assert.equal(ui.get('#paste').disabled, false);
});

test('filter, view, refresh, dismiss and reopen use noncolliding revisions without changing frozen IDs', async t => {
  const ui = await app(t);
  assert.ok(ui.calls.some(c => c.method === 'Search'));
  ui.filters[1].onclick(); await ui.settle();
  const filtered = ui.calls.filter(c => c.method === 'Page').at(-1);
  assert.equal(filtered.args[3], 'text');
  ui.views[1].onclick(); await ui.settle();
  await ui.get('#copy-only').onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'InsertPhrase').args, [1, 'phrase-exact', true]);
  ui.get('#clear-search').onclick(); await ui.settle();
  await ui.get('#dismiss').onclick();
  const dismissed = ui.calls.filter(c => c.method === 'Search').at(-1).args[1];
  await ui.reopen();
  const searches = ui.calls.filter(c => c.method === 'Search');
  assert.ok(searches.every((c, i) => !i || c.args[1] > searches[i - 1].args[1]));
  assert.ok(searches.at(-1).args[1] > dismissed);
  assert.equal(searches.at(-1).args[0], 2);
});

test('obsolete Search and Page failures do not block the newer results or detail preview', async t => {
  const ui = await app(t), oldSearch = deferred(), oldPage = deferred();
  ui.bridge.handle = (method, args) => {
    if (method === 'Search' && ui.get('#search').value === 'old') return oldSearch.promise;
    if (method === 'Page' && args[2] === 'old') return oldPage.promise;
  };
  await ui.input('old'); await ui.advance(60);
  assert.ok(ui.calls.some(c => c.method === 'Page' && c.args[2] === 'old'));
  await ui.input('latest'); await ui.advance(60);
  oldSearch.reject(Error('obsolete Search')); oldPage.reject(Error('cancelled old Page'));
  await ui.settle();
  assert.equal(ui.get('#paste').disabled, false);
  assert.equal(ui.get('#list').hidden, false);
  assert.notEqual(ui.get('#toast').textContent, 'obsolete Search');
  assert.equal(ui.get('#preview-body').children[0].textContent, 'Full detail');
  await ui.get('#copy-only').onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'Choose').args, [1, 'latest-0', true]);
});

test('reopen invalidates immediately while State is pending and prevents debounce from dispatching', async t => {
  const ui = await app(t), state = deferred();
  await ui.input('old');
  ui.bridge.handle = method => method === 'State' ? state.promise : undefined;
  const previous = ui.calls.filter(c => c.method === 'Search').at(-1).args[1];
  const reopen = ui.get('#reopen').onclick();
  assert.ok(ui.calls.filter(c => c.method === 'Search').at(-1).args[1] > previous);
  await ui.advance(60);
  assert.equal(ui.calls.filter(c => c.method === 'Page').length, 0);
  state.resolve({ session: 2, loading: false, total: 100, entries: page().entries, accessible: true, platform: 'demo' });
  await reopen; await ui.settle();
  assert.equal(ui.calls.filter(c => c.method === 'Search').at(-1).args[0], 2);
  assert.equal(ui.get('#paste').disabled, false);
});

test('a loading native panel waits for its reader before requesting Search', async t => {
  const ui = await app(t);
  ui.calls.length = 0;
  ui.bridge.handle = method => {
    if (method === 'Search') throw Error('历史正在加载，请稍后再试');
  };
  await ui.reopen(true);
  assert.equal(ui.calls.filter(c => c.method === 'Search').length, 0);
  assert.equal(ui.get('#paste').disabled, true);
  ui.bridge.handle = null;
  await ui.ready();
  assert.equal(ui.calls.filter(c => c.method === 'Search').length, 1);
  assert.equal(ui.get('#paste').disabled, false);
  assert.notEqual(ui.get('#toast').textContent, '历史正在加载，请稍后再试');
});

test('clipboard permission is separate from Accessibility and never requested on open', async t => {
  const ui = await app(t, { platform: 'darwin', clipboardAccess: 'ask', accessible: true });
  assert.equal(ui.get('#clipboard-request').hidden, false);
  assert.equal(ui.get('#clipboard-settings').hidden, false);
  assert.match(ui.get('#clipboard-status').textContent, /询问/);
  assert.match(ui.get('#status').children[1], /等待授权/);
  assert.equal(ui.get('#permission-status').textContent, '已允许，选完即可粘贴到原应用。');
  assert.equal(ui.get('#copy-only').disabled, false);
  assert.ok(!ui.calls.some(c => c.method === 'RequestClipboardPermission'));
  await ui.get('#settings').onclick();
  assert.ok(!ui.calls.some(c => c.method === 'RequestClipboardPermission'));
  assert.match(ui.get('#clipboard-status').textContent, /询问/);
  ui.calls.length = 0;
  await ui.get('#clipboard-request').onclick();
  assert.equal(ui.calls.filter(c => c.method === 'ConfirmClipboardPermission').length, 1);
  assert.equal(ui.get('#clipboard-request').disabled, false);
  assert.equal(ui.get('#retention-fields').disabled, false);
  assert.equal(ui.get('#retention-save').disabled, false);
});

test('denied clipboard reads offer Settings while history still copies and pastes', async t => {
  const ui = await app(t, { platform: 'darwin', clipboardAccess: 'denied', accessible: true });
  assert.equal(ui.get('#clipboard-request').hidden, true);
  assert.equal(ui.get('#clipboard-settings').hidden, false);
  assert.match(ui.get('#status').children[1], /记录未授权/);
  await ui.get('#clipboard-settings').onclick();
  assert.ok(ui.calls.some(c => c.method === 'OpenClipboardPermission'));
  await ui.get('#copy-only').onclick();
  assert.ok(ui.calls.some(c => c.method === 'Choose'));
  assert.ok(!ui.calls.some(c => c.method === 'RequestClipboardPermission'));
});

test('permission request failure refreshes status and restores the controls', async t => {
  const ui = await app(t, { platform: 'darwin', clipboardAccess: 'default', accessible: false });
  ui.bridge.handle = method => {
    if (method === 'ConfirmClipboardPermission') throw Error('读取未获允许');
    if (method === 'ClipboardPermission') return 'denied';
  };
  await ui.get('#clipboard-request').onclick();
  assert.equal(ui.get('#clipboard-request').disabled, false);
  assert.equal(ui.get('#clipboard-request').hidden, true);
  assert.match(ui.get('#clipboard-status').textContent, /拒绝/);
  assert.equal(ui.get('#permission-status').textContent, '允许辅助功能，选完直接粘贴。');
  assert.equal(ui.get('#copy-only').disabled, false);
  assert.equal(ui.get('#toast').textContent, '读取未获允许');
});

test('live clipboard policy changes preserve the current search and selection', async t => {
  const permission = { platform: 'darwin', clipboardAccess: 'allowed', accessible: true };
  const ui = await app(t, permission);
  await ui.input('current'); await ui.advance(60);
  ui.calls.length = 0;
  permission.clipboardAccess = 'denied';
  await ui.ready();
  assert.equal(ui.get('#search').value, 'current');
  assert.match(ui.get('#status').children[1], /记录未授权/);
  assert.ok(!ui.calls.some(c => c.method === 'Search' || c.method === 'Page'));
  await ui.get('#copy-only').onclick();
  assert.deepEqual(ui.calls.find(c => c.method === 'Choose').args, [1, 'current-0', true]);
});

test('desktop settings open the native window without opening the HTML dialog or reading the clipboard', async t => {
  const ui = await app(t);
  ui.calls.length = 0;
  await ui.get('#settings').onclick();
  assert.deepEqual(ui.calls.map(c => c.method), ['OpenPreferences']);
  assert.ok(!ui.get('#preferences').open);
});

test('saved appearance restores native settings and native changes persist to the webview', async t => {
  const ui = await app(t, {}, { saved: 'dark' });
  assert.deepEqual(ui.calls.find(c => c.method === 'RestoreAppearance').args, ['dark']);
  assert.equal(document.documentElement.dataset.theme, 'dark');
  ui.events.get('clipnest:appearance')('light');
  assert.equal(ui.get('#theme').value, 'light');
  assert.equal(ui.stored.get('clipnest-theme'), 'light');
  assert.equal(document.documentElement.dataset.theme, 'light');
});

test('a pending appearance restore cannot overwrite a newer native choice', async t => {
  const restore = deferred();
  const ui = await app(t, {}, { saved: 'dark', restore: restore.promise });
  ui.events.get('clipnest:appearance')('light');
  restore.resolve('dark');
  await ui.settle();
  assert.equal(document.documentElement.dataset.theme, 'light');
  assert.equal(ui.stored.get('clipnest-theme'), 'light');
});

test('native paste permission keeps the selected ID and copies only after an explicit choice', async t => {
  const ui = await app(t, { platform: 'darwin', accessible: false });
  const prompt = deferred();
  ui.bridge.handle = method => method === 'PromptPastePermission' ? prompt.promise : undefined;
  const choosing = ui.get('#paste').onclick();
  await ui.settle();
  assert.ok(!ui.get('#permission-dialog').open);
  assert.ok(!ui.calls.some(c => c.method === 'Choose'));
  prompt.resolve('copy');
  await choosing;
  assert.deepEqual(ui.calls.find(c => c.method === 'PromptPastePermission').args, [1]);
  assert.deepEqual(ui.calls.find(c => c.method === 'Choose').args, [1, 'item-0', true]);
});

test('a cancelled or obsolete native permission dialog cannot copy a different entry', async t => {
  const ui = await app(t, { platform: 'darwin', accessible: false });
  const prompt = deferred();
  ui.bridge.handle = method => method === 'PromptPastePermission' ? prompt.promise : undefined;
  const choosing = ui.get('#paste').onclick();
  await ui.settle();
  await ui.input('new query');
  prompt.resolve('copy');
  await choosing;
  assert.ok(!ui.calls.some(c => c.method === 'Choose'));
  await ui.advance(60);
  ui.bridge.handle = method => method === 'PromptPastePermission' ? 'cancel' : undefined;
  await ui.get('#paste').onclick();
  assert.ok(!ui.calls.some(c => c.method === 'Choose'));
});

test('native permission Settings opens Accessibility without requesting recording access', async t => {
  const ui = await app(t, { platform: 'darwin', accessible: false });
  ui.bridge.handle = method => method === 'PromptPastePermission' ? 'settings' : undefined;
  await ui.get('#paste').onclick();
  assert.ok(ui.calls.some(c => c.method === 'OpenPermission'));
  assert.ok(!ui.calls.some(c => c.method === 'Choose' || c.method === 'RequestClipboardPermission'));
});

test('settings retain the version and leave update checks to the native preferences window', async t => {
  const ui = await app(t);
  assert.equal(ui.get('#app-version').textContent, 'Clipnest 0.1.5');
  assert.equal(ui.get('#check-update').onclick, undefined);
  await ui.get('#settings').onclick();
  assert.ok(!ui.calls.some(c => c.method === 'CheckForUpdates'));
});

test('Windows and Linux hints use Ctrl while macOS and the demo keep the glyphs', async t => {
  for (const [platform, ctrl] of [['windows', true], ['linux', true], ['darwin', false], ['demo', false]]) {
    const ui = await app(t, { platform, shortcut: ctrl ? 'Ctrl Shift V' : '⌘ ⇧ V' });
    assert.equal(ui.get('#empty p strong').textContent, ctrl ? 'Ctrl Shift V' : '', platform);
    ui.views[1].onclick(); await ui.settle();
    assert.equal(ui.get('#preview-meta').children[1].children[0].title, ctrl ? '编辑（Ctrl E）' : '编辑（⌘E）', platform);
  }
});

test('the pin button pins the panel and follows the state', async t => {
  const ui = await app(t);
  ui.bridge.handle = (method, args) => method === 'SetPinned' ? { ...ui.state(), pinned: args[1] } : undefined;
  assert.equal(ui.get('#pin').attributes['aria-pressed'], 'false');
  await ui.get('#pin').onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'SetPinned').args, [1, true]);
  assert.equal(ui.get('#pin').attributes['aria-pressed'], 'true');
  assert.equal(ui.get('#pin').title, '取消钉住（⌘P）');
  assert.equal(ui.get('#pin').attributes['aria-label'], '取消钉住');
});

test('the fullscreen button toggles fullscreen and updates its label and class', async t => {
  const ui = await app(t);
  const toggled = [];
  const origToggle = ui.get('#panel').classList.toggle;
  ui.get('#panel').classList.toggle = (cls, on) => { toggled.push([cls, on]); origToggle.call(ui.get('#panel').classList, cls, on); };
  ui.bridge.handle = (method, args) => method === 'SetFullscreen' ? { ...ui.state(), fullscreen: args[1] } : undefined;
  assert.equal(ui.get('#fullscreen').attributes['aria-pressed'], 'false');
  await ui.get('#fullscreen').onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'SetFullscreen').args, [1, true]);
  assert.equal(ui.get('#fullscreen').attributes['aria-pressed'], 'true');
  assert.equal(ui.get('#fullscreen').title, '还原窗口大小（⌘⇧F）');
  assert.equal(ui.get('#fullscreen').attributes['aria-label'], '还原窗口大小');
  assert.deepEqual(toggled.at(-1), ['fullscreen', true]);
});

test('the app menu exposes preferences, updates, feedback and quit, and Cmd+Q quits', async t => {
  const ui = await app(t);
  ui.calls.length = 0;
  await ui.get('#app-menu-button').onclick();
  assert.equal(ui.get('#app-menu').open, true);
  assert.equal(ui.get('#app-menu-button').attributes['aria-expanded'], 'true');
  const items = ui.get('#app-menu-items').children.filter(el => el.className?.includes('menu-item'));
  assert.deepEqual(items.map(el => el.children[0].textContent), ['偏好设置…', '检查更新…', '问题反馈…', '退出 Clipnest']);

  await items[0].onclick();
  assert.equal(ui.get('#app-menu').open, false);
  await ui.get('#app-menu-button').onclick();
  await ui.get('#app-menu-items').children.filter(el => el.className?.includes('menu-item'))[1].onclick();
  await ui.get('#app-menu-button').onclick();
  await ui.get('#app-menu-items').children.filter(el => el.className?.includes('menu-item'))[2].onclick();
  await ui.get('#app-menu-button').onclick();
  await ui.get('#app-menu-items').children.filter(el => el.className?.includes('menu-item'))[3].onclick();
  await ui.keydown('q', { metaKey: true });
  await ui.settle();

  assert.deepEqual(ui.calls.map(c => c.method), ['OpenPreferences', 'CheckForUpdates', 'OpenFeedback', 'Quit', 'Quit']);
});

const lastDetail = ui => ui.calls.filter(c => c.method === 'Detail').at(-1).args.join();

test('a copy while the panel shows reloads it and keeps the selected entry in place', async t => {
  const ui = await app(t);
  await ui.keydown('ArrowDown'); await ui.keydown('ArrowDown');
  ui.get('#list').scrollTop = 70;
  ui.bridge.handle = method => method === 'Reload' ? { state: { ...ui.state(), session: 2 }, index: 4 } : undefined;
  ui.events.get('clipnest:history-changed')(1); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'Reload').args, [1, '', 'all', 'item-2']);
  assert.equal(lastDetail(ui), '2,item-4');
  // The row stays 70px below the top of the list, where it was.
  assert.equal(ui.get('#list').scrollTop, 4 * 70 - 70);
});

test('a reload keeps the old position when the selected entry is gone', async t => {
  const ui = await app(t);
  await ui.keydown('ArrowDown'); await ui.keydown('ArrowDown');
  ui.bridge.handle = method => method === 'Reload' ? { state: { ...ui.state(), session: 2 }, index: -1 } : undefined;
  ui.events.get('clipnest:history-changed')(1); await ui.settle();
  assert.equal(lastDetail(ui), '2,item-2');
});

test('a copy while the list sits at the top selects the newest entry', async t => {
  const ui = await app(t);
  ui.bridge.handle = method => method === 'Reload' ? { state: { ...ui.state(), session: 2 }, index: -1 } : undefined;
  ui.events.get('clipnest:history-changed')(1); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'Reload').args, [1, '', 'all', '']);
  assert.equal(lastDetail(ui), '2,item-0');
});

test('a copy waits for an open dialog and ignores other sessions', async t => {
  const ui = await app(t);
  const reloads = () => ui.calls.filter(c => c.method === 'Reload').length;
  ui.events.get('clipnest:history-changed')(7); await ui.settle();
  assert.equal(reloads(), 0);
  ui.dialog(true);
  ui.events.get('clipnest:history-changed')(1); await ui.advance(300);
  assert.equal(reloads(), 0);
  ui.dialog(false); await ui.advance(300);
  assert.equal(reloads(), 1);
});

test('a panel broadcast during a reload does not clear the search', async t => {
  const ui = await app(t);
  await ui.input('kept'); await ui.advance(60);
  const reply = deferred();
  ui.bridge.handle = method => method === 'Reload' ? reply.promise : undefined;
  ui.events.get('clipnest:history-changed')(1); await ui.settle();
  ui.events.get('clipnest:panel')({ ...ui.state(), session: 2, target: 'Notes' }); await ui.settle();
  reply.resolve({ state: { ...ui.state(), session: 2 }, index: -1 }); await ui.settle();
  assert.equal(ui.get('#search').value, 'kept');
  assert.equal(ui.get('#destination').textContent, '粘贴到 Notes');
});

test('reopening directly to phrases loads phrases while history loads in background and skips draft popup', async t => {
  const ui = await app(t);
  ui.views[1].onclick(); await ui.settle();
  await ui.get('#new-phrase').onclick();
  ui.get('#phrase-text').value = 'unsaved prompt';
  ui.get('#phrase-text').listeners.input();
  ui.get('#phrase-editor').close();
  ui.calls.length = 0;

  let phrasesCount = 0;
  ui.bridge.handle = method => {
    if (method === 'Phrases') {
      phrasesCount++;
      return [{ id: 'p1', excerpt: 'Prompt 1' }, { id: 'p2', excerpt: 'Prompt 2' }];
    }
  };
  await ui.reopen(true);
  ui.calls.length = 0;
  ui.events.get('clipnest:panel')({ ...ui.state(), session: 3, loading: true, view: 'phrases', total: 0, entries: [] });
  await ui.settle();
  assert.equal(ui.calls.filter(c => c.method === 'Search').length, 0);
  assert.equal(phrasesCount, 1);
  assert.equal(ui.get('#phrase-editor').open, false, 'reopening to phrases must not pop open draft editor');

  await ui.keydown('ArrowDown');
  await ui.get('#copy-only').onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'InsertPhrase').args, [3, 'p2', true]);

  // History finishes loading in background: count updates, phrases are NOT re-queried and selection stays on p2.
  ui.events.get('clipnest:panel')({ ...ui.state(), session: 3, loading: false, view: 'phrases', total: 100 });
  await ui.settle();
  assert.equal(phrasesCount, 1);
  assert.equal(ui.get('#count').textContent, 100);
  await ui.get('#copy-only').onclick(); await ui.settle();
  assert.deepEqual(ui.calls.filter(c => c.method === 'InsertPhrase').at(-1).args, [3, 'p2', true]);
});

test('explicit view switch notifies backend and in-session viewRequest switches without notifying back', async t => {
  const ui = await app(t);
  ui.calls.length = 0;
  ui.views[1].onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'SetActiveView').args, [1, 'phrases']);

  ui.views[0].onclick(); await ui.settle();
  assert.deepEqual(ui.calls.filter(c => c.method === 'SetActiveView').at(-1).args, [1, 'history']);

  await ui.get('#app-menu-button').onclick();
  assert.equal(ui.get('#app-menu').open, true);
  ui.calls.length = 0;
  ui.events.get('clipnest:panel')({ ...ui.state(), session: 1, loading: false, view: 'phrases', viewRequest: 1 });
  await ui.settle();
  assert.equal(ui.get('#app-menu').open, false);
  assert.equal(ui.calls.filter(c => c.method === 'SetActiveView').length, 0);
  await ui.get('#copy-only').onclick(); await ui.settle();
  assert.deepEqual(ui.calls.find(c => c.method === 'InsertPhrase').args, [1, 'phrase-exact', true]);
});
