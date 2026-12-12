// Keep lightweight page placeholders for navigation, but allocate PDF canvases
// only within the visible scroll window plus a small buffer. Geometry lookup is
// logarithmic in the page count; no IntersectionObserver support is required.
class WatchPDFView {
  constructor(pdf, target, scroller, labels, onError) {
    this.pdf = pdf;
    this.target = target;
    this.scroller = scroller;
    this.labels = labels;
    this.onError = onError;
    this.records = [];
    this.wanted = new Set();
    this.active = 0;
    this.frame = null;
    this.disposed = false;
    this.onScroll = () => this.schedule();
    this.onResize = () => this.schedule();
    // Background tabs pause requestAnimationFrame: release canvases now,
    // rather than retaining their pixel buffers until the tab becomes visible.
    this.onVisibility = () => document.hidden ? this.refresh() : this.schedule();
  }

  async mount() {
    const first = await this.pdf.getPage(1);
    if (this.disposed) { first.cleanup(); return false; }
    const viewport = first.getViewport({ scale: 1 });
    first.cleanup();
    const fragment = document.createDocumentFragment();
    for (let number = 1; number <= this.pdf.numPages; number++) {
      const card = document.createElement("div");
      card.className = "pdf-page-card";
      card.id = `page-container-${number}`;
      const header = document.createElement("div");
      header.className = "pdf-page-header";
      for (const text of this.labels(number)) {
        const span = document.createElement("span");
        span.textContent = text;
        header.appendChild(span);
      }
      const body = document.createElement("div");
      body.className = "pdf-page-body";
      body.style.aspectRatio = `${viewport.width} / ${viewport.height}`;
      card.append(header, body);
      fragment.appendChild(card);
      this.records.push({ number, card, body, canvas: null, renderTask: null, pending: false, lease: 0, scaleKey: "" });
    }
    this.target.replaceChildren(fragment);
    this.scroller.addEventListener("scroll", this.onScroll, { passive: true });
    window.addEventListener("resize", this.onResize);
    document.addEventListener("visibilitychange", this.onVisibility);
    this.schedule();
    return true;
  }

  schedule() {
    if (this.disposed || this.frame !== null) return;
    this.frame = window.requestAnimationFrame(() => {
      this.frame = null;
      this.refresh();
    });
  }

  refresh() {
    if (this.disposed) return;
    const root = this.scroller.getBoundingClientRect();
    const buffer = Math.min(1000, Math.max(200, this.scroller.clientHeight * 0.75));
    // Binary search the placeholders: scrolling a 1,000-page book must not
    // query the geometry of all 1,000 cards on every animation frame.
    let low = 0, high = this.records.length;
    while (low < high) {
      const mid = (low + high) >>> 1;
      if (this.records[mid].card.getBoundingClientRect().bottom < root.top - buffer) low = mid + 1;
      else high = mid;
    }
    const wanted = new Set();
    if (!document.hidden) {
      for (let i = low; i < this.records.length; i++) {
        const rec = this.records[i];
        if (rec.card.getBoundingClientRect().top > root.bottom + buffer) break;
        wanted.add(rec);
      }
    }
    this.wanted = wanted;
    for (const rec of this.resident || []) {
      if (!wanted.has(rec)) this.release(rec);
    }
    this.resident = new Set([...wanted, ...[...(this.resident || [])].filter(rec => rec.pending)]);
    const width = Math.max(1, Math.min(680, this.target.clientWidth || window.innerWidth - 60));
    const dpr = window.devicePixelRatio || 1;
    const scaleKey = `${width}:${dpr}`;
    for (const rec of wanted) {
      if (rec.canvas && rec.scaleKey !== scaleKey) this.release(rec);
    }
    this.width = width;
    this.dpr = dpr;
    this.pump();
  }

  pump() {
    if (this.disposed || document.hidden) return;
    // At most two PDF.js renders/getPage requests in flight. Completed canvases
    // are retained only within the viewport buffer and freed as it moves.
    for (const rec of this.wanted) {
      if (this.active >= 2) break;
      if (rec.canvas || rec.pending) continue;
      rec.pending = true;
      this.active++;
      const lease = rec.lease;
      this.renderPage(rec, lease).catch(error => {
        if (!this.disposed && rec.lease === lease && this.wanted.has(rec) && error.name !== "RenderingCancelledException") {
          this.onError(error);
        }
      }).finally(() => {
        rec.pending = false;
        this.active--;
        this.schedule();
      });
    }
  }

  async renderPage(rec, lease) {
    const page = await this.pdf.getPage(rec.number);
    const current = () => !this.disposed && rec.lease === lease && this.wanted.has(rec);
    if (!current()) { page.cleanup(); return; }
    const base = page.getViewport({ scale: 1 });
    const width = this.width, dpr = this.dpr;
    rec.body.style.aspectRatio = `${base.width} / ${base.height}`;
    const viewport = page.getViewport({ scale: width / base.width * dpr });
    const canvas = document.createElement("canvas");
    canvas.className = "pdf-page-canvas";
    canvas.width = Math.ceil(viewport.width);
    canvas.height = Math.ceil(viewport.height);
    rec.canvas = canvas;
    rec.scaleKey = `${width}:${dpr}`;
    rec.body.appendChild(canvas);
    try {
      const task = page.render({ canvasContext: canvas.getContext("2d"), viewport });
      rec.renderTask = task;
      await task.promise;
    } finally {
      rec.renderTask = null;
      // PDF.js's decoded operator data need not live as long as the canvas.
      page.cleanup();
    }
    if (!current()) this.clearCanvas(rec, canvas);
  }

  clearCanvas(rec, canvas) {
    canvas.width = 0;
    canvas.height = 0;
    canvas.remove();
    if (rec.canvas === canvas) rec.canvas = null;
  }

  release(rec) {
    rec.lease++;
    if (rec.renderTask) rec.renderTask.cancel();
    if (rec.canvas) this.clearCanvas(rec, rec.canvas);
  }

  dispose() {
    if (this.disposed) return;
    this.disposed = true;
    if (this.frame !== null) window.cancelAnimationFrame(this.frame);
    this.scroller.removeEventListener("scroll", this.onScroll);
    window.removeEventListener("resize", this.onResize);
    document.removeEventListener("visibilitychange", this.onVisibility);
    for (const rec of this.records) this.release(rec);
    this.wanted.clear();
  }
}
