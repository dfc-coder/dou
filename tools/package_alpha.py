#!/usr/bin/env python3
"""Build a native Dou + pinned frontend release archive on the current host."""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile
from urllib.request import urlopen

ROOT = Path(__file__).resolve().parents[1]
COMPILER_MODULE = "github.com/microsoft/TypeScript/tsc"


def go(*args: str, env: dict[str, str]) -> str:
    return subprocess.check_output(
        ["go", *args], cwd=ROOT, env=env, text=True
    ).strip()


def copy_notices(source: Path, target: Path) -> None:
    notices = [
        path for path in source.iterdir()
        if path.is_file()
        and path.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS"))
    ]
    if not notices:
        raise RuntimeError(f"No license materials found for {source}")
    target.mkdir(parents=True, exist_ok=True)
    for path in notices:
        shutil.copy2(path, target / path.name)


def module_cache_path(cache: Path, module: str, version: str) -> Path:
    # Go encodes uppercase characters in module cache paths as ! + lowercase.
    escaped = "".join("!" + c.lower() if "A" <= c <= "Z" else c for c in module)
    return cache / f"{escaped}@{version}"


def release_version(value: str) -> str:
    """Accept only an explicit alpha release tag or an unversioned build."""
    if value and not re.fullmatch(r"v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)-alpha\.(?:0|[1-9]\d*)", value):
        raise ValueError("Expected an alpha version tag, e.g. v0.1.0-alpha.1")
    return value


def package() -> None:
    alpha_version = release_version(os.environ.get("DOU_RELEASE_VERSION", ""))
    env = dict(os.environ, CGO_ENABLED="0", GOTOOLCHAIN="auto")
    goenv = json.loads(go("env", "-json", "GOOS", "GOARCH", "GOEXE", "GOROOT", "GOMODCACHE", env=env))
    pin = re.search(
        r'TypeScriptCompilerCommit\s*=\s*"([0-9a-f]{40})"',
        (ROOT / "internal/frontend/typescript_api.go").read_text(encoding="utf-8"),
    )
    if not pin:
        raise RuntimeError("Cannot find the pinned TypeScript frontend revision")
    commit = pin.group(1)
    name = f"dou-{goenv['GOOS']}-{goenv['GOARCH']}"
    extension = goenv["GOEXE"]
    output = ROOT / "dist"
    output.mkdir(exist_ok=True)

    with tempfile.TemporaryDirectory() as workspace:
        stage = Path(workspace) / name
        stage.mkdir()
        dou = stage / f"dou{extension}"
        frontend = stage / f"dou-tsc{extension}"

        build_flags = ["-trimpath"]
        if alpha_version:
            build_flags.extend(["-ldflags", f"-X main.version={alpha_version}"])
        go("build", *build_flags, "-o", str(dou), "./cmd/dou", env=env)
        go("install", f"{COMPILER_MODULE}/cmd/tsc@{commit}", env=dict(env, GOBIN=str(stage)))
        (stage / f"tsc{extension}").rename(frontend)

        shutil.copy2(ROOT / "LICENSE", stage / "LICENSE")
        shutil.copy2(ROOT / "README.md", stage / "README.md")
        notices = stage / "third-party"
        copy_notices(Path(goenv["GOROOT"]), notices / "go")

        frontend_info = go("version", "-m", str(frontend), env=env)
        for line in frontend_info.splitlines():
            fields = line.strip().split()
            if len(fields) >= 3 and fields[0] in ("mod", "dep"):
                module, dependency_version = fields[1:3]
                source = module_cache_path(Path(goenv["GOMODCACHE"]), module, dependency_version)
                copy_notices(source, notices / module)

        # The upstream repository-wide NOTICE is not in the nested Go module.
        notice_url = f"https://raw.githubusercontent.com/microsoft/TypeScript/{commit}/NOTICE.txt"
        notice = notices / COMPILER_MODULE / "UPSTREAM-NOTICE.txt"
        with urlopen(notice_url, timeout=60) as response:
            notice.write_bytes(response.read())

        (stage / "BUILD-INFO.txt").write_text(
            f"Release version: {alpha_version or 'development'}\nFrontend revision: {commit}\n\n"
            + go("version", "-m", str(dou), env=env)
            + "\n\n"
            + frontend_info
            + "\n",
            encoding="utf-8",
        )

        # Smoke-test the extracted archive, not just the staging binaries.
        archive_name = f"dou-{alpha_version}-{goenv['GOOS']}-{goenv['GOARCH']}" if alpha_version else name
        archive = output / f"{archive_name}.tar.gz"
        with tarfile.open(archive, "w:gz") as bundle:
            bundle.add(stage, arcname=name)
        extracted = Path(workspace) / "extracted"
        with tarfile.open(archive, "r:gz") as bundle:
            bundle.extractall(extracted, filter="data")
        installed = extracted / name / dou.name

        # Prove the colocated frontend works without a compiler env override.
        smoke = Path(workspace) / "smoke.ts"
        smoke.write_text('console.log(await Promise.resolve(42))\n', encoding="utf-8")
        smoke_env = env.copy()
        smoke_env.pop("DOU_TYPESCRIPT_COMPILER", None)
        if alpha_version:
            reported = subprocess.check_output(
                [str(installed), "--version"], env=smoke_env, text=True, timeout=60
            ).strip()
            if reported != f"dou version {alpha_version}":
                raise RuntimeError(f"Packaged version mismatch: {reported!r}")
        result = subprocess.check_output(
            [str(installed), "run", str(smoke)], env=smoke_env, text=True, timeout=60
        )
        if result.strip() != "42":
            raise RuntimeError(f"Packaged runtime smoke test failed: {result!r}")

        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        (output / f"{archive.name}.sha256").write_text(
            f"{digest}  {archive.name}\n", encoding="ascii"
        )
        print(archive)


if __name__ == "__main__":
    package()
