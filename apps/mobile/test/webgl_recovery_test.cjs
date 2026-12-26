const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');

const script = fs.readFileSync(path.join(__dirname, '../web/webgl-recovery.js'), 'utf8');

function setup({ blockedStorage = false } = {}) {
  const handlers = {};
  const store = new Map();
  let reloads = 0;
  let now = 1000000;
  class OffscreenCanvas {
    constructor() { this.listeners = {}; }
    addEventListener(type, listener) { (this.listeners[type] ||= []).push(listener); }
    fire(type) { for (const fn of this.listeners[type] || []) fn({ type }); }
  }
  const elements = [];
  function element() {
    return { setAttribute() {}, append(...items) { elements.push(...items); } };
  }
  const window = {
    OffscreenCanvas,
    addEventListener(type, fn) { handlers[type] = fn; },
    location: { reload() { reloads++; } },
    sessionStorage: {
      getItem(key) { if (blockedStorage) throw Error(); return store.get(key); },
      setItem(key, value) { if (blockedStorage) throw Error(); store.set(key, value); },
    },
  };
  const document = { body: element(), createElement: element, getElementById() { return null; } };
  vm.runInNewContext(script, { window, document, WeakSet, Date: { now: () => now } });
  const canvas = new OffscreenCanvas();
  canvas.addEventListener('webglcontextlost', () => {});
  return { canvas, handlers, store, elements, get reloads() { return reloads; }, advance(ms) { now += ms; } };
}

test('recovers only when a Flutter error follows WebGL context loss', () => {
  const s = setup();
  s.handlers.error({ filename: '/main.dart.js' });
  assert.equal(s.reloads, 0);
  s.canvas.fire('webglcontextlost');
  s.handlers.error({ filename: '/other.js' });
  assert.equal(s.reloads, 0);
  s.handlers.error({ filename: '/main.dart.js' });
  s.handlers.error({ filename: '/main.dart.js' });
  assert.equal(s.reloads, 1);
});

test('does not recover for an old context loss', () => {
  const s = setup();
  s.canvas.fire('webglcontextlost');
  s.advance(2001);
  s.handlers.error({ filename: '/main.dart.js' });
  assert.equal(s.reloads, 0);
});

test('avoids reload loops when storage is unavailable', () => {
  const s = setup({ blockedStorage: true });
  s.canvas.fire('webglcontextlost');
  s.handlers.error({ filename: '/main.dart.js' });
  assert.equal(s.reloads, 0);
  assert.ok(s.elements.some((e) => e.textContent === '重新載入'));
});

test('shows recovery option instead of repeated automatic reloads', () => {
  const s = setup();
  s.store.set('webgl-recovery-last-reload', '999999');
  s.canvas.fire('webglcontextlost');
  s.handlers.error({ filename: '/main.dart.js' });
  assert.equal(s.reloads, 0);
  assert.ok(s.elements.some((e) => e.textContent === '重新載入'));
});
