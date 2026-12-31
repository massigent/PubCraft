'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const src = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/app.js'), 'utf8');
const start = src.indexOf('let targetSynopsisChapterFile = null;');
const end = src.indexOf('\nfunction updateWordCount(', start);
assert(start >= 0 && end > start, 'synopsis implementation not found');
const listenerStart = src.indexOf('window.addEventListener("beforeunload",');
const listenerEnd = src.indexOf('\n});', listenerStart);
assert(listenerStart >= 0 && listenerEnd > listenerStart, 'beforeunload listener not found');

(async () => {
  let shownError = '', beforeUnload;
  const input = { value: '', focus() {} };
  let hidden = true;
  const modal = { classList: { add() { hidden = true; }, remove() { hidden = false; } } };
  const chapter = { file: 'other.md', summary: 'old' };
  const ctx = vm.createContext({
    $: id => ({ synopsisInput: input, synopsisModal: modal })[id],
    currentFile: 'current.md', ta: { value: '' },
    state: { vault: '/synthetic', book: { chapters: [chapter] } },
    t: key => key, console: { error() {} },
    showModal: (_title, message) => { shownError = message; }, hideModal() {},
    renderBook() {}, renderCorkboard() {},
    setChapterSummaryInEditor() {}, extractChapterSummary() { return ''; },
    dirty: false, noteDirty: false, sendClientCleanBeacon() {},
    window: { addEventListener: (_name, cb) => { beforeUnload = cb; } },
  });
  vm.runInContext(src.slice(start, end), ctx);
  vm.runInContext(src.slice(listenerStart, listenerEnd + '\n});'.length), ctx);
  const open = () => vm.runInContext('openSynopsisModal("other.md")', ctx);
  const save = () => vm.runInContext('saveSynopsisFromModal()', ctx);
  const isDirty = () => vm.runInContext('hasUnsavedSynopsis()', ctx);
  const warns = () => { let called = false; const e = { preventDefault() { called = true; } }; beforeUnload(e); return called; };
  open();
  assert.equal(hidden, false);
  assert.equal(isDirty(), false);
  assert.equal(warns(), false);
  // Trailing whitespace that normalizes to the saved value is not a draft.
  input.value = 'old \n';
  assert.equal(isDirty(), false, 'normalized equal value must not look dirty');
  assert.equal(warns(), false);
  input.value = 'new draft';
  assert.equal(isDirty(), true);
  assert.equal(warns(), true);
  ctx.api = async p => {
    if (p.startsWith('/api/chapter')) return { content: 'body', version: 'v1' };
    throw new Error('synthetic conflict');
  };
  await save();
  assert.equal(hidden, false, 'conflict must retain modal');
  assert.equal(input.value, 'new draft');
  assert.equal(chapter.summary, 'old', 'failed save must not update model');
  assert.match(shownError, /synthetic conflict/);
  assert.equal(warns(), true);
  let release;
  ctx.api = async p => {
    if (p.startsWith('/api/chapter')) return { content: 'body', version: 'v1' };
    return await new Promise(resolve => { release = resolve; });
  };
  const pending = save();
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(warns(), true, 'in-flight save must block unload');
  vm.runInContext('hideSynopsisModal()', ctx);
  assert.equal(hidden, false, 'cannot dismiss during save');
  input.value = 'later draft';
  release({ ok: true });
  await pending;
  assert.equal(chapter.summary, 'new draft');
  assert.equal(input.value, 'later draft');
  assert.equal(hidden, false, 'later edit must remain in modal');
  assert.equal(warns(), true);
  ctx.api = async p => p.startsWith('/api/chapter') ? { content: 'body', version: 'v2' } : { ok: true };
  await save();
  assert.equal(chapter.summary, 'later draft');
  assert.equal(hidden, true);
  assert.equal(warns(), false);
  // A saved synopsis with trailing whitespace/newline must close the modal and
  // leave the close snapshot clean.
  open();
  input.value = 'trailing draft \n';
  assert.equal(isDirty(), true);
  ctx.api = async p => p.startsWith('/api/chapter') ? { content: 'body', version: 'v3' } : { ok: true };
  await save();
  assert.equal(hidden, true, 'saved trailing-space synopsis must close modal');
  assert.equal(chapter.summary, 'trailing draft');
  assert.equal(isDirty(), false, 'saved synopsis must not remain dirty');
  assert.equal(warns(), false);
  console.log('synopsis draft safety: PASS');
})().catch(err => { console.error(err); process.exitCode = 1; });
