/* Trova l'NSString dentro un NSAttributedString (dict o stringa diretta) */
static const char *attr_nsstring(BP *bp, uint64_t i) {
    if (i >= bp->num) return NULL;
    if (bp->nodes[i].type == N_STR) return bp->nodes[i].str;
    if (bp->nodes[i].type != N_DICT) return NULL;
    return field_str(bp, i, "NSString");
}
/* Testo del subhead: state{NS.objects:[..., NSAttributedString, ...]} */
static const char *subhead_text(BP *bp, uint64_t attach) {
    int64_t st = field_node(bp, attach, "state");
    if (st < 0 || bp->nodes[st].type != N_DICT) return NULL;
    int64_t a = field_node(bp, (uint64_t)st, "NS.objects");
    if (a < 0 || bp->nodes[a].type != N_ARRAY) return NULL;
    for (uint64_t k = 0; k < bp->nodes[a].count; k++) {
        int64_t r = resolve_uid(bp, bp->nodes[a].items[k]);
        uint64_t t = (r >= 0) ? (uint64_t)r : bp->nodes[a].items[k];
        const char *s = attr_nsstring(bp, t);
        if (s && s[0]) return s;
    }
    return NULL;
}
/* imageKey + caption di un attachment image */
static void image_info(BP *bp, uint64_t attach, const char **key, const char **cap) {
    *key = NULL; *cap = NULL;
    int64_t st = field_node(bp, attach, "state");
    if (st < 0 || bp->nodes[st].type != N_DICT) return;
    int64_t ak = field_node(bp, (uint64_t)st, "NS.keys");
    int64_t ao = field_node(bp, (uint64_t)st, "NS.objects");
    if (ak < 0 || ao < 0) return;
    Node *K = &bp->nodes[ak], *O = &bp->nodes[ao];
    if (K->type != N_ARRAY || O->type != N_ARRAY || K->count != O->count) return;
    for (uint64_t k = 0; k < K->count; k++) {
        int64_t kr = resolve_uid(bp, K->items[k]);
        const char *ks = node_str(bp, (kr >= 0) ? (uint64_t)kr : K->items[k]);
        if (!ks) continue;
        int64_t vr = resolve_uid(bp, O->items[k]);
        uint64_t vi = (vr >= 0) ? (uint64_t)vr : O->items[k];
        if (!strcmp(ks, "imageHandle")) {
            *key = field_str(bp, vi, "imageKey");
        } else if (!strcmp(ks, "imageDescription")) {
            *cap = node_str(bp, vi);
        }
    }
}

/* U+FFFC in UTF-8 */
#define FFFC "\xEF\xBF\xBC"
/* Divide il corpo sugli slot FFFC e intercala gli attachment in ordine */
static void build_segments(Chapter *c, const char *body,
                            Seg *atts, size_t nat) {
    size_t ai = 0;
    const char *start = body;
    for (const char *p = body; ; ) {
        const char *slot = strstr(p, FFFC);
        size_t len = slot ? (size_t)(slot - start) : strlen(start);
        /* testo tra uno slot e l'altro (puo' contenere \n) */
        if (len > 0) {
            char *t = malloc(len + 1);
            memcpy(t, start, len); t[len] = 0;
            /* trim spazi/newline ai bordi */
            while (*t && (*t == '\n' || *t == '\r' || *t == ' ' || *t == '\t')) memmove(t, t + 1, strlen(t));
            size_t L = strlen(t);
            while (L && (t[L-1] == '\n' || t[L-1] == '\r' || t[L-1] == ' ' || t[L-1] == '\t')) t[--L] = 0;
            if (t[0]) chap_add_seg(c, SEG_TEXT, t, NULL, NULL);
            free(t);
        }
        if (!slot) break;
        if (ai < nat) {
            Seg *a = &atts[ai++];
            if (a->type == SEG_SUBHEAD && a->text && a->text[0])
                chap_add_seg(c, SEG_SUBHEAD, a->text, NULL, NULL);
            else if (a->type == SEG_IMAGE)
                chap_add_seg(c, SEG_IMAGE, NULL, a->imgkey, a->caption);
        }
        p = slot + 3;
        start = p;
    }
    /* attachment eccedenti (slot mancanti): in coda */
    for (; ai < nat; ai++) {
        Seg *a = &atts[ai];
        if (a->type == SEG_SUBHEAD && a->text && a->text[0])
            chap_add_seg(c, SEG_SUBHEAD, a->text, NULL, NULL);
        else if (a->type == SEG_IMAGE)
            chap_add_seg(c, SEG_IMAGE, NULL, a->imgkey, a->caption);
    }
}

/* ---------- unzip / immagini ---------- */
static int unzip_to(const char *src_archive, const char *dest) {
#ifdef _WIN32
    /* Windows ships PowerShell/.NET, not Unix unzip. Pass paths as environment
     * values so manuscript names cannot inject PowerShell syntax. */
    const char *old_src = getenv("PUBCRAFT_UNZIP_SOURCE");
    const char *old_dst = getenv("PUBCRAFT_UNZIP_DEST");
    char *saved_src = old_src ? strdup(old_src) : NULL;
    char *saved_dst = old_dst ? strdup(old_dst) : NULL;
    SetEnvironmentVariableA("PUBCRAFT_UNZIP_SOURCE", src_archive);
    SetEnvironmentVariableA("PUBCRAFT_UNZIP_DEST", dest);
    int rc = system("powershell.exe -NoLogo -NoProfile -NonInteractive -Command \"$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.IO.Compression.FileSystem; [System.IO.Compression.ZipFile]::ExtractToDirectory($env:PUBCRAFT_UNZIP_SOURCE,$env:PUBCRAFT_UNZIP_DEST)\"");
    SetEnvironmentVariableA("PUBCRAFT_UNZIP_SOURCE", saved_src);
    SetEnvironmentVariableA("PUBCRAFT_UNZIP_DEST", saved_dst);
    free(saved_src); free(saved_dst);
    return rc;
#else
    char *q1 = sh_quote(src_archive), *q2 = sh_quote(dest);
    char cmd[PATH_MAX * 2 + 64];
    snprintf(cmd, sizeof cmd, "unzip -q -o %s -d %s >/dev/null 2>&1", q1, q2);
    free(q1); free(q2);
    return system(cmd);
#endif
}
static char *pc_temp_template_suffix(char *tmpl) {
    size_t n = strlen(tmpl);
    if (n < 6) return NULL;
    char *suffix = tmpl + n - 6;
    return memcmp(suffix, "XXXXXX", 6) == 0 ? suffix : NULL;
}

static char *pc_mkdtemp(char *tmpl) {
    char *x = pc_temp_template_suffix(tmpl);
    if (!x) return NULL;
#ifdef _WIN32
    /* Only the final temporary placeholder is replaced; an earlier path
     * component may itself contain XXXXXX. */
    static unsigned long counter = 0;
    for (int retry = 0; retry < 1000; retry++) {
        unsigned int r = (unsigned int)rand() ^ (unsigned int)(++counter) ^ (unsigned int)time(NULL);
        snprintf(x, 7, "%06x", r & 0xFFFFFF);
        if (_mkdir(tmpl) == 0) return tmpl;
        if (errno != EEXIST) return NULL;
    }
    return NULL;
#else
    return mkdtemp(tmpl);
#endif
}

static void pc_tmp_dir(char *buf, size_t sz, const char *prefix) {
#ifdef _WIN32
    const char *tmp = getenv("TEMP");
    if (!tmp) tmp = getenv("TMP");
    if (!tmp) tmp = ".";
    snprintf(buf, sz, "%s/%s-XXXXXX", tmp, prefix);
#else
    const char *tmp = getenv("TMPDIR");
    if (!tmp || !*tmp) tmp = "/tmp";
    snprintf(buf, sz, "%s/%s-XXXXXX", tmp, prefix);
#endif
    if (!pc_mkdtemp(buf)) die("pc_mkdtemp");
}

static void rm_rf_path(const char *path) {
    char *q = sh_quote(path);
    char cmd[PATH_MAX + 64];
#ifdef _WIN32
    snprintf(cmd, sizeof cmd, "rd /s /q %s >nul 2>&1", q);
#else
    snprintf(cmd, sizeof cmd, "rm -rf %s", q);
#endif
    system(cmd);
    free(q);
}

static char *mk_tmpdir(void) {
    char buf[PATH_MAX];
    pc_tmp_dir(buf, sizeof buf, "pubcraft");
    return strdup(buf);
}
static void copy_images(const char *tmp, const char *outimg) {
    char src[PATH_MAX];
    snprintf(src, sizeof src, "%s/images", tmp);
    DIR *d = opendir(src);
    if (!d) return;
    mkdir_p(outimg);
    struct dirent *e;
    while ((e = readdir(d))) {
        if (e->d_name[0] == '.') continue;
        char sub[PATH_MAX], orig[PATH_MAX];
        snprintf(sub, sizeof sub, "%s/%s", src, e->d_name);
        snprintf(orig, sizeof orig, "%s/original", sub);
        DIR *d2 = opendir(orig);
        if (!d2) continue;
        struct dirent *f;
        while ((f = readdir(d2))) {
            if (f->d_name[0] == '.') continue;
            char sf[PATH_MAX], df[PATH_MAX];
            snprintf(sf, sizeof sf, "%s/%s", orig, f->d_name);
            snprintf(df, sizeof df, "%s/%s-%s", outimg, e->d_name, f->d_name);
            safe_copy_file(sf, df);
        }
        closedir(d2);
    }
    closedir(d);
}
/* trova il file copiato per un imageKey (prefisso "key-") */
static char *find_image_file(const char *imgd, const char *key) {
    if (!key) return NULL;
    DIR *d = opendir(imgd);
    if (!d) return NULL;
    size_t kl = strlen(key);
    struct dirent *e;
    while ((e = readdir(d))) {
        if (!strncmp(e->d_name, key, kl) && e->d_name[kl] == '-') {
            /* copiare prima di closedir: e->d_name vive nel DIR */
            char *found = dupstr(e->d_name);
            closedir(d);
            return found;
        }
    }
    closedir(d);
    return NULL;
}
static const char *media_type_for(const char *name) {
    const char *dot = strrchr(name, '.');
    if (!dot) return "image/jpeg";
    if (!strcasecmp(dot, ".png")) return "image/png";
    if (!strcasecmp(dot, ".jpg") || !strcasecmp(dot, ".jpeg")) return "image/jpeg";
    if (!strcasecmp(dot, ".gif")) return "image/gif";
    if (!strcasecmp(dot, ".webp")) return "image/webp";
    if (!strcasecmp(dot, ".svg")) return "image/svg+xml";
    return "image/jpeg";
}

/* ---------- caricamento libro ---------- */
static int load_book(const char *src_archive, const char *tmp, Book *bk) {
    memset(bk, 0, sizeof *bk);
    if (unzip_to(src_archive, tmp) != 0) {
        fprintf(stderr, "errore: unzip fallito su '%s'\n", src_archive);
        return -1;
    }
    char p[PATH_MAX];
    snprintf(p, sizeof p, "%s/bookMetadata.plist", tmp);
    size_t n = 0;
    unsigned char *xml = read_file(p, &n);
    if (!xml) { fprintf(stderr, "errore: bookMetadata.plist assente\n"); return -1; }
    bk->title = dupstr(plist_string_last((char *)xml, "title"));
    bk->author = dupstr(plist_string_last((char *)xml, "author"));
    { char *f = plist_integer((char *)xml, "fileFormatVersion"); bk->fmtver = dupstr(f); free(f); }
    { char *v = plist_string_last((char *)xml, "vellumVersion"); bk->pkgver = dupstr(v); free(v); }
    { char *u = plist_string_last((char *)xml, "bookUUID"); bk->bookuuid = dupstr(u); free(u); }
    parse_element_data((char *)xml, &bk->titles);
    free(xml);

    snprintf(p, sizeof p, "%s/content.vellumcontent", tmp);
    unsigned char *cb = read_file(p, &n);
    if (!cb) { fprintf(stderr, "errore: archivio non valido (content mancante)\n"); return -1; }
    BP bp;
    if (bp_parse(&bp, cb, n) != 0) {
        fprintf(stderr, "errore: archivio non valido (formato binario corrotto)\n");
        free(cb);
        return -1;
    }
    /* camminata in ordine di file: capitoli + attachment.
     * Gli attachment seguono il loro capitolo: si accumulano in pending
     * e si fondono nel capitolo quando arriva il successivo (o alla fine). */
    Chapter *cur = NULL;
    const char *cur_body = NULL;
    Seg *pending = NULL;
    size_t npend = 0, cappend = 0;
    int chapno = 0;
    /* macro locale: finalizza capitolo corrente */
#define FLUSH() do { \
    if (cur && cur_body) build_segments(cur, cur_body, pending, npend); \
    for (size_t q = 0; q < npend; q++) { \
        free(pending[q].text); free(pending[q].imgkey); free(pending[q].caption); \
    } \
    npend = 0; \
} while (0)
    for (uint64_t k = 0; k < bp.num; k++) {
        uint64_t i = bp.order[k];
        if (bp.nodes[i].type != N_DICT) continue;
        const char *cn = class_name(&bp, i);
        if (!cn) continue;
        if (!strcmp(cn, "OGTypedTextElement")) {
            const char *tns = field_str(&bp, i, "typeName");
            int64_t tx = field_node(&bp, i, "text");
            if (tx < 0 || !tns) continue;
            const char *body = attr_nsstring(&bp, (uint64_t)tx);
            if (!body || !body[0]) continue;
            const char *us = field_str(&bp, i, "uniqueID");
            const char *title = us ? idmap_get(&bk->titles, us) : NULL;
            char fb[64];
            chapno++;
            if (!title) { snprintf(fb, sizeof fb, "Capitolo %d", chapno); title = fb; }
            FLUSH();
            cur = book_new_chapter(bk, us ? us : "", title);
            cur_body = body;
        } else if (!strcmp(cn, "OGMutableAttachmentFormat")) {
            const char *ks = field_str(&bp, i, "kind");
            if (!ks) continue;
            if (npend == cappend) {
                cappend = cappend ? cappend * 2 : 8;
                pending = realloc(pending, cappend * sizeof *pending);
            }
            Seg *s = &pending[npend++];
            memset(s, 0, sizeof *s);
            if (!strcmp(ks, "subhead")) {
                const char *t = subhead_text(&bp, i);
                s->type = SEG_SUBHEAD;
                s->text = dupstr(t ? t : "");
            } else if (!strcmp(ks, "image")) {
                const char *key = NULL, *cap = NULL;
                image_info(&bp, i, &key, &cap);
                s->type = SEG_IMAGE;
                s->imgkey = dupstr(key);
                s->caption = dupstr(cap);
            } else {
                npend--; /* attachment sconosciuto: ignora */
            }
        }
    }
    FLUSH();
#undef FLUSH
    for (size_t q = 0; q < npend; q++) {
        free(pending[q].text); free(pending[q].imgkey); free(pending[q].caption);
    }
    free(pending);
    bp_free(&bp);
    free(cb);
    warn_unknown_chapter_types(bk);
    return 0;
}

