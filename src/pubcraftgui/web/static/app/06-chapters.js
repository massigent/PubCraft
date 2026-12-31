async function flushSave() {
  clearTimeout(saveTimer);
  saveTimer = null;
  if (savePromise) {
    const pending = savePromise;
    const ok = await pending;
    if (savePromise === pending) savePromise = null;
    // Un fallimento senza bozza pendente e senza revisioni non salvate e'
    // un conflitto gia' risolto (ricarica/copia) o un salvataggio gia'
    // superato: non deve bloccare la navigazione.
    if (!ok && !dirty && saveRevision > lastSavedRevision) return false;
  }
  if (!currentFile && (dirty || saveTimer || saveRevision > lastSavedRevision)) return false;
  while (dirty || (currentFile && saveRevision > lastSavedRevision)) {
    if (!currentFile) return false;
    const ok = await saveNow();
    if (!ok) return false;
  }
  return !dirty && (saveRevision <= lastSavedRevision);
}

async function flushBeforeVaultSwitch() {
  const hasPending = dirty || saveTimer || savePromise ||
    (currentFile && saveRevision > lastSavedRevision);
  if (!hasPending) return true;
  if (await flushSave()) return true;
  if (chapterConflictPending) return false; // dialogo di conflitto gia' aperto: non coprirlo
  showModal(t("save_failed"), t("save_failed_change_ch"), [
    [t("btn_retry_save"), async () => { hideModal(); await flushBeforeVaultSwitch(); }],
    [t("btn_cancel"), hideModal],
  ]);
  return false;
}

async function openChapter(file, force = false) {
  if ((isProjectSwitching || isBuilding) && !force) return false;
  if (currentFile && currentFile === file && !isLoadingChapter) return true;
  if (dirty || saveTimer || savePromise || (currentFile && saveRevision !== lastSavedRevision)) {
    const ok = await flushSave();
    if (!ok) {
      if (chapterConflictPending) return false; // resta sul capitolo: prima risolvi il conflitto
      showModal(t("save_failed"),
        t("save_failed_change_ch"),
        [[t("btn_retry_save"), async () => { hideModal(); await saveNow(); }], [t("btn_cancel"), hideModal]]);
      return false;
    }
  }

  const thisNavId = ++chapterNavId;
  const targetVault = (state && state.vault) || "";
  isLoadingChapter = true;
  ta.readOnly = true;
  setState(t("loading_chapter"), "busy");
  let opened = false;

  try {
    const res = await api("/api/chapter?file=" + encodeURIComponent(file));
    if (thisNavId !== chapterNavId || targetVault !== ((state && state.vault) || "") || ((isProjectSwitching || isBuilding) && !force)) {
      return false;
    }
    if (res.vault !== targetVault) throw new Error("Il progetto attivo è cambiato: riapri il libro prima di modificare il capitolo.");
    currentFile = file;
    currentFileVault = targetVault;
    ta.value = res.content || "";
    fileVersion = res.version;
    dirty = false;
    saveRevision = 0;
    lastSavedRevision = 0;
    notifyClientDirty();
    isLoadingChapter = false;
    ta.readOnly = ((isProjectSwitching || isBuilding) && !force) ? true : false;

    const c = state.book.chapters.find((x) => x.file === file);
    currentTitle = c ? (c.title || file) : file;
    $("curName").textContent = currentTitle;
    updateDocbarStatusPicker();
    [...chapterList.children].forEach((li) =>
      li.classList.toggle("active", li.dataset.file === file));
    setState(t("opened_time", { time: fmtTime() }));
    updateWordCount();
    renderPreview();
    updateDocVisibility();
    if (typeof updateFocusHud === "function" && isFocusMode) updateFocusHud();
    opened = true;
  } catch (err) {
    if (thisNavId === chapterNavId) {
      isLoadingChapter = false;
      setState(t("load_error") + ": " + err.message, "err");
    }
  } finally {
    if (thisNavId === chapterNavId) {
      isLoadingChapter = false;
      if (!isProjectSwitching && !isBuilding && currentFile) {
        ta.readOnly = false;
      } else {
        ta.readOnly = true;
      }
    }
  }
  return opened;
}

/* -------------------------------------------------------------- autosave */

function queueSave() {
  if (!currentFile || isLoadingChapter || isProjectSwitching || isBuilding || ta.readOnly) return;
  dirty = true;
  saveRevision++;
  notifyClientDirty();
  setState(t("editing"), "busy");
  clearTimeout(saveTimer);
  saveTimer = setTimeout(saveNow, 800);
}

/* Conflitto di versione del capitolo (409) o file sparito (404): la bozza
 * locale non va mai persa e un semplice retry non puo' correggere una
 * versione di partenza stale. Come per le note, mostriamo un dialogo con
 * tre scelte: ricarica dal disco (con conferma, scarta la bozza), salva
 * la mia versione come copia (nuovo capitolo accanto all'originale, senza
 * toccare il file su disco) oppure annulla (resta sul capitolo, dirty).
 * Dopo ricarica o copia la generazione dei salvataggi avanza: i salvataggi
 * in coda/in volo per la versione in conflitto vengono scartati e la
 * navigazione non ritenta la stessa scrittura destinata a fallire. */
function isChapterConflictError(e) {
  return Boolean(e && (e.status === 409 || e.status === 404 || e.code === "VERSION_CONFLICT" || e.code === "CHAPTER_NOT_FOUND"));
}

function handleChapterConflict(snapshot) {
  if (chapterConflictPending && chapterConflictPending.file === snapshot.file && chapterConflictPending.vault === snapshot.vault && chapterConflictPending.content === snapshot.content) return;
  chapterConflictPending = { file: snapshot.file, vault: snapshot.vault, content: snapshot.content, gen: chapterSaveGeneration };
  showModal(t("chapter_conflict_title"), t("chapter_conflict_desc", { file: snapshot.file }), [
    [t("chapter_conflict_reload"), () => confirmReloadChapterFromDisk(snapshot)],
    [t("chapter_conflict_copy"), async () => { await saveChapterConflictCopy(snapshot); }],
    [t("btn_cancel"), () => { chapterConflictPending = null; hideModal(); }],
  ]);
}

function confirmReloadChapterFromDisk(snapshot) {
  showModal(t("chapter_conflict_title"), t("chapter_conflict_reload_confirm_desc"), [
    [t("chapter_conflict_discard"), async () => { await reloadChapterFromDisk(snapshot); }],
    [t("btn_cancel"), () => { chapterConflictPending = null; hideModal(); }],
  ]);
}

async function reloadChapterFromDisk(snapshot) {
  chapterSaveGeneration++;
  chapterConflictPending = null;
  clearTimeout(saveTimer);
  saveTimer = null;
  savePromise = null;
  try {
    const res = await api("/api/chapter?file=" + encodeURIComponent(snapshot.file));
    chapterSaveGeneration++;
    if (currentFile === snapshot.file && ((state && state.vault) || "") === snapshot.vault) {
      ta.value = res.content || "";
      fileVersion = res.version || "";
      dirty = false;
      saveRevision = 0;
      lastSavedRevision = 0;
      await notifyClientDirty();
      updateWordCount();
      renderPreview();
      setState(t("save_saved") + fmtTime());
    }
  } catch (e) {
    // Il file non c'e' piu' su disco: la bozza locale resta nell'editor;
    // offriamo di nuovo il salvataggio come copia invece di perderla.
    if (currentFile === snapshot.file) dirty = true;
    showModal(t("chapter_conflict_title"), t("chapter_conflict_desc", { file: snapshot.file }), [
      [t("chapter_conflict_copy"), async () => { await saveChapterConflictCopy(snapshot); }],
      [t("btn_cancel"), () => { chapterConflictPending = null; hideModal(); }],
    ]);
  }
}

async function saveChapterConflictCopy(snapshot) {
  chapterSaveGeneration++;
  chapterConflictPending = null;
  clearTimeout(saveTimer);
  saveTimer = null;
  savePromise = null;
  try {
    const baseTitle = (currentFile === snapshot.file && currentTitle) ? currentTitle : snapshot.file;
    const created = await api("/api/newchapter", {
      method: "POST",
      body: JSON.stringify({ title: baseTitle + t("chapter_conflict_copy_suffix"), type: "chapter", position: "after-current", after: snapshot.file }),
    });
    if (!created || !created.ok || !created.file) throw new Error((created && created.error) || "Creazione copia fallita");
    if (created.book) state.book = created.book;
    const fresh = await api("/api/chapter?file=" + encodeURIComponent(created.file));
    await api("/api/save", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ file: created.file, content: snapshot.content, base_version: fresh.version, vault: snapshot.vault }),
    });
    chapterSaveGeneration++;
    renderBook();
    if (currentFile === snapshot.file && ((state && state.vault) || "") === snapshot.vault) {
      dirty = false;
      saveRevision = lastSavedRevision;
      await notifyClientDirty();
      setState(t("save_saved") + fmtTime());
    }
  } catch (e) {
    if (currentFile === snapshot.file) dirty = true;
    showModal(t("modal_error"), String(e && e.message ? e.message : e), [[t("modal_close"), hideModal]]);
  }
}

function saveNow() {
  if (isLoadingChapter || (!isFlushingForSwitch && isProjectSwitching)) return Promise.resolve(false);
  if (!currentFile || (!dirty && saveRevision <= lastSavedRevision)) {
    return Promise.resolve(true);
  }
  clearTimeout(saveTimer);
  saveTimer = null;
  const myChapterSaveGen = chapterSaveGeneration;

  // Coda seriale stretta: massimo una singola richiesta HTTP in volo per volta
  const task = saveQueue.then(async () => {
    if (isLoadingChapter || (!isFlushingForSwitch && isProjectSwitching) || !currentFile || (!dirty && saveRevision <= lastSavedRevision)) {
      return true;
    }
    // Conflitto gia' risolto (ricarica/copia) mentre questo salvataggio era
    // in coda: non ritentare la scrittura in conflitto.
    if (myChapterSaveGen !== chapterSaveGeneration) return true;
    clearTimeout(saveTimer);
    saveTimer = null;

    const targetVault = currentFileVault || (state && state.vault) || "";
    const targetFile = currentFile;
    const targetContent = ta.value;
    const targetRev = saveRevision;

    // Se il vault del capitolo corrente non corrisponde al vault attivo nello stato,
    // rifiuta il salvataggio per evitare cross-vault corruption!
    if (currentFileVault && state && state.vault && currentFileVault !== state.vault) {
      return false;
    }

    setState(t("save_saving"), "busy");

    try {
      const res = await api("/api/save", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          file: targetFile,
          content: targetContent,
          base_version: fileVersion,
          vault: targetVault,
        }),
      });
      if (res && res.error) {
        throw new Error(res.error);
      }
      if (myChapterSaveGen !== chapterSaveGeneration) return true; // conflitto risolto nel frattempo
      if (currentFile === targetFile && ((state && state.vault) || "") === targetVault) {
        fileVersion = res.version;
        if (res.words !== undefined && state && state.book && state.book.chapters) {
          const ch = state.book.chapters.find((x) => x.file === targetFile);
          if (ch) {
            ch.words = res.words;
            if (res.summary !== undefined) ch.summary = res.summary;
            updateActiveChapterSidebarItem(ch);
            updateSynopsisButton(ch.summary);
            updateBookStats();
  if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") {
    renderCorkboard();
  }
          }
        }
        if (targetRev > lastSavedRevision) {
          lastSavedRevision = targetRev;
        }
        if (saveRevision <= lastSavedRevision) {
          dirty = false;
          if (savePromise === task) savePromise = null;
          await notifyClientDirty();
          setState(t("save_saved") + fmtTime());
        } else {
          dirty = true;
          await notifyClientDirty();
          queueSave();
        }
      }
      return true;
    } catch (e) {
      if (myChapterSaveGen !== chapterSaveGeneration) return true; // conflitto risolto nel frattempo
      if (isChapterConflictError(e) && currentFile === targetFile && ((state && state.vault) || "") === targetVault) {
        setState(t("conflict_detected"), "err");
        handleChapterConflict({ file: targetFile, vault: targetVault, content: ta.value });
        return false;
      }
      setState(t("save_error") + ": " + e.message, "err");
      return false;
    }
  });

  saveQueue = task.catch(() => {});
  savePromise = task;
  const clearSavePromise = () => {
    if (savePromise === task) savePromise = null;
  };
  task.then(clearSavePromise, clearSavePromise);
  return task;
}

ta.addEventListener("input", () => {
  if (isProjectSwitching || isBuilding || isLoadingChapter || ta.readOnly || !currentFile) return;
  renderPreview();
  queueSave();
  updateWordCount();
  markPublicationPreviewStale();
  if (isFocusMode) {
    pokeFocusHud();
    updateFocusHud();
    if (focusDimMode !== "off") {
      renderFocusDimming();
    }
    keepTypewriterCaretCentered();
  }
});
["select", "keyup", "mouseup"].forEach((ev) => {
  ta?.addEventListener(ev, updateSelectionWordCount);
});
