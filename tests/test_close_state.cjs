'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const src = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/app.js'), 'utf8');
const start = src.indexOf('let targetSynopsisChapterFile = null;');
const end = src.indexOf('\nfunction updateWordCount(', start);
assert(start >= 0 && end > start, 'close/synopsis implementation not found');

function makeContext() {
  let synopsisHidden = true;
  let newChapterHidden = true;
  let reportHidden = true;
  const synopsisInput = { value: '', focus() {} };
  const synopsisModal = { classList: { add() { synopsisHidden = true; }, remove() { synopsisHidden = false; } } };
  const newChapterModal = {
    classList: {
      add(c) { if (c === 'hidden') newChapterHidden = true; },
      remove(c) { if (c === 'hidden') newChapterHidden = false; },
      contains(c) { return c === 'hidden' ? newChapterHidden : false; },
    },
  };
  const newChapterSummary = { value: '' };
  const newChapterTitle = { value: '' };
  const reportIssueModal = {
    classList: {
      add(c) { if (c === 'hidden') reportHidden = true; },
      remove(c) { if (c === 'hidden') reportHidden = false; },
      contains(c) { return c === 'hidden' ? reportHidden : false; },
    },
  };
  const reportDesc = { value: '' };
  const reportExpected = { value: '' };
  const reportObserved = { value: '' };
  const bookInput = { value: '', classList: { contains: (c) => c === 'hidden' } };
  const chapterInput = { value: '', classList: { contains: (c) => c === 'hidden' } };
  const elements = {
    synopsisInput, synopsisModal,
    newChapterModal, newChapterSummary, newChapterTitle,
    reportIssueModal, reportDesc, reportExpected, reportObserved,
    topbarBookTitleInput: bookInput,
    curNameInput: chapterInput,
  };
  const listeners = [];
  const documentElement = {
    style: { pointerEvents: '', removeProperty() { this.pointerEvents = ''; } },
    classList: { add() {}, remove() {} },
  };
  const ctx = vm.createContext({
    $: id => elements[id],
    currentFile: 'current.md',
    currentTitle: 'Chapter One',
    tabClientId: 'tab_close_test',
    ta: { value: '' },
    state: { vault: '/synthetic', book: { title: 'Book One', chapters: [{ file: 'other.md', summary: 'old' }] } },
    t: key => key,
    console: { error() {} },
    showModal() {}, hideModal() {},
    renderBook() {}, renderCorkboard() {},
    setChapterSummaryInEditor() {}, extractChapterSummary() { return ''; },
    dirty: false, noteDirty: false,
    sendClientCleanBeacon() {},
    document: { documentElement, activeElement: null, addEventListener() {} },
    window: { addEventListener(type, cb, capture) { listeners.push({ type, cb, capture }); } },
    setTimeout, clearTimeout, Promise,
  });
  vm.runInContext(src.slice(start, end), ctx);
  return {
    ctx,
    hidden: () => synopsisHidden,
    visibly: () => ({ bookInput, chapterInput }),
    newChapter: () => ({ hidden: newChapterHidden, modal: newChapterModal, summary: newChapterSummary, title: newChapterTitle }),
    report: () => ({ hidden: reportHidden, modal: reportIssueModal, desc: reportDesc, expected: reportExpected, observed: reportObserved }),
    listeners,
    sync() {
      // Keep synopsis input visible state aligned with its real hidden flag.
      synopsisModal.classList = {
        add() { synopsisHidden = true; },
        remove() { synopsisHidden = false; },
        contains(c) { return c === 'hidden' ? synopsisHidden : false; },
      };
    },
  };
}

const parse = s => JSON.parse(s);

// 1. Clean snapshot freezes then reports clean; cancel with stale token is ignored.
{
  const { ctx } = makeContext();
  const result = parse(vm.runInContext('window.__pubcraftDesktopBeginClose(7)', ctx));
  assert.equal(result.token, 7);
  assert.equal(result.clean, true);
  assert.deepEqual(result.reasons, []);
  assert.equal(result.clientId, 'tab_close_test', 'snapshot must carry own client id for other-client exclusion');
  assert.equal(vm.runInContext('desktopCloseFrozen', ctx), true);
  let prevented = false, stopped = false;
  const ev = { type: 'mousedown', cancelable: true, preventDefault() { prevented = true; }, stopImmediatePropagation() { stopped = true; } };
  vm.runInContext('desktopCloseBlockEvent', ctx)(ev);
  assert.equal(prevented, true, 'frozen state must block user input before snapshot result');
  assert.equal(stopped, true);
  assert.equal(vm.runInContext('window.__pubcraftDesktopCancelClose(6)', ctx), false, 'stale cancel token must not unfreeze');
  assert.equal(vm.runInContext('desktopCloseFrozen', ctx), true);
  assert.equal(vm.runInContext('window.__pubcraftDesktopCancelClose(7)', ctx), true);
  assert.equal(vm.runInContext('desktopCloseFrozen', ctx), false);
  prevented = false;
  vm.runInContext('desktopCloseBlockEvent', ctx)(ev);
  assert.equal(prevented, false, 'unfrozen state must allow input');
}

// 2. Every draft source contributes to the unified state.
{
  const { ctx, visibly, sync, newChapter: newChapterUI, report: reportUI } = makeContext();
  const set = (name, value) => vm.runInContext(`${name} = ${JSON.stringify(value)}`, ctx);
  const reasons = () => parse(vm.runInContext('window.__pubcraftDesktopBeginClose(1)', ctx)).reasons;
  const cancel = () => vm.runInContext('window.__pubcraftDesktopCancelClose(1)', ctx);

  set('dirty', true);
  assert(reasons().includes('chapter-dirty'));
  cancel(); set('dirty', false);

  set('saveTimer', 12);
  assert(reasons().includes('chapter-timer'));
  cancel(); set('saveTimer', null);

  set('savePromise', { then() {} });
  assert(reasons().includes('chapter-saving'));
  cancel(); set('savePromise', null);

  set('saveRevision', 4); set('lastSavedRevision', 3);
  assert(reasons().includes('chapter-revision'));
  cancel(); set('lastSavedRevision', 4);

  set('chapterConflictPending', { file: 'current.md' });
  assert(reasons().includes('chapter-conflict'));
  cancel(); set('chapterConflictPending', null);

  set('isLoadingChapter', true);
  assert(reasons().includes('chapter-loading'));
  cancel(); set('isLoadingChapter', false);

  set('noteDirty', true);
  assert(reasons().includes('note-dirty'));
  cancel(); set('noteDirty', false);

  set('noteSaveTimer', 7);
  assert(reasons().includes('note-timer'));
  cancel(); set('noteSaveTimer', null);

  set('noteSavePromise', { then() {} });
  assert(reasons().includes('note-saving'));
  cancel(); set('noteSavePromise', null);

  set('isSavingNote', true);
  assert(reasons().includes('note-saving-flag'));
  cancel(); set('isSavingNote', false);

  set('noteRevision', 5); set('lastSavedNoteRevision', 4);
  assert(reasons().includes('note-revision'));
  cancel(); set('lastSavedNoteRevision', 5);

  set('isLoadingNote', true);
  assert(reasons().includes('note-loading'));
  cancel(); set('isLoadingNote', false);

  set('synopsisSaving', true);
  assert(reasons().includes('synopsis-saving'));
  cancel(); set('synopsisSaving', false);

  ctx.$('synopsisInput').value = 'changed synopsis';
  vm.runInContext('targetSynopsisChapterFile = "other.md"; synopsisOriginalValue = "old";', ctx);
  assert(reasons().includes('synopsis-dirty'));
  cancel();
  vm.runInContext('targetSynopsisChapterFile = null; synopsisOriginalValue = "";', ctx);
  ctx.$('synopsisInput').value = '';

  set('isCommittingTitle', true);
  assert(reasons().includes('rename-pending'));
  cancel(); set('isCommittingTitle', false);

  set('isCommittingChapterTitle', true);
  assert(reasons().includes('rename-pending'));
  cancel(); set('isCommittingChapterTitle', false);

  const { bookInput, chapterInput } = visibly();
  bookInput.classList = { contains: () => false };
  bookInput.value = 'Changed Book';
  assert(reasons().includes('rename-pending'));
  cancel();
  bookInput.value = 'Book One';
  assert.equal(parse(vm.runInContext('window.__pubcraftDesktopBeginClose(1)', ctx)).clean, true);
  cancel();

  chapterInput.classList = { contains: () => false };
  chapterInput.value = 'Changed Chapter';
  assert(reasons().includes('rename-pending'));
  cancel();
  chapterInput.value = 'Chapter One';

  vm.runInContext('imeCompositionActive = true', ctx);
  assert(reasons().includes('ime-composition'));
  cancel(); vm.runInContext('imeCompositionActive = false', ctx);

  set('isProjectSwitching', true);
  assert(reasons().includes('project-transition'));
  assert.equal(vm.runInContext('hasUnsavedWork()', ctx), true);
  assert.equal(vm.runInContext('hasPendingDrafts()', ctx), false,
    'project transition lock must not mark the document dirty for server coordination');
  cancel(); set('isProjectSwitching', false);

  set('isBuilding', true);
  assert(reasons().includes('build'));
  cancel(); set('isBuilding', false);

  set('dirty', true);
  assert.equal(vm.runInContext('hasPendingDrafts()', ctx), true);
  cancel(); set('dirty', false);

  // Open new-chapter form synopsis/title and report description are drafts too.
  const nc = newChapterUI();
  nc.modal.classList.remove('hidden');
  nc.summary.value = '  future synopsis \n';
  assert(reasons().includes('new-chapter-draft'));
  cancel();
  nc.modal.classList.add('hidden');
  assert.equal(vm.runInContext('hasPendingDrafts()', ctx), false, 'cancelled new-chapter form is not a draft');
  nc.title.value = 'future title';
  nc.modal.classList.remove('hidden');
  assert(reasons().includes('new-chapter-draft'));
  cancel();
  nc.title.value = '';
  nc.summary.value = '';
  nc.modal.classList.add('hidden');

  const rep = reportUI();
  rep.modal.classList.remove('hidden');
  rep.desc.value = 'synthetic report description';
  assert(reasons().includes('report-draft'));
  cancel();
  rep.modal.classList.add('hidden');
  assert.equal(vm.runInContext('hasPendingDrafts()', ctx), false, 'cancelled report form is not a draft');
  rep.desc.value = '';
  rep.expected.value = 'expected';
  rep.modal.classList.remove('hidden');
  assert(reasons().includes('report-draft'));
  cancel();
  rep.expected.value = '';
  rep.modal.classList.add('hidden');

  // In-flight project mutations also veto close, without marking the document dirty.
  set('activeProjectMutations', 1);
  assert(reasons().includes('project-mutation'));
  assert.equal(vm.runInContext('hasUnsavedWork()', ctx), true);
  assert.equal(vm.runInContext('hasPendingDrafts()', ctx), false);
  cancel(); set('activeProjectMutations', 0);

  assert.equal(vm.runInContext('hasUnsavedWork()', ctx), false);
  assert.equal(parse(vm.runInContext('window.__pubcraftDesktopBeginClose(2)', ctx)).clean, true);
  sync();
}

// 3. Other-chapter synopsis keeps its modal open on explicit saved.error / ok:false.
(async () => {
  const { ctx, hidden, sync } = makeContext();
  vm.runInContext('targetSynopsisChapterFile = "other.md"; synopsisOriginalValue = "old";', ctx);
  const input = ctx.$('synopsisInput');
  input.value = 'new draft';
  ctx.$('synopsisModal').classList.remove();
  ctx.api = async p => {
    if (p.startsWith('/api/chapter')) return { content: 'body', version: 'v1' };
    return { ok: false, error: 'synthetic conflict' };
  };
  const saved = await vm.runInContext('saveSynopsisFromModal()', ctx);
  assert.equal(saved, false);
  assert.equal(hidden(), false, 'other-chapter error response must keep synopsis open');
  assert.equal(input.value, 'new draft');
  assert.equal(ctx.state.book.chapters[0].summary, 'old');
  sync();
  ctx.api = async p => p.startsWith('/api/chapter') ? { content: 'body', version: 'v2' } : { ok: true };
  assert.equal(await vm.runInContext('saveSynopsisFromModal()', ctx), true);
  assert.equal(hidden(), true);
  assert.equal(ctx.state.book.chapters[0].summary, 'new draft');

  console.log('close state and synopsis safety: PASS');
})().catch(err => { console.error(err); process.exitCode = 1; });
