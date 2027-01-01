"""Fast portable checks: `python3 -m unittest discover -s tests -p test_release_guards.py`."""
from pathlib import Path
from contextlib import redirect_stdout
import io
import json
import os
import plistlib
import re
import shutil
import subprocess
import struct
import sys
import tempfile
import unittest
import zipfile
from types import SimpleNamespace
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import c_sources
import check_packages
import package_release
from macos_arch import architectures, require_universal
from check_macos_universal import check_bundle, deployment_versions, smoke_launcher
from check_release_version import validate
from check_linux_static_elf import check_static
from check_linux_gui_elf import check_gui


def thin(cpu):
    return struct.pack("<IIIIIIII", 0xFEEDFACF, cpu, 0, 2, 0, 0, 0, 0)


def fat(cpus):
    offset = 8 + 20 * len(cpus)
    table, slices = b"", b""
    for cpu in cpus:
        data = thin(cpu)
        table += struct.pack(">IIIII", cpu, 0, offset, len(data), 0)
        offset += len(data)
        slices += data
    return struct.pack(">II", 0xCAFEBABE, len(cpus)) + table + slices


class LinuxGUIElfGuard(unittest.TestCase):
    def guard(self, tmp, dynamic):
        binary = Path(tmp) / 'gui'
        binary.write_bytes(b'\x7fELF synthetic')
        outputs = {
            '-h': 'ELF Header:\n  Machine: Advanced Micro Devices X86-64\n',
            '-l': 'Program Headers:\n  INTERP /lib64/ld-linux-x86-64.so.2\n',
            '-d': dynamic,
        }
        with patch('check_linux_gui_elf.readelf', side_effect=lambda _p, flag: outputs[flag]):
            return check_gui(binary, 'amd64')

    def test_system_loader_and_libc_only_are_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            dynamic = ('Dynamic Section:\n  NEEDED Shared library: [libc.so.6]\n'
                       '  NEEDED Shared library: [libdl.so.2]\n')
            self.assertIsNone(self.guard(tmp, dynamic))

    def test_linked_webkit_dependency_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            dynamic = ('Dynamic Section:\n  NEEDED Shared library: [libc.so.6]\n'
                       '  NEEDED Shared library: [libwebkit2gtk-4.1.so.0]\n')
            with self.assertRaises(SystemExit):
                self.guard(tmp, dynamic)


class LinuxStaticElfGuard(unittest.TestCase):
    """Platform-independent unit tests: synthetic ELF fixtures plus a mocked
    readelf. The real readelf check runs on the actual release executables in
    the packaging workflow; here we only verify the fail-closed logic."""

    STATIC_HEAD = ('ELF Header:\n  Machine: Advanced Micro Devices X86-64\n')
    STATIC_HEADERS = ('Program Headers:\n  LOAD           0x000000 0x000000\n')
    STATIC_DYNAMIC = 'Dynamic Section:\n\n'
    ARM_HEAD = 'ELF Header:\n  Machine: AArch64\n'
    INTERP_HEADERS = ('Program Headers:\n  INTERP         0x000000 [libc.so]\n'
                      '  LOAD           0x000000 0x000000\n')
    NEEDED_DYNAMIC = 'Dynamic Section:\n  NEEDED       Shared library: [libc.so]\n'

    def elf(self, tmp, name='bin', payload=b'payload'):
        path = Path(tmp) / name
        path.write_bytes(b'\x7fELF' + payload)
        return path

    def guard(self, elf_path, outputs):
        """Run check_static with readelf outputs selected by the flag used.
        Any unexpected flag or a nonzero returncode fails the test."""
        import check_linux_static_elf as guard_mod

        def fake_run(cmd, **kwargs):
            flags = [a for a in cmd[1:] if a.startswith('-')]
            out = outputs.get(' '.join(flags))
            if out is None:
                raise AssertionError(f'unexpected readelf invocation: {cmd}')
            return SimpleNamespace(returncode=0, stdout=out, stderr='')

        with patch.object(guard_mod.subprocess, 'run', fake_run):
            return check_static(elf_path, 'amd64')

    def static_outputs(self, head=STATIC_HEAD):
        return {'-h': head, '-l': self.STATIC_HEADERS, '-d': self.STATIC_DYNAMIC}

    def test_static_binary_is_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertIsNone(self.guard(self.elf(tmp), self.static_outputs()))

    def test_dynamic_pt_interp_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            outputs = self.static_outputs()
            outputs['-l'] = self.INTERP_HEADERS
            with self.assertRaises(SystemExit):
                self.guard(self.elf(tmp), outputs)

    def test_dt_needed_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            outputs = self.static_outputs()
            outputs['-d'] = self.NEEDED_DYNAMIC
            with self.assertRaises(SystemExit):
                self.guard(self.elf(tmp), outputs)

    def test_wrong_machine_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            outputs = self.static_outputs(head=self.ARM_HEAD)
            with self.assertRaises(SystemExit):
                self.guard(self.elf(tmp), outputs)

    def test_readelf_failure_fails_closed(self):
        import check_linux_static_elf as guard_mod
        with tempfile.TemporaryDirectory() as tmp:
            binary = self.elf(tmp)
            with patch.object(guard_mod.subprocess, 'run',
                              return_value=SimpleNamespace(returncode=1, stdout='', stderr='boom')):
                with self.assertRaises(SystemExit):
                    check_static(binary, 'amd64')

    def test_non_elf_file_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'script'
            path.write_text('#!/bin/sh\ntrue\n', encoding='utf-8')
            with self.assertRaises(SystemExit):
                check_static(path, 'amd64')

    def test_missing_file_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(SystemExit):
                check_static(Path(tmp) / 'absent', 'amd64')


class CIWorkflowGuards(unittest.TestCase):
    def test_native_smoke_discovers_and_runs_real_tests(self):
        root = Path(__file__).resolve().parents[1]
        removed = (
            'TestNativeDesktopCleanCloseSkipsConfirmation',
            'TestNativeDesktopCloseConfirmation',
            'TestNativeDesktopBridgeLinksAndDownloads',
        )
        for name in ('ci.yml', 'release-build.yml'):
            text = (root / '.github/workflows' / name).read_text(encoding='utf-8')
            for old in removed:
                self.assertNotIn(old, text, f'{name} still references removed test {old}')
            self.assertIn("go test -tags webview -list '^TestNative' .", text)
            self.assertIn('if [ -z "$tests" ]', text)
            self.assertIn('if [ "$ran" -eq 0 ]', text)
            self.assertIn('tests/fixtures/openbox-clearlooks-themerc', text)
            # External executables used by the native tests: Xvfb/xvfb-run,
            # openbox, xdotool, xwininfo/xprop (x11-utils), zip/unzip.
            for package in ('xvfb', 'openbox', 'xdotool', 'x11-utils', 'zip', 'unzip'):
                self.assertIn(package, text, f'{name} missing native test dependency {package}')

    def test_fedora_container_is_supported_and_documented(self):
        root = Path(__file__).resolve().parents[1]
        workflow = (root / '.github/workflows/release-build.yml').read_text(encoding='utf-8')
        self.assertNotIn('image: fedora:41', workflow)
        self.assertRegex(workflow, r'image: fedora:(4[2-9]|[5-9][0-9])\b')
        for relative in ('README.md', 'README.it.md', 'docs/desktop-window.md', 'scripts/package_release.py'):
            self.assertNotIn('fedora:41', (root / relative).read_text(encoding='utf-8'), relative)


class PreviewIframeLimitationDocs(unittest.TestCase):
    def test_native_preview_iframe_link_limitation_is_documented(self):
        root = Path(__file__).resolve().parents[1]
        docs = (root / 'docs/desktop-window.md').read_text(encoding='utf-8')
        notes = (root / 'RELEASE_NOTES_1.0.0-beta.4.md').read_text(encoding='utf-8')
        self.assertIn('sandbox', docs.lower())
        self.assertIn('iframe', docs.lower())
        self.assertIn('strips the `target` attribute', docs)
        self.assertIn('allow-same-origin', docs)
        self.assertIn('The sandbox is unchanged', docs)
        # The beta.4 notes are a historical record of that release.
        self.assertIn('links inside the sandboxed preview iframe still do not open', notes)
        self.assertIn("link dentro l'iframe di anteprima confinato non si aprono ancora", notes)
        self.assertIn('sandbox was not relaxed', notes)
        self.assertIn('sandbox non è stata allentata', notes)


class ArchitectureGuards(unittest.TestCase):
    def test_universal_passes(self):
        self.assertEqual(require_universal(fat([0x01000007, 0x0100000C])), {"x86_64", "arm64"})

    def test_deployment_version_ignores_linker_and_dylib_versions(self):
        text = ('Load command 1\n cmd LC_BUILD_VERSION\n minos 13.0\n sdk 26.2\n'
                ' ntools 1\n tool 3\n version 1230.1\n'
                'Load command 2\n cmd LC_LOAD_DYLIB\n current version 9000.0\n')
        self.assertEqual(deployment_versions(text), ['13.0'])
        self.assertEqual(deployment_versions('Load command 1\ncmd LC_VERSION_MIN_MACOSX\nversion 10.13\n'), ['10.13'])

    def test_thin_binaries_rejected(self):
        for cpu in [0x01000007, 0x0100000C]:
            with self.subTest(cpu=cpu), self.assertRaises(ValueError):
                require_universal(thin(cpu))

    def test_duplicate_slice_rejected(self):
        with self.assertRaises(ValueError):
            require_universal(fat([0x01000007, 0x01000007]))

    def test_truncated_or_mismatched_header_rejected(self):
        data = fat([0x01000007, 0x0100000C])
        for bad in [b"", data[:-1], data[:7], data[:8] + b"\xff" * 40 + data[48:]]:
            with self.subTest(length=len(bad)), self.assertRaises(ValueError):
                require_universal(bad)
        corrupt = bytearray(data)
        struct.pack_into("<I", corrupt, 48 + 4, 0x0100000C)
        with self.assertRaises(ValueError):
            architectures(corrupt)


class MacLauncherGuards(unittest.TestCase):
    def test_generated_bundle_is_regular_app(self):
        root = Path(__file__).resolve().parents[1]
        with tempfile.TemporaryDirectory() as tmp:
            app = Path(tmp) / 'PubCraft.app'
            (app / 'Contents').mkdir(parents=True)
            subprocess.run([sys.executable, str(root / 'scripts/configure_macos_app.py'),
                            str(app), '13.0'], check=True)
            info = plistlib.loads((app / 'Contents/Info.plist').read_bytes())
            self.assertFalse(info.get('LSUIElement', False))
            self.assertEqual(info['CFBundleExecutable'], 'pubcraft-launcher')
            self.assertEqual(info['LSMinimumSystemVersion'], '13.0')
            self.assertEqual(info['LSMinimumSystemVersionByArchitecture'],
                             {'x86_64': '13.0', 'arm64': '13.0'})
            info['LSUIElement'] = True
            (app / 'Contents/Info.plist').write_bytes(plistlib.dumps(info))
            version = (root / 'VERSION').read_text(encoding='utf-8').strip()
            with self.assertRaisesRegex(ValueError, 'regular Dock'):
                check_bundle(app, version)

    def test_resident_smoke_waits_for_editor_and_checks_child_cleanup(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            state = {}
            class Process:
                def __init__(self, args, env, stdout, stderr):
                    self.dead = False
                    self.descriptor = Path(env['PUBCRAFT_CONFIG_DIR']) / 'instance.json'
                    self.descriptor.parent.mkdir(parents=True)
                    self.descriptor.write_text(json.dumps({'pid': 12345678, 'url': 'http://127.0.0.1:1234'}), encoding='utf-8')
                    stdout.write(b'PUBCRAFT_LAUNCHER_EDITOR_READY\n')
                    stdout.flush()
                    state['process'] = self
                def poll(self):
                    return -15 if self.dead else None
                def terminate(self):
                    self.dead = True
                    self.descriptor.unlink()
                def wait(self, timeout):
                    return -15
            response = io.BytesIO(b'{"os_arch":"darwin/arm64"}')
            with patch('check_macos_universal.subprocess.Popen', Process), \
                 patch('check_macos_universal.urllib.request.urlopen', return_value=response), \
                 patch('check_macos_universal.os.kill', side_effect=ProcessLookupError), \
                 redirect_stdout(io.StringIO()):
                smoke_launcher(root / 'PubCraft.app', 'arm64', 'arm64', root)
            self.assertTrue(state['process'].dead)
            self.assertFalse(state['process'].descriptor.exists())

    def test_resident_smoke_rejects_early_exit(self):
        with tempfile.TemporaryDirectory() as tmp:
            class Process:
                def __init__(self, *args, **kwargs): pass
                def poll(self): return 1
            with patch('check_macos_universal.subprocess.Popen', Process):
                with self.assertRaisesRegex(RuntimeError, 'exited early'):
                    smoke_launcher(Path(tmp) / 'PubCraft.app', 'arm64', 'arm64', Path(tmp))


class CSourceFreshnessGuards(unittest.TestCase):
    BASE = 1_700_000_000
    BINARIES = {
        "linux": "build/pubcraft-linux-amd64",
        "windows": "build/pubcraft-windows-amd64.exe",
        "fedora": "build/pubcraft",
    }

    def set_mtime(self, path, offset=0):
        timestamp = self.BASE + offset
        os.utime(path, (timestamp, timestamp))

    def fixture(self, root):
        files = {
            "src/pubcraft.c": (
                '#include "cli/01-first.inc"\n'
                '#include "cli/02-second.inc"\n'),
            "src/cli/01-first.inc": "/* primo frammento */\n",
            "src/cli/02-second.inc": "/* secondo frammento */\n",
            "src/chapter_unicode_letters.h": "/* header */\n",
        }
        for name, data in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(data, encoding="utf-8")
            self.set_mtime(path)
        return root

    def binary(self, root, relative="build/pubcraft", offset=100):
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(b"synthetic binary")
        self.set_mtime(path, offset)
        return path

    def copy_script(self, root):
        source = Path(__file__).resolve().parents[1] / "scripts/c_sources.py"
        target = root / "scripts/c_sources.py"
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)
        return target

    def test_cli_script_rejects_newer_fragment_and_accepts_fresh_binary(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = self.fixture(Path(tmp))
            binary = self.binary(root)
            script = self.copy_script(root)
            fresh = subprocess.run(
                [sys.executable, str(script), str(binary)],
                cwd=root, capture_output=True, text=True)
            self.assertEqual(fresh.returncode, 0, fresh.stderr)
            self.set_mtime(root / "src/cli/02-second.inc", 200)
            stale = subprocess.run(
                [sys.executable, str(script), str(binary)],
                cwd=root, capture_output=True, text=True)
            self.assertNotEqual(stale.returncode, 0)
            self.assertIn("02-second.inc", stale.stderr)

    def test_missing_and_non_included_fragments_are_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = self.fixture(Path(tmp))
            binary = self.binary(root)
            listed = c_sources.c_sources(root)
            self.assertIn(root / "src/cli/02-second.inc", listed)
            self.assertEqual(len(listed), len(set(listed)))
            (root / "src/cli/02-second.inc").unlink()
            with self.assertRaisesRegex(ValueError, "02-second.inc"):
                c_sources.check_binary(binary, root)
        with tempfile.TemporaryDirectory() as tmp:
            root = self.fixture(Path(tmp))
            binary = self.binary(root)
            orphan = root / "src/cli/03-orfano.inc"
            orphan.write_text("/* non incluso */\n", encoding="utf-8")
            self.set_mtime(orphan)
            with self.assertRaisesRegex(ValueError, "03-orfano.inc"):
                c_sources.check_binary(binary, root)

    def packaging_mocks(self, root, platform):
        stack = [
            patch.object(package_release, "ROOT", root),
            patch.object(package_release, "BUILD", root / "build"),
            patch.object(package_release, "linux_packages"),
            patch.object(package_release, "fedora_packages"),
            patch.object(package_release, "portable"),
            patch.object(package_release, "run"),
            patch.object(sys, "argv", ["package_release.py", platform]),
        ]
        return stack

    def test_packaging_rejects_newer_fragment_in_all_modes(self):
        for platform, relative in self.BINARIES.items():
            with self.subTest(platform=platform), tempfile.TemporaryDirectory() as tmp:
                root = self.fixture(Path(tmp))
                self.binary(root, relative)
                self.set_mtime(root / "src/cli/02-second.inc", 200)
                patches = self.packaging_mocks(root, platform)
                entered = []
                try:
                    for p in patches:
                        entered.append(p.start())
                    with self.assertRaises(SystemExit):
                        package_release.main()
                finally:
                    for p in reversed(patches):
                        p.stop()
                linux_pkg, fedora_pkg, portable_pkg, run_mock = entered[2:6]
                self.assertFalse(linux_pkg.called)
                self.assertFalse(fedora_pkg.called)
                self.assertFalse(portable_pkg.called)
                self.assertFalse(run_mock.called)

    def test_packaging_accepts_fresh_binary_in_all_modes(self):
        for platform, relative in self.BINARIES.items():
            with self.subTest(platform=platform), tempfile.TemporaryDirectory() as tmp:
                root = self.fixture(Path(tmp))
                self.binary(root, relative)
                patches = self.packaging_mocks(root, platform)
                entered = []
                try:
                    for p in patches:
                        entered.append(p.start())
                    package_release.main()
                finally:
                    for p in reversed(patches):
                        p.stop()
                linux_pkg, fedora_pkg, portable_pkg, run_mock = entered[2:6]
                if platform == "linux":
                    self.assertEqual(linux_pkg.call_count, 1)
                elif platform == "fedora":
                    self.assertEqual(fedora_pkg.call_count, 1)
                else:
                    self.assertEqual(portable_pkg.call_count, 1)
                    self.assertEqual(run_mock.call_count, 1)

    def package_fixture(self, root):
        self.fixture(root)
        (root / "fonts").mkdir(exist_ok=True)
        gui_source = root / "src/pubcraftgui/main.go"
        gui_source.parent.mkdir(parents=True, exist_ok=True)
        gui_source.write_text("package main\n", encoding="utf-8")
        self.set_mtime(gui_source)
        (root / "src/pubcraftgui/web").mkdir(parents=True, exist_ok=True)
        c_binary = self.binary(root, "build/pubcraft-windows-amd64.exe")
        gui_binary = self.binary(root, "build/pubcraftgui-windows-amd64.exe")
        archive = root / "synthetic-windows-x64.zip"
        with zipfile.ZipFile(archive, "w") as z:
            z.writestr("pubcraft.exe", c_binary.read_bytes())
            z.writestr("pubcraftgui.exe", gui_binary.read_bytes())
        packages = {
            archive.name: (
                "pubcraft-windows-amd64.exe",
                "pubcraftgui-windows-amd64.exe"),
        }
        return archive, packages

    def verify_package(self, root, archive, packages):
        with patch.object(check_packages, "ROOT", root), \
             patch.object(check_packages, "PACKAGES", packages), \
             redirect_stdout(io.StringIO()):
            check_packages.verify(archive)

    def test_package_check_rejects_newer_fragment_and_accepts_fresh_binary(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            archive, packages = self.package_fixture(root)
            self.verify_package(root, archive, packages)
            self.set_mtime(root / "src/cli/02-second.inc", 200)
            with self.assertRaisesRegex(ValueError, "Ricompilare"):
                self.verify_package(root, archive, packages)

    def test_package_check_rejects_missing_and_non_included_fragment(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            archive, packages = self.package_fixture(root)
            (root / "src/cli/02-second.inc").unlink()
            with self.assertRaisesRegex(ValueError, "02-second.inc"):
                self.verify_package(root, archive, packages)
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            archive, packages = self.package_fixture(root)
            orphan = root / "src/cli/03-orfano.inc"
            orphan.write_text("/* non incluso */\n", encoding="utf-8")
            self.set_mtime(orphan)
            with self.assertRaisesRegex(ValueError, "03-orfano.inc"):
                self.verify_package(root, archive, packages)

    def makefile_fixture(self, root):
        repo = Path(__file__).resolve().parents[1]
        self.fixture(root)
        self.copy_script(root)
        shutil.copyfile(repo / "Makefile", root / "Makefile")
        (root / "VERSION").write_text("1.0.0\n", encoding="utf-8")
        (root / "BUILD_NUMBER").write_text("1\n", encoding="utf-8")
        for directory in ("src/pubcraftgui/web", "fonts", "third-party-licenses",
                          "third_party/glaze", "tests"):
            (root / directory).mkdir(parents=True, exist_ok=True)
        return repo

    def test_makefile_packaging_targets_use_c_sources_and_fragments(self):
        repo = Path(__file__).resolve().parents[1]
        makefile = (repo / "Makefile").read_text(encoding="utf-8")
        self.assertIsNotNone(re.search(
            r"^\$\(BIN\): \$\(SRC\) .*\$\(CLI_FRAGMENTS\)",
            makefile, re.MULTILINE))
        self.assertIsNotNone(re.search(
            r"^\$\(CHECKCORE\): tests/check_core\.c \$\(SRC\) .*\$\(CLI_FRAGMENTS\)",
            makefile, re.MULTILINE))
        for target in ("pkg-linux", "pkg-fedora", "pkg-windows"):
            block = re.search(
                rf"^{target}:.*?(?=^[^\t\s]|\Z)", makefile,
                re.MULTILINE | re.DOTALL)
            self.assertIsNotNone(block, target)
            self.assertIn("python3 scripts/c_sources.py", block.group(0), target)
            self.assertNotIn(" -nt ", block.group(0), target)

    def test_make_pkg_windows_rejects_stale_fragment_without_build(self):
        if shutil.which("make") is None:
            self.skipTest("make non disponibile")
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.makefile_fixture(root)
            self.binary(root, "build/pubcraft-windows-amd64.exe")
            self.set_mtime(root / "src/cli/02-second.inc", 200)
            result = subprocess.run(
                ["make", "-f", "Makefile", "pkg-windows"], cwd=root,
                capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            output = result.stdout + result.stderr
            self.assertIn("Rebuild the native Windows C binary first.", output)
            self.assertIn("02-second.inc", output)

    def test_make_pkg_windows_reports_missing_binary(self):
        if shutil.which("make") is None:
            self.skipTest("make non disponibile")
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.makefile_fixture(root)
            result = subprocess.run(
                ["make", "-f", "Makefile", "pkg-windows"], cwd=root,
                capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            output = result.stdout + result.stderr
            self.assertIn("Rebuild the native Windows C binary first.", output)


class VersionGuards(unittest.TestCase):
    def fixture(self, root):
        files = {
            'VERSION': '1.0.0-alpha.3', 'BUILD_NUMBER': '3',
            'src/pubcraft.c': '#define VERSION "1.0.0-alpha.3"',
            'src/pubcraftgui/version.go': 'const appVersion = "1.0.0-alpha.3"',
            'src/installer.nsi': '!define PUBCRAFT_VERSION "1.0.0-alpha.3"',
            'src/pubcraftgui/web/index.html': 'data-i18n="welcome_version">Version 1.0.0-alpha.3</div>',
            'src/pubcraftgui/web/static/app/02-i18n.js': '"welcome_version": "Version 1.0.0-alpha.3"',
        }
        for name, data in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(data, encoding='utf-8')

    def test_markers_must_all_agree(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            self.fixture(root)
            with patch('check_release_version.subprocess.run', return_value=SimpleNamespace(returncode=1)):
                self.assertEqual(validate(root), [])
                (root / 'src/pubcraftgui/version.go').write_text('const appVersion = "old"')
                self.assertTrue(any('version.go' in e for e in validate(root)))

    def test_unicode_sources_are_always_read_as_utf8(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            self.fixture(root)
            p = root / 'src/pubcraft.c'
            p.write_text(p.read_text(encoding='utf-8') + '\n// “UTF-8” — è 日本語', encoding='utf-8')
            original = Path.read_text
            def read_utf8(path, *args, **kwargs):
                self.assertEqual(kwargs.get('encoding'), 'utf-8')
                return original(path, *args, **kwargs)
            with patch('check_release_version.subprocess.run', return_value=SimpleNamespace(returncode=1)):
                with patch.object(Path, 'read_text', read_utf8):
                    self.assertEqual(validate(root), [])

    def test_build_number_must_increase_when_history_available(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            self.fixture(root)
            (root / 'BUILD_NUMBER').write_text('2')
            responses = [SimpleNamespace(returncode=0, stdout='v1.0.0-alpha.2\n'),
                         SimpleNamespace(returncode=0, stdout='2\n')]
            with patch('check_release_version.subprocess.run', side_effect=responses):
                self.assertTrue(any('must exceed 2' in e for e in validate(root)))


if __name__ == "__main__":
    unittest.main()
