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

