'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const src = require('./app_source.cjs');
const start = src.indexOf('function handlePreviewLinkClick(');
const end = src.indexOf('let debPrev = null;', start);
assert(start >= 0 && end > start, 'preview link handler not found');

function runPreviewLinksHarness(native) {
  const opened = [];
  const listeners = {};
  const queried = [];
  const elements = [
    { tag: 'a', attrs: { href: '/watch', target: '_blank' } },
    { tag: 'area', attrs: { href: 'https://example.invalid/map', target: '_blank' } },
  ];
  for (const el of elements) {
    el.getAttribute = (name) => Object.prototype.hasOwnProperty.call(el.attrs, name) ? el.attrs[name] : null;
    el.removeAttribute = (name) => { delete el.attrs[name]; };
  }
  const doc = {
    addEventListener(type, fn, capture) { listeners[type] = { fn, capture }; },
    querySelectorAll(selector) {
      queried.push(selector);
      return elements.filter((el) => Object.prototype.hasOwnProperty.call(el.attrs, 'target'));
    },
  };
  const frameListeners = {};
  const prevFrame = {
    contentDocument: doc,
    addEventListener(type, fn) { frameListeners[type] = fn; },
  };
  const win = { open(...args) { opened.push(args); } };
  if (native) win.__pubcraftNativeWindow = true;
  const ctx = vm.createContext({
    URL,
    location: { href: 'http://127.0.0.1:4567/', origin: 'http://127.0.0.1:4567' },
    prevFrame,
    window: win,
  });
  vm.runInContext(src.slice(start, end), ctx);
  frameListeners.load();
  assert.equal(typeof listeners.click.fn, 'function');
  const click = (href, target = null) => {
    const anchor = {
      getAttribute: (name) => name === 'href' ? href : (name === 'target' ? target : null),
    };
    const ev = {
      target: { nodeType: 1, closest: () => anchor },
      prevented: false,
      stopped: false,
      preventDefault() { this.prevented = true; },
      stopPropagation() { this.stopped = true; },
    };
    listeners.click.fn(ev);
    return ev;
  };
  return { opened, click, elems: elements, queried };
}

// Browser mode: behaviour is unchanged and preview document targets are untouched.
{
  const h = runPreviewLinksHarness(false);
  assert.equal(h.click('https://example.invalid/docs').prevented, true);
  assert.equal(h.click('mailto:editor@example.invalid').prevented, true);
  assert.equal(h.click('/watch', '_blank').prevented, true);
  assert.equal(h.click('javascript:alert(1)').prevented, false);
  assert.equal(h.click('/api/state').prevented, false);
  assert.deepEqual(h.opened.map((x) => x[0]), [
    'https://example.invalid/docs',
    'mailto:editor@example.invalid',
    'http://127.0.0.1:4567/watch',
  ]);
  assert(h.opened.every((args) => args[2] === 'noopener'), 'preview links must open with noopener');
  assert.equal(h.queried.length, 0, 'browser mode must not rewrite preview link targets');
  assert.deepEqual(h.elems.map((el) => el.attrs.target), ['_blank', '_blank']);
}

// Native mode: target attributes are stripped from anchors and image maps.
{
  const h = runPreviewLinksHarness(true);
  assert.deepEqual(h.elems.map((el) => el.getAttribute('target')), [null, null]);
  assert.deepEqual(h.elems.map((el) => el.tag), ['a', 'area']);
  assert.equal(h.click('/watch').prevented, false);
  assert.equal(h.click('javascript:alert(1)').prevented, false);
  assert.equal(h.click('https://example.invalid/docs').prevented, true);
  assert.equal(h.click('mailto:editor@example.invalid').prevented, true);
  assert.deepEqual(h.opened.map((x) => x[0]), [
    'https://example.invalid/docs',
    'mailto:editor@example.invalid',
  ]);
  assert(h.opened.every((args) => args[2] === 'noopener'), 'preview links must open with noopener');
}

// Every window.open call in shipped frontend scripts must use noopener.
for (const [rel, text] of [
  ['src/pubcraftgui/web/static/app/*.js', src],
  ['src/pubcraftgui/web/static/watch.js', fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/watch.js'), 'utf8')],
]) {
  const calls = text.match(/window\.open\([^\n]*\)/g) || [];
  assert(calls.length > 0, `no window.open calls found in ${rel}`);
  for (const call of calls) {
    assert(/noopener/.test(call), `${rel}: window.open without noopener: ${call}`);
  }
}
console.log('preview links: PASS');
