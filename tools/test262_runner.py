"""Run a pinned Test262 sample through Dou's native TypeScript entry path.

This diagnostic adapter is not an ECMAScript Script/Realm host. It deliberately
reports diagnostic results, never Test262 certification or a suite-wide rate.
"""
from __future__ import annotations

import argparse
from collections import Counter
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
from typing import Any

import yaml

PROFILE = "strict-module-adapted-v1"
COMPLETE = "Dou:Test262:SyncComplete"
ASYNC_COMPLETE = "Test262:AsyncTestComplete"
ASYNC_FAILURE = "Test262:AsyncTestFailure:"
FLAGS = {"onlyStrict", "noStrict", "module", "async", "raw", "generated"}
DEFAULT_HARNESS = ("sta.js", "assert.js")


def digest(content: str) -> str:
    return hashlib.sha256(content.encode("utf-8")).hexdigest()


def metadata(source: str) -> dict[str, Any]:
    match = re.search(r"/\*---\s*([\s\S]*?)---\*/", source)
    if not match:
        raise ValueError("missing Test262 metadata")
    result = yaml.safe_load(match[1])
    if not isinstance(result, dict):
        raise ValueError("invalid Test262 metadata")
    for key in ("flags", "includes", "features"):
        items = result.get(key, [])
        if not isinstance(items, list) or not all(isinstance(x, str) for x in items):
            raise ValueError(f"invalid metadata field: {key}")
    return result


def read_source(root: Path, path: str) -> str:
    target = (root / path).resolve()
    if not target.is_relative_to(root.resolve()) or target.suffix != ".js":
        raise ValueError(f"invalid source path: {path}")
    return target.read_bytes().decode("utf-8")


def unsupported(meta: dict[str, Any], source: str, defer: str | None) -> str | None:
    flags = set(meta.get("flags", []))
    if defer:
        return defer
    if "negative" in meta:
        return "negative phase/error typing requires a dedicated host"
    if flags - FLAGS:
        return "unknown host flags: " + ", ".join(sorted(flags - FLAGS))
    if "raw" in flags or "noStrict" in flags:
        return "raw/non-strict Script host not implemented"
    if re.search(r"\$262\b", source):
        return "$262 host/realm APIs not implemented"
    return None


def program(harness: list[str], body: str, *, asynchronous: bool) -> str:
    # Keep the upstream test text intact; concatenate the upstream harness.
    # Dou only accepts .ts entry points; this is a strict module adaptation.
    prefix = '"use strict";\nfunction print(message) { console.log(message); }'
    suffix = "" if asynchronous else f'\nconsole.log("{COMPLETE}");'
    return "\n".join([prefix, *harness, body, suffix]) + "\n"


@dataclass(frozen=True)
class Execution:
    code: int | None
    stdout: str
    stderr: str
    timeout: bool = False


def invoke(dou: Path, source: str, timeout: float) -> Execution:
    # One process and temporary module root per test. No --allow-* flags.
    with tempfile.TemporaryDirectory(prefix="dou-test262-") as directory:
        entry = Path(directory) / "test.ts"
        entry.write_bytes(source.encode("utf-8"))
        cmd = [
            str(dou), "run", "--max-time=2s", "--max-heap=128MiB",
            "--max-output=64KiB", str(entry),
        ]
        # Preserve only OS essentials and the explicitly configured frontend.
        env = {name: os.environ[name] for name in (
            "PATH", "HOME", "USERPROFILE", "SYSTEMROOT", "SystemRoot",
            "TEMP", "TMP", "TMPDIR", "DOU_TYPESCRIPT_COMPILER",
        ) if name in os.environ}
        try:
            result = subprocess.run(
                cmd, cwd=directory, env=env, capture_output=True, text=True,
                encoding="utf-8", errors="replace", timeout=timeout, check=False,
            )
        except subprocess.TimeoutExpired:
            return Execution(None, "", "external process timeout", True)
        return Execution(result.returncode, result.stdout, result.stderr)


def classify(result: Execution, asynchronous: bool) -> tuple[str, str]:
    if result.timeout or result.code == 2:
        return "limit_exceeded", "runtime or external process limit"
    if result.code != 0:
        return "diagnostic_fail", "nonzero exit"
    lines = result.stdout.splitlines()
    marker = ASYNC_COMPLETE if asynchronous else COMPLETE
    if any(line.startswith(ASYNC_FAILURE) for line in lines):
        return "diagnostic_fail", "async failure"
    if lines.count(marker) != 1:
        return "diagnostic_fail", "missing or duplicate completion marker"
    return "diagnostic_pass", ""


def harness_for(root: Path, includes: list[str], asynchronous: bool) -> list[str]:
    names = [*DEFAULT_HARNESS, *includes]
    if asynchronous:
        names.append("doneprintHandle.js")
    return [read_source(root / "harness", name) for name in dict.fromkeys(names)]


def smoke(dou: Path, harness: list[str], asynchronous: bool, timeout: float) -> dict[str, Any]:
    body = "assert.sameValue(1, 1); assert.sameValue(NaN, NaN); assert.notSameValue(0, -0);"
    if asynchronous:
        body += "Promise.resolve(1).then(function (x) { assert.sameValue(x, 1); $DONE(); }, $DONE);"
    ok = invoke(dou, program(harness, body, asynchronous=asynchronous), timeout)
    bad_body = '$DONE("intentional failure");' if asynchronous else 'assert(false, "intentional failure");'
    bad = invoke(dou, program(harness, bad_body, asynchronous=asynchronous), timeout)
    bad_detected = (
        classify(bad, True)[0] == "diagnostic_fail" and
        any(line.startswith(ASYNC_FAILURE) for line in bad.stdout.splitlines())
        if asynchronous else bad.code == 1 and COMPLETE not in bad.stdout.splitlines()
    )
    return {"ok": classify(ok, asynchronous)[0] == "diagnostic_pass" and bad_detected,
            "positive": vars(ok), "negative": vars(bad)}


def case_result(root: Path, dou: Path, case: dict[str, Any],
                timeout: float, smoke_results: dict[str, Any]) -> dict[str, Any]:
    source = read_source(root / "test", case["path"])
    meta = metadata(source)
    flags = meta.get("flags", [])
    asynchronous = "async" in flags
    reason = unsupported(meta, source, case.get("defer"))
    result = {
        "category": case["category"], "path": case["path"], "sha256": digest(source),
        "flags": flags, "features": meta.get("features", []),
        "includes": meta.get("includes", []), "negative": meta.get("negative"),
        "variant": "module" if "module" in flags else "strict-adapted",
    }
    if reason:
        return {**result, "status": "unsupported", "reason": reason}
    if not smoke_results["async" if asynchronous else "sync"]["ok"]:
        return {**result, "status": "harness_error", "reason": "base harness smoke failed"}
    harness = harness_for(root, meta.get("includes", []), asynchronous)
    execution = invoke(dou, program(harness, source, asynchronous=asynchronous), timeout)
    status, reason = classify(execution, asynchronous)
    return {**result, "status": status, "reason": reason,
            "harness_sha256": [digest(x) for x in harness], **vars(execution)}


def git(root: Path, *args: str) -> str:
    return subprocess.check_output(["git", "-C", str(root), *args], text=True).strip()


def compare(baseline: dict[str, Any], report: dict[str, Any]) -> list[str]:
    for key in ("profile", "test262_revision", "manifest_sha256"):
        if baseline[key] != report[key]:
            raise ValueError(f"baseline incompatible: {key}")
    before = {(x["path"], x["variant"]) for x in baseline["cases"]
              if x["status"] == "diagnostic_pass"}
    after = {(x["path"], x["variant"]) for x in report["cases"]
             if x["status"] == "diagnostic_pass"}
    return [f"{path} ({variant})" for path, variant in sorted(before - after)]


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dou", type=Path, required=True)
    parser.add_argument("--suite", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, default=Path(__file__).with_name("test262_manifest.json"))
    parser.add_argument("--frontend-revision", required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--baseline", type=Path)
    parser.add_argument("--timeout", type=float, default=15)
    args = parser.parse_args()
    if args.timeout <= 0:
        parser.error("--timeout must be positive")
    dou, root = args.dou.resolve(), args.suite.resolve()
    manifest_source = args.manifest.read_text(encoding="utf-8")
    manifest = json.loads(manifest_source)
    revision = git(root, "rev-parse", "HEAD")
    if revision != manifest["test262_revision"] or manifest["profile"] != PROFILE:
        parser.error("suite revision or diagnostic profile does not match manifest")
    if git(root, "status", "--porcelain", "--untracked-files=all"):
        parser.error("Test262 checkout must be clean")
    if not manifest["cases"] or len({x["path"] for x in manifest["cases"]}) != len(manifest["cases"]):
        parser.error("manifest must contain unique test paths")
    smoke_results = {
        mode: smoke(dou, harness_for(root, [], asynchronous), asynchronous, args.timeout)
        for mode, asynchronous in (("sync", False), ("async", True))
    }
    results = [case_result(root, dou, case, args.timeout, smoke_results) for case in manifest["cases"]]
    counts = Counter(x["status"] for x in results)
    categories: dict[str, Counter[str]] = {}
    for result in results:
        categories.setdefault(result["category"], Counter())[result["status"]] += 1
    report = {
        "schema_version": 1, "profile": PROFILE, "test262_revision": revision,
        "manifest_sha256": digest(manifest_source), "frontend_revision": args.frontend_revision,
        "dou_version": subprocess.check_output([str(dou), "--version"], text=True).strip(),
        "dou_sha256": hashlib.sha256(dou.read_bytes()).hexdigest(),
        "harness_smoke": smoke_results, "counts": dict(counts),
        "categories": {k: dict(v) for k, v in categories.items()}, "cases": results,
        "regressions": [],
    }
    if args.baseline:
        report["regressions"] = compare(json.loads(args.baseline.read_text(encoding="utf-8")), report)
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"Diagnostic baseline ({len(results)} selected tests; NOT full Test262 conformance)")
    print(json.dumps(report["categories"], indent=2))
    print("Totals:", json.dumps(report["counts"], sort_keys=True))
    if report["regressions"]:
        print("Regressions:", report["regressions"])
    # Language gaps are data. Broken synchronous harness, zero passes and
    # previously recorded pass regressions are CI failures, not green baselines.
    return int(not smoke_results["sync"]["ok"] or not counts["diagnostic_pass"] or bool(report["regressions"]))


if __name__ == "__main__":
    raise SystemExit(main())
