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

