/* ---------- modello libro ---------- */
typedef enum {
    SEG_TEXT,
    SEG_SUBHEAD,
    SEG_H3,
    SEG_H4,
    SEG_IMAGE,
    SEG_BLOCKQUOTE,
    SEG_UL_ITEM,
    SEG_OL_ITEM,
    SEG_SCENE_BREAK,
    SEG_CODE_BLOCK,
    SEG_TABLE
} SegType;
typedef struct { SegType type; char *text; char *imgkey; char *caption; int num; int level; } Seg;
typedef struct { char *file; char *id; char *title; char *type; Seg *segs; size_t nseg, capseg; } Chapter;
/* voce dell'indice: level 0 = capitolo, 1 = sottocapo (SEG_SUBHEAD) */
typedef struct { int level, ch, sub; const char *title; const char *type; } TocEntry;
typedef struct {
    char *title, *author, *language, *fmtver, *pkgver, *bookuuid;
    char *style, *opening, *font, *scenebreak, *cover, *trim;
    int pages, bleed;
    int chapterstart_right; /* book.yaml `chapterstart: right` (default: any) */
    int runningheads; /* book.yaml `runningheads: true` (default: false) */
    int frontmatter_roman; /* book.yaml `frontmatternumbers: roman` (default: none) */
    int toc_subheads, toc_pagenumbers; /* config book.yaml `toc:` */
    char *vdir;
    Chapter *chs; size_t nch, capch;
    IdMap titles;
} Book;

/* font del corpo scelto nel vault (book.yaml font:) → nome famiglia CSS.
 * Solo nomi standard: se il font non è installato sul sistema, il browser
 * ricade su Georgia/serif (nessun danno). */
static const char *font_family_for(const char *id) {
    if (!id || !*id) return NULL;
    if (!strcmp(id, "ebgaramond")) return "EB Garamond";
    if (!strcmp(id, "librebaskerville")) return "Libre Baskerville";
    if (!strcmp(id, "lora")) return "Lora";
    if (!strcmp(id, "crimsonpro")) return "Crimson Pro";
    if (!strcmp(id, "spectral")) return "Spectral";
    return NULL;
}

static char *dupstr(const char *s) {
    if (!s) return NULL;
    size_t l = strlen(s);
    char *o = malloc(l + 1);
    memcpy(o, s, l + 1);
    return o;
}
/* bool YAML tollerante (true/yes/1, false/no/0, case-insensitive) */
/* Interpretazione booleana condivisa con la GUI (bookyaml.go `yamlBool`).
 * Accetta true/false, yes/no, on/off, 1/0 (case-insensitive); i valori vuoti,
 * assenti, `~` e `null` significano "non impostato" (resta il default).
 * Ritorna 1 = valore valido scritto in *out, 0 = non impostato, -1 = non valido. */
static int yaml_bool_parse(const char *s, int *out) {
    if (!s) return 0;
    while (*s == ' ' || *s == '\t') s++;
    size_t n = strlen(s);
    while (n > 0 && (s[n - 1] == ' ' || s[n - 1] == '\t' || s[n - 1] == '\r')) n--;
    if (n == 0) return 0;
    if (n >= 32) return -1;
    char buf[32];
    for (size_t i = 0; i < n; i++) buf[i] = (char)tolower((unsigned char)s[i]);
    buf[n] = 0;
    if (!strcmp(buf, "true") || !strcmp(buf, "yes") || !strcmp(buf, "on") || !strcmp(buf, "1")) {
        *out = 1;
        return 1;
    }
    if (!strcmp(buf, "false") || !strcmp(buf, "no") || !strcmp(buf, "off") || !strcmp(buf, "0")) {
        *out = 0;
        return 1;
    }
    if (!strcmp(buf, "~") || !strcmp(buf, "null")) return 0;
    return -1;
}

/* --- Tipi editoriali delle sezioni ---------------------------------------
 * Vocabolario unico condiviso con la GUI (booktypes.go): `colophon` è un alias
 * di `copyright`, la pagina di frontmatter che ospita entrambi. */
static int chapter_type_is(const char *t, const char *name) {
    return t && !strcmp(t, name);
}

static int type_is_copyright(const char *t) {
    return chapter_type_is(t, "copyright") || chapter_type_is(t, "colophon");
}

/* Sezioni di frontmatter che in stampa precedono l'indice quando stanno
 * all'inizio del libro (vedi export_print_book). */
static int type_is_print_frontmatter(const char *t) {
    return type_is_copyright(t) || chapter_type_is(t, "dedication") || chapter_type_is(t, "epigraph");
}

/* Indice del primo capitolo di corpo per la numerazione `frontmatternumbers:
 * roman`: il primo capitolo senza tipo dichiarato o di tipo `chapter`.
 * -1 se il libro non ha capitoli di corpo (tutto frontmatter). */
static int book_body_start_idx(const Book *bk) {
    for (size_t i = 0; i < bk->nch; i++) {
        const char *t = bk->chs[i].type;
        if (!t || !*t || chapter_type_is(t, "chapter")) return (int)i;
    }
    return -1;
}

/* Limite KDP per i tascabili: oltre 828 pagine Amazon rifiuta il libro. */
static int kdp_page_limit_exceeded(int pages) { return pages > 828; }

/* --- Politica degli indici: fonte canonica unica --------------------------
 * Questa tabella è l'unico posto che decide se un tipo di sezione compare
 * nell'indice, e per quale formato. NON decide la resa del corpo (titolo di
 * capitolo, capolettera, pagina di frontmatter): quella resta nel writer di
 * stampa, così "inclusione nell'indice" e "visibilità nel corpo" restano
 * ortogonali. Un tipo assente dalla tabella è sconosciuto (avviso, incluso).
 *
 * I due writer ebook (nav.xhtml e toc.ncx) usano TOC_FMT_EBOOK per costruzione:
 * le due liste non possono divergere.
 *
 * Matrice attuale (verificata da TestTocPolicyMatrix per stampa ed ebook, e
 * internamente da tests/check_core.c per tutti i formati compreso HTML: la
 * colonna HTML non è verificabile end-to-end finché l'importazione dagli
 * archivi non conserva il tipo di sezione):
 *                        stampa  ebook  html
 *   chapter                sì      sì    sì
 *   dedication             no      sì    sì
 *   epigraph               no      sì    sì
 *   copyright/colophon     no      sì    sì
 *   about-author           sì      sì    sì
 *   acknowledgments        sì      sì    sì
 *   prologue               sì      sì    sì
 *   epilogue               sì      sì    sì
 *   preface                sì      sì    sì
 *   (tipo non dichiarato)  sì      sì    sì
 *   tipo sconosciuto       sì      sì    sì  (+ avviso)
 */
typedef enum { TOC_FMT_PRINT = 0, TOC_FMT_EBOOK, TOC_FMT_HTML, TOC_FMT_COUNT } TocFormat;

typedef struct {
    const char *type;              /* "" = tipo non dichiarato */
    unsigned include[TOC_FMT_COUNT];
} TocPolicyEntry;

static const TocPolicyEntry TOC_POLICY[] = {
    /*                                  PRINT EBOOK HTML */
    {"chapter",         {                 1,    1,   1 }},
    {"dedication",      {                 0,    1,   1 }},
    {"epigraph",        {                 0,    1,   1 }},
    {"copyright",       {                 0,    1,   1 }},
    {"about-author",    {                 1,    1,   1 }},
    {"acknowledgments", {                 1,    1,   1 }},
    {"prologue",        {                 1,    1,   1 }},
    {"epilogue",        {                 1,    1,   1 }},
    {"preface",         {                 1,    1,   1 }},
    {"",                {                 1,    1,   1 }},
};
#define TOC_POLICY_N (sizeof TOC_POLICY / sizeof TOC_POLICY[0])

/* colophon è un alias editoriale di copyright: la tabella non lo duplica. */
static const char *toc_policy_canonical(const char *t) {
    if (!t) return "";
    return type_is_copyright(t) ? "copyright" : t;
}

static int toc_policy_is_known(const char *t) {
    const char *c = toc_policy_canonical(t);
    for (size_t i = 0; i < TOC_POLICY_N; i++)
        if (!strcmp(TOC_POLICY[i].type, c)) return 1;
    return 0;
}

static int toc_policy_includes(const char *t, TocFormat fmt) {
    if (fmt < 0 || fmt >= TOC_FMT_COUNT) return 1;
    const char *c = toc_policy_canonical(t);
    for (size_t i = 0; i < TOC_POLICY_N; i++)
        if (!strcmp(TOC_POLICY[i].type, c)) return (int)TOC_POLICY[i].include[fmt];
    return 1; /* tipo sconosciuto: incluso, come prima (con avviso) */
}

/* Elenco dei tipi supportati, generato dalla tabella (unica fonte). */
static void print_supported_types(FILE *f) {
    int first = 1;
    for (size_t i = 0; i < TOC_POLICY_N; i++) {
        if (!TOC_POLICY[i].type[0]) continue;
        if (!first) fputs(", ", f);
        fputs(TOC_POLICY[i].type, f);
        if (!strcmp(TOC_POLICY[i].type, "copyright")) fputs(" (colophon alias)", f);
        first = 0;
    }
}

/* Avvisa (senza interrompere) per i tipi di sezione non riconosciuti: il
 * capitolo viene impaginato come capitolo normale e i contenuti restano. */
static void warn_unknown_chapter_types(const Book *bk) {
    if (!bk) return;
    char seen[16][64];
    size_t nseen = 0;
    for (size_t i = 0; i < bk->nch; i++) {
        const char *t = bk->chs[i].type;
        if (!t || !*t || toc_policy_is_known(t)) continue;
        int dup = 0;
        for (size_t k = 0; k < nseen; k++)
            if (!strcmp(seen[k], t)) dup = 1;
        if (dup) continue;
        if (nseen < sizeof seen / sizeof seen[0]) {
            snprintf(seen[nseen], sizeof seen[nseen], "%s", t);
            nseen++;
            fprintf(stderr,
                    "avviso: tipo di sezione '%s' non riconosciuto (capitolo %zu): "
                    "impaginato come capitolo normale. Tipi supportati: ",
                    t, i + 1);
            print_supported_types(stderr);
            fputs(".\n", stderr);
        }
    }
}

/* Costruisce la lista delle voci dell'indice a partire dal libro.
 * with_subheads: include i SEG_SUBHEAD dei capitoli (config toc.subheads).
 * fmt: formato di destinazione; l'inclusione per tipo è decisa solo da
 *      TOC_POLICY (toc_policy_includes), mai da questo writer.
 * Ritorna il numero di voci.
 * Le voci puntano a memoria del Book: non liberare i campi stringa. */
static size_t book_build_toc(const Book *bk, TocEntry **out, int with_subheads, TocFormat fmt) {
    TocEntry *v = NULL;
    size_t n = 0, cap = 0;
    for (size_t i = 0; i < bk->nch; i++) {
        const Chapter *c = &bk->chs[i];
        if (!toc_policy_includes(c->type, fmt)) continue;
        if (n == cap) {
            cap = cap ? cap * 2 : 16;
            v = realloc(v, cap * sizeof *v);
        }
        v[n].level = 0;
        v[n].ch = (int)i;
        v[n].sub = 0;
        v[n].title = c->title && *c->title ? c->title : "Capitolo";
        v[n].type = c->type;
        n++;
        if (with_subheads) {
            int subn = 0;
            for (size_t j = 0; j < c->nseg; j++) {
                if (c->segs[j].type != SEG_SUBHEAD) continue;
                if (n == cap) {
                    cap = cap ? cap * 2 : 16;
                    v = realloc(v, cap * sizeof *v);
                }
                v[n].level = 1;
                v[n].ch = (int)i;
                v[n].sub = ++subn;
                v[n].title = c->segs[j].text && *c->segs[j].text ? c->segs[j].text : "Sezione";
                v[n].type = c->type;
                n++;
            }
        }
    }
    *out = v;
    return n;
}

/* Chiave di ancoraggio stabile di una voce TOC (usata nei marcatori nascosti
 * e nella mappa pagina: es. "ch3" per il capitolo 3, "ch3-s2" per il suo
 * secondo sottocapo). */
static void toc_anchor_key(char *buf, size_t cap, const TocEntry *e) {
    if (e->level == 0) snprintf(buf, cap, "ch%d", e->ch + 1);
    else snprintf(buf, cap, "ch%d-s%d", e->ch + 1, e->sub);
}

static void chap_add_seg_full(Chapter *c, SegType t, const char *text,
                             const char *imgkey, const char *caption, int num, int level) {
    if (c->nseg == c->capseg) {
        c->capseg = c->capseg ? c->capseg * 2 : 8;
        c->segs = realloc(c->segs, c->capseg * sizeof *c->segs);
    }
    Seg *s = &c->segs[c->nseg++];
    s->type = t;
    s->text = dupstr(text);
    s->imgkey = dupstr(imgkey);
    s->caption = dupstr(caption);
    s->num = num;
    s->level = level;
}
static void chap_add_seg(Chapter *c, SegType t, const char *text,
                         const char *imgkey, const char *caption) {
    chap_add_seg_full(c, t, text, imgkey, caption, 0, 0);
}
static Chapter *book_new_chapter(Book *bk, const char *id, const char *title) {
    if (bk->nch == bk->capch) {
        bk->capch = bk->capch ? bk->capch * 2 : 16;
        bk->chs = realloc(bk->chs, bk->capch * sizeof *bk->chs);
    }
    Chapter *c = &bk->chs[bk->nch++];
    memset(c, 0, sizeof *c);
    c->id = dupstr(id);
    c->title = dupstr(title);
    return c;
}

