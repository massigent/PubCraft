/* ----------------------------------------------------- anteprima (iframe) */

/* Base tipografica = replica di styles/book.css. Gli override dello stile
 * del libro (preset o style.css del vault) arrivano dopo e vincono. */
const PREVIEW_BASE = `
  @font-face {
    font-family: 'Great Vibes';
    font-style: normal;
    font-weight: 400;
    src: url('/static/fonts/GreatVibes-Regular.ttf') format('truetype');
  }
  @font-face {
    font-family: 'Cinzel Decorative';
    font-style: normal;
    font-weight: 400;
    src: url('/static/fonts/CinzelDecorative-Regular.ttf') format('truetype');
  }
  @font-face {
    font-family: 'Mrs Saint Delafield';
    font-style: normal;
    font-weight: 400;
    src: url('/static/fonts/MrsSaintDelafield-Regular.ttf') format('truetype');
  }
  @font-face {
    font-family: 'Cormorant';
    font-style: normal;
    font-weight: 600;
    src: url('/static/fonts/Cormorant-SemiBold.ttf') format('truetype');
  }
  @font-face {
    font-family: 'Cormorant SC';
    font-style: normal;
    font-weight: 600;
    src: url('/static/fonts/CormorantSC-SemiBold.ttf') format('truetype');
  }
  @font-face {
    font-family: 'Bodoni Moda';
    font-style: normal;
    font-weight: 500;
    src: url('/static/fonts/BodoniModa_18pt-Medium.ttf') format('truetype');
  }
  @font-face {
    font-family: 'Montserrat';
    font-style: normal;
    font-weight: 700;
    src: url('/static/fonts/Montserrat-Bold.ttf') format('truetype');
  }
  body { margin: 0; background: #fffdf8; }
  .preview {
    font-family: Palatino, "Palatino Linotype", "Book Antiqua", Georgia, serif; line-height: 1.7;
    max-width: 44em; margin: 0 auto; padding: 26px 32px 60px;
    color: #1a1815; background: #fffdf8;
  }
  .preview .chtitle {
    font-size: 1.45em; margin: .4em 0 1.6em; text-align: center;
    font-variant: small-caps; letter-spacing: .06em; font-weight: bold;
  }
  .preview .chtitle::after {
    content: "\\2766"; display: block; color: #8a6d3b; font-size: .8em; margin-top: .4em;
  }
  .preview h1 {
    font-size: 1.35em; margin: 1.8em 0 .5em; text-align: left; font-weight: bold;
  }
  .preview h2 {
    font-size: 1.15em; margin: 1.8em 0 .5em; text-align: left; font-weight: bold;
  }
  .preview h3 { margin: 1.8em 0 .5em; font-size: 1.1em; }
  .preview p { text-align: justify; hyphens: auto; margin: .85em 0; text-indent: 1.5em; }
  .preview p.noindent, .preview .chtitle + p, .preview h1 + p, .preview h2 + p, .preview h3 + p, .preview .first-para, .preview hr + p, .preview hr.sb + p { text-indent: 0; }
  .preview .dropcap { font-size: inherit; }
  .preview .first-phrase {
    font-variant: small-caps;
    font-feature-settings: "smcp", "c2sc";
    letter-spacing: .06em;
    font-weight: 500;
  }
  .preview blockquote { border-left: none; text-align: center; font-style: italic; margin: 1.6em 2em; }
  .preview blockquote::before { content: "\\201c"; display: block; font-size: 2em; color: #8a6d3b; }
  .preview img { max-width: 100%; height: auto; display: block; margin: 1.4em auto; }
  .preview code { font-family: "SF Mono", Menlo, monospace; font-size: .9em;
    background: #efe9dd; padding: 1px 5px; border-radius: 4px; }
`;

const styleCssResponseCache = new Map();
const styleCssInflight = new Map();
const STYLE_CSS_CACHE_LIMIT = 32;
let styleCssGeneration = 0;

function fetchStyleCssText(url, cacheable = true) {
  if (cacheable && styleCssResponseCache.has(url)) {
    const text = styleCssResponseCache.get(url);
    styleCssResponseCache.delete(url);
    styleCssResponseCache.set(url, text);
    return Promise.resolve(text);
  }
  if (cacheable) {
    const pending = styleCssInflight.get(url);
    if (pending) return pending;
  }
  const request = (async () => {
    const res = await fetch(url);
    if (!res.ok) throw new Error("CSS request failed: " + res.status);
    return res.text();
  })();
  if (!cacheable) return request;
  styleCssInflight.set(url, request);
  request.then((text) => {
    styleCssInflight.delete(url);
    styleCssResponseCache.delete(url);
    styleCssResponseCache.set(url, text);
    while (styleCssResponseCache.size > STYLE_CSS_CACHE_LIMIT) {
      styleCssResponseCache.delete(styleCssResponseCache.keys().next().value);
    }
  }, () => {
    styleCssInflight.delete(url);
  });
  return request;
}

async function refreshStyle() {
  const generation = ++styleCssGeneration;
  const vault = (state && state.vault) || "";
  const id = state.book && state.book.style ? state.book.style : "classico";
  const f = state.book && state.book.font ? state.book.font : "";
  // ornamento di scena (default: asterischi)
  const sb = state.book && state.book.scenebreak ? state.book.scenebreak : "asterischi";
  // "custom" is the vault's style.css (server-side cssFor): never memoize or
  // deduplicate it, or a vault switch / external edit would serve stale CSS.
  const stylePromise = id === "classico"
    ? Promise.resolve("")
    : fetchStyleCssText("/api/stylecss?id=" + encodeURIComponent(id), id !== "custom").catch(() => "");
  const fontPromise = !f
    ? Promise.resolve("")
    : fetchStyleCssText("/api/fontcss?family=" + encodeURIComponent(f)).catch(() => "");
  const sceneBreakPromise = fetchStyleCssText("/api/scenebreakcss?id=" + encodeURIComponent(sb)).catch(() => "");
  const [styleText, fontText, sceneBreakText] = await Promise.all([stylePromise, fontPromise, sceneBreakPromise]);
  if (generation !== styleCssGeneration) return;
  if (((state && state.vault) || "") !== vault) return;
  styleCssText = styleText;
  bodyFontCssText = fontText;
  sceneBreakCssText = sceneBreakText;
}

// Links in the sandboxed srcdoc preview cannot open popups or top-level tabs
// (the iframe has only allow-same-origin). Delegate their clicks in the parent
// so https/mailto and target=_blank still reach window.open / the native
// external-link policy, while ordinary relative links stay inside the preview.
// In the native Linux window a target=_blank link is blocked by the sandbox
// before the external-link policy sees it, so the parent strips those targets.
function handlePreviewLinkClick(event) {
  try {
    const node = event && event.target && event.target.nodeType === 1
      ? event.target
      : event && event.target && event.target.parentElement;
    const anchor = node && node.closest ? node.closest("a[href]") : null;
    if (!anchor) return;
    const raw = String(anchor.getAttribute("href") || "").trim();
    if (!raw) return;
    const targetBlank = String(anchor.getAttribute("target") || "").trim().toLowerCase() === "_blank";
    const base = (typeof location !== "undefined" && location.href) || "http://127.0.0.1/";
    const u = new URL(raw, base);
    const scheme = u.protocol.toLowerCase();
    if (scheme !== "http:" && scheme !== "https:" && scheme !== "mailto:") return;
    const external = scheme === "mailto:" ||
      (typeof location !== "undefined" && u.origin !== location.origin);
    if (!targetBlank && !external) return;
    if (event.preventDefault) event.preventDefault();
    if (event.stopPropagation) event.stopPropagation();
    try { window.open(u.href, "_blank", "noopener"); } catch (_) {}
  } catch (_) {}
}

function stripPreviewLinkTargets(doc) {
  if (!window.__pubcraftNativeWindow || !doc || typeof doc.querySelectorAll !== "function") return;
  const links = doc.querySelectorAll("a[target], area[target]");
  for (let i = 0; i < links.length; i++) {
    links[i].removeAttribute("target");
  }
}

function wirePreviewLinks() {
  try {
    const doc = prevFrame && prevFrame.contentDocument;
    if (!doc) return;
    stripPreviewLinkTargets(doc);
    if (doc.__pubcraftPreviewLinksWired) return;
    doc.__pubcraftPreviewLinksWired = true;
    doc.addEventListener("click", handlePreviewLinkClick, true);
  } catch (_) {}
}

if (prevFrame && prevFrame.addEventListener) {
  prevFrame.addEventListener("load", wirePreviewLinks);
}

let debPrev = null;
function renderPreview() {
  clearTimeout(debPrev);
  debPrev = setTimeout(() => {
    let inner = marked.parse(formatMarkdownForBook(ta.value.replace(/^\uFEFF?---\r?\n[\s\S]*?\r?\n---\r?\n?/, "")));
    const curCh = (state.book && state.book.chapters) ? state.book.chapters.find((x) => x.file === currentFile) : null;
    const chType = (curCh && curCh.type) || "chapter";
    const isFront = (chType === "dedication" || chType === "epigraph");

    if (!isFront) {
      const op = (state.book && state.book.opening) || "dropcap";
      if (op === "smallcaps") {
        inner = inner.replace(/<p>([“"‘'«]*)([\p{L}\p{N}]+(?:\s+[\p{L}\p{N}]+){0,2})(.*?)<\/p>/u,
          '<p class="first-para">$1<span class="first-phrase">$2</span>$3</p>');
      } else if (op === "none") {
        inner = inner.replace(/<p>/, '<p class="first-para">');
      } else {
        inner = inner.replace(/<p>([“"‘'«]*)(\p{L})(.*?)<\/p>/u, (m, p1, p2, p3) => {
          let cls = "dropcap";
          const up = p2.toUpperCase();
          if (up === "I" || up === "Ì" || up === "Í" || up === "Î") cls = "dropcap dropcap-i";
          else if (up === "J") cls = "dropcap dropcap-j";
          return `<p class="first-para">${p1}<span class="${cls}">${p2}</span>${p3}</p>`;
        });
      }
    }

    let artClass = "preview";
    if (chType === "dedication") artClass += " preview-dedication";
    else if (chType === "epigraph") artClass += " preview-epigraph";
    else if (chType === "about-author") artClass += " preview-about-author";

    let title = "";
    // Se il corpo del markdown inizia già con un titolo H1, usiamo quello come intestazione del capitolo
    const firstH1Match = inner.match(/^\s*<h1(?:\s+[^>]*)?>([\s\S]*?)<\/h1>/i);
    if (firstH1Match && !isFront) {
      inner = inner.replace(/^\s*<h1(?:\s+[^>]*)?>([\s\S]*?)<\/h1>/i, '<h1 class="chtitle">$1</h1>');
    } else if (currentTitle && !isFront) {
      title = '<h1 class="chtitle">' + esc(currentTitle) + '</h1>';
    }
    const darkPreviewStyle = isDarkMode ? `
      html, body {
        background: #141414 !important;
        color: #f0ede6 !important;
      }
      header {
        border-bottom-color: #333333 !important;
      }
      .preview {
        background: #141414 !important;
        color: #f0ede6 !important;
      }
      .preview h1, .preview h2, .preview h3, .preview .chtitle, .preview p, .preview blockquote, .preview .dropcap {
        color: #f0ede6 !important;
      }
      .preview code {
        background: #252525 !important;
        color: #f0ede6 !important;
      }
      .preview .byline {
        color: #9c978e !important;
      }
      .preview blockquote::before, .preview hr.orn, .preview hr.sb::after, .preview .chtitle::after {
        color: #d8a85a !important;
      }
    ` : "";
    prevFrame.srcdoc =
      '<!doctype html><html><head><base href="/"><style>' + PREVIEW_BASE + '</style>' +
      '<style>' + styleCssText + bodyFontCssText + sceneBreakCssText + darkPreviewStyle + '</style></head><body>' +
      '<article class="' + artClass + '">' + title + inner + '</article></body></html>';
  }, 150);
}

