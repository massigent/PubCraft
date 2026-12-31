/* ---- lettura vault ---- */
typedef struct { char *file, *id, *title, *type; } ChEntry;
/* Trova la riga di chiusura del front matter a inizio documento: una riga
 * fatta solo di trattini (>=3) con eventuale whitespace ai bordi. Ritorna
 * l'offset del carattere NEWLINE che la precede, o NULL se assente. */
static const char *find_frontmatter_close(const char *md) {
    if (!md) return NULL;
    const char *nl = strchr(md, '\n'); /* salta la riga di apertura */
    while (nl) {
        const char *line = nl + 1;
        const char *next = strchr(line, '\n');
        const char *end = next ? next : line + strlen(line);
        const char *s = line, *e = end;
        while (s < e && (*s == ' ' || *s == '\t' || *s == '\r')) s++;
        while (e > s && (e[-1] == ' ' || e[-1] == '\t' || e[-1] == '\r')) e--;
        int ok = ((size_t)(e - s) >= 3);
        for (const char *q = s; ok && q < e; q++)
            if (*q != '-') ok = 0;
        if (ok) return nl;
        nl = next;
    }
    return NULL;
}
#include "../chapter_unicode_letters.h"

static int chapter_unicode_letter(unsigned int r) {
    size_t lo = 0, hi = sizeof chapter_letter_ranges / sizeof chapter_letter_ranges[0];
    while (lo < hi) {
        size_t mid = lo + (hi - lo) / 2;
        if (r < chapter_letter_ranges[mid].lo) hi = mid;
        else if (r > chapter_letter_ranges[mid].hi) lo = mid + 1;
        else return 1;
    }
    return 0;
}

static void normalize_chapter_name(const char *src, char *out, size_t cap) {
    size_t n = 0;
    int pending_space = 0;
    const unsigned char *p = (const unsigned char *)src;
    while (*p && n + 1 < cap) {
        unsigned int r = *p++;
        if (r >= 0x80) {
            unsigned int value = 0, min = 0;
            int count = 0;
            if (r >= 0xc2 && r <= 0xdf) { value = r & 31; count = 1; min = 0x80; }
            else if (r >= 0xe0 && r <= 0xef) { value = r & 15; count = 2; min = 0x800; }
            else if (r >= 0xf0 && r <= 0xf4) { value = r & 7; count = 3; min = 0x10000; }
            int i = 0;
            while (i < count && p[i] && (p[i] & 0xc0) == 0x80) { value = (value << 6) | (p[i] & 63); i++; }
            if (count && i == count && value >= min && value <= 0x10ffff && !(value >= 0xd800 && value <= 0xdfff)) { p += count; r = value; }
            else r = 0xfffd;
        }
        int ascii_word = (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9');
        if (ascii_word || (r >= 128 && chapter_unicode_letter(r))) {
            if (pending_space && n && n + 1 < cap) out[n++] = ' ';
            if (n + 1 < cap) out[n++] = ascii_word ? (char)(r >= 'A' && r <= 'Z' ? r + 32 : r) : '\1';
            pending_space = 0;
        } else if (n) pending_space = 1;
    }
    out[n] = 0;
}

static void chapter_file_name(const char *file, char *out, size_t cap) {
    const char *base = file;
    for (const char *p = file; *p; p++) if (*p == '/' || *p == '\\') base = p + 1;
    const char *end = strrchr(base, '.');
    if (!end) end = base + strlen(base);
    size_t n = (size_t)(end - base);
    char tmp[PATH_MAX];
    if (n >= sizeof tmp) n = sizeof tmp - 1;
    memcpy(tmp, base, n); tmp[n] = 0;
    size_t i = 0;
    while (isdigit((unsigned char)tmp[i])) i++;
    if (i && (tmp[i] == '-' || tmp[i] == '_' || tmp[i] == ' ')) {
        while (tmp[i] == '-' || tmp[i] == '_' || tmp[i] == ' ') i++;
        memmove(tmp, tmp + i, strlen(tmp + i) + 1);
    }
    normalize_chapter_name(tmp, out, cap);
}

typedef struct { const char *type; const char *name; } ChapterTypeName;
static const ChapterTypeName chapter_type_names[] = {
    {"copyright", "copyright"}, {"copyright", "colophon"},
    {"copyright", "pagina copyright"}, {"copyright", "copyright page"},
    {"dedication", "dedica"}, {"dedication", "dedication"},
    {"epigraph", "epigrafe"}, {"epigraph", "epigraph"}, {"epigraph", "esergo"},
    {"prologue", "prologo"}, {"prologue", "prologue"},
    {"epilogue", "epilogo"}, {"epilogue", "epilogue"},
    {"about-author", "autore"}, {"about-author", "l autore"},
    {"about-author", "sull autore"}, {"about-author", "nota sull autore"},
    {"about-author", "about"}, {"about-author", "about author"}, {"about-author", "about the author"},
    {"acknowledgments", "ringraziamenti"}, {"acknowledgments", "ringraziamento"},
    {"acknowledgments", "acknowledgments"}, {"acknowledgments", "acknowledgements"},
    {"preface", "prefazione"}, {"preface", "preface"}, {"preface", "foreword"},
};

static const struct { const char *type, *name; } chapter_type_prefixes[] = {
    {"preface", "prefazione"},
    {"preface", "preface"},
    {"preface", "foreword"},
    {"prologue", "prologo"},
    {"prologue", "prologue"},
    {"epilogue", "epilogo"},
    {"epilogue", "epilogue"},
    {"acknowledgments", "ringraziamenti"},
    {"acknowledgments", "acknowledgments"},
    {"acknowledgments", "acknowledgements"},
    {"dedication", "dedica a"},
    {"dedication", "dedica ai"},
    {"dedication", "dedica al"},
    {"dedication", "dedica alla"},
    {"dedication", "dedica alle"},
    {"dedication", "dedica agli"},
    {"dedication", "dedica per"},
    {"dedication", "dedication to"},
    {"dedication", "dedication for"},
};

static const char *infer_chapter_type(const char *file, const char *title) {
    char file_name[PATH_MAX], title_name[PATH_MAX];
    chapter_file_name(file, file_name, sizeof file_name);
    normalize_chapter_name(title, title_name, sizeof title_name);
    for (size_t i = 0; i < sizeof chapter_type_names / sizeof chapter_type_names[0]; i++)
        if (!strcmp(file_name, chapter_type_names[i].name) || !strcmp(title_name, chapter_type_names[i].name))
            return chapter_type_names[i].type;
    /* Titoli lunghi che iniziano con il nome della sezione ("Prefazione
     * all'edizione italiana", "Dedica a mia madre"). */
    for (size_t i = 0; i < sizeof chapter_type_prefixes / sizeof chapter_type_prefixes[0]; i++) {
        const char *name = chapter_type_prefixes[i].name;
        size_t n = strlen(name);
        if ((!strncmp(file_name, name, n) && file_name[n] == ' ') ||
            (!strncmp(title_name, name, n) && title_name[n] == ' '))
            return chapter_type_prefixes[i].type;
    }
    return "chapter";
}

/* MinGW non ha strndup. */
static char *dupn(const char *s, size_t n) {
    char *d = malloc(n + 1);
    if (d) { memcpy(d, s, n); d[n] = 0; }
    return d;
}

static void add_inline_text_segment(Chapter *c, const char *start, size_t len) {
    while (len && (start[len - 1] == ' ' || start[len - 1] == '\t')) len--;
    while (len && (*start == ' ' || *start == '\t')) { start++; len--; }
    if (!len) return;
    char *text = dupn(start, len);
    if (text) { chap_add_seg(c, SEG_TEXT, text, NULL, NULL); free(text); }
}

/* Do not split inside code or an open emphasis delimiter. */
static int inline_image_in_span(const char *line, const char *image) {
    int emphasis = 0;
    for (const char *p = line; p < image;) {
        if (*p == '\\' && p + 1 < image) { p += 2; continue; }
        if (*p == '`') {
            const char *start = p;
            while (*p == '`') p++;
            size_t count = (size_t)(p - start);
            const char *q = p;
            while (*q) {
                if (*q != '`') { q++; continue; }
                const char *end = q;
                while (*end == '`') end++;
                if ((size_t)(end - q) == count) {
                    if (image < end) return 1;
                    p = end;
                    break;
                }
                q = end;
            }
            continue;
        }
        if (*p == '*' || *p == '_') {
            char mark = *p;
            const char *start = p;
            while (p < image && *p == mark) p++;
            size_t count = (size_t)(p - start);
            int shift = mark == '*' ? 0 : 2;
            int bits = ((count & 1) ? 1 << shift : 0) | (((count / 2) & 1) ? 2 << shift : 0);
            int width = count > 3 ? 3 : (int)count;
            int left = md_can_open(line, start, (int)count) && md_find_closer(image, mark, width);
            int right = md_can_close(line, start, (int)count);
            if (mark == '_') {
                if (start > line && isalnum((unsigned char)start[-1])) left = 0;
                if (isalnum((unsigned char)*p)) right = 0;
            }
            /* chiude ciò che è aperto, apre ciò che non lo è */
            int closing = right ? emphasis & bits : 0;
            emphasis &= ~closing;
            if (left) emphasis |= bits & ~closing;
        } else p++;
    }
    return emphasis != 0;
}

/* ")" che chiude "(destinazione)": ammette parentesi bilanciate nel nome del
 * file e parentesi qualsiasi dentro un titolo tra virgolette. */
static const char *image_dest_close(const char *open) {
    int depth = 0;
    char quote = 0;
    const char *from = open + 1;
    while (*from == ' ' || *from == '\t') from++;
    if (*from == '<') { /* <percorso con ) e spazi> */
        const char *gt = md_find_char(from + 1, '>');
        from = gt ? gt + 1 : open + 1;
    } else from = open + 1;
    for (const char *p = from; *p; p++) {
        if (md_is_escape(p)) { p++; continue; }
        if (quote) { if (*p == quote) quote = 0; continue; }
        if ((*p == '"' || *p == '\'') && (p[-1] == ' ' || p[-1] == '\t') && strchr(p + 1, *p))
            quote = *p;
        else if (*p == '(') depth++;
        else if (*p == ')') {
            if (!depth) return p;
            depth--;
        }
    }
    return NULL;
}

/* Riduce (<a b.png> "Titolo") al solo percorso, senza escape. Il titolo può
 * essere tra virgolette, apici o parentesi. */
static void image_dest_clean(char *src) {
    char *from = src;
    while (*from == ' ' || *from == '\t') from++;
    size_t n = strlen(from);
    while (n && (from[n - 1] == ' ' || from[n - 1] == '\t')) from[--n] = 0;
    const char *gt = *from == '<' ? md_find_char(from + 1, '>') : NULL;
    if (gt) {
        from++;
        from[gt - from] = 0;
    } else if (n >= 3 && (from[n - 1] == '"' || from[n - 1] == '\'' || from[n - 1] == ')')) {
        char first = from[n - 1] == ')' ? '(' : from[n - 1];
        for (size_t i = n - 2; i > 0; i--) {
            if (from[i] == first && (from[i - 1] == ' ' || from[i - 1] == '\t')) {
                while (i && (from[i - 1] == ' ' || from[i - 1] == '\t')) i--;
                from[i] = 0;
                break;
            }
        }
    }
    char *out = src;
    for (const char *p = from; *p; p++) {
        if (md_is_escape(p)) p++;
        *out++ = *p;
    }
    *out = 0;
}

static int add_inline_image_segments(Chapter *c, const char *vdir, const char *line) {
    const char *cursor = line, *search = line;
    int found = 0;
    while ((search = strstr(search, "![")) != NULL) {
        const char *im = search;
        size_t escapes = 0;
        for (const char *p = im; p > line && p[-1] == '\\'; p--) escapes++;
        if ((escapes & 1) || inline_image_in_span(line, im)) { search = im + 2; continue; }
        const char *cb = im + 2, *slash_close = NULL;
        int brackets = 0;
        for (; *cb; cb++) {
            if (md_is_escape(cb)) {
                /* "C:\](x.png)": se non c'e' altra chiusura, la barra e' testo */
                if (!slash_close && !brackets && cb[1] == ']' && cb[2] == '(') slash_close = cb + 1;
                cb++;
                continue;
            }
            if (*cb == '[') brackets++;
            else if (*cb == ']') {
                if (!brackets) break;
                brackets--;
            }
        }
        if (!*cb) cb = slash_close;
        const char *op = cb && cb[1] == '(' ? cb + 1 : NULL;
        const char *cl = op ? image_dest_close(op) : NULL;
        const char *nested = strstr(im + 2, "![");
        if (!cb || !op || !cl || (nested && nested < cl)) { search = im + 2; continue; }
        size_t capn = (size_t)(cb - (im + 2));
        size_t srcn = (size_t)(cl - (op + 1));
        char *cap = dupn(im + 2, capn);
        char *src = dupn(op + 1, srcn);
        if (src) image_dest_clean(src);
        int safe = cap && src && *src && src[0] != '/' && src[0] != '\\' && !has_dotdot_component(src) &&
                   !strchr(src, '\\') && !strchr(src, ':') && vault_contains(vdir, src) == 0;
        char full[PATH_MAX];
        if (safe) {
            snprintf(full, sizeof full, "%s/%s", vdir, src);
            safe = access(full, R_OK) == 0;
        }
        if (!safe) {
            free(cap); free(src);
            search = im + 2; /* lascia il riferimento invalido come testo e continua */
            continue;
        }
        add_inline_text_segment(c, cursor, (size_t)(im - cursor));
        const char *rel = src;
        if (!strncmp(rel, "./", 2)) rel += 2;
        if (!strncmp(rel, "images/", 7)) rel += 7;
        chap_add_seg(c, SEG_IMAGE, rel, NULL, *cap ? cap : NULL);
        free(cap); free(src);
        found = 1;
        cursor = cl + 1;
        search = cursor;
    }
    if (!found) return 0;
    add_inline_text_segment(c, cursor, strlen(cursor));
    return 1;
}

static int load_vault(const char *vdir, Book *bk) {
    memset(bk, 0, sizeof *bk);
    bk->vdir = dupstr(vdir);
    char yml[PATH_MAX];
    snprintf(yml, sizeof yml, "%s/book.yaml", vdir);
    size_t n = 0;
    char *xy = (char *)read_file(yml, &n);
    if (!xy) { fprintf(stderr, "errore: %s assente (non e' un vault)\n", yml); return -1; }
    normalize_text_buffer(xy, &n);
    {
        /* Lettura strutturale dell'uuid: gestisce chiavi quotate e block
         * scalar "|-" con la stessa semantica del Go. Le forme non supportate
         * vengono segnalate e lasciate a ensure_book_uuid, che rifiuterà la
         * build senza modificare il file. */
        UUIDScan us;
        if (uuid_scan(xy, n, &us) == 0) {
            free(bk->bookuuid);
            bk->bookuuid = dupstr(us.chosen);
        } else {
            fprintf(stderr, "avviso: %s\n", us.errmsg);
            free(bk->bookuuid);
            bk->bookuuid = dupstr("");
        }
        uuid_scan_free(&us);
    }
    /* indice: defaults editoriali come Vellum — numeri di pagina ON,
     * sottocapi OFF (opt-in). Se il vault esplicita `toc:` si sovrascrivono. */
    bk->toc_pagenumbers = 1;
    bk->toc_subheads = 0;
    ChEntry *ents = NULL;
    size_t nen = 0, capen = 0;
    ChEntry *cur_e = NULL;
    int in_ch = 0;
    int in_toc = 0;
    int toc_bad = 0;
    char *line = strtok(xy, "\n");
    while (line) {
        int indent = 0;
        char *l = line;
        while (*l == ' ' || *l == '\t') {
            if (*l == '\t') indent += 2;
            else indent++;
            l++;
        }
        while (*l == '\r') l++;
        if (!*l || *l == '#') { line = strtok(NULL, "\n"); continue; }
        if (!strcmp(l, "chapters:")) {
            in_ch = 1;
            in_toc = 0;
        } else if (indent == 0 && (!strcmp(l, "toc:") || !strncmp(l, "toc:", 4))) {
            /* il blocco toc: puo' stare prima o dopo chapters: — va riconosciuto
             * in entrambi i casi, altrimenti le opzioni finiscono nel blocco
             * capitoli e vengono ignorate in silenzio. */
            in_toc = 1;
            in_ch = 0;
        } else if (in_ch && indent == 0 && *l != '-') {
            in_ch = 0;
            in_toc = 0;
        } else if (in_toc && indent == 0) {
            in_toc = 0;
        }

        if (in_ch) {
            int is_item_start = 0;
            char *item_line = l;
            if (item_line[0] == '-' && (item_line[1] == ' ' || item_line[1] == '\t')) {
                is_item_start = 1;
                item_line += 2;
                while (*item_line == ' ' || *item_line == '\t') item_line++;
            }
            if (is_item_start) {
                if (nen == capen) {
                    capen = capen ? capen * 2 : 16;
                    ents = realloc(ents, capen * sizeof *ents);
                }
                cur_e = &ents[nen++];
                memset(cur_e, 0, sizeof *cur_e);
            }

            if (cur_e) {
                char *key_line = is_item_start ? item_line : l;
                if (!strncmp(key_line, "file:", 5)) {
                    char *v = strchr(key_line, ':') + 1;
                    clean_yaml_val(v);
                    free(cur_e->file);
                    cur_e->file = dupstr(v);
                } else if (!strncmp(key_line, "id:", 3)) {
                    char *v = strchr(key_line, ':') + 1;
                    clean_yaml_val(v);
                    free(cur_e->id);
                    cur_e->id = dupstr(v);
                } else if (!strncmp(key_line, "title:", 6)) {
                    char *v = strchr(key_line, ':') + 1;
                    clean_yaml_val(v);
                    free(cur_e->title);
                    cur_e->title = dupstr(v);
                } else if (!strncmp(key_line, "type:", 5)) {
                    char *v = strchr(key_line, ':') + 1;
                    clean_yaml_val(v);
                    free(cur_e->type);
                    cur_e->type = dupstr(v);
                }
            }
        } else if (!in_ch && !strncmp(l, "title:", 6)) {
            char *v = l + 6;
            clean_yaml_val(v);
            free(bk->title);
            bk->title = dupstr(v);
        } else if (!in_ch && !strncmp(l, "author:", 7)) {
            char *v = l + 7;
            clean_yaml_val(v);
            free(bk->author);
            bk->author = dupstr(v);
        } else if (!in_ch && !strncmp(l, "language:", 9)) {
            char *v = l + 9;
            clean_yaml_val(v);
            free(bk->language);
            bk->language = dupstr(v);
        } else if (!in_ch && !strncmp(l, "cover:", 6)) {
            char *v = l + 6;
            clean_yaml_val(v);
            free(bk->cover);
            bk->cover = dupstr(v);
        } else if (!in_ch && !strncmp(l, "style:", 6)) {
            char *v = l + 6;
            clean_yaml_val(v);
            free(bk->style);
            bk->style = dupstr(v);
        } else if (!in_ch && !strncmp(l, "opening:", 8)) {
            char *v = l + 8;
            clean_yaml_val(v);
            free(bk->opening);
            bk->opening = dupstr(v);
        } else if (!in_ch && !strncmp(l, "font:", 5)) {
            char *v = l + 5;
            clean_yaml_val(v);
            free(bk->font);
            bk->font = dupstr(v);
        } else if (!in_ch && !strncmp(l, "scenebreak:", 11)) {
            char *v = l + 11;
            clean_yaml_val(v);
            free(bk->scenebreak);
            bk->scenebreak = dupstr(v);
        } else if (!in_ch && !strncmp(l, "trim:", 5)) {
            char *v = l + 5;
            clean_yaml_val(v);
            free(bk->trim);
            bk->trim = dupstr(v);
        } else if (!in_ch && !strncmp(l, "pages:", 6)) {
            char *v = l + 6;
            clean_yaml_val(v);
            bk->pages = atoi(v);
        } else if (!in_ch && !strncmp(l, "chapterstart:", 13)) {
            char *v = l + 13;
            clean_yaml_val(v);
            for (char *p = v; *p; p++) *p = (char)tolower((unsigned char)*p);
            if (!*v || !strcmp(v, "~") || !strcmp(v, "null") || !strcmp(v, "any")) {
                bk->chapterstart_right = 0; /* default: comportamento attuale */
            } else if (!strcmp(v, "right")) {
                bk->chapterstart_right = 1;
            } else {
                fprintf(stderr, "errore: chapterstart non valido ('%s'): usa right oppure any "
                                "(vuoto o null = default any)\n", v);
                toc_bad = 1; /* stessa via di cleanup/uscita di toc/bleed */
            }
        } else if (!in_ch && !strncmp(l, "runningheads:", 13)) {
            char *v = l + 13;
            clean_yaml_val(v);
            int bv = 0;
            int st = yaml_bool_parse(v, &bv);
            if (st < 0) {
                fprintf(stderr, "errore: runningheads non valido ('%s'): usa true/false, "
                                "yes/no, on/off, 1/0 (vuoto o null = default false)\n", v);
                toc_bad = 1; /* stessa via di cleanup/uscita di toc/bleed */
            } else if (st > 0) {
                bk->runningheads = bv;
            }
        } else if (!in_ch && !strncmp(l, "frontmatternumbers:", 19)) {
            char *v = l + 19;
            clean_yaml_val(v);
            for (char *p = v; *p; p++) *p = (char)tolower((unsigned char)*p);
            if (!*v || !strcmp(v, "~") || !strcmp(v, "null") || !strcmp(v, "none")) {
                bk->frontmatter_roman = 0; /* default: comportamento attuale */
            } else if (!strcmp(v, "roman")) {
                bk->frontmatter_roman = 1;
            } else {
                fprintf(stderr, "errore: frontmatternumbers non valido ('%s'): usa roman oppure none "
                                "(vuoto o null = default none)\n", v);
                toc_bad = 1;
            }
        } else if (!in_ch && !strncmp(l, "bleed:", 6)) {
            char *v = l + 6;
            clean_yaml_val(v);
            int bv = 0;
            int st = yaml_bool_parse(v, &bv);
            if (st < 0) {
                fprintf(stderr, "errore: bleed non valido ('%s'): usa true/false, "
                                "yes/no, on/off, 1/0 (vuoto o null = default)\n", v);
                toc_bad = 1; /* stessa via di cleanup/uscita di toc.* */
            } else if (st > 0) {
                bk->bleed = bv;
            }
        } else if (in_toc && indent > 0 && !strncmp(l, "subheads:", 9)) {
            char *v = l + 9;
            clean_yaml_val(v);
            int bv = 0;
            int st = yaml_bool_parse(v, &bv);
            if (st < 0) {
                fprintf(stderr, "errore: toc.subheads non valido ('%s'): usa true/false, "
                                "yes/no, on/off, 1/0 (vuoto o null = default)\n", v);
                toc_bad = 1;
            } else if (st > 0) {
                bk->toc_subheads = bv;
            }
        } else if (in_toc && indent > 0 && !strncmp(l, "pagenumbers:", 12)) {
            char *v = l + 12;
            clean_yaml_val(v);
            int bv = 0;
            int st = yaml_bool_parse(v, &bv);
            if (st < 0) {
                fprintf(stderr, "errore: toc.pagenumbers non valido ('%s'): usa true/false, "
                                "yes/no, on/off, 1/0 (vuoto o null = default)\n", v);
                toc_bad = 1;
            } else if (st > 0) {
                bk->toc_pagenumbers = bv;
            }
        } else if (in_toc && indent > 0) {
            /* opzione sconosciuta: avvisa e ignora, come la GUI (nessuna
             * divergenza silenziosa fra CLI e GUI) */
            char key[48];
            size_t kn = 0;
            while (l[kn] && l[kn] != ':' && kn + 1 < sizeof key) {
                key[kn] = l[kn];
                kn++;
            }
            key[kn] = 0;
            fprintf(stderr, "avviso: opzione toc sconosciuta '%s' ignorata "
                            "(supportate: subheads, pagenumbers)\n", key);
        }
        line = strtok(NULL, "\n");
    }
    if (toc_bad) {
        /* un valore toc/bleed non valido è un errore di configurazione: la CLI
         * si ferma con un messaggio esplicito, come fa la GUI. */
        for (size_t k = 0; k < nen; k++) {
            free(ents[k].file); free(ents[k].id); free(ents[k].title); free(ents[k].type);
        }
        free(ents);
        free(xy);
        return 1;
    }
    for (size_t i = 0; i < nen; i++) {
        if (!is_safe_chapter_file(ents[i].file)) {
            fprintf(stderr, "errore fatale: capitolo con percorso non consentito: '%s'\n"
                            "  (deve essere un nome file .md nella cartella del libro)\n",
                    ents[i].file ? ents[i].file : "(vuoto)");
            for (size_t k = 0; k < nen; k++) {
                free(ents[k].file); free(ents[k].id); free(ents[k].title); free(ents[k].type);
            }
            free(ents);
            free(xy);
            return 1;
        }
        if (vault_contains(vdir, ents[i].file) != 0) {
            fprintf(stderr, "errore fatale: capitolo '%s' fuori dal vault (symlink non consentito)\n",
                    ents[i].file);
            for (size_t k = 0; k < nen; k++) {
                free(ents[k].file); free(ents[k].id); free(ents[k].title); free(ents[k].type);
            }
            free(ents);
            free(xy);
            return 1;
        }
        char mp[PATH_MAX];
        snprintf(mp, sizeof mp, "%s/%s", vdir, ents[i].file);
        size_t mn = 0;
        char *md = (char *)read_file(mp, &mn);
        if (!md) {
            fprintf(stderr, "errore fatale: capitolo '%s' non trovato (%s)\n", ents[i].file, mp);
            for (size_t k = 0; k < nen; k++) {
                free(ents[k].file); free(ents[k].id); free(ents[k].title); free(ents[k].type);
            }
            free(ents);
            free(xy);
            return 1;
        }
        normalize_text_buffer(md, &mn);
        char *fmid = NULL, *fmtitle = NULL, *fmtype = NULL;
        char *body = md;
        if (!strncmp(md, "---", 3)) {
            char *e = (char *)find_frontmatter_close(md);
            if (e) {
                *e = 0;
                for (char *l = strtok(md + 3, "\n"); l; l = strtok(NULL, "\n")) {
                    if (!strncmp(l, "id:", 3)) { clean_yaml_val(l + 3); fmid = dupstr(l + 3); }
                    else if (!strncmp(l, "title:", 6)) { clean_yaml_val(l + 6); fmtitle = dupstr(l + 6); }
                    else if (!strncmp(l, "type:", 5)) { clean_yaml_val(l + 5); fmtype = dupstr(l + 5); }
                }
                /* il body parte dopo l'intera riga di chiusura (--- o ----) */
                const char *bnl = strchr(e + 1, '\n');
                body = (char *)(bnl ? bnl + 1 : e + 1 + strlen(e + 1));
            }
        }
        const char *cid = ents[i].id && ents[i].id[0] ? ents[i].id : fmid;
        const char *ctitle = ents[i].title && ents[i].title[0] ? ents[i].title
                             : (fmtitle ? fmtitle : "Senza titolo");
        const char *ctype = ents[i].type && ents[i].type[0] ? ents[i].type : (fmtype ? fmtype : NULL);
        if (!ctype || !*ctype)
            ctype = infer_chapter_type(ents[i].file ? ents[i].file : "", ctitle ? ctitle : "");
        Chapter *c = book_new_chapter(bk, cid ? cid : "", ctitle);
        c->file = dupstr(ents[i].file);
        c->type = dupstr(ctype);
        /* corpo: sottotitoli, immagini, liste, citazioni, scene break, paragrafi */
        char *para = NULL;
        size_t plen = 0, plcap = 0;
        int prev_blank = 1;
        ListIndent list_indent;
        list_indent_reset(&list_indent);
#define FLUSH_PARA() do { \
    if (plen) { \
        while (plen && (para[plen-1] == ' ' || para[plen-1] == '\t' || para[plen-1] == '\r' || para[plen-1] == '\n')) para[--plen] = 0; \
        if (para[0]) chap_add_seg(c, SEG_TEXT, para, NULL, NULL); \
        plen = 0; if (para) para[0] = 0; \
    } \
} while (0)
        for (char *lp = body; ; ) {
            char *e = strchr(lp, '\n');
            if (e) *e = 0;
            char *t = lp;
            while (*t == '\r') t++;
            char *e2 = t + strlen(t);
            while (e2 > t && (e2[-1] == ' ' || e2[-1] == '\t' || e2[-1] == '\r')) e2--;
            *e2 = 0;
            int has_next = (e != NULL);
            if (!t[0]) { FLUSH_PARA(); prev_blank = 1; list_indent_reset(&list_indent); if (!has_next) break; lp = e + 1; continue; }
            /* Conserva l'informazione "la riga precedente era vuota": una
             * continuazione lazy vale solo se non c'è stata separazione. */
            int was_blank = prev_blank;
            prev_blank = 0;
            /* writer e loader sono una coppia: qui si annulla l'escape
             * applicato da export_md (compatibile con i vecchi \# e \!).
             * Il flag si calcola UNA sola volta, prima dei rami strutturali:
             * la riga escapata e' testo puro e non deve essere ri-parsata
             * come struttura (altrimenti \> diventa comunque una citazione). */
            int writer_escape = (t[0] == '\\' && md_line_needs_escape(t + 1));
            if (writer_escape) {
                /* `\\![` is an author's Markdown escape, not the writer's
                 * structural escape: keep the slash so it cannot become a
                 * top-level image after removing one backslash. */
                if (t[1] == '!' && t[2] == '[') goto text_para;
                t++;
                goto text_para;   /* la riga escapata resta testo puro */
            }
            if (!strncmp(t, "```", 3)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                char *code = NULL;
                size_t clen = 0, ccap = 0;
                int nlines = 0;
                while (has_next) {
                    lp = e + 1;
                    e = strchr(lp, '\n');
                    if (e) *e = 0;
                    char *lt = lp;
                    while (*lt == '\r') lt++;
                    char *le = lt + strlen(lt);
                    while (le > lt && (le[-1] == '\r')) le--;
                    *le = 0;
                    has_next = (e != NULL);
                    if (!strncmp(lt, "```", 3)) {
                        break;
                    }
                    size_t ll = strlen(lt);
                    if (clen + ll + 2 > ccap) {
                        ccap = clen + ll + 256;
                        code = realloc(code, ccap);
                    }
                    if (nlines > 0) code[clen++] = '\n';
                    memcpy(code + clen, lt, ll);
                    clen += ll;
                    code[clen] = 0;
                    nlines++;
                }
                chap_add_seg(c, SEG_CODE_BLOCK, code ? code : "", NULL, NULL);
                free(code);
                if (!has_next) break;
                lp = e + 1;
                continue;
            } else if (has_next && strchr(t, '|') != NULL && is_table_start(t, e + 1)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                char *table_buf = NULL;
                size_t t_len = 0, t_cap = 0;
                size_t tl = strlen(t);
                t_cap = tl + 512;
                table_buf = malloc(t_cap);
                if (table_buf) {
                    memcpy(table_buf, t, tl);
                    t_len = tl;
                    table_buf[t_len] = 0;

                    while (has_next) {
                        lp = e + 1;
                        e = strchr(lp, '\n');
                        if (e) *e = 0;
                        char *row = lp;
                        while (*row == '\r') row++;
                        char *row_end = row + strlen(row);
                        while (row_end > row && (row_end[-1] == ' ' || row_end[-1] == '\t' || row_end[-1] == '\r')) row_end--;
                        *row_end = 0;
                        has_next = (e != NULL);

                        if (strchr(row, '|') == NULL || !row[0]) {
                            if (row[0]) {
                                size_t L = strlen(row);
                                if (plen + L + 2 > plcap) {
                                    plcap = plen + L + 64;
                                    para = realloc(para, plcap);
                                }
                                if (plen) para[plen++] = '\n';
                                memcpy(para + plen, row, L);
                                plen += L; para[plen] = 0;
                            }
                            break;
                        }
                        size_t rl = strlen(row);
                        if (t_len + rl + 2 > t_cap) {
                            t_cap = t_len + rl + 512;
                            table_buf = realloc(table_buf, t_cap);
                        }
                        table_buf[t_len++] = '\n';
                        memcpy(table_buf + t_len, row, rl);
                        t_len += rl;
                        table_buf[t_len] = 0;
                    }
                    chap_add_seg(c, SEG_TABLE, table_buf, NULL, NULL);
                    free(table_buf);
                }
                if (!has_next) break;
                lp = e + 1;
                continue;
            } else if (is_scene_break(t)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                chap_add_seg(c, SEG_SCENE_BREAK, t, NULL, NULL);
            } else if (!strncmp(t, "#### ", 5)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                chap_add_seg(c, SEG_H4, t + 5, NULL, NULL);
            } else if (!strncmp(t, "### ", 4)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                chap_add_seg(c, SEG_H3, t + 4, NULL, NULL);
            } else if (!strncmp(t, "## ", 3)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                chap_add_seg(c, SEG_SUBHEAD, t + 3, NULL, NULL);
            } else if (!strncmp(t, "# ", 2)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                const char *h1_title = t + 2;
                while (*h1_title == ' ' || *h1_title == '\t') h1_title++;
                if (c->nseg == 0) {
                    free(c->title);
                    c->title = dupstr(h1_title);
                } else {
                    chap_add_seg(c, SEG_SUBHEAD, h1_title, NULL, NULL);
                }
            } else if (!strncmp(t, ">", 1)) {
                FLUSH_PARA();
                list_indent_reset(&list_indent);
                const char *qp = t + 1;
                if (*qp == ' ') qp++;
                chap_add_seg(c, SEG_BLOCKQUOTE, qp, NULL, NULL);
            } else {
                const char *lt = t;
                while (*lt == ' ' || *lt == '\t') lt++;
                int indent = 0;
                for (const char *ip = t; ip < lt; ip++) {
                    if (*ip == '\t') indent += 2;
                    else indent++;
                }
                int level = 0;
                if ((lt[0] == '-' || lt[0] == '*' || lt[0] == '+') && lt[1] == ' ') {
                    FLUSH_PARA();
                    level = list_indent_level(&list_indent, indent);
                    chap_add_seg_full(c, SEG_UL_ITEM, lt + 2, NULL, NULL, 0, level);
                } else if (isdigit((unsigned char)lt[0])) {
                    const char *dp = lt;
                    long start_num = strtol(lt, (char**)&dp, 10);
                    if (*dp == '.' && dp[1] == ' ') {
                        FLUSH_PARA();
                        level = list_indent_level(&list_indent, indent);
                        chap_add_seg_full(c, SEG_OL_ITEM, dp + 2, NULL, NULL, (int)start_num, level);
                    } else goto text_para;
                } else if (!strncmp(t, "![", 2)) {
                    goto text_para;
                } else {
                text_para: ;
                    if (strstr(t, "![")) {
                        FLUSH_PARA();
                        if (add_inline_image_segments(c, vdir, t)) {
                            if (!has_next) break;
                            lp = e + 1;
                            continue;
                        }
                    }
                    size_t L = strlen(t);
                    int merged = 0;
                    if (!plen && !was_blank && c->nseg > 0) {
                        Seg *ls = &c->segs[c->nseg - 1];
                        if ((ls->type == SEG_UL_ITEM || ls->type == SEG_OL_ITEM) && ls->text) {
                            size_t oldL = strlen(ls->text);
                            char *nt = realloc(ls->text, oldL + L + 2);
                            if (nt) {
                                nt[oldL] = ' ';
                                memcpy(nt + oldL + 1, t, L + 1);
                                ls->text = nt;
                                merged = 1;
                            }
                        }
                    }
                    if (!merged) {
                        list_indent_reset(&list_indent);
                        if (plen + L + 2 > plcap) {
                            plcap = plen + L + 64;
                            para = realloc(para, plcap);
                        }
                        if (plen) { para[plen++] = '\n'; }
                        memcpy(para + plen, t, L);
                        plen += L; para[plen] = 0;
                    }
                }
            }
            if (!has_next) break;
            lp = e + 1;
        }
        FLUSH_PARA();
#undef FLUSH_PARA
        free(para);
        free(md);
        free(fmid);
        free(fmtitle);
        free(fmtype);
    }
    for (size_t i = 0; i < nen; i++) { free(ents[i].file); free(ents[i].id); free(ents[i].title); free(ents[i].type); }
    free(ents);
    free(xy);
    if (!bk->nch) { fprintf(stderr, "errore: nessun capitolo nel vault\n"); return -1; }
    warn_unknown_chapter_types(bk);
    return 0;
}

