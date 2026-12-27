/* Test interni della CLI: include pubcraft.c con main rinominato e verifica
 * funzioni che non sono esposte da nessun comando pubblico.
 *
 * Contiene anche la verifica della politica degli indici (TOC_POLICY). La
 * matrice è verificata end-to-end su stampa ed EPUB dal test Go
 * TestTocPolicyMatrix; per il formato HTML la copertura end-to-end è parziale
 * (export-html accetta solo archivi e i capitoli degli archivi non portano
 * ancora il tipo di sezione), quindi la colonna HTML è verificata qui,
 * internamente, sui tipi tipizzati. */
#define main original_main
#include "../src/pubcraft.c"
#undef main

static int failures;

#define CHECK(cond, ...)                        \
    do {                                        \
        if (!(cond)) {                          \
            printf("FAIL: " __VA_ARGS__);       \
            printf("\n");                       \
            failures++;                         \
        }                                       \
    } while (0)

static int check_toc_policy(void) {
    /* Matrice canonica: tipo -> incluso nell'indice di stampa.
     * ebook (nav + NCX) e HTML includono tutto, come prima della
     * centralizzazione. */
    static const struct {
        const char *type;
        int in_print;
    } matrix[] = {
        {"chapter", 1},
        {"dedication", 0},
        {"epigraph", 0},
        {"copyright", 0},
        {"about-author", 1},
        {"acknowledgments", 1},
        {"prologue", 1},
        {"epilogue", 1},
        {"preface", 1},
        {"", 1}, /* tipo non dichiarato */
    };
    const size_t n = sizeof matrix / sizeof matrix[0];
    for (size_t i = 0; i < n; i++) {
        const char *t = matrix[i].type;
        CHECK(toc_policy_includes(t, TOC_FMT_PRINT) == matrix[i].in_print,
              "print(%s) atteso %d", t[0] ? t : "(vuoto)", matrix[i].in_print);
        CHECK(toc_policy_includes(t, TOC_FMT_EBOOK) == 1, "ebook(%s) deve essere incluso", t[0] ? t : "(vuoto)");
        CHECK(toc_policy_includes(t, TOC_FMT_HTML) == 1, "html(%s) deve essere incluso", t[0] ? t : "(vuoto)");
        CHECK(toc_policy_is_known(t) == 1, "tipo %s deve essere riconosciuto", t[0] ? t : "(vuoto)");
    }

    /* colophon è un alias di copyright: stessa decisione in ogni formato. */
    for (int fmt = 0; fmt < TOC_FMT_COUNT; fmt++) {
        CHECK(toc_policy_includes("colophon", (TocFormat)fmt) == toc_policy_includes("copyright", (TocFormat)fmt),
              "colophon e copyright devono coincidere nel formato %d", fmt);
    }
    CHECK(toc_policy_is_known("colophon") == 1, "colophon deve essere riconosciuto");
    CHECK(strcmp(toc_policy_canonical("colophon"), "copyright") == 0, "colophon deve normalizzare su copyright");
    CHECK(strcmp(toc_policy_canonical(NULL), "") == 0, "tipo NULL deve normalizzare su stringa vuota");

    /* Tipo sconosciuto: incluso ovunque (comportamento invariato) e segnalato. */
    for (int fmt = 0; fmt < TOC_FMT_COUNT; fmt++)
        CHECK(toc_policy_includes("parties", (TocFormat)fmt) == 1,
              "tipo sconosciuto deve restare incluso nel formato %d", fmt);
    CHECK(toc_policy_is_known("parties") == 0, "tipo sconosciuto non deve risultare noto");

    /* L'elenco stampato nell'avviso è generato dalla stessa tabella: la GUI ha
     * una copia del vocabolario e TestSupportedTypesParity la confronta con
     * questo testo. */
    char *list = NULL;
    size_t list_len = 0;
    FILE *ms = open_memstream(&list, &list_len);
    CHECK(ms != NULL, "open_memstream non disponibile");
    if (ms) {
        print_supported_types(ms);
        fclose(ms);
        for (size_t i = 0; i < n; i++) {
            if (!matrix[i].type[0]) continue;
            CHECK(list && strstr(list, matrix[i].type) != NULL,
                  "l'elenco dei tipi supportati non contiene '%s'", matrix[i].type);
        }
        CHECK(list && strstr(list, "colophon") != NULL, "l'elenco dei tipi supportati non cita l'alias colophon");
        CHECK(list && strstr(list, "parties") == NULL, "l'elenco dei tipi supportati non deve contenere tipi ignoti");
        free(list);
    }

    printf("toc-policy: %s (%zu tipi dichiarati + alias colophon; %d fallimenti)\n",
           failures ? "FAIL" : "OK", n - 1, failures);
    return failures ? 1 : 0;
}

static int check_chapter_type_inference_shared_cases(void) {
    FILE *f = fopen("tests/fixtures/chapter_type_inference.tsv", "r");
    CHECK(f != NULL, "fixture chapter_type_inference.tsv non leggibile");
    if (!f) return 1;
    char line[1024];
    int row = 0;
    while (fgets(line, sizeof line, f)) {
        row++;
        if (line[0] == '#' || line[0] == '\n') continue;
        line[strcspn(line, "\r\n")] = 0;
        char *file = line;
        char *tab1 = strchr(file, '\t');
        if (!tab1) { CHECK(0, "fixture riga %d senza primo tab", row); continue; }
        *tab1++ = 0;
        char *title = tab1;
        char *tab2 = strchr(title, '\t');
        if (!tab2) { CHECK(0, "fixture riga %d senza secondo tab", row); continue; }
        *tab2++ = 0;
        const char *got = infer_chapter_type(file, title);
        CHECK(strcmp(got, tab2) == 0, "fixture riga %d: inferenza(%s, %s) = %s, atteso %s",
              row, file, title, got, tab2);
    }
    fclose(f);
    printf("chapter-type-inference: %s (%d fallimenti)\n", failures ? "FAIL" : "OK", failures);
    return failures ? 1 : 0;
}

static int check_roundtrip_and_guards(void) {
    /* Binary plist con tabella offset che overflowa: deve essere rifiutato prima di leggere. */
    {
        unsigned char bad[42] = {0};
        memcpy(bad, "bplist00", 8);
        /* trailer = ultimi 32 byte, quindi parte da bad + 10 */
        bad[16] = 1; bad[17] = 1; /* offset size e reference size */
        bad[25] = 2;              /* numObjects = 2 */
        memset(bad + 34, 0xff, 8); /* offset table = UINT64_MAX: la somma va in overflow */
        BP bp;
        CHECK(bp_parse(&bp, bad, sizeof bad) != 0, "binary plist con offset table overflow deve essere rifiutato");
    }
    /* 1. md_line_needs_escape: prefissi che il loader reinterpreta */
    static const char *esc_yes[] = {
        "# T", "## T", "#### x", "![a](b)", "> quote", ">quote",
        "- item", "* item", "+ item", "1. item", "12) item", "```code", "| a | b |"
    };
    for (size_t i = 0; i < sizeof esc_yes / sizeof esc_yes[0]; i++)
        CHECK(md_line_needs_escape(esc_yes[i]) == 1, "riga strutturale non riconosciuta: '%s'", esc_yes[i]);
    static const char *esc_no[] = {
        "#hashtag", "*corsivo*", "!!", "1.x", "ciao", ""
    };
    for (size_t i = 0; i < sizeof esc_no / sizeof esc_no[0]; i++)
        CHECK(md_line_needs_escape(esc_no[i]) == 0, "riga di testo marcata per errore: '%s'", esc_no[i]);
    CHECK(md_line_needs_escape(NULL) == 0, "riga NULL non deve richiedere escape");

    /* 2. is_safe_chapter_file: nomi con '..' interno ma senza separatori */
    CHECK(is_safe_chapter_file("Part..1.md") == 1, "'Part..1.md' deve essere accettato");
    CHECK(is_safe_chapter_file("a/../x.md") == 0, "'a/../x.md' deve essere rifiutato");
    CHECK(is_safe_chapter_file("..") == 0, "'..' deve essere rifiutato");
    CHECK(is_safe_chapter_file(".x.md") == 0, "'.x.md' deve essere rifiutato");
    CHECK(is_safe_chapter_file("sub/x.md") == 0, "'sub/x.md' deve essere rifiutato");
    CHECK(is_safe_chapter_file("x.txt") == 0, "'x.txt' deve essere rifiutato");

    /* 3. front matter: chiusura canonica e chiusura con trattini extra */
    {
        char canon[] = "---\nid: X\n---\n\ntesto";
        const char *e = find_frontmatter_close(canon);
        CHECK(e != NULL, "chiusura '---' non riconosciuta");
        if (e) {
            CHECK(e[1] == '-' && e[2] == '-' && e[3] == '-' && e[4] == '\n',
                  "chiusura '---' identificata in posizione errata");
            char *body = (char *)e + 4; /* come il vecchio body = e + 4 */
            while (*body == '\n' || *body == '\r') body++;
            CHECK(strcmp(body, "testo") == 0, "body errato con chiusura canonica: '%s'", body);
        }
    }
    {
        char four[] = "---\nid: X\n----\n\ntesto";
        const char *e = find_frontmatter_close(four);
        CHECK(e != NULL, "chiusura '----' non riconosciuta");
        if (e) {
            const char *bnl = strchr(e + 1, '\n');
            const char *body = bnl ? bnl + 1 : e + 1 + strlen(e + 1);
            CHECK(body[0] != '-', "con chiusura '----' il body non deve iniziare con '-'");
            while (*body == '\n' || *body == '\r') body++;
            CHECK(strcmp(body, "testo") == 0, "body errato con chiusura '----': '%s'", body);
        }
    }
    CHECK(find_frontmatter_close("---\nid: X\n") == NULL, "front matter senza chiusura deve dare NULL");
    CHECK(find_frontmatter_close("---\nid: X\n--\n") == NULL, "chiusura con meno di 3 trattini non valida");

    printf("roundtrip-guards: %s (%d fallimenti)\n", failures ? "FAIL" : "OK", failures);
    return failures ? 1 : 0;
}

/* 4. round-trip reale writer -> loader: una riga che il writer marca con '\'
 * deve tornare testo puro dopo load_vault, senza essere ri-parsata come
 * struttura (blockquote, liste, tabella, codice, titoli). */
static int check_loader_unescape(void) {
    static const struct { SegType type; const char *name; } forbidden[] = {
        { SEG_BLOCKQUOTE, "SEG_BLOCKQUOTE" },
        { SEG_UL_ITEM,    "SEG_UL_ITEM" },
        { SEG_OL_ITEM,    "SEG_OL_ITEM" },
        { SEG_IMAGE,      "SEG_IMAGE" },
        { SEG_SUBHEAD,    "SEG_SUBHEAD" },
        { SEG_H3,         "SEG_H3" },
        { SEG_H4,         "SEG_H4" },
        { SEG_CODE_BLOCK, "SEG_CODE_BLOCK" },
        { SEG_TABLE,      "SEG_TABLE" },
    };
    /* testo atteso nei SEG_TEXT: le righe originali SENZA backslash */
    static const char *attese[] = {
        "Riga normale.",
        "> Non e una citazione",
        "- Non una lista",
        "1. Non una voce numerata",
        "| Non una tabella",
        "Testo dopo.",
    };

    char *tmp = mk_tmpdir();
    char yml[PATH_MAX], md[PATH_MAX];
    snprintf(yml, sizeof yml, "%s/book.yaml", tmp);
    snprintf(md, sizeof md, "%s/01-cap.md", tmp);

    FILE *f = fopen(yml, "w");
    CHECK(f != NULL, "impossibile creare %s", yml);
    if (!f) { rm_rf_path(tmp); free(tmp); return failures ? 1 : 0; }
    fprintf(f,
            "title: Test\n"
            "author: Autore\n"
            "language: it\n"
            "chapters:\n"
            "- file: 01-cap.md\n"
            "  id: cap1\n"
            "  title: Capitolo\n");
    fclose(f);

    f = fopen(md, "w");
    CHECK(f != NULL, "impossibile creare %s", md);
    if (!f) { rm_rf_path(tmp); free(tmp); return failures ? 1 : 0; }
    fprintf(f,
            "---\n"
            "id: cap1\n"
            "title: Capitolo\n"
            "---\n"
            "\n"
            "Riga normale.\n"
            "\n"
            "\\> Non e una citazione\n"
            "\n"
            "\\- Non una lista\n"
            "\n"
            "\\1. Non una voce numerata\n"
            "\n"
            "\\| Non una tabella\n"
            "\n"
            "Testo dopo.\n");
    fclose(f);

    Book bk;
    int rc = load_vault(tmp, &bk);
    CHECK(rc == 0, "load_vault ha fallito sul vault di prova (rc=%d)", rc);
    if (rc == 0) {
        CHECK(bk.nch == 1, "atteso 1 capitolo, trovati %zu", bk.nch);
        if (bk.nch >= 1) {
            Chapter *c = &bk.chs[0];
            for (size_t s = 0; s < c->nseg; s++) {
                for (size_t k = 0; k < sizeof forbidden / sizeof forbidden[0]; k++)
                    CHECK(c->segs[s].type != forbidden[k].type,
                          "riga escapata interpretata come %s (segmento %zu)",
                          forbidden[k].name, s);
            }
            /* concatena i SEG_TEXT per ritrovare le righe originali */
            char *testo = NULL;
            size_t tlen = 0;
            FILE *ms = open_memstream(&testo, &tlen);
            CHECK(ms != NULL, "open_memstream non disponibile");
            if (ms) {
                for (size_t s = 0; s < c->nseg; s++) {
                    if (c->segs[s].type != SEG_TEXT || !c->segs[s].text) continue;
                    if (tlen) fputc('\n', ms);
                    fputs(c->segs[s].text, ms);
                }
                fclose(ms);
                for (size_t k = 0; k < sizeof attese / sizeof attese[0]; k++)
                    CHECK(testo && strstr(testo, attese[k]) != NULL,
                          "il testo ricaricato non contiene '%s'", attese[k]);
                /* nessun backslash residuo: l'escape e' stato annullato */
                CHECK(testo && strchr(testo, '\\') == NULL,
                      "backslash residuo nel testo ricaricato: '%s'",
                      testo ? testo : "(null)");
                free(testo);
            }
        }
    }

    rm_rf_path(tmp);
    free(tmp);
    printf("loader-unescape: %s (%d fallimenti)\n", failures ? "FAIL" : "OK", failures);
    return failures ? 1 : 0;
}

static int check_localized_strings(void) {
    const LocalizedBookStrings *it = localized_strings_for("it");
    CHECK(it && !strcmp(it->toc_title, "Indice"), "it: titolo indice atteso 'Indice'");
    CHECK(it && !strcmp(it->rights, "Tutti i diritti riservati."), "it: diritti attesi invariati");
    CHECK(it && strstr(it->placeholder, "Completa questa pagina") != NULL, "it: segnaposto invariato");
    const LocalizedBookStrings *en = localized_strings_for("en-US");
    CHECK(en && !strcmp(en->toc_title, "Contents"), "en-US: titolo atteso 'Contents', ottenuto '%s'", en ? en->toc_title : "(null)");
    CHECK(en && !strcmp(en->rights, "All rights reserved."), "en-US: diritti attesi in inglese");
    CHECK(en && strstr(en->placeholder, "Complete this page") != NULL, "en-US: segnaposto in inglese");
    CHECK(localized_strings_for("fr") && !strcmp(localized_strings_for("fr")->toc_title, "Table des matières"), "fr: titolo indice");
    CHECK(localized_strings_for("de") && !strcmp(localized_strings_for("de")->toc_title, "Inhalt"), "de: titolo indice");
    CHECK(localized_strings_for("es") && !strcmp(localized_strings_for("es")->toc_title, "Índice"), "es: titolo indice");
    CHECK(localized_strings_for("ar") && !strcmp(localized_strings_for("ar")->toc_title, "المحتويات"), "ar: titolo indice");
    CHECK(localized_strings_for("ja") && !strcmp(localized_strings_for("ja")->toc_title, "目次"), "ja: titolo indice");
    /* etichette landmark della nav EPUB, per le stesse 7 lingue */
    CHECK(it && !strcmp(it->landmarks_title, "Informazioni") && !strcmp(it->begin_label, "Inizio"), "it: landmark");
    CHECK(en && !strcmp(en->landmarks_title, "Information") && !strcmp(en->begin_label, "Start"), "en: landmark");
    CHECK(localized_strings_for("fr") && !strcmp(localized_strings_for("fr")->landmarks_title, "Informations") && !strcmp(localized_strings_for("fr")->begin_label, "Début"), "fr: landmark");
    CHECK(localized_strings_for("de") && !strcmp(localized_strings_for("de")->landmarks_title, "Informationen") && !strcmp(localized_strings_for("de")->begin_label, "Beginn"), "de: landmark");
    CHECK(localized_strings_for("es") && !strcmp(localized_strings_for("es")->landmarks_title, "Información") && !strcmp(localized_strings_for("es")->begin_label, "Inicio"), "es: landmark");
    CHECK(localized_strings_for("ar") && !strcmp(localized_strings_for("ar")->landmarks_title, "معلومات") && !strcmp(localized_strings_for("ar")->begin_label, "البداية"), "ar: landmark");
    CHECK(localized_strings_for("ja") && !strcmp(localized_strings_for("ja")->landmarks_title, "情報") && !strcmp(localized_strings_for("ja")->begin_label, "開始"), "ja: landmark");
    /* tipi di frontmatter iniziale in stampa e limite KDP */
    CHECK(type_is_print_frontmatter("copyright") && type_is_print_frontmatter("colophon") && type_is_print_frontmatter("dedication") && type_is_print_frontmatter("epigraph"), "frontmatter iniziale atteso");
    CHECK(!type_is_print_frontmatter("chapter") && !type_is_print_frontmatter(NULL), "capitolo normale non e' frontmatter iniziale");
    CHECK(!kdp_page_limit_exceeded(828) && kdp_page_limit_exceeded(829), "soglia KDP 828");
    /* fallback: lingua assente o non in tabella -> italiano */
    CHECK(localized_strings_for(NULL) == it, "fallback NULL atteso italiano");
    CHECK(localized_strings_for("") == it, "fallback vuoto atteso italiano");
    CHECK(localized_strings_for("pt-BR") == it, "fallback pt atteso italiano");
    CHECK(localized_strings_for("xx") == it, "fallback xx atteso italiano");
    printf("localized-strings: %s (%d fallimenti)\n", failures ? "FAIL" : "OK", failures);
    return failures ? 1 : 0;
}

/* M1 (tornata 3): il Markdown inline nei titoli dei capitoli va reso negli
 * h2 e nelle voci d'indice di tutti i formati; il titolo del LIBRO resta
 * com'e'. Qui si verifica il percorso HTML (export_html_book), gli altri
 * (stampa, EPUB xhtml/nav, NCX) sono coperti da tests/test_cli.sh. */
static int check_chapter_title_markdown(void) {
    char *tmp = mk_tmpdir();
    char outdir[PATH_MAX], hp[PATH_MAX];
    snprintf(outdir, sizeof outdir, "%s/out", tmp);
    snprintf(hp, sizeof hp, "%s/index.html", outdir);
    char yml[PATH_MAX], md[PATH_MAX];
    snprintf(yml, sizeof yml, "%s/book.yaml", tmp);
    snprintf(md, sizeof md, "%s/c1.md", tmp);
    FILE *f = fopen(yml, "w");
    CHECK(f != NULL, "impossibile creare book.yaml di prova");
    if (!f) { rm_rf_path(tmp); free(tmp); return 1; }
    fprintf(f,
            "title: \"Libro *Intatto*\"\n"
            "author: Autore\n"
            "language: it\n"
            "chapters:\n"
            "- file: c1.md\n"
            "  id: c1\n"
            "  title: \"Capitolo 1: *Il* titolo **forte**\"\n");
    fclose(f);
    f = fopen(md, "w");
    CHECK(f != NULL, "impossibile creare capitolo di prova");
    if (!f) { rm_rf_path(tmp); free(tmp); return 1; }
    fprintf(f, "Testo.\n");
    fclose(f);
    Book bk;
    int rc = load_vault(tmp, &bk);
    CHECK(rc == 0, "load_vault ha fallito sul vault M1 (rc=%d)", rc);
    if (rc == 0) {
        CHECK(export_html_book(&bk, NULL, outdir) == 0, "export_html_book fallito");
        size_t n = 0;
        unsigned char *html = read_file(hp, &n);
        CHECK(html != NULL, "index.html non leggibile");
        if (html) {
            CHECK(strstr((char *)html, "<h2 id=\"ch1\">Capitolo 1: <em>Il</em> titolo <strong>forte</strong></h2>") != NULL,
                  "h2 HTML non rende il Markdown inline del titolo");
            CHECK(strstr((char *)html, "href=\"#ch1\">Capitolo 1: <em>Il</em> titolo <strong>forte</strong>") != NULL,
                  "voce d'indice HTML non rende il Markdown inline del titolo");
            CHECK(strstr((char *)html, "*Il*") == NULL,
                  "asterischi residui nel titolo di capitolo HTML");
            /* il titolo del libro resta com'e' (asterischi letterali) */
            CHECK(strstr((char *)html, "Libro *Intatto*") != NULL,
                  "il titolo del libro non deve essere trattato come Markdown");
            free(html);
        }
    }
    rm_rf_path(tmp);
    free(tmp);
    printf("chapter-title-markdown: %s (%d fallimenti)\n", failures ? "FAIL" : "OK", failures);
    return failures ? 1 : 0;
}

static int check_inline_markdown(void) {
    static const struct { const char *in, *out; } cases[] = {
        {"\\*letterale\\*", "*letterale*"},
        {"2 * 3 * 4", "2 * 3 * 4"},
        {"a ** b ** c", "a ** b ** c"},
        {"a __ b __ c", "a __ b __ c"},
        {"*uno* e **due** e ***tre***", "<em>uno</em> e <strong>due</strong> e <em><strong>tre</strong></em>"},
        {"*prima **forte** dopo*", "<em>prima <strong>forte</strong> dopo</em>"},
        {"\\![esempio](images/x.png)", "![esempio](images/x.png)"},
        {"_a __b__ c_", "<em>a <strong>b</strong> c</em>"},
        {"****", "****"},
        {"*a **b** c*", "<em>a <strong>b</strong> c</em>"},
        {"*uno***due**", "<em>uno</em><strong>due</strong>"},
        {"_nome_file__", "<em>nome_file</em>_"},
        {"_hello__", "<em>hello</em>_"},
        {"_a_b__ dopo", "<em>a_b</em>_ dopo"},
        {"*a **b***", "<em>a <strong>b</strong></em>"},
        {"_a __b___", "<em>a <strong>b</strong></em>"},
        {"***a** b*", "<em><strong>a</strong> b</em>"},
        {"**a *b***", "<strong>a <em>b</em></strong>"},
        {"*2 * 3*", "<em>2 * 3</em>"},
        {"*a \\* b*", "<em>a * b</em>"},
        {"*a `*` b*", "<em>a <code>*</code> b</em>"},
        {"`\\*`", "<code>\\*</code>"},
        {"a*\"b\"*", "a*&quot;b&quot;*"},
        {"l\xE2\x80\x99*\"b\"*, *fine.*\xC2\xBB", "l\xE2\x80\x99<em>&quot;b&quot;</em>, <em>fine.</em>\xC2\xBB"},
        {"\\[non un link\\](x)", "[non un link](x)"},
        {"[a\\]b](u\\_v)", "<a href=\"u_v\">a]b</a>"},
        {"C:\\cartella \\\\ fine\\", "C:\\cartella \\\\ fine\\"},
        {"\\\\server\\condivisione.", "\\\\server\\condivisione."},
        {"\xC2\xAB\xE2\x80\xAF*Attention !*\xE2\x80\xAF\xC2\xBB", "\xC2\xAB\xE2\x80\xAF<em>Attention !</em>\xE2\x80\xAF\xC2\xBB"},
    };
    int before = failures;
    char windows_template[] = "C:\\LibriXXXXXX\\.pc-XXXXXX";
    CHECK(pc_temp_template_suffix(windows_template) == windows_template + strlen(windows_template) - 6,
          "placeholder temporaneo Windows deve essere il suffisso XXXXXX");
    for (size_t k = 0; k < sizeof cases / sizeof cases[0]; k++) {
        FILE *f = tmpfile();
        CHECK(f != NULL, "tmpfile");
        if (!f) return 1;
        fprint_md_inline(f, cases[k].in);
        char got[512] = "";
        rewind(f);
        size_t n = fread(got, 1, sizeof got - 1, f);
        got[n] = 0;
        fclose(f);
        CHECK(!strcmp(got, cases[k].out), "md_inline(%s) = %s (atteso %s)", cases[k].in, got, cases[k].out);
    }

    FILE *sc = tmpfile();
    if (sc) {
        fprint_esc_with_first_phrase(sc, "Prima `\\*` \\* poi.");
        char got[256] = "";
        rewind(sc);
        got[fread(got, 1, sizeof got - 1, sc)] = 0;
        fclose(sc);
        CHECK(strstr(got, "`\\*`") && !strstr(got, "` \\*"), "smallcaps: %s", got);
    }

    char *caption_md = NULL;
    size_t caption_len = 0;
    FILE *caption_out = open_memstream(&caption_md, &caption_len);
    CHECK(caption_out != NULL, "open_memstream caption");
    if (caption_out) {
        fprint_md_image_caption(caption_out, "Testo ] didascalia");
        fclose(caption_out);
        CHECK(caption_md && !strcmp(caption_md, "Testo \\] didascalia"),
              "export-md deve escapare ] nella caption immagine: %s", caption_md ? caption_md : "(null)");
        free(caption_md);
    }

    /* percorsi immagine: parentesi, ".." nel nome, titolo */
    char *tmp = mk_tmpdir();
    char p[PATH_MAX];
    snprintf(p, sizeof p, "%s/images", tmp);
    mkdir_p(p);
    static const char *names[] = {"images/a(1).png", "images/b..2.png", "images/c.png"};
    for (size_t k = 0; k < 3; k++) {
        snprintf(p, sizeof p, "%s/%s", tmp, names[k]);
        CHECK(write_file(p, "x", 1) == 0, "scrittura %s", p);
    }
    snprintf(p, sizeof p, "%s/book.yaml", tmp);
    const char *yml = "title: T\nchapters:\n- file: c1.md\n  title: C\n";
    write_file(p, yml, strlen(yml));
    snprintf(p, sizeof p, "%s/c1.md", tmp);
    const char *md = "![](images/a(1).png)\n\n![](images/b..2.png)\n\n"
                     "2 * 3 file_name ![d](images/c.png \"Un titolo... (v)\") fine\n\n"
                     "![](images/a\\(1\\).png)\n\n![](<images/a(1).png>)\n\n"
                     "![](images/c.png (Titolo))\n\n*uno *due ![](images/c.png)\n\n"
                     "![](images/../images/c.png)\n\n![Cartella C:\\](images/c.png) e [altro](u)\n";
    write_file(p, md, strlen(md));
    Book bk;
    CHECK(load_vault(tmp, &bk) == 0, "load_vault immagini");
    CHECK(bk.nch == 1, "atteso 1 capitolo immagini, trovati %zu", bk.nch);
    if (bk.nch == 1) {
        int img = 0, dotdot = 0;
        for (size_t s = 0; s < bk.chs[0].nseg; s++) {
            Seg *sg = &bk.chs[0].segs[s];
            if (sg->type == SEG_IMAGE) img++;
            if (sg->type == SEG_TEXT && sg->text && strstr(sg->text, "/../")) dotdot = 1;
        }
        CHECK(img == 8, "immagini riconosciute: %d (attese 8)", img);
        CHECK(dotdot, "il componente '..' deve restare rifiutato");
    }
    rm_rf_path(tmp);
    free(tmp);
    printf("inline-markdown: %s\n", failures > before ? "FAIL" : "OK");
    return failures > before;
}

int main(int argc, char **argv) {
    int rc = check_toc_policy();
    if (check_chapter_type_inference_shared_cases() != 0) rc = 1;
    if (check_chapter_title_markdown() != 0) rc = 1;
    if (check_localized_strings() != 0) rc = 1;
    if (check_roundtrip_and_guards() != 0) rc = 1;
    if (check_loader_unescape() != 0) rc = 1;
    if (check_inline_markdown() != 0) rc = 1;
    if (argc < 2) return rc;
    printf("pages=%d\n", count_pdf_pages(argv[1]));
    printf("status42=%d status1=%d\n", run_cmd_status("exit 42"), run_cmd_status("exit 1"));
    return rc;
}
