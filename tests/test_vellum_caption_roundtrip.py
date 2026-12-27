#!/usr/bin/env python3
"""Synthetic Vellum archive -> export-md -> EPUB regression (no private data)."""
import base64
from pathlib import Path
import plistlib
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
import zipfile


PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lN8AAAAASUVORK5CYII="
)
CAPTION = "Testo ] didascalia"


def write_synthetic_vellum(path: Path) -> None:
    # Only the structures consumed by PubCraft are modeled. U+FFFC marks an
    # attachment slot; its imageKey maps to images/<key>/original/<filename>.
    content = {
        "$objects": [
            "$null",
            {
                "$class": {"$classname": "OGTypedTextElement"},
                "typeName": "chapter",
                "uniqueID": "synthetic-chapter",
                "text": {"NSString": "Prima della figura.\n\ufffc\nDopo la figura."},
            },
            {
                "$class": {"$classname": "OGMutableAttachmentFormat"},
                "kind": "image",
                "state": {
                    "NS.keys": ["imageHandle", "imageDescription"],
                    "NS.objects": [{"imageKey": "synthetic-image"}, CAPTION],
                },
            },
        ],
    }
    metadata = plistlib.dumps({"title": "Libro sintetico", "author": "Autore sintetico"})
    binary = plistlib.dumps(content, fmt=plistlib.FMT_BINARY, sort_keys=False)
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as archive:
        archive.writestr("bookMetadata.plist", metadata)
        archive.writestr("content.vellumcontent", binary)
        archive.writestr("images/synthetic-image/original/figura.png", PNG)


def main() -> None:
    if len(sys.argv) != 2:
        raise SystemExit("usage: test_vellum_caption_roundtrip.py PUBCRAFT")
    binary = str(Path(sys.argv[1]).resolve())
    with tempfile.TemporaryDirectory(prefix="pubcraft-vellum-roundtrip-") as temp:
        root = Path(temp)
        archive = root / "synthetic.vellum"
        vault = root / "vault"
        epub = root / "result.epub"
        write_synthetic_vellum(archive)
        subprocess.run([binary, "export-md", str(archive), str(vault)], check=True)
        chapters = list(vault.glob("*.md"))
        assert len(chapters) == 1, f"unexpected exported chapters: {chapters}"
        md = chapters[0].read_text(encoding="utf-8")
        assert (vault / "images" / "synthetic-image-figura.png").read_bytes() == PNG
        subprocess.run([binary, "build", str(vault), str(epub)], check=True)
        with zipfile.ZipFile(epub) as result:
            assert result.read("OEBPS/images/synthetic-image-figura.png") == PNG
            chapter = ET.fromstring(result.read("OEBPS/chap001.xhtml"))
            ns = {"x": "http://www.w3.org/1999/xhtml"}
            figures = chapter.findall(".//x:figure", ns)
            assert len(figures) == 1, f"expected 1 figure, found {len(figures)}"
            figure = figures[0]
            image = figure.find("x:img", ns)
            caption = figure.find("x:figcaption", ns)
            assert image is not None and image.get("src") == "images/synthetic-image-figura.png"
            assert caption is not None and "".join(caption.itertext()) == CAPTION
            text = "".join(chapter.itertext())
            assert "Prima della figura." in text and "Dopo la figura." in text
        assert "![Testo \\] didascalia](images/synthetic-image-figura.png)" in md, md
    print("PASS: archivio Vellum sintetico -> export-md -> EPUB conserva figura, PNG e didascalia")


if __name__ == "__main__":
    main()
