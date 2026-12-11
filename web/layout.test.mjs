import test from 'node:test';
import assert from 'node:assert/strict';
import {
  DEFAULT_SPLIT_RATIO,
  PANEL_MIN_HEIGHT,
  PANEL_MIN_WIDTH,
  SPLIT_STORAGE_KEY,
  clampSplitRatio,
  loadSplitRatio,
  ratioFromPointer,
  resizeDemoPanel,
  saveSplitRatio,
  setupSplitPane,
} from './layout.js';

function makeElement() {
  const attrs = {}, classes = new Set(), listeners = {}, vars = {};
  return {
    attrs, classes, listeners, vars,
    style: { setProperty(k, v) { vars[k] = v; } },
    classList: {
      add(c) { classes.add(c); },
      remove(c) { classes.delete(c); },
      contains(c) { return classes.has(c); },
    },
    setAttribute(k, v) { attrs[k] = v; },
    addEventListener(type, fn) { listeners[type] = fn; },
    setPointerCapture(id) { this.captured = id; },
    releasePointerCapture(id) { if (this.captured === id) this.captured = null; },
    getBoundingClientRect() { return { left: 100, width: 1000 }; },
  };
}

test('split ratio clamps to minimum pane widths and falls back safely', () => {
  assert.equal(clampSplitRatio(Number.NaN, 1000), DEFAULT_SPLIT_RATIO);
  assert.ok(Math.abs(clampSplitRatio(0.05, 1000) - 0.24) < 1e-6);
  assert.ok(Math.abs(clampSplitRatio(0.95, 1000) - 0.759) < 1e-6);
  assert.equal(clampSplitRatio(0.1, 400), 0.2);
  assert.equal(clampSplitRatio(0.9, 400), 0.8);
  assert.equal(ratioFromPointer(50, { left: 100, width: 1000 }), 0.24);
  assert.equal(ratioFromPointer(600, { left: 100, width: 1000 }), 0.5);
  assert.equal(ratioFromPointer(200, { left: 0, width: 0 }), DEFAULT_SPLIT_RATIO);
});

test('split ratio persists to storage and tolerates bad data or throwing storage', () => {
  const map = new Map();
  const storage = { getItem: k => map.get(k) ?? null, setItem: (k, v) => map.set(k, v) };
  assert.equal(loadSplitRatio(storage), DEFAULT_SPLIT_RATIO);
  saveSplitRatio(storage, 0.61234);
  assert.equal(map.get(SPLIT_STORAGE_KEY), '0.6123');
  assert.equal(loadSplitRatio(storage), 0.6123);

  map.set(SPLIT_STORAGE_KEY, 'not-a-number');
  assert.equal(loadSplitRatio(storage), DEFAULT_SPLIT_RATIO);
  map.set(SPLIT_STORAGE_KEY, '0.02');
  assert.equal(loadSplitRatio(storage), DEFAULT_SPLIT_RATIO);

  const broken = { getItem() { throw Error('denied'); }, setItem() { throw Error('denied'); } };
  assert.equal(loadSplitRatio(broken), DEFAULT_SPLIT_RATIO);
  saveSplitRatio(broken, 0.5);
});

test('setupSplitPane handles pointer drag, double-click reset and keyboard adjustments', () => {
  const map = new Map();
  const storage = { getItem: k => map.get(k) ?? null, setItem: (k, v) => map.set(k, v) };
  const workspace = makeElement(), splitter = makeElement(), body = makeElement();
  let resizes = 0;
  setupSplitPane({ workspace, splitter, storage, body, onResize: () => resizes++ });

  assert.equal(workspace.vars['--split'], `${(DEFAULT_SPLIT_RATIO * 100).toFixed(2)}%`);

  // Pointer drag to 70% (clientX 800 on [100..1100]).
  splitter.listeners.pointerdown({ button: 0, pointerId: 1, clientX: 600, preventDefault() {} });
  assert.ok(splitter.classes.has('dragging'));
  assert.ok(body.classes.has('resizing-split'));
  splitter.listeners.pointermove({ pointerId: 1, clientX: 800 });
  assert.equal(workspace.vars['--split'], '70.00%');
  assert.equal(splitter.attrs['aria-valuenow'], '70');
  splitter.listeners.pointerup({ pointerId: 1 });
  assert.ok(!splitter.classes.has('dragging'));
  assert.ok(!body.classes.has('resizing-split'));
  assert.equal(map.get(SPLIT_STORAGE_KEY), '0.7000');

  // Double-click resets to default.
  splitter.listeners.dblclick();
  assert.equal(workspace.vars['--split'], `${(DEFAULT_SPLIT_RATIO * 100).toFixed(2)}%`);

  // Keyboard arrows adjust split and stop propagation.
  let prevented = false, stopped = false;
  splitter.listeners.keydown({
    key: 'ArrowLeft', shiftKey: true,
    preventDefault() { prevented = true; },
    stopPropagation() { stopped = true; },
  });
  assert.ok(prevented && stopped);
  assert.ok(Number.parseFloat(map.get(SPLIT_STORAGE_KEY)) < DEFAULT_SPLIT_RATIO);

  splitter.listeners.keydown({ key: 'Home', preventDefault() {}, stopPropagation() {} });
  assert.equal(workspace.vars['--split'], '24.00%');
  splitter.listeners.keydown({ key: 'End', preventDefault() {}, stopPropagation() {} });
  assert.equal(workspace.vars['--split'], '75.90%');
  splitter.listeners.keydown({ key: 'Enter', preventDefault() {}, stopPropagation() {} });
  assert.equal(workspace.vars['--split'], `${(DEFAULT_SPLIT_RATIO * 100).toFixed(2)}%`);
  assert.ok(resizes >= 6);
});

test('resizeDemoPanel supports all 8 edges and corners with min/max bounds', () => {
  const start = { width: 836, height: 546 };
  const bounds = { maxWidth: 1200, maxHeight: 800 };
  assert.deepEqual(resizeDemoPanel('e', start, { dx: 30, dy: 20 }, bounds), { width: 896, height: 546 });
  assert.deepEqual(resizeDemoPanel('w', start, { dx: -30, dy: 20 }, bounds), { width: 896, height: 546 });
  assert.deepEqual(resizeDemoPanel('s', start, { dx: 20, dy: 25 }, bounds), { width: 836, height: 596 });
  assert.deepEqual(resizeDemoPanel('n', start, { dx: 20, dy: -25 }, bounds), { width: 836, height: 596 });
  assert.deepEqual(resizeDemoPanel('se', start, { dx: 50, dy: 40 }, bounds), { width: 936, height: 626 });
  assert.deepEqual(resizeDemoPanel('nw', start, { dx: -50, dy: -40 }, bounds), { width: 936, height: 626 });
  assert.deepEqual(resizeDemoPanel('ne', start, { dx: 50, dy: -40 }, bounds), { width: 936, height: 626 });
  assert.deepEqual(resizeDemoPanel('sw', start, { dx: -50, dy: 40 }, bounds), { width: 936, height: 626 });

  assert.deepEqual(resizeDemoPanel('nw', start, { dx: 1000, dy: 1000 }, bounds), { width: PANEL_MIN_WIDTH, height: PANEL_MIN_HEIGHT });
  assert.deepEqual(resizeDemoPanel('se', start, { dx: 1000, dy: 1000 }, bounds), { width: 1200, height: 800 });
});
