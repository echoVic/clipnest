export const DEFAULT_SPLIT_RATIO = 1.09 / 2.09;
export const SPLIT_MIN_LEFT = 240;
export const SPLIT_MIN_RIGHT = 240;
export const SPLIT_STORAGE_KEY = 'clipnest-split';
export const PANEL_MIN_WIDTH = 420;
export const PANEL_MIN_HEIGHT = 380;

export function clampSplitRatio(ratio, totalWidth, minLeft = SPLIT_MIN_LEFT, minRight = SPLIT_MIN_RIGHT) {
  if (!Number.isFinite(ratio)) return DEFAULT_SPLIT_RATIO;
  if (Number.isFinite(totalWidth) && totalWidth > minLeft + minRight + 1) {
    const minRatio = minLeft / totalWidth;
    const maxRatio = (totalWidth - minRight - 1) / totalWidth;
    return Math.min(maxRatio, Math.max(minRatio, ratio));
  }
  return Math.min(0.8, Math.max(0.2, ratio));
}

export function ratioFromPointer(clientX, rect, minLeft = SPLIT_MIN_LEFT, minRight = SPLIT_MIN_RIGHT) {
  if (!rect || !Number.isFinite(rect.width) || rect.width <= 0) return DEFAULT_SPLIT_RATIO;
  return clampSplitRatio((clientX - rect.left) / rect.width, rect.width, minLeft, minRight);
}

export function loadSplitRatio(storage) {
  try {
    const raw = storage?.getItem?.(SPLIT_STORAGE_KEY);
    if (raw == null || raw === '') return DEFAULT_SPLIT_RATIO;
    const value = Number.parseFloat(raw);
    if (Number.isFinite(value) && value >= 0.15 && value <= 0.85) return value;
  } catch {}
  return DEFAULT_SPLIT_RATIO;
}

export function saveSplitRatio(storage, ratio) {
  if (!Number.isFinite(ratio)) return;
  try {
    storage?.setItem?.(SPLIT_STORAGE_KEY, ratio.toFixed(4));
  } catch {}
}

/**
 * Computes the resized dimensions of the centered demo panel so the dragged
 * edge tracks the pointer smoothly while staying within min/max bounds.
 */
export function resizeDemoPanel(edge, start, delta, bounds = {}) {
  const minWidth = bounds.minWidth ?? PANEL_MIN_WIDTH;
  const minHeight = bounds.minHeight ?? PANEL_MIN_HEIGHT;
  const maxWidth = Math.max(minWidth, bounds.maxWidth ?? 1600);
  const maxHeight = Math.max(minHeight, bounds.maxHeight ?? 1200);
  let width = start.width;
  let height = start.height;
  if (edge.includes('e')) width = start.width + delta.dx * 2;
  else if (edge.includes('w')) width = start.width - delta.dx * 2;
  if (edge.includes('s')) height = start.height + delta.dy * 2;
  else if (edge.includes('n')) height = start.height - delta.dy * 2;
  return {
    width: Math.round(Math.min(maxWidth, Math.max(minWidth, width))),
    height: Math.round(Math.min(maxHeight, Math.max(minHeight, height))),
  };
}

export function setupSplitPane({ workspace, splitter, storage, body, onResize } = {}) {
  if (!workspace || !splitter) return { apply: () => DEFAULT_SPLIT_RATIO, getRatio: () => DEFAULT_SPLIT_RATIO };
  let ratio = loadSplitRatio(storage);
  let drag = null;
  const setVar = (name, value) => {
    if (typeof workspace.style?.setProperty === 'function') workspace.style.setProperty(name, value);
    else if (workspace.style) workspace.style[name] = value;
  };
  const apply = (next, totalWidth = workspace.getBoundingClientRect?.().width || 0) => {
    ratio = clampSplitRatio(next, totalWidth);
    setVar('--split', `${(ratio * 100).toFixed(2)}%`);
    splitter.setAttribute?.('aria-valuenow', String(Math.round(ratio * 100)));
    return ratio;
  };
  apply(ratio);

  splitter.addEventListener('pointerdown', event => {
    if (event.button !== undefined && event.button !== 0) return;
    event.preventDefault?.();
    const rect = workspace.getBoundingClientRect?.();
    if (!rect || rect.width <= 0) return;
    drag = { pointerId: event.pointerId, rect };
    splitter.setPointerCapture?.(event.pointerId);
    splitter.classList?.add('dragging');
    body?.classList?.add('resizing-split');
    apply(ratioFromPointer(event.clientX, drag.rect), drag.rect.width);
    onResize?.();
  });

  splitter.addEventListener('pointermove', event => {
    if (!drag || (event.pointerId !== undefined && event.pointerId !== drag.pointerId)) return;
    apply(ratioFromPointer(event.clientX, drag.rect), drag.rect.width);
    onResize?.();
  });

  const finishDrag = event => {
    if (!drag || (event?.pointerId !== undefined && event.pointerId !== drag.pointerId)) return;
    splitter.releasePointerCapture?.(drag.pointerId);
    drag = null;
    splitter.classList?.remove('dragging');
    body?.classList?.remove('resizing-split');
    saveSplitRatio(storage, ratio);
    onResize?.();
  };
  splitter.addEventListener('pointerup', finishDrag);
  splitter.addEventListener('pointercancel', finishDrag);

  splitter.addEventListener('dblclick', () => {
    apply(DEFAULT_SPLIT_RATIO);
    saveSplitRatio(storage, ratio);
    onResize?.();
  });

  splitter.addEventListener('keydown', event => {
    const step = event.shiftKey ? 0.08 : 0.03;
    let next;
    if (event.key === 'ArrowLeft') next = ratio - step;
    else if (event.key === 'ArrowRight') next = ratio + step;
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = 1;
    else if (event.key === 'Enter' || event.key === '0') next = DEFAULT_SPLIT_RATIO;
    else return;
    event.preventDefault?.();
    event.stopPropagation?.();
    apply(next);
    saveSplitRatio(storage, ratio);
    onResize?.();
  });

  return { apply, getRatio: () => ratio };
}

export function setupDemoResize({ panel, handles, body, onResize } = {}) {
  if (!panel || !handles?.length) return;
  for (const handle of handles) {
    const edge = handle.dataset?.resize;
    if (!edge) continue;
    let drag = null;
    handle.addEventListener('pointerdown', event => {
      if ((event.button !== undefined && event.button !== 0) || panel.classList?.contains('fullscreen')) return;
      event.preventDefault?.();
      const rect = panel.getBoundingClientRect?.();
      if (!rect) return;
      drag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, width: rect.width, height: rect.height };
      handle.setPointerCapture?.(event.pointerId);
      body?.classList?.add('resizing-panel');
    });
    handle.addEventListener('pointermove', event => {
      if (!drag || (event.pointerId !== undefined && event.pointerId !== drag.pointerId)) return;
      const maxWidth = typeof innerWidth === 'number' ? innerWidth - 32 : 1600;
      const maxHeight = typeof innerHeight === 'number' ? innerHeight - 32 : 1200;
      const next = resizeDemoPanel(edge, drag, { dx: event.clientX - drag.x, dy: event.clientY - drag.y }, { maxWidth, maxHeight });
      panel.style.width = `${next.width}px`;
      panel.style.height = `${next.height}px`;
      onResize?.();
    });
    const finish = event => {
      if (!drag || (event?.pointerId !== undefined && event.pointerId !== drag.pointerId)) return;
      handle.releasePointerCapture?.(drag.pointerId);
      drag = null;
      body?.classList?.remove('resizing-panel');
      onResize?.();
    };
    handle.addEventListener('pointerup', finish);
    handle.addEventListener('pointercancel', finish);
    handle.addEventListener('dblclick', () => {
      if (panel.classList?.contains('fullscreen')) return;
      panel.style.width = '';
      panel.style.height = '';
      onResize?.();
    });
  }
}
