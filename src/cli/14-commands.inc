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
