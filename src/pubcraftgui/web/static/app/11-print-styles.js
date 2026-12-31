/* ------------------------------------------------------ modal PDF stampa */

function isSafeURL(url, isImg = false) {
  if (!url) return false;
  const trimmed = url.trim();
  if (/^javascript:/i.test(trimmed) || /^data:(?!image\/)/i.test(trimmed)) return false;
  return true;
}

function sanitizeHTML(html) {
  if (!html) return "";
  try {
    const parser = new DOMParser();
    const doc = parser.parseFromString(html, "text/html");
    const badTags = ["script", "iframe", "object", "embed", "link", "form", "meta", "style", "base", "applet", "frame", "frameset"];
    for (const tag of badTags) {
      doc.querySelectorAll(tag).forEach((el) => el.remove());
    }
    doc.querySelectorAll("*").forEach((el) => {
      const attrs = Array.from(el.attributes);
      for (const attr of attrs) {
        const name = attr.name.toLowerCase();
        if (name.startsWith("on") || name === "formaction" || name === "action" || name === "srcdoc") {
          el.removeAttribute(attr.name);
          continue;
        }
        if (name === "href" || name === "xlink:href") {
          if (!isSafeURL(attr.value, false)) el.removeAttribute(attr.name);
        } else if (name === "src") {
          if (el.tagName.toLowerCase() !== "img" || !isSafeURL(attr.value, true)) {
            el.removeAttribute(attr.name);
          }
        }
      }
    });
    return doc.body.innerHTML;
  } catch (e) {
    return html.replace(/<[^>]*>/g, "");
  }
}

async function initPrintModal() {
  try {
    const cfg = await api("/api/printconfig");
    printConfigOutDir = cfg.outdir || "";
    customPrintDir = cfg.outdir && cfg.outdir !== cfg.default_outdir ? cfg.outdir : "";
    if (cfg.trim && [...$("trim").options].some(option => option.value === cfg.trim)) $("trim").value = cfg.trim;
    if (cfg.pages > 0) $("pages").value = cfg.pages;
    $("bleed").checked = !!cfg.bleed;
  } catch {
    printConfigOutDir = "";
    customPrintDir = "";
  }
  updatePrintDestinationLabel();

  const pChSel = $("printPreviewChapter");
  if (pChSel && state.book && state.book.chapters) {
    pChSel.innerHTML = "";
    state.book.chapters.forEach((ch) => {
      const opt = document.createElement("option");
      opt.value = ch.file;
      opt.textContent = ch.title ? `${ch.title} (${ch.file})` : ch.file;
      pChSel.appendChild(opt);
    });
    if (currentFile && state.book.chapters.some((c) => c.file === currentFile)) {
      pChSel.value = currentFile;
    } else if (state.book.chapters.length > 0) {
      pChSel.value = state.book.chapters[0].file;
    }
    if (!pChSel.dataset.bound) {
      pChSel.dataset.bound = "1";
      pChSel.addEventListener("change", () => {
        updateStyleSample();
      });
    }
  }

  const btnViewPrint = $("btnOpenViewPrint");
  if (btnViewPrint) {
    if (!btnViewPrint.dataset.bound) {
      btnViewPrint.dataset.bound = "1";
      btnViewPrint.addEventListener("click", () => {
        window.open("/api/viewprint/", "_blank", "noopener");
      });
    }
    try {
      const testVp = await fetch("/api/viewprint/", { method: "HEAD" });
      btnViewPrint.style.display = testVp.ok ? "inline-block" : "none";
    } catch {
      btnViewPrint.style.display = "none";
    }
  }

  const sel = $("bookStyle");
  if (sel) {
    if (!sel.options.length) {
      try {
        const { styles } = await api("/api/styles");
        styles.forEach((s) => sel.appendChild(new Option(s.name, s.id)));
      } catch { /* resta vuoto */ }
      sel.addEventListener("change", async () => {
        try {
          const res = await api("/api/setstyle", {
            method: "POST", body: JSON.stringify({ style: sel.value }),
          });
          state.book = res.book;
          await refreshStyle();
          renderPreview();
          initStyleMenu();
        } catch (e) { showModal("Errore", String(e), [["Chiudi", hideModal]]); }
        updateStyleSample();
      });
    }
    sel.value = (state.book && state.book.style) || "classico";
  }

  const opSel = $("bookOpening");
  if (opSel) {
    opSel.value = (state.book && state.book.opening) ? state.book.opening : "dropcap";
    if (!opSel.dataset.bound) {
      opSel.dataset.bound = "1";
      opSel.addEventListener("change", async () => {
        await selectOpening(opSel.value);
        updateStyleSample();
      });
    }
  }

  const fsel = $("bodyFont");
  if (fsel) {
    if (!fsel.options.length) {
      try {
        const { fonts } = await api("/api/bodyfonts");
        fonts.forEach((f) => fsel.appendChild(new Option(f.name, f.id)));
      } catch { /* resta vuoto */ }
      if (!fsel.dataset.bound) {
        fsel.dataset.bound = "1";
        fsel.addEventListener("change", async () => {
          try {
            const res = await api("/api/setfont", {
              method: "POST", body: JSON.stringify({ font: fsel.value }),
            });
            state.book = res.book;
            await refreshStyle();
            renderPreview();
          } catch (e) { showModal("Errore", String(e), [["Chiudi", hideModal]]); }
          updateStyleSample();
        });
      }
    }
    fsel.value = (state.book && state.book.font) || "";
  }

  const sbSel = $("sceneBreak");
  if (sbSel) {
    if (!sbSel.options.length) {
      sbSel.appendChild(new Option(t("sb_asterisks"), "asterischi"));
      sbSel.appendChild(new Option(t("sb_fleuron"), "fleuron"));
      sbSel.appendChild(new Option(t("sb_lozenge"), "losanga"));
      sbSel.appendChild(new Option(t("sb_line"), "linea"));
      if (!sbSel.dataset.bound) {
        sbSel.dataset.bound = "1";
        sbSel.addEventListener("change", async () => {
          try {
            const res = await api("/api/setscenebreak", {
              method: "POST", body: JSON.stringify({ scenebreak: sbSel.value }),
            });
            state.book = res.book;
            await refreshStyle();
            renderPreview();
          } catch (e) { showModal("Errore", String(e), [["Chiudi", hideModal]]); }
          updateStyleSample();
        });
      }
    }
    sbSel.value = (state.book && state.book.scenebreak) || "asterischi";
  }

  await refreshStyle();
  await updateStyleSample();
  // stima pagine automatica dai parole totali
  try {
    const st = await api("/api/stats");
    $("pages").placeholder = t("pages_est_ph", {
      pages: st.pages_est,
      words: st.words.toLocaleString(currentLang),
    });
    if (!$("pages").value) $("pages").value = st.pages_est;
  } catch { /* niente */ }
}

async function updateStyleSample() {
  const requestId = ++styleSampleRequestId;
  const sel = $("bookStyle"), fsel = $("bodyFont"), opSel = $("bookOpening");
  let css = "";
  if (sel && sel.value && sel.value !== "classico") {
    try {
      css += await (await fetch("/api/stylecss?id=" + encodeURIComponent(sel.value))).text();
    } catch { css = ""; }
  }
  if (fsel && fsel.value) {
    try {
      css += await (await fetch("/api/fontcss?family=" + encodeURIComponent(fsel.value))).text();
    } catch { /* niente */ }
  }
  const sb = (state.book && state.book.scenebreak) || ($("sceneBreak") && $("sceneBreak").value) || "asterischi";
  try {
    css += await (await fetch("/api/scenebreakcss?id=" + encodeURIComponent(sb))).text();
  } catch { /* niente */ }

  const pChSel = $("printPreviewChapter");
  const targetFile = (pChSel && pChSel.value) || currentFile || (state.book && state.book.chapters && state.book.chapters[0] ? state.book.chapters[0].file : "");

  let rawContent = "";
  if (targetFile && targetFile === currentFile && ta) {
    rawContent = ta.value;
  } else if (targetFile) {
    try {
      const res = await api("/api/chapter?file=" + encodeURIComponent(targetFile));
      rawContent = res.content || "";
    } catch {
      rawContent = "";
    }
  }

  const curCh = (state.book && state.book.chapters) ? state.book.chapters.find((x) => x.file === targetFile) : null;
  const chType = (curCh && curCh.type) || "chapter";
  const isFront = (chType === "dedication" || chType === "epigraph");
  const chTitle = curCh ? (curCh.title || targetFile) : "";

  let clean = rawContent.replace(/^---\n[\s\S]*?\n---\n/, "");
  let inner = "";
  if (clean.trim()) {
    inner = marked.parse(formatMarkdownForBook(clean));
  } else {
    inner = '<p style="color:var(--muted);font-style:italic;">' + esc(t("preview_empty")) + '</p>';
  }

  inner = sanitizeHTML(inner);

  const op = (opSel && opSel.value) || (state.book && state.book.opening) || "dropcap";
  if (!isFront) {
    if (op === "smallcaps") {
      inner = inner.replace(/<p>([“"‘'«]*)([\p{L}\p{N}]+(?:\s+[\p{L}\p{N}]+){0,2})(.*?)<\/p>/u,
        '<p class="first-para">$1<span class="first-phrase">$2</span>$3</p>');
    } else if (op === "none") {
      inner = inner.replace(/<p>/, '<p class="first-para">');
    } else {
      inner = inner.replace(/<p>([“"‘'«]*)(\p{L})(.*?)<\/p>/u, (m, p1, p2, p3) => {
        let cls = "dropcap";
        const up = p2.toUpperCase();
        if (up === "I" || up === "Ì" || up === "Í" || up === "Î") cls = "dropcap dropcap-i";
        else if (up === "J") cls = "dropcap dropcap-j";
        return `<p class="first-para">${p1}<span class="${cls}">${p2}</span>${p3}</p>`;
      });
    }
  }

  let artClass = "preview";
  if (chType === "dedication") artClass += " preview-dedication";
  else if (chType === "epigraph") artClass += " preview-epigraph";
  else if (chType === "about-author") artClass += " preview-about-author";

  const hasH1 = /<h[12][^>]*>/i.test(inner);
  const titleHtml = (!hasH1 && chTitle && !isFront) ? '<h1 class="chtitle">' + esc(chTitle) + '</h1>' : "";

  if (requestId !== styleSampleRequestId) return;
  const darkSampleStyle = isDarkMode ? "html, body { background: #181818 !important; color: #f0ede6 !important; } .preview { background: #181818 !important; color: #f0ede6 !important; } h1, h2, h3, .chtitle, p, blockquote, .dropcap { color: #f0ede6 !important; }" : "";
  $("styleSample").srcdoc =
    '<!doctype html><html><head><base href="/"><style>' + PREVIEW_BASE + '</style>' +
    '<style>' + css + darkSampleStyle + '</style></head><body>' +
    '<article class="' + artClass + '">' + titleHtml + inner + '</article></body></html>';
}

async function pickPrintDir() {
  const dir = await chooseDir(t("pick_print_dir_title"));
  if (!dir) return;
  customPrintDir = dir;
  printConfigOutDir = dir;
  updatePrintDestinationLabel();
}

async function printModalGo() {
  const trim = $("trim").value;
  const pages = parseInt($("pages").value, 10) || 0;
  const bleed = $("bleed").checked;
  $("printModal").classList.add("hidden");
  runBuild("print", { trim, pages, bleed, outdir: printConfigOutDir });
}

/* ------------------------------------------------------------ menu stili & tipografia */

let styleNames = {};

function styleLabel() {
  const cur = state.book ? (state.book.style || "classico") : "classico";
  const name = styleNames[cur] || cur;
  if ($("btnStyle")) $("btnStyle").textContent = t("btn_style") + name + " ▾";
  if ($("typographyLabel")) {
    $("typographyLabel").textContent = (t("typography_label") || "Tipografia") + ": " + name;
  }
}

async function initStyleMenu() {
  const list = $("styleList");
  const typoList = $("typographyStyleItems");
  if (list) list.innerHTML = "";
  if (typoList) typoList.innerHTML = "";
  try {
    const { styles } = await api("/api/styles");
    styleNames = {};
    styles.forEach((s) => { styleNames[s.id] = s.name; });
    const cur = state.book ? (state.book.style || "classico") : "classico";
    styles.forEach((s) => {
      if (list) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "item";
        b.innerHTML = esc(s.name) + (s.id === cur ? ' <span class="check">✓</span>' : "");
        b.addEventListener("click", () => { hideStyleMenu(); hideTypographyMenu(); selectStyle(s.id); });
        list.appendChild(b);
      }
      if (typoList) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "item" + (s.id === cur ? " active" : "");
        b.innerHTML = `<span>${esc(s.name)}</span>` + (s.id === cur ? ' <span class="check">✓</span>' : "");
        b.addEventListener("click", () => { hideTypographyMenu(); hideStyleMenu(); selectStyle(s.id); });
        typoList.appendChild(b);
      }
    });
  } catch { /* niente */ }
  styleLabel();
}

const hideStyleMenu = () => $("styleList")?.classList.add("hidden");
const hideTypographyMenu = () => $("typographyList")?.classList.add("hidden");
const hideExportMenu = () => $("exportList")?.classList.add("hidden");

async function selectStyle(id) {
  try {
    const res = await api("/api/setstyle", {
      method: "POST", body: JSON.stringify({ style: id }),
    });
    state.book = res.book;
    await refreshStyle();
    renderPreview();
    initStyleMenu();
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

/* -------------------------------------------------- menu inizio capitolo */

function getOpeningOptions() {
  return [
    { id: "dropcap", name: t("opening_dropcap") },
    { id: "smallcaps", name: t("opening_smallcaps") },
    { id: "none", name: t("opening_none") },
  ];
}

function openingLabel() {
  const cur = (state.book && state.book.opening) ? state.book.opening : "dropcap";
  const item = getOpeningOptions().find((o) => o.id === cur);
  if ($("btnOpening")) $("btnOpening").textContent = t("btn_opening") + (item ? item.name : t("opening_dropcap")) + " ▾";
}

function initOpeningMenu() {
  const list = $("openingList");
  const typoList = $("typographyOpeningItems");
  if (list) list.innerHTML = "";
  if (typoList) typoList.innerHTML = "";
  const cur = (state.book && state.book.opening) ? state.book.opening : "dropcap";
  getOpeningOptions().forEach((o) => {
    if (list) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "item";
      b.innerHTML = esc(o.name) + (o.id === cur ? ' <span class="check">✓</span>' : "");
      b.addEventListener("click", () => { hideOpeningMenu(); hideTypographyMenu(); selectOpening(o.id); });
      list.appendChild(b);
    }
    if (typoList) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "item" + (o.id === cur ? " active" : "");
      b.innerHTML = `<span>${esc(o.name)}</span>` + (o.id === cur ? ' <span class="check">✓</span>' : "");
      b.addEventListener("click", () => { hideTypographyMenu(); hideOpeningMenu(); selectOpening(o.id); });
      typoList.appendChild(b);
    }
  });
  openingLabel();
  initChapterStartMenu();
  initRunningHeadsMenu();
  initFrontMatterNumbersMenu();
}

/* Inizio capitolo in stampa: `chapterstart: right` fa iniziare capitoli e
 * sezioni principali su pagina dispari (recto); `any` e' il default. */
function getChapterStartOptions() {
  return [
    { id: "any", name: t("chapterstart_any") },
    { id: "right", name: t("chapterstart_right") },
  ];
}

function initChapterStartMenu() {
  const list = $("typographyChapterStartItems");
  if (!list) return;
  list.innerHTML = "";
  const cur = (state.book && state.book.chapterstart === "right") ? "right" : "any";
  getChapterStartOptions().forEach((o) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "item" + (o.id === cur ? " active" : "");
    b.innerHTML = `<span>${esc(o.name)}</span>` + (o.id === cur ? ' <span class="check">✓</span>' : "");
    b.addEventListener("click", () => { hideTypographyMenu(); hideOpeningMenu(); selectChapterStart(o.id); });
    list.appendChild(b);
  });
}

async function selectChapterStart(id) {
  try {
    const res = await api("/api/setchapterstart", {
      method: "POST", body: JSON.stringify({ chapterstart: id }),
    });
    state.book = res.book;
    renderPreview();
    initChapterStartMenu();
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

/* Testatine in stampa: `runningheads: true` mette l'autore sulle pagine
 * pari (sinistra) e il titolo del capitolo su quelle dispari (destra). */
function initRunningHeadsMenu() {
  const list = $("typographyRunningHeadsItems");
  if (!list) return;
  list.innerHTML = "";
  const cur = !!(state.book && state.book.runningheads);
  [[false, "runningheads_off"], [true, "runningheads_on"]].forEach(([id, key]) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "item" + (cur === id ? " active" : "");
    b.innerHTML = `<span>${esc(t(key))}</span>` + (cur === id ? ' <span class="check">✓</span>' : "");
    b.addEventListener("click", () => { hideTypographyMenu(); hideOpeningMenu(); selectRunningHeads(id); });
    list.appendChild(b);
  });
}

async function selectRunningHeads(on) {
  try {
    const res = await api("/api/setrunningheads", {
      method: "POST", body: JSON.stringify({ runningheads: on }),
    });
    state.book = res.book;
    renderPreview();
    initRunningHeadsMenu();
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

/* Numeri delle pagine iniziali: `frontmatternumbers: roman` numera le
 * pagine iniziali in romano e fa ripartire il corpo da 1; `none` e' il
 * comportamento attuale (conteggio continuo, senza numeri nel frontmatter). */
function initFrontMatterNumbersMenu() {
  const list = $("typographyFrontMatterItems");
  if (!list) return;
  list.innerHTML = "";
  const cur = (state.book && state.book.frontmatternumbers === "roman") ? "roman" : "none";
  [["none", "frontmatternumbers_none"], ["roman", "frontmatternumbers_roman"]].forEach(([id, key]) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "item" + (cur === id ? " active" : "");
    b.innerHTML = `<span>${esc(t(key))}</span>` + (cur === id ? ' <span class="check">✓</span>' : "");
    b.addEventListener("click", () => { hideTypographyMenu(); hideOpeningMenu(); selectFrontMatterNumbers(id); });
    list.appendChild(b);
  });
}

async function selectFrontMatterNumbers(id) {
  try {
    const res = await api("/api/setfrontmatternumbers", {
      method: "POST", body: JSON.stringify({ frontmatternumbers: id }),
    });
    state.book = res.book;
    renderPreview();
    initFrontMatterNumbersMenu();
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

const hideOpeningMenu = () => $("openingList").classList.add("hidden");

async function selectOpening(id) {
  try {
    const res = await api("/api/setopening", {
      method: "POST", body: JSON.stringify({ opening: id }),
    });
    state.book = res.book;
    renderPreview();
    initOpeningMenu();
    if ($("bookOpening")) $("bookOpening").value = id;
    if (!$("printModal").classList.contains("hidden")) updateStyleSample();
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

