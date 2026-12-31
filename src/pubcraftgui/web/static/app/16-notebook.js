/* ----------------------------------------------------------------- notebook */

let notesData = [];
let currentNoteFile = "";
let currentNoteVault = "";
let currentNoteVersion = "";
let noteNavId = 0;
let noteRevision = 0;
let lastSavedNoteRevision = 0;
let noteDirty = false;
let noteSaveTimer = null;
let noteSavePromise = null;
let noteSaveQueue = Promise.resolve();
let isSavingNote = false;
let isLoadingNote = false;
// Generazione dei salvataggi nota: la cancellazione la incrementa, cosi' un
// salvataggio in coda o in volo per la nota eliminata viene scartato (non
// inviato se ancora in coda, risposta ignorata se gia' in volo) e non puo'
// riportare la nota come corrente ne' ricrearla.
let noteSaveGeneration = 0;

function setNoteInputsEditable(editable) {
  const titleInp = $("noteTitleInput");
  const contentInp = $("noteContentInput");
  if (titleInp) {
    titleInp.readOnly = !editable;
    titleInp.classList.toggle("note-input-locked", !editable);
  }
  if (contentInp) {
    contentInp.readOnly = !editable;
    contentInp.classList.toggle("note-input-locked", !editable);
  }
}

function setNotebookOpen(open) {
  if (!$("notebookSection")) return;
  $("notebookSection").classList.toggle("collapsed", !open);
  if ($("notebookBody")) $("notebookBody").classList.toggle("hidden", !open);
  if ($("notebookArrow")) $("notebookArrow").textContent = open ? "▾" : "▸";
  try { localStorage.setItem("pubcraft.notebookOpen", open ? "1" : "0"); } catch {}
}

async function loadNotes() {
  if (!state || !state.vault) {
    notesData = [];
    renderNotesList();
    renderNoteTabs();
    return;
  }
  try {
    const res = await api("/api/notes");
    notesData = res.notes || [];
    renderNotesList();
    renderNoteTabs();
    if (currentNoteFile) {
      const exists = notesData.some(n => n.file === currentNoteFile);
      if (!exists && notesData.length > 0) {
        openNote(notesData[0].file);
      } else if (!exists) {
        currentNoteFile = "";
        resetNoteEditor();
      }
    }
  } catch (err) {
    console.error("loadNotes error:", err);
  }
}

function renderNotesList() {
  const list = $("noteList");
  const badge = $("noteBadge");
  if (badge) {
    badge.textContent = String(notesData.length);
    badge.classList.toggle("hidden", notesData.length === 0);
  }
  if (!list) return;
  list.innerHTML = "";
  if (notesData.length === 0) {
    const emptyLi = document.createElement("li");
    emptyLi.className = "note-item-empty";
    emptyLi.textContent = t("note_empty");
    list.appendChild(emptyLi);
    return;
  }
  notesData.forEach(n => {
    const li = document.createElement("li");
    li.className = "note-item" + (n.file === currentNoteFile ? " active" : "");
    li.dataset.file = n.file;

    const icon = document.createElement("span");
    icon.className = "note-icon";
    icon.textContent = "📝";

    const title = document.createElement("span");
    title.className = "note-title";
    title.textContent = n.title || t("note_untitled");
    title.title = n.title || "";

    li.append(icon, title);
    li.addEventListener("click", () => {
      openNotebookDrawer(n.file);
    });
    list.appendChild(li);
  });
}

function renderNoteTabs() {
  const container = $("drawerNoteTabs");
  if (!container) return;
  container.innerHTML = "";
  if (notesData.length === 0) return;
  notesData.forEach(n => {
    const tab = document.createElement("button");
    tab.type = "button";
    tab.className = "note-tab" + (n.file === currentNoteFile ? " active" : "");
    tab.textContent = n.title || t("note_untitled");
    tab.title = n.title || "";
    tab.addEventListener("click", () => {
      if (currentNoteFile !== n.file) {
        if (noteSaveTimer) saveCurrentNote();
        openNote(n.file);
      }
    });
    container.appendChild(tab);
  });
}

function setNoteStatus(msg, isError = false) {
  const el = $("noteSaveStatus");
  if (!el) return;
  el.textContent = msg;
  el.style.color = isError ? "#a03028" : "var(--muted)";
}

function resetNoteEditor() {
  // Dropping the note editor (delete or explicit close/switch) must also drop
  // its pending autosave queue, dirty flag and revision counters; otherwise a
  // deleted/abandoned note leaves an orphan draft that blocks the native close.
  noteSaveGeneration++;
  noteNavId++;
  clearTimeout(noteSaveTimer);
  noteSaveTimer = null;
  noteSavePromise = null;
  isSavingNote = false;
  isLoadingNote = false;
  noteDirty = false;
  noteRevision = 0;
  lastSavedNoteRevision = 0;
  currentNoteVersion = "";
  if ($("noteTitleInput")) $("noteTitleInput").value = "";
  if ($("noteContentInput")) $("noteContentInput").value = "";
  setNoteInputsEditable(true);
  setNoteStatus("");
  notifyClientDirty();
}

function toggleNotebookDrawer() {
  const drawer = $("notebookDrawer");
  if (!drawer) return;
  const isHidden = drawer.classList.contains("hidden");
  if (isHidden) {
    openNotebookDrawer();
  } else {
    closeNotebookDrawer();
  }
}

function openNotebookDrawer(noteFileToSelect) {
  const drawer = $("notebookDrawer");
  if (!drawer) return;
  drawer.classList.remove("hidden");
  $("btnToggleNotebook")?.classList.add("active");
  if (noteFileToSelect) {
    openNote(noteFileToSelect);
  } else if (!currentNoteFile && notesData.length > 0) {
    openNote(notesData[0].file);
  } else if (!currentNoteFile) {
    resetNoteEditor();
  }
}

function closeNotebookDrawer() {
  const drawer = $("notebookDrawer");
  if (!drawer) return;
  drawer.classList.add("hidden");
  $("btnToggleNotebook")?.classList.remove("active");
  if (noteDirty || noteSaveTimer) {
    saveCurrentNote();
  }
}

async function openNote(file) {
  if (isLoadingNote) return false;
  if (noteDirty || noteSaveTimer || noteRevision > lastSavedNoteRevision) {
    const ok = await flushNoteSave();
    if (!ok) {
      setNoteStatus(t("save_error"), true);
      return false;
    }
  }
  const myNavId = ++noteNavId;
  const myVault = (state && state.vault) || "";
  isLoadingNote = true;
  setNoteInputsEditable(false);
  setNoteStatus(t("note_loading"));
  try {
    const res = await api("/api/note?file=" + encodeURIComponent(file));
    if (myNavId !== noteNavId || !state || state.vault !== myVault) {
      return false;
    }
    currentNoteFile = file;
    currentNoteVault = myVault;
    currentNoteVersion = res.version || "";
    if ($("noteTitleInput")) $("noteTitleInput").value = res.title || "";
    if ($("noteContentInput")) $("noteContentInput").value = res.content || "";
    noteDirty = false;
    noteRevision++;
    lastSavedNoteRevision = noteRevision;
    notifyClientDirty();
    setNoteStatus("");
    renderNotesList();
    renderNoteTabs();
    return true;
  } catch (err) {
    if (myNavId === noteNavId) {
      setNoteStatus(t("load_error"), true);
    }
    return false;
  } finally {
    if (myNavId === noteNavId) {
      isLoadingNote = false;
      setNoteInputsEditable(true);
    }
  }
}

async function newNote() {
  if (noteDirty || noteSaveTimer || noteRevision > lastSavedNoteRevision) {
    const ok = await flushNoteSave();
    if (!ok) {
      setNoteStatus(t("save_error"), true);
      showModal(t("save_failed"), t("save_failed_change_ch"), [
        [t("btn_retry_save"), async () => { hideModal(); await newNote(); }],
        [t("btn_cancel"), hideModal],
      ]);
      return;
    }
  }
  const defaultTitle = t("note_untitled");
  try {
    const res = await api("/api/note", {
      method: "POST",
      body: JSON.stringify({
        file: "",
        title: defaultTitle,
        content: "",
      }),
    });
    if (res.ok && res.file) {
      currentNoteFile = res.file;
      currentNoteVault = (state && state.vault) || "";
      currentNoteVersion = res.version || "";
      noteDirty = false;
      noteRevision++;
      lastSavedNoteRevision = noteRevision;
      await notifyClientDirty();
      await loadNotes();
      openNotebookDrawer(res.file);
      if ($("noteTitleInput")) {
        $("noteTitleInput").value = res.title;
        $("noteTitleInput").focus();
        $("noteTitleInput").select();
      }
      if ($("noteContentInput")) {
        $("noteContentInput").value = "";
      }
    }
  } catch (err) {
    showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
  }
}

function queueSaveCurrentNote() {
  if (isLoadingNote) return;
  noteRevision++;
  noteDirty = true;
  notifyClientDirty();
  setNoteStatus(t("note_unsaved"));
  clearTimeout(noteSaveTimer);
  noteSaveTimer = setTimeout(saveCurrentNote, 600);
}

function handleNoteConflict(title, content) {
  showModal(
    "Conflitto di modifica",
    "Questa nota è stata modificata da un'altra sessione o all'esterno. La tua bozza attuale è preservata. Scegli come procedere:",
    [
      ["Salva come copia", async () => {
        hideModal();
        await saveNoteAsCopy(title, content);
      }],
      ["Sovrascrivi", async () => {
        hideModal();
        await saveCurrentNote({ force: true });
      }],
      ["Annulla", hideModal]
    ]
  );
}

async function saveNoteAsCopy(title, content) {
  clearTimeout(noteSaveTimer);
  noteSaveTimer = null;
  const copyRev = noteRevision;
  setNoteStatus(t("save_saving"));
  try {
    const copyTitle = title + " (Copia)";
    const res = await api("/api/note", {
      method: "POST",
      body: JSON.stringify({
        file: "",
        title: copyTitle,
        content: content,
      }),
    });
    if (res && res.ok && res.file) {
      currentNoteFile = res.file;
      currentNoteVault = (state && state.vault) || "";
      currentNoteVersion = res.version || "";
      if ($("noteTitleInput")) $("noteTitleInput").value = copyTitle;

      if (noteRevision <= copyRev) {
        lastSavedNoteRevision = copyRev;
        noteDirty = false;
        await notifyClientDirty();
        setNoteStatus(t("save_saved"));
        setTimeout(() => {
          if (!noteSaveTimer && !isSavingNote && !noteDirty) setNoteStatus("");
        }, 1500);
      } else {
        lastSavedNoteRevision = copyRev;
        noteDirty = true;
        await notifyClientDirty();
        setNoteStatus(t("note_unsaved"));
        queueSaveCurrentNote();
      }
      await loadNotes();
    }
  } catch (err) {
    showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
  }
}

async function saveCurrentNote(opts = {}) {
  clearTimeout(noteSaveTimer);
  noteSaveTimer = null;
  if (isLoadingNote) return Promise.resolve(false);
  if (!currentNoteFile && !$("noteTitleInput")?.value?.trim() && !$("noteContentInput")?.value?.trim()) {
    noteDirty = false;
    notifyClientDirty();
    return Promise.resolve(true);
  }
  const force = Boolean(opts && opts.force);
  if (!force && !noteDirty && noteRevision <= lastSavedNoteRevision) {
    return Promise.resolve(true);
  }
  const myNoteSaveGen = noteSaveGeneration;

  const task = noteSaveQueue.then(async () => {
    // La nota e' stata eliminata mentre questo salvataggio era in coda:
    // non inviarlo (il server rifiuterebbe comunque un update versionato
    // di un file inesistente, ma evitiamo la richiesta del tutto).
    if (myNoteSaveGen !== noteSaveGeneration) return false;
    if (isLoadingNote) return false;
    if (!force && !noteDirty && noteRevision <= lastSavedNoteRevision) {
      return true;
    }
    clearTimeout(noteSaveTimer);
    noteSaveTimer = null;

    const targetFile = currentNoteFile;
    const targetVault = (state && state.vault) || "";
    const targetRev = noteRevision;
    const targetBaseVersion = currentNoteVersion;
    const title = $("noteTitleInput")?.value?.trim() || t("note_untitled");
    const content = $("noteContentInput")?.value || "";

    setNoteStatus(t("save_saving"));
    isSavingNote = true;
    try {
      const res = await api("/api/note", {
        method: "POST",
        body: JSON.stringify({
          file: targetFile,
          title: title,
          content: content,
          base_version: targetBaseVersion,
          force: force,
        }),
      });
      // Risposta arrivata dopo la cancellazione della nota: ignorarla,
      // non riportare la nota eliminata come corrente.
      if (myNoteSaveGen !== noteSaveGeneration) return false;
      if (!state || state.vault !== targetVault) {
        throw new Error("Progetto cambiato durante il salvataggio della nota");
      }
      if (res && res.ok) {
        if (targetFile === currentNoteFile || !currentNoteFile) {
          currentNoteFile = res.file;
          currentNoteVault = targetVault;
          currentNoteVersion = res.version || "";
          if (targetRev > lastSavedNoteRevision) {
            lastSavedNoteRevision = targetRev;
          }
          const idx = notesData.findIndex(n => n.file === currentNoteFile);
          if (idx >= 0) {
            notesData[idx].title = res.title;
            notesData[idx].preview = truncPoints(content.replace(/\n/g, " "), 80);
          }
          renderNotesList();
          renderNoteTabs();

          if (noteRevision <= lastSavedNoteRevision) {
            noteDirty = false;
            isSavingNote = false;
            if (noteSavePromise === task) noteSavePromise = null;
            await notifyClientDirty();
            setNoteStatus(t("save_saved"));
            setTimeout(() => {
              if (!noteSaveTimer && !isSavingNote && !noteDirty) setNoteStatus("");
            }, 1500);
          } else {
            noteDirty = true;
            await notifyClientDirty();
            setNoteStatus(t("note_unsaved"));
            queueSaveCurrentNote();
          }
        }
        return true;
      }
      throw new Error(res.error || "Errore salvataggio nota");
    } catch (err) {
      if (myNoteSaveGen !== noteSaveGeneration) return false; // nota eliminata nel frattempo: nessun dialogo
      if (err && (err.status === 409 || err.code === "NOTE_CONFLICT" || String(err).includes("409") || String(err).includes("NOTE_CONFLICT") || String(err.message).includes("modificata da un'altra scheda"))) {
        setNoteStatus(t("conflict_detected") || "Conflitto rilevato", true);
        handleNoteConflict(title, content);
      } else {
        setNoteStatus(t("save_error"), true);
      }
      return false;
    } finally {
      isSavingNote = false;
      if (noteSavePromise === task) noteSavePromise = null;
    }
  });

  noteSaveQueue = task.catch(() => {});
  noteSavePromise = task;
  return task;
}

async function flushNoteSave() {
  clearTimeout(noteSaveTimer);
  noteSaveTimer = null;
  if (noteSavePromise) {
    const pending = noteSavePromise;
    const ok = await pending;
    if (noteSavePromise === pending) noteSavePromise = null;
    if (!ok && !noteDirty) return false;
  }
  while (noteDirty || (currentNoteFile && noteRevision > lastSavedNoteRevision)) {
    const ok = await saveCurrentNote();
    if (!ok) return false;
  }
  return !noteDirty && (noteRevision <= lastSavedNoteRevision);
}

async function deleteCurrentNote() {
  if (!currentNoteFile) return;
  const fileToDelete = currentNoteFile;
  const noteTitle = $("noteTitleInput")?.value?.trim() || fileToDelete;
  showModal(
    t("note_del_title"),
    t("note_del_confirm", { title: noteTitle }),
    [
      [t("btn_cancel"), hideModal],
      [t("btn_delete"), async () => {
        hideModal();
        clearTimeout(noteSaveTimer);
        noteSaveTimer = null;
        // Invalida l'autosave in coda/in volo per questa nota PRIMA della
        // cancellazione: le risposte tardive vengono scartate (vedi
        // saveCurrentNote) e il server rifiuta gli update versionati di
        // file inesistenti, quindi la nota non puo' ricomparire. Non
        // attendiamo il salvataggio in volo: potrebbe essere tenuto in
        // sospeso a lungo e bloccherebbe la cancellazione.
        noteSaveGeneration++;
        try {
          await api("/api/delnote", {
            method: "POST",
            body: JSON.stringify({ file: fileToDelete }),
          });
          if (currentNoteFile === fileToDelete) {
            currentNoteFile = "";
            resetNoteEditor();
          }
          await loadNotes();
          if (notesData.length > 0) {
            openNote(notesData[0].file);
          } else {
            closeNotebookDrawer();
          }
        } catch (err) {
          if (currentNoteFile === fileToDelete && noteDirty) queueSaveCurrentNote();
          showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
        }
      }],
    ]
  );
}

function insertNoteInChapter() {
  if (!currentFile || !ta) {
    showModal(t("modal_error"), t("save_failed_change_ch"), [[t("modal_close"), hideModal]]);
    return;
  }
  const noteContent = $("noteContentInput")?.value?.trim();
  if (!noteContent) return;

  const start = typeof ta.selectionStart === "number" ? ta.selectionStart : ta.value.length;
  const end = typeof ta.selectionEnd === "number" ? ta.selectionEnd : start;
  const val = ta.value;

  const before = val.substring(0, start);
  const after = val.substring(end);

  const prefix = (before.length > 0 && !before.endsWith("\n\n")) ? (before.endsWith("\n") ? "\n" : "\n\n") : "";
  const suffix = (after.length > 0 && !after.startsWith("\n\n")) ? (after.startsWith("\n") ? "\n" : "\n\n") : "";

  const insertion = prefix + noteContent + suffix;
  ta.value = before + insertion + after;
  ta.selectionStart = ta.selectionEnd = before.length + insertion.length;
  ta.focus();

  queueSave();
  updateWordCount();
  renderPreview();

  setNoteStatus(t("note_inserted"));
  setTimeout(() => {
    if (!noteSaveTimer && !isSavingNote) setNoteStatus("");
  }, 2000);
}

async function convertNoteToChapter() {
  if (!currentNoteFile) return;
  if (noteDirty || noteSaveTimer || noteRevision > lastSavedNoteRevision) {
    const ok = await flushNoteSave();
    if (!ok) {
      setNoteStatus(t("save_error"), true);
      return;
    }
  }
  showModal(
    t("note_convert"),
    t("note_convert_confirm"),
    [
      [t("btn_cancel"), hideModal],
      [t("note_convert"), async () => {
        hideModal();
        try {
          const res = await api("/api/note-to-chapter", {
            method: "POST",
            body: JSON.stringify({ file: currentNoteFile, keepNote: false }),
          });
          if (res.ok && res.book) {
            state.book = res.book;
            renderBook();
            currentNoteFile = "";
            resetNoteEditor();
            await loadNotes();
            closeNotebookDrawer();
            if (res.chapterFile) {
              await openChapter(res.chapterFile, true);
            }
          }
        } catch (err) {
          showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
        }
      }],
    ]
  );
}

function initNotebook() {
  $("notebookHead")?.addEventListener("click", () => {
    setNotebookOpen($("notebookSection")?.classList.contains("collapsed"));
  });
  try {
    setNotebookOpen(localStorage.getItem("pubcraft.notebookOpen") === "1");
  } catch {}

  $("btnAddNote")?.addEventListener("click", () => {
    openNotebookDrawer();
    newNote();
  });
  $("btnToggleNotebook")?.addEventListener("click", toggleNotebookDrawer);
  $("btnDrawerNewNote")?.addEventListener("click", newNote);
  $("btnDrawerClose")?.addEventListener("click", closeNotebookDrawer);

  $("noteTitleInput")?.addEventListener("input", queueSaveCurrentNote);
  $("noteContentInput")?.addEventListener("input", queueSaveCurrentNote);
  $("btnDeleteNote")?.addEventListener("click", deleteCurrentNote);
  $("btnInsertNoteToChapter")?.addEventListener("click", insertNoteInChapter);
  $("btnConvertNoteToChapter")?.addEventListener("click", convertNoteToChapter);

  $("notebookDrawer")?.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      closeNotebookDrawer();
    }
  });
}

