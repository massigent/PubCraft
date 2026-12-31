const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const source = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/watchpdf.js'), 'utf8');
const turn = () => new Promise(setImmediate);

function harness({ pages = 1000, slowFirst = false } = {}) {
  const frames = new Map(), windowListeners = new Map(), docListeners = new Map();
  let frameId = 0, geometryReads = 0, fetches = 0, renders = 0, maxRenders = 0, firstResolve;
  const allCanvases = [];
  const scroller = { scrollTop: 0, clientHeight: 800, getBoundingClientRect: () => ({ top: 0, bottom: 800 }),
    addEventListener() {}, removeEventListener() {} };
  const target = { clientWidth: 600, children: [], replaceChildren(fragment) { this.children = fragment.children; } };
  function element(tag) {
    const el = { tag, children: [], style: {}, width: 0, height: 0,
      appendChild(child) { child.parent = this; this.children.push(child); },
      append(...children) { children.forEach(child => this.appendChild(child)); },
      remove() { if (this.parent) this.parent.children = this.parent.children.filter(c => c !== this); },
      getContext: () => ({}),
      getBoundingClientRect() { geometryReads++; const n = Number(this.id.split('-').pop()); const top = (n - 1) * (target.clientWidth * 1.5 + 30) - scroller.scrollTop; return { top, bottom: top + target.clientWidth * 1.5 + 30 }; },
    };
    if (tag === 'canvas') allCanvases.push(el);
    return el;
  }
  const document = { hidden: false, createElement: element, createDocumentFragment: () => element('fragment'),
    addEventListener: (name, fn) => docListeners.set(name, fn), removeEventListener: name => docListeners.delete(name) };
  const window = { innerWidth: 900, devicePixelRatio: 2,
    requestAnimationFrame(fn) { const id = ++frameId; frames.set(id, fn); return id; }, cancelAnimationFrame: id => frames.delete(id),
    addEventListener: (name, fn) => windowListeners.set(name, fn), removeEventListener: name => windowListeners.delete(name) };
  function page() {
    return { cleanup() {}, getViewport: ({ scale }) => ({ width: 400 * scale, height: 600 * scale }),
      render() { renders++; maxRenders = Math.max(maxRenders, renders); let reject;
        const promise = new Promise((resolve, rej) => { reject = rej; setImmediate(resolve); }).finally(() => { renders--; });
        return { promise, cancel() { const e = new Error('cancelled'); e.name = 'RenderingCancelledException'; reject(e); } };
      } };
  }
  const pdf = { numPages: pages, async getPage() { fetches++; if (slowFirst && fetches === 1) return new Promise(resolve => firstResolve = resolve); return page(); } };
  const context = vm.createContext({ window, document }); vm.runInContext(source + '\nglobalThis.View = WatchPDFView;', context);
  const errors = [];
  const view = new context.View(pdf, target, scroller, n => ['Page '+n, 'Side'], error => { errors.push(error); view.dispose(); });
  return { view, target, scroller, document, allCanvases, errors, frames,
    get fetches() { return fetches; }, get geometryReads() { return geometryReads; }, get maxRenders() { return maxRenders; },
    resolveFirst() { firstResolve(page()); },
    live() { return allCanvases.filter(c => c.width > 0 && c.height > 0); },
    resize() { windowListeners.get('resize')?.(); }, visibility() { docListeners.get('visibilitychange')?.(); },
    async drain() { for (let i=0;i<30;i++) { await turn(); const work=[...frames.values()]; frames.clear(); work.forEach(fn=>fn()); await turn(); if (!frames.size && view.active===0) return; } throw Error('render queue did not settle'); },
  };
}

async function testSupersededPDFLoads() {
  const watch = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/watch.js'), 'utf8');
  const vars = watch.slice(watch.indexOf('let pdfDocInstance = null;'), watch.indexOf('if (window.pdfjsLib) {'));
  const render = watch.slice(watch.indexOf('async function renderRealPDF('), watch.indexOf('function renderContinuous('));
  function setup(waitForLoader = false) {
    const responses = [], loaders = [], destroyed = [];
    const target = { innerHTML: '', applied: null };
    const scroller = { scrollTop: 0 }, jump = { innerHTML: '', appendChild() {} };
    let releaseLoader;
    const gate = new Promise(resolve => releaseLoader = resolve);
    let seq = 0;
    const context = vm.createContext({ AbortController, window: { pdfjsLib: true },
      $: id => id === 'scrollContainer' ? scroller : (id === 'jumpChapter' ? jump : null),
      wt: value => value, esc: value => value, updateStatus() {}, document: { createElement: () => ({}) },
      fetch: async () => {
        const id = ++seq;
        if (waitForLoader) return { ok: true, arrayBuffer: async () => ({ id }) };
        return new Promise(resolve => responses.push({ id, resolve }));
      },
      pdfjsLib: { getDocument: ({ data }) => {
        loaders.push(data.id);
        return { promise: waitForLoader && data.id === 1 ? gate : Promise.resolve({ id: data.id, numPages: 2 }),
          destroy() { destroyed.push(data.id); return Promise.resolve(); } };
      } },
      WatchPDFView: class {
        constructor(pdf) { this.pdf = pdf; this.disposed = false; }
        async mount() { if (this.disposed) return false; target.applied = this.pdf.id; return true; }
        schedule() {} dispose() { this.disposed = true; }
      },
    });
    vm.runInContext('let currentMode="paged",isBuildingPdf=false;\n'+vars+render, context);
    context.target = target;
    return { context, responses, loaders, destroyed, target, releaseLoader,
      run() { return vm.runInContext('renderRealPDF(target)',context); },
      resolve(index) { const entry=responses[index]; entry.resolve({ ok:true, arrayBuffer:async()=>({id:entry.id}) }); },
    };
  }
  // Mock transport deliberately ignores AbortSignal: generation guards must
  // still reject a late old response, not rely on network cancellation alone.
  const network = setup(); const old = network.run(), latest = network.run();
  network.resolve(1); await latest; network.resolve(0); await old;
  assert.equal(network.target.applied, 2); assert.equal(vm.runInContext('pdfDocInstance.id',network.context),2);
  assert.deepEqual(network.loaders,[2]);
  const worker = setup(true); const first = worker.run(); await turn();
  assert.deepEqual(worker.loaders,[1]); await worker.run();
  worker.releaseLoader({id:1,numPages:2}); await first;
  assert.equal(worker.target.applied,2); assert(worker.destroyed.includes(1));
  assert.equal(vm.runInContext('pdfDocInstance.id',worker.context),2);
  console.log('PASS: late network and PDF.js loader results cannot overwrite a newer generation');
}

// Live Watch reports a clean close snapshot so the native window closes
// without an unnecessary unsaved-changes confirmation.
{
  const watch = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/watch.js'), 'utf8');
  const start = watch.indexOf('window.__pubcraftDesktopHasUnsavedChanges');
  const end = watch.indexOf('function notifyNativeDesktopReady', start);
  assert(start >= 0 && end > start, 'watch close hooks not found');
  const ctx = vm.createContext({ window: {} });
  vm.runInContext(watch.slice(start, end), ctx);
  assert.equal(ctx.window.__pubcraftDesktopHasUnsavedChanges(), false);
  const snap = JSON.parse(ctx.window.__pubcraftDesktopBeginClose(7));
  assert.equal(snap.token, 7);
  assert.equal(snap.clean, true);
  assert.deepEqual(snap.reasons, []);
  assert.equal(ctx.window.__pubcraftDesktopCancelClose(7), true);
  console.log('PASS: watch close snapshot is clean without drafts');
}

(async () => {
  const h = harness(); await h.view.mount();
  assert.equal(h.target.children.length, 1000); assert.equal(h.fetches, 1); assert.equal(h.live().length, 0);
  await h.drain(); assert(h.live().length > 0 && h.live().length <= 3);
  assert(h.fetches < 6, 'must not getPage/render the whole PDF');
  assert(h.maxRenders <= 2); assert(h.geometryReads < 100, 'geometry lookup must not scan every placeholder');
  const old = [...h.live()]; h.scroller.scrollTop = 499 * 930; h.view.schedule(); await h.drain();
  assert(h.live().length > 0 && h.live().length <= 4); assert(old.every(c => c.width === 0 && c.height === 0));
  assert(h.view.records[499].canvas?.width > 0, 'jumped-to page must render');
  h.scroller.scrollTop = 0; h.view.schedule(); await h.drain(); assert(h.view.records[0].canvas?.width > 0);
  h.target.clientWidth = 400; h.resize(); await h.drain(); assert.equal(h.view.records[0].canvas.width, 800);
  h.document.hidden = true; h.visibility();
  // Do not flush RAF: real browsers pause it in hidden tabs.
  assert.equal(h.live().length, 0, 'hidden event must release canvas buffers synchronously');
  await h.drain();
  h.document.hidden = false; h.visibility(); await h.drain(); assert(h.live().length > 0);
  h.view.dispose(); await h.drain(); assert.equal(h.live().length, 0); assert.equal(h.errors.length, 0);
  console.log('PASS: 1000 placeholders, viewport-only canvases, bounded concurrency, jump/return, resize and release');

  const pending = harness({ slowFirst: true }); const mounting = pending.view.mount();
  pending.view.dispose(); pending.resolveFirst(); assert.equal(await mounting, false); await pending.drain();
  assert.equal(pending.target.children.length, 0); assert.equal(pending.live().length, 0); assert.equal(pending.frames.size, 0);
  console.log('PASS: disposing while getPage is pending cannot repopulate an obsolete view');
  await testSupersededPDFLoads();
})().catch(error => { console.error(error); process.exitCode = 1; });
