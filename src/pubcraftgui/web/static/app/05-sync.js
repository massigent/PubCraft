/* ---------------------------------------------------------------- loading */

let appPollStarted = false;
let vaultRefreshTimer = null;

// La cartella è cambiata fuori da PubCraft (file aggiunto, rinominato o
// cancellato a mano): ricarichiamo l'elenco capitoli senza interrompere
// l'editor. Il server ha già riconciliato book.yaml; qui rileggiamo lo stato.
function scheduleVaultRefresh() {
  if (vaultRefreshTimer) return;
  vaultRefreshTimer = setTimeout(async () => {
    vaultRefreshTimer = null;
    if (isBuilding || isProjectSwitching || isLoadingChapter || cbDrag) return;
    if (!$("modal")?.classList.contains("hidden")) return;
    try {
      await refreshState();
      await reloadOpenChapterIfChanged();
    } catch (_) {}
  }, 700);
}

// Il file del capitolo aperto è cambiato su disco (editor esterno, altro tab):
// ricarichiamo il testo solo se non ci sono modifiche locali non salvate.
async function reloadOpenChapterIfChanged() {
  if (!currentFile || dirty || saveTimer || savePromise || isLoadingChapter) return;
  if (saveRevision !== lastSavedRevision) return;
  if (isBuilding || isProjectSwitching) return;
  try {
    const res = await api("/api/chapter?file=" + encodeURIComponent(currentFile));
    if (!res || res.content === undefined || !res.version) return;
    if (res.version === fileVersion) return;
    if (dirty || saveTimer || savePromise) return;
    ta.value = res.content;
    fileVersion = res.version;
    dirty = false;
    saveRevision = 0;
    lastSavedRevision = 0;
    notifyClientDirty();
    updateWordCount();
    renderPreview();
    setState("Capitolo aggiornato da una modifica esterna");
  } catch (_) {
    // File rimosso o temporaneamente illeggibile: la lista lo segnalerà.
  }
}

let appSyncTimer = null;
let appSyncEvents = null;
let appSyncConnected = false;
let appSyncBusy = false;
let appSyncAgain = false;
let appSyncFallbackDelay = 400;
let appSyncPaused = false;
let appSyncController = null;
let appSyncGeneration = 0;

function scheduleAppSync(delay) {
  clearTimeout(appSyncTimer);
  appSyncTimer = null;
  if (document.hidden || appSyncPaused) return;
  if (appSyncBusy) {
    appSyncAgain = true;
    return;
  }
  appSyncTimer = setTimeout(syncVaultFingerprint, delay);
}

function connectAppSyncEvents() {
  if (appSyncEvents || document.hidden || appSyncPaused || typeof EventSource === "undefined") return;
  let events;
  try {
    events = new EventSource("/api/watch/events");
  } catch (_) {
    return; // A blocked/unavailable stream must not disable polling or startup.
  }
  appSyncEvents = events;
  events.addEventListener("open", () => {
    if (appSyncEvents !== events) return;
    appSyncConnected = true;
    scheduleAppSync(0); // Also reconcile changes missed during disconnection.
  });
  events.addEventListener("change", () => {
    if (appSyncEvents !== events) return;
    appSyncFallbackDelay = 400;
    scheduleAppSync(0);
  });
  events.onerror = () => {
    if (appSyncEvents !== events) return;
    appSyncConnected = false;
    scheduleAppSync(1000); // EventSource reconnects; polling remains a fallback.
  };
}

async function syncVaultFingerprint() {
  appSyncTimer = null;
  if (document.hidden || appSyncPaused) return;
  if (appSyncBusy) {
    appSyncAgain = true;
    return;
  }
  appSyncBusy = true;
  const generation = appSyncGeneration;
  const controller = new AbortController();
  appSyncController = controller;
  try {
    if (isBuilding || isProjectSwitching) return;
    const currentVault = (state && state.vault) || "";
    const prevModTime = (state && state.vaultModTime) || "";
    const headers = currentVault ? { "X-PubCraft-Vault": currentVault } : {};
    const res = await fetch("/api/vault-fingerprint", { headers, signal: controller.signal });
    if (!res.ok) throw new Error("Fingerprint unavailable");
    const data = await res.json();
    // A response started before a transition must not restore the old project.
    if (generation !== appSyncGeneration || document.hidden || appSyncPaused || isProjectSwitching || currentVault !== ((state && state.vault) || "")) return;
    if (data && data.vault) {
      if (currentVault && data.vault === currentVault) {
        if (prevModTime && data.vaultModTime && data.vaultModTime !== prevModTime) {
          markPublicationPreviewStale();
          scheduleVaultRefresh();
        }
        state.vaultModTime = data.vaultModTime;
      } else if (data.vault !== currentVault) {
        if (dirty && !(await flushSave())) return;
        await refreshState();
      }
    } else if (currentVault) {
      if (dirty && !(await flushSave())) return;
      await refreshState();
    }
  } catch (_) {
    // Do not discard state or drafts when the local server is unavailable.
  } finally {
    if (appSyncController === controller) appSyncController = null;
    appSyncBusy = false;
    const delay = appSyncAgain ? 80 : (appSyncConnected ? 10000 : appSyncFallbackDelay);
    appSyncAgain = false;
    if (!appSyncConnected) appSyncFallbackDelay = Math.min(appSyncFallbackDelay * 2, 4000);
    scheduleAppSync(delay);
  }
}

function suspendAppSync() {
  appSyncPaused = true;
  appSyncGeneration++;
  clearTimeout(appSyncTimer);
  appSyncTimer = null;
  if (appSyncController) appSyncController.abort();
  if (appSyncEvents) appSyncEvents.close();
  appSyncEvents = null;
  appSyncConnected = false;
}

function resumeAppSync() {
  appSyncPaused = false;
  appSyncFallbackDelay = 400;
  connectAppSyncEvents();
  scheduleAppSync(0);
}

function startAppWatchSync() {
  if (appPollStarted) return;
  appPollStarted = true;
  connectAppSyncEvents();
  scheduleAppSync(800);
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) suspendAppSync();
    else resumeAppSync();
  });
  window.addEventListener("pagehide", suspendAppSync);
  window.addEventListener("pageshow", event => {
    if (event.persisted) resumeAppSync();
  });
}

async function refreshState() {
  startAppWatchSync();
  const prevModTime = (state && state.vaultModTime) || "";
  state = await api("/api/state");
  if (prevModTime && state && state.vaultModTime && state.vaultModTime !== prevModTime) {
    markPublicationPreviewStale();
  }
  defaultParentDir = state.docsDir || state.homeDir || defaultParentDir;
  workspaceDir = state.workspaceDir || defaultParentDir;
  if (state && state.vault && state.book) {
    await refreshStyle();
    renderBook();
    loadNotes();
  }
  updateDocVisibility();
}

window.addEventListener("focus", async () => {
  try {
    const fresh = await api("/api/state");
    if (!fresh) return;
    const currentVault = (state && state.vault) || "";
    if (currentVault && fresh.vault === currentVault) {
      const prevModTime = (state && state.vaultModTime) || "";
      if (prevModTime && fresh.vaultModTime && fresh.vaultModTime !== prevModTime) {
        markPublicationPreviewStale();
        scheduleVaultRefresh();
      }
      state = fresh;
    } else if (fresh.vault !== currentVault) {
      if (dirty) {
        await flushSave();
      }
      await refreshState();
    }
  } catch (_) {}
});

