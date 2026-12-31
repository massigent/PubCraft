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

