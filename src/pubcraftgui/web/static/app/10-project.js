/* ---------------------------------------------------------------- actions */

const openModal = () => $("openModal").classList.remove("hidden");
const hideOpenModal = () => $("openModal").classList.add("hidden");

function slugProjectFolder(value) {
  const slug = String(value).normalize("NFD").replace(/[\u0300-\u036f]/g, "")
    .toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
  return slug || "mio-libro";
}

function showNewProjectModal() {
  if (isProjectSwitching || isBuilding || activeProjectMutations) return;
  hideOpenModal();
  hideModal();
  autoProjectFolder = true;
  $("npTitle").value = "";
  $("npAuthor").value = "";
  $("npParentDir").value = defaultParentDir;
  $("npFolderName").value = "";
  $("npStyle").value = "classic";
  $("newProjectModal").classList.remove("hidden");
  $("npTitle").focus();
}

async function runProjectTransition(actionFn) {
  if (isProjectSwitching || isBuilding) return false;
  let waitMut = 0;
  while (activeProjectMutations > 0 && waitMut < 50) {
    await new Promise(r => setTimeout(r, 20));
    waitMut++;
  }
  if (activeProjectMutations > 0) return false;
  isProjectSwitching = true;
  updateProjectLock();
  const transitionId = ++projectTransitionId;
  const prevReadOnly = ta.readOnly;
  ta.readOnly = true;

  try {
    isFlushingForSwitch = true;
    let chOk = false;
    let noteOk = false;
    try {
      chOk = await flushSave();
      noteOk = await flushNoteSave();
      await notifyClientDirty();
    } finally {
      isFlushingForSwitch = false;
    }

    if (!chOk || !noteOk) {
      showModal(t("save_failed"), t("save_failed_change_ch"), [
        [t("btn_retry_save"), async () => { hideModal(); await runProjectTransition(actionFn); }],
        [t("btn_cancel"), hideModal],
      ]);
      return false;
    }

    const newState = await actionFn();
    if (transitionId !== projectTransitionId) return false;
    if (!newState) return false;

    chapterNavId++;
    state = newState;
    if (state.vault && state.book) {
      await afterOpenBook();
    } else {
      updateDocVisibility();
    }
    return true;
  } catch (err) {
    if (transitionId === projectTransitionId) {
      showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
    }
    return false;
  } finally {
    if (transitionId === projectTransitionId) {
      isProjectSwitching = false;
      updateProjectLock();
      if (currentFile && !isLoadingChapter) {
        ta.readOnly = false;
      } else {
        ta.readOnly = true;
      }
    }
  }
}

async function createNewProject() {
  if (isProjectSwitching || isBuilding) return;
  const title = $("npTitle").value.trim();
  const parentDir = $("npParentDir").value.trim();
  if (!title) { alert(t("enter_book_title")); return; }
  if (!parentDir) { alert(t("select_project_folder")); return; }
  const request = {
    title,
    author: $("npAuthor").value.trim(),
    parentDir,
    folder: $("npFolderName").value.trim() || slugProjectFolder(title),
    style: $("npStyle").value || "classic",
    opening: "dropcap",
    language: currentLang,
  };
  $("btnNpCreate").disabled = true;
  try {
    await runProjectTransition(async () => {
      const res = await api("/api/newproject", { method: "POST", body: JSON.stringify(request) });
      if (res.error) throw new Error(res.error);
      $("newProjectModal").classList.add("hidden");
      return res;
    });
  } finally {
    $("btnNpCreate").disabled = false;
  }
}

async function importDocx() {
  if (isProjectSwitching || isBuilding) return;
  const sel = await pickPath("files", ".docx,.scriv,.scrivx,.scrivtemplate,.vellum,.md,.markdown,.odt,.pdf", t("pick_docx_title"));
  if (!sel) return;
  const targetDir = typeof sel === "object" ? sel.dir : sel;
  const targetFiles = (typeof sel === "object" && sel.files && sel.files.length) ? sel.files : null;
  const singleFile = (typeof sel === "object" && sel.path) ? sel.path : (typeof sel === "string" ? sel : null);
  const display = targetFiles && targetFiles.length > 1
    ? `${targetDir} (${targetFiles.length} file)`
    : (singleFile || targetDir);

  showModal(t("importing_doc"), t("importing_wait", { dir: display }));
  try {
    await runProjectTransition(async () => {
      const payload = targetFiles && targetFiles.length > 0
        ? { dir: targetDir, files: targetFiles }
        : { dir: targetDir, file: singleFile || targetDir };
      const res = await api("/api/import-manuscript", {
        method: "POST", body: JSON.stringify(payload),
      });
      hideModal();
      if (res.error) throw new Error(res.error);
      return res;
    });
  } catch (e) {
    hideModal();
    showModal(t("import_failed"), String(e), [[t("modal_close"), hideModal]]);
  }
}

async function afterOpenBook() {
  clearTimeout(saveTimer);
  saveTimer = null;
  currentFile = "";
  currentTitle = "";
  currentFileVault = (state && state.vault) || "";
  fileVersion = "";
  dirty = false;
  saveRevision = 0;
  lastSavedRevision = 0;
  saveQueue = Promise.resolve();
  savePromise = null;
  customPrintDir = "";
  printConfigOutDir = "";
  ta.value = "";
  ta.readOnly = true;
  currentNoteFile = "";
  resetNoteEditor();
  await loadNotes();
  updatePrintDestinationLabel();
  resetPublicationPreview();
  await refreshStyle();
  renderBook();
  updateDocVisibility();
  loadCovers();
  initStyleMenu();
  initOpeningMenu();
  if (state.book && state.book.chapters && state.book.chapters.length) {
    await openChapter(state.book.chapters[0].file, true);
    setView("split");
  } else {
    updateDocVisibility();
  }
}

async function openVaultFolder() {
  if (isProjectSwitching || isBuilding) return;
  const sel = await pickPath("dirs", "", t("pick_vault_title"));
  if (!sel) return;
  const targetPath = typeof sel === "string" ? sel : (sel.path || sel.dir);
  const targetFiles = (typeof sel === "object" && sel.files && sel.files.length) ? sel.files : undefined;
  await runProjectTransition(async () => {
    const res = await api("/api/openat", {
      method: "POST", body: JSON.stringify({ path: targetPath, files: targetFiles }),
    });
    if (res.error) throw new Error(res.error);
    return res;
  });
}

async function importArchive() {
  if (isProjectSwitching || isBuilding) return;
  const sel = await pickPath("files", ".docx,.scriv,.scrivx,.scrivtemplate,.vellum,.md,.markdown,.odt,.pdf", t("pick_docx_title"));
  if (!sel) return;
  const targetDir = typeof sel === "object" ? sel.dir : sel;
  const targetFiles = (typeof sel === "object" && sel.files && sel.files.length) ? sel.files : null;
  const singleFile = (typeof sel === "object" && sel.path) ? sel.path : (typeof sel === "string" ? sel : null);
  const display = targetFiles && targetFiles.length > 1
    ? `${targetDir} (${targetFiles.length} file)`
    : (singleFile || targetDir);

  showModal(t("importing_book"), t("importing_book_wait", { dir: display }));
  try {
    await runProjectTransition(async () => {
      const payload = targetFiles && targetFiles.length > 0
        ? { dir: targetDir, files: targetFiles }
        : { dir: targetDir, file: singleFile || targetDir };
      const res = await api("/api/import-manuscript", {
        method: "POST", body: JSON.stringify(payload),
      });
      hideModal();
      if (res.error) throw new Error(res.error);
      return res;
    });
  } catch (e) {
    hideModal();
    showModal(t("import_failed"), String(e), [[t("modal_close"), hideModal]]);
  }
}

function newChapter() {
  if (isProjectSwitching || isBuilding || !state.book) return;
  $("newChapterType").value = "chapter";
  $("newChapterTitle").value = "";
  if ($("newChapterSummary")) $("newChapterSummary").value = "";
  if ($("newChapterPosition")) $("newChapterPosition").value = "after-current";
  $("newChapterModal").classList.remove("hidden");
  $("newChapterTitle").focus();
}

function hideNewChapterModal() {
  $("newChapterModal").classList.add("hidden");
}

// Explicitly deleting a chapter (or removing its missing-file entry) discards
// that chapter's local draft state: invalidate queued/in-flight saves, clear the
// pending autosave timer and reset dirty/revisions so no orphan draft can block
// later navigation, saving or closing the native window.
function resetChapterDraftState() {
  chapterSaveGeneration++;
  clearTimeout(saveTimer);
  saveTimer = null;
  savePromise = null;
  dirty = false;
  saveRevision = 0;
  lastSavedRevision = 0;
  chapterConflictPending = null;
  fileVersion = "";
  notifyClientDirty();
}

async function deleteChapter(c) {
  if (isProjectSwitching || isBuilding) return;
  if (!confirm(t("confirm_delete_chapter", { title: c.title }))) return;
  const deletedFile = c.file;
  if (currentFile === deletedFile) {
    clearTimeout(saveTimer);
    saveTimer = null;
  }
  try {
    const res = await api("/api/deletechapter", {
      method: "POST", body: JSON.stringify({ file: deletedFile }),
    });
    // The user may have opened and edited another chapter while the delete
    // request was in flight: only reset draft state if the deleted chapter is
    // still the one open in the editor.
    const stillOnDeleted = currentFile === deletedFile;
    if (stillOnDeleted) {
      resetChapterDraftState();
      currentFile = "";
      currentTitle = "";
    }
    state.book = res.book;
    if (stillOnDeleted) {
      renderBook();
      updateDocVisibility();
      if (state.book.chapters.length) {
        await openChapter(state.book.chapters[0].file);
        // Re-check after the await: a later user navigation must be preserved.
        if (currentFile !== deletedFile && currentFile !== "") {
          // keep the newer chapter and its draft untouched
        }
      }
    } else {
      renderBook();
    }
  } catch (e) {
    if (currentFile === deletedFile && dirty) queueSave();
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

async function removeMissingChapterEntry(c) {
  if (isProjectSwitching || isBuilding) return;
  const deletedFile = c.file;
  if (currentFile === deletedFile) {
    clearTimeout(saveTimer);
    saveTimer = null;
  }
  try {
    const res = await api("/api/forget-chapter", {
      method: "POST", body: JSON.stringify({ file: deletedFile }),
    });
    if (res && res.book) {
      const stillOnDeleted = currentFile === deletedFile;
      if (stillOnDeleted) {
        resetChapterDraftState();
        currentFile = "";
        currentTitle = "";
      }
      state.book = res.book;
      renderBook();
      if (stillOnDeleted) updateDocVisibility();
      if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") renderCorkboard();
    }
  } catch (e) {
    if (currentFile === deletedFile && dirty) queueSave();
    showModal("Impossibile rimuovere la voce", String(e.message || e), [["Chiudi", hideModal]]);
  }
}

async function forgetMissingChapter(c) {
  if (isProjectSwitching || isBuilding) return;
  const hasOpenText = currentFile === c.file && ta && String(ta.value || "").trim() !== "";
  if (hasOpenText) {
    const snapshot = {
      file: c.file,
      vault: (typeof currentFileVault !== "undefined" && currentFileVault) || (state && state.vault) || "",
      content: ta.value,
    };
    showModal(
      "File mancante",
      `Il file "${c.file}" non è più nella cartella. Il testo di questo capitolo è aperto nell'editor:` +
        ` rimuovendo la voce senza salvarlo come copia si perde l'unica copia del testo.`,
      [
        [t("chapter_conflict_copy"), async () => { await saveChapterConflictCopy(snapshot); }],
        ["Rimuovi la voce", async () => { await removeMissingChapterEntry(c); }, "danger"],
        [t("btn_cancel"), hideModal],
      ],
    );
    return;
  }
  await removeMissingChapterEntry(c);
}

async function kindleBuild() {
  if (!state.book) return;
  const dir = await chooseDir("Cartella dove salvare l'EPUB");
  if (!dir) return;
  runBuild("kindle", { outdir: dir });
}

