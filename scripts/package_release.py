#!/usr/bin/env python3
"""Package freshly built binaries; never reuse artifacts from another release.

Run on the target OS. macOS bundles are assembled/signed by `make pkg-macos`.
Linux AppImages require verified APPIMAGETOOL and APPIMAGE_RUNTIME paths.
Fedora RPMs require rpmbuild (built in a Fedora container in CI) and fail fast
when it is unavailable instead of falling back silently.
"""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import zipfile

from c_sources import check_binary

ROOT = Path(__file__).resolve().parents[1]
VERSION = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
BUILD = ROOT / "build"
IGNORE = shutil.ignore_patterns("._*", ".DS_Store", "__pycache__")
C_BINARIES = {
    "linux": "pubcraft-linux-amd64",
    "windows": "pubcraft-windows-amd64.exe",
    "fedora": "pubcraft",
}


def require_fresh_c_binary(platform):
    """Fail before creating packages if the C binary is stale or missing."""
    binary = BUILD / C_BINARIES[platform]
    try:
        check_binary(binary, ROOT)
    except (OSError, ValueError) as error:
        raise SystemExit(f"ERROR: {error}") from error
    return binary


def run(*args, **kwargs):
    subprocess.run([str(a) for a in args], check=True, **kwargs)


def copy_file(src, dst, executable=False):
    dst.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(src, dst)
    dst.chmod(0o755 if executable else 0o644)


def resources(stage, windows=False):
    for name in ("README.md", "README.it.md", "LICENSE", "VERSION"):
        dest = "README.txt" if windows and name == "README.md" else name
        copy_file(ROOT / name, stage / dest)
    for name in ("fonts", "third-party-licenses"):
        shutil.copytree(ROOT / name, stage / name, ignore=IGNORE)
        for p in (stage / name).rglob("*"):
            p.chmod(0o755 if p.is_dir() else 0o644)


def portable(stage, windows=False):
    for source, name in (("pubcraft", "pubcraft"), ("pubcraftgui", "pubcraftgui")):
        suffix = "-windows-amd64.exe" if windows else "-linux-amd64"
        copy_file(BUILD / (source + suffix), stage / (name + (".exe" if windows else "")), True)
    resources(stage, windows)
    if windows:
        copy_file(ROOT / "src/app.ico", stage / "app.ico")
        (stage / "Avvia-PubCraft.bat").write_bytes(b'@echo off\r\nstart "" "%~dp0pubcraftgui.exe"\r\n')
        out = BUILD / f"PubCraft-{VERSION}-windows-x64.zip"
        with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
            for p in sorted(stage.rglob("*")):
                if p.is_file():
                    z.write(p, p.relative_to(stage).as_posix())
    else:
        for name in ("install.sh", "pubcraft.desktop", "pubcraft.png"):
            copy_file(ROOT / "src" / name, stage / name, name.endswith(".sh"))
        out = BUILD / f"PubCraft-{VERSION}-linux-x64.tar.gz"
        def metadata(info):
            info.uid = info.gid = 0
            info.uname = info.gname = "root"
            return info
        with tarfile.open(out, "w:gz") as t:
            for p in sorted(stage.iterdir()):
                t.add(p, arcname=p.name, filter=metadata)
    print(out)


def linux_packages(tmp):
    stage = tmp / "portable"
    stage.mkdir()
    portable(stage)
    pkg = tmp / "deb"
    (pkg / "DEBIAN").mkdir(parents=True)
    deb_version = VERSION.replace("-", "~", 1)
    (pkg / "DEBIAN/control").write_text(
        f"Package: pubcraft\nVersion: {deb_version}\nSection: text\nPriority: optional\n"
        "Architecture: amd64\nMaintainer: PubCraft Contributors\n"
        "Depends: zip, unzip, xdg-utils, libgtk-3-0 | libgtk-3-0t64, "
        "libwebkit2gtk-4.1-0 | libwebkit2gtk-4.0-37\n"
        "Recommends: chromium\nHomepage: https://github.com/massigent/PubCraft\n"
        "Description: Local Markdown book editor and EPUB/print publisher\n",
        encoding="utf-8")
    for name in ("pubcraft", "pubcraftgui"):
        copy_file(stage / name, pkg / "usr/bin" / name, True)
    shutil.copytree(stage / "fonts", pkg / "usr/share/pubcraft/fonts")
    for name in ("README.md", "README.it.md", "LICENSE"):
        copy_file(stage / name, pkg / "usr/share/doc/pubcraft" / name)
    shutil.copytree(stage / "third-party-licenses", pkg / "usr/share/doc/pubcraft/third-party-licenses")
    copy_file(ROOT / "src/pubcraft.desktop", pkg / "usr/share/applications/pubcraft.desktop")
    copy_file(ROOT / "src/pubcraft.png", pkg / "usr/share/icons/hicolor/256x256/apps/pubcraft.png")
    run("dpkg-deb", "--root-owner-group", "--build", pkg, BUILD / f"PubCraft-{VERSION}-linux-amd64.deb")

    tool = Path(os.environ["APPIMAGETOOL"]).resolve()
    runtime = Path(os.environ["APPIMAGE_RUNTIME"]).resolve()
    app = tmp / "PubCraft.AppDir"
    for name in ("pubcraft", "pubcraftgui"):
        copy_file(stage / name, app / "usr/bin" / name, True)
    shutil.copytree(stage / "fonts", app / "usr/share/pubcraft/fonts")
    shutil.copytree(stage / "third-party-licenses", app / "usr/share/doc/pubcraft/third-party-licenses")
    for name in ("pubcraft.desktop", "pubcraft.png"):
        copy_file(ROOT / "src" / name, app / name)
    (app / "AppRun").write_text(
        '#!/bin/sh\nset -eu\nHERE="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"\n'
        'export PATH="$HERE/usr/bin:$PATH"\nexec "$HERE/usr/bin/pubcraftgui" "$@"\n',
        encoding="utf-8")
    (app / "AppRun").chmod(0o755)
    env = dict(os.environ, ARCH="x86_64", APPIMAGE_EXTRACT_AND_RUN="1")
    run(tool, "--runtime-file", runtime, app, BUILD / f"PubCraft-{VERSION}-x86_64.AppImage", env=env)


def require_rpmbuild():
    if shutil.which("rpmbuild") is None:
        raise SystemExit(
            "ERROR: rpmbuild not found. The Fedora RPM package must be built on "
            "Fedora with rpm-build installed (the CI job uses the fedora:44 "
            "container). No fallback packaging is attempted."
        )


def fedora_packages(tmp):
    require_rpmbuild()
    rpm_version = VERSION.replace("-", "~", 1)
    root = tmp / "stage"
    for source, name in (("pubcraft", "pubcraft"), ("pubcraftgui", "pubcraftgui")):
        binary = BUILD / source
        if not binary.is_file():
            raise SystemExit(
                f"ERROR: missing native binary {binary}. Build it before packaging "
                "the Fedora RPM."
            )
        copy_file(binary, root / "usr/bin" / name, True)
    shutil.copytree(ROOT / "fonts", root / "usr/share/pubcraft/fonts", ignore=IGNORE)
    docs = root / "usr/share/doc/pubcraft"
    docs.mkdir(parents=True, exist_ok=True)
    for name in ("README.md", "README.it.md", "LICENSE"):
        copy_file(ROOT / name, docs / name)
    shutil.copytree(ROOT / "third-party-licenses", docs / "third-party-licenses", ignore=IGNORE)
    copy_file(ROOT / "src/pubcraft.desktop", root / "usr/share/applications/pubcraft.desktop")
    copy_file(ROOT / "src/pubcraft.png", root / "usr/share/icons/hicolor/256x256/apps/pubcraft.png")
    for p in root.rglob("*"):
        if p.is_dir() or p.parent == root / "usr/bin":
            p.chmod(0o755)
        else:
            p.chmod(0o644)

    topdir = tmp / "rpmbuild"
    for sub in ("BUILD", "RPMS", "SOURCES", "SPECS", "SRPMS"):
        (topdir / sub).mkdir(parents=True)
    def metadata(info):
        info.uid = info.gid = 0
        info.uname = info.gname = "root"
        return info
    source_name = f"pubcraft-{rpm_version}.tar.gz"
    with tarfile.open(topdir / "SOURCES" / source_name, "w:gz") as t:
        t.add(root, arcname=f"pubcraft-{rpm_version}", filter=metadata)

    license_line = next(
        line.strip()
        for line in (ROOT / "LICENSE").read_text(encoding="utf-8").splitlines()
        if line.strip()
    )
    license_tag = license_line[:-len(" License")] if license_line.endswith(" License") else license_line
    spec = f"""%global debug_package %{{nil}}
%global __os_install_post %{{nil}}

Name:           pubcraft
Version:        {rpm_version}
Release:        1%{{?dist}}
Summary:        Local Markdown book editor and EPUB/print publisher
License:        {license_tag}
URL:            https://github.com/massigent/PubCraft
Source0:        %{{name}}-%{{version}}.tar.gz
BuildArch:      x86_64
Requires:       zip unzip xdg-utils gtk3 webkit2gtk4.1

%description
Local Markdown book editor and EPUB/print publisher

%prep
%setup -q

%install
mkdir -p %{{buildroot}}
cp -a usr %{{buildroot}}/

%files
/usr/bin/pubcraft
/usr/bin/pubcraftgui
%dir /usr/share/pubcraft
%dir /usr/share/pubcraft/fonts
/usr/share/pubcraft/fonts/*
%dir /usr/share/doc/pubcraft
/usr/share/doc/pubcraft/README.md
/usr/share/doc/pubcraft/README.it.md
/usr/share/doc/pubcraft/LICENSE
%dir /usr/share/doc/pubcraft/third-party-licenses
/usr/share/doc/pubcraft/third-party-licenses/*
/usr/share/applications/pubcraft.desktop
/usr/share/icons/hicolor/256x256/apps/pubcraft.png
"""
    spec_path = topdir / "SPECS/pubcraft.spec"
    spec_path.write_text(spec, encoding="utf-8")
    run("rpmbuild", "--define", f"_topdir {topdir}", "-bb", spec_path)
    rpms = sorted((topdir / "RPMS").rglob("*.rpm"))
    if len(rpms) != 1:
        raise SystemExit(f"ERROR: expected exactly one built RPM, found {len(rpms)}: {rpms}")
    out = BUILD / f"PubCraft-{VERSION}-fedora-x86_64.rpm"
    shutil.copyfile(rpms[0], out)
    out.chmod(0o644)
    print(out)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("platform", choices=("linux", "windows", "fedora"))
    args = parser.parse_args()
    require_fresh_c_binary(args.platform)
    BUILD.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="pubcraft-package-") as d:
        tmp = Path(d)
        if args.platform == "linux":
            linux_packages(tmp)
        elif args.platform == "fedora":
            fedora_packages(tmp)
        else:
            stage = tmp / "portable"
            stage.mkdir()
            portable(stage, True)
            run("makensis", "installer.nsi", cwd=ROOT / "src")


if __name__ == "__main__":
    main()
