'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const src = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/app.js'), 'utf8');
const start = src.indexOf('function handlePreviewLinkClick(');
const end = src.indexOf('let debPrev = null;', start);
assert(start >= 0 && end > start, 'preview link handler not found');

const opened = [];
const listeners = {};
const doc = {
  addEventListener(type, fn, capture) { listeners[type] = { fn, capture }; },
};
const frameListeners = {};
const prevFrame = {
  contentDocument: doc,
  addEventListener(type, fn) { frameListeners[type] = fn; },
};
const ctx = vm.createContext({
  URL,
  location: { href: 'http://127.0.0.1:4567/', origin: 'http://127.0.0.1:4567' },
  prevFrame,
  window: { open(...args) { opened.push(args); } },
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

assert.equal(click('https://example.invalid/docs').prevented, true);
assert.equal(click('mailto:editor@example.invalid').prevented, true);
assert.equal(click('/watch', '_blank').prevented, true);
assert.equal(click('javascript:alert(1)').prevented, false);
assert.equal(click('/api/state').prevented, false);
assert.deepEqual(opened.map((x) => x[0]), [
  'https://example.invalid/docs',
  'mailto:editor@example.invalid',
  'http://127.0.0.1:4567/watch',
]);
console.log('preview links: PASS');
