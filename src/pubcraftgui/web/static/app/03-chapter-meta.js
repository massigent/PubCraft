function extractChapterSummary(text) {
  if (!text) return "";
  const fmMatch = text.match(/^\uFEFF?---\r?\n([\s\S]*?)\r?\n---/);
  if (!fmMatch) return "";
  const lines = fmMatch[1].split(/\r?\n/);
  for (const line of lines) {
    const m = line.match(/^(?:summary|synopsis):\s*(.*)$/i);
    if (m) {
      return unquoteYamlScalar(m[1].trim());
    }
  }
  return "";
}

function setChapterSummaryInEditor(newSummary) {
  if (!ta) return;
  const text = ta.value || "";
  newSummary = newSummary.trim();
  const fmMatch = text.match(/^\uFEFF?---\r?\n([\s\S]*?)\r?\n---/);
  let newText = "";
  if (fmMatch) {
    let fmLines = fmMatch[1].split(/\r?\n/);
    let found = false;
    fmLines = fmLines.map((line) => {
      if (/^(?:summary|synopsis):/i.test(line.trim())) {
        found = true;
        return newSummary ? `summary: ${JSON.stringify(newSummary)}` : null;
      }
      return line;
    }).filter((line) => line !== null);

    if (!found && newSummary) {
      fmLines.push(`summary: ${JSON.stringify(newSummary)}`);
    }
    const rest = text.slice(fmMatch[0].length);
    newText = `---\n${fmLines.join("\n")}\n---${rest}`;
  } else {
    if (newSummary) {
      newText = `---\nsummary: ${JSON.stringify(newSummary)}\n---\n\n${text}`;
    } else {
      newText = text;
    }
  }
  if (newText !== text) {
    ta.value = newText;
    ta.dispatchEvent(new Event("input", { bubbles: true }));
  }
}

function setChapterTitleInEditor(newTitle) {
  if (!ta) return;
  const text = ta.value || "";
  newTitle = (newTitle || "").trim();
  const fmMatch = text.match(/^\uFEFF?---\r?\n([\s\S]*?)\r?\n---/);
  let newText = "";
  if (fmMatch) {
    let fmLines = fmMatch[1].split(/\r?\n/);
    let found = false;
    fmLines = fmLines.map((line) => {
      if (/^title:/i.test(line.trim())) {
        found = true;
        return newTitle ? `title: ${JSON.stringify(newTitle)}` : null;
      }
      return line;
    }).filter((line) => line !== null);

    if (!found && newTitle) {
      fmLines.push(`title: ${JSON.stringify(newTitle)}`);
    }
    const rest = text.slice(fmMatch[0].length);
    newText = `---\n${fmLines.join("\n")}\n---${rest}`;
  } else {
    if (/^#\s+.*/m.test(text)) {
      newText = text.replace(/^#\s+.*$/m, `# ${newTitle}`);
    } else if (newTitle) {
      newText = `---\ntitle: ${JSON.stringify(newTitle)}\n---\n\n${text}`;
    } else {
      newText = text;
    }
  }
  if (newText !== text) {
    ta.value = newText;
    ta.dispatchEvent(new Event("input", { bubbles: true }));
  }
}

function updateSelectionWordCount() {
  if (!$("sbChapterWordsVal")) return;
  const curCh = state?.book?.chapters?.find((x) => x.file === currentFile);
  const chWords = curCh ? (curCh.words || 0) : 0;
  if (!ta) {
    $("sbChapterWordsVal").textContent = chWords.toLocaleString(currentLang);
    return;
  }
  const start = ta.selectionStart;
  const end = ta.selectionEnd;
  if (start !== undefined && end !== undefined && end > start) {
    const selText = ta.value.substring(start, end).trim();
    const selCount = (selText.match(/\S+/g) || []).length;
    if (selCount > 0) {
      const selLabel = currentLang === "it" ? "selezionate" : "selected";
      $("sbChapterWordsVal").textContent = `${chWords.toLocaleString(currentLang)} (${selCount.toLocaleString(currentLang)} ${selLabel})`;
      return;
    }
  }
  $("sbChapterWordsVal").textContent = chWords.toLocaleString(currentLang);
}

let sessionInitialWords = null;
let sessionInitialVault = null;

function totalBookWords(b) {
  if (!b || !b.chapters) return 0;
  return b.chapters.reduce((sum, ch) => sum + (ch.words || 0), 0);
}

function updateBookStats() {
  const b = state.book;
  if (!b || !b.chapters) {
    if ($("bookStats")) $("bookStats").style.display = "none";
    if ($("statusbar")) $("statusbar").classList.add("hidden");
    return;
  }
  if ($("bookStats")) $("bookStats").style.display = "flex";
  if ($("statusbar")) $("statusbar").classList.remove("hidden");

  const vault = (state && state.vault) || "";
  const total = totalBookWords(b);

  if (sessionInitialVault !== vault) {
    sessionInitialVault = vault;
    const stored = sessionStorage.getItem("pubcraft_sw_" + vault);
    if (stored !== null && !isNaN(parseInt(stored, 10))) {
      sessionInitialWords = parseInt(stored, 10);
    } else {
      sessionInitialWords = total;
      try { sessionStorage.setItem("pubcraft_sw_" + vault, String(total)); } catch (_) {}
    }
  }

  const diff = total - (sessionInitialWords !== null ? sessionInitialWords : total);

  if ($("totalWordCount")) {
    $("totalWordCount").textContent = `${total.toLocaleString(currentLang)} ${t("words_short") || "parole"}`;
  }
  if ($("sessionWordCount")) {
    const sign = diff > 0 ? "+" : "";
    const suffix = t("session_today_short") || "oggi";
    $("sessionWordCount").textContent = `${sign}${diff.toLocaleString(currentLang)} ${suffix}`;
    $("sessionWordCount").title = t("session_words_tooltip") || "Parole scritte in questa sessione di lavoro";
  }

  // Nuova Status Bar inferiore
  if ($("sbTotalWordsVal")) {
    $("sbTotalWordsVal").textContent = total.toLocaleString(currentLang);
  }
  if ($("sbSessionWordsVal")) {
    if (diff < 0) {
      const revLabel = currentLang === "it" ? "revisione" : "revision";
      $("sbSessionWordsVal").textContent = `−${Math.abs(diff).toLocaleString(currentLang)} ${revLabel}`;
    } else {
      const sign = diff > 0 ? "+" : "";
      $("sbSessionWordsVal").textContent = `${sign}${diff.toLocaleString(currentLang)}`;
    }
  }
  if ($("sbReadingTimeVal")) {
    const min = Math.max(1, Math.round(total / 250));
    const bookLabel = currentLang === "it" ? "libro" : "book";
    $("sbReadingTimeVal").textContent = `~${min} min ${bookLabel}`;
  }
  updateSelectionWordCount();
}

function updateActiveChapterSidebarItem(ch) {
  if (!ch) return;
  const li = [...chapterList.children].find((el) => el.dataset.file === ch.file);
  if (!li) return;
  const tEl = li.querySelector(".t");
  if (tEl) {
    let dot = tEl.querySelector(".chapter-status-dot");
    if (ch.status) {
      if (!dot) {
        dot = document.createElement("span");
        tEl.insertBefore(dot, tEl.firstChild);
      }
      dot.className = `chapter-status-dot status-dot-${ch.status.toLowerCase()}`;
      dot.title = `Stato: ${ch.status}`;
    } else if (dot) {
      dot.remove();
    }
  }
  const wcEl = li.querySelector(".ch-wc");
  if (wcEl) {
    const w = typeof ch.words === "number" ? ch.words : 0;
    wcEl.textContent = `${w.toLocaleString(currentLang)} ${t("words_short") || "parole"}`;
  }
  let sumEl = li.querySelector(".ch-sum");
  if (ch.summary) {
    if (!sumEl) {
      const meta = li.querySelector(".ch-meta");
      if (meta) {
        sumEl = document.createElement("span");
        sumEl.className = "ch-sum";
        meta.appendChild(sumEl);
      }
    }
    if (sumEl) {
      sumEl.textContent = ch.summary;
      sumEl.title = ch.summary;
    }
  } else if (sumEl) {
    sumEl.remove();
  }
}

function updateSynopsisButton(summary) {
  const btn = $("btnEditSynopsis");
  const badge = $("synopsisBadge");
  if (!btn || !badge) return;
  if (summary) {
    btn.classList.add("has-synopsis");
    badge.textContent = truncPoints(summary, 22);
    btn.title = summary;
  } else {
    btn.classList.remove("has-synopsis");
    badge.textContent = t("synopsis_badge_label") || "Sinossi";
    btn.title = t("synopsis_tooltip") || "Sinossi / promemoria del capitolo";
  }
}

let targetSynopsisChapterFile = null;
let synopsisOriginalValue = "";
let synopsisSaving = false;

// The synopsis is saved trimmed. Compare and store normalized values on both
// sides, otherwise a trailing space/newline saved successfully would still look
// dirty and keep the modal (and native close) blocked.
function normalizeSynopsisValue(value) {
  return value === null || value === undefined ? "" : String(value).trim();
}

function hasUnsavedSynopsis() {
  const input = $("synopsisInput");
  return !!targetSynopsisChapterFile && !!input &&
    normalizeSynopsisValue(input.value) !== normalizeSynopsisValue(synopsisOriginalValue);
}

function openSynopsisModal(targetFile) {
  if (synopsisSaving) return;
  targetSynopsisChapterFile = (typeof targetFile === "string" && targetFile) ? targetFile : currentFile;
  if (!targetSynopsisChapterFile) return;

  let currentSummary = "";
  if (targetSynopsisChapterFile === currentFile && typeof ta !== "undefined" && ta) {
    currentSummary = extractChapterSummary(ta.value);
  } else if (state?.book?.chapters) {
    const ch = state.book.chapters.find((x) => x.file === targetSynopsisChapterFile);
    if (ch) currentSummary = ch.summary || "";
  }
  synopsisOriginalValue = normalizeSynopsisValue(currentSummary);
  if ($("synopsisInput")) $("synopsisInput").value = currentSummary;
  if ($("synopsisModal")) $("synopsisModal").classList.remove("hidden");
  if ($("synopsisInput")) $("synopsisInput").focus();
}

function hideSynopsisModal() {
  if (synopsisSaving) return;
  if ($("synopsisModal")) $("synopsisModal").classList.add("hidden");
  targetSynopsisChapterFile = null;
}

async function saveSynopsisFromModal() {
  if (synopsisSaving || !targetSynopsisChapterFile) return false;
  const newSummary = $("synopsisInput") ? $("synopsisInput").value.trim() : "";
  const fileToSave = targetSynopsisChapterFile;
  const originVault = (state && state.vault) || "";

  if (fileToSave === currentFile && typeof ta !== "undefined" && ta) {
    synopsisSaving = true;
    try {
      setChapterSummaryInEditor(newSummary);
      synopsisOriginalValue = newSummary;
    } catch (err) {
      console.error("Errore salvataggio sinossi:", err);
      showModal(t("modal_error"), String(err && err.message ? err.message : err), [[t("modal_close"), hideModal]]);
      return false;
    } finally {
      synopsisSaving = false;
    }
    if (hasUnsavedSynopsis()) return true;
  } else {
    if (!fileToSave || !state?.book?.chapters) return false;
    const ch = state.book.chapters.find((x) => x.file === fileToSave);
    if (!ch) return false;
    synopsisSaving = true;
    try {
      const res = await api("/api/chapter?file=" + encodeURIComponent(fileToSave));
      if (!res || res.content === undefined) throw new Error("Impossibile leggere il capitolo");
      if (((state && state.vault) || "") !== originVault) throw new Error("Il progetto è cambiato durante il salvataggio");
      let updated = "";
      const fmMatch = res.content.match(/^\uFEFF?---\r?\n([\s\S]*?)\r?\n---(\r?\n[\s\S]*)$/);
      if (fmMatch) {
        let fm = fmMatch[1];
        const body = fmMatch[2];
        if (/^(?:summary|synopsis):/mi.test(fm)) {
          fm = fm.replace(/^(?:summary|synopsis):.*$/mi, newSummary ? `summary: ${JSON.stringify(newSummary)}` : "");
        } else if (newSummary) {
          fm = `${fm.trim()}\nsummary: ${JSON.stringify(newSummary)}`;
        }
        updated = `---\n${fm.trim()}\n---${body}`;
      } else {
        updated = `---\nsummary: ${JSON.stringify(newSummary)}\n---\n\n${res.content}`;
      }
      const saved = await api("/api/save", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          file: fileToSave,
          content: updated,
          base_version: res.version,
          vault: originVault,
        }),
      });
      if (saved && (saved.error || saved.ok === false)) throw new Error(saved.error || "Salvataggio sinossi non riuscito");
      if (((state && state.vault) || "") !== originVault) throw new Error("Il progetto è cambiato durante il salvataggio");
      if (targetSynopsisChapterFile !== fileToSave) throw new Error("La sinossi è cambiata durante il salvataggio");
      ch.summary = newSummary;
      synopsisOriginalValue = newSummary;
    } catch (err) {
      console.error("Errore salvataggio sinossi:", err);
      showModal(t("modal_error"), String(err && err.message ? err.message : err), [[t("modal_close"), hideModal]]);
      // Error or conflict: keep the synopsis modal open with the draft intact.
      return false;
    } finally {
      synopsisSaving = false;
    }
    // A later edit made while saving is a new draft, not part of the save.
    if (hasUnsavedSynopsis()) return true;
  }
  hideSynopsisModal();
  renderBook();
  if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") renderCorkboard();
  return true;
}

/* ------------------------------------------------- chiusura finestra nativa
 * The native window never trusts a page-side "dirty" flag alone: before a
 * snapshot is read, input and actions are frozen in the same synchronous JS
 * turn, then every draft source is collected. Unfreezing is explicit and
 * token-scoped so a late release cannot unlock a newer close attempt. */
let imeCompositionActive = false;
let desktopCloseFrozen = false;
let desktopCloseFreezeToken = 0;
let desktopClosePrevPointerEvents = null;

function hasPendingRename() {
  try {
    if (typeof isCommittingTitle !== "undefined" && isCommittingTitle) return true;
    if (typeof isCommittingChapterTitle !== "undefined" && isCommittingChapterTitle) return true;
    const bookInput = $("topbarBookTitleInput");
    if (bookInput && !bookInput.classList.contains("hidden")) {
      const saved = (state && state.book && state.book.title) || "";
      if ((bookInput.value || "").trim() !== saved.trim()) return true;
    }
    const chapterInput = $("curNameInput");
    if (chapterInput && !chapterInput.classList.contains("hidden")) {
      const saved = (typeof currentTitle !== "undefined" && currentTitle) || "";
      if ((chapterInput.value || "").trim() !== saved.trim()) return true;
    }
  } catch (_) {
    return true;
  }
  return false;
}

function desktopModalVisible(id) {
  try {
    const modal = $(id);
    return !!modal && !!modal.classList && !modal.classList.contains("hidden");
  } catch (_) {
    return false;
  }
}

function hasDraftInModalFields(modalId, fieldIds) {
  if (!desktopModalVisible(modalId)) return false;
  for (const id of fieldIds) {
    try {
      const el = $(id);
      if (el && String(el.value ?? "").trim() !== "") return true;
    } catch (_) {
      return true;
    }
  }
  return false;
}

function hasUnsavedNewChapterDraft() {
  return hasDraftInModalFields("newChapterModal", ["newChapterSummary", "newChapterTitle"]);
}

function hasUnsavedReportDraft() {
  return hasDraftInModalFields("reportIssueModal", ["reportDesc", "reportExpected", "reportObserved"]);
}

function draftStateReasons() {
  const reasons = [];
  const add = (condition, name) => {
    try {
      if (condition) reasons.push(name);
    } catch (_) {
      reasons.push(name);
    }
  };
  add(typeof dirty !== "undefined" && dirty, "chapter-dirty");
  add(typeof saveTimer !== "undefined" && saveTimer, "chapter-timer");
  add(typeof savePromise !== "undefined" && savePromise, "chapter-saving");
  add(typeof saveRevision !== "undefined" && typeof lastSavedRevision !== "undefined" && saveRevision > lastSavedRevision, "chapter-revision");
  add(typeof chapterConflictPending !== "undefined" && chapterConflictPending, "chapter-conflict");
  add(typeof noteDirty !== "undefined" && noteDirty, "note-dirty");
  add(typeof noteSaveTimer !== "undefined" && noteSaveTimer, "note-timer");
  add(typeof noteSavePromise !== "undefined" && noteSavePromise, "note-saving");
  add(typeof isSavingNote !== "undefined" && isSavingNote, "note-saving-flag");
  add(typeof noteRevision !== "undefined" && typeof lastSavedNoteRevision !== "undefined" && noteRevision > lastSavedNoteRevision, "note-revision");
  add(typeof hasUnsavedSynopsis === "function" && hasUnsavedSynopsis(), "synopsis-dirty");
  add(typeof synopsisSaving !== "undefined" && synopsisSaving, "synopsis-saving");
  add(imeCompositionActive, "ime-composition");
  try {
    if (typeof imeCompositionActive !== "undefined" && !imeCompositionActive) {
      const active = typeof document !== "undefined" ? document.activeElement : null;
      if (active && active.isComposing) reasons.push("ime-composition");
    }
  } catch (_) {
    reasons.push("ime-composition");
  }
  add(hasPendingRename(), "rename-pending");
  add(hasUnsavedNewChapterDraft(), "new-chapter-draft");
  add(hasUnsavedReportDraft(), "report-draft");
  return reasons;
}

function hasPendingDrafts() {
  try {
    return draftStateReasons().length > 0;
  } catch (_) {
    return true;
  }
}

function desktopCloseReasons() {
  const reasons = draftStateReasons();
  const add = (condition, name) => {
    try {
      if (condition) reasons.push(name);
    } catch (_) {
      reasons.push(name);
    }
  };
  add(typeof isLoadingChapter !== "undefined" && isLoadingChapter, "chapter-loading");
  add(typeof isLoadingNote !== "undefined" && isLoadingNote, "note-loading");
  add(typeof isProjectSwitching !== "undefined" && isProjectSwitching, "project-transition");
  add(typeof isBuilding !== "undefined" && isBuilding, "build");
  add(typeof activeProjectMutations !== "undefined" && activeProjectMutations > 0, "project-mutation");
  return reasons;
}

function hasUnsavedWork() {
  try {
    return desktopCloseReasons().length > 0;
  } catch (_) {
    return true;
  }
}

function desktopCloseBlockEvent(event) {
  if (!desktopCloseFrozen || !event) return;
  if (event.type === "compositionend") return;
  if ((event.type === "beforeinput" || event.type === "input") &&
      (event.isComposing || (typeof event.inputType === "string" && event.inputType.toLowerCase().includes("composition")))) {
    return;
  }
  try { event.preventDefault(); } catch (_) {}
  try { event.stopImmediatePropagation(); } catch (_) {}
}

function desktopCloseBegin(token) {
  if (!desktopCloseFrozen) {
    desktopCloseFrozen = true;
    try {
      desktopClosePrevPointerEvents = document.documentElement.style.pointerEvents;
      document.documentElement.style.pointerEvents = "none";
      document.documentElement.classList.add("pubcraft-close-frozen");
    } catch (_) {}
  }
  desktopCloseFreezeToken = token;
  const reasons = desktopCloseReasons();
  const clientId = (typeof tabClientId !== "undefined" ? tabClientId : "");
  return JSON.stringify({ token, clean: reasons.length === 0, reasons, clientId });
}

function desktopCloseCancel(token) {
  if (token !== undefined && token !== desktopCloseFreezeToken) return false;
  if (!desktopCloseFrozen) return true;
  desktopCloseFrozen = false;
  try {
    if (desktopClosePrevPointerEvents !== null) {
      document.documentElement.style.pointerEvents = desktopClosePrevPointerEvents;
    } else {
      document.documentElement.style.removeProperty("pointer-events");
    }
    document.documentElement.classList.remove("pubcraft-close-frozen");
  } catch (_) {}
  desktopClosePrevPointerEvents = null;
  return true;
}

window.__pubcraftDesktopHasUnsavedChanges = function () {
  try { return hasUnsavedWork(); } catch (_) { return true; }
};
window.__pubcraftDesktopBeginClose = function (token) {
  try { return desktopCloseBegin(token); } catch (_) {
    return JSON.stringify({ token, clean: false, reasons: ["error"] });
  }
};
window.__pubcraftDesktopCancelClose = function (token) {
  try { return desktopCloseCancel(token); } catch (_) { return false; }
};

function initDesktopCloseInputTracking() {
  const blockedEvents = [
    "keydown", "keypress", "keyup", "beforeinput", "input", "paste", "cut",
    "drop", "dragstart", "dragenter", "dragover", "dragleave", "dragend",
    "mousedown", "mouseup", "click", "dblclick", "auxclick", "contextmenu",
    "wheel", "touchstart", "touchmove", "touchend", "touchcancel",
    "pointerdown", "pointermove", "pointerup", "pointercancel",
    "compositionstart", "compositionupdate", "compositionend",
    "focusin", "focusout", "blur", "submit", "change"
  ];
  for (const type of blockedEvents) {
    window.addEventListener(type, desktopCloseBlockEvent, true);
  }
  document.addEventListener("compositionstart", () => { imeCompositionActive = true; }, true);
  document.addEventListener("compositionupdate", () => { imeCompositionActive = true; }, true);
  document.addEventListener("compositionend", () => { imeCompositionActive = false; }, true);
  document.addEventListener("beforeinput", (e) => {
    if (e && e.isComposing) imeCompositionActive = true;
  }, true);
  document.addEventListener("input", (e) => {
    if (e && e.isComposing) imeCompositionActive = true;
  }, true);
}

function updateWordCount(n) {
  if (n === undefined) {
    const val = (typeof ta !== "undefined" && ta) ? (ta.value || "") : "";
    const body = val.replace(/^\uFEFF?---\r?\n[\s\S]*?\r?\n---\r?\n?/, "");
    n = (body.trim().match(/\S+/g) || []).length;
  }
  if ($("wordCount")) {
    $("wordCount").textContent = t("words_count", { count: n.toLocaleString(currentLang) });
  }
  if ($("sbChapterWordsVal")) {
    $("sbChapterWordsVal").textContent = n.toLocaleString(currentLang);
  }
  if (typeof isFocusMode !== "undefined" && isFocusMode && $("focusWordCount")) {
    $("focusWordCount").textContent = $("wordCount") ? $("wordCount").textContent : `${n}`;
  }
  if (currentFile && state && state.book && state.book.chapters) {
    const ch = state.book.chapters.find((x) => x.file === currentFile);
    if (ch) {
      ch.words = n;
      if (typeof ta !== "undefined" && ta) {
        ch.summary = extractChapterSummary(ta.value);
      }
      updateActiveChapterSidebarItem(ch);
      updateSynopsisButton(ch.summary);
      updateBookStats();
  if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") {
    renderCorkboard();
  }
    }
  }
}

