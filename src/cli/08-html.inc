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

