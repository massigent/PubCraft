function setLanguage(lang) {
  if (!I18N[lang]) lang = "en";
  currentLang = lang;
  document.documentElement.lang = lang;
  document.documentElement.dir = lang === "ar" ? "rtl" : "ltr";

  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const k = el.getAttribute("data-i18n");
    const val = t(k);
    if (val) el.textContent = val;
  });

  document.querySelectorAll("[data-i18n-title]").forEach((el) => {
    const k = el.getAttribute("data-i18n-title");
    const val = t(k);
    if (val) el.title = val;
  });

  document.querySelectorAll("[data-i18n-placeholder]").forEach((el) => {
    const k = el.getAttribute("data-i18n-placeholder");
    const val = t(k);
    if (val) el.placeholder = val;
  });

  styleLabel();
  openingLabel();
  updateWordCount();
  if ($("tutorialModal") && !$("tutorialModal").classList.contains("hidden")) {
    showTutorialModal(activeTutorialTab);
  }
  renderRecentList();

  const isCollapsed = $("app") ? $("app").classList.contains("sidebar-collapsed") : false;
  updateSidebarToggleBtn(isCollapsed);

  const sbSel = $("sceneBreak");
  if (sbSel && sbSel.options && sbSel.options.length >= 4) {
    const curVal = sbSel.value;
    sbSel.options[0].text = t("sb_asterisks");
    sbSel.options[1].text = t("sb_fleuron");
    sbSel.options[2].text = t("sb_lozenge");
    sbSel.options[3].text = t("sb_line");
    sbSel.value = curVal;
  }

  if (typeof updateThemeUI === "function") updateThemeUI();

  updatePrintDestinationLabel();

  if ($("langSelect") && $("langSelect").value !== lang) {
    $("langSelect").value = lang;
  }

  localStorage.setItem("pubcraft_lang", lang);
}

function updatePrintDestinationLabel() {
  const label = $("lblPrintOutDir");
  if (!label) return;
  if (customPrintDir) {
    label.textContent = t("dest_folder_custom", { dir: customPrintDir });
  } else {
    label.innerHTML = t("dest_folder_lbl_html");
  }
}

const fmtTime = () => new Date().toLocaleTimeString(currentLang, { hour: "2-digit", minute: "2-digit" });

function setState(msg, cls) {
  const el = $("saveState");
  if (el) {
    el.textContent = msg;
    el.className = cls || "";
  }
  if (typeof isFocusMode !== "undefined" && isFocusMode && $("focusSaveStatus")) {
    $("focusSaveStatus").textContent = msg;
    $("focusSaveStatus").className = "focus-hud-status " + (cls || "");
  }
  if ($("sbSaveIndicator")) {
    const isWorking = cls === "dirty" || cls === "saving" || cls === "busy";
    const isErr = cls === "err";
    const prefix = isErr ? "⚠️ " : (isWorking ? "● " : "✓ ");
    $("sbSaveIndicator").textContent = prefix + msg;
    $("sbSaveIndicator").className = "sb-item sb-save " + (cls || "");
  }
}

/* ------------------------------------------------- toggle sidebar (Obsidian) */

function updateSidebarToggleBtn(collapsed) {
  const btn = $("btnToggleSidebar");
  if (!btn) return;
  btn.classList.toggle("collapsed", !!collapsed);
  const isMac = (navigator.platform && navigator.platform.toUpperCase().indexOf('MAC') >= 0) || (navigator.userAgent && navigator.userAgent.toUpperCase().indexOf('MAC') >= 0);
  const shortcut = isMac ? "Cmd+\\" : "Ctrl+\\";
  const key = collapsed ? "show_sidebar_title" : "hide_sidebar_title";
  let title = t(key);
  if (!title || title === key) {
    title = collapsed ? "Mostra barra laterale (Cmd+\\)" : "Nascondi barra laterale (Cmd+\\)";
  }
  if (!isMac) {
    title = title.replace("Cmd+\\", "Ctrl+\\");
  }
  btn.title = title;
}

function applySidebarCollapsed(collapsed) {
  const app = $("app");
  if (app) {
    app.classList.toggle("sidebar-collapsed", !!collapsed);
  }
  updateSidebarToggleBtn(collapsed);
  try {
    localStorage.setItem("pubcraft.sidebar_collapsed", collapsed ? "true" : "false");
  } catch (_) {}
}

function toggleSidebar(forceState) {
  const app = $("app");
  if (!app) return;
  const isCurrentlyCollapsed = app.classList.contains("sidebar-collapsed");
  const newState = (typeof forceState === "boolean") ? forceState : !isCurrentlyCollapsed;
  applySidebarCollapsed(newState);
}

function initSidebarToggle() {
  const btn = $("btnToggleSidebar");
  if (btn) {
    btn.addEventListener("click", () => toggleSidebar());
  }
  let saved = false;
  try {
    saved = localStorage.getItem("pubcraft.sidebar_collapsed") === "true";
  } catch (_) {}
  if (saved) {
    applySidebarCollapsed(true);
  } else {
    updateSidebarToggleBtn(false);
  }
}

/* ---------------------------------------------------------------- sidebar */

function renderBook() {
  const b = state.book;
  $("bookTitle").textContent = b ? (b.title || "Libro senza titolo") : "—";
  if ($("topbarBookTitle")) $("topbarBookTitle").textContent = b ? (b.title || "Libro senza titolo") : "—";
  if (b && b.title) document.title = `${b.title} — PubCraft`;
  chapterList.innerHTML = "";
  if (!b) {
    updateBookStats();
  if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") {
    renderCorkboard();
  }
    return;
  }
  (b.chapters || []).forEach((c, i) => {
    const li = document.createElement("li");
    li.dataset.file = c.file;
    if (c.file === currentFile) li.classList.add("active");
    if (c.missing) li.classList.add("is-missing");
    const num = document.createElement("span");
    num.className = "num";
    let icon = String(i + 1);
    if (c.type === "copyright") icon = "©️";
    else if (c.type === "dedication") icon = "📜";
    else if (c.type === "epigraph") icon = "✒️";
    else if (c.type === "prologue") icon = "🌅";
    else if (c.type === "epilogue") icon = "🌌";
    else if (c.type === "about-author") icon = "👤";
    else if (c.type === "acknowledgments") icon = "🙏";
    else if (c.type === "preface") icon = "📑";
    num.textContent = icon;

    const chInfo = document.createElement("div");
    chInfo.className = "ch-info";

    const tEl = document.createElement("span");
    tEl.className = "t";
    const st = (c.status || "bozza").toLowerCase();
    const dot = document.createElement("span");
    dot.className = `chapter-status-dot status-dot-${st}`;
    dot.title = `Stato: ${st === "finale" ? "Finale" : st === "revisione" ? "Revisione" : "Bozza"}`;
    tEl.appendChild(dot);
    const tText = document.createTextNode(c.title || c.file);
    tEl.appendChild(tText);
    chInfo.appendChild(tEl);

    const meta = document.createElement("div");
    meta.className = "ch-meta";

    const wc = document.createElement("span");
    wc.className = "ch-wc";
    const wordsCount = typeof c.words === "number" ? c.words : 0;
    wc.textContent = `${wordsCount.toLocaleString(currentLang)} ${t("words_short") || "parole"}`;
    meta.appendChild(wc);

    if (c.summary) {
      const sum = document.createElement("span");
      sum.className = "ch-sum";
      sum.textContent = c.summary;
      sum.title = c.summary;
      meta.appendChild(sum);
    }

    if (c.missing) {
      const miss = document.createElement("span");
      miss.className = "ch-missing";
      miss.textContent = "⚠ file mancante";
      miss.title = `Il file "${c.file}" non è più nella cartella. Ripristinalo oppure rimuovi la voce dalla lista.`;
      meta.appendChild(miss);
    }
    chInfo.appendChild(meta);

    const actions = document.createElement("div");
    actions.className = "ch-actions";
    actions.draggable = false;

    const btnUp = document.createElement("button");
    btnUp.type = "button";
    btnUp.className = "move-btn move-up";
    btnUp.textContent = "▲";
    btnUp.title = t("move_chapter_up") || "Sposta capitolo in alto";
    btnUp.setAttribute("aria-label", t("move_chapter_up") || "Sposta capitolo in alto");
    if (i === 0) {
      btnUp.disabled = true;
    }
    btnUp.addEventListener("click", async (e) => {
      e.stopPropagation();
      if (i > 0) {
        await moveChapterByDelta(c.file, -1);
      }
    });

    const btnDown = document.createElement("button");
    btnDown.type = "button";
    btnDown.className = "move-btn move-down";
    btnDown.textContent = "▼";
    btnDown.title = t("move_chapter_down") || "Sposta capitolo in basso";
    btnDown.setAttribute("aria-label", t("move_chapter_down") || "Sposta capitolo in basso");
    if (i === (b.chapters || []).length - 1) {
      btnDown.disabled = true;
    }
    btnDown.addEventListener("click", async (e) => {
      e.stopPropagation();
      if (i < (b.chapters || []).length - 1) {
        await moveChapterByDelta(c.file, 1);
      }
    });

    const x = document.createElement("button");
    x.type = "button";
    x.className = "x";
    x.textContent = "✕";
    x.title = c.missing ? "Rimuovi la voce dalla lista (il file non esiste)" : "Sposta in .cestina";
    x.setAttribute("aria-label", x.title);
    x.addEventListener("click", (e) => {
      e.stopPropagation();
      if (c.missing) forgetMissingChapter(c);
      else deleteChapter(c);
    });

    actions.append(btnUp, btnDown, x);
    li.append(num, chInfo, actions);

    li.draggable = true;
    li.addEventListener("dragstart", (e) => {
      isDraggingReorder = true;
      e.dataTransfer.setData("text/plain", c.file);
      e.dataTransfer.effectAllowed = "move";
      li.classList.add("dragging");
    });
    li.addEventListener("dragend", () => {
      isDraggingReorder = false;
      lastDragEndTime = Date.now();
      li.classList.remove("dragging");
      document.querySelectorAll("#chapterList li").forEach((el) => {
        el.classList.remove("drag-over-top", "drag-over-bottom");
      });
    });
    li.addEventListener("dragover", (e) => {
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const rect = li.getBoundingClientRect();
      const relY = e.clientY - rect.top;
      if (relY < rect.height / 2) {
        li.classList.add("drag-over-top");
        li.classList.remove("drag-over-bottom");
      } else {
        li.classList.add("drag-over-bottom");
        li.classList.remove("drag-over-top");
      }
    });
    li.addEventListener("dragleave", () => {
      li.classList.remove("drag-over-top", "drag-over-bottom");
    });
    li.addEventListener("drop", async (e) => {
      e.preventDefault();
      const insertBefore = li.classList.contains("drag-over-top");
      li.classList.remove("drag-over-top", "drag-over-bottom");
      lastDragEndTime = Date.now();
      const srcFile = e.dataTransfer.getData("text/plain");
      if (srcFile && srcFile !== c.file) {
        await reorderChaptersByDrop(srcFile, c.file, insertBefore);
      }
    });

    li.addEventListener("click", () => {
      if (isDraggingReorder || (Date.now() - lastDragEndTime < 300)) return;
      openChapter(c.file);
    });
    chapterList.appendChild(li);
  });
  updateBookStats();
  if (typeof updateFocusChapterSelect === "function") {
    updateFocusChapterSelect();
  }
  if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") {
    renderCorkboard();
  }
  if (currentFile && state && state.book && state.book.chapters) {
    const activeCh = state.book.chapters.find((x) => x.file === currentFile);
    if (activeCh) updateSynopsisButton(activeCh.summary);
  }
}

function updateDocVisibility() {
  const has = !!(state.vault && state.book && state.book.chapters);
  if ($("sidebar")) $("sidebar").style.display = has ? "flex" : "none";
  $("empty").style.display = has ? "none" : "flex";
  const hideDoc = !has || !currentFile;
  $("doc").hidden = hideDoc;
  $("doc").classList.toggle("hidden", hideDoc);
  $("doc").style.display = hideDoc ? "none" : "";
  $("coverSection").style.display = state.vault ? "block" : "none";
  if ($("notebookSection")) $("notebookSection").style.display = state.vault ? "block" : "none";

  // Contestualizzazione dei gruppi in Topbar (snelli, ordinati e mirati)
  if ($("groupWelcome")) $("groupWelcome").classList.toggle("hidden", has);
  if ($("groupEditing")) $("groupEditing").classList.toggle("hidden", !has);
  if ($("groupExport")) $("groupExport").classList.toggle("hidden", !has);
  if ($("saveState")) $("saveState").classList.toggle("hidden", !has);
  if ($("topbarBookHeader")) $("topbarBookHeader").classList.toggle("hidden", !has);
  if ($("btnCloseBook")) $("btnCloseBook").classList.toggle("hidden", !has);
  if ($("btnToggleSidebar")) $("btnToggleSidebar").classList.toggle("hidden", !has);
  if ($("statusbar")) $("statusbar").classList.toggle("hidden", !has);
  const isCollapsed = $("app") ? $("app").classList.contains("sidebar-collapsed") : false;
  updateSidebarToggleBtn(isCollapsed);

  if (has && state.book && state.book.title && $("topbarBookTitle")) {
    $("topbarBookTitle").textContent = state.book.title;
  }

  if (!has) {
    if (ta) ta.value = "";
    currentFile = "";
    currentFileVault = "";
    if ($("preview")) $("preview").srcdoc = "";
    if ($("curName")) $("curName").textContent = "—";
    if ($("topbarBookTitle")) $("topbarBookTitle").textContent = "—";
    if ($("bookTitle")) $("bookTitle").textContent = "—";
    loadRecents();
  }
}

