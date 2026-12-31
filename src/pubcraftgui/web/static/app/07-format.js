/* -------------------------------------------------- strumenti di scrittura */

function replaceRange(el, start, end, text, selectStart, selectEnd) {
  el.focus();
  let replaced = false;
  el.setSelectionRange(start, end);
  try {
    replaced = document.execCommand("insertText", false, text);
  } catch (_) {}
  if (!replaced) {
    el.setRangeText(text, start, end, "preserve");
  }
  if (typeof selectStart === "number" && typeof selectEnd === "number") {
    el.setSelectionRange(selectStart, selectEnd);
  }
  el.dispatchEvent(new Event("input", { bubbles: true }));
}

function getLineBounds(text, start, end) {
  const lineStart = text.lastIndexOf("\n", start - 1) + 1;
  let lineEnd = text.indexOf("\n", end);
  if (lineEnd === -1) lineEnd = text.length;
  return { lineStart, lineEnd };
}

function prefixCurrentLines(text, start, end, prefix) {
  const { lineStart, lineEnd } = getLineBounds(text, start, end);
  const chunk = text.substring(lineStart, lineEnd);
  const lines = chunk.split("\n");
  const allPrefixed = lines.length > 0 && lines.every(l => l.startsWith(prefix));
  const newLines = lines.map(l => {
    if (allPrefixed) {
      return l.substring(prefix.length);
    }
    const cleaned = l.replace(/^(#{1,4}\s+|>\s+|-\s+|\d+\.\s+)/, "");
    return prefix + cleaned;
  });
  return newLines.join("\n");
}

function prefixNumberLines(text, start, end) {
  const { lineStart, lineEnd } = getLineBounds(text, start, end);
  const chunk = text.substring(lineStart, lineEnd);
  const lines = chunk.split("\n");
  const allNumbered = lines.length > 0 && lines.every(l => /^\d+\.\s+/.test(l));
  const newLines = lines.map((l, i) => {
    if (allNumbered) {
      return l.replace(/^\d+\.\s+/, "");
    }
    const cleaned = l.replace(/^(#{1,4}\s+|>\s+|-\s+|\d+\.\s+)/, "");
    return `${i + 1}. ${cleaned}`;
  });
  return newLines.join("\n");
}

// Inserisce un blocco Markdown (tabella, interruzione di scena) su righe
// proprie dopo la riga corrente, senza sostituire un'eventuale selezione.
// Sostituire la selezione è corretto per il markup inline (grassetto, link),
// non per un blocco: dopo un incolla-immagine il segnaposto della didascalia
// resta selezionato, e una tabella inserita lì finirebbe dentro l'alt del tag
// immagine (foto distrutta e tabella non riconosciuta dall'anteprima).
function insertBlockAfterCurrentLine(md, selectText) {
  const value = ta.value;
  const anchor = ta.selectionEnd !== undefined ? ta.selectionEnd : value.length;
  let lineEnd = value.indexOf("\n", anchor);
  if (lineEnd === -1) lineEnd = value.length;
  const before = value.slice(0, lineEnd);
  const sep = before.length === 0 ? "" : (before.endsWith("\n") ? "\n" : "\n\n");
  const block = md.replace(/^\n+/, "").replace(/\n+$/, "") + "\n";
  const text = sep + block;
  const idx = selectText ? text.indexOf(selectText) : -1;
  const selStart = idx >= 0 ? lineEnd + idx : lineEnd + text.length;
  const selEnd = idx >= 0 ? selStart + selectText.length : selStart;
  replaceRange(ta, lineEnd, lineEnd, text, selStart, selEnd);
}

function applyFormatting(action) {
  if (isProjectSwitching || isBuilding || isLoadingChapter || ta.readOnly || !currentFile) return;

  const start = ta.selectionStart;
  const end = ta.selectionEnd;
  const val = ta.value;
  const selectedText = val.substring(start, end);

  let replacement = "";
  let newCursorStart = start;
  let newCursorEnd = end;

  switch (action) {
    case "bold":
      if (start >= 2 && end <= val.length - 2 && val.substring(start - 2, start) === "**" && val.substring(end, end + 2) === "**") {
        replaceRange(ta, start - 2, end + 2, selectedText, start - 2, end - 2);
        return;
      }
      if (selectedText.startsWith("**") && selectedText.endsWith("**") && selectedText.length >= 4) {
        replacement = selectedText.slice(2, -2);
        replaceRange(ta, start, end, replacement, start, start + replacement.length);
        return;
      }
      replacement = `**${selectedText || ""}**`;
      newCursorStart = selectedText ? start : start + 2;
      newCursorEnd = selectedText ? start + replacement.length : start + 2;
      replaceRange(ta, start, end, replacement, newCursorStart, newCursorEnd);
      return;

    case "italic":
      if (start >= 1 && end <= val.length - 1 && val[start - 1] === "*" && val[end] === "*" && (start < 2 || val[start - 2] !== "*") && (end >= val.length - 1 || val[end + 1] !== "*")) {
        replaceRange(ta, start - 1, end + 1, selectedText, start - 1, end - 1);
        return;
      }
      if (selectedText.startsWith("*") && selectedText.endsWith("*") && selectedText.length >= 2 && !selectedText.startsWith("**")) {
        replacement = selectedText.slice(1, -1);
        replaceRange(ta, start, end, replacement, start, start + replacement.length);
        return;
      }
      replacement = `*${selectedText || ""}*`;
      newCursorStart = selectedText ? start : start + 1;
      newCursorEnd = selectedText ? start + replacement.length : start + 1;
      replaceRange(ta, start, end, replacement, newCursorStart, newCursorEnd);
      return;

    case "h1":
      replacement = prefixCurrentLines(val, start, end, "# ");
      break;

    case "h2":
      replacement = prefixCurrentLines(val, start, end, "## ");
      break;

    case "h3":
      replacement = prefixCurrentLines(val, start, end, "### ");
      break;

    case "quote":
      replacement = prefixCurrentLines(val, start, end, "> ");
      break;

    case "ul":
      replacement = prefixCurrentLines(val, start, end, "- ");
      break;

    case "ol":
      replacement = prefixNumberLines(val, start, end);
      break;

    case "break":
      insertBlockAfterCurrentLine("***\n", null);
      return;

    case "link":
      if (selectedText) {
        replacement = `[${selectedText}](https://)`;
        newCursorStart = start + selectedText.length + 3;
        newCursorEnd = newCursorStart + 8;
      } else {
        replacement = `[testo](https://)`;
        newCursorStart = start + 1;
        newCursorEnd = start + 6;
      }
      break;
  }

  if (action === "h1" || action === "h2" || action === "h3" || action === "quote" || action === "ul" || action === "ol") {
    const lineInfo = getLineBounds(val, start, end);
    replaceRange(ta, lineInfo.lineStart, lineInfo.lineEnd, replacement, lineInfo.lineStart, lineInfo.lineStart + replacement.length);
  } else {
    replaceRange(ta, start, end, replacement, newCursorStart, newCursorEnd);
  }
}

async function uploadAndInsertImage(file) {
  if (!file || !state || !state.vault) {
    showModal(t("modal_error"), "Apri prima una cartella libro per inserire immagini.", [[t("modal_close"), hideModal]]);
    return;
  }
  const curVault = state.vault;
  const targetFile = currentFile;
  const targetRevision = saveRevision;
  const start = ta.selectionStart;
  const end = ta.selectionEnd;
  const placeholder = ta.value.substring(start, end).trim() || "Didascalia";

  const formData = new FormData();
  formData.append("image", file, file.name || "immagine.png");

  try {
    const res = await fetch("/api/uploadimage", {
      method: "POST",
      headers: {
        "X-PubCraft-Vault": curVault,
      },
      body: formData,
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || res.statusText);
    }
    const data = await res.json();
    if (!data.filename) throw new Error("Caricamento fallito");

    // Verifica che né il vault né il capitolo siano cambiati durante l'upload asincrono
    if (!state || state.vault !== curVault) {
      console.warn("Upload completato ma vault cambiato: inserimento markdown omesso.");
      return;
    }
    if (currentFile !== targetFile) {
      console.warn("Upload completato ma capitolo cambiato durante l'upload: inserimento markdown omesso.");
      return;
    }

    const curStart = (ta.selectionStart !== undefined && saveRevision === targetRevision) ? start : ta.selectionStart;
    const curEnd = (ta.selectionEnd !== undefined && saveRevision === targetRevision) ? end : ta.selectionEnd;
    const md = `![${placeholder}](${data.rel_path || ("images/" + data.filename)})\n`;

    replaceRange(ta, curStart, curEnd, md, curStart + 2, curStart + 2 + placeholder.length);
  } catch (err) {
    showModal(t("modal_error"), "Impossibile inserire l'immagine: " + err.message, [[t("modal_close"), hideModal]]);
  }
}

// Inizializzazione bottoni toolbar scrittura
["tbBold", "tbItalic", "tbH1", "tbH2", "tbH3", "tbQuote", "tbUl", "tbOl", "tbBreak", "tbLink", "tbImage", "tbTable"].forEach(id => {
  $(id)?.addEventListener("mousedown", (e) => e.preventDefault());
});

$("tbBold")?.addEventListener("click", () => applyFormatting("bold"));
$("tbItalic")?.addEventListener("click", () => applyFormatting("italic"));
$("tbH1")?.addEventListener("click", () => applyFormatting("h1"));
$("tbH2")?.addEventListener("click", () => applyFormatting("h2"));
$("tbH3")?.addEventListener("click", () => applyFormatting("h3"));
$("tbQuote")?.addEventListener("click", () => applyFormatting("quote"));
$("tbUl")?.addEventListener("click", () => applyFormatting("ul"));
$("tbOl")?.addEventListener("click", () => applyFormatting("ol"));
$("tbBreak")?.addEventListener("click", () => applyFormatting("break"));
$("tbLink")?.addEventListener("click", () => applyFormatting("link"));
$("tbImage")?.addEventListener("click", () => {
  if (isProjectSwitching || isBuilding || isLoadingChapter || ta.readOnly || !currentFile) return;
  $("tbImageInput")?.click();
});
$("tbImageInput")?.addEventListener("change", async (e) => {
  const file = e.target.files && e.target.files[0];
  if (file) {
    await uploadAndInsertImage(file);
    e.target.value = "";
  }
});

function openTableModal() {
  if (isProjectSwitching || isBuilding || isLoadingChapter || ta.readOnly || !currentFile) return;
  if ($("tableCols")) $("tableCols").value = "2";
  if ($("tableRows")) $("tableRows").value = "3";
  $("tableModal")?.classList.remove("hidden");
  setTimeout(() => {
    $("tableCols")?.focus();
    $("tableCols")?.select();
  }, 50);
}

function hideTableModal() {
  $("tableModal")?.classList.add("hidden");
  ta?.focus();
}

function insertMarkdownTable() {
  let cols = parseInt($("tableCols")?.value, 10);
  let rows = parseInt($("tableRows")?.value, 10);
  if (isNaN(cols) || cols < 1) cols = 2;
  if (cols > 10) cols = 10;
  if (isNaN(rows) || rows < 1) rows = 3;
  if (rows > 50) rows = 50;

  const colPrefix = t("table_col_prefix") || "Colonna";
  const cellPrefix = t("table_cell_prefix") || "Cella";

  let header = "|";
  let sep = "|";
  for (let c = 1; c <= cols; c++) {
    header += ` ${colPrefix} ${c} |`;
    sep += " --- |";
  }
  let md = `\n${header}\n${sep}\n`;
  for (let r = 1; r <= rows; r++) {
    let row = "|";
    for (let c = 1; c <= cols; c++) {
      row += ` ${cellPrefix} ${r}.${c} |`;
    }
    md += `${row}\n`;
  }
  md += "\n";

  hideTableModal();
  insertBlockAfterCurrentLine(md, `${colPrefix} 1`);
}

$("tbTable")?.addEventListener("click", openTableModal);
$("btnTableCancel")?.addEventListener("click", hideTableModal);
$("btnTableInsert")?.addEventListener("click", insertMarkdownTable);
$("tableModal")?.addEventListener("click", (e) => {
  if (e.target === $("tableModal")) hideTableModal();
});
["tableCols", "tableRows"].forEach(id => {
  $(id)?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      insertMarkdownTable();
    } else if (e.key === "Escape") {
      e.preventDefault();
      hideTableModal();
    }
  });
});

// Incolla immagine da appunti
ta.addEventListener("paste", async (e) => {
  if (isProjectSwitching || isBuilding || isLoadingChapter || ta.readOnly || !currentFile) return;
  const items = e.clipboardData && e.clipboardData.items;
  if (!items) return;
  for (const item of items) {
    if (item.type.indexOf("image") !== -1) {
      e.preventDefault();
      const blob = item.getAsFile();
      if (blob) {
        await uploadAndInsertImage(blob);
      }
      return;
    }
  }
});

ta.addEventListener("keydown", (e) => {
  const isCmd = e.metaKey || e.ctrlKey;
  if (!isCmd) return;

  if (e.key === "s" || e.key === "S") {
    e.preventDefault();
    if (isProjectSwitching || isBuilding || isLoadingChapter || ta.readOnly || !currentFile) return;
    saveNow();
  } else if (e.key === "b" || e.key === "B") {
    e.preventDefault();
    applyFormatting("bold");
  } else if (e.key === "i" || e.key === "I") {
    e.preventDefault();
    applyFormatting("italic");
  } else if (e.key === "k" || e.key === "K") {
    if (e.shiftKey) {
      e.preventDefault();
      applyFormatting("link");
      return;
    }
    e.preventDefault();
    toggleCommandPalette();
  }
});

