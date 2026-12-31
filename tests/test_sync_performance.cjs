// Deterministic checks of the application's real SSE/adaptive polling code.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const source = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/app.js'), 'utf8');
const start = source.indexOf('let appSyncTimer = null;');
const end = source.indexOf('async function refreshState()', start);
assert(start >= 0 && end > start);

function harness({ events = true, fetchImpl } = {}) {
  const timers = new Map(), listeners = new Map(), windowListeners = new Map(), streams = [], calls = [];
  let next = 1, refreshed = 0, changed = 0;
  const document = { hidden: false, addEventListener: (name, fn) => listeners.set(name, fn) };
  class Events {
    constructor(url) { this.url = url; this.listeners = new Map(); this.closed = false; streams.push(this); }
    addEventListener(name, fn) { this.listeners.set(name, fn); }
    close() { this.closed = true; }
    emit(name) { this.listeners.get(name)?.(); }
  }
  const context = vm.createContext({ document, AbortController, EventSource: events ? Events : undefined,
    window: { addEventListener: (name, fn) => windowListeners.set(name, fn) },
    setTimeout(fn, delay) { const id = next++; timers.set(id, { fn, delay }); return id; },
    clearTimeout(id) { timers.delete(id); },
    state: { vault: 'book-a', vaultModTime: 'old' }, isBuilding: false, isProjectSwitching: false, dirty: false,
    fetch: (url, opts) => { calls.push({ url, opts }); return fetchImpl ? fetchImpl(url, opts) : Promise.resolve({ ok: true, json: async () => ({ vault: 'book-a', vaultModTime: 'old' }) }); },
    flushSave: async () => false,
    refreshState: async () => { refreshed++; },
    markPublicationPreviewStale() { changed++; }, scheduleVaultRefresh() {},
  });
  vm.runInContext('let appPollStarted = false;\n' + source.slice(start, end), context);
  return { context, timers, listeners, windowListeners, streams, calls,
    get refreshed() { return refreshed; }, get changed() { return changed; },
    async runTimer() { assert.equal(timers.size, 1); const [id, timer] = timers.entries().next().value; timers.delete(id); await timer.fn(); return timer.delay; },
    delay() { assert.equal(timers.size, 1); return timers.values().next().value.delay; },
  };
}
function deferred() { let resolve; const promise = new Promise(r => resolve = r); return { promise, resolve }; }

(async () => {
  const h = harness(); h.context.startAppWatchSync(); h.context.startAppWatchSync();
  assert.equal(h.streams.length, 1); assert.equal(h.delay(), 800);
  h.streams[0].emit('open'); assert.equal(h.delay(), 0);
  await h.runTimer(); assert.equal(h.calls.length, 1); assert.equal(h.delay(), 10000);
  h.streams[0].emit('change'); assert.equal(h.delay(), 0); await h.runTimer();
  assert.equal(h.calls.length, 2); assert.equal(h.delay(), 10000);
  h.context.document.hidden = true; h.listeners.get('visibilitychange')();
  assert.equal(h.timers.size, 0); assert.equal(h.streams[0].closed, true);
  h.streams[0].emit('change'); await h.context.syncVaultFingerprint();
  assert.equal(h.calls.length, 2, 'hidden tabs must not fetch');
  h.context.document.hidden = false; h.listeners.get('visibilitychange')();
  assert.equal(h.streams.length, 2); assert.equal(h.delay(), 0); await h.runTimer();
  assert.equal(h.calls.length, 3);
  h.windowListeners.get('pagehide')(); assert.equal(h.streams[1].closed, true); assert.equal(h.timers.size, 0);
  h.windowListeners.get('pageshow')({ persisted: true }); assert.equal(h.streams.length, 3); await h.runTimer();
  assert.equal(h.calls.length, 4);
  console.log('PASS: single SSE connection, 10s idle fallback, hidden suspension, immediate resume and bfcache restore');

  const blocked = harness();
  blocked.context.EventSource = class { constructor() { throw Error('stream blocked'); } };
  blocked.context.startAppWatchSync(); await blocked.runTimer();
  assert.equal(blocked.calls.length, 1, 'constructor failure must retain polling/startup');

  const fallback = harness({ events: false }); fallback.context.startAppWatchSync();
  const delays = [];
  for (let i = 0; i < 6; i++) { await fallback.runTimer(); delays.push(fallback.delay()); }
  assert.deepEqual(delays, [400, 800, 1600, 3200, 4000, 4000]);
  console.log('PASS: bounded adaptive polling without EventSource');

  const pending = deferred();
  const busy = harness({ fetchImpl: () => pending.promise });
  const first = busy.context.syncVaultFingerprint();
  await busy.context.syncVaultFingerprint(); busy.context.scheduleAppSync(0);
  assert.equal(busy.calls.length, 1, 'overlapping sync requests must coalesce');
  assert.equal(busy.timers.size, 0);
  pending.resolve({ ok: true, json: async () => ({ vault: 'book-a', vaultModTime: 'new' }) });
  await first; assert.equal(busy.delay(), 80); assert.equal(busy.changed, 1);
  console.log('PASS: no overlapping fingerprint fetches; events during a fetch schedule one follow-up');

  const old = deferred(); const stale = harness({ fetchImpl: () => old.promise });
  const request = stale.context.syncVaultFingerprint(); stale.context.state = { vault: 'book-b', vaultModTime: 'b' };
  old.resolve({ ok: true, json: async () => ({ vault: 'book-a', vaultModTime: 'a' }) }); await request;
  assert.equal(stale.context.state.vault, 'book-b'); assert.equal(stale.context.state.vaultModTime, 'b'); assert.equal(stale.refreshed, 0);
  const dirty = harness({ fetchImpl: async () => ({ ok: true, json: async () => ({ vault: 'book-b' }) }) });
  dirty.context.dirty = true; await dirty.context.syncVaultFingerprint();
  assert.equal(dirty.refreshed, 0); assert.equal(dirty.context.state.vault, 'book-a');
  const frozenResponse = deferred(); const frozen = harness({ fetchImpl: () => frozenResponse.promise });
  const beforeFreeze = frozen.context.syncVaultFingerprint();
  frozen.context.suspendAppSync(); assert.equal(frozen.calls[0].opts.signal.aborted, true);
  frozen.context.resumeAppSync();
  frozenResponse.resolve({ ok: true, json: async () => ({ vault: 'book-a', vaultModTime: 'obsolete' }) }); await beforeFreeze;
  assert.equal(frozen.context.state.vaultModTime, 'old', 'pre-freeze response must not apply after restoration');
  assert.equal(frozen.delay(), 80);
  console.log('PASS: stale responses, bfcache-era responses and failed draft flushes do not switch projects');

  const watch = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/watch.js'), 'utf8');
  const watchEventsBlock = watch.slice(watch.indexOf('function queueWatchBookReload()'), watch.indexOf('// Controlli UI'));
  const timers = new Map(), docListeners = new Map(), windowListeners = new Map(), streams = [];
  let loads = 0, schedules = 0, stops = 0;
  let lifecycle;
  class WatchEvents {
    constructor() { this.listeners = new Map(); streams.push(this); }
    addEventListener(name, fn) { this.listeners.set(name, fn); }
    close() { this.closed = true; }
    emit(name) { this.listeners.get(name)?.(); }
  }
  lifecycle = vm.createContext({
    document: { hidden: false, addEventListener: (name, fn) => docListeners.set(name, fn) },
    window: { addEventListener: (name, fn) => windowListeners.set(name, fn) },
    EventSource: WatchEvents, setTimeout(fn) { const id = {}; timers.set(id,fn); return id; }, clearTimeout: id => timers.delete(id),
    updateStatus() {}, wt: s => s, stopWatchPDF() { stops++; },
    view: { schedule() { schedules++; } },
    loadBookData() { loads++; vm.runInContext('watchNeedsRefresh=false;watchBookTimer=null;',lifecycle); },
  });
  vm.runInContext('let watchEvents=null,watchNeedsRefresh=false,watchBookTimer=null,watchBookFetch=null,watchBookGeneration=0,watchPDFView=view;'+watchEventsBlock,lifecycle);
  lifecycle.initSSE(); docListeners.get('visibilitychange')();
  assert.equal(loads,0); assert.equal(schedules,1); assert.equal(timers.size,0, 'unchanged visibility return must retain the parsed PDF');
  lifecycle.document.hidden=true; streams[0].emit('change'); assert.equal(timers.size,0);
  lifecycle.document.hidden=false; docListeners.get('visibilitychange')();
  const runQueued=()=>{ assert.equal(timers.size,1);const fn=timers.values().next().value;timers.clear();fn(); };
  runQueued(); assert.equal(loads,1);
  streams[0].onerror(); streams[0].emit('open'); runQueued(); assert.equal(loads,2);
  windowListeners.get('pagehide')(); assert.equal(stops,1); assert.equal(streams[0].closed,true);
  windowListeners.get('pageshow')({ persisted:true }); assert.equal(streams.length,2);runQueued(); assert.equal(loads,3);
  streams[0].emit('change'); assert.equal(timers.size,0, 'obsolete stream must not schedule reloads');
  console.log('PASS: Watch retains unchanged PDFs on visibility return, catches hidden/reconnect changes and restores after bfcache');

  // Watch page in the hidden native window must send the ready signal after
  // initial data load, otherwise startup times out and falls back to browser.
  const watchTail = watch.slice(watch.indexOf('function notifyNativeDesktopReady()'));
  assert(watchTail.startsWith('function notifyNativeDesktopReady()'), 'watch ready function missing');
  {
    let releaseLoad;
    const readyCalls = [];
    const nativeTail = vm.createContext({
      window: { __pubcraftNativeWindow: true },
      loadBookData: () => new Promise(resolve => { releaseLoad = resolve; }),
      initSSE() {},
      fetch: (url, opts) => { readyCalls.push({ url, opts }); return Promise.resolve({ ok: true }); },
    });
    vm.runInContext(watchTail, nativeTail);
    assert.equal(readyCalls.length, 0, 'watch must not signal ready before initial data load');
    releaseLoad();
    await new Promise(setImmediate);
    assert.equal(readyCalls.length, 1, 'watch must signal ready once after load');
    assert.equal(readyCalls[0].url, '/api/desktop-ready');
    assert.equal(readyCalls[0].opts.method, 'POST');
    assert.match(readyCalls[0].opts.headers['Content-Type'], /application\/json/);
  }
  {
    let fetchCalls = 0;
    const browserTail = vm.createContext({
      window: {},
      loadBookData: async () => {},
      initSSE() {},
      fetch: () => { fetchCalls++; return Promise.resolve({ ok: true }); },
    });
    vm.runInContext(watchTail, browserTail);
    await new Promise(setImmediate);
    assert.equal(fetchCalls, 0, 'browser watch must not post the native ready signal');
  }
  console.log('PASS: Watch sends the native ready signal only inside the native window after initial load');
})().catch(error => { console.error(error); process.exitCode = 1; });
