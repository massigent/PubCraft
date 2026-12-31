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

