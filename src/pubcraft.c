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

#define VERSION "1.0.0-beta.4"
#include "cli/01-base.inc"
#include "cli/02-pdf-plist.inc"
#include "cli/03-model.inc"
#include "cli/04-archive.inc"
#include "cli/05-markdown.inc"
#include "cli/06-blocks.inc"
#include "cli/07-assets.inc"
#include "cli/08-html.inc"
#include "cli/09-epub.inc"
#include "cli/10-print.inc"
#include "cli/11-vault-write.inc"
#include "cli/12-uuid.inc"
#include "cli/13-vault-load.inc"
#include "cli/14-commands.inc"
