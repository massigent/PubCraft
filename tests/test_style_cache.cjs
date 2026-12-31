// Static Node VM regression for refreshStyle: parallel loads, URL cache,
// in-flight deduplication, error retry and stale-result guards.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/app.js'), 'utf8');
const blockStart = source.indexOf('const styleCssResponseCache = new Map();');
const blockEnd = source.indexOf('function handlePreviewLinkClick(');
assert(blockStart >= 0 && blockEnd > blockStart, 'refreshStyle block not found in app.js');
const block = source.slice(blockStart, blockEnd);

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function okResponse(text) {
  return { ok: true, status: 200, text: async () => text };
}

function makeHarness(state, handler) {
  const calls = [];
  let currentHandler = handler;
  const context = vm.createContext({
    state,
    fetch: (url) => {
      calls.push(url);
      return currentHandler(url);
    },
    styleCssText: 'unset-style',
    bodyFontCssText: 'unset-font',
    sceneBreakCssText: 'unset-scene',
  });
  vm.runInContext(block, context);
  return {
    context,
    calls,
    setHandler(next) { currentHandler = next; },
    countFor(url) { return calls.filter((u) => u === url).length; },
  };
}

const STYLE_URL = '/api/stylecss?id=modern';
const CUSTOM_URL = '/api/stylecss?id=custom';
const FONT_URL = '/api/fontcss?family=Serif';
const SCENE_URL = '/api/scenebreakcss?id=dots';
const cssByUrl = {
  [STYLE_URL]: 'style-css',
  [FONT_URL]: 'font-css',
  [SCENE_URL]: 'scene-css',
};

async function testParallelLoadAndFallbacks() {
  const pending = new Map();
  const h = makeHarness(
    { vault: 'vault-a', book: { style: 'modern', font: 'Serif', scenebreak: 'dots' } },
    (url) => {
      const d = deferred();
      pending.set(url, d);
      return d.promise;
    },
  );
  const done = h.context.refreshStyle();
  // All three requests must have started before any response resolves.
  assert.deepEqual(h.calls, [STYLE_URL, FONT_URL, SCENE_URL]);
  for (const [url, text] of Object.entries(cssByUrl)) pending.get(url).resolve(okResponse(text));
  await done;
  assert.equal(h.context.styleCssText, 'style-css');
  assert.equal(h.context.bodyFontCssText, 'font-css');
  assert.equal(h.context.sceneBreakCssText, 'scene-css');

  // classico / empty font: no style or font request, both fall back to "".
  const h2 = makeHarness(
    { vault: 'vault-a', book: { style: 'classico', font: '', scenebreak: 'asterischi' } },
    async () => okResponse('scene-only'),
  );
  await h2.context.refreshStyle();
  assert.deepEqual(h2.calls, ['/api/scenebreakcss?id=asterischi']);
  assert.equal(h2.context.styleCssText, '');
  assert.equal(h2.context.bodyFontCssText, '');
  assert.equal(h2.context.sceneBreakCssText, 'scene-only');
  console.log('PASS: parallel style/font/scenebreak loads and classico/empty-font fallbacks');
}

async function testCacheDedupAndBound() {
  const h = makeHarness(
    { vault: 'vault-a', book: { style: 'modern', font: 'Serif', scenebreak: 'dots' } },
    async (url) => okResponse(cssByUrl[url]),
  );
  await h.context.refreshStyle();
  assert.equal(h.calls.length, 3);
  await h.context.refreshStyle();
  assert.equal(h.calls.length, 3, 'second refresh must hit the URL cache');

  // Simultaneous refreshes share one in-flight request per URL.
  const pending = new Map();
  const h2 = makeHarness(
    { vault: 'vault-a', book: { style: 'modern', font: 'Serif', scenebreak: 'dots' } },
    (url) => {
      const d = deferred();
      pending.set(url, d);
      return d.promise;
    },
  );
  const first = h2.context.refreshStyle();
  const second = h2.context.refreshStyle();
  assert.deepEqual(h2.calls, [STYLE_URL, FONT_URL, SCENE_URL]);
  for (const [url, text] of Object.entries(cssByUrl)) pending.get(url).resolve(okResponse(text));
  await Promise.all([first, second]);
  assert.equal(h2.context.styleCssText, 'style-css');

  // Bounded cache: with a 32-entry limit the oldest of 40 styles is evicted,
  // while the most recent style stays cached.
  const h3 = makeHarness(
    { vault: 'vault-a', book: { style: 'style-0', font: '', scenebreak: 'asterischi' } },
    async (url) => okResponse('css:' + url),
  );
  for (let i = 0; i < 40; i++) {
    h3.context.state.book.style = 'style-' + i;
    await h3.context.refreshStyle();
  }
  const firstStyleUrl = '/api/stylecss?id=style-0';
  const lastStyleUrl = '/api/stylecss?id=style-39';
  assert.equal(h3.countFor(firstStyleUrl), 1);
  h3.context.state.book.style = 'style-39';
  await h3.context.refreshStyle();
  assert.equal(h3.countFor(lastStyleUrl), 1, 'recent style must remain cached');
  h3.context.state.book.style = 'style-0';
  await h3.context.refreshStyle();
  assert.equal(h3.countFor(firstStyleUrl), 2, 'oldest style must have been evicted and refetched');
  console.log('PASS: successful responses cached per URL, concurrent requests deduplicated, cache bounded');
}

async function testErrorsAreNotCachedAndRetry() {
  let failStyle = true;
  let failFont = true;
  const h = makeHarness(
    { vault: 'vault-a', book: { style: 'modern', font: 'Serif', scenebreak: 'dots' } },
    async (url) => {
      if (url === STYLE_URL && failStyle) {
        return { ok: false, status: 500, text: async () => 'error-css-must-not-apply' };
      }
      if (url === FONT_URL && failFont) throw new Error('network down');
      return okResponse(cssByUrl[url]);
    },
  );
  await h.context.refreshStyle();
  assert.equal(h.context.styleCssText, '', 'non-ok response must not be treated as valid CSS');
  assert.equal(h.context.bodyFontCssText, '', 'rejected font request must fall back to empty');
  assert.equal(h.context.sceneBreakCssText, 'scene-css');

  failStyle = false;
  failFont = false;
  await h.context.refreshStyle();
  assert.equal(h.context.styleCssText, 'style-css', 'failed style request must be retried');
  assert.equal(h.context.bodyFontCssText, 'font-css', 'failed font request must be retried');
  assert.equal(h.countFor(STYLE_URL), 2);
  assert.equal(h.countFor(FONT_URL), 2);
  assert.equal(h.countFor(SCENE_URL), 1, 'successful scene request stays cached');
  console.log('PASS: non-ok and network failures fall back to empty, are not cached, and retry');
}

async function testOutOfOrderRefreshIsDiscarded() {
  const queues = new Map();
  const h = makeHarness(
    { vault: 'vault-a', book: { style: 'alpha', font: 'FontA', scenebreak: 'scene-a' } },
    (url) => {
      const d = deferred();
      if (!queues.has(url)) queues.set(url, []);
      queues.get(url).push(d);
      return d.promise;
    },
  );
  const oldDone = h.context.refreshStyle();
  h.context.state.book = { style: 'beta', font: 'FontB', scenebreak: 'scene-b' };
  const newDone = h.context.refreshStyle();

  const resolveQueue = (prefix, label) => {
    for (const [url, queue] of queues) {
      if (url.includes(prefix)) queue.shift().resolve(okResponse(label + ':' + url));
    }
  };
  resolveQueue('beta', 'new');
  resolveQueue('FontB', 'new');
  resolveQueue('scene-b', 'new');
  await newDone;
  const applied = [h.context.styleCssText, h.context.bodyFontCssText, h.context.sceneBreakCssText];
  assert(applied.every((v) => v.startsWith('new:')), 'newest refresh must apply: ' + applied.join(', '));

  resolveQueue('alpha', 'old');
  resolveQueue('FontA', 'old');
  resolveQueue('scene-a', 'old');
  await oldDone;
  assert.deepEqual(
    [h.context.styleCssText, h.context.bodyFontCssText, h.context.sceneBreakCssText],
    applied,
    'late stale refresh must not overwrite the newest result',
  );
  console.log('PASS: out-of-order completion from an older refresh is discarded');
}

async function testVaultChangeDuringWaitIsDiscarded() {
  const pending = new Map();
  const h = makeHarness(
    { vault: 'vault-a', book: { style: 'modern', font: 'Serif', scenebreak: 'dots' } },
    (url) => {
      const d = deferred();
      pending.set(url, d);
      return d.promise;
    },
  );
  const done = h.context.refreshStyle();
  assert.equal(h.calls.length, 3);
  h.context.state.vault = 'vault-b';
  for (const [url, text] of Object.entries(cssByUrl)) pending.get(url).resolve(okResponse(text));
  await done;
  assert.equal(h.context.styleCssText, 'unset-style');
  assert.equal(h.context.bodyFontCssText, 'unset-font');
  assert.equal(h.context.sceneBreakCssText, 'unset-scene');
  console.log('PASS: result arriving after a vault change is discarded');
}

// "custom" is served from the CURRENT vault's style.css (cssFor in main.go),
// so the same URL must never be memoized or deduplicated: a vault switch or
// an external edit must be visible on the next refresh.
async function testCustomStyleIsNeverCachedOrDeduplicated() {
  // Vault A -> vault B with the same URL, then an external edit in vault B.
  const state = { vault: 'vault-a', book: { style: 'custom', font: '', scenebreak: 'asterischi' } };
  const cssByVault = { 'vault-a': 'custom-a', 'vault-b': 'custom-b-v1' };
  const h = makeHarness(state, async (url) =>
    okResponse(url === CUSTOM_URL ? cssByVault[state.vault] : 'scene-css'));
  await h.context.refreshStyle();
  assert.equal(h.context.styleCssText, 'custom-a');
  assert.equal(h.countFor(CUSTOM_URL), 1);

  state.vault = 'vault-b';
  await h.context.refreshStyle();
  assert.equal(h.context.styleCssText, 'custom-b-v1', 'custom CSS must come from the new vault, not the URL cache');
  assert.equal(h.countFor(CUSTOM_URL), 2, 'custom style must be refetched after a vault switch');

  cssByVault['vault-b'] = 'custom-b-v2';
  await h.context.refreshStyle();
  assert.equal(h.context.styleCssText, 'custom-b-v2', 'edited style.css must be picked up even in the same vault');
  assert.equal(h.countFor(CUSTOM_URL), 3, 'custom style must be refetched on every refresh');
  assert.equal(h.countFor('/api/scenebreakcss?id=asterischi'), 1, 'built-in scenebreak stays cached');

  // Concurrent refreshes fetch custom independently, while built-in
  // font/scenebreak requests are still deduplicated.
  const queues = new Map();
  const h2 = makeHarness(
    { vault: 'vault-a', book: { style: 'custom', font: 'Serif', scenebreak: 'dots' } },
    (url) => {
      const d = deferred();
      if (!queues.has(url)) queues.set(url, []);
      queues.get(url).push(d);
      return d.promise;
    },
  );
  const first = h2.context.refreshStyle();
  const second = h2.context.refreshStyle();
  assert.equal(h2.countFor(CUSTOM_URL), 2, 'concurrent custom requests must not be deduplicated');
  assert.equal(h2.countFor(FONT_URL), 1, 'built-in font request stays deduplicated');
  assert.equal(h2.countFor(SCENE_URL), 1, 'built-in scenebreak request stays deduplicated');
  queues.get(CUSTOM_URL)[0].resolve(okResponse('custom-first'));
  queues.get(CUSTOM_URL)[1].resolve(okResponse('custom-second'));
  queues.get(FONT_URL)[0].resolve(okResponse('font-css'));
  queues.get(SCENE_URL)[0].resolve(okResponse('scene-css'));
  await Promise.all([first, second]);
  assert.equal(h2.context.styleCssText, 'custom-second', 'generation guard still applies the newest refresh only');
  assert.equal(h2.context.bodyFontCssText, 'font-css');
  assert.equal(h2.context.sceneBreakCssText, 'scene-css');

  // A later sequential refresh refetches custom again (nothing was memoized).
  const third = h2.context.refreshStyle();
  assert.equal(h2.countFor(CUSTOM_URL), 3);
  assert.equal(h2.countFor(FONT_URL), 1, 'built-in font remains cached after custom refetch');
  queues.get(CUSTOM_URL)[2].resolve(okResponse('custom-third'));
  await third;
  assert.equal(h2.context.styleCssText, 'custom-third');
  console.log('PASS: custom style is neither cached nor deduplicated (vault switch, external edit, concurrent)');
}

(async () => {
  await testParallelLoadAndFallbacks();
  await testCacheDedupAndBound();
  await testErrorsAreNotCachedAndRetry();
  await testOutOfOrderRefreshIsDiscarded();
  await testVaultChangeDuringWaitIsDiscarded();
  await testCustomStyleIsNeverCachedOrDeduplicated();
  console.log('PASS: all style cache tests');
})().catch((error) => {
  console.error('FAIL:', error);
  process.exit(1);
});
