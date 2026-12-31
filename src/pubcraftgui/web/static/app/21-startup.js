// Event Listeners per Welcome Screen e Recenti
$("btnWelcomeNew")?.addEventListener("click", showNewProjectModal);
$("btnWelcomeDocx")?.addEventListener("click", importDocx);
$("btnWelcomeBrowse")?.addEventListener("click", openVaultFolder);
$("btnWelcomeTutorial")?.addEventListener("click", () => showTutorialModal("guide"));
$("btnWelcomeShortcuts")?.addEventListener("click", () => showTutorialModal("shortcuts"));

$("btnWelcomeChangeWs")?.addEventListener("click", changeWorkspace);
$("btnWelcomeOpenOther")?.addEventListener("click", openVaultFolder);
$("btnWelcomeOpenSelected")?.addEventListener("click", () => {
  if (selectedRecentPath) openRecentProject(selectedRecentPath);
});
$("btnPruneMissingRecents")?.addEventListener("click", pruneMissingRecents);
$("btnClearAllRecents")?.addEventListener("click", clearAllRecents);

$("tabRecentsAll")?.addEventListener("click", () => {
  activeRecentsTab = "all";
  $("tabRecentsAll")?.classList.add("active");
  $("tabRecentsWorkspace")?.classList.remove("active");
  renderRecentList();
});
$("tabRecentsWorkspace")?.addEventListener("click", () => {
  activeRecentsTab = "workspace";
  $("tabRecentsWorkspace")?.classList.add("active");
  $("tabRecentsAll")?.classList.remove("active");
  renderRecentList();
});
$("recentsSearchInput")?.addEventListener("input", renderRecentList);

// Topbar listeners
$("btnTopbarRecents")?.addEventListener("click", () => {
  if (state.vault) {
    closeCurrentBook();
  } else {
    loadRecents();
  }
});
$("btnCloseBook")?.addEventListener("click", closeCurrentBook);
$("btnToggleTheme")?.addEventListener("click", toggleTheme);

// Tutorial modal listeners
$("btnTutorialClose")?.addEventListener("click", hideTutorialModal);
$("btnTutorialDismiss")?.addEventListener("click", hideTutorialModal);
$("tabTutGuide")?.addEventListener("click", () => showTutorialModal("guide"));
$("tabTutShortcuts")?.addEventListener("click", () => showTutorialModal("shortcuts"));
$("tutorialModal")?.addEventListener("click", (e) => {
  if (e.target === $("tutorialModal")) hideTutorialModal();
});

// File browser quick buttons listeners
$("btnFsWorkspace")?.addEventListener("click", () => fsBrowse(workspaceDir || (state && state.docsDir) || "~"));
$("btnFsDocs")?.addEventListener("click", () => fsBrowse((state && state.docsDir) || "~/Documents"));
$("btnFsDesktop")?.addEventListener("click", () => fsBrowse((state && state.desktopDir) || "~/Desktop"));
$("btnFsDownloads")?.addEventListener("click", () => fsBrowse((state && state.downloadsDir) || "~/Downloads"));
$("btnFsHome")?.addEventListener("click", () => fsBrowse("~"));
$("btnFsVolumes")?.addEventListener("click", () => fsBrowse("/"));
$("btnFsSetAsWorkspace")?.addEventListener("click", () => {
  if (fsState && fsState.cur) setAsWorkspace(fsState.cur);
});
$("fsFilterInput")?.addEventListener("input", () => renderFsList(fsLastItems));
$("fsFilterInput")?.addEventListener("keydown", (e) => {
  if (e.key !== "Enter" || !fsState) return;
  e.preventDefault();
  const filtered = filteredFsItems();
  if (filtered.length !== 1) return;
  const it = filtered[0];
  if (it.dir) {
    fsBrowse(fsState.cur + "/" + it.name);
  } else if (fsState.mode === "files") {
    // In modalita' "dirs" Invio su un file non conferma nulla: fsSelect()
    // risolverebbe la cartella corrente e chiuderebbe il modal.
    fsState.selectedFiles = new Set([it.name]);
    fsState.sel = it.name;
    fsState.lastClickedIndex = -1;
    fsSelect();
  }
});

// Modal Segnala un problema / Bug Report (MCP & Diagnostica)
let currentReportId = "";

async function openReportIssueModal() {
  if ($("reportDesc")) $("reportDesc").value = "";
  if ($("reportExpected")) $("reportExpected").value = "";
  if ($("reportObserved")) $("reportObserved").value = "";
  currentReportId = "";
  $("reportPreviewArea")?.classList.add("hidden");
  $("btnReportCopy")?.classList.add("hidden");
  $("btnReportExport")?.classList.add("hidden");
  if ($("reportStatusBadge")) $("reportStatusBadge").textContent = "";

  $("reportIssueModal")?.classList.remove("hidden");
  $("reportDesc")?.focus();

  const listEl = $("reportErrorsList");
  if (listEl) {
    listEl.innerHTML = '<span class="muted">' + esc(t("loading") || "Caricamento...") + '</span>';
    try {
      const data = await fetch("/api/diagnostics/events").then(r => r.json()).catch(() => ({}));
      const events = Array.isArray(data.events) ? data.events : (Array.isArray(data) ? data : []);
      listEl.innerHTML = "";
      if (events.length > 0) {
        events.slice(0, 20).forEach(ev => {
          const row = document.createElement("label");
          row.style.cssText = "display:flex;align-items:flex-start;gap:8px;margin:4px 0;cursor:pointer;";
          const cb = document.createElement("input");
          cb.type = "checkbox";
          cb.value = ev.error_id || ev.id || "";
          cb.checked = true;
          cb.style.marginTop = "2px";
          const desc = document.createElement("div");
          desc.style.lineHeight = "1.3";
          const lvl = (ev.severity || ev.level || "ERROR").toUpperCase();
          const op = ev.operation ? `[${ev.operation}] ` : "";
          const cd = ev.code ? `(${ev.code}) ` : "";
          desc.innerHTML = `<span style="font-weight:bold;color:${lvl === 'ERROR' ? '#ff6b6b' : '#f0a500'};">${lvl}</span> <span>${op}${cd}${esc(ev.message || '')}</span>`;
          row.append(cb, desc);
          listEl.appendChild(row);
        });
      } else {
        listEl.innerHTML = '<span class="muted" style="font-size:12px;">' + esc(t("report_no_recent_errors")) + '</span>';
      }
    } catch {
      listEl.innerHTML = '<span class="muted" style="font-size:12px;">' + esc(t("report_no_recent_errors")) + '</span>';
    }
  }
}

function hideReportIssueModal() {
  $("reportIssueModal")?.classList.add("hidden");
}

async function prepareIssueReport() {
  const desc = ($("reportDesc")?.value || "").trim();
  if (!desc) {
    alert(t("report_desc_label") || "Descrivi cosa stavi facendo o cosa non funziona.");
    $("reportDesc")?.focus();
    return false;
  }
  const expected = ($("reportExpected")?.value || "").trim();
  const observed = ($("reportObserved")?.value || "").trim();
  const checkboxes = document.querySelectorAll("#reportErrorsList input[type='checkbox']:checked");
  const eventIds = Array.from(checkboxes).map(cb => cb.value).filter(Boolean);

  $("btnReportPrepare").disabled = true;
  try {
    const res = await fetch("/api/diagnostics/report", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        description: desc,
        expected,
        observed,
        error_ids: eventIds,
      }),
    }).then(r => r.json());

    if (res.error) throw new Error(res.error);

    currentReportId = res.report_id || "";
    if ($("reportPreviewText")) $("reportPreviewText").value = res.markdown_content || "";
    $("reportPreviewArea")?.classList.remove("hidden");
    $("btnReportCopy")?.classList.remove("hidden");
    $("btnReportExport")?.classList.remove("hidden");
    if ($("reportStatusBadge")) $("reportStatusBadge").textContent = "";
    return true;
  } catch (e) {
    alert("Errore generazione rapporto: " + (e.message || String(e)));
    return false;
  } finally {
    $("btnReportPrepare").disabled = false;
  }
}

async function copyIssueReport() {
  const text = $("reportPreviewText")?.value;
  if (!text) return;
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      $("reportPreviewText").select();
      document.execCommand("copy");
    }
    const badge = $("reportStatusBadge");
    if (badge) {
      badge.textContent = t("report_copied_msg") || "Copiato!";
      setTimeout(() => { if (badge) badge.textContent = ""; }, 3000);
    }
  } catch (e) {
    alert("Copia non riuscita: " + String(e));
  }
}

async function exportIssueReport(overwrite = false) {
  const allowOverwrite = (overwrite === true);
  if (!currentReportId) {
    const ok = await prepareIssueReport();
    if (!ok || !currentReportId) return;
  }

  $("btnReportExport").disabled = true;
  try {
    const res = await fetch("/api/diagnostics/export", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        report_id: currentReportId,
        destination: "",
        overwrite: allowOverwrite,
      }),
    }).then(r => r.json());

    if (res.error) {
      if (res.error.includes("OUTPUT_EXISTS")) {
        showModal("File già esistente", res.error + "\n\nVuoi sovrascrivere il file esistente?", [
          ["Sovrascrivi", async () => { hideModal(); await exportIssueReport(true); }],
          ["Annulla", hideModal]
        ]);
        return;
      }
      throw new Error(res.error);
    }
    showModal("Rapporto Esportato", "Il file Markdown è stato salvato con successo in:\n\n" + res.path, [["OK", hideModal]]);
  } catch (e) {
    alert("Esportazione fallita: " + (e.message || String(e)));
  } finally {
    $("btnReportExport").disabled = false;
  }
}

$("btnReportIssue")?.addEventListener("click", openReportIssueModal);
$("btnReportCloseX")?.addEventListener("click", hideReportIssueModal);
$("btnReportCancel")?.addEventListener("click", hideReportIssueModal);
$("btnReportPrepare")?.addEventListener("click", prepareIssueReport);
$("btnReportCopy")?.addEventListener("click", copyIssueReport);
$("btnReportExport")?.addEventListener("click", () => exportIssueReport(false));
$("reportIssueModal")?.addEventListener("click", (e) => {
  if (e.target === $("reportIssueModal")) hideReportIssueModal();
});

// Trap del focus nelle finestre modali (B14)
document.addEventListener("keydown", (e) => {
  if (e.key !== "Tab") return;
  const activeModal = document.querySelector("#pubPreviewModal:not(.hidden), #modal:not(.hidden), #tutorialModal:not(.hidden), #printModal:not(.hidden), #reportIssueModal:not(.hidden), #fsModal:not(.hidden), #tableModal:not(.hidden)");
  if (!activeModal) return;

  const candidateElements = activeModal.querySelectorAll(
    'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
  );
  const focusable = Array.from(candidateElements).filter((el) => {
    return (
      el.offsetWidth > 0 &&
      el.offsetHeight > 0 &&
      !el.closest(".hidden") &&
      getComputedStyle(el).visibility !== "hidden" &&
      getComputedStyle(el).display !== "none"
    );
  });

  if (focusable.length === 0) {
    e.preventDefault();
    return;
  }

  const idx = focusable.indexOf(document.activeElement);
  if (e.shiftKey) {
    if (idx <= 0) {
      e.preventDefault();
      focusable[focusable.length - 1].focus();
    } else {
      e.preventDefault();
      focusable[idx - 1].focus();
    }
  } else {
    if (idx === -1 || idx >= focusable.length - 1) {
      e.preventDefault();
      focusable[0].focus();
    } else {
      e.preventDefault();
      focusable[idx + 1].focus();
    }
  }
});


initTheme();
initSidebarToggle();
initCommandPalette();
initBookMenu();
initChapterTitleEditing();
initSettingsMenu();

function notifyNativeDesktopReady() {
  if (!window.__pubcraftNativeWindow) return;
  try {
    fetch("/api/desktop-ready", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
      keepalive: true
    }).catch(() => {});
  } catch (_) {}
}

const initialStateReady = refreshState().then(async () => {
  initTheme();
  loadCovers();
  initStyleMenu();
  initOpeningMenu();
  initTopbarTitleEditing();
  initNotebook();
  let ready = true;
  if (state.book && state.book.chapters.length) {
    ready = await openChapter(state.book.chapters[0].file);
    if (ready) setView("split");
  }
  if (ready) notifyNativeDesktopReady();
}).catch((err) => {
  console.error("Avvio editor non riuscito:", err);
});
