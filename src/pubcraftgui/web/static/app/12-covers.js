/* ------------------------------------------------------------- copertine */

let covers = [];
let openThumb = null;

async function loadCovers() {
  try {
    const res = await api("/api/covers");
    covers = (res && res.covers) || [];
  } catch { covers = []; }
  renderCovers();
}

function renderCovers() {
  const ul = $("coverList");
  ul.innerHTML = "";
  covers.forEach((c) => {
    const li = document.createElement("li");
    li.dataset.name = c.name;
    const icon = document.createElement("span");
    icon.className = "icon";
    icon.textContent = c.kind === "image" ? "🖼" : c.kind === "other" ? "📄" : "📕";
    const t = document.createElement("span");
    t.className = "t";
    t.textContent = c.name;
    const x = document.createElement("button");
    x.className = "x"; x.textContent = "✕"; x.title = "Sposta in .cestina";
    x.addEventListener("click", (e) => { e.stopPropagation(); deleteCover(c); });
    li.append(icon, t, x);
    li.addEventListener("click", () => toggleThumb(c));
    ul.appendChild(li);
    if (openThumb === c.name) ul.appendChild(thumbRow(c));
  });
}

function toggleThumb(c) {
  openThumb = openThumb === c.name ? null : c.name;
  renderCovers();
}

function thumbRow(c) {
  const row = document.createElement("div");
  row.className = "thumbRow";
  // bottoni
  const actions = document.createElement("div");
  actions.className = "rowactions";
  const btnOpen = document.createElement("button");
  btnOpen.textContent = "Apri";
  btnOpen.addEventListener("click", (e) => {
    e.stopPropagation();
    fetch("/api/opencover", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: c.name }),
    });
  });
  actions.appendChild(btnOpen);
  if (c.kind === "image") {
    const btnEpub = document.createElement("button");
    btnEpub.textContent = "→ EPUB";
    btnEpub.title = "La rende la copertina dell'EPUB Kindle";
    btnEpub.addEventListener("click", (e) => { e.stopPropagation(); useAsEpubCover(c.name); });
    actions.appendChild(btnEpub);
  }
  row.appendChild(actions);
  // anteprima
  const na = (msg) => {
    const d = document.createElement("div");
    d.className = "thumbNA";
    d.textContent = msg;
    row.prepend(d);
  };
  if (c.kind === "image") {
    const img = document.createElement("img");
    img.alt = c.name;
    img.onerror = () => { img.remove(); na("Anteprima non disponibile"); };
    img.src = "/api/covermedia?file=" + encodeURIComponent(c.name);
    row.prepend(img);
  } else if (c.kind === "pdf" && window.pdfjsLib) {
    // PDF: miniatura renderizzata nel browser (pdf.js) — cross-platform
    renderPdfThumb(c, row, actions);
  } else if (c.kind === "pdf" || c.kind === "thumb") {
    // fallback server-side (qlmanage su macOS)
    const img = document.createElement("img");
    img.alt = c.name;
    img.onerror = () => { img.remove(); na("Anteprima non disponibile — usa “Apri”"); };
    img.src = "/api/covermedia?file=" + encodeURIComponent(c.name) + "&thumb=1";
    row.prepend(img);
  } else {
    na("Nessuna anteprima per questo formato");
  }
  return row;
}

async function renderPdfThumb(c, row, actions) {
  try {
    const buf = await (await fetch("/api/covermedia?file=" + encodeURIComponent(c.name))).arrayBuffer();
    const doc = await pdfjsLib.getDocument({ data: buf }).promise;
    const page = await doc.getPage(1);
    const base = page.getViewport({ scale: 1 });
    const vp = page.getViewport({ scale: 190 / base.width });
    const canvas = document.createElement("canvas");
    canvas.width = vp.width; canvas.height = vp.height;
    await page.render({ canvasContext: canvas.getContext("2d"), viewport: vp }).promise;
    row.prepend(canvas);
  } catch {
    const d = document.createElement("div");
    d.className = "thumbNA";
    d.textContent = "Anteprima non disponibile — usa “Apri”";
    row.prepend(d);
  }
}

async function deleteCover(c) {
  if (!confirm(t("move_to_trash_confirm", { name: c.name }))) return;
  try {
    const res = await api("/api/delcover", {
      method: "POST", body: JSON.stringify({ name: c.name }),
    });
    covers = res.covers;
    openThumb = null;
    renderCovers();
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

async function addCover() {
  if (!state.vault) return;
  try {
    const sel = await pickPath("files",
      ".jpg,.jpeg,.png,.gif,.webp,.pdf,.tif,.tiff,.psd,.ai,.heic",
      t("pick_cover_title"));
    if (!sel) return;
    const targetFile = typeof sel === "string" ? sel : (sel.path || (sel.dir && sel.files && sel.files[0] ? sel.dir + "/" + sel.files[0] : null));
    if (!targetFile) return;
    const res = await api("/api/addcover", {
      method: "POST", body: JSON.stringify({ path: targetFile }),
    });
    covers = res.covers;
    setCoverOpen(true);
    openThumb = res.name;
    renderCovers();
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

async function useAsEpubCover(name) {
  const c = covers.find((x) => x.name === name);
  if (!c || c.kind !== "image") {
    alert(t("cover_epub_img_note"));
    return;
  }
  if (!confirm(t("use_as_cover_confirm", { name: c.name }))) return;
  try {
    const res = await api("/api/useasepubcover", {
      method: "POST", body: JSON.stringify({ name }),
    });
    state.book = res.book;
    currentFile = "";
    renderBook();
    if (state.book.chapters.length) await openChapter(state.book.chapters[0].file);
  } catch (e) {
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  }
}

// sezione Copertine richiudibile (scelta memorizzata nel browser)
function setCoverOpen(open) {
  $("coverSection").classList.toggle("collapsed", !open);
  $("coverHead").querySelector(".arrow").textContent = open ? "▾" : "▸";
  try { localStorage.setItem("pubcraft.coversOpen", open ? "1" : "0"); } catch {}
}

