/* Genera un UUID v4 persistente per il libro (formato "id....-....").
 * Senza identificatore stabile ogni build produrrebbe urn:uuid diverso
 * (prima: condiviso "pubcraft-book"), rompendo aggiornamenti e cataloghi. */
#ifdef _WIN32
/* CSPRNG di sistema (advapi32!SystemFunction036) caricato dinamicamente:
 * nessuna dipendenza di link aggiuntiva per i pacchetti Windows. */
typedef BOOLEAN (WINAPI *rtl_gen_random_fn)(PVOID, ULONG);
static int win_random_bytes(unsigned char *buf, size_t n) {
    if (!buf || n == 0 || n > 0xFFFFFFFFu) return 0;
    HMODULE adv = LoadLibraryA("advapi32.dll");
    if (!adv) return 0;
    rtl_gen_random_fn fn = (rtl_gen_random_fn)(void *)GetProcAddress(adv, "SystemFunction036");
    int ok = (fn != NULL && fn((PVOID)buf, (ULONG)n) != 0);
    FreeLibrary(adv);
    return ok;
}
#endif

static void gen_book_uuid(char *out, size_t sz) {
    unsigned char b[16];
    size_t r = 0;
#ifdef _WIN32
    r = win_random_bytes(b, sizeof b) ? sizeof b : 0;
#else
    FILE *f = fopen("/dev/urandom", "rb");
    r = f ? fread(b, 1, sizeof b, f) : 0;
    if (f) fclose(f);
#endif
    if (r != sizeof b) {
        /* Ultimo fallback (entropia debole) se il CSPRNG di sistema non è
         * disponibile. Su Windows si usa SystemFunction036; questa suite non
         * certifica l'esecuzione nativa Windows. */
        unsigned long long seed = (unsigned long long)getpid() * 10000000001ULL
            ^ (unsigned long long)time(NULL) * 1000003ULL ^ (unsigned long long)(uintptr_t)out;
        for (int i = 0; i < 16; i++) {
            seed = seed * 6364136223846793005ULL + 1442695040888963407ULL;
            b[i] = (unsigned char)(seed >> 33);
        }
    }
    b[6] = (b[6] & 0x0f) | 0x40;
    b[8] = (b[8] & 0x3f) | 0x80;
    /* UUID canonico, versione 4, variant RFC 4122 (niente prefisso "id"). */
    snprintf(out, sz, "%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
        b[0], b[1], b[2], b[3], b[4], b[5], b[6], b[7],
        b[8], b[9], b[10], b[11], b[12], b[13], b[14], b[15]);
}

/* -------------------------------------------------------------------------
 * Scansione strutturale minima di book.yaml per uuid.
 *
 * Riconosce la chiave semanticamente (plain, 'quotata', "quotata") e le forme
 * di valore supportate: scalar su una riga (plain o quotato) e literal block
 * con chomping strip ("|-"). Le altre forme (folded, |, |+, anchor/alias/tag,
 * chiavi esplicite, mappe flow, plain multi-riga) vengono rifiutate PRIMA di
 * qualsiasi scrittura. Stessa policy di scanUUIDDocument() in Go.
 * ------------------------------------------------------------------------- */
typedef struct { size_t start, cstart, cend, end; } CYLine;

typedef struct {
    int line_index;
    size_t key_start;
    size_t value_start, value_end; /* single-line */
    int is_block;
    int line_of_value;
    char semantic[512];
} UUIDEntry;

typedef struct {
    UUIDEntry *entries;
    size_t nentries, cap;
    char chosen[512];
    int conflict;
    int error;
    char errmsg[256];
    int flow_root;
    int root_indent;
    size_t insert_at;
} UUIDScan;

static void uuid_scan_free(UUIDScan *s) {
    free(s->entries);
    memset(s, 0, sizeof *s);
}

static int cy_split_lines(const char *d, size_t n, CYLine **out, size_t *count) {
    size_t cap = n / 2 + 2;
    CYLine *ls = malloc(cap * sizeof *ls);
    if (!ls) return -1;
    size_t i = 0, c = 0;
    while (i < n) {
        size_t start = i;
        while (i < n && d[i] != '\n') i++;
        size_t cend = i;
        if (cend > start && d[cend - 1] == '\r') cend--;
        size_t end = (i < n) ? i + 1 : i;
        size_t cstart = start;
        if (start == 0 && n >= 3 && (unsigned char)d[0] == 0xEF &&
            (unsigned char)d[1] == 0xBB && (unsigned char)d[2] == 0xBF) cstart = 3;
        if (c == cap) {
            cap *= 2;
            CYLine *nl = realloc(ls, cap * sizeof *nl);
            if (!nl) { free(ls); return -1; }
            ls = nl;
        }
        ls[c].start = start;
        ls[c].cstart = cstart;
        ls[c].cend = cend;
        ls[c].end = end;
        c++;
        i = end;
    }
    *out = ls;
    *count = c;
    return 0;
}

static int cy_blank(const CYLine *l) { return l->cstart >= l->cend; }

/* Spazi iniziali; -1 se trova un TAB prima del contenuto (indentazione YAML
 * con tab non valida e non supportata). */
static int cy_indent(const char *d, const CYLine *l) {
    int n = 0;
    for (size_t i = l->cstart; i < l->cend; i++) {
        if (d[i] == ' ') n++;
        else if (d[i] == '\t') return -1;
        else break;
    }
    return n;
}

static void cy_trim(const char *d, const CYLine *l, size_t *ts, size_t *te) {
    size_t s = l->cstart, e = l->cend;
    while (s < e && (d[s] == ' ' || d[s] == '\t')) s++;
    while (e > s && (d[e - 1] == ' ' || d[e - 1] == '\t')) e--;
    *ts = s;
    *te = e;
}

static void uuid_scan_error(UUIDScan *s, const char *msg) {
    if (!s->error) {
        s->error = 1;
        snprintf(s->errmsg, sizeof s->errmsg, "%s", msg);
    }
}

/* Copia una stringa quotata (incluse le virgolette) e la decodifica con
 * clean_yaml_val. Restituisce l'offset dopo la virgoletta di chiusura. */
static int cy_unquote_span(const char *d, size_t start, size_t end, size_t *after, char *out, size_t outsz) {
    if (start >= end || (d[start] != '"' && d[start] != '\'')) return -1;
    char q = d[start];
    size_t j = start + 1, close = (size_t)-1;
    while (j < end) {
        if (q == '"' && d[j] == '\\' && j + 1 < end) { j += 2; continue; }
        if (d[j] == q) {
            if (q == '\'' && j + 1 < end && d[j + 1] == '\'') { j += 2; continue; }
            close = j;
            break;
        }
        j++;
    }
    if (close == (size_t)-1) return -1;
    size_t len = close + 1 - start;
    if (len >= outsz) return -1;
    char *tmp = malloc(len + 1);
    if (!tmp) return -1;
    memcpy(tmp, d + start, len);
    tmp[len] = 0;
    clean_yaml_val(tmp);
    snprintf(out, outsz, "%s", tmp);
    free(tmp);
    *after = close + 1;
    return 0;
}

/* 1 = chiave uuid, 0 = altra chiave, -1 = forma non supportata. */
static int parse_uuid_key(const char *d, const CYLine *l, int root_indent,
                          size_t *key_start, size_t *after_colon, UUIDScan *s) {
    size_t p = l->cstart + (size_t)root_indent;
    if (p >= l->cend) return 0;
    int had_prefix = 0;
    if (d[p] == '*') {
        uuid_scan_error(s, "uuid con chiave alias non supportato");
        return -1;
    }
    if (d[p] == '&' || d[p] == '!') {
        /* Salta l'anchor/tag: se la chiave sottostante è "uuid" la forma non
         * è supportata; per le altre chiavi si prosegue normalmente. */
        size_t q = p;
        while (q < l->cend && d[q] != ' ' && d[q] != '\t' && d[q] != ':') q++;
        while (q < l->cend && (d[q] == ' ' || d[q] == '\t')) q++;
        if (q >= l->cend) return 0;
        p = q;
        had_prefix = 1;
    }
    if (d[p] == '?' && (p + 1 >= l->cend || d[p + 1] == ' ' || d[p + 1] == '\t')) {
        size_t q = p + 1;
        while (q < l->cend && (d[q] == ' ' || d[q] == '\t')) q++;
        char key[256] = "";
        size_t after = q;
        if (q < l->cend && (d[q] == '"' || d[q] == '\'')) {
            if (cy_unquote_span(d, q, l->cend, &after, key, sizeof key) != 0) return -1;
        } else {
            size_t e = q;
            while (e < l->cend && d[e] != ' ' && d[e] != '\t' && d[e] != ':') e++;
            size_t len = e - q;
            if (len >= sizeof key) return -1;
            memcpy(key, d + q, len);
            key[len] = 0;
        }
        if (!strcmp(key, "uuid")) {
            uuid_scan_error(s, "uuid con chiave esplicita '?' non supportato");
            return -1;
        }
        return 0;
    }
    size_t ks = p, ke = p;
    char key[256] = "";
    if (d[p] == '"' || d[p] == '\'') {
        size_t after = p;
        if (cy_unquote_span(d, p, l->cend, &after, key, sizeof key) != 0) return -1;
        ke = after;
    } else {
        while (ke < l->cend && d[ke] != ':' && d[ke] != ' ' && d[ke] != '\t') ke++;
        size_t len = ke - ks;
        if (len >= sizeof key) return -1;
        memcpy(key, d + ks, len);
        key[len] = 0;
    }
    size_t c = ke;
    while (c < l->cend && (d[c] == ' ' || d[c] == '\t')) c++;
    if (c >= l->cend || d[c] != ':') return 0;
    if (!strcmp(key, "uuid") && had_prefix) {
        uuid_scan_error(s, "uuid con chiave anchor/tag non supportato");
        return -1;
    }
    *key_start = ks;
    *after_colon = c + 1;
    return !strcmp(key, "uuid") ? 1 : 0;
}

/* Analizza il valore della chiave uuid. Ritorna 0 su successo, -1 su forma
 * non supportata. */
static int parse_uuid_value(const char *d, CYLine *ls, size_t lc, size_t idx,
                            size_t after_colon, int root_indent, UUIDEntry *e, UUIDScan *s) {
    const CYLine *l = &ls[idx];
    size_t vs = after_colon;
    while (vs < l->cend && (d[vs] == ' ' || d[vs] == '\t')) vs++;
    e->line_index = (int)idx;
    e->line_of_value = (int)idx;
    e->key_start = 0;
    if (vs >= l->cend || d[vs] == '#') {
        e->semantic[0] = 0;
        e->value_start = vs;
        e->value_end = vs;
        return 0;
    }
    if (d[vs] == '*' || d[vs] == '&' || d[vs] == '!') {
        uuid_scan_error(s, "uuid con valore alias/anchor/tag non supportato");
        return -1;
    }
    if (d[vs] == '{' || d[vs] == '[' || d[vs] == '}' || d[vs] == ']') {
        uuid_scan_error(s, "uuid deve essere uno scalare YAML");
        return -1;
    }
    if (d[vs] == '"' || d[vs] == '\'') {
        size_t after = vs;
        if (cy_unquote_span(d, vs, l->cend, &after, e->semantic, sizeof e->semantic) != 0) {
            uuid_scan_error(s, "uuid con stringa quotata su più righe non supportato");
            return -1;
        }
        e->value_start = vs;
        e->value_end = after;
        e->is_block = 0;
        return 0;
    }
    if (d[vs] == '>' ) {
        uuid_scan_error(s, "uuid con block scalar folded '>' non supportato");
        return -1;
    }
    if (d[vs] == '|') {
        size_t i = vs + 1;
        int strip = 0, plus = 0, digit = 0;
        while (i < l->cend) {
            char c = d[i];
            if (c == '-') strip = 1;
            else if (c == '+') plus = 1;
            else if (c >= '1' && c <= '9') digit = c - '0';
            else break;
            i++;
        }
        if (!strip || plus) {
            uuid_scan_error(s, "uuid con block scalar diverso da '|-' non supportato");
            return -1;
        }
        while (i < l->cend && (d[i] == ' ' || d[i] == '\t')) i++;
        if (i < l->cend && d[i] != '#') {
            uuid_scan_error(s, "uuid con block scalar non valido");
            return -1;
        }
        int content_indent = 0;
        if (digit > 0) {
            content_indent = root_indent + digit;
        } else {
            for (size_t j = idx + 1; j < lc; j++) {
                if (cy_blank(&ls[j])) continue;
                int ind = cy_indent(d, &ls[j]);
                if (ind < 0) { uuid_scan_error(s, "indentazione con tab non supportata"); return -1; }
                if (ind > root_indent) content_indent = ind;
                break;
            }
        }
        if (content_indent <= root_indent) {
            e->semantic[0] = 0;
            e->value_start = vs;
            e->is_block = 1;
            return 0;
        }
        size_t out = 0;
        int started = 0;
        for (size_t j = idx + 1; j < lc; j++) {
            if (cy_blank(&ls[j])) {
                if (started && out + 1 < sizeof e->semantic) e->semantic[out++] = '\n';
                continue;
            }
            int ind = cy_indent(d, &ls[j]);
            if (ind < 0) { uuid_scan_error(s, "indentazione con tab non supportata"); return -1; }
            if (ind <= root_indent) break;
            if (ind < content_indent) {
                uuid_scan_error(s, "uuid con block scalar indentato in modo incoerente");
                return -1;
            }
            size_t cs = ls[j].cstart + (size_t)content_indent;
            if (cs > ls[j].cend) cs = ls[j].cend;
            size_t len = ls[j].cend - cs;
            if (out + len + 2 >= sizeof e->semantic) {
                uuid_scan_error(s, "uuid block scalar troppo lungo");
                return -1;
            }
            if (started) e->semantic[out++] = '\n';
            memcpy(e->semantic + out, d + cs, len);
            out += len;
            started = 1;
        }
        while (out > 0 && e->semantic[out - 1] == '\n') out--;
        e->semantic[out] = 0;
        e->value_start = vs;
        e->is_block = 1;
        return 0;
    }

    /* plain scalar su una riga */
    size_t ve = l->cend;
    for (size_t j = vs; j < l->cend; j++) {
        if (d[j] == '#' && (j == vs || d[j - 1] == ' ' || d[j - 1] == '\t')) {
            ve = j;
            break;
        }
    }
    while (ve > vs && (d[ve - 1] == ' ' || d[ve - 1] == '\t')) ve--;
    /* Una continuazione indentata renderebbe il valore plain multi-riga:
     * forma non supportata (la semantica sarebbe diversa dal testo locale). */
    for (size_t j = idx + 1; j < lc; j++) {
        if (cy_blank(&ls[j])) continue;
        int ind = cy_indent(d, &ls[j]);
        if (ind < 0) { uuid_scan_error(s, "indentazione con tab non supportata"); return -1; }
        if (ind > root_indent) {
            uuid_scan_error(s, "uuid con valore plain su più righe non supportato: usa una singola riga");
            return -1;
        }
        break;
    }
    size_t len = ve - vs;
    if (len >= sizeof e->semantic) {
        uuid_scan_error(s, "uuid troppo lungo");
        return -1;
    }
    memcpy(e->semantic, d + vs, len);
    e->semantic[len] = 0;
    /* Plain null/~ non sono identificatori (YAML !!null), come in Go. */
    if (!strcasecmp(e->semantic, "null") || !strcmp(e->semantic, "~")) e->semantic[0] = 0;
    e->value_start = vs;
    e->value_end = ve;
    e->is_block = 0;
    return 0;
}

static void uuid_scan_append(UUIDScan *s, const UUIDEntry *e) {
    if (s->nentries == s->cap) {
        size_t nc = s->cap ? s->cap * 2 : 4;
        UUIDEntry *ne = realloc(s->entries, nc * sizeof *ne);
        if (!ne) { uuid_scan_error(s, "memoria esaurita"); return; }
        s->entries = ne;
        s->cap = nc;
    }
    s->entries[s->nentries++] = *e;
}

/* 0 = successo (anche se nessuna chiave), -1 = errore/forma non supportata. */
static int uuid_scan(const char *d, size_t n, UUIDScan *s) {
    memset(s, 0, sizeof *s);
    s->insert_at = (size_t)-1;
    CYLine *ls = NULL;
    size_t lc = 0;
    if (cy_split_lines(d, n, &ls, &lc) != 0) {
        snprintf(s->errmsg, sizeof s->errmsg, "memoria esaurita");
        s->error = 1;
        return -1;
    }

    size_t first = (size_t)-1;
    for (size_t i = 0; i < lc; i++) {
        size_t ts, te;
        cy_trim(d, &ls[i], &ts, &te);
        if (ts == te || d[ts] == '#') continue;
        if (te - ts == 3 && !memcmp(d + ts, "---", 3)) continue;
        first = i;
        break;
    }
    if (first == (size_t)-1) {
        free(ls);
        return 0;
    }
    {
        size_t ts, te;
        cy_trim(d, &ls[first], &ts, &te);
        if (d[ts] == '{' || d[ts] == '[') {
            s->flow_root = 1;
            snprintf(s->errmsg, sizeof s->errmsg,
                     "book.yaml con mappa flow non supportata per uuid: usa la forma a blocchi");
            s->error = 1;
            free(ls);
            return -1;
        }
        int ind = cy_indent(d, &ls[first]);
        if (ind < 0) {
            snprintf(s->errmsg, sizeof s->errmsg, "indentazione con tab non supportata");
            s->error = 1;
            free(ls);
            return -1;
        }
        s->root_indent = ind;
    }

    int seen_key = 0;
    for (size_t i = first; i < lc; i++) {
        size_t ts, te;
        cy_trim(d, &ls[i], &ts, &te);
        if (ts == te || d[ts] == '#') continue;
        if (te - ts == 3 && !memcmp(d + ts, "---", 3)) {
            if (seen_key) {
                uuid_scan_error(s, "book.yaml deve contenere un solo documento YAML");
                free(ls);
                return -1;
            }
            continue;
        }
        if (te - ts == 3 && !memcmp(d + ts, "...", 3) && ts == ls[i].cstart) {
            s->insert_at = ls[i].start;
            for (size_t j = i + 1; j < lc; j++) {
                size_t xs, xe;
                cy_trim(d, &ls[j], &xs, &xe);
                if (xs != xe && d[xs] != '#') {
                    uuid_scan_error(s, "book.yaml deve contenere un solo documento YAML");
                    free(ls);
                    return -1;
                }
            }
            break;
        }
        int ind = cy_indent(d, &ls[i]);
        if (ind < 0) {
            uuid_scan_error(s, "indentazione con tab non supportata");
            free(ls);
            return -1;
        }
        if (ind != s->root_indent) continue;
        seen_key = 1;
        size_t key_start = 0, after_colon = 0;
        int is_uuid = parse_uuid_key(d, &ls[i], s->root_indent, &key_start, &after_colon, s);
        if (is_uuid < 0) { free(ls); return -1; }
        if (is_uuid == 0) continue;
        UUIDEntry e;
        memset(&e, 0, sizeof e);
        if (parse_uuid_value(d, ls, lc, i, after_colon, s->root_indent, &e, s) != 0) {
            free(ls);
            return -1;
        }
        e.key_start = key_start;
        uuid_scan_append(s, &e);
        if (s->error) { free(ls); return -1; }
        if (e.semantic[0]) {
            if (!s->chosen[0]) snprintf(s->chosen, sizeof s->chosen, "%s", e.semantic);
            else if (strcmp(s->chosen, e.semantic) != 0) s->conflict = 1;
        }
    }
    free(ls);
    if (s->conflict) {
        s->error = 1;
        snprintf(s->errmsg, sizeof s->errmsg, "book.yaml contiene identificatori uuid in conflitto");
        return -1;
    }
    if (s->nentries == 0 && s->flow_root) {
        s->error = 1;
        snprintf(s->errmsg, sizeof s->errmsg, "impossibile aggiungere uuid a una mappa flow");
        return -1;
    }
    return 0;
}

/* Verifica il buffer riscritto con lo stesso scanner: una sola chiave uuid con
 * il valore atteso. Se fallisce, il chiamante non deve scrivere. */
static int uuid_verify(const char *d, size_t n, const char *target) {
    UUIDScan vs;
    if (uuid_scan(d, n, &vs) != 0) { uuid_scan_free(&vs); return -1; }
    int ok = (vs.nentries == 1 && !strcmp(vs.entries[0].semantic, target));
    uuid_scan_free(&vs);
    return ok ? 0 : -1;
}

/* Assicura un uuid stabile in book.yaml PRIMA della build.
 * Vedi la policy Go: modifica solo lo span del valore, preserva commenti e
 * struttura, è idempotente e rifiuta le forme non supportate senza scrivere. */
static int ensure_book_uuid(const char *vdir, Book *bk) {
    char yml[PATH_MAX];
    snprintf(yml, sizeof yml, "%s/book.yaml", vdir);
    size_t yl = 0;
    char *yb = (char *)read_file(yml, &yl);
    if (!yb) {
        fprintf(stderr, "errore: impossibile leggere %s per l'uuid\n", yml);
        return -1;
    }
    UUIDScan sc;
    if (uuid_scan(yb, yl, &sc) != 0) {
        fprintf(stderr, "errore: %s (book.yaml non modificato)\n", sc.errmsg);
        uuid_scan_free(&sc);
        free(yb);
        return -1;
    }

    char target[600] = "";
    if (bk->bookuuid && bk->bookuuid[0]) snprintf(target, sizeof target, "%s", bk->bookuuid);
    if (!target[0]) snprintf(target, sizeof target, "%s", sc.chosen);
    if (!target[0]) {
        char id[64];
        gen_book_uuid(id, sizeof id);
        snprintf(target, sizeof target, "%s", id);
    }

    int need_write = 0;
    int keep_value = 0; /* 1 = riscrivi lo span del primo valore */
    if (sc.nentries == 0) {
        need_write = 1;
    } else {
        for (size_t i = 1; i < sc.nentries; i++) {
            UUIDEntry *e = &sc.entries[i];
            if (e->is_block || e->line_index != e->line_of_value) {
                fprintf(stderr, "errore: uuid duplicato in forma non supportata: correggi manualmente book.yaml\n");
                uuid_scan_free(&sc);
                free(yb);
                return -1;
            }
        }
        UUIDEntry *k = &sc.entries[0];
        if (strcmp(k->semantic, target) != 0) {
            if (k->is_block) {
                fprintf(stderr, "errore: uuid in block scalar non aggiornabile automaticamente: riscrivi il valore su una riga\n");
                uuid_scan_free(&sc);
                free(yb);
                return -1;
            }
            need_write = 1;
            keep_value = 1;
        } else if (sc.nentries > 1) {
            need_write = 1;
        }
    }
    if (!need_write) {
        free(bk->bookuuid);
        bk->bookuuid = dupstr(target);
        uuid_scan_free(&sc);
        free(yb);
        return 0;
    }

    int crlf = 0;
    for (size_t i = 0; i + 1 < yl; i++) {
        if (yb[i] == '\r' && yb[i + 1] == '\n') { crlf = 1; break; }
    }
    const char *eol = crlf ? "\r\n" : "\n";
    char rendered[700];
    yaml_scalar_to_buf(target, rendered, sizeof rendered);
    size_t cap = yl + strlen(rendered) + 128;
    char *out = malloc(cap);
    if (!out) {
        fprintf(stderr, "errore: memoria esaurita per aggiornare l'uuid\n");
        uuid_scan_free(&sc);
        free(yb);
        return -1;
    }
    CYLine *ls = NULL;
    size_t lc = 0;
    if (cy_split_lines(yb, yl, &ls, &lc) != 0) {
        free(out); uuid_scan_free(&sc); free(yb);
        fprintf(stderr, "errore: memoria esaurita per aggiornare l'uuid\n");
        return -1;
    }
    size_t o = 0;
    int inserted = 0;
    UUIDEntry *keep = sc.nentries ? &sc.entries[0] : NULL;
    for (size_t i = 0; i < lc; i++) {
        int skip = 0;
        for (size_t k = 1; k < sc.nentries; k++) {
            if ((size_t)sc.entries[k].line_index == i) { skip = 1; break; }
        }
        if (skip) continue;
        if (sc.nentries == 0 && sc.insert_at == ls[i].start) {
            for (int t = 0; t < sc.root_indent; t++) out[o++] = ' ';
            memcpy(out + o, "uuid: ", 6); o += 6;
            size_t tl = strlen(rendered);
            memcpy(out + o, rendered, tl); o += tl;
            size_t el = strlen(eol);
            memcpy(out + o, eol, el); o += el;
            inserted = 1;
        }
        if (keep && keep_value && (size_t)keep->line_index == i) {
            memcpy(out + o, yb + ls[i].start, keep->value_start - ls[i].start);
            o += keep->value_start - ls[i].start;
            if (o > 0 && out[o - 1] != ' ' && out[o - 1] != '\t') out[o++] = ' ';
            size_t tl = strlen(rendered);
            memcpy(out + o, rendered, tl); o += tl;
            if (keep->value_end < ls[i].cend && yb[keep->value_end] == '#') out[o++] = ' ';
            memcpy(out + o, yb + keep->value_end, ls[i].end - keep->value_end);
            o += ls[i].end - keep->value_end;
            continue;
        }
        memcpy(out + o, yb + ls[i].start, ls[i].end - ls[i].start);
        o += ls[i].end - ls[i].start;
    }
    if (sc.nentries == 0 && !inserted) {
        size_t el = strlen(eol);
        if (o > 0 && out[o - 1] != '\n') { memcpy(out + o, eol, el); o += el; }
        for (int t = 0; t < sc.root_indent; t++) out[o++] = ' ';
        memcpy(out + o, "uuid: ", 6); o += 6;
        size_t tl = strlen(rendered);
        memcpy(out + o, rendered, tl); o += tl;
        memcpy(out + o, eol, el); o += el;
    }
    free(ls);

    if (uuid_verify(out, o, target) != 0) {
        fprintf(stderr, "errore: verifica uuid fallita dopo la riscrittura; book.yaml non modificato\n");
        free(out); uuid_scan_free(&sc); free(yb);
        return -1;
    }

    struct stat st;
    mode_t mode = 0644;
    if (stat(yml, &st) == 0) mode = st.st_mode & 0777;
    char tmp[PATH_MAX];
    snprintf(tmp, sizeof tmp, "%s.pubcraft-uuid-%ld", yml, (long)getpid());
    FILE *f = fopen(tmp, "wb");
    if (!f) {
        fprintf(stderr, "errore: impossibile scrivere l'uuid in %s: %s\n", yml, strerror(errno));
        free(out); uuid_scan_free(&sc); free(yb);
        return -1;
    }
    int werr = (fwrite(out, 1, o, f) != o);
    if (fclose(f) != 0) werr = 1;
    if (werr) {
        unlink(tmp);
        fprintf(stderr, "errore: scrittura incompleta dell'uuid in %s\n", yml);
        free(out); uuid_scan_free(&sc); free(yb);
        return -1;
    }
#ifdef _WIN32
    (void)mode;
    if (!MoveFileExA(tmp, yml, MOVEFILE_REPLACE_EXISTING)) {
        unlink(tmp);
        fprintf(stderr, "errore: sostituzione uuid in %s fallita\n", yml);
        free(out); uuid_scan_free(&sc); free(yb);
        return -1;
    }
#else
    chmod(tmp, mode);
    if (rename(tmp, yml) != 0) {
        unlink(tmp);
        fprintf(stderr, "errore: rename uuid in %s: %s\n", yml, strerror(errno));
        free(out); uuid_scan_free(&sc); free(yb);
        return -1;
    }
#endif
    free(bk->bookuuid);
    bk->bookuuid = dupstr(target);
    free(out);
    uuid_scan_free(&sc);
    free(yb);
    return 0;
}

