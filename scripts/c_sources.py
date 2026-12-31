#!/usr/bin/env python3
"""Elenco unico dei sorgenti C della CLI e controllo di freschezza del binario.

I sorgenti della CLI sono ``src/pubcraft.c``, tutti i frammenti
``src/cli/*.inc`` inclusi da ``pubcraft.c`` e l'header
``src/chapter_unicode_letters.h``. Il controllo fallisce se un ``#include
"cli/..."`` non trova il file o se un ``.inc`` in ``src/cli`` non è incluso.

Uso da riga di comando:
    python3 scripts/c_sources.py build/pubcraft
"""
import argparse
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
MAIN_SOURCE = "src/pubcraft.c"
CLI_DIR = "src/cli"
HEADER_SOURCE = "src/chapter_unicode_letters.h"
_INCLUDE_RE = re.compile(r'^\s*#\s*include\s*"([^"]+)"')


def _cli_includes(text):
    """Restituisce i percorsi ``cli/...`` inclusi da pubcraft.c, in ordine."""
    # Ignora commenti di blocco e di riga: un esempio commentato non è un include.
    text = re.sub(r"/\*.*?\*/", "", text, flags=re.DOTALL)
    includes = []
    for raw_line in text.splitlines():
        line = raw_line.split("//", 1)[0]
        match = _INCLUDE_RE.match(line)
        if match and match.group(1).startswith("cli/"):
            includes.append(match.group(1))
    return includes


def c_sources(root=ROOT):
    """Restituisce l'elenco unico dei sorgenti C della CLI.

    Solleva ValueError se manca un frammento incluso, se un ``.inc`` in
    ``src/cli`` non è incluso da pubcraft.c o se manca un sorgente base.
    """
    root = Path(root)
    main_file = root / MAIN_SOURCE
    cli_dir = root / CLI_DIR
    header_file = root / HEADER_SOURCE
    if not main_file.is_file():
        raise ValueError(f"Sorgente C mancante: {MAIN_SOURCE}")
    if not header_file.is_file():
        raise ValueError(f"Sorgente C mancante: {HEADER_SOURCE}")

    text = main_file.read_text(encoding="utf-8")
    included = []
    included_resolved = set()
    for relative in _cli_includes(text):
        fragment = root / "src" / relative
        if not fragment.is_file():
            raise ValueError(
                f'Frammento C mancante: {relative} (incluso da {MAIN_SOURCE})')
        resolved = fragment.resolve()
        if resolved not in included_resolved:
            included_resolved.add(resolved)
            included.append(fragment)

    fragments = sorted(
        path for path in cli_dir.glob("*.inc") if path.is_file())
    not_included = [
        path for path in fragments if path.resolve() not in included_resolved]
    if not_included:
        names = ", ".join(
            path.relative_to(root).as_posix() for path in not_included)
        raise ValueError(
            f"Frammenti C non inclusi da {MAIN_SOURCE}: {names}")

    return [main_file, *included, header_file]



def stale_sources(binary, root=ROOT):
    """Restituisce i sorgenti C più recenti del binario indicato."""
    binary = Path(binary)
    if not binary.exists():
        raise ValueError(f"Binario C mancante: {binary}")
    if not binary.is_file():
        raise ValueError(f"Binario C non valido: {binary}")
    binary_mtime = binary.stat().st_mtime_ns
    return [
        source for source in c_sources(root)
        if source.stat().st_mtime_ns > binary_mtime
    ]


def check_binary(binary, root=ROOT):
    """Rifiuta un binario più vecchio di qualsiasi sorgente C della CLI."""
    root = Path(root)
    stale = stale_sources(binary, root)
    if stale:
        names = []
        for source in stale:
            try:
                names.append(source.relative_to(root).as_posix())
            except ValueError:
                names.append(str(source))
        raise ValueError(
            f"Binario C più vecchio dei sorgenti ({', '.join(names)}): "
            f"{binary}")
    return Path(binary)



def main(argv=None):
    parser = argparse.ArgumentParser(
        description="Verifica che il binario C della CLI sia più recente "
                    "di tutti i sorgenti C (pubcraft.c, cli/*.inc, header).")
    parser.add_argument("binary", help="percorso del binario C da verificare")
    args = parser.parse_args(argv)
    try:
        check_binary(args.binary)
    except (OSError, ValueError) as error:
        print(f"ERROR: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
