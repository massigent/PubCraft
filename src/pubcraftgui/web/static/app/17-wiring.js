/* ------------------------------------------------------------------ init */

$("btnOpen")?.addEventListener("click", openModal);
$("btnOpenEmpty")?.addEventListener("click", openModal);
$("btnNewProject")?.addEventListener("click", showNewProjectModal);
$("btnNewProjectEmpty")?.addEventListener("click", showNewProjectModal);
$("btnOpenNewProject")?.addEventListener("click", showNewProjectModal);
$("btnNpCancel").addEventListener("click", () => $("newProjectModal").classList.add("hidden"));
$("newProjectModal").addEventListener("click", e => {
  if (e.target === $("newProjectModal")) $("newProjectModal").classList.add("hidden");
});
$("btnNpBrowseDir").addEventListener("click", async () => {
  const dir = await chooseDir(t("np_parent_dir_label"));
  if (dir) $("npParentDir").value = typeof dir === "string" ? dir : (dir.path || dir.dir);
});
$("npTitle").addEventListener("input", () => {
  if (autoProjectFolder) $("npFolderName").value = slugProjectFolder($("npTitle").value);
});
$("npFolderName").addEventListener("input", () => { autoProjectFolder = false; });
$("btnNpCreate").addEventListener("click", createNewProject);
$("btnOpenFolder").addEventListener("click", openVaultFolder);
if ($("btnOpenArchive")) $("btnOpenArchive").addEventListener("click", importArchive);
$("btnOpenDocx").addEventListener("click", importDocx);
$("btnOpenCancel").addEventListener("click", hideOpenModal);
$("openModal").addEventListener("click", (e) => {
  if (e.target === $("openModal")) hideOpenModal();
});
$("btnNew").addEventListener("click", newChapter);

function isDefaultSectionTitle(title) {
  const keys = [
    "default_copyright",
    "default_dedication",
    "default_epigraph",
    "default_prologue",
    "default_epilogue",
    "default_about_author",
    "default_acknowledgments",
    "default_preface",
  ];
  return Object.values(I18N).some(dict => keys.some(key => dict[key] === title));
}

$("newChapterType").addEventListener("change", (e) => {
  const type = e.target.value;
  const titleInput = $("newChapterTitle");
  const defaults = {
    copyright: "default_copyright",
    dedication: "default_dedication",
    epigraph: "default_epigraph",
    prologue: "default_prologue",
    epilogue: "default_epilogue",
    "about-author": "default_about_author",
    acknowledgments: "default_acknowledgments",
    preface: "default_preface",
  };
  if (defaults[type]) titleInput.value = t(defaults[type]);
  else if (isDefaultSectionTitle(titleInput.value)) titleInput.value = "";
});

$("btnNewChapterCancel").addEventListener("click", hideNewChapterModal);
$("newChapterModal").addEventListener("click", (e) => {
  if (e.target === $("newChapterModal")) hideNewChapterModal();
});

$("btnNewChapterConfirm").addEventListener("click", async () => {
  if (isProjectSwitching || isBuilding) return;
  const title = $("newChapterTitle").value.trim();
  const type = $("newChapterType").value;
  const position = $("newChapterPosition") ? $("newChapterPosition").value : "after-current";
  const summary = $("newChapterSummary") ? $("newChapterSummary").value.trim() : "";
  const after = currentFile || "";
  if (!title) {
    alert(t("enter_section_title"));
    return;
  }
  hideNewChapterModal();
  try {
    const res = await api("/api/newchapter", {
      method: "POST",
      body: JSON.stringify({ title, type, position, after, summary }),
    });
    state.book = res.book;
    renderBook();
    await openChapter(res.file);
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
});

if ($("btnEditSynopsis")) {
  $("btnEditSynopsis").addEventListener("click", openSynopsisModal);
}
if ($("btnSynopsisCancel")) {
  $("btnSynopsisCancel").addEventListener("click", hideSynopsisModal);
}
if ($("btnSynopsisSave")) {
  $("btnSynopsisSave").addEventListener("click", saveSynopsisFromModal);
}
if ($("synopsisModal")) {
  $("synopsisModal").addEventListener("click", (e) => {
    if (e.target === $("synopsisModal")) hideSynopsisModal();
  });
}
if ($("synopsisInput")) {
  $("synopsisInput").addEventListener("keydown", (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
      e.preventDefault();
      saveSynopsisFromModal();
    } else if (e.key === "Escape") {
      e.preventDefault();
      hideSynopsisModal();
    }
  });
}

if ($("btnWatch")) {
  $("btnWatch").addEventListener("click", () => {
    window.open("/watch", "_blank", "noopener");
  });
}
$("btnKindle").addEventListener("click", kindleBuild);
$("btnPrint").addEventListener("click", async () => {
  if (!state.book) return;
  await initPrintModal();
  $("printModal").classList.remove("hidden");
});
$("btnPrintCancel").addEventListener("click", () => $("printModal").classList.add("hidden"));
$("btnPickPrintDir").addEventListener("click", pickPrintDir);
$("btnPrintGo").addEventListener("click", printModalGo);
$("printModal").addEventListener("click", (e) => {
  if (e.target === $("printModal")) $("printModal").classList.add("hidden");
});
$("btnAddCover").addEventListener("click", addCover);
$("coverHead").addEventListener("click", () =>
  setCoverOpen($("coverSection").classList.contains("collapsed")));
try { setCoverOpen(localStorage.getItem("pubcraft.coversOpen") === "1"); } catch {}

$("btnFsCancel").addEventListener("click", fsCancel);
$("btnFsOpenFolder")?.addEventListener("click", fsOpenCurrentFolder);
$("btnFsSelect").addEventListener("click", fsSelect);
$("btnFsNew").addEventListener("click", newFolderInCurrent);
$("btnFsUp").addEventListener("click", () => fsBrowse(fsState && fsState.parent ? fsState.parent : null));
document.querySelectorAll("#fsQuick .q").forEach((b) =>
  b.addEventListener("click", () => fsBrowse(b.dataset.p)));
$("fsModal").addEventListener("click", (e) => {
  if (e.target === $("fsModal")) fsCancel();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    if (fsState) fsCancel();
    hideStyleMenu();
    hideOpeningMenu();
    hideTypographyMenu();
    hideExportMenu();
    hideBookMenu();
    hideSettingsMenu();
    if ($("commandPaletteModal") && !$("commandPaletteModal").classList.contains("hidden")) {
      closeCommandPalette();
    }
    if (!$("openModal").classList.contains("hidden")) hideOpenModal();
  }
});

function alignDropdownMenu(menuEl, containerEl) {
  if (!menuEl || !containerEl) return;
  const rect = containerEl.getBoundingClientRect();
  if (rect.left + 260 > window.innerWidth) {
    menuEl.style.left = "auto";
    menuEl.style.right = "0px";
  } else {
    menuEl.style.left = "0px";
    menuEl.style.right = "auto";
  }
}

$("btnTypography")?.addEventListener("click", async (e) => {
  e.stopPropagation();
  hideExportMenu();
  const list = $("typographyList");
  if (!list) return;
  if (list.classList.contains("hidden")) {
    await initStyleMenu();
    initOpeningMenu();
    alignDropdownMenu(list, $("typographyMenu"));
    list.classList.remove("hidden");
  } else {
    hideTypographyMenu();
  }
});
document.addEventListener("click", (e) => {
  if ($("typographyMenu") && !$("typographyMenu").contains(e.target)) hideTypographyMenu();
});

$("btnExportMenu")?.addEventListener("click", (e) => {
  e.stopPropagation();
  hideTypographyMenu();
  const list = $("exportList");
  if (!list) return;
  if (list.classList.contains("hidden")) {
    alignDropdownMenu(list, $("exportMenu"));
    list.classList.remove("hidden");
  } else {
    hideExportMenu();
  }
});
document.addEventListener("click", (e) => {
  if ($("exportMenu") && !$("exportMenu").contains(e.target)) hideExportMenu();
});

["btnPubPreview", "btnPrint", "btnKindle", "btnWatch"].forEach((id) => {
  $(id)?.addEventListener("click", () => hideExportMenu());
});

$("btnStyle")?.addEventListener("click", async (e) => {
  e.stopPropagation();
  const list = $("styleList");
  if (list && list.classList.contains("hidden")) {
    await initStyleMenu();
    alignDropdownMenu(list, $("styleMenu"));
    list.classList.remove("hidden");
  } else if (list) hideStyleMenu();
});
document.addEventListener("click", (e) => {
  if ($("styleMenu") && !$("styleMenu").contains(e.target)) hideStyleMenu();
});

$("btnOpening")?.addEventListener("click", (e) => {
  e.stopPropagation();
  const list = $("openingList");
  if (list && list.classList.contains("hidden")) {
    initOpeningMenu();
    alignDropdownMenu(list, $("openingMenu"));
    list.classList.remove("hidden");
  } else if (list) hideOpeningMenu();
});
document.addEventListener("click", (e) => {
  if ($("openingMenu") && !$("openingMenu").contains(e.target)) hideOpeningMenu();
});

$("vwEdit").addEventListener("click", () => setView("edit"));
$("vwSplit").addEventListener("click", () => setView("split"));
$("vwPrev").addEventListener("click", () => setView("prev"));
$("vwCards")?.addEventListener("click", () => setView("cards"));

$("chapterStatusSelect")?.addEventListener("change", async (e) => {
  if (currentFile) {
    await setChapterStatus(currentFile, e.target.value);
  }
});

document.querySelectorAll(".cb-filter-btn").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".cb-filter-btn").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    corkboardFilter = btn.dataset.filter || "all";
    renderCorkboard();
  });
});

$("corkboardSearch")?.addEventListener("input", (e) => {
  corkboardSearchQuery = e.target.value;
  renderCorkboard();
});

$("btnCorkboardAdd")?.addEventListener("click", () => {
  if (typeof newChapter === "function") newChapter();
});
$("btnFocusMode")?.addEventListener("click", toggleFocusMode);
$("btnFocusExit")?.addEventListener("click", exitFocusMode);
$("btnFocusFont")?.addEventListener("click", toggleFocusFont);
$("btnFocusDim")?.addEventListener("click", cycleFocusDim);
$("btnSuperFocus")?.addEventListener("click", toggleSuperFocus);
$("btnFocusTheme")?.addEventListener("click", toggleTheme);
$("focusChapterSelect")?.addEventListener("change", handleFocusChapterSelect);

ta.addEventListener("keyup", (e) => {
  if (isFocusMode && isSuperFocus && ["ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Enter", "Backspace", "Delete", "PageUp", "PageDown"].includes(e.key)) {
    centerActiveLine(false);
  }
  if (isFocusMode && focusDimMode !== "off") {
    renderFocusDimming();
  }
});

ta.addEventListener("click", () => {
  if (isFocusMode && isSuperFocus) {
    centerActiveLine(true);
  }
  if (isFocusMode && focusDimMode !== "off") {
    renderFocusDimming();
  }
});

ta.addEventListener("select", () => {
  if (isFocusMode && focusDimMode !== "off") {
    renderFocusDimming();
  }
});

ta.addEventListener("scroll", () => {
  if (isFocusMode && focusDimMode !== "off") {
    const bd = $("focusBackdrop");
    if (bd) bd.scrollTop = ta.scrollTop;
  }
});

document.addEventListener("mousemove", () => {
  if (isFocusMode) {
    pokeFocusHud();
  }
});

function sendClientCleanBeacon() {
  try {
    if (clientHeartbeatTimer) {
      clearInterval(clientHeartbeatTimer);
      clientHeartbeatTimer = null;
    }
    if (navigator.sendBeacon) {
      navigator.sendBeacon("/api/client-dirty", JSON.stringify({ client_id: tabClientId, dirty: false }));
    }
  } catch (_) {}
}

window.addEventListener("pagehide", sendClientCleanBeacon);

window.addEventListener("beforeunload", (e) => {
  if (hasPendingDrafts()) {
    e.preventDefault();
    e.returnValue = "";
  } else {
    sendClientCleanBeacon();
  }
});

initDesktopCloseInputTracking();

const initLang = detectLanguage();
setLanguage(initLang);
if ($("langSelect")) {
  $("langSelect").value = initLang;
  $("langSelect").addEventListener("change", (e) => {
    setLanguage(e.target.value);
  });
}


