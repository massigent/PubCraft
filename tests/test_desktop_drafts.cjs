'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const src = fs.readFileSync(path.join(__dirname, '../src/pubcraftgui/web/static/app.js'), 'utf8');

function slice(startMarker, endMarker) {
  const start = src.indexOf(startMarker);
  const end = src.indexOf(endMarker, start);
  assert(start >= 0 && end > start, `snippet not found: ${startMarker}`);
  return src.slice(start, end);
}

function makeChapterContext(overrides = {}) {
  const timers = new Map();
  let timerSeq = 1;
  const calls = { opened: [], notify: 0, saved: 0, modals: [], cleared: [] };
  const ctx = vm.createContext({
    confirm: () => true,
    t: (key) => key,
    api: async (endpoint) => {
      if (endpoint === '/api/deletechapter') {
        return { book: { chapters: [{ file: '02.md', title: 'Two' }] } };
      }
      if (endpoint === '/api/forget-chapter') {
        return { book: { chapters: [{ file: '02.md', title: 'Two' }] } };
      }
      throw new Error('unexpected api ' + endpoint);
    },
    state: { vault: '/v', book: { chapters: [{ file: '01.md', title: 'One' }, { file: '02.md', title: 'Two' }] } },
    ta: { value: 'PRECIOUS TEXT' },
    currentFile: '01.md',
    currentTitle: 'One',
    dirty: true,
    saveTimer: 42,
    saveRevision: 3,
    lastSavedRevision: 2,
    savePromise: { then() {} },
    chapterSaveGeneration: 5,
    chapterConflictPending: { file: '01.md' },
    fileVersion: 'v1',
    isProjectSwitching: false,
    isBuilding: false,
    currentViewMode: 'list',
    openChapter: async (file) => { calls.opened.push(file); return true; },
    renderBook() {},
    renderCorkboard() {},
    updateDocVisibility() {},
    showModal(...args) { calls.modals.push(args); },
    hideModal() {},
    queueSave() { calls.saved++; },
    notifyClientDirty() { calls.notify++; },
    setTimeout(fn, ms) { const id = timerSeq++; timers.set(id, { fn, ms }); return id; },
    clearTimeout(id) { timers.delete(id); calls.cleared.push(id); },
    ...overrides,
  });
  ctx.setState = () => {};
  if (typeof overrides.setState === 'function') ctx.setState = overrides.setState;
  vm.runInContext(slice('async function saveChapterConflictCopy(snapshot)', 'function saveNow()'), ctx);
  vm.runInContext(slice('// Explicitly deleting a chapter', 'async function kindleBuild()'), ctx);
  return { ctx, calls, timers };
}

function makeNoteContext(overrides = {}) {
  const timers = new Map();
  const calls = { notify: 0, saved: 0, loadNotes: 0, closedDrawer: 0, modals: [] };
  const titleInput = { value: 'Note title' };
  const contentInput = { value: 'PRECIOUS NOTE' };
  const elements = { noteTitleInput: titleInput, noteContentInput: contentInput, noteSaveStatus: {} };
  let modalActions = null;
  const ctx = vm.createContext({
    $: (id) => elements[id],
    t: (key, params) => key,
    api: async (endpoint) => {
      if (endpoint === '/api/delnote') return { ok: true };
      throw new Error('unexpected api ' + endpoint);
    },
    state: { vault: '/v' },
    notesData: [],
    currentNoteFile: 'note.md',
    currentNoteVersion: 'v1',
    noteNavId: 7,
    noteRevision: 4,
    lastSavedNoteRevision: 2,
    noteDirty: true,
    noteSaveTimer: 99,
    noteSavePromise: { then() {} },
    noteSaveQueue: Promise.resolve(),
    isSavingNote: true,
    isLoadingNote: true,
    noteSaveGeneration: 3,
    setNoteInputsEditable() {},
    setNoteStatus() {},
    notifyClientDirty() { calls.notify++; },
    showModal(title, msg, actions) { modalActions = actions; calls.modals.push({ title, msg }); },
    hideModal() {},
    loadNotes: async () => { calls.loadNotes++; },
    openNote: async () => true,
    closeNotebookDrawer() { calls.closedDrawer++; },
    noteSaveGenerationIncrement() {},
    queueSaveCurrentNote() { calls.saved++; },
    setTimeout(fn, ms) { const id = 100 + timers.size; timers.set(id, { fn, ms }); return id; },
    clearTimeout(id) { timers.delete(id); },
    ...overrides,
  });
  vm.runInContext(slice('function resetNoteEditor()', 'function toggleNotebookDrawer()'), ctx);
  vm.runInContext(slice('async function deleteCurrentNote()', 'function insertNoteInChapter()'), ctx);
  return { ctx, calls, timers, titleInput, contentInput, getModalActions: () => modalActions };
}

(async () => {
  // 1. Chapter deleted within the autosave debounce: pending timer, dirty state
  // and revisions must be cleared; navigation to the next chapter proceeds.
  {
    const { ctx, calls, timers } = makeChapterContext();
    await vm.runInContext('deleteChapter({file:"01.md", title:"One"})', ctx);
    assert.equal(ctx.dirty, false, 'chapter dirty must clear after explicit delete');
    assert.equal(ctx.saveTimer, null, 'pending autosave timer must clear');
    assert.equal(timers.size, 0, 'autosave timer must be cancelled');
    assert.equal(ctx.saveRevision, 0);
    assert.equal(ctx.lastSavedRevision, 0);
    assert.equal(ctx.savePromise, null);
    assert.equal(ctx.chapterConflictPending, null);
    assert.equal(ctx.fileVersion, '');
    assert.equal(ctx.currentFile, '');
    assert.ok(ctx.chapterSaveGeneration > 5, 'stale saves must be invalidated');
    assert.deepEqual(calls.opened, ['02.md'], 'must open next chapter without flush failure');
    assert.equal(calls.notify > 0, true);
    assert.equal(calls.modals.length, 0, 'delete must not fail with save modal');
  }

  // 1b. Deleting chapter A while the user opens and edits chapter B must not
  // reset B's draft when the delete response arrives late.
  {
    let resolveDelete;
    const pendingDelete = new Promise((resolve) => { resolveDelete = resolve; });
    const { ctx, calls } = makeChapterContext({
      api: async (endpoint) => {
        if (endpoint === '/api/deletechapter') return pendingDelete;
        throw new Error('unexpected api ' + endpoint);
      },
      openChapter: async (file) => { calls.opened.push(file); return true; },
    });
    // Make the real openChapter-like state change to B while delete is pending.
    const deletePromise = vm.runInContext('deleteChapter({file:"01.md", title:"One"})', ctx);
    ctx.currentFile = '02.md';
    ctx.currentTitle = 'Two';
    ctx.ta.value = 'DRAFT OF B';
    ctx.dirty = true;
    ctx.saveRevision = 9;
    ctx.lastSavedRevision = 8;
    ctx.chapterSaveGeneration = 6;
    ctx.saveTimer = 77;
    resolveDelete({ book: { chapters: [{ file: '02.md', title: 'Two' }] } });
    await deletePromise;
    assert.equal(ctx.currentFile, '02.md', 'late delete response must not clear chapter B');
    assert.equal(ctx.currentTitle, 'Two');
    assert.equal(ctx.ta.value, 'DRAFT OF B', 'chapter B editor text must survive');
    assert.equal(ctx.dirty, true, 'chapter B dirty flag must survive');
    assert.equal(ctx.saveRevision, 9, 'chapter B save revision must survive');
    assert.equal(ctx.lastSavedRevision, 8);
    assert.equal(ctx.chapterSaveGeneration, 6, 'chapter B save generation must survive');
    assert.equal(calls.opened.length, 0, 'late delete must not force-open another chapter over B');
    assert.equal(ctx.state.book.chapters[0].file, '02.md');
  }

  // 2. Cancelling deletion keeps the draft untouched.
  {
    const { ctx, calls } = makeChapterContext({ confirm: () => false });
    await vm.runInContext('deleteChapter({file:"01.md", title:"One"})', ctx);
    assert.equal(ctx.dirty, true);
    assert.equal(ctx.ta.value, 'PRECIOUS TEXT');
    assert.equal(ctx.currentFile, '01.md');
    assert.equal(calls.opened.length, 0);
  }

  // 3. Failed deletion preserves text/dirty and reschedules autosave.
  {
    const { ctx, calls } = makeChapterContext({
      api: async () => { throw new Error('synthetic failure'); },
    });
    await vm.runInContext('deleteChapter({file:"01.md", title:"One"})', ctx);
    assert.equal(ctx.dirty, true);
    assert.equal(ctx.ta.value, 'PRECIOUS TEXT');
    assert.equal(ctx.currentFile, '01.md');
    assert.equal(calls.saved, 1);
    assert.equal(calls.modals.length, 1);
  }

  // 4. Missing chapter file removed from book list clears orphan draft state
  // when the open editor has no text to preserve.
  {
    const { ctx, calls } = makeChapterContext({
      currentFile: '01.md', dirty: false, saveTimer: 7, saveRevision: 2, ta: { value: '' },
    });
    await vm.runInContext('forgetMissingChapter({file:"01.md", title:"One", missing:true})', ctx);
    assert.equal(ctx.currentFile, '');
    assert.equal(ctx.dirty, false);
    assert.equal(ctx.saveRevision, 0);
    assert.equal(ctx.lastSavedRevision, 0);
    assert.equal(ctx.saveTimer, null);
    assert.equal(ctx.savePromise, null);
    assert.ok(ctx.chapterSaveGeneration > 5);
    assert.equal(calls.modals.length, 0);
  }

  // 4b. Missing chapter open with text: cancelling a conflict leaves the only
  // local copy in the editor; removing the entry must confirm and offer saving
  // a copy instead of discarding it silently.
  {
    let forgetCalls = 0;
    const copyWrites = [];
    const { ctx, calls } = makeChapterContext({
      currentFile: '01.md', dirty: true, ta: { value: 'ONLY COPY TEXT' },
      api: async (endpoint, opts = {}) => {
        if (endpoint === '/api/forget-chapter') {
          forgetCalls++;
          return { book: { chapters: [] } };
        }
        if (endpoint === '/api/newchapter') {
          return { ok: true, file: '01 copy.md', book: { chapters: [{ file: '01.md', title: 'One' }, { file: '01 copy.md', title: 'One (conflict copy)' }] } };
        }
        if (endpoint.startsWith('/api/chapter?')) return { content: '', version: 'fresh-v1', vault: '/v' };
        if (endpoint === '/api/save') {
          const body = JSON.parse(opts.body);
          copyWrites.push(body);
          return { ok: true, version: 'copy-v1' };
        }
        throw new Error('unexpected api ' + endpoint);
      },
    });
    await vm.runInContext('forgetMissingChapter({file:"01.md", title:"One", missing:true})', ctx);
    assert.equal(forgetCalls, 0, 'must not forget a missing chapter with open text before confirmation');
    assert.equal(ctx.currentFile, '01.md');
    assert.equal(ctx.ta.value, 'ONLY COPY TEXT');
    assert.equal(calls.modals.length, 1);
    const actions = calls.modals[0][2];
    const copyAction = actions.find((a) => a && a[0] === 'chapter_conflict_copy');
    const removeAction = actions.find((a) => a && /Rimuovi la voce/i.test(a[0]));
    assert(copyAction, 'save-as-copy action must be offered');
    assert(removeAction, 'explicit remove action must be offered');
    assert.equal(removeAction[2], 'danger', 'remove action must be marked as dangerous');
    await copyAction[1]();
    assert.equal(copyWrites.length, 1, 'saving a copy must write the editor text to the new chapter');
    assert.equal(copyWrites[0].file, '01 copy.md');
    assert.equal(copyWrites[0].content, 'ONLY COPY TEXT');
    assert.equal(forgetCalls, 0, 'saving a copy must not remove the entry automatically');
    assert.equal(ctx.currentFile, '01.md');
    assert.equal(ctx.ta.value, 'ONLY COPY TEXT');
    await removeAction[1]();
    assert.equal(forgetCalls, 1, 'explicit confirmation removes the entry');
    assert.equal(ctx.currentFile, '');
  }

  // 4c. A late forget response must not reset a chapter opened in the meantime.
  {
    let resolveForget;
    const pending = new Promise((resolve) => { resolveForget = resolve; });
    const { ctx } = makeChapterContext({
      api: async (endpoint) => {
        if (endpoint === '/api/forget-chapter') return pending;
        throw new Error('unexpected api ' + endpoint);
      },
    });
    const p = vm.runInContext('forgetMissingChapter({file:"01.md", title:"One", missing:true})', ctx);
    ctx.currentFile = '02.md';
    ctx.ta.value = 'DRAFT OF B';
    ctx.dirty = true;
    ctx.saveRevision = 7;
    resolveForget({ book: { chapters: [{ file: '02.md', title: 'Two' }] } });
    await p;
    assert.equal(ctx.currentFile, '02.md');
    assert.equal(ctx.ta.value, 'DRAFT OF B');
    assert.equal(ctx.dirty, true);
    assert.equal(ctx.saveRevision, 7);
  }

  // 5. Deleted note with modifications resets dirty/revision/timers/promise so
  // it cannot block close forever; no pending stale save survives.
  {
    const h = makeNoteContext();
    await vm.runInContext('deleteCurrentNote()', h.ctx);
    const actions = h.getModalActions();
    assert(actions && actions.length >= 2, 'delete confirmation modal must appear');
    const deleteAction = actions.find((a) => a && a[0] === 'btn_delete');
    assert(deleteAction, 'delete confirm action missing');
    await deleteAction[1]();
    assert.equal(h.ctx.noteDirty, false);
    assert.equal(h.ctx.noteRevision, 0);
    assert.equal(h.ctx.lastSavedNoteRevision, 0);
    assert.equal(h.ctx.noteSaveTimer, null);
    assert.equal(h.ctx.noteSavePromise, null);
    assert.equal(h.ctx.isSavingNote, false);
    assert.equal(h.ctx.isLoadingNote, false);
    assert.equal(h.ctx.currentNoteFile, '');
    assert.equal(h.titleInput.value, '');
    assert.equal(h.contentInput.value, '');
    assert.ok(h.ctx.noteSaveGeneration > 3);
    assert.equal(h.calls.loadNotes, 1);
    assert.equal(h.calls.closedDrawer, 1);
    assert.equal(h.ctx.noteRevision <= h.ctx.lastSavedNoteRevision, true);
  }

  // 6. Failed note deletion keeps modifications and reschedules save.
  {
    const h = makeNoteContext({
      api: async () => { throw new Error('synthetic note failure'); },
    });
    await vm.runInContext('deleteCurrentNote()', h.ctx);
    const deleteAction = h.getModalActions().find((a) => a && a[0] === 'btn_delete');
    await deleteAction[1]();
    assert.equal(h.ctx.noteDirty, true);
    assert.equal(h.titleInput.value, 'Note title');
    assert.equal(h.contentInput.value, 'PRECIOUS NOTE');
    assert.equal(h.calls.saved, 1);
  }

  console.log('desktop drafts reset safety: PASS');
})().catch((err) => { console.error(err); process.exitCode = 1; });
