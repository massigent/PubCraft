const puppeteer = require(process.env.PUPPETEER_MODULE || 'puppeteer-core');
const { spawn } = require('child_process');
const { trackGui, stopGui, releaseBrowser } = require('./cleanup.cjs');
const fs = require('fs');
const path = require('path');
const os = require('os');
const net = require('net');
const assert = require('assert');

const wait = ms => new Promise(r => setTimeout(r, ms));

async function clickModalButton(page, re, label) {
  const ok = await page.evaluate((src) => {
    const regex = new RegExp(src, 'i');
    const btns = Array.from(document.querySelectorAll('#modalActions button'));
    const b = btns.find(x => regex.test(x.textContent));
    if (b) { b.click(); return true; }
    return false;
  }, re);
  assert(ok, `pulsante modale non trovato: ${label}`);
}

async function waitModal(page, timeoutMs = 8000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const visible = await page.$eval('#modal', el => !el.classList.contains('hidden')).catch(() => false);
    if (visible) return true;
    await wait(150);
  }
  return false;
}

(async () => {
  const root = path.resolve(__dirname, '..');
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'pubcraft-conflict-'));
  const vault = path.join(tmp, 'testbook');
  fs.mkdirSync(vault);

  fs.writeFileSync(path.join(vault, 'book.yaml'), `title: "Libro Conflitto"
author: "Autore Test"
language: "it"
style: "classic"
chapters:
  - file: "01.md"
    title: "Capitolo Uno"
  - file: "02.md"
    title: "Capitolo Due"
`);
  fs.writeFileSync(path.join(vault, '01.md'), '# Capitolo Uno\n\nTesto originale del capitolo uno.\n');
  fs.writeFileSync(path.join(vault, '02.md'), '# Capitolo Due\n\nTesto del capitolo due.\n');

  const port = await new Promise(resolve => {
    const server = net.createServer();
    server.listen(0, '127.0.0.1', () => {
      const port = server.address().port;
      server.close(() => resolve(port));
    });
  });

  const url = `http://127.0.0.1:${port}`;
  const server = spawn(process.env.PUBCRAFT_GUI_BIN || path.join(root, 'build/pubcraftgui'), [vault], {
    env: { ...process.env, HOME: tmp, PUBCRAFTGUI_LISTEN: `127.0.0.1:${port}`, PUBCRAFTGUI_NO_BROWSER: '1' },
    stdio: 'ignore',
  });
  trackGui(server);

  let browser, context, page;
  try {
    let ready = false;
    for (let i = 0; i < 100; i++) {
      try {
        const res = await fetch(`${url}/api/state`);
        if (res.ok) { ready = true; break; }
      } catch {}
      await wait(50);
    }
    assert(ready, 'server did not start');

    browser = await puppeteer.connect({
      browserURL: process.env.BROWSER_CDP_URL || 'http://127.0.0.1:9222',
    });
    context = await browser.createBrowserContext();
    page = await context.newPage();
    page.on('pageerror', err => console.log('PAGE ERROR:', err));
    await page.setViewport({ width: 1280, height: 800 });

    await page.goto(url);
    await page.waitForFunction(() => typeof currentFile !== 'undefined' && currentFile === '01.md');

    console.log('[Test 1] Conflitto 409: dialogo, bozza preservata, Annulla resta dirty...');
    await page.focus('#ta');
    await page.type('#ta', ' BOZZA_LOCALE_409');
    // Modifica esterna prima che l'autosave (debounce 800ms) parta.
    fs.appendFileSync(path.join(vault, '01.md'), '\nMODIFICA_ESTERNA_1\n');
    assert(await waitModal(page), 'il dialogo di conflitto deve apparire');
    const modalText1 = await page.$eval('#modalOut', el => el.textContent);
    assert(/01\.md|conflitto|conflict|modificat|changed/i.test(modalText1), `testo del dialogo inatteso: ${modalText1}`);
    let editorValue = await page.$eval('#ta', el => el.value);
    assert(editorValue.includes('BOZZA_LOCALE_409'), 'la bozza locale non deve andare persa');
    await clickModalButton(page, 'annulla|cancel', 'Annulla');
    await wait(300);
    editorValue = await page.$eval('#ta', el => el.value);
    assert(editorValue.includes('BOZZA_LOCALE_409'), 'dopo Annulla la bozza locale resta nell editor');
    const stillDirty = await page.evaluate(() => dirty);
    assert.strictEqual(stillDirty, true, 'dopo Annulla il capitolo resta dirty');
    console.log('  ✔ 409 intercettato, bozza preservata, Annulla lascia dirty.');

    console.log('[Test 2] Salva la mia versione come copia...');
    // Ritenta il salvataggio: deve riapparire il conflitto con la copia.
    await page.evaluate(() => saveNow());
    assert(await waitModal(page), 'il dialogo di conflitto deve riapparire');
    await clickModalButton(page, 'copia|copy', 'Salva come copia');
    await wait(1000);
    const filesAfterCopy = fs.readdirSync(vault).filter(f => f.endsWith('.md'));
    const copyFile = filesAfterCopy.find(f => f !== '01.md' && f !== '02.md' &&
      fs.readFileSync(path.join(vault, f), 'utf8').includes('BOZZA_LOCALE_409'));
    assert(copyFile, `deve esserci un nuovo file capitolo con la bozza locale (file: ${filesAfterCopy})`);
    const originalAfterCopy = fs.readFileSync(path.join(vault, '01.md'), 'utf8');
    assert(originalAfterCopy.includes('MODIFICA_ESTERNA_1'), 'il file originale su disco resta quello esterno');
    assert(!originalAfterCopy.includes('BOZZA_LOCALE_409'), 'la copia non deve toccare il file originale');
    const dirtyAfterCopy = await page.evaluate(() => dirty);
    assert.strictEqual(dirtyAfterCopy, false, 'dopo Salva come copia non deve riprovare il salvataggio in conflitto');
    // La navigazione non ritenta piu' lo stesso salvataggio destinato a fallire.
    await page.evaluate(() => openChapter('02.md'));
    await page.waitForFunction(() => currentFile === '02.md');
    const modalHidden = await page.$eval('#modal', el => el.classList.contains('hidden'));
    assert.strictEqual(modalHidden, true, 'nessun dialogo deve bloccare la navigazione dopo la copia');
    console.log(`  ✔ Copia salvata in ${copyFile}, originale intatto, navigazione libera.`);

    console.log('[Test 3] Ricarica dal disco scarta la bozza (con conferma)...');
    await page.evaluate(() => openChapter('01.md'));
    await page.waitForFunction(() => currentFile === '01.md' && !dirty);
    await page.focus('#ta');
    await page.type('#ta', ' BOZZA_DA_SCARTARE');
    fs.appendFileSync(path.join(vault, '01.md'), '\nMODIFICA_ESTERNA_2\n');
    assert(await waitModal(page), 'il dialogo di conflitto deve apparire (secondo scenario)');
    await clickModalButton(page, 'ricarica|reload', 'Ricarica dal disco');
    await wait(300);
    // Conferma esplicita dello scarto.
    assert(await waitModal(page), 'la conferma di scarto deve apparire');
    await clickModalButton(page, 'scarta|discard', 'Scarta la bozza e ricarica');
    await wait(800);
    editorValue = await page.$eval('#ta', el => el.value);
    assert(editorValue.includes('MODIFICA_ESTERNA_2'), 'dopo la ricarica l editor contiene il testo su disco');
    assert(!editorValue.includes('BOZZA_DA_SCARTARE'), 'la bozza locale scartata non deve restare');
    const dirtyAfterReload = await page.evaluate(() => dirty);
    assert.strictEqual(dirtyAfterReload, false, 'dopo la ricarica il capitolo non e dirty');
    await page.evaluate(() => openChapter('02.md'));
    await page.waitForFunction(() => currentFile === '02.md');
    const modalHidden2 = await page.$eval('#modal', el => el.classList.contains('hidden'));
    assert.strictEqual(modalHidden2, true, 'nessun dialogo deve bloccare la navigazione dopo la ricarica');
    console.log('  ✔ Ricarica dal disco con conferma: bozza scartata, navigazione libera.');

    console.log('==========================================================');
    console.log(' TUTTI I TEST DEL CONFLITTO CAPITOLO SUPERATI CON SUCCESSO! ');
    console.log('==========================================================');
  } finally {
    if (page) await page.close().catch(() => {});
    if (context) await context.close().catch(() => {});
    await releaseBrowser(browser);
    await stopGui(server);
    try {
      fs.rmSync(tmp, { recursive: true, force: true });
    } catch (_) {}
  }
})().catch(err => {
  console.error(err);
  process.exit(1);
});
