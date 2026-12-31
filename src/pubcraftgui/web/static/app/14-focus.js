/* ----------------------------------------------------------------- theme */
let isDarkMode = false;
try {
  isDarkMode = localStorage.getItem("pubcraft.theme") === "dark";
} catch {}

function updateThemeUI() {
  document.body.classList.toggle("dark-mode", isDarkMode);
  document.documentElement.classList.toggle("dark-mode", isDarkMode);

  const topbarThemeBtn = $("btnToggleTheme");
  if (topbarThemeBtn) {
    topbarThemeBtn.title = t("theme_toggle_title");
    topbarThemeBtn.setAttribute("aria-label", t("theme_toggle_title"));
    const label = $("themeToggleLabel");
    if (label) {
      label.textContent = isDarkMode ? t("theme_light") : t("theme_dark");
    }
    const icon = $("themeToggleIcon");
    if (icon) {
      icon.textContent = isDarkMode ? "☀️" : "🌙";
    }
    topbarThemeBtn.classList.toggle("active", isDarkMode);
  }

  const focusThemeBtn = $("btnFocusTheme");
  if (focusThemeBtn) {
    focusThemeBtn.title = t("theme_toggle_title");
    focusThemeBtn.classList.toggle("active", isDarkMode);
    const hudLabel = $("focusThemeLabel");
    if (hudLabel) {
      hudLabel.textContent = isDarkMode ? "☀️ " + t("theme_light") : "🌙 " + t("theme_dark");
    }
  }

  if (typeof renderPreview === "function" && state && state.vault && currentFile) {
    renderPreview();
  }
}

function applyTheme(dark) {
  isDarkMode = !!dark;
  try {
    localStorage.setItem("pubcraft.theme", isDarkMode ? "dark" : "light");
  } catch {}
  updateThemeUI();
}

function toggleTheme() {
  applyTheme(!isDarkMode);
}

function initTheme() {
  try {
    isDarkMode = localStorage.getItem("pubcraft.theme") === "dark";
  } catch {}
  updateThemeUI();
}

/* -------------------------------- Modalità Non Disturbo (Focus / Typewriter Mode) */

let isFocusMode = false;
let focusTypewriter = false;
let isSuperFocus = false;
let focusDimMode = "off"; // "off" | "sentence" | "paragraph"
try {
  focusTypewriter = localStorage.getItem("pubcraft.focusTypewriter") === "1";
  isSuperFocus = localStorage.getItem("pubcraft.superFocus") === "1";
  focusDimMode = localStorage.getItem("pubcraft.focusDimMode") || "off";
  if (!["off", "sentence", "paragraph"].includes(focusDimMode)) {
    focusDimMode = "off";
  }
} catch {}
let hudDimTimer = null;
let mirrorDiv = null;
let centerScrollRaf = null;

function getFocusRange(text, sel, mode) {
  if (!text || text.length === 0) return [0, 0];
  const clampedSel = Math.max(0, Math.min(sel, text.length));

  if (mode === "paragraph") {
    // Cerca inizio del paragrafo (separato da doppio a capo o inizio testo)
    const before = text.slice(0, clampedSel);
    const prevBreak = before.lastIndexOf("\n\n");
    const start = prevBreak === -1 ? 0 : prevBreak + 2;

    // Cerca fine del paragrafo
    const after = text.slice(clampedSel);
    const nextBreak = after.indexOf("\n\n");
    const end = nextBreak === -1 ? text.length : clampedSel + nextBreak;
    return [start, end];
  }

  if (mode === "sentence") {
    // Determina prima il paragrafo contenitore
    const beforePara = text.slice(0, clampedSel);
    const prevBreak = beforePara.lastIndexOf("\n\n");
    const pStart = prevBreak === -1 ? 0 : prevBreak + 2;

    const afterPara = text.slice(clampedSel);
    const nextBreak = afterPara.indexOf("\n\n");
    const pEnd = nextBreak === -1 ? text.length : clampedSel + nextBreak;

    const paraText = text.slice(pStart, pEnd);
    const relSel = clampedSel - pStart;

    // Isola la frase all'interno del paragrafo
    const re = /[^.!?\n]+(?:[.!?]+(?=[\s\n]|$)|[\n]|$)/g;
    let match;
    let sStart = 0;
    let sEnd = paraText.length;
    while ((match = re.exec(paraText)) !== null) {
      const matchEnd = match.index + match[0].length;
      if (relSel >= match.index && relSel <= matchEnd) {
        sStart = match.index;
        sEnd = matchEnd;
        break;
      }
    }
    return [pStart + sStart, pStart + sEnd];
  }

  return [0, text.length];
}

function renderFocusDimming() {
  const backdrop = $("focusBackdrop");
  if (!backdrop) return;
  if (!isFocusMode || focusDimMode === "off") {
    document.body.classList.remove("focus-dim-active");
    backdrop.innerHTML = "";
    return;
  }

  document.body.classList.add("focus-dim-active");
  const val = ta.value || "";
  const sel = ta.selectionStart || 0;
  const [start, end] = getFocusRange(val, sel, focusDimMode);

  const before = val.slice(0, start);
  const current = val.slice(start, end);
  const after = val.slice(end);

  let html = `<span class="focus-dimmed">${esc(before)}</span>` +
             `<span class="focus-current">${esc(current)}</span>` +
             `<span class="focus-dimmed">${esc(after)}</span>`;
  if (val.endsWith("\n")) {
    html += "<br>";
  }
  backdrop.innerHTML = html;
  backdrop.scrollTop = ta.scrollTop;
}

function cycleFocusDim() {
  if (focusDimMode === "off") {
    focusDimMode = "sentence";
  } else if (focusDimMode === "sentence") {
    focusDimMode = "paragraph";
  } else {
    focusDimMode = "off";
  }
  try {
    localStorage.setItem("pubcraft.focusDimMode", focusDimMode);
  } catch {}
  document.body.classList.toggle("focus-dim-active", focusDimMode !== "off");
  updateFocusHud();
  renderFocusDimming();
  pokeFocusHud();
  ta.focus();
}

function enterFocusMode() {
  if (!state.book || !currentFile) return;
  isFocusMode = true;
  document.body.classList.add("focus-mode");
  document.body.classList.toggle("focus-typewriter", focusTypewriter);
  document.body.classList.toggle("focus-super-focus", isSuperFocus);
  document.body.classList.toggle("focus-dim-active", focusDimMode !== "off");

  $("focusHud")?.classList.remove("hidden");
  updateFocusHud();
  pokeFocusHud();
  if (focusDimMode !== "off") {
    renderFocusDimming();
  }

  if (!document.fullscreenElement && document.documentElement.requestFullscreen) {
    document.documentElement.requestFullscreen().catch(() => {});
  }

  ta.focus();
  if (isSuperFocus) {
    setTimeout(() => centerActiveLine(true), 60);
  }
}

function exitFocusMode() {
  isFocusMode = false;
  document.body.classList.remove("focus-mode", "focus-typewriter", "focus-super-focus", "focus-dim-active");
  $("focusHud")?.classList.add("hidden");
  $("editorToolbar")?.classList.remove("hud-dimmed");
  const backdrop = $("focusBackdrop");
  if (backdrop) backdrop.innerHTML = "";

  if (document.fullscreenElement && document.exitFullscreen) {
    document.exitFullscreen().catch(() => {});
  }

  ta.focus();
}

function toggleFocusMode() {
  if (isFocusMode) {
    exitFocusMode();
  } else {
    enterFocusMode();
  }
}

function toggleFocusFont() {
  focusTypewriter = !focusTypewriter;
  try { localStorage.setItem("pubcraft.focusTypewriter", focusTypewriter ? "1" : "0"); } catch {}
  document.body.classList.toggle("focus-typewriter", focusTypewriter);
  updateFocusHud();
  pokeFocusHud();
  if (focusDimMode !== "off") {
    renderFocusDimming();
  }
  ta.focus();
  if (isSuperFocus) {
    setTimeout(() => centerActiveLine(true), 60);
  }
}

function toggleSuperFocus() {
  isSuperFocus = !isSuperFocus;
  try { localStorage.setItem("pubcraft.superFocus", isSuperFocus ? "1" : "0"); } catch {}
  document.body.classList.toggle("focus-super-focus", isSuperFocus);
  updateFocusHud();
  pokeFocusHud();
  ta.focus();
  if (isSuperFocus) {
    setTimeout(() => centerActiveLine(true), 60);
  }
}

function updateFocusChapterSelect() {
  const sel = $("focusChapterSelect");
  if (!sel || !state.book || !Array.isArray(state.book.chapters)) return;
  const currentVal = currentFile;
  sel.innerHTML = "";
  state.book.chapters.forEach((ch, idx) => {
    const opt = document.createElement("option");
    opt.value = ch.file;
    const num = idx + 1;
    const name = ch.title || `${t("chapter")} ${num}`;
    opt.textContent = `${num}. ${name}`;
    if (ch.file === currentVal) opt.selected = true;
    sel.appendChild(opt);
  });
}

async function handleFocusChapterSelect(e) {
  const targetFile = e.target.value;
  if (!targetFile || targetFile === currentFile) return;
  if (dirty) {
    await flushSave();
  }
  await openChapter(targetFile);
  pokeFocusHud();
  updateFocusHud();
  if (focusDimMode !== "off") {
    renderFocusDimming();
  }
  ta.focus();
  if (isSuperFocus) {
    setTimeout(() => centerActiveLine(true), 120);
  }
}

function updateFocusHud() {
  if (!isFocusMode) return;
  const chTitle = $("curName")?.textContent || currentTitle || t("untitled");
  if ($("focusChapterTitle")) $("focusChapterTitle").textContent = chTitle;
  updateFocusChapterSelect();

  if ($("focusWordCount")) $("focusWordCount").textContent = $("wordCount")?.textContent || "0 parole";
  if ($("focusSaveStatus")) $("focusSaveStatus").textContent = $("saveState")?.textContent || "";
  if ($("focusFontLabel")) {
    $("focusFontLabel").textContent = focusTypewriter ? t("focus_font_serif") : t("focus_font_typewriter");
  }
  if ($("focusDimLabel")) {
    if (focusDimMode === "sentence") {
      $("focusDimLabel").textContent = t("focus_dim_sentence");
    } else if (focusDimMode === "paragraph") {
      $("focusDimLabel").textContent = t("focus_dim_paragraph");
    } else {
      $("focusDimLabel").textContent = t("focus_dim_off");
    }
  }
  $("btnFocusDim")?.classList.toggle("active", focusDimMode !== "off");
  if ($("superFocusLabel")) {
    $("superFocusLabel").textContent = isSuperFocus ? t("focus_super_focus_on") : t("focus_super_focus_off");
  }
  $("btnSuperFocus")?.classList.toggle("active", isSuperFocus);
  if ($("focusThemeLabel")) {
    $("focusThemeLabel").textContent = isDarkMode ? "☀️ " + t("theme_light") : "🌙 " + t("theme_dark");
  }
  $("btnFocusTheme")?.classList.toggle("active", isDarkMode);
}

function pokeFocusHud() {
  if (!isFocusMode) return;
  const hud = $("focusHud");
  const tb = $("editorToolbar");
  if (hud) hud.classList.remove("hud-dimmed");
  if (tb) tb.classList.remove("hud-dimmed");
  clearTimeout(hudDimTimer);
  hudDimTimer = setTimeout(() => {
    if (isFocusMode) {
      if (!hud?.matches(":hover")) hud?.classList.add("hud-dimmed");
      if (!tb?.matches(":hover")) tb?.classList.add("hud-dimmed");
    }
  }, 2600);
}

function getCaretOffsetY() {
  if (!mirrorDiv) {
    mirrorDiv = document.createElement("div");
    mirrorDiv.id = "taCaretMirror";
    mirrorDiv.style.visibility = "hidden";
    mirrorDiv.style.position = "absolute";
    mirrorDiv.style.pointerEvents = "none";
    mirrorDiv.style.top = "-99999px";
    mirrorDiv.style.left = "-99999px";
    document.body.appendChild(mirrorDiv);
  }
  const st = window.getComputedStyle(ta);
  mirrorDiv.style.fontFamily = st.fontFamily;
  mirrorDiv.style.fontSize = st.fontSize;
  mirrorDiv.style.lineHeight = st.lineHeight;
  mirrorDiv.style.letterSpacing = st.letterSpacing;
  mirrorDiv.style.fontWeight = st.fontWeight;
  mirrorDiv.style.width = ta.clientWidth + "px";
  mirrorDiv.style.paddingLeft = st.paddingLeft;
  mirrorDiv.style.paddingRight = st.paddingRight;
  mirrorDiv.style.boxSizing = "border-box";
  mirrorDiv.style.whiteSpace = "pre-wrap";
  mirrorDiv.style.wordBreak = "break-word";

  const sel = ta.selectionStart || 0;
  const before = ta.value.substring(0, sel);
  mirrorDiv.textContent = before;
  const caretMarker = document.createElement("span");
  caretMarker.textContent = "X";
  mirrorDiv.appendChild(caretMarker);
  return caretMarker.offsetTop;
}

function centerActiveLine(smooth = false) {
  if (!isFocusMode || !isSuperFocus) return;
  cancelAnimationFrame(centerScrollRaf);
  centerScrollRaf = requestAnimationFrame(() => {
    const caretY = getCaretOffsetY();
    const currentScroll = ta.scrollTop;
    if (Math.abs(currentScroll - caretY) > 2) {
      if (smooth) {
        ta.scrollTo({ top: caretY, behavior: "smooth" });
      } else {
        ta.scrollTop = caretY;
      }
    }
    const bd = $("focusBackdrop");
    if (bd && isFocusMode && focusDimMode !== "off") {
      bd.scrollTop = ta.scrollTop;
    }
  });
}

function keepTypewriterCaretCentered() {
  if (!isFocusMode) return;
  if (isSuperFocus) {
    centerActiveLine(false);
  }
}

