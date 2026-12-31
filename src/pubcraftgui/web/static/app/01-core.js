/* PubCraft — logica client.
 * Dipendenze: marked (markdown), pdf.js (anteprime PDF). Tutto incorporato. */
"use strict";

try {
  if (localStorage.getItem("pubcraft.theme") === "dark") {
    document.documentElement.classList.add("dark-mode");
    if (document.body) document.body.classList.add("dark-mode");
  }
} catch {}

const $ = (id) => document.getElementById(id);
// Tronca per code-point (non spezza emoji/surrogate pair come slice).
// Toglie le virgolette YAML interpretando gli escape (JSON per i doppi apici).
function unquoteYamlScalar(v) {
  if (v.length >= 2 && v.startsWith('"') && v.endsWith('"')) {
    try { return JSON.parse(v); } catch { return v.slice(1, -1); }
  }
  if (v.length >= 2 && v.startsWith("'") && v.endsWith("'")) {
    return v.slice(1, -1).replace(/''/g, "'");
  }
  return v;
}

function truncPoints(s, n) {
  const a = Array.from(s || "");
  return a.length > n ? a.slice(0, n).join("") + "…" : (s || "");
}

const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
const isMac = /Mac|iPhone|iPad/.test(navigator.platform);

const ta = $("ta"), prevFrame = $("prevFrame");
const chapterList = $("chapterList");

let state = { vault: "", book: null };   // vault + libro aperto
let defaultParentDir = "";
let autoProjectFolder = true;
let currentFile = "";                    // capitolo aperto
let currentFileVault = "";               // vault del capitolo correntemente aperto
let isProjectSwitching = false;          // blocco attivo durante transizione tra progetti
let isFlushingForSwitch = false;         // flag per permettere flush finale prima del cambio vault
let projectTransitionId = 0;             // id progressivo delle transizioni di progetto
let isBuilding = false;                  // blocco durante le operazioni di build
let currentTitle = "";                   // suo titolo (per l'anteprima)
let dirty = false, saveTimer = null;
let saveRevision = 0, lastSavedRevision = 0;
let saveQueue = Promise.resolve();
let savePromise = null;
// Generazione dei salvataggi capitolo e conflitto pendente: risolvere un
// conflitto (ricarica o salva come copia) incrementa la generazione, cosi'
// i salvataggi in coda/in volo per la versione in conflitto non ritentano
// la stessa scrittura destinata a fallire (vedi handleChapterConflict).
let chapterSaveGeneration = 0;
let chapterConflictPending = null; // {file, vault, content, gen}
let chapterNavId = 0;
let isLoadingChapter = false;
let fileVersion = "";
let styleCssText = "";                   // override CSS dello stile del libro
let bodyFontCssText = "";
let sceneBreakCssText = "";
let customPrintDir = "";
let printConfigOutDir = "";
let styleSampleRequestId = 0;

let recentsData = [];
let workspaceDir = "";
let activeRecentsTab = "all";
let selectedRecentPath = null;
let activeTutorialTab = "guide";

marked.use({ gfm: true, breaks: true });
if (window.pdfjsLib) {
  pdfjsLib.GlobalWorkerOptions.workerSrc = "/static/pdf.worker.min.js";
}

function formatMarkdownForBook(raw) {
  if (!raw) return "";
  const lines = raw.split("\n");
  const out = [];
  let inCode = false;

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const trimmed = line.trim();

    if (trimmed.startsWith("```")) {
      inCode = !inCode;
      out.push(line);
      continue;
    }
    if (inCode) {
      out.push(line);
      continue;
    }

    if (!trimmed || trimmed.startsWith("#") || trimmed.startsWith(">") || trimmed.startsWith("|") ||
        trimmed.startsWith("- ") || trimmed.startsWith("* ") || trimmed.startsWith("+ ") ||
        /^\d+\.\s/.test(trimmed) || trimmed.startsWith("![") ||
        trimmed === "***" || trimmed === "* * *" || trimmed === "---") {
      out.push(line);
      continue;
    }

    out.push(line);
    if (i + 1 < lines.length) {
      const nextTrimmed = lines[i + 1].trim();
      if (nextTrimmed && !nextTrimmed.startsWith("#") && !nextTrimmed.startsWith(">") &&
          !nextTrimmed.startsWith("|") &&
          !nextTrimmed.startsWith("- ") && !nextTrimmed.startsWith("* ") && !nextTrimmed.startsWith("+ ") &&
          !/^\d+\.\s/.test(nextTrimmed) && !nextTrimmed.startsWith("![") && !nextTrimmed.startsWith("```") &&
          nextTrimmed !== "***" && nextTrimmed !== "* * *" && nextTrimmed !== "---") {
        out.push("");
      }
    }
  }
  return out.join("\n");
}

const projectMutationPaths = new Set([
  "/api/newchapter", "/api/deletechapter", "/api/reorder", "/api/setstyle",
  "/api/forget-chapter",
  "/api/setfont", "/api/setopening", "/api/setchapterstart", "/api/setrunningheads", "/api/setfrontmatternumbers", "/api/setscenebreak", "/api/addcover",
  "/api/delcover", "/api/useasepubcover", "/api/uploadimage",
  "/api/settitle", "/api/setchaptertitle", "/api/note-to-chapter",
]);
let activeProjectMutations = 0;
let isDraggingReorder = false;
let lastDragEndTime = 0;

function updateProjectLock() {
  const busy = isProjectSwitching || isBuilding;
  ["topbar", "app", "newChapterModal", "newProjectModal", "printModal", "tableModal"].forEach(id => {
    if ($(id)) $(id).inert = busy;
  });
}

let isDelegatingApi = false;
async function api(path, opts = {}) {
  if (!isDelegatingApi && typeof window !== "undefined" && window.api && window.api !== api) {
    isDelegatingApi = true;
    try {
      return await window.api(path, opts);
    } finally {
      isDelegatingApi = false;
    }
  }
  const method = (opts.method || "GET").toUpperCase();
  const cleanPath = path.split("?")[0];
  const isNoteMutation = (cleanPath === "/api/delnote" || cleanPath === "/api/note") && (method === "POST" || method === "DELETE");
  const mutation = projectMutationPaths.has(cleanPath) || isNoteMutation;
  if (mutation && !isFlushingForSwitch && (isProjectSwitching || isBuilding)) {
    throw new Error(t("loading_chapter"));
  }
  const originVault = (state && state.vault) || "";
  if (mutation) activeProjectMutations++;
  try {
    const res = await fetch(path, {
      ...opts,
      headers: { "Content-Type": "application/json", ...opts.headers,
        ...(mutation ? { "X-PubCraft-Vault": originVault } : {}),
      },
    });
    let body = {};
    try { body = await res.json(); } catch { /* vuoto */ }
    if (!res.ok) {
      const err = new Error(body.error || res.statusText);
      err.status = res.status;
      err.code = body.code || "";
      err.domain = body.domain || "";
      err.location = body.location || "";
      throw err;
    }
    if (mutation && typeof markPublicationPreviewStale === "function") {
      markPublicationPreviewStale();
    }
    return body;
  } finally {
    if (mutation) activeProjectMutations--;
  }
}

const tabClientId = "tab_" + Math.random().toString(36).slice(2, 10) + "_" + Date.now().toString(36);
let lastClientDirtySent = null;
let clientDirtyInFlight = null;
let clientHeartbeatTimer = null;

async function notifyClientDirty(isHeartbeat = false) {
  const isDirty = typeof hasPendingDrafts === "function" ? hasPendingDrafts() : !!(dirty || (typeof noteDirty !== "undefined" && noteDirty));
  const curVault = (state && state.vault) || "";
  const key = `${isDirty}:${curVault}`;

  if (isDirty) {
    if (!clientHeartbeatTimer) {
      clientHeartbeatTimer = setInterval(() => {
        notifyClientDirty(true);
      }, 2500);
    }
  } else {
    if (clientHeartbeatTimer) {
      clearInterval(clientHeartbeatTimer);
      clientHeartbeatTimer = null;
    }
  }

  if (!isHeartbeat && lastClientDirtySent === key && !clientDirtyInFlight) return;
  lastClientDirtySent = key;

  const p = fetch("/api/client-dirty", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      client_id: tabClientId,
      dirty: isDirty,
      vault: curVault,
      description: isDirty ? ((typeof noteDirty !== "undefined" && noteDirty) ? "note" : "chapter") : ""
    })
  }).catch(() => {}).finally(() => {
    if (clientDirtyInFlight === p) clientDirtyInFlight = null;
  });
  clientDirtyInFlight = p;
  await p;
}

