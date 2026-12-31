/* ---------- HTML e Markdown Inline ---------- */
static void fprint_esc_char(FILE *f, char c) {
    unsigned char u = (unsigned char)c;
    /* Difesa in profondità per i chiamanti che emettono un singolo byte:
     * XML 1.0 non ammette C0 tranne tab/LF/CR. Il testo multibyte passa
     * sempre da xml_sanitize_utf8() prima di arrivare qui. */
    if (u < 0x20 && u != '\t' && u != '\n' && u != '\r') return;
    switch (c) {
        case '&': fputs("&amp;", f); break;
        case '<': fputs("&lt;", f); break;
        case '>': fputs("&gt;", f); break;
        case '"': fputs("&quot;", f); break;
        default: fputc(c, f);
    }
}

static void fprint_esc(FILE *f, const char *s) {
    if (!s) return;
    char *clean = xml_sanitize_utf8(s);
    if (!clean) return;
    for (const char *p = clean; *p; p++) {
        fprint_esc_char(f, *p);
    }
    free(clean);
}

/* Encode path components in HTML/XHTML URLs; XML escaping alone leaves '#'
 * as a fragment delimiter and spaces/non-ASCII bytes ambiguous to readers. */
static void fprint_url_path(FILE *f, const char *s) {
    static const char hex[] = "0123456789ABCDEF";
    if (!s) return;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        unsigned char c = *p;
        if ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
            (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' || c == '/') {
            fputc(c, f);
        } else {
            fputc('%', f); fputc(hex[c >> 4], f); fputc(hex[c & 15], f);
        }
    }
}

/* Opzioni di resa inline: il corpo rende anche i link, l'indice no (un <a>
 * dentro l'<a> della voce non è valido), l'NCX vuole testo puro. */
#define MD_INLINE_LINKS 1u /* rendi [testo](url) come <a href> */
#define MD_INLINE_PLAIN 2u /* nessun tag: solo testo, con le etichette dei link */

/* "\\x" con x segno Markdown vale il carattere x, senza significato. La barra
 * davanti a un'altra barra o ad altro resta testo: "\\\\server" non cambia. */
static int md_is_escape(const char *p) {
    return p[0] == '\\' && p[1] && strchr("*_`[]()!#<>", p[1]);
}

/* Prima occorrenza non escapata di c. */
static const char *md_find_char(const char *p, char c) {
    while (*p) {
        if (md_is_escape(p)) { p += 2; continue; }
        if (*p == c) return p;
        p++;
    }
    return NULL;
}

/* Punteggiatura che inizia in p: ASCII, virgolette tipografiche, trattini,
 * puntini di sospensione e caporali. */
static int md_punct_at(const char *p) {
    const unsigned char *u = (const unsigned char *)p;
    if (u[0] < 0x80) return ispunct(u[0]) != 0;
    if (u[0] == 0xC2) return u[1] == 0xAB || u[1] == 0xBB;
    return u[0] == 0xE2 && u[1] == 0x80 &&
           ((u[2] >= 0x90 && u[2] <= 0x9F) || u[2] == 0xA6 || u[2] == 0xB9 || u[2] == 0xBA);
}

/* Spazio o punteggiatura (o inizio testo) subito prima di p. */
static int md_boundary_before(const char *start, const char *p) {
    if (p == start) return 1;
    const char *q = p - 1;
    while (q > start && ((unsigned char)*q & 0xC0) == 0x80) q--;
    return isspace((unsigned char)*q) || md_punct_at(q);
}

/* Regole CommonMark: un delimitatore apre solo se seguito da testo ("2 * 3"
 * resta letterale) e, davanti a punteggiatura, solo se preceduto da spazio o
 * punteggiatura. La chiusura è speculare. */
static int md_can_open(const char *start, const char *run, int n) {
    const char *after = run + n;
    if (!*after || isspace((unsigned char)*after)) return 0;
    return !md_punct_at(after) || md_boundary_before(start, run);
}

static int md_can_close(const char *start, const char *run, int n) {
    if (run == start || isspace((unsigned char)run[-1])) return 0;
    const char *after = run + n;
    const char *q = run - 1;
    while (q > start && ((unsigned char)*q & 0xC0) == 0x80) q--;
    return !md_punct_at(q) || !*after || isspace((unsigned char)*after) || md_punct_at(after);
}

/* Chiusura di una sequenza di n delimitatori m: non escapata, fuori dal
 * codice inline e preceduta da testo. */
static const char *md_find_closer(const char *start, char m, int n) {
    for (const char *q = start; *q;) {
        if (md_is_escape(q)) { q += 2; continue; }
        if (*q == '`') {
            const char *e = strchr(q + 1, '`');
            if (e) { q = e + 1; continue; }
        }
        if (q[0] == m && (n < 2 || q[1] == m) && (n < 3 || q[2] == m) &&
            md_can_close(start - 1, q, n) &&
            (m != '_' || !isalnum((unsigned char)q[n])))
            return q;
        q++;
    }
    return NULL;
}

/* Enfasi secondo CommonMark: le sequenze di `*` e `_` si raccolgono in una
 * passata, si accoppiano con la pila di delimitatori e si rendono nella
 * seconda passata. */
typedef struct {
    size_t pos, len, left;      /* posizione, lunghezza, caratteri non usati */
    int can_open, can_close, active;
    size_t nopen, nclose;
    unsigned char *open, *close; /* 1 = em, 2 = strong, in ordine di accoppiamento */
} MdDelim;

/* Lunghezza del costrutto indivisibile che inizia in p (escape, immagine
 * escapata, codice inline, link), 0 se non ce n'e' uno. */
static size_t md_atom_len(const char *p) {
    if (p[0] == '\\' && p[1] == '!' && p[2] == '[') return 3;
    if (md_is_escape(p)) return 2;
    if (*p == '`') {
        const char *end = strchr(p + 1, '`');
        if (end) return (size_t)(end + 1 - p);
    }
    if (*p == '[') {
        const char *cb = md_find_char(p + 1, ']');
        if (cb && cb[1] == '(') {
            const char *cp = md_find_char(cb + 2, ')');
            if (cp) return (size_t)(cp + 1 - p);
        }
    }
    return 0;
}

static int md_space_at(const char *p) {
    const unsigned char *u = (const unsigned char *)p;
    if (!u[0] || isspace(u[0])) return 1;
    /* spazi Unicode, compresi quelli stretti della tipografia francese */
    if (u[0] == 0xC2) return u[1] == 0xA0;
    if (u[0] == 0xE1) return u[1] == 0x9A && u[2] == 0x80;
    if (u[0] == 0xE3) return u[1] == 0x80 && u[2] == 0x80;
    if (u[0] != 0xE2) return 0;
    if (u[1] == 0x80) return (u[2] >= 0x80 && u[2] <= 0x8A) || u[2] == 0xAF;
    return u[1] == 0x81 && u[2] == 0x9F;
}

static void md_classify(const char *s, MdDelim *d) {
    const char *run = s + d->pos, *after = run + d->len, *before = run;
    if (before > s) {
        before--;
        while (before > s && ((unsigned char)*before & 0xC0) == 0x80) before--;
    }
    int bs = run == s || md_space_at(before), as = md_space_at(after);
    int bp = !bs && md_punct_at(before), ap = !as && md_punct_at(after);
    int left = !as && (!ap || bs || bp);
    int right = !bs && (!bp || as || ap);
    d->can_open = *run == '_' ? left && (!right || bp) : left;
    d->can_close = *run == '_' ? right && (!left || ap) : right;
}

static MdDelim *md_delimiters(const char *s, size_t *count) {
    MdDelim *d = NULL;
    size_t n = 0, cap = 0;
    for (const char *p = s; *p;) {
        size_t atom = md_atom_len(p);
        if (atom) { p += atom; continue; }
        if (*p != '*' && *p != '_') { p++; continue; }
        const char *q = p;
        while (*q == *p) q++;
        if (n == cap) {
            cap = cap ? cap * 2 : 8;
            MdDelim *grown = realloc(d, cap * sizeof *d);
            if (!grown) die("realloc");
            d = grown;
        }
        MdDelim *x = &d[n++];
        memset(x, 0, sizeof *x);
        x->pos = (size_t)(p - s);
        x->len = x->left = (size_t)(q - p);
        x->active = 1;
        md_classify(s, x);
        x->open = malloc(x->len);
        x->close = malloc(x->len);
        if (!x->open || !x->close) die("malloc");
        p = q;
    }
    for (size_t c = 0; c < n; c++) {
        while (d[c].active && d[c].can_close && d[c].left) {
            size_t o = c;
            int found = 0;
            while (o-- > 0) {
                if (!d[o].active || !d[o].can_open || !d[o].left || s[d[o].pos] != s[d[c].pos]) continue;
                /* "regola del 3" */
                if ((d[o].can_close || d[c].can_open) && (d[o].len + d[c].len) % 3 == 0 &&
                    (d[o].len % 3 || d[c].len % 3)) continue;
                found = 1;
                break;
            }
            if (!found) break;
            size_t use = d[o].left >= 2 && d[c].left >= 2 ? 2 : 1;
            d[o].open[d[o].nopen++] = (unsigned char)use;
            d[c].close[d[c].nclose++] = (unsigned char)use;
            d[o].left -= use;
            d[c].left -= use;
            for (size_t k = o + 1; k < c; k++) d[k].active = 0;
        }
    }
    *count = n;
    return d;
}

static void md_inline(FILE *f, const char *s, unsigned mdflags) {
    if (!s) return;
    char *clean = xml_sanitize_utf8(s);
    if (!clean) return;
    s = clean;
    const int plain = (mdflags & MD_INLINE_PLAIN) != 0;
    const int links = (mdflags & MD_INLINE_LINKS) != 0;
    const char *p = s;
    size_t ndelim = 0, nd = 0;
    MdDelim *delim = md_delimiters(s, &ndelim);
    while (*p) {
        /* An escaped image opener is literal as a whole: consuming only `\\!`
         * would expose `[label](url)` to the ordinary link parser. */
        if (p[0] == '\\' && p[1] == '!' && p[2] == '[') {
            fprint_esc_char(f, '!');
            fprint_esc_char(f, '[');
            p += 3;
            continue;
        }
        if (md_is_escape(p)) {
            fprint_esc_char(f, p[1]);
            p += 2;
            continue;
        }
        /* Codice inline `codice` */
        if (*p == '`') {
            const char *end = strchr(p + 1, '`');
            if (end) {
                if (!plain) fputs("<code>", f);
                for (const char *q = p + 1; q < end; q++) fprint_esc_char(f, *q);
                if (!plain) fputs("</code>", f);
                p = end + 1;
                continue;
            }
        }
        /* Link [testo](url): nel corpo diventa <a>, nell'indice resta il testo */
        if (*p == '[') {
            const char *cb = md_find_char(p + 1, ']');
            if (cb && cb[1] == '(') {
                const char *cp = md_find_char(cb + 2, ')');
                if (cp) {
                    size_t tlen = (size_t)(cb - (p + 1));
                    char *sub = malloc(tlen + 1);
                    if (links && !plain) {
                        fputs("<a href=\"", f);
                        for (const char *q = cb + 2; q < cp; q++) {
                            if (md_is_escape(q)) q++;
                            fprint_esc_char(f, *q);
                        }
                        fputs("\">", f);
                    }
                    if (sub) {
                        memcpy(sub, p + 1, tlen);
                        sub[tlen] = 0;
                        md_inline(f, sub, mdflags);
                        free(sub);
                    }
                    if (links && !plain) fputs("</a>", f);
                    p = cp + 1;
                    continue;
                }
            }
        }
        /* Grassetto e corsivo: tag e delimitatori non usati della sequenza */
        if (nd < ndelim && (size_t)(p - s) == delim[nd].pos) {
            MdDelim *d = &delim[nd++];
            for (size_t k = 0; k < d->nclose; k++)
                if (!plain) fputs(d->close[k] == 2 ? "</strong>" : "</em>", f);
            for (size_t k = 0; k < d->left; k++) fputc(*p, f);
            for (size_t k = d->nopen; k-- > 0;)
                if (!plain) fputs(d->open[k] == 2 ? "<strong>" : "<em>", f);
            p += d->len;
            free(d->open);
            free(d->close);
            continue;
        }
        fprint_esc_char(f, *p);
        p++;
    }
    free(delim);
    free(clean);
}

/* Corpo: resa inline completa (anche i link). */
static void fprint_md_inline(FILE *f, const char *s) {
    md_inline(f, s, MD_INLINE_LINKS);
}

/* Voce d'indice in HTML/XHTML: resa inline valida ma senza link annidati. */
static void fprint_md_toc(FILE *f, const char *s) {
    md_inline(f, s, 0);
}

/* Voce d'indice in testo puro (toc.ncx): nessun tag, nessun delimitatore. */
static void fprint_md_plain(FILE *f, const char *s) {
    md_inline(f, s, MD_INLINE_PLAIN);
}

/* Testo puro (senza tag ne' delimitatori, ma SENZA escape HTML) del titolo:
 * serve alle stringhe CSS delle testatine, dove `&amp;` resterebbe letterale.
 * Riusa fprint_md_plain su un file temporaneo e decodifica le quattro
 * entita' HTML in un'unica passata. Il chiamante libera il risultato. */
static char *md_plain_dup(const char *s) {
    FILE *tf = tmpfile();
    if (!tf) return dupstr("");
    fprint_md_plain(tf, s ? s : "");
    if (fflush(tf) != 0) { fclose(tf); return dupstr(""); }
    long sz = ftell(tf);
    if (sz < 0) sz = 0;
    rewind(tf);
    char *raw = malloc((size_t)sz + 1);
    if (!raw) { fclose(tf); return dupstr(""); }
    size_t rd = fread(raw, 1, (size_t)sz, tf);
    fclose(tf);
    raw[rd] = 0;
    char *out = malloc(rd + 1);
    if (!out) { free(raw); return dupstr(""); }
    size_t o = 0;
    for (size_t p = 0; p < rd;) {
        if (rd - p >= 5 && !strncmp(raw + p, "&amp;", 5)) { out[o++] = '&'; p += 5; }
        else if (rd - p >= 4 && !strncmp(raw + p, "&lt;", 4)) { out[o++] = '<'; p += 4; }
        else if (rd - p >= 4 && !strncmp(raw + p, "&gt;", 4)) { out[o++] = '>'; p += 4; }
        else if (rd - p >= 6 && !strncmp(raw + p, "&quot;", 6)) { out[o++] = '"'; p += 6; }
        else out[o++] = raw[p++];
    }
    out[o] = 0;
    free(raw);
    return out;
}

/* Stringa CSS tra virgolette per i contenuti delle margin box
 * (`content: "..."`): `\"` e `\\` escapati con backslash, i caratteri non
 * ASCII e di controllo con escape esadecimale a sei cifre (\\XXXXXX + spazio
 * terminatore). I byte non validi in UTF-8 diventano U+FFFD. */
static void fprint_css_string(FILE *f, const char *s) {
    fputc('"', f);
    const unsigned char *p = (const unsigned char *)(s ? s : "");
    while (*p) {
        unsigned char c = *p;
        if (c == '"' || c == '\\') { fputc('\\', f); fputc(c, f); p++; continue; }
        if (c >= 0x20 && c < 0x7f) { fputc(c, f); p++; continue; }
        uint32_t cp;
        int len;
        if ((c & 0xe0) == 0xc0 && (p[1] & 0xc0) == 0x80) {
            cp = ((uint32_t)(c & 0x1f) << 6) | (uint32_t)(p[1] & 0x3f); len = 2;
        } else if ((c & 0xf0) == 0xe0 && (p[1] & 0xc0) == 0x80 && (p[2] & 0xc0) == 0x80) {
            cp = ((uint32_t)(c & 0x0f) << 12) | ((uint32_t)(p[1] & 0x3f) << 6) | (uint32_t)(p[2] & 0x3f); len = 3;
        } else if ((c & 0xf8) == 0xf0 && (p[1] & 0xc0) == 0x80 && (p[2] & 0xc0) == 0x80 && (p[3] & 0xc0) == 0x80) {
            cp = ((uint32_t)(c & 0x07) << 18) | ((uint32_t)(p[1] & 0x3f) << 12) | ((uint32_t)(p[2] & 0x3f) << 6) | (uint32_t)(p[3] & 0x3f); len = 4;
        } else {
            cp = 0xfffd; len = 1;
        }
        fprintf(f, "\\%06X ", (unsigned)cp);
        p += len;
    }
    fputc('"', f);
}

/* Numero romano in minuscolo (pagine di frontmatter nell'indice). */
static void fprint_roman(FILE *f, int n) {
    static const struct { int v; const char *s; } tab[] = {
        {1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"},
        {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"},
        {5, "v"}, {4, "iv"}, {1, "i"},
    };
    for (size_t k = 0; k < sizeof tab / sizeof tab[0]; k++)
        while (n >= tab[k].v) { fputs(tab[k].s, f); n -= tab[k].v; }
}

/* Stampa paragrafo iniziale avvolgendo il primo carattere alfabetico in <span class="dropcap"> */
static void fprint_esc_with_dropcap(FILE *f, const char *s) {
    if (!s) return;
    char *clean = xml_sanitize_utf8(s);
    if (!clean) return;
    s = clean;
    const char *p = s;
    while (*p == ' ' || *p == '\t') p++;
    while (*p) {
        if (*p == '"' || *p == '\'' || *p == '`') {
            if (*p == '"') fputs("&quot;", f);
            else fputc(*p, f);
            p++;
        } else if ((unsigned char)p[0] == 0xC2 && ((unsigned char)p[1] == 0xAB || (unsigned char)p[1] == 0xBB)) {
            fwrite(p, 1, 2, f);
            p += 2;
        } else if ((unsigned char)p[0] == 0xE2 && (unsigned char)p[1] == 0x80 &&
                   ((unsigned char)p[2] >= 0x98 && (unsigned char)p[2] <= 0x9F)) {
            fwrite(p, 1, 3, f);
            p += 3;
        } else {
            break;
        }
    }
    if (!*p) { free(clean); return; }

    size_t glen = 0;
    unsigned char c = (unsigned char)*p;
    if (c < 0x80) {
        if (isalpha(c)) glen = 1;
    } else if ((c & 0xE0) == 0xC0 && (p[1] & 0xC0) == 0x80) {
        glen = 2;
    } else if ((c & 0xF0) == 0xE0 && (p[1] & 0xC0) == 0x80 && (p[2] & 0xC0) == 0x80) {
        glen = 3;
    } else if ((c & 0xF8) == 0xF0 && (p[1] & 0xC0) == 0x80 && (p[2] & 0xC0) == 0x80 && (p[3] & 0xC0) == 0x80) {
        glen = 4;
    }

    if (glen > 0) {
        const char *cls = "dropcap";
        if (glen == 1 && (*p == 'I' || *p == 'i')) {
            cls = "dropcap dropcap-i";
        } else if (glen == 1 && (*p == 'J' || *p == 'j')) {
            cls = "dropcap dropcap-j";
        } else if (glen == 2 && (unsigned char)p[0] == 0xC3 &&
                   ((unsigned char)p[1] >= 0x8C && (unsigned char)p[1] <= 0x8F)) {
            cls = "dropcap dropcap-i";
        }
        fprintf(f, "<span class=\"%s\">", cls);
        for (size_t i = 0; i < glen; i++) {
            if (p[i] == '&') fputs("&amp;", f);
            else if (p[i] == '<') fputs("&lt;", f);
            else if (p[i] == '>') fputs("&gt;", f);
            else fputc(p[i], f);
        }
        fprintf(f, "</span>");
        p += glen;
    }
    fprint_md_inline(f, p);
    free(clean);
}

/* Stampa paragrafo iniziale avvolgendo le prime 3 parole in <span class="first-phrase"> */
static void fprint_esc_with_first_phrase(FILE *f, const char *s) {
    if (!s) return;
    char *clean = xml_sanitize_utf8(s);
    if (!clean) return;
    s = clean;
    const char *p = s;
    while (*p == ' ' || *p == '\t') p++;
    int words = 0, literal_escaped_image = 0;
    const char *end_phrase = p;
    while (*end_phrase && words < 3) {
        if (*end_phrase == '!' && end_phrase > p && end_phrase[-1] == '\\' && end_phrase[1] == '[')
            literal_escaped_image = 1;
        if (*end_phrase == ')' && literal_escaped_image) {
            literal_escaped_image = 0;
            end_phrase++;
        } else if (*end_phrase == ' ' || *end_phrase == '\t') {
            words++;
            while (*end_phrase == ' ' || *end_phrase == '\t') end_phrase++;
        } else if (*end_phrase == ',' || *end_phrase == '.' || *end_phrase == ';' || *end_phrase == ':' || *end_phrase == '!' || *end_phrase == '?') {
            int escaped_image = *end_phrase == '!' && end_phrase > p && end_phrase[-1] == '\\' && end_phrase[1] == '[';
            end_phrase++;
            if (!escaped_image && !literal_escaped_image) break;
        } else {
            end_phrase++;
        }
    }
    if (end_phrase > p) {
        fprintf(f, "<span class=\"first-phrase\">");
        int code = 0;
        for (const char *q = p; q < end_phrase; q++) {
            if (!code && md_is_escape(q)) q++;
            else if (*q == '`') code = code ? 0 : strchr(q + 1, '`') != NULL;
            unsigned char c = (unsigned char)*q;
            if (c < 0x20 && c != '\t' && c != '\n' && c != '\r') continue;
            fprint_esc_char(f, *q);
        }
        fprintf(f, "</span>");
        fprint_md_inline(f, end_phrase);
    } else {
        fprint_md_inline(f, p);
    }
    free(clean);
}
