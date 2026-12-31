#!/usr/bin/env python3
"""Verify that portable release archives contain the current binaries and fonts."""
import hashlib
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'scripts'))
import c_sources
from macos_arch import require_universal

VERSION = (ROOT / 'VERSION').read_text(encoding='utf-8').strip()
PACKAGES = {
    f'PubCraft-{VERSION}-macos.tar.gz': ('pubcraft', 'pubcraftgui'),
    f'PubCraft-{VERSION}-linux-x64.tar.gz': ('pubcraft-linux-amd64', 'pubcraftgui-linux-amd64'),
    f'PubCraft-{VERSION}-windows-x64.zip': ('pubcraft-windows-amd64.exe', 'pubcraftgui-windows-amd64.exe'),
}


def unpack_rpm(path):
    missing = [tool for tool in ('rpm2cpio', 'cpio') if shutil.which(tool) is None]
    if missing:
        raise ValueError(
            'La verifica RPM richiede rpm2cpio e cpio (pacchetti rpm/rpm-build e cpio); '
            'mancano: ' + ', '.join(missing) + ' (in CI Fedora sono disponibili)')
    archive = subprocess.run(['rpm2cpio', str(path)], capture_output=True)
    if archive.returncode != 0:
        raise ValueError(
            'rpm2cpio fallito su ' + path.name + ': ' +
            archive.stderr.decode('utf-8', 'replace').strip())
    with tempfile.TemporaryDirectory(prefix='pubcraft-rpm-') as d:
        extract = Path(d)
        result = subprocess.run(
            ['cpio', '-idmu', '--quiet'], input=archive.stdout, cwd=extract,
            capture_output=True)
        if result.returncode != 0:
            raise ValueError(
                'cpio fallito su ' + path.name + ': ' +
                result.stderr.decode('utf-8', 'replace').strip())
        files = {}
        for item in extract.rglob('*'):
            if not item.is_file():
                continue
            name = item.relative_to(extract).as_posix()
            if name.startswith('./'):
                name = name[2:]
            files[name] = item.read_bytes()
        return files


def verify_rpm(path):
    files = unpack_rpm(path)
    for source, packaged in (
        ('pubcraft', 'usr/bin/pubcraft'),
        ('pubcraftgui', 'usr/bin/pubcraftgui'),
    ):
        binary = ROOT / 'build' / source
        if not binary.exists():
            raise ValueError('Binario corrente mancante: ' + str(binary))
        if packaged not in files:
            raise ValueError('Binario mancante nell\'RPM: /' + packaged)
        if hashlib.sha256(files[packaged]).digest() != hashlib.sha256(binary.read_bytes()).digest():
            raise ValueError('Binario non aggiornato nell\'RPM: /' + packaged)
        if source == 'pubcraft':
            sources = c_sources.c_sources(ROOT)
        else:
            sources = list((ROOT / 'src/pubcraftgui').glob('*.go')) + list(
                (ROOT / 'src/pubcraftgui/web').rglob('*'))
        if any(p.is_file() and p.stat().st_mtime_ns > binary.stat().st_mtime_ns for p in sources):
            raise ValueError('Ricompilare il binario dai sorgenti attuali: ' + source)
    for font in (ROOT / 'fonts').iterdir():
        if font.is_file() and files.get('usr/share/pubcraft/fonts/' + font.name) != font.read_bytes():
            raise ValueError('Risorsa font assente/non aggiornata nell\'RPM: ' + font.name)
    for packaged, source in (
        ('usr/share/applications/pubcraft.desktop', ROOT / 'src/pubcraft.desktop'),
        ('usr/share/icons/hicolor/256x256/apps/pubcraft.png', ROOT / 'src/pubcraft.png'),
        ('usr/share/doc/pubcraft/LICENSE', ROOT / 'LICENSE'),
        ('usr/share/doc/pubcraft/README.md', ROOT / 'README.md'),
        ('usr/share/doc/pubcraft/README.it.md', ROOT / 'README.it.md'),
    ):
        if files.get(packaged) != source.read_bytes():
            raise ValueError('Risorsa assente/non aggiornata nell\'RPM: /' + packaged)
    for license_file in (ROOT / 'third-party-licenses').iterdir():
        if license_file.is_file():
            packaged = 'usr/share/doc/pubcraft/third-party-licenses/' + license_file.name
            if files.get(packaged) != license_file.read_bytes():
                raise ValueError(
                    'Risorsa assente/non aggiornata nell\'RPM: /' + packaged)


def verify(path):
    if path.suffix == '.rpm':
        verify_rpm(path)
        print('PASS:', path.name)
        return
    if path.name not in PACKAGES:
        raise ValueError('Formato pacchetto non supportato: ' + path.name)
    if path.suffix == '.zip':
        with zipfile.ZipFile(path) as archive:
            files = {n.lstrip('./'): archive.read(n) for n in archive.namelist() if not n.endswith('/')}
    else:
        with tarfile.open(path) as archive:
            files = {m.name.lstrip('./'): archive.extractfile(m).read() for m in archive.getmembers() if m.isfile()}
    windows = path.suffix == '.zip'
    if path.name.endswith('-macos.tar.gz'):
        for name in ('pubcraft', 'pubcraftgui', 'pubcraft-html2pdf'):
            require_universal(files.get(name, b''), name)
    for source, packaged in zip(PACKAGES[path.name], ('pubcraft.exe', 'pubcraftgui.exe') if windows else ('pubcraft', 'pubcraftgui')):
        binary = ROOT / 'build' / source
        if not binary.exists():
            raise ValueError('Binario corrente mancante: ' + str(binary))
        if hashlib.sha256(files.get(packaged, b'')).digest() != hashlib.sha256(binary.read_bytes()).digest():
            raise ValueError('Binario non aggiornato nel pacchetto: ' + packaged)
        if source == PACKAGES[path.name][0]:
            sources = c_sources.c_sources(ROOT)
        else:
            sources = list((ROOT/'src/pubcraftgui').glob('*.go')) + list((ROOT/'src/pubcraftgui/web').rglob('*'))
        if any(p.is_file() and p.stat().st_mtime_ns > binary.stat().st_mtime_ns for p in sources):
            raise ValueError('Ricompilare il binario dai sorgenti attuali: ' + source)
    for font in (ROOT/'fonts').iterdir():
        if font.is_file() and files.get('fonts/' + font.name) != font.read_bytes():
            raise ValueError('Risorsa font assente/non aggiornata: ' + font.name)
    print('PASS:', path.name)

if __name__ == '__main__':
    args = sys.argv[1:] or [str(ROOT/'build'/name) for name in PACKAGES]
    failed = False
    for arg in args:
        try:
            verify(Path(arg))
        except (OSError, ValueError, tarfile.TarError, zipfile.BadZipFile) as error:
            failed = True
            print('FAIL:', arg, '-', error, file=sys.stderr)
    sys.exit(1 if failed else 0)
