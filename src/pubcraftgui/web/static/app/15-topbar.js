/* ------------------------------------------------------------- topbar title */

let isCommittingTitle = false;

function startEditingBookTitle() {
  const titleSpan = $("topbarBookTitle");
  const titleBtn = $("topbarBookTitleBtn");
  const titleInput = $("topbarBookTitleInput");
  if (!state.vault || !state.book || isProjectSwitching || isBuilding) return;
  hideBookMenu();
  if (titleInput) {
    titleInput.value = state.book.title || "";
    if (titleBtn) titleBtn.classList.add("hidden");
    titleInput.classList.remove("hidden");
    titleInput.focus();
    titleInput.select();
  }
}

function initTopbarTitleEditing() {
  const titleSpan = $("topbarBookTitle");
  const titleBtn = $("topbarBookTitleBtn");
  const titleInput = $("topbarBookTitleInput");
  const sidebarTitle = $("bookTitle");
  if (!titleSpan || !titleInput) return;

  async function commitRename() {
    if (isCommittingTitle || titleInput.classList.contains("hidden")) return;
    isCommittingTitle = true;
    const newTitle = titleInput.value.trim();
    titleInput.classList.add("hidden");
    if (titleBtn) titleBtn.classList.remove("hidden");

    if (!newTitle || !state.book || newTitle === state.book.title) {
      if (state.book && state.book.title) {
        titleSpan.textContent = state.book.title;
      }
      isCommittingTitle = false;
      return;
    }

    try {
      const res = await api("/api/settitle", {
        method: "POST",
        body: JSON.stringify({ title: newTitle }),
      });
      if (res && res.book) {
        state.book = res.book;
        titleSpan.textContent = res.book.title;
        if (sidebarTitle) sidebarTitle.textContent = res.book.title;
        document.title = `${res.book.title} — PubCraft`;
      }
    } catch (err) {
      showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
      if (state.book && state.book.title) {
        titleSpan.textContent = state.book.title;
      }
    } finally {
      isCommittingTitle = false;
    }
  }

  function cancelRename() {
    isCommittingTitle = true;
    titleInput.classList.add("hidden");
    if (titleBtn) titleBtn.classList.remove("hidden");
    if (state.book && state.book.title) {
      titleSpan.textContent = state.book.title;
    }
    setTimeout(() => { isCommittingTitle = false; }, 50);
  }

  titleSpan.addEventListener("click", (e) => {
    e.stopPropagation();
    startEditingBookTitle();
  });

  if (sidebarTitle) {
    sidebarTitle.style.cursor = "pointer";
    sidebarTitle.title = t("topbar_title_tooltip");
    sidebarTitle.addEventListener("click", startEditingBookTitle);
  }

  titleInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      commitRename();
    } else if (e.key === "Escape") {
      e.preventDefault();
      cancelRename();
    }
  });

  titleInput.addEventListener("blur", () => {
    commitRename();
  });
}

const hideBookMenu = () => $("bookMenuList")?.classList.add("hidden");

function initBookMenu() {
  const btn = $("topbarBookTitleBtn");
  const menu = $("bookMenuList");
  if (!btn || !menu) return;

  btn.addEventListener("click", (e) => {
    e.stopPropagation();
    hideSettingsMenu();
    hideTypographyMenu();
    hideExportMenu();
    menu.classList.toggle("hidden");
  });

  $("btnBookMenuRename")?.addEventListener("click", (e) => {
    e.stopPropagation();
    hideBookMenu();
    startEditingBookTitle();
  });

  $("btnBookMenuClose")?.addEventListener("click", (e) => {
    e.stopPropagation();
    hideBookMenu();
    closeCurrentBook();
  });

  $("appBrand")?.addEventListener("click", () => {
    if (state.vault && state.book) {
      closeCurrentBook();
    }
  });

  document.addEventListener("click", (e) => {
    if ($("bookMenu") && !$("bookMenu").contains(e.target)) {
      hideBookMenu();
    }
  });
}

let isCommittingChapterTitle = false;

function initChapterTitleEditing() {
  const titleSpan = $("curName");
  const titleInput = $("curNameInput");
  if (!titleSpan || !titleInput) return;

  function startChapterEditing() {
    if (!currentFile || !state.book || isProjectSwitching || isBuilding || currentViewMode === "cards") return;
    titleInput.value = currentTitle || "";
    titleSpan.classList.add("hidden");
    titleInput.classList.remove("hidden");
    titleInput.focus();
    titleInput.select();
  }

  async function commitChapterRename() {
    if (isCommittingChapterTitle || titleInput.classList.contains("hidden")) return;
    isCommittingChapterTitle = true;
    const newTitle = titleInput.value.trim();
    titleInput.classList.add("hidden");
    titleSpan.classList.remove("hidden");

    if (!newTitle || !currentFile || newTitle === currentTitle) {
      titleSpan.textContent = currentTitle;
      isCommittingChapterTitle = false;
      return;
    }

    try {
      if (typeof flushSave === "function") {
        await flushSave();
      }
      const res = await api("/api/setchaptertitle", {
        method: "POST",
        body: JSON.stringify({ file: currentFile, title: newTitle }),
      });
      if (res && res.book) {
        state.book = res.book;
        currentTitle = newTitle;
        titleSpan.textContent = newTitle;
        if (res.file === currentFile && res.version) {
          fileVersion = res.version;
        }
        if (res.file === currentFile && typeof res.content === "string") {
          if (ta) ta.value = res.content;
          renderPreview();
        } else {
          setChapterTitleInEditor(newTitle);
        }
        renderBook();
        if (currentViewMode === "cards") renderCorkboard();
      }
    } catch (err) {
      showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
      titleSpan.textContent = currentTitle;
    } finally {
      isCommittingChapterTitle = false;
    }
  }

  function cancelChapterRename() {
    isCommittingChapterTitle = true;
    titleInput.classList.add("hidden");
    titleSpan.classList.remove("hidden");
    titleSpan.textContent = currentTitle;
    setTimeout(() => { isCommittingChapterTitle = false; }, 50);
  }

  titleSpan.addEventListener("click", startChapterEditing);
  titleInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      commitChapterRename();
    } else if (e.key === "Escape") {
      e.preventDefault();
      cancelChapterRename();
    }
  });
  titleInput.addEventListener("blur", () => {
    commitChapterRename();
  });
}

const hideSettingsMenu = () => $("settingsList")?.classList.add("hidden");

function initSettingsMenu() {
  const btn = $("btnSettings");
  const list = $("settingsList");
  const grid = $("settingsLangGrid");
  if (!btn || !list) return;

  const langs = [
    { code: "it", flag: "🇮🇹", name: "Italiano" },
    { code: "en", flag: "🇬🇧", name: "English" },
    { code: "es", flag: "🇪🇸", name: "Español" },
    { code: "fr", flag: "🇫🇷", name: "Français" },
    { code: "de", flag: "🇩🇪", name: "Deutsch" },
    { code: "pt", flag: "🇵🇹", name: "Português" },
    { code: "zh", flag: "🇨🇳", name: "中文" },
    { code: "ja", flag: "🇯🇵", name: "日本語" },
    { code: "ru", flag: "🇷🇺", name: "Русский" },
    { code: "ar", flag: "🇸🇦", name: "العربية" },
  ];

  function renderLangGrid() {
    if (!grid) return;
    grid.innerHTML = "";
    langs.forEach((l) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "settings-lang-btn" + (currentLang === l.code ? " active" : "");
      b.innerHTML = `<span>${l.flag}</span> <span>${l.name}</span>`;
      b.addEventListener("click", () => {
        setLanguage(l.code);
        renderLangGrid();
        hideSettingsMenu();
      });
      grid.appendChild(b);
    });
  }

  btn.addEventListener("click", (e) => {
    e.stopPropagation();
    hideBookMenu();
    hideTypographyMenu();
    hideExportMenu();
    if (list.classList.contains("hidden")) {
      renderLangGrid();
      list.classList.remove("hidden");
    } else {
      hideSettingsMenu();
    }
  });

  $("btnSettingsShortcuts")?.addEventListener("click", () => {
    hideSettingsMenu();
    showTutorialModal("shortcuts");
  });

  $("btnSettingsReport")?.addEventListener("click", () => {
    hideSettingsMenu();
    openReportIssueModal();
  });

  document.addEventListener("click", (e) => {
    if ($("settingsMenu") && !$("settingsMenu").contains(e.target)) {
      hideSettingsMenu();
    }
  });
}

