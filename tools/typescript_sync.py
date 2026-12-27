"""Synchronize the TypeScript fork without promoting an untested compiler."""
import argparse
import base64
import json
import os
import re
import sys
from urllib.error import HTTPError
from urllib.parse import quote, urlencode
from urllib.request import Request, urlopen

UPSTREAM = "microsoft/TypeScript"
FORK = "dfc-coder/TypeScript"
DOU = "dfc-coder/dou"
INTEGRATION = "dou-integration"
HARNESS = "research/typescript-api-v10"
MAX_BRIDGE_REPAIRS = 8


def sha(value: str) -> str:
    if not re.fullmatch(r"[0-9a-f]{40}", value):
        raise ValueError("Expected an immutable 40-character Git SHA")
    return value


def branch_name(upstream: str, integration: str) -> str:
    return f"sync/upstream-{sha(upstream)[:12]}-{sha(integration)[:12]}"


def api(path: str, method: str = "GET", data: dict | None = None,
        missing_ok: bool = False):
    headers = {"Accept": "application/vnd.github+json",
               "X-GitHub-Api-Version": "2022-11-28",
               "User-Agent": "dou-typescript-sync"}
    token = os.environ.get("GH_TOKEN")
    if token:
        headers["Authorization"] = f"Bearer {token}"
    if method != "GET" and not token:
        raise RuntimeError("Configure TYPESCRIPT_SYNC_TOKEN before enabling writes")
    payload = None if data is None else json.dumps(data).encode()
    if payload is not None:
        headers["Content-Type"] = "application/json"
    request = Request("https://api.github.com/" + path, data=payload,
                      headers=headers, method=method)
    try:
        with urlopen(request, timeout=60) as response:
            raw = response.read()
            return json.loads(raw) if raw else None
    except HTTPError as error:
        if error.code == 404 and missing_ok:
            return None
        raise RuntimeError(f"GitHub {method} {path}: HTTP {error.code}") from None


def head(repo: str, branch: str, missing_ok: bool = False) -> str:
    result = api(f"repos/{repo}/git/ref/heads/{quote(branch, safe='/')}",
                 missing_ok=missing_ok)
    return sha(result["object"]["sha"]) if result else ""


def compare(repo: str, base: str, target: str) -> dict:
    return api(f"repos/{repo}/compare/{sha(base)}...{sha(target)}?per_page=1")


def is_ancestor(comparison: dict, ancestor: str) -> bool:
    return comparison["merge_base_commit"]["sha"] == sha(ancestor)


def check_candidate(candidate: str, integration: str, upstream: str) -> None:
    """Allow the exact sync merge plus a bounded, bridge-only repair chain."""
    current = sha(candidate)
    expected = [sha(integration), sha(upstream)]
    for _ in range(MAX_BRIDGE_REPAIRS + 1):
        commit = api(f"repos/{FORK}/git/commits/{current}")
        parents = [sha(parent["sha"]) for parent in commit["parents"]]
        if parents == expected:
            return
        if len(parents) != 1:
            break
        details = api(f"repos/{FORK}/commits/{current}?per_page=100")
        files = details.get("files", [])
        # A truncated response cannot establish that every path is a bridge
        # repair. Reject any changes or renames outside the Dou-owned bridge.
        if not files or len(files) >= 100:
            break
        if any(
            not file["filename"].startswith("tsc/doubridge/")
            or (file.get("previous_filename") is not None
                and not file["previous_filename"].startswith("tsc/doubridge/"))
            for file in files
        ):
            break
        current = parents[0]
    raise RuntimeError("Candidate has unexpected ancestry or non-bridge repairs; refusing to reuse or overwrite it")


def harness_revision() -> str:
    # CI validates the same immutable Dou workflow revision. Local planning
    # retains the explicitly identified research harness as a fallback.
    requested = os.environ.get("DOU_SYNC_HARNESS_SHA")
    return sha(requested) if requested else head(DOU, HARNESS)


def candidate_outputs(candidate: str, branch: str, upstream: str, integration: str) -> dict[str, str]:
    module = api(f"repos/{FORK}/contents/tsc/go.mod?ref={candidate}")
    version = go_version(base64.b64decode(module["content"]).decode())
    return {"candidate": candidate, "branch": branch, "upstream": upstream,
            "integration": integration, "go_version": version,
            "harness": harness_revision()}


def go_version(source: str) -> str:
    if not re.search(r"(?m)^module\s+github\.com/microsoft/TypeScript/tsc\s*$", source):
        raise ValueError("Compiler module path changed; review the bridge manually")
    match = re.search(r"(?m)^go\s+(1\.\d+)(?:\.\d+)?\s*$", source)
    if not match:
        raise ValueError("Unsupported Go directive in compiler module")
    return match.group(1) + ".x"


def prepare(apply: bool) -> dict[str, str]:
    metadata = api(f"repos/{FORK}")
    if metadata.get("parent", {}).get("full_name", "").lower() != UPSTREAM.lower():
        raise RuntimeError("Repository is not the expected Microsoft fork")
    upstream = head(UPSTREAM, "main")
    mirror = head(FORK, "main")
    integration = head(FORK, INTEGRATION)
    if mirror != upstream:
        if not is_ancestor(compare(UPSTREAM, mirror, upstream), mirror):
            raise RuntimeError("Fork main diverged from Microsoft; manual review required")
        if apply:
            api(f"repos/{FORK}/git/refs/heads/main", "PATCH",
                {"sha": upstream, "force": False})
            if head(FORK, "main") != upstream:
                raise RuntimeError("Mirror changed concurrently; try again")
        else:
            print(f"Dry-run: mirror needs fast-forward {mirror} -> {upstream}")
    if integration == upstream or is_ancestor(compare(FORK, integration, upstream), upstream):
        print("Integration already contains upstream; validate the current integration")
        return candidate_outputs(integration, INTEGRATION, upstream, integration)
    branch = branch_name(upstream, integration)
    candidate = head(FORK, branch, missing_ok=True)
    if not candidate:
        if not apply:
            print(f"Dry-run: would create {branch}")
            return {}
        api(f"repos/{FORK}/git/refs", "POST",
            {"ref": f"refs/heads/{branch}", "sha": integration})
        candidate = integration
    if candidate == integration:
        if not apply:
            print(f"Dry-run: would merge upstream into {branch}")
            return {}
        api(f"repos/{FORK}/merges", "POST",
            {"base": branch, "head": upstream,
             "commit_message": f"Merge Microsoft TypeScript {upstream} into Dou integration candidate"})
        candidate = head(FORK, branch)
    check_candidate(candidate, integration, upstream)
    return candidate_outputs(candidate, branch, upstream, integration)


def publish(candidate: str, branch: str, integration: str, upstream: str,
            harness: str, version: str, run_url: str) -> None:
    if branch != branch_name(upstream, integration):
        raise ValueError("Unexpected candidate branch")
    if (head(FORK, INTEGRATION) != sha(integration)
            or head(FORK, "main") != sha(upstream)
            or head(FORK, branch) != sha(candidate)):
        raise RuntimeError("A fork ref changed during validation; refusing to publish")
    check_candidate(candidate, integration, upstream)
    params = urlencode({"state": "open", "base": INTEGRATION,
                        "head": f"dfc-coder:{branch}"})
    existing = api(f"repos/{FORK}/pulls?{params}")
    if existing:
        print(existing[0]["html_url"])
        return
    pull = api(f"repos/{FORK}/pulls", "POST",
               {"head": branch, "base": INTEGRATION, "draft": True,
                "title": f"Sync Microsoft TypeScript {upstream[:12]}",
                "body": f"Upstream: `{upstream}`\nCandidate: `{candidate}`\n"
                        f"Validated against Dou research revision: `{sha(harness)}`\n"
                        f"Go: `{version}`\nValidation: {run_url}\n\n"
                        "Review the bridge before merging. Dou's compiler pin is unchanged."})
    print(pull["html_url"])


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    cmd = parser.add_subparsers(dest="command", required=True)
    plan = cmd.add_parser("prepare")
    plan.add_argument("--apply", action="store_true")
    pr = cmd.add_parser("publish")
    for item in ("candidate", "branch", "integration", "upstream", "harness",
                 "version", "run-url"):
        pr.add_argument("--" + item, required=True)
    args = parser.parse_args()
    if args.command == "prepare":
        outputs = prepare(args.apply)
        print(json.dumps(outputs, indent=2))
        if output_path := os.environ.get("GITHUB_OUTPUT"):
            with open(output_path, "a", encoding="utf-8") as output:
                for key, value in outputs.items():
                    print(f"{key}={value}", file=output)
    else:
        publish(args.candidate, args.branch, args.integration, args.upstream,
                args.harness, args.version, args.run_url)


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, ValueError, KeyError) as error:
        sys.exit(str(error))
