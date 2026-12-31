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

