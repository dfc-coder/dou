"""Validate a pinned compiler fork in a disposable Go module; never modify go.mod."""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

MODULE = "github.com/microsoft/TypeScript/tsc"
FORK = "github.com/dfc-coder/TypeScript/tsc"
TAGS = "embedded_frontend_spike,embedded_typescript"


def run(args: list[str], cwd: Path, env: dict[str, str]) -> None:
    print("+", subprocess.list2cmdline(args), flush=True)
    subprocess.run(args, cwd=cwd, env=env, check=True)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--suite", type=Path)
    parser.add_argument("--out", type=Path)
    parser.add_argument("--race", action="store_true")
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9a-f]{40}", args.revision):
        parser.error("revision must be an immutable fork SHA")
    if bool(args.suite) != bool(args.out):
        parser.error("--suite and --out must be provided together")
    repo = Path(__file__).resolve().parents[1]
    go = shutil.which("go")
    if go is None:
        raise RuntimeError("Go toolchain is not installed")
    env = {**os.environ, "GOWORK": "off", "CGO_ENABLED": "0"}
    with tempfile.TemporaryDirectory(prefix="dou-embedded-") as directory:
        work = Path(directory)
        download = subprocess.check_output(
            [go, "mod", "download", "-json", f"{FORK}@{args.revision}"],
            cwd=work, env=env, encoding="utf-8",
        )
        module = json.loads(download)
        version = module["Version"]
        go_mod = Path(module["GoMod"]).read_text(encoding="utf-8")
        minimum_go = re.search(r"(?m)^go\s+(\S+)\s*$", go_mod)
        if not minimum_go or not re.search(rf"(?m)^module\s+{re.escape(MODULE)}\s*$", go_mod):
            raise RuntimeError("unexpected compiler module contract")
        print(f"Compiler pin: {args.revision} ({version}); Go {minimum_go[1]}", flush=True)
        source = work / "dou"
        source.mkdir()
        for name in ("go.mod", "go.sum"):
            if (repo / name).exists():
                shutil.copy2(repo / name, source / name)
        for name in ("cmd", "internal"):
            shutil.copytree(repo / name, source / name)
        run([go, "mod", "edit", f"-go={minimum_go[1]}", f"-require={MODULE}@{version}",
             f"-replace={MODULE}={FORK}@{version}"], source, env)
        # The name "dou" is already the source directory; use a separate binary path.
        binary = work / ("dou-bin.exe" if os.name == "nt" else "dou-bin")
        env["DOU_TYPESCRIPT_COMPILER"] = str(work / "nonexistent-compiler")
        run([go, "build", "-mod=mod", f"-tags={TAGS}", "-o", str(binary), "./cmd/dou"], source, env)
        run([go, "version", "-m", str(binary)], source, env)
        run([go, "test", "-mod=mod", f"-tags={TAGS}", "./internal/...", "./cmd/..."], source, env)
        run([go, "vet", "-mod=mod", f"-tags={TAGS}", "./internal/...", "./cmd/..."], source, env)
        if args.race:
            run([go, "test", "-mod=mod", "-race", f"-tags={TAGS}", "./internal/...", "./cmd/..."],
                source, {**env, "CGO_ENABLED": "1"})
        smoke = work / "smoke"
        smoke.mkdir()
        (smoke / "value.ts").write_text("export const value: number = 42;\n", encoding="utf-8")
        (smoke / "main.ts").write_text('import { value } from "./value.ts"; console.log(value);\n', encoding="utf-8")
        isolated = {name: value for name, value in env.items() if name != "DOU_TYPESCRIPT_COMPILER"}
        isolated["PATH"] = str(work / "nonexistent-path")
        output = subprocess.check_output([str(binary), "run", str(smoke / "main.ts")],
                                         cwd=smoke, env=isolated, text=True, timeout=30)
        if output.strip() != "42":
            raise RuntimeError(f"embedded smoke returned {output!r}")
        print(f"Embedded external-compiler-free smoke: {output.strip()}; bytes: {binary.stat().st_size}")
        if args.suite:
            run([sys.executable, str(repo / "tools/test262_runner.py"),
                 "--dou", str(binary), "--suite", str(args.suite.resolve()),
                 "--frontend-revision", args.revision,
                 "--baseline", str(repo / "conformance/test262-baseline.json"),
                 "--out", str(args.out.resolve())], repo, env)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
