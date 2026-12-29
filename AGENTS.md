# Instructions for coding and release agents

Read this file and [docs/RELEASING.md](docs/RELEASING.md) before changing builds,
download links, release metadata or GitHub releases.

## Public checkout / privacy

- This checkout is the sanitized, public repository. Do not bulk-copy a neighboring
  development/test folder into it. Import only reviewed source changes.
- Never commit manuscripts, personal project folders, private Scrivener templates,
  videos, diagnostics/configuration, local paths, secrets, `node_modules`, build
  outputs or internal audit notes. Regression fixtures must be synthetic.
- Inspect the working tree before changes; preserve other people's work. No
  destructive `reset`, `clean`, forced push, or silent deletion of existing files.
- Executables belong in GitHub Release assets, not Git. Keep the test workspace
  separate. Old local artifacts can be backed up outside this checkout, not
  silently included in a new release.

## Non-negotiable macOS compatibility contract

**The default distributed PubCraft.app is Universal 2: native Intel x86_64 AND
Apple Silicon arm64, with no Rosetta requirement.**

This applies to EVERY executable, not just the launcher:

1. `PubCraft.app/Contents/MacOS/pubcraft-launcher` (native AppKit / CFBundleExecutable);
2. `pubcraft` (C CLI);
3. `pubcraftgui` (Go GUI);
4. `pubcraft-html2pdf` (WebKit helper);
5. any additional Mach-O helper added later.

- `make all` is a native development build. **Never publish it as the macOS
  release.** `make app` / `make pkg-macos` explicitly rebuild both architectures.
- Required macOS downloads: DMG containing the convenient app, `.app.zip`, PKG
  and portable archive. Every one must contain the same verified Universal code.
- Run `make verify-macos-release` and the two native macOS test jobs against the
  SAME uploaded artifacts. Building/cross-compiling ARM64 on Intel is not a native
  ARM test. A Rosetta run is not a native Apple Silicon test.
- Do not weaken, skip, add a bypass for, or remove the architecture/signature
  guards to make a release green. If a dependency loses an architecture, stop
  publication and fix the build or request an explicit product-policy change.
- macOS minimum: 13.0 on both architectures. `.go-version` pins the release
  toolchain. A compiler upgrade must not silently raise the deployment minimum;
  the verifier checks each slice. A policy change needs documentation/review.
- Keep the native launcher in `src/pubcraft-launcher.m`. A system prebuilt
  AppleScript applet can silently raise the ARM minimum OS (even if the app's
  Info.plist says 13.0); do not substitute it for the compiled native launcher.
- Normalize public app permissions in disposable staging (not on a personal
  volume): app ZIP/DMG/PKG must not inherit owner-only modes. Preserve signatures
  and check every format against the same executable hashes.
- Assemble ALL resources first, sign each executable and finally the bundle,
  then verify signatures. Ad-hoc signing is NOT Developer ID signing/notarization.
  Do not describe an unsigned installer or non-notarized app as Apple-approved.

## Versions and immutable releases

- `VERSION` is the marketing/source version; `BUILD_NUMBER` is a positive,
  monotonically increasing Apple/installer build number. Increment both for a new
  release. Do not reuse an already published tag or overwrite its assets.
- Keep C, Go, NSIS and every localized welcome-version marker synchronized.
  `python3 scripts/check_release_version.py` must pass. Python release tools must
  read/write source text explicitly as UTF-8, not the Windows locale default.
- Preserve historical changelog/validation/release documents. Add a new release
  document; update live README links in English and Italian.
- Source, all platform binaries and the release tag must correspond to the same
  clean commit. Go build info must show that revision and `vcs.modified=false`.
  Do not mistake copied timestamps for source provenance.

## Validation and publication gates

- Use isolated temporary HOME/configuration and synthetic content for tests.
- Run uncached Go tests (`-race -count=1`), CLI tests, `go vet`, Python release-guard
  tests and the browser suite when relevant. The Go cache does not track the C
  executable used by tests.
- Native Linux/Windows build/package tests AND macOS Intel/ARM package tests must
  pass. A green compile job with a skipped/failed native test job is not approval.
- Verify fonts, notices, package contents, architecture, signatures and SHA-256
  hashes. Cross-build alone does not certify installation or GUI/PDF behavior.
- Publish from a draft only after checks and upload verification succeed. Use
  `set -e` / checked subprocesses: a failed validation MUST prevent publication.
  Drafts may not resolve via the REST releases-by-tag endpoint; inspect the draft
  by release ID or `gh release view`, not by publishing it to make lookup work.
- Verify remote asset digests against local files before/after publication.
- Report exactly which tests ran and which were skipped. Never equate XML parsing
  with full EPUB compliance, EPUBCheck samples with retailer certification, or
  architecture inspection with actual native execution.

## Igiene disco (regola comune animali/metabolica e progetti *-dev)

- Il launcher esegue all’avvio `dev-ram` e `dev-disk`; ripetili ai checkpoint significativi e prima di build o test onerosi. Se compare `AVVISO RAM` o `AVVISO DISCO`, riferisci subito a Massimo motivo e valori riportati. Un alert attivo viene mostrato anche da `/mnt/server/data/dev-hygiene/alert.txt`.
- `$HOME/.cache` e `$HOME/.npm` sono symlink a `/mnt/server/dev-cache/<utente>/`: la cache vive sul disco grande, non in `/home`. Verifica comunque il mount di `/mnt/server` prima di scritture onerose. Gli artefatti di prova (build, dipendenze copiate, screenshot) vanno solo lì, mai altrove in `$HOME`, in `/tmp` o in `/var/tmp`.
- La cache è a conservazione limitata: ciò che non viene toccato per 14 giorni viene rimosso in automatico dal timer giornaliero. Le evidenze che devono sopravvivere vanno dichiarate nel passaggio di consegne e copiate fuori dalla cache (repo, docs o storage autorizzato).

## Delega del codice
Ruoli: l'agente principale (Claude) dirige e supervisiona (piano, criteri di accettazione, verifica, correzioni); il lavoro pratico di codice può essere delegato a subagenti o a un modello operativo esterno. 
- **Nessuna domanda di avvio sui modelli.** Il Claude che l'utente ha scelto per la sessione dirige. **Regola operativa modelli (dal 2026-12-27, decisione dell'utente, finché non dice di cambiarla; sostituisce tutte le precedenti):** **Opus + Sol** (`openai/gpt-6.2-sol`, `--thinking high`) per brainstorming e decisioni importanti: scrive Opus, Sol dà il secondo parere. **Sonnet** (subagente Claude, o la sessione stessa se è Sonnet) gestisce l'operatività: prepara i compiti, lancia e segue i delegati, controlla diff, test e build, fa le verifiche di merito. **Lavoro vero (dal 2026-12-29, decisione dell'utente): solo Terra e Luna**, `--thinking high`: **Luna** (`openai/gpt-6-luna`) per lo sviluppo di volume, **Terra** (`openai/gpt-6.1-terra`) per correzioni e lavori più delicati. **Sol** (`openai/gpt-6.2-sol`) per le review. **DeepSeek non si usa più.** Non chiedere conferme. Se la quota di un modello finisce, fermarsi e avvisare l'utente, senza ripiegare da soli su altri modelli.
- Lancio: `~/.pi/agent/bin/pi -p --approve --model <modello> --thinking high --session-id <progetto>-<lavoro> -- "$(cat <file-compito>)"` (es. `--model openai/gpt-6-luna` per un lotto, `openai/gpt-6.1-terra` per una correzione, `openai/gpt-6.2-sol` per le review e il secondo parere). Per compiti piccoli `--thinking low`. Per correggere lo stesso lavoro rilanciare con lo stesso `--session-id`. Se il modello non risponde, controllare con `~/.pi/agent/bin/pi --list-models`. Subagenti Claude: strumento Agent con `model: sonnet`.
- Nei compiti per il delegato non inserire segreti, token né dati personali di utenti.
- Scrivere il compito (obiettivo, criteri di accettazione, file coinvolti, vincoli di questo file) in un file nello scratchpad e passarlo al delegato; lanciare in background (`nohup ... &`) e controllare l'esito dal file di output.
- Dopo il lancio verificare che il processo giri e che i file cambino; se esce senza modifiche, leggere l'output, correggere e rilanciare.
- A fine lavoro l'agente principale esegue direttamente la verifica: `make check` (e `cd tests && npm test` se tocca la parte browser), e controlla il diff. Se non va, rimanda al delegato con lo stesso `--session-id`.
- Riferire all'utente solo l'esito finale.

## Contesto lungo: /clear con passaggio di consegne (regola, dicembre 2026)
Il costo dei token cresce con la lunghezza della sessione (ogni turno rilegge tutto il contesto). Quindi:
1. **Appena un compito è chiuso** (o a ~120k token di contesto, o dopo ~150 turni se non vedi la dimensione), **fermati** e non iniziarne un altro nella stessa sessione. Mai nel mezzo di un debug: prima porta il lavoro a un punto stabile.
2. Aggiorna `HANDOFF.md` nella root del repo (se esiste già, mantieni la sua struttura e metti in cima «Prossimo passo»): obiettivo, cosa è fatto (sha dei commit), cosa resta, file e decisioni chiave, comandi da rilanciare, rischi aperti. Breve e preciso: chi riparte da zero deve capire solo da lì.
3. Scrivi a Massimo, come ultima cosa del messaggio: «Contesto lungo: fai `/clear` e incolla questo prompt:» seguito da un prompt di avvio breve (es. «Leggi AGENTS.md e HANDOFF.md, poi continua da: …»). Tu non puoi eseguire `/clear`: lo fa lui.
4. Non mettere nel passaggio segreti, token o dati personali.
