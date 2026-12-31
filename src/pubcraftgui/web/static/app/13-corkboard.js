/* ------------------------------------------------------------- viste doc */
let currentViewMode = "edit";

function setView(mode) {
  currentViewMode = mode;
  const panes = $("panes");
  const corkboard = $("corkboardPane");

  if (corkboard) {
    corkboard.classList.toggle("hidden", mode !== "cards");
  }
  if (panes) {
    panes.classList.toggle("hidden", mode === "cards");
    panes.classList.toggle("edit", mode === "edit");
    panes.classList.toggle("split", mode === "split");
    panes.classList.toggle("prevOnly", mode === "prev");
  }
  [["vwEdit", "edit"], ["vwCards", "cards"], ["vwSplit", "split"], ["vwPrev", "prev"]].forEach(([id, m]) => {
    const el = $(id);
    if (el) {
      const active = (m === mode);
      el.classList.toggle("on", active);
      el.setAttribute("aria-pressed", active ? "true" : "false");
    }
  });

  if (mode === "cards") {
    if ($("curName")) $("curName").textContent = t("corkboard_title") || "Lavagna a Schede";
    if ($("chapterStatusBarItem")) $("chapterStatusBarItem").classList.add("hidden");
    if ($("btnEditSynopsis")) $("btnEditSynopsis").classList.add("hidden");
    if ($("wordCount")) $("wordCount").classList.add("hidden");
    renderCorkboard();
  } else {
    if (currentFile && state?.book?.chapters) {
      const activeCh = state.book.chapters.find((x) => x.file === currentFile);
      if (activeCh && $("curName")) $("curName").textContent = activeCh.title || activeCh.file;
    }
    if ($("chapterStatusBarItem")) $("chapterStatusBarItem").classList.remove("hidden");
    if ($("btnEditSynopsis")) $("btnEditSynopsis").classList.remove("hidden");
    if ($("wordCount")) $("wordCount").classList.remove("hidden");
    updateDocbarStatusPicker();
  }
}

let corkboardFilter = "all";
let corkboardSearchQuery = "";

/* -----------------------------------------------------------------
   Trascinamento delle schede della Lavagna
   Usa Pointer Events invece dell'HTML5 drag-and-drop: quest'ultimo
   accettava il rilascio solo se il puntatore era esattamente sopra
   un'altra scheda (gli spazi vuoti e i margini della lavagna venivano
   ignorati) e in diversi contesti non partiva affatto, lasciando la
   scheda al suo posto. Qui la scheda segue il puntatore, una linea
   verticale mostra il punto di inserimento e il rilascio funziona
   ovunque nella lavagna, anche sotto l'ultima riga.
   ----------------------------------------------------------------- */
const CB_DRAG_THRESHOLD = 5;
let cbDrag = null;

function cbJustDragged() {
  return isDraggingReorder || (Date.now() - lastDragEndTime < 300);
}

function cbCards(except) {
  return Array.from(document.querySelectorAll("#corkboardGrid .cb-card"))
    .filter((el) => el !== except);
}

function cbIsInteractiveTarget(target) {
  if (!target || !target.closest) return false;
  return !!target.closest("button, select, input, textarea, a, .cb-card-actions, .cb-card-status-select");
}

function cbPointerDown(ev, card, file) {
  if (ev.button !== 0 || ev.pointerType === "touch") return;
  if (cbIsInteractiveTarget(ev.target)) return;
  if (!state?.book?.chapters) return;
  const rect = card.getBoundingClientRect();
  cbDrag = {
    card,
    file,
    pointerId: ev.pointerId,
    startX: ev.clientX,
    startY: ev.clientY,
    offsetX: ev.clientX - rect.left,
    offsetY: ev.clientY - rect.top,
    width: rect.width,
    height: rect.height,
    started: false,
    ghost: null,
    indicator: null,
    beforeFile: null,
  };
  try { card.setPointerCapture(ev.pointerId); } catch {}
  window.addEventListener("pointermove", cbPointerMove, { passive: false });
  window.addEventListener("pointerup", cbPointerUp);
  window.addEventListener("pointercancel", cbPointerCancel);
  window.addEventListener("keydown", cbKeyDown, true);
}

function cbPointerMove(ev) {
  const d = cbDrag;
  if (!d || ev.pointerId !== d.pointerId) return;
  if (!d.started) {
    const dist = Math.hypot(ev.clientX - d.startX, ev.clientY - d.startY);
    if (dist < CB_DRAG_THRESHOLD) return;
    cbBeginVisualDrag(d);
  }
  ev.preventDefault();
  isDraggingReorder = true;
  cbMoveGhost(d, ev.clientX, ev.clientY);
  cbAutoScroll(ev.clientY);
  cbUpdateDropTarget(d, ev.clientX, ev.clientY);
}

function cbBeginVisualDrag(d) {
  d.started = true;
  d.card.classList.add("cb-dragging");
  document.body.classList.add("cb-drag-active");

  const ghost = d.card.cloneNode(true);
  ghost.removeAttribute("id");
  ghost.classList.add("cb-drag-ghost");
  ghost.style.width = `${d.width}px`;
  ghost.style.height = `${d.height}px`;
  document.body.appendChild(ghost);
  d.ghost = ghost;

  const indicator = document.createElement("div");
  indicator.className = "cb-drop-indicator";
  indicator.style.display = "none";
  document.body.appendChild(indicator);
  d.indicator = indicator;
}

function cbMoveGhost(d, x, y) {
  if (!d.ghost) return;
  d.ghost.style.left = `${Math.round(x - d.offsetX)}px`;
  d.ghost.style.top = `${Math.round(y - d.offsetY)}px`;
}

// Calcola dove finirebbe la scheda: si ancora alla scheda *visibile* davanti
// alla quale inserire (null = in fondo). Ancorarsi al file e non a un indice
// mantiene il risultato corretto anche con filtri o ricerca attivi.
function cbUpdateDropTarget(d, x, y) {
  const cards = cbCards(d.card);
  if (!cards.length) {
    d.beforeFile = null;
    if (d.indicator) d.indicator.style.display = "none";
    return;
  }

  let best = null;
  cards.forEach((el, i) => {
    const r = el.getBoundingClientRect();
    const cx = r.left + r.width / 2;
    const cy = r.top + r.height / 2;
    const dist = (x - cx) ** 2 + (y - cy) ** 2;
    if (!best || dist < best.dist) best = { i, dist, cx, cy, r };
  });

  const sameRow = y >= best.r.top && y <= best.r.bottom;
  const after = sameRow ? x > best.cx : y > best.cy;

  let anchorEl;
  let side;
  if (after) {
    anchorEl = cards[best.i + 1];
    if (anchorEl) {
      d.beforeFile = anchorEl.dataset.file || null;
      side = "left";
    } else {
      d.beforeFile = null;
      anchorEl = cards[cards.length - 1];
      side = "right";
    }
  } else {
    anchorEl = cards[best.i];
    d.beforeFile = anchorEl.dataset.file || null;
    side = "left";
  }

  if (d.indicator && anchorEl) {
    const r = anchorEl.getBoundingClientRect();
    const left = side === "left" ? r.left - 8 : r.right + 8;
    d.indicator.style.display = "block";
    d.indicator.style.left = `${Math.round(left) - 2}px`;
    d.indicator.style.top = `${Math.round(r.top)}px`;
    d.indicator.style.height = `${Math.round(r.height)}px`;
  }
}

function cbAutoScroll(clientY) {
  const pane = $("corkboardPane");
  if (!pane) return;
  const rect = pane.getBoundingClientRect();
  const edge = 70;
  const maxStep = 22;
  if (clientY < rect.top + edge) {
    const k = Math.min(1, (rect.top + edge - clientY) / edge);
    pane.scrollTop -= Math.ceil(maxStep * k);
  } else if (clientY > rect.bottom - edge) {
    const k = Math.min(1, (clientY - (rect.bottom - edge)) / edge);
    pane.scrollTop += Math.ceil(maxStep * k);
  }
}

function cbEndVisualDrag(d) {
  if (d.ghost) d.ghost.remove();
  if (d.indicator) d.indicator.remove();
  d.card.classList.remove("cb-dragging");
  document.body.classList.remove("cb-drag-active");
  try { d.card.releasePointerCapture(d.pointerId); } catch {}
  window.removeEventListener("pointermove", cbPointerMove);
  window.removeEventListener("pointerup", cbPointerUp);
  window.removeEventListener("pointercancel", cbPointerCancel);
  window.removeEventListener("keydown", cbKeyDown, true);
  d.ghost = null;
  d.indicator = null;
}

async function cbPointerUp(ev) {
  const d = cbDrag;
  if (!d || ev.pointerId !== d.pointerId) return;
  cbDrag = null;
  const wasDragging = d.started;
  const beforeFile = d.beforeFile;
  cbEndVisualDrag(d);
  if (!wasDragging) return;
  isDraggingReorder = false;
  lastDragEndTime = Date.now();
  await reorderChaptersBefore(d.file, beforeFile);
}

function cbPointerCancel(ev) {
  const d = cbDrag;
  if (!d || (ev && ev.pointerId !== d.pointerId)) return;
  cbDrag = null;
  const wasDragging = d.started;
  cbEndVisualDrag(d);
  if (wasDragging) {
    isDraggingReorder = false;
    lastDragEndTime = Date.now();
  }
}

function cbKeyDown(ev) {
  if (ev.key !== "Escape" || !cbDrag) return;
  ev.preventDefault();
  ev.stopPropagation();
  cbPointerCancel(null);
}

function renderCorkboard() {
  const grid = $("corkboardGrid");
  if (!grid) return;
  const b = state.book;
  if (!b || !b.chapters || b.chapters.length === 0) {
    grid.innerHTML = `<div class="cb-empty-state" style="grid-column: 1/-1; text-align: center; padding: 60px 20px; color: var(--muted);">
      <div style="font-size: 42px; margin-bottom: 12px;">📋</div>
      <div style="font-size: 16px; font-weight: 600; margin-bottom: 8px;">Nessun capitolo trovato</div>
      <div style="font-size: 13px;">Crea o importa capitoli per visualizzare la lavagna a schede.</div>
    </div>`;
    if ($("corkboardSummaryBadge")) $("corkboardSummaryBadge").textContent = "0 capitoli • 0 parole";
    return;
  }

  const chapters = b.chapters;
  const totalWords = chapters.reduce((acc, c) => acc + (c.words || 0), 0);
  if ($("corkboardSummaryBadge")) {
    $("corkboardSummaryBadge").textContent = `${chapters.length} capitoli • ${totalWords.toLocaleString(currentLang)} parole`;
  }

  const query = corkboardSearchQuery.trim().toLowerCase();
  const filtered = chapters.map((c, originalIndex) => ({ c, originalIndex })).filter(({ c }) => {
    const st = (c.status || "bozza").toLowerCase();
    if (corkboardFilter !== "all" && st !== corkboardFilter) return false;
    if (query) {
      const matchTitle = (c.title || "").toLowerCase().includes(query);
      const matchSum = (c.summary || "").toLowerCase().includes(query);
      if (!matchTitle && !matchSum) return false;
    }
    return true;
  });

  grid.innerHTML = "";
  if (filtered.length === 0) {
    grid.innerHTML = `<div style="grid-column: 1/-1; text-align: center; padding: 40px; color: var(--muted); font-size: 14px;">
      Nessuna scheda corrisponde ai filtri selezionati.
    </div>`;
    return;
  }

  filtered.forEach(({ c, originalIndex }) => {
    const card = document.createElement("div");
    const st = (c.status || "bozza").toLowerCase();
    card.className = `cb-card status-${st}${c.missing ? " is-missing" : ""}`;
    card.dataset.file = c.file;
    card.dataset.index = String(originalIndex);

    // Colore barra stato superiore
    const statusBar = document.createElement("div");
    statusBar.className = "cb-card-status-bar";
    card.appendChild(statusBar);

    // Header scheda
    const header = document.createElement("div");
    header.className = "cb-card-header";

    const titleGroup = document.createElement("div");
    titleGroup.className = "cb-card-title-group";

    const numSpan = document.createElement("span");
    numSpan.className = "cb-card-num";
    let icon = String(originalIndex + 1);
    if (c.type === "prologue") icon = "🌅";
    else if (c.type === "epilogue") icon = "🌌";
    else if (c.type === "dedication") icon = "📜";
    else if (c.type === "copyright") icon = "©️";
    numSpan.textContent = icon;

    const titleEl = document.createElement("div");
    titleEl.className = "cb-card-title";
    titleEl.textContent = c.title || c.file;
    titleEl.title = c.title || c.file;

    titleGroup.append(numSpan, titleEl);

    // Status select interattivo a tendina
    const statusSelect = document.createElement("select");
    statusSelect.className = `cb-card-status-select status-${st}`;
    statusSelect.title = "Stato capitolo: Bozza / Revisione / Finale";
    statusSelect.innerHTML = `
      <option value="bozza" ${st === "bozza" ? "selected" : ""}>🟡 Bozza</option>
      <option value="revisione" ${st === "revisione" ? "selected" : ""}>🔵 Revisione</option>
      <option value="finale" ${st === "finale" ? "selected" : ""}>🟢 Finale</option>
    `;
    statusSelect.addEventListener("click", (e) => e.stopPropagation());
    statusSelect.addEventListener("change", async (e) => {
      e.stopPropagation();
      await setChapterStatus(c.file, statusSelect.value);
    });

    header.append(titleGroup, statusSelect);
    card.appendChild(header);

    // Body scheda (Sinossi)
    const body = document.createElement("div");
    body.className = "cb-card-body";

    const synEl = document.createElement("div");
    synEl.className = `cb-card-synopsis ${!c.summary ? "empty" : ""}`;
    synEl.textContent = c.summary || "Nessuna sinossi. Clicca per aggiungere un promemoria per questo capitolo…";
    synEl.title = "Clicca per modificare la sinossi";
    synEl.addEventListener("click", (e) => {
      e.stopPropagation();
      if (cbJustDragged()) return;
      openSynopsisModal(c.file);
    });

    body.appendChild(synEl);
    card.appendChild(body);

    // Footer scheda
    const footer = document.createElement("div");
    footer.className = "cb-card-footer";

    const wcSpan = document.createElement("span");
    wcSpan.className = "cb-card-wc";
    const words = typeof c.words === "number" ? c.words : 0;
    wcSpan.textContent = c.missing
      ? "⚠ file mancante"
      : `📝 ${words.toLocaleString(currentLang)} parole`;
    if (c.missing) {
      wcSpan.classList.add("cb-card-missing");
      wcSpan.title = `Il file "${c.file}" non è più nella cartella.`;
    }

    const actionsGroup = document.createElement("div");
    actionsGroup.className = "cb-card-actions";
    actionsGroup.draggable = false;

    const moveLeftBtn = document.createElement("button");
    moveLeftBtn.type = "button";
    moveLeftBtn.className = "cb-card-move-btn cb-card-move-prev";
    moveLeftBtn.textContent = "◀";
    moveLeftBtn.title = t("move_chapter_prev") || "Sposta capitolo prima (◀)";
    moveLeftBtn.setAttribute("aria-label", t("move_chapter_prev") || "Sposta capitolo prima");
    if (originalIndex === 0) {
      moveLeftBtn.disabled = true;
    }
    moveLeftBtn.addEventListener("click", async (e) => {
      e.stopPropagation();
      if (originalIndex > 0) {
        await moveChapterByDelta(c.file, -1);
      }
    });

    const moveRightBtn = document.createElement("button");
    moveRightBtn.type = "button";
    moveRightBtn.className = "cb-card-move-btn cb-card-move-next";
    moveRightBtn.textContent = "▶";
    moveRightBtn.title = t("move_chapter_next") || "Sposta capitolo dopo (▶)";
    moveRightBtn.setAttribute("aria-label", t("move_chapter_next") || "Sposta capitolo dopo");
    if (originalIndex === chapters.length - 1) {
      moveRightBtn.disabled = true;
    }
    moveRightBtn.addEventListener("click", async (e) => {
      e.stopPropagation();
      if (originalIndex < chapters.length - 1) {
        await moveChapterByDelta(c.file, 1);
      }
    });

    const openBtn = document.createElement("button");
    openBtn.type = "button";
    openBtn.className = "cb-card-open-btn";
    openBtn.textContent = "Apri ↗";
    openBtn.title = "Apri capitolo nell'editor";
    openBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      openChapter(c.file);
      setView("edit");
    });

    actionsGroup.append(moveLeftBtn, moveRightBtn, openBtn);
    footer.append(wcSpan, actionsGroup);
    card.appendChild(footer);

    // Clic su tutta la scheda: apri nell'editor (se non stiamo trascinando)
    card.addEventListener("click", () => {
      if (cbJustDragged()) return;
      if (c.missing) {
        showModal("File mancante",
          `Il file "${c.file}" non è più nella cartella del libro. Se l'hai rinominato, PubCraft lo ricollega automaticamente al prossimo aggiornamento. Altrimenti puoi rimuovere la voce dalla lista: il testo non viene toccato.`,
          [["Rimuovi la voce", () => forgetMissingChapter(c), "danger"], ["Chiudi", hideModal]]);
        return;
      }
      openChapter(c.file);
      setView("edit");
    });

    // Trascinamento per riordinare (Pointer Events, vedi cbPointerDown).
    // Non usiamo più l'HTML5 drag-and-drop: pretendeva il rilascio esattamente
    // sopra un'altra scheda e in alcuni contesti non partiva affatto.
    card.addEventListener("pointerdown", (e) => cbPointerDown(e, card, c.file));

    grid.appendChild(card);
  });
}

function updateDocbarStatusPicker() {
  const select = $("chapterStatusSelect");
  if (!select) return;
  if (!currentFile || !state?.book?.chapters) {
    select.value = "bozza";
    select.className = "chapter-status-select status-bozza";
    return;
  }
  const ch = state.book.chapters.find((x) => x.file === currentFile);
  const st = (ch?.status || "bozza").toLowerCase();
  const validSt = (st === "finale" || st === "revisione") ? st : "bozza";
  select.value = validSt;
  select.className = `chapter-status-select status-${validSt}`;
}

async function setChapterStatus(file, newStatus) {
  if (!file || !state?.book?.chapters) return;
  const ch = state.book.chapters.find((x) => x.file === file);
  if (!ch) return;

  const st = (newStatus || "bozza").toLowerCase();
  ch.status = st;

  // Se è il capitolo attualmente aperto nell'editor:
  if (file === currentFile && typeof ta !== "undefined" && ta) {
    let val = ta.value;
    const fmMatch = val.match(/^---\r?\n([\s\S]*?)\r?\n---(\r?\n[\s\S]*)$/);
    if (fmMatch) {
      let fm = fmMatch[1];
      const body = fmMatch[2];
      if (/^(?:status|stato):/mi.test(fm)) {
        fm = fm.replace(/^(?:status|stato):.*$/mi, `status: ${st}`);
      } else {
        fm = `${fm.trim()}\nstatus: ${st}`;
      }
      val = `---\n${fm.trim()}\n---${body}`;
    } else {
      val = `---\nstatus: ${st}\n---\n\n${val}`;
    }
    ta.value = val;
    ta.dispatchEvent(new Event("input", { bubbles: true }));
    saveNow();
  } else {
    // Se è un capitolo diverso non caricato nell'editor:
    try {
      const res = await api("/api/chapter?file=" + encodeURIComponent(file));
      if (res && res.content !== undefined) {
        let content = res.content;
        const fmMatch = content.match(/^---\r?\n([\s\S]*?)\r?\n---(\r?\n[\s\S]*)$/);
        if (fmMatch) {
          let fm = fmMatch[1];
          const body = fmMatch[2];
          if (/^(?:status|stato):/mi.test(fm)) {
            fm = fm.replace(/^(?:status|stato):.*$/mi, `status: ${st}`);
          } else {
            fm = `${fm.trim()}\nstatus: ${st}`;
          }
          content = `---\n${fm.trim()}\n---${body}`;
        } else {
          content = `---\nstatus: ${st}\n---\n\n${content}`;
        }
        await api("/api/save", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            file: file,
            content: content,
            base_version: res.version,
            vault: (state && state.vault) || "",
          }),
        });
      }
    } catch (err) {
      console.error("Errore salvataggio stato capitolo:", err);
    }
  }

  updateDocbarStatusPicker();
  renderBook();
  if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") renderCorkboard();
}

async function persistChapterOrder(chapters) {
  if (!state?.book || !chapters) return;
  state.book.chapters = chapters;
  renderBook();
  if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") {
    renderCorkboard();
  }

  try {
    const res = await api("/api/reorder", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ files: chapters.map((x) => x.file) }),
    });
    if (res && res.book) {
      state.book = res.book;
      renderBook();
      if (typeof currentViewMode !== "undefined" && currentViewMode === "cards") {
        renderCorkboard();
      }
    }
  } catch (err) {
    console.error("Errore riordino capitoli:", err);
    await refreshState();
  }
}

async function moveChapterByDelta(file, delta) {
  if (!state?.book?.chapters) return;
  const chapters = [...state.book.chapters];
  const idx = chapters.findIndex((x) => x.file === file);
  if (idx === -1) return;
  const newIdx = idx + delta;
  if (newIdx < 0 || newIdx >= chapters.length) return;

  const [moved] = chapters.splice(idx, 1);
  chapters.splice(newIdx, 0, moved);
  await persistChapterOrder(chapters);
}

// beforeFile = file della scheda davanti alla quale inserire; null = in fondo.
// L'ancoraggio al file (e non all'indice) resta corretto anche quando la
// lavagna mostra solo un sottoinsieme di capitoli (filtro stato o ricerca).
async function reorderChaptersBefore(srcFile, beforeFile) {
  if (!state?.book?.chapters || !srcFile) return;
  if (beforeFile && beforeFile === srcFile) return;
  const chapters = [...state.book.chapters];
  const srcIdx = chapters.findIndex((x) => x.file === srcFile);
  if (srcIdx === -1) return;
  const [moved] = chapters.splice(srcIdx, 1);

  let target = chapters.length;
  if (beforeFile) {
    const beforeIdx = chapters.findIndex((x) => x.file === beforeFile);
    if (beforeIdx !== -1) target = beforeIdx;
  }
  chapters.splice(target, 0, moved);

  const unchanged = chapters.every((x, i) => x.file === state.book.chapters[i].file);
  if (unchanged) return;
  await persistChapterOrder(chapters);
}

async function reorderChaptersByDrop(srcFile, targetFile, insertBefore) {
  if (!state?.book?.chapters || !srcFile || !targetFile || srcFile === targetFile) return;
  if (insertBefore) {
    await reorderChaptersBefore(srcFile, targetFile);
    return;
  }
  // "dopo target" = davanti alla scheda successiva al target, saltando la
  // scheda stessa che si sta trascinando.
  const chapters = state.book.chapters;
  const targetIdx = chapters.findIndex((x) => x.file === targetFile);
  if (targetIdx === -1) return;
  const next = chapters.slice(targetIdx + 1).find((x) => x.file !== srcFile);
  await reorderChaptersBefore(srcFile, next ? next.file : null);
}

async function reorderChaptersByFiles(srcFile, targetFile) {
  await reorderChaptersByDrop(srcFile, targetFile, true);
}
window.moveChapterByDelta = moveChapterByDelta;
window.reorderChaptersByDrop = reorderChaptersByDrop;
window.reorderChaptersByFiles = reorderChaptersByFiles;

