/* -------------------------------------- Welcome Launcher & Recent Projects */


function shortenPath(p) {
  if (!p) return "—";
  const home = (state && state.homeDir) || "";
  if (home && p.startsWith(home)) {
    return "~" + p.slice(home.length);
  }
  return p;
}

function formatRecentDate(iso) {
  if (!iso) return "";
  try {
    const d = new Date(iso);
    const now = new Date();
    const timeStr = d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
    if (d.toDateString() === now.toDateString()) {
      return (currentLang === "it" ? "Oggi " : "Today ") + timeStr;
    }
    const yesterday = new Date(now);
    yesterday.setDate(now.getDate() - 1);
    if (d.toDateString() === yesterday.toDateString()) {
      return (currentLang === "it" ? "Ieri " : "Yesterday ") + timeStr;
    }
    return d.toLocaleDateString([], { month: "short", day: "numeric", year: "numeric" });
  } catch (_) {
    return "";
  }
}

async function loadRecents() {
  try {
    const res = await fetch("/api/recents").then(r => r.json());
    recentsData = res.recents || [];
    workspaceDir = res.workspace_dir || res.effective_ws || "";
    if ($("welcomeWsPath")) {
      $("welcomeWsPath").textContent = shortenPath(workspaceDir);
      $("welcomeWsPath").title = workspaceDir;
    }
    renderRecentList();
  } catch (err) {
    console.error("Error loading recents:", err);
  }
}

function renderRecentList() {
  const listEl = $("welcomeRecentList");
  const emptyEl = $("welcomeEmptyRecents");
  const btnOpenSel = $("btnWelcomeOpenSelected");
  const pruneBtn = $("btnPruneMissingRecents");
  if (!listEl) return;

  listEl.innerHTML = "";
  const filter = ($("recentsSearchInput")?.value || "").toLowerCase().trim();

  let items = recentsData;
  if (activeRecentsTab === "workspace" && workspaceDir) {
    const cleanWs = workspaceDir.replace(/\/+$/, "");
    items = items.filter(r => r.path && r.path.startsWith(cleanWs));
  }

  if (filter) {
    items = items.filter(r =>
      (r.title && r.title.toLowerCase().includes(filter)) ||
      (r.author && r.author.toLowerCase().includes(filter)) ||
      (r.path && r.path.toLowerCase().includes(filter))
    );
  }

  const hasMissing = recentsData.some(r => r.exists === false);
  if (pruneBtn) {
    pruneBtn.classList.toggle("hidden", !hasMissing);
  }

  if (!items.length) {
    emptyEl?.classList.remove("hidden");
    if (btnOpenSel) btnOpenSel.disabled = true;
    selectedRecentPath = null;
    return;
  }

  emptyEl?.classList.add("hidden");

  items.forEach(r => {
    const card = document.createElement("div");
    card.className = "recent-card";
    if (r.path === selectedRecentPath) card.classList.add("selected");
    if (r.exists === false) card.classList.add("recent-missing");
    card.setAttribute("tabindex", "0");
    card.setAttribute("role", "option");

    // Thumb Jacket
    const thumb = document.createElement("div");
    const styleName = (r.style || "classic").toLowerCase();
    thumb.className = `recent-thumb-jacket jacket-${styleName}`;

    if (r.has_cover) {
      const img = document.createElement("img");
      img.src = `/api/recents/cover?path=${encodeURIComponent(r.path)}`;
      img.className = "recent-cover-img";
      img.alt = r.title || "Cover";
      img.onerror = () => {
        img.remove();
        thumb.innerHTML = `<div class="recent-jacket-inner"><div class="recent-jacket-title">${esc(r.title || "")}</div><div class="recent-jacket-flower">📖</div></div>`;
      };
      thumb.appendChild(img);
    } else {
      thumb.innerHTML = `<div class="recent-jacket-inner"><div class="recent-jacket-title">${esc(r.title || "")}</div><div class="recent-jacket-flower">📖</div></div>`;
    }

    // Meta
    const meta = document.createElement("div");
    meta.className = "recent-meta";

    const titleDiv = document.createElement("div");
    titleDiv.className = "recent-title";
    titleDiv.textContent = r.title || r.folder_name || t("untitled");

    if (r.exists === false) {
      const missingBadge = document.createElement("span");
      missingBadge.className = "recent-missing-badge";
      missingBadge.textContent = "⚠️ " + t("recent_missing_badge");
      titleDiv.appendChild(missingBadge);
    }

    const catDiv = document.createElement("div");
    catDiv.className = "recent-category";
    const catIcon = document.createElement("span");
    catIcon.textContent = "📁 ";
    const catParent = document.createElement("span");
    catParent.className = "recent-parent";
    catParent.textContent = r.parent_name || "";
    const catSep = document.createElement("span");
    catSep.textContent = " / ";
    const catFname = document.createElement("span");
    catFname.className = "recent-fname";
    catFname.textContent = r.folder_name || "";
    catDiv.append(catIcon, catParent, catSep, catFname);

    const pathDiv = document.createElement("div");
    pathDiv.className = "recent-path";
    pathDiv.textContent = shortenPath(r.path);
    pathDiv.title = r.path;

    const dateDiv = document.createElement("div");
    dateDiv.className = "recent-date";
    dateDiv.textContent = formatRecentDate(r.last_opened);

    meta.append(titleDiv, catDiv, pathDiv, dateDiv);

    // Remove button (sempre visibile e facilmente cliccabile)
    const removeBtn = document.createElement("button");
    removeBtn.type = "button";
    removeBtn.className = "recent-remove-btn";
    removeBtn.innerHTML = "🗑️";
    removeBtn.title = t("recents_remove_tooltip");
    removeBtn.setAttribute("aria-label", t("recent_remove_btn"));
    removeBtn.addEventListener("click", async (e) => {
      e.stopPropagation();
      e.preventDefault();
      await removeRecent(r.path);
    });

    card.append(thumb, meta, removeBtn);

    // Click on card: apre o propone rimozione se la cartella è inesistente
    card.addEventListener("click", () => {
      selectRecentCard(r.path, card);
      if (r.exists === false) {
        showModal(
          t("recent_missing_title"),
          `${t("recent_missing_desc")}\n${r.path}\n\n${t("recent_missing_prompt")}`,
          [
            {
              label: t("recent_remove_btn"),
              danger: true,
              onClick: async () => {
                await removeRecent(r.path);
              }
            },
            { label: t("cancel") }
          ]
        );
        return;
      }
      openRecentProject(r.path);
    });

    card.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        selectRecentCard(r.path, card);
        if (r.exists === false) {
          showModal(
            t("recent_missing_title"),
            `${t("recent_missing_desc")}\n${r.path}\n\n${t("recent_missing_prompt")}`,
            [
              {
                label: t("recent_remove_btn"),
                danger: true,
                onClick: async () => {
                  await removeRecent(r.path);
                }
              },
              { label: t("cancel") }
            ]
          );
          return;
        }
        openRecentProject(r.path);
      }
    });

    listEl.appendChild(card);
  });
}

function selectRecentCard(p, cardEl) {
  selectedRecentPath = p;
  document.querySelectorAll(".recent-card").forEach(c => c.classList.remove("selected"));
  if (cardEl) cardEl.classList.add("selected");
  if ($("btnWelcomeOpenSelected")) $("btnWelcomeOpenSelected").disabled = false;
}

async function removeRecent(path) {
  try {
    await fetch("/api/recents/remove", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path }),
    });
    recentsData = recentsData.filter(r => r.path !== path);
    if (selectedRecentPath === path) {
      selectedRecentPath = null;
      if ($("btnWelcomeOpenSelected")) $("btnWelcomeOpenSelected").disabled = true;
    }
    renderRecentList();
  } catch (err) {
    console.error("Error removing recent:", err);
  }
}

async function pruneMissingRecents() {
  try {
    await fetch("/api/recents/prune", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    await loadRecents();
  } catch (err) {
    console.error("Error pruning missing recents:", err);
  }
}

async function clearAllRecents() {
  if (!recentsData.length) return;
  showModal(
    t("recents_clear_confirm_title"),
    t("recents_clear_confirm_desc"),
    [
      {
        label: t("recents_btn_clear_all"),
        danger: true,
        onClick: async () => {
          try {
            await fetch("/api/recents/clear", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
            });
            await loadRecents();
          } catch (err) {
            console.error("Error clearing recents:", err);
          }
        }
      },
      { label: t("cancel") }
    ]
  );
}

async function openRecentProject(path) {
  if (isProjectSwitching || isBuilding) return;
  await runProjectTransition(async () => {
    const res = await api("/api/openat", {
      method: "POST",
      body: JSON.stringify({ path }),
    });
    if (res.error) throw new Error(res.error);
    return res;
  });
}

async function closeCurrentBook() {
  if (isProjectSwitching || isBuilding) return;
  if (isFocusMode) exitFocusMode();
  const ok = await runProjectTransition(async () => {
    const res = await api("/api/closebook", { method: "POST" });
    return res;
  });
  if (!ok) return;
  notesData = [];
  currentNoteFile = "";
  currentNoteVault = "";
  noteDirty = false;
  notifyClientDirty();
  resetNoteEditor();
  closeNotebookDrawer();
  await loadRecents();
}

async function changeWorkspace() {
  const dir = await pickPath("dirs", "", t("recents_workspace_label"));
  if (!dir) return;
  const p = typeof dir === "string" ? dir : (dir.path || dir.dir);
  await setAsWorkspace(p);
}

async function setAsWorkspace(dir) {
  try {
    const res = await fetch("/api/workspace", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path: dir }),
    }).then(r => r.json());
    if (res.error) throw new Error(res.error);
    workspaceDir = res.workspace_dir || dir;
    if ($("welcomeWsPath")) {
      $("welcomeWsPath").textContent = shortenPath(workspaceDir);
      $("welcomeWsPath").title = workspaceDir;
    }
    if ($("btnFsSetAsWorkspace")) {
      const origText = $("btnFsSetAsWorkspace").textContent;
      $("btnFsSetAsWorkspace").textContent = "✔ " + t("fs_workspace_saved");
      setTimeout(() => {
        if ($("btnFsSetAsWorkspace")) $("btnFsSetAsWorkspace").textContent = origText;
      }, 1800);
    }
    await loadRecents();
  } catch (err) {
    showModal(t("modal_error"), String(err), [[t("modal_close"), hideModal]]);
  }
}

function showTutorialModal(tab = "guide") {
  activeTutorialTab = tab;
  $("tabTutGuide")?.classList.toggle("active", tab === "guide");
  $("tabTutShortcuts")?.classList.toggle("active", tab === "shortcuts");
  const container = $("tutorialContent");
  if (container && typeof getTutorialHTML === "function") {
    container.innerHTML = getTutorialHTML(currentLang, tab);
  }
  $("tutorialModal")?.classList.remove("hidden");
}

function hideTutorialModal() {
  $("tutorialModal")?.classList.add("hidden");
}

