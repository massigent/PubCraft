
static void die(const char *msg) { perror(msg); exit(1); }

static char executable_dir[PATH_MAX];
static void locate_executable(void) {
    char path[PATH_MAX] = {0};
#ifdef __APPLE__
    uint32_t n = sizeof path;
    if (_NSGetExecutablePath(path, &n) != 0) return;
    char resolved[PATH_MAX];
    if (realpath(path, resolved)) snprintf(path, sizeof path, "%s", resolved);
#elif defined(_WIN32)
    DWORD n = GetModuleFileNameA(NULL, path, sizeof path);
    if (!n || n >= sizeof path) return;
#else
    ssize_t n = readlink("/proc/self/exe", path, sizeof path - 1);
    if (n < 0) return;
    path[n] = 0;
#endif
    char *end = strrchr(path, '/');
#ifdef _WIN32
    char *back = strrchr(path, '\\');
    if (back && (!end || back > end)) end = back;
#endif
    if (end) { *end = 0; snprintf(executable_dir, sizeof executable_dir, "%s", path); }
}

/* ---------- shell quoting (per system()) ---------- */
static char *sh_quote(const char *s) {
#ifdef _WIN32
    size_t n = 3;
    for (const char *p = s; *p; p++) n += (*p == '"') ? 2 : 1;
    char *o = malloc(n + 1), *q = o;
    *q++ = '"';
    for (const char *p = s; *p; p++) {
        if (*p == '"') { *q++ = '\\'; *q++ = '"'; }
        else *q++ = *p;
    }
    *q++ = '"'; *q = 0;
    return o;
#else
    size_t n = 3;
    for (const char *p = s; *p; p++) n += (*p == '\'') ? 4 : 1;
    char *o = malloc(n), *q = o;
    *q++ = '\'';
    for (const char *p = s; *p; p++) {
        if (*p == '\'') { memcpy(q, "'\\''", 4); q += 4; }
        else *q++ = *p;
    }
    *q++ = '\''; *q = 0;
    return o;
#endif
}

/* ---------- file helpers ---------- */
static unsigned char *read_file(const char *path, size_t *out_len) {
    FILE *f = fopen(path, "rb");
    if (!f) return NULL;
    fseek(f, 0, SEEK_END);
    long n = ftell(f);
    fseek(f, 0, SEEK_SET);
    if (n < 0) { fclose(f); return NULL; }
    unsigned char *b = malloc((size_t)n + 1);
    if (!b) { fclose(f); return NULL; }
    size_t r = fread(b, 1, (size_t)n, f);
    fclose(f);
    b[r] = 0;
    if (out_len) *out_len = r;
    return b;
}
/* Rimuove BOM UTF-8 iniziale e normalizza \r\n e \r isolati a \n.
 * Applicate ai testi Markdown/YAML in ingresso (CRLF di Windows, BOM). */
static void normalize_text_buffer(char *b, size_t *n) {
    size_t r = 0;
    if (*n >= 3 && (unsigned char)b[0] == 0xEF && (unsigned char)b[1] == 0xBB && (unsigned char)b[2] == 0xBF) r = 3;
    size_t w = 0;
    while (r < *n) {
        if (b[r] == '\r') {
            b[w++] = '\n';
            r++;
            if (r < *n && b[r] == '\n') r++;
        } else {
            b[w++] = b[r++];
        }
    }
    b[w] = 0;
    *n = w;
}

/* -------------------------------------------------------------------------
 * Policy XML 1.0 / UTF-8 per l'output (EPUB, XHTML, OPF, HTML di stampa).
 *
 * Tutto il testo che finisce nei file generati passa da xml_sanitize_utf8():
 *  - Unicode valido viene conservato;
 *  - i caratteri non ammessi da XML 1.0 (C0 tranne TAB/LF/CR, U+FFFE/U+FFFF)
 *    vengono rimossi;
 *  - le sequenze UTF-8 invalide vengono sostituite con U+FFFD.
 * La sostituzione è segnalata su stderr (una volta per processo) e non è mai
 * silenziosa: l'alternativa sarebbe un EPUB malformato con exit code 0.
 * L'escaping HTML (&, <, >, ") resta separato (fprint_esc_char), così non si
 * introducono doppi escape.
 * ------------------------------------------------------------------------- */
static int g_xml_sanitize_warned = 0;
static unsigned long g_xml_sanitize_changes = 0;

/* Decodifica una sequenza UTF-8 valida; 0 se invalida. Non legge oltre il
 * terminatore NUL (le continuation mancanti sono NUL, quindi in-bounds). */
static int utf8_next_cp(const unsigned char *s, unsigned int *cp) {
    unsigned char c = s[0];
    if (c < 0x80) { *cp = c; return 1; }
    if (c >= 0xC2 && c <= 0xDF) {
        if ((s[1] & 0xC0) != 0x80) return 0;
        *cp = ((unsigned int)(c & 0x1F) << 6) | (unsigned int)(s[1] & 0x3F);
        return 2;
    }
    if (c >= 0xE0 && c <= 0xEF) {
        if ((s[1] & 0xC0) != 0x80 || (s[2] & 0xC0) != 0x80) return 0;
        if (c == 0xE0 && s[1] < 0xA0) return 0;   /* overlong */
        if (c == 0xED && s[1] > 0x9F) return 0;   /* surrogati */
        *cp = ((unsigned int)(c & 0x0F) << 12) | ((unsigned int)(s[1] & 0x3F) << 6) | (unsigned int)(s[2] & 0x3F);
        return 3;
    }
    if (c >= 0xF0 && c <= 0xF4) {
        if ((s[1] & 0xC0) != 0x80 || (s[2] & 0xC0) != 0x80 || (s[3] & 0xC0) != 0x80) return 0;
        if (c == 0xF0 && s[1] < 0x90) return 0;   /* overlong */
        if (c == 0xF4 && s[1] > 0x8F) return 0;   /* > U+10FFFF */
        *cp = ((unsigned int)(c & 0x07) << 18) | ((unsigned int)(s[1] & 0x3F) << 12) |
              ((unsigned int)(s[2] & 0x3F) << 6) | (unsigned int)(s[3] & 0x3F);
        return 4;
    }
    return 0;
}

static int xml_cp_allowed(unsigned int cp) {
    if (cp == 0x9 || cp == 0xA || cp == 0xD) return 1;
    if (cp < 0x20) return 0;
    if (cp == 0xFFFE || cp == 0xFFFF) return 0;
    return 1;
}

/* Formato UUID canonico 8-4-4-4-12 (solo layout: accetta anche ID legacy
 * generati dalle versioni precedenti). */
static int uuid_format_ok(const char *s) {
    if (!s) return 0;
    if (strlen(s) != 36) return 0;
    for (size_t i = 0; i < 36; i++) {
        if (i == 8 || i == 13 || i == 18 || i == 23) {
            if (s[i] != '-') return 0;
        } else if (!isxdigit((unsigned char)s[i])) {
            return 0;
        }
    }
    return 1;
}

/* Valore da usare dopo "urn:uuid:" nell'OPF.
 * - UUID canonico -> se stesso (lowercase);
 * - legacy "id"+UUID -> UUID senza prefisso (stesso identificatore, forma valida);
 * - altro -> nessun valore (il chiamante emette l'identificatore legacy senza
 *   il prefisso urn:uuid:, che sarebbe mendace).
 * Coerente con publicationUUID() in Go. */
static int uuid_publication_value(const char *stored, char *out, size_t sz) {
    if (!stored || !*stored || !out || sz < 37) return 0;
    const char *v = stored;
    while (*v == ' ' || *v == '\t') v++;
    if ((v[0] == 'i' || v[0] == 'I') && (v[1] == 'd' || v[1] == 'D') && uuid_format_ok(v + 2)) {
        v += 2;
    }
    if (!uuid_format_ok(v)) return 0;
    for (size_t i = 0; i < 36; i++) out[i] = (char)tolower((unsigned char)v[i]);
    out[36] = 0;
    return 1;
}

static char *xml_sanitize_utf8(const char *s) {
    if (!s) return NULL;
    size_t n = strlen(s);
    char *out = malloc(n * 3 + 1); /* peggiore: ogni byte -> U+FFFD (3 byte) */
    if (!out) return NULL;
    size_t o = 0;
    int changed = 0;
    const unsigned char *p = (const unsigned char *)s;
    while (*p) {
        unsigned int cp = 0;
        int len = utf8_next_cp(p, &cp);
        if (len == 0) {
            out[o++] = (char)0xEF; out[o++] = (char)0xBF; out[o++] = (char)0xBD;
            p++;
            changed = 1;
            continue;
        }
        if (!xml_cp_allowed(cp)) {
            p += (size_t)len;
            changed = 1;
            continue;
        }
        memcpy(out + o, p, (size_t)len);
        o += (size_t)len;
        p += (size_t)len;
    }
    out[o] = 0;
    if (changed) {
        g_xml_sanitize_changes++;
        if (!g_xml_sanitize_warned) {
            g_xml_sanitize_warned = 1;
            fprintf(stderr, "avviso: testo non valido per XML/UTF-8 rilevato; "
                            "i caratteri non consentiti sono stati sostituiti/rimossi per generare file validi.\n");
        }
    }
    return out;
}

/* Nomi capitolo consentiti: semplice nome file .md/.markdown nella cartella
 * del libro. Niente percorsi assoluti, separatori, ".." o file nascosti:
 * impedisce lettura/inclusione di file fuori dal vault (es. book.yaml
 * ricevuti da terzi con "file: ../secret"). */
static int is_safe_chapter_file(const char *v) {
    size_t L;
    if (!v || !(L = strlen(v))) return 0;
    if (v[0] == '/' || v[0] == '\\' || v[0] == '.') return 0;
    if (strchr(v, '/') || strchr(v, '\\')) return 0;
    /* Niente controllo su ".." come sottostringa: con separatori rifiutati e
     * primo carattere diverso da '.', nessuna componente può valere "..",
     * quindi nomi legittimi come "Part..1.md" restano accettati. */
    if (!strcmp(v, "..")) return 0;
    if (L < 4) return 0;
    const char *dot = strrchr(v, '.');
    if (!dot) return 0;
    if (!strcasecmp(dot, ".md") || !strcasecmp(dot, ".markdown")) return 1;
    return 0;
}

static char *resolve_existing_path(const char *path, char *out, size_t cap) {
#ifdef _WIN32
    HANDLE h = CreateFileA(path, 0, FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE,
                           NULL, OPEN_EXISTING, FILE_FLAG_BACKUP_SEMANTICS, NULL);
    if (h == INVALID_HANDLE_VALUE) return NULL;
    DWORD n = GetFinalPathNameByHandleA(h, out, (DWORD)cap, FILE_NAME_NORMALIZED);
    CloseHandle(h);
    return n && n < cap ? out : NULL;
#else
    (void)cap;
    return realpath(path, out);
#endif
}

/* Un componente ".." esce dalla cartella; "foto..2.png" è un nome normale. */
static int has_dotdot_component(const char *path) {
    for (const char *p = path; p; p = strchr(p, '/'), p = p ? p + 1 : NULL)
        if (p[0] == '.' && p[1] == '.' && (p[2] == '/' || !p[2])) return 1;
    return 0;
}

/* Verifica che vdir/file resti dentro vdir anche risolvendo i symlink
 * (symlink piantati nel vault verso /etc/passwd). Ritorna 0 se sicuro. */
static int vault_contains(const char *vdir, const char *file) {
    char mp[PATH_MAX], rv[PATH_MAX], rd[PATH_MAX];
    snprintf(mp, sizeof mp, "%s/%s", vdir, file);
    if (!resolve_existing_path(vdir, rd, sizeof rd)) return -1;
    /* file esistente: risolvi tutto; assente: risolvi la genitrice */
    char *rp = resolve_existing_path(mp, rv, sizeof rv);
    if (rp) {
        size_t Ld = strlen(rd);
#ifdef _WIN32
        if (_strnicmp(rv, rd, Ld) != 0 || (rv[Ld] != '\\' && rv[Ld] != '/' && rv[Ld] != 0)) return -1;
#else
        if (strncmp(rv, rd, Ld) != 0 || (rv[Ld] != '/' && rv[Ld] != 0)) return -1;
#endif
        return 0;
    }
    /* assente: il contenitore lessicale basta (nome gia' validato) */
    return 0;
}

static int write_file(const char *path, const void *data, size_t n) {
    FILE *f = fopen(path, "wb");
    if (!f) return -1;
    size_t w = fwrite(data, 1, n, f);
    fclose(f);
    return w == n ? 0 : -1;
}
static void mkdir_p(const char *path) {
    char tmp[PATH_MAX];
    snprintf(tmp, sizeof tmp, "%s", path);
    for (char *p = tmp + 1; *p; p++) {
        if (*p == '/' || *p == '\\') { char c = *p; *p = 0; mkdir(tmp, 0755); *p = c; }
    }
    mkdir(tmp, 0755);
}

/* ---------- esecuzione comandi sicura con wait status ---------- */
static int run_cmd_status(const char *cmd) {
    int status = system(cmd);
    if (status == -1) return 1;
#ifndef _WIN32
    if (WIFEXITED(status)) {
        return WEXITSTATUS(status);
    }
    return 1;
#else
    return status;
#endif
}

/* ---------- confronto identita' file e copia protetta ---------- */
static int is_same_file(const char *path1, const char *path2) {
    if (!path1 || !path2) return 0;
    char r1[PATH_MAX], r2[PATH_MAX];
#ifdef _WIN32
    if (_fullpath(r1, path1, sizeof r1) && _fullpath(r2, path2, sizeof r2)) {
        if (strcmp(r1, r2) == 0) return 1;
    }
#else
    if (realpath(path1, r1) && realpath(path2, r2)) {
        if (strcmp(r1, r2) == 0) return 1;
    }
#endif
    struct stat st1, st2;
    if (stat(path1, &st1) == 0 && stat(path2, &st2) == 0) {
        if (st1.st_dev == st2.st_dev && st1.st_ino == st2.st_ino) return 1;
    }
    return 0;
}

static int safe_copy_file(const char *src_file, const char *dst_file) {
    if (is_same_file(src_file, dst_file)) return 0;
    struct stat st;
    if (stat(src_file, &st) != 0 || !S_ISREG(st.st_mode)) return -1;
    FILE *a = fopen(src_file, "rb");
    if (!a) return -1;
    char tmp[PATH_MAX];
    snprintf(tmp, sizeof tmp, "%s.tmp%d", dst_file, (int)getpid());
    FILE *o = fopen(tmp, "wb");
    if (!o) { fclose(a); return -1; }
    char buf[65536]; size_t r;
    int ok = 1;
    while ((r = fread(buf, 1, sizeof buf, a))) {
        if (fwrite(buf, 1, r, o) != r) { ok = 0; break; }
    }
    fclose(a);
    fclose(o);
    if (ok) {
        if (rename(tmp, dst_file) != 0) {
            unlink(tmp);
            return -1;
        }
        return 0;
    } else {
        unlink(tmp);
        return -1;
    }
}

static const void *bin_search(const void *haystack, size_t haystack_len, const void *needle, size_t needle_len) {
    if (!haystack || !needle || needle_len == 0 || haystack_len < needle_len) return NULL;
    const unsigned char *h = (const unsigned char *)haystack;
    const unsigned char *n = (const unsigned char *)needle;
    unsigned char first = n[0];
    size_t max = haystack_len - needle_len;
    for (size_t i = 0; i <= max; i++) {
        if (h[i] == first && memcmp(h + i, n, needle_len) == 0) {
            return h + i;
        }
    }
    return NULL;
}

