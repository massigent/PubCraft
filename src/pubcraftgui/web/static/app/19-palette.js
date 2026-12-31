/* --------------------------------------------------------- command palette */

let paletteItems = [];
let paletteSelectedIndex = 0;

function getAllPaletteCommands() {
  const list = [];

  // 0. Azione contestuale se c'è testo selezionato nell'editor
  if (typeof ta !== "undefined" && ta && ta.selectionStart !== undefined && ta.selectionEnd !== undefined && ta.selectionEnd > ta.selectionStart) {
    const sel = ta.value.substring(ta.selectionStart, ta.selectionEnd).trim();
    if (sel) {
      const shortSel = truncPoints(sel, 25);
      list.push({
        id: "act_insert_link_selection",
        category: t("palette_cat_format") || "Formattazione",
        icon: "🔗",
        title: (currentLang === "it" ? `Inserisci link su "${shortSel}"` : `Insert link on "${shortSel}"`),
        subtitle: (currentLang === "it" ? "Trasforma la selezione in [testo](url) (Cmd+Shift+K)" : "Wrap selection in [text](url) (Cmd+Shift+K)"),
        action: () => applyFormatting("link")
      });
    }
  }

  // 1. Capitoli
  if (state && state.book && state.book.chapters) {
    state.book.chapters.forEach((c, idx) => {
      list.push({
        id: "ch_" + c.file,
        category: t("palette_cat_chapters") || "Capitoli",
        icon: "📖",
        title: c.title || `Capitolo ${idx + 1}`,
        subtitle: `${c.file} · ${c.words || 0} ${t("words_short") || "parole"} · ${c.status || "bozza"}`,
        action: () => openChapter(c.file)
      });
    });
  }

  // 2. Note del quaderno
  if (typeof notebookNotes !== "undefined" && notebookNotes && notebookNotes.length) {
    notebookNotes.forEach((n) => {
      list.push({
        id: "note_" + n.id,
        category: t("palette_cat_notes") || "Note",
        icon: "📓",
        title: n.title || "Nota senza titolo",
        subtitle: truncPoints((n.content || "").replace(/\n/g, " "), 40),
        action: () => {
          openNotebookDrawer();
          selectNote(n.id);
        }
      });
    });
  }

  // 3. Azioni e Viste
  list.push(
    {
      id: "act_new_chapter",
      category: t("palette_cat_actions") || "Azioni",
      icon: "✨",
      title: t("btn_new_chapter") || "＋ Nuovo Capitolo",
      subtitle: t("btn_new_chapter_title") || "Crea un nuovo capitolo nel libro",
      action: () => $("btnNew")?.click()
    },
    {
      id: "act_export_preview",
      category: t("palette_cat_actions") || "Azioni",
      icon: "📕",
      title: t("btn_pub_preview") || "Anteprima di Pubblicazione Reale",
      subtitle: "Compila ed esamina vero EPUB Kindle e PDF tipografico sfogliabile",
      action: () => openPublicationPreviewModal()
    },
    {
      id: "act_export_print",
      category: t("palette_cat_actions") || "Azioni",
      icon: "📄",
      title: t("btn_print") || "Stampa / PDF Cartaceo",
      subtitle: "Genera PDF ad alta fedeltà con formati 5x8, 6x9, margini e fogli di stile",
      action: () => $("btnPrint")?.click()
    },
    {
      id: "act_export_kindle",
      category: t("palette_cat_actions") || "Azioni",
      icon: "📱",
      title: t("btn_kindle") || "EPUB per Kindle (KDP)",
      subtitle: "Genera il file .epub pronto per Amazon KDP",
      action: () => $("btnKindle")?.click()
    },
    {
      id: "act_export_watch",
      category: t("palette_cat_actions") || "Azioni",
      icon: "👁️",
      title: t("btn_watch") || "Live Watch Sincronizzato",
      subtitle: "Apri anteprima live che si aggiorna in tempo reale",
      action: () => $("btnWatch")?.click()
    },
    {
      id: "act_vw_editor",
      category: t("palette_cat_actions") || "Viste",
      icon: "✍️",
      title: "Vista: Solo Editor Markdown",
      subtitle: "Massima concentrazione sul testo Markdown",
      action: () => setView("edit")
    },
    {
      id: "act_vw_split",
      category: t("palette_cat_actions") || "Viste",
      icon: "🪟",
      title: "Vista: Editor e Anteprima Affiancati",
      subtitle: "Scrittura a sinistra e anteprima tipografica live a destra",
      action: () => setView("split")
    },
    {
      id: "act_vw_prev",
      category: t("palette_cat_actions") || "Viste",
      icon: "🔖",
      title: "Vista: Lettura (Solo Anteprima HTML)",
      subtitle: "Lettura fluida del capitolo impaginato",
      action: () => setView("prev")
    },
    {
      id: "act_vw_cards",
      category: t("palette_cat_actions") || "Viste",
      icon: "📋",
      title: "Vista: Lavagna a Schede (Corkboard)",
      subtitle: "Panoramica a schede di tutti i capitoli con sinossi e conteggi",
      action: () => setView("cards")
    },
    {
      id: "act_focus_mode",
      category: t("palette_cat_actions") || "Azioni",
      icon: "🧘",
      title: "Modalità Non Disturbo (Focus Mode)",
      subtitle: "Scrittura a schermo intero senza distrazioni (F11 o Cmd+Shift+F)",
      action: () => toggleFocusMode()
    },
    {
      id: "act_toggle_sidebar",
      category: t("palette_cat_actions") || "Azioni",
      icon: "🗂️",
      title: "Mostra / Nascondi Barra Laterale",
      subtitle: "Comprimi o espandi la barra laterale sinistra (Cmd+\\)",
      action: () => toggleSidebar()
    },
    {
      id: "act_toggle_notes",
      category: t("palette_cat_actions") || "Azioni",
      icon: "📓",
      title: "Apri / Chiudi Taccuino delle Note",
      subtitle: "Cassetto laterale con gli appunti del libro",
      action: () => toggleNotebookDrawer()
    },
    {
      id: "act_synopsis",
      category: t("palette_cat_actions") || "Azioni",
      icon: "🏷️",
      title: "Modifica Sinossi del Capitolo",
      subtitle: "Apri la scheda sinossi e promemoria della scena",
      action: () => showSynopsisModal()
    },
    {
      id: "act_toggle_theme",
      category: t("palette_cat_actions") || "Azioni",
      icon: "🌙",
      title: "Alterna Tema Scuro / Chiaro",
      subtitle: "Inverti colori di fondo e testo per lavoro notturno",
      action: () => toggleTheme()
    },
    {
      id: "act_tutorial",
      category: t("palette_cat_actions") || "Azioni",
      icon: "❓",
      title: "Guida & Scorciatoie da Tastiera",
      subtitle: "Manuale integrato di PubCraft",
      action: () => showTutorialModal("shortcuts")
    }
  );

  return list;
}

function openCommandPalette() {
  const modal = $("commandPaletteModal");
  if (!modal) return;
  modal.classList.remove("hidden");
  const input = $("paletteInput");
  if (input) {
    input.value = "";
    input.focus();
  }
  paletteSelectedIndex = 0;
  renderPaletteResults("");
}

function closeCommandPalette() {
  const modal = $("commandPaletteModal");
  if (!modal) return;
  modal.classList.add("hidden");
  if (ta && document.activeElement === $("paletteInput")) {
    ta.focus();
  }
}

function toggleCommandPalette() {
  const modal = $("commandPaletteModal");
  if (!modal) return;
  if (modal.classList.contains("hidden")) {
    openCommandPalette();
  } else {
    closeCommandPalette();
  }
}

function renderPaletteResults(query) {
  const container = $("paletteResults");
  if (!container) return;
  container.innerHTML = "";
  const q = (query || "").toLowerCase().trim();
  const all = getAllPaletteCommands();
  paletteItems = all.filter((item) => {
    if (!q) return true;
    return item.title.toLowerCase().includes(q) || (item.subtitle && item.subtitle.toLowerCase().includes(q)) || item.category.toLowerCase().includes(q);
  });

  if (paletteItems.length === 0) {
    const empty = document.createElement("div");
    empty.className = "palette-empty";
    empty.textContent = t("palette_no_results") || "Nessun comando o capitolo trovato";
    container.appendChild(empty);
    return;
  }

  if (paletteSelectedIndex >= paletteItems.length) paletteSelectedIndex = 0;
  if (paletteSelectedIndex < 0) paletteSelectedIndex = paletteItems.length - 1;

  let currentCategory = "";
  paletteItems.forEach((item, idx) => {
    if (item.category !== currentCategory && !q) {
      currentCategory = item.category;
      const catHeader = document.createElement("div");
      catHeader.className = "palette-category-header";
      catHeader.textContent = currentCategory;
      container.appendChild(catHeader);
    }

    const row = document.createElement("div");
    row.className = "palette-item" + (idx === paletteSelectedIndex ? " selected" : "");
    row.innerHTML = `
      <div class="palette-item-main">
        <span class="palette-item-icon">${item.icon}</span>
        <div>
          <div class="palette-item-title">${esc(item.title)}</div>
          ${item.subtitle ? `<div class="palette-item-meta">${esc(item.subtitle)}</div>` : ""}
        </div>
      </div>
      <div class="palette-item-cat">${esc(item.category)}</div>
    `;
    row.addEventListener("click", () => {
      closeCommandPalette();
      item.action();
    });
    container.appendChild(row);

    if (idx === paletteSelectedIndex) {
      row.scrollIntoView({ block: "nearest" });
    }
  });
}

function initCommandPalette() {
  $("paletteInput")?.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      paletteSelectedIndex++;
      renderPaletteResults($("paletteInput").value);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      paletteSelectedIndex--;
      renderPaletteResults($("paletteInput").value);
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (paletteItems[paletteSelectedIndex]) {
        const act = paletteItems[paletteSelectedIndex].action;
        closeCommandPalette();
        act();
      }
    } else if (e.key === "Escape") {
      e.preventDefault();
      closeCommandPalette();
    }
  });
  $("paletteInput")?.addEventListener("input", (e) => {
    paletteSelectedIndex = 0;
    renderPaletteResults(e.target.value);
  });
  $("btnPaletteClose")?.addEventListener("click", closeCommandPalette);
  $("commandPaletteModal")?.addEventListener("click", (e) => {
    if (e.target === $("commandPaletteModal")) closeCommandPalette();
  });
  $("btnOpenPalette")?.addEventListener("click", openCommandPalette);
  $("sbBtnPalette")?.addEventListener("click", openCommandPalette);
}

// Scorciatoie da tastiera globali (Focus mode, Escape, ecc.)
document.addEventListener("keydown", (e) => {
  // Scorciatoia diretta per inserimento link: Cmd+Shift+K o Ctrl+Shift+K
  if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === "k" || e.key === "K")) {
    e.preventDefault();
    applyFormatting("link");
    return;
  }

  // Command Palette (stile Sublime / Linear / Obsidian): Cmd+K o Ctrl+K
  if ((e.metaKey || e.ctrlKey) && !e.shiftKey && (e.key === "k" || e.key === "K")) {
    e.preventDefault();
    toggleCommandPalette();
    return;
  }

  // Scorciatoie Segmented Control Viste: Cmd+1, Cmd+2, Cmd+3, Cmd+4
  if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey) {
    if (e.key === "1") {
      if (state.vault && state.book) { e.preventDefault(); setView("edit"); return; }
    } else if (e.key === "2") {
      if (state.vault && state.book) { e.preventDefault(); setView("split"); return; }
    } else if (e.key === "3") {
      if (state.vault && state.book) { e.preventDefault(); setView("prev"); return; }
    } else if (e.key === "4") {
      if (state.vault && state.book) { e.preventDefault(); setView("cards"); return; }
    }
  }

  // Toggle Barra Laterale (stile Obsidian): Cmd+\ o Ctrl+\
  if ((e.metaKey || e.ctrlKey) && (e.key === "\\" || e.code === "Backslash")) {
    if (state.vault && state.book) {
      e.preventDefault();
      toggleSidebar();
      return;
    }
  }

  // Modalità non disturbo: F11 o Cmd+Shift+F / Ctrl+Shift+F
  if (e.key === "F11" || ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === "F" || e.key === "f"))) {
    if (state.book && currentFile) {
      e.preventDefault();
      toggleFocusMode();
      return;
    }
  }

  if (e.key === "Escape") {
    if ($("commandPaletteModal") && !$("commandPaletteModal").classList.contains("hidden")) {
      closeCommandPalette();
      return;
    } else if ($("pubPreviewModal") && !$("pubPreviewModal").classList.contains("hidden")) {
      closePublicationPreviewModal();
      return;
    } else if ($("tutorialModal") && !$("tutorialModal").classList.contains("hidden")) {
      hideTutorialModal();
      return;
    } else if ($("reportIssueModal") && !$("reportIssueModal").classList.contains("hidden")) {
      hideReportIssueModal();
      return;
    } else if ($("tableModal") && !$("tableModal").classList.contains("hidden")) {
      hideTableModal();
      return;
    } else if (isFocusMode) {
      e.preventDefault();
      exitFocusMode();
      return;
    }
  }
});

document.addEventListener("mousemove", () => {
  if (isFocusMode) pokeFocusHud();
});

