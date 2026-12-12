// Real PDF.js/browser regression using a synthetic multi-page PDF. This tests
// viewport rendering/lifecycle, not the separate print-renderer pipeline.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');
const puppeteer = require(process.env.PUPPETEER_MODULE || 'puppeteer-core');
const { trackGui, stopGui, releaseBrowser } = require('./cleanup.cjs');

function syntheticPDF(pages) {
  const objects = ['<< /Type /Catalog /Pages 2 0 R >>',
    `<< /Type /Pages /Count ${pages} /Kids [${Array.from({ length: pages }, (_, i) => `${3 + 2*i} 0 R`).join(' ')}] >>`];
  for (let i = 0; i < pages; i++) {
    objects.push(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 432 648] /Resources << >> /Contents ${4 + 2*i} 0 R >>`);
    const stream = '0.2 0.4 0.6 rg 36 36 80 100 re f\n';
    objects.push(`<< /Length ${Buffer.byteLength(stream)} >>\nstream\n${stream}endstream`);
  }
  let text = '%PDF-1.4\n'; const offsets = [0];
  objects.forEach((object, i) => { offsets.push(Buffer.byteLength(text)); text += `${i+1} 0 obj\n${object}\nendobj\n`; });
  const xref = Buffer.byteLength(text);
  text += `xref\n0 ${objects.length+1}\n0000000000 65535 f \n`;
  text += offsets.slice(1).map(offset => `${String(offset).padStart(10, '0')} 00000 n \n`).join('');
  text += `trailer\n<< /Size ${objects.length+1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
  return Buffer.from(text);
}

(async () => {
  const root = path.resolve(__dirname, '..');
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'pubcraft-watch-window-'));
  const vault = path.join(tmp, 'book'); fs.mkdirSync(vault);
  fs.writeFileSync(path.join(vault, 'book.yaml'), 'title: Synthetic Watch\nlanguage: it\nchapters:\n- file: 01.md\n  title: Chapter\n');
  fs.writeFileSync(path.join(vault, '01.md'), '# Chapter\nSynthetic content.\n');
  const server = spawn(process.env.PUBCRAFT_GUI_BIN || path.join(root, 'build', 'pubcraftgui'), [vault], {
    env: { ...process.env, HOME: path.join(tmp, 'home'), PUBCRAFTGUI_NO_BROWSER: '1', PUBCRAFTGUI_LISTEN: '127.0.0.1:0' },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  trackGui(server);
  let browser, context;
  try {
    const url = await new Promise((resolve, reject) => {
      let text = ''; const timeout = setTimeout(() => reject(Error('GUI readiness timeout')), 15000);
      server.stdout.on('data', chunk => { text += chunk; const match = text.match(/PubCraft GUI: (http:\/\/[^\s]+)/); if (match) { clearTimeout(timeout); resolve(match[1]); } });
      server.once('exit', code => { clearTimeout(timeout); reject(Error('GUI exited: '+code)); });
    });
    browser = await puppeteer.connect({ browserURL: process.env.BROWSER_CDP_URL || 'http://127.0.0.1:9222' });
    context = await browser.createBrowserContext(); const page = await context.newPage();
    await page.setViewport({ width: 1200, height: 900 });
    const errors = []; page.on('pageerror', error => errors.push(error.message));
    const pdf = syntheticPDF(120);
    await page.setRequestInterception(true);
    page.on('request', request => {
      if (new URL(request.url()).pathname === '/api/watch/pdf') request.respond({ status: 200, contentType: 'application/pdf', body: pdf });
      else request.continue();
    });
    await page.goto(url + '/watch');
    await page.waitForFunction(() => document.querySelectorAll('.pdf-page-card').length === 120 && watchPDFView?.records[0].canvas?.width > 0 && !watchPDFView.records[0].pending);
    const initial = await page.evaluate(() => {
      const canvases = [...document.querySelectorAll('.pdf-page-canvas')];
      return { pages: document.querySelectorAll('.pdf-page-card').length, canvases: canvases.length,
        pixels: canvases.reduce((sum, c) => sum + c.width*c.height, 0) };
    });
    assert(initial.canvases > 0 && initial.canvases <= 4, JSON.stringify(initial));
    await page.select('#jumpChapter', 'page-container-100');
    await page.waitForFunction(() => watchPDFView?.records[99].canvas?.width > 0 && !watchPDFView.records[99].pending);
    assert(await page.$$eval('.pdf-page-canvas', nodes => nodes.length <= 5));
    assert.equal(await page.$eval('#page-container-1', el => el.querySelectorAll('canvas').length), 0, 'offscreen first-page canvas must be released');
    await page.evaluate(() => { const scroller=document.getElementById('scrollContainer'); scroller.style.scrollBehavior='auto'; scroller.scrollTop=0; });
    await page.waitForFunction(() => watchPDFView?.records[0].canvas?.width > 0 && !watchPDFView.records[0].pending);
    await page.evaluate(async () => { await Promise.all(Array.from({ length: 4 }, () => renderRealPDF(document.getElementById('contentTarget')))); });
    await page.waitForFunction(() => document.querySelectorAll('.pdf-page-card').length === 120 && watchPDFView?.records[0].canvas?.width > 0 && !watchPDFView.records[0].pending);
    assert.equal(await page.$$eval('.pdf-page-card', nodes => new Set(nodes.map(n => n.id)).size), 120, 'concurrent reloads must not duplicate pages');
    await page.select('#viewMode', 'continuous');
    await page.waitForFunction(() => pdfDocInstance === null && document.querySelectorAll('.pdf-page-canvas').length === 0);
    await page.select('#viewMode', 'paged');
    // Re-opening paged mode reloads and re-renders the 120-page PDF: allow a slow, loaded host.
    await page.waitForFunction(() => watchPDFView?.records[0].canvas?.width > 0 && !watchPDFView.records[0].pending, { timeout: 90000 });
    assert.deepEqual(errors, []);
    // Confirm the real editor no longer polls at 400 ms while SSE is healthy.
    const editor = await context.newPage();
    let polls = 0, cssRequests = 0;
    editor.on('request', request => {
      const pathname = new URL(request.url()).pathname;
      if (pathname === '/api/vault-fingerprint') polls++;
      if (['/api/stylecss', '/api/fontcss', '/api/scenebreakcss'].includes(pathname)) cssRequests++;
    });
    await editor.goto(url);
    await editor.waitForFunction(() => appSyncConnected && !appSyncBusy && currentFile === '01.md');
    polls = 0; const initialCssRequests = cssRequests;
    await editor.evaluate(async () => { await refreshStyle(); await refreshStyle(); await refreshStyle(); });
    await new Promise(resolve => setTimeout(resolve, 2400));
    assert(polls <= 1, `idle editor made ${polls} fingerprint requests in 2.4s`);
    assert.equal(cssRequests, initialCssRequests, 'unchanged built-in CSS must stay cached');
    console.log(`PASS: real editor idle SSE traffic: ${polls} fingerprint requests in 2.4s; repeated CSS refreshes: 0 requests`);
    console.log('PASS: real PDF.js renders only the viewport of a 120-page PDF:', JSON.stringify(initial));
    console.log('PASS: page-100 jump, eviction/return, overlapping reloads and continuous/paged cleanup');
  } finally {
    if (context) await context.close();
    await releaseBrowser(browser);
    await stopGui(server);
    fs.rmSync(tmp, { recursive: true, force: true });
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
