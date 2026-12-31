#!/usr/bin/env python3
"""Fail-closed ELF guard for the purego Linux GUI executable.

The GUI needs a dynamic loader to call dlopen from purego. Direct dependencies
are restricted to the system C runtime; GTK/WebKit must remain runtime-loaded so
missing desktop libraries can trigger the application's browser fallback.
"""
import argparse
import re
import subprocess
import sys
from pathlib import Path

EXPECTED_MACHINE = {"amd64": "Advanced Micro Devices X86-64", "arm64": "AArch64"}
ALLOWED_NEEDED = {"libc.so.6", "libdl.so.2", "libpthread.so.0"}


def readelf(path: Path, *flags: str) -> str:
    proc = subprocess.run(
        ["readelf", *flags, str(path)], stdout=subprocess.PIPE,
        stderr=subprocess.PIPE, text=True, check=False,
        env={"LC_ALL": "C", "LANG": "C", "PATH": "/usr/bin:/bin:/usr/local/bin"},
    )
    if proc.returncode != 0:
        raise SystemExit(f"FAIL: readelf returned {proc.returncode} on {path}: {proc.stderr.strip()}")
    return proc.stdout


def check_gui(path: Path, arch: str) -> None:
    if not path.is_file():
        raise SystemExit(f"FAIL: missing binary: {path}")
    if path.read_bytes()[:4] != b"\x7fELF":
        raise SystemExit(f"FAIL: {path} is not an ELF binary")
    header = readelf(path, "-h")
    machine = re.search(r"Machine:\s+(.+)", header)
    if not machine or machine.group(1).strip() != EXPECTED_MACHINE[arch]:
        raise SystemExit(f"FAIL: {path} has unexpected machine type (expected {EXPECTED_MACHINE[arch]})")
    program_headers = readelf(path, "-l")
    if not re.search(r"INTERP\b", program_headers):
        raise SystemExit(f"FAIL: {path} has no dynamic loader (PT_INTERP)")
    dynamic = readelf(path, "-d")
    needed = set(re.findall(r"Shared library: \[([^\]]+)\]", dynamic))
    if "libc.so.6" not in needed or not needed <= ALLOWED_NEEDED:
        raise SystemExit(f"FAIL: {path} has unexpected DT_NEEDED dependencies: {sorted(needed)}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--arch", choices=sorted(EXPECTED_MACHINE), default="amd64")
    parser.add_argument("binaries", nargs="+", type=Path)
    args = parser.parse_args()
    for binary in args.binaries:
        check_gui(binary, args.arch)
        print(f"OK: {binary} has a {args.arch} dynamic loader and only approved libc dependencies")
    return 0


if __name__ == "__main__":
    sys.exit(main())
