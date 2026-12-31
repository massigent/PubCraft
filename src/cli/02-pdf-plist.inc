/* ---------- conteggio pagine PDF reale ---------- */
static int count_pdf_pages(const char *pdf_path) {
    size_t len = 0;
    unsigned char *data = read_file(pdf_path, &len);
    if (!data || len == 0) return 0;

    // 1. Risolvi da Catalog: cerca /Type /Catalog (o /Catalog) e il riferimento /Pages N 0 R
    const unsigned char *cat = bin_search(data, len, "/Catalog", 8);
    if (cat) {
        size_t win_start = (cat > data + 1024) ? (size_t)(cat - data - 1024) : 0;
        size_t win_end = (cat + 1024 < data + len) ? (size_t)(cat - data + 1024) : len;
        const unsigned char *pages_ref = bin_search(data + win_start, win_end - win_start, "/Pages", 6);
        if (pages_ref) {
            pages_ref += 6;
            while (pages_ref < data + len && (*pages_ref == ' ' || *pages_ref == '\t' || *pages_ref == '\r' || *pages_ref == '\n')) pages_ref++;
            char *endp = NULL;
            long obj_id = strtol((const char *)pages_ref, &endp, 10);
            if (obj_id > 0 && endp != (const char *)pages_ref) {
                char tag1[64], tag2[64], tag3[64];
                snprintf(tag1, sizeof tag1, "\n%ld 0 obj", obj_id);
                snprintf(tag2, sizeof tag2, "\r%ld 0 obj", obj_id);
                snprintf(tag3, sizeof tag3, " %ld 0 obj", obj_id);
                const unsigned char *obj = bin_search(data, len, tag1, strlen(tag1));
                if (!obj) obj = bin_search(data, len, tag2, strlen(tag2));
                if (!obj) obj = bin_search(data, len, tag3, strlen(tag3));
                if (obj) {
                    size_t obj_win = (obj + 4096 < data + len) ? 4096 : (size_t)(data + len - obj);
                    const unsigned char *cnt_str = bin_search(obj, obj_win, "/Count", 6);
                    if (cnt_str) {
                        cnt_str += 6;
                        while (cnt_str < data + len && (*cnt_str == ' ' || *cnt_str == '\t' || *cnt_str == '\r' || *cnt_str == '\n')) cnt_str++;
                        char *cendp = NULL;
                        long total = strtol((const char *)cnt_str, &cendp, 10);
                        if (total > 0 && cendp != (const char *)cnt_str) {
                            free(data);
                            return (int)total;
                        }
                    }
                }
            }
        }
    }

    // 2. Fallback: conta occorrenze di /Type /Page (foglie reali)
    int count = 0;
    for (size_t i = 0; i + 10 < len; i++) {
        if (data[i] == '/' && data[i+1] == 'T' && data[i+2] == 'y' && data[i+3] == 'p' && data[i+4] == 'e') {
            size_t j = i + 5;
            while (j < len && (data[j] == ' ' || data[j] == '\t' || data[j] == '\r' || data[j] == '\n')) j++;
            if (j + 5 <= len && memcmp(data + j, "/Page", 5) == 0) {
                if (j + 5 >= len || (data[j+5] != 's' && data[j+5] != 'S' && data[j+5] != 'b' && data[j+5] != 'l' && data[j+5] != 'L')) {
                    count++;
                }
            }
        }
    }
    free(data);
    return count;
}

/* ---------- plist XML ---------- */
static char *plist_string_last(const char *xml, const char *key) {
    char pat[256];
    snprintf(pat, sizeof pat, "<key>%s</key>", key);
    const char *k = NULL, *f = xml;
    while ((f = strstr(f, pat)) != NULL) { k = f; f += strlen(pat); }
    if (!k) return NULL;
    const char *s = strstr(k, "<string>");
    if (!s) return NULL;
    s += 8;
    const char *e = strstr(s, "</string>");
    if (!e) return NULL;
    size_t n = (size_t)(e - s);
    char *o = malloc(n + 1);
    memcpy(o, s, n); o[n] = 0;
    return o;
}
static char *plist_integer(const char *xml, const char *key) {
    char pat[256];
    snprintf(pat, sizeof pat, "<key>%s</key>", key);
    const char *k = strstr(xml, pat);
    if (!k) return NULL;
    const char *s = strstr(k, "<integer>");
    if (!s) return NULL;
    s += 9;
    const char *e = strstr(s, "</integer>");
    if (!e) return NULL;
    size_t n = (size_t)(e - s);
    char *o = malloc(n + 1);
    memcpy(o, s, n); o[n] = 0;
    return o;
}
/* Mappa id-elemento -> titolo da elementData */
typedef struct { char **ids, **titles; size_t n, cap; } IdMap;
static void idmap_add(IdMap *m, const char *id, size_t il, const char *t, size_t tl) {
    if (m->n == m->cap) {
        m->cap = m->cap ? m->cap * 2 : 32;
        m->ids = realloc(m->ids, m->cap * sizeof *m->ids);
        m->titles = realloc(m->titles, m->cap * sizeof *m->titles);
    }
    char *a = malloc(il + 1), *b = malloc(tl + 1);
    memcpy(a, id, il); a[il] = 0;
    memcpy(b, t, tl); b[tl] = 0;
    m->ids[m->n] = a; m->titles[m->n] = b; m->n++;
}
static const char *idmap_get(IdMap *m, const char *id) {
    for (size_t i = 0; i < m->n; i++)
        if (!strcmp(m->ids[i], id)) return m->titles[i];
    return NULL;
}
static int is_id_like(const char *s, size_t L) {
    const char *p = s;
    size_t l = L;
    if (l > 2 && p[0] == 'i' && p[1] == 'd') { p += 2; l -= 2; }
    if (l != 36) return 0;
    for (size_t i = 0; i < 36; i++) {
        if (i == 8 || i == 13 || i == 18 || i == 23) {
            if (p[i] != '-') return 0;
        } else if (!isxdigit((unsigned char)p[i])) return 0;
    }
    return 1;
}
static void parse_element_data(const char *xml, IdMap *m) {
    const char *ed = strstr(xml, "<key>elementData</key>");
    if (!ed) return;
    const char *p = ed;
    while ((p = strstr(p, "<key>id")) != NULL) {
        const char *ke = strstr(p, "</key>");
        if (!ke) break;
        size_t il = (size_t)(ke - (p + 5));
        if (il >= 4 && is_id_like(p + 5, il)) {
            const char *next_id = strstr(ke + 6, "<key>id");
            const char *tk = strstr(ke, "<key>title</key>");
            if (tk && (!next_id || tk < next_id)) {
                const char *s = strstr(tk, "<string>");
                if (s) {
                    s += 8;
                    const char *e = strstr(s, "</string>");
                    if (e && (!next_id || e < next_id))
                        idmap_add(m, p + 5, il, s, (size_t)(e - s));
                }
            }
        }
        p = ke + 6;
    }
}

/* ---------- parser bplist: grafo di oggetti ---------- */
static uint64_t rd_be(const unsigned char *p, int nb) {
    uint64_t v = 0;
    for (int i = 0; i < nb; i++) v = (v << 8) | p[i];
    return v;
}
typedef enum { N_NULL, N_BOOL, N_INT, N_REAL, N_DATE, N_DATA, N_STR, N_UID, N_ARRAY, N_DICT } NType;
typedef struct {
    NType type;
    char *str;               /* N_STR (UTF-8) */
    uint64_t ival;           /* N_INT/N_BOOL/N_UID */
    uint64_t *items;         /* N_ARRAY / N_DICT keys */
    uint64_t *vals;          /* N_DICT values */
    uint64_t count;
} Node;

static size_t utf16be_to_utf8(const unsigned char *s, uint64_t units, char *out) {
    size_t o = 0;
    uint64_t i = 0;
    while (i < units) {
        uint32_t u = ((uint32_t)s[2*i] << 8) | s[2*i+1];
        i++;
        if (u >= 0xD800 && u <= 0xDBFF && i < units) {
            uint32_t lo = ((uint32_t)s[2*i] << 8) | s[2*i+1];
            if (lo >= 0xDC00 && lo <= 0xDFFF) {
                u = 0x10000 + ((u - 0xD800) << 10) + (lo - 0xDC00);
                i++;
            }
        }
        if (u < 0x80) out[o++] = (char)u;
        else if (u < 0x800) {
            out[o++] = (char)(0xC0 | (u >> 6));
            out[o++] = (char)(0x80 | (u & 0x3F));
        } else if (u < 0x10000) {
            out[o++] = (char)(0xE0 | (u >> 12));
            out[o++] = (char)(0x80 | ((u >> 6) & 0x3F));
            out[o++] = (char)(0x80 | (u & 0x3F));
        } else {
            out[o++] = (char)(0xF0 | (u >> 18));
            out[o++] = (char)(0x80 | ((u >> 12) & 0x3F));
            out[o++] = (char)(0x80 | ((u >> 6) & 0x3F));
            out[o++] = (char)(0x80 | (u & 0x3F));
        }
    }
    out[o] = 0;
    return o;
}

typedef struct {
    const unsigned char *b;
    size_t n;
    Node *nodes;
    uint64_t num;
    int refSize;
    size_t *order;   /* indici ordinati per offset */
    uint64_t top;    /* indice oggetto top */
    uint64_t *objmap;  /* UID NSKeyedArchiver -> indice tabella oggetti */
    uint64_t mapcount;
} BP;

static int bp_len(BP *bp, size_t *pos, uint64_t *out) {
    if (*pos >= bp->n) return -1;
    uint64_t L = bp->b[*pos] & 0xF;
    (*pos)++;
    if (L == 0xF) {
        if (*pos >= bp->n || (bp->b[*pos] >> 4) != 0x1) return -1;
        int nb = 1 << (bp->b[*pos] & 0xF);
        (*pos)++;
        if (nb > 8 || *pos > bp->n || (size_t)nb > bp->n - *pos) return -1;
        L = rd_be(bp->b + *pos, nb);
        *pos += (size_t)nb;
    }
    *out = L;
    return 0;
}
static uint64_t bp_ref(BP *bp, size_t *pos) {
    uint64_t v = 0;
    if (*pos > bp->n || (size_t)bp->refSize > bp->n - *pos) return UINT64_MAX;
    v = rd_be(bp->b + *pos, bp->refSize);
    *pos += (size_t)bp->refSize;
    return v;
}

static const uint64_t *g_offs;
static size_t g_bp_num;
static int cmp_off(const void *a, const void *b_) {
    uint64_t oa = g_offs[*(const size_t *)a], ob = g_offs[*(const size_t *)b_];
    (void)g_bp_num;
    return (oa > ob) - (oa < ob);
}

static int bp_parse(BP *bp, const unsigned char *b, size_t n) {
    memset(bp, 0, sizeof *bp);
    if (n < 42 || memcmp(b, "bplist00", 8) != 0) return -1;
    const unsigned char *t = b + n - 32;
    int offSize = t[6];
    bp->refSize = t[7];
    if (offSize < 1 || offSize > 8 || bp->refSize < 1 || bp->refSize > 8) return -1;
    uint64_t num = rd_be(t + 8, 8);
    uint64_t offTab = rd_be(t + 24, 8);
    if (num == 0 || num > 2000000) return -1;
    if (offTab > n || num > (n - (size_t)offTab) / (size_t)offSize) return -1;
    bp->b = b; bp->n = n; bp->num = num;
    uint64_t *offs = malloc(num * sizeof *offs);
    if (!offs) return -1;
    for (uint64_t i = 0; i < num; i++)
        offs[i] = rd_be(b + offTab + i * (uint64_t)offSize, offSize);
    bp->nodes = calloc(num, sizeof(Node));
    bp->order = malloc(num * sizeof(size_t));
    if (!bp->nodes || !bp->order) { free(offs); return -1; }
    for (uint64_t i = 0; i < num; i++) bp->order[i] = (size_t)i;
    g_offs = offs; g_bp_num = (size_t)num;
    qsort(bp->order, (size_t)num, sizeof(size_t), cmp_off);
    g_offs = NULL;
    for (uint64_t i = 0; i < num; i++) {
        uint64_t o = offs[i];
        Node *nd = &bp->nodes[i];
        if (o >= n) { nd->type = N_NULL; continue; }
        unsigned char m = b[o];
        int ty = m >> 4, info = m & 0xF;
        size_t pos = (size_t)o + 1;
        switch (ty) {
        case 0x0:
            nd->type = (info == 0x9) ? N_BOOL : N_NULL;
            nd->ival = (info == 0x9);
            break;
        case 0x1: {
            int nb = 1 << info;
            if (nb > 8 || pos > n || (size_t)nb > n - pos) { nd->type = N_NULL; break; }
            nd->type = N_INT;
            nd->ival = rd_be(b + pos, nb);
            break;
        }
        case 0x2: case 0x3:
            nd->type = (ty == 0x2) ? N_REAL : N_DATE;
            break;
        case 0x4: {
            uint64_t L = 0;
            size_t p2 = pos - 1;
            if (bp_len(bp, &p2, &L) != 0 || p2 > n || L > n - p2) { nd->type = N_NULL; break; }
            nd->type = N_DATA;
            break;
        }
        case 0x5: {
            uint64_t L = 0;
            size_t p2 = pos - 1;
            if (bp_len(bp, &p2, &L) != 0 || p2 > n || L > n - p2 || L > 10000000) {
                nd->type = N_NULL; break;
            }
            nd->type = N_STR;
            nd->str = malloc((size_t)L + 1);
            if (nd->str) { memcpy(nd->str, b + p2, (size_t)L); nd->str[L] = 0; }
            break;
        }
        case 0x6: {
            uint64_t L = 0;
            size_t p2 = pos - 1;
            if (bp_len(bp, &p2, &L) != 0 || L > (n - p2) / 2 || L > 5000000) {
                nd->type = N_NULL; break;
            }
            nd->type = N_STR;
            nd->str = malloc((size_t)(4 * L + 1));
            if (nd->str) utf16be_to_utf8(b + p2, L, nd->str);
            break;
        }
        case 0x8: {
            int nb = info + 1;
            if (pos > n || (size_t)nb > n - pos) { nd->type = N_NULL; break; }
            nd->type = N_UID;
            nd->ival = rd_be(b + pos, nb);
            break;
        }
        case 0xA: {
            uint64_t L = 0;
            size_t p2 = pos - 1;
            if (bp_len(bp, &p2, &L) != 0 || L > 1000000) { nd->type = N_NULL; break; }
            nd->type = N_ARRAY;
            nd->count = L;
            nd->items = malloc((L ? L : 1) * sizeof(uint64_t));
            if (!nd->items) {
                /* allocazione fallita su input ostile: nodo nullo, parse tollerante */
                nd->type = N_NULL; nd->count = 0;
                break;
            }
            for (uint64_t k = 0; k < L; k++) nd->items[k] = bp_ref(bp, &p2);
            break;
        }
        case 0xC:
            nd->type = N_ARRAY; nd->count = 0; nd->items = NULL;
            break;
        case 0xD: {
            uint64_t L = 0;
            size_t p2 = pos - 1;
            if (bp_len(bp, &p2, &L) != 0 || L > 1000000) { nd->type = N_NULL; break; }
            nd->type = N_DICT;
            nd->count = L;
            nd->items = malloc((L ? L : 1) * sizeof(uint64_t));
            nd->vals = malloc((L ? L : 1) * sizeof(uint64_t));
            if (!nd->items || !nd->vals) {
                /* input di terzi: degrada a nodo nullo senza uscire dal processo */
                free(nd->items); free(nd->vals);
                nd->items = NULL; nd->vals = NULL;
                nd->type = N_NULL; nd->count = 0;
                break;
            }
            for (uint64_t k = 0; k < L; k++) nd->items[k] = bp_ref(bp, &p2);
            for (uint64_t k = 0; k < L; k++) nd->vals[k] = bp_ref(bp, &p2);
            break;
        }
        default:
            nd->type = N_NULL;
            break;
        }
    }
    /* mappa UID: top -> $objects */
    bp->top = rd_be(t + 16, 8);
    if (bp->top < num && bp->nodes[bp->top].type == N_DICT) {
        /* cerca chiave $objects */
        Node *td = &bp->nodes[bp->top];
        for (uint64_t k = 0; k < td->count; k++) {
            uint64_t ki = td->items[k];
            if (ki < num && bp->nodes[ki].type == N_STR && bp->nodes[ki].str &&
                !strcmp(bp->nodes[ki].str, "$objects")) {
                uint64_t ai = td->vals[k];
                if (ai < num && bp->nodes[ai].type == N_ARRAY) {
                    Node *a = &bp->nodes[ai];
                    bp->mapcount = a->count;
                    bp->objmap = malloc((a->count ? a->count : 1) * sizeof(uint64_t));
                    for (uint64_t q = 0; q < a->count; q++)
                        bp->objmap[q] = a->items[q];
                }
                break;
            }
        }
    }
    free(offs); // il parse è concluso: l'array degli offset non serve più
    return 0;
}
static void bp_free(BP *bp) {
    if (!bp->nodes) return;
    for (uint64_t i = 0; i < bp->num; i++) {
        free(bp->nodes[i].str);
        free(bp->nodes[i].items);
        free(bp->nodes[i].vals);
    }
    free(bp->nodes);
    free(bp->order);
    free(bp->objmap);
    memset(bp, 0, sizeof *bp);
}
/* valore del campo `key` in un dict (indice oggetto), -1 se assente */
static int64_t dict_field(BP *bp, uint64_t di, const char *key) {
    if (di >= bp->num) return -1;
    Node *d = &bp->nodes[di];
    if (d->type != N_DICT) return -1;
    for (uint64_t k = 0; k < d->count; k++) {
        uint64_t ki = d->items[k];
        if (ki < bp->num && bp->nodes[ki].type == N_STR && bp->nodes[ki].str &&
            !strcmp(bp->nodes[ki].str, key)) {
            uint64_t vi = d->vals[k];
            return (vi < bp->num) ? (int64_t)vi : -1;
        }
    }
    return -1;
}
static const char *node_str(BP *bp, uint64_t i) {
    if (i >= bp->num || bp->nodes[i].type != N_STR) return NULL;
    return bp->nodes[i].str;
}
/* UID -> indice tabella. Gli UID NSKeyedArchiver indicizzano l'array
 * $objects, i cui elementi sono i veri indici nella tabella oggetti. */
static int64_t resolve_uid(BP *bp, uint64_t i) {
    if (i >= bp->num || bp->nodes[i].type != N_UID) return -1;
    uint64_t v = bp->nodes[i].ival;
    if (v >= bp->mapcount) return -1;
    uint64_t t = bp->objmap[v];
    return (t < bp->num) ? (int64_t)t : -1;
}
/* indice oggetto del campo `key` (risolve UID oppure diretto), -1 se assente */
static int64_t field_node(BP *bp, uint64_t di, const char *key) {
    int64_t v = dict_field(bp, di, key);
    if (v < 0) return -1;
    int64_t r = resolve_uid(bp, (uint64_t)v);
    return (r >= 0) ? r : v;
}
/* stringa del campo `key` (risolve UID), NULL se non e' stringa */
static const char *field_str(BP *bp, uint64_t di, const char *key) {
    int64_t v = field_node(bp, di, key);
    if (v < 0) return NULL;
    return node_str(bp, (uint64_t)v);
}
static const char *class_name(BP *bp, uint64_t di) {
    int64_t c = dict_field(bp, di, "$class");
    if (c < 0) return NULL;
    int64_t cd = resolve_uid(bp, (uint64_t)c);
    /* $class puo' essere UID oppure dict inline */
    uint64_t ci = (cd >= 0) ? (uint64_t)cd : (uint64_t)c;
    int64_t cn = dict_field(bp, ci, "$classname");
    if (cn < 0) return NULL;
    return node_str(bp, (uint64_t)cn);
}

