/* pubcraft — Markdown Book Formatter & Publisher (C11, solo libc).
 * Compilatore da vault Markdown a PDF pronto per la stampa Amazon KDP e EPUB Kindle.
 * Supporta anche l'importazione di archivi di progetto (decompressione ZIP).
 *
 * Licenza MIT — 2026 PubCraft Contributors.
 */
#define _DARWIN_C_SOURCE 1
#if defined(__linux__) && !defined(_DEFAULT_SOURCE)
/* glibc only declares realpath() with _DEFAULT_SOURCE/_XOPEN_SOURCE; macOS
 * gets it from _DARWIN_C_SOURCE. Without this the native Linux build fails
 * with an implicit declaration of realpath(). */
#define _DEFAULT_SOURCE 1
#endif
#define _POSIX_C_SOURCE 200809L
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <stdint.h>
#include <ctype.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <time.h>
#ifdef _WIN32
  #include <direct.h>
  #include <io.h>
  #define mkdir(p, m) _mkdir(p)
  #ifndef PATH_MAX
    #define PATH_MAX 4096
  #endif
#else
  #include <sys/wait.h>
#endif
#include <dirent.h>
#include <unistd.h>
#include <limits.h>
#include <errno.h>
#ifdef __APPLE__
#include <mach-o/dyld.h>
#undef SEG_TEXT /* Mach-O macro conflicts with our segment enum below. */
#elif defined(_WIN32)
#include <windows.h>
#endif

#define VERSION "1.0.0-beta.2"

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
/* interruzione di scena: riga fatta solo di *, - e spazi (***, * * *, ---) */
static int is_scene_break(const char *s);

/* paragrafi: dividi su \n, scarta righe vuote */
static void fprint_paras(FILE *f, const char *t) {
    const char *p = t;
    while (*p) {
        while (*p == '\n' || *p == '\r') p++;
        if (!*p) break;
        const char *e = strchr(p, '\n');
        size_t L = e ? (size_t)(e - p) : strlen(p);
        while (L && (p[L-1] == '\r' || p[L-1] == ' ' || p[L-1] == '\t')) L--;
        if (L) {
            char *s = malloc(L + 1);
            memcpy(s, p, L); s[L] = 0;
            if (is_scene_break(s)) {
                fprintf(f, "<hr class=\"sb\"/>\n");
            } else {
                fprintf(f, "<p>");
                fprint_md_inline(f, s);
                fprintf(f, "</p>\n");
            }
            free(s);
        }
        p = e ? e + 1 : p + L;
    }
}

static void fprint_paras_epub(FILE *f, const char *t, const char *opening, int *is_first, int is_ded_or_epi) {
    const char *p = t;
    while (*p) {
        while (*p == '\n' || *p == '\r') p++;
        if (!*p) break;
        const char *e = strchr(p, '\n');
        size_t L = e ? (size_t)(e - p) : strlen(p);
        while (L && (p[L-1] == '\r' || p[L-1] == ' ' || p[L-1] == '\t')) L--;
        if (L) {
            char *s = malloc(L + 1);
            memcpy(s, p, L); s[L] = 0;
            if (is_scene_break(s)) {
                fprintf(f, "<hr class=\"sb\"/>\n");
                if (is_first) *is_first = 1;
            } else if (is_ded_or_epi) {
                fprintf(f, "<p class=\"noindent\">");
                fprint_md_inline(f, s);
                fprintf(f, "</p>\n");
            } else if (is_first && *is_first) {
                fprintf(f, "<p class=\"noindent first-para\">");
                if (opening && !strcmp(opening, "smallcaps")) {
                    fprint_esc_with_first_phrase(f, s);
                } else if (opening && !strcmp(opening, "none")) {
                    fprint_md_inline(f, s);
                } else {
                    fprint_esc_with_dropcap(f, s);
                }
                fprintf(f, "</p>\n");
                *is_first = 0;
            } else {
                fprintf(f, "<p>");
                fprint_md_inline(f, s);
                fprintf(f, "</p>\n");
            }
            free(s);
        }
        p = e ? e + 1 : p + L;
    }
}

/* verifica se una riga e' un separatore/delimitatore di tabella markdown (es. | --- | :---: | ---: |) */
static int is_table_delimiter_row(const char *s) {
    if (!s || !strchr(s, '|')) return 0;
    while (*s == ' ' || *s == '\t') s++;
    if (*s == '|') s++;
    int num_cols = 0;
    while (*s) {
        while (*s == ' ' || *s == '\t') s++;
        if (!*s) break;
        if (*s == '|') { s++; continue; }
        const char *cell_start = s;
        while (*s && *s != '|') s++;
        const char *cell_end = s;
        while (cell_end > cell_start && (cell_end[-1] == ' ' || cell_end[-1] == '\t')) cell_end--;
        if (cell_end <= cell_start) continue;
        int has_hyphen = 0;
        for (const char *p = cell_start; p < cell_end; p++) {
            if (*p == '-') has_hyphen = 1;
            else if (*p != ':' && *p != ' ' && *p != '\t') return 0;
        }
        if (!has_hyphen) return 0;
        num_cols++;
    }
    return num_cols > 0;
}

static int is_table_start(const char *t, const char *next_raw) {
    if (!t || !strchr(t, '|') || !next_raw) return 0;
    const char *next_nl = strchr(next_raw, '\n');
    size_t nlen = next_nl ? (size_t)(next_nl - next_raw) : strlen(next_raw);
    char *peek = malloc(nlen + 1);
    if (!peek) return 0;
    memcpy(peek, next_raw, nlen);
    peek[nlen] = 0;
    while (nlen && (peek[nlen - 1] == '\r' || peek[nlen - 1] == ' ' || peek[nlen - 1] == '\t')) peek[--nlen] = 0;
    char *pt = peek;
    while (*pt == '\r' || *pt == ' ' || *pt == '\t') pt++;
    int res = is_table_delimiter_row(pt);
    free(peek);
    return res;
}

/* estrae le celle di una riga di tabella delimitata da pipe */
static void parse_table_cells(const char *line, char ***cells_out, size_t *ncells_out) {
    *cells_out = NULL;
    *ncells_out = 0;
    if (!line) return;
    const char *p = line;
    while (*p == ' ' || *p == '\t') p++;
    if (*p == '|') p++;
    char **cells = NULL;
    size_t count = 0, cap = 0;
    while (*p) {
        const char *cell_start = p;
        while (*p && *p != '|') p++;
        const char *cell_end = p;
        while (cell_end > cell_start && (cell_end[-1] == ' ' || cell_end[-1] == '\t' || cell_end[-1] == '\r')) cell_end--;
        while (cell_start < cell_end && (*cell_start == ' ' || *cell_start == '\t')) cell_start++;

        if (*p == 0 && cell_end <= cell_start) break;

        size_t len = (cell_end > cell_start) ? (size_t)(cell_end - cell_start) : 0;
        char *cell = malloc(len + 1);
        if (cell) {
            if (len > 0) memcpy(cell, cell_start, len);
            cell[len] = 0;
            if (count == cap) {
                cap = cap ? cap * 2 : 4;
                cells = realloc(cells, cap * sizeof(char *));
            }
            cells[count++] = cell;
        }
        if (*p == '|') p++;
    }
    *cells_out = cells;
    *ncells_out = count;
}

/* stampa una tabella markdown in formato HTML tipografico pulito */
static void fprint_table_html(FILE *f, const char *raw) {
    if (!f || !raw || !*raw) return;
    char *copy = dupstr(raw);
    if (!copy) return;

    char **lines = NULL;
    size_t nlines = 0, line_cap = 0;
    char *cur = copy;
    while (*cur) {
        char *nl = strchr(cur, '\n');
        if (nl) *nl = 0;
        char *cr = strchr(cur, '\r');
        if (cr) *cr = 0;
        if (cur[0]) {
            if (nlines == line_cap) {
                line_cap = line_cap ? line_cap * 2 : 8;
                lines = realloc(lines, line_cap * sizeof(char *));
            }
            lines[nlines++] = cur;
        }
        if (!nl) break;
        cur = nl + 1;
    }

    if (nlines < 2) {
        fprintf(f, "<p>");
        fprint_md_inline(f, raw);
        fprintf(f, "</p>\n");
        free(lines);
        free(copy);
        return;
    }

    char **headers = NULL;
    size_t ncols = 0;
    parse_table_cells(lines[0], &headers, &ncols);
    if (ncols == 0) {
        free(lines);
        free(copy);
        return;
    }

    char **delims = NULL;
    size_t ndelims = 0;
    parse_table_cells(lines[1], &delims, &ndelims);

    int *aligns = calloc(ncols, sizeof(int));
    if (aligns) {
        for (size_t i = 0; i < ncols; i++) {
            if (i < ndelims && delims[i]) {
                const char *d = delims[i];
                size_t dl = strlen(d);
                if (dl >= 2 && d[0] == ':' && d[dl - 1] == ':') aligns[i] = 1; /* center */
                else if (dl >= 1 && d[dl - 1] == ':') aligns[i] = 2; /* right */
                else aligns[i] = 0; /* left */
            }
        }
    }

    fprintf(f, "<div class=\"table-wrap\"><table class=\"book-table\">\n");
    fprintf(f, "<thead>\n<tr>\n");
    for (size_t i = 0; i < ncols; i++) {
        const char *al = (aligns && aligns[i] == 1) ? "center" : ((aligns && aligns[i] == 2) ? "right" : "left");
        fprintf(f, "  <th style=\"text-align:%s;\">", al);
        fprint_md_inline(f, headers[i]);
        fprintf(f, "</th>\n");
    }
    fprintf(f, "</tr>\n</thead>\n");

    fprintf(f, "<tbody>\n");
    for (size_t r = 2; r < nlines; r++) {
        char **row_cells = NULL;
        size_t nrow_cells = 0;
        parse_table_cells(lines[r], &row_cells, &nrow_cells);
        fprintf(f, "<tr>\n");
        for (size_t c = 0; c < ncols; c++) {
            const char *al = (aligns && aligns[c] == 1) ? "center" : ((aligns && aligns[c] == 2) ? "right" : "left");
            fprintf(f, "  <td style=\"text-align:%s;\">", al);
            if (c < nrow_cells && row_cells[c]) {
                fprint_md_inline(f, row_cells[c]);
            }
            fprintf(f, "</td>\n");
        }
        fprintf(f, "</tr>\n");
        for (size_t k = 0; k < nrow_cells; k++) free(row_cells[k]);
        free(row_cells);
    }
    fprintf(f, "</tbody>\n");
    fprintf(f, "</table></div>\n");

    for (size_t i = 0; i < ncols; i++) free(headers[i]);
    free(headers);
    for (size_t i = 0; i < ndelims; i++) free(delims[i]);
    free(delims);
    free(aligns);
    free(lines);
    free(copy);
}

static int cmd_info(const char *archive_path) {
    char *tmp = mk_tmpdir();
    Book bk;
    int rc = load_book(archive_path, tmp, &bk);
    if (rc == 0) {
        printf("titolo:   %s\n", bk.title ? bk.title : "(sconosciuto)");
        printf("autore:   %s\n", bk.author ? bk.author : "(sconosciuto)");
        printf("uuid:     %s\n", bk.bookuuid ? bk.bookuuid : "-");
        printf("formato:  %s (%s)\n", bk.fmtver ? bk.fmtver : "?",
               bk.pkgver ? bk.pkgver : "-");
        size_t nseg = 0, nimg = 0, nsub = 0, tot = 0;
        for (size_t i = 0; i < bk.nch; i++) {
            for (size_t j = 0; j < bk.chs[i].nseg; j++) {
                Seg *s = &bk.chs[i].segs[j];
                nseg++;
                if (s->type == SEG_IMAGE) nimg++;
                else if (s->type == SEG_SUBHEAD) nsub++;
                else if (s->text) tot += strlen(s->text);
            }
        }
        printf("capitoli: %zu | blocchi: %zu (testo+sottotitoli %zu, immagini %zu)\n",
               bk.nch, nseg, nseg - nimg, nimg);
        printf("sottotitoli: %zu | caratteri corpo: %zu\n", nsub, tot);
        for (size_t i = 0; i < bk.nch; i++)
            printf("  %2zu. %s\n", i + 1, bk.chs[i].title);
    }
    rm_rf_path(tmp);
    free(tmp);
    return rc;
}

static int cmd_list(const char *archive_path) {
#ifdef _WIN32
    /* Windows non ha unzip: elenca con PowerShell/.NET. I percorsi passano da
     * variabili d'ambiente, come in unzip_to, per evitare injection. */
    const char *old_src = getenv("PUBCRAFT_ZIP_LIST_SOURCE");
    char *saved_src = old_src ? strdup(old_src) : NULL;
    SetEnvironmentVariableA("PUBCRAFT_ZIP_LIST_SOURCE", archive_path);
    int rc = system("powershell.exe -NoLogo -NoProfile -NonInteractive -Command \"$ErrorActionPreference='Stop'; "
                    "Add-Type -AssemblyName System.IO.Compression.FileSystem; "
                    "$z=[System.IO.Compression.ZipFile]::OpenRead($env:PUBCRAFT_ZIP_LIST_SOURCE); "
                    "$z.Entries | Sort-Object FullName | ForEach-Object { '{0,10}  {1}' -f $_.Length, $_.FullName }; "
                    "$z.Dispose()\"");
    SetEnvironmentVariableA("PUBCRAFT_ZIP_LIST_SOURCE", saved_src);
    free(saved_src);
    return rc;
#else
    char *qv = sh_quote(archive_path);
    char cmd[PATH_MAX + 64];
    snprintf(cmd, sizeof cmd, "unzip -l %s", qv);
    free(qv);
    return system(cmd);
#endif
}

static const char *BOOK_CSS =
    "body{font-family:Georgia,'Times New Roman',serif;line-height:1.65;"
    "max-width:42em;margin:2em auto;padding:0 1.2em;color:#1a1a1a}\n"
    "header{border-bottom:2px solid #333;margin-bottom:2em;text-align:center}\n"
    "h1{font-size:2em;margin:.2em 0}h2{font-size:1.5em;margin-top:2em;text-align:center}\n"
    "h3{font-size:1.2em;margin-top:1.6em}\n"
    ".byline{color:#555;font-style:italic}\n"
    "p{margin:.9em 0;text-align:justify}\n"
    "hr.sb,hr{border:none;margin:2em 0;text-align:center;height:auto}\n"
    "hr.sb::after,hr::after{content:'* * *';display:block;letter-spacing:.6em;color:#1a1a1a;font-size:1em}\n"
    "hr+p,hr.sb+p{text-indent:0}\n"
    "figure{margin:1.4em auto;text-align:center}\n"
    "figcaption{font-size:.9em;color:#555;font-style:italic}\n"
    "img{max-width:100%;height:auto;display:block;margin:1em auto}\n"
    ".dedication{margin-top:20vh;text-align:center;font-style:italic}\n"
    ".dedication h2{display:none}\n"
    ".dedication p{text-align:center;text-indent:0;line-height:1.8}\n"
    ".epigraph{margin-top:18vh;font-style:italic;max-width:80%;margin-left:auto;margin-right:auto}\n"
    ".epigraph h2{display:none}\n"
    ".epigraph p{text-indent:0;text-align:justify}\n"
    ".epigraph p:last-of-type{text-align:right;font-style:normal;margin-top:1em}\n"
    ".about-author figure img{max-width:150px;border-radius:50%;margin:1em auto;display:block}\n"
    ".table-wrap{margin:1.4em auto;overflow-x:auto}\n"
    "table.book-table,table{width:100%;border-collapse:collapse;margin:0 auto;font-size:.9em}\n"
    "table.book-table th,table.book-table td,table th,table td{padding:.35em .6em;border-bottom:1px solid #ccc;vertical-align:top}\n"
    "table.book-table th,table th{font-weight:bold;border-top:1.5px solid #222;border-bottom:1.5px solid #222;font-variant:small-caps}\n"
    "table.book-table tr:last-child td,table tr:last-child td{border-bottom:1.5px solid #222}\n"
    ".table-wrap+p,table+p,table.book-table+p{text-indent:0}\n";

/* risolvi imageKey -> file copiato (solo percorsi da archivio) */
static void resolve_archive_images(Book *bk, const char *imgd) {
    for (size_t i = 0; i < bk->nch; i++)
        for (size_t j = 0; j < bk->chs[i].nseg; j++) {
            Seg *s = &bk->chs[i].segs[j];
            if (s->type == SEG_IMAGE && s->imgkey && !s->text) {
                char *fn = find_image_file(imgd, s->imgkey);
                free(s->text);
                s->text = fn; /* riuso text come nome file */
            }
        }
}
/* copia ricorsiva (preserva sotto-cartelle, salta non-regolari) */
static void copy_tree_files(const char *src, const char *dst) {
    DIR *d = opendir(src);
    if (!d) return;
    mkdir_p(dst);
    struct dirent *e;
    while ((e = readdir(d))) {
        if (e->d_name[0] == '.') continue;
        char sf[PATH_MAX], df[PATH_MAX];
        snprintf(sf, sizeof sf, "%s/%s", src, e->d_name);
        snprintf(df, sizeof df, "%s/%s", dst, e->d_name);
        struct stat st;
        if (stat(sf, &st) != 0) continue;
        if (S_ISDIR(st.st_mode)) copy_tree_files(sf, df);
        else if (S_ISREG(st.st_mode)) safe_copy_file(sf, df);
    }
    closedir(d);
}
/* copia images/ di un vault (nomi invariati, protetta da sovrascritture identiche) */
static void copy_vault_images(const char *vdir, const char *outimg) {
    char src[PATH_MAX];
    snprintf(src, sizeof src, "%s/images", vdir);
    copy_tree_files(src, outimg);
}
/* copia fonts (dal vault, da fonts/, dalla GUI o dal sistema) dentro outdir/fonts */
static void copy_fonts_from_dir(const char *src, const char *outfonts) {
    if (!src || !*src) return;
    DIR *d = opendir(src);
    if (!d) return;
    mkdir_p(outfonts);
    struct dirent *e;
    while ((e = readdir(d))) {
        if (e->d_name[0] == '.') continue;
        const char *ext = strrchr(e->d_name, '.');
        if (!ext) continue;
        if (strcasecmp(ext, ".ttf") && strcasecmp(ext, ".otf") &&
            strcasecmp(ext, ".woff") && strcasecmp(ext, ".woff2")) continue;
        char sf[PATH_MAX], df[PATH_MAX];
        snprintf(sf, sizeof sf, "%s/%s", src, e->d_name);
        snprintf(df, sizeof df, "%s/%s", outfonts, e->d_name);
        if (access(df, F_OK) != 0) {
            safe_copy_file(sf, df);
        }
    }
    closedir(d);
}

static void copy_fonts(const char *vdir, const char *outfonts) {
    char src[PATH_MAX];
    if (vdir && *vdir) {
        snprintf(src, sizeof src, "%s/fonts", vdir);
        copy_fonts_from_dir(src, outfonts);
    }
    const char *configured = getenv("PUBCRAFT_FONTS_DIR");
    if (configured) copy_fonts_from_dir(configured, outfonts);
    if (executable_dir[0]) {
        snprintf(src, sizeof src, "%s/fonts", executable_dir);
        copy_fonts_from_dir(src, outfonts);
        snprintf(src, sizeof src, "%s/../Resources/fonts", executable_dir);
        copy_fonts_from_dir(src, outfonts);
        snprintf(src, sizeof src, "%s/../share/pubcraft/fonts", executable_dir);
        copy_fonts_from_dir(src, outfonts);
    }
    copy_fonts_from_dir("fonts", outfonts);
    copy_fonts_from_dir("src/pubcraftgui/web/static/fonts", outfonts);
    copy_fonts_from_dir("/usr/local/share/pubcraft/fonts", outfonts);
    copy_fonts_from_dir("/usr/share/pubcraft/fonts", outfonts);
}

static void emit_font_faces(FILE *f, const char *fonts_dir) {
    if (!fonts_dir) return;
    DIR *d = opendir(fonts_dir);
    if (!d) return;
    struct dirent *e;
    while ((e = readdir(d))) {
        if (e->d_name[0] == '.') continue;
        const char *ext = strrchr(e->d_name, '.');
        if (!ext) continue;
        const char *fmt = NULL;
        if (!strcasecmp(ext, ".woff2")) fmt = "woff2";
        else if (!strcasecmp(ext, ".woff")) fmt = "woff";
        else if (!strcasecmp(ext, ".ttf")) fmt = "truetype";
        else if (!strcasecmp(ext, ".otf")) fmt = "opentype";
        if (!fmt) continue;

        const char *name = e->d_name;
        const char *family = NULL;
        int weight = 400;
        const char *style = "normal";

        if (strstr(name, "700") || strstr(name, "Bold") || strstr(name, "bold")) weight = 700;
        else if (strstr(name, "600") || strstr(name, "SemiBold")) weight = 600;
        else if (strstr(name, "500") || strstr(name, "Medium")) weight = 500;

        if (strstr(name, "i400") || strstr(name, "Italic") || strstr(name, "italic")) style = "italic";

        if (!strncmp(name, "ebgaramond", 10)) family = "EB Garamond";
        else if (!strncmp(name, "librebaskerville", 16)) family = "Libre Baskerville";
        else if (!strncmp(name, "lora", 4)) family = "Lora";
        else if (!strncmp(name, "crimsonpro", 10)) family = "Crimson Pro";
        else if (!strncmp(name, "spectral", 8)) family = "Spectral";
        else if (!strncmp(name, "GreatVibes", 10)) family = "Great Vibes";
        else if (!strncmp(name, "CormorantSC", 11)) family = "Cormorant SC";
        else if (!strncmp(name, "Cormorant", 9)) family = "Cormorant";
        else if (!strncmp(name, "CinzelDecorative", 16)) family = "Cinzel Decorative";
        else if (!strncmp(name, "BodoniModa", 10)) family = "Bodoni Moda";
        else if (!strncmp(name, "MrsSaintDelafield", 17)) family = "Mrs Saint Delafield";
        else if (!strncmp(name, "Montserrat", 10)) family = "Montserrat";

        if (family) {
            fprintf(f, "@font-face {\n  font-family: '%s';\n  src: url('fonts/%s') format('%s');\n  font-weight: %d;\n  font-style: %s;\n}\n",
                    family, name, fmt, weight, style);
        }
    }
    closedir(d);
}

static void emit_custom_style(FILE *f, const char *vdir) {
    if (!vdir) return;
    char path[PATH_MAX];
    snprintf(path, sizeof path, "%s/style.css", vdir);
    FILE *sf = fopen(path, "r");
    if (sf) {
        char buf[4096];
        size_t n;
        while ((n = fread(buf, 1, sizeof buf, sf)) > 0) {
            fwrite(buf, 1, n, f);
        }
        fclose(sf);
        fprintf(f, "\n");
    }
}

static void emit_preset_style(FILE *f, const char *style_id) {
    if (!style_id || !*style_id || !strcmp(style_id, "classico") || !strcmp(style_id, "classic")) {
        fprintf(f,
            ".chapter { color: #1a1815; line-height: 1.62; }\n"
            ".chapter h2 { font-family: 'Palatino', 'Palatino Linotype', Georgia, serif; font-size: 1.35em; font-weight: normal; text-align: center; text-transform: uppercase; letter-spacing: .15em; margin: 1.8em auto .3em; line-height: 1.45; }\n"
            ".chapter .dropcap { font-family: 'Great Vibes', 'Apple Chancery', cursive, Georgia, serif; font-size: 3.9em; font-weight: normal; font-style: normal; float: left; line-height: .66; margin-top: .04em; margin-bottom: -.06em; margin-right: .13em; }\n"
        );
    } else if (!strcmp(style_id, "oxford") || !strcmp(style_id, "editoriale")) {
        fprintf(f,
            ".chapter { color: #1c1917; line-height: 1.68; }\n"
            ".chapter h2 { font-family: 'Cormorant SC', 'Cormorant', Garamond, serif; font-size: 1.48em; font-weight: 600; text-align: center; text-transform: uppercase; letter-spacing: .18em; margin: 1.9em auto .3em; line-height: 1.4; }\n"
            ".chapter .dropcap { font-family: 'Cormorant', Garamond, serif; font-size: 3.8em; font-weight: 600; font-style: normal; float: left; line-height: .74; margin-top: .06em; margin-bottom: -.04em; margin-right: .12em; }\n"
        );
    } else if (!strcmp(style_id, "meridian")) {
        fprintf(f,
            ".chapter { color: #171614; line-height: 1.65; }\n"
            ".chapter h2 { font-family: 'Baskerville', 'Times New Roman', serif; font-size: 1.4em; font-weight: normal; text-align: center; text-transform: uppercase; letter-spacing: .18em; margin: 2em auto .3em; }\n"
            ".chapter .dropcap { font-family: 'Cinzel Decorative', 'Cinzel', 'Baskerville', serif; font-size: 3.7em; font-weight: normal; font-style: normal; float: left; line-height: .72; margin-top: .06em; margin-bottom: -.04em; margin-right: .14em; }\n"
        );
    } else if (!strcmp(style_id, "whisper")) {
        fprintf(f,
            ".chapter { color: #211e1a; line-height: 1.74; }\n"
            ".chapter h2 { font-family: Georgia, serif; font-size: 1.35em; font-weight: normal; text-align: center; letter-spacing: .12em; text-transform: uppercase; margin: 2.2em auto .3em; }\n"
        );
    } else if (!strcmp(style_id, "romantico")) {
        fprintf(f,
            ".chapter { color: #1c1819; line-height: 1.65; }\n"
            ".chapter h2 { font-family: 'Palatino', 'Book Antiqua', serif; font-size: 1.4em; font-weight: normal; text-align: center; font-variant: small-caps; letter-spacing: .12em; margin: 1.9em auto .3em; }\n"
            ".chapter .dropcap { font-family: 'Palatino', 'Book Antiqua', serif; font-size: 3.6em; font-weight: normal; font-style: normal; float: left; line-height: .72; margin-top: .06em; margin-bottom: -.04em; margin-right: .13em; }\n"
        );
    } else if (!strcmp(style_id, "decorum")) {
        fprintf(f,
            ".chapter { color: #151413; line-height: 1.66; }\n"
            ".chapter h2 { font-family: 'Bodoni Moda', 'Didot', serif; font-size: 1.55em; font-weight: 500; text-align: center; text-transform: uppercase; letter-spacing: .26em; margin: 2.2em auto .4em; }\n"
            ".chapter h2::after { content: '\\25C7   \\25C6   \\25C7'; display: block; text-align: center; letter-spacing: .35em; color: #7a6850; margin: .8em auto 1.8em; }\n"
            ".chapter .dropcap { font-family: 'Bodoni Moda', 'Didot', serif; font-size: 3.7em; font-weight: 500; font-style: normal; float: left; line-height: .75; margin-top: .05em; margin-bottom: -.05em; margin-right: .12em; }\n"
        );
    } else if (!strcmp(style_id, "directive")) {
        fprintf(f,
            ".chapter { color: #181818; line-height: 1.62; }\n"
            ".chapter h2 { font-family: 'Montserrat', sans-serif; font-size: 1.45em; font-weight: 700; text-align: left; text-transform: uppercase; letter-spacing: .08em; margin: 2.4em 0 .3em; }\n"
            ".chapter h2::after { content: ''; display: block; width: 44px; height: 3px; background: #111; margin: .7em 0 1.6em 0; }\n"
            ".chapter .dropcap { font-family: 'Montserrat', sans-serif; font-size: 3.2em; font-weight: 700; font-style: normal; float: left; line-height: .74; margin-top: .08em; margin-bottom: -.04em; margin-right: .14em; }\n"
        );
    } else {
        fprintf(stderr, "avviso: stile '%s' non supportato dall'export diretto, uso 'classic'\n", style_id);
        fprintf(f,
            ".chapter { color: #1a1815; line-height: 1.62; }\n"
            ".chapter h2 { font-family: 'Palatino', 'Palatino Linotype', Georgia, serif; font-size: 1.35em; font-weight: normal; text-align: center; text-transform: uppercase; letter-spacing: .15em; margin: 1.8em auto .3em; line-height: 1.45; }\n"
        );
    }
}

typedef struct {
    int depth;
    SegType types[16];
    int item_open[16];
} ListState;

/* Stack delle indentazioni dei list item consecutivi. Il livello è relativo:
 * un aumento di indentazione crea UN solo livello in più, indipendentemente
 * dal fatto che lo stile usi 2 o 4 spazi. Evita <ul>/<ol> vuoti annidati per
 * "saltare" livelli. */
typedef struct { int indents[9]; int depth; } ListIndent;

static void list_indent_reset(ListIndent *li) {
    memset(li, 0, sizeof *li);
}

static int list_indent_level(ListIndent *li, int indent) {
    if (li->depth <= 0) {
        li->indents[0] = indent;
        li->depth = 1;
        return 0;
    }
    if (indent > li->indents[li->depth - 1]) {
        if (li->depth < 9) {
            li->indents[li->depth] = indent;
            li->depth++;
        }
        return li->depth - 1;
    }
    while (li->depth > 1 && indent < li->indents[li->depth - 1]) li->depth--;
    if (indent != li->indents[li->depth - 1]) {
        /* rientro intermedio o < base: si resta al livello corrente */
        li->indents[li->depth - 1] = indent;
    }
    return li->depth - 1;
}

static void list_close_to(FILE *f, ListState *ls, int target_depth) {
    while (ls->depth > target_depth) {
        int idx = ls->depth - 1;
        if (ls->item_open[idx]) {
            fprintf(f, "</li>\n");
            ls->item_open[idx] = 0;
        }
        if (ls->types[idx] == SEG_UL_ITEM) {
            fprintf(f, "</ul>\n");
        } else {
            fprintf(f, "</ol>\n");
        }
        ls->depth--;
    }
}

static void list_close_all(FILE *f, ListState *ls) {
    list_close_to(f, ls, 0);
}

static void list_handle_item(FILE *f, ListState *ls, SegType type, int level, int num, const char *text) {
    if (level < 0) level = 0;
    if (level > 8) level = 8;
    /* Invariante di struttura: nessun salto di livello. Un contenitore può
     * essere aperto solo un livello sotto quello corrente, così non vengono
     * mai emessi <ul>/<ol> vuoti per "saltare" livelli. */
    if (level > ls->depth) level = ls->depth;

    if (level < ls->depth && ls->types[level] != type) {
        list_close_to(f, ls, level);
    } else if (level < ls->depth) {
        list_close_to(f, ls, level + 1);
    }

    while (ls->depth <= level) {
        int idx = ls->depth;
        ls->types[idx] = type;
        ls->item_open[idx] = 0;
        if (type == SEG_UL_ITEM) {
            fprintf(f, "<ul>\n");
        } else {
            if (num > 1 && idx == level) fprintf(f, "<ol start=\"%d\">\n", num);
            else fprintf(f, "<ol>\n");
        }
        ls->depth++;
    }

    int cur_idx = level;
    if (ls->item_open[cur_idx]) {
        fprintf(f, "</li>\n");
        ls->item_open[cur_idx] = 0;
    }

    fprintf(f, "<li>");
    fprint_md_inline(f, text ? text : "");
    ls->item_open[cur_idx] = 1;
}

/* Testi fissi (titolo indice, pagina di copyright automatica) per lingua del
 * libro: chiave sulla parte base del codice ("en-US" -> "en"). Lingua assente
 * o non in tabella: ripiego sull'italiano, per non cambiare i libri italiani. */
typedef struct { const char *code, *toc_title, *rights, *placeholder, *landmarks_title, *begin_label; } LocalizedBookStrings;
static const LocalizedBookStrings LOCALIZED_STRINGS[] = {
    {"it", "Indice", "Tutti i diritti riservati.", "Prima edizione. (Completa questa pagina prima della stampa.)", "Informazioni", "Inizio"},
    {"en", "Contents", "All rights reserved.", "First edition. (Complete this page before printing.)", "Information", "Start"},
    {"fr", "Table des matières", "Tous droits réservés.", "Première édition. (Complétez cette page avant l'impression.)", "Informations", "Début"},
    {"de", "Inhalt", "Alle Rechte vorbehalten.", "Erste Auflage. (Vervollständigen Sie diese Seite vor dem Druck.)", "Informationen", "Beginn"},
    {"es", "Índice", "Todos los derechos reservados.", "Primera edición. (Completa esta página antes de imprimir.)", "Información", "Inicio"},
    {"ar", "المحتويات", "جميع الحقوق محفوظة.", "الطبعة الأولى. (أكمل هذه الصفحة قبل الطباعة.)", "معلومات", "البداية"},
    {"ja", "目次", "無断転載を禁じます。", "初版。(印刷前にこのページを完成させてください。)", "情報", "開始"},
};
static const LocalizedBookStrings *localized_strings_for(const char *language) {
    char base[16];
    size_t n = 0;
    if (language) {
        for (const char *p = language; *p && *p != '-' && n < sizeof base - 1; p++)
            base[n++] = (char)tolower((unsigned char)*p);
    }
    base[n] = 0;
    for (size_t i = 0; i < sizeof LOCALIZED_STRINGS / sizeof LOCALIZED_STRINGS[0]; i++)
        if (!strcmp(LOCALIZED_STRINGS[i].code, base)) return &LOCALIZED_STRINGS[i];
    return &LOCALIZED_STRINGS[0]; /* italiano */
}


static int export_html_book(Book *bk, const char *imgd, const char *outdir) {
    (void)imgd;
    mkdir_p(outdir);
    char hp[PATH_MAX];
    snprintf(hp, sizeof hp, "%s/index.html", outdir);
    FILE *f = fopen(hp, "w");
    if (!f) die("fopen index.html");
    fprintf(f, "<!DOCTYPE html>\n<html lang=\"it\">\n<head>\n<meta charset=\"utf-8\">\n"
               "<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">\n"
               "<title>");
    fprint_esc(f, bk->title ? bk->title : "Libro");
    fprintf(f, "</title>\n<style>\n%s\n"
               "nav.toc { margin: 2em auto; max-width: 40em; }\n"
               "nav.toc ol { margin-left: 1.2em; }\n"
               "nav.toc a { text-decoration: none; color: inherit; }\n"
               "nav.toc .sub { margin-left: 1.2em; font-size: .95em; }\n"
               "</style>\n</head>\n<body>\n<header>\n<h1>", BOOK_CSS);
    fprint_esc(f, bk->title ? bk->title : "Senza titolo");
    fprintf(f, "</h1>\n<p class=\"byline\">");
    fprint_esc(f, bk->author ? bk->author : "");
    fprintf(f, "</p>\n<p class=\"byline\">Generato da PubCraft %s</p>\n</header>\n<main>\n", VERSION);
    {
        TocEntry *tocv = NULL;
        size_t ntoc = book_build_toc(bk, &tocv, bk->toc_subheads, TOC_FMT_HTML);
        const LocalizedBookStrings *loc = localized_strings_for(bk->language);
        fprintf(f, "<nav class=\"toc\"><h2>%s</h2>\n<ol>\n", loc->toc_title);
        for (size_t k = 0; k < ntoc; k++) {
            if (tocv[k].level != 0) continue;
            fprintf(f, "<li><a href=\"#ch%d\">", tocv[k].ch + 1);
            fprint_md_toc(f, tocv[k].title);
            fprintf(f, "</a>\n");
            int has_subs = 0;
            for (size_t m = k + 1; m < ntoc && tocv[m].level == 1 && tocv[m].ch == tocv[k].ch; m++) {
                if (!has_subs) { fprintf(f, "<ul class=\"sub\">\n"); has_subs = 1; }
                fprintf(f, "<li><a href=\"#ch%d-s%d\">", tocv[m].ch + 1, tocv[m].sub);
                fprint_md_toc(f, tocv[m].title);
                fprintf(f, "</a></li>\n");
            }
            if (has_subs) fprintf(f, "</ul>\n");
            fprintf(f, "</li>\n");
        }
        fprintf(f, "</ol></nav>\n");
        free(tocv);
    }
    for (size_t i = 0; i < bk->nch; i++) {
        fprintf(f, "<section>\n<h2 id=\"ch%zu\">", i + 1);
        fprint_md_inline(f, bk->chs[i].title);
        fprintf(f, "</h2>\n");
        ListState ls = {0};
        int in_bq = 0;
        int html_subn = 0;
        for (size_t j = 0; j < bk->chs[i].nseg; j++) {
            Seg *s = &bk->chs[i].segs[j];
            if (s->type != SEG_UL_ITEM && s->type != SEG_OL_ITEM) { list_close_all(f, &ls); }
            if (s->type != SEG_BLOCKQUOTE && in_bq) { fprintf(f, "</blockquote>\n"); in_bq = 0; }

            if (s->type == SEG_SUBHEAD) {
                html_subn++;
                fprintf(f, "<h3 id=\"ch%zu-s%d\">", i + 1, html_subn);
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h3>\n");
            } else if (s->type == SEG_H3) {
                fprintf(f, "<h4>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h4>\n");
            } else if (s->type == SEG_H4) {
                fprintf(f, "<h5>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h5>\n");
            } else if (s->type == SEG_BLOCKQUOTE) {
                if (!in_bq) {
                    fprintf(f, "<blockquote>\n");
                    in_bq = 1;
                }
                fprintf(f, "<p>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</p>\n");
            } else if (s->type == SEG_UL_ITEM) {
                list_handle_item(f, &ls, SEG_UL_ITEM, s->level, s->num, s->text);
            } else if (s->type == SEG_OL_ITEM) {
                list_handle_item(f, &ls, SEG_OL_ITEM, s->level, s->num, s->text);
            } else if (s->type == SEG_CODE_BLOCK) {
                fprintf(f, "<pre><code>");
                fprint_esc(f, s->text ? s->text : "");
                fprintf(f, "</code></pre>\n");
            } else if (s->type == SEG_SCENE_BREAK) {
                fprintf(f, "<hr class=\"sb\"/>\n");
            } else if (s->type == SEG_TABLE) {
                fprint_table_html(f, s->text);
            } else if (s->type == SEG_IMAGE) {
                if (s->text) {
                    fprintf(f, "<figure><img src=\"images/");
                    fprint_url_path(f, s->text);
                    fprintf(f, "\" alt=\"");
                    fprint_esc(f, s->caption ? s->caption : "");
                    fprintf(f, "\">");
                    if (s->caption && s->caption[0]) {
                        fprintf(f, "<figcaption>");
                        fprint_md_inline(f, s->caption);
                        fprintf(f, "</figcaption>");
                    }
                    fprintf(f, "</figure>\n");
                }
            } else if (s->text) {
                fprint_paras(f, s->text);
            }
        }
        list_close_all(f, &ls);
        if (in_bq) fprintf(f, "</blockquote>\n");
        fprintf(f, "</section>\n");
    }
    fprintf(f, "</main>\n</body>\n</html>\n");
    fclose(f);
    printf("HTML scritto in %s/index.html (%zu capitoli)\n", outdir, bk->nch);
    return 0;
}

static int export_html(const char *archive_path, const char *outdir) {
    char *tmp = mk_tmpdir();
    Book bk;
    int rc = load_book(archive_path, tmp, &bk);
    if (rc == 0) {
        char imgd[PATH_MAX];
        snprintf(imgd, sizeof imgd, "%s/images", outdir);
        copy_images(tmp, imgd);
        resolve_archive_images(&bk, imgd);
        rc = export_html_book(&bk, imgd, outdir);
    }
    rm_rf_path(tmp);
    free(tmp);
    return rc;
}

/* Copia una singola immagine referenziata preservando le sotto-cartelle.
 * Cerca prima in vdir/images/ (vault, anche annidate), poi in imgd (archivio).
 * Rifiuta fughe dal vault. */
static void copy_epub_image(Book *bk, const char *imgd, const char *name, const char *dst) {
    char src[PATH_MAX], df[PATH_MAX], dd[PATH_MAX];
    struct stat st;
    const char *chosen = NULL;
    if (!name || !*name) return;
    if (name[0] == '/' || name[0] == '\\' || has_dotdot_component(name) || strchr(name, '\\') || strchr(name, ':')) return;
    if (bk->vdir) {
        char rel[PATH_MAX];
        snprintf(rel, sizeof rel, "images/%s", name);
        snprintf(src, sizeof src, "%s/%s", bk->vdir, rel);
        if (stat(src, &st) == 0 && S_ISREG(st.st_mode) && vault_contains(bk->vdir, rel) == 0)
            chosen = src;
    }
    if (!chosen) {
        snprintf(src, sizeof src, "%s/%s", imgd, name);
        if (stat(src, &st) != 0 || !S_ISREG(st.st_mode)) return;
        chosen = src;
    }
    snprintf(df, sizeof df, "%s/%s", dst, name);
    snprintf(dd, sizeof dd, "%s", df);
    char *slash = strrchr(dd, '/');
    if (slash) { *slash = 0; mkdir_p(dd); }
    safe_copy_file(chosen, df);
}

/* Lingua BCP47 semplificata: solo [A-Za-z-]{2,12}, altrimenti "it". */
static const char *sanitize_lang(const char *l) {
    static char buf[16];
    if (!l || !*l) return "it";
    size_t n = 0;
    for (const char *p = l; *p && n < sizeof buf - 1; p++) {
        if ((*p >= 'a' && *p <= 'z') || (*p >= 'A' && *p <= 'Z') || *p == '-')
            buf[n++] = *p;
        else
            return "it";
    }
    buf[n] = 0;
    if (n < 2) return "it";
    return buf;
}

/* kindle=1: prima immagine marcata come copertina + checklist KDP */
#ifdef _WIN32
/* A dependency-free stored ZIP writer. EPUB requires mimetype first and
 * uncompressed; storing the remaining entries is also standards-compliant.
 * Avoids requiring a Unix shell/zip executable on Windows. ZIP64 is rejected. */
typedef struct { char *name; uint32_t crc, size, offset; } PCZipEntry;
typedef struct { FILE *out; PCZipEntry *entries; size_t count; } PCZip;
static void zip_u16(FILE *f, uint16_t v) { fputc(v & 255, f); fputc(v >> 8, f); }
static void zip_u32(FILE *f, uint32_t v) { zip_u16(f, v & 65535); zip_u16(f, v >> 16); }
static int zip_add_file(PCZip *z, const char *root, const char *name) {
    if (z->count >= 65535 || strlen(name) > 65535) return -1;
    char full[PATH_MAX];
    if (snprintf(full, sizeof full, "%s/%s", root, name) >= (int)sizeof full) return -1;
    FILE *in = fopen(full, "rb");
    if (!in) return -1;
    unsigned char buf[32768];
    uint32_t crc = 0xFFFFFFFFU;
    uint64_t size = 0;
    size_t n;
    while ((n = fread(buf, 1, sizeof buf, in)) > 0) {
        size += n;
        if (size > UINT32_MAX) { fclose(in); return -1; }
        for (size_t i = 0; i < n; i++) {
            crc ^= buf[i];
            for (int b = 0; b < 8; b++) crc = (crc >> 1) ^ (0xEDB88320U & (0U - (crc & 1U)));
        }
    }
    if (ferror(in) || fseek(in, 0, SEEK_SET) != 0) { fclose(in); return -1; }
    long pos = ftell(z->out);
    if (pos < 0) { fclose(in); return -1; }
    PCZipEntry *entries = realloc(z->entries, (z->count + 1) * sizeof *entries);
    if (!entries) { fclose(in); return -1; }
    z->entries = entries;
    PCZipEntry *e = &z->entries[z->count++];
    e->name = strdup(name); e->crc = ~crc; e->size = (uint32_t)size; e->offset = (uint32_t)pos;
    if (!e->name) { fclose(in); return -1; }
    zip_u32(z->out, 0x04034B50); zip_u16(z->out, 20); zip_u16(z->out, 0x800);
    zip_u16(z->out, 0); zip_u16(z->out, 0); zip_u16(z->out, 33);
    zip_u32(z->out, e->crc); zip_u32(z->out, e->size); zip_u32(z->out, e->size);
    zip_u16(z->out, (uint16_t)strlen(name)); zip_u16(z->out, 0);
    fwrite(name, 1, strlen(name), z->out);
    while ((n = fread(buf, 1, sizeof buf, in)) > 0) fwrite(buf, 1, n, z->out);
    int rc = ferror(in) || ferror(z->out);
    fclose(in);
    return rc ? -1 : 0;
}
static int zip_walk(PCZip *z, const char *root, const char *rel) {
    char full[PATH_MAX];
    if (snprintf(full, sizeof full, "%s/%s", root, rel) >= (int)sizeof full) return -1;
    DIR *d = opendir(full);
    if (!d) return -1;
    int rc = 0;
    struct dirent *de;
    while (!rc && (de = readdir(d))) {
        if (!strcmp(de->d_name, ".") || !strcmp(de->d_name, "..")) continue;
        if (!*rel && !strcmp(de->d_name, "mimetype")) continue;
        char name[PATH_MAX], path[PATH_MAX];
        if (snprintf(name, sizeof name, "%s%s%s", rel, *rel ? "/" : "", de->d_name) >= (int)sizeof name ||
            snprintf(path, sizeof path, "%s/%s", root, name) >= (int)sizeof path) { rc = -1; break; }
        struct stat st;
        if (stat(path, &st) != 0) { rc = -1; break; }
        if (S_ISDIR(st.st_mode)) rc = zip_walk(z, root, name);
        else if (S_ISREG(st.st_mode)) rc = zip_add_file(z, root, name);
    }
    closedir(d);
    return rc;
}
static int write_stored_epub(const char *root, const char *dest) {
    PCZip z = {0};
    z.out = fopen(dest, "wb");
    if (!z.out) return 1;
    int rc = zip_add_file(&z, root, "mimetype");
    if (!rc) rc = zip_walk(&z, root, "");
    long start = ftell(z.out);
    if (start < 0) rc = -1;
    for (size_t i = 0; !rc && i < z.count; i++) {
        PCZipEntry *e = &z.entries[i];
        zip_u32(z.out, 0x02014B50); zip_u16(z.out, 20); zip_u16(z.out, 20);
        zip_u16(z.out, 0x800); zip_u16(z.out, 0); zip_u16(z.out, 0); zip_u16(z.out, 33);
        zip_u32(z.out, e->crc); zip_u32(z.out, e->size); zip_u32(z.out, e->size);
        zip_u16(z.out, (uint16_t)strlen(e->name)); zip_u16(z.out, 0); zip_u16(z.out, 0);
        zip_u16(z.out, 0); zip_u16(z.out, 0); zip_u32(z.out, 0); zip_u32(z.out, e->offset);
        fwrite(e->name, 1, strlen(e->name), z.out);
    }
    long end = ftell(z.out);
    if (end < 0 || end < start) rc = -1;
    if (!rc) {
        zip_u32(z.out, 0x06054B50); zip_u16(z.out, 0); zip_u16(z.out, 0);
        zip_u16(z.out, (uint16_t)z.count); zip_u16(z.out, (uint16_t)z.count);
        zip_u32(z.out, (uint32_t)(end - start)); zip_u32(z.out, (uint32_t)start); zip_u16(z.out, 0);
    }
    if (ferror(z.out)) rc = -1;
    if (fclose(z.out) != 0) rc = -1;
    for (size_t i = 0; i < z.count; i++) free(z.entries[i].name);
    free(z.entries);
    if (rc) remove(dest);
    return rc ? 1 : 0;
}
#endif

static int export_epub_book(Book *bk, const char *imgd, const char *outepub, int kindle) {
    char abs_outepub[PATH_MAX];
    if (outepub[0] == '/' || (outepub[0] && outepub[1] == ':')) {
        snprintf(abs_outepub, sizeof abs_outepub, "%s", outepub);
    } else {
        char cwd[PATH_MAX];
        if (getcwd(cwd, sizeof cwd)) snprintf(abs_outepub, sizeof abs_outepub, "%s/%s", cwd, outepub);
        else snprintf(abs_outepub, sizeof abs_outepub, "%s", outepub);
    }
    const char *lang = sanitize_lang(bk->language);

    char buildt[PATH_MAX];
    pc_tmp_dir(buildt, sizeof buildt, "pubcraft-epub");
    char oebps[PATH_MAX], metainf[PATH_MAX];
    snprintf(oebps, sizeof oebps, "%s/OEBPS", buildt);
    snprintf(metainf, sizeof metainf, "%s/META-INF", buildt);
    mkdir_p(oebps); mkdir_p(metainf);
    /* OEBPS/images verra' popolata solo con le immagini referenziate
     * (+ copertina): niente file orfani nello ZIP fuori dal manifest. */
    {
        char dst[PATH_MAX];
        snprintf(dst, sizeof dst, "%s/images", oebps);
        mkdir_p(dst);
    }
    char p[PATH_MAX];
    snprintf(p, sizeof p, "%s/mimetype", buildt);
    write_file(p, "application/epub+zip", 20);
    snprintf(p, sizeof p, "%s/container.xml", metainf);
    const char *container_xml =
        "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
        "<container version=\"1.0\" xmlns=\"urn:oasis:names:tc:opendocument:xmlns:container\">\n"
        "  <rootfiles><rootfile full-path=\"OEBPS/content.opf\" "
        "media-type=\"application/oebps-package+xml\"/></rootfiles>\n</container>\n";
    write_file(p, container_xml, strlen(container_xml));

    snprintf(p, sizeof p, "%s/style.css", oebps);
    {
        FILE *fcss = fopen(p, "w");
        if (fcss) {
            fprintf(fcss, "%s\n", BOOK_CSS);
            const char *ff = font_family_for(bk->font);
            if (ff) {
                fprintf(fcss, "body { font-family: '%s', Georgia, serif; }\n", ff);
            }
            emit_preset_style(fcss, bk->style);

            fprintf(fcss, ".chapter .first-para { text-indent: 0; }\n");
            fprintf(fcss, ".chapter .dropcap { font-size: 3.2em; float: left; line-height: .75; margin-right: .12em; margin-top: .04em; }\n");


            if (bk->scenebreak && (!strcmp(bk->scenebreak, "fleuron") || !strcmp(bk->scenebreak, "ornament"))) {
                fprintf(fcss, "hr.sb::after, hr::after { content: '❦'; font-size: 1.3em; letter-spacing: normal; }\n");
            } else if (bk->scenebreak && !strcmp(bk->scenebreak, "line")) {
                fprintf(fcss, "hr.sb, hr { border-top: 1px solid #777; width: 35%%; height: 1px; margin: 2em auto; }\n");
                fprintf(fcss, "hr.sb::after, hr::after { content: none; }\n");
            } else if (bk->scenebreak && !strcmp(bk->scenebreak, "dinkus")) {
                fprintf(fcss, "hr.sb::after, hr::after { content: '• • •'; letter-spacing: .8em; }\n");
            } else if (bk->scenebreak && !strcmp(bk->scenebreak, "space")) {
                fprintf(fcss, "hr.sb, hr { height: 1.5em; border: none; margin: 0; }\n");
                fprintf(fcss, "hr.sb::after, hr::after { content: none; }\n");
            }
            fclose(fcss);
        } else {
            write_file(p, BOOK_CSS, strlen(BOOK_CSS));
        }
    }
    for (size_t c = 0; c < bk->nch; c++) {
        int is_ded = bk->chs[c].type && !strcmp(bk->chs[c].type, "dedication");
        int is_epi = bk->chs[c].type && !strcmp(bk->chs[c].type, "epigraph");
        int is_auth = bk->chs[c].type && !strcmp(bk->chs[c].type, "about-author");
        int is_ack = bk->chs[c].type && !strcmp(bk->chs[c].type, "acknowledgments");
        const char *cls = "chapter";
        if (is_ded) cls = "dedication";
        else if (is_epi) cls = "epigraph";
        else if (is_auth) cls = "chapter about-author";
        else if (is_ack) cls = "chapter acknowledgments";

        char cp[PATH_MAX];
        snprintf(cp, sizeof cp, "%s/chap%03zu.xhtml", oebps, c + 1);
        FILE *f = fopen(cp, "w");
        fprintf(f, "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n"
                   "<!DOCTYPE html>\n<html xmlns=\"http://www.w3.org/1999/xhtml\" lang=\"%s\">\n"
                   "<head><title>", lang);
        fprint_md_plain(f, bk->chs[c].title);
        fprintf(f, "</title><link rel=\"stylesheet\" href=\"style.css\"/></head>\n<body class=\"%s\">\n", cls);
        if (!is_ded && !is_epi) {
            fprintf(f, "<h2>");
            fprint_md_inline(f, bk->chs[c].title);
            fprintf(f, "</h2>\n");
        }
        ListState ls = {0};
        int in_bq = 0;
        int is_first_p = 1;
        int epub_subn = 0;
        for (size_t j = 0; j < bk->chs[c].nseg; j++) {
            Seg *s = &bk->chs[c].segs[j];
            if (s->type != SEG_UL_ITEM && s->type != SEG_OL_ITEM) { list_close_all(f, &ls); }
            if (s->type != SEG_BLOCKQUOTE && in_bq) { fprintf(f, "</blockquote>\n"); in_bq = 0; }

            if (s->type == SEG_SUBHEAD) {
                epub_subn++;
                fprintf(f, "<h3 id=\"s%d\">", epub_subn);
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h3>\n");
            } else if (s->type == SEG_H3) {
                fprintf(f, "<h4>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h4>\n");
            } else if (s->type == SEG_H4) {
                fprintf(f, "<h5>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h5>\n");
            } else if (s->type == SEG_BLOCKQUOTE) {
                if (!in_bq) {
                    fprintf(f, "<blockquote>\n");
                    in_bq = 1;
                }
                fprintf(f, "<p>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</p>\n");
            } else if (s->type == SEG_UL_ITEM) {
                list_handle_item(f, &ls, SEG_UL_ITEM, s->level, s->num, s->text);
            } else if (s->type == SEG_OL_ITEM) {
                list_handle_item(f, &ls, SEG_OL_ITEM, s->level, s->num, s->text);
            } else if (s->type == SEG_CODE_BLOCK) {
                fprintf(f, "<pre><code>");
                fprint_esc(f, s->text ? s->text : "");
                fprintf(f, "</code></pre>\n");
            } else if (s->type == SEG_SCENE_BREAK) {
                fprintf(f, "<hr class=\"sb\"/>\n");
                is_first_p = 1;
            } else if (s->type == SEG_TABLE) {
                fprint_table_html(f, s->text);
                is_first_p = 1;
            } else if (s->type == SEG_IMAGE) {
                if (s->text) {
                    fprintf(f, "<figure><img src=\"images/");
                    fprint_url_path(f, s->text);
                    fprintf(f, "\" alt=\"");
                    fprint_esc(f, s->caption ? s->caption : "");
                    fprintf(f, "\"/>");
                    if (s->caption && s->caption[0]) {
                        fprintf(f, "<figcaption>");
                        fprint_md_inline(f, s->caption);
                        fprintf(f, "</figcaption>");
                    }
                    fprintf(f, "</figure>\n");
                }
            } else if (s->text) {
                fprint_paras_epub(f, s->text, bk->opening, &is_first_p, is_ded || is_epi);
            }
        }
        list_close_all(f, &ls);
        if (in_bq) fprintf(f, "</blockquote>\n");
        fprintf(f, "</body>\n</html>\n");
        fclose(f);
    }

    /* indice del libro (voci condivise da nav, NCX e styling) */
    TocEntry *tocv = NULL;
    size_t ntoc = book_build_toc(bk, &tocv, bk->toc_subheads, TOC_FMT_EBOOK);

    /* primo capitolo di corpo (non frontmatter) per il landmark bodymatter */
    size_t body_start = 0;
    int have_body = 0;
    for (size_t c = 0; c < bk->nch; c++) {
        const char *t = bk->chs[c].type;
        if (!t || !*t || !strcmp(t, "chapter")) {
            body_start = c;
            have_body = 1;
            break;
        }
    }
    if (!have_body) body_start = 0;

    /* nav.xhtml obbligatorio per EPUB 3: TOC gerarchico + landmarks */
    char navp[PATH_MAX];
    snprintf(navp, sizeof navp, "%s/nav.xhtml", oebps);
    FILE *fn = fopen(navp, "w");
    if (fn) {
        const LocalizedBookStrings *loc = localized_strings_for(bk->language);
        fprintf(fn, "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n"
                    "<!DOCTYPE html>\n"
                    "<html xmlns=\"http://www.w3.org/1999/xhtml\" xmlns:epub=\"http://www.idpf.org/2007/ops\" lang=\"%s\">\n"
                    "<head><title>%s</title><link rel=\"stylesheet\" href=\"style.css\"/></head>\n"
                    "<body>\n"
                    "  <nav epub:type=\"toc\" id=\"toc\">\n"
                    "    <h2>%s</h2>\n"
                    "    <ol>\n", lang, loc->toc_title, loc->toc_title);
        for (size_t k = 0; k < ntoc; k++) {
            if (tocv[k].level != 0) continue;
            fprintf(fn, "      <li><a href=\"chap%03d.xhtml\">", tocv[k].ch + 1);
            fprint_md_toc(fn, tocv[k].title);
            fprintf(fn, "</a>\n");
            /* sottocapi annidati sotto il capitolo */
            int has_subs = 0;
            for (size_t m = k + 1; m < ntoc && tocv[m].level == 1 && tocv[m].ch == tocv[k].ch; m++) {
                if (!has_subs) {
                    fprintf(fn, "        <ol>\n");
                    has_subs = 1;
                }
                fprintf(fn, "          <li><a href=\"chap%03d.xhtml#s%d\">", tocv[m].ch + 1, tocv[m].sub);
                fprint_md_toc(fn, tocv[m].title);
                fprintf(fn, "</a></li>\n");
            }
            if (has_subs) fprintf(fn, "        </ol>\n");
            fprintf(fn, "      </li>\n");
        }
        fprintf(fn, "    </ol>\n  </nav>\n");
        fprintf(fn, "  <nav epub:type=\"landmarks\" id=\"landmarks\" hidden=\"\">\n"
                    "    <h2>%s</h2>\n"
                    "    <ol>\n"
                    "      <li><a epub:type=\"toc\" href=\"nav.xhtml\">%s</a></li>\n", loc->landmarks_title, loc->toc_title);
        fprintf(fn, "      <li><a epub:type=\"bodymatter\" href=\"chap%03zu.xhtml\">%s</a></li>\n",
                body_start + 1, loc->begin_label);
        fprintf(fn, "    </ol>\n  </nav>\n");
        fprintf(fn, "</body>\n</html>\n");
        fclose(fn);
    }

    /* toc.ncx per compatibilita' EPUB 2 / vecchi reader (stessa gerarchia) */
    {
        char ncp[PATH_MAX];
        snprintf(ncp, sizeof ncp, "%s/toc.ncx", oebps);
        FILE *fx = fopen(ncp, "w");
        if (fx) {
            char pub_uuid[64] = "pubcraft-untitled";
            if (bk->bookuuid && bk->bookuuid[0] && uuid_publication_value(bk->bookuuid, pub_uuid, sizeof pub_uuid)) {
                char tmpu[80];
                snprintf(tmpu, sizeof tmpu, "urn:uuid:%s", pub_uuid);
                snprintf(pub_uuid, sizeof pub_uuid, "%s", tmpu);
            } else if (bk->bookuuid && bk->bookuuid[0]) {
                snprintf(pub_uuid, sizeof pub_uuid, "%s", bk->bookuuid);
            }
            fprintf(fx, "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n"
                        "<!DOCTYPE ncx PUBLIC \"-//NISO//DTD ncx 2005-1//EN\" \"http://www.daisy.org/z3986/2005/ncx-2005-1.dtd\">\n"
                        "<ncx xmlns=\"http://www.daisy.org/z3986/2005/ncx/\" version=\"2005-1\" xml:lang=\"%s\">\n"
                        "<head>\n"
                        "  <meta name=\"dtb:uid\" content=\"", lang);
            fprint_esc(fx, pub_uuid);
            fprintf(fx, "\"/>\n"
                        "  <meta name=\"dtb:depth\" content=\"%d\"/>\n"
                        "  <meta name=\"dtb:totalPageCount\" content=\"0\"/>\n"
                        "  <meta name=\"dtb:maxPageNumber\" content=\"0\"/>\n"
                        "</head>\n", bk->toc_subheads ? 2 : 1);
            fprintf(fx, "<docTitle><text>");
            fprint_esc(fx, bk->title ? bk->title : "Senza titolo");
            fprintf(fx, "</text></docTitle>\n<navMap>\n");
            /* le voci figlie contano nel playOrder globale */
            long npn = 0;
            for (size_t k = 0; k < ntoc; k++) {
                if (tocv[k].level != 0) continue;
                npn++;
                fprintf(fx, "<navPoint id=\"np%ld\" playOrder=\"%ld\">\n"
                            "  <navLabel><text>", npn, npn);
                fprint_md_plain(fx, tocv[k].title);
                fprintf(fx, "</text></navLabel>\n"
                            "  <content src=\"chap%03d.xhtml\"/>\n", tocv[k].ch + 1);
                for (size_t m = k + 1; m < ntoc && tocv[m].level == 1 && tocv[m].ch == tocv[k].ch; m++) {
                    npn++;
                    fprintf(fx, "  <navPoint id=\"np%ld\" playOrder=\"%ld\">\n"
                                "    <navLabel><text>", npn, npn);
                    fprint_md_plain(fx, tocv[m].title);
                    fprintf(fx, "</text></navLabel>\n"
                                "    <content src=\"chap%03d.xhtml#s%d\"/>\n"
                                "  </navPoint>\n", tocv[m].ch + 1, tocv[m].sub);
                }
                fprintf(fx, "</navPoint>\n");
            }
            fprintf(fx, "</navMap>\n</ncx>\n");
            fclose(fx);
            free(tocv);
            tocv = NULL;
            ntoc = 0;
        }
    }

    /* immagini usate (per il manifest) */
    char **used = NULL;
    size_t nused = 0, capused = 0;
    for (size_t c = 0; c < bk->nch; c++)
        for (size_t j = 0; j < bk->chs[c].nseg; j++) {
            Seg *s = &bk->chs[c].segs[j];
            if (s->type == SEG_IMAGE && s->text) {
                size_t k;
                for (k = 0; k < nused; k++)
                    if (!strcmp(used[k], s->text)) break;
                if (k == nused) {
                    if (nused == capused) {
                        capused = capused ? capused * 2 : 16;
                        used = realloc(used, capused * sizeof *used);
                    }
                    used[nused++] = s->text;
                }
            }
        }

    const char *cover_file = NULL;
    char exp_cover_buf[PATH_MAX];
    if (bk->cover && bk->cover[0] && !strchr(bk->cover, '\\') && !has_dotdot_component(bk->cover) &&
        !strchr(bk->cover, ':') && bk->cover[0] != '/' && vault_contains(bk->vdir ? bk->vdir : ".", bk->cover) == 0) {
        const char *bn = strrchr(bk->cover, '/');
        bn = bn ? bn + 1 : bk->cover;
        snprintf(exp_cover_buf, sizeof exp_cover_buf, "%s/images/%s", oebps, bn);
        if (access(exp_cover_buf, F_OK) == 0) {
            cover_file = bn;
        } else if (bk->vdir) {
            char src_cov[PATH_MAX];
            snprintf(src_cov, sizeof src_cov, "%s/%s", bk->vdir, bk->cover);
            if (access(src_cov, F_OK) == 0) {
                safe_copy_file(src_cov, exp_cover_buf);
                cover_file = bn;
            }
        }
    }

    {
        char dst[PATH_MAX];
        snprintf(dst, sizeof dst, "%s/images", oebps);
        for (size_t k = 0; k < nused; k++)
            copy_epub_image(bk, imgd, used[k], dst);
        if (cover_file)
            copy_epub_image(bk, imgd, cover_file, dst);
    }
    snprintf(p, sizeof p, "%s/content.opf", oebps);
    FILE *opf = fopen(p, "w");
    fprintf(opf, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
                 "<package version=\"3.0\" unique-identifier=\"uid\" "
                 "xmlns=\"http://www.idpf.org/2007/opf\">\n<metadata "
                 "xmlns:dc=\"http://purl.org/dc/elements/1.1/\">\n");
    {
        char pub_uuid[64] = "";
        fprintf(opf, "<dc:identifier id=\"uid\">");
        if (bk->bookuuid && bk->bookuuid[0] && uuid_publication_value(bk->bookuuid, pub_uuid, sizeof pub_uuid)) {
            fprintf(opf, "urn:uuid:");
            fprint_esc(opf, pub_uuid);
        } else if (bk->bookuuid && bk->bookuuid[0]) {
            /* Identificatore legacy non-UUID: stabile, ma senza urn:uuid: */
            fprint_esc(opf, bk->bookuuid);
        } else {
            fprint_esc(opf, "pubcraft-untitled");
        }
        fprintf(opf, "</dc:identifier>\n");
    }
    fprintf(opf, "<dc:title>");
    fprint_esc(opf, bk->title ? bk->title : "Senza titolo");
    fprintf(opf, "</dc:title>\n");
    if (bk->author && bk->author[strspn(bk->author, " \t\r\n")]) {
        fprintf(opf, "<dc:creator>");
        fprint_esc(opf, bk->author);
        fprintf(opf, "</dc:creator>\n");
    }
    fprintf(opf, "<dc:language>");
    fprint_esc(opf, lang);
    fprintf(opf, "</dc:language>\n");
    if (cover_file)
        fprintf(opf, "<meta name=\"cover\" content=\"cover\"/>\n");
    {
        /* EPUB 3 richiede dcterms:modified con l'ora UTC dell'ultima modifica */
        char mod[32];
        time_t now = time(NULL);
        struct tm *gt = gmtime(&now);
        if (!gt || !strftime(mod, sizeof mod, "%Y-%m-%dT%H:%M:%SZ", gt))
            snprintf(mod, sizeof mod, "1970-01-01T00:00:00Z");
        fprintf(opf, "<meta property=\"dcterms:modified\">%s</meta>\n", mod);
    }
    fprintf(opf, "</metadata>\n<manifest>\n");
    fprintf(opf, "<item id=\"nav\" href=\"nav.xhtml\" media-type=\"application/xhtml+xml\" properties=\"nav\"/>\n");
    fprintf(opf, "<item id=\"ncx\" href=\"toc.ncx\" media-type=\"application/x-dtbncx+xml\"/>\n");
    for (size_t c = 0; c < bk->nch; c++)
        fprintf(opf, "<item id=\"c%zu\" href=\"chap%03zu.xhtml\" media-type=\"application/xhtml+xml\"/>\n",
                c + 1, c + 1);
    if (cover_file) {
        fprintf(opf, "<item id=\"cover\" href=\"images/");
        fprint_url_path(opf, cover_file);
        fprintf(opf, "\" media-type=\"%s\" properties=\"cover-image\"/>\n",
                media_type_for(cover_file));
    }
    for (size_t k = 0; k < nused; k++) {
        if (cover_file && !strcmp(used[k], cover_file)) continue;
        fprintf(opf, "<item id=\"img%zu\" href=\"images/", k);
        fprint_url_path(opf, used[k]);
        fprintf(opf, "\" media-type=\"%s\"/>\n", media_type_for(used[k]));
    }
    fprintf(opf, "<item id=\"css\" href=\"style.css\" media-type=\"text/css\"/>\n</manifest>\n");
    /* EPUB2 compat: spine con attributo toc=ncx; EPUB3: nav.xhtml nello spine */
    fprintf(opf, "<spine toc=\"ncx\">\n");
    fprintf(opf, "<itemref idref=\"nav\"/>\n");
    for (size_t c = 0; c < bk->nch; c++) fprintf(opf, "<itemref idref=\"c%zu\"/>\n", c + 1);
    fprintf(opf, "</spine>\n</package>\n");
    fclose(opf);
    free(used);
    free(tocv);
    tocv = NULL;

    /* A private, exclusively created directory in the destination filesystem
     * avoids collisions and makes the final replacement atomic. */
    char tmp_dir[PATH_MAX], tmp_outepub[PATH_MAX];
    const char *slash = strrchr(abs_outepub, '/');
#ifdef _WIN32
    const char *backslash = strrchr(abs_outepub, '\\');
    if (backslash && (!slash || backslash > slash)) slash = backslash;
#endif
    size_t dirlen = slash ? (size_t)(slash - abs_outepub + 1) : 0;
    int rc = 1, have_tmp = 0;
    if (dirlen + sizeof ".pc-XXXXXX/out.epub" <= sizeof tmp_dir) {
        memcpy(tmp_dir, abs_outepub, dirlen);
        strcpy(tmp_dir + dirlen, ".pc-XXXXXX");
        if (pc_mkdtemp(tmp_dir)) {
            have_tmp = 1;
            memcpy(tmp_outepub, tmp_dir, dirlen + sizeof ".pc-XXXXXX" - 1);
            strcpy(tmp_outepub + dirlen + sizeof ".pc-XXXXXX" - 1, "/out.epub");
#ifdef _WIN32
            rc = write_stored_epub(buildt, tmp_outepub);
#else
            char *qb = sh_quote(buildt), *qo = sh_quote(tmp_outepub);
            char cmd[PATH_MAX * 3];
            snprintf(cmd, sizeof cmd,
                     "cd %s && zip -X0 -q %s mimetype >/dev/null && "
                     "zip -rDX9 -q %s . -x mimetype >/dev/null", qb, qo, qo);
            free(qb); free(qo);
            rc = run_cmd_status(cmd);
#endif
        }
    }
    struct stat st;
    if (rc == 0 && (stat(tmp_outepub, &st) != 0 || st.st_size <= 0)) rc = 1;
    if (rc == 0) {
#ifdef _WIN32
        if (!MoveFileExA(tmp_outepub, abs_outepub, MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH)) rc = 1;
#else
        if (rename(tmp_outepub, abs_outepub) != 0) rc = 1;
#endif
    }
    if (have_tmp) {
        if (rc != 0) remove(tmp_outepub);
#ifdef _WIN32
        _rmdir(tmp_dir);
#else
        rmdir(tmp_dir);
#endif
    }
    if (rc == 0) {
        printf("EPUB scritto in %s (%zu capitoli)\n", abs_outepub, bk->nch);
        if (kindle) {
            printf("\nChecklist pubblicazione Kindle (KDP):\n");
            if (cover_file) {
                printf("  [1] Copertina: '%s' marcata come cover-image (KDP: JPEG/TIFF, lato lungo 2560px).\n", cover_file);
            } else {
                printf("  [1] Copertina: nessuna copertina specificata nel libro. (Le illustrazioni interne NON sono state forzate come copertina).\n");
            }
            printf("  [2] Carica questo EPUB direttamente su kdp.amazon.com (il MOBI e' deprecato).\n");
            printf("  [3] Anteprima con Kindle Previewer (gratuito, Amazon) prima di pubblicare.\n");
        }
    } else {
        fprintf(stderr, "errore: generazione EPUB fallita o file non valido (rc=%d)\n", rc);
        rc = 1;
    }
    /* la tmpdir di build si può ormai rimuovere */
    rm_rf_path(buildt);
    return rc;
}

static int export_epub_impl(const char *archive_path, const char *outepub, int kindle) {
    char *tmp = mk_tmpdir();
    Book bk;
    int rc = load_book(archive_path, tmp, &bk);
    if (rc == 0) {
        char imgd[PATH_MAX];
        snprintf(imgd, sizeof imgd, "%s/pubcraft-img-XXXXXX", tmp);
        if (!pc_mkdtemp(imgd)) die("pc_mkdtemp");
        copy_images(tmp, imgd);
        resolve_archive_images(&bk, imgd);
        rc = export_epub_book(&bk, imgd, outepub, kindle);
    }
    rm_rf_path(tmp);
    free(tmp);
    return rc;
}

static int cmd_open(const char *archive_path) {
    char outdir[PATH_MAX];
    pc_tmp_dir(outdir, sizeof outdir, "pubcraft-open");
    if (export_html(archive_path, outdir) != 0) return 1;
    char *q = sh_quote(outdir);
    char cmd[PATH_MAX + 128];
#if defined(__APPLE__)
    snprintf(cmd, sizeof cmd, "open %s/index.html", q);
#elif defined(_WIN32)
    snprintf(cmd, sizeof cmd, "start \"\" %s\\index.html", q);
#else
    snprintf(cmd, sizeof cmd, "xdg-open %s/index.html >/dev/null 2>&1 || sensible-browser %s/index.html >/dev/null 2>&1", q, q);
#endif
    free(q);
    return system(cmd);
}

/* ---------- stampa: HTML impaginato con misure KDP ---------- */

/* Mappa pagina→voce TOC: JSON piatto {"ch1": 12, "ch2-s3": 45, ...}
 * prodotta dalla GUI estraendo i marcatori nascosti dal PDF della prima
 * passata (meccanismo pageCountMap di Vellum, adattato). */
typedef struct { char key[64]; int page; } PgMapEnt;

static int pgmap_load(const char *path, PgMapEnt **out, size_t *n) {
    *out = NULL;
    *n = 0;
    if (!path || !path[0]) return -1;
    size_t len = 0;
    char *d = (char *)read_file(path, &len);
    if (!d) return -1;
    PgMapEnt *m = NULL;
    size_t nm = 0, cap = 0;
    size_t i = 0;
    while (i < len) {
        if (d[i] != '"') { i++; continue; }
        size_t ks = ++i;
        while (i < len && d[i] != '"') i++;
        if (i >= len) break;
        size_t kl = i - ks;
        if (kl == 0 || kl >= sizeof((PgMapEnt *)0)->key) { i++; continue; }
        i++;
        while (i < len && (d[i] == ' ' || d[i] == ':' || d[i] == '\n' || d[i] == '\r' || d[i] == '\t')) i++;
        if (i >= len || d[i] < '0' || d[i] > '9') continue;
        int pg = atoi(d + i);
        if (pg > 0) {
            if (nm == cap) {
                cap = cap ? cap * 2 : 16;
                m = realloc(m, cap * sizeof *m);
            }
            memset(&m[nm], 0, sizeof m[nm]);
            memcpy(m[nm].key, d + ks, kl);
            m[nm].page = pg;
            nm++;
        }
    }
    free(d);
    *out = m;
    *n = nm;
    return 0;
}

static int pgmap_get(const PgMapEnt *m, size_t n, const char *key, int *page) {
    for (size_t i = 0; i < n; i++) {
        if (!strcmp(m[i].key, key)) {
            *page = m[i].page;
            return 1;
        }
    }
    return 0;
}

struct Trim { const char *name; double w, h; };
static const struct Trim TRIMS[] = {
    {"5x8", 5, 8}, {"5.25x8", 5.25, 8}, {"5.5x8.5", 5.5, 8.5},
    {"6x9", 6, 9}, {"7x10", 7, 10}, {"8x10", 8, 10},
    {"8.5x8.5", 8.5, 8.5}, {"8.5x11", 8.5, 11}, {NULL, 0, 0}
};
static double kdp_gutter(int pages) {
    if (pages <= 150) return 0.375;
    if (pages <= 300) return 0.5;
    if (pages <= 500) return 0.625;
    if (pages <= 700) return 0.75;
    if (pages <= 800) return 0.875;
    return 1.0;
}

#define PUBCRAFT_SWASH_SVG "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 288 96'%3E%3Cpath d='M243.442 20.752c0 3.5-2.226 6.372-6.668 8.628-4.454 2.25-11.172 3.524-20.172 3.828-.21 3-1.258 6.046-3.148 9.148 3.61 1.106 6.75 3 9.446 5.704 2.704 2.698 4.054 5.944 4.054 9.75 0 3.398-1.172 6.55-3.528 9.446s-5.39 5.39-9.14 7.5c-3.75 2.102-7.972 3.726-12.668 4.87-4.7 1.142-9.398 1.724-14.11 1.724-3.398 0-6.808-.278-10.2-.84-3.396-.548-7.146-1.462-11.25-2.766-4.114-1.3-8.778-3.058-14.028-5.25-5.25-2.2-11.528-4.946-18.828-8.25a296.124 296.124 0 01-11.102 7.722c-3.7 2.45-7.348 4.582-10.95 6.376-3.602 1.794-7.148 3.222-10.648 4.28-3.5 1.048-6.902 1.58-10.204 1.58-4.996 0-9.07-1.228-12.226-3.68-3.148-2.446-4.976-5.63-5.472-9.516-1.102.202-2.652.422-4.648.664-2 .262-3.95.376-5.852.376-3.3 0-6.352-.432-9.148-1.288-2.796-.856-5.25-2.106-7.352-3.75a16.764 16.764 0 01-4.872-6.08c-1.152-2.382-1.726-5.132-1.726-8.25 0-4.296 1.296-8.026 3.898-11.172 2.602-3.148 6-5.746 10.2-7.796 4.2-2.046 8.95-3.578 14.25-4.578 5.3-1 10.652-1.5 16.05-1.5.796-2.598 2.328-4.922 4.578-6.976 2.25-2.046 4.95-3.796 8.102-5.25 3.148-1.45 6.68-2.546 10.578-3.296a62.583 62.583 0 0111.852-1.128c3.496 0 7.32.324 11.476.98 4.144.648 8.32 1.45 12.524 2.398 4.196.954 8.266 1.98 12.226 3.078a1624.86 1624.86 0 0110.578 3c4.996-2.5 9.696-4.454 14.102-5.852 4.398-1.394 9.304-2.098 14.708-2.098 2.484 0 5.042.356 7.636 1.05 2.594.696 4.75 1.5 6.438 2.398 2.898-1 5.958-1.894 9.152-2.7 3.2-.796 6.796-1.2 10.804-1.2 4.692 0 8.418.876 11.168 2.624 2.75 1.748 4.12 3.796 4.12 6.092zm-110.248 20.1c-6.102-2.102-11.528-3.876-16.274-5.328-4.75-1.444-8.976-2.644-12.67-3.596-3.704-.95-6.954-1.654-9.75-2.102-2.8-.454-5.25-.726-7.348-.828l-.3 2.25c-.3 2.204-.204 4 .3 5.398.496 1.406 1.176 2.5 2.02 3.3.848.796 1.754 1.376 2.704 1.73.946.352 1.77.52 2.476.52.3 0 .372.128.218.372-.148.254-.472.324-.968.23-.704 0-1.676-.2-2.93-.602-1.246-.394-2.454-1.05-3.602-1.95-1.144-.898-2.144-2.074-3-3.524-.852-1.446-1.27-3.226-1.27-5.328 0-.898.102-1.746.3-2.546-4.304 0-8.73.324-13.282.976-4.546.652-8.672 1.828-12.376 3.528-3.696 1.708-6.726 4.074-9.07 7.122-2.352 3.054-3.524 6.93-3.524 11.626 0 6 1.624 10.628 4.872 13.876 3.248 3.248 7.476 4.872 12.672 4.872 2 0 3.95-.102 5.852-.298 1.894-.202 3.394-.452 4.5-.75.094-2.902.898-5.48 2.398-7.73s3.5-4.196 6-5.852c2.504-1.648 5.296-2.894 8.402-3.75 3.102-.856 6.296-1.266 9.598-1.266 2.898 0 5.726.27 8.48.82 2.746.548 4.672.97 5.77 1.278a261.25 261.25 0 009.902-6 466.17 466.17 0 009.9-6.448zm-22.792 14.25c-1.304-.598-3.128-1.146-5.48-1.652-2.352-.49-4.624-.75-6.82-.75-5.906 0-10.8 1.156-14.7 3.456-3.902 2.3-5.852 5.652-5.852 10.046v1.204c0 .5.046.898.148 1.2 2.102-.496 4.55-1.246 7.352-2.25 2.792-.996 5.7-2.122 8.7-3.376 3-1.242 5.976-2.542 8.922-3.888 2.952-1.364 5.526-2.688 7.73-3.99zm21.448 8.552a526.336 526.336 0 01-10.726-4.426c-3.656-1.544-6.726-2.716-9.23-3.53-4.5 2.308-9.472 4.678-14.922 7.132-5.454 2.456-11.778 4.784-18.976 6.976.696 3.5 2.52 6.294 5.476 8.388 2.946 2.112 6.372 3.148 10.274 3.148 3.196 0 6.426-.508 9.672-1.5 3.25-1.004 6.496-2.34 9.75-3.974a86.157 86.157 0 009.598-5.69c3.152-2.14 6.178-4.32 9.084-6.524zm28.2-39.902c-3.208-1-6.878-2.098-11.03-3.296a442.362 442.362 0 00-12.602-3.454 193.844 193.844 0 00-12.296-2.77c-3.958-.75-7.328-1.128-10.128-1.128-7.5 0-13.554 1.2-18.152 3.602-4.602 2.398-7.402 6.102-8.398 11.098 5.296.2 12.176 1.004 20.624 2.402 8.458 1.394 18.23 4 29.332 7.796 1.2-.796 2.746-1.82 4.648-3.07a224.47 224.47 0 016.152-3.898c2.204-1.352 4.352-2.672 6.446-3.972 2.1-1.306 3.904-2.408 5.404-3.31zm-7.2 24.454c-2.396-.902-5.274-1.976-8.626-3.23a658.83 658.83 0 00-9.676-3.52 507.986 507.986 0 01-9.75 6.226c-3.3 2.054-6.554 4.07-9.75 6.074 1.2.304 2.624.726 4.27 1.278 1.648.55 3.394 1.148 5.25 1.8 1.856.648 3.726 1.328 5.628 2.024a97.95 97.95 0 015.25 2.108c3-2.3 5.93-4.476 8.778-6.53 2.848-2.054 5.726-4.134 8.626-6.23zm69.752 9.744c0-7.884-3.352-12.744-10.05-14.544-2.602 3.5-6.45 6.37-11.554 8.626-5.098 2.25-11.394 3.374-18.894 3.374-2.398 0-4.624-.146-6.676-.456a47.129 47.129 0 01-6.222-1.348 116.453 116.453 0 01-6.75-2.168 272.6 272.6 0 00-8.25-2.782 606.44 606.44 0 00-8.624 6.296 627.121 627.121 0 01-8.774 6.454c2.796 1.108 6.454 2.626 10.954 4.574 4.5 1.958 9.32 3.866 14.476 5.708a183.078 183.078 0 0015.826 4.876c5.39 1.394 10.382 2.098 15 2.098 3.5 0 6.996-.348 10.5-1.05 3.5-.696 6.676-1.868 9.528-3.524a20.518 20.518 0 006.898-6.372c1.724-2.604 2.612-5.86 2.612-9.762zm-41.704-28.494a678.603 678.603 0 00-9.528-2.48c-3.75-.95-7.074-1.872-9.972-2.77-1.886 1.2-3.95 2.476-6.14 3.82a449.982 449.982 0 00-6.376 3.976 381.345 381.345 0 01-5.78 3.602c-1.798 1.106-3.254 2.05-4.348 2.852 1.5.496 3.126 1.07 4.874 1.728a343.96 343.96 0 009.97 3.524c1.5.504 2.746.898 3.75 1.2a283.346 283.346 0 0111.626-8.024 316.173 316.173 0 0111.924-7.428zm32.098 3.75c-4.102 0-8.648-.23-13.644-.68-5.008-.45-10.554-1.324-16.648-2.628a194.624 194.624 0 00-12.216 7.282 176.687 176.687 0 00-11.626 8.172c6 2.3 11.646 4.154 16.95 5.546 5.294 1.406 9.394 2.112 12.3 2.112 5.394 0 9.972-.876 13.722-2.624 3.75-1.748 6.622-4.226 8.622-7.422-.602-.2-1.696-.3-3.3-.3-.89 0-2.032.078-3.372.23a18.393 18.393 0 00-3.828.828c-.398.204-.648.148-.75-.148-.11-.304.102-.554.602-.75.898-.398 2.11-.704 3.61-.906 1.5-.196 2.942-.296 4.356-.296.614 0 1.188.024 1.804.078.602.046 1.054.07 1.352.07a20.823 20.823 0 001.418-4.196c.34-1.5.554-2.974.648-4.368zm-8.394-15.904c-1.304-1-3.078-1.824-5.328-2.476-2.25-.652-4.422-.976-6.528-.976-4.402 0-8.602.574-12.598 1.726-4.008 1.152-8.402 2.922-13.208 5.32 1.308.406 2.932.876 4.874 1.43 1.95.55 3.894 1.106 5.864 1.648 1.946.55 3.714 1.028 5.32 1.422 1.598.406 2.696.704 3.304.902 1.594-.902 3.27-1.8 5.02-2.7a512.407 512.407 0 015.176-2.628c1.7-.856 3.254-1.606 4.652-2.25 1.392-.648 2.542-1.118 3.452-1.418zm8.25 14.404c.196-2.598-.43-5.206-1.876-7.8-1.454-2.598-3.176-4.546-5.176-5.852-1 .398-2.278.926-3.824 1.57a72.807 72.807 0 00-4.8 2.25c-1.644.856-3.286 1.708-4.878 2.554-1.618.848-3 1.624-4.2 2.32 1.5.398 3.286.876 5.336 1.43 2.04.55 4.16 1.07 6.368 1.57a97.51 97.51 0 006.676 1.27c2.24.362 4.366.582 6.374.688zm26.09-10.204c0-2.192-.996-4.07-3-5.628-1.992-1.546-5.106-2.32-9.292-2.32-3.704 0-6.86.3-9.458.902a57.075 57.075 0 00-7.792 2.398c2.296 1.5 4.124 3.704 5.472 6.602 1.336 2.894 1.918 5.7 1.714 8.398 6.8 0 12.222-.876 16.286-2.628 4.054-1.748 6.07-4.322 6.07-7.724z' fill='%231a1815' fill-rule='evenodd'/%3E%3C/svg%3E"

static int export_print_book(Book *bk, const char *imgd, const char *outdir,
                             double tw, double th, int pages, int bleed, int want_pdf,
                             const char *pagemap_path, int no_toc_numbers, int toc_probe, int gutter_recalcs) {
    (void)imgd;
    mkdir_p(outdir);

    /* --no-toc-pagenumbers: l'indice resta un elenco senza numeri (nessun
     * marcatore nascosto, nessuna colonna vuota). Usato dall'anteprima, che
     * non deve pagare la passata di esplorazione. */
    if (no_toc_numbers) bk->toc_pagenumbers = 0;

    /* config indice: sottocapi + numeri di pagina (con eventuale mappa) */
    PgMapEnt *pm = NULL;
    size_t npm = 0;
    int have_map = 0;
    /* La mappa serve anche a `chapterstart: right` e ai folii romani:
     * l'opzione TOC controlla solo se i numeri vengono mostrati, non se
     * l'impaginazione deve correggere le aperture dispari. */
    if ((bk->toc_pagenumbers || bk->chapterstart_right || bk->frontmatter_roman) &&
        pgmap_load(pagemap_path, &pm, &npm) == 0 && npm > 0)
        have_map = 1;
    /* I numeri nell'indice compaiono solo con una mappa nota o, per la
     * passata di esplorazione della GUI (--toc-probe), insieme ai marcatori
     * PCMAP. Senza mappa e senza sonda: indice senza numeri ne' marcatori. */
    int show_toc_numbers = bk->toc_pagenumbers && (have_map || toc_probe);
    int emit_probe_markers = toc_probe && !have_map;
    if (bk->toc_pagenumbers && !have_map && !toc_probe)
        fprintf(stderr, "avviso: i numeri di pagina dell'indice richiedono la GUI oppure --toc-pagemap (indice senza numeri)\n");
    TocEntry *tocv = NULL;
    size_t ntoc = book_build_toc(bk, &tocv, bk->toc_subheads, TOC_FMT_PRINT);
    /* Primo capitolo di corpo (per `frontmatternumbers: roman`): le pagine
     * prima di lui contano in numeri romani, da lui il corpo riparte da 1. */
    int body_start_idx = book_body_start_idx(bk);
    double gutter = kdp_gutter(pages);
    double pw = tw + (bleed ? 0.125 : 0), ph = th + (bleed ? 0.25 : 0);
    double m_top = 0.75 + (bleed ? 0.125 : 0);
    double m_bot = 0.75 + (bleed ? 0.125 : 0);
    double m_out = 0.5 + (bleed ? 0.125 : 0);

    char hp[PATH_MAX];
    snprintf(hp, sizeof hp, "%s/print.html", outdir);
    FILE *f = fopen(hp, "w");
    if (!f) die("fopen print.html");
    char ffbuf[128];
    {
        const char *ff = font_family_for(bk->font);
        if (ff) {
            snprintf(ffbuf, sizeof ffbuf, "'%s', Georgia, serif", ff);
        } else {
            snprintf(ffbuf, sizeof ffbuf, "Georgia, 'Times New Roman', serif");
        }
    }
    const char *ffFamily = ffbuf;
    const char *lang = sanitize_lang(bk->language);

    /* CSS per interruzioni di scena */
    const char *sb_css =
        "hr.sb,hr { border: none; margin: 2em 0; text-align: center; height: auto; }\n"
        "hr.sb::after,hr::after { content: '* * *'; display: block; letter-spacing: .6em; color: #1a1a1a; font-size: 1em; }\n"
        "hr + p, hr.sb + p { text-indent: 0; }\n";
    if (bk->scenebreak && !strcmp(bk->scenebreak, "fleuron")) {
        sb_css =
            "hr.sb,hr { border: none; margin: 2em 0; height: auto; }\n"
            "hr.sb::after,hr::after { content: ''; display: block; width: 7em; height: 24px; margin: 0 auto; "
            "background: url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 120 30'%3E%3Cpath d='M6 16 C 16 4 30 4 38 16 C 44 25 34 28 30 22 C 26 15 40 8 60 16 C 80 24 96 8 114 16' fill='none' stroke='%231c1a17' stroke-width='1.6' stroke-linecap='round'/%3E%3C/svg%3E\") no-repeat center / contain; }\n"
            "hr + p, hr.sb + p { text-indent: 0; }\n";
    } else if (bk->scenebreak && !strcmp(bk->scenebreak, "losanga")) {
        sb_css =
            "hr.sb,hr { border: none; margin: 2em 0; text-align: center; height: auto; }\n"
            "hr.sb::after,hr::after { content: '\\25c7'; display: block; color: #1c1a17; font-size: 1.05em; }\n"
            "hr + p, hr.sb + p { text-indent: 0; }\n";
    } else if (bk->scenebreak && !strcmp(bk->scenebreak, "linea")) {
        sb_css =
            "hr.sb,hr { border: none; border-top: 1px solid #b9b2a4; margin: 2.2em 5em; height: auto; }\n"
            "hr.sb::after,hr::after { content: '\\25c6'; display: block; width: 3em; margin: -0.72em auto 0; background: #fff; text-align: center; color: #1c1a17; font-size: .75em; }\n"
            "hr + p, hr.sb + p { text-indent: 0; }\n";
    }

    fprintf(f, "<!DOCTYPE html>\n<html lang=\"%s\">\n<head>\n<meta charset=\"utf-8\">\n<title>", lang);
    fprint_esc(f, bk->title ? bk->title : "Libro");
    fprintf(f, "</title>\n<style>\n"
               "@page {\n"
               "  size: %.3fin %.3fin;\n"
               "  margin-top: %.3fin;\n"
               "  margin-bottom: %.3fin;\n"
               "  @bottom-center {\n"
               "    content: counter(page);\n"
               "    font-size: 9pt;\n"
               "    color: #333;\n"
               "  }\n"
               "}\n"
               "@page frontmatter {\n"
               "  @bottom-center { content: none; }\n"
               "}\n"
               "@page :left { margin-left: %.3fin; margin-right: %.3fin; }\n"
               "@page :right { margin-left: %.3fin; margin-right: %.3fin; }\n"
               "body, .chapter, .chapter p, p, blockquote, li { margin: 0; padding: 0; font-family: %s; font-size: 11pt; "
               "line-height: 1.5; color: #000; }\n"
               "pre { margin: 1em 0; padding: 0.8em; background: #f6f6f6; border-radius: 4px; white-space: pre-wrap; word-break: break-all; }\n"
               "code { font-family: monospace; font-size: 0.9em; }\n"
               ".titlepage { page: frontmatter; page-break-after: always; text-align: center; padding-top: 2in; }\n"
               ".titlepage h1 { font-size: 24pt; }\n"
               ".copyright { page: frontmatter; page-break-after: always; font-size: 9pt; padding-top: 4in; }\n"
               ".custom-copyright { page-break-before: always; padding-top: 0; }\n"
               ".custom-copyright h2 { display: none; }\n"
               ".custom-copyright p { font-size: 9pt; text-indent: 0; text-align: left; }\n"
               ".toc { page: frontmatter; page-break-after: always; }\n"
               ".toc-list { display: table; width: 100%%; margin-top: 1em; }\n"
               ".toc-item { display: table-row; }\n"
               ".toc-t { display: table-cell; padding-right: .75em; }\n"
               ".toc-t a { text-decoration: none; color: inherit; }\n"
               ".toc-item.lv1 .toc-t { padding-left: 1.5em; }\n"
               ".dedication { page: frontmatter; page-break-before: always; page-break-after: always; text-align: center; padding-top: 2.2in; font-style: italic; }\n"
               ".dedication h2 { display: none; }\n"
               ".dedication p { text-align: center; text-indent: 0; font-size: 11pt; line-height: 1.8; margin-bottom: 0.8em; }\n"
               ".epigraph { page: frontmatter; page-break-before: always; page-break-after: always; padding-top: 2in; width: 75%%; margin-left: auto; margin-right: auto; font-style: italic; }\n"
               ".epigraph h2 { display: none; }\n"
               ".epigraph p { text-align: justify; text-indent: 0; font-size: 10.5pt; line-height: 1.6; margin-bottom: 0.8em; }\n"
               ".epigraph p:last-of-type, .epigraph .cite { text-align: right; font-style: normal; font-size: 9.5pt; margin-top: 1em; }\n"
               ".about-author { page-break-before: always; }\n"
               ".about-author h2 { font-size: 16pt; text-align: center; font-variant: small-caps; break-after: avoid; page-break-after: avoid; margin-bottom: 1.2em; }\n"
               ".about-author figure { text-align: center; margin: 0 auto 1.2em; }\n"
               ".about-author figure img { width: 1.6in; height: 1.6in; border-radius: 50%%; object-fit: cover; display: inline-block; }\n"
               ".acknowledgments { page-break-before: always; }\n"
               ".acknowledgments h2 { font-size: 16pt; text-align: center; font-variant: small-caps; break-after: avoid; page-break-after: avoid; margin-bottom: 1.2em; }\n"
               ".chapter { page-break-before: always; }\n"
               ".chapter h2 { font-size: 16pt; text-align: center; font-variant: small-caps; break-after: avoid; page-break-after: avoid; }\n"
               ".chapter h3 { font-size: 13pt; margin-top: 1.2em; break-after: avoid; page-break-after: avoid; }\n"
               ".chapter h4 { font-size: 11.5pt; margin-top: 1em; break-after: avoid; page-break-after: avoid; font-weight: bold; }\n"
               ".chapter h5 { font-size: 10.5pt; margin-top: 0.8em; break-after: avoid; page-break-after: avoid; font-style: italic; }\n"
               "blockquote { margin: 1.2em 2em; padding-left: 1em; border-left: 2px solid #666; font-style: italic; }\n"
               "blockquote p { text-indent: 0; text-align: justify; }\n"
               "ul, ol { margin: 0.8em 0 0.8em 2em; padding: 0; }\n"
               "li { margin-bottom: 0.3em; text-align: justify; }\n"
               "p { text-align: justify; hyphens: auto; margin: 0 0 0.35em; text-indent: 1.5em; orphans: 2; widows: 2; }\n"
               "p.noindent, .chapter h2 + p, .chapter h3 + p, .chapter h4 + p, p.first-para, hr + p, hr.sb + p, blockquote + p, table + p, .table-wrap + p, table.book-table + p { text-indent: 0; }\n"
               ".table-wrap { margin: 1.4em auto; page-break-inside: avoid; break-inside: avoid; }\n"
               "table.book-table, table { width: 100%%; border-collapse: collapse; margin: 0 auto; font-size: 9.5pt; page-break-inside: avoid; break-inside: avoid; }\n"
               "table.book-table th, table.book-table td, table th, table td { padding: 5px 8px; border-bottom: 1px solid #ccc; vertical-align: top; }\n"
               "table.book-table th, table th { font-weight: bold; border-top: 1.5px solid #222; border-bottom: 1.5px solid #222; font-variant: small-caps; }\n"
               "table.book-table tr:last-child td, table tr:last-child td { border-bottom: 1.5px solid #222; }\n"
               "%s"
               ".dropcap { font-size: inherit; }\n"
               ".first-phrase { font-variant: small-caps; font-feature-settings: \"smcp\", \"c2sc\"; letter-spacing: .06em; font-weight: 500; }\n"
               "img { max-width: 100%%; }\n"
               "figure { text-align: center; }\n"
               "figcaption { font-size: 9pt; font-style: italic; }\n",
            pw, ph, m_top, m_bot, m_out, gutter, gutter, m_out,
            ffFamily, sb_css);
    /* CSS della colonna numeri e dei marcatori: solo quando servono, cosi'
     * l'HTML senza numeri non contiene ne' l'una ne' gli altri. */
    /* Pagina bianca esplicita (chapterstart: right): pagina nominata senza
     * numero. Chrome ignora `break-before: right`, quindi le pagine bianche
     * vengono inserite dal C sulla base della mappa di sonda (vedi sotto);
     * `@page :blank` copre i motori che creano loro le pagine bianche. */
    fprintf(f, "@page blankpage { @bottom-center { content: none; } }\n"
               ".blank-page { page: blankpage; break-before: always; break-after: always; }\n");
    if (bk->chapterstart_right)
        fprintf(f, "@page :blank { @bottom-center { content: none; } }\n"
                   ".chapter { break-before: right; }\n");
    /* `frontmatternumbers: roman` (tornata 3): il frontmatter usa i numeri
     * romani sul contatore fisico; la pagina del titolo (`titlenone`) conta
     * ma non mostra il numero. Nel corpo il contatore `bodypage`, incrementato
     * dalla regola @page di ogni pagina di corpo, riparte da 1: Chrome ignora
     * `counter-reset: page` sugli elementi e lo riapplicherebbe a ogni pagina
     * se fosse nella regola @page (verificato empiricamente, Chrome 159), il
     * contatore dedicato invece avanza di pagina in pagina. Le bianche di
     * `chapterstart: right` dentro il corpo usano `bodyblank`: contano senza
     * mostrare il numero, cosi' le dispari restano a destra. Quella prima del
     * primo capitolo di corpo usa `blankpage` (il corpo riparte da 1). */
    if (bk->frontmatter_roman) {
        fprintf(f, "@page frontmatter { @bottom-center { content: counter(page, lower-roman); } }\n"
                   "@page titlenone { @bottom-center { content: none; } @top-center { content: none; } }\n"
                   "@page bodyblank { counter-increment: bodypage 1; @bottom-center { content: none; } @top-center { content: none; } }\n");
        /* La regola serve anche con le testatine: i capitoli pieni di corpo
         * usano la propria @page ch<N> (stesso contatore), ma un capitolo
         * di dedica/epigrafe/copyright dopo l'inizio del corpo prende
         * `page: bodymatter` e deve incrementare lo stesso contatore. */
        fprintf(f, "@page bodymatter { counter-increment: bodypage 1; @bottom-center { content: counter(bodypage); } }\n");
    }
    /* `runningheads: true` (tornata 3): ogni capitolo "pieno" (non
     * copyright/dedica/epigrafe) ha una pagina nominata propria `ch<N>`:
     * a sinistra (verso) l'autore — o il titolo del libro se l'autore e'
     * vuoto — a destra (recto) il titolo del capitolo in testo puro.
     * Chrome 159 applica pagine nominate, `:left`/`:right` e le margin box
     * @top-center (verificato empiricamente), ma NON supporta la
     * soppressione sulla pagina di apertura del capitolo (`@page ch<N>:first`
     * e `:nth(1)` sono ignorate): la testatina compare anche in apertura.
     * Frontmatter e pagine bianche non hanno testatina. Assegnare la pagina
     * nominata non cambia la paginazione: i capitoli iniziano gia' su una
     * nuova pagina (`break-before: always`). Con `frontmatternumbers: roman`
     * la stessa regola @page ch<N> porta anche il numero in basso: contatore
     * `bodypage` per i capitoli di corpo, romano per quelli di frontmatter. */
    if (bk->runningheads) {
        const char *head_author = bk->author;
        int author_blank = 1;
        if (head_author)
            for (const char *p = head_author; *p; p++)
                if (*p != ' ' && *p != '\t') { author_blank = 0; break; }
        if (author_blank) head_author = bk->title ? bk->title : "";
        fprintf(f, "@page frontmatter { @top-center { content: none; } }\n"
                   "@page blankpage { @top-center { content: none; } }\n");
        for (size_t i = 0; i < bk->nch; i++) {
            if (type_is_print_frontmatter(bk->chs[i].type)) continue;
            fprintf(f, "@page ch%zu {", i + 1);
            if (bk->frontmatter_roman) {
                if (body_start_idx >= 0 && (int)i >= body_start_idx)
                    fprintf(f, " counter-increment: bodypage 1; @bottom-center { content: counter(bodypage); }");
                else
                    fprintf(f, " @bottom-center { content: counter(page, lower-roman); }");
            }
            fprintf(f, " }\n");
            fprintf(f, "@page ch%zu:left { @top-center { content: ", i + 1);
            fprint_css_string(f, head_author);
            fprintf(f, "; font-size: 9pt; color: #333; } }\n");
            char *plain = md_plain_dup(bk->chs[i].title);
            fprintf(f, "@page ch%zu:right { @top-center { content: ", i + 1);
            fprint_css_string(f, plain);
            fprintf(f, "; font-size: 9pt; color: #333; } }\n");
            free(plain);
        }
    }
    if (show_toc_numbers)
        fprintf(f, ".toc-p { display: table-cell; width: 3em; text-align: right; vertical-align: bottom; white-space: nowrap; font-variant-numeric: lining-nums; }\n");
    if (emit_probe_markers)
        fprintf(f, ".pgmark { color: #ffffff; font-size: .5pt; position: absolute; }\n");
    char fnd_css[PATH_MAX];
    snprintf(fnd_css, sizeof fnd_css, "%s/fonts", outdir);
    emit_font_faces(f, fnd_css);
    emit_preset_style(f, bk->style);
    emit_custom_style(f, bk->vdir);
    if (bk->font && *bk->font) {
        fprintf(f, "body, .chapter, .chapter p, p, blockquote, li { font-family: %s !important; }\n", ffFamily);
    }
    fprintf(f, "</style>\n</head>\n<body>\n");
    /* Con i numeri romani la pagina del titolo conta ma non mostra il numero:
     * pagina nominata dedicata senza numero (solo in modalita' roman). */
    if (bk->frontmatter_roman)
        fprintf(f, "<div class=\"titlepage\" style=\"page: titlenone\"><h1>");
    else
        fprintf(f, "<div class=\"titlepage\"><h1>");
    fprint_esc(f, bk->title ? bk->title : "Senza titolo");
    fprintf(f, "</h1><p style=\"text-align:center;text-indent:0\">");
    fprint_esc(f, bk->author ? bk->author : "");
    fprintf(f, "</p></div>\n");
    const LocalizedBookStrings *loc = localized_strings_for(bk->language);
    int has_copyright = 0;
    for (size_t i = 0; i < bk->nch; i++) {
        if (type_is_copyright(bk->chs[i].type)) {
            has_copyright = 1;
            break;
        }
    }
    /* Ordine delle pagine iniziali: titolo, copyright (capitolo iniziale
     * oppure segnaposto), dedica, epigrafe, indice, resto. La sequenza
     * contigua iniziale di copyright/colophon, dedication, epigraph viene
     * emessa prima dell'indice, con i copyright per primi; un capitolo di
     * quel tipo più avanti resta dov'è. Gli id ch%zu non cambiano: e' solo
     * l'ordine di emissione a cambiare. */
    size_t lead_front = 0;
    while (lead_front < bk->nch && type_is_print_frontmatter(bk->chs[lead_front].type)) lead_front++;
    size_t *print_order = malloc((bk->nch ? bk->nch : 1) * sizeof *print_order);
    size_t norder = 0;
    for (size_t i = 0; i < lead_front; i++)
        if (type_is_copyright(bk->chs[i].type)) print_order[norder++] = i;
    for (size_t i = 0; i < lead_front; i++)
        if (!type_is_copyright(bk->chs[i].type)) print_order[norder++] = i;
    for (size_t i = lead_front; i < bk->nch; i++) print_order[norder++] = i;
    /* chapterstart: right — pagine bianche esplicite. La mappa di sonda
     * (have_map) riporta le pagine fisiche senza bianche: scorrendo i
     * capitoli principali nell'ordine di emissione, se la pagina prevista
     * (sonda + bianche gia' inserite) e' pari ne inserisco una prima del
     * capitolo. blank_offset[i] dice di quanto si sposta il capitolo i
     * nella stampa finale (e quindi come correggere i numeri dell'indice).
     * Con un motore che supporta davvero `break-before: right` la sonda ha
     * gia' le pagine dispari: nessun inserimento. Senza mappa (CLI senza
     * sonda) resta solo il CSS qui sopra. */
    int *blank_offset = calloc(bk->nch ? bk->nch : 1, sizeof *blank_offset);
    int *need_blank = calloc(bk->nch ? bk->nch : 1, sizeof *need_blank);
    if (bk->chapterstart_right && have_map) {
        int offset = 0;
        for (size_t pos = 0; pos < norder; pos++) {
            size_t i = print_order[pos];
            if (!type_is_print_frontmatter(bk->chs[i].type)) {
                char key[64];
                snprintf(key, sizeof key, "ch%zu", i + 1);
                int pg = 0;
                if (pgmap_get(pm, npm, key, &pg) && pg > 0 && (pg + offset) % 2 == 0) {
                    need_blank[i] = 1;
                    offset++;
                }
            }
            blank_offset[i] = offset;
        }
    }
    /* Numeri stampati con `frontmatternumbers: roman`: la mappa resta fisica,
     * il numero di corpo conta le pagine (bianche comprese) dal primo capitolo
     * di corpo. Le voci di frontmatter prendono il romano della pagina fisica.
     * Con `chapterstart: right` il primo capitolo di corpo cade su pagina
     * fisica dispari, quindi parita' fisica e del numero stampato coincidono. */
    size_t body_pos = norder;
    int body_final_physical = 0;
    for (size_t pos = 0; pos < norder; pos++)
        if ((int)print_order[pos] == body_start_idx) body_pos = pos;
    if (have_map && body_start_idx >= 0) {
        char key[64];
        int pg0 = 0;
        snprintf(key, sizeof key, "ch%d", body_start_idx + 1);
        if (pgmap_get(pm, npm, key, &pg0) && pg0 > 0)
            body_final_physical = pg0 + blank_offset[body_start_idx];
    }
    if (!has_copyright) {
        fprintf(stderr, "avviso: la pagina di copyright e' un segnaposto da completare prima della stampa (nessun capitolo copyright/colophon)\n");
        fprintf(f, "<div class=\"copyright\"><p class=\"noindent\">");
        fprint_esc(f, bk->title ? bk->title : "");
        fprintf(f, " — Copyright &copy; ");
        fprint_esc(f, bk->author ? bk->author : "");
        fprintf(f, ". %s<br>%s</p></div>\n", loc->rights, loc->placeholder);
    }
    for (size_t pos = 0; pos <= bk->nch; pos++) {
    if (pos == lead_front) {
    fprintf(f, "<div class=\"toc\"><h2>%s</h2>\n", loc->toc_title);
    if (show_toc_numbers) {
        /* righe table-cell: larghezza fissa => aggiungere i numeri non cambia
         * la paginazione (tecnica tocBase.css di Vellum) */
        fprintf(f, "<div class=\"toc-list\">\n");
        for (size_t k = 0; k < ntoc; k++) {
            char key[64];
            toc_anchor_key(key, sizeof key, &tocv[k]);
            int pg = 0;
            int known = have_map && pgmap_get(pm, npm, key, &pg);
            fprintf(f, "<div class=\"toc-item lv%d\">\n"
                       "<div class=\"toc-t\"><a href=\"#%s\">", tocv[k].level, key);
            fprint_md_toc(f, tocv[k].title);
            fprintf(f, "</a></div>\n"
                       "<div class=\"toc-p\">");
            if (known) {
                int fin = pg + blank_offset[tocv[k].ch];
                if (bk->frontmatter_roman && body_start_idx >= 0 && tocv[k].ch >= body_start_idx) {
                    int base = body_final_physical > 0 ? body_final_physical - 1 : 0;
                    fprintf(f, "%d", fin - base);
                } else if (bk->frontmatter_roman) {
                    fprint_roman(f, fin);
                } else {
                    fprintf(f, "%d", fin);
                }
            }
            fprintf(f, "</div>\n</div>\n");
        }
        fprintf(f, "</div>\n");
    } else {
        fprintf(f, "<ol>\n");
        for (size_t k = 0; k < ntoc; k++) {
            char key[64];
            toc_anchor_key(key, sizeof key, &tocv[k]);
            if (tocv[k].level == 0) {
                fprintf(f, "<li><a href=\"#%s\">", key);
                fprint_md_toc(f, tocv[k].title);
                fprintf(f, "</a>\n");
                int has_subs = 0;
                for (size_t m = k + 1; m < ntoc && tocv[m].level == 1 && tocv[m].ch == tocv[k].ch; m++) {
                    if (!has_subs) { fprintf(f, "<ul>\n"); has_subs = 1; }
                    char skey[64];
                    toc_anchor_key(skey, sizeof skey, &tocv[m]);
                    fprintf(f, "<li><a href=\"#%s\">", skey);
                    fprint_md_toc(f, tocv[m].title);
                    fprintf(f, "</a></li>\n");
                }
                if (has_subs) fprintf(f, "</ul>\n");
                fprintf(f, "</li>\n");
            }
        }
        fprintf(f, "</ol>\n");
    }
    fprintf(f, "</div>\n");
    } /* fine blocco indice: emesso dopo il frontmatter iniziale */
    if (pos < bk->nch) {
        size_t i = print_order[pos];
        if (need_blank[i])
            fprintf(f, "<div class=\"blank-page\"%s></div>\n",
                    bk->frontmatter_roman && pos > body_pos ? " style=\"page: bodyblank\"" : "");
        int is_ded = bk->chs[i].type && !strcmp(bk->chs[i].type, "dedication");
        int is_epi = bk->chs[i].type && !strcmp(bk->chs[i].type, "epigraph");
        int is_auth = bk->chs[i].type && !strcmp(bk->chs[i].type, "about-author");
        int is_ack = bk->chs[i].type && !strcmp(bk->chs[i].type, "acknowledgments");
        int is_copy = type_is_copyright(bk->chs[i].type);
        const char *cls = "chapter";
        if (is_copy) cls = "copyright custom-copyright";
        else if (is_ded) cls = "dedication";
        else if (is_epi) cls = "epigraph";
        else if (is_auth) cls = "chapter about-author";
        else if (is_ack) cls = "chapter acknowledgments";

        /* Pagina nominata del capitolo: solo con le nuove opzioni attive
         * (a opzioni disattivate l'HTML resta identico a prima). Le
         * testatine danno a ogni capitolo pieno la sua pagina `ch<N>`;
         * i numeri romani danno `bodymatter` al corpo e `frontmatter` a
         * cio' che lo precede (le classi di dedica/epigrafe/copyright
         * impostano comunque gia' `frontmatter` via CSS). */
        {
            char page_buf[32];
            const char *page_name = NULL;
            if (bk->runningheads && !type_is_print_frontmatter(bk->chs[i].type)) {
                snprintf(page_buf, sizeof page_buf, "ch%zu", i + 1);
                page_name = page_buf;
            } else if (bk->frontmatter_roman) {
                page_name = (body_start_idx >= 0 && (int)i >= body_start_idx) ? "bodymatter" : "frontmatter";
            }
            if (page_name)
                fprintf(f, "<div class=\"%s\" id=\"ch%zu\" style=\"page: %s\">", cls, i + 1, page_name);
            else
                fprintf(f, "<div class=\"%s\" id=\"ch%zu\">", cls, i + 1);
        }
        if (!is_ded && !is_epi && !is_copy) {
            fprintf(f, "<h2>");
            fprint_md_inline(f, bk->chs[i].title);
            fprintf(f, "</h2>\n");
            /* marcatore nascosto (bianco su bianco, .5pt) per l'estrazione
             * pagina→voce TOC nella passata di esplorazione; viene rimosso
             * nella passata finale quando la mappa è nota */
            if (emit_probe_markers)
                fprintf(f, "<span class=\"pgmark\">PCMAP-ch%zu-</span>\n", i + 1);
        }
        int first = 1, subn = 0;
        ListState ls = {0};
        int in_bq = 0;
        for (size_t j = 0; j < bk->chs[i].nseg; j++) {
            Seg *s = &bk->chs[i].segs[j];
            if (s->type != SEG_UL_ITEM && s->type != SEG_OL_ITEM) { list_close_all(f, &ls); }
            if (s->type != SEG_BLOCKQUOTE && in_bq) { fprintf(f, "</blockquote>\n"); in_bq = 0; }

            if (s->type == SEG_SUBHEAD) {
                subn++;
                fprintf(f, "<h3 id=\"ch%zu-s%d\">", i + 1, subn);
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h3>\n");
                if (emit_probe_markers && !is_copy && !is_ded && !is_epi)
                    fprintf(f, "<span class=\"pgmark\">PCMAP-ch%zu-s%d-</span>\n", i + 1, subn);
                first = 1;
            } else if (s->type == SEG_H3) {
                fprintf(f, "<h4>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h4>\n");
                first = 1;
            } else if (s->type == SEG_H4) {
                fprintf(f, "<h5>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</h5>\n");
                first = 1;
            } else if (s->type == SEG_BLOCKQUOTE) {
                if (!in_bq) {
                    fprintf(f, "<blockquote>\n");
                    in_bq = 1;
                }
                fprintf(f, "<p>");
                fprint_md_inline(f, s->text ? s->text : "");
                fprintf(f, "</p>\n");
                first = 0;
            } else if (s->type == SEG_UL_ITEM) {
                list_handle_item(f, &ls, SEG_UL_ITEM, s->level, s->num, s->text);
                first = 0;
            } else if (s->type == SEG_OL_ITEM) {
                list_handle_item(f, &ls, SEG_OL_ITEM, s->level, s->num, s->text);
                first = 0;
            } else if (s->type == SEG_CODE_BLOCK) {
                fprintf(f, "<pre><code>");
                fprint_esc(f, s->text ? s->text : "");
                fprintf(f, "</code></pre>\n");
                first = 0;
            } else if (s->type == SEG_SCENE_BREAK) {
                fprintf(f, "<hr class=\"sb\"/>\n");
                first = 1;
            } else if (s->type == SEG_TABLE) {
                fprint_table_html(f, s->text);
                first = 0;
            } else if (s->type == SEG_IMAGE) {
                if (s->text) {
                    fprintf(f, "<figure><img src=\"images/");
                    fprint_url_path(f, s->text);
                    fprintf(f, "\" alt=\"");
                    fprint_esc(f, s->caption ? s->caption : "");
                    fprintf(f, "\">");
                    if (s->caption && s->caption[0]) {
                        fprintf(f, "<figcaption>");
                        fprint_md_inline(f, s->caption);
                        fprintf(f, "</figcaption>");
                    }
                    fprintf(f, "</figure>\n");
                }
                first = 0;
            } else if (s->text) {
                const char *pp = s->text;
                int fp = first;
                while (*pp) {
                    while (*pp == '\n' || *pp == '\r') pp++;
                    if (!*pp) break;
                    const char *e = strchr(pp, '\n');
                    size_t L = e ? (size_t)(e - pp) : strlen(pp);
                    while (L && (pp[L-1] == '\r' || pp[L-1] == ' ' || pp[L-1] == '\t')) L--;
                    if (L) {
                        char *t2 = malloc(L + 1);
                        memcpy(t2, pp, L); t2[L] = 0;
                        if (is_scene_break(t2)) {
                            fprintf(f, "<hr class=\"sb\"/>\n");
                            fp = 1;
                        } else if (is_ded || is_epi || is_copy) {
                            fprintf(f, "<p class=\"noindent\">");
                            fprint_md_inline(f, t2);
                            fprintf(f, "</p>\n");
                        } else if (fp) {
                            fprintf(f, "<p class=\"noindent first-para\">");
                            if (bk->opening && !strcmp(bk->opening, "smallcaps")) {
                                fprint_esc_with_first_phrase(f, t2);
                            } else if (bk->opening && !strcmp(bk->opening, "none")) {
                                fprint_md_inline(f, t2);
                            } else {
                                fprint_esc_with_dropcap(f, t2);
                            }
                            fprintf(f, "</p>\n");
                            fp = 0;
                        } else {
                            fprintf(f, "<p>");
                            fprint_md_inline(f, t2);
                            fprintf(f, "</p>\n");
                        }
                        free(t2);
                    }
                    pp = e ? e + 1 : pp + L;
                }
                first = 0;
            }
        }
        list_close_all(f, &ls);
        if (in_bq) fprintf(f, "</blockquote>\n");
        fprintf(f, "</div>\n");
    } /* if (pos < bk->nch): corpo del capitolo i */
    } /* for pos: indice inserito in posizione lead_front */
    free(print_order); free(blank_offset); free(need_blank);
    fprintf(f, "</body>\n</html>\n");
    fclose(f);
    printf("HTML di stampa in %s/print.html (trim %.3fx%.3f in%s, %zu cap., gutter %.3f in per ~%d pag.)\n",
           outdir, tw, th, bleed ? " +bleed" : "", bk->nch, gutter, pages);

    if (!want_pdf) {
        printf("Per il PDF: apri print.html in Safari/Chrome -> Stampa -> Salva come PDF\n"
               "con formato pagina personalizzato %.3f x %.3f in.\n", pw, ph);
        return 0;
    }
    char pdf[PATH_MAX];
    snprintf(pdf, sizeof pdf, "%s/book.pdf", outdir);
    char *qh = sh_quote(hp), *qp = sh_quote(pdf);
    char cmd[PATH_MAX * 3];
    const char *how = NULL;
    const char *chrom_env = getenv("CHROMIUM_BIN");
    if (chrom_env && chrom_env[0] && access(chrom_env, X_OK) == 0) {
        snprintf(cmd, sizeof cmd, "\"%s\" --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1", chrom_env, qp, qh);
        how = chrom_env;
    } else
#ifdef __APPLE__
    if (access("/Applications/Brave Browser.app/Contents/MacOS/Brave Browser", X_OK) == 0) {
        snprintf(cmd, sizeof cmd, "\"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser\" --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh);
        how = "Brave Browser";
    } else if (access("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", X_OK) == 0) {
        snprintf(cmd, sizeof cmd, "\"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome\" --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh);
        how = "Google Chrome";
    } else if (access("/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge", X_OK) == 0) {
        snprintf(cmd, sizeof cmd, "\"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge\" --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh);
        how = "Microsoft Edge";
    } else
#endif
    if (system("which brave-browser >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "brave-browser --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1 || brave-browser --headless --no-sandbox --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh, qp, qh);
        how = "brave-browser";
    } else if (system("which google-chrome >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "google-chrome --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1 || google-chrome --headless --no-sandbox --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh, qp, qh);
        how = "google-chrome";
    } else if (system("which google-chrome-stable >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "google-chrome-stable --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1 || google-chrome-stable --headless --no-sandbox --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh, qp, qh);
        how = "google-chrome-stable";
    } else if (system("which chromium >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "chromium --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1 || chromium --headless --no-sandbox --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh, qp, qh);
        how = "chromium";
    } else if (system("which chromium-browser >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "chromium-browser --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1 || chromium-browser --headless --no-sandbox --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh, qp, qh);
        how = "chromium-browser";
    } else if (system("which msedge >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "msedge --headless=new --no-sandbox --disable-gpu --no-pdf-header-footer --run-all-compositor-stages-before-draw --virtual-time-budget=5000 --print-to-pdf=%s %s >/dev/null 2>&1 || msedge --headless --no-sandbox --print-to-pdf=%s %s >/dev/null 2>&1", qp, qh, qp, qh);
        how = "msedge";
    } else if (system("python3 -c 'import weasyprint' >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "python3 -m weasyprint %s %s", qh, qp);
        how = "weasyprint";
    } else if (system("which wkhtmltopdf >/dev/null 2>&1") == 0) {
        snprintf(cmd, sizeof cmd, "wkhtmltopdf --enable-local-file-access --page-width %.3fin --page-height %.3fin -T 0 -B 0 -L 0 -R 0 %s %s >/dev/null 2>&1",
                 pw, ph, qh, qp);
        how = "wkhtmltopdf";
    } else {
        free(qh); free(qp);
        fprintf(stderr, "nessun motore PDF installato (chromium/chrome/brave/edge/weasyprint/wkhtmltopdf).\n"
                        "Apri print.html nel browser e usa Stampa -> Salva come PDF.\n");
        return 1;
    }
    free(qh); free(qp);
    int rc = run_cmd_status(cmd);
    struct stat st;
    if (rc == 0 && stat(pdf, &st) == 0 && st.st_size > 0) {
        printf("PDF generato con %s: %s\n", how, pdf);
        int real_pages = count_pdf_pages(pdf);
        if (real_pages > 0 && kdp_gutter(real_pages) != gutter) {
            if (have_map)
                fprintf(stderr, "avviso: ricalcolo del gutter KDP con una mappa dei numeri di pagina fornita "
                                "(--toc-pagemap): la mappa e' stata misurata con il gutter precedente, quindi "
                                "numeri di pagina e pagine bianche (chapterstart: right) possono non essere piu' validi\n");
            if (gutter_recalcs > 0) {
                printf("Ricalcolo gutter KDP sulle pagine effettive (%d pag., gutter %.3f in anziche' %.3f in)...\n",
                       real_pages, kdp_gutter(real_pages), gutter);
                free(pm); free(tocv);
                return export_print_book(bk, imgd, outdir, tw, th, real_pages, bleed, want_pdf,
                                         pagemap_path, no_toc_numbers, toc_probe, gutter_recalcs - 1);
            }
            /* budget esaurito: la banda oscilla fra due soglie KDP, mi fermo */
            fprintf(stderr, "avviso: il gutter KDP non converge dopo il numero massimo di ricalcoli "
                            "(%d pagine, gutter %.3f in); riesegui con --pages aggiornato\n",
                    real_pages, gutter);
        }
        if (kdp_page_limit_exceeded(real_pages))
            fprintf(stderr, "avviso: il PDF finale ha %d pagine, oltre il limite di 828 pagine "
                            "per i tascabili su Amazon KDP: KDP non accetta tascabili oltre 828 pagine\n",
                    real_pages);
    } else {
        fprintf(stderr, "errore: il motore %s ha fallito la generazione del PDF (rc=%d)\n", how, rc);
        rc = 1;
    }
    free(pm); free(tocv);
    return rc;
}

/* interruzione di scena: riga fatta solo di *, -, _ e spazi (***, * * *, ---, ___) */
static int is_scene_break(const char *s) {
    if (!s) return 0;
    int stars = 0, dashes = 0, unders = 0;
    for (const char *p = s; *p; p++) {
        if (*p == '*') stars++;
        else if (*p == '-') dashes++;
        else if (*p == '_') unders++;
        else if (*p == ' ' || *p == '\t') continue;
        else return 0;
    }
    if (stars >= 3 && dashes == 0 && unders == 0) return 1;
    if (dashes >= 3 && stars == 0 && unders == 0) return 1;
    if (unders >= 3 && stars == 0 && dashes == 0) return 1;
    return 0;
}

static int export_print(const char *archive_path, const char *outdir,
                        double tw, double th, int pages, int bleed, int want_pdf,
                        int no_toc_numbers, int toc_probe) {
    char *tmp = mk_tmpdir();
    Book bk;
    int rc = load_book(archive_path, tmp, &bk);
    if (rc == 0) {
        char imgd[PATH_MAX];
        snprintf(imgd, sizeof imgd, "%s/images", outdir);
        copy_images(tmp, imgd);
        resolve_archive_images(&bk, imgd);
        rc = export_print_book(&bk, imgd, outdir, tw, th, pages, bleed, want_pdf, NULL, no_toc_numbers, toc_probe, 3);
    }
    rm_rf_path(tmp);
    free(tmp);
    return rc;
}

/* ================= vault Markdown (compatibile Obsidian) ================= */
/* slug per nomi file: minuscolo, accenti piegati, resto -> '-' */
static void slugify(const char *in, char *out, size_t cap) {
    size_t o = 0;
    /* piega UTF-8 comuni (italiano/francese/tedesco/spagnolo) */
    for (const unsigned char *p = (const unsigned char *)in; *p && o + 2 < cap; ) {
        unsigned char c = *p;
        if (c < 0x80) {
            if (isalnum(c)) out[o++] = (char)tolower(c);
            else if (o && out[o-1] != '-') out[o++] = '-';
            p++;
        } else if (c == 0xC3 && p[1]) {
            unsigned char d = p[1];
            char m = 0;
            if (strchr("\xE0\xE1\xE2\xE4\xE3\xE5\xAA", (char)d)) m = 'a';
            else if (strchr("\xE8\xE9\xEA\xEB", (char)d)) m = 'e';
            else if (strchr("\xEC\xED\xEE\xEF", (char)d)) m = 'e' - 'e' + 'i';
            else if (strchr("\xF2\xF3\xF4\xF6\xF5\xB2", (char)d)) m = 'o';
            else if (strchr("\xF9\xFA\xFB\xFC", (char)d)) m = 'u';
            else if (d == 0xA7) m = 'c';
            else if (d == 0xB1) m = 'n';
            if (m) out[o++] = m;
            else if (o && out[o-1] != '-') out[o++] = '-';
            p += 2;
        } else if (c == 0xE2 && p[1] == 0x80 && p[2]) {
            /* punteggiatura 2000-206F -> '-' (una sola) */
            if (o && out[o-1] != '-') out[o++] = '-';
            p += 3;
        } else {
            if (o && out[o-1] != '-') out[o++] = '-';
            p++;
            while ((*p & 0xC0) == 0x80) p++;
        }
    }
    while (o && out[o-1] == '-') o--;
    out[o] = 0;
    if (!o) snprintf(out, cap, "capitolo");
}
static void trim_inplace(char *s) {
    while (*s == ' ' || *s == '\t' || *s == '\r' || *s == '\n') memmove(s, s + 1, strlen(s));
    size_t L = strlen(s);
    while (L && (s[L-1] == ' ' || s[L-1] == '\t' || s[L-1] == '\r' || s[L-1] == '\n')) s[--L] = 0;
}
static void clean_yaml_val(char *s) {
    trim_inplace(s);
    size_t L = strlen(s);
    if (!L) return;

    if (s[0] == '"' || s[0] == '\'') {
        const char quote = s[0];
        char *end_q = NULL;
        for (char *p = s + 1; *p; p++) {
            if (*p == '\\' && quote == '"' && *(p + 1)) {
                p++;
            } else if (*p == quote) {
                if (quote == '\'' && *(p + 1) == '\'') {
                    p++;
                } else {
                    end_q = p;
                    break;
                }
            }
        }
        if (end_q) {
            *end_q = 0;
            memmove(s, s + 1, (size_t)(end_q - s));
            char *read = s, *write = s;
            while (*read) {
                if (quote == '\'' && read[0] == '\'' && read[1] == '\'') {
                    *write++ = '\''; read += 2;
                } else if (quote == '"' && read[0] == '\\' && read[1]) {
                    read++;
                    if (*read == 'n') { *write++ = '\n'; read++; }
                    else if (*read == 'r') { *write++ = '\r'; read++; }
                    else if (*read == 't') { *write++ = '\t'; read++; }
                    else if (*read == 'u' && isxdigit((unsigned char)read[1]) && isxdigit((unsigned char)read[2]) &&
                             isxdigit((unsigned char)read[3]) && isxdigit((unsigned char)read[4])) {
                        char hbuf[5] = { read[1], read[2], read[3], read[4], 0 };
                        unsigned int cp = (unsigned int)strtoul(hbuf, NULL, 16);
                        read += 5;
                        if (cp <= 0x7F) {
                            *write++ = (char)cp;
                        } else if (cp <= 0x7FF) {
                            *write++ = (char)(0xC0 | ((cp >> 6) & 0x1F));
                            *write++ = (char)(0x80 | (cp & 0x3F));
                        } else {
                            *write++ = (char)(0xE0 | ((cp >> 12) & 0x0F));
                            *write++ = (char)(0x80 | ((cp >> 6) & 0x3F));
                            *write++ = (char)(0x80 | (cp & 0x3F));
                        }
                    } else if (*read == 'x' && isxdigit((unsigned char)read[1]) && isxdigit((unsigned char)read[2])) {
                        char hbuf[3] = { read[1], read[2], 0 };
                        unsigned int cp = (unsigned int)strtoul(hbuf, NULL, 16);
                        read += 3;
                        *write++ = (char)cp;
                    } else {
                        *write++ = *read++;
                    }
                } else {
                    *write++ = *read++;
                }
            }
            *write = 0;
            return;
        }
    }

    char *c = strstr(s, " #");
    if (c) {
        *c = 0;
        trim_inplace(s);
    }
}

static int yaml_needs_quotes(const char *s) {
    if (!s || !*s) return 1;
    if (isspace((unsigned char)s[0]) || isspace((unsigned char)s[strlen(s) - 1])) return 1;
    char first = s[0];
    if (first == '-' || first == '?' || first == ':' || first == ',' ||
        first == '[' || first == ']' || first == '{' || first == '}' ||
        first == '#' || first == '&' || first == '*' || first == '!' ||
        first == '|' || first == '>' || first == '\'' || first == '"' ||
        first == '%' || first == '@' || first == '`') return 1;
    if (!strcasecmp(s, "true") || !strcasecmp(s, "false") ||
        !strcasecmp(s, "yes") || !strcasecmp(s, "no") ||
        !strcasecmp(s, "null") || !strcmp(s, "~")) return 1;
    for (const char *p = s; *p; p++) {
        if (*p == '\n' || *p == '\r' || *p == '\t' || *p == '"' || *p == '\\') return 1;
        if (*p == '#' && (p > s && isspace((unsigned char)*(p - 1)))) return 1;
        if (*p == ':' && (*(p + 1) == ' ' || *(p + 1) == '\t' || *(p + 1) == '\0')) return 1;
    }
    return 0;
}

static void fprint_yaml_scalar(FILE *f, const char *s) {
    if (!s) s = "";
    if (!yaml_needs_quotes(s)) {
        fputs(s, f);
        return;
    }
    fputc('"', f);
    for (const char *p = s; *p; p++) {
        switch (*p) {
            case '"': fputs("\\\"", f); break;
            case '\\': fputs("\\\\", f); break;
            case '\n': fputs("\\n", f); break;
            case '\r': fputs("\\r", f); break;
            case '\t': fputs("\\t", f); break;
            default: fputc(*p, f); break;
        }
    }
    fputc('"', f);
}

/* Rappresentazione YAML di uno scalare in un buffer (stessa policy di
 * fprint_yaml_scalar), usata per scrivere l'uuid senza trasformare un legacy
 * letterale come "null" in un valore nullo. */
static void yaml_scalar_to_buf(const char *s, char *out, size_t cap) {
    if (!s) s = "";
    if (!cap) return;
    if (!yaml_needs_quotes(s)) {
        snprintf(out, cap, "%s", s);
        return;
    }
    size_t o = 0;
    if (cap < 3) { out[0] = 0; return; }
    out[o++] = '"';
    for (const char *p = s; *p && o + 7 < cap; p++) {
        switch (*p) {
            case '"': out[o++] = '\\'; out[o++] = '"'; break;
            case '\\': out[o++] = '\\'; out[o++] = '\\'; break;
            case '\n': out[o++] = '\\'; out[o++] = 'n'; break;
            case '\r': out[o++] = '\\'; out[o++] = 'r'; break;
            case '\t': out[o++] = '\\'; out[o++] = 't'; break;
            default: out[o++] = *p; break;
        }
    }
    out[o++] = '"';
    out[o] = 0;
}

/* Vero se la riga verrebbe reinterpretata come struttura dal loader di
 * load_vault (headings, immagini, citazioni, liste, codice, tabelle). */
static int md_line_needs_escape(const char *line) {
    if (!line) return 0;
    /* blocchi di codice: qualsiasi riga che apre un fence */
    if (!strncmp(line, "```", 3)) return 1;
    /* titoli (# .. ####) solo con lo spazio: "#hashtag" resta testo */
    if (!strncmp(line, "# ", 2) || !strncmp(line, "## ", 3) ||
        !strncmp(line, "### ", 4) || !strncmp(line, "#### ", 5)) return 1;
    if (!strncmp(line, "![", 2)) return 1;
    /* il loader tratta '>' in testa come blockquote, con o senza spazio */
    if (line[0] == '>') return 1;
    /* liste non ordinate (con spazio: "*corsivo*" resta corsivo) */
    if (line[0] == '-' && line[1] == ' ') return 1;
    if (line[0] == '*' && line[1] == ' ') return 1;
    if (line[0] == '+' && line[1] == ' ') return 1;
    /* tabelle */
    if (line[0] == '|') return 1;
    /* voci numerate: cifre seguite da '.' o ')' e poi uno spazio */
    {
        const char *p = line;
        while (*p >= '0' && *p <= '9') p++;
        if (p > line && (*p == '.' || *p == ')') && p[1] == ' ') return 1;
    }
    return 0;
}

/* ---- scrittura vault ---- */
static void fprint_md_image_caption(FILE *f, const char *caption) {
    if (!caption) return;
    for (const char *p = caption; *p; p++) {
        if (*p == '\\' || *p == '[' || *p == ']') fputc('\\', f);
        fputc(*p, f);
    }
}

static int export_md(const char *archive_path, const char *vdir) {
    char *tmp = mk_tmpdir();
    Book bk;
    int rc = load_book(archive_path, tmp, &bk);
    if (rc == 0) {
    mkdir_p(vdir);
    char imgd[PATH_MAX];
    snprintf(imgd, sizeof imgd, "%s/images", vdir);
    copy_images(tmp, imgd);
    resolve_archive_images(&bk, imgd);
    /* nome file immagine per imageKey */
    char yml[PATH_MAX];
    snprintf(yml, sizeof yml, "%s/book.yaml", vdir);
    FILE *y = fopen(yml, "w");
    if (!y) die("fopen book.yaml");
    fprintf(y, "# PubCraft vault - apri questa cartella con Obsidian (Open folder as vault)\n");
    fprintf(y, "title: ");
    fprint_yaml_scalar(y, bk.title ? bk.title : "");
    fprintf(y, "\nauthor: ");
    fprint_yaml_scalar(y, bk.author ? bk.author : "");
    fprintf(y, "\nlanguage: it\n");
    if (bk.bookuuid) {
        fprintf(y, "uuid: ");
        fprint_yaml_scalar(y, bk.bookuuid);
        fprintf(y, "\n");
    }
    fprintf(y, "chapters:\n");
    for (size_t i = 0; i < bk.nch; i++) {
        char slug[128];
        slugify(bk.chs[i].title ? bk.chs[i].title : "capitolo", slug, sizeof slug);
        char fn[160];
        snprintf(fn, sizeof fn, "%02zu-%s.md", i + 1, slug);
        fprintf(y, "- file: ");
        fprint_yaml_scalar(y, fn);
        fprintf(y, "\n");
        fprintf(y, "  id: %s\n", bk.chs[i].id ? bk.chs[i].id : "");
        fprintf(y, "  title: ");
        fprint_yaml_scalar(y, bk.chs[i].title ? bk.chs[i].title : "");
        fprintf(y, "\n");
        char mp[PATH_MAX];
        snprintf(mp, sizeof mp, "%s/%s", vdir, fn);
        FILE *f = fopen(mp, "w");
        if (!f) die("fopen md");
        fprintf(f, "---\n");
        if (bk.chs[i].id) fprintf(f, "id: %s\n", bk.chs[i].id);
        if (bk.chs[i].title) { fprintf(f, "title: "); fprint_yaml_scalar(f, bk.chs[i].title); fprintf(f, "\n"); }
        fprintf(f, "---\n\n");
        for (size_t j = 0; j < bk.chs[i].nseg; j++) {
            Seg *s = &bk.chs[i].segs[j];
            if (s->type == SEG_SUBHEAD) {
                fprintf(f, "## %s\n\n", s->text ? s->text : "");
            } else if (s->type == SEG_TABLE) {
                fprintf(f, "%s\n\n", s->text ? s->text : "");
            } else if (s->type == SEG_IMAGE) {
                if (s->text) {
                    fputs("![", f);
                    fprint_md_image_caption(f, s->caption ? s->caption : "");
                    fprintf(f, "](images/%s)\n\n", s->text);
                }
            } else if (s->text) {
                const char *pp = s->text;
                while (*pp) {
                    while (*pp == '\n' || *pp == '\r') pp++;
                    if (!*pp) break;
                    const char *e = strchr(pp, '\n');
                    size_t L = e ? (size_t)(e - pp) : strlen(pp);
                    while (L && (pp[L-1] == '\r' || pp[L-1] == ' ' || pp[L-1] == '\t')) L--;
                    if (L) {
                        if (md_line_needs_escape(pp)) fputc('\\', f);
                        fwrite(pp, 1, L, f);
                        fprintf(f, "\n\n");
                    }
                    pp = e ? e + 1 : pp + L;
                }
            }
        }
        fclose(f);
    }
    fclose(y);
    printf("Vault scritto in %s/ (%zu capitoli, book.yaml + markdown)\n", vdir, bk.nch);
    }
    rm_rf_path(tmp);
    free(tmp);
    return rc;
}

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
#include "chapter_unicode_letters.h"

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

static int cmd_info_vault(const char *vdir) {
    Book bk;
    if (load_vault(vdir, &bk) != 0) return 1;
    printf("titolo:     %s\n", bk.title ? bk.title : "");
    printf("autore:     %s\n", bk.author ? bk.author : "");
    printf("lingua:     %s\n", bk.language ? bk.language : "");
    if (bk.bookuuid) printf("uuid:       %s\n", bk.bookuuid);
    if (bk.style) printf("stile:      %s\n", bk.style);
    if (bk.opening) printf("apertura:   %s\n", bk.opening);
    if (bk.font) printf("font:       %s\n", bk.font);
    if (bk.scenebreak) printf("scenebreak: %s\n", bk.scenebreak);
    if (bk.cover) printf("cover:      %s\n", bk.cover);
    if (bk.trim) printf("trim:       %s\n", bk.trim);
    if (bk.pages > 0) printf("pages:      %d\n", bk.pages);
    if (bk.bleed) printf("bleed:      %s\n", bk.bleed ? "true" : "false");
    if (bk.chapterstart_right) printf("chapterstart: right\n");
    if (bk.runningheads) printf("runningheads: true\n");
    if (bk.frontmatter_roman) printf("frontmatternumbers: roman\n");
    printf("toc:        subheads=%s pagenumbers=%s\n",
           bk.toc_subheads ? "true" : "false",
           bk.toc_pagenumbers ? "true" : "false");
    printf("capitoli:   %zu\n", bk.nch);
    for (size_t i = 0; i < bk.nch; i++) {
        printf("  %zu. file=%s | id=%s | title=%s | type=%s\n",
               i + 1,
               bk.chs[i].file ? bk.chs[i].file : "",
               bk.chs[i].id ? bk.chs[i].id : "",
               bk.chs[i].title ? bk.chs[i].title : "",
               bk.chs[i].type ? bk.chs[i].type : "");
    }
    return 0;
}

static int cmd_init(const char *vdir, const char *title) {
    char tdir[PATH_MAX];
    snprintf(tdir, sizeof tdir, "%s", vdir);

    char yml[PATH_MAX];
    snprintf(yml, sizeof yml, "%s/book.yaml", tdir);
    if (access(yml, F_OK) == 0) {
        fprintf(stderr, "errore: %s esiste gia'\n", yml);
        return 1;
    }

    char ch1[PATH_MAX];
    snprintf(ch1, sizeof ch1, "%s/01-capitolo-1.md", tdir);
    if (access(ch1, F_OK) == 0) {
        fprintf(stderr, "errore: %s esiste gia'\n", ch1);
        return 1;
    }

    mkdir_p(tdir);

    char cov[PATH_MAX], img[PATH_MAX];
    snprintf(cov, sizeof cov, "%s/cover", tdir);
    snprintf(img, sizeof img, "%s/images", tdir);
    mkdir_p(cov);
    mkdir_p(img);

    const char *btitle = (title && title[0]) ? title : "Nuovo Libro";

    FILE *fy = fopen(yml, "w");
    if (!fy) { perror("fopen book.yaml"); return 1; }
    fprintf(fy, "# PubCraft vault\n"
                "title: ");
    fprint_yaml_scalar(fy, btitle);
    fprintf(fy, "\n"
                "author: Autore\n"
                "language: it\n"
                "style: classic\n"
                "opening: dropcap\n"
                "chapters:\n"
                "- file: 01-capitolo-1.md\n"
                "  title: Capitolo 1\n");
    fclose(fy);

    FILE *fc = fopen(ch1, "w");
    if (!fc) { perror("fopen 01-capitolo-1.md"); return 1; }
    fprintf(fc, "---\ntitle: Capitolo 1\n---\n\nInizia a scrivere qui il tuo libro...\n");
    fclose(fc);

    printf("Nuovo progetto PubCraft creato in %s/\n", tdir);
    return 0;
}

static void usage(const char *prog) {
    fprintf(stderr,
        "pubcraft %s - Markdown Book Formatter & Publisher (stampa KDP + EPUB)\n"
        "uso:\n"
        "  %s init <vaultdir> [titolo]                         (crea un nuovo progetto libro da zero)\n"
        "  %s build-print <vaultdir> <outdir> [opzioni stampa] (compila vault Markdown -> PDF KDP)\n"
        "  %s build <vaultdir> <out.epub> [--kindle]           (compila vault Markdown -> EPUB)\n"
        "  %s export-md <archivio> <vaultdir>                  (importa archivio -> vault Markdown)\n"
        "  %s info <archivio> | list | open                    (ispezione archivio)\n"
        "  %s export-html <archivio> <outdir>\n"
        "  %s export-epub <archivio> <out.epub> [--kindle]\n"
        "  %s export-print <archivio> <outdir> [opzioni stampa]\n"
        "opzioni stampa: [--trim 6x9] [--pages N] [--bleed|--no-bleed] [--pdf]\n"
        "                [--toc-pagemap mappa.json] (numeri di pagina dell'indice)\n"
        "                [--no-toc-pagenumbers] (indice senza numeri: nessuna sonda)\n"
        "                [--toc-probe] (sonda indice per la GUI: marcatori PCMAP)\n"
        "trim KDP: 5x8 5.25x8 5.5x8.5 6x9 7x10 8x10 8.5x8.5 8.5x11\n"
        "indice (book.yaml): toc:\n  subheads: true|false (default false)\n  pagenumbers: true|false (default true)\n",
        VERSION, prog, prog, prog, prog, prog, prog, prog, prog);
}

static int parse_print_opts(int argc, char **argv, int start,
                            double *tw, double *th, int *pages, int *bleed, int *want_pdf,
                            const char **pagemap_path, int *no_toc_numbers, int *toc_probe) {
    for (int i = start; i < argc; i++) {
        const char *val = NULL;
        char opt[32];
        const char *eq = strchr(argv[i], '=');
        if (eq && (size_t)(eq - argv[i]) < sizeof opt) {
            memcpy(opt, argv[i], (size_t)(eq - argv[i]));
            opt[eq - argv[i]] = 0;
            val = eq + 1;
        } else {
            snprintf(opt, sizeof opt, "%s", argv[i]);
            if ((strcmp(opt, "--trim") == 0 || strcmp(opt, "--pages") == 0 ||
                 strcmp(opt, "--toc-pagemap") == 0) && i + 1 < argc)
                val = argv[++i];
        }
        if (!strcmp(opt, "--trim")) {
            double w = 0, h = 0;
            if (val && sscanf(val, "%lfx%lf", &w, &h) == 2 && w > 0 && h > 0) {
                *tw = w; *th = h;
            } else { fprintf(stderr, "trim non valido (es. --trim 6x9)\n"); return -1; }
        } else if (!strcmp(opt, "--pages")) {
            *pages = val ? atoi(val) : 0;
            if (*pages < 24) *pages = 24;
        } else if (!strcmp(opt, "--bleed")) *bleed = 1;
        else if (!strcmp(opt, "--no-bleed")) *bleed = 0;
        else if (!strcmp(opt, "--pdf")) *want_pdf = 1;
        else if (!strcmp(opt, "--no-toc-pagenumbers")) {
            if (no_toc_numbers) *no_toc_numbers = 1;
        } else if (!strcmp(opt, "--toc-probe")) {
            if (toc_probe) *toc_probe = 1;
        }
        else if (!strcmp(opt, "--toc-pagemap")) {
            if (!val || !val[0]) { fprintf(stderr, "--toc-pagemap richiede un percorso file\n"); return -1; }
            if (pagemap_path) *pagemap_path = val;
        }
        else { fprintf(stderr, "opzione sconosciuta: %s\n", argv[i]); return -1; }
    }
    int known = 0;
    for (const struct Trim *t = TRIMS; t->name; t++)
        if (t->w == *tw && t->h == *th) known = 1;
    if (!known)
        fprintf(stderr, "avviso: %.2fx%.2f non e' un trim KDP standard, lo uso comunque\n", *tw, *th);
    return 0;
}

/* build da vault: carica Markdown, copia images/, esporta */
static int build_epub(const char *vdir, const char *outepub, int kindle) {
    Book bk;
    if (load_vault(vdir, &bk) != 0) return 1;
    if (ensure_book_uuid(vdir, &bk) != 0) return 1;
    char imgd[PATH_MAX];
    pc_tmp_dir(imgd, sizeof imgd, "pubcraft-vi");
    copy_vault_images(vdir, imgd);
    /* la cartella genitore dell'output deve esistere (zip non la crea) */
    char parent[PATH_MAX];
    snprintf(parent, sizeof parent, "%s", outepub);
    char *slash = strrchr(parent, '/');
    if (!slash) slash = strrchr(parent, '\\');
    if (slash) { *slash = 0; mkdir_p(parent); }
    int rc = export_epub_book(&bk, imgd, outepub, kindle);
    rm_rf_path(imgd);
    return rc;
}
static int build_print(const char *vdir, const char *outdir,
                       double tw, double th, int pages, int bleed, int want_pdf,
                       const char *pagemap_path, int no_toc_numbers, int toc_probe) {
    Book bk;
    if (load_vault(vdir, &bk) != 0) return 1;
    if (ensure_book_uuid(vdir, &bk) != 0) return 1;
    char imgd[PATH_MAX];
    snprintf(imgd, sizeof imgd, "%s/images", outdir);
    copy_vault_images(vdir, imgd);
    char fnd[PATH_MAX];
    snprintf(fnd, sizeof fnd, "%s/fonts", outdir);
    copy_fonts(vdir, fnd);
    return export_print_book(&bk, imgd, outdir, tw, th, pages, bleed, want_pdf,
                             pagemap_path, no_toc_numbers, toc_probe, 3);
}

int main(int argc, char **argv) {
    locate_executable();
    if (argc < 3) { usage(argv[0]); return 2; }
    /* Se l'argomento è un vault (book.yaml presente), i comandi da archivio compresso
     * danno un errore confuso ("unzip fallito"): indico subito il comando corretto. */
    {
        int wants_archive = !strcmp(argv[1], "list") ||
            !strcmp(argv[1], "open") || !strcmp(argv[1], "export-html") ||
            !strcmp(argv[1], "export-epub") || !strcmp(argv[1], "export-kindle") ||
            !strcmp(argv[1], "export-md");
        if (wants_archive) {
            char yml[PATH_MAX];
            snprintf(yml, sizeof yml, "%s/book.yaml", argv[2]);
            FILE *t = fopen(yml, "r");
            if (t) {
                fclose(t);
                fprintf(stderr, "errore: '%s' è un vault markdown (ha book.yaml), non un file compresso di progetto.\n"
                        "       Usa 'pubcraft build <vault> <out.epub>' o 'pubcraft build-print <vault> <dir>'.\n",
                        argv[2]);
                return 1;
            }
        }
    }
    if (!strcmp(argv[1], "init") && (argc == 3 || argc == 4))
        return cmd_init(argv[2], argc == 4 ? argv[3] : NULL);
    if (!strcmp(argv[1], "info") && argc == 3) {
        char yml[PATH_MAX];
        snprintf(yml, sizeof yml, "%s/book.yaml", argv[2]);
        FILE *t = fopen(yml, "r");
        if (t) {
            fclose(t);
            return cmd_info_vault(argv[2]);
        }
        return cmd_info(argv[2]);
    }
    if (!strcmp(argv[1], "list") && argc == 3) return cmd_list(argv[2]);
    if (!strcmp(argv[1], "open") && argc == 3) return cmd_open(argv[2]);
    if (!strcmp(argv[1], "export-html") && argc == 4) return export_html(argv[2], argv[3]);
    if (!strcmp(argv[1], "export-epub") && argc == 4) return export_epub_impl(argv[2], argv[3], 0);
    if (!strcmp(argv[1], "export-kindle") && argc == 4) return export_epub_impl(argv[2], argv[3], 1);
    if (!strcmp(argv[1], "export-print") && argc >= 4) {
        double tw = 6, th = 9;
        int pages = 200, bleed = 0, want_pdf = 0, no_toc_numbers = 0, toc_probe = 0;
        if (parse_print_opts(argc, argv, 4, &tw, &th, &pages, &bleed, &want_pdf, NULL,
                             &no_toc_numbers, &toc_probe) != 0) return 2;
        return export_print(argv[2], argv[3], tw, th, pages, bleed, want_pdf, no_toc_numbers, toc_probe);
    }
    if (!strcmp(argv[1], "export-md") && argc == 4) return export_md(argv[2], argv[3]);
    if (!strcmp(argv[1], "build") && argc >= 4) {
        int kindle = 0;
        for (int i = 4; i < argc; i++) {
            if (!strcmp(argv[i], "--kindle")) kindle = 1;
            else { fprintf(stderr, "opzione sconosciuta: %s\n", argv[i]); return 2; }
        }
        return build_epub(argv[2], argv[3], kindle);
    }
    if (!strcmp(argv[1], "build-print") && argc >= 4) {
        double tw = 6, th = 9;
        int pages = 200, bleed = 0, want_pdf = 0, no_toc_numbers = 0, toc_probe = 0;
        const char *pagemap_path = NULL;
        if (parse_print_opts(argc, argv, 4, &tw, &th, &pages, &bleed, &want_pdf, &pagemap_path,
                             &no_toc_numbers, &toc_probe) != 0) return 2;
        return build_print(argv[2], argv[3], tw, th, pages, bleed, want_pdf, pagemap_path,
                           no_toc_numbers, toc_probe);
    }
    usage(argv[0]);
    return 2;
}
