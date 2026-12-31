/* ----------------------------------------------------------------- modals */

function showModal(title, out, actions = []) {
  $("modalTitle").textContent = title;
  $("modalOut").textContent = out;
  const box = $("modalActions");
  box.innerHTML = "";
  if (!actions.length) actions = [[t("modal_close"), hideModal]];
  actions.forEach(action => {
    let label = "", fn = hideModal, cls = "";
    if (Array.isArray(action)) {
      [label, fn, cls] = action;
    } else if (action && typeof action === "object") {
      label = action.label || "";
      fn = action.onClick || hideModal;
      cls = action.danger ? "danger" : (action.cls || "");
    }
    const btn = document.createElement("button");
    btn.textContent = label;
    if (cls) btn.className = cls;
    btn.addEventListener("click", async () => {
      hideModal();
      if (fn) await fn();
    });
    box.appendChild(btn);
  });
  $("modal").classList.remove("hidden");
}
const hideModal = () => $("modal").classList.add("hidden");
$("modal").addEventListener("click", (e) => { if (e.target === $("modal")) hideModal(); });

async function runBuild(kind, params = {}) {
  if (isProjectSwitching || isBuilding || activeProjectMutations) return;
  if (!state.book) return;

  isBuilding = true;
  updateProjectLock();
  const buildVault = (state && state.vault) || "";
  const prevReadOnly = ta.readOnly;
  ta.readOnly = true;

  try {
    const saveOk = await flushSave();
    if (!saveOk) {
      showModal(t("save_failed"), t("save_failed_change_ch"), [
        [t("btn_retry_save"), async () => { hideModal(); await runBuild(kind, params); }],
        [t("btn_cancel"), hideModal],
      ]);
      return;
    }

    if (((state && state.vault) || "") !== buildVault) {
      showModal(t("modal_error"), "Il progetto è cambiato durante l'avvio della build.", [[t("modal_close"), hideModal]]);
      return;
    }

    showModal("Build in corso…", "Attendere, sto compilando con pubcraft…");
    const res = await api("/api/build", {
      method: "POST", body: JSON.stringify({ kind, ...params, vault: buildVault }),
    });
    const actions = [["Chiudi", hideModal]];
    if (res.path) {
      actions.unshift([isMac ? "Mostra nel Finder" : "Mostra nella cartella", () => {
        fetch("/api/reveal", {
          method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ path: res.path }),
        });
      }, "cta"]);
    }
    if (res.ok) {
      setState(t("publish_ok") + " " + fmtTime());
      showModal("Fatto ✔", res.output || "", actions);
    } else {
      setState(t("build_error"), "err");
      showModal("Errore", (res.error || "") + "\n\n" + (res.output || ""), actions);
    }
  } catch (e) {
    setState(t("build_error"), "err");
    showModal("Errore", String(e), [["Chiudi", hideModal]]);
  } finally {
    isBuilding = false;
    updateProjectLock();
    if (currentFile && !isProjectSwitching && !isLoadingChapter) {
      ta.readOnly = false;
    } else {
      ta.readOnly = prevReadOnly;
    }
  }
}

/* ------------------------------ picker di file/cartelle (cross-platform) */

let fsState = null; // {mode:"dirs"|"files", exts, resolve, cur, parent, sel, selectedFiles: Set, lastClickedIndex: number}

let fsLastItems = [];

function pickPath(mode, exts, title) {
  return new Promise((resolve) => {
    fsState = {
      mode,
      exts: exts || "",
      resolve,
      cur: "",
      parent: "",
      sel: null,
      selectedFiles: new Set(),
      lastClickedIndex: -1,
    };
    $("fsTitle").textContent = title;
    $("btnFsNew").style.display = mode === "dirs" ? "" : "none";
    if ($("btnFsOpenFolder")) $("btnFsOpenFolder").style.display = "none";
    $("btnFsSelect").disabled = true;
    if ($("fsFilterInput")) $("fsFilterInput").value = "";
    $("fsModal").classList.remove("hidden");
    const startPath = workspaceDir || (state && state.workspaceDir) || null;
    fsBrowse(startPath);
  });
}

function filteredFsItems(items = fsLastItems) {
  const filter = ($("fsFilterInput")?.value || "").toLowerCase().trim();
  if (!filter) return items;
  return items.filter(it => it.name.toLowerCase().includes(filter));
}

function renderFsList(items) {
  const ul = $("fsList");
  ul.innerHTML = "";
  const filtered = filteredFsItems(items);

  // Click sullo sfondo della lista per deselezionare
  ul.onclick = (e) => {
    if (e.target === ul) {
      if (fsState && fsState.selectedFiles) {
        fsState.selectedFiles.clear();
        fsState.sel = null;
        fsState.lastClickedIndex = -1;
        [...ul.children].forEach(c => c.classList.remove("sel"));
        updateSelectBtn();
      }
    }
  };

  if (filtered.length) {
    filtered.forEach((it, idx) => {
      const li = document.createElement("li");
      const ico = document.createElement("span");
      ico.textContent = it.dir ? "📁" : (isMediaFile(it.name) ? "🖼" : "📄");
      const n = document.createElement("span");
      n.className = "n"; n.textContent = it.name;
      li.append(ico, n);

      if (fsState && fsState.selectedFiles && fsState.selectedFiles.has(it.name)) {
        li.classList.add("sel");
      }

      if (it.dir) {
        li.addEventListener("click", () => fsBrowse(fsState.cur + "/" + it.name));
      } else {
        li.addEventListener("click", (e) => {
          e.stopPropagation();
          if (!fsState) return;
          const isToggle = e.metaKey || e.ctrlKey;
          const isRange = e.shiftKey && fsState.lastClickedIndex >= 0;

          if (isRange) {
            const start = Math.min(fsState.lastClickedIndex, idx);
            const end = Math.max(fsState.lastClickedIndex, idx);
            for (let i = start; i <= end; i++) {
              if (filtered[i] && !filtered[i].dir) {
                fsState.selectedFiles.add(filtered[i].name);
              }
            }
          } else if (isToggle) {
            if (fsState.selectedFiles.has(it.name)) {
              fsState.selectedFiles.delete(it.name);
            } else {
              fsState.selectedFiles.add(it.name);
            }
            fsState.lastClickedIndex = idx;
          } else {
            fsState.selectedFiles.clear();
            fsState.selectedFiles.add(it.name);
            fsState.lastClickedIndex = idx;
          }

          if (fsState.selectedFiles.size === 1) {
            fsState.sel = Array.from(fsState.selectedFiles)[0];
          } else {
            fsState.sel = null;
          }

          [...ul.children].forEach((child, cIdx) => {
            const itemObj = filtered[cIdx];
            if (itemObj && !itemObj.dir && fsState.selectedFiles.has(itemObj.name)) {
              child.classList.add("sel");
            } else {
              child.classList.remove("sel");
            }
          });

          updateSelectBtn();
        });

        li.addEventListener("dblclick", (e) => {
          e.stopPropagation();
          if (!fsState) return;
          fsState.selectedFiles.clear();
          fsState.selectedFiles.add(it.name);
          fsState.sel = it.name;
          fsSelect();
        });
      }
      ul.appendChild(li);
    });
  } else {
    const li = document.createElement("li");
    li.innerHTML = '<i class="muted">' + esc(t("empty_folder")) + '</i>';
    ul.appendChild(li);
  }
}

async function fsBrowse(p) {
  let url = "/api/fs?mode=" + fsState.mode +
    (fsState.exts ? "&exts=" + encodeURIComponent(fsState.exts) : "") +
    (p ? "&path=" + encodeURIComponent(p) : "");
  const res = await fetch(url).then((r) => r.json());
  if (res.error) { alert(res.error); return; }
  fsState.cur = res.path;
  fsState.parent = res.parent || "";
  if ($("fsFilterInput")) $("fsFilterInput").value = "";
  fsState.sel = null;
  fsState.selectedFiles = new Set();
  fsState.lastClickedIndex = -1;
  if (res.workspace) workspaceDir = res.workspace;
  updateSelectBtn();
  // breadcrumb cliccabile
  const cr = $("fsBreadcrumb");
  cr.innerHTML = "";
  const parts = res.path.split("/").filter(Boolean);
  if (!parts.length) {
    cr.appendChild(Object.assign(document.createElement("b"), { textContent: "/" }));
  }
  parts.forEach((p2, i) => {
    if (i) cr.appendChild(Object.assign(document.createElement("span"), { textContent: " / " }));
    const path = "/" + parts.slice(0, i + 1).join("/");
    if (i === parts.length - 1) {
      cr.appendChild(Object.assign(document.createElement("b"), { textContent: p2 }));
    } else {
      const b = document.createElement("button");
      b.textContent = p2;
      b.addEventListener("click", () => fsBrowse(path));
      cr.appendChild(b);
    }
  });
  $("btnFsUp").disabled = !res.parent;
  fsLastItems = res.items || [];
  renderFsList(fsLastItems);
}

function isMediaFile(name) {
  return /\.(jpe?g|png|gif|webp)$/i.test(name);
}

function updateSelectBtn() {
  if (!fsState) return;
  const hasCur = Boolean(fsState.cur && fsState.cur !== "/" && fsState.cur !== ".");
  const count = fsState.selectedFiles ? fsState.selectedFiles.size : 0;

  if (count > 1) {
    $("btnFsSelect").disabled = false;
    $("btnFsSelect").textContent = t("fs_select_files_count", { n: count }) || `Scegli ${count} file`;
  } else if (count === 1) {
    $("btnFsSelect").disabled = false;
    $("btnFsSelect").textContent = t("fs_select_file") || t("fs_select");
  } else if (fsState.mode === "dirs") {
    $("btnFsSelect").disabled = !hasCur;
    $("btnFsSelect").textContent = t("fs_select_folder") || t("fs_select");
  } else {
    // In modalità "files", se nessun file specifico è selezionato ma siamo dentro una cartella,
    // permettiamo di scegliere l'intera cartella (per aprire tutti i capitoli contemporaneamente).
    $("btnFsSelect").disabled = !hasCur;
    $("btnFsSelect").textContent = hasCur ? (t("fs_open_folder") || "📁 Apri questa cartella") : t("fs_select");
  }
  if ($("btnFsOpenFolder")) {
    $("btnFsOpenFolder").style.display = hasCur ? "" : "none";
  }
}

async function fsSelect() {
  if (!fsState) return;
  const count = fsState.selectedFiles ? fsState.selectedFiles.size : 0;
  let val;
  if (fsState.mode === "dirs") {
    val = fsState.cur;
  } else if (count > 1) {
    const list = Array.from(fsState.selectedFiles);
    val = {
      dir: fsState.cur,
      files: list,
      path: fsState.cur + "/" + list[0],
      toString: () => fsState.cur,
    };
  } else if (count === 1) {
    const name = Array.from(fsState.selectedFiles)[0];
    val = {
      dir: fsState.cur,
      files: [name],
      path: fsState.cur + "/" + name,
      toString: () => fsState.cur + "/" + name,
    };
  } else {
    val = {
      dir: fsState.cur,
      files: [],
      path: fsState.cur,
      toString: () => fsState.cur,
    };
  }

  if (!val) return;
  const resolve = fsState.resolve;
  fsState = null;
  $("fsModal").classList.add("hidden");
  resolve(val);
}

function fsOpenCurrentFolder() {
  if (!fsState || !fsState.cur) return;
  const val = fsState.cur;
  const resolve = fsState.resolve;
  fsState = null;
  $("fsModal").classList.add("hidden");
  resolve(val);
}
const fsCancel = () => {
  if (!fsState) return;
  const resolve = fsState.resolve;
  fsState = null;
  $("fsModal").classList.add("hidden");
  resolve(null);
};

async function newFolderInCurrent() {
  if (!fsState) return;
  const name = prompt(t("fs_new_folder_prompt"));
  if (!name) return;
  const res = await fetch("/api/mkdir", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path: fsState.cur, name }),
  }).then((r) => r.json());
  if (res.error) { alert(res.error); return; }
  fsBrowse(res.path);
}

const chooseDir = (prompt) => pickPath("dirs", "", prompt);

