/* ==========================================================================
   Anteprima Pubblicazione (Publication Preview) — Opzione A (Manuale)
   ========================================================================== */

let pubState = {
  target: "print", // "print" | "ebook"
  printStatus: "none", // "none" | "generating" | "current" | "stale" | "error"
  ebookStatus: "none",
  printArtifact: null,
  ebookArtifact: null,
  printSettings: { trim: "6x9", bleed: false },
  viewMode: "single", // "single" | "facing"
  guides: { cut: false, safe: false },
  ebookProfile: "reader", // "reader" | "tablet" | "phone"
  ebookOrient: "portrait", // "portrait" | "landscape"
  ebookFontSize: 100, // 80 to 200
  zoom: "fit-width", // "fit-width" | "fit-page" | "0.5" | "0.75" | "1.0" | "1.25" | "1.5" | "2.0"
  currentPage: 1,
  totalPages: 0,
  pdfDoc: null,
  renderTasks: [],
  lastOpId: 0,
  lastFocusElement: null,
};

function markPublicationPreviewStale() {
  let changed = false;
  if (pubState.printStatus === "current") {
    pubState.printStatus = "stale";
    changed = true;
  }
  if (pubState.ebookStatus === "current") {
    pubState.ebookStatus = "stale";
    changed = true;
  }
  if (changed) updatePubStatusUI();
}

function resetPublicationPreview() {
  cancelPubPdfRender();
  if (pubState.pdfDoc) {
    try { pubState.pdfDoc.destroy(); } catch (_) {}
    pubState.pdfDoc = null;
  }
  pubState.printStatus = "none";
  pubState.ebookStatus = "none";
  pubState.printArtifact = null;
  pubState.ebookArtifact = null;
  pubState.ebookManifest = null;
  pubState.ebookCurrentChapterIndex = 0;
  pubState.currentPage = 1;
  pubState.totalPages = 0;
  pubState.printSettings.trim = (state && state.book && state.book.trim) || "6x9";
  pubState.printSettings.bleed = Boolean(state && state.book && state.book.bleed);
  if ($("pubTrim")) $("pubTrim").value = pubState.printSettings.trim;
  if ($("pubBleed")) $("pubBleed").checked = pubState.printSettings.bleed;
  updatePubStatusUI();
  renderPubViewer();
}

function updatePubStatusUI() {
  const currentStatus = pubState[pubState.target + "Status"];
  const badge = $("pubStatusBadge");
  const txt = $("pubStatusText");
  const updateBtn = $("btnPubUpdate");
  const dlBtn = $("btnPubDownload");

  badge.className = "pub-status-badge pub-status-" + currentStatus;
  switch (currentStatus) {
    case "none":
      txt.textContent = t("pub_status_none");
      break;
    case "generating":
      txt.textContent = t("pub_status_generating");
      break;
    case "current":
      txt.textContent = t("pub_status_current");
      break;
    case "stale":
      txt.textContent = t("pub_status_stale");
      break;
    case "error":
      txt.textContent = t("pub_status_error");
      break;
  }

  if (window.__pubcraftNativeWindow) {
    // The native window cancels WebKit downloads: let the known artifact link
    // reach the browser export path without a download attribute.
    dlBtn.removeAttribute("download");
  } else if (!dlBtn.hasAttribute("download")) {
    dlBtn.setAttribute("download", "");
  }
  const art = pubState[pubState.target + "Artifact"];
  if (art && art.download_url) {
    dlBtn.href = art.download_url;
    dlBtn.style.display = "inline-flex";
  } else {
    dlBtn.style.display = "none";
  }

  if (currentStatus === "generating") {
    updateBtn.disabled = true;
  } else {
    updateBtn.disabled = false;
  }
}

function cancelPubPdfRender() {
  pubState.renderGeneration = (pubState.renderGeneration || 0) + 1;
  if (pubState.renderTasks && pubState.renderTasks.length) {
    pubState.renderTasks.forEach(task => {
      try { task.cancel(); } catch (_) {}
    });
    pubState.renderTasks = [];
  }
}

function showPubNotice(notice) {
  $("pubNoticeEmpty").classList.add("hidden");
  $("pubNoticeLoading").classList.add("hidden");
  $("pubNoticeError").classList.add("hidden");
  $("pubPdfViewport").classList.add("hidden");
  $("pubEbookViewport").classList.add("hidden");

  if (notice === "empty") {
    $("pubNoticeEmpty").classList.remove("hidden");
  } else if (notice === "loading") {
    $("pubNoticeLoading").classList.remove("hidden");
  } else if (notice === "error") {
    $("pubNoticeError").classList.remove("hidden");
  } else if (notice === "pdf") {
    $("pubPdfViewport").classList.remove("hidden");
  } else if (notice === "ebook") {
    $("pubEbookViewport").classList.remove("hidden");
  }
}

function showPubError(msg) {
  $("pubErrorMsg").textContent = msg || "Errore sconosciuto";
  showPubNotice("error");
}

function openPublicationPreviewModal() {
  pubState.lastFocusElement = document.activeElement;
  $("pubPreviewModal").classList.remove("hidden");

  // Project defaults are initialized on reset; reopening must preserve local choices.

  updatePubStatusUI();
  renderPubViewer();
  $("btnPubUpdate").focus();
}

function closePublicationPreviewModal() {
  $("pubPreviewModal").classList.add("hidden");
  if (pubState.lastFocusElement && typeof pubState.lastFocusElement.focus === "function") {
    pubState.lastFocusElement.focus();
  }
}

function setPublicationTarget(target) {
  if (target !== "print" && target !== "ebook") return;
  pubState.target = target;
  $("btnPubTargetPrint").classList.toggle("active", target === "print");
  $("btnPubTargetPrint").setAttribute("aria-selected", target === "print");
  $("btnPubTargetEbook").classList.toggle("active", target === "ebook");
  $("btnPubTargetEbook").setAttribute("aria-selected", target === "ebook");

  $("pubPrintBar").style.display = target === "print" ? "flex" : "none";
  $("pubEbookBar").style.display = target === "ebook" ? "flex" : "none";

  if (target === "print" && pubState.pdfDoc) {
    populatePubPageJump(pubState.totalPages);
  } else if (target === "ebook" && pubState.ebookManifest) {
    populatePubEbookChapterJump();
  }

  updatePubStatusUI();
  renderPubViewer();
}

function renderPubViewer() {
  const currentStatus = pubState[pubState.target + "Status"];
  const art = pubState[pubState.target + "Artifact"];

  if (currentStatus === "generating") {
    showPubNotice("loading");
    return;
  }
  if (currentStatus === "error" && !art) {
    showPubNotice("error");
    return;
  }
  if (!art) {
    showPubNotice("empty");
    return;
  }

  if (pubState.target === "print") {
    showPubNotice("pdf");
    if (pubState.pdfDoc) {
      renderPubPdfView();
    } else {
      loadAndRenderPubArtifact("print", art);
    }
  } else {
    showPubNotice("ebook");
    if (pubState.ebookManifest) {
      renderPubEbookView();
    } else {
      loadAndRenderPubArtifact("ebook", art);
    }
  }
}

async function updatePublicationPreview() {
  if (isBuilding || isProjectSwitching || activeProjectMutations) return;
  if (!state || !state.book || !state.vault) {
    showModal(t("modal_error"), "Apri prima una cartella libro per visualizzare l'''anteprima.", [[t("modal_close"), hideModal]]);
    return;
  }

  const curVault = state.vault;
  const target = pubState.target;
  const opId = ++pubState.lastOpId;

  // 1. Blocca UI
  isBuilding = true;
  updateProjectLock();
  pubState[target + "Status"] = "generating";
  updatePubStatusUI();
  showPubNotice("loading");

  const prevReadOnly = ta.readOnly;
  ta.readOnly = true;

  try {
    // 2. Attendere flush salvataggi prima di generare
    const saveOk = await flushSave();
    if (!saveOk) {
      pubState[target + "Status"] = pubState[target + "Artifact"] ? "stale" : "none";
      updatePubStatusUI();
      renderPubViewer();
      showModal(t("save_failed"), t("save_failed_change_ch"), [
        [t("btn_retry_save"), async () => { hideModal(); await updatePublicationPreview(); }],
        [t("btn_cancel"), hideModal],
      ]);
      return;
    }

    if (opId !== pubState.lastOpId || ((state && state.vault) || "") !== curVault) {
      return;
    }

    // 3. Invio richiesta di generazione esplicita
    const res = await api("/api/publication-preview", {
      method: "POST",
      headers: { "X-PubCraft-Vault": curVault },
      body: JSON.stringify({
        vault: curVault,
        target: target,
        request_id: String(opId),
        settings: {
          trim: pubState.printSettings.trim,
          bleed: pubState.printSettings.bleed,
        }
      })
    });

    if (opId !== pubState.lastOpId || ((state && state.vault) || "") !== curVault) {
      return;
    }

    if (!res || !res.preview_id) {
      const errMsg = (res && res.error) ? res.error : "Errore sconosciuto nella generazione anteprima";
      pubState[target + "Status"] = "error";
      updatePubStatusUI();
      showPubError(errMsg);
      return;
    }

    // 4. Successo: aggiorna artefatto e stato
    const artWarnings = (res.warnings && res.warnings.length) ? res.warnings : [];
    if (target === "print") {
      pubState.printArtifact = res;
      pubState.printStatus = artWarnings.length ? "stale" : "current";
    } else {
      pubState.ebookArtifact = res;
      pubState.ebookStatus = artWarnings.length ? "stale" : "current";
    }

    // Le sorgenti possono cambiare mentre il render è in corso: l'artefatto è
    // valido ma non più allineato. Il badge resta "Da aggiornare" e il motivo
    // diventa leggibile (tooltip) invece di restare implicito.
    const statusEl = $("pubStatusText");
    if (statusEl) {
      if (artWarnings.length) {
        statusEl.title = artWarnings.join("\n");
        statusEl.dataset.warnings = String(artWarnings.length);
      } else {
        statusEl.removeAttribute("title");
        delete statusEl.dataset.warnings;
      }
    }

    updatePubStatusUI();
    await loadAndRenderPubArtifact(target, res);

  } catch (err) {
    if (opId === pubState.lastOpId) {
      pubState[target + "Status"] = "error";
      updatePubStatusUI();
      showPubError(String(err));
    }
  } finally {
    if (opId === pubState.lastOpId) {
      isBuilding = false;
      updateProjectLock();
      if (currentFile && !isProjectSwitching && !isLoadingChapter) {
        ta.readOnly = false;
      } else {
        ta.readOnly = prevReadOnly;
      }
      updatePubStatusUI();
    }
  }
}

async function loadAndRenderPubArtifact(target, artifact) {
  if (target === "print") {
    cancelPubPdfRender();
    if (!window.pdfjsLib) {
      showPubError("Libreria PDF.js non disponibile.");
      return;
    }
    showPubNotice("loading");
    try {
      const res = await fetch(artifact.artifact_url);
      if (!res.ok) throw new Error("Caricamento artefatto fallito: " + res.statusText);
      const pdfBytes = await res.arrayBuffer();
      const pdfDoc = await pdfjsLib.getDocument({ data: pdfBytes }).promise;
      pubState.pdfDoc = pdfDoc;
      pubState.totalPages = pdfDoc.numPages;
      pubState.currentPage = 1;
      populatePubPageJump(pdfDoc.numPages);
      showPubNotice("pdf");
      renderPubPdfView();
    } catch (e) {
      showPubError("Rendering PDF fallito: " + e.message);
    }
  } else if (target === "ebook") {
    showPubNotice("loading");
    try {
      const res = await fetch("/api/publication-preview/" + artifact.preview_id + "/manifest");
      if (!res.ok) throw new Error("Caricamento manifest EPUB fallito");
      pubState.ebookManifest = await res.json();
      pubState.ebookCurrentChapterIndex = 0;
      populatePubEbookChapterJump();
      showPubNotice("ebook");
      renderPubEbookView();
    } catch (e) {
      showPubError("Apertura EPUB fallita: " + e.message);
    }
  }
}

function populatePubPageJump(totalPages) {
  const select = $("pubJumpChapter");
  if (!select) return;
  select.innerHTML = "";
  for (let i = 1; i <= totalPages; i++) {
    const opt = document.createElement("option");
    opt.value = String(i);
    opt.textContent = t("pub_page_indicator", { p: i, total: totalPages });
    select.appendChild(opt);
  }
  select.value = String(pubState.currentPage || 1);
}

function populatePubEbookChapterJump() {
  const select = $("pubJumpChapter");
  if (!select) return;
  select.innerHTML = "";
  const navList = (pubState.ebookManifest && pubState.ebookManifest.nav && pubState.ebookManifest.nav.length)
    ? pubState.ebookManifest.nav
    : (pubState.ebookManifest && pubState.ebookManifest.spine ? pubState.ebookManifest.spine.map((s, i) => ({ title: "Capitolo " + (i + 1), href: s })) : []);

  navList.forEach((item, idx) => {
    let spineIdx = idx;
    if (pubState.ebookManifest && pubState.ebookManifest.spine) {
      const found = pubState.ebookManifest.spine.findIndex(s => s === item.href || item.href.endsWith(s) || s.endsWith(item.href.split("#")[0]));
      if (found !== -1) spineIdx = found;
    }
    const opt = document.createElement("option");
    opt.value = String(spineIdx);
    opt.textContent = item.title || ("Capitolo " + (idx + 1));
    select.appendChild(opt);
  });
  select.value = String(pubState.ebookCurrentChapterIndex || 0);
}

async function renderPubPdfView() {
  if (!pubState.pdfDoc) return;
  cancelPubPdfRender();
  const currentRenderGen = pubState.renderGeneration;

  const viewportEl = $("pubPdfViewport");
  viewportEl.innerHTML = "";
  viewportEl.classList.toggle("facing-mode", pubState.viewMode === "facing");

  const total = pubState.totalPages;
  let pagesToRender = [];

  if (pubState.viewMode === "single") {
    pagesToRender = [pubState.currentPage];
    $("pubPageIndicator").textContent = t("pub_page_indicator", { p: pubState.currentPage, total: total });
  } else {
    // Facing pages: page 1 alone on the right (recto), then spreads (verso on left, recto on right)
    if (pubState.currentPage === 1) {
      pagesToRender = [1];
      $("pubPageIndicator").textContent = t("pub_page_indicator", { p: 1, total: total });
    } else {
      const verso = (pubState.currentPage % 2 === 0) ? pubState.currentPage : pubState.currentPage - 1;
      const recto = verso + 1;
      pagesToRender = [verso];
      if (recto <= total) {
        pagesToRender.push(recto);
        $("pubPageIndicator").textContent = `${t("pub_page_indicator", { p: verso, total: total })} & ${recto}`;
      } else {
        $("pubPageIndicator").textContent = t("pub_page_indicator", { p: verso, total: total });
      }
    }
  }

  $("pubJumpChapter").value = String(pubState.currentPage);
  $("btnPubPrevPage").disabled = (pubState.currentPage <= 1);
  $("btnPubNextPage").disabled = (pubState.currentPage >= total);

  // Calcola dimensione zoom
  const containerWidth = $("pubViewerContainer").clientWidth || 800;
  const containerHeight = $("pubViewerContainer").clientHeight || 600;

  // Se siamo in modalità affiancata e mostriamo la prima pagina (Recto), inseriamo prima il placeholder Verso a sinistra
  if (pubState.viewMode === "facing" && pagesToRender[0] === 1) {
    const p1 = await pubState.pdfDoc.getPage(1);
    if (currentRenderGen !== pubState.renderGeneration) return;
    const baseVp = p1.getViewport({ scale: 1.0 });
    let pScale = 1.0;
    if (pubState.zoom === "fit-width") {
      const availW = (containerWidth - 64 - 24) / 2;
      const targetW = availW - 18;
      pScale = Math.max(0.2, Math.min(3.0, targetW / baseVp.width));
    } else if (pubState.zoom === "fit-page") {
      const availH = containerHeight - 120;
      pScale = Math.max(0.2, Math.min(3.0, (availH - 40) / baseVp.height));
    } else {
      pScale = parseFloat(pubState.zoom) || 1.0;
    }
    const scaledVp = p1.getViewport({ scale: pScale });
    const phCard = document.createElement("div");
    phCard.className = "pub-page-placeholder";
    phCard.style.width = Math.floor(scaledVp.width + 18) + "px";
    phCard.style.height = Math.floor(scaledVp.height + 40) + "px";
    viewportEl.appendChild(phCard);
  }

  for (const pageNum of pagesToRender) {
    const page = await pubState.pdfDoc.getPage(pageNum);
    if (currentRenderGen !== pubState.renderGeneration) return;
    const baseViewport = page.getViewport({ scale: 1.0 });

    let scale = 1.0;
    if (pubState.zoom === "fit-width") {
      const availW = pubState.viewMode === "facing" ? ((containerWidth - 64 - 24) / 2) : (containerWidth - 48);
      const targetW = availW - 18;
      scale = Math.max(0.2, Math.min(3.0, targetW / baseViewport.width));
    } else if (pubState.zoom === "fit-page") {
      const availH = containerHeight - 120;
      scale = Math.max(0.2, Math.min(3.0, (availH - 40) / baseViewport.height));
    } else {
      scale = parseFloat(pubState.zoom) || 1.0;
    }

    const scaledViewport = page.getViewport({ scale: scale });
    const isRecto = (pageNum % 2 === 1);

    const card = document.createElement("div");
    card.className = "pub-page-card";
    card.id = `pub-card-page-${pageNum}`;

    const cardHeader = document.createElement("div");
    cardHeader.className = "pub-page-card-header";
    cardHeader.innerHTML = `<span>${t("pub_page_indicator", { p: pageNum, total: total })}</span><span>${isRecto ? t("pub_recto") : t("pub_verso")}</span>`;
    card.appendChild(cardHeader);

    const wrap = document.createElement("div");
    wrap.className = "pub-page-canvas-wrap";
    wrap.style.width = Math.floor(scaledViewport.width) + "px";
    wrap.style.height = Math.floor(scaledViewport.height) + "px";

    const canvas = document.createElement("canvas");
    canvas.className = "pub-page-canvas";
    const dpr = window.devicePixelRatio || 1;
    canvas.width = Math.floor(scaledViewport.width * dpr);
    canvas.height = Math.floor(scaledViewport.height * dpr);
    canvas.style.width = Math.floor(scaledViewport.width) + "px";
    canvas.style.height = Math.floor(scaledViewport.height) + "px";

    const ctx = canvas.getContext("2d");
    ctx.scale(dpr, dpr);

    wrap.appendChild(canvas);

    // Guide overlay SVG con scala precisa e dati reali dell'artefatto
    if (pubState.guides.cut || pubState.guides.safe) {
      const artPages = (pubState.printArtifact && pubState.printArtifact.page_count) || total || 200;
      const artBleed = Boolean(pubState.printArtifact && pubState.printArtifact.settings && pubState.printArtifact.settings.bleed);
      const svg = createPubGuidesSVG(scaledViewport.width, scaledViewport.height, isRecto, artBleed, scale, artPages);
      wrap.appendChild(svg);
    }

    card.appendChild(wrap);
    viewportEl.appendChild(card);

    const renderTask = page.render({ canvasContext: ctx, viewport: scaledViewport });
    pubState.renderTasks.push(renderTask);
    try {
      await renderTask.promise;
    } catch (_) {}
    if (currentRenderGen !== pubState.renderGeneration) return;
  }
}

function kdpGutterInches(pages) {
  if (pages <= 150) return 0.375;
  if (pages <= 300) return 0.5;
  if (pages <= 500) return 0.625;
  if (pages <= 700) return 0.75;
  if (pages <= 800) return 0.875;
  return 1.0;
}

function createPubGuidesSVG(w, h, isRecto, hasBleed, scale = 1.0, pageCount = 200) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "pub-guides-overlay");
  svg.setAttribute("viewBox", `0 0 ${w} ${h}`);
  svg.style.width = w + "px";
  svg.style.height = h + "px";

  // Calcolo scala effettiva rispetto alla dimensione base (432pt per 6in)
  const effScale = (arguments.length >= 5 && scale > 0) ? scale : (w / 432 || 1);
  const dpi = 72 * effScale;
  const bleedOffset = hasBleed ? 0.125 * dpi : 0;

  // Print pages have bleed only on the outer edge, never on the binding edge.
  const trimX = isRecto ? 0 : bleedOffset;
  const trimY = bleedOffset;
  const trimW = w - bleedOffset;
  const trimH = h - 2 * bleedOffset;

  // Guida di taglio (Trim guide)
  if (pubState.guides.cut) {
    const cutRect = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    cutRect.setAttribute("x", trimX);
    cutRect.setAttribute("y", trimY);
    cutRect.setAttribute("width", trimW);
    cutRect.setAttribute("height", trimH);
    cutRect.setAttribute("fill", "none");
    cutRect.setAttribute("stroke", "#e74c3c");
    cutRect.setAttribute("stroke-width", String(Math.max(1, 1.5 * effScale)));
    cutRect.setAttribute("stroke-dasharray", `${4 * effScale},${4 * effScale}`);
    svg.appendChild(cutRect);
  }

  // Guida Area Sicura (Safe Area)
  if (pubState.guides.safe) {
    const safeMargin = 0.25 * dpi;
    const gutterMargin = (arguments.length >= 6 ? kdpGutterInches(pageCount) : 0.375) * dpi;
    const safeX = trimX + (isRecto ? gutterMargin : safeMargin);
    const safeY = trimY + safeMargin;
    const safeW = trimW - (safeMargin + gutterMargin);
    const safeH = trimH - 2 * safeMargin;

    const safeRect = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    safeRect.setAttribute("x", safeX);
    safeRect.setAttribute("y", safeY);
    safeRect.setAttribute("width", Math.max(10, safeW));
    safeRect.setAttribute("height", Math.max(10, safeH));
    safeRect.setAttribute("fill", "rgba(52, 152, 219, 0.05)");
    safeRect.setAttribute("stroke", "#3498db");
    safeRect.setAttribute("stroke-width", String(Math.max(1, 1.5 * effScale)));
    safeRect.setAttribute("stroke-dasharray", `${3 * effScale},${3 * effScale}`);
    svg.appendChild(safeRect);
  }

  return svg;
}

function renderPubEbookView() {
  const frame = $("pubEbookDeviceFrame");
  frame.className = `pub-device-frame profile-${pubState.ebookProfile} orient-${pubState.ebookOrient}`;
  const iframe = $("pubEbookFrame");

  if (pubState.ebookArtifact && pubState.ebookManifest && pubState.ebookManifest.spine && pubState.ebookManifest.spine.length) {
    const spine = pubState.ebookManifest.spine;
    const idx = Math.max(0, Math.min(pubState.ebookCurrentChapterIndex, spine.length - 1));
    pubState.ebookCurrentChapterIndex = idx;
    const chHref = spine[idx];
    const targetSrc = "/api/publication-preview/" + pubState.ebookArtifact.preview_id + "/epub/" + chHref;

    if (iframe.src !== targetSrc && !iframe.src.endsWith(targetSrc)) {
      iframe.src = targetSrc;
      iframe.onload = () => {
        applyEbookFontSize();
        try {
          iframe.contentDocument?.addEventListener("keydown", (e) => {
            if (e.key === "Tab") {
              e.preventDefault();
              if (e.shiftKey) {
                $("btnPubFontReset")?.focus();
              } else {
                $("btnPubTargetPrint")?.focus();
              }
            }
          });
        } catch (_) {}
      };
    } else {
      applyEbookFontSize();
    }

    const navItem = pubState.ebookManifest.nav ? pubState.ebookManifest.nav.find(n => n.href.split("#")[0] === chHref) : null;
    const title = (navItem && navItem.title) || ("Capitolo " + (idx + 1));
    $("pubPageIndicator").textContent = `${title} (${idx + 1} / ${spine.length})`;
    $("pubJumpChapter").value = String(idx);
    $("btnPubPrevPage").disabled = (idx <= 0);
    $("btnPubNextPage").disabled = (idx >= spine.length - 1);
  } else {
    iframe.src = "about:blank";
    $("pubPageIndicator").textContent = "—";
    $("btnPubPrevPage").disabled = true;
    $("btnPubNextPage").disabled = true;
  }
}

// Inizializzazione eventi Anteprima Pubblicazione
$("btnPubPreview")?.addEventListener("click", openPublicationPreviewModal);
$("btnPubPreviewClose")?.addEventListener("click", closePublicationPreviewModal);
$("btnPubTargetPrint")?.addEventListener("click", () => setPublicationTarget("print"));
$("btnPubTargetEbook")?.addEventListener("click", () => setPublicationTarget("ebook"));
$("btnPubUpdate")?.addEventListener("click", updatePublicationPreview);
$("btnPubRetry")?.addEventListener("click", updatePublicationPreview);

$("pubTrim")?.addEventListener("change", (e) => {
  pubState.printSettings.trim = e.target.value;
  if (pubState.printStatus === "current") {
    pubState.printStatus = "stale";
    updatePubStatusUI();
  }
});
$("pubBleed")?.addEventListener("change", (e) => {
  pubState.printSettings.bleed = e.target.checked;
  if (pubState.printStatus === "current") {
    pubState.printStatus = "stale";
    updatePubStatusUI();
  }
  if (pubState.printArtifact) {
    renderPubPdfView();
  }
});

$("btnPubViewSingle")?.addEventListener("click", () => {
  pubState.viewMode = "single";
  $("btnPubViewSingle").classList.add("active");
  $("btnPubViewFacing").classList.remove("active");
  renderPubPdfView();
});
$("btnPubViewFacing")?.addEventListener("click", () => {
  pubState.viewMode = "facing";
  $("btnPubViewFacing").classList.add("active");
  $("btnPubViewSingle").classList.remove("active");
  renderPubPdfView();
});

$("pubGuideCut")?.addEventListener("change", (e) => {
  pubState.guides.cut = e.target.checked;
  renderPubPdfView();
});
$("pubGuideSafe")?.addEventListener("change", (e) => {
  pubState.guides.safe = e.target.checked;
  renderPubPdfView();
});

$("btnPubProfileReader")?.addEventListener("click", () => {
  pubState.ebookProfile = "reader";
  $("btnPubProfileReader").classList.add("active");
  $("btnPubProfileTablet").classList.remove("active");
  $("btnPubProfilePhone").classList.remove("active");
  renderPubEbookView();
});
$("btnPubProfileTablet")?.addEventListener("click", () => {
  pubState.ebookProfile = "tablet";
  $("btnPubProfileReader").classList.remove("active");
  $("btnPubProfileTablet").classList.add("active");
  $("btnPubProfilePhone").classList.remove("active");
  renderPubEbookView();
});
$("btnPubProfilePhone")?.addEventListener("click", () => {
  pubState.ebookProfile = "phone";
  $("btnPubProfileReader").classList.remove("active");
  $("btnPubProfileTablet").classList.remove("active");
  $("btnPubProfilePhone").classList.add("active");
  renderPubEbookView();
});

$("btnPubOrientPortrait")?.addEventListener("click", () => {
  pubState.ebookOrient = "portrait";
  $("btnPubOrientPortrait").classList.add("active");
  $("btnPubOrientLandscape").classList.remove("active");
  renderPubEbookView();
});
$("btnPubOrientLandscape")?.addEventListener("click", () => {
  pubState.ebookOrient = "landscape";
  $("btnPubOrientLandscape").classList.add("active");
  $("btnPubOrientPortrait").classList.remove("active");
  renderPubEbookView();
});

function applyEbookFontSize() {
  $("pubFontVal").textContent = pubState.ebookFontSize + "%";
  try {
    const doc = $("pubEbookFrame").contentDocument;
    if (doc && doc.documentElement) {
      doc.documentElement.style.fontSize = pubState.ebookFontSize + "%";
    }
  } catch (_) {}
}
$("btnPubFontDec")?.addEventListener("click", () => {
  pubState.ebookFontSize = Math.max(70, pubState.ebookFontSize - 10);
  applyEbookFontSize();
});
$("btnPubFontInc")?.addEventListener("click", () => {
  pubState.ebookFontSize = Math.min(200, pubState.ebookFontSize + 10);
  applyEbookFontSize();
});
$("btnPubFontReset")?.addEventListener("click", () => {
  pubState.ebookFontSize = 100;
  applyEbookFontSize();
});

$("btnPubPrevPage")?.addEventListener("click", () => {
  if (pubState.target === "print") {
    const step = (pubState.viewMode === "facing") ? 2 : 1;
    pubState.currentPage = Math.max(1, pubState.currentPage - step);
    renderPubPdfView();
  } else {
    pubState.ebookCurrentChapterIndex = Math.max(0, pubState.ebookCurrentChapterIndex - 1);
    renderPubEbookView();
  }
});
$("btnPubNextPage")?.addEventListener("click", () => {
  if (pubState.target === "print") {
    const step = (pubState.viewMode === "facing") ? 2 : 1;
    pubState.currentPage = Math.min(pubState.totalPages, pubState.currentPage + step);
    renderPubPdfView();
  } else {
    const spine = (pubState.ebookManifest && pubState.ebookManifest.spine) || [];
    pubState.ebookCurrentChapterIndex = Math.min(spine.length - 1, pubState.ebookCurrentChapterIndex + 1);
    renderPubEbookView();
  }
});
$("pubJumpChapter")?.addEventListener("change", (e) => {
  const p = parseInt(e.target.value, 10);
  if (!isNaN(p)) {
    if (pubState.target === "print") {
      pubState.currentPage = p;
      renderPubPdfView();
    } else {
      pubState.ebookCurrentChapterIndex = p;
      renderPubEbookView();
    }
  }
});

$("pubZoomSelect")?.addEventListener("change", (e) => {
  pubState.zoom = e.target.value;
  renderPubPdfView();
});
$("btnPubZoomOut")?.addEventListener("click", () => {
  const steps = ["0.5", "0.75", "1.0", "1.25", "1.5", "2.0"];
  let cur = parseFloat(pubState.zoom) || 1.0;
  for (let i = steps.length - 1; i >= 0; i--) {
    if (parseFloat(steps[i]) < cur) {
      pubState.zoom = steps[i];
      $("pubZoomSelect").value = steps[i];
      renderPubPdfView();
      return;
    }
  }
});
$("btnPubZoomIn")?.addEventListener("click", () => {
  const steps = ["0.5", "0.75", "1.0", "1.25", "1.5", "2.0"];
  let cur = parseFloat(pubState.zoom) || 1.0;
  for (let i = 0; i < steps.length; i++) {
    if (parseFloat(steps[i]) > cur) {
      pubState.zoom = steps[i];
      $("pubZoomSelect").value = steps[i];
      renderPubPdfView();
      return;
    }
  }
});

